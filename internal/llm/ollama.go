package llm

import (
	"context"
	"time"

	"github.com/yozhni/teammate/internal/types"
)

// Message is a re-export of types.Message for convenience.
type Message = types.Message

// ChatOptions holds optional parameters for chat requests.
type ChatOptions struct {
	Temperature *float64
	TopP        *float64
	TopK        *int
	NumPredict  *int
	Stop        []string
	// Format asks the server to constrain the reply to a JSON object. The
	// Ollama clients send it as `format`; the OpenAI-compatible client ignores
	// it, because not every hosted endpoint accepts response_format.
	Format string
}

// ChatResponse represents a response from the chat API.
type ChatResponse struct {
	Message      types.Message
	Done         bool
	DoneReason   string
	TotalDur     int64
	LoadDuration int64
	EvalCount    int
	EvalDuration int64
}

// GenerateOptions holds optional parameters for generate requests.
type GenerateOptions struct {
	Temperature *float64
	TopP        *float64
	TopK        *int
	NumPredict  *int
	Stop        []string
	System      string
}

// GenerateResponse represents a response from the generate API.
type GenerateResponse struct {
	Response     string
	Done         bool
	TotalDur     int64
	LoadDuration int64
	EvalCount    int
	EvalDuration int64
}

// ModelInfo contains metadata about an Ollama model.
type ModelInfo struct {
	Name       string
	Size       int64
	ModifiedAt time.Time
}

// LLMClient is the provider-agnostic inference contract implemented by every
// LLM backend (local Ollama, OpenAI-compatible hosts, ...).
type LLMClient interface {
	// Inference
	Chat(ctx context.Context, messages []types.Message, opts *ChatOptions) (*ChatResponse, error)
	ChatStream(ctx context.Context, messages []types.Message, opts *ChatOptions, onChunk func(ChatResponse) bool) error
	Generate(ctx context.Context, prompt string, opts *GenerateOptions) (*GenerateResponse, error)
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// OllamaClient defines the interface for all Ollama operations: the shared
// inference contract plus Ollama-only model management.
type OllamaClient interface {
	LLMClient

	// Model management
	Pull(ctx context.Context, model string) error
	List(ctx context.Context) ([]ModelInfo, error)
	Show(ctx context.Context, model string) (*ModelInfo, error)
	Delete(ctx context.Context, model string) error
}

// CreateOllamaClient creates the appropriate client based on build tags.
// Default: custom HTTP client (zero dependencies).
// With -tags ollama_sdk: official Ollama SDK.
// Implemented in ollama_custom.go (!ollama_sdk) or ollama_sdk.go (ollama_sdk).
