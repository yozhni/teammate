//go:build !ollama_sdk

package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/yozhni/teammate/internal/types"
)

type ollamaClient struct {
	model        string
	baseURL      string
	keepAlive    string
	numCtx       int
	timeout      time.Duration
	httpClient   *http.Client // total deadline for non-streaming ops
	streamClient *http.Client // no total deadline; idle timeout per chunk
}

// CreateOllamaClient creates a custom HTTP client for Ollama.
// keepAlive keeps the model resident (e.g. "30m"); empty uses the server default.
// numCtx is sent as options.num_ctx on chat/generate; 0 omits it.
// timeout bounds non-streaming requests from start to finish and also sets the
// idle window for streaming requests (fail when no chunk arrives for this long).
func CreateOllamaClient(model, baseURL string, timeout time.Duration, keepAlive string, numCtx int) OllamaClient {
	return &ollamaClient{
		model:     model,
		baseURL:   baseURL,
		keepAlive: keepAlive,
		numCtx:    numCtx,
		timeout:   timeout,
		httpClient: &http.Client{
			Timeout: timeout,
		},
		streamClient: &http.Client{},
	}
}

type chatRequest struct {
	Model     string          `json:"model"`
	Messages  []types.Message `json:"messages"`
	Stream    bool            `json:"stream"`
	KeepAlive *string         `json:"keep_alive,omitempty"`
	Format    string          `json:"format,omitempty"`
	Options   *chatOpts       `json:"options,omitempty"`
}

type chatOpts struct {
	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
	TopK        *int     `json:"top_k,omitempty"`
	NumPredict  *int     `json:"num_predict,omitempty"`
	NumCtx      *int     `json:"num_ctx,omitempty"`
	Stop        []string `json:"stop,omitempty"`
}

type chatResponse struct {
	Message      types.Message `json:"message"`
	Done         bool          `json:"done"`
	DoneReason   string        `json:"done_reason,omitempty"`
	TotalDur     int64         `json:"total_duration,omitempty"`
	LoadDuration int64         `json:"load_duration,omitempty"`
	EvalCount    int           `json:"eval_count,omitempty"`
	EvalDuration int64         `json:"eval_duration,omitempty"`
	Error        string        `json:"error,omitempty"`
}

// Chat sends messages to the model and returns the complete response.
func (c *ollamaClient) Chat(ctx context.Context, messages []types.Message, opts *ChatOptions) (_ *ChatResponse, err error) {
	reqBody := chatRequest{
		Model:     c.model,
		Messages:  messages,
		Stream:    false,
		KeepAlive: keepAlivePtr(c.keepAlive),
		Format:    chatFormat(opts),
		Options:   c.buildChatOpts(opts),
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
		if isTimeoutError(err) {
			return nil, fmt.Errorf("ollama request timed out after %s: the model may be stalled or the host under memory pressure (the server can keep generating after the client gives up)", c.timeout)
		}
		return nil, fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer closeInto(&err, resp.Body)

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
		LoadDuration: chatResp.LoadDuration,
		EvalCount:    chatResp.EvalCount,
		EvalDuration: chatResp.EvalDuration,
	}, nil
}

// ChatStream sends messages and calls onChunk for each streamed response chunk.
func (c *ollamaClient) ChatStream(ctx context.Context, messages []types.Message, opts *ChatOptions, onChunk func(ChatResponse) bool) (err error) {
	reqBody := chatRequest{
		Model:     c.model,
		Messages:  messages,
		Stream:    true,
		KeepAlive: keepAlivePtr(c.keepAlive),
		Format:    chatFormat(opts),
		Options:   c.buildChatOpts(opts),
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

	resp, err := c.streamClient.Do(req)
	if err != nil {
		return fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer closeInto(&err, resp.Body)

	if err := checkStatusError(resp); err != nil {
		return err
	}

	idle := newIdleTimeoutReader(resp.Body, c.timeout)
	defer idle.stop()
	if err := scanSSELines(idle, func(line string) error {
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
				LoadDuration: chunk.LoadDuration,
				EvalCount:    chunk.EvalCount,
				EvalDuration: chunk.EvalDuration,
			})
		}
		if chunk.Done {
			return io.EOF
		}
		return nil
	}); err != nil {
		return idle.wrapErr(err)
	}
	return nil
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

