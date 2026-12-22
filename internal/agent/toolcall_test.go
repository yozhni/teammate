package agent

import (
	"context"
	"strings"
	"testing"
)

// TestParseToolCall_Forms pins the tool-call shapes observed in real 30-run
// agent batches. Every "content" string below was copied from a saved run
// (stdout or stderr trace) except the truncated cases, which reproduce the
// parser panic found in the C3 prototype (docs/C3_prototype_result.md §4).
func TestParseToolCall_Forms(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantName string
		wantArgs string
		wantOK   bool
	}{
		{
			name:     "exact form",
			content:  `<tool name="search" args>{"query": "auth"}</tool>`,
			wantName: "search", wantArgs: `{"query": "auth"}`, wantOK: true,
		},
		{
			name:     "missing closing tag and extra brace",
			content:  `<tool name="search" args={"query": "PositionalArgs", "top_k": 8}}`,
			wantName: "search", wantArgs: `{"query": "PositionalArgs", "top_k": 8}`, wantOK: true,
		},
		{
			name:     "self-closing slash after JSON",
			content:  `<tool name="search" args>{"query": "PositionalArgs", "top_k": 8} />`,
			wantName: "search", wantArgs: `{"query": "PositionalArgs", "top_k": 8}`, wantOK: true,
		},
		{
			name:     "quoted name with underscore prefix",
			content:  `<tool_name="read_file" args={"path": "command.go", "start_line": 1, "end_line": 50}}</tool_name>`,
			wantName: "read_file", wantArgs: `{"path": "command.go", "start_line": 1, "end_line": 50}`, wantOK: true,
		},
		{
			name:     "unquoted name with equals",
			content:  `<tool_name=read_file args>{"path": "command.go"}`,
			wantName: "read_file", wantArgs: `{"path": "command.go"}`, wantOK: true,
		},
		{
			name:     "space-separated name",
			content:  `<tool_name read_file args>{"path": "command.go"}`,
			wantName: "read_file", wantArgs: `{"path": "command.go"}`, wantOK: true,
		},
		{
			name:     "greater-than inside JSON string",
			content:  `<tool name="search" args>{"query": "a->b"}</tool>`,
			wantName: "search", wantArgs: `{"query": "a->b"}`, wantOK: true,
		},
		{
			name:     "braces inside JSON string",
			content:  `<tool name="search" args>{"query": "func f() { return }"}</tool>`,
			wantName: "search", wantArgs: `{"query": "func f() { return }"}`, wantOK: true,
		},
		{
			name:     "escaped quote inside JSON string",
			content:  `<tool name="search" args>{"query": "say \"hi\" }"}</tool>`,
			wantName: "search", wantArgs: `{"query": "say \"hi\" }"}`, wantOK: true,
		},
		{
			name:     "preamble before the call",
			content:  "Let me look that up. {\"note\": \"not args\"}\n" + `<tool name="graph_query" args={"action": "callees", "name": "PositionalArgs"}>`,
			wantName: "graph_query", wantArgs: `{"action": "callees", "name": "PositionalArgs"}`, wantOK: true,
		},
		{
			name:     "first of two calls wins",
			content:  `<tool name="search" args>{"query": "one"}</tool><tool name="read_file" args>{"path": "two.go"}</tool>`,
			wantName: "search", wantArgs: `{"query": "one"}`, wantOK: true,
		},
		{
			// The C3 panic: no ">" and no arguments.
			name:    "truncated tag with no arguments",
			content: `<tool name="search" args</tool>`,
			wantOK:  false,
		},
		{
			name:    "truncated tag name only",
			content: "<tool_name",
			wantOK:  false,
		},
		{
			name:    "empty arguments",
			content: `<tool name="search" args></tool>`,
			wantOK:  false,
		},
		{
			name:    "no tool tag",
			content: "plain answer",
			wantOK:  false,
		},
		{
			name:    "no name attribute",
			content: `<tool args>{"query": "x"}</tool>`,
			wantOK:  false,
		},
		{
			name:    "unbalanced JSON",
			content: `<tool name="search" args>{"query": "x"</tool>`,
			wantOK:  false,
		},
		{
			name:    "invalid JSON",
			content: `<tool name="search" args>{query: x}</tool>`,
			wantOK:  false,
		},
		{
			name:    "trailing comma JSON",
			content: `<tool name="search" args>{"query": "x",}</tool>`,
			wantOK:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			call, ok := parseToolCall(tt.content)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if call.Name != tt.wantName {
				t.Errorf("name = %q, want %q", call.Name, tt.wantName)
			}
			if call.Args != tt.wantArgs {
				t.Errorf("args = %q, want %q", call.Args, tt.wantArgs)
			}
		})
	}
}

