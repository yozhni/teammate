package index

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yozhni/teammate/internal/config"
	"github.com/yozhni/teammate/tests/testhelper"
)

func TestIndexer_IndexFile(t *testing.T) {
	testhelper.StartOllama(t)

	dir := t.TempDir()
	src := []byte(`package main

func Hello() string {
	return "hello"
}

type User struct {
	ID   int
	Name string
}
`)
	path := filepath.Join(dir, "test.go")
	if err := os.WriteFile(path, src, 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	cfg.Indexing.IndexPath = filepath.Join(t.TempDir(), "index")
	cfg.Indexing.BackupPath = filepath.Join(t.TempDir(), "backups")

	indexer, err := CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer() error: %v", err)
	}

	stats, err := indexer.IndexProject(context.Background(), dir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}

	if stats.Files != 1 {
		t.Errorf("expected 1 file, got %d", stats.Files)
	}

	if stats.Chunks < 2 {
		t.Errorf("expected at least 2 chunks, got %d", stats.Chunks)
	}
}

func TestIndexer_Search(t *testing.T) {
	testhelper.StartOllama(t)

	dir := t.TempDir()
	src := []byte(`package main

func Login(user string) error {
	return nil
}

func Query(db string) ([]User, error) {
	return nil, nil
}
`)
	path := filepath.Join(dir, "test.go")
	if err := os.WriteFile(path, src, 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	cfg.Indexing.IndexPath = filepath.Join(t.TempDir(), "index")
	cfg.Indexing.BackupPath = filepath.Join(t.TempDir(), "backups")

	indexer, err := CreateIndexer(cfg)
	if err != nil {
		t.Fatalf("CreateIndexer() error: %v", err)
	}

	_, err = indexer.IndexProject(context.Background(), dir)
	if err != nil {
		t.Fatalf("IndexProject() error: %v", err)
	}

	results, err := indexer.Search(context.Background(), "login", 2)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}

	if len(results) == 0 {
		t.Error("expected some results")
	}
}
