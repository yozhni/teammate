package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
)

// definitionTestSearcher builds a searcher backed by a real graph store so the
// tool exercises the same lookup path as production.
func definitionTestSearcher(t *testing.T, nodes []*graph.Node, results []index.Result) *agentSearcher {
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
	for _, node := range nodes {
		if _, err := store.UpsertNode(node); err != nil {
			t.Fatal(err)
		}
	}
	return &agentSearcher{results: results, query: graph.CreateQuery(store)}
}

func TestDefinitionTool_Execute(t *testing.T) {
	commandNode := &graph.Node{
		Name: "Command", Kind: graph.NodeType,
		FilePath: "command.go", StartLine: 50, EndLine: 260,
	}
	executeNode := &graph.Node{
		Name: "Execute", Kind: graph.NodeFunction,
		FilePath: "command.go", StartLine: 900, EndLine: 950,
	}
	searchHit := index.Result{
		FilePath: "command.go", ChunkType: "code_function", ChunkName: "Execute",
		LineStart: 900, LineEnd: 950, Score: 0.5,
	}
	searchDeclaration := index.Result{
		FilePath: "command.go", ChunkType: "function", ChunkName: "Command",
		LineStart: 900, LineEnd: 950, Score: 0.5,
	}

	tests := []struct {
		name         string
		args         string
		nodes        []*graph.Node
		results      []index.Result
		wantContains []string
		wantAbsent   []string
		wantErr      string
	}{
		{
			name:         "bare symbol name finds the declaration",
			args:         `{"name": "Command"}`,
			nodes:        []*graph.Node{commandNode},
			wantContains: []string{"Graph definitions:", "- Command [type] command.go:50-260"},
		},
		{
			name:         "leading kind word is stripped",
			args:         `{"name": "struct Command"}`,
			nodes:        []*graph.Node{commandNode},
			wantContains: []string{"- Command [type] command.go:50-260"},
		},
		{
			name:         "trailing kind words are stripped",
			args:         `{"name": "Command struct definition"}`,
			nodes:        []*graph.Node{commandNode},
			wantContains: []string{"- Command [type] command.go:50-260"},
		},
		{
			name:         "backticks are stripped",
			args:         "{\"name\": \"`Command`\"}",
			nodes:        []*graph.Node{commandNode},
			wantContains: []string{"- Command [type] command.go:50-260"},
		},
		{
			name:         "surrounding whitespace is stripped",
			args:         `{"name": "  Command  "}`,
			nodes:        []*graph.Node{commandNode},
			wantContains: []string{"- Command [type] command.go:50-260"},
		},
		{
			name:         "method kind word is stripped",
			args:         `{"name": "Execute method"}`,
			nodes:        []*graph.Node{executeNode},
			wantContains: []string{"- Execute [function] command.go:900-950"},
		},
		{
			name:         "phrase falls back to the matching token",
			args:         `{"name": "Command in cobra"}`,
			nodes:        []*graph.Node{commandNode},
			wantContains: []string{"- Command [type] command.go:50-260"},
		},
		{
			name:       "kind word alone is rejected",
			args:       `{"name": "struct"}`,
			wantErr:    "holds only a kind word",
			wantAbsent: []string{"Graph definitions:"},
		},
		{
			name:    "empty name is rejected",
			args:    `{"name": ""}`,
			wantErr: `missing required argument "name"`,
		},
		{
			name:    "unknown argument is rejected",
			args:    `{"query": "Command"}`,
			wantErr: `unknown argument "query"; accepted: name`,
		},
		{
			name:    "malformed arguments are rejected",
			args:    `{"name": `,
			wantErr: "parse args",
		},
		{
			name:         "search fallback when the graph has no node",
			args:         `{"name": "Command"}`,
			results:      []index.Result{searchDeclaration},
			wantContains: []string{"Search definitions:", "command.go:900-950"},
			wantAbsent:   []string{"Graph definitions:", "NO EXACT DEFINITION"},
		},
		{
			name:         "near-name search hit on a miss is not offered as the definition",
			args:         `{"name": "NoSuchSymbol"}`,
			results:      []index.Result{searchHit},
			wantContains: []string{"NO EXACT DEFINITION for \"NoSuchSymbol\"", "No exact declaration is in the index."},
			wantAbsent:   []string{"command.go:900-950", "Execute"},
		},
		{
			name:         "no match reports no exact definition",
			args:         `{"name": "NoSuchSymbol"}`,
			wantContains: []string{"NO EXACT DEFINITION for \"NoSuchSymbol\"", "No matching symbols in the index."},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tool := &DefinitionTool{searcher: definitionTestSearcher(t, tc.nodes, tc.results)}

			out, err := tool.Execute(context.Background(), json.RawMessage(tc.args))
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got output %q", tc.wantErr, out)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("expected error containing %q, got %q", tc.wantErr, err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("Execute failed: %v", err)
			}
			for _, want := range tc.wantContains {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
			for _, absent := range tc.wantAbsent {
				if strings.Contains(out, absent) {
					t.Errorf("output unexpectedly contains %q:\n%s", absent, out)
				}
			}
		})
	}
}

