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

// newRestartIndexer builds a ProjectIndexer over an existing index directory,
// which is what a new process sees when it opens a persisted cache.
func newRestartIndexer(t *testing.T, indexDir string, bm25 BM25Store) (*ProjectIndexer, func()) {
	t.Helper()

	graphStore, err := graph.CreateStore(filepath.Join(indexDir, "graph.db"))
	if err != nil {
		t.Fatalf("create graph store: %v", err)
	}

	pi := CreateProjectIndexer(
		CreateFileCollector([]string{}, nil),
		CreateDocCollector([]string{}, 50*1024*1024),
		parser.CreateParser(),
		graph.CreateBuilder(graphStore),
		graphStore,
		CreateChunkEmbedder(&mockOllamaClient{}, &mockVectorStore{}, bm25, 32),
		&mockBackupService{},
		false,
		[]string{},
		indexDir,
		nil,
	)

	return pi, func() {
		if err := graphStore.Close(); err != nil {
			t.Errorf("close graph store: %v", err)
		}
	}
}

// TestProjectIndexer_ReusesCacheAcrossRestart proves the on-disk hash cache is
// real state, not an in-memory shortcut: a second process must skip unchanged
// files, re-index changed ones, index new ones, and persist the new hashes so a
// third process sees them as unchanged.
func TestProjectIndexer_ReusesCacheAcrossRestart(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	indexDir := t.TempDir()
	mainPath := filepath.Join(root, "main.go")
	utilPath := filepath.Join(root, "util.go")

	writeFile(t, root, "main.go", "package main\n\nfunc main() {}\n")
	writeFile(t, root, "util.go", "package main\n\nfunc util() {}\n")

	// First process: build the index and persist the cache.
	firstBM25 := &mockBM25Store{}
	first, closeFirst := newRestartIndexer(t, indexDir, firstBM25)
	if err := first.IndexFile(ctx, mainPath); err != nil {
		t.Fatalf("first IndexFile main.go: %v", err)
	}
	if err := first.IndexFile(ctx, utilPath); err != nil {
		t.Fatalf("first IndexFile util.go: %v", err)
	}
	closeFirst()

	if _, err := os.Stat(filepath.Join(indexDir, hashCacheFileName)); err != nil {
		t.Fatalf("hash cache was not persisted: %v", err)
	}

	// Second process: unchanged file skipped, changed file re-indexed.
	secondBM25 := &mockBM25Store{}
	second, closeSecond := newRestartIndexer(t, indexDir, secondBM25)
	if err := second.IndexFile(ctx, mainPath); err != nil {
		t.Fatalf("second IndexFile unchanged main.go: %v", err)
	}
	if secondBM25.addCalls != 0 {
		t.Errorf("unchanged file re-indexed after restart: addCalls = %d, want 0", secondBM25.addCalls)
	}

	writeFile(t, root, "util.go", "package main\n\nfunc util() { println(1) }\n")
	if err := second.IndexFile(ctx, utilPath); err != nil {
		t.Fatalf("second IndexFile changed util.go: %v", err)
	}
	if secondBM25.addCalls == 0 {
		t.Error("changed file was not re-indexed after restart")
	}
	closeSecond()

	// Third process: the updated hash is on disk, and a new file is indexed.
	thirdBM25 := &mockBM25Store{}
	third, closeThird := newRestartIndexer(t, indexDir, thirdBM25)
	defer closeThird()

	if err := third.IndexFile(ctx, utilPath); err != nil {
		t.Fatalf("third IndexFile updated util.go: %v", err)
	}
	if thirdBM25.addCalls != 0 {
		t.Errorf("updated file re-indexed: addCalls = %d, want 0", thirdBM25.addCalls)
	}

	extraPath := filepath.Join(root, "extra.go")
	writeFile(t, root, "extra.go", "package main\n\nfunc extra() {}\n")
	if err := third.IndexFile(ctx, extraPath); err != nil {
		t.Fatalf("third IndexFile new extra.go: %v", err)
	}
	if thirdBM25.addCalls == 0 {
		t.Error("new file was not indexed after restart")
	}
}
