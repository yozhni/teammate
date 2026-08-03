package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/yozhni/teammate/internal/config"
)

// resolveConfigPaths resolves the index and backup paths in cfg to absolute paths.
func resolveConfigPaths(cfg *config.Config) error {
	root, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve path: %w", err)
	}
	cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)
	cfg.Indexing.BackupPath = filepath.Join(absRoot, cfg.Indexing.BackupPath)
	return nil
}
