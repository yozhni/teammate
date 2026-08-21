package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/philippgille/chromem-go"
)

// Result represents a single search result returned from the vector or BM25 index.
type Result struct {
	ID        string
	Score     float64
	FilePath  string
	ChunkType string
	ChunkName string
	LineStart int
	LineEnd   int
	Snippet   string
}

// VectorQuerier defines the interface for read-only vector similarity search.
type VectorQuerier interface {
	Query(ctx context.Context, embedding []float32, topK int) ([]Result, error)
	Count() int
}

// VectorStore defines the interface for a vector similarity search backend with persistence.
type VectorStore interface {
	VectorQuerier
	Add(ctx context.Context, ids []string, embeddings [][]float32, metadocs []map[string]string) error
	Delete(ctx context.Context, ids []string) error
	DeleteByFilePath(ctx context.Context, filePath string) error
	Save(path string) error
	Load(path string) error
}

// ChromemStore implements VectorStore using the chromem-go in-memory database.
type ChromemStore struct {
	coll *chromem.Collection
	db   *chromem.DB
}

// CreateChromemStore creates a new ChromemStore backed by an in-memory collection.
func CreateChromemStore() (*ChromemStore, error) {
	db := chromem.NewDB()
	coll, err := db.CreateCollection("teammate", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("create collection: %w", err)
	}
	return &ChromemStore{coll: coll, db: db}, nil
}

// Add inserts embeddings with their metadata into the vector store.
func (s *ChromemStore) Add(ctx context.Context, ids []string, embeddings [][]float32, metadocs []map[string]string) error {
	return s.coll.Add(ctx, ids, embeddings, metadocs, nil)
}

// Delete removes documents by their IDs from the vector store.
func (s *ChromemStore) Delete(ctx context.Context, ids []string) error {
	return s.coll.Delete(ctx, nil, nil, ids...)
}

// DeleteByFilePath removes all documents matching the given file_path metadata.
func (s *ChromemStore) DeleteByFilePath(ctx context.Context, filePath string) error {
	return s.coll.Delete(ctx, map[string]string{KeyFilePath: filePath}, nil)
}

// Query searches the vector store for the topK most similar embeddings.
func (s *ChromemStore) Query(ctx context.Context, embedding []float32, topK int) ([]Result, error) {
	res, err := s.coll.QueryEmbedding(ctx, embedding, topK, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}

	results := make([]Result, len(res))
	for i, r := range res {
		results[i] = Result{
			ID:        r.ID,
			Score:     float64(r.Similarity),
			FilePath:  r.Metadata[KeyFilePath],
			ChunkType: r.Metadata[KeyChunkType],
			ChunkName: r.Metadata[KeyChunkName],
			LineStart: parseInt(r.Metadata[KeyLineStart]),
			LineEnd:   parseInt(r.Metadata[KeyLineEnd]),
			Snippet:   r.Metadata[KeySnippet],
		}
	}
	return results, nil
}

// Count returns the total number of embeddings stored in the collection.
func (s *ChromemStore) Count() int {
	return s.coll.Count()
}

// Save exports the vector store to the given file path.
func (s *ChromemStore) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create dir: %w", err)
	}
	return s.db.ExportToFile(path, false, "")
}

// Load imports the vector store from the given file path if it exists.
func (s *ChromemStore) Load(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	if err := s.db.ImportFromFile(path, ""); err != nil {
		return err
	}
	if coll := s.db.GetCollection("teammate", nil); coll != nil {
		s.coll = coll
	}
	return nil
}

func parseInt(s string) int {
	n := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	return n
}
