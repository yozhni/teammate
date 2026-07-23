package index

import (
	"context"
	"path/filepath"
	"testing"
)

func TestBleveIndex_AddAndQuery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bm25")
	idx, err := NewBleveIndex(path)
	if err != nil {
		t.Fatalf("NewBleveIndex() error: %v", err)
	}

	docs := []struct {
		id   string
		text string
		meta map[string]string
	}{
		{"doc1", "func Login(user string) error { return nil }", map[string]string{
			"file_path": "auth.go", "chunk_type": "function", "chunk_name": "Login",
		}},
		{"doc2", "func Query(db string) ([]User, error) { return nil, nil }", map[string]string{
			"file_path": "db.go", "chunk_type": "function", "chunk_name": "Query",
		}},
		{"doc3", "type User struct { ID int; Name string }", map[string]string{
			"file_path": "user.go", "chunk_type": "type", "chunk_name": "User",
		}},
	}

	for _, d := range docs {
		err = idx.Add(context.Background(), d.id, d.text, d.meta)
		if err != nil {
			t.Fatalf("Add(%s) error: %v", d.id, err)
		}
	}

	results, err := idx.Query(context.Background(), "Login", 2)
	if err != nil {
		t.Fatalf("Query() error: %v", err)
	}

	if len(results) < 1 {
		t.Fatalf("expected at least 1 result, got %d", len(results))
	}

	if results[0].ChunkName != "Login" {
		t.Errorf("expected Login, got %s", results[0].ChunkName)
	}
}

func TestBleveIndex_EmptyQuery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bm25")
	idx, err := NewBleveIndex(path)
	if err != nil {
		t.Fatalf("NewBleveIndex() error: %v", err)
	}

	results, err := idx.Query(context.Background(), "anything", 5)
	if err != nil {
		t.Fatalf("Query() error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestBleveIndex_PersistAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bm25")

	idx, err := NewBleveIndex(path)
	if err != nil {
		t.Fatalf("NewBleveIndex() error: %v", err)
	}

	err = idx.Add(context.Background(), "doc1", "func Login(user string) error { return nil }", map[string]string{
		"file_path": "auth.go", "chunk_type": "function", "chunk_name": "Login",
	})
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	idx.Close()

	idx2, err := NewBleveIndex(path)
	if err != nil {
		t.Fatalf("NewBleveIndex() reload error: %v", err)
	}
	defer idx2.Close()

	results, err := idx2.Query(context.Background(), "Login", 2)
	if err != nil {
		t.Fatalf("Query() error: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result after reload, got %d", len(results))
	}

	if results[0].ChunkName != "Login" {
		t.Errorf("expected Login, got %s", results[0].ChunkName)
	}
}

func TestBleveIndex_LoadNonExistent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent", "bm25")
	idx, err := NewBleveIndex(path)
	if err != nil {
		t.Fatalf("NewBleveIndex() error: %v", err)
	}
	defer idx.Close()

	results, err := idx.Query(context.Background(), "anything", 5)
	if err != nil {
		t.Fatalf("Query() error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results from fresh index, got %d", len(results))
	}
}
