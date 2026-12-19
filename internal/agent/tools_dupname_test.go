package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
)

// Two files declare search_products: core/search.py (the AIFinder flow
// question subject) and core/database.py. Its callees differ; asking for
// callees by bare name must not silently pick one definition.
func TestGraphQueryTool_CalleesAmbiguousName(t *testing.T) {
	store, err := graph.CreateStore(filepath.Join(t.TempDir(), "graph.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	dbID, err := store.UpsertNode(&graph.Node{
		Name: "search_products", Kind: graph.NodeFunction,
		FilePath: "core/database.py", StartLine: 71, EndLine: 150,
	})
	if err != nil {
		t.Fatal(err)
	}
	searchID, err := store.UpsertNode(&graph.Node{
		Name: "search_products", Kind: graph.NodeFunction,
		FilePath: "core/search.py", StartLine: 31, EndLine: 38,
	})
	if err != nil {
		t.Fatal(err)
	}

	executeID, err := store.UpsertNode(&graph.Node{
		Name: "execute_query", Kind: graph.NodeReference,
		FilePath: "core/database.py", StartLine: 110, EndLine: 110,
	})
	if err != nil {
		t.Fatal(err)
	}
	pgID, err := store.UpsertNode(&graph.Node{
		Name: "pg_search", Kind: graph.NodeReference,
		FilePath: "core/search.py", StartLine: 34, EndLine: 34,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: dbID, TargetID: executeID, Kind: graph.EdgeCalls,
		FilePath: "core/database.py", LineNumber: 110,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: searchID, TargetID: pgID, Kind: graph.EdgeCalls,
		FilePath: "core/search.py", LineNumber: 34,
	}); err != nil {
		t.Fatal(err)
	}

	tool := &GraphQueryTool{searcher: &agentSearcher{query: graph.CreateQuery(store)}}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"action": "callees", "name": "search_products"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	for _, want := range []string{"core/search.py", "pg_search", "core/database.py", "execute_query"} {
		if !strings.Contains(out, want) {
			t.Errorf("ambiguous callees output is missing %q:\n%s", want, out)
		}
	}

	// The optional file qualifier must select one definition instead of
	// returning both same-name nodes.
	out, err = tool.Execute(context.Background(), json.RawMessage(`{"action": "callees", "name": "search_products", "file": "core/search.py"}`))
	if err != nil {
		t.Fatalf("Execute with file failed: %v", err)
	}
	if !strings.Contains(out, "pg_search") || strings.Contains(out, "execute_query") {
		t.Errorf("file-qualified callees did not select core/search.py only:\n%s", out)
	}
	if strings.Contains(out, "core/database.py") {
		t.Errorf("file-qualified callees leaked the other definition:\n%s", out)
	}
}
