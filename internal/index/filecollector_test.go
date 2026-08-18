package index

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yozhni/teammate/internal/config"
)

func TestFileCollector_CollectFiles(t *testing.T) {
	tmpDir := t.TempDir()

	// Create test files
	files := map[string]string{
		"main.go":           "package main",
		"lib.py":            "def foo(): pass",
		"app.js":            "function bar() {}",
		"component.ts":      "export const x = 1",
		"lib.rs":            "fn baz() {}",
		"Main.java":         "class Main {}",
		"main_test.go":      "package main_test",
		"lib_test.py":       "def test_foo(): pass",
		"app.test.js":       "describe('test', () => {})",
		"component.test.ts": "describe('test', () => {})",
		"README.md":         "# README",
		"config.yaml":       "key: value",
	}

	for name, content := range files {
		path := filepath.Join(tmpDir, name)
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Create subdirectory
	subDir := filepath.Join(tmpDir, "pkg")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "helper.go"), []byte("package pkg"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create excluded directory
	excludeDir := filepath.Join(tmpDir, "vendor")
	if err := os.MkdirAll(excludeDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(excludeDir, "dep.go"), []byte("package vendor"), 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		excludeDirs []string
		expected    int
	}{
		{
			name:        "collect all source files",
			excludeDirs: []string{"vendor"},
			expected:    13, // all except vendor/dep.go
		},
		{
			name:        "no exclusions",
			excludeDirs: []string{},
			expected:    14, // all files
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := CreateFileCollector(tt.excludeDirs, nil)
			files, err := collector.CollectFiles(tmpDir)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(files) != tt.expected {
				t.Errorf("got %d files, want %d", len(files), tt.expected)
				for _, f := range files {
					t.Logf("  %s", f)
				}
			}
		})
	}
}

func TestFileCollector_IsSourceFile(t *testing.T) {
	collector := CreateFileCollector([]string{}, nil)

	tests := []struct {
		path     string
		expected bool
	}{
		{"/project/main.go", true},
		{"/project/lib.py", true},
		{"/project/app.js", true},
		{"/project/component.ts", true},
		{"/project/README.md", true},
		{"/project/config.yaml", true},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := collector.IsSourceFile(tt.path); got != tt.expected {
				t.Errorf("IsSourceFile(%q) = %v, want %v", tt.path, got, tt.expected)
			}
		})
	}
}

func TestFileCollector_ExcludeExtensions(t *testing.T) {
	tmpDir := t.TempDir()

	files := map[string]string{
		"main.go":     "package main",
		"lib.py":      "def foo(): pass",
		"app.js":      "function bar() {}",
		"README.md":   "# README",
		"config.yaml": "key: value",
		"data.json":   `{"key":"value"}`,
		"style.css":   "body {}",
		"query.sql":   "SELECT 1",
	}

	for name, content := range files {
		path := filepath.Join(tmpDir, name)
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name        string
		excludeExts []string
		expected    int
	}{
		{
			name:        "no exclusions",
			excludeExts: nil,
			expected:    8,
		},
		{
			name:        "exclude markdown and yaml",
			excludeExts: []string{".md", ".yaml"},
			expected:    6,
		},
		{
			name:        "exclude all non-code",
			excludeExts: []string{".md", ".yaml", ".json", ".css", ".sql"},
			expected:    3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := CreateFileCollector([]string{}, tt.excludeExts)
			collected, err := collector.CollectFiles(tmpDir)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(collected) != tt.expected {
				t.Errorf("got %d files, want %d", len(collected), tt.expected)
				for _, f := range collected {
					t.Logf("  %s", f)
				}
			}
		})
	}
}

func TestFileCollector_ExcludeExtensions_IsSourceFile(t *testing.T) {
	collector := CreateFileCollector([]string{}, []string{".md", ".yaml"})

	tests := []struct {
		path     string
		expected bool
	}{
		{"/project/main.go", true},
		{"/project/README.md", false},
		{"/project/config.yaml", false},
		{"/project/data.json", true},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := collector.IsSourceFile(tt.path); got != tt.expected {
				t.Errorf("IsSourceFile(%q) = %v, want %v", tt.path, got, tt.expected)
			}
		})
	}
}

func TestIsTestFile(t *testing.T) {
	cfg := config.DefaultConfig()
	tests := []struct {
		path     string
		expected bool
	}{
		{"/project/main_test.go", true},
		{"/project/lib_test.py", true},
		{"/project/app.test.js", true},
		{"/project/component.test.ts", true},
		{"/project/lib_test.rs", true},
		{"/project/MainTest.java", true},
		{"/project/main.go", false},
		{"/project/lib.py", false},
		{"/project/test_config.yaml", false},
		{"/project/test_schema.json", false},
		{"/project/test_helper.py", true},
		{"/project/test_main.js", true},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := config.IsTestFile(tt.path, cfg); got != tt.expected {
				t.Errorf("IsTestFile(%q) = %v, want %v", tt.path, got, tt.expected)
			}
		})
	}
}
