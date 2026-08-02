package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/index"
)

func createSearchCmd() *cobra.Command {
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

			idx, err := loadSearchIndexer(root)
			if err != nil {
				return err
			}
			defer index.CloseIndex(idx)

			if err := idx.Load(); err != nil {
				return fmt.Errorf("load index (run 'teammate index' first): %w", err)
			}

			return runSearch(cmd.Context(), idx, query, topK)
		},
	}

	cmd.Flags().IntVar(&topK, "top-k", 10, "number of results to return")

	return cmd
}

func loadSearchIndexer(root string) (*index.Indexer, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}
	cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)

	idx, err := index.CreateIndexer(cfg)
	if err != nil {
		return nil, fmt.Errorf("create indexer: %w", err)
	}
	return idx, nil
}

func runSearch(ctx context.Context, idx *index.Indexer, query string, topK int) error {
	results, err := idx.Search(ctx, query, topK)
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}

	if len(results) == 0 {
		fmt.Fprintln(os.Stderr, "No results found.")
		return nil
	}

	fmt.Fprintf(os.Stderr, "Found %d results:\n\n", len(results))
	printSearchResults(results)
	return nil
}

func printSearchResults(results []index.Result) {
	for i, r := range results {
		fmt.Printf("%d. %s (score: %.4f)\n", i+1, r.FilePath, r.Score)
		fmt.Printf("   [%s] %s (lines %d-%d)\n",
			r.ChunkType, r.ChunkName, r.LineStart, r.LineEnd)
		if r.Snippet != "" {
			fmt.Printf("   %s\n", truncateSnippet(r.Snippet, 200))
		}
		fmt.Println()
	}
}

func truncateSnippet(snippet string, maxLen int) string {
	if len(snippet) > maxLen {
		return snippet[:maxLen] + "..."
	}
	return snippet
}
