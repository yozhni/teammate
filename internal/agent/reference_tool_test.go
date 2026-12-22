package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
)

// referenceTestSearcher builds a graph with a real declaration, a qualified
// call site and its caller. The shape mirrors cobra: execute is declared in
// command.go and reached through cmd.execute.
func referenceTestSearcher(t *testing.T) *agentSearcher {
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

	if _, err := store.UpsertNode(&graph.Node{
		Name: "execute", Kind: graph.NodeFunction,
		FilePath: "command.go", StartLine: 905, EndLine: 930,
	}); err != nil {
		t.Fatal(err)
	}
	executeCID, err := store.UpsertNode(&graph.Node{
		Name: "ExecuteC", Kind: graph.NodeFunction,
		FilePath: "command.go", StartLine: 1148, EndLine: 1160,
	})
	if err != nil {
		t.Fatal(err)
	}
	refID, err := store.UpsertNode(&graph.Node{
		Name: "cmd.execute", Kind: graph.NodeReference,
		FilePath: "command.go", StartLine: 1148, EndLine: 1148,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertNode(&graph.Node{
		Name: "Execute", Kind: graph.NodeFunction,
		FilePath: "command.go", StartLine: 1067, EndLine: 1080,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: executeCID, TargetID: refID, Kind: graph.EdgeCalls,
		FilePath: "command.go", LineNumber: 1148,
	}); err != nil {
		t.Fatal(err)
	}

	return &agentSearcher{query: graph.CreateQuery(store)}
}

func TestReferenceTool_FollowsQualifiedCallSite(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &ReferenceTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "execute"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	for _, want := range []string{`References for "execute" (name-based):`, "`ExecuteC` at command.go:1148"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "target ") {
		t.Errorf("output leaks a numeric target id:\n%s", out)
	}
}

func TestReferenceTool_QualifiedQuery(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &ReferenceTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "cmd.execute"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "`ExecuteC` at command.go:1148") {
		t.Errorf("expected the qualified target's caller, got %q", out)
	}
}

func TestReferenceTool_CaseSensitive(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &ReferenceTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "Execute"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "No call references found") {
		t.Errorf("Execute must not inherit execute's callers, got %q", out)
	}
}

func TestReferenceTool_NoMatch(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &ReferenceTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "NoSuchSymbol"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "No call references found") {
		t.Errorf("expected a no-match message, got %q", out)
	}
}

