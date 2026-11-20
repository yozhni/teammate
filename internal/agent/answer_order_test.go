package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// recordingTool counts calls so a test can prove whether a call from a mixed
// reply was executed, without depending on the shared mockTool.
type recordingTool struct {
	name  string
	calls int
	args  []string
}

// Name implements Tool.
func (r *recordingTool) Name() string { return r.name }

// Description implements Tool.
func (r *recordingTool) Description() string { return "recording tool: " + r.name }

// Execute implements Tool and records the arguments it was given.
func (r *recordingTool) Execute(_ context.Context, args json.RawMessage) (string, error) {
	r.calls++
	r.args = append(r.args, string(args))
	return "search result for GenManTree", nil
}

// TestAgent_ToolCallBeatsAnswerSameReply pins C6 on the exact reply that lost a
// run in the C4 batch: c4e q8-r1 wrote a valid search call and then answered
// its own question with "the search results will provide…". The answer branch
// used to return before the call ran.
func TestAgent_ToolCallBeatsAnswerSameReply(t *testing.T) {
	const mixed = `To determine which file defines the ` + "`GenManTree`" + ` function, I need to search for the function definition across multiple files. Let's use the search tool with the appropriate arguments.

<tool name="search" args>{"query": "def GenManTree()", "top_k": 8}</tool>

Please allow me some time to execute this search.
<answer>
The search results will provide the files where the ` + "`GenManTree`" + ` function is defined. Once we have the results, I can tell you which file contains the definition of this function.
</answer>`

	client := &mockLLMClient{responses: []string{mixed, "<answer>doc/man_docs.go</answer>"}}
	tool := &recordingTool{name: "search"}

	var trace strings.Builder
	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{tool}
	a.SetDebug(&trace)

	answer, err := a.Run(context.Background(), "where is GenManTree defined")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if tool.calls != 1 {
		t.Fatalf("search calls = %d, want 1 (the call in the mixed reply was dropped)", tool.calls)
	}
	if got := tool.args[0]; got != `{"query": "def GenManTree()", "top_k": 8}` {
		t.Errorf("tool args = %q", got)
	}
	if answer != "doc/man_docs.go" {
		t.Errorf("answer = %q, want the answer that follows the tool result", answer)
	}
	if strings.Contains(answer, "will provide") {
		t.Error("the answer is the filler text from the same reply as the call")
	}
	// The tool result must be sent back before the final answer is requested.
	second := client.seen[1]
	if last := second[len(second)-1].Content; !strings.Contains(last, "Tool result for search") {
		t.Errorf("tool result not fed back to the model: %q", last)
	}
	// The trace must report the tool the loop actually ran, on the step that
	// carried the mixed reply.
	if !strings.Contains(trace.String(), `tool="search"`) {
		t.Errorf("trace should name the executed tool:\n%s", trace.String())
	}
}

// TestAgent_AnswerOnlyStillReturnsAnswer guards the other side of C6: a reply
// with no call is answered directly, without touching a tool.
func TestAgent_AnswerOnlyStillReturnsAnswer(t *testing.T) {
	client := &mockLLMClient{responses: []string{"<answer>args.go</answer>"}}
	tool := &recordingTool{name: "search"}

	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{tool}

	answer, err := a.Run(context.Background(), "question")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "args.go" {
		t.Errorf("answer = %q, want %q", answer, "args.go")
	}
	if tool.calls != 0 {
		t.Errorf("search calls = %d, want 0", tool.calls)
	}
}

// TestAgent_CallAfterAnswerStillRuns covers the reverse block order inside one
// reply: the call is executed even when the <answer> comes first.
func TestAgent_CallAfterAnswerStillRuns(t *testing.T) {
	client := &mockLLMClient{responses: []string{
		"<answer>let me check</answer><tool name=\"search\" args>{\"query\": \"NoArgs\"}</tool>",
		"<answer>args.go</answer>",
	}}
	tool := &recordingTool{name: "search"}

	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{tool}

	answer, err := a.Run(context.Background(), "where is NoArgs")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if tool.calls != 1 {
		t.Fatalf("search calls = %d, want 1", tool.calls)
	}
	if answer != "args.go" {
		t.Errorf("answer = %q, want %q", answer, "args.go")
	}
}

// TestAgent_MalformedCallStillAllowsAnswer keeps the C4 guarantee under C6: a
// reply with a broken call and an <answer> is answered, not executed, and does
// not panic.
func TestAgent_MalformedCallStillAllowsAnswer(t *testing.T) {
	client := &mockLLMClient{responses: []string{
		`<answer>ok</answer><tool name="search" args</tool>`,
	}}
	tool := &recordingTool{name: "search"}

	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{tool}

	answer, err := a.Run(context.Background(), "question")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "ok" {
		t.Errorf("answer = %q, want %q", answer, "ok")
	}
	if tool.calls != 0 {
		t.Errorf("broken call must not execute: calls = %d", tool.calls)
	}
}
