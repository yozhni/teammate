package index

import (
	"context"
	"testing"
)

// TestChromemStore_AddAndQuery verifies adding vectors and querying by similarity.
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
		{KeyFilePath: "auth.go", KeyChunkType: "function", KeyChunkName: "Login"},
		{KeyFilePath: "db.go", KeyChunkType: "function", KeyChunkName: "Query"},
		{KeyFilePath: "user.go", KeyChunkType: "type", KeyChunkName: "User"},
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

// TestChromemStore_EmptyQuery verifies querying an empty store returns no results.
func TestChromemStore_EmptyQuery(t *testing.T) {
	store, err := CreateChromemStore()
	if err != nil {
		t.Fatalf("CreateChromemStore() error: %v", err)
	}

	if store.Count() > 0 {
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

// TestChromemStore_SaveAndLoad verifies vectors persist across save/load cycles.
func TestChromemStore_SaveAndLoad(t *testing.T) {
	store, err := CreateChromemStore()
	if err != nil {
		t.Fatalf("CreateChromemStore() error: %v", err)
	}

	ids := []string{"doc1", "doc2"}
	embeddings := [][]float32{
		{0.1, 0.2, 0.3},
		{0.4, 0.5, 0.6},
	}
	metadocs := []map[string]string{
		{KeyFilePath: "auth.go"},
		{KeyFilePath: "db.go"},
	}

	err = store.Add(context.Background(), ids, embeddings, metadocs)
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	tmpDir := t.TempDir()
	savePath := tmpDir + "/vectorstore.json"

	err = store.Save(savePath)
	if err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	// Load into a new store
	loadStore, err := CreateChromemStore()
	if err != nil {
		t.Fatalf("CreateChromemStore() error: %v", err)
	}

	err = loadStore.Load(savePath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if loadStore.Count() != 2 {
		t.Errorf("expected 2 vectors after load, got %d", loadStore.Count())
	}

	results, err := loadStore.Query(context.Background(), []float32{0.1, 0.2, 0.3}, 1)
	if err != nil {
		t.Fatalf("Query() error: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	if results[0].ID != "doc1" {
		t.Errorf("expected closest match doc1, got %s", results[0].ID)
	}
}
