package agent

import (
	"context"
	"strings"
	"testing"
)

// truncatedCall is the exact reply that three measured C1/C3 runs ended on and
// that C4's parser is documented to reject (docs/C4_change_result.md §3):
// the tag has no ">" and no arguments.
const truncatedCall = `<tool name="search" args</tool>`

// TestAgent_UnparseableCallIsNotReturnedAsAnswer pins C12 on the failure the
// C1-only batch hit five times: a reply whose tool call does not parse was
// returned verbatim as the final answer, so `<tool …>` reached stdout. The loop
// must send the parse failure back to the model instead and return the next
// reply's answer.
func TestAgent_UnparseableCallIsNotReturnedAsAnswer(t *testing.T) {
	client := &mockLLMClient{responses: []string{
		truncatedCall,
		"<answer>args.go</answer>",
	}}

	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}

	answer, err := a.Run(context.Background(), "where is PositionalArgs")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "args.go" {
		t.Errorf("answer = %q, want %q", answer, "args.go")
	}
	if strings.Contains(answer, "<tool") {
		t.Errorf("answer still contains the raw tool text: %q", answer)
	}
	if client.calls != 2 {
		t.Fatalf("LLM calls = %d, want 2 (one rejection, then the answer)", client.calls)
	}
	retry := client.seen[1]
	if last := retry[len(retry)-1].Content; !strings.Contains(last, "could not be parsed") {
		t.Errorf("retry message does not name the parse failure: %q", last)
	}
}

// TestAgent_UnparseableCallStopsWithError checks the bound: a model that keeps
// emitting a call the parser rejects must end in an error, not in an infinite
// retry loop and not in the raw text. Both alternatives are wrong: the loop
// would burn every step, and the raw text is exactly the class C12 removes.
func TestAgent_UnparseableCallStopsWithError(t *testing.T) {
	responses := make([]string, 0, 8)
	for i := 0; i < 8; i++ {
		responses = append(responses, truncatedCall)
	}
	client := &mockLLMClient{responses: responses}

	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}

	answer, err := a.Run(context.Background(), "question")
	if err == nil {
		t.Fatalf("Run returned %q, want an error after repeated unparseable calls", answer)
	}
	if !strings.Contains(err.Error(), "unparseable tool call") {
		t.Errorf("error = %q, want it to name the unparseable call", err)
	}
	if client.calls > 4 {
		t.Errorf("LLM calls = %d, want the retry bounded (<= 4)", client.calls)
	}
}

// TestParseToolCall_IgnoresSyntaxInsideAnswer checks the other half of the
// rule: tool syntax the model quotes inside an <answer> block is answer text,
// not a call. Executing it would run a tool the model explicitly chose not to
// call, and guarding on it would turn a correct answer into a rejection.
func TestParseToolCall_IgnoresSyntaxInsideAnswer(t *testing.T) {
	const content = "I checked it.\n<answer>Use <tool name=\"search\" args>{\"query\": \"x\"}</tool> to search.</answer>"

	if call, ok := parseToolCall(content); ok {
		t.Fatalf("parsed a call from inside <answer>: %+v", call)
	}
	if got := extractAnswer(content); !strings.HasPrefix(got, "Use ") {
		t.Errorf("extractAnswer = %q, want the answer text", got)
	}
}

// TestHasToolTagOutsideAnswer pins the distinction the loop relies on: a call
// tag outside an answer is a correctable parse failure, while the same tag
// quoted inside an answer is answer text and must not trigger a retry.
func TestHasToolTagOutsideAnswer(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{
			name:    "tag outside answer",
			content: "Let me search.\n" + `<tool name="search" args>{"query": "x"}`,
			want:    true,
		},
		{
			name:    "tag inside answer",
			content: `<answer>I would call <tool name="search" args>{"query": "x"}</tool> next.</answer>`,
			want:    false,
		},
		{
			name:    "tag after answer block",
			content: `<answer>done</answer><tool name="search" args>{"query": "x"}`,
			want:    true,
		},
		{
			name:    "tag before answer block",
			content: `<tool name="search" args>{"query": "x"}<answer>done</answer>`,
			want:    true,
		},
		{
			name:    "prose mentioning tools",
			content: "The tools available are search, read_file and graph_query.",
			want:    false,
		},
		{
			name:    "unclosed answer keeps the tag outside",
			content: `<answer>I would call <tool name="search" args>{"query": "x"}</tool>`,
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasToolTagOutsideAnswer(tt.content); got != tt.want {
				t.Errorf("hasToolTagOutsideAnswer(%q) = %v, want %v", tt.content, got, tt.want)
			}
		})
	}
}

// quotedLeadingCall is the exact answer text from the C20 batch 1,
// unknown-minimum r3 run: the model pasted the previous tool call at the start
// of its <answer>, and the raw tag reached stdout.
const quotedLeadingCall = `<answer><tool name="find_definition" args>{"name": "MinimumNArgz"}⟩ resulted in NO EXACT DEFINITION.</answer>`

// TestAgent_AnswerStartingWithToolTagIsNotReturned pins the C12 rule for a tag
// inside the answer: only a leading tag is a malformed call attempt, because
// prose may quote the tag later. The loop must retry and return the clean
// answer instead of putting the raw tag on stdout.
func TestAgent_AnswerStartingWithToolTagIsNotReturned(t *testing.T) {
	client := &mockLLMClient{responses: []string{
		quotedLeadingCall,
		"<answer>MinimumNArgz is not defined in the index.</answer>",
	}}
	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}

	answer, err := a.Run(context.Background(), "where is MinimumNArgz")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if strings.Contains(answer, "<tool") {
		t.Errorf("answer contains raw tool syntax: %q", answer)
	}
	if !strings.Contains(answer, "not defined") {
		t.Errorf("answer = %q, want the clean negative answer", answer)
	}
}

// TestSnippetKeepsRuneBoundary checks the truncation used in the failure
// message: it must cut at max bytes without leaving half a rune behind.
func TestSnippetKeepsRuneBoundary(t *testing.T) {
	// "é" is two bytes; a cut at 4 bytes would land inside the second one.
	const text = "aéééé"
	got := snippet(text, 4)
	if got != "aé…" {
		t.Errorf("snippet(%q, 4) = %q, want %q", text, got, "aé…")
	}
	if got := snippet("short", 200); got != "short" {
		t.Errorf("snippet short = %q, want unchanged", got)
	}
}
