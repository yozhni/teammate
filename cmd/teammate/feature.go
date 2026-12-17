package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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

// featureDependencies are the process boundaries runFeatureCmd needs. The
// production command uses loadConfig and the real chat client; tests inject
// a fixed config and a scripted client to exercise the whole command body
// without a model or a network.
type featureDependencies struct {
	getwd         func() (string, error)
	loadConfig    func() (*config.Config, error)
	newChatClient func(*config.Config, int) (llm.LLMClient, error)
}

// defaultFeatureDependencies is the production wiring for runFeatureCmd.
var defaultFeatureDependencies = featureDependencies{
	getwd:         os.Getwd,
	loadConfig:    loadConfig,
	newChatClient: llm.CreateChatClient,
}

// runFeatureCmd loads config, builds the single-model adapter and runs the
// feature pipeline.
func runFeatureCmd(cmd *cobra.Command, opts featureCLIOptions) error {
	return runFeatureCmdWith(cmd, opts, defaultFeatureDependencies)
}

// runFeatureCmdWith is runFeatureCmd with injectable process boundaries.
func runFeatureCmdWith(cmd *cobra.Command, opts featureCLIOptions, deps featureDependencies) error {
	root, err := deps.getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve project root: %w", err)
	}
	cfg, err := deps.loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if _, source := llm.ResolveKey(cfg.LLM.Provider, cfg.LLM.APIKey); source == llm.KeySourceConfig {
		writeProgress(cmd.ErrOrStderr(), "warning: llm.api_key is plaintext in config; move it with `teammate auth set-key`\n")
	}
	agentCfg := *cfg
	agentCfg.LLM.ChatModel = cfg.LLM.EffectiveAgentModel()
	if modelTimeout, err := cfg.Agent.ModelTimeoutDuration(); err == nil {
		agentCfg.LLM.ChatTimeout = modelTimeout.String()
	}
	client, err := deps.newChatClient(&agentCfg, memory.NumCtxForConfig(&agentCfg))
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

	var stream *ndjsonWriter
	if opts.jsonOut {
		stream = newNDJSONWriter(cmd.OutOrStdout())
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
	if err := wireFeatureChannels(&runOpts, cmd, opts, cfg, stream); err != nil {
		return err
	}

	report, runErr := agent.RunFeature(cmd.Context(), runOpts)
	if opts.jsonOut {
		emitReportEvent(stream, report, runErr)
		return runErr
	}
	printErr := printFeatureReport(cmd.OutOrStdout(), cmd.ErrOrStderr(), report, runErr)
	return errors.Join(runErr, printErr)
}

// wireFeatureChannels attaches the event observer and, in manual plan mode,
// the approval channel. Splitting it keeps the command body a sequence.
func wireFeatureChannels(runOpts *agent.FeatureOptions, cmd *cobra.Command, opts featureCLIOptions, cfg *config.Config, stream *ndjsonWriter) error {
	if cfg.Agent.EffectivePlan() == config.PlanManual {
		approver, err := cliApprover(opts, stream, os.Stdin)
		if err != nil {
			return err
		}
		runOpts.Approver = approver
	}
	if opts.jsonOut {
		runOpts.Observer = jsonObserver(stream)
	} else {
		runOpts.Observer = textObserver(cmd.ErrOrStderr())
	}
	return nil
}

