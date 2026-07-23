package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
)

func newBackupsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "backups",
		Short: "List available backups",
		Long:  "List all available backups with their sizes.",
		Args:  cobra.NoArgs,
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

			backups, err := bm.ListBackups()
			if err != nil {
				return fmt.Errorf("list backups: %w", err)
			}

			if len(backups) == 0 {
				fmt.Fprintln(os.Stderr, "No backups found.")
				return nil
			}

			latest, _ := bm.LatestBackup()

			fmt.Fprintln(os.Stderr, "Available backups:")
			for _, b := range backups {
				fullPath := filepath.Join(backupPath, b)
				size, err := bm.BackupSize(fullPath)
				if err != nil {
					size = 0
				}

				suffix := ""
				if fullPath == latest {
					suffix = " (latest)"
				}

				fmt.Fprintf(os.Stderr, "  %s  %d bytes%s\n", b, size, suffix)
			}

			return nil
		},
	}
}