func TestDefinitionTool_ExactDeclarationSuppressesSearchNoise(t *testing.T) {
	commandNode := &graph.Node{
		Name: "Command", Kind: graph.NodeType,
		FilePath: "command.go", StartLine: 50, EndLine: 260,
	}
	searchHit := index.Result{
		FilePath: "command.go", ChunkType: "function", ChunkName: "Execute",
		LineStart: 900, LineEnd: 950, Score: 0.5,
	}
	want := index.FormatGraphDefinitions([]*graph.Node{commandNode})

	tool := &DefinitionTool{searcher: definitionTestSearcher(t, []*graph.Node{commandNode}, []index.Result{searchHit})}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "Command"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if out != want {
		t.Errorf("agent output drifted from the shared formatter\nwant:\n%q\ngot:\n%q", want, out)
	}
}

func TestDefinitionTool_NoGraphFallsBackToSearch(t *testing.T) {
	searchHit := index.Result{FilePath: "cobra.go", ChunkType: "variable", ChunkName: "EnablePrefixMatching", LineStart: 30, LineEnd: 30}
	tool := &DefinitionTool{searcher: &staticSearcher{results: []index.Result{searchHit}}}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "EnablePrefixMatching"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "cobra.go:30-30") {
		t.Errorf("expected search fallback output, got %q", out)
	}
	if strings.Contains(out, "NO EXACT DEFINITION") {
		t.Errorf("a real search declaration must not carry the negative header, got %q", out)
	}
	if !strings.Contains(out, "Search definitions:") {
		t.Errorf("expected the search declaration section, got %q", out)
	}
}

func TestNormalizeDefinitionName(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: "Command", want: "Command"},
		{raw: "struct Command", want: "Command"},
		{raw: "Command struct", want: "Command"},
		{raw: "`Command`", want: "Command"},
		{raw: "  Command  ", want: "Command"},
		{raw: "Command struct definition", want: "Command"},
		{raw: "Execute method", want: "Execute"},
		{raw: "Command in cobra", want: "Command in cobra"},
		{raw: "struct", want: ""},
		{raw: "", want: ""},
	}
	for _, tc := range tests {
		if got := normalizeDefinitionName(tc.raw); got != tc.want {
			t.Errorf("normalizeDefinitionName(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestCreateDefaultTools_DefinitionIsFirst(t *testing.T) {
	tools := CreateDefaultTools(nil, 1<<20)
	if len(tools) < 2 {
		t.Fatal("expected at least two tools")
	}
	if got := tools[0].Name(); got != "find_definition" {
		t.Fatalf("first tool = %q, want find_definition", got)
	}
	if got := tools[1].Name(); got != "find_references" {
		t.Fatalf("second tool = %q, want find_references", got)
	}
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name())
	}
	if !strings.Contains(strings.Join(names, ","), "find_definition") {
		t.Fatalf("find_definition missing from tools: %v", names)
	}
}

func TestSystemPrompt_DefinitionRule(t *testing.T) {
	a := &Agent{tools: CreateDefaultTools(nil, 1<<20)}
	prompt := a.buildSystemPrompt()

	const rule = "find_definition with the bare symbol name"
	if !strings.Contains(prompt, rule) {
		t.Fatalf("system prompt is missing the definition rule:\n%s", prompt)
	}
	if count := strings.Count(prompt, rule); count != 1 {
		t.Fatalf("definition rule appears %d times, want 1", count)
	}
}