// idleTimeoutReader wraps a streaming body so a Read that blocks longer than
// timeout aborts: a 45s total deadline kills a slow-but-generating model, but
// failing only when no bytes arrive for the window keeps progress alive while
// still bounding a stalled connection. Each successful read refreshes the timer.
type idleTimeoutReader struct {
	r       io.Reader
	timeout time.Duration
	timer   *time.Timer
	once    sync.Once
	mu      sync.Mutex
	err     error
}

// newIdleTimeoutReader wraps r and aborts reads that idle longer than timeout.
func newIdleTimeoutReader(r io.Reader, timeout time.Duration) *idleTimeoutReader {
	t := &idleTimeoutReader{r: r, timeout: timeout}
	t.timer = time.AfterFunc(timeout, t.stall)
	return t
}

// stall fires when no data has arrived for the idle window: it records the
// error and unblocks a pending Read by closing the underlying body.
func (t *idleTimeoutReader) stall() {
	t.once.Do(func() {
		stallErr := fmt.Errorf("no response from ollama within %s (connection stalled)", t.timeout)
		t.setErr(stallErr)
		if c, ok := t.r.(io.Closer); ok {
			t.setErr(errors.Join(stallErr, c.Close()))
		}
	})
}

// setErr records the stream error. It is safe to call from the timer goroutine.
func (t *idleTimeoutReader) setErr(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.err = err
}

// failure returns the recorded stream error, or nil if the stream has not stalled.
func (t *idleTimeoutReader) failure() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

// Read returns the underlying bytes, refreshing the idle timer on progress and
// aborting once the idle window has elapsed.
func (t *idleTimeoutReader) Read(p []byte) (int, error) {
	if err := t.failure(); err != nil {
		return 0, err
	}
	t.timer.Reset(t.timeout)
	n, err := t.r.Read(p)
	if err := t.failure(); err != nil {
		return n, err
	}
	if n > 0 {
		t.timer.Reset(t.timeout)
	}
	return n, err
}

// stop halts the idle timer so a finished stream does not abort late.
func (t *idleTimeoutReader) stop() { t.timer.Stop() }

// wrapErr surfaces the stall error over the raw scanner error from the closed
// connection, so callers see why the stream ended instead of a low-level net error.
func (t *idleTimeoutReader) wrapErr(err error) error {
	if stallErr := t.failure(); stallErr != nil {
		return stallErr
	}
	return err
}

type generateRequest struct {
	Model     string        `json:"model"`
	Prompt    string        `json:"prompt"`
	Stream    bool          `json:"stream"`
	System    string        `json:"system,omitempty"`
	KeepAlive *string       `json:"keep_alive,omitempty"`
	Options   *generateOpts `json:"options,omitempty"`
}

type generateOpts struct {
	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
	TopK        *int     `json:"top_k,omitempty"`
	NumPredict  *int     `json:"num_predict,omitempty"`
	NumCtx      *int     `json:"num_ctx,omitempty"`
	Stop        []string `json:"stop,omitempty"`
}

type generateResponse struct {
	Response     string `json:"response"`
	Done         bool   `json:"done"`
	TotalDur     int64  `json:"total_duration,omitempty"`
	LoadDuration int64  `json:"load_duration,omitempty"`
	EvalCount    int    `json:"eval_count,omitempty"`
	EvalDuration int64  `json:"eval_duration,omitempty"`
	Error        string `json:"error,omitempty"`
}

