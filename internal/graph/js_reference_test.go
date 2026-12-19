package graph

import (
	"testing"

	"github.com/yozhni/teammate/internal/parser"
)

// A call inside a top-level Cucumber callback has no enclosing declaration
// chunk. The fixture mirrors cypress-cucumber@1e217686
// cypress/e2e/step_definitions/login.js:27 and cypress/pages/LoginPage.js:16.
func TestBuilder_TopLevelJavaScriptCallSite(t *testing.T) {
	store := createTestStore(t)
	builder := CreateBuilder(store)

	if _, err := store.UpsertNode(&Node{
		Name: "clickLogin", Kind: NodeFunction,
		FilePath: "cypress/pages/LoginPage.js", StartLine: 16, EndLine: 18,
	}); err != nil {
		t.Fatal(err)
	}

	const file = "cypress/e2e/step_definitions/login.js"
	chunks := []parser.Chunk{
		{Type: parser.ChunkImport, Name: "{\n  Given,\n  When,\n  And,\n  Then,\n}", StartRow: 0, EndRow: 5},
	}
	refs := []parser.Reference{
		{Kind: parser.RefCall, Name: "loginPage.clickLogin", FilePath: file, StartLine: 27, EndLine: 27},
	}

	if err := builder.BuildFromReferences(refs, file, chunks); err != nil {
		t.Fatalf("BuildFromReferences failed: %v", err)
	}

	callers, err := CreateQuery(store).FindReferenceCallers("clickLogin")
	if err != nil {
		t.Fatalf("FindReferenceCallers failed: %v", err)
	}
	if len(callers) != 1 {
		t.Fatalf("callers of clickLogin = %d, want 1 (top-level call site %s:27)", len(callers), file)
	}
	if callers[0].CallSite != file+":27" {
		t.Errorf("call site = %q, want %s:27", callers[0].CallSite, file)
	}
}
