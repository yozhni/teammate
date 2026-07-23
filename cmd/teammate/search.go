package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
)

func newSearchCmd() *cobra.Command {
	var topK int

	cmd := &cobra.Command{
		Use:   "search <query> [path]",
		Short: "Search indexed code by natural language",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := args[0]
			root := "."
			if len(args) > 1 {
				root = args[1]
			}

			cfg, err := loadConfig()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			config.ResolveDefaults(cfg)
			absRoot, _ := filepath.Abs(root)
			cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)

			idx, err := index.NewIndexer(cfg)
			if err != nil {
				return fmt.Errorf("create indexer: %w", err)
			}
			defer idx.Close()

			if err := idx.Load(); err != nil {
				return fmt.Errorf("load index (run 'teammate index' first): %w", err)
			}

			results, err := idx.Search(cmd.Context(), query, topK)
			if err != nil {
				return fmt.Errorf("search: %w", err)
			}

			if len(results) == 0 {
				fmt.Fprintln(os.Stderr, "No results found.")
				return nil
			}

			fmt.Fprintf(os.Stderr, "Found %d results:\n\n", len(results))

			for i, r := range results {
				fmt.Printf("%d. %s (score: %.4f)\n", i+1, r.FilePath, r.Score)
				fmt.Printf("   [%s] %s (lines %d-%d)\n",
					r.ChunkType, r.ChunkName, r.LineStart, r.LineEnd)
				if r.Snippet != "" {
					snippet := r.Snippet
					if len(snippet) > 200 {
						snippet = snippet[:200] + "..."
					}
					fmt.Printf("   %s\n", snippet)
				}
				fmt.Println()
			}

			return nil
		},
	}

	cmd.Flags().IntVar(&topK, "top-k", 10, "number of results to return")

	return cmd
}
