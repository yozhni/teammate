package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/index"
)

func newGraphCmd() *cobra.Command {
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

			cfg, err := loadConfig()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			config.ResolveDefaults(cfg)
			absRoot, _ := filepath.Abs(root)
			cfg.Indexing.IndexPath = filepath.Join(absRoot, cfg.Indexing.IndexPath)

			idx, err := index.NewIndexer(cfg)
			if err != nil {
				return fmt.Errorf("create indexer: %w", err)
			}
			defer idx.Close()

			if err := idx.Load(); err != nil {
				return fmt.Errorf("load index (run 'teammate index' first): %w", err)
			}

			gq := idx.GraphQuery()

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
				fmt.Printf("%s [%s] %s:%d-%d\n",
					node.Name, node.Kind, node.FilePath, node.StartLine, node.EndLine)

				if callers {
					callResults, err := gq.FindCallers(node.ID)
					if err != nil {
						return fmt.Errorf("find callers: %w", err)
					}
					if len(callResults) > 0 {
						fmt.Printf("  Called by:\n")
						for _, cr := range callResults {
							fmt.Printf("    %s at %s\n", cr.Caller.Name, cr.CallSite)
						}
					}
				}

				if callees {
					calleeResults, err := gq.FindCallees(node.ID)
					if err != nil {
						return fmt.Errorf("find callees: %w", err)
					}
					if len(calleeResults) > 0 {
						fmt.Printf("  Calls:\n")
						for _, cr := range calleeResults {
							fmt.Printf("    %s at %s\n", cr.Callee.Name, cr.CallSite)
						}
					}
				}

				if implementations {
					implResults, err := gq.FindImplementations(node.ID)
					if err != nil {
						return fmt.Errorf("find implementations: %w", err)
					}
					if len(implResults) > 0 {
						fmt.Printf("  Implements:\n")
						for _, ir := range implResults {
							fmt.Printf("    %s\n", ir.Implementor.Name)
						}
					}
				}

				fmt.Println()
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&callers, "callers", false, "show who calls this function")
	cmd.Flags().BoolVar(&callees, "callees", false, "show what this function calls")
	cmd.Flags().BoolVar(&implementations, "implementations", false, "show interface implementations")

	return cmd
}
