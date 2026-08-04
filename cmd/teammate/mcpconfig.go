package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func createMCPConfigCmd() *cobra.Command {
	var addr string
	var outDir string

	cmd := &cobra.Command{
		Use:   "mcp-config",
		Short: "Generate MCP config files for AI assistants",
		Long:  "Generate .cursor/mcp.json, .codex/config.json, and .windsurf/config.json for the given address.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}

			// Use config value as default; flag overrides if explicitly set.
			if !cmd.Flags().Changed("addr") {
				addr = cfg.MCP.Addr()
			}

			return generateMCPConfigs(addr, outDir)
		},
	}

	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:8787", "MCP server address (host:port)")
	cmd.Flags().StringVar(&outDir, "out", ".", "Output directory (project root)")

	return cmd
}

func generateMCPConfigs(addr, outDir string) error {
	url := "http://" + addr + "/mcp"

	// Cursor format
	cursorConfig := map[string]any{
		"mcpServers": map[string]any{
			"teammate": map[string]any{
				"url": url,
			},
		},
	}

	// Codex format (same as Cursor)
	codexConfig := map[string]any{
		"mcpServers": map[string]any{
			"teammate": map[string]any{
				"url": url,
			},
		},
	}

	// Windsurf format (different structure)
	windsurfConfig := map[string]any{
		"mcpServers": map[string]any{
			"servers": []map[string]any{
				{
					"name":      "teammate",
					"serverUrl": url,
				},
			},
		},
	}

	configs := []struct {
		dir     string
		file    string
		content map[string]any
	}{
		{".cursor", "mcp.json", cursorConfig},
		{".codex", "config.json", codexConfig},
		{".windsurf", "config.json", windsurfConfig},
	}

	for _, c := range configs {
		dir := filepath.Join(outDir, c.dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", c.dir, err)
		}

		path := filepath.Join(dir, c.file)
		data, err := json.MarshalIndent(c.content, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal %s: %w", c.file, err)
		}

		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}

		fmt.Fprintf(os.Stderr, "Wrote %s\n", path)
	}

	fmt.Fprintf(os.Stderr, "Generated configs for %s\n", url)
	return nil
}
