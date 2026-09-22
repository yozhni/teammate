package index

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestWriterLock_Exclusive(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index")

	if IsIndexLocked(indexPath) {
		t.Fatal("fresh index should not be locked")
	}

	l1, err := AcquireWriterLock(indexPath)
	if err != nil {
		t.Fatalf("AcquireWriterLock: %v", err)
	}
	if !IsIndexLocked(indexPath) {
		t.Error("index should be locked while held")
	}

	// A second acquisition must fail.
	if _, err := AcquireWriterLock(indexPath); !errors.Is(err, ErrIndexLocked) {
		t.Errorf("second acquire error = %v, want ErrIndexLocked", err)
	}

	if err := l1.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if IsIndexLocked(indexPath) {
		t.Error("index should not be locked after release")
	}

	// Re-acquisition must succeed and the PID must be recorded.
	l2, err := AcquireWriterLock(indexPath)
	if err != nil {
		t.Fatalf("re-acquire: %v", err)
	}
	defer l2.Release() //nolint:errcheck
	if LockHolderPID(indexPath) == "" {
		t.Error("lock holder PID was not recorded")
	}
}

func TestLockPath_SiblingOfIndex(t *testing.T) {
	indexPath := "/tmp/proj/.teammate/index"
	want := filepath.Join("/tmp/proj/.teammate", lockFileName)
	if got := LockPath(indexPath); got != want {
		t.Errorf("LockPath = %q, want %q", got, want)
	}
}
