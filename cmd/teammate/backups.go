package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/index"
)

func createBackupsCmd() *cobra.Command {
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
			if err := resolveConfigPaths(cfg); err != nil {
				return err
			}

			bm := index.CreateBackupManager(cfg.Indexing.IndexPath, cfg.Indexing.BackupPath, cfg.Indexing.MaxBackups, cfg.Indexing.BackupVersion, cfg.Parser.MaxFileSize)

			summaries, err := listBackupSummaries(bm, cfg.Indexing.BackupPath)
			if err != nil {
				return fmt.Errorf("list backups: %w", err)
			}

			if len(summaries) == 0 {
				fmt.Fprintln(os.Stderr, "No backups found.")
				return nil
			}

			fmt.Fprintln(os.Stderr, "Available backups:")
			for _, s := range summaries {
				suffix := ""
				if s.isLatest {
					suffix = " (latest)"
				}
				fmt.Fprintf(os.Stderr, "  %s  %d bytes%s\n", s.name, s.size, suffix)
			}

			return nil
		},
	}
}

type backupSummary struct {
	name     string
	size     int64
	isLatest bool
}

// listBackupSummaries returns size and recency info for every available backup.
func listBackupSummaries(bm *index.BackupManager, backupPath string) ([]backupSummary, error) {
	backups, err := bm.ListBackups()
	if err != nil {
		return nil, err
	}
	if len(backups) == 0 {
		return nil, nil
	}

	latest, err := bm.LatestBackup()
	if err != nil {
		return nil, err
	}

	summaries := make([]backupSummary, 0, len(backups))
	for _, b := range backups {
		fullPath := filepath.Join(backupPath, b)
		size, err := bm.BackupSize(fullPath)
		if err != nil {
			size = 0
		}
		summaries = append(summaries, backupSummary{name: b, size: size, isLatest: fullPath == latest})
	}
	return summaries, nil
}
