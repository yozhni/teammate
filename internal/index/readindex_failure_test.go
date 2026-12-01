package index

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareReadIndex_CopyFailureLeavesNoTempCopy(t *testing.T) {
	indexPath := makeIndexDir(t)
	unreadable := filepath.Join(indexPath, "unreadable")
	if err := os.WriteFile(unreadable, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(unreadable, 0o600); err != nil {
			t.Errorf("restore permissions: %v", err)
		}
	})

	l, err := AcquireWriterLock(indexPath)
	if err != nil {
		t.Fatalf("AcquireWriterLock: %v", err)
	}
	defer l.Release() //nolint:errcheck

	if _, _, err := PrepareReadIndex(indexPath); err == nil {
		t.Fatal("PrepareReadIndex() err = nil, want copy failure")
	}

	entries, err := os.ReadDir(filepath.Dir(indexPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), "_read_tmp_") {
			t.Errorf("temporary copy %q left behind after failed copy", e.Name())
		}
	}
}