// cliApprover asks for plan approval. In NDJSON mode it uses the approval
// handshake: one approval_request record on stdout, one approval record on
// stdin. --yes answers before the request is written.
func cliApprover(opts featureCLIOptions, stream *ndjsonWriter, in io.Reader) (agent.PlanApprover, error) {
	if opts.yes {
		return agent.PlanApproverFunc(func(context.Context, agent.FeaturePlan) (bool, error) {
			return true, nil
		}), nil
	}
	if opts.jsonOut {
		if stream == nil {
			return nil, fmt.Errorf("NDJSON approval needs an output stream")
		}
		return jsonApprover(stream, in), nil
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

// ndjsonWriter serializes NDJSON records from the observer and the approval
// channel onto one stream. Without the mutex an approval request could
// interleave with an event line and the client would read half a record.
type ndjsonWriter struct {
	mu  sync.Mutex
	enc *json.Encoder
}

// newNDJSONWriter builds the single writer for a --json run.
func newNDJSONWriter(w io.Writer) *ndjsonWriter {
	return &ndjsonWriter{enc: json.NewEncoder(w)}
}

// write emits one record. Callers may be on the pipeline goroutine and the
// approval call at the same time.
func (n *ndjsonWriter) write(value any) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.enc.Encode(value)
}

// jsonObserver writes one NDJSON event per line.
func jsonObserver(w *ndjsonWriter) func(agent.FeatureEvent) {
	return func(event agent.FeatureEvent) {
		if err := w.write(event); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: write event: %v\n", err)
		}
	}
}

// emitReportEvent writes the final NDJSON record.
func emitReportEvent(w *ndjsonWriter, report *agent.FeatureReport, runErr error) {
	event := map[string]any{"type": "report", "report": report}
	if runErr != nil {
		event["error"] = runErr.Error()
	}
	if err := w.write(event); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: write report: %v\n", err)
	}
}

// The NDJSON approval handshake. The extension opens the process with
// stdin/stdout pipes; it must answer every approval_request or the run fails
// closed.
const (
	// approvalRequestType is the record written when the plan needs a review.
	approvalRequestType = "approval_request"
	// approvalResponseType is the record expected on stdin.
	approvalResponseType = "approval"
)

// approvalRequest asks the client to approve one visible plan. Summary is the
// rendered ApprovalSummary so a UI does not have to reproduce the layout; Plan
// is the same object the CLI prints and the report carries.
type approvalRequest struct {
	Type    string            `json:"type"`
	ID      string            `json:"id"`
	Summary string            `json:"summary"`
	Plan    agent.FeaturePlan `json:"plan"`
}

// approvalResponse is the client's answer. The ID must match the request, so a
// stray or stale line cannot approve a plan.
type approvalResponse struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Approve bool   `json:"approve"`
	Reason  string `json:"reason,omitempty"`
}

// jsonApprover asks the NDJSON client to review the plan and blocks until it
// answers. EOF, a malformed line or a mismatched ID is an error, never an
// implicit approval: a crashed extension must not write code.
func jsonApprover(out *ndjsonWriter, in io.Reader) agent.PlanApprover {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	return agent.PlanApproverFunc(func(_ context.Context, plan agent.FeaturePlan) (bool, error) {
		id, err := approvalID()
		if err != nil {
			return false, err
		}
		if err := out.write(approvalRequest{
			Type:    approvalRequestType,
			ID:      id,
			Summary: plan.ApprovalSummary(),
			Plan:    plan,
		}); err != nil {
			return false, fmt.Errorf("write approval request: %w", err)
		}
		fmt.Fprintf(os.Stderr, "waiting for an approval record on stdin: {\"type\":\"approval\",\"id\":%q,\"approve\":true}\n", id)
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return false, fmt.Errorf("read approval response: %w", err)
			}
			return false, fmt.Errorf("approval channel closed before a response; the plan was not approved")
		}
		var response approvalResponse
		if err := json.Unmarshal(scanner.Bytes(), &response); err != nil {
			return false, fmt.Errorf("approval response is not JSON: %w", err)
		}
		if response.Type != approvalResponseType || response.ID != id {
			return false, fmt.Errorf("approval response does not match request %s", id)
		}
		return response.Approve, nil
	})
}

// approvalID returns a short random identifier for one request/response pair.
func approvalID() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate approval id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// progressWriter receives best-effort progress lines.
type progressWriter interface{ Write([]byte) (int, error) }

