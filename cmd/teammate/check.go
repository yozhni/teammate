package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/memory"
	"github.com/yozhni/teammate/internal/types"
)

func createCheckCmd() *cobra.Command {
	var outputJSON bool

	cmd := &cobra.Command{
		Use:   "check [path]",
		Short: "Detect stale docs, dead references, missing tests, and signature mismatches",
		Long:  "Analyze the indexed codebase for staleness issues including dead edges, missing tests, signature mismatches, and documentation inconsistencies.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) > 0 {
				root = args[0]
			}

			idx, cleanup, err := loadSearchIndexer(root)
			if err != nil {
				return err
			}
			defer cleanup()
			defer index.CloseIndex(idx)

			if err := idx.Load(); err != nil {
				return fmt.Errorf("load index (run 'teammate index' first): %w", err)
			}

			cfg, err := loadConfig()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			isTestFile := func(path string) bool {
				return config.IsTestFile(path, cfg)
			}
			analyzer := index.CreateStalenessAnalyzer(idx, isTestFile, cfg.Parser.MaxFileSize)

			report, err := analyzer.Analyze(cmd.Context())
			if err != nil {
				return fmt.Errorf("staleness analysis: %w", err)
			}

			enhanceReportWithLLM(cmd.Context(), cfg, analyzer, report)

			if outputJSON {
				return printCheckJSON(report)
			}
			printCheckReport(report, root)
			return nil
		},
	}

	cmd.Flags().BoolVar(&outputJSON, "json", false, "output as JSON")

	return cmd
}

// enhanceReportWithLLM adds doc consistency checks using the LLM if available.
func enhanceReportWithLLM(ctx context.Context, cfg *config.Config, analyzer *index.StalenessAnalyzer, report *index.StalenessReport) {
	if cfg.LLM.ChatModel == "" {
		return
	}
	caller, err := createLLMCaller(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: doc consistency check skipped: %v\n", err)
		return
	}
	docInconsistencies, docErr := analyzer.CheckDocConsistency(ctx, caller)
	if docErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: doc consistency check failed: %v\n", docErr)
		return
	}
	report.DocInconsistencies = docInconsistencies
	report.Summary = analyzer.BuildSummary(report)
}

func createLLMCaller(cfg *config.Config) (index.LLMCaller, error) {
	client, err := llm.CreateChatClient(cfg, memory.NumCtxForConfig(cfg))
	if err != nil {
		return nil, fmt.Errorf("create chat client: %w", err)
	}
	return &llmCallerAdapter{client: client}, nil
}

type llmCallerAdapter struct {
	client llm.LLMClient
}

// Chat sends messages through the client and returns only the reply text.
func (a *llmCallerAdapter) Chat(ctx context.Context, messages []types.Message) (string, error) {
	resp, err := a.client.Chat(ctx, messages, nil)
	if err != nil {
		return "", err
	}
	return resp.Message.Content, nil
}

func printCheckReport(report *index.StalenessReport, root string) {
	fmt.Fprintf(os.Stderr, "Staleness Report for %s\n\n", root)

	if len(report.DeadEdges) > 0 {
		fmt.Fprintf(os.Stderr, "Dead References (%d):\n", len(report.DeadEdges))
		for _, e := range report.DeadEdges {
			fmt.Fprintf(os.Stderr, "  \u26a0 %s:%d \u2192 edge to node %d (%s)\n",
				e.FilePath, e.LineNumber, e.TargetID, e.Kind)
		}
		fmt.Println()
	}

	if len(report.MissingTests) > 0 {
		fmt.Fprintf(os.Stderr, "Missing Tests (%d):\n", len(report.MissingTests))
		for _, n := range report.MissingTests {
			fmt.Fprintf(os.Stderr, "  \u26a0 %s.%s (%s:%d) \u2014 no test found\n",
				n.Package, n.Name, n.FilePath, n.StartLine)
		}
		fmt.Println()
	}

	if len(report.SignatureMismatches) > 0 {
		fmt.Fprintf(os.Stderr, "Signature Mismatches (%d):\n", len(report.SignatureMismatches))
		for _, m := range report.SignatureMismatches {
			fmt.Fprintf(os.Stderr, "  \u26a0 %s at %s:%d \u2014 expected %q, got %q\n",
				m.Node.Name, m.FilePath, m.LineStart, m.Expected, m.Actual)
		}
		fmt.Println()
	}

	if len(report.DocInconsistencies) > 0 {
		fmt.Fprintf(os.Stderr, "Doc Inconsistencies (%d):\n", len(report.DocInconsistencies))
		for _, d := range report.DocInconsistencies {
			fmt.Fprintf(os.Stderr, "  \u26a0 %s references %s \u2014 %s\n",
				d.DocPath, d.CodeReference, d.Explanation)
		}
		fmt.Println()
	}

	fmt.Fprintf(os.Stderr, "Summary: %s\n", report.Summary)
}

func printCheckJSON(report *index.StalenessReport) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}
