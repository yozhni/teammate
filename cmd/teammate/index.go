package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/parser"
)

func resolveIndexPath(root string, withBackup bool) (string, *config.Config, error) {
	cleanPath, err := parser.ValidatePath(root)
	if err != nil {
		return "", nil, fmt.Errorf("invalid path: %w", err)
	}

	cfg, err := loadConfig()
	if err != nil {
		return "", nil, fmt.Errorf("load config: %w", err)
	}

	absRoot, err := filepath.Abs(cleanPath)
	if err != nil {
		return "", nil, fmt.Errorf("resolve path: %w", err)
	}

	cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)
	if withBackup {
		cfg.Indexing.BackupPath = filepath.Join(absRoot, cfg.Indexing.BackupPath)
	}
	return absRoot, cfg, nil
}

func runIndexProject(ctx context.Context, idx *index.Indexer, absRoot string) error {
	fmt.Fprintf(os.Stderr, "Indexing %s...\n", absRoot)

	stats, err := idx.IndexProject(ctx, absRoot)
	if err != nil {
		return fmt.Errorf("index project: %w", err)
	}

	if err := idx.Save(); err != nil {
		return fmt.Errorf("save index: %w", err)
	}

	printIndexStats(stats)
	return nil
}

func printIndexStats(stats *index.IndexStats) {
	fmt.Fprintf(os.Stderr, "Indexed %d files, %d chunks in %s\n",
		stats.Files, stats.Chunks, stats.Duration.Round(1e6))

	if len(stats.Errors) > 0 {
		fmt.Fprintf(os.Stderr, "Warnings: %d files had errors\n", len(stats.Errors))
		for _, e := range stats.Errors {
			fmt.Fprintf(os.Stderr, "  %s\n", e)
		}
	}
}

func createIndexCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "index [path]",
		Short: "Index a project for search and graph queries",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) > 0 {
				root = args[0]
			}

			absRoot, cfg, err := resolveIndexPath(root, true)
			if err != nil {
				return err
			}

			lock, err := index.AcquireWriterLock(cfg.Indexing.IndexPath)
			if err != nil {
				return fmt.Errorf("acquire index lock: %w", err)
			}
			defer releaseWriterLock(lock)

			idx, err := index.CreateIndexer(cfg)
			if err != nil {
				return fmt.Errorf("create indexer: %w", err)
			}
			defer index.CloseIndex(idx)

			return runIndexProject(cmd.Context(), idx, absRoot)
		},
	}
}