func TestSystemPrompt_ReferenceAndExactnessRules(t *testing.T) {
	a := &Agent{tools: CreateDefaultTools(nil, 1<<20)}
	prompt := a.buildSystemPrompt()

	rules := []string{
		"find_references with the bare symbol name and read the call site",
		"name every caller exactly as shown",
		"If find_definition begins with NO EXACT DEFINITION, the symbol is not defined",
	}
	for _, rule := range rules {
		if !strings.Contains(prompt, rule) {
			t.Fatalf("system prompt is missing %q:\n%s", rule, prompt)
		}
		if count := strings.Count(prompt, rule); count != 1 {
			t.Fatalf("rule %q appears %d times, want 1", rule, count)
		}
	}
}

// TestAgent_FindDefinitionLoopsBack is the loop-level regression for q4. The
// call and question are copied from the measured runs: c18a/q4-r1 and
// c18b/q4-r1 both opened with exactly this call, and every candidate q4 run
// after it answered command.go. On a70db8a the same question began with
// search "Command" and three of six runs never reached the declaration.
func TestAgent_FindDefinitionLoopsBack(t *testing.T) {
	commandNode := &graph.Node{
		Name: "Command", Kind: graph.NodeType,
		FilePath: "command.go", StartLine: 50, EndLine: 260,
	}
	searcher := definitionTestSearcher(t, []*graph.Node{commandNode}, nil)
	client := &mockLLMClient{responses: []string{
		`<tool name="find_definition" args>{"name": "Command"}</tool>`,
		"<answer>The `Command` struct is defined in `command.go`.</answer>",
	}}

	a := CreateAgent(client, searcher, 1<<20, testBudget)
	answer, err := a.Run(context.Background(), "Which file defines the `Command` struct?")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !strings.Contains(answer, "command.go") {
		t.Errorf("answer does not name command.go: %q", answer)
	}
	if len(client.seen) < 2 {
		t.Fatalf("expected a second LLM step carrying the tool result, got %d steps", len(client.seen))
	}
	var toolResults string
	for _, msg := range client.seen[1] {
		if msg.Role == "user" {
			toolResults += msg.Content
		}
	}
	if !strings.Contains(toolResults, "Command [type] command.go:50-260") {
		t.Errorf("tool result did not reach the model:\n%s", toolResults)
	}
}

