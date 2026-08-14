package llm

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPromptLoader_Load verifies loading a prompt file by name.
func TestPromptLoader_Load(t *testing.T) {
	dir := t.TempDir()

	// Create test prompt
	prompt := "You are a code assistant.\n\nCode:\n{code}"
	err := os.WriteFile(filepath.Join(dir, "test.md"), []byte(prompt), 0644)
	if err != nil {
		t.Fatalf("write file: %v", err)
	}

	loader := CreatePromptLoader(dir)
	content, err := loader.Load("test")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if content != prompt {
		t.Errorf("expected %q, got %q", prompt, content)
	}
}

// TestPromptLoader_LoadWithVars verifies variable substitution in prompt templates.
func TestPromptLoader_LoadWithVars(t *testing.T) {
	dir := t.TempDir()

	prompt := "Explain this code:\n\n{code}\n\nContext: {context}"
	err := os.WriteFile(filepath.Join(dir, "explain.md"), []byte(prompt), 0644)
	if err != nil {
		t.Fatalf("write file: %v", err)
	}

	loader := CreatePromptLoader(dir)
	content, err := loader.LoadWithVars("explain", map[string]string{
		"code":    "func main() {}",
		"context": "Go program",
	})
	if err != nil {
		t.Fatalf("LoadWithVars() error: %v", err)
	}

	expected := "Explain this code:\n\nfunc main() {}\n\nContext: Go program"
	if content != expected {
		t.Errorf("expected %q, got %q", expected, content)
	}
}

// TestPromptLoader_LoadNotFound verifies an error is returned for missing prompt files.
func TestPromptLoader_LoadNotFound(t *testing.T) {
	dir := t.TempDir()
	loader := CreatePromptLoader(dir)

	_, err := loader.Load("nonexistent")
	if err == nil {
		t.Fatal("expected error for missing prompt")
	}
}

// TestPromptLoader_LoadWithVarsNoVars verifies LoadWithVars works with nil variables map.
func TestPromptLoader_LoadWithVarsNoVars(t *testing.T) {
	dir := t.TempDir()

	prompt := "Static prompt without variables"
	err := os.WriteFile(filepath.Join(dir, "static.md"), []byte(prompt), 0644)
	if err != nil {
		t.Fatalf("write file: %v", err)
	}

	loader := CreatePromptLoader(dir)
	content, err := loader.LoadWithVars("static", nil)
	if err != nil {
		t.Fatalf("LoadWithVars() error: %v", err)
	}
	if content != prompt {
		t.Errorf("expected %q, got %q", prompt, content)
	}
}

// TestPromptLoader_LoadWithVars_PartialReplacement verifies unmatched placeholders remain as-is.
func TestPromptLoader_LoadWithVars_PartialReplacement(t *testing.T) {
	dir := t.TempDir()

	prompt := "Code: {code}\nUnknown: {unknown}\nAlso: {missing}"
	err := os.WriteFile(filepath.Join(dir, "partial.md"), []byte(prompt), 0644)
	if err != nil {
		t.Fatalf("write file: %v", err)
	}

	loader := CreatePromptLoader(dir)
	content, err := loader.LoadWithVars("partial", map[string]string{
		"code": "fmt.Println()",
	})
	if err != nil {
		t.Fatalf("LoadWithVars() error: %v", err)
	}

	expected := "Code: fmt.Println()\nUnknown: {unknown}\nAlso: {missing}"
	if content != expected {
		t.Errorf("expected %q, got %q", expected, content)
	}
}

// TestPromptLoader_LoadWithVars_PathTraversal verifies path traversal is handled safely.
func TestPromptLoader_LoadWithVars_PathTraversal(t *testing.T) {
	dir := t.TempDir()
	loader := CreatePromptLoader(dir)

	_, err := loader.LoadWithVars("../etc/passwd", nil)
	if err == nil {
		t.Fatal("expected error for path traversal attempt")
	}
}
