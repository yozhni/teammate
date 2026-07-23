package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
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

			root, _ := os.Getwd()
			indexPath, backupPath := resolveIndexPath(cfg, root)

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

				fmt.Fprintf(os.Stderr, "  %s  %s%s\n", b, formatSize(size), suffix)
			}

			return nil
		},
	}
}

func formatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)

	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.1f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.1f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.1f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
