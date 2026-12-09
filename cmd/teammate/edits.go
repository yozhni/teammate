package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/yozhni/teammate/internal/agent"
)

//nolint:gocognit // three flat cobra commands.
func createEditsCmd() *cobra.Command {
	var worktree string

	cmd := &cobra.Command{
		Use:   "edits",
		Short: "List or restore agent edits recorded before each write",
		Long: `List and restore snapshots written before every agent edit.

Snapshots live in <worktree>/.teammate/edits. Run this command from the feature
worktree, or pass --worktree, so a restore targets the same files the agent
changed.`,
	}
	cmd.PersistentFlags().StringVar(&worktree, "worktree", "", "worktree root (default current directory)")

	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List edit snapshots, newest first",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := snapshotStore(worktree)
			if err != nil {
				return err
			}
			manifests, err := store.List()
			if err != nil {
				return err
			}
			if len(manifests) == 0 {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "No edit snapshots.")
				return err
			}
			for _, manifest := range manifests {
				paths := make([]string, 0, len(manifest.Files))
				for _, file := range manifest.Files {
					paths = append(paths, file.Path)
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %s\n",
					manifest.ID, manifest.CreatedAt, strings.Join(paths, ", ")); err != nil {
					return err
				}
			}
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "restore [snapshot-id]",
		Short: "Restore the files recorded in one snapshot",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := snapshotStore(worktree)
			if err != nil {
				return err
			}
			if err := store.Restore(args[0]); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Restored snapshot %s\n", args[0])
			return err
		},
	})

	return cmd
}

// snapshotStore opens the store for the requested worktree.
func snapshotStore(worktree string) (*agent.SnapshotStore, error) {
	root := worktree
	if root == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("get working directory: %w", err)
		}
		root = cwd
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve worktree: %w", err)
	}
	store, err := agent.NewSnapshotStore(root)
	if err != nil {
		return nil, fmt.Errorf("open snapshots: %w", err)
	}
	return store, nil
}