// TestParseToolCall_NoPanicOnTruncatedTag guards the slice-bounds panic that
// three measured runs hit on "<tool name=\"search\" args</tool>".
func TestParseToolCall_NoPanicOnTruncatedTag(t *testing.T) {
	for _, content := range []string{
		`<tool name="search" args</tool>`,
		`<tool name=search args</tool>`,
		`<tool name="search" args`,
		`<tool name="search" args></tool>`,
		`<tool`,
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("parseToolCall(%q) panicked: %v", content, r)
				}
			}()
			parseToolCall(content)
		}()
	}
}

// TestAgent_RecoversFromMalformedToolCall checks the end-to-end effect of C4:
// a reply whose call is missing "</tool>" still runs the tool, and the model's
// next answer is returned.
func TestAgent_RecoversFromMalformedToolCall(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{
			`To find it I will search. <tool name="search" args={"query": "PositionalArgs", "top_k": 8}}`,
			"<answer>It is in args.go.</answer>",
		},
	}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "found args.go"}}

	answer, err := a.Run(context.Background(), "where is PositionalArgs")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "It is in args.go." {
		t.Errorf("answer = %q, want %q", answer, "It is in args.go.")
	}
	second := client.seen[1]
	if !strings.Contains(second[len(second)-1].Content, "Tool result for search") {
		t.Errorf("tool result not sent back to the model: %q", second[len(second)-1].Content)
	}
}

// TestAgent_TruncatedCallNoLongerCrashes checks the crash the old parser had.
// C12 changed what a truncated tag ends as: it used to be returned verbatim as
// prose, which is the raw-call leak; now it is sent back to the model and the
// next reply ends the run. The no-panic and trace assertions are unchanged.
func TestAgent_TruncatedCallNoLongerCrashes(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{responses: []string{`<tool name="search" args</tool>`}}

	var buf strings.Builder
	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}
	a.SetDebug(&buf)

	answer, err := a.Run(context.Background(), "question")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "done" {
		t.Errorf("answer = %q, want the next reply's answer %q", answer, "done")
	}
	if strings.Contains(answer, "<tool") {
		t.Errorf("answer = %q, want the truncated call not echoed", answer)
	}
	if out := buf.String(); !strings.Contains(out, `toolTag=true tool=""`) {
		t.Errorf("trace should mark the unparsed tag:\n%s", out)
	}
}

