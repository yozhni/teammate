package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad_SizeLimit(t *testing.T) {
	tests := []struct {
		name    string
		size    int64
		wantErr bool
	}{
		{"at limit", maxConfigFileSize, false},
		{"over limit", maxConfigFileSize + 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			if err := os.WriteFile(path, []byte("# pad\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, tt.size); err != nil {
				t.Fatal(err)
			}

			_, err := Load(path)
			tooLarge := err != nil && strings.Contains(err.Error(), "too large")
			if tooLarge != tt.wantErr {
				t.Fatalf("Load() err = %v, want too-large = %v", err, tt.wantErr)
			}
			if err != nil && strings.Contains(err.Error(), dir) {
				t.Errorf("error %q leaks full path %q", err, dir)
			}
		})
	}
}
