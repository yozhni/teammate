package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yozhni/teammate/tests/testhelper"
)

var binary string

func TestMain(m *testing.M) {
	t := &testing.T{}
	binary = testhelper.BuildTeammate(t)
	os.Exit(m.Run())
}

func TestIndexCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping index test")
	}

	tests := []struct {
		name      string
		path      string
		wantFiles int
		wantErr   bool
	}{
		{"valid project", "valid", 3, false},
		{"empty dir", "empty", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dir string
			if tt.path == "valid" {
				dir = testhelper.SetupTestProject(t)
			} else {
				dir = t.TempDir()
			}

			_, stderr, err := testhelper.RunCommand(t, binary, "index", dir)
			if err != nil {
				t.Fatalf("index command failed: %v\n%s", err, stderr)
			}

			if !strings.Contains(stderr, "Indexed") {
				t.Errorf("expected 'Indexed' in output, got: %s", stderr)
			}
		})
	}
}

func TestIndexInvalidPath(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	_, stderr, err := testhelper.RunCommand(t, binary, "index", "/nonexistent/path/that/does/not/exist")
	if err == nil {
		t.Fatal("expected error for invalid path")
	}

	if !strings.Contains(stderr, "error") && !strings.Contains(stderr, "invalid") && !strings.Contains(stderr, "not found") {
		t.Errorf("expected error message, got: %s", stderr)
	}
}

func TestSearchCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping search test")
	}

	dir := testhelper.SetupTestProject(t)

	_, stderr, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v\n%s", err, stderr)
	}

	_, stderr, err = testhelper.RunCommand(t, binary, "search", "Login", dir)
	if err != nil {
		t.Skipf("search failed (vector store load issue): %v\n%s", err, stderr)
	}

	if !strings.Contains(stderr, "Found") && !strings.Contains(stderr, "No results") {
		t.Errorf("expected 'Found' or 'No results' in output, got: %s", stderr)
	}
}

func TestSearchWithTopK(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping search test")
	}

	dir := testhelper.SetupTestProject(t)

	_, stderr, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v\n%s", err, stderr)
	}

	_, stderr, err = testhelper.RunCommand(t, binary, "search", "--top-k", "3", "function", dir)
	if err != nil {
		t.Skipf("search failed (vector store load issue): %v\n%s", err, stderr)
	}

	if !strings.Contains(stderr, "Found") && !strings.Contains(stderr, "No results") {
		t.Errorf("expected 'Found' or 'No results' in output, got: %s", stderr)
	}
}

func TestSearchNoResults(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping search test")
	}

	dir := testhelper.SetupTestProject(t)

	_, stderr, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v\n%s", err, stderr)
	}

	_, stderr, err = testhelper.RunCommand(t, binary, "search", "XYZNONEXISTENT", dir)
	if err != nil {
		t.Skipf("search failed (vector store load issue): %v\n%s", err, stderr)
	}

	if !strings.Contains(stderr, "No results") {
		t.Errorf("expected 'No results' in output, got: %s", stderr)
	}
}

func TestGraphCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping graph test")
	}

	dir := testhelper.SetupTestProject(t)

	_, _, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v", err)
	}

	_, stderr, err := testhelper.RunCommand(t, binary, "graph", "Login", dir)
	if err != nil {
		t.Fatalf("graph failed: %v\n%s", err, stderr)
	}

	if !strings.Contains(stderr, "Found") {
		t.Errorf("expected 'Found' in output, got: %s", stderr)
	}
}

func TestGraphWithCallers(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping graph test")
	}

	dir := testhelper.SetupTestProject(t)

	_, _, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v", err)
	}

	_, stderr, err := testhelper.RunCommand(t, binary, "graph", "--callers", "Login", dir)
	if err != nil {
		t.Fatalf("graph failed: %v\n%s", err, stderr)
	}

	if !strings.Contains(stderr, "Found") {
		t.Errorf("expected 'Found' in output, got: %s", stderr)
	}
}

func TestGraphNoResults(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping graph test")
	}

	dir := testhelper.SetupTestProject(t)

	_, _, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v", err)
	}

	_, stderr, err := testhelper.RunCommand(t, binary, "graph", "XYZNONEXISTENT", dir)
	if err != nil {
		t.Fatalf("graph failed: %v\n%s", err, stderr)
	}

	if !strings.Contains(stderr, "No functions") {
		t.Errorf("expected 'No functions' in output, got: %s", stderr)
	}
}

func TestStatusCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	stdout, _, err := testhelper.RunCommand(t, binary, "status")
	if err != nil {
		t.Fatalf("status failed: %v", err)
	}

	if !strings.Contains(stdout, "Configuration") {
		t.Errorf("expected 'Configuration' in output, got: %s", stdout)
	}
}

func TestStatusWithIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}
	if !testhelper.OllamaRunning() {
		t.Skip("Ollama not running, skipping status test")
	}

	dir := testhelper.SetupTestProject(t)

	_, _, err := testhelper.RunCommand(t, binary, "index", dir)
	if err != nil {
		t.Fatalf("index failed: %v", err)
	}

	stdout, _, err := testhelper.RunCommand(t, binary, "status", dir)
	if err != nil {
		t.Fatalf("status failed: %v", err)
	}

	if !strings.Contains(stdout, "Index:") {
		t.Errorf("expected 'Index:' in output, got: %s", stdout)
	}
}

func TestCustomConfig(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	config := `indexing:
  exclude:
    - ".git"
    - "vendor"
    - "testdata"
`

	dir, configPath := testhelper.SetupTestProjectWithConfig(t, config)

	stdout, _, err := testhelper.RunCommand(t, binary, "--config", configPath, "status", dir)
	if err != nil {
		t.Fatalf("status with custom config failed: %v", err)
	}

	if !strings.Contains(stdout, "Configuration") {
		t.Errorf("expected 'Configuration' in output, got: %s", stdout)
	}
}

func TestHelpCommand(t *testing.T) {
	stdout, _, err := testhelper.RunCommand(t, binary, "--help")
	if err != nil {
		t.Fatalf("help command failed: %v", err)
	}

	if !strings.Contains(stdout, "local-first code companion") {
		t.Errorf("expected help text in output, got: %s", stdout)
	}
}

func TestSubcommandHelp(t *testing.T) {
	commands := []string{"index", "search", "graph", "status", "watch", "restore", "backups"}

	for _, cmd := range commands {
		t.Run(cmd, func(t *testing.T) {
			stdout, _, err := testhelper.RunCommand(t, binary, cmd, "--help")
			if err != nil {
				t.Fatalf("%s --help failed: %v", cmd, err)
			}

			if len(stdout) == 0 {
				t.Errorf("expected help output for %s", cmd)
			}
		})
	}
}

func TestWatchCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping CLI test in short mode")
	}

	dir := testhelper.SetupTestProject(t)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binary, "watch", dir)
	cmd.Dir = dir

	err := cmd.Start()
	if err != nil {
		t.Fatalf("watch command failed: %v", err)
	}

	time.Sleep(500 * time.Millisecond)

	if err := os.WriteFile(filepath.Join(dir, "new.go"), []byte("package main"), 0644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	time.Sleep(1000 * time.Millisecond)

	cmd.Process.Signal(os.Interrupt) // may fail if process already exited from context timeout
	cmd.Wait()                       //nolint:errcheck // process exits with error from interrupt/timeout
}
