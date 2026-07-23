package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
)

func newRestoreCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restore [timestamp]",
		Short: "Restore index from a backup",
		Long:  "Restore the index from a backup. If no timestamp is given, restores the latest backup.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			config.ResolveDefaults(cfg)
			root, _ := os.Getwd()
			absRoot, _ := filepath.Abs(root)
			indexPath := filepath.Join(absRoot, cfg.Indexing.IndexPath)
			backupPath := filepath.Join(absRoot, cfg.Indexing.BackupPath)

			bm := index.NewBackupManager(indexPath, backupPath, cfg.Indexing.MaxBackups)

			var backupDir string
			if len(args) == 0 {
				backupDir, err = bm.LatestBackup()
				if err != nil {
					return fmt.Errorf("find latest backup: %w", err)
				}
			} else {
				backupDir = args[0]
				if _, err := os.Stat(backupDir); os.IsNotExist(err) {
					return fmt.Errorf("backup not found: %s", backupDir)
				}
			}

			if err := bm.Restore(backupDir); err != nil {
				return fmt.Errorf("restore: %w", err)
			}

			fmt.Fprintf(os.Stderr, "Restored from: %s\n", backupDir)
			return nil
		},
	}
}
