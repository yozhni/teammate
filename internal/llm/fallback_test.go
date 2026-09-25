package llm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/types"
)

// stubClient is a scriptable LLMClient for fallback tests.
type stubClient struct {
	calls     int
	chatErr   error
	chatResp  *ChatResponse
	stream    []string
	streamErr error
}

func (c *stubClient) Chat(context.Context, []types.Message, *ChatOptions) (*ChatResponse, error) {
	c.calls++
	if c.chatErr != nil {
		return nil, c.chatErr
	}
	return c.chatResp, nil
}

func (c *stubClient) ChatStream(_ context.Context, _ []types.Message, _ *ChatOptions, onChunk func(ChatResponse) bool) error {
	c.calls++
	for _, chunk := range c.stream {
		if !onChunk(ChatResponse{Message: types.Message{Role: "assistant", Content: chunk}}) {
			return nil
		}
	}
	return c.streamErr
}

func (c *stubClient) Generate(context.Context, string, *GenerateOptions) (*GenerateResponse, error) {
	c.calls++
	if c.chatErr != nil {
		return nil, c.chatErr
	}
	return &GenerateResponse{Response: c.chatResp.Message.Content}, nil
}

func (c *stubClient) Embed(context.Context, []string) ([][]float32, error) {
	c.calls++
	if c.chatErr != nil {
		return nil, c.chatErr
	}
	return [][]float32{{0.1, 0.2}}, nil
}

func TestFallback_ChatFallsBackOnError(t *testing.T) {
	primary := &stubClient{chatErr: errors.New("primary down")}
	fallback := &stubClient{chatResp: &ChatResponse{Message: types.Message{Content: "fallback answer"}}}

	resp, err := newFallbackClient(primary, fallback).Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Message.Content != "fallback answer" {
		t.Errorf("content = %q, want fallback answer", resp.Message.Content)
	}
	if fallback.calls != 1 {
		t.Errorf("fallback calls = %d, want 1", fallback.calls)
	}
}

func TestFallback_ChatUsesPrimaryWhenHealthy(t *testing.T) {
	primary := &stubClient{chatResp: &ChatResponse{Message: types.Message{Content: "primary"}}}
	fallback := &stubClient{chatResp: &ChatResponse{Message: types.Message{Content: "fallback"}}}

	resp, err := newFallbackClient(primary, fallback).Chat(context.Background(), nil, nil)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Message.Content != "primary" {
		t.Errorf("content = %q, want primary", resp.Message.Content)
	}
	if fallback.calls != 0 {
		t.Errorf("fallback called %d times, want 0", fallback.calls)
	}
}

func TestFallback_StreamRetriesBeforeOutput(t *testing.T) {
	primary := &stubClient{streamErr: errors.New("connect failed")}
	fallback := &stubClient{stream: []string{"fall", "back"}}

	var got strings.Builder
	err := newFallbackClient(primary, fallback).ChatStream(context.Background(), nil, nil, func(r ChatResponse) bool {
		got.WriteString(r.Message.Content)
		return true
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if got.String() != "fallback" {
		t.Errorf("streamed %q, want fallback", got.String())
	}
}

func TestFallback_StreamNoRetryAfterPartial(t *testing.T) {
	primary := &stubClient{stream: []string{"partial"}, streamErr: errors.New("mid-stream failure")}
	fallback := &stubClient{stream: []string{"fallback"}}

	var got strings.Builder
	err := newFallbackClient(primary, fallback).ChatStream(context.Background(), nil, nil, func(r ChatResponse) bool {
		got.WriteString(r.Message.Content)
		return true
	})
	if err == nil {
		t.Fatal("expected error after partial stream")
	}
	if got.String() != "partial" {
		t.Errorf("streamed %q, want partial", got.String())
	}
	if fallback.calls != 0 {
		t.Errorf("fallback called %d times after partial output, want 0", fallback.calls)
	}
}

func TestFallback_EmbedFallsBackOnError(t *testing.T) {
	primary := &stubClient{chatErr: errors.New("down")}
	fallback := &stubClient{}

	vecs, err := newFallbackClient(primary, fallback).Embed(context.Background(), []string{"x"})
	if err != nil {
		t.Fatalf("Embed: %v", err)
	}
	if len(vecs) != 1 {
		t.Errorf("got %d vectors, want 1", len(vecs))
	}
}
