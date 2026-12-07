package graph

import (
	"path/filepath"
	"testing"

	"github.com/yozhni/teammate/internal/parser"
)

func TestBuilderBuildFromChunks(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	builder := CreateBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "main", StartRow: 0, EndRow: 10},
		{Type: parser.ChunkFunction, Name: "helper", StartRow: 12, EndRow: 20},
	}

	err = builder.BuildFromChunks(chunks, "main.go", "main")
	if err != nil {
		t.Fatalf("BuildFromChunks failed: %v", err)
	}

	stats, err := store.GetStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.NodeCount != 2 {
		t.Errorf("expected 2 nodes, got %d", stats.NodeCount)
	}
}

func TestBuilderBuildFromReferences(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	builder := CreateBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "main", StartRow: 0, EndRow: 20},
	}

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "fmt.Println", FilePath: "main.go", StartLine: 5, IsExternal: true},
		{Kind: parser.RefCall, Name: "helper", FilePath: "main.go", StartLine: 10, IsExternal: false},
	}

	err = builder.BuildFromReferences(refs, "main.go", chunks)
	if err != nil {
		t.Fatalf("BuildFromReferences failed: %v", err)
	}

	stats, err := store.GetStats()
	if err != nil {
		t.Fatal(err)
	}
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

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	query := CreateQuery(store)

	node1 := &Node{Name: "caller", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "callee", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}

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

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	query := CreateQuery(store)

	node1 := &Node{Name: "caller", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "callee", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}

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

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	builder := CreateBuilder(store)
	query := CreateQuery(store)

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

	store, err := CreateStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close() //nolint:errcheck

	query := CreateQuery(store)

	node1 := &Node{Name: "caller", Kind: NodeFunction, FilePath: "a.go", StartLine: 1, EndLine: 10}
	node2 := &Node{Name: "callee", Kind: NodeFunction, FilePath: "b.go", StartLine: 1, EndLine: 10}
	node3 := &Node{Name: "other", Kind: NodeFunction, FilePath: "c.go", StartLine: 1, EndLine: 10}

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
	if _, err := store.UpsertEdge(&Edge{SourceID: id3, TargetID: id2, Kind: EdgeCalls, FilePath: "c.go", LineNumber: 10}); err != nil {
		t.Fatal(err)
	}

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
	store := createTestStore(t)
	builder := CreateBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "Login", StartRow: 5, EndRow: 15},
		{Type: parser.ChunkTypeDecl, Name: "User", StartRow: 20, EndRow: 30},
		{Type: parser.ChunkImport, Name: "fmt", StartRow: 1, EndRow: 1},
	}

	if err := builder.BuildFromChunks(chunks, "auth/login.go", "auth"); err != nil {
		t.Fatal(err)
	}

	loginNodes, err := store.FindNodesByName("Login")
	if err != nil {
		t.Fatal(err)
	}
	assertNodeKind(t, loginNodes, NodeFunction)

	userNodes, err := store.FindNodesByName("User")
	if err != nil {
		t.Fatal(err)
	}
	assertNodeKind(t, userNodes, NodeType)

	fmtNodes, err := store.FindNodesByName("fmt")
	if err != nil {
		t.Fatal(err)
	}
	assertNodeKind(t, fmtNodes, NodeImport)
}

func TestBuilder_BuildFromReferences_LinksCallersCorrectly(t *testing.T) {
	store := createTestStore(t)
	builder := CreateBuilder(store)
	query := CreateQuery(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "main", StartRow: 0, EndRow: 30},
	}

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "Login", FilePath: "main.go", StartLine: 10},
		{Kind: parser.RefCall, Name: "Login", FilePath: "main.go", StartLine: 25},
	}

	if err := builder.BuildFromReferences(refs, "main.go", chunks); err != nil {
		t.Fatal(err)
	}

	loginNodes, err := store.FindNodesByName("Login")
	if err != nil {
		t.Fatal(err)
	}
	if len(loginNodes) == 0 {
		t.Fatal("Login node not found")
	}

	callers, err := query.FindCallers(loginNodes[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(callers) != 1 {
		t.Errorf("expected 1 caller (same file), got %d", len(callers))
	}

	if callers[0].Caller.Name != "main" {
		t.Errorf("expected caller name 'main', got '%s'", callers[0].Caller.Name)
	}
}

func TestBuilder_BuildFromReferences_DistinguishesInternalExternal(t *testing.T) {
	store := createTestStore(t)
	builder := CreateBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "main", StartRow: 0, EndRow: 10},
	}

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "helper", FilePath: "main.go", StartLine: 5, IsExternal: false},
		{Kind: parser.RefCall, Name: "fmt.Println", FilePath: "main.go", StartLine: 6, IsExternal: true},
	}

	if err := builder.BuildFromReferences(refs, "main.go", chunks); err != nil {
		t.Fatal(err)
	}

	helperNodes, err := store.FindNodesByName("helper")
	if err != nil {
		t.Fatal(err)
	}
	if len(helperNodes) == 0 {
		t.Fatal("helper node not found")
	}
	if helperNodes[0].IsExternal {
		t.Error("expected helper to be internal")
	}

	fmtNodes, err := store.FindNodesByName("fmt.Println")
	if err != nil {
		t.Fatal(err)
	}
	if len(fmtNodes) == 0 {
		t.Fatal("fmt.Println node not found")
	}
	if !fmtNodes[0].IsExternal {
		t.Error("expected fmt.Println to be external")
	}
}

