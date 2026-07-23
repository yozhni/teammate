package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
)

var cfgFile string

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "teammate",
		Short: "Local-first autonomous code companion",
		Long:  "TeamMate is a local-first code companion that understands your project's architecture.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: auto-discover)")

	cmd.AddCommand(
		newIndexCmd(),
		newSearchCmd(),
		newGraphCmd(),
		newStatusCmd(),
		newWatchCmd(),
		newRestoreCmd(),
		newBackupsCmd(),
	)

	return cmd
}

func loadConfig() (*config.Config, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("get working directory: %w", err)
	}

	path := cfgFile
	if path == "" {
		path = config.FindConfigFile(root)
	}

	return config.Load(path)
}

func resolveIndexPath(cfg *config.Config, root string) (string, string) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		absRoot = root
	}

	indexPath := cfg.Indexing.IndexPath
	if indexPath == "" {
		indexPath = ".teammate/index"
	}
	fullIndexPath := filepath.Join(absRoot, indexPath)

	backupPath := cfg.Indexing.BackupPath
	if backupPath == "" {
		backupPath = ".teammate/backups"
	}
	fullBackupPath := filepath.Join(absRoot, backupPath)

	return fullIndexPath, fullBackupPath
}
