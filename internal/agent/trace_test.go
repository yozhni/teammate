package agent

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

func TestAgent_DebugTraceRecordsEachStep(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{
		responses: []string{
			`<tool name="search" args>{"query": "auth"}</tool>`,
			"<answer>auth.go</answer>",
		},
	}

	var buf bytes.Buffer
	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "auth.go"}}
	a.SetDebug(&buf)

	if _, err := a.Run(context.Background(), "where is auth"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	out := buf.String()
	for _, want := range []string{
		"[agent] step 0:",
		"msgs=2 ",
		`toolTag=true tool="search"`,
		`{"query": "auth"}`,
		"[agent] step 1:",
		"msgs=4 ",
		"answerTag=true",
		"auth.go",
		"[agent] outcome: answer",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("trace missing %q:\n%s", want, out)
		}
	}
}

func TestAgent_DebugTraceRecordsProseAcceptance(t *testing.T) {
	searcher := createTestSearcher(t)
	// The first call-less reply is sent back for a structured reply; the
	// repeat is accepted as prose, preserving the prose-fallback trace.
	client := &mockLLMClient{responses: []string{"first prose", "first prose"}}

	var buf bytes.Buffer
	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}
	a.SetDebug(&buf)

	if _, err := a.Run(context.Background(), "question"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if out := buf.String(); !strings.Contains(out, "outcome: reply accepted without <answer>") {
		t.Errorf("trace missing prose outcome:\n%s", out)
	}
}

func TestAgent_DebugTraceRecordsMaxSteps(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{responses: []string{
		`<tool name="search" args>{"query": "a"}</tool>`,
		`<tool name="search" args>{"query": "b"}</tool>`,
	}}

	var buf bytes.Buffer
	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "hit"}}
	a.SetMaxSteps(2)
	a.SetDebug(&buf)

	if _, err := a.Run(context.Background(), "question"); err == nil {
		t.Fatal("Run should fail at max steps")
	}
	if out := buf.String(); !strings.Contains(out, "outcome: max steps (2) reached") {
		t.Errorf("trace missing max-steps outcome:\n%s", out)
	}
}

func TestAgent_NoTraceWhenDisabled(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{responses: []string{"<answer>ok</answer>"}}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}

	answer, err := a.Run(context.Background(), "question")
	if err != nil || answer != "ok" {
		t.Fatalf("Run = %q, %v; want ok, nil", answer, err)
	}
}

// TestAgent_TracingOffKeepsAnswerBeforeToolParse pins the rule that C2 does
// not change behavior when tracing is off: an answer wins even when the same
// reply contains a malformed tool call, because that reply is never parsed.
// (With tracing on, the trace's own parse can still hit the pre-existing
// parser panic; docs/C3_change_result.md records it and C4 fixes it.)
func TestAgent_TracingOffKeepsAnswerBeforeToolParse(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{responses: []string{
		`<answer>ok</answer><tool name="search" args</tool>`,
	}}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}

	answer, err := a.Run(context.Background(), "question")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "ok" {
		t.Errorf("answer = %q, want %q", answer, "ok")
	}
}

// TestAgent_TracingOnDoesNotParseAnswerReplies checks that the trace cannot
// crash a run the loop would answer: an answer-bearing reply is never parsed,
// with tracing on or off, so the pre-existing parser panic cannot be reached
// through the trace on such a reply.
func TestAgent_TracingOnDoesNotParseAnswerReplies(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{responses: []string{
		`<answer>ok</answer><tool name="search" args</tool>`,
	}}

	var buf bytes.Buffer
	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}
	a.SetDebug(&buf)

	answer, err := a.Run(context.Background(), "question")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "ok" {
		t.Errorf("answer = %q, want %q", answer, "ok")
	}
	out := buf.String()
	if !strings.Contains(out, `toolTag=true tool=""`) {
		t.Errorf("trace should mark the tag and skip the parse:\n%s", out)
	}
	if !strings.Contains(out, "outcome: answer") {
		t.Errorf("trace missing answer outcome:\n%s", out)
	}
}

// TestAgent_DebugTraceMarksUnparsedToolTag checks the field that separates a
// reply with no tool tag from a reply whose tool tag the parser rejected.
// Both end the run as prose, but they need different fixes.
func TestAgent_DebugTraceMarksUnparsedToolTag(t *testing.T) {
	tests := []struct {
		name    string
		reply   string
		wantTag string
	}{
		{
			name: "tag present but unparsed",
			// C4 accepts the tool_name=… forms, so the fixture is a tag with
			// no JSON object at all — the one family C4 still rejects.
			reply:   `I will search. <tool name="search" args></tool>`,
			wantTag: `toolTag=true tool=""`,
		},
		{
			name:    "no tool tag at all",
			reply:   "I think the answer is in command.go.",
			wantTag: `toolTag=false tool=""`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			searcher := createTestSearcher(t)
			client := &mockLLMClient{responses: []string{tt.reply}}

			var buf bytes.Buffer
			a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
			a.tools = []Tool{&mockTool{name: "search", result: "unused"}}
			a.SetDebug(&buf)

			if _, err := a.Run(context.Background(), "question"); err != nil {
				t.Fatalf("Run failed: %v", err)
			}
			if out := buf.String(); !strings.Contains(out, tt.wantTag) {
				t.Errorf("trace missing %q:\n%s", tt.wantTag, out)
			}
		})
	}
}