// Generate returns a completion for prompt without chat history.
func (c *ollamaClient) Generate(ctx context.Context, prompt string, opts *GenerateOptions) (_ *GenerateResponse, err error) {
	reqBody := generateRequest{
		Model:     c.model,
		Prompt:    prompt,
		Stream:    false,
		KeepAlive: keepAlivePtr(c.keepAlive),
	}
	if opts != nil {
		reqBody.System = opts.System
	}
	reqBody.Options = c.buildGenerateOpts(opts)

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
	defer closeInto(&err, resp.Body)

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
		LoadDuration: genResp.LoadDuration,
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

// Embed returns one embedding vector per input text.
func (c *ollamaClient) Embed(ctx context.Context, texts []string) (_ [][]float32, err error) {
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
	defer closeInto(&err, resp.Body)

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

// Pull downloads the named model to the Ollama server.
func (c *ollamaClient) Pull(ctx context.Context, model string) (err error) {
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

	resp, err := c.streamClient.Do(req)
	if err != nil {
		return fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer closeInto(&err, resp.Body)

	if err := checkStatusError(resp); err != nil {
		return err
	}

	idle := newIdleTimeoutReader(resp.Body, c.timeout)
	defer idle.stop()
	if err := scanSSELines(idle, func(line string) error {
		var progress progressResponse
		if err := json.Unmarshal([]byte(line), &progress); err != nil {
			return fmt.Errorf("unmarshal progress: %w", err)
		}
		if progress.Error != "" {
			return fmt.Errorf("pull error: %s", progress.Error)
		}
		return nil
	}); err != nil {
		return idle.wrapErr(err)
	}
	return nil
}

type listResponse struct {
	Models []modelInfo `json:"models"`
}

type modelInfo struct {
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	ModifiedAt string `json:"modified_at"`
}

// List returns the models available on the Ollama server.
func (c *ollamaClient) List(ctx context.Context) (_ []ModelInfo, err error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to ollama: %w (is Ollama running?)", err)
	}
	defer closeInto(&err, resp.Body)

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

// Show returns metadata for the named model.
func (c *ollamaClient) Show(ctx context.Context, model string) (_ *ModelInfo, err error) {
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
	defer closeInto(&err, resp.Body)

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

// Delete removes the named model from the Ollama server.
func (c *ollamaClient) Delete(ctx context.Context, model string) (err error) {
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
	defer closeInto(&err, resp.Body)

	return checkStatusError(resp)
}

// chatFormat returns the `format` value for a request: empty leaves the
// server free-form, "json" makes it emit one JSON object (no prose), which is
// what the feature pipeline needs from the plan and next-action calls.
func chatFormat(opts *ChatOptions) string {
	if opts == nil {
		return ""
	}
	return opts.Format
}

func (c *ollamaClient) buildChatOpts(opts *ChatOptions) *chatOpts {
	if c.numCtx == 0 && opts == nil {
		return nil
	}
	o := &chatOpts{NumCtx: numCtxPtr(c.numCtx)}
	if opts == nil {
		return o
	}
	o.Temperature = opts.Temperature
	o.TopP = opts.TopP
	o.TopK = opts.TopK
	o.NumPredict = opts.NumPredict
	o.Stop = opts.Stop
	return o
}

func (c *ollamaClient) buildGenerateOpts(opts *GenerateOptions) *generateOpts {
	if c.numCtx == 0 && opts == nil {
		return nil
	}
	o := &generateOpts{NumCtx: numCtxPtr(c.numCtx)}
	if opts == nil {
		return o
	}
	o.Temperature = opts.Temperature
	o.TopP = opts.TopP
	o.TopK = opts.TopK
	o.NumPredict = opts.NumPredict
	o.Stop = opts.Stop
	return o
}

// keepAlivePtr returns a pointer to the keep-alive string, or nil if empty.
// nil omits the field (omitempty), leaving Ollama's server default in effect.
func keepAlivePtr(keepAlive string) *string {
	if keepAlive == "" {
		return nil
	}
	return &keepAlive
}

// numCtxPtr returns a pointer to the context window, or nil if unset (0).
// nil omits options.num_ctx, leaving Ollama's server default in effect.
func numCtxPtr(numCtx int) *int {
	if numCtx == 0 {
		return nil
	}
	return &numCtx
}

// isTimeoutError reports whether err is a network timeout rather than a
// connection failure. A timeout is not "Ollama is down": the request reached
// the server and the answer was too slow.
func isTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
