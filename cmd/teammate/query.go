package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/router"
)

func createQueryCmd() *cobra.Command {
	var topK int
	var prompt string
	var useAgent bool

	cmd := &cobra.Command{
		Use:   "query [question]",
		Short: "Ask a question about your codebase",
		Long:  "Query your indexed codebase using natural language. Requires a running Ollama instance.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			question := args[0]
			root := "."
			if len(args) > 1 {
				root = args[1]
			}

			cfg, err := loadConfig()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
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

			r := router.CreateRouter(cfg, idx, idx.StackPath())

			fmt.Fprintln(os.Stderr, "Response:")
			var result *router.RouteResult
			if useAgent {
				result, err = r.RouteAgent(cmd.Context(), question)
			} else {
				result, err = r.RouteStream(cmd.Context(), question, prompt, func(s string) bool {
					fmt.Print(s)
					return true
				})
			}
			if err != nil {
				return fmt.Errorf("query failed: %w", err)
			}

			fmt.Println()

			if result.TokensUsed > 0 {
				fmt.Fprintf(os.Stderr, "\nTokens used: %d\n", result.TokensUsed)
			}

			return nil
		},
	}

	cmd.Flags().IntVar(&topK, "top-k", 8, "number of code chunks to include")
	cmd.Flags().StringVar(&prompt, "prompt", "code_explain", "prompt template name")
	cmd.Flags().BoolVar(&useAgent, "agent", false, "use multi-step agent instead of single-turn")

	return cmd
}
