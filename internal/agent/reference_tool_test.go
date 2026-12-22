package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
)

// referenceTestSearcher builds a graph with a real declaration, a qualified
// call site and its caller. The shape mirrors cobra: execute is declared in
// command.go and reached through cmd.execute.
func referenceTestSearcher(t *testing.T) *agentSearcher {
	t.Helper()

	store, err := graph.CreateStore(filepath.Join(t.TempDir(), "graph.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	if _, err := store.UpsertNode(&graph.Node{
		Name: "execute", Kind: graph.NodeFunction,
		FilePath: "command.go", StartLine: 905, EndLine: 930,
	}); err != nil {
		t.Fatal(err)
	}
	executeCID, err := store.UpsertNode(&graph.Node{
		Name: "ExecuteC", Kind: graph.NodeFunction,
		FilePath: "command.go", StartLine: 1148, EndLine: 1160,
	})
	if err != nil {
		t.Fatal(err)
	}
	refID, err := store.UpsertNode(&graph.Node{
		Name: "cmd.execute", Kind: graph.NodeReference,
		FilePath: "command.go", StartLine: 1148, EndLine: 1148,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{
		Name: "Execute", Kind: graph.NodeFunction,
		FilePath: "command.go", StartLine: 1067, EndLine: 1080,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: executeCID, TargetID: refID, Kind: graph.EdgeCalls,
		FilePath: "command.go", LineNumber: 1148,
	}); err != nil {
		t.Fatal(err)
	}

	return &agentSearcher{query: graph.CreateQuery(store)}
}

func TestReferenceTool_FollowsQualifiedCallSite(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &ReferenceTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "execute"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	for _, want := range []string{`References for "execute" (name-based):`, "`ExecuteC` at command.go:1148"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "target ") {
		t.Errorf("output leaks a numeric target id:\n%s", out)
	}
}

func TestReferenceTool_QualifiedQuery(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &ReferenceTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "cmd.execute"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "`ExecuteC` at command.go:1148") {
		t.Errorf("expected the qualified target's caller, got %q", out)
	}
}

func TestReferenceTool_CaseSensitive(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &ReferenceTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "Execute"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "No call references found") {
		t.Errorf("Execute must not inherit execute's callers, got %q", out)
	}
}

func TestReferenceTool_NoMatch(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &ReferenceTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "NoSuchSymbol"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "No call references found") {
		t.Errorf("expected a no-match message, got %q", out)
	}
}

func TestReferenceTool_NoGraph(t *testing.T) {
	tool := &ReferenceTool{searcher: &staticSearcher{}}
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "execute"}`)); err == nil {
		t.Fatal("expected an error when the searcher has no graph")
	}
}

func TestGraphQueryTool_CallersUseSharedReferenceFormat(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &GraphQueryTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"action": "callers", "name": "execute"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "`ExecuteC` at command.go:1148") {
		t.Errorf("callers action did not follow the qualified call site: %q", out)
	}
	if strings.Contains(out, "target ") {
		t.Errorf("callers action leaks a numeric target id: %q", out)
	}
}

// CI E2E run 50744328071 failed search-products-call after the model called
// find_references for a "what does X call" question. The caller output must
// state that it is incoming calls and point to graph_query callees, so a model
// that reaches for the wrong tool can correct course from the result.
func TestReferenceOutput_StatesIncomingAndCalleeRoute(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tools := []struct {
		name string
		tool Tool
		args string
	}{
		{
			name: "find_references",
			tool: &ReferenceTool{searcher: searcher},
			args: `{"name": "execute"}`,
		},
		{
			name: "graph_query callers",
			tool: &GraphQueryTool{searcher: searcher},
			args: `{"action": "callers", "name": "execute"}`,
		},
	}
	for _, tt := range tools {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tt.tool.Execute(context.Background(), json.RawMessage(tt.args))
			if err != nil {
				t.Fatalf("Execute failed: %v", err)
			}
			for _, want := range []string{"incoming", `graph_query action "callees"`} {
				if !strings.Contains(out, want) {
					t.Errorf("caller output missing %q:\n%s", want, out)
				}
			}
		})
	}
}
