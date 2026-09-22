package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/types"
)

// CreateOpenAICompatClient creates an LLMClient backed by any OpenAI-compatible
// API (OpenAI, Google's OpenAI-compat endpoint, opencode.ai, Groq, OpenRouter,
// DeepSeek, Mistral, ...). apiKey may be empty for unauthenticated endpoints.
// timeout bounds non-streaming requests.
func CreateOpenAICompatClient(model, baseURL, apiKey string, timeout time.Duration) LLMClient {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &openAICompatClient{
		model:        model,
		baseURL:      strings.TrimRight(baseURL, "/"),
		apiKey:       apiKey,
		httpClient:   &http.Client{Timeout: timeout},
		streamClient: &http.Client{},
	}
}

// openAICompatClient implements LLMClient over the OpenAI chat/embeddings APIs.
type openAICompatClient struct {
	model        string
	baseURL      string
	apiKey       string
	httpClient   *http.Client // total deadline for non-streaming ops
	streamClient *http.Client // no total deadline for streaming
}

// Compile-time assertion that the client satisfies the inference contract.
var _ LLMClient = (*openAICompatClient)(nil)

type oaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type oaChatRequest struct {
	Model       string      `json:"model"`
	Messages    []oaMessage `json:"messages"`
	Stream      bool        `json:"stream"`
	Temperature *float64    `json:"temperature,omitempty"`
	TopP        *float64    `json:"top_p,omitempty"`
	MaxTokens   *int        `json:"max_tokens,omitempty"`
	Stop        []string    `json:"stop,omitempty"`
}

type oaChoice struct {
	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
	Delta struct {
		Content string `json:"content"`
	} `json:"delta"`
	FinishReason string `json:"finish_reason"`
}

type oaUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type oaError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
}

type oaChatResponse struct {
	Choices []oaChoice `json:"choices"`
	Usage   oaUsage    `json:"usage"`
	Error   *oaError   `json:"error"`
}

// Chat sends a non-streaming chat completion request.
func (c *openAICompatClient) Chat(ctx context.Context, messages []types.Message, opts *ChatOptions) (*ChatResponse, error) {
	body, err := json.Marshal(c.chatRequest(messages, opts, false))
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := c.newRequest(ctx, "/chat/completions", body)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", c.baseURL, err)
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // best-effort close

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 50<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("llm api error (status %d): %s", resp.StatusCode, truncateBody(respBody))
	}

	var parsed oaChatResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	if parsed.Error != nil {
		return nil, fmt.Errorf("llm api error: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("llm api error: empty response")
	}

	choice := parsed.Choices[0]
	return &ChatResponse{
		Message:    types.Message{Role: "assistant", Content: choice.Message.Content},
		Done:       true,
		DoneReason: choice.FinishReason,
		EvalCount:  parsed.Usage.CompletionTokens,
	}, nil
}

// ChatStream streams a chat completion via server-sent events.
func (c *openAICompatClient) ChatStream(ctx context.Context, messages []types.Message, opts *ChatOptions, onChunk func(ChatResponse) bool) error {
	body, err := json.Marshal(c.chatRequest(messages, opts, true))
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := c.newRequest(ctx, "/chat/completions", body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.streamClient.Do(req)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", c.baseURL, err)
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // best-effort close

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) //nolint:errcheck // error body is best-effort
		return fmt.Errorf("llm api error (status %d): %s", resp.StatusCode, truncateBody(respBody))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		content, done, ok := parseSSELine(scanner.Text())
		if done {
			return nil
		}
		if !ok || content == "" {
			continue
		}
		if !onChunk(ChatResponse{Message: types.Message{Role: "assistant", Content: content}}) {
			return nil
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read stream: %w", err)
	}
	return nil
}

// parseSSELine parses one server-sent-events line. done is true on the
// terminating [DONE] sentinel; ok reports whether a content delta was found.
func parseSSELine(raw string) (content string, done, ok bool) {
	line := strings.TrimSpace(raw)
	if !strings.HasPrefix(line, "data:") {
		return "", false, false
	}
	data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
	if data == "" {
		return "", false, false
	}
	if data == "[DONE]" {
		return "", true, false
	}

	var parsed oaChatResponse
	if err := json.Unmarshal([]byte(data), &parsed); err != nil {
		return "", false, false
	}
	if len(parsed.Choices) == 0 {
		return "", false, false
	}
	return parsed.Choices[0].Delta.Content, false, true
}

// Generate maps a single-prompt request onto the chat API.
func (c *openAICompatClient) Generate(ctx context.Context, prompt string, opts *GenerateOptions) (*GenerateResponse, error) {
	var messages []types.Message
	chatOpts := &ChatOptions{}
	if opts != nil {
		if opts.System != "" {
			messages = append(messages, types.Message{Role: "system", Content: opts.System})
		}
		chatOpts.Temperature = opts.Temperature
		chatOpts.TopP = opts.TopP
		chatOpts.NumPredict = opts.NumPredict
		chatOpts.Stop = opts.Stop
	}
	messages = append(messages, types.Message{Role: "user", Content: prompt})

	resp, err := c.Chat(ctx, messages, chatOpts)
	if err != nil {
		return nil, err
	}
	return &GenerateResponse{Response: resp.Message.Content, Done: true, EvalCount: resp.EvalCount}, nil
}

type oaEmbedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type oaEmbedData struct {
	Embedding []float64 `json:"embedding"`
	Index     int       `json:"index"`
}

type oaEmbedResponse struct {
	Data  []oaEmbedData `json:"data"`
	Error *oaError      `json:"error"`
}

// Embed returns embeddings for the given texts via the OpenAI embeddings API.
func (c *openAICompatClient) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	body, err := json.Marshal(oaEmbedRequest{Model: c.model, Input: texts})
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := c.newRequest(ctx, "/embeddings", body)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", c.baseURL, err)
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // best-effort close

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 100<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("llm api error (status %d): %s", resp.StatusCode, truncateBody(respBody))
	}

	var parsed oaEmbedResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	if parsed.Error != nil {
		return nil, fmt.Errorf("llm api error: %s", parsed.Error.Message)
	}

	out := make([][]float32, len(parsed.Data))
	for _, d := range parsed.Data {
		if d.Index < 0 || d.Index >= len(out) {
			continue
		}
		row := make([]float32, len(d.Embedding))
		for i, v := range d.Embedding {
			row[i] = float32(v)
		}
		out[d.Index] = row
	}
	return out, nil
}

// chatRequest builds an OpenAI chat request from messages and options.
func (c *openAICompatClient) chatRequest(messages []types.Message, opts *ChatOptions, stream bool) oaChatRequest {
	req := oaChatRequest{
		Model:    c.model,
		Messages: make([]oaMessage, len(messages)),
		Stream:   stream,
	}
	for i, m := range messages {
		req.Messages[i] = oaMessage{Role: m.Role, Content: m.Content}
	}
	if opts != nil {
		req.Temperature = opts.Temperature
		req.TopP = opts.TopP
		req.MaxTokens = opts.NumPredict
		req.Stop = opts.Stop
	}
	return req
}

// newRequest builds a POST request with JSON body and bearer auth.
func (c *openAICompatClient) newRequest(ctx context.Context, path string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	return req, nil
}

// truncateBody limits an error body to a reasonable length for error messages.
func truncateBody(body []byte) string {
	const max = 500
	if len(body) > max {
		return string(body[:max]) + "..."
	}
	return string(body)
}
