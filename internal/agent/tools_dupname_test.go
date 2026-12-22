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
	if !strings.Contains(out, "Callees of search_products in core/search.py:31:") {
		t.Errorf("single-node callees heading must name the resolved file:\n%s", out)
	}
	if !strings.Contains(out, "pg_search") || strings.Contains(out, "execute_query") {
		t.Errorf("file-qualified callees did not select core/search.py only:\n%s", out)
	}
	if strings.Contains(out, "core/database.py") {
		t.Errorf("file-qualified callees leaked the other definition:\n%s", out)
	}
}

// A file-scoped callers question ("which function in core/sync.py calls
// get_connection") must be able to ask graph_query for callers restricted to
// that file. E2E run 50739102156 failed both attempts because the model tried
// to filter a cross-file caller list itself and named the target or a function
// from another file.
func TestGraphQueryTool_CallersFileQualifier(t *testing.T) {
	store, err := graph.CreateStore(filepath.Join(t.TempDir(), "graph.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	targetID, err := store.UpsertNode(&graph.Node{
		Name: "get_connection", Kind: graph.NodeFunction,
		FilePath: "core/database.py", StartLine: 20, EndLine: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	dbCallerID, err := store.UpsertNode(&graph.Node{
		Name: "execute_query", Kind: graph.NodeFunction,
		FilePath: "core/database.py", StartLine: 27, EndLine: 40,
	})
	if err != nil {
		t.Fatal(err)
	}
	syncCallerID, err := store.UpsertNode(&graph.Node{
		Name: "sync_products", Kind: graph.NodeFunction,
		FilePath: "core/sync.py", StartLine: 16, EndLine: 82,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: dbCallerID, TargetID: targetID, Kind: graph.EdgeCalls,
		FilePath: "core/database.py", LineNumber: 29,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: syncCallerID, TargetID: targetID, Kind: graph.EdgeCalls,
		FilePath: "core/sync.py", LineNumber: 21,
	}); err != nil {
		t.Fatal(err)
	}

	tool := &GraphQueryTool{searcher: &agentSearcher{query: graph.CreateQuery(store)}}
	tests := []struct {
		name       string
		args       string
		wantSubstr []string
		wantAbsent []string
	}{
		{
			name:       "unqualified lists all callers",
			args:       `{"action": "callers", "name": "get_connection"}`,
			wantSubstr: []string{"execute_query", "sync_products"},
		},
		{
			name:       "file limits callers to one file",
			args:       `{"action": "callers", "name": "get_connection", "file": "core/sync.py"}`,
			wantSubstr: []string{"sync_products", "core/sync.py"},
			wantAbsent: []string{"execute_query"},
		},
		{
			name:       "leading dot-slash file matches",
			args:       `{"action": "callers", "name": "get_connection", "file": "./core/database.py"}`,
			wantSubstr: []string{"execute_query"},
			wantAbsent: []string{"sync_products"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tool.Execute(context.Background(), json.RawMessage(tt.args))
			if err != nil {
				t.Fatalf("Execute failed: %v", err)
			}
			for _, want := range tt.wantSubstr {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
			for _, absent := range tt.wantAbsent {
				if strings.Contains(out, absent) {
					t.Errorf("output leaked %q:\n%s", absent, out)
				}
			}
		})
	}
}

// The same file filtering must work on find_references, the tool the model
// reaches for first on caller questions; E2E run 50739102156 attempt traces
// showed it passing {"name": "get_connection", "file": "core/sync.py"} and
// being rejected as an unknown argument.
func TestReferenceTool_FileQualifier(t *testing.T) {
	store, err := graph.CreateStore(filepath.Join(t.TempDir(), "graph.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	targetID, err := store.UpsertNode(&graph.Node{
		Name: "get_connection", Kind: graph.NodeFunction,
		FilePath: "core/database.py", StartLine: 20, EndLine: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	dbCallerID, err := store.UpsertNode(&graph.Node{
		Name: "execute_query", Kind: graph.NodeFunction,
		FilePath: "core/database.py", StartLine: 27, EndLine: 40,
	})
	if err != nil {
		t.Fatal(err)
	}
	syncCallerID, err := store.UpsertNode(&graph.Node{
		Name: "sync_products", Kind: graph.NodeFunction,
		FilePath: "core/sync.py", StartLine: 16, EndLine: 82,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range []*graph.Edge{
		{SourceID: dbCallerID, TargetID: targetID, Kind: graph.EdgeCalls, FilePath: "core/database.py", LineNumber: 29},
		{SourceID: syncCallerID, TargetID: targetID, Kind: graph.EdgeCalls, FilePath: "core/sync.py", LineNumber: 21},
	} {
		if _, err := store.UpsertEdge(edge); err != nil {
			t.Fatal(err)
		}
	}

	tool := &ReferenceTool{searcher: &agentSearcher{query: graph.CreateQuery(store)}}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "get_connection", "file": "core/sync.py"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "sync_products") || !strings.Contains(out, "core/sync.py") {
		t.Errorf("file-qualified references missing sync_products in core/sync.py:\n%s", out)
	}
	if strings.Contains(out, "execute_query") || strings.Contains(out, "core/database.py") {
		t.Errorf("file-qualified references leaked another file's caller:\n%s", out)
	}
}

// formatImplementorNodes previously reused the callee heading and labelled
// implementors as "Callees of", which can point the model at the wrong
// direction. The heading must name implementors and the resolved file.
func TestGraphQueryTool_ImplementorsHeading(t *testing.T) {
	store, err := graph.CreateStore(filepath.Join(t.TempDir(), "graph.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	typeID, err := store.UpsertNode(&graph.Node{
		Name: "Reader", Kind: graph.NodeType,
		FilePath: "reader.go", StartLine: 5, EndLine: 12,
	})
	if err != nil {
		t.Fatal(err)
	}
	implID, err := store.UpsertNode(&graph.Node{
		Name: "fileReader", Kind: graph.NodeFunction,
		FilePath: "reader_file.go", StartLine: 20, EndLine: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: implID, TargetID: typeID, Kind: graph.EdgeImplements,
		FilePath: "reader_file.go", LineNumber: 20,
	}); err != nil {
		t.Fatal(err)
	}

	tool := &GraphQueryTool{searcher: &agentSearcher{query: graph.CreateQuery(store)}}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"action": "implementors", "name": "Reader", "file": "reader.go"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "Implementors of Reader in reader.go:5:") {
		t.Errorf("implementors heading missing target or file:\n%s", out)
	}
	if strings.Contains(out, "Callees of") {
		t.Errorf("implementors output is mislabelled as callees:\n%s", out)
	}
	if !strings.Contains(out, "fileReader") {
		t.Errorf("implementors output missing fileReader:\n%s", out)
	}
}
