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
		{
			name: "multiple definitions ask for a file",
			nodes: []*graph.Node{
				{Name: "search_products", Kind: graph.NodeFunction, FilePath: "core/database.py", StartLine: 71, EndLine: 155},
				{Name: "search_products", Kind: graph.NodeFunction, FilePath: "core/search.py", StartLine: 31, EndLine: 38},
			},
			contains: []string{"core/database.py:71-155", "core/search.py:31-38", "Multiple definitions found"},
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

func TestFormatDefinitionResult(t *testing.T) {
	command := &graph.Node{
		Name: "Command", Kind: graph.NodeType,
		FilePath: "command.go", StartLine: 50, EndLine: 260,
	}

	tests := []struct {
		name     string
		symbol   string
		exact    []*graph.Node
		results  []Result
		contains []string
		absent   []string
	}{
		{
			name:     "exact graph declaration suppresses search noise",
			symbol:   "Command",
			exact:    []*graph.Node{command},
			results:  []Result{{FilePath: "command.go", ChunkType: "function", ChunkName: "Execute", LineStart: 900}},
			contains: []string{"Graph definitions:", "Command [type] command.go:50-260"},
			absent:   []string{"Search definitions:", "NO EXACT DEFINITION", "Execute"},
		},
		{
			name:     "search-only declaration is not a miss",
			symbol:   "EnablePrefixMatching",
			results:  []Result{{FilePath: "cobra.go", ChunkType: "variable", ChunkName: "EnablePrefixMatching", LineStart: 30}},
			contains: []string{"Search definitions:", "cobra.go:30"},
			absent:   []string{"NO EXACT DEFINITION"},
		},
		{
			name:     "near name is not offered as a definition",
			symbol:   "MinimumNArgz",
			results:  []Result{{FilePath: "args.go", ChunkType: "function", ChunkName: "MinimumNArgs", LineStart: 86}},
			contains: []string{`NO EXACT DEFINITION for "MinimumNArgz"`, "No exact declaration is in the index."},
			absent:   []string{"MinimumNArgs", "args.go", "search candidates", "No row above declares"},
		},
		{
			name:     "true miss",
			symbol:   "NoSuchSymbol",
			contains: []string{`NO EXACT DEFINITION for "NoSuchSymbol"`, "No matching symbols in the index."},
		},
		{
			name:     "graph declaration is not repeated as a search declaration",
			symbol:   "Command",
			exact:    []*graph.Node{command},
			results:  []Result{{FilePath: "command.go", ChunkType: "type", ChunkName: "Command", LineStart: 50}},
			contains: []string{"Graph definitions:"},
			absent:   []string{"Search definitions:"},
		},
		{
			name:     "absolute and relative paths are the same declaration",
			symbol:   "Command",
			exact:    []*graph.Node{{Name: "Command", Kind: graph.NodeType, FilePath: "/repo/command.go", StartLine: 50}},
			results:  []Result{{FilePath: "command.go", ChunkType: "type", ChunkName: "Command", LineStart: 50}},
			contains: []string{"Graph definitions:"},
			absent:   []string{"Search definitions:"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := FormatDefinitionResult(tt.symbol, tt.exact, tt.results)
			for _, want := range tt.contains {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
			for _, absent := range tt.absent {
				if strings.Contains(out, absent) {
					t.Errorf("output unexpectedly contains %q:\n%s", absent, out)
				}
			}
		})
	}
}

func TestFormatReferences(t *testing.T) {
	callers := []*graph.CallerResult{
		{Caller: &graph.Node{Name: "ExecuteC"}, CallSite: "command.go:1148"},
		{Caller: &graph.Node{Name: "Traverse"}, CallSite: "command.go:854"},
	}

	out := FormatReferences("execute", callers)
	for _, want := range []string{`References for "execute" (name-based):`, "`ExecuteC` at command.go:1148", "`Traverse` at command.go:854", "Callers: `ExecuteC`, `Traverse` (2 call sites)."} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}

	empty := FormatReferences("NoSuchSymbol", nil)
	if !strings.Contains(empty, "No call references found") {
		t.Errorf("no-match output = %q", empty)
	}

	single := FormatReferences("legacyArgs", []*graph.CallerResult{
		{Caller: &graph.Node{Name: "Find"}, CallSite: "command.go:776"},
	})
	if !strings.Contains(single, "Callers: `Find` (1 call site).") {
		t.Errorf("single-caller summary missing the caller name:\n%s", single)
	}
}

// A top-level call site has a module caller named after the file basename.
// Showing only login.js hid step_definitions/login.js from the model in CI
// E2E run 51036140562 (cypress login-step-definition attempt 2 answered
// "login.js"). The full path must be the caller name so the file-path answer
// is directly in the tool output.
func TestFormatReferences_ModuleCallerShowsFilePath(t *testing.T) {
	path := "cypress/e2e/step_definitions/login.js"
	out := FormatReferences("loginPage.clickLogin()", []*graph.CallerResult{
		{
			Caller:   &graph.Node{Name: "login.js", Kind: graph.NodeModule, FilePath: path},
			CallSite: path + ":27",
		},
	})
	for _, want := range []string{
		"- `" + path + "` at " + path + ":27",
		"Callers: `" + path + "` (1 call site).",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Callers: `login.js`") {
		t.Errorf("module caller displayed as basename:\n%s", out)
	}
}
