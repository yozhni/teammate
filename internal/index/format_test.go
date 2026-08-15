package index

import (
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
)

func TestFormatSearchResults(t *testing.T) {
	tests := []struct {
		name     string
		results  []Result
		contains []string
	}{
		{
			name:     "empty",
			results:  nil,
			contains: []string{},
		},
		{
			name: "single result",
			results: []Result{
				{FilePath: "auth.go", LineStart: 10, LineEnd: 20, ChunkType: "function", ChunkName: "Login", Score: 0.85, Snippet: "func Login() {}"},
			},
			contains: []string{"auth.go:10-20", "Login", "0.8500"},
		},
		{
			name: "multiple results",
			results: []Result{
				{FilePath: "a.go", LineStart: 1, LineEnd: 5, ChunkType: "function", ChunkName: "Foo", Score: 0.9},
				{FilePath: "b.go", LineStart: 10, LineEnd: 15, ChunkType: "type", ChunkName: "Bar", Score: 0.7},
			},
			contains: []string{"1.", "2.", "a.go", "b.go"},
		},
		{
			name: "truncates long snippet",
			results: []Result{
				{FilePath: "x.go", LineStart: 1, LineEnd: 1, ChunkType: "function", ChunkName: "X", Snippet: strings.Repeat("a", 600)},
			},
			contains: []string{"..."},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := FormatSearchResults(tt.results)
			for _, s := range tt.contains {
				if !strings.Contains(output, s) {
					t.Errorf("expected %q in output:\n%s", s, output)
				}
			}
		})
	}
}

func TestFormatGraphDefinitions(t *testing.T) {
	tests := []struct {
		name     string
		nodes    []*graph.Node
		contains []string
	}{
		{
			name:  "empty",
			nodes: nil,
		},
		{
			name: "single node",
			nodes: []*graph.Node{
				{Name: "Login", Kind: graph.NodeFunction, FilePath: "auth.go", StartLine: 10, EndLine: 20},
			},
			contains: []string{"Login", "auth.go:10-20"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := FormatGraphDefinitions(tt.nodes)
			for _, s := range tt.contains {
				if !strings.Contains(output, s) {
					t.Errorf("expected %q in output:\n%s", s, output)
				}
			}
		})
	}
}

func TestFilterExactNodes(t *testing.T) {
	nodes := []*graph.Node{
		{Name: "Login", Kind: graph.NodeFunction},
		{Name: "login", Kind: graph.NodeFunction},
		{Name: "Logout", Kind: graph.NodeFunction},
	}

	result := FilterExactNodes(nodes, "Login")
	if len(result) != 2 {
		t.Errorf("expected 2 results (case-insensitive), got %d", len(result))
	}
}

func TestFormatNodeContext(t *testing.T) {
	nc := &graph.NodeContext{
		Node: &graph.Node{Name: "Login", FilePath: "auth.go", StartLine: 10},
		Callers: []*graph.CallerResult{
			{Caller: &graph.Node{Name: "HandleRequest"}, CallSite: "handler.go:15"},
		},
		Callees: []*graph.CalleeResult{
			{Callee: &graph.Node{Name: "ValidateToken"}, CallSite: "auth.go:25"},
		},
	}

	output := FormatNodeContext(nc)
	for _, s := range []string{"Login", "auth.go:10", "Callers", "Callees", "HandleRequest", "ValidateToken"} {
		if !strings.Contains(output, s) {
			t.Errorf("expected %q in output:\n%s", s, output)
		}
	}
}

func TestFormatCallersList_Empty(t *testing.T) {
	output := FormatCallersList(nil)
	if !strings.Contains(output, "(none)") {
		t.Errorf("expected '(none)' in output:\n%s", output)
	}
}

func TestFormatCalleesList_Empty(t *testing.T) {
	output := FormatCalleesList(nil)
	if !strings.Contains(output, "(none)") {
		t.Errorf("expected '(none)' in output:\n%s", output)
	}
}
