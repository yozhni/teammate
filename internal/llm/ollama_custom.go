//go:build !ollama_sdk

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

type ollamaClient struct {
	model      string
	baseURL    string
	httpClient *http.Client
}

// CreateOllamaClient creates a custom HTTP client for Ollama.
func CreateOllamaClient(model, baseURL string, timeout time.Duration) OllamaClient {
	return &ollamaClient{
		model:   model,
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

type chatRequest struct {
	Model    string          `json:"model"`
	Messages []types.Message `json:"messages"`
	Stream   bool            `json:"stream"`
	Options  *chatOpts       `json:"options,omitempty"`
}

type chatOpts struct {
	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
	TopK        *int     `json:"top_k,omitempty"`
	NumPredict  *int     `json:"num_predict,omitempty"`
	Stop        []string `json:"stop,omitempty"`
}

type chatResponse struct {
	Message      types.Message `json:"message"`
	Done         bool          `json:"done"`
	DoneReason   string        `json:"done_reason,omitempty"`
	TotalDur     int64         `json:"total_duration,omitempty"`
	EvalCount    int           `json:"eval_count,omitempty"`
	EvalDuration int64         `json:"eval_duration,omitempty"`
	Error        string        `json:"error,omitempty"`
}

func (c *ollamaClient) Chat(ctx context.Context, messages []types.Message, opts *ChatOptions) (*ChatResponse, error) {
	reqBody := chatRequest{
		Model:    c.model,
		Messages: messages,
		Stream:   false,
		Options:  convertChatOpts(opts),
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 50<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var chatResp chatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	if chatResp.Error != "" {
		return nil, fmt.Errorf("ollama error: %s", chatResp.Error)
	}

	return &ChatResponse{
		Message:      chatResp.Message,
		Done:         chatResp.Done,
		DoneReason:   chatResp.DoneReason,
		TotalDur:     chatResp.TotalDur,
		EvalCount:    chatResp.EvalCount,
		EvalDuration: chatResp.EvalDuration,
	}, nil
}

func (c *ollamaClient) ChatStream(ctx context.Context, messages []types.Message, opts *ChatOptions, onChunk func(ChatResponse) bool) error {
	reqBody := chatRequest{
		Model:    c.model,
		Messages: messages,
		Stream:   true,
		Options:  convertChatOpts(opts),
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer resp.Body.Close()

	if err := checkStatusError(resp); err != nil {
		return err
	}

	return scanSSELines(resp.Body, func(line string) error {
		var chunk chatResponse
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			return fmt.Errorf("unmarshal chunk: %w", err)
		}
		if chunk.Error != "" {
			return fmt.Errorf("ollama error: %s", chunk.Error)
		}
		if onChunk != nil {
			onChunk(ChatResponse{
				Message:      chunk.Message,
				Done:         chunk.Done,
				DoneReason:   chunk.DoneReason,
				TotalDur:     chunk.TotalDur,
				EvalCount:    chunk.EvalCount,
				EvalDuration: chunk.EvalDuration,
			})
		}
		if chunk.Done {
			return io.EOF
		}
		return nil
	})
}

func checkStatusError(resp *http.Response) error {
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return fmt.Errorf("read error response: %w", err)
	}
	return fmt.Errorf("ollama error (status %d): %s", resp.StatusCode, string(respBody))
}

func scanSSELines(r io.Reader, handle func(string) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		if err := handle(line); err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
	}

	return scanner.Err()
}

type generateRequest struct {
	Model   string        `json:"model"`
	Prompt  string        `json:"prompt"`
	Stream  bool          `json:"stream"`
	System  string        `json:"system,omitempty"`
	Options *generateOpts `json:"options,omitempty"`
}

type generateOpts struct {
	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
	TopK        *int     `json:"top_k,omitempty"`
	NumPredict  *int     `json:"num_predict,omitempty"`
	Stop        []string `json:"stop,omitempty"`
}

type generateResponse struct {
	Response     string `json:"response"`
	Done         bool   `json:"done"`
	TotalDur     int64  `json:"total_duration,omitempty"`
	EvalCount    int    `json:"eval_count,omitempty"`
	EvalDuration int64  `json:"eval_duration,omitempty"`
	Error        string `json:"error,omitempty"`
}

func (c *ollamaClient) Generate(ctx context.Context, prompt string, opts *GenerateOptions) (*GenerateResponse, error) {
	reqBody := generateRequest{
		Model:  c.model,
		Prompt: prompt,
		Stream: false,
	}
	if opts != nil {
		reqBody.System = opts.System
		reqBody.Options = convertGenerateOpts(opts)
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 50<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var genResp generateResponse
	if err := json.Unmarshal(respBody, &genResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	if genResp.Error != "" {
		return nil, fmt.Errorf("ollama error: %s", genResp.Error)
	}

	return &GenerateResponse{
		Response:     genResp.Response,
		Done:         genResp.Done,
		TotalDur:     genResp.TotalDur,
		EvalCount:    genResp.EvalCount,
		EvalDuration: genResp.EvalDuration,
	}, nil
}

type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedResponse struct {
	Embeddings [][]float64 `json:"embeddings"`
	Error      string      `json:"error,omitempty"`
}

func (c *ollamaClient) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	reqBody := embedRequest{
		Model: c.model,
		Input: texts,
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/embed", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var embedResp embedResponse
	if err := json.Unmarshal(respBody, &embedResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	if embedResp.Error != "" {
		return nil, fmt.Errorf("ollama error: %s", embedResp.Error)
	}

	return float64ToFloat32(embedResp.Embeddings), nil
}

func float64ToFloat32(in [][]float64) [][]float32 {
	out := make([][]float32, len(in))
	for i, row := range in {
		out[i] = make([]float32, len(row))
		for j, v := range row {
			out[i][j] = float32(v)
		}
	}
	return out
}

type pullRequest struct {
	Model string `json:"model"`
}

type progressResponse struct {
	Status    string `json:"status"`
	Digest    string `json:"digest,omitempty"`
	Total     int64  `json:"total,omitempty"`
	Completed int64  `json:"completed,omitempty"`
	Error     string `json:"error,omitempty"`
}

func (c *ollamaClient) Pull(ctx context.Context, model string) error {
	reqBody := pullRequest{Model: model}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/pull", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer resp.Body.Close()

	if err := checkStatusError(resp); err != nil {
		return err
	}

	return scanSSELines(resp.Body, func(line string) error {
		var progress progressResponse
		if err := json.Unmarshal([]byte(line), &progress); err != nil {
			return fmt.Errorf("unmarshal progress: %w", err)
		}
		if progress.Error != "" {
			return fmt.Errorf("pull error: %s", progress.Error)
		}
		return nil
	})
}

type listResponse struct {
	Models []modelInfo `json:"models"`
}

type modelInfo struct {
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	ModifiedAt string `json:"modified_at"`
}

func (c *ollamaClient) List(ctx context.Context) ([]ModelInfo, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var listResp listResponse
	if err := json.Unmarshal(respBody, &listResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	models := make([]ModelInfo, len(listResp.Models))
	for i, m := range listResp.Models {
		modTime, err := time.Parse(time.RFC3339, m.ModifiedAt)
		if err != nil {
			modTime = time.Time{}
		}
		models[i] = ModelInfo{
			Name:       m.Name,
			Size:       m.Size,
			ModifiedAt: modTime,
		}
	}

	return models, nil
}

type showRequest struct {
	Model string `json:"model"`
}

type showResponse struct {
	Modelfile  string       `json:"modelfile"`
	Parameters string       `json:"parameters"`
	Template   string       `json:"template"`
	Details    modelDetails `json:"details"`
	ModifiedAt string       `json:"modified_at"`
	Size       int64        `json:"size"`
}

type modelDetails struct {
	Format            string `json:"format"`
	Family            string `json:"family"`
	ParameterSize     string `json:"parameter_size"`
	QuantizationLevel string `json:"quantization_level"`
}

func (c *ollamaClient) Show(ctx context.Context, model string) (*ModelInfo, error) {
	reqBody := showRequest{Model: model}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/api/show", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama error (status %d): %s", resp.StatusCode, string(respBody))
	}

	var showResp showResponse
	if err := json.Unmarshal(respBody, &showResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	modTime, err := time.Parse(time.RFC3339, showResp.ModifiedAt)
	if err != nil {
		modTime = time.Time{}
	}
	return &ModelInfo{
		Name:       model,
		Size:       showResp.Size,
		ModifiedAt: modTime,
	}, nil
}

type deleteRequest struct {
	Model string `json:"model"`
}

func (c *ollamaClient) Delete(ctx context.Context, model string) error {
	reqBody := deleteRequest{Model: model}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "DELETE", c.baseURL+"/api/delete", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer resp.Body.Close()

	return checkStatusError(resp)
}

func convertChatOpts(opts *ChatOptions) *chatOpts {
	if opts == nil {
		return nil
	}
	return &chatOpts{
		Temperature: opts.Temperature,
		TopP:        opts.TopP,
		TopK:        opts.TopK,
		NumPredict:  opts.NumPredict,
		Stop:        opts.Stop,
	}
}

func convertGenerateOpts(opts *GenerateOptions) *generateOpts {
	if opts == nil {
		return nil
	}
	return &generateOpts{
		Temperature: opts.Temperature,
		TopP:        opts.TopP,
		TopK:        opts.TopK,
		NumPredict:  opts.NumPredict,
		Stop:        opts.Stop,
	}
}
