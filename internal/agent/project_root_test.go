package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

// staticSearcher returns a fixed result set, so tests can check how the search
// tool formats paths without an index.
type staticSearcher struct {
	results []index.Result
}

// Search returns the fixed results.
func (s *staticSearcher) Search(_ context.Context, _ string, _ int) ([]index.Result, error) {
	return s.results, nil
}

// GraphQuery returns nil: these tests do not use the dependency graph.
func (s *staticSearcher) GraphQuery() *graph.Query { return nil }

// writeFile writes a file inside a temporary test tree.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestReadFileTool_ResolvePath covers every accepted and rejected path shape.
func TestReadFileTool_ResolvePath(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}

	tests := []struct {
		name    string
		path    string
		want    string
		wantErr string
	}{
		{name: "relative path is kept", path: "command.go", want: "command.go"},
		{name: "nested relative path is kept", path: "doc/man_docs.go", want: filepath.Join("doc", "man_docs.go")},
		{name: "absolute path inside root becomes relative", path: filepath.Join(root, "command.go"), want: "command.go"},
		{name: "absolute path outside root is rejected", path: filepath.Join(outside, "secret.go"), wantErr: "outside the project"},
		{name: "parent traversal is rejected", path: "../secret.go", wantErr: ".."},
		{name: "nested traversal is rejected", path: "doc/../../secret.go", wantErr: ".."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tool.resolvePath(tt.path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("resolvePath(%q) err = %v, want error containing %q", tt.path, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolvePath(%q) unexpected error: %v", tt.path, err)
			}
			if got != tt.want {
				t.Errorf("resolvePath(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

// TestReadFileTool_ResolvePathThroughSymlinkedRoot covers the temp-directory
// case: the root is /private/tmp/... while the path copied from the graph is
// /tmp/..., the same directory through a symlink. It must be accepted, and a
// symlink that points outside the root must still be rejected.
func TestReadFileTool_ResolvePathThroughSymlinkedRoot(t *testing.T) {
	root := t.TempDir()
	aliasParent := t.TempDir()
	alias := filepath.Join(aliasParent, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	writeFile(t, filepath.Join(root, "command.go"), "package cobra\n")
	tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}

	got, err := tool.resolvePath(filepath.Join(alias, "command.go"))
	if err != nil {
		t.Fatalf("resolvePath through symlinked root: %v", err)
	}
	if got != "command.go" {
		t.Errorf("resolvePath = %q, want command.go", got)
	}

	outside := t.TempDir()
	outsideAlias := filepath.Join(t.TempDir(), "outside")
	if err := os.Symlink(outside, outsideAlias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := tool.resolvePath(filepath.Join(outsideAlias, "secret.go")); err == nil || !strings.Contains(err.Error(), "outside the project") {
		t.Errorf("symlinked outside path err = %v, want outside-the-project", err)
	}
}

// TestDisplayPath_SymlinkedRoot keeps the same equivalence for displayed paths.
func TestDisplayPath_SymlinkedRoot(t *testing.T) {
	root := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if got := displayPath(root, filepath.Join(alias, "command.go")); got != "command.go" {
		t.Errorf("displayPath through symlinked root = %q, want command.go", got)
	}
}

// TestReadFileTool_AbsolutePathWithoutRootRejected keeps the pre-C8 behaviour
// when no project root is configured: absolute paths are refused.
func TestReadFileTool_AbsolutePathWithoutRootRejected(t *testing.T) {
	tool := &ReadFileTool{maxFileSize: 1 << 20}

	args := marshalRaw(t, map[string]interface{}{"path": "/etc/hosts"})
	_, err := tool.Execute(context.Background(), args)
	if err == nil || !strings.Contains(err.Error(), "absolute paths not allowed") {
		t.Fatalf("err = %v, want absolute-path error", err)
	}
}

// TestReadFileTool_ExecuteFromRoot proves that a path shown by search — which
// is absolute before displayPath and relative after it — now reads correctly.
func TestReadFileTool_ExecuteFromRoot(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "command.go"), "package cobra\n")

	tests := []struct {
		name string
		path string
	}{
		{name: "relative", path: "command.go"},
		{name: "absolute inside root", path: filepath.Join(root, "command.go")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}
			args := marshalRaw(t, map[string]interface{}{"path": tt.path})
			out, err := tool.Execute(context.Background(), args)
			if err != nil {
				t.Fatalf("Execute(%q): %v", tt.path, err)
			}
			if !strings.Contains(out, "1: package cobra") {
				t.Errorf("output = %q, want file content", out)
			}
		})
	}
}

// TestReadFileTool_AbsolutePathOutsideRootRejected proves containment: a real
// file outside the project cannot be read by naming its absolute path.
func TestReadFileTool_AbsolutePathOutsideRootRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "secret.go"), "package x\n")
	tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}

	args := marshalRaw(t, map[string]interface{}{"path": filepath.Join(outside, "secret.go")})
	_, err := tool.Execute(context.Background(), args)
	if err == nil || !strings.Contains(err.Error(), "outside the project") {
		t.Fatalf("err = %v, want outside-the-project error", err)
	}
	if strings.Contains(err.Error(), outside) {
		t.Errorf("error %q leaks the outside path %q", err, outside)
	}
}

