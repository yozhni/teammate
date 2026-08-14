package testhelper

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// DefaultTimeout is the maximum time allowed for a subprocess to complete.
const DefaultTimeout = 60 * time.Second

// RunCommand executes a binary with arguments and returns stdout, stderr, and any error.
// The subprocess is killed if it exceeds DefaultTimeout.
func RunCommand(t *testing.T, binary string, args ...string) (string, string, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// BuildTeammate compiles the teammate binary and returns its path.
func BuildTeammate(t *testing.T) string {
	t.Helper()

	tmpDir := t.TempDir()
	binary := filepath.Join(tmpDir, "teammate")

	cmd := exec.Command("go", "build", "-o", binary, "./cmd/teammate/")
	cmd.Dir = findProjectRoot(t)

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build teammate: %v\n%s", err, out)
	}

	return binary
}

func findProjectRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find project root")
		}
		dir = parent
	}
}

// SetupTestProject creates a temporary Go project with sample source files.
func SetupTestProject(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	files := map[string]string{
		"main.go": `package main

import "fmt"

func main() {
	fmt.Println("hello")
}

func helper() string {
	return "world"
}
`,
		"auth.go": `package main

func Login(user string) bool {
	return user != ""
}

func ValidateToken(token string) bool {
	return len(token) > 0
}
`,
		"handler.go": `package main

func HandleRequest() {
	Login("admin")
	ValidateToken("abc123")
}
`,
	}

	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write file %s: %v", name, err)
		}
	}

	return dir
}

// SetupTestProjectWithConfig creates a temporary Go project and writes a config file.
func SetupTestProjectWithConfig(t *testing.T, configContent string) (string, string) {
	t.Helper()

	dir := SetupTestProject(t)
	configPath := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return dir, configPath
}
