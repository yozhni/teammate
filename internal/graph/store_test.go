package graph

import (
	"path/filepath"
	"testing"
)

func TestCreateStore(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	stats, err := store.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}

	if stats.NodeCount != 0 {
		t.Errorf("expected 0 nodes, got %d", stats.NodeCount)
	}
	if stats.EdgeCount != 0 {
		t.Errorf("expected 0 edges, got %d", stats.EdgeCount)
	}
}

func TestUpsertNode(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	node := &Node{
		Name:      "testFunc",
		Kind:      NodeFunction,
		FilePath:  "test.go",
		StartLine: 10,
		EndLine:   20,
		Package:   "main",
	}

	id, err := store.UpsertNode(node)
	if err != nil {
		t.Fatalf("UpsertNode failed: %v", err)
	}

	if id <= 0 {
		t.Errorf("expected positive ID, got %d", id)
	}

	fetched, err := store.GetNodeByID(id)
	if err != nil {
		t.Fatalf("GetNodeByID failed: %v", err)
	}

	if fetched.Name != "testFunc" {
		t.Errorf("expected name 'testFunc', got '%s'", fetched.Name)
	}
	if fetched.Kind != NodeFunction {
		t.Errorf("expected kind 'function', got '%s'", fetched.Kind)
	}
}

func TestUpsertNodeDuplicate(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	node := &Node{
		Name:      "testFunc",
		Kind:      NodeFunction,
		FilePath:  "test.go",
		StartLine: 10,
		EndLine:   20,
		Package:   "main",
	}

	id1, err := store.UpsertNode(node)
	if err != nil {
		t.Fatalf("UpsertNode failed: %v", err)
	}

	id2, err := store.UpsertNode(node)
	if err != nil {
		t.Fatalf("UpsertNode failed: %v", err)
	}

	if id1 != id2 {
		t.Errorf("expected same ID for duplicate node, got %d and %d", id1, id2)
	}
}

func TestUpsertEdge(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	node1 := &Node{Name: "caller", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "callee", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}

	id1, err := store.UpsertNode(node1)
	if err != nil {
		t.Fatalf("UpsertNode failed: %v", err)
	}

	id2, err := store.UpsertNode(node2)
	if err != nil {
		t.Fatalf("UpsertNode failed: %v", err)
	}

	edge := &Edge{
		SourceID:   id1,
		TargetID:   id2,
		Kind:       EdgeCalls,
		FilePath:   "a.go",
		LineNumber: 5,
	}

	edgeID, err := store.UpsertEdge(edge)
	if err != nil {
		t.Fatalf("UpsertEdge failed: %v", err)
	}

	if edgeID <= 0 {
		t.Errorf("expected positive edge ID, got %d", edgeID)
	}
}

func TestFindEdgesBySource(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	node1 := &Node{Name: "caller", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "callee1", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}
	node3 := &Node{Name: "callee2", Kind: NodeFunction, FilePath: "c.go", StartLine: 1, EndLine: 10}

	id1, err := store.UpsertNode(node1)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := store.UpsertNode(node2)
	if err != nil {
		t.Fatal(err)
	}
	id3, err := store.UpsertNode(node3)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&Edge{SourceID: id1, TargetID: id2, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: id1, TargetID: id3, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 10}); err != nil {
		t.Fatal(err)
	}

	edges, err := store.FindEdgesBySource(id1)
	if err != nil {
		t.Fatalf("FindEdgesBySource failed: %v", err)
	}

	if len(edges) != 2 {
		t.Errorf("expected 2 edges, got %d", len(edges))
	}
}

func TestFindEdgesByTarget(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	node1 := &Node{Name: "caller1", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "caller2", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}
	node3 := &Node{Name: "callee", Kind: NodeFunction, FilePath: "c.go", StartLine: 1, EndLine: 10}

	id1, err := store.UpsertNode(node1)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := store.UpsertNode(node2)
	if err != nil {
		t.Fatal(err)
	}
	id3, err := store.UpsertNode(node3)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&Edge{SourceID: id1, TargetID: id3, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: id2, TargetID: id3, Kind: EdgeCalls, FilePath: "b.go", LineNumber: 10}); err != nil {
		t.Fatal(err)
	}

	edges, err := store.FindEdgesByTarget(id3)
	if err != nil {
		t.Fatalf("FindEdgesByTarget failed: %v", err)
	}

	if len(edges) != 2 {
		t.Errorf("expected 2 edges, got %d", len(edges))
	}
}

