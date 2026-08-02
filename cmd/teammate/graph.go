package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

type graphQuerier interface {
	SearchNodes(query string) ([]*graph.Node, error)
	FindCallers(nodeID int64) ([]*graph.CallerResult, error)
	FindCallees(nodeID int64) ([]*graph.CalleeResult, error)
	FindImplementations(typeID int64) ([]*graph.ImplementorResult, error)
}

func createGraphCmd() *cobra.Command {
	var callers bool
	var callees bool
	var implementations bool

	cmd := &cobra.Command{
		Use:   "graph <name> [path]",
		Short: "Query the dependency graph",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			root := "."
			if len(args) > 1 {
				root = args[1]
			}

			idx, err := loadGraphIndexer(root)
			if err != nil {
				return err
			}
			defer index.CloseIndex(idx)

			if err := idx.Load(); err != nil {
				return fmt.Errorf("load index (run 'teammate index' first): %w", err)
			}

			return queryGraph(idx.GraphQuery(), name, callers, callees, implementations)
		},
	}

	cmd.Flags().BoolVar(&callers, "callers", false, "show who calls this function")
	cmd.Flags().BoolVar(&callees, "callees", false, "show what this function calls")
	cmd.Flags().BoolVar(&implementations, "implementations", false, "show interface implementations")

	return cmd
}

func loadGraphIndexer(root string) (*index.Indexer, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}
	cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)

	idx, err := index.CreateIndexer(cfg)
	if err != nil {
		return nil, fmt.Errorf("create indexer: %w", err)
	}
	return idx, nil
}

func queryGraph(gq graphQuerier, name string, showCallers, showCallees, showImpls bool) error {
	nodes, err := gq.SearchNodes(name)
	if err != nil {
		return fmt.Errorf("search nodes: %w", err)
	}

	if len(nodes) == 0 {
		fmt.Fprintf(os.Stderr, "No functions matching %q found.\n", name)
		return nil
	}

	fmt.Fprintf(os.Stderr, "Found %d matching functions:\n\n", len(nodes))

	for _, node := range nodes {
		printNodeHeader(node)
		if err := printNodeCallers(gq, node.ID, showCallers); err != nil {
			return err
		}
		if err := printNodeCallees(gq, node.ID, showCallees); err != nil {
			return err
		}
		if err := printNodeImplementations(gq, node.ID, showImpls); err != nil {
			return err
		}
		fmt.Println()
	}
	return nil
}

func printNodeHeader(node *graph.Node) {
	fmt.Printf("%s [%s] %s:%d-%d\n", node.Name, node.Kind, node.FilePath, node.StartLine, node.EndLine)
}

func printNodeCallers(gq graphQuerier, nodeID int64, show bool) error {
	if !show {
		return nil
	}
	results, err := gq.FindCallers(nodeID)
	if err != nil {
		return fmt.Errorf("find callers: %w", err)
	}
	if len(results) > 0 {
		fmt.Printf("  Called by:\n")
		for _, cr := range results {
			fmt.Printf("    %s at %s\n", cr.Caller.Name, cr.CallSite)
		}
	}
	return nil
}

func printNodeCallees(gq graphQuerier, nodeID int64, show bool) error {
	if !show {
		return nil
	}
	results, err := gq.FindCallees(nodeID)
	if err != nil {
		return fmt.Errorf("find callees: %w", err)
	}
	if len(results) > 0 {
		fmt.Printf("  Calls:\n")
		for _, cr := range results {
			fmt.Printf("    %s at %s\n", cr.Callee.Name, cr.CallSite)
		}
	}
	return nil
}

func printNodeImplementations(gq graphQuerier, nodeID int64, show bool) error {
	if !show {
		return nil
	}
	results, err := gq.FindImplementations(nodeID)
	if err != nil {
		return fmt.Errorf("find implementations: %w", err)
	}
	if len(results) > 0 {
		fmt.Printf("  Implements:\n")
		for _, ir := range results {
			fmt.Printf("    %s\n", ir.Implementor.Name)
		}
	}
	return nil
}
