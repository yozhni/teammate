package index

import (
	"context"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/stack"
)

type mockSearcher struct {
	results []Result
	query   *graph.Query
	err     error
}

func (m *mockSearcher) Search(ctx context.Context, query string, topK int) ([]Result, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.results, nil
}

func (m *mockSearcher) GraphQuery() *graph.Query {
	return m.query
}

func TestContextBuilder_Build(t *testing.T) {
	store, err := graph.CreateStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}()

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

	chunks := []Result{
		{FilePath: "auth.go", LineStart: 10, LineEnd: 20, ChunkType: "function", ChunkName: "Login", Score: 0.9, Snippet: "func Login(user string) bool { return user != \"\" }"},
		{FilePath: "auth.go", LineStart: 25, LineEnd: 30, ChunkType: "function", ChunkName: "ValidateToken", Score: 0.7, Snippet: "func ValidateToken(token string) bool { return len(token) > 0 }"},
	}

	searcher := &mockSearcher{results: chunks, query: query}
	builder := CreateContextBuilder(searcher)

	ctx := context.Background()
	result, err := builder.Build(ctx, "Login", 5)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	if len(result.Chunks) != 2 {
		t.Errorf("expected 2 chunks, got %d", len(result.Chunks))
	}

	if len(result.Nodes) == 0 {
		t.Error("expected graph nodes, got none")
	}

	if !strings.Contains(result.Summary, "Login") {
		t.Error("expected 'Login' in summary")
	}
	if !strings.Contains(result.Summary, "Dependency Graph") {
		t.Error("expected 'Dependency Graph' in summary")
	}
	if !strings.Contains(result.Summary, "Code Context") {
		t.Error("expected 'Code Context' in summary")
	}
}

func TestContextBuilder_Build_SearchError(t *testing.T) {
	searcher := &mockSearcher{err: context.DeadlineExceeded}
	builder := CreateContextBuilder(searcher)

	_, err := builder.Build(context.Background(), "query", 5)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestContextBuilder_Build_NoResults(t *testing.T) {
	store, err := graph.CreateStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}()

	query := graph.CreateQuery(store)
	searcher := &mockSearcher{results: nil, query: query}
	builder := CreateContextBuilder(searcher)

	result, err := builder.Build(context.Background(), "nonexistent", 5)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	if !strings.Contains(result.Summary, "No relevant code found") {
		t.Error("expected 'No relevant code found' in summary")
	}
}

func TestTruncateToBudget(t *testing.T) {
	chunks := []Result{
		{Snippet: strings.Repeat("a", 4000)}, // ~1000 tokens
		{Snippet: strings.Repeat("b", 4000)}, // ~1000 tokens
		{Snippet: strings.Repeat("c", 4000)}, // ~1000 tokens
	}
	graphSummary := strings.Repeat("g", 4000) // ~1000 tokens

	// Budget: 2500 - 1000 (graph) - 500 (reserve) = 1000 tokens for chunks
	// Each chunk ~1000 tokens, so only 1 fits
	truncated := truncateToBudget(chunks, graphSummary, 2500)

	if len(truncated) >= len(chunks) {
		t.Errorf("expected truncation, got %d chunks (original %d)", len(truncated), len(chunks))
	}
	if len(truncated) == 0 {
		t.Error("expected at least 1 chunk, got 0")
	}
}

func TestEstimateTokens(t *testing.T) {
	tests := []struct {
		name string
		text string
		min  int
		max  int
	}{
		{"empty", "", 0, 0},
		{"short", "hello", 1, 2},
		{"code", "func Login(user string) bool {", 12, 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := estimateTokens(tt.text)
			if tokens < tt.min || tokens > tt.max {
				t.Errorf("estimateTokens(%q) = %d, want [%d, %d]", tt.text, tokens, tt.min, tt.max)
			}
		})
	}
}

func TestContextBuilder_BuildMessages(t *testing.T) {
	store, err := graph.CreateStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}()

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

	chunks := []Result{
		{FilePath: "auth.go", LineStart: 10, LineEnd: 20, ChunkType: "function", ChunkName: "Login", Score: 0.9, Snippet: "func Login(user string) bool { return user != \"\" }"},
	}

	searcher := &mockSearcher{results: chunks, query: query}
	builder := CreateContextBuilder(searcher)

	template := "You are a code assistant.\n\n## Context\n{context}\n\n## Code\n{code}\n\n## Question\nWhat does this do?"

	ctx := context.Background()
	result, err := builder.BuildMessages(ctx, "Login", 5, template)
	if err != nil {
		t.Fatalf("BuildMessages failed: %v", err)
	}

	if len(result.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(result.Messages))
	}

	if result.Messages[0].Role != "system" {
		t.Errorf("expected system message, got %s", result.Messages[0].Role)
	}

	if result.Messages[1].Role != "user" {
		t.Errorf("expected user message, got %s", result.Messages[1].Role)
	}

	if !strings.Contains(result.Messages[1].Content, "Login") {
		t.Error("expected 'Login' in user message")
	}

	if !strings.Contains(result.Messages[1].Content, "Dependency Graph") {
		t.Error("expected 'Dependency Graph' in user message")
	}

	if !strings.Contains(result.Messages[1].Content, "func Login") {
		t.Error("expected code snippet in user message")
	}

	if result.Summary == "" {
		t.Error("expected Summary to be populated")
	}

	if result.GraphSummary == "" {
		t.Error("expected GraphSummary to be populated")
	}

	if result.CodeSummary == "" {
		t.Error("expected CodeSummary to be populated")
	}
}

