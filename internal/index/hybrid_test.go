package index

import (
	"context"
	"errors"
	"testing"
)

type mockVectorQuerier struct {
	results []Result
}

func (m *mockVectorQuerier) Query(ctx context.Context, embedding []float32, topK int) ([]Result, error) {
	// Mirror chromem-go, which rejects a non-positive result count.
	if topK <= 0 {
		return nil, errors.New("nResults must be > 0")
	}
	return m.results, nil
}

func (m *mockVectorQuerier) Count() int {
	return len(m.results)
}

type mockBM25Querier struct {
	results []Result
}

func (m *mockBM25Querier) Query(ctx context.Context, queryStr string, topK int) ([]Result, error) {
	return m.results, nil
}

// TestHybridSearcher_RRFMerge verifies Reciprocal Rank Fusion merges vector and BM25 results.
func TestHybridSearcher_RRFMerge(t *testing.T) {
	vectorResults := []Result{
		{ID: "doc1", Score: 0.9, FilePath: "auth.go", ChunkName: "Login"},
		{ID: "doc2", Score: 0.7, FilePath: "db.go", ChunkName: "Query"},
	}

	bm25Results := []Result{
		{ID: "doc2", Score: 0.8, FilePath: "db.go", ChunkName: "Query"},
		{ID: "doc3", Score: 0.6, FilePath: "user.go", ChunkName: "User"},
	}

	vectorStore := &mockVectorQuerier{results: vectorResults}
	bm25Index := &mockBM25Querier{results: bm25Results}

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

// TestHybridSearcher_EmptyResults verifies hybrid search handles empty result sets.
func TestHybridSearcher_EmptyResults(t *testing.T) {
	vectorStore := &mockVectorQuerier{results: []Result{}}
	bm25Index := &mockBM25Querier{results: []Result{}}

	searcher := CreateHybridSearcher(vectorStore, bm25Index, 60, 1.25, 0.22)
	results, err := searcher.Search(context.Background(), "query", []float32{0.1}, 5)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}
