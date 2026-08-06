package index

import (
	"context"
	"os"
	"testing"

	"github.com/yozhni/teammate/internal/docs"
	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/parser"
)

func TestProjectIndexer_Index(t *testing.T) {
	// Create mock dependencies
	mockEmbedder := &mockEmbedder{}
	mockVector := &mockVectorStore{}
	mockBM25 := &mockBM25Store{}
	mockBackup := &mockBackupService{}

	// Create a real parser
	p := parser.CreateParser()

	// Create a real graph store
	tmpDir := t.TempDir()
	graphStore, err := graph.CreateStore(tmpDir + "/graph.db")
	if err != nil {
		t.Fatalf("failed to create graph store: %v", err)
	}
	defer func() {
		if err := graphStore.Close(); err != nil {
			t.Errorf("failed to close graph store: %v", err)
		}
	}()

	graphBuilder := graph.CreateBuilder(graphStore)

	// Create collectors
	fileCollector := NewFileCollector(FileFilter{
		ExcludeDirs:  []string{"vendor"},
		IncludeTests: false,
		Extensions:   []string{".go"},
	})
	docCollector := NewDocCollector()
	chunkEmbedder := NewChunkEmbedder(mockEmbedder, mockVector, mockBM25, 32)

	// Create ProjectIndexer
	pi := NewProjectIndexer(
		fileCollector,
		docCollector,
		p,
		graphBuilder,
		chunkEmbedder,
		mockBackup,
		false, // don't collect docs
		[]string{"vendor"},
	)

	// Test with empty root (no files)
	ctx := context.Background()

	stats, err := pi.Index(ctx, tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if stats.Files != 0 {
		t.Errorf("got %d files, want 0", stats.Files)
	}

	if stats.Duration <= 0 {
		t.Error("expected positive duration")
	}
}

func TestProjectIndexer_IndexWithDocs(t *testing.T) {
	// Create mock dependencies
	mockEmbedder := &mockEmbedder{}
	mockVector := &mockVectorStore{}
	mockBM25 := &mockBM25Store{}
	mockBackup := &mockBackupService{}

	// Create a real parser
	p := parser.CreateParser()

	// Create a real graph store
	tmpDir := t.TempDir()
	graphStore, err := graph.CreateStore(tmpDir + "/graph.db")
	if err != nil {
		t.Fatalf("failed to create graph store: %v", err)
	}
	defer func() {
		if err := graphStore.Close(); err != nil {
			t.Errorf("failed to close graph store: %v", err)
		}
	}()

	graphBuilder := graph.CreateBuilder(graphStore)

	// Create collectors
	fileCollector := NewFileCollector(FileFilter{
		ExcludeDirs:  []string{},
		IncludeTests: false,
		Extensions:   []string{".go"},
	})
	docCollector := NewDocCollector()
	chunkEmbedder := NewChunkEmbedder(mockEmbedder, mockVector, mockBM25, 32)

	// Create ProjectIndexer with doc collection enabled
	pi := NewProjectIndexer(
		fileCollector,
		docCollector,
		p,
		graphBuilder,
		chunkEmbedder,
		mockBackup,
		true, // collect docs
		[]string{},
	)

	// Create test directory with files
	writeFile(t, tmpDir, "README.md", "# Test Project")
	writeFile(t, tmpDir, "main.go", "package main\n\nfunc main() {}")

	ctx := context.Background()

	stats, err := pi.Index(ctx, tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if stats.Files != 1 { // only main.go counts as source
		t.Errorf("got %d files, want 1", stats.Files)
	}

	if stats.Chunks < 1 { // at least README.md chunk
		t.Errorf("got %d chunks, want >= 1", stats.Chunks)
	}
}

func TestProjectIndexer_parseAndBuildGraph(t *testing.T) {
	// Create mock dependencies
	mockEmbedder := &mockEmbedder{}
	mockVector := &mockVectorStore{}
	mockBM25 := &mockBM25Store{}
	mockBackup := &mockBackupService{}

	// Create a real parser
	p := parser.CreateParser()

	// Create a real graph store
	tmpDir := t.TempDir()
	graphStore, err := graph.CreateStore(tmpDir + "/graph.db")
	if err != nil {
		t.Fatalf("failed to create graph store: %v", err)
	}
	defer func() {
		if err := graphStore.Close(); err != nil {
			t.Errorf("failed to close graph store: %v", err)
		}
	}()

	graphBuilder := graph.CreateBuilder(graphStore)

	// Create collectors
	fileCollector := NewFileCollector(FileFilter{
		ExcludeDirs:  []string{},
		IncludeTests: false,
		Extensions:   []string{".go"},
	})
	docCollector := NewDocCollector()
	chunkEmbedder := NewChunkEmbedder(mockEmbedder, mockVector, mockBM25, 32)

	// Create ProjectIndexer
	pi := NewProjectIndexer(
		fileCollector,
		docCollector,
		p,
		graphBuilder,
		chunkEmbedder,
		mockBackup,
		false,
		[]string{},
	)

	// Create test file
	writeFile(t, tmpDir, "main.go", "package main\n\nfunc main() {}")

	files := []string{tmpDir + "/main.go"}
	ctx := context.Background()

	texts, ids, meta, errors := pi.parseAndBuildGraph(ctx, files)

	if len(errors) > 0 {
		t.Errorf("unexpected errors: %v", errors)
	}

	if len(texts) != 1 {
		t.Errorf("got %d texts, want 1", len(texts))
	}

	if len(ids) != 1 {
		t.Errorf("got %d ids, want 1", len(ids))
	}

	if len(meta) != 1 {
		t.Errorf("got %d meta, want 1", len(meta))
	}
}

// mockBackupService implements BackupService for testing.
type mockBackupService struct{}

func (m *mockBackupService) Backup() (string, error) {
	return "", nil
}

func (m *mockBackupService) Restore(dir string) error {
	return nil
}

func (m *mockBackupService) LatestBackup() (string, error) {
	return "", nil
}

func (m *mockBackupService) ListBackups() ([]string, error) {
	return nil, nil
}

func (m *mockBackupService) BackupSize(dir string) (int64, error) {
	return 0, nil
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(dir+"/"+name, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// Ensure docs import is used
var _ = docs.All