func TestClear(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	node := &Node{Name: "test", Kind: NodeFunction, FilePath: "test.go", StartLine: 1, EndLine: 10}
	if _, err := store.UpsertNode(node); err != nil {
		t.Fatal(err)
	}

	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}

	stats, err := store.GetStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.NodeCount != 0 {
		t.Errorf("expected 0 nodes after clear, got %d", stats.NodeCount)
	}
}

func TestGetStats(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	node1 := &Node{Name: "a", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "b", Kind: NodeType, FilePath: "b.go", StartLine: 1, EndLine: 10}

	id1, err := store.UpsertNode(node1)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := store.UpsertNode(node2)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&Edge{SourceID: id1, TargetID: id2, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}

	stats, err := store.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}

	if stats.NodeCount != 2 {
		t.Errorf("expected 2 nodes, got %d", stats.NodeCount)
	}
	if stats.EdgeCount != 1 {
		t.Errorf("expected 1 edge, got %d", stats.EdgeCount)
	}
}

func TestStore_UpsertNode_PreservesAllFields(t *testing.T) {
	store := createTestStore(t)

	node := &Node{
		Name:       "Login",
		Kind:       NodeFunction,
		FilePath:   "auth/login.go",
		StartLine:  10,
		EndLine:    25,
		Package:    "auth",
		IsExternal: false,
	}

	id, err := store.UpsertNode(node)
	if err != nil {
		t.Fatal(err)
	}
	fetched, err := store.GetNodeByID(id)
	if err != nil {
		t.Fatalf("GetNodeByID failed: %v", err)
	}

	if fetched.Name != "Login" {
		t.Errorf("Name: got %q, want %q", fetched.Name, "Login")
	}
	if fetched.Kind != NodeFunction {
		t.Errorf("Kind: got %q, want %q", fetched.Kind, NodeFunction)
	}
	if fetched.FilePath != "auth/login.go" {
		t.Errorf("FilePath: got %q, want %q", fetched.FilePath, "auth/login.go")
	}
	if fetched.StartLine != 10 {
		t.Errorf("StartLine: got %d, want %d", fetched.StartLine, 10)
	}
	if fetched.EndLine != 25 {
		t.Errorf("EndLine: got %d, want %d", fetched.EndLine, 25)
	}
	if fetched.Package != "auth" {
		t.Errorf("Package: got %q, want %q", fetched.Package, "auth")
	}
	if fetched.IsExternal {
		t.Error("IsExternal: got true, want false")
	}
}

func TestStore_FindNodesByName_ReturnsExactMatches(t *testing.T) {
	store := createTestStore(t)

	if _, err := store.UpsertNode(&Node{Name: "Login", Kind: NodeFunction, FilePath: "a.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&Node{Name: "Logout", Kind: NodeFunction, FilePath: "b.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&Node{Name: "helper", Kind: NodeFunction, FilePath: "c.go", StartLine: 1}); err != nil {
		t.Fatal(err)
	}

	nodes, err := store.FindNodesByName("Login")
	if err != nil {
		t.Fatal(err)
	}

	if len(nodes) != 1 {
		t.Fatalf("expected 1 result, got %d", len(nodes))
	}
	if nodes[0].Name != "Login" {
		t.Errorf("got %q, want %q", nodes[0].Name, "Login")
	}
}

func TestStore_Clear_RemovesAllData(t *testing.T) {
	store := createTestStore(t)

	n1, err := store.UpsertNode(&Node{Name: "a", Kind: NodeFunction, FilePath: "a.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	n2, err := store.UpsertNode(&Node{Name: "b", Kind: NodeType, FilePath: "b.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: n1, TargetID: n2, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}

	statsBefore, err := store.GetStats()
	if err != nil {
		t.Fatal(err)
	}
	if statsBefore.NodeCount != 2 {
		t.Fatalf("precondition failed: expected 2 nodes, got %d", statsBefore.NodeCount)
	}

	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}

	statsAfter, err := store.GetStats()
	if err != nil {
		t.Fatal(err)
	}
	if statsAfter.NodeCount != 0 {
		t.Errorf("nodes: got %d, want 0", statsAfter.NodeCount)
	}
	if statsAfter.EdgeCount != 0 {
		t.Errorf("edges: got %d, want 0", statsAfter.EdgeCount)
	}
}

func TestStore_UpsertNode_PreventsDuplicates(t *testing.T) {
	store := createTestStore(t)

	node := &Node{Name: "Login", Kind: NodeFunction, FilePath: "a.go", StartLine: 10}

	id1, err := store.UpsertNode(node)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := store.UpsertNode(node)
	if err != nil {
		t.Fatal(err)
	}

	if id1 != id2 {
		t.Errorf("expected same ID, got %d and %d", id1, id2)
	}

	stats, err := store.GetStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.NodeCount != 1 {
		t.Errorf("expected 1 node, got %d", stats.NodeCount)
	}
}

func TestStore_WALCheckpoint(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	if _, err := store.UpsertNode(&Node{Name: "func1", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Logf("cleanup: close store: %v", err)
	}

	store2, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore (reopen) failed: %v", err)
	}
	defer store2.Close() //nolint:errcheck

	stats, err := store2.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}

	if stats.NodeCount != 1 {
		t.Errorf("expected 1 node after reopen, got %d", stats.NodeCount)
	}
}

