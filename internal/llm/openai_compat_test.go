package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOpenAICompat_Chat(t *testing.T) {
	var gotAuth, gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")

		var req struct {
			Model     string      `json:"model"`
			Messages  []oaMessage `json:"messages"`
			Stream    bool        `json:"stream"`
			MaxTokens *int        `json:"max_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Model != "gpt-test" {
			t.Errorf("model = %q, want gpt-test", req.Model)
		}
		if req.Stream {
			t.Error("expected stream=false")
		}
		if len(req.Messages) != 1 || req.Messages[0].Content != "Hi" {
			t.Errorf("unexpected messages: %+v", req.Messages)
		}
		if req.MaxTokens == nil || *req.MaxTokens != 42 {
			t.Errorf("max_tokens = %v, want 42", req.MaxTokens)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Hello!"},"finish_reason":"stop"}],"usage":{"completion_tokens":7}}`)) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOpenAICompatClient("gpt-test", server.URL, "secret-key", 5*time.Second)
	n := 42
	resp, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "Hi"}}, &ChatOptions{NumPredict: &n})
	if err != nil {
		t.Fatalf("Chat() error: %v", err)
	}

	if gotPath != "/chat/completions" {
		t.Errorf("path = %q, want /chat/completions", gotPath)
	}
	if gotAuth != "Bearer secret-key" {
		t.Errorf("Authorization = %q, want Bearer secret-key", gotAuth)
	}
	if resp.Message.Content != "Hello!" {
		t.Errorf("content = %q, want Hello!", resp.Message.Content)
	}
	if resp.DoneReason != "stop" {
		t.Errorf("DoneReason = %q, want stop", resp.DoneReason)
	}
	if resp.EvalCount != 7 {
		t.Errorf("EvalCount = %d, want 7", resp.EvalCount)
	}
}

func TestOpenAICompat_ChatStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("response writer does not support flushing")
		}
		for _, chunk := range []string{
			`data: {"choices":[{"delta":{"content":"Hel"}}]}`,
			`data: {"choices":[{"delta":{"content":"lo"}}]}`,
			`data: [DONE]`,
		} {
			_, _ = w.Write([]byte(chunk + "\n\n")) //nolint:errcheck // best-effort test handler
			flusher.Flush()
		}
	}))
	defer server.Close()

	client := CreateOpenAICompatClient("gpt-test", server.URL, "k", 5*time.Second)
	var got string
	err := client.ChatStream(context.Background(), []Message{{Role: "user", Content: "Hi"}}, nil, func(resp ChatResponse) bool {
		got += resp.Message.Content
		return true
	})
	if err != nil {
		t.Fatalf("ChatStream() error: %v", err)
	}
	if got != "Hello" {
		t.Errorf("streamed content = %q, want Hello", got)
	}
}

func TestOpenAICompat_Embed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			t.Errorf("path = %q, want /embeddings", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		// Return out of order to verify index-based ordering.
		_, _ = w.Write([]byte(`{"data":[{"index":1,"embedding":[0.3,0.4]},{"index":0,"embedding":[0.1,0.2]}]}`)) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOpenAICompatClient("embed-test", server.URL, "k", 5*time.Second)
	vecs, err := client.Embed(context.Background(), []string{"a", "b"})
	if err != nil {
		t.Fatalf("Embed() error: %v", err)
	}
	if len(vecs) != 2 {
		t.Fatalf("got %d vectors, want 2", len(vecs))
	}
	if vecs[0][0] != 0.1 || vecs[1][0] != 0.3 {
		t.Errorf("vectors not ordered by index: %+v", vecs)
	}
}

func TestOpenAICompat_ChatErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`)) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOpenAICompatClient("m", server.URL, "bad", 5*time.Second)
	_, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "Hi"}}, nil)
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
}

func TestOpenAICompat_NoAPIKeyOmitsAuth(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`)) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOpenAICompatClient("m", server.URL, "", 5*time.Second)
	if _, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "Hi"}}, nil); err != nil {
		t.Fatalf("Chat() error: %v", err)
	}
	if gotAuth != "" {
		t.Errorf("Authorization = %q, want empty when no api key", gotAuth)
	}
}

func TestOpenAICompat_Generate(t *testing.T) {
	var gotMessages []oaMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []oaMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		gotMessages = req.Messages
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"answer"}}]}`)) //nolint:errcheck // best-effort test handler
	}))
	defer server.Close()

	client := CreateOpenAICompatClient("m", server.URL, "k", 5*time.Second)
	resp, err := client.Generate(context.Background(), "question", &GenerateOptions{System: "be brief"})
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
	if resp.Response != "answer" {
		t.Errorf("Response = %q, want answer", resp.Response)
	}
	if len(gotMessages) != 2 || gotMessages[0].Role != "system" || gotMessages[1].Role != "user" {
		t.Errorf("unexpected messages: %+v", gotMessages)
	}
}