// E2E run 50744328071 failed search-products-call because search_products is
// declared in both core/database.py and core/search.py. find_definition had no
// way to select the file named in the question, so the model saw both
// definitions (database.py first) and graph-queried the wrong one. The tool
// must accept the same optional file qualifier as graph_query and
// find_references.
func TestDefinitionTool_FileQualifier(t *testing.T) {
	nodes := []*graph.Node{
		{
			Name: "search_products", Kind: graph.NodeFunction,
			FilePath: "core/database.py", StartLine: 71, EndLine: 155,
		},
		{
			Name: "search_products", Kind: graph.NodeFunction,
			FilePath: "core/search.py", StartLine: 31, EndLine: 38,
		},
	}
	tool := &DefinitionTool{searcher: definitionTestSearcher(t, nodes, nil)}

	tests := []struct {
		name       string
		args       string
		wantSubstr []string
		wantAbsent []string
	}{
		{
			name:       "bare name reports both definitions and disambiguation",
			args:       `{"name": "search_products"}`,
			wantSubstr: []string{"core/database.py:71-155", "core/search.py:31-38", "Multiple definitions found"},
		},
		{
			name:       "file selects the matching definition",
			args:       `{"name": "search_products", "file": "core/search.py"}`,
			wantSubstr: []string{"core/search.py:31-38"},
			wantAbsent: []string{"core/database.py", "Multiple definitions found"},
		},
		{
			name:       "leading dot-slash file matches",
			args:       `{"name": "search_products", "file": "./core/search.py"}`,
			wantSubstr: []string{"core/search.py:31-38"},
			wantAbsent: []string{"core/database.py"},
		},
		{
			name:       "file with no matching declaration is a miss",
			args:       `{"name": "search_products", "file": "core/other.py"}`,
			wantSubstr: []string{`NO EXACT DEFINITION for "search_products"`},
			wantAbsent: []string{"core/database.py", "core/search.py"},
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

// The file qualifier must also scope the search fallback used when the graph
// has no exact declaration, so a same-name result in another file is not
// returned as the definition.
func TestDefinitionTool_SearchFallbackFileQualifier(t *testing.T) {
	results := []index.Result{
		{FilePath: "core/database.py", ChunkType: "variable", ChunkName: "EnablePrefixMatching", LineStart: 10, LineEnd: 10},
		{FilePath: "core/search.py", ChunkType: "variable", ChunkName: "EnablePrefixMatching", LineStart: 20, LineEnd: 20},
	}
	tool := &DefinitionTool{searcher: definitionTestSearcher(t, nil, results)}

	out, err := tool.Execute(context.Background(), json.RawMessage(`{"name": "EnablePrefixMatching", "file": "core/search.py"}`))
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !strings.Contains(out, "core/search.py:20-20") {
		t.Errorf("file-qualified search fallback missing core/search.py:\n%s", out)
	}
	if strings.Contains(out, "core/database.py") {
		t.Errorf("file-qualified search fallback leaked core/database.py:\n%s", out)
	}
}

// E2E run 51036140562 volume-spec-behavior attempt 2 and feature ingestion
// both failed as "not defined in the index": the model guessed a file
// qualifier that did not contain the symbol, and the exact file filter turned
// a real declaration into a false negative. The scoped miss must preserve the
// miss (no other-file declarations leaked) and tell the agent to retry without
// the guessed file before concluding the symbol is undefined.
func TestDefinitionTool_GuessedFileDoesNotHideDeclaration(t *testing.T) {
	nodes := []*graph.Node{
		{
			Name: "_extract_volume_spec", Kind: graph.NodeFunction,
			FilePath: "core/database.py", StartLine: 58, EndLine: 70,
		},
		{
			Name: "teammate_e2e_marker", Kind: graph.NodeFunction,
			FilePath: "core/e2e_feature.py", StartLine: 1, EndLine: 6,
		},
	}
	tool := &DefinitionTool{searcher: definitionTestSearcher(t, nodes, nil)}

	tests := []struct {
		name   string
		args   string
		absent []string
	}{
		{
			name:   "docker_utils.py guess",
			args:   `{"name": "_extract_volume_spec", "file": "docker_utils.py"}`,
			absent: []string{"core/database.py"},
		},
		{
			name:   "feature marker with wrong file",
			args:   `{"name": "teammate_e2e_marker", "file": "core/other.py"}`,
			absent: []string{"core/e2e_feature.py"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tool.Execute(context.Background(), json.RawMessage(tt.args))
			if err != nil {
				t.Fatalf("Execute failed: %v", err)
			}
			for _, want := range []string{`NO EXACT DEFINITION`, "retry find_definition without", `"file"`} {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}
			for _, absent := range tt.absent {
				if strings.Contains(out, absent) {
					t.Errorf("file-scoped miss leaked %q:\n%s", absent, out)
				}
			}
		})
	}
}

// TestAgent_RetriesScopedDefinitionMissWithoutFile is the loop-level regression
// for a guessed file qualifier: the model must see the retry hint, call
// find_definition again without "file", and answer from the recovered
// declaration instead of reporting the symbol as not defined.
func TestAgent_RetriesScopedDefinitionMissWithoutFile(t *testing.T) {
	nodes := []*graph.Node{{
		Name: "_extract_volume_spec", Kind: graph.NodeFunction,
		FilePath: "core/database.py", StartLine: 58, EndLine: 70,
	}}
	searcher := definitionTestSearcher(t, nodes, nil)
	client := &mockLLMClient{responses: []string{
		`<tool name="find_definition" args>{"name": "_extract_volume_spec", "file": "docker_utils.py"}</tool>`,
		`<tool name="find_definition" args>{"name": "_extract_volume_spec"}</tool>`,
		"<answer>It extracts volume specifications in core/database.py.</answer>",
	}}

	a := CreateAgent(client, searcher, 1<<20, testBudget)
	answer, err := a.Run(context.Background(), "What does _extract_volume_spec do?")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !strings.Contains(answer, "core/database.py") {
		t.Errorf("answer = %q, want the recovered declaration", answer)
	}
	if client.calls != 3 {
		t.Fatalf("LLM calls = %d, want 3 (wrong-file call, retry without file, answer)", client.calls)
	}
	firstResult := client.seen[1][len(client.seen[1])-1].Content
	if !strings.Contains(firstResult, "retry find_definition without") {
		t.Errorf("first tool result did not carry the retry hint: %q", firstResult)
	}
	secondResult := client.seen[2][len(client.seen[2])-1].Content
	if !strings.Contains(secondResult, "core/database.py:58-70") {
		t.Errorf("retry without file did not recover the declaration: %q", secondResult)
	}
}
