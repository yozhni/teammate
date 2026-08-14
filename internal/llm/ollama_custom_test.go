//go:build !ollama_sdk

package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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
			Model    string    `json:"model"`
			Messages []Message `json:"messages"`
			Stream   bool      `json:"stream"`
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

		resp := chatResponse{
			Message: Message{Role: "assistant", Content: "Hello!"},
			Done:    true,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
	resp, err := client.Chat(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil)
	if err != nil {
		t.Fatalf("Chat() error: %v", err)
	}
	if resp.Message.Content != "Hello!" {
		t.Errorf("unexpected content: %s", resp.Message.Content)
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

		chunks := []string{"Hello", " ", "World"}
		for _, chunk := range chunks {
			resp := chatResponse{
				Message: Message{Role: "assistant", Content: chunk},
				Done:    false,
			}
			json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
			flusher.Flush()
		}

		final := chatResponse{Done: true}
		json.NewEncoder(w).Encode(final) //nolint:errcheck // best-effort test handler
		flusher.Flush()
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
	var collected string
	err := client.ChatStream(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil, func(chunk ChatResponse) bool {
		collected += chunk.Message.Content
		return true
	})
	if err != nil {
		t.Fatalf("ChatStream() error: %v", err)
	}
	if collected != "Hello World" {
		t.Errorf("expected %q, got %q", "Hello World", collected)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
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
	client := CreateOllamaClient("test-model", "http://localhost:19999", 5*time.Second)
	_, err := client.Chat(context.Background(), []Message{
		{Role: "user", Content: "Hi"},
	}, nil)
	if err == nil {
		t.Fatal("expected error for connection failure")
	}
}

// TestCustomClient_EmbedEmpty verifies the custom client returns nil for empty input.
func TestCustomClient_EmbedEmpty(t *testing.T) {
	client := CreateOllamaClient("test-model", "http://localhost:11434", 5*time.Second)
	embeddings, err := client.Embed(context.Background(), []string{})
	if err != nil {
		t.Fatalf("Embed() error: %v", err)
	}
	if embeddings != nil {
		t.Errorf("expected nil for empty input, got %v", embeddings)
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
			Model  string `json:"model"`
			Prompt string `json:"prompt"`
			Stream bool   `json:"stream"`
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

		resp := generateResponse{
			Response: "Test response",
			Done:     true,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
	resp, err := client.Generate(context.Background(), "Test prompt", nil)
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
	if resp.Response != "Test response" {
		t.Errorf("unexpected response: %s", resp.Response)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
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

	client := CreateOllamaClient("test-model", server.URL, 5*time.Second)
	_, err := client.Generate(context.Background(), "prompt", nil)
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}
