package index

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadManifest_SizeLimit(t *testing.T) {
	tests := []struct {
		name    string
		size    int64
		wantErr bool
	}{
		{"at limit", maxManifestFileSize, false},
		{"over limit", maxManifestFileSize + 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "manifest.json")
			if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, tt.size); err != nil {
				t.Fatal(err)
			}

			_, err := ReadManifest(dir)
			tooLarge := err != nil && strings.Contains(err.Error(), "too large")
			if tooLarge != tt.wantErr {
				t.Fatalf("ReadManifest() err = %v, want too-large = %v", err, tt.wantErr)
			}
			if err != nil && strings.Contains(err.Error(), dir) {
				t.Errorf("error %q leaks full path %q", err, dir)
			}
		})
	}
}

func TestCopyFile_TooLargeErrorHasNoFullPath(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(src, make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}

	err := CreateFileCopier(10).CopyFile(src, filepath.Join(dir, "out.bin"))
	if err == nil {
		t.Fatal("CopyFile() err = nil, want too-large error")
	}
	if !strings.Contains(err.Error(), "big.bin") {
		t.Errorf("error %q, want base name big.bin", err)
	}
	if strings.Contains(err.Error(), dir) {
		t.Errorf("error %q leaks full path %q", err, dir)
	}
}