func TestContextBuilder_BuildMessages_SearchError(t *testing.T) {
	searcher := &mockSearcher{err: context.DeadlineExceeded}
	builder := CreateContextBuilder(searcher)

	_, err := builder.BuildMessages(context.Background(), "query", 5, "{context}\n{code}")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestContextBuilder_BuildMessages_Stack(t *testing.T) {
	store, err := graph.CreateStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}()

	searcher := &mockSearcher{results: nil, query: graph.CreateQuery(store)}
	builder := CreateContextBuilder(searcher)

	dir := t.TempDir()
	if err := SaveStack(StackFilePath(dir), &stack.Stack{Summary: "Languages: Go | Frameworks: gin"}); err != nil {
		t.Fatalf("SaveStack: %v", err)
	}
	builder.SetStackPath(StackFilePath(dir))

	result, err := builder.BuildMessages(context.Background(), "q", 5, "## Stack\n{stack}\n## Code\n{code}")
	if err != nil {
		t.Fatalf("BuildMessages: %v", err)
	}
	if !strings.Contains(result.Messages[1].Content, "Languages: Go") {
		t.Errorf("expected stack summary in message, got %q", result.Messages[1].Content)
	}
	if strings.Contains(result.Messages[1].Content, "{stack}") {
		t.Error("placeholder {stack} was not replaced")
	}
	if result.Stack != "Languages: Go | Frameworks: gin" {
		t.Errorf("Context.Stack = %q, want the loaded summary", result.Stack)
	}
}

func TestContextBuilder_BuildMessages_StackMissing(t *testing.T) {
	store, err := graph.CreateStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}()

	searcher := &mockSearcher{results: nil, query: graph.CreateQuery(store)}
	builder := CreateContextBuilder(searcher)
	builder.SetStackPath(StackFilePath(t.TempDir()))

	result, err := builder.BuildMessages(context.Background(), "q", 5, "## Stack\n{stack}\n## Code\n{code}")
	if err != nil {
		t.Fatalf("BuildMessages: %v", err)
	}
	if !strings.Contains(result.Messages[1].Content, "not detected") {
		t.Errorf("expected 'not detected' fallback, got %q", result.Messages[1].Content)
	}
}

func TestContextBuilder_BuildMessages_NoResults(t *testing.T) {
	store, err := graph.CreateStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}()

	query := graph.CreateQuery(store)
	searcher := &mockSearcher{results: nil, query: query}
	builder := CreateContextBuilder(searcher)

	result, err := builder.BuildMessages(context.Background(), "nonexistent", 5, "{context}\n{code}")
	if err != nil {
		t.Fatalf("BuildMessages failed: %v", err)
	}

	if len(result.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(result.Messages))
	}

	if !strings.Contains(result.Messages[1].Content, "No relevant code found") {
		t.Error("expected 'No relevant code found' in user message")
	}
}

func TestFormatCodeSummary(t *testing.T) {
	tests := []struct {
		name     string
		chunks   []Result
		contains string
	}{
		{
			name:     "empty",
			chunks:   nil,
			contains: "No relevant code found",
		},
		{
			name:     "single chunk",
			chunks:   []Result{{FilePath: "auth.go", LineStart: 10, LineEnd: 20, ChunkType: "function", ChunkName: "Login", Snippet: "func Login() {}"}},
			contains: "func Login",
		},
		{
			name: "multiple chunks",
			chunks: []Result{
				{FilePath: "auth.go", LineStart: 10, LineEnd: 20, ChunkType: "function", ChunkName: "Login", Snippet: "func Login() {}"},
				{FilePath: "auth.go", LineStart: 25, LineEnd: 30, ChunkType: "function", ChunkName: "Logout", Snippet: "func Logout() {}"},
			},
			contains: "Login",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatCodeSummary(tt.chunks)
			if !strings.Contains(result, tt.contains) {
				t.Errorf("formatCodeSummary() = %q, want to contain %q", result, tt.contains)
			}
		})
	}
}

func TestFormatCodeSummary_TruncatesLongSnippet(t *testing.T) {
	longSnippet := strings.Repeat("a", 600)
	chunks := []Result{
		{FilePath: "auth.go", LineStart: 10, LineEnd: 20, ChunkType: "function", ChunkName: "Login", Snippet: longSnippet},
	}

	result := formatCodeSummary(chunks)

	if strings.Contains(result, longSnippet) {
		t.Error("expected snippet to be truncated")
	}

	if !strings.Contains(result, "...") {
		t.Error("expected truncation indicator '...'")
	}

	if len(result) > len(longSnippet)+200 {
		t.Error("truncated result should be shorter than original snippet + overhead")
	}
}
