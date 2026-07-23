package docs

import (
	"testing"
)

func TestRegistry(t *testing.T) {
	// Reset registry for test isolation
	collectors = nil

	Register(&MarkdownCollector{})
	Register(&MermaidCollector{})

	if len(All()) != 2 {
		t.Errorf("expected 2 collectors, got %d", len(All()))
	}

	if ByName("markdown") == nil {
		t.Error("expected to find markdown collector")
	}

	if ByName("nonexistent") != nil {
		t.Error("expected nil for nonexistent collector")
	}
}

func TestRegistryDuplicatePanics(t *testing.T) {
	collectors = nil
	Register(&MarkdownCollector{})

	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic for duplicate registration")
		}
	}()

	Register(&MarkdownCollector{})
}

func TestMarkdownCollector(t *testing.T) {
	c := &MarkdownCollector{}

	if c.Name() != "markdown" {
		t.Errorf("expected name 'markdown', got %q", c.Name())
	}

	if len(c.Extensions()) != 1 || c.Extensions()[0] != ".md" {
		t.Errorf("expected extensions [.md], got %v", c.Extensions())
	}

	content := []byte(`# My Project

This is a description.

## Installation

Run this command to install:

    go install ./...

Use ` + "`go mod tidy`" + ` to clean up.

Then run ` + "`go build`" + ` to compile.
`)

	chunks, err := c.Collect("README.md", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) == 0 {
		t.Fatal("expected chunks, got none")
	}

	// Should have headings and references
	foundHeading := false
	foundRef := false
	for _, chunk := range chunks {
		if chunk.ChunkType != "doc_markdown" {
			t.Errorf("expected chunk_type 'doc_markdown', got %q", chunk.ChunkType)
		}
		if chunk.Source != "README.md" {
			t.Errorf("expected source 'README.md', got %q", chunk.Source)
		}
		switch {
		case chunk.Metadata["section_type"] == "heading":
			foundHeading = true
		case chunk.Metadata["section_type"] == "reference":
			foundRef = true
		}
	}

	if !foundHeading {
		t.Error("expected heading chunk")
	}
	if !foundRef {
		t.Error("expected reference chunk")
	}
}

func TestMermaidCollector(t *testing.T) {
	c := &MermaidCollector{}

	if c.Name() != "mermaid" {
		t.Errorf("expected name 'mermaid', got %q", c.Name())
	}

	content := []byte(`graph TD
    A[Start] --> B{Decision}
    B -->|Yes| C[OK]
    B -->|No| D[Fail]
`)

	chunks, err := c.Collect("diagram.mmd", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) == 0 {
		t.Fatal("expected chunks, got none")
	}

	foundDiagram := false
	for _, chunk := range chunks {
		if chunk.ChunkType != "doc_diagram" {
			t.Errorf("expected chunk_type 'doc_diagram', got %q", chunk.ChunkType)
		}
		if chunk.Metadata["format"] == "mermaid" {
			foundDiagram = true
		}
	}

	if !foundDiagram {
		t.Error("expected mermaid diagram chunk")
	}
}

func TestOpenAPICollector(t *testing.T) {
	c := &OpenAPICollector{}

	if c.Name() != "openapi" {
		t.Errorf("expected name 'openapi', got %q", c.Name())
	}

	content := []byte(`openapi: "3.0.0"
paths:
  /api/users:
    get:
      summary: List users
    post:
      summary: Create user
  /api/users/{id}:
    get:
      summary: Get user
`)

	chunks, err := c.Collect("openapi.yaml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) == 0 {
		t.Fatal("expected chunks, got none")
	}

	endpointCount := 0
	for _, chunk := range chunks {
		if chunk.ChunkType != "doc_api" {
			t.Errorf("expected chunk_type 'doc_api', got %q", chunk.ChunkType)
		}
		if chunk.Metadata["api_type"] == "endpoint" {
			endpointCount++
		}
	}

	if endpointCount < 3 {
		t.Errorf("expected at least 3 endpoints, got %d", endpointCount)
	}
}

