package llm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPromptLoad_SizeLimit(t *testing.T) {
	tests := []struct {
		name    string
		size    int64
		wantErr bool
	}{
		{"at limit", maxPromptFileSize, false},
		{"over limit", maxPromptFileSize + 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "p.md")
			if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, tt.size); err != nil {
				t.Fatal(err)
			}

			_, err := CreatePromptLoader(dir).Load("p")
			tooLarge := err != nil && strings.Contains(err.Error(), "too large")
			if tooLarge != tt.wantErr {
				t.Fatalf("Load() err = %v, want too-large = %v", err, tt.wantErr)
			}
		})
	}
}
