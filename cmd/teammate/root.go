package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
)

var cfgFile string

func createRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "teammate",
		Short:         "Local-first autonomous code companion",
		Long:          "TeamMate is a local-first code companion that understands your project's architecture.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: auto-discover)")

	cmd.AddCommand(
		createIndexCmd(),
		createSearchCmd(),
		createGraphCmd(),
		createStatusCmd(),
		createWatchCmd(),
		createRestoreCmd(),
		createBackupsCmd(),
		createServeCmd(),
		createMCPConfigCmd(),
		createQueryCmd(),
		createCheckCmd(),
		createFeatureCmd(),
		createEditsCmd(),
		createAuthCmd(),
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

// releaseWriterLock releases an index writer lock, warning on error.
func releaseWriterLock(lock *index.WriterLock) {
	if err := lock.Release(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: release index lock: %v\n", err)
	}
}