// TestReadFileTool_ErrorDoesNotLeakRoot pins the defect found in C8's first
// measurement: resolving against the root must not put the absolute path into
// the tool error the model sees.
func TestReadFileTool_ErrorDoesNotLeakRoot(t *testing.T) {
	root := t.TempDir()
	tool := &ReadFileTool{maxFileSize: 1 << 20, root: root}

	args := marshalRaw(t, map[string]interface{}{"path": "cmd/add.go"})
	_, err := tool.Execute(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for a missing file")
	}
	if strings.Contains(err.Error(), root) {
		t.Errorf("error %q leaks the project root %q", err, root)
	}
	if !strings.Contains(err.Error(), "cmd/add.go") {
		t.Errorf("error %q should name the project-relative path", err)
	}
}

// TestDisplayPath covers the search-output side of the root contract.
func TestDisplayPath(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	tests := []struct {
		name string
		root string
		path string
		want string
	}{
		{name: "inside root becomes relative", root: root, path: filepath.Join(root, "doc", "man_docs.go"), want: filepath.Join("doc", "man_docs.go")},
		{name: "root itself becomes dot", root: root, path: root, want: "."},
		{name: "outside root is unchanged", root: root, path: filepath.Join(outside, "x.go"), want: filepath.Join(outside, "x.go")},
		{name: "relative path is unchanged", root: root, path: "command.go", want: "command.go"},
		{name: "empty root is unchanged", root: "", path: filepath.Join(root, "command.go"), want: filepath.Join(root, "command.go")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := displayPath(tt.root, tt.path); got != tt.want {
				t.Errorf("displayPath(%q, %q) = %q, want %q", tt.root, tt.path, got, tt.want)
			}
		})
	}
}

// TestSearchTool_ShowsPathsRelativeToRoot is the defect this change fixes: the
// model copies what search prints into read_file, so it must be a path that
// read_file accepts.
func TestSearchTool_ShowsPathsRelativeToRoot(t *testing.T) {
	root := t.TempDir()
	searcher := &staticSearcher{results: []index.Result{{
		FilePath: filepath.Join(root, "command.go"), LineStart: 1, LineEnd: 2,
		ChunkType: "function", ChunkName: "Execute", Score: 0.5,
	}}}
	tool := &SearchTool{searcher: searcher, root: root}

	out, err := tool.Execute(context.Background(), marshalRaw(t, map[string]interface{}{"query": "execute"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "1. command.go:1-2") {
		t.Errorf("output = %q, want a relative path", out)
	}
	if strings.Contains(out, root) {
		t.Errorf("output %q must not contain the absolute root %q", out, root)
	}
}

// TestAgent_SetProjectRootReachesTools proves the agent wires the root into
// every tool that resolves filesystem paths.
func TestAgent_SetProjectRootReachesTools(t *testing.T) {
	root := t.TempDir()
	a := CreateAgent(&mockLLMClient{}, createTestSearcher(t), 1<<20, testBudget)
	a.SetProjectRoot(root)

	for _, tool := range a.tools {
		switch v := tool.(type) {
		case *ReadFileTool:
			if v.root != root {
				t.Errorf("read_file root = %q, want %q", v.root, root)
			}
		case *SearchTool:
			if v.root != root {
				t.Errorf("search root = %q, want %q", v.root, root)
			}
		}
	}
}