func TestBuilder_GetStats(t *testing.T) {
	store := createTestStore(t)
	builder := CreateBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "main", StartRow: 0, EndRow: 10},
	}

	if err := builder.BuildFromChunks(chunks, "main.go", "main"); err != nil {
		t.Fatal(err)
	}

	stats, err := builder.GetStats()
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}

	if stats.NodeCount != 1 {
		t.Errorf("expected 1 node, got %d", stats.NodeCount)
	}
}

func TestBuilder_BuildFromFile_IntegratesChunksAndRefs(t *testing.T) {
	store := createTestStore(t)
	builder := CreateBuilder(store)
	query := CreateQuery(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "Login", StartRow: 5, EndRow: 20},
		{Type: parser.ChunkFunction, Name: "Helper", StartRow: 22, EndRow: 30},
	}

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "Helper", FilePath: "handler.go", StartLine: 10},
	}

	err := builder.BuildFromFile(chunks, refs, "handler.go")
	if err != nil {
		t.Fatalf("BuildFromFile failed: %v", err)
	}

	stats, err := store.GetStats()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Stats: nodes=%d, edges=%d", stats.NodeCount, stats.EdgeCount)

	allNodes, err := store.FindNodesByName("Login")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Login nodes: %d", len(allNodes))
	for _, n := range allNodes {
		t.Logf("  Login node: name=%s kind=%s file=%s start=%d end=%d", n.Name, n.Kind, n.FilePath, n.StartLine, n.EndLine)
	}

	allNodes, err = store.FindNodesByName("Helper")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Helper nodes: %d", len(allNodes))
	for _, n := range allNodes {
		t.Logf("  Helper node: name=%s kind=%s file=%s start=%d end=%d", n.Name, n.Kind, n.FilePath, n.StartLine, n.EndLine)
	}

	helperNodes, err := store.FindNodesByName("Helper")
	if err != nil {
		t.Fatal(err)
	}
	if len(helperNodes) == 0 {
		t.Fatal("Helper node not found")
	}

	callers, err := query.FindCallers(helperNodes[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Helper callers: %d", len(callers))
	if len(callers) == 0 {
		t.Error("expected Helper to have callers")
	}

	foundLogin := false
	for _, c := range callers {
		t.Logf("  caller: %s at %s", c.Caller.Name, c.CallSite)
		if c.Caller.Name == "Login" {
			foundLogin = true
			break
		}
	}
	if !foundLogin {
		t.Error("expected Login to be caller of Helper")
	}
}

func TestBuilder_UnresolvedCallCreatesReferenceNode(t *testing.T) {
	store := createTestStore(t)
	builder := CreateBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "caller", StartRow: 230, EndRow: 245},
	}
	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "MinimumNArgs", FilePath: "completions.go", StartLine: 238, EndLine: 238},
	}

	if err := builder.BuildFromReferences(refs, "completions.go", chunks); err != nil {
		t.Fatalf("BuildFromReferences failed: %v", err)
	}

	nodes, err := store.FindNodesByName("MinimumNArgs")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("expected 1 node, got %d", len(nodes))
	}
	if nodes[0].Kind != NodeReference {
		t.Errorf("unresolved call kind = %q, want %q", nodes[0].Kind, NodeReference)
	}
}

func TestBuilder_SameFileDefinitionIsNotAReference(t *testing.T) {
	store := createTestStore(t)
	builder := CreateBuilder(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "helper", StartRow: 0, EndRow: 5},
	}
	if err := builder.BuildFromChunks(chunks, "helper.go", "main"); err != nil {
		t.Fatalf("BuildFromChunks failed: %v", err)
	}

	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "helper", FilePath: "helper.go", StartLine: 3, EndLine: 3},
	}
	if err := builder.BuildFromReferences(refs, "helper.go", chunks); err != nil {
		t.Fatalf("BuildFromReferences failed: %v", err)
	}

	nodes, err := store.FindNodesByName("helper")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("expected the definition node only, got %d nodes", len(nodes))
	}
	if nodes[0].Kind != NodeFunction {
		t.Errorf("same-file call kind = %q, want %q", nodes[0].Kind, NodeFunction)
	}
}
