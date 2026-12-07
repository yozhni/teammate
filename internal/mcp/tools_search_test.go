package mcp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

// searchStub is an index.Searcher returning fixed results.
type searchStub struct{ results []index.Result }

func (s *searchStub) Search(context.Context, string, int) ([]index.Result, error) {
	return s.results, nil
}

func (s *searchStub) GraphQuery() *graph.Query { return nil }

func readyWith(s index.Searcher) *ReadyIndexer {
	r := CreateReadyIndexer()
	r.Set(s)
	return r
}

func firstText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil || len(res.Content) == 0 {
		t.Fatal("empty tool result")
	}
	tc, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("content type = %T, want mcp.TextContent", res.Content[0])
	}
	return tc.Text
}

func TestHandleSearch_UsesSharedFormatter(t *testing.T) {
	results := []index.Result{
		{FilePath: "a.go", LineStart: 1, LineEnd: 2, ChunkType: "function", ChunkName: "Foo", Score: 0.9, Snippet: "func Foo() {}"},
		{FilePath: "b.go", LineStart: 5, LineEnd: 6, ChunkType: "type", ChunkName: "Bar", Score: 0.5},
	}
	handler := handleSearch(readyWith(&searchStub{results: results}))

	res, err := handler(context.Background(), createTestRequest(map[string]any{"query": "foo", "top_k": 5}))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}

	if got, want := firstText(t, res), index.FormatSearchResults(results); got != want {
		t.Errorf("MCP search output differs from index.FormatSearchResults:\n got=%q\nwant=%q", got, want)
	}
}

func TestHandleSearch_NoResults(t *testing.T) {
	handler := handleSearch(readyWith(&searchStub{}))

	res, err := handler(context.Background(), createTestRequest(map[string]any{"query": "foo"}))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if got := firstText(t, res); got != "No results found." {
		t.Errorf("got %q, want %q", got, "No results found.")
	}
}

// graphSearchStub is an index.Searcher backed by a real graph and fixed search
// results, so the handlers exercise the same query path as production.
type graphSearchStub struct {
	results []index.Result
	query   *graph.Query
}

func (s *graphSearchStub) Search(context.Context, string, int) ([]index.Result, error) {
	return s.results, nil
}

func (s *graphSearchStub) GraphQuery() *graph.Query { return s.query }

func mcpTestStore(t *testing.T) *graph.Store {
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
	return store
}

func TestHandleFindDefinition_ExactSuppressesSearch(t *testing.T) {
	store := mcpTestStore(t)
	if _, err := store.UpsertNode(&graph.Node{
		Name: "Command", Kind: graph.NodeType, FilePath: "command.go", StartLine: 50, EndLine: 260,
	}); err != nil {
		t.Fatal(err)
	}

	searcher := &graphSearchStub{
		query: graph.CreateQuery(store),
		results: []index.Result{
			{FilePath: "command.go", ChunkType: "function", ChunkName: "Execute", LineStart: 900},
		},
	}
	handler := handleFindDefinition(readyWith(searcher))

	res, err := handler(context.Background(), createTestRequest(map[string]any{"name": "Command"}))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	want := index.FormatDefinitionResult("Command", []*graph.Node{{
		Name: "Command", Kind: graph.NodeType, FilePath: "command.go", StartLine: 50, EndLine: 260,
	}}, nil)
	if got := firstText(t, res); got != want {
		t.Errorf("MCP definition output drifted from the shared formatter:\n got=%q\nwant=%q", got, want)
	}
}

func TestHandleFindReferences_UsesSharedFormatter(t *testing.T) {
	store := mcpTestStore(t)
	callerID, err := store.UpsertNode(&graph.Node{
		Name: "ExecuteC", Kind: graph.NodeFunction, FilePath: "command.go", StartLine: 1148,
	})
	if err != nil {
		t.Fatal(err)
	}
	refID, err := store.UpsertNode(&graph.Node{
		Name: "cmd.execute", Kind: graph.NodeReference, FilePath: "command.go", StartLine: 1148,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: callerID, TargetID: refID, Kind: graph.EdgeCalls,
		FilePath: "command.go", LineNumber: 1148,
	}); err != nil {
		t.Fatal(err)
	}

	handler := handleFindReferences(readyWith(&graphSearchStub{query: graph.CreateQuery(store)}))
	res, err := handler(context.Background(), createTestRequest(map[string]any{"name": "execute"}))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	out := firstText(t, res)
	if !strings.Contains(out, "`ExecuteC` at command.go:1148") {
		t.Errorf("MCP references did not follow the qualified call site: %q", out)
	}
	if strings.Contains(out, "target ") {
		t.Errorf("MCP references leak a numeric target id: %q", out)
	}
}
