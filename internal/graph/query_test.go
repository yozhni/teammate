package graph

import (
	"os"
	"path/filepath"
	"strings"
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

func TestQuery_FindImplementors(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// Create interface type
	ifaceID, err := store.UpsertNode(&Node{Name: "Reader", Kind: NodeType, FilePath: "io.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Create implementors
	fileID, err := store.UpsertNode(&Node{Name: "File", Kind: NodeType, FilePath: "file.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	bufferID, err := store.UpsertNode(&Node{Name: "Buffer", Kind: NodeType, FilePath: "buffer.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Create implements edges
	if _, err := store.UpsertEdge(&Edge{SourceID: fileID, TargetID: ifaceID, Kind: EdgeImplements, FilePath: "file.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: bufferID, TargetID: ifaceID, Kind: EdgeImplements, FilePath: "buffer.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}

	implementors, err := query.FindImplementors(ifaceID)
	if err != nil {
		t.Fatalf("FindImplementors failed: %v", err)
	}

	if len(implementors) != 2 {
		t.Errorf("expected 2 implementors, got %d", len(implementors))
	}
}

func TestQuery_FindImplementations(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// Create interface type
	ifaceID, err := store.UpsertNode(&Node{Name: "Reader", Kind: NodeType, FilePath: "io.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Create implementor
	fileID, err := store.UpsertNode(&Node{Name: "File", Kind: NodeType, FilePath: "file.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Create implements edge
	if _, err := store.UpsertEdge(&Edge{SourceID: fileID, TargetID: ifaceID, Kind: EdgeImplements, FilePath: "file.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}

	implementations, err := query.FindImplementations(fileID)
	if err != nil {
		t.Fatalf("FindImplementations failed: %v", err)
	}

	if len(implementations) != 1 {
		t.Errorf("expected 1 implementation, got %d", len(implementations))
	}

	if implementations[0].Implementor.Name != "Reader" {
		t.Errorf("expected implementor 'Reader', got %q", implementations[0].Implementor.Name)
	}
}

func TestQuery_FindPackageDependencies(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// Create package nodes (using nodes, not packages table)
	mainID, err := store.UpsertNode(&Node{Name: "main", Kind: NodePackage, FilePath: "main.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	fmtID, err := store.UpsertNode(&Node{Name: "fmt", Kind: NodePackage, FilePath: "fmt.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	osID, err := store.UpsertNode(&Node{Name: "os", Kind: NodePackage, FilePath: "os.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Create import edges
	if _, err := store.UpsertEdge(&Edge{SourceID: mainID, TargetID: fmtID, Kind: EdgeImports, FilePath: "main.go", LineNumber: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: mainID, TargetID: osID, Kind: EdgeImports, FilePath: "main.go", LineNumber: 2}); err != nil {
		t.Fatal(err)
	}

	deps, err := query.FindPackageDependencies("main")
	if err != nil {
		t.Fatalf("FindPackageDependencies failed: %v", err)
	}

	if len(deps) != 2 {
		t.Errorf("expected 2 dependencies, got %d", len(deps))
	}
}

func TestQuery_FindExternalDependencies(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// Create package nodes
	mainID, err := store.UpsertNode(&Node{Name: "main", Kind: NodePackage, FilePath: "main.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	extID, err := store.UpsertNode(&Node{Name: "github.com/external/lib", Kind: NodePackage, FilePath: "ext.go", StartLine: 1, IsExternal: true})
	if err != nil {
		t.Fatal(err)
	}

	// Create import edge
	if _, err := store.UpsertEdge(&Edge{SourceID: mainID, TargetID: extID, Kind: EdgeImports, FilePath: "main.go", LineNumber: 1}); err != nil {
		t.Fatal(err)
	}

	deps, err := query.FindExternalDependencies("main")
	if err != nil {
		t.Fatalf("FindExternalDependencies failed: %v", err)
	}

	if len(deps) != 1 {
		t.Errorf("expected 1 external dependency, got %d", len(deps))
	}
}

func TestQuery_FindInternalDependencies(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// Create package nodes
	mainID, err := store.UpsertNode(&Node{Name: "main", Kind: NodePackage, FilePath: "main.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	internalID, err := store.UpsertNode(&Node{Name: "github.com/example/internal", Kind: NodePackage, FilePath: "internal.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Create import edge
	if _, err := store.UpsertEdge(&Edge{SourceID: mainID, TargetID: internalID, Kind: EdgeImports, FilePath: "main.go", LineNumber: 1}); err != nil {
		t.Fatal(err)
	}

	deps, err := query.FindInternalDependencies("main")
	if err != nil {
		t.Fatalf("FindInternalDependencies failed: %v", err)
	}

	if len(deps) != 1 {
		t.Errorf("expected 1 internal dependency, got %d", len(deps))
	}
}

func TestQuery_GetStats(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// Add some nodes and edges
	node1ID, err := store.UpsertNode(&Node{Name: "A", Kind: NodeFunction, FilePath: "a.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	node2ID, err := store.UpsertNode(&Node{Name: "B", Kind: NodeFunction, FilePath: "b.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{SourceID: node1ID, TargetID: node2ID, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}

	stats, err := query.GetStats()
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

func TestQuery_FindDeadEdges(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	nodeA, err := store.UpsertNode(&Node{Name: "A", Kind: NodeFunction, FilePath: "a.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	nodeB, err := store.UpsertNode(&Node{Name: "B", Kind: NodeFunction, FilePath: "b.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Valid edge: A -> B
	validEdgeID, err := store.UpsertEdge(&Edge{SourceID: nodeA, TargetID: nodeB, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5})
	if err != nil {
		t.Fatal(err)
	}

	// Insert edge referencing non-existent node (foreign keys not enforced in SQLite by default)
	deadEdgeID, err := store.UpsertEdge(&Edge{SourceID: nodeA, TargetID: 99999, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 10})
	if err != nil {
		t.Fatal(err)
	}

	dead, err := query.FindDeadEdges()
	if err != nil {
		t.Fatalf("FindDeadEdges failed: %v", err)
	}

	if len(dead) != 1 {
		t.Fatalf("expected 1 dead edge, got %d", len(dead))
	}
	if dead[0].ID != deadEdgeID {
		t.Errorf("expected dead edge ID %d, got %d", deadEdgeID, dead[0].ID)
	}

	_ = validEdgeID
}

func TestQuery_FindDeadEdges_NoDeadEdges(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	nodeA, err := store.UpsertNode(&Node{Name: "A", Kind: NodeFunction, FilePath: "a.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	nodeB, err := store.UpsertNode(&Node{Name: "B", Kind: NodeFunction, FilePath: "b.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&Edge{SourceID: nodeA, TargetID: nodeB, Kind: EdgeCalls, FilePath: "a.go", LineNumber: 5}); err != nil {
		t.Fatal(err)
	}

	dead, err := query.FindDeadEdges()
	if err != nil {
		t.Fatalf("FindDeadEdges failed: %v", err)
	}

	if len(dead) != 0 {
		t.Errorf("expected 0 dead edges, got %d", len(dead))
	}
}

func TestQuery_FindNodesWithoutTests(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// Functions without tests
	var err error
	_, err = store.UpsertNode(&Node{Name: "Login", Kind: NodeFunction, FilePath: "auth.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.UpsertNode(&Node{Name: "HandleRequest", Kind: NodeFunction, FilePath: "handler.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Function with a test
	_, err = store.UpsertNode(&Node{Name: "Validate", Kind: NodeFunction, FilePath: "validate.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.UpsertNode(&Node{Name: "TestValidate", Kind: NodeFunction, FilePath: "validate_test.go", StartLine: 1})
	if err != nil {
		t.Fatal(err)
	}

	// External function (should be excluded)
	_, err = store.UpsertNode(&Node{Name: "ExternalFunc", Kind: NodeFunction, FilePath: "ext.go", StartLine: 1, IsExternal: true})
	if err != nil {
		t.Fatal(err)
	}

	withoutTests, err := query.FindNodesWithoutTests(func(path string) bool {
		return strings.HasSuffix(path, "_test.go")
	})
	if err != nil {
		t.Fatalf("FindNodesWithoutTests failed: %v", err)
	}

	names := make(map[string]bool)
	for _, n := range withoutTests {
		names[n.Name] = true
	}

	if !names["Login"] {
		t.Error("expected Login in results")
	}
	if !names["HandleRequest"] {
		t.Error("expected HandleRequest in results")
	}
	if names["Validate"] {
		t.Error("Validate should not be in results (has test)")
	}
	if names["ExternalFunc"] {
		t.Error("ExternalFunc should not be in results (external)")
	}
}

func TestQuery_FindSignatureMismatches(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	dir := t.TempDir()

	// Create a file with a function
	funcFile := filepath.Join(dir, "auth.go")
	if err := os.WriteFile(funcFile, []byte("package main\n\nfunc Login() bool {\n\treturn true\n}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Index it with name "Login"
	nodeID, err := store.UpsertNode(&Node{
		Name:      "Login",
		Kind:      NodeFunction,
		FilePath:  funcFile,
		StartLine: 3,
		EndLine:   5,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = nodeID

	// Rename the function in the file (simulating a rename)
	if err := os.WriteFile(funcFile, []byte("package main\n\nfunc OldLogin() bool {\n\treturn true\n}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	mismatches, err := query.FindSignatureMismatches(50 * 1024 * 1024)
	if err != nil {
		t.Fatalf("FindSignatureMismatches failed: %v", err)
	}

	if len(mismatches) != 1 {
		t.Fatalf("expected 1 mismatch, got %d", len(mismatches))
	}

	if mismatches[0].Expected != "Login" {
		t.Errorf("expected 'Login', got %q", mismatches[0].Expected)
	}
	if mismatches[0].Actual != "func OldLogin() bool {" {
		t.Errorf("expected 'func OldLogin() bool {', got %q", mismatches[0].Actual)
	}
}

func TestQuery_FindSignatureMismatches_NoMismatches(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	dir := t.TempDir()

	funcFile := filepath.Join(dir, "auth.go")
	if err := os.WriteFile(funcFile, []byte("package main\n\nfunc Login() bool {\n\treturn true\n}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := store.UpsertNode(&Node{
		Name:      "Login",
		Kind:      NodeFunction,
		FilePath:  funcFile,
		StartLine: 3,
		EndLine:   5,
	})
	if err != nil {
		t.Fatal(err)
	}

	mismatches, err := query.FindSignatureMismatches(50 * 1024 * 1024)
	if err != nil {
		t.Fatalf("FindSignatureMismatches failed: %v", err)
	}

	if len(mismatches) != 0 {
		t.Errorf("expected 0 mismatches, got %d", len(mismatches))
	}
}

func TestQuery_FindReferenceCallers(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// A real declaration with no direct callers.
	if _, err := store.UpsertNode(&Node{
		Name: "execute", Kind: NodeFunction, FilePath: "command.go", StartLine: 905,
	}); err != nil {
		t.Fatal(err)
	}
	executeCID, err := store.UpsertNode(&Node{
		Name: "ExecuteC", Kind: NodeFunction, FilePath: "command.go", StartLine: 1148,
	})
	if err != nil {
		t.Fatal(err)
	}
	refID, err := store.UpsertNode(&Node{
		Name: "cmd.execute", Kind: NodeReference, FilePath: "command.go", StartLine: 1148,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&Node{
		Name: "Execute", Kind: NodeFunction, FilePath: "command.go", StartLine: 1067,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{
		SourceID: executeCID, TargetID: refID, Kind: EdgeCalls,
		FilePath: "command.go", LineNumber: 1148,
	}); err != nil {
		t.Fatal(err)
	}

	callers, err := query.FindReferenceCallers("execute")
	if err != nil {
		t.Fatalf("FindReferenceCallers failed: %v", err)
	}
	if len(callers) != 1 {
		t.Fatalf("expected 1 caller, got %d", len(callers))
	}
	if callers[0].Caller.Name != "ExecuteC" {
		t.Errorf("caller = %q, want ExecuteC", callers[0].Caller.Name)
	}
	if callers[0].CallSite != "command.go:1148" {
		t.Errorf("call site = %q, want command.go:1148", callers[0].CallSite)
	}

	// Case-sensitive: Execute is a different symbol and has no callers.
	uppercase, err := query.FindReferenceCallers("Execute")
	if err != nil {
		t.Fatalf("FindReferenceCallers(Execute) failed: %v", err)
	}
	if len(uppercase) != 0 {
		t.Errorf("Execute must not inherit execute's callers, got %d", len(uppercase))
	}

	// A qualified query resolves the reference node directly.
	qualified, err := query.FindReferenceCallers("cmd.execute")
	if err != nil {
		t.Fatalf("FindReferenceCallers(cmd.execute) failed: %v", err)
	}
	if len(qualified) != 1 || qualified[0].Caller.Name != "ExecuteC" {
		t.Errorf("qualified query = %+v, want ExecuteC", qualified)
	}
}

func TestQuery_FindReferenceTargets_Cap(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	for i := 0; i < maxReferenceTargets+5; i++ {
		if _, err := store.UpsertNode(&Node{
			Name: "target", Kind: NodeFunction, FilePath: "file.go", StartLine: i + 1,
		}); err != nil {
			t.Fatal(err)
		}
	}

	targets, err := query.FindReferenceTargets("target")
	if err != nil {
		t.Fatalf("FindReferenceTargets failed: %v", err)
	}
	if len(targets) != maxReferenceTargets {
		t.Errorf("got %d targets, want %d", len(targets), maxReferenceTargets)
	}
}

// TestQuery_FindReferenceTargets_QualifiedInput verifies that qualified call
// syntax from a question resolves to the same defined symbol and reference
// nodes as its bare identifier. Exact failing input from CI E2E run 50488207261,
// question login-step-definition: "Which step definition file calls
// `loginPage.clickLogin()`? Answer with the file path."
func TestQuery_FindReferenceTargets_QualifiedInput(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	if _, err := store.UpsertNode(&Node{
		Name: "clickLogin", Kind: NodeFunction, FilePath: "cypress/pages/LoginPage.js", StartLine: 16,
	}); err != nil {
		t.Fatal(err)
	}
	callerID, err := store.UpsertNode(&Node{
		Name: "stepDefinition", Kind: NodeFunction, FilePath: "cypress/e2e/step_definitions/login.js", StartLine: 26,
	})
	if err != nil {
		t.Fatal(err)
	}
	refID, err := store.UpsertNode(&Node{
		Name: "loginPage.clickLogin", Kind: NodeReference, FilePath: "cypress/e2e/step_definitions/login.js", StartLine: 27,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{
		SourceID: callerID, TargetID: refID, Kind: EdgeCalls,
		FilePath: "cypress/e2e/step_definitions/login.js", LineNumber: 27,
	}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		input string
	}{
		{name: "bare", input: "clickLogin"},
		{name: "property access", input: "loginPage.clickLogin"},
		{name: "parenthesized call", input: "loginPage.clickLogin()"},
		{name: "call with arguments", input: "loginPage.clickLogin({x: 1})"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			targets, err := query.FindReferenceTargets(tt.input)
			if err != nil {
				t.Fatalf("FindReferenceTargets(%q) failed: %v", tt.input, err)
			}
			if len(targets) != 2 {
				t.Fatalf("FindReferenceTargets(%q) returned %d targets, want 2", tt.input, len(targets))
			}

			callers, err := query.FindReferenceCallers(tt.input)
			if err != nil {
				t.Fatalf("FindReferenceCallers(%q) failed: %v", tt.input, err)
			}
			if len(callers) != 1 {
				t.Fatalf("FindReferenceCallers(%q) returned %d callers, want 1", tt.input, len(callers))
			}
			if callers[0].Caller.FilePath != "cypress/e2e/step_definitions/login.js" {
				t.Fatalf("FindReferenceCallers(%q) caller = %q, want cypress/e2e/step_definitions/login.js", tt.input, callers[0].Caller.FilePath)
			}
		})
	}
}

func TestLastIdentifierSegment(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{name: "execute", want: "execute"},
		{name: "cmd.execute", want: "execute"},
		{name: "pkg.Func", want: "Func"},
		{name: "Type::method", want: "method"},
		{name: "obj->method", want: "method"},
		{name: "self.get_connection", want: "get_connection"},
		{name: "Type.method.field", want: "field"},
		{name: "::", want: ""},
		{name: "", want: ""},
	}
	for _, tt := range tests {
		if got := lastIdentifierSegment(tt.name); got != tt.want {
			t.Errorf("lastIdentifierSegment(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestQuery_FindReferenceCallers_UnqualifiedCrossFile(t *testing.T) {
	store := createTestStore(t)
	query := CreateQuery(store)

	// Python shape: the declaration is in database.py, the call is an
	// unqualified get_connection() in sync.py.
	if _, err := store.UpsertNode(&Node{
		Name: "get_connection", Kind: NodeFunction, FilePath: "core/database.py", StartLine: 10,
	}); err != nil {
		t.Fatal(err)
	}
	callerID, err := store.UpsertNode(&Node{
		Name: "sync_products", Kind: NodeFunction, FilePath: "core/sync.py", StartLine: 21,
	})
	if err != nil {
		t.Fatal(err)
	}
	refID, err := store.UpsertNode(&Node{
		Name: "get_connection", Kind: NodeReference, FilePath: "core/sync.py", StartLine: 21,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&Edge{
		SourceID: callerID, TargetID: refID, Kind: EdgeCalls,
		FilePath: "core/sync.py", LineNumber: 21,
	}); err != nil {
		t.Fatal(err)
	}

	callers, err := query.FindReferenceCallers("get_connection")
	if err != nil {
		t.Fatalf("FindReferenceCallers failed: %v", err)
	}
	if len(callers) != 1 || callers[0].Caller.Name != "sync_products" {
		t.Errorf("callers = %+v, want sync_products", callers)
	}
}
