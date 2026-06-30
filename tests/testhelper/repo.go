package testhelper

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// EnsureRepo returns a path to a cloned git repository.
// It uses a persistent cache in tests/testdata/<name>/ to avoid re-cloning.
// If the cache doesn't exist, it clones with a 60s timeout.
// If cloning fails (e.g., offline), the test is skipped with a WARNING.
func EnsureRepo(t *testing.T, name, url string) string {
	t.Helper()

	cacheDir := filepath.Join("tests", "testdata", name)

	// Already cached?
	if _, err := os.Stat(filepath.Join(cacheDir, ".git")); err == nil {
		t.Logf("Using cached %s", name)
		return cacheDir
	}

	// Clone with timeout
	t.Logf("Cloning %s...", name)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", url, cacheDir)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Clean up partial clone
		os.RemoveAll(cacheDir)
		t.Skipf("WARNING: offline — cannot clone %s: %v\n%s", name, err, out)
	}

	return cacheDir
}
