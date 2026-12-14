package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/mcp"
)

func createServeCmd() *cobra.Command {
	var transport string
	var addr string
	var allowEdits bool

	cmd := &cobra.Command{
		Use:   "serve [path]",
		Short: "Start MCP server for LLM integration",
		Long: `Start an MCP server that exposes search, graph, and project data to LLM applications.

Write tools (write_file, apply_patch, run_tests) are registered only when
agent.edits is allow, or when --allow-edits is passed with agent.edits: ask.
An MCP client cannot request writes at runtime, and agent.edits: deny always
stays read-only.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := "."
			if len(args) > 0 {
				root = args[0]
			}

			cfg, err := loadServeConfig(root)
			if err != nil {
				return err
			}

			// Use config values as defaults; flags override if explicitly set.
			if !cmd.Flags().Changed("transport") {
				transport = cfg.MCP.Transport
			}
			if !cmd.Flags().Changed("addr") {
				addr = cfg.MCP.Addr()
			}

			policy, err := mcp.WritePolicyFor(root, cfg.Agent, allowEdits)
			if err != nil {
				return err
			}
			policy.MaxFileSize = cfg.Parser.MaxFileSize

			readyIdx := mcp.CreateReadyIndexer()
			loadedIdx := startBackgroundIndexLoad(cfg, readyIdx)

			return startTransport(transport, addr, readyIdx, loadedIdx, cfg.Parser.MaxFileSize, policy)
		},
	}

	cmd.Flags().StringVar(&transport, "transport", "stdio", "Transport type: stdio or http")
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:8787", "Listen address for HTTP transport")
	cmd.Flags().BoolVar(&allowEdits, "allow-edits", false, "expose write_file, apply_patch and run_tests when agent.edits is ask")

	return cmd
}

func loadServeConfig(root string) (*config.Config, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root path: %w", err)
	}
	cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)
	cfg.Indexing.BackupPath = filepath.Join(absRoot, cfg.Indexing.BackupPath)
	return cfg, nil
}

func startBackgroundIndexLoad(cfg *config.Config, readyIdx *mcp.ReadyIndexer) *index.Indexer {
	var loadedIdx *index.Indexer

	go func() {
		fmt.Fprintf(os.Stderr, "Loading index from %s...\n", cfg.Indexing.IndexPath)

		idx, err := index.CreateIndexer(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: create indexer: %v\n", err)
			return
		}

		fmt.Fprintf(os.Stderr, "Loading index data...\n")

		if err := idx.Load(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: load index (run 'teammate index' first): %v\n", err)
			index.CloseIndex(idx)
			return
		}

		fmt.Fprintf(os.Stderr, "Index loaded. Ready for connections.\n")
		loadedIdx = idx
		readyIdx.Set(idx)
	}()

	return loadedIdx
}

func startTransport(transport, addr string, readyIdx *mcp.ReadyIndexer, loadedIdx *index.Indexer, maxFileSize int, policy mcp.WritePolicy) error {
	fmt.Fprintf(os.Stderr, "Starting MCP server (%s transport)...\n", transport)
	if policy.Enabled {
		fmt.Fprintf(os.Stderr, "Write tools enabled: write_file, apply_patch, run_tests (root %s)\n", policy.Root)
	}

	var serveErr error
	switch transport {
	case "http":
		fmt.Fprintf(os.Stderr, "Listening on %s\n", addr)
		serveErr = mcp.ServeHTTP(readyIdx, addr, maxFileSize, policy)
	default:
		serveErr = mcp.ServeStdioLazy(readyIdx, maxFileSize, policy)
	}

	if loadedIdx != nil {
		index.CloseIndex(loadedIdx)
	}

	return serveErr
}
