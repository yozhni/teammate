package testhelper

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// ensureRepoMu serializes clone operations so parallel subtests sharing one
// process don't race the same cache directory.
var ensureRepoMu sync.Mutex

// EnsureRepo returns the absolute path to a cloned git repository.
// It uses a persistent cache in <module root>/tests/testdata/<name>/ to avoid
// re-cloning across packages. If the cache doesn't exist, it clones with a 60s
// timeout. If cloning fails (e.g., offline), the test is skipped with a WARNING.
func EnsureRepo(t *testing.T, name, url string) string {
	t.Helper()

	root, err := moduleRoot()
	if err != nil {
		t.Fatalf("resolve module root: %v", err)
	}
	cacheDir := filepath.Join(root, "tests", "testdata", name)

	if isRepo(cacheDir) {
		t.Logf("Using cached %s", name)
		return cacheDir
	}

	ensureRepoMu.Lock()
	defer ensureRepoMu.Unlock()

	// Re-check under the lock: another goroutine may have cloned while we waited.
	if isRepo(cacheDir) {
		t.Logf("Using cached %s", name)
		return cacheDir
	}

	parent := filepath.Dir(cacheDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatalf("create cache dir %s: %v", parent, err)
	}

	tmp, err := os.MkdirTemp(parent, name+".tmp-")
	if err != nil {
		t.Fatalf("create temp cache dir: %v", err)
	}

	t.Logf("Cloning %s...", name)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", url, tmp)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		os.RemoveAll(tmp)
		t.Skipf("WARNING: offline — cannot clone %s: %v\n%s", name, err, out)
	}

	// Rename into place atomically so other packages never see a partial clone.
	if err := os.Rename(tmp, cacheDir); err != nil {
		t.Fatalf("move clone into cache: %v", err)
	}

	return cacheDir
}

// moduleRoot walks up from this file to the directory containing the go.mod
// that declares the TeamMate module. Returns an error if not found.
func moduleRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("runtime.Caller failed")
	}
	dir := filepath.Dir(file)
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.HasPrefix(string(data), "module github.com/yozhni/teammate") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not find module root from %s", file)
		}
		dir = parent
	}
}

// isRepo reports whether dir looks like a complete git clone.
func isRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}
