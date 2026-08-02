package index

import (
	"context"
	"testing"
)

type mockVectorStore struct {
	results []Result
}

func (m *mockVectorStore) Add(ctx context.Context, ids []string, embeddings [][]float32, metadocs []map[string]string) error {
	return nil
}

func (m *mockVectorStore) Query(ctx context.Context, embedding []float32, topK int) ([]Result, error) {
	return m.results, nil
}

func (m *mockVectorStore) Count() int {
	return len(m.results)
}

func (m *mockVectorStore) Save(path string) error { return nil }
func (m *mockVectorStore) Load(path string) error { return nil }

type mockBM25Index struct {
	results []Result
}

func (m *mockBM25Index) Add(ctx context.Context, id string, text string, metadoc map[string]string) error {
	return nil
}

func (m *mockBM25Index) Query(ctx context.Context, queryStr string, topK int) ([]Result, error) {
	return m.results, nil
}

func (m *mockBM25Index) Save(path string) (*BleveIndex, error) { return nil, nil }
func (m *mockBM25Index) Load(path string) (*BleveIndex, error) { return nil, nil }
func (m *mockBM25Index) Close() error                          { return nil }

func TestHybridSearcher_RRFMerge(t *testing.T) {
	vectorResults := []Result{
		{ID: "doc1", Score: 0.9, FilePath: "auth.go", ChunkName: "Login"},
		{ID: "doc2", Score: 0.7, FilePath: "db.go", ChunkName: "Query"},
	}

	bm25Results := []Result{
		{ID: "doc2", Score: 0.8, FilePath: "db.go", ChunkName: "Query"},
		{ID: "doc3", Score: 0.6, FilePath: "user.go", ChunkName: "User"},
	}

	vectorStore := &mockVectorStore{results: vectorResults}
	bm25Index := &mockBM25Index{results: bm25Results}

	searcher := CreateHybridSearcher(vectorStore, bm25Index, 60, 1.25, 0.22)
	results, err := searcher.Search(context.Background(), "query", []float32{0.1, 0.2}, 3)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}

	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}

	if results[0].ID != "doc2" {
		t.Errorf("expected doc2 as top result (appears in both), got %s", results[0].ID)
	}
}

func TestHybridSearcher_EmptyResults(t *testing.T) {
	vectorStore := &mockVectorStore{results: []Result{}}
	bm25Index := &mockBM25Index{results: []Result{}}

	searcher := CreateHybridSearcher(vectorStore, bm25Index, 60, 1.25, 0.22)
	results, err := searcher.Search(context.Background(), "query", []float32{0.1}, 5)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}
