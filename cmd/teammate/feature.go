package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/agent"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/memory"
)

func createFeatureCmd() *cobra.Command {
	var allowEdits bool
	var yes bool
	var jsonOut bool
	var slug string
	var baseDir string

	cmd := &cobra.Command{
		Use:   "feature [requirement]",
		Short: "Deliver a feature: plan, tests, edits, verification, report",
		Long: `Deliver one requirement end-to-end: the agent drafts visible tests and a
plan, implements them in a git worktree on a teammate/<slug> branch, runs the
configured test command until green, reports the measured result, and commits
and pushes according to agent.git config.

Writes require --allow-edits (or --yes) unless agent.edits is allow. A deny
config cannot be overridden.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFeatureCmd(cmd, featureCLIOptions{
				requirement: args[0],
				allowEdits:  allowEdits,
				yes:         yes,
				jsonOut:     jsonOut,
				slug:        slug,
				baseDir:     baseDir,
			})
		},
	}

	cmd.Flags().BoolVar(&allowEdits, "allow-edits", false, "allow writes without an interactive prompt")
	cmd.Flags().BoolVar(&yes, "yes", false, "answer prompts yes; also allows edits")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit NDJSON events on stdout")
	cmd.Flags().StringVar(&slug, "slug", "", "branch slug (default derived from the requirement)")
	cmd.Flags().StringVar(&baseDir, "base-dir", "", "directory that holds the worktree (default temporary)")
	return cmd
}

// featureCLIOptions carries the parsed flags.
type featureCLIOptions struct {
	requirement string
	allowEdits  bool
	yes         bool
	jsonOut     bool
	slug        string
	baseDir     string
}

// registerProviderKey makes the resolved provider key a prompt secret, so a
// file or test output that contains it is scrubbed before it leaves the
// process.
func registerProviderKey(model *agent.LLMFeatureModel, cfg *config.Config) {
	if key, _ := llm.ResolveKey(cfg.LLM.Provider, cfg.LLM.APIKey); key != "" {
		model.SetSecrets(key)
	}
}

// runFeatureCmd loads config, builds the single-model adapter and runs the
// feature pipeline.
func runFeatureCmd(cmd *cobra.Command, opts featureCLIOptions) error {
	root, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve project root: %w", err)
	}
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if _, source := llm.ResolveKey(cfg.LLM.Provider, cfg.LLM.APIKey); source == llm.KeySourceConfig {
		fmt.Fprintln(os.Stderr, "warning: llm.api_key is plaintext in config; move it with `teammate auth set-key`")
	}
	agentCfg := *cfg
	agentCfg.LLM.ChatModel = cfg.LLM.EffectiveAgentModel()
	if modelTimeout, err := cfg.Agent.ModelTimeoutDuration(); err == nil {
		agentCfg.LLM.ChatTimeout = modelTimeout.String()
	}
	client, err := llm.CreateChatClient(&agentCfg, memory.NumCtxForConfig(&agentCfg))
	if err != nil {
		return fmt.Errorf("create chat client: %w", err)
	}
	model, err := agent.NewLLMFeatureModel(client, cfg.Agent.MaxFiles, cfg.Agent.MaxSteps, cfg.Agent.BudgetMinutes)
	if err != nil {
		return err
	}
	model.SetMaxOutputTokens(cfg.LLM.MaxOutputTokens)
	registerProviderKey(model, cfg)

	slug := opts.slug
	if slug == "" {
		slug = agent.Slugify(opts.requirement)
	}

	runOpts := agent.FeatureOptions{
		RepoRoot:    root,
		Requirement: opts.requirement,
		Slug:        slug,
		BaseDir:     opts.baseDir,
		Config:      cfg.Agent,
		Model:       model,
		AllowEdits:  opts.allowEdits || opts.yes,
	}
	if cfg.Agent.EffectivePlan() == config.PlanManual {
		runOpts.Approver, err = cliApprover(opts)
		if err != nil {
			return err
		}
	}
	if opts.jsonOut {
		runOpts.Observer = jsonObserver()
	} else {
		runOpts.Observer = textObserver(cmd.ErrOrStderr())
	}

	report, runErr := agent.RunFeature(cmd.Context(), runOpts)
	if opts.jsonOut {
		emitReportEvent(report, runErr)
		return runErr
	}
	printErr := printFeatureReport(report, runErr)
	return errors.Join(runErr, printErr)
}

// cliApprover asks for plan approval. In NDJSON mode it requires --yes,
// because a prompt would corrupt the event stream.
func cliApprover(opts featureCLIOptions) (agent.PlanApprover, error) {
	if opts.yes {
		return agent.PlanApproverFunc(func(context.Context, agent.FeaturePlan) (bool, error) {
			return true, nil
		}), nil
	}
	if opts.jsonOut {
		return nil, fmt.Errorf("manual plan approval needs --yes in --json mode")
	}
	return agent.PlanApproverFunc(func(_ context.Context, plan agent.FeaturePlan) (bool, error) {
		fmt.Fprintln(os.Stderr, plan.ApprovalSummary())
		fmt.Fprint(os.Stderr, "Approve this plan and its visible tests? [y/N] ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return false, err
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		return answer == "y" || answer == "yes", nil
	}), nil
}

// jsonObserver writes one NDJSON event per line.
func jsonObserver() func(agent.FeatureEvent) {
	encoder := json.NewEncoder(os.Stdout)
	return func(event agent.FeatureEvent) {
		if err := encoder.Encode(event); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: write event: %v\n", err)
		}
	}
}

// emitReportEvent writes the final NDJSON record.
func emitReportEvent(report *agent.FeatureReport, runErr error) {
	event := map[string]any{"type": "report", "report": report}
	if runErr != nil {
		event["error"] = runErr.Error()
	}
	if err := json.NewEncoder(os.Stdout).Encode(event); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: write report: %v\n", err)
	}
}

// textObserver prints progress on stderr; stdout stays the report.
//
//nolint:gocognit // one flat switch over event types.
func textObserver(w interface{ Write([]byte) (int, error) }) func(agent.FeatureEvent) {
	return func(event agent.FeatureEvent) {
		switch event.Type {
		case agent.EventWorktree:
			if data, ok := event.Data.(map[string]string); ok {
				writeProgress(w, "Worktree: %s (%s)\n", data["path"], data["branch"])
			}
		case agent.EventPlan:
			if plan, ok := event.Data.(agent.FeaturePlan); ok {
				writeProgress(w, "Plan: %s\n", plan.Summary)
			}
		case agent.EventBaseline:
			if test, ok := event.Data.(agent.TestResult); ok {
				writeProgress(w, "Baseline: exit %d (red required)\n", test.ExitCode)
			}
		case agent.EventEdit:
			if result, ok := event.Data.(agent.EditResult); ok {
				writeProgress(w, "Edit: %s\n", result.Path)
			}
		case agent.EventTest:
			if test, ok := event.Data.(agent.TestResult); ok {
				writeProgress(w, "Test: exit %d\n", test.ExitCode)
			}
		case agent.EventCommit:
			if commit, ok := event.Data.(agent.CommitResult); ok {
				writeProgress(w, "Commit: %s\n", commit.Hash)
			}
		case agent.EventPush:
			writeProgress(w, "Push: recorded\n")
		}
	}
}

// writeProgress writes best-effort progress. A write failure is not fatal:
// the authoritative report is written to stdout and checked separately.
func writeProgress(w interface{ Write([]byte) (int, error) }, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return
	}
}

// printFeatureReport writes the measured report and the failure output.
func printFeatureReport(report *agent.FeatureReport, runErr error) error {
	if report == nil {
		return nil
	}
	var problems []error
	if _, err := fmt.Fprint(os.Stdout, report.Summary()); err != nil {
		problems = append(problems, err)
	}
	if runErr != nil {
		if _, err := fmt.Fprintf(os.Stderr, "\nError: %v\n", runErr); err != nil {
			problems = append(problems, err)
		}
		if report.TestOutput != "" {
			if _, err := fmt.Fprintf(os.Stderr, "\nTest output:\n%s\n", report.TestOutput); err != nil {
				problems = append(problems, err)
			}
		}
	}
	return errors.Join(problems...)
}
