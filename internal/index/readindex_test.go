package index

import (
	"os"
	"path/filepath"
	"testing"
)

func makeIndexDir(t *testing.T) string {
	t.Helper()
	indexPath := filepath.Join(t.TempDir(), "index")
	if err := os.MkdirAll(indexPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(indexPath, "vector"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	return indexPath
}

func TestPrepareReadIndex_NotLocked(t *testing.T) {
	indexPath := makeIndexDir(t)

	path, cleanup, err := PrepareReadIndex(indexPath)
	if err != nil {
		t.Fatalf("PrepareReadIndex: %v", err)
	}
	defer cleanup()

	if path != indexPath {
		t.Errorf("path = %q, want live path %q", path, indexPath)
	}
}

func TestPrepareReadIndex_LockedCopies(t *testing.T) {
	indexPath := makeIndexDir(t)

	l, err := AcquireWriterLock(indexPath)
	if err != nil {
		t.Fatalf("AcquireWriterLock: %v", err)
	}
	defer l.Release() //nolint:errcheck

	path, cleanup, err := PrepareReadIndex(indexPath)
	if err != nil {
		t.Fatalf("PrepareReadIndex: %v", err)
	}
	if path == indexPath {
		t.Fatal("expected a temporary copy path when locked")
	}
	if _, err := os.Stat(filepath.Join(path, "vector")); err != nil {
		t.Errorf("copied index is missing the vector file: %v", err)
	}

	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("cleanup did not remove the temp dir: %v", err)
	}
}
