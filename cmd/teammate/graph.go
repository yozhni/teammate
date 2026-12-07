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
	FindReferenceTargets(name string) ([]*graph.Node, error)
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

			idx, cleanup, err := loadGraphIndexer(root)
			if err != nil {
				return err
			}
			defer cleanup()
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

func loadGraphIndexer(root string) (*index.Indexer, func(), error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, nil, fmt.Errorf("load config: %w", err)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve path: %w", err)
	}
	cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)

	return openReadIndexer(cfg)
}

func queryGraph(gq graphQuerier, name string, showCallers, showCallees, showImpls bool) error {
	if showCallers {
		return queryGraphCallers(gq, name, showCallees, showImpls)
	}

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

// queryGraphCallers resolves exact and qualified targets with the shared
// reference query, then prints each target's callers once. A qualified call
// such as cmd.execute belongs to the bare execute declaration, so following
// only direct edges would lose it.
func queryGraphCallers(gq graphQuerier, name string, showCallees, showImpls bool) error {
	targets, err := gq.FindReferenceTargets(name)
	if err != nil {
		return fmt.Errorf("find reference targets: %w", err)
	}
	if len(targets) == 0 {
		fmt.Fprintf(os.Stderr, "No functions matching %q found.\n", name)
		return nil
	}

	blocks, err := collectCallerBlocks(gq, targets, showCallees, showImpls)
	if err != nil {
		return err
	}
	if len(blocks) == 0 {
		fmt.Fprintf(os.Stderr, "No callers found for %q.\n", name)
		return nil
	}

	fmt.Fprintf(os.Stderr, "Found %d matching functions:\n\n", len(blocks))
	return printCallerBlocks(gq, blocks, showCallees, showImpls)
}

// callerBlock pairs a resolved target with the callers not shown yet.
type callerBlock struct {
	node    *graph.Node
	callers []*graph.CallerResult
}

// collectCallerBlocks resolves callers for every target and drops call sites
// already printed for an earlier target, so an exact node and a qualified
// reference node cannot repeat a caller.
func collectCallerBlocks(gq graphQuerier, targets []*graph.Node, showCallees, showImpls bool) ([]callerBlock, error) {
	seen := make(map[string]bool)
	var blocks []callerBlock
	for _, node := range targets {
		callers, err := gq.FindCallers(node.ID)
		if err != nil {
			return nil, fmt.Errorf("find callers: %w", err)
		}
		fresh := freshCallers(callers, seen)
		if len(fresh) == 0 && !showCallees && !showImpls {
			continue
		}
		blocks = append(blocks, callerBlock{node: node, callers: fresh})
	}
	return blocks, nil
}

// freshCallers keeps the callers whose call site is not in seen yet and marks
// the kept ones.
func freshCallers(callers []*graph.CallerResult, seen map[string]bool) []*graph.CallerResult {
	var fresh []*graph.CallerResult
	for _, caller := range callers {
		key := fmt.Sprintf("%d|%s", caller.Caller.ID, caller.CallSite)
		if seen[key] {
			continue
		}
		seen[key] = true
		fresh = append(fresh, caller)
	}
	return fresh
}

// printCallerBlocks prints one block per target with its callers, callees and
// implementations.
func printCallerBlocks(gq graphQuerier, blocks []callerBlock, showCallees, showImpls bool) error {
	for _, block := range blocks {
		printNodeHeader(block.node)
		if len(block.callers) > 0 {
			fmt.Printf("  Called by:\n")
			for _, caller := range block.callers {
				fmt.Printf("    %s at %s\n", caller.Caller.Name, caller.CallSite)
			}
		}
		if err := printNodeCallees(gq, block.node.ID, showCallees); err != nil {
			return err
		}
		if err := printNodeImplementations(gq, block.node.ID, showImpls); err != nil {
			return err
		}
		fmt.Println()
	}
	return nil
}

func printNodeHeader(node *graph.Node) {
	fmt.Printf("%s [%s] %s:%d-%d\n", node.Name, node.Kind, node.FilePath, node.StartLine, node.EndLine)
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
