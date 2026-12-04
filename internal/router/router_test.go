package router

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/index"
	"github.com/yozhni/teammate/internal/llm"
	"github.com/yozhni/teammate/internal/types"
)

type mockSearcher struct {
	results []index.Result
	query   *graph.Query
	err     error
}

func (m *mockSearcher) Search(ctx context.Context, query string, topK int) ([]index.Result, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.results, nil
}

func (m *mockSearcher) GraphQuery() *graph.Query {
	return m.query
}

type mockOllamaClient struct {
	chatFunc   func(ctx context.Context, messages []index.Message, opts *llm.ChatOptions) (*llm.ChatResponse, error)
	streamFunc func(ctx context.Context, messages []index.Message, opts *llm.ChatOptions, onChunk func(llm.ChatResponse) bool) error
}

func (m *mockOllamaClient) Chat(ctx context.Context, messages []index.Message, opts *llm.ChatOptions) (*llm.ChatResponse, error) {
	if m.chatFunc != nil {
		return m.chatFunc(ctx, messages, opts)
	}
	return &llm.ChatResponse{Message: index.Message{Role: "assistant", Content: "test response"}}, nil
}

func (m *mockOllamaClient) ChatStream(ctx context.Context, messages []index.Message, opts *llm.ChatOptions, onChunk func(llm.ChatResponse) bool) error {
	if m.streamFunc != nil {
		return m.streamFunc(ctx, messages, opts, onChunk)
	}
	onChunk(llm.ChatResponse{Message: index.Message{Role: "assistant", Content: "chunk1 "}})
	onChunk(llm.ChatResponse{Message: index.Message{Role: "assistant", Content: "chunk2"}})
	return nil
}

func (m *mockOllamaClient) Generate(ctx context.Context, prompt string, opts *llm.GenerateOptions) (*llm.GenerateResponse, error) {
	return &llm.GenerateResponse{}, nil
}

func (m *mockOllamaClient) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return nil, nil
}

func (m *mockOllamaClient) Pull(ctx context.Context, model string) error { return nil }

func (m *mockOllamaClient) List(ctx context.Context) ([]llm.ModelInfo, error) {
	return nil, nil
}

func (m *mockOllamaClient) Show(ctx context.Context, model string) (*llm.ModelInfo, error) {
	return nil, nil
}

func (m *mockOllamaClient) Delete(ctx context.Context, model string) error { return nil }

func createTestSearcher(t *testing.T) *mockSearcher {
	t.Helper()
	store, err := graph.CreateStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	})

	loginID, err := store.UpsertNode(&graph.Node{Name: "Login", Kind: graph.NodeFunction, FilePath: "auth.go", StartLine: 10, EndLine: 20})
	if err != nil {
		t.Fatal(err)
	}
	callerID, err := store.UpsertNode(&graph.Node{Name: "HandleRequest", Kind: graph.NodeFunction, FilePath: "handler.go", StartLine: 5, EndLine: 15})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.UpsertEdge(&graph.Edge{SourceID: callerID, TargetID: loginID, Kind: graph.EdgeCalls, FilePath: "handler.go", LineNumber: 12})
	if err != nil {
		t.Fatal(err)
	}

	query := graph.CreateQuery(store)
	chunks := []index.Result{
		{FilePath: "auth.go", LineStart: 10, LineEnd: 20, ChunkType: "function", ChunkName: "Login", Score: 0.9, Snippet: "func Login(user string) bool { return user != \"\" }"},
	}

	return &mockSearcher{results: chunks, query: query}
}

