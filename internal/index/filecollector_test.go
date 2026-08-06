package index

import (
	"os"
	"path/filepath"
	"testing"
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
		extensions  []string
		expected    int
	}{
		{
			name:        "collect all source files",
			excludeDirs: []string{"vendor"},
			extensions:  []string{".go", ".py", ".js", ".ts", ".rs", ".java"},
			expected:    11, // all except README.md, config.yaml, vendor/dep.go
		},
		{
			name:        "collect only Go files",
			excludeDirs: []string{"vendor"},
			extensions:  []string{".go"},
			expected:    3, // main.go, main_test.go, pkg/helper.go
		},
		{
			name:        "no exclusions",
			excludeDirs: []string{},
			extensions:  []string{".go"},
			expected:    4, // main.go, main_test.go, pkg/helper.go, vendor/dep.go
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := CreateFileCollector(tt.excludeDirs, tt.extensions)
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
	collector := CreateFileCollector([]string{}, []string{".go", ".py", ".js", ".ts"})

	tests := []struct {
		path     string
		expected bool
	}{
		{"/project/main.go", true},
		{"/project/lib.py", true},
		{"/project/app.js", true},
		{"/project/component.ts", true},
		{"/project/README.md", false},
		{"/project/config.yaml", false},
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
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := isTestFile(tt.path); got != tt.expected {
				t.Errorf("isTestFile(%q) = %v, want %v", tt.path, got, tt.expected)
			}
		})
	}
}