// textObserver prints progress on stderr; stdout stays the report. A refusal
// and a slow model call are visible here so a stall or a refusal loop does not
// require --json.
func textObserver(w progressWriter) func(agent.FeatureEvent) {
	return func(event agent.FeatureEvent) {
		switch event.Type {
		case agent.EventWorktree:
			writeWorktreeEvent(w, event.Data)
		case agent.EventPlan:
			writePlanEvent(w, event.Data)
		case agent.EventBaseline:
			writeTestEvent(w, "Baseline", event.Data)
		case agent.EventEdit:
			writeEditEvent(w, event.Data)
		case agent.EventTest:
			writeTestEvent(w, "Test", event.Data)
		case agent.EventCommit:
			writeCommitEvent(w, event.Data)
		case agent.EventPush:
			writeProgress(w, "Push: recorded\n")
		case agent.EventRefused:
			writeRefusedEvent(w, event.Data)
		case agent.EventModel:
			writeModelEvent(w, event.Data)
		}
	}
}

// writeWorktreeEvent prints the worktree path and branch.
func writeWorktreeEvent(w progressWriter, data any) {
	if values, ok := data.(map[string]string); ok {
		writeProgress(w, "Worktree: %s (%s)\n", values["path"], values["branch"])
	}
}

// writePlanEvent prints the plan summary.
func writePlanEvent(w progressWriter, data any) {
	if plan, ok := data.(agent.FeaturePlan); ok {
		writeProgress(w, "Plan: %s\n", plan.Summary)
	}
}

// writeTestEvent prints a baseline or measured test exit code.
func writeTestEvent(w progressWriter, label string, data any) {
	if test, ok := data.(agent.TestResult); ok {
		writeProgress(w, "%s: exit %d\n", label, test.ExitCode)
	}
}

// writeEditEvent prints the path of an applied edit.
func writeEditEvent(w progressWriter, data any) {
	if result, ok := data.(agent.EditResult); ok {
		writeProgress(w, "Edit: %s\n", result.Path)
	}
}

// writeCommitEvent prints the delivery commit hash.
func writeCommitEvent(w progressWriter, data any) {
	if commit, ok := data.(agent.CommitResult); ok {
		writeProgress(w, "Commit: %s\n", commit.Hash)
	}
}

// writeRefusedEvent prints why the harness refused an action.
func writeRefusedEvent(w progressWriter, data any) {
	if message, ok := data.(string); ok {
		writeProgress(w, "Refused: %s\n", message)
	}
}

// writeModelEvent prints a model call only when it is slow enough to explain a
// stall; routine calls stay quiet.
func writeModelEvent(w progressWriter, data any) {
	call, ok := data.(agent.ModelCall)
	if !ok || call.Duration < slowModelCall {
		return
	}
	line := fmt.Sprintf("Model: %s took %s", call.Stage, call.Duration.Round(time.Second))
	if call.Err != "" {
		line += fmt.Sprintf(" (error: %s)", call.Err)
	}
	writeProgress(w, "%s\n", line)
}

// slowModelCall is the wall time above which text mode reports a model call.
// Routine calls stay quiet so the progress stream stays readable.
const slowModelCall = 5 * time.Second

// writeProgress writes best-effort progress. A write failure is not fatal:
// the authoritative report is written to stdout and checked separately.
func writeProgress(w progressWriter, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return
	}
}

// printFeatureReport writes the measured report to out and failure output to
// errOut.
func printFeatureReport(out, errOut io.Writer, report *agent.FeatureReport, runErr error) error {
	if report == nil {
		return nil
	}
	var problems []error
	if _, err := fmt.Fprint(out, report.Summary()); err != nil {
		problems = append(problems, err)
	}
	if runErr != nil {
		if _, err := fmt.Fprintf(errOut, "\nError: %v\n", runErr); err != nil {
			problems = append(problems, err)
		}
		if report.TestOutput != "" {
			if _, err := fmt.Fprintf(errOut, "\nTest output:\n%s\n", report.TestOutput); err != nil {
				problems = append(problems, err)
			}
		}
	}
	return errors.Join(problems...)
}