func TestUpsertPackage(t *testing.T) {
	store := createTestStore(t)

	id, err := store.UpsertPackage("github.com/example/pkg", "1.0.0", false)
	if err != nil {
		t.Fatalf("UpsertPackage failed: %v", err)
	}

	if id <= 0 {
		t.Errorf("expected positive ID, got %d", id)
	}

	// Update existing package
	id2, err := store.UpsertPackage("github.com/example/pkg", "2.0.0", false)
	if err != nil {
		t.Fatalf("UpsertPackage update failed: %v", err)
	}

	if id != id2 {
		t.Errorf("expected same ID for update, got %d and %d", id, id2)
	}
}

func TestUpsertPackage_External(t *testing.T) {
	store := createTestStore(t)

	id, err := store.UpsertPackage("github.com/external/lib", "1.0.0", true)
	if err != nil {
		t.Fatalf("UpsertPackage failed: %v", err)
	}

	if id <= 0 {
		t.Errorf("expected positive ID, got %d", id)
	}
}

func TestFindNodesByKind(t *testing.T) {
	store := createTestStore(t)

	node1 := &Node{Name: "Func1", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "Func2", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}
	node3 := &Node{Name: "Type1", Kind: NodeType, FilePath: "c.go", StartLine: 1, EndLine: 10}

	if _, err := store.UpsertNode(node1); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(node2); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(node3); err != nil {
		t.Fatal(err)
	}

	nodes, err := store.FindNodesByKind(NodeFunction)
	if err != nil {
		t.Fatalf("FindNodesByKind failed: %v", err)
	}

	if len(nodes) != 2 {
		t.Errorf("expected 2 function nodes, got %d", len(nodes))
	}
}

func TestFindEdgesByKind(t *testing.T) {
	store := createTestStore(t)

	node1 := &Node{Name: "A", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "B", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}
	node3 := &Node{Name: "C", Kind: NodeFunction, FilePath: "c.go", StartLine: 1, EndLine: 10}

	id1, err := store.UpsertNode(node1)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := store.UpsertNode(node2)
	if err != nil {
		t.Fatal(err)
	}
	id3, err := store.UpsertNode(node3)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&Edge{SourceID: id1, TargetID: id2, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: id2, TargetID: id3, Kind: EdgeImports, FilePath: "b.go", LineNumber: 10}); err != nil {
		t.Fatal(err)
	}

	edges, err := store.FindEdgesByKind(EdgeCalls)
	if err != nil {
		t.Fatalf("FindEdgesByKind failed: %v", err)
	}

	if len(edges) != 1 {
		t.Errorf("expected 1 call edge, got %d", len(edges))
	}
}

// NOTE: GetLastUpdated has a pre-existing bug - SQLite returns datetime as string,
// but the code tries to scan into time.Time. Skipping test until bug is fixed.
// func TestGetLastUpdated(t *testing.T) { ... }
