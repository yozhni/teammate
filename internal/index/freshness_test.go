package index

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// writeFileAt writes content to path and sets its modification time.
func writeFileAt(t *testing.T, path, content string, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func TestCheckFreshness(t *testing.T) {
	base := time.Now().Add(-3 * time.Hour).Truncate(time.Second)

	cases := []struct {
		name       string
		setup      func(t *testing.T, root string, cfg *config.Config)
		indexPath  string
		wantExists bool
		wantStale  bool
		wantFiles  int
	}{
		{
			name: "missing index is not stale",
			setup: func(t *testing.T, root string, _ *config.Config) {
				writeFileAt(t, filepath.Join(root, "main.go"), "package main\n", base)
			},
			wantExists: false,
			wantStale:  false,
			wantFiles:  1,
		},
		{
			name: "index newer than sources is fresh",
			setup: func(t *testing.T, root string, _ *config.Config) {
				writeFileAt(t, filepath.Join(root, "main.go"), "package main\n", base)
				writeFileAt(t, indexVector(root), "", base.Add(time.Hour))
			},
			wantExists: true,
			wantStale:  false,
			wantFiles:  1,
		},
		{
			name: "source newer than the index is stale",
			setup: func(t *testing.T, root string, _ *config.Config) {
				writeFileAt(t, indexVector(root), "", base)
				writeFileAt(t, filepath.Join(root, "main.go"), "package main\n", base.Add(time.Hour))
			},
			wantExists: true,
			wantStale:  true,
			wantFiles:  1,
		},
		{
			name: "a changed test file does not make the index stale",
			setup: func(t *testing.T, root string, _ *config.Config) {
				writeFileAt(t, filepath.Join(root, "main.go"), "package main\n", base)
				writeFileAt(t, indexVector(root), "", base.Add(30*time.Minute))
				writeFileAt(t, filepath.Join(root, "main_test.go"), "package main\n", base.Add(time.Hour))
			},
			wantExists: true,
			wantStale:  false,
			wantFiles:  1,
		},
		{
			name: "a changed file in an excluded directory does not count",
			setup: func(t *testing.T, root string, _ *config.Config) {
				writeFileAt(t, filepath.Join(root, "main.go"), "package main\n", base)
				writeFileAt(t, indexVector(root), "", base.Add(30*time.Minute))
				writeFileAt(t, filepath.Join(root, "vendor", "dep.go"), "package dep\n", base.Add(time.Hour))
			},
			wantExists: true,
			wantStale:  false,
			wantFiles:  1,
		},
		{
			name: "a custom index path is resolved from the root",
			setup: func(t *testing.T, root string, cfg *config.Config) {
				cfg.Indexing.IndexPath = filepath.Join("build", "idx")
				writeFileAt(t, filepath.Join(root, "main.go"), "package main\n", base)
				writeFileAt(t, filepath.Join(root, "build", "idx", "vector"), "", base.Add(time.Hour))
			},
			indexPath:  filepath.Join("build", "idx"),
			wantExists: true,
			wantStale:  false,
			wantFiles:  1,
		},
		{
			name: "an empty tree is never stale",
			setup: func(t *testing.T, root string, _ *config.Config) {
				writeFileAt(t, indexVector(root), "", base)
			},
			wantExists: true,
			wantStale:  false,
			wantFiles:  0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			cfg := config.DefaultConfig()
			tc.setup(t, root, cfg)

			got, err := CheckFreshness(cfg, root)
			if err != nil {
				t.Fatalf("CheckFreshness: %v", err)
			}

			if got.Exists != tc.wantExists {
				t.Errorf("Exists = %v, want %v", got.Exists, tc.wantExists)
			}
			if got.Stale != tc.wantStale {
				t.Errorf("Stale = %v, want %v", got.Stale, tc.wantStale)
			}
			if got.SourceFiles != tc.wantFiles {
				t.Errorf("SourceFiles = %d, want %d", got.SourceFiles, tc.wantFiles)
			}

			wantIndexPath := filepath.Join(root, cfg.Indexing.IndexPath)
			if tc.indexPath != "" {
				wantIndexPath = filepath.Join(root, tc.indexPath)
			}
			if got.IndexPath != wantIndexPath {
				t.Errorf("IndexPath = %q, want %q", got.IndexPath, wantIndexPath)
			}
		})
	}
}

func TestIndexExists(t *testing.T) {
	root := t.TempDir()

	if IndexExists(filepath.Join(root, "missing")) {
		t.Fatal("IndexExists reported an index for a missing directory")
	}

	writeFileAt(t, indexVector(root), "", time.Now())
	if !IndexExists(filepath.Join(root, ".teammate", "index")) {
		t.Fatal("IndexExists missed a vector artifact")
	}
}

// indexVector returns the default vector artifact path under root.
func indexVector(root string) string {
	return filepath.Join(root, ".teammate", "index", "vector")
}