// TestAgent_DebugTraceRecordsLLMError checks the LLM-failure outcome line.
func TestAgent_DebugTraceRecordsLLMError(t *testing.T) {
	searcher := createTestSearcher(t)

	var buf bytes.Buffer
	a := CreateAgent(&errorClient{err: errors.New("connection reset")}, searcher, 50*1024*1024, testBudget)
	a.SetDebug(&buf)

	if _, err := a.Run(context.Background(), "question"); err == nil {
		t.Fatal("Run should return the LLM error")
	}
	out := buf.String()
	if !strings.Contains(out, "outcome: llm error at step 0: connection reset") {
		t.Errorf("trace missing llm error outcome:\n%s", out)
	}
}

// TestAgent_BrokenDebugWriterDoesNotBreakRun checks that a failing trace
// writer is dropped instead of failing the run.
func TestAgent_BrokenDebugWriterDoesNotBreakRun(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{responses: []string{"<answer>ok</answer>"}}

	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}
	a.SetDebug(failingWriter{})

	answer, err := a.Run(context.Background(), "question")
	if err != nil {
		t.Fatalf("Run failed with a broken trace writer: %v", err)
	}
	if answer != "ok" {
		t.Errorf("answer = %q, want %q", answer, "ok")
	}
	if a.debug != nil {
		t.Error("debug writer should be dropped after a write error")
	}
}

// TestAgent_DebugTraceRecordsToolCall checks the tool timing line: exactly one
// line per tool call, with the tool name, a duration and an ok status, written
// between the step that asked for the call and the next step.
func TestAgent_DebugTraceRecordsToolCall(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{responses: []string{
		`<tool name="search" args>{"query": "auth"}</tool>`,
		"<answer>auth.go</answer>",
	}}

	var buf bytes.Buffer
	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "auth.go"}}
	a.SetDebug(&buf)

	answer, err := a.Run(context.Background(), "where is auth")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "auth.go" {
		t.Errorf("answer = %q, want %q", answer, "auth.go")
	}

	out := buf.String()
	if n := strings.Count(out, "[agent] tool "); n != 1 {
		t.Errorf("want exactly 1 tool line, got %d:\n%s", n, out)
	}
	for _, want := range []string{
		"[agent] tool search took=",
		" ok\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("trace missing %q:\n%s", want, out)
		}
	}
	toolLine := strings.Index(out, "[agent] tool search")
	nextStep := strings.Index(out, "[agent] step 1:")
	if toolLine < 0 || nextStep < 0 || toolLine > nextStep {
		t.Errorf("tool line should sit between step 0 and step 1:\n%s", out)
	}
}

// TestAgent_DebugTraceRecordsToolError checks that a failing tool is traced as
// error and that the loop still feeds the error back to the model: the run
// ends with the answer of the following step, unchanged by tracing.
func TestAgent_DebugTraceRecordsToolError(t *testing.T) {
	searcher := createTestSearcher(t)
	client := &mockLLMClient{responses: []string{
		`<tool name="read_file" args>{"path": "missing.go"}</tool>`,
		"<answer>fallback.go</answer>",
	}}

	var buf bytes.Buffer
	a := CreateAgent(client, searcher, 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "read_file", err: errors.New("boom")}}
	a.SetDebug(&buf)

	answer, err := a.Run(context.Background(), "read missing.go")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "fallback.go" {
		t.Errorf("answer = %q, want %q", answer, "fallback.go")
	}

	out := buf.String()
	for _, want := range []string{
		"[agent] tool read_file took=",
		" error: boom\n",
		"[agent] outcome: answer",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("trace missing %q:\n%s", want, out)
		}
	}
}

// TestAgent_TraceToolIgnoresZeroStart checks the guard that keeps an untraced
// tool call from being reported with a bogus duration: a zero start writes
// nothing even when tracing is on.
func TestAgent_TraceToolIgnoresZeroStart(t *testing.T) {
	var buf bytes.Buffer
	a := &Agent{}
	a.SetDebug(&buf)
	a.traceTool("search", time.Time{}, nil)

	if buf.Len() != 0 {
		t.Errorf("zero start should write nothing, got %q", buf.String())
	}
}

// TestAgent_TraceToolDropsBrokenWriter checks that a failing tool line drops
// the writer instead of failing the run that is in progress.
func TestAgent_TraceToolDropsBrokenWriter(t *testing.T) {
	a := &Agent{}
	a.SetDebug(failingWriter{})
	a.traceTool("search", time.Now(), nil)

	if a.debug != nil {
		t.Error("debug writer should be dropped after a write error")
	}
}

// failingWriter always returns an error, to exercise the trace failure path.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// errorClient fails every chat call.
type errorClient struct{ err error }

func (e *errorClient) Chat(context.Context, []types.Message, *llm.ChatOptions) (*llm.ChatResponse, error) {
	return nil, e.err
}

func (e *errorClient) ChatStream(context.Context, []types.Message, *llm.ChatOptions, func(llm.ChatResponse) bool) error {
	return e.err
}

func (e *errorClient) Generate(context.Context, string, *llm.GenerateOptions) (*llm.GenerateResponse, error) {
	return nil, e.err
}

func (e *errorClient) Embed(context.Context, []string) ([][]float32, error) { return nil, e.err }

func (e *errorClient) Pull(context.Context, string) error { return e.err }
