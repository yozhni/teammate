package index

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/parser"
)

func TestContentHashCache_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	c := loadContentHashCache(dir)

	if c.unchanged("a.go", []byte("x")) {
		t.Error("fresh cache should not report unchanged")
	}
	c.set("a.go", []byte("x"))
	if !c.unchanged("a.go", []byte("x")) {
		t.Error("same content should report unchanged")
	}
	if c.unchanged("a.go", []byte("y")) {
		t.Error("different content should not report unchanged")
	}
	if err := c.save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	reloaded := loadContentHashCache(dir)
	if !reloaded.unchanged("a.go", []byte("x")) {
		t.Error("persisted hash was not loaded")
	}
}

func TestContentHashCache_CorruptFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, hashCacheFileName), []byte("{not valid json"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := loadContentHashCache(dir)
	if len(c.hashes) != 0 {
		t.Errorf("corrupt cache should be empty, got %d entries", len(c.hashes))
	}
}

func TestProjectIndexer_IndexFileSkipsUnchanged(t *testing.T) {
	mockClient := &mockOllamaClient{}
	mockVector := &mockVectorStore{}
	mockBM25 := &mockBM25Store{}
	mockBackup := &mockBackupService{}
	p := parser.CreateParser()

	tmpDir := t.TempDir()
	graphStore, err := graph.CreateStore(tmpDir + "/graph.db")
	if err != nil {
		t.Fatalf("create graph store: %v", err)
	}
	defer func() {
		if err := graphStore.Close(); err != nil {
			t.Errorf("close graph store: %v", err)
		}
	}()

	pi := CreateProjectIndexer(
		CreateFileCollector([]string{}, nil),
		CreateDocCollector([]string{}, 50*1024*1024),
		p,
		graph.CreateBuilder(graphStore),
		graphStore,
		CreateChunkEmbedder(mockClient, mockVector, mockBM25, 32),
		mockBackup,
		false,
		[]string{},
		t.TempDir(),
		nil,
	)

	writeFile(t, tmpDir, "main.go", "package main\n\nfunc main() {}")
	path := tmpDir + "/main.go"
	ctx := context.Background()

	if err := pi.IndexFile(ctx, path); err != nil {
		t.Fatalf("first IndexFile: %v", err)
	}
	first := mockBM25.addCalls
	if first == 0 {
		t.Fatal("first IndexFile did not index the file")
	}

	// Unchanged content must be skipped.
	if err := pi.IndexFile(ctx, path); err != nil {
		t.Fatalf("second IndexFile: %v", err)
	}
	if mockBM25.addCalls != first {
		t.Errorf("unchanged file was re-indexed: addCalls %d -> %d", first, mockBM25.addCalls)
	}

	// Changed content must be re-indexed.
	writeFile(t, tmpDir, "main.go", "package main\n\nfunc main() { println(1) }")
	if err := pi.IndexFile(ctx, path); err != nil {
		t.Fatalf("third IndexFile: %v", err)
	}
	if mockBM25.addCalls == first {
		t.Error("changed file was not re-indexed")
	}
}
