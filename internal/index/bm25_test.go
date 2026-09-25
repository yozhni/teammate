package index

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBleveIndex_AddAndQuery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bm25")
	idx, err := CreateBleveIndex(path)
	if err != nil {
		t.Fatalf("CreateBleveIndex() error: %v", err)
	}
	defer idx.Close() //nolint:errcheck // must close before TempDir cleanup

	docs := []struct {
		id   string
		text string
		meta map[string]string
	}{
		{"doc1", "func Login(user string) error { return nil }", map[string]string{
			KeyFilePath: "auth.go", KeyChunkType: "function", KeyChunkName: "Login",
		}},
		{"doc2", "func Query(db string) ([]User, error) { return nil, nil }", map[string]string{
			KeyFilePath: "db.go", KeyChunkType: "function", KeyChunkName: "Query",
		}},
		{"doc3", "type User struct { ID int; Name string }", map[string]string{
			KeyFilePath: "user.go", KeyChunkType: "type", KeyChunkName: "User",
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
	idx, err := CreateBleveIndex(path)
	if err != nil {
		t.Fatalf("CreateBleveIndex() error: %v", err)
	}
	defer idx.Close() //nolint:errcheck // must close before TempDir cleanup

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

	idx, err := CreateBleveIndex(path)
	if err != nil {
		t.Fatalf("CreateBleveIndex() error: %v", err)
	}

	err = idx.Add(context.Background(), "doc1", "func Login(user string) error { return nil }", map[string]string{
		KeyFilePath: "auth.go", KeyChunkType: "function", KeyChunkName: "Login",
	})
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	if err := idx.Close(); err != nil {
		t.Logf("cleanup: close idx: %v", err)
	}

	idx2, err := CreateBleveIndex(path)
	if err != nil {
		t.Fatalf("CreateBleveIndex() reload error: %v", err)
	}
	defer idx2.Close() //nolint:errcheck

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
	idx, err := CreateBleveIndex(path)
	if err != nil {
		t.Fatalf("CreateBleveIndex() error: %v", err)
	}
	defer idx.Close() //nolint:errcheck

	results, err := idx.Query(context.Background(), "anything", 5)
	if err != nil {
		t.Fatalf("Query() error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results from fresh index, got %d", len(results))
	}
}

func TestBleveIndex_CorruptIndexRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bm25")

	// Create a valid index, then corrupt it by removing metadata
	idx, err := CreateBleveIndex(path)
	if err != nil {
		t.Fatalf("CreateBleveIndex() error: %v", err)
	}

	err = idx.Add(context.Background(), "doc1", "func Login() {}", map[string]string{
		KeyFilePath: "auth.go", KeyChunkType: "function", KeyChunkName: "Login",
	})
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}
	if err := idx.Close(); err != nil {
		t.Logf("cleanup: close idx: %v", err)
	}

	// Corrupt the index: remove the metadata file
	metadataPath := filepath.Join(path, "index_meta.json")
	if err := os.Remove(metadataPath); err != nil {
		t.Fatalf("Remove index_meta.json: %v", err)
	}

	// Now try to open the corrupt index — this currently fails
	idx2, err := CreateBleveIndex(path)
	if err != nil {
		t.Fatalf("CreateBleveIndex() should recover from corrupt index, got error: %v", err)
	}
	defer idx2.Close() //nolint:errcheck

	// Should be able to add and query after recovery
	err = idx2.Add(context.Background(), "doc2", "func Query() {}", map[string]string{
		KeyFilePath: "db.go", KeyChunkType: "function", KeyChunkName: "Query",
	})
	if err != nil {
		t.Fatalf("Add() after recovery error: %v", err)
	}

	results, err := idx2.Query(context.Background(), "Query", 5)
	if err != nil {
		t.Fatalf("Query() after recovery error: %v", err)
	}

	if len(results) < 1 {
		t.Errorf("expected at least 1 result after recovery, got %d", len(results))
	}
}

func TestBleveIndex_Recover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bm25")

	idx, err := CreateBleveIndex(path)
	if err != nil {
		t.Fatalf("CreateBleveIndex: %v", err)
	}
	defer idx.Close() //nolint:errcheck

	ctx := context.Background()
	if err := idx.Add(ctx, "1", "hello world", map[string]string{KeyFilePath: "a.go"}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if err := idx.Recover(); err != nil {
		t.Fatalf("Recover: %v", err)
	}

	res, err := idx.Query(ctx, "hello", 5)
	if err != nil {
		t.Fatalf("Query after Recover: %v", err)
	}
	if len(res) != 1 {
		t.Errorf("got %d results after Recover, want 1", len(res))
	}
}
