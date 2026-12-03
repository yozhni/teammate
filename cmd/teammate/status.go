package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
)

// statusConfig is the configuration section of `teammate status --json`.
type statusConfig struct {
	Path  string `json:"path"`
	Model string `json:"model"`
}

// statusReport is the machine-readable form of `teammate status --json`. It is
// deliberately cheap: it never opens the index, because the editor runs it on
// every save.
type statusReport struct {
	Config statusConfig    `json:"config"`
	Index  index.Freshness `json:"index"`
}

func createStatusCmd() *cobra.Command {
	var outputJSON bool

	cmd := &cobra.Command{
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

			fresh, err := index.CheckFreshness(cfg, absRoot)
			if err != nil {
				return fmt.Errorf("check index freshness: %w", err)
			}

			if outputJSON {
				return printStatusJSON(cmd.OutOrStdout(), statusReport{
					Config: statusConfig{
						Path:  config.FindConfigFile(absRoot),
						Model: cfg.LLM.Model,
					},
					Index: fresh,
				})
			}

			printConfigStatus(cfg, absRoot)
			fmt.Printf("  Index path: %s\n", fresh.IndexPath)

			if !fresh.Exists {
				fmt.Println("\nIndex: not found (run 'teammate index' first)")
				return nil
			}

			printFreshnessStatus(fresh)
			cfg.Indexing.IndexPath = fresh.IndexPath
			return printIndexStatus(cfg)
		},
	}

	cmd.Flags().BoolVar(&outputJSON, "json", false, "output as JSON")

	return cmd
}

// printStatusJSON writes the report as indented JSON.
func printStatusJSON(w io.Writer, report statusReport) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("encode status: %w", err)
	}
	return nil
}

// printFreshnessStatus prints whether the index is older than the sources.
func printFreshnessStatus(fresh index.Freshness) {
	if !fresh.Stale {
		fmt.Println("  Status: fresh")
		return
	}
	fmt.Printf(
		"  Status: stale (newest source %s is newer than index %s)\n",
		fresh.NewestSrc.Format(time.RFC3339),
		fresh.IndexedAt.Format(time.RFC3339),
	)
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
