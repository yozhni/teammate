package index

import (
	"context"
	"testing"
)

func TestChromemStore_AddAndQuery(t *testing.T) {
	store, err := CreateChromemStore()
	if err != nil {
		t.Fatalf("CreateChromemStore() error: %v", err)
	}

	ids := []string{"doc1", "doc2", "doc3"}
	embeddings := [][]float32{
		{0.1, 0.2, 0.3},
		{0.4, 0.5, 0.6},
		{0.7, 0.8, 0.9},
	}
	metadocs := []map[string]string{
		{"file_path": "auth.go", "chunk_type": "function", "chunk_name": "Login"},
		{"file_path": "db.go", "chunk_type": "function", "chunk_name": "Query"},
		{"file_path": "user.go", "chunk_type": "type", "chunk_name": "User"},
	}

	err = store.Add(context.Background(), ids, embeddings, metadocs)
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	results, err := store.Query(context.Background(), []float32{0.1, 0.2, 0.3}, 2)
	if err != nil {
		t.Fatalf("Query() error: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	if results[0].ID != "doc1" {
		t.Errorf("expected closest match doc1, got %s", results[0].ID)
	}
}

func TestChromemStore_EmptyQuery(t *testing.T) {
	store, err := CreateChromemStore()
	if err != nil {
		t.Fatalf("CreateChromemStore() error: %v", err)
	}

	if store.coll.Count() > 0 {
		t.Skip("collection not empty")
	}

	results, err := store.Query(context.Background(), []float32{0.1, 0.2, 0.3}, 1)
	if err != nil {
		if len(results) == 0 {
			return
		}
		t.Fatalf("Query() error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}
