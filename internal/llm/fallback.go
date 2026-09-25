package llm

import (
	"context"

	"github.com/yozhni/teammate/internal/types"
)

// fallbackClient wraps a primary LLMClient and retries with a fallback when the
// primary fails. For streaming it only falls back when the primary failed
// before emitting any chunk (a partial answer cannot be re-streamed).
type fallbackClient struct {
	primary  LLMClient
	fallback LLMClient
}

// newFallbackClient creates a client that falls back on primary failure.
func newFallbackClient(primary, fallback LLMClient) LLMClient {
	return &fallbackClient{primary: primary, fallback: fallback}
}

// Compile-time assertion.
var _ LLMClient = (*fallbackClient)(nil)

// Chat tries the primary, then the fallback on error.
func (c *fallbackClient) Chat(ctx context.Context, messages []types.Message, opts *ChatOptions) (*ChatResponse, error) {
	resp, err := c.primary.Chat(ctx, messages, opts)
	if err == nil || ctx.Err() != nil {
		return resp, err
	}
	return c.fallback.Chat(ctx, messages, opts)
}

// Generate tries the primary, then the fallback on error.
func (c *fallbackClient) Generate(ctx context.Context, prompt string, opts *GenerateOptions) (*GenerateResponse, error) {
	resp, err := c.primary.Generate(ctx, prompt, opts)
	if err == nil || ctx.Err() != nil {
		return resp, err
	}
	return c.fallback.Generate(ctx, prompt, opts)
}

// Embed tries the primary, then the fallback on error.
func (c *fallbackClient) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	vecs, err := c.primary.Embed(ctx, texts)
	if err == nil || ctx.Err() != nil {
		return vecs, err
	}
	return c.fallback.Embed(ctx, texts)
}

// ChatStream streams from the primary; if it fails before any chunk is emitted,
// retries with the fallback. After partial output the error is returned.
func (c *fallbackClient) ChatStream(ctx context.Context, messages []types.Message, opts *ChatOptions, onChunk func(ChatResponse) bool) error {
	chunks := 0
	err := c.primary.ChatStream(ctx, messages, opts, func(r ChatResponse) bool {
		chunks++
		return onChunk(r)
	})
	if err == nil || ctx.Err() != nil || chunks > 0 {
		return err
	}
	return c.fallback.ChatStream(ctx, messages, opts, onChunk)
}
