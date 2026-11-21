package agent

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadFileTool_MissingFileSuggestsNearMisses pins C15 on the shapes the
// measured batches actually produced: the model invented a parent directory
// (path/to/cobra.go), a vendor path (vendor/.../cobra/command.go) and a
// plausible but absent file (cmd/command.go). The tool must name the real
// file, so the model can correct itself without another blind guess.
func TestReadFileTool_MissingFileSuggestsNearMisses(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "cobra.go"), "package cobra\n")
	writeFile(t, filepath.Join(root, "command.go"), "package cobra\n")
	writeFile(t, filepath.Join(root, "doc", "man_docs.go"), "package doc\n")

	tests := []struct {
		name     string
		path     string
		wantHint string
	}{
		{name: "invented parent directory", path: "path/to/cobra.go", wantHint: "cobra.go"},
		{name: "vendor prefix", path: "vendor/github.com/spf13/cobra/command.go", wantHint: "command.go"},
		{name: "invented subdirectory", path: "cmd/command.go", wantHint: "command.go"},
		{name: "nested invented name", path: "internal/doc/man_docs.go", wantHint: filepath.Join("doc", "man_docs.go")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}
			args := marshalRaw(t, map[string]interface{}{"path": tt.path})

			_, err := tool.Execute(context.Background(), args)
			if err == nil {
				t.Fatalf("Execute(%q) succeeded, want a missing-file error", tt.path)
			}
			msg := err.Error()
			if !strings.Contains(msg, "closest existing paths") {
				t.Fatalf("error = %q, want near-match suggestions", msg)
			}
			if !strings.Contains(msg, tt.wantHint) {
				t.Errorf("error = %q, want it to suggest %q", msg, tt.wantHint)
			}
			if strings.Contains(msg, root) {
				t.Errorf("error %q leaks the project root %q", msg, root)
			}
		})
	}
}

// TestReadFileTool_SuggestionCountCapped keeps the correction message short:
// an error that lists every similarly named file is noise, not a hint.
func TestReadFileTool_SuggestionCountCapped(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"cmd1.go", "cmd2.go", "cmd3.go", "cmd4.go", "cmd5.go"} {
		writeFile(t, filepath.Join(root, name), "package x\n")
	}
	tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}

	_, err := tool.Execute(context.Background(), marshalRaw(t, map[string]interface{}{"path": "cmd0.go"}))
	if err == nil {
		t.Fatal("expected error for a missing file")
	}
	// The missing path plus at most three suggestions.
	if got := strings.Count(err.Error(), ".go"); got > 4 {
		t.Errorf("error names %d .go paths, want at most 4 (missing + 3 suggestions): %q", got, err)
	}
}

// TestReadFileTool_NoSuggestionsForUnknownName checks the other side: when
// nothing resembles the request, the error stays the plain missing-file
// message rather than inventing a hint.
func TestReadFileTool_NoSuggestionsForUnknownName(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "command.go"), "package cobra\n")
	tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}

	_, err := tool.Execute(context.Background(), marshalRaw(t, map[string]interface{}{"path": "main.go"}))
	if err == nil {
		t.Fatal("expected error for a missing file")
	}
	if strings.Contains(err.Error(), "closest existing paths") {
		t.Errorf("error = %q, want no suggestions for an unrelated name", err)
	}
	if !strings.Contains(err.Error(), "main.go") {
		t.Errorf("error = %q, want it to name the requested path", err)
	}
}

// TestReadFileTool_ReadsUnindexedFile pins the "existence, not index, decides"
// rule: a file that was created after indexing must still be readable.
func TestReadFileTool_ReadsUnindexedFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "generated.go"), "package generated\n")
	tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}

	out, err := tool.Execute(context.Background(), marshalRaw(t, map[string]interface{}{"path": "generated.go"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "package generated") {
		t.Errorf("output = %q, want the file content", out)
	}
}

// TestAgent_MissingReadErrorSuggestsExistingPath is the end-to-end case: the
// model invents a path, the tool error names the real file, and the model's
// next reply answers with it.
func TestAgent_MissingReadErrorSuggestsExistingPath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "cobra.go"), "package cobra\n")

	client := &mockLLMClient{responses: []string{
		`<tool name="read_file" args>{"path": "path/to/cobra.go"}</tool>`,
		"<answer>cobra.go</answer>",
	}}
	a := CreateAgent(client, createTestSearcher(t), 1<<20, testBudget)
	a.SetProjectRoot(root)

	answer, err := a.Run(context.Background(), "Which file defines EnablePrefixMatching?")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "cobra.go" {
		t.Errorf("answer = %q, want %q", answer, "cobra.go")
	}

	if len(client.seen) < 2 {
		t.Fatalf("LLM calls = %d, want 2", len(client.seen))
	}
	history := client.seen[1]
	toolResult := history[len(history)-1].Content
	if !strings.Contains(toolResult, "closest existing paths") || !strings.Contains(toolResult, "cobra.go") {
		t.Errorf("tool result = %q, want a suggestion naming cobra.go", toolResult)
	}
}

// TestAgent_StopsAfterRepeatedFailedReads pins the bound: a model that keeps
// inventing paths must end in a clear error after the read budget, not run to
// max steps. c12b/q4-r1 spent all 10 steps on five unreadable paths.
func TestAgent_StopsAfterRepeatedFailedReads(t *testing.T) {
	call := `<tool name="read_file" args>{"path": "invented/path.go"}</tool>`
	responses := make([]string, 0, 8)
	for i := 0; i < 8; i++ {
		responses = append(responses, call)
	}
	client := &mockLLMClient{responses: responses}

	a := CreateAgent(client, createTestSearcher(t), 1<<20, testBudget)
	a.tools = []Tool{&mockTool{
		name: "read_file",
		err:  errors.New("cannot read invented/path.go: no such file or directory"),
	}}

	answer, err := a.Run(context.Background(), "question")
	if err == nil {
		t.Fatalf("Run returned %q, want an error after repeated failed reads", answer)
	}
	if !strings.Contains(err.Error(), "could not read") {
		t.Errorf("error = %q, want it to name the failed reads", err)
	}
	if answer != "" {
		t.Errorf("answer = %q, want empty on the failure path", answer)
	}
	if client.calls != 3 {
		t.Errorf("LLM calls = %d, want 3 (the read budget)", client.calls)
	}
}

// TestAgent_TwoFailedReadsStillAllowAnswer guards the shape c12b/q9-r1 showed:
// the same invented path failed twice and the model then answered correctly.
// C15 must not turn that run into an error, so the stop is after three
// failures, not two.
func TestAgent_TwoFailedReadsStillAllowAnswer(t *testing.T) {
	call := `<tool name="read_file" args>{"path": "path/to/cobra.go"}</tool>`
	client := &mockLLMClient{responses: []string{call, call, "<answer>cobra.go</answer>"}}

	a := CreateAgent(client, createTestSearcher(t), 1<<20, testBudget)
	a.tools = []Tool{&mockTool{
		name: "read_file",
		err:  errors.New("cannot read path/to/cobra.go: no such file or directory"),
	}}

	answer, err := a.Run(context.Background(), "question")
	if err != nil {
		t.Fatalf("Run failed after two failed reads: %v", err)
	}
	if answer != "cobra.go" {
		t.Errorf("answer = %q, want %q", answer, "cobra.go")
	}
	if client.calls != 3 {
		t.Errorf("LLM calls = %d, want 3 (two reads, then the answer)", client.calls)
	}
}