func TestSQLCollector(t *testing.T) {
	c := &SQLCollector{}

	if c.Name() != "sql" {
		t.Errorf("expected name 'sql', got %q", c.Name())
	}

	content := []byte(`CREATE TABLE users (
    id INTEGER PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255) UNIQUE
);

CREATE TABLE posts (
    id INTEGER PRIMARY KEY,
    user_id INTEGER,
    title VARCHAR(255),
    FOREIGN KEY (user_id) REFERENCES users(id)
);
`)

	chunks, err := c.Collect("schema.sql", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) == 0 {
		t.Fatal("expected chunks, got none")
	}

	tableCount := 0
	fkCount := 0
	for _, chunk := range chunks {
		if chunk.ChunkType != "doc_schema" {
			t.Errorf("expected chunk_type 'doc_schema', got %q", chunk.ChunkType)
		}
		if chunk.Metadata["schema_type"] == "table" {
			tableCount++
		}
		if chunk.Metadata["schema_type"] == "foreign_key" {
			fkCount++
		}
	}

	if tableCount != 2 {
		t.Errorf("expected 2 tables, got %d", tableCount)
	}
	if fkCount != 1 {
		t.Errorf("expected 1 foreign key, got %d", fkCount)
	}
}

func TestDependencyCollector(t *testing.T) {
	c := &DependencyCollector{}

	if c.Name() != "deps" {
		t.Errorf("expected name 'deps', got %q", c.Name())
	}

	content := []byte(`module github.com/example/myproject

go 1.21

require (
    github.com/spf13/cobra v1.8.0
    gopkg.in/yaml.v3 v3.0.1
)
`)

	chunks, err := c.Collect("go.mod", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) == 0 {
		t.Fatal("expected chunks, got none")
	}

	moduleFound := false
	depCount := 0
	for _, chunk := range chunks {
		if chunk.ChunkType != "doc_dependency" {
			t.Errorf("expected chunk_type 'doc_dependency', got %q", chunk.ChunkType)
		}
		if chunk.Metadata["dep_type"] == "module" {
			moduleFound = true
		}
		if chunk.Metadata["dep_type"] == "require" {
			depCount++
		}
	}

	if !moduleFound {
		t.Error("expected module chunk")
	}
	if depCount != 2 {
		t.Errorf("expected 2 dependencies, got %d", depCount)
	}
}

func TestTestCollector(t *testing.T) {
	c := &TestCollector{}

	if c.Name() != "test" {
		t.Errorf("expected name 'test', got %q", c.Name())
	}

	content := []byte(`package parser

import "testing"

func TestParseFile(t *testing.T) {
    // test code
}

func TestExtractChunks(t *testing.T) {
    // test code
}

func TestInternalHelper(t *testing.T) {
    // test code
}
`)

	chunks, err := c.Collect("parser_test.go", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(chunks))
	}

	for _, chunk := range chunks {
		if chunk.ChunkType != "doc_test_map" {
			t.Errorf("expected chunk_type 'doc_test_map', got %q", chunk.ChunkType)
		}
		if chunk.Source != "parser_test.go" {
			t.Errorf("expected source 'parser_test.go', got %q", chunk.Source)
		}
		// Check source name derivation
		testName := chunk.Metadata["test_name"]
		sourceName := chunk.Metadata["source_name"]
		if testName == "" || sourceName == "" {
			t.Errorf("expected test_name and source_name in metadata for %s", testName)
		}
	}
}

func TestDockerfileCollector(t *testing.T) {
	c := &DockerfileCollector{}

	if c.Name() != "dockerfile" {
		t.Errorf("expected name 'dockerfile', got %q", c.Name())
	}

	content := []byte(`FROM golang:1.21 AS builder
WORKDIR /app
COPY . .
RUN go build -o main .
EXPOSE 8080
CMD ["./main"]
`)

	chunks, err := c.Collect("Dockerfile", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(chunks) == 0 {
		t.Fatal("expected chunks, got none")
	}

	for _, chunk := range chunks {
		if chunk.ChunkType != "doc_config" {
			t.Errorf("expected chunk_type 'doc_config', got %q", chunk.ChunkType)
		}
	}
}
