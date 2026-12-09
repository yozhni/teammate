package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSanitizedGitEnvDropsOverrides verifies the variables that would redirect
// git away from -C are removed and unrelated variables survive.
func TestSanitizedGitEnvDropsOverrides(t *testing.T) {
	t.Setenv("GIT_DIR", "/tmp/other")
	t.Setenv("GIT_INDEX_FILE", "/tmp/other/index")
	t.Setenv("TEAMMATE_KEEP_ME", "yes")

	env := sanitizedGitEnv()
	joined := strings.Join(env, "\n")
	for _, dropped := range []string{"GIT_DIR=", "GIT_INDEX_FILE="} {
		if strings.Contains(joined, dropped) {
			t.Fatalf("%s survived sanitizing", dropped)
		}
	}
	if !strings.Contains(joined, "TEAMMATE_KEEP_ME=yes") {
		t.Fatal("unrelated variable was dropped")
	}
}

// TestNewGitCommandUsesDirectoryNotInheritedEnv verifies git resolves the
// repository from -C even when the caller exports a different GIT_DIR. The
// pre-commit hook exports GIT_INDEX_FILE; without sanitizing, nested repos
// committed into the parent's index.
func TestNewGitCommandUsesDirectoryNotInheritedEnv(t *testing.T) {
	dir := initRepo(t)
	other := initRepo(t)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(other, ".git", "index"))

	cmd := newGitCommand("-C", dir, "rev-parse", "--show-toplevel")
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("rev-parse: %v", err)
	}
	got := strings.TrimSpace(string(output))
	wantDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	gotDir, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatal(err)
	}
	if gotDir != wantDir {
		t.Fatalf("toplevel = %q, want %q", gotDir, wantDir)
	}
	if _, err := os.Stat(filepath.Join(other, ".git", "index")); err != nil {
		t.Fatalf("other repo index: %v", err)
	}
}
