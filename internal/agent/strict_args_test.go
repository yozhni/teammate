package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// Tool args are decoded with json.Unmarshal, which silently drops keys the
// tool does not implement. These tests pin the C17 defect and its fix: a
// filter the tool cannot honour must be an error naming the accepted keys, not
// a silent unfiltered result.

// TestToolArgs_RejectsUnknownArgument covers all three tools with the key the
// measured batches actually sent (`path` to search) plus the same mistake on
// each of the other decoders.
func TestToolArgs_RejectsUnknownArgument(t *testing.T) {
	root := t.TempDir()
	searcher := createTestSearcher(t)

	tests := []struct {
		name       string
		tool       Tool
		args       string
		wantArg    string
		wantAccept string
	}{
		{
			// c8b/q4-r3 (ERROR, max steps) sent this exact shape five times;
			// the old decoder dropped "path" and ran the same unfiltered query.
			name:       "search path filter",
			tool:       &SearchTool{searcher: &staticSearcher{}, root: root},
			args:       `{"query": "Command cmd", "top_k": 8, "path": "cmd/"}`,
			wantArg:    `unknown argument "path"`,
			wantAccept: "accepted: query, top_k",
		},
		{
			name:       "read_file file key",
			tool:       &ReadFileTool{maxFileSize: 1 << 20, root: filepath.Join(root, "unused")},
			args:       `{"path": "command.go", "file": "command.go"}`,
			wantArg:    `unknown argument "file"`,
			wantAccept: "accepted: path, start_line, end_line",
		},
		{
			name:       "graph_query depth key",
			tool:       &GraphQueryTool{searcher: searcher},
			args:       `{"action": "callers", "name": "Execute", "depth": 2}`,
			wantArg:    `unknown argument "depth"`,
			wantAccept: "accepted: action, name, file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.tool.Execute(context.Background(), json.RawMessage(tt.args))
			if err == nil {
				t.Fatalf("Execute(%s) succeeded, want an unknown-argument error", tt.args)
			}
			if !strings.Contains(err.Error(), tt.wantArg) {
				t.Errorf("error = %q, want %q", err, tt.wantArg)
			}
			if !strings.Contains(err.Error(), tt.wantAccept) {
				t.Errorf("error = %q, want the accepted keys (%q)", err, tt.wantAccept)
			}
		})
	}
}

// TestToolArgs_RejectsMissingRequired checks that a required key is named, and
// that an empty value counts as missing rather than reaching the filesystem.
func TestToolArgs_RejectsMissingRequired(t *testing.T) {
	root := t.TempDir()
	searcher := createTestSearcher(t)

	tests := []struct {
		name    string
		tool    Tool
		args    string
		wantArg string
	}{
		{
			name:    "read_file without path",
			tool:    &ReadFileTool{maxFileSize: 1 << 20, root: root},
			args:    `{"start_line": 1}`,
			wantArg: `missing required argument "path"`,
		},
		{
			name:    "read_file with empty path",
			tool:    &ReadFileTool{maxFileSize: 1 << 20, root: root},
			args:    `{"path": ""}`,
			wantArg: `missing required argument "path"`,
		},
		{
			name:    "graph_query without action",
			tool:    &GraphQueryTool{searcher: searcher},
			args:    `{"name": "Execute"}`,
			wantArg: `missing required argument "action"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.tool.Execute(context.Background(), json.RawMessage(tt.args))
			if err == nil {
				t.Fatalf("Execute(%s) succeeded, want a missing-argument error", tt.args)
			}
			if !strings.Contains(err.Error(), tt.wantArg) {
				t.Errorf("error = %q, want %q", err, tt.wantArg)
			}
			if !strings.Contains(err.Error(), "accepted:") {
				t.Errorf("error = %q, want the accepted keys", err)
			}
		})
	}
}

// TestToolArgs_ValidArgumentsUnchanged keeps the accepted shapes working: the
// strict decoder must not reject the calls the measured runs send.
func TestToolArgs_ValidArgumentsUnchanged(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "command.go"), "package cobra\n")
	searcher := createTestSearcher(t)

	tests := []struct {
		name string
		tool Tool
		args string
		want string
	}{
		{
			name: "search query only",
			tool: &SearchTool{searcher: &staticSearcher{}, root: root},
			args: `{"query": "Execute"}`,
			want: "No results found.",
		},
		{
			name: "search with top_k",
			tool: &SearchTool{searcher: &staticSearcher{}, root: root},
			args: `{"query": "Execute", "top_k": 8}`,
			want: "No results found.",
		},
		{
			name: "read_file path only",
			tool: &ReadFileTool{maxFileSize: 1 << 20, root: root},
			args: `{"path": "command.go"}`,
			want: "package cobra",
		},
		{
			name: "read_file with line range",
			tool: &ReadFileTool{maxFileSize: 1 << 20, root: root},
			args: `{"path": "command.go", "start_line": 1, "end_line": 1}`,
			want: "1: package cobra",
		},
		{
			name: "graph_query action and name",
			tool: &GraphQueryTool{searcher: searcher},
			args: `{"action": "callers", "name": "Execute"}`,
			want: "No call references found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tt.tool.Execute(context.Background(), json.RawMessage(tt.args))
			if err != nil {
				t.Fatalf("Execute(%s): %v", tt.args, err)
			}
			if !strings.Contains(out, tt.want) {
				t.Errorf("output = %q, want it to contain %q", out, tt.want)
			}
		})
	}
}
