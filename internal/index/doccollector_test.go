package index

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDocCollector_CollectDocs(t *testing.T) {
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

	dc := CreateDocCollector([]string{}, 50*1024*1024)
	chunks := dc.CollectDocs(tmpDir)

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

func TestDocCollector_CollectDocsWithExclusions(t *testing.T) {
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

	dc := CreateDocCollector([]string{"vendor", "node_modules"}, 50*1024*1024)
	chunks := dc.CollectDocs(tmpDir)

	for _, chunk := range chunks {
		if chunk.Source != "README.md" {
			t.Errorf("expected exclusion to prevent chunk from %s", chunk.Source)
		}
	}
}

func TestDocCollector_findCollectors(t *testing.T) {
	dc := CreateDocCollector([]string{}, 50*1024*1024)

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

func TestDocCollector_findCollectors_dedup(t *testing.T) {
	dc := CreateDocCollector([]string{}, 50*1024*1024)

	// Verify no file produces duplicate collectors.
	// This catches the bug where base match + ext match both fire the same collector.
	tests := []struct {
		name string
		path string
	}{
		{"Dockerfile", "Dockerfile"},
		{"Makefile", "Makefile"},
		{"README.md", "README.md"},
		{"openapi.yaml", "openapi.yaml"},
		{"go.mod", "go.mod"},
		{"schema.sql", "schema.sql"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collectors := dc.findCollectors(tt.path)
			seen := make(map[string]bool)
			for _, c := range collectors {
				if seen[c.Name()] {
					t.Errorf("findCollectors(%q) returned duplicate collector %q", tt.path, c.Name())
				}
				seen[c.Name()] = true
			}
		})
	}
}
