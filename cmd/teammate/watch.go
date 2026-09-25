package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/parser"
	"github.com/yozhni/teammate/internal/watcher"
)

func createWatchCmd() *cobra.Command {
	var debounce time.Duration

	cmd := &cobra.Command{
		Use:   "watch [path]",
		Short: "Watch for file changes and re-index automatically",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWatch(cmd, args, debounce)
		},
	}

	cmd.Flags().DurationVar(&debounce, "debounce", 500*time.Millisecond, "debounce duration for file changes")

	return cmd
}

func runWatch(cmd *cobra.Command, args []string, debounce time.Duration) error {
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
	cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)

	lock, err := index.AcquireWriterLock(cfg.Indexing.IndexPath)
	if err != nil {
		return fmt.Errorf("acquire index lock: %w", err)
	}
	defer releaseWriterLock(lock)

	idx, err := index.CreateIndexer(cfg)
	if err != nil {
		return fmt.Errorf("create indexer: %w", err)
	}
	defer func() {
		if closeErr := idx.Close(); closeErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: close indexer: %v\n", closeErr)
		}
	}()

	fmt.Fprintf(os.Stderr, "Watching %s (debounce: %s)...\n", absRoot, debounce)

	w, err := watcher.CreateWatcher(absRoot, debounce, cfg.Indexing.ExcludeDirs)
	if err != nil {
		return fmt.Errorf("create watcher: %w", err)
	}

	return w.Watch(cmd.Context(), func(path string) {
		fmt.Fprintf(os.Stderr, "Change detected: %s\n", path)
		fmt.Fprintf(os.Stderr, "Re-indexing %s...\n", path)
		if err := idx.IndexFile(cmd.Context(), path); err != nil {
			fmt.Fprintf(os.Stderr, "Error re-indexing %s: %v\n", path, err)
			return
		}
		// Persist so other processes (search/query/graph) see the change.
		if err := idx.Save(); err != nil {
			fmt.Fprintf(os.Stderr, "Error saving index after %s: %v\n", path, err)
			return
		}
		fmt.Fprintf(os.Stderr, "Re-indexed %s\n", path)
	})
}
