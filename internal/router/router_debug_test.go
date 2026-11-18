package router

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/llm"
)

// TestRouter_RouteAgent_DebugTrace checks that SetDebug reaches the agent and
// that enabling it does not change the answer.
func TestRouter_RouteAgent_DebugTrace(t *testing.T) {
	searcher := createTestSearcher(t)
	mock := &mockOllamaClient{
		chatFunc: func(_ context.Context, _ []index.Message, _ *llm.ChatOptions) (*llm.ChatResponse, error) {
			return &llm.ChatResponse{
				Message: index.Message{Role: "assistant", Content: "<answer>Login handles authentication.</answer>"},
			}, nil
		},
	}

	var buf bytes.Buffer
	r := &Router{
		client:  mock,
		loader:  llm.CreatePromptLoader("../../configs/prompts"),
		builder: index.CreateContextBuilder(searcher),
		model:   "test-model",
	}
	r.SetDebug(&buf)

	result, err := r.RouteAgent(context.Background(), "explain login")
	if err != nil {
		t.Fatalf("RouteAgent failed: %v", err)
	}

	if result.Response != "Login handles authentication." {
		t.Errorf("response = %q, want %q", result.Response, "Login handles authentication.")
	}
	out := buf.String()
	if !strings.Contains(out, "[agent] step 0:") {
		t.Errorf("trace not written through the router:\n%s", out)
	}
	if !strings.Contains(out, "outcome: answer") {
		t.Errorf("trace missing outcome:\n%s", out)
	}
}

// TestRouter_RouteAgent_NoDebugByDefault checks that a router without
// SetDebug produces no trace.
func TestRouter_RouteAgent_NoDebugByDefault(t *testing.T) {
	searcher := createTestSearcher(t)
	mock := &mockOllamaClient{
		chatFunc: func(_ context.Context, _ []index.Message, _ *llm.ChatOptions) (*llm.ChatResponse, error) {
			return &llm.ChatResponse{
				Message: index.Message{Role: "assistant", Content: "<answer>ok</answer>"},
			}, nil
		},
	}

	r := &Router{
		client:  mock,
		loader:  llm.CreatePromptLoader("../../configs/prompts"),
		builder: index.CreateContextBuilder(searcher),
		model:   "test-model",
	}

	if _, err := r.RouteAgent(context.Background(), "question"); err != nil {
		t.Fatalf("RouteAgent failed: %v", err)
	}
	if r.debug != nil {
		t.Errorf("debug writer set by default: %v", r.debug)
	}
}
