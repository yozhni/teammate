//go:build !ollama_sdk

package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/types"
)

// TestCustomClient_Chat verifies the custom HTTP client can send a chat message.
func TestCustomClient_Chat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Method != "POST" {
			t.Errorf("unexpected method: %s", r.Method)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Model     string    `json:"model"`
			Messages  []Message `json:"messages"`
			Stream    bool      `json:"stream"`
			KeepAlive *string   `json:"keep_alive"`
			Options   *chatOpts `json:"options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Model != "test-model" {
			t.Errorf("unexpected model: %s", req.Model)
		}
		if req.Stream {
			t.Error("expected stream=false")
		}
		if req.KeepAlive == nil || *req.KeepAlive != "30m" {
			t.Errorf("expected keep_alive=30m, got %v", req.KeepAlive)
		}
		if req.Options == nil || req.Options.NumCtx == nil || *req.Options.NumCtx != 8192 {
			t.Errorf("expected options.num_ctx=8192, got %+v", req)
		}

		resp := chatResponse{
			Message:      Message{Role: "assistant", Content: "Hello!"},
			Done:         true,
			TotalDur:     2500000000,
			LoadDuration: 100000000,
			EvalCount:    12,
			EvalDuration: 150000000,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 8192)
	resp, err := client.Chat(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil)
	if err != nil {
		t.Fatalf("Chat() error: %v", err)
	}
	if resp.Message.Content != "Hello!" {
		t.Errorf("unexpected content: %s", resp.Message.Content)
	}
	if resp.TotalDur != 2500000000 {
		t.Errorf("expected TotalDur 2500000000, got %d", resp.TotalDur)
	}
	if resp.LoadDuration != 100000000 {
		t.Errorf("expected LoadDuration 100000000, got %d", resp.LoadDuration)
	}
	if resp.EvalCount != 12 {
		t.Errorf("expected EvalCount 12, got %d", resp.EvalCount)
	}
	if resp.EvalDuration != 150000000 {
		t.Errorf("expected EvalDuration 150000000, got %d", resp.EvalDuration)
	}
}

// TestCustomClient_KeepAliveEmpty verifies keep_alive is omitted when not configured.
func TestCustomClient_KeepAliveEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			KeepAlive *string `json:"keep_alive"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.KeepAlive != nil {
			t.Errorf("expected keep_alive omitted, got %q", *req.KeepAlive)
		}

		resp := chatResponse{
			Message: Message{Role: "assistant", Content: "Hello!"},
			Done:    true,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "", 0)
	if _, err := client.Chat(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil); err != nil {
		t.Fatalf("Chat() error: %v", err)
	}
}

// TestCustomClient_NumCtxEmpty verifies options.num_ctx is omitted when unset.
func TestCustomClient_NumCtxEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Options *chatOpts `json:"options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Options != nil {
			t.Errorf("expected options omitted, got %+v", req.Options)
		}

		resp := chatResponse{
			Message: Message{Role: "assistant", Content: "Hello!"},
			Done:    true,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "", 0)
	if _, err := client.Chat(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil); err != nil {
		t.Fatalf("Chat() error: %v", err)
	}
}

// TestCustomClient_ChatStream verifies the custom HTTP client can stream chat responses.
func TestCustomClient_ChatStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("response writer does not support flushing")
		}

		var req struct {
			KeepAlive *string   `json:"keep_alive"`
			Options   *chatOpts `json:"options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.KeepAlive == nil || *req.KeepAlive != "30m" {
			t.Errorf("expected keep_alive=30m, got %v", req.KeepAlive)
		}
		if req.Options == nil || req.Options.NumCtx == nil || *req.Options.NumCtx != 8192 {
			t.Errorf("expected options.num_ctx=8192, got %+v", req.Options)
		}

		chunks := []string{"Hello", " ", "World"}
		for _, chunk := range chunks {
			resp := chatResponse{
				Message: Message{Role: "assistant", Content: chunk},
				Done:    false,
			}
			json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
			flusher.Flush()
		}

		final := chatResponse{
			Done:         true,
			TotalDur:     2100000000,
			LoadDuration: 50000000,
			EvalCount:    6,
			EvalDuration: 600000000,
		}
		json.NewEncoder(w).Encode(final) //nolint:errcheck // best-effort test handler
		flusher.Flush()
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 8192)
	var collected string
	var last ChatResponse
	err := client.ChatStream(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil, func(chunk ChatResponse) bool {
		collected += chunk.Message.Content
		last = chunk
		return true
	})
	if err != nil {
		t.Fatalf("ChatStream() error: %v", err)
	}
	if collected != "Hello World" {
		t.Errorf("expected %q, got %q", "Hello World", collected)
	}
	if last.LoadDuration != 50000000 {
		t.Errorf("expected last LoadDuration 50000000, got %d", last.LoadDuration)
	}
	if last.TotalDur != 2100000000 {
		t.Errorf("expected last TotalDur 2100000000, got %d", last.TotalDur)
	}
}