func TestRouter_Route(t *testing.T) {
	searcher := createTestSearcher(t)

	var capturedMessages []index.Message
	mock := &mockOllamaClient{
		chatFunc: func(ctx context.Context, messages []index.Message, opts *llm.ChatOptions) (*llm.ChatResponse, error) {
			capturedMessages = messages
			return &llm.ChatResponse{
				Message:   index.Message{Role: "assistant", Content: "Login authenticates users."},
				EvalCount: 42,
			}, nil
		},
	}

	r := &Router{
		client:  mock,
		loader:  llm.CreatePromptLoader("../../configs/prompts"),
		builder: index.CreateContextBuilder(searcher),
		model:   "test-model",
	}

	result, err := r.Route(context.Background(), "Login", "code_explain")
	if err != nil {
		t.Fatalf("Route failed: %v", err)
	}

	if result.Response != "Login authenticates users." {
		t.Errorf("expected 'Login authenticates users.', got %q", result.Response)
	}

	if result.TokensUsed != 42 {
		t.Errorf("expected 42 tokens, got %d", result.TokensUsed)
	}

	if result.Context == nil {
		t.Fatal("expected context, got nil")
	}

	if len(capturedMessages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(capturedMessages))
	}

	if capturedMessages[0].Role != "system" {
		t.Errorf("expected system message, got %s", capturedMessages[0].Role)
	}

	if capturedMessages[1].Role != "user" {
		t.Errorf("expected user message, got %s", capturedMessages[1].Role)
	}

	if !strings.Contains(capturedMessages[1].Content, "Login") {
		t.Error("expected 'Login' in user message")
	}
}

func TestRouter_Route_PromptNotFound(t *testing.T) {
	searcher := createTestSearcher(t)
	mock := &mockOllamaClient{}

	r := &Router{
		client:  mock,
		loader:  llm.CreatePromptLoader("../../configs/prompts"),
		builder: index.CreateContextBuilder(searcher),
		model:   "test-model",
	}

	_, err := r.Route(context.Background(), "Login", "nonexistent_prompt")
	if err == nil {
		t.Fatal("expected error for nonexistent prompt")
	}
}

func TestRouter_Route_SearchError(t *testing.T) {
	searcher := &mockSearcher{err: context.DeadlineExceeded}
	mock := &mockOllamaClient{}

	r := &Router{
		client:  mock,
		loader:  llm.CreatePromptLoader("../../configs/prompts"),
		builder: index.CreateContextBuilder(searcher),
		model:   "test-model",
	}

	_, err := r.Route(context.Background(), "query", "code_explain")
	if err == nil {
		t.Fatal("expected error from search")
	}
}

func TestRouter_RouteStream(t *testing.T) {
	searcher := createTestSearcher(t)

	var chunks []string
	mock := &mockOllamaClient{
		streamFunc: func(ctx context.Context, messages []index.Message, opts *llm.ChatOptions, onChunk func(llm.ChatResponse) bool) error {
			onChunk(llm.ChatResponse{Message: index.Message{Role: "assistant", Content: "chunk1 "}})
			onChunk(llm.ChatResponse{Message: index.Message{Role: "assistant", Content: "chunk2"}})
			return nil
		},
	}

	r := &Router{
		client:  mock,
		loader:  llm.CreatePromptLoader("../../configs/prompts"),
		builder: index.CreateContextBuilder(searcher),
		model:   "test-model",
	}

	result, err := r.RouteStream(context.Background(), "Login", "code_explain", func(s string) bool {
		chunks = append(chunks, s)
		return true
	})
	if err != nil {
		t.Fatalf("RouteStream failed: %v", err)
	}

	if result.Response != "chunk1 chunk2" {
		t.Errorf("expected 'chunk1 chunk2', got %q", result.Response)
	}

	if len(chunks) != 2 {
		t.Errorf("expected 2 chunks, got %d", len(chunks))
	}
}

func TestRouter_RouteStream_Error(t *testing.T) {
	searcher := createTestSearcher(t)
	mock := &mockOllamaClient{
		streamFunc: func(ctx context.Context, messages []index.Message, opts *llm.ChatOptions, onChunk func(llm.ChatResponse) bool) error {
			return context.DeadlineExceeded
		},
	}

	r := &Router{
		client:  mock,
		loader:  llm.CreatePromptLoader("../../configs/prompts"),
		builder: index.CreateContextBuilder(searcher),
		model:   "test-model",
	}

	_, err := r.RouteStream(context.Background(), "Login", "code_explain", func(s string) bool {
		return true
	})
	if err == nil {
		t.Fatal("expected error from stream")
	}
}

