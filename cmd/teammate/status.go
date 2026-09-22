package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
)

func createStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status [path]",
		Short: "Show index and configuration status",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) > 0 {
				root = args[0]
			}

			cfg, absRoot, err := loadStatusConfig(root)
			if err != nil {
				return err
			}

			printConfigStatus(cfg, absRoot)

			fullIndexPath := filepath.Join(absRoot, cfg.Indexing.IndexPath)
			fmt.Printf("  Index path: %s\n", fullIndexPath)

			if !indexExists(fullIndexPath) {
				fmt.Println("\nIndex: not found (run 'teammate index' first)")
				return nil
			}

			cfg.Indexing.IndexPath = fullIndexPath
			return printIndexStatus(cfg)
		},
	}
}

func loadStatusConfig(root string) (*config.Config, string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, "", fmt.Errorf("load config: %w", err)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		absRoot = root
	}
	return cfg, absRoot, nil
}

func printConfigStatus(cfg *config.Config, absRoot string) {
	fmt.Println("Configuration:")
	configPath := config.FindConfigFile(absRoot)
	if configPath != "" {
		fmt.Printf("  Config file: %s\n", configPath)
	} else {
		fmt.Println("  Config file: using defaults")
	}
	fmt.Printf("  Model: %s\n", cfg.LLM.Model)
	fmt.Printf("  Ollama URL: %s\n", cfg.LLM.OllamaURL)
}

func indexExists(indexPath string) bool {
	_, err := os.Stat(filepath.Join(indexPath, "vector"))
	return !os.IsNotExist(err)
}

func printIndexStatus(cfg *config.Config) error {
	idx, cleanup, err := openReadIndexer(cfg)
	if err != nil {
		return fmt.Errorf("create indexer: %w", err)
	}
	defer cleanup()
	defer index.CloseIndex(idx)

	if err := idx.Load(); err != nil {
		fmt.Printf("\nIndex: error loading (%v)\n", err)
		return nil
	}

	stats, err := idx.GraphQuery().GetStats()
	if err != nil {
		fmt.Printf("\nIndex: error reading stats (%v)\n", err)
		return nil
	}

	fmt.Println("\nIndex:")
	fmt.Printf("  Graph nodes: %d\n", stats.NodeCount)
	fmt.Printf("  Graph edges: %d\n", stats.EdgeCount)
	fmt.Printf("  Packages: %d\n", stats.PackageCount)
	return nil
}
