package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/parser"
)

func newIndexCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "index [path]",
		Short: "Index a project for search and graph queries",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) > 0 {
				root = args[0]
			}

			cleanPath, err := parser.ValidatePath(root)
			if err != nil {
				return fmt.Errorf("invalid path: %w", err)
			}

			cfg, err := loadConfig()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			absRoot, err := filepath.Abs(cleanPath)
			if err != nil {
				return fmt.Errorf("resolve path: %w", err)
			}

			config.ResolveDefaults(cfg)
			cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)
			cfg.Indexing.BackupPath = filepath.Join(absRoot, cfg.Indexing.BackupPath)

			idx, err := index.NewIndexer(cfg)
			if err != nil {
				return fmt.Errorf("create indexer: %w", err)
			}
			defer idx.Close()

			fmt.Fprintf(os.Stderr, "Indexing %s...\n", absRoot)

			stats, err := idx.IndexProject(cmd.Context(), absRoot)
			if err != nil {
				return fmt.Errorf("index project: %w", err)
			}

			if err := idx.Save(); err != nil {
				return fmt.Errorf("save index: %w", err)
			}

			fmt.Fprintf(os.Stderr, "Indexed %d files, %d chunks in %s\n",
				stats.Files, stats.Chunks, stats.Duration.Round(1e6))

			if len(stats.Errors) > 0 {
				fmt.Fprintf(os.Stderr, "Warnings: %d files had errors\n", len(stats.Errors))
				for _, e := range stats.Errors {
					fmt.Fprintf(os.Stderr, "  %s\n", e)
				}
			}

			return nil
		},
	}
}