func TestRouter_RouteAgent(t *testing.T) {
	searcher := createTestSearcher(t)
	mock := &mockOllamaClient{
		chatFunc: func(ctx context.Context, messages []index.Message, opts *llm.ChatOptions) (*llm.ChatResponse, error) {
			return &llm.ChatResponse{
				Message: index.Message{Role: "assistant", Content: "<answer>Login handles authentication.</answer>"},
			}, nil
		},
	}

	r := &Router{
		client:  mock,
		loader:  llm.CreatePromptLoader("../../configs/prompts"),
		builder: index.CreateContextBuilder(searcher),
		model:   "test-model",
	}

	result, err := r.RouteAgent(context.Background(), "explain login")
	if err != nil {
		t.Fatalf("RouteAgent failed: %v", err)
	}

	if result.Response != "Login handles authentication." {
		t.Errorf("expected 'Login handles authentication.', got %q", result.Response)
	}
}

func TestRouter_RouteAgent_PassesHistory(t *testing.T) {
	searcher := createTestSearcher(t)
	var captured []index.Message
	mock := &mockOllamaClient{
		chatFunc: func(ctx context.Context, messages []index.Message, opts *llm.ChatOptions) (*llm.ChatResponse, error) {
			captured = append([]index.Message(nil), messages...)
			return &llm.ChatResponse{
				Message: index.Message{Role: "assistant", Content: "<answer>cobra</answer>"},
			}, nil
		},
	}

	r := &Router{
		client:      mock,
		loader:      llm.CreatePromptLoader("../../configs/prompts"),
		builder:     index.CreateContextBuilder(searcher),
		model:       "test-model",
		agentBudget: 8000,
	}
	r.SetHistory([]types.Message{
		{Role: "user", Content: "Which file defines Command?"},
		{Role: "assistant", Content: "command.go"},
	})

	if _, err := r.RouteAgent(context.Background(), "Which package does that file belong to?"); err != nil {
		t.Fatalf("RouteAgent failed: %v", err)
	}
	if len(captured) != 4 {
		t.Fatalf("agent saw %d messages, want 4: %+v", len(captured), captured)
	}
	if captured[1].Content != "Which file defines Command?" ||
		captured[2].Content != "command.go" ||
		captured[3].Content != "Which package does that file belong to?" {
		t.Errorf("history was not inserted before the query: %+v", captured)
	}
}

func TestVerifyReferences_NoRefs(t *testing.T) {
	input := "No file references here."
	result := verifyReferences(input)
	if result != input {
		t.Errorf("expected unchanged output, got %q", result)
	}
}

func TestVerifyReferences_ValidRef(t *testing.T) {
	tmpDir := t.TempDir()
	file := filepath.Join(tmpDir, "main.go")
	if err := os.WriteFile(file, []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}

	input := "See main.go:10 for details."
	// verifyReferences uses relative paths, so this won't match unless
	// we're in the right directory. Test the no-match case.
	result := verifyReferences(input)
	if !strings.Contains(result, "main.go:10") {
		t.Error("expected ref to remain in output")
	}
}

func TestVerifyReferences_PathTraversal(t *testing.T) {
	input := "See ../../etc/passwd:1 for secrets."
	result := verifyReferences(input)
	// Should skip traversal paths, not flag them as invalid
	if strings.Contains(result, "could not be verified") {
		t.Error("should not verify traversal paths")
	}
}

func TestVerifyReferences_NonexistentFile(t *testing.T) {
	input := "See nonexistent_file.go:5 for logic."
	result := verifyReferences(input)
	if !strings.Contains(result, "could not be verified") {
		t.Error("expected unverifiable ref to be flagged")
	}
}

func TestWithHistory(t *testing.T) {
	sys := types.Message{Role: "system", Content: "sys"}
	query := types.Message{Role: "user", Content: "current question"}
	messages := []types.Message{sys, query}
	history := []types.Message{
		{Role: "user", Content: "prior q"},
		{Role: "assistant", Content: "prior a"},
	}

	got := withHistory(messages, history)
	if len(got) != 4 {
		t.Fatalf("got %d messages, want 4", len(got))
	}
	if got[0] != sys {
		t.Errorf("first message = %+v, want system", got[0])
	}
	if got[1].Content != "prior q" || got[2].Content != "prior a" {
		t.Errorf("history not inserted in order: %+v", got[1:3])
	}
	if got[3] != query {
		t.Errorf("final message = %+v, want the current query", got[3])
	}

	// No history leaves messages unchanged.
	if out := withHistory(messages, nil); len(out) != 2 {
		t.Errorf("empty history changed message count to %d", len(out))
	}
}
