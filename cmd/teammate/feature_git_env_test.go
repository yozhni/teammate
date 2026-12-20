package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/agent"
)

// TestFeatureCLIRepoIgnoresInheritedGitEnv verifies the fixture helper creates
// its own repository even when the pre-commit hook exports the parent's Git
// variables. Without sanitizing, nested fixture commands target the parent
// index instead of repo.
func TestFeatureCLIRepoIgnoresInheritedGitEnv(t *testing.T) {
	other := t.TempDir()
	runOther := func(args ...string) string {
		t.Helper()
		cmd := agent.NewGitCommand(append([]string{"-C", other}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runOther("init", "-q", "-b", "main")
	runOther("config", "user.email", "test@example.com")
	runOther("config", "user.name", "Test User")
	runOther("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(other, "sentinel.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runOther("add", "sentinel.txt")
	runOther("commit", "-q", "-m", "base")

	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(other, ".git", "index"))

	repo := featureCLIRepo(t)

	cmd := agent.NewGitCommand("-C", repo, "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("rev-parse fixture repo: %v", err)
	}
	got, err := filepath.EvalSymlinks(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("fixture repo toplevel = %q, want %q", got, want)
	}
	if tracked := runOther("ls-files"); tracked != "sentinel.txt" {
		t.Fatalf("other repo tracked files = %q, want sentinel.txt", tracked)
	}
}
