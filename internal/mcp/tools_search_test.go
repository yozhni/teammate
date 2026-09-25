package mcp

import (
	"context"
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