func TestReferenceTool_NoGraph(t *testing.T) {
	tool := &ReferenceTool{searcher: &staticSearcher{}}
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "execute"}`)); err == nil {
		t.Fatal("expected an error when the searcher has no graph")
	}
}

func TestGraphQueryTool_CallersUseSharedReferenceFormat(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tool := &GraphQueryTool{searcher: searcher}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"action": "callers", "name": "execute"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "`ExecuteC` at command.go:1148") {
		t.Errorf("callers action did not follow the qualified call site: %q", out)
	}
	if strings.Contains(out, "target ") {
		t.Errorf("callers action leaks a numeric target id: %q", out)
	}
}

// CI E2E run 50744328071 failed search-products-call after the model called
// find_references for a "what does X call" question. The caller output must
// state that it is incoming calls and point to graph_query callees, so a model
// that reaches for the wrong tool can correct course from the result.
func TestReferenceOutput_StatesIncomingAndCalleeRoute(t *testing.T) {
	searcher := referenceTestSearcher(t)
	tools := []struct {
		name string
		tool Tool
		args string
	}{
		{
			name: "find_references",
			tool: &ReferenceTool{searcher: searcher},
			args: `{"name": "execute"}`,
		},
		{
			name: "graph_query callers",
			tool: &GraphQueryTool{searcher: searcher},
			args: `{"action": "callers", "name": "execute"}`,
		},
	}
	for _, tt := range tools {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tt.tool.Execute(context.Background(), json.RawMessage(tt.args))
			if err != nil {
				t.Fatalf("Execute failed: %v", err)
			}
			for _, want := range []string{"incoming", `graph_query action "callees"`} {
				if !strings.Contains(out, want) {
					t.Errorf("caller output missing %q:\n%s", want, out)
				}
			}
		})
	}
}

// moduleCallerSearcher builds the cypress shape from CI E2E run 51036140562:
// clickLogin is declared in cypress/pages/LoginPage.js and called from a
// top-level Cucumber callback in cypress/e2e/step_definitions/login.js, so the
// caller is a module node named login.js.
func moduleCallerSearcher(t *testing.T) *agentSearcher {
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

	if _, err := store.UpsertNode(&graph.Node{
		Name: "clickLogin", Kind: graph.NodeFunction,
		FilePath: "cypress/pages/LoginPage.js", StartLine: 17, EndLine: 19,
	}); err != nil {
		t.Fatal(err)
	}
	callerID, err := store.UpsertNode(&graph.Node{
		Name: "login.js", Kind: graph.NodeModule,
		FilePath: "cypress/e2e/step_definitions/login.js", StartLine: 1, EndLine: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	refID, err := store.UpsertNode(&graph.Node{
		Name: "loginPage.clickLogin", Kind: graph.NodeReference,
		FilePath: "cypress/e2e/step_definitions/login.js", StartLine: 27, EndLine: 27,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertEdge(&graph.Edge{
		SourceID: callerID, TargetID: refID, Kind: graph.EdgeCalls,
		FilePath: "cypress/e2e/step_definitions/login.js", LineNumber: 27,
	}); err != nil {
		t.Fatal(err)
	}
	return &agentSearcher{query: graph.CreateQuery(store)}
}

// TestReferenceTool_GuessedFileDoesNotHideCaller covers the two CI E2E
// 51036140562 cypress login-step-definition failure modes: a guessed file or
// directory qualifier must not turn a real call site into "No call references
// found", and the module caller must be displayed with its full file path
// (attempt 2 answered only "login.js").
func TestReferenceTool_GuessedFileDoesNotHideCaller(t *testing.T) {
	searcher := moduleCallerSearcher(t)
	const path = "cypress/e2e/step_definitions/login.js"
	tests := []struct {
		name       string
		tool       Tool
		args       string
		wantSubstr []string
		wantAbsent []string
	}{
		{
			name: "bare reference shows module caller file path",
			tool: &ReferenceTool{searcher: searcher},
			args: `{"name": "loginPage.clickLogin()"}`,
			wantSubstr: []string{
				"- `" + path + "` at " + path + ":27",
				"Callers: `" + path + "` (1 call site).",
			},
			wantAbsent: []string{"Callers: `login.js`"},
		},
		{
			name: "guessed directory qualifier falls back to outside callers",
			tool: &ReferenceTool{searcher: searcher},
			args: `{"name": "loginPage.clickLogin()", "file": "step_definitions"}`,
			wantSubstr: []string{
				`No callers of "loginPage.clickLogin()" in "step_definitions". Callers outside that file:`,
				path,
			},
			wantAbsent: []string{"No call references found"},
		},
		{
			name: "guessed file path in graph_query callers falls back",
			tool: &GraphQueryTool{searcher: searcher},
			args: `{"action": "callers", "name": "loginPage.clickLogin()", "file": "stepDefinitions/loginPageSteps.js"}`,
			wantSubstr: []string{
				`No callers of "loginPage.clickLogin()" in "stepDefinitions/loginPageSteps.js". Callers outside that file:`,
				path,
			},
			wantAbsent: []string{"No call references found"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tt.tool.Execute(context.Background(), json.RawMessage(tt.args))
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
					t.Errorf("output contains %q:\n%s", absent, out)
				}
			}
		})
	}
}

// TestAgent_ExecutesBodyNameReferenceCallWithGuessedFile is the loop-level
// regression for the malformed body-name tool call and guessed file qualifier
// observed in local reproduction of the cypress login-step-definition failure.
func TestAgent_ExecutesBodyNameReferenceCallWithGuessedFile(t *testing.T) {
	searcher := moduleCallerSearcher(t)
	const call = `<tool>find_references</tool>{"name": "loginPage.clickLogin()", "file": "step_definitions"}`
	client := &mockLLMClient{responses: []string{call, "<answer>cypress/e2e/step_definitions/login.js</answer>"}}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&ReferenceTool{searcher: searcher}}

	answer, err := a.Run(context.Background(), "Which step definition file calls loginPage.clickLogin()?")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "cypress/e2e/step_definitions/login.js" {
		t.Errorf("answer = %q, want cypress/e2e/step_definitions/login.js", answer)
	}
	if client.calls != 2 {
		t.Fatalf("LLM calls = %d, want 2", client.calls)
	}
	second := client.seen[1]
	last := second[len(second)-1].Content
	if !strings.Contains(last, "Tool result for find_references") {
		t.Errorf("body-name call was not executed as a tool call: %q", last)
	}
	if !strings.Contains(last, "cypress/e2e/step_definitions/login.js") {
		t.Errorf("tool result did not expose the caller file path: %q", last)
	}
	if strings.Contains(last, "No call references found") {
		t.Errorf("tool result falsely claimed no callers: %q", last)
	}
}
