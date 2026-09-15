package index

import (
	"context"
	"os"
	"testing"

	"github.com/yozhni/teammate/internal/graph"
	"github.com/yozhni/teammate/internal/parser"
)

// TestProjectIndexer_Index verifies indexing an empty directory produces zero files.
func TestProjectIndexer_Index(t *testing.T) {
	// Create mock dependencies
	mockClient := &mockOllamaClient{}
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
	fileCollector := CreateFileCollector([]string{}, nil)
	docCollector := CreateDocCollector([]string{}, 50*1024*1024)
	chunkEmbedder := CreateChunkEmbedder(mockClient, mockVector, mockBM25, 32)

	// Create ProjectIndexer
	pi := CreateProjectIndexer(
		fileCollector,
		docCollector,
		p,
		graphBuilder,
		graphStore,
		chunkEmbedder,
		mockBackup,
		false, // don't collect docs
		[]string{"vendor"},
		t.TempDir(),
		nil,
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

// TestProjectIndexer_IndexWithDocs verifies indexing with doc collection enabled.
func TestProjectIndexer_IndexWithDocs(t *testing.T) {
	// Create mock dependencies
	mockClient := &mockOllamaClient{}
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
	fileCollector := CreateFileCollector([]string{}, nil)
	docCollector := CreateDocCollector([]string{}, 50*1024*1024)
	chunkEmbedder := CreateChunkEmbedder(mockClient, mockVector, mockBM25, 32)

	// Create ProjectIndexer with doc collection enabled
	pi := CreateProjectIndexer(
		fileCollector,
		docCollector,
		p,
		graphBuilder,
		graphStore,
		chunkEmbedder,
		mockBackup,
		true, // collect docs
		[]string{},
		t.TempDir(),
		nil,
	)

	// Create test directory with files
	writeFile(t, tmpDir, "README.md", "# Test Project")
	writeFile(t, tmpDir, "main.go", "package main\n\nfunc main() {}")

	ctx := context.Background()

	stats, err := pi.Index(ctx, tmpDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if stats.Files != 2 { // main.go and README.md both count as source
		t.Errorf("got %d files, want 2", stats.Files)
	}

	if stats.Chunks < 1 { // at least README.md chunk
		t.Errorf("got %d chunks, want >= 1", stats.Chunks)
	}
}

// TestProjectIndexer_parseAndBuildGraph verifies parsing files and building the call graph.
func TestProjectIndexer_parseAndBuildGraph(t *testing.T) {
	// Create mock dependencies
	mockClient := &mockOllamaClient{}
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
	fileCollector := CreateFileCollector([]string{}, nil)
	docCollector := CreateDocCollector([]string{}, 50*1024*1024)
	chunkEmbedder := CreateChunkEmbedder(mockClient, mockVector, mockBM25, 32)

	// Create ProjectIndexer
	pi := CreateProjectIndexer(
		fileCollector,
		docCollector,
		p,
		graphBuilder,
		graphStore,
		chunkEmbedder,
		mockBackup,
		false,
		[]string{},
		t.TempDir(),
		nil,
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