// TestCustomClient_Embed verifies the custom HTTP client can generate embeddings.
func TestCustomClient_Embed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/embed" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}

		var req struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if len(req.Input) != 2 {
			t.Errorf("expected 2 inputs, got %d", len(req.Input))
		}

		resp := struct {
			Embeddings [][]float64 `json:"embeddings"`
		}{
			Embeddings: [][]float64{{0.1, 0.2, 0.3}, {0.4, 0.5, 0.6}},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	embeddings, err := client.Embed(context.Background(), []string{"hello", "world"})
	if err != nil {
		t.Fatalf("Embed() error: %v", err)
	}
	if len(embeddings) != 2 {
		t.Fatalf("expected 2 embeddings, got %d", len(embeddings))
	}
	if len(embeddings[0]) != 3 {
		t.Errorf("expected 3 dimensions, got %d", len(embeddings[0]))
	}
}

// TestCustomClient_ConnectionError verifies the custom client returns an error when Ollama is unreachable.
func TestCustomClient_ConnectionError(t *testing.T) {
	client := CreateOllamaClient("test-model", "http://localhost:19999", 5*time.Second, "30m", 0)
	_, err := client.Chat(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil)
	if err == nil {
		t.Fatal("expected error for connection failure")
	}
}

// TestCustomClient_EmbedEmpty verifies the custom client returns nil for empty input.
func TestCustomClient_EmbedEmpty(t *testing.T) {
	client := CreateOllamaClient("test-model", "http://localhost:11434", 5*time.Second, "30m", 0)
	embeddings, err := client.Embed(context.Background(), []string{})
	if err != nil {
		t.Fatalf("Embed() error: %v", err)
	}
	if embeddings != nil {
		t.Errorf("expected nil for empty input, got %v", embeddings)
	}
}

// TestNumCtxPtr verifies numCtxPtr returns nil for 0 and a pointer otherwise.
func TestNumCtxPtr(t *testing.T) {
	tests := []struct {
		name    string
		in      int
		wantNil bool
		wantVal int
	}{
		{name: "zero omitted", in: 0, wantNil: true},
		{name: "positive pointer", in: 8192, wantNil: false, wantVal: 8192},
		{name: "small positive", in: 256, wantNil: false, wantVal: 256},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := numCtxPtr(tt.in)
			if tt.wantNil {
				if got != nil {
					t.Errorf("expected nil, got %d", *got)
				}
				return
			}
			if got == nil || *got != tt.wantVal {
				t.Errorf("expected %d, got %v", tt.wantVal, got)
			}
		})
	}
}

