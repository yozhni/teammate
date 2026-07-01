package graph

import (
	"path/filepath"
	"testing"

	"github.com/yozhni/teammate/internal/parser"
)

func TestBuilderBuildFromChunks(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	builder := NewBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "main", StartRow: 0, EndRow: 10},
		{Type: parser.ChunkFunction, Name: "helper", StartRow: 12, EndRow: 20},
	}

	err = builder.BuildFromChunks(chunks, "main.go", "main")
	if err != nil {
		t.Fatalf("BuildFromChunks failed: %v", err)
	}

	stats, _ := store.GetStats()
	if stats.NodeCount != 2 {
		t.Errorf("expected 2 nodes, got %d", stats.NodeCount)
	}
}

func TestBuilderBuildFromReferences(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	builder := NewBuilder(store)

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "fmt.Println", FilePath: "main.go", StartLine: 5, IsExternal: true},
		{Kind: parser.RefCall, Name: "helper", FilePath: "main.go", StartLine: 10, IsExternal: false},
	}

	err = builder.BuildFromReferences(refs, "main.go")
	if err != nil {
		t.Fatalf("BuildFromReferences failed: %v", err)
	}

	stats, _ := store.GetStats()
	if stats.NodeCount < 2 {
		t.Errorf("expected at least 2 nodes, got %d", stats.NodeCount)
	}
	if stats.EdgeCount < 2 {
		t.Errorf("expected at least 2 edges, got %d", stats.EdgeCount)
	}
}

func TestQueryFindCallers(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	builder := NewBuilder(store)
	query := NewQuery(store)

	node1 := &Node{Name: "caller", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "callee", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}

	id1, _ := store.UpsertNode(node1)
	id2, _ := store.UpsertNode(node2)

	store.UpsertEdge(&Edge{SourceID: id1, TargetID: id2, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5})

	_ = builder

	callers, err := query.FindCallers(id2)
	if err != nil {
		t.Fatalf("FindCallers failed: %v", err)
	}

	if len(callers) != 1 {
		t.Errorf("expected 1 caller, got %d", len(callers))
	}

	if callers[0].Caller.Name != "caller" {
		t.Errorf("expected caller name 'caller', got '%s'", callers[0].Caller.Name)
	}
}

func TestQueryFindCallees(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	builder := NewBuilder(store)
	query := NewQuery(store)

	node1 := &Node{Name: "caller", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "callee", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}

	id1, _ := store.UpsertNode(node1)
	id2, _ := store.UpsertNode(node2)

	store.UpsertEdge(&Edge{SourceID: id1, TargetID: id2, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5})

	_ = builder

	callees, err := query.FindCallees(id1)
	if err != nil {
		t.Fatalf("FindCallees failed: %v", err)
	}

	if len(callees) != 1 {
		t.Errorf("expected 1 callee, got %d", len(callees))
	}

	if callees[0].Callee.Name != "callee" {
		t.Errorf("expected callee name 'callee', got '%s'", callees[0].Callee.Name)
	}
}

func TestQuerySearchNodes(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	builder := NewBuilder(store)
	query := NewQuery(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "ParseFile", StartRow: 0, EndRow: 10},
		{Type: parser.ChunkFunction, Name: "ParseDirectory", StartRow: 12, EndRow: 20},
		{Type: parser.ChunkFunction, Name: "Helper", StartRow: 22, EndRow: 30},
	}

	err = builder.BuildFromChunks(chunks, "parser.go", "parser")
	if err != nil {
		t.Fatalf("BuildFromChunks failed: %v", err)
	}

	results, err := query.SearchNodes("Parse")
	if err != nil {
		t.Fatalf("SearchNodes failed: %v", err)
	}

	if len(results) != 2 {
		t.Errorf("expected 2 results for 'Parse', got %d", len(results))
	}
}

func TestQueryGetNodeContext(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	builder := NewBuilder(store)
	query := NewQuery(store)

	node1 := &Node{Name: "caller", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "callee", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}
	node3 := &Node{Name: "other", Kind: NodeFunction, FilePath: "c.go", StartLine: 1, EndLine: 10}

	id1, _ := store.UpsertNode(node1)
	id2, _ := store.UpsertNode(node2)
	id3, _ := store.UpsertNode(node3)

	store.UpsertEdge(&Edge{SourceID: id1, TargetID: id2, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5})
	store.UpsertEdge(&Edge{SourceID: id3, TargetID: id2, Kind: EdgeCalls, FilePath: "c.go", LineNumber: 10})

	_ = builder

	context, err := query.GetNodeContext(id2)
	if err != nil {
		t.Fatalf("GetNodeContext failed: %v", err)
	}

	if context.Node.Name != "callee" {
		t.Errorf("expected node name 'callee', got '%s'", context.Node.Name)
	}

	if len(context.Callers) != 2 {
		t.Errorf("expected 2 callers, got %d", len(context.Callers))
	}
}