// TestParseToolCall_C3MeasuredRejections pins the seven call forms that the C3
// binary (sha256 f171e6ad…) rejected in the two measured batches
// (`$T/measure/c3d`, `$T/measure/c3e`). Each string is copied verbatim out of
// the saved trace, trailing glyph included, and each must parse under C4 —
// this is the fix for exactly those runs, not for a synthetic shape.
func TestParseToolCall_C3MeasuredRejections(t *testing.T) {
	tests := []struct {
		batch   string
		run     string
		content string
		want    string
		wantArg string
	}{
		{
			batch: "c3d", run: "q2-r2",
			content: `<tool name="search" args={"query": "ParseFlags", "top_k": 8}}/>`,
			want:    "search", wantArg: `{"query": "ParseFlags", "top_k": 8}`,
		},
		{
			batch: "c3d", run: "q4-r1",
			content: `<tool name="search" args>{"query": "struct Command"}⟩`,
			want:    "search", wantArg: `{"query": "struct Command"}`,
		},
		{
			batch: "c3d", run: "q9-r3",
			content: `<tool name="graph_query" args>{"action": "implementors", "name": "EnablePrefixMatching"}腮`,
			want:    "graph_query", wantArg: `{"action": "implementors", "name": "EnablePrefixMatching"}`,
		},
		{
			batch: "c3e", run: "q1-r3",
			content: `<tool name="graph_query" args>{"action": "implementors", "name": "Execute"}>`,
			want:    "graph_query", wantArg: `{"action": "implementors", "name": "Execute"}`,
		},
		{
			batch: "c3e", run: "q2-r2",
			content: `<tool_name search args={"query": "ParseFlags", "top_k": 8}></tool_name>`,
			want:    "search", wantArg: `{"query": "ParseFlags", "top_k": 8}`,
		},
		{
			batch: "c3e", run: "q3-r3",
			content: `<tool name="search" args={"query": "PositionalArgs", "top_k": 8} />`,
			want:    "search", wantArg: `{"query": "PositionalArgs", "top_k": 8}`,
		},
		{
			batch: "c3e", run: "q8-r1",
			content: `<tool name="graph_query" args>{"action": "callers", "name": "GenManTree"}>`,
			want:    "graph_query", wantArg: `{"action": "callers", "name": "GenManTree"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.batch+"/"+tt.run, func(t *testing.T) {
			call, ok := parseToolCall(tt.content)
			if !ok {
				t.Fatalf("C4 rejected a call that C3 lost: %q", tt.content)
			}
			if call.Name != tt.want {
				t.Errorf("name = %q, want %q", call.Name, tt.want)
			}
			if call.Args != tt.wantArg {
				t.Errorf("args = %q, want %q", call.Args, tt.wantArg)
			}
		})
	}
}

// E2E run fail on the AIFinder search-products-call question emitted the
// XML-attribute call form below three times in a row. The parser rejected it
// as malformed and the run exited before the answer. The exact reply is pinned
// here; the attribute form carries the first "name" as the tool and the later
// duplicate "name" as the symbol argument.
func TestParseToolCall_XMLAttributeArguments(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantName string
		wantArgs string
		wantOK   bool
	}{
		{
			name:     "exact E2E failure with repeated name",
			content:  `<tool name="graph_query" action="callees" name="search_products" file="core/search.py"></tool>`,
			wantName: "graph_query",
			wantArgs: `{"action":"callees","file":"core/search.py","name":"search_products"}`,
			wantOK:   true,
		},
		{
			name:     "self-closing attribute call",
			content:  `<tool name="find_definition" name="search_products" file="./core/search.py" />`,
			wantName: "find_definition",
			wantArgs: `{"file":"./core/search.py","name":"search_products"}`,
			wantOK:   true,
		},
		{
			name:     "single quoted attributes",
			content:  `<tool name='read_file' path='core/search.py'>`,
			wantName: "read_file",
			wantArgs: `{"path":"core/search.py"}`,
			wantOK:   true,
		},
		{
			name:    "name only without arguments is still rejected",
			content: `<tool name="graph_query"></tool>`,
			wantOK:  false,
		},
		{
			name:     "exact E2E body-name form",
			content:  `<tool>find_definition</tool>{"name": "_extract_volume_spec"}`,
			wantName: "find_definition",
			wantArgs: `{"name": "_extract_volume_spec"}`,
			wantOK:   true,
		},
		{
			name:    "body-name with invalid JSON is rejected",
			content: `<tool>find_definition</tool>{"name": }`,
			wantOK:  false,
		},
		{
			name:     "args marker with JSON inside tag",
			content:  `<tool>find_references args>{"name": "loginPage.clickLogin"}</tool>`,
			wantName: "find_references",
			wantArgs: `{"name": "loginPage.clickLogin"}`,
			wantOK:   true,
		},
		{
			name:     "body-name with attributes inside tag",
			content:  `<tool>find_definition name="loginPage.clickLogin" file="src/steps/*.js"</tool>`,
			wantName: "find_definition",
			wantArgs: `{"file":"src/steps/*.js","name":"loginPage.clickLogin"}`,
			wantOK:   true,
		},
		{
			name:    "args marker with invalid JSON is rejected",
			content: `<tool>find_references args>{"name": }</tool>`,
			wantOK:  false,
		},
		{
			name:    "malformed attribute without equals is rejected",
			content: `<tool name="graph_query" action callees></tool>`,
			wantOK:  false,
		},
		{
			name:    "unclosed quoted attribute is rejected",
			content: `<tool name="graph_query" action="callees></tool>`,
			wantOK:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			call, ok := parseToolCall(tt.content)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v (call=%+v)", ok, tt.wantOK, call)
			}
			if !ok {
				return
			}
			if call.Name != tt.wantName {
				t.Errorf("name = %q, want %q", call.Name, tt.wantName)
			}
			if call.Args != tt.wantArgs {
				t.Errorf("args = %q, want %q", call.Args, tt.wantArgs)
			}
		})
	}
}

// TestAgent_ExecutesXMLAttributeToolCall is the loop-level regression for the
// exact reply from the failing E2E search-products-call run: the call must
// execute as a tool call in step 0, not be rejected and retried as malformed.
func TestAgent_ExecutesXMLAttributeToolCall(t *testing.T) {
	const call = `<tool name="graph_query" action="callees" name="search_products" file="core/search.py"></tool>`
	client := &mockLLMClient{responses: []string{call, "<answer>pg_search</answer>"}}

	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "graph_query", result: "Callees of search_products in core/search.py:31:\n- pg_search at core/search.py:34\n"}}

	answer, err := a.Run(context.Background(), "Which function does search_products in core/search.py call?")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "pg_search" {
		t.Errorf("answer = %q, want %q", answer, "pg_search")
	}
	if client.calls != 2 {
		t.Fatalf("LLM calls = %d, want 2", client.calls)
	}
	second := client.seen[1]
	if last := second[len(second)-1].Content; !strings.Contains(last, "Tool result for graph_query") {
		t.Errorf("XML-attribute call was not executed as a tool call: %q", last)
	}
}
