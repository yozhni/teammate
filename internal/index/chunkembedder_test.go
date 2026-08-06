package index

import (
	"context"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/docs"
)

func TestChunkEmbedder_EmbedAndStore(t *testing.T) {
	mockEmbedder := &mockEmbedder{}
	mockVector := &mockVectorStore{}
	mockBM25 := &mockBM25Store{}

	ce := NewChunkEmbedder(mockEmbedder, mockVector, mockBM25, 2)

	texts := []string{"chunk1", "chunk2", "chunk3"}
	ids := []string{"id1", "id2", "id3"}
	meta := []map[string]string{
		{"file_path": "main.go"},
		{"file_path": "lib.go"},
		{"file_path": "util.go"},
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

func TestChunkEmbedder_EmbedAndStoreEmpty(t *testing.T) {
	mockEmbedder := &mockEmbedder{}
	mockVector := &mockVectorStore{}
	mockBM25 := &mockBM25Store{}

	ce := NewChunkEmbedder(mockEmbedder, mockVector, mockBM25, 32)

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

	if meta[0]["file_path"] != "README.md" {
		t.Errorf("got file_path %s, want README.md", meta[0]["file_path"])
	}

	if meta[0]["key"] != "value" {
		t.Errorf("got metadata key %s, want value", meta[0]["key"])
	}
}

// mockEmbedder implements llm.Embedder for testing.
type mockEmbedder struct{}

func (m *mockEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	result := make([][]float32, len(texts))
	for i := range result {
		result[i] = []float32{0.1, 0.2, 0.3}
	}
	return result, nil
}

// mockVectorStore implements VectorStore for testing.
type mockVectorStore struct {
	addCalls int
}

func (m *mockVectorStore) Add(ctx context.Context, ids []string, embeddings [][]float32, meta []map[string]string) error {
	m.addCalls++
	return nil
}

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

func (m *mockBM25Store) Query(ctx context.Context, query string, topK int) ([]Result, error) {
	return nil, nil
}

func (m *mockBM25Store) Save(path string) error { return nil }
func (m *mockBM25Store) Load(path string) error { return nil }
func (m *mockBM25Store) Close() error           { return nil }
