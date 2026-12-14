package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/yozhni/teammate/internal/agent"
	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/internal/parser"
)

type toolHandler func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)

// writePolicy returns an enabled policy rooted at a temp directory.
func writePolicy(t *testing.T) WritePolicy {
	t.Helper()
	return WritePolicy{
		Enabled:     true,
		Root:        t.TempDir(),
		MaxFileSize: 1 << 20,
		TestCommand: "go version",
		TestTimeout: time.Minute,
	}
}

// runTool calls a handler and joins its text content, which is the error text
// for a NewToolResultError result.
func runTool(t *testing.T, handler toolHandler, args map[string]any) string {
	t.Helper()
	result, err := handler(context.Background(), createTestRequest(args))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	var sb strings.Builder
	for _, content := range result.Content {
		if text, ok := content.(mcp.TextContent); ok {
			sb.WriteString(text.Text)
		}
	}
	return sb.String()
}

// TestCreateMCPServer_WriteToolsFollowPolicy pins the gate that O5 is about: a
// read-only policy never advertises a mutating tool, and an enabled one
// advertises exactly the three. A client cannot see a tool that would let it
// bypass agent.edits.
func TestCreateMCPServer_WriteToolsFollowPolicy(t *testing.T) {
	tests := []struct {
		name    string
		enabled bool
	}{
		{"read-only", false},
		{"writes", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := CreateMCPServer(nil, parser.CreateParser(), 0, WritePolicy{Enabled: tt.enabled})
			tools := s.ListTools()
			for _, name := range []string{"write_file", "apply_patch", "run_tests"} {
				if _, ok := tools[name]; ok != tt.enabled {
					t.Fatalf("tool %q present = %v, want %v", name, ok, tt.enabled)
				}
			}
			if _, ok := tools["read_file"]; !ok {
				t.Fatal("read_file missing from a server of either mode")
			}
		})
	}
}

// TestWritePolicyFor pins the tri-state decision. ask needs the flag because no
// human answers an MCP client; deny is a kill-switch the flag cannot override.
func TestWritePolicyFor(t *testing.T) {
	tests := []struct {
		name    string
		edits   string
		flag    bool
		enabled bool
	}{
		{"ask without flag", config.EditsAsk, false, false},
		{"ask with flag", config.EditsAsk, true, true},
		{"allow without flag", config.EditsAllow, false, true},
		{"deny without flag", config.EditsDeny, false, false},
		{"deny with flag", config.EditsDeny, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.AgentConfig{Edits: tt.edits, TestCommand: "go test ./..."}
			policy, err := WritePolicyFor(t.TempDir(), cfg, tt.flag)
			if err != nil {
				t.Fatal(err)
			}
			if policy.Enabled != tt.enabled {
				t.Fatalf("enabled = %v, want %v", policy.Enabled, tt.enabled)
			}
			if policy.TestCommand != cfg.TestCommand {
				t.Fatalf("test command = %q; the policy should carry it either way", policy.TestCommand)
			}
		})
	}
}

// TestWritePolicyFor_InvalidTimeout verifies a bad agent.test_timeout is
// reported instead of silently replaced by the default.
func TestWritePolicyFor_InvalidTimeout(t *testing.T) {
	cfg := config.AgentConfig{Edits: config.EditsAllow, TestTimeout: "nope"}
	if _, err := WritePolicyFor(t.TempDir(), cfg, false); err == nil {
		t.Fatal("expected an error for an invalid test_timeout")
	}
}

