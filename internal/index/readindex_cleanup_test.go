package index

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveTempIndex_WarnsWithoutFullPath(t *testing.T) {
	parent := t.TempDir()
	tmpDir := filepath.Join(parent, "copy")
	if err := os.Mkdir(tmpDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(tmpDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(tmpDir, 0o700); err != nil {
			t.Errorf("restore permissions: %v", err)
		}
	})

	out := captureStderr(t, func() { removeTempIndex(tmpDir) })

	if !strings.Contains(out, "Warning: remove temporary index copy copy:") {
		t.Errorf("stderr = %q, want removal warning for base name", out)
	}
	if strings.Contains(out, parent) {
		t.Errorf("stderr = %q, must not contain full path %q", out, parent)
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = orig }()

	fn()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