// TestCustomClient_Generate verifies the custom HTTP client can generate text.
func TestCustomClient_Generate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/generate" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Method != "POST" {
			t.Errorf("unexpected method: %s", r.Method)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Model     string        `json:"model"`
			Prompt    string        `json:"prompt"`
			Stream    bool          `json:"stream"`
			KeepAlive *string       `json:"keep_alive"`
			Options   *generateOpts `json:"options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Model != "test-model" {
			t.Errorf("unexpected model: %s", req.Model)
		}
		if req.Stream {
			t.Error("expected stream=false")
		}
		if req.KeepAlive == nil || *req.KeepAlive != "30m" {
			t.Errorf("expected keep_alive=30m, got %v", req.KeepAlive)
		}
		if req.Options == nil || req.Options.NumCtx == nil || *req.Options.NumCtx != 8192 {
			t.Errorf("expected options.num_ctx=8192, got %+v", req.Options)
		}

		resp := generateResponse{
			Response:     "Test response",
			Done:         true,
			TotalDur:     2200000000,
			LoadDuration: 80000000,
			EvalCount:    9,
			EvalDuration: 900000000,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 8192)
	resp, err := client.Generate(context.Background(), "Test prompt", nil)
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
	if resp.Response != "Test response" {
		t.Errorf("unexpected response: %s", resp.Response)
	}
	if resp.TotalDur != 2200000000 {
		t.Errorf("expected TotalDur 2200000000, got %d", resp.TotalDur)
	}
	if resp.LoadDuration != 80000000 {
		t.Errorf("expected LoadDuration 80000000, got %d", resp.LoadDuration)
	}
	if resp.EvalCount != 9 {
		t.Errorf("expected EvalCount 9, got %d", resp.EvalCount)
	}
	if resp.EvalDuration != 900000000 {
		t.Errorf("expected EvalDuration 900000000, got %d", resp.EvalDuration)
	}
}

// TestCustomClient_List verifies the custom HTTP client can list available models.
func TestCustomClient_List(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Method != "GET" {
			t.Errorf("unexpected method: %s", r.Method)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		resp := listResponse{
			Models: []modelInfo{
				{Name: "model1", Size: 1000},
				{Name: "model2", Size: 2000},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	models, err := client.List(context.Background())
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(models))
	}
	if models[0].Name != "model1" {
		t.Errorf("unexpected model name: %s", models[0].Name)
	}
}

// TestCustomClient_Pull verifies the custom HTTP client can pull a model.
func TestCustomClient_Pull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pull" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	err := client.Pull(context.Background(), "test-model")
	if err != nil {
		t.Fatalf("Pull() error: %v", err)
	}
}

// TestCustomClient_Show verifies the custom HTTP client can show model info.
func TestCustomClient_Show(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/show" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		resp := showResponse{
			Size:       12345,
			ModifiedAt: "2026-01-01T00:00:00Z",
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	info, err := client.Show(context.Background(), "test-model")
	if err != nil {
		t.Fatalf("Show() error: %v", err)
	}
	if info.Name != "test-model" {
		t.Errorf("expected model name test-model, got %s", info.Name)
	}
	if info.Size != 12345 {
		t.Errorf("expected size 12345, got %d", info.Size)
	}
}

// TestCustomClient_Delete verifies the custom HTTP client can delete a model.
func TestCustomClient_Delete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/delete" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Method != "DELETE" {
			t.Errorf("unexpected method: %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	err := client.Delete(context.Background(), "test-model")
	if err != nil {
		t.Fatalf("Delete() error: %v", err)
	}
}

// TestCustomClient_Chat_HTTPError verifies the custom client handles HTTP errors.
func TestCustomClient_Chat_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	_, err := client.Chat(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil)
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

// TestCustomClient_Embed_HTTPError verifies the custom client handles HTTP errors for embedding.
func TestCustomClient_Embed_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	_, err := client.Embed(context.Background(), []string{"hello"})
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

// TestCustomClient_List_HTTPError verifies the custom client handles HTTP errors for listing.
func TestCustomClient_List_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	_, err := client.List(context.Background())
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

// TestCustomClient_Generate_HTTPError verifies the custom client handles HTTP errors for generation.
func TestCustomClient_Generate_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "30m", 0)
	_, err := client.Generate(context.Background(), "prompt", nil)
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

// TestCustomClient_ChatStream_StallError verifies a stream that produces no
// chunk for longer than the idle window aborts with the stall error instead of
// blocking forever: the idle timeout must catch a hung server while a
// slow-but-progressing stream (the real-world failure) stays alive.
func TestCustomClient_ChatStream_StallError(t *testing.T) {
	const idle = 200 * time.Millisecond

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("response writer does not support flushing")
		}

		first := chatResponse{Message: Message{Role: "assistant", Content: "hi"}}
		json.NewEncoder(w).Encode(first) //nolint:errcheck // best-effort test handler
		flusher.Flush()

		time.Sleep(5 * idle)
		// The server never sends anything again, so the idle window must fire.
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, idle, "30m", 0)
	err := client.ChatStream(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil, func(chunk ChatResponse) bool { return true })

	if err == nil {
		t.Fatal("expected stall error, got nil")
	}
	if !strings.Contains(err.Error(), "no response from ollama") {
		t.Errorf("expected stall error mentioning idle timeout, got: %v", err)
	}
}

// TestCustomClient_ChatStream_SlowProgress verifies a stream whose chunks are
// spaced within the idle window survives: slow generation must NOT be killed by
// the total-deadline bug.
func TestCustomClient_ChatStream_SlowProgress(t *testing.T) {
	// The idle window must be generous: the point is that the total stream
	// time can exceed it, not that a 150ms gap survives a loaded machine. A
	// 300ms window failed in `make test` when all packages ran in parallel.
	const idle = 2 * time.Second
	const chunks = 10
	const gap = idle / 8

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("response writer does not support flushing")
		}

		for i := 0; i < chunks; i++ {
			resp := chatResponse{Message: Message{Role: "assistant", Content: "x"}}
			json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
			flusher.Flush()
			time.Sleep(gap) // each gap is 1/8 of the idle window
		}
		final := chatResponse{Done: true}
		json.NewEncoder(w).Encode(final) //nolint:errcheck // best-effort test handler
		flusher.Flush()
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, idle, "30m", 0)
	var collected string
	err := client.ChatStream(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil, func(chunk ChatResponse) bool {
		collected += chunk.Message.Content
		return true
	})
	if err != nil {
		t.Fatalf("ChatStream() with slow-but-progressing chunks failed: %v", err)
	}
	if want := strings.Repeat("x", chunks); collected != want {
		t.Errorf("expected %q, got %q", want, collected)
	}
}

// TestOllamaChatTimeoutMessage verifies a slow server is reported as a timeout,
// not as "Ollama is not running". Measured live: a 683s generation for 68
// tokens was cut by the client timeout, and the old message sent the reader
// looking for a dead server instead of a stalled model.
func TestOllamaChatTimeoutMessage(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"message":{"role":"assistant","content":"late"}}`)); err != nil {
			t.Error(err)
		}
	}))
	defer slow.Close()

	client := CreateOllamaClient("m", slow.URL, 50*time.Millisecond, "", 0)
	_, err := client.Chat(context.Background(), []types.Message{{Role: "user", Content: "hi"}}, nil)
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	if !strings.Contains(err.Error(), "timed out after") {
		t.Fatalf("error = %v, want a timeout message", err)
	}
	if strings.Contains(err.Error(), "is Ollama running?") {
		t.Fatalf("timeout misreported as a connection failure: %v", err)
	}
}

// TestCustomClient_ChatSendsFormat verifies a JSON-mode request carries
// format="json" on the wire; without it the model is free to write prose and
// the reply-token cap can truncate the object.
func TestCustomClient_ChatSendsFormat(t *testing.T) {
	tests := []struct {
		name       string
		format     string
		wantOnWire bool
	}{
		{"json", "json", true},
		{"unset", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotFormat string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Format string `json:"format"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Errorf("decode request: %v", err)
					return
				}
				gotFormat = req.Format
				resp := chatResponse{Message: Message{Role: "assistant", Content: "{}"}, Done: true}
				json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
			}))
			defer server.Close()

			client := CreateOllamaClient("test-model", server.URL, 5*time.Second, "", 0)
			if _, err := client.Chat(context.Background(), []Message{
				{Role: "user", Content: "Hi"},
			}, &ChatOptions{Format: tt.format}); err != nil {
				t.Fatalf("Chat() error: %v", err)
			}
			if tt.wantOnWire && gotFormat != "json" {
				t.Fatalf("format on the wire = %q, want \"json\"", gotFormat)
			}
			if !tt.wantOnWire && gotFormat != "" {
				t.Fatalf("format on the wire = %q, want unset", gotFormat)
			}
		})
	}
}
