package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/index"
)

func createRestoreCmd() *cobra.Command {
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
			if err := resolveConfigPaths(cfg); err != nil {
				return err
			}

			lock, err := index.AcquireWriterLock(cfg.Indexing.IndexPath)
			if err != nil {
				return fmt.Errorf("acquire index lock: %w", err)
			}
			defer releaseWriterLock(lock)

			bm := index.CreateBackupManager(cfg.Indexing.IndexPath, cfg.Indexing.BackupPath, cfg.Indexing.MaxBackups, cfg.Indexing.BackupVersion, cfg.Parser.MaxFileSize)

			backupDir, err := resolveBackupDir(bm, args)
			if err != nil {
				return err
			}

			if err := bm.Restore(backupDir); err != nil {
				return fmt.Errorf("restore: %w", err)
			}

			fmt.Fprintf(os.Stderr, "Restored from: %s\n", backupDir)
			return nil
		},
	}
}

// resolveBackupDir returns the backup directory for the given args, resolving
// the latest backup when no timestamp argument is provided.
func resolveBackupDir(bm *index.BackupManager, args []string) (string, error) {
	if len(args) == 0 {
		latest, err := bm.LatestBackup()
		if err != nil {
			return "", fmt.Errorf("find latest backup: %w", err)
		}
		return latest, nil
	}

	backupDir := args[0]
	if _, err := os.Stat(backupDir); os.IsNotExist(err) {
		return "", fmt.Errorf("backup not found: %s", backupDir)
	}
	return backupDir, nil
}
