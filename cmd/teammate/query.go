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

			idx, err := loadSearchIndexer(root)
			if err != nil {
				return err
			}
			defer index.CloseIndex(idx)

			if err := idx.Load(); err != nil {
				return fmt.Errorf("load index (run 'teammate index' first): %w", err)
			}

			r := router.NewRouter(cfg, idx)

			result, err := r.Route(cmd.Context(), question, prompt)
			if err != nil {
				return fmt.Errorf("query failed: %w", err)
			}

			fmt.Fprintln(os.Stderr, "Response:")
			fmt.Println(result.Response)

			if result.TokensUsed > 0 {
				fmt.Fprintf(os.Stderr, "\nTokens used: %d\n", result.TokensUsed)
			}

			return nil
		},
	}

	cmd.Flags().IntVar(&topK, "top-k", 8, "number of code chunks to include")
	cmd.Flags().StringVar(&prompt, "prompt", "code_explain", "prompt template name")

	return cmd
}
