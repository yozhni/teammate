package index

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/docs"
	"github.com/yozhni/teammate/internal/llm"
)

// TestChunkEmbedder_EmbedAndStore verifies embedding and storing chunks in vector + BM25 stores.
func TestChunkEmbedder_EmbedAndStore(t *testing.T) {
	mockClient := &mockOllamaClient{}
	mockVector := &mockVectorStore{}
	mockBM25 := &mockBM25Store{}

	ce := CreateChunkEmbedder(mockClient, mockVector, mockBM25, 2)

	texts := []string{"chunk1", "chunk2", "chunk3"}
	ids := []string{"id1", "id2", "id3"}
	meta := []map[string]string{
		{KeyFilePath: "main.go"},
		{KeyFilePath: "lib.go"},
		{KeyFilePath: "util.go"},
	}

	ctx := context.Background()
	start := time.Now()

	errors := ce.EmbedAndStore(ctx, texts, ids, meta, start)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	if mockVector.addCalls != 1 {
		t.Errorf("vector.Add called %d times, want 1", mockVector.addCalls)
	}

	if mockBM25.addCalls != 3 {
		t.Errorf("bm25.Add called %d times, want 3", mockBM25.addCalls)
	}
}

// TestChunkEmbedder_EmbedAndStoreEmpty verifies no-ops when given empty input.
func TestChunkEmbedder_EmbedAndStoreEmpty(t *testing.T) {
	mockClient := &mockOllamaClient{}
	mockVector := &mockVectorStore{}
	mockBM25 := &mockBM25Store{}

	ce := CreateChunkEmbedder(mockClient, mockVector, mockBM25, 32)

	ctx := context.Background()
	start := time.Now()

	errors := ce.EmbedAndStore(ctx, nil, nil, nil, start)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	if mockVector.addCalls != 0 {
		t.Errorf("vector.Add called %d times, want 0", mockVector.addCalls)
	}
}

// TestPrepareDocChunks verifies PrepareDocChunks correctly formats doc chunks for embedding.
func TestPrepareDocChunks(t *testing.T) {
	chunks := []docs.DocChunk{
		{
			Source:    "README.md",
			ChunkType: "doc_markdown",
			Name:      "Introduction",
			Content:   "This is a readme.",
			LineStart: 1,
			LineEnd:   10,
			Metadata:  map[string]string{"key": "value"},
		},
		{
			Source:    "docs/guide.md",
			ChunkType: "doc_markdown",
			Name:      "User Guide",
			Content:   "How to use the tool.",
			LineStart: 1,
			LineEnd:   20,
		},
	}

	texts, ids, meta := PrepareDocChunks(chunks)

	if len(texts) != 2 {
		t.Errorf("got %d texts, want 2", len(texts))
	}

	if len(ids) != 2 {
		t.Errorf("got %d ids, want 2", len(ids))
	}

	if len(meta) != 2 {
		t.Errorf("got %d meta, want 2", len(meta))
	}

	if ids[0] != "doc:README.md:0" {
		t.Errorf("got id %s, want doc:README.md:0", ids[0])
	}

	if meta[0][KeyFilePath] != "README.md" {
		t.Errorf("got file_path %s, want README.md", meta[0][KeyFilePath])
	}

	if meta[0]["key"] != "value" {
		t.Errorf("got metadata key %s, want value", meta[0]["key"])
	}
}

// mockOllamaClient implements llm.OllamaClient for testing.
type mockOllamaClient struct{}

func (m *mockOllamaClient) Chat(ctx context.Context, messages []llm.Message, opts *llm.ChatOptions) (*llm.ChatResponse, error) {
	return &llm.ChatResponse{}, nil
}

func (m *mockOllamaClient) ChatStream(ctx context.Context, messages []llm.Message, opts *llm.ChatOptions, onChunk func(llm.ChatResponse) bool) error {
	return nil
}

func (m *mockOllamaClient) Generate(ctx context.Context, prompt string, opts *llm.GenerateOptions) (*llm.GenerateResponse, error) {
	return &llm.GenerateResponse{}, nil
}

func (m *mockOllamaClient) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	result := make([][]float32, len(texts))
	for i := range result {
		result[i] = []float32{0.1, 0.2, 0.3}
	}
	return result, nil
}

func (m *mockOllamaClient) Pull(ctx context.Context, model string) error { return nil }
func (m *mockOllamaClient) List(ctx context.Context) ([]llm.ModelInfo, error) {
	return nil, nil
}
func (m *mockOllamaClient) Show(ctx context.Context, model string) (*llm.ModelInfo, error) {
	return nil, nil
}
func (m *mockOllamaClient) Delete(ctx context.Context, model string) error { return nil }

// mockVectorStore implements VectorStore for testing.
type mockVectorStore struct {
	addCalls int
}

func (m *mockVectorStore) Add(ctx context.Context, ids []string, embeddings [][]float32, meta []map[string]string) error {
	m.addCalls++
	return nil
}

func (m *mockVectorStore) Delete(ctx context.Context, ids []string) error        { return nil }
func (m *mockVectorStore) DeleteByFilePath(ctx context.Context, fp string) error { return nil }
func (m *mockVectorStore) Query(ctx context.Context, embedding []float32, topK int) ([]Result, error) {
	return nil, nil
}

func (m *mockVectorStore) Save(path string) error { return nil }
func (m *mockVectorStore) Load(path string) error { return nil }
func (m *mockVectorStore) Count() int             { return 0 }

// mockBM25Store implements BM25Store for testing.
type mockBM25Store struct {
	addCalls int
}

func (m *mockBM25Store) Add(ctx context.Context, id, text string, meta map[string]string) error {
	m.addCalls++
	return nil
}

func (m *mockBM25Store) Delete(id string) error                 { return nil }
func (m *mockBM25Store) DeleteByFilePath(filePath string) error { return nil }
func (m *mockBM25Store) Query(ctx context.Context, query string, topK int) ([]Result, error) {
	return nil, nil
}

func (m *mockBM25Store) Save(path string) error { return nil }
func (m *mockBM25Store) Load(path string) error { return nil }
func (m *mockBM25Store) Close() error           { return nil }

// panicBM25Store panics on Add to exercise EmbedAndStore's recovery path.
type panicBM25Store struct {
	mockBM25Store
	recovered int
}

func (m *panicBM25Store) Add(ctx context.Context, id, text string, meta map[string]string) error {
	panic("simulated bleve write panic")
}

func (m *panicBM25Store) Recover() error {
	m.recovered++
	return nil
}

func TestChunkEmbedder_RecoversFromPanic(t *testing.T) {
	mb := &panicBM25Store{}
	ce := CreateChunkEmbedder(&mockOllamaClient{}, &mockVectorStore{}, mb, 32)

	errs := ce.EmbedAndStore(context.Background(), []string{"x"}, []string{"id"}, []map[string]string{{}}, time.Now())

	if len(errs) == 0 {
		t.Fatal("expected an error from the panic, got none")
	}
	if !strings.Contains(errs[0], "panic") {
		t.Errorf("error = %q, want it to mention panic", errs[0])
	}
	if mb.recovered != 1 {
		t.Errorf("Recover called %d times, want 1", mb.recovered)
	}
}
