package agent

import (
	"context"
	"strings"
	"testing"
)

// The two replies are the exact model output from CI E2E run 50729920933
// (cypress question click-login-behavior): the model wrote a plan instead of
// emitting the find_definition tool call, and the run returned the plan as the
// final answer. The loop must send the call-less reply back with a structured
// reply reminder and execute the tool call the model then emits.
func TestAgent_UnstructuredReplyIsRetriedWithReminder(t *testing.T) {
	planReplies := []struct {
		name  string
		reply string
	}{
		{
			name:  "attempt 1",
			reply: "To determine what `clickLogin` does, I will first find its definition to read its code and understand its functionality.",
		},
		{
			name:  "attempt 2",
			reply: "To determine what `clickLogin` does, I will first find its definition and then read the definition body to understand its functionality.",
		},
	}

	for _, tt := range planReplies {
		t.Run(tt.name, func(t *testing.T) {
			client := &mockLLMClient{responses: []string{
				tt.reply,
				`<tool name="search" args>{"query": "clickLogin"}</tool>`,
				"<answer>It clicks the login button.</answer>",
			}}
			a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
			a.tools = []Tool{&mockTool{name: "search", result: "def found"}}

			answer, err := a.Run(context.Background(), "What does clickLogin do?")
			if err != nil {
				t.Fatalf("Run failed: %v", err)
			}
			if answer != "It clicks the login button." {
				t.Errorf("answer = %q, want the answer after the tool result", answer)
			}
			if client.calls != 3 {
				t.Fatalf("LLM calls = %d, want 3 (plan, tool call, answer)", client.calls)
			}
			retry := client.seen[1]
			if len(retry) != 4 {
				t.Fatalf("retry request has %d messages, want 4", len(retry))
			}
			if retry[2].Role != "assistant" || retry[2].Content != tt.reply {
				t.Errorf("retry assistant message = %+v, want the rejected plan", retry[2])
			}
			if retry[3].Role != "user" || !strings.Contains(retry[3].Content, "neither a tool call nor an <answer> block") {
				t.Errorf("retry user message = %+v, want the structured reply reminder", retry[3])
			}
			if !strings.Contains(retry[3].Content, "<tool") || !strings.Contains(retry[3].Content, "<answer>") {
				t.Errorf("reminder does not show both reply forms: %q", retry[3].Content)
			}
		})
	}
}

// TestAgent_UnstructuredReplyFallsBackToProse pins the bound: one reminder is
// sent, and a model that repeats call-less prose still has it accepted as the
// answer instead of looping to max steps or failing the run.
func TestAgent_UnstructuredReplyFallsBackToProse(t *testing.T) {
	client := &mockLLMClient{responses: []string{"The answer is in command.go.", "The answer is in command.go."}}
	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "unused"}}

	answer, err := a.Run(context.Background(), "where is Command")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "The answer is in command.go." {
		t.Errorf("answer = %q, want the repeated prose", answer)
	}
	if client.calls != 2 {
		t.Fatalf("LLM calls = %d, want 2 (reminder then prose fallback)", client.calls)
	}
}

// TestAgent_ProseAfterToolAcceptedWithoutReminder pins the scope of the guard:
// once a tool has produced data, a call-less prose reply is a final answer,
// not a plan, and must not burn steps on a structured-reply reminder.
func TestAgent_ProseAfterToolAcceptedWithoutReminder(t *testing.T) {
	client := &mockLLMClient{responses: []string{
		`<tool name="search" args>{"query": "clickLogin"}</tool>`,
		"The answer is in LoginPage.js.",
	}}
	a := CreateAgent(client, createTestSearcher(t), 50*1024*1024, testBudget)
	a.tools = []Tool{&mockTool{name: "search", result: "def found"}}

	answer, err := a.Run(context.Background(), "where is clickLogin")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if answer != "The answer is in LoginPage.js." {
		t.Errorf("answer = %q, want the post-tool prose", answer)
	}
	if client.calls != 2 {
		t.Fatalf("LLM calls = %d, want 2 (tool call then prose)", client.calls)
	}
}
