package index

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yozhni/teammate/internal/stack"
)

func TestSaveLoadStack_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := StackFilePath(dir)

	want := &stack.Stack{
		Languages:  []string{"Go"},
		Frameworks: []string{"gin"},
		Infra:      []string{"docker"},
		Dependencies: map[string]string{
			"github.com/gin-gonic/gin": "v1.9.0",
		},
		Summary: "Languages: Go | Frameworks: gin",
	}

	if err := SaveStack(path, want); err != nil {
		t.Fatalf("SaveStack() error: %v", err)
	}

	got, err := LoadStack(path)
	if err != nil {
		t.Fatalf("LoadStack() error: %v", err)
	}

	if got.Summary != want.Summary {
		t.Errorf("Summary = %q, want %q", got.Summary, want.Summary)
	}
	if len(got.Frameworks) != 1 || got.Frameworks[0] != "gin" {
		t.Errorf("Frameworks = %v, want [gin]", got.Frameworks)
	}
	if got.Dependencies["github.com/gin-gonic/gin"] != "v1.9.0" {
		t.Errorf("Dependencies[gin] = %q, want v1.9.0", got.Dependencies["github.com/gin-gonic/gin"])
	}
}

func TestLoadStack_MissingFile(t *testing.T) {
	path := StackFilePath(t.TempDir())
	got, err := LoadStack(path)
	if err != nil {
		t.Fatalf("LoadStack() error for missing file: %v", err)
	}
	if got == nil {
		t.Fatal("LoadStack() returned nil stack for missing file")
	}
	if got.Summary != "" {
		t.Errorf("Summary = %q, want empty for missing file", got.Summary)
	}
}

func TestLoadStack_CorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := StackFilePath(dir)
	if err := os.WriteFile(path, []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}
	if _, err := LoadStack(path); err == nil {
		t.Error("LoadStack() expected error for corrupt file, got nil")
	}
}

func TestLoadStack_TooLarge(t *testing.T) {
	dir := t.TempDir()
	path := StackFilePath(dir)
	big := make([]byte, maxStackFileSize+1)
	if err := os.WriteFile(path, big, 0o600); err != nil {
		t.Fatalf("write large file: %v", err)
	}
	if _, err := LoadStack(path); err == nil {
		t.Error("LoadStack() expected error for oversized file, got nil")
	}
}

func TestLoadStackSummary(t *testing.T) {
	dir := t.TempDir()
	if err := SaveStack(StackFilePath(dir), &stack.Stack{Summary: "Go + gin"}); err != nil {
		t.Fatalf("SaveStack() error: %v", err)
	}
	if got := loadStackSummary(dir); got != "Go + gin" {
		t.Errorf("loadStackSummary() = %q, want %q", got, "Go + gin")
	}

	// Missing directory yields empty summary, no panic.
	if got := loadStackSummary(filepath.Join(dir, "nope")); got != "" {
		t.Errorf("loadStackSummary() = %q, want empty", got)
	}
}

func TestProjectIndexer_detectStack(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example\n\ngo 1.26\n\nrequire github.com/spf13/cobra v1.8.0\n")
	writeFile(t, root, "main.go", "package main\n")

	indexDir := t.TempDir()
	pi := &ProjectIndexer{indexPath: indexDir}
	stats := &IndexStats{}

	pi.detectStack(root, stats, time.Now())

	if len(stats.Errors) != 0 {
		t.Fatalf("detectStack recorded errors: %v", stats.Errors)
	}
	got, err := LoadStack(StackFilePath(indexDir))
	if err != nil {
		t.Fatalf("LoadStack() error: %v", err)
	}
	if !containsStr(got.Frameworks, "cobra") {
		t.Errorf("Frameworks = %v, want cobra", got.Frameworks)
	}
	if !containsStr(got.Languages, "Go") {
		t.Errorf("Languages = %v, want Go", got.Languages)
	}
}

func containsStr(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
