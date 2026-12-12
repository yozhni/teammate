package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/agent"
)

// TestTextObserverShowsRefusalsAndStalls verifies text mode is not blind to a
// refused action or a slow model call, and stays quiet for a routine call.
func TestTextObserverShowsRefusalsAndStalls(t *testing.T) {
	var buf bytes.Buffer
	observe := textObserver(&buf)
	observe(agent.FeatureEvent{
		Type: agent.EventRefused,
		Data: "edit calc/x.go: file changed since it was read",
	})
	observe(agent.FeatureEvent{
		Type: agent.EventModel,
		Data: agent.ModelCall{Stage: "plan", Duration: 683 * time.Second},
	})
	observe(agent.FeatureEvent{
		Type: agent.EventModel,
		Data: agent.ModelCall{Stage: "next", Duration: 120 * time.Millisecond},
	})
	output := buf.String()
	if !strings.Contains(output, "Refused: edit calc/x.go") {
		t.Fatalf("refusal missing from output:\n%s", output)
	}
	if !strings.Contains(output, "plan took 11m23s") {
		t.Fatalf("stall missing from output:\n%s", output)
	}
	if strings.Contains(output, "120ms") {
		t.Fatalf("routine model call printed:\n%s", output)
	}
}

// TestEditsListAndRestore verifies the snapshot CLI reads and restores the
// worktree it is pointed at.
func TestEditsListAndRestore(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	if err := os.WriteFile(file, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := agent.NewSnapshotStore(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := store.Create([]agent.SnapshotInput{{
		Path: "a.txt", Content: []byte("old\n"), Mode: 0o644, Existed: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	list := createEditsCmd()
	list.SetArgs([]string{"--worktree", root, "list"})
	var listed bytes.Buffer
	list.SetOut(&listed)
	if err := list.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed.String(), manifest.ID) || !strings.Contains(listed.String(), "a.txt") {
		t.Fatalf("list output = %q", listed.String())
	}

	restore := createEditsCmd()
	restore.SetArgs([]string{"--worktree", root, "restore", manifest.ID})
	var restored bytes.Buffer
	restore.SetOut(&restored)
	if err := restore.Execute(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "old\n" {
		t.Fatalf("content = %q, want old", content)
	}
}

// TestFeatureCLI_AskWithoutFlagRefuses verifies the default permission blocks
// before any worktree is created.
func TestFeatureCLI_AskWithoutFlagRefuses(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	cmd := createRootCmd()
	cmd.SetArgs([]string{"feature", "add a flag"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	err := cmd.Execute()
	if !errors.Is(err, agent.ErrEditsDenied) {
		t.Fatalf("error = %v, want ErrEditsDenied", err)
	}
}

// TestCLIApprover verifies --yes approves and NDJSON without --yes refuses to
// prompt.
func TestCLIApprover(t *testing.T) {
	approver, err := cliApprover(featureCLIOptions{yes: true})
	if err != nil {
		t.Fatal(err)
	}
	approved, err := approver.Approve(t.Context(), agent.FeaturePlan{})
	if err != nil || !approved {
		t.Fatalf("approved = %v, %v", approved, err)
	}

	if _, err := cliApprover(featureCLIOptions{jsonOut: true}); err == nil {
		t.Fatal("expected NDJSON without --yes to refuse")
	}
}