func TestBuilder_BuildFromChunks_CreatesCorrectNodeTypes(t *testing.T) {
	store := newTestStore(t)
	builder := NewBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "Login", StartRow: 5, EndRow: 15},
		{Type: parser.ChunkTypeDecl, Name: "User", StartRow: 20, EndRow: 30},
		{Type: parser.ChunkImport, Name: "fmt", StartRow: 1, EndRow: 1},
	}

	builder.BuildFromChunks(chunks, "auth/login.go", "auth")

	loginNodes, _ := store.FindNodesByName("Login")
	assertNodeKind(t, loginNodes, NodeFunction)

	userNodes, _ := store.FindNodesByName("User")
	assertNodeKind(t, userNodes, NodeType)

	fmtNodes, _ := store.FindNodesByName("fmt")
	assertNodeKind(t, fmtNodes, NodeImport)
}

func TestBuilder_BuildFromReferences_LinksCallersCorrectly(t *testing.T) {
	store := newTestStore(t)
	builder := NewBuilder(store)
	query := NewQuery(store)

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "Login", FilePath: "main.go", StartLine: 10},
		{Kind: parser.RefCall, Name: "Login", FilePath: "main.go", StartLine: 25},
	}

	builder.BuildFromReferences(refs, "main.go")

	loginNodes, _ := store.FindNodesByName("Login")
	if len(loginNodes) == 0 {
		t.Fatal("Login node not found")
	}

	callers, _ := query.FindCallers(loginNodes[0].ID)
	if len(callers) != 1 {
		t.Errorf("expected 1 caller (same file), got %d", len(callers))
	}

	if callers[0].Caller.Name != "main.go" {
		t.Errorf("expected caller name 'main.go', got '%s'", callers[0].Caller.Name)
	}
}

func TestBuilder_BuildFromReferences_DistinguishesInternalExternal(t *testing.T) {
	store := newTestStore(t)
	builder := NewBuilder(store)

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "helper", FilePath: "main.go", StartLine: 5, IsExternal: false},
		{Kind: parser.RefCall, Name: "fmt.Println", FilePath: "main.go", StartLine: 6, IsExternal: true},
	}

	builder.BuildFromReferences(refs, "main.go")

	helperNodes, _ := store.FindNodesByName("helper")
	if len(helperNodes) == 0 {
		t.Fatal("helper node not found")
	}
	if helperNodes[0].IsExternal {
		t.Error("expected helper to be internal")
	}

	fmtNodes, _ := store.FindNodesByName("fmt.Println")
	if len(fmtNodes) == 0 {
		t.Fatal("fmt.Println node not found")
	}
	if !fmtNodes[0].IsExternal {
		t.Error("expected fmt.Println to be external")
	}
}

func TestBuilder_BuildFromFile_IntegratesChunksAndRefs(t *testing.T) {
	store := newTestStore(t)
	builder := NewBuilder(store)
	query := NewQuery(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "Login", StartRow: 5, EndRow: 20},
		{Type: parser.ChunkFunction, Name: "Helper", StartRow: 22, EndRow: 30},
	}

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "Login", FilePath: "handler.go", StartLine: 10},
	}

	builder.BuildFromFile(chunks, refs, "handler.go")

	stats, _ := store.GetStats()
	if stats.NodeCount < 2 {
		t.Errorf("expected at least 2 nodes, got %d", stats.NodeCount)
	}

	handlerNodes, _ := store.FindNodesByName("handler.go")
	if len(handlerNodes) == 0 {
		t.Fatal("handler.go node not found")
	}

	callees, _ := query.FindCallees(handlerNodes[0].ID)
	if len(callees) == 0 {
		t.Error("expected handler.go to have callees")
	}

	foundLogin := false
	for _, c := range callees {
		if c.Callee.Name == "Login" {
			foundLogin = true
			break
		}
	}
	if !foundLogin {
		t.Error("expected Login to be callee of handler.go")
	}
}
