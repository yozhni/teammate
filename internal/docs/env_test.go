package docs

import (
	"testing"
)

func TestCollectEnv_Basic(t *testing.T) {
	c := &EnvCollector{}
	content := []byte("FOO=bar\nBAZ=qux\n")
	chunks, err := c.Collect(".env", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if chunks[0].Name != "FOO" {
		t.Errorf("Name = %q, want %q", chunks[0].Name, "FOO")
	}
	if chunks[0].Metadata["config_type"] != "env_var" {
		t.Errorf("config_type = %q, want env_var", chunks[0].Metadata["config_type"])
	}
	// Value must not be leaked into the index (privacy).
	if chunks[0].Content != "FOO" {
		t.Errorf("Content = %q, want %q", chunks[0].Content, "FOO")
	}
	if chunks[1].Name != "BAZ" {
		t.Errorf("Name = %q, want %q", chunks[1].Name, "BAZ")
	}
}

func TestCollectEnv_CommentsAndBlanks(t *testing.T) {
	c := &EnvCollector{}
	content := []byte("# A comment\n\nFOO=bar\n# another\nBAZ=qux\n")
	chunks, err := c.Collect(".env", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if chunks[0].Name != "FOO" {
		t.Errorf("Name = %q, want FOO", chunks[0].Name)
	}
	if chunks[1].Name != "BAZ" {
		t.Errorf("Name = %q, want BAZ", chunks[1].Name)
	}
}

func TestCollectEnv_NoMatch(t *testing.T) {
	c := &EnvCollector{}
	content := []byte("this is not an env assignment\n")
	chunks, err := c.Collect(".env", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 0 {
		t.Errorf("got %d chunks, want 0", len(chunks))
	}
}

func TestCollectEnv_ExampleFile(t *testing.T) {
	c := &EnvCollector{}
	content := []byte("DATABASE_URL=postgres://localhost:5432\nREDIS_URL=redis://localhost:6379\n")
	chunks, err := c.Collect(".env.example", content)
	if err != nil {
		t.Fatalf("Collect() error: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if chunks[0].Name != "DATABASE_URL" {
		t.Errorf("Name = %q, want DATABASE_URL", chunks[0].Name)
	}
}
