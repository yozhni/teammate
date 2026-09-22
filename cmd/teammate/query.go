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
			root := "."
			if len(args) > 1 {
				root = args[1]
			}
			return runQuery(cmd, root, args[0], prompt, useAgent)
		},
	}

	cmd.Flags().IntVar(&topK, "top-k", 8, "number of code chunks to include")
	cmd.Flags().StringVar(&prompt, "prompt", "code_explain", "prompt template name")
	cmd.Flags().BoolVar(&useAgent, "agent", false, "use multi-step agent instead of single-turn")

	return cmd
}

// runQuery executes a single query or agent run and prints the answer.
func runQuery(cmd *cobra.Command, root, question, prompt string, useAgent bool) error {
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

	r, err := router.CreateRouter(cfg, idx, idx.StackPath())
	if err != nil {
		return fmt.Errorf("create router: %w", err)
	}

	fmt.Fprintln(os.Stderr, "Response:")
	result, err := routeQuery(cmd, r, question, prompt, useAgent)
	if err != nil {
		return fmt.Errorf("query failed: %w", err)
	}

	fmt.Println()
	if result.TokensUsed > 0 {
		fmt.Fprintf(os.Stderr, "\nTokens used: %d\n", result.TokensUsed)
	}
	return nil
}

// routeQuery dispatches to the agent or single-turn streaming path.
func routeQuery(cmd *cobra.Command, r *router.Router, question, prompt string, useAgent bool) (*router.RouteResult, error) {
	if useAgent {
		return r.RouteAgent(cmd.Context(), question)
	}
	return r.RouteStream(cmd.Context(), question, prompt, func(s string) bool {
		fmt.Print(s)
		return true
	})
}
