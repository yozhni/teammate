package graph

import (
	"testing"

	"github.com/yozhni/teammate/internal/parser"
)

func TestQuery_FindCallers_MultipleCallersSameFunction(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	loginID, err := store.UpsertNode(&Node{Name: "Login", Kind: NodeFunction, FilePath: "auth/login.go", StartLine: 5})
	if err != nil {
		t.Fatal(err)
	}

	caller1ID, err := store.UpsertNode(&Node{Name: "main", Kind: NodeFunction, FilePath: "main.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	caller2ID, err := store.UpsertNode(&Node{Name: "handler", Kind: NodeFunction, FilePath: "handler.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	caller3ID, err := store.UpsertNode(&Node{Name: "service", Kind: NodeFunction, FilePath: "service.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&Edge{SourceID: caller1ID, TargetID: loginID, Kind: EdgeCalls, FilePath: "main.go", LineNumber: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: caller2ID, TargetID: loginID, Kind: EdgeCalls, FilePath: "handler.go", LineNumber: 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: caller3ID, TargetID: loginID, Kind: EdgeCalls, FilePath: "service.go", LineNumber: 30}); err != nil {
		t.Fatal(err)
	}

	callers, err := query.FindCallers(loginID)
	if err != nil {
		t.Fatalf("FindCallers failed: %v", err)
	}

	if len(callers) != 3 {
		t.Errorf("expected 3 callers, got %d", len(callers))
	}

	callerNames := map[string]bool{}
	for _, c := range callers {
		callerNames[c.Caller.Name] = true
	}
	for _, expected := range []string{"main", "handler", "service"} {
		if !callerNames[expected] {
			t.Errorf("missing caller: %s", expected)
		}
	}
}

func TestQuery_FindCallees_ChainOfCalls(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	mainID, err := store.UpsertNode(&Node{Name: "main", Kind: NodeFunction, FilePath: "main.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	helperID, err := store.UpsertNode(&Node{Name: "helper", Kind: NodeFunction, FilePath: "helper.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	validateID, err := store.UpsertNode(&Node{Name: "validate", Kind: NodeFunction, FilePath: "validate.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&Edge{SourceID: mainID, TargetID: helperID, Kind: EdgeCalls, FilePath: "main.go", LineNumber: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: helperID, TargetID: validateID, Kind: EdgeCalls, FilePath: "helper.go", LineNumber: 20}); err != nil {
		t.Fatal(err)
	}

	mainCallees, err := query.FindCallees(mainID)
	if err != nil {
		t.Fatal(err)
	}
	if len(mainCallees) != 1 {
		t.Errorf("main: expected 1 callee, got %d", len(mainCallees))
	}
	if mainCallees[0].Callee.Name != "helper" {
		t.Errorf("main's callee: got %q, want %q", mainCallees[0].Callee.Name, "helper")
	}

	helperCallees, err := query.FindCallees(helperID)
	if err != nil {
		t.Fatal(err)
	}
	if len(helperCallees) != 1 {
		t.Errorf("helper: expected 1 callee, got %d", len(helperCallees))
	}
	if helperCallees[0].Callee.Name != "validate" {
		t.Errorf("helper's callee: got %q, want %q", helperCallees[0].Callee.Name, "validate")
	}
}

func TestQuery_SearchNodes_PartialMatch(t *testing.T) {
	store := createTestStore(t)
	builder := CreateBuilder(store)
	query := CreateQuery(store)

	chunks := []parser.Chunk{
		{Type: parser.ChunkFunction, Name: "Login", StartRow: 0, EndRow: 10},
		{Type: parser.ChunkFunction, Name: "Logout", StartRow: 12, EndRow: 20},
		{Type: parser.ChunkFunction, Name: "Helper", StartRow: 22, EndRow: 30},
	}
	if err := builder.BuildFromChunks(chunks, "auth.go", "auth"); err != nil {
		t.Fatal(err)
	}

	results, err := query.SearchNodes("log")
	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 2 {
		t.Errorf("expected 2 results for 'log', got %d", len(results))
	}

	names := map[string]bool{}
	for _, r := range results {
		names[r.Name] = true
	}
	if !names["Login"] {
		t.Error("expected Login in results")
	}
	if !names["Logout"] {
		t.Error("expected Logout in results")
	}
}

func TestQuery_GetNodeContext_CompleteContext(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	mainID, err := store.UpsertNode(&Node{Name: "main", Kind: NodeFunction, FilePath: "main.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	loginID, err := store.UpsertNode(&Node{Name: "Login", Kind: NodeFunction, FilePath: "auth/login.go", StartLine: 5})
	if err != nil {
		t.Fatal(err)
	}
	helperID, err := store.UpsertNode(&Node{Name: "helper", Kind: NodeFunction, FilePath: "helper.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&Edge{SourceID: mainID, TargetID: loginID, Kind: EdgeCalls, FilePath: "main.go", LineNumber: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: loginID, TargetID: helperID, Kind: EdgeCalls, FilePath: "auth/login.go", LineNumber: 15}); err != nil {
		t.Fatal(err)
	}

	ctx, err := query.GetNodeContext(loginID)
	if err != nil {
		t.Fatalf("GetNodeContext failed: %v", err)
	}

	if ctx.Node.Name != "Login" {
		t.Errorf("Node.Name: got %q, want %q", ctx.Node.Name, "Login")
	}

	if len(ctx.Callers) != 1 {
		t.Errorf("Callers: expected 1, got %d", len(ctx.Callers))
	}
	if ctx.Callers[0].Caller.Name != "main" {
		t.Errorf("Caller: got %q, want %q", ctx.Callers[0].Caller.Name, "main")
	}

	if len(ctx.Callees) != 1 {
		t.Errorf("Callees: expected 1, got %d", len(ctx.Callees))
	}
	if ctx.Callees[0].Callee.Name != "helper" {
		t.Errorf("Callee: got %q, want %q", ctx.Callees[0].Callee.Name, "helper")
	}
}

func TestQuery_FindCallers_NoCallers(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	soloID, err := store.UpsertNode(&Node{Name: "orphan", Kind: NodeFunction, FilePath: "orphan.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	callers, err := query.FindCallers(soloID)
	if err != nil {
		t.Fatalf("FindCallers failed: %v", err)
	}

	if len(callers) != 0 {
		t.Errorf("expected 0 callers, got %d", len(callers))
	}
}
