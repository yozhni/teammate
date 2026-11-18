package agent

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

// SetDebug writes a per-step trace of the agent loop to w. Pass nil to turn
// tracing off. The trace includes the raw model reply of every step.
func (a *Agent) SetDebug(w io.Writer) {
	a.debug = w
}

// traceStep writes one LLM call of the agent loop to the debug writer.
// The tool name is parsed here, so that tracing never changes which reply the
// loop accepts: with tracing off this function returns before parsing.
// toolTag tells whether the reply contains a tool tag at all, and tool is
// empty when the tag was present but could not be parsed. That distinction is
// what separates "the model wrote no call" from "the parser rejected the
// call" — two failures that need different fixes.
func (a *Agent) traceStep(step int, msgs []types.Message, resp *llm.ChatResponse, took time.Duration) {
	if a.debug == nil {
		return
	}

	chars := 0
	for _, m := range msgs {
		chars += len(m.Content)
	}

	toolTag := strings.Contains(resp.Message.Content, "<tool")
	toolName := ""
	// Parse only replies the loop itself will parse. An answer-bearing reply
	// is returned before parseToolCall runs, so tracing it must not parse it
	// either — otherwise the trace could hit the pre-existing parser panic on
	// a reply the loop would have answered.
	if toolTag && !strings.Contains(resp.Message.Content, "<answer>") {
		if call, ok := parseToolCall(resp.Message.Content); ok {
			toolName = call.Name
		}
	}

	_, err := fmt.Fprintf(a.debug,
		"[agent] step %d: msgs=%d reqChars=%d took=%s done=%q evalCount=%d answerTag=%t toolTag=%t tool=%q\n%s\n[agent] ---\n",
		step, len(msgs), chars, took.Round(time.Millisecond), resp.DoneReason, resp.EvalCount,
		strings.Contains(resp.Message.Content, "<answer>"), toolTag, toolName, resp.Message.Content)
	if err != nil {
		a.debug = nil
	}
}

// traceOutcome writes how the agent run ended.
func (a *Agent) traceOutcome(outcome string) {
	if a.debug == nil {
		return
	}
	if _, err := fmt.Fprintf(a.debug, "[agent] outcome: %s\n", outcome); err != nil {
		a.debug = nil
	}
}
