package index

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yozhni/teammate/internal/docs"
)

func TestDocCollector_Collect(t *testing.T) {
	tmpDir := t.TempDir()

	// Create test files
	files := map[string]string{
		"README.md":       "# My Project\n\nThis is a readme.",
		"CONTRIBUTING.md": "# Contributing\n\nGuidelines here.",
		"docs/guide.md":   "# User Guide\n\nHow to use.",
		"Dockerfile":      "FROM ubuntu:20.04",
		"Makefile":        "all:\n\techo build",
		"openapi.yaml":    "openapi: 3.0.0",
		"schema.sql":      "CREATE TABLE users (id INT);",
		"go.mod":          "module example.com/foo",
		"main.go":         "package main",
	}

	for name, content := range files {
		path := filepath.Join(tmpDir, name)
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	dc := NewDocCollector()
	chunks := dc.Collect(tmpDir, []string{})

	if len(chunks) == 0 {
		t.Fatal("expected doc chunks, got none")
	}

	// Verify chunk types
	chunkTypes := make(map[string]bool)
	for _, chunk := range chunks {
		chunkTypes[chunk.ChunkType] = true
		t.Logf("chunk: type=%s source=%s name=%s", chunk.ChunkType, chunk.Source, chunk.Name)
	}

	// Should have markdown chunks
	if !chunkTypes["doc_markdown"] {
		t.Error("expected doc_markdown chunks")
	}
}

func TestDocCollector_CollectWithExclusions(t *testing.T) {
	tmpDir := t.TempDir()

	// Create files
	files := map[string]string{
		"README.md":           "# Main",
		"vendor/README.md":    "# Vendor",
		"node_modules/DOC.md": "# Node",
	}

	for name, content := range files {
		path := filepath.Join(tmpDir, name)
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	dc := NewDocCollector()
	chunks := dc.Collect(tmpDir, []string{"vendor", "node_modules"})

	for _, chunk := range chunks {
		if filepath.Base(chunk.Source) == "README.md" && chunk.Source != "README.md" {
			t.Errorf("expected exclusion to prevent chunk from %s", chunk.Source)
		}
	}
}

func TestDocCollector_findCollectors(t *testing.T) {
	dc := NewDocCollector()

	tests := []struct {
		path     string
		expected int // minimum number of collectors
	}{
		{"README.md", 1},
		{"Dockerfile", 1},
		{"Makefile", 1},
		{"openapi.yaml", 1},
		{"main.go", 0},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			collectors := dc.findCollectors(tt.path)
			if len(collectors) < tt.expected {
				t.Errorf("findCollectors(%q) = %d collectors, want >= %d", tt.path, len(collectors), tt.expected)
			}
		})
	}
}

func TestDocCollector_matchesCollector(t *testing.T) {
	dc := NewDocCollector()

	tests := []struct {
		base     string
		pattern  string
		expected bool
	}{
		{"Dockerfile", "Dockerfile", true},
		{"Makefile", "Makefile", true},
		{"README.md", ".md", true},
		{"main.go", ".md", false},
	}

	for _, tt := range tests {
		t.Run(tt.base+"_"+tt.pattern, func(t *testing.T) {
			// Create a mock collector with the pattern
			mock := &mockDocCollector{extensions: []string{tt.pattern}}
			if got := dc.matchesCollector(tt.base, mock); got != tt.expected {
				t.Errorf("matchesCollector(%q, %q) = %v, want %v", tt.base, tt.pattern, got, tt.expected)
			}
		})
	}
}

func TestIsExcludedDir(t *testing.T) {
	tests := []struct {
		path        string
		excludeDirs []string
		expected    bool
	}{
		{"/project/main.go", []string{"vendor"}, false},
		{"/project/vendor/dep.go", []string{"vendor"}, true},
		{"/project/node_modules/pkg/index.js", []string{"node_modules"}, true},
		{"/project/.git/config", []string{".git"}, true},
		{"/project/internal/main.go", []string{"vendor"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := isExcludedDir(tt.path, tt.excludeDirs); got != tt.expected {
				t.Errorf("isExcludedDir(%q, %v) = %v, want %v", tt.path, tt.excludeDirs, got, tt.expected)
			}
		})
	}
}

// mockDocCollector implements docs.DataCollector for testing.
type mockDocCollector struct {
	name       string
	extensions []string
}

func (m *mockDocCollector) Name() string {
	if m.name != "" {
		return m.name
	}
	return "mock"
}

func (m *mockDocCollector) Extensions() []string {
	return m.extensions
}

func (m *mockDocCollector) Collect(path string, content []byte) ([]docs.DocChunk, error) {
	return nil, nil
}