// TestHandleWriteFile_Rejects pins every path that must not reach disk.
func TestHandleWriteFile_Rejects(t *testing.T) {
	policy := writePolicy(t)
	policy.MaxFileSize = 10
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(policy.Root, "escape")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "target.go"), filepath.Join(policy.Root, "link.go")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(policy.Root, "keep.go"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := handleWriteFile(policy)

	tests := []struct {
		name string
		path string
		want string
	}{
		{"parent escape", "../escape.go", ".."},
		{"absolute", "/etc/passwd", "absolute"},
		{"cleaned escape", "a/../../b.go", ".."},
		{"symlinked directory", "escape/file.go", "escapes the project root"},
		{"symlinked file", "link.go", "symlinks not allowed"},
		{"missing parent", "missing/file.go", "parent directory does not exist"},
		{"oversize", "keep.go", "too large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := runTool(t, handler, map[string]any{
				"path":    tt.path,
				"content": strings.Repeat("x", 40),
			})
			if !strings.Contains(text, tt.want) {
				t.Fatalf("result = %q, want it to contain %q", text, tt.want)
			}
		})
	}

	kept, err := os.ReadFile(filepath.Join(policy.Root, "keep.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(kept) != "old" {
		t.Fatalf("keep.go = %q, want the previous content intact", kept)
	}
}

// TestHandleWriteFile_Writes verifies the happy path and an overwrite.
func TestHandleWriteFile_Writes(t *testing.T) {
	policy := writePolicy(t)
	handler := handleWriteFile(policy)

	if err := os.WriteFile(filepath.Join(policy.Root, "calc.go"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := runTool(t, handler, map[string]any{"path": "calc.go", "content": "package calc\n"})
	if !strings.Contains(text, "calc.go") {
		t.Fatalf("result = %q", text)
	}
	got, err := os.ReadFile(filepath.Join(policy.Root, "calc.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "package calc\n" {
		t.Fatalf("content = %q", got)
	}
	if strings.Contains(text, policy.Root) {
		t.Fatalf("result leaks the absolute root: %q", text)
	}
}

// TestHandleApplyPatch verifies hash-gated patching and that a rejected patch
// leaves the file untouched.
func TestHandleApplyPatch(t *testing.T) {
	policy := writePolicy(t)
	handler := handleApplyPatch(policy)
	path := filepath.Join(policy.Root, "calc.go")
	base := "package calc\n\nfunc Add(a, b int) int { return a + b }\n"
	if err := os.WriteFile(path, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	hash := agent.HashContent([]byte(base))
	patch := "@@ -3,1 +3,3 @@\n func Add(a, b int) int { return a + b }\n+\n+func Sub(a, b int) int { return a - b }\n"

	text := runTool(t, handler, map[string]any{"path": "calc.go", "patch": patch, "expected_hash": hash})
	if !strings.Contains(text, "patched calc.go") {
		t.Fatalf("result = %q", text)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "func Sub") {
		t.Fatalf("patch not applied: %q", got)
	}

	stale := runTool(t, handler, map[string]any{"path": "calc.go", "patch": patch, "expected_hash": hash})
	if !strings.Contains(stale, "stale content") {
		t.Fatalf("stale result = %q", stale)
	}
	if after, readErr := os.ReadFile(path); readErr != nil || string(after) != string(got) {
		t.Fatal("a stale patch changed the file")
	}

	missing := runTool(t, handler, map[string]any{"path": "calc.go", "patch": patch})
	if !strings.Contains(missing, "expected_hash is required") {
		t.Fatalf("missing-hash result = %q", missing)
	}
}

// TestHandleRunTests pins the unconfigured refusal and a real exit code.
func TestHandleRunTests(t *testing.T) {
	disabled := writePolicy(t)
	disabled.Enabled = false
	if text := runTool(t, handleRunTests(disabled), nil); !strings.Contains(text, "disabled") {
		t.Fatalf("disabled result = %q", text)
	}

	unconfigured := writePolicy(t)
	unconfigured.TestCommand = ""
	if text := runTool(t, handleRunTests(unconfigured), nil); !strings.Contains(text, "not configured") {
		t.Fatalf("unconfigured result = %q", text)
	}

	policy := writePolicy(t)
	text := runTool(t, handleRunTests(policy), nil)
	if !strings.Contains(text, `"exit_code":0`) {
		t.Fatalf("run_tests result = %q, want exit_code 0", text)
	}
}
