package agent

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// requireGit skips a test only when git is genuinely unavailable.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git not installed: %v", err)
	}
}

// git runs a git command and fails the test on error.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := newGitCommand(append([]string{"-C", dir}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

// initRepo creates a repository with one committed file and an untracked file
// in the user's tree.
func initRepo(t *testing.T) string {
	t.Helper()
	requireGit(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test User")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dirty.txt"), []byte("user work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "-q", "-m", "init")
	return dir
}

// TestBranchName verifies slugs are constrained to the feature namespace.
func TestBranchName(t *testing.T) {
	tests := []struct {
		slug    string
		want    string
		wantErr bool
	}{
		{"add-json-flag", "teammate/add-json-flag", false},
		{"Fix-Login", "teammate/fix-login", false},
		{"", "", true},
		{"../escape", "", true},
		{"has space", "", true},
		{"has_underscore", "", true},
		{"-leading", "", true},
		{strings.Repeat("a", 41), "", true},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			got, err := BranchName(tt.slug)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("got %q, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("branch = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestCreateWorktree verifies the user's tree is untouched and the branch is
// cut from HEAD.
func TestCreateWorktree(t *testing.T) {
	repo := initRepo(t)
	head := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))

	wt, err := CreateWorktree(WorktreeOptions{RepoRoot: repo, Slug: "add-flag", BaseDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := wt.Remove(); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	if wt.Branch != "teammate/add-flag" {
		t.Fatalf("branch = %q", wt.Branch)
	}
	current := strings.TrimSpace(git(t, wt.Path, "rev-parse", "--abbrev-ref", "HEAD"))
	if current != wt.Branch {
		t.Fatalf("worktree branch = %q, want %q", current, wt.Branch)
	}
	if got := strings.TrimSpace(git(t, wt.Path, "rev-parse", "HEAD")); got != head {
		t.Fatalf("worktree HEAD = %q, want %q", got, head)
	}

	if err := os.WriteFile(filepath.Join(wt.Path, "feature.go"), []byte("package feature\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(repo, "dirty.txt")); err != nil || string(data) != "user work\n" {
		t.Fatalf("user file changed: %q, %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(repo, "a.txt")); err != nil || string(data) != "base\n" {
		t.Fatalf("user tracked file changed: %q, %v", data, err)
	}
	if status := git(t, repo, "status", "--porcelain"); !strings.Contains(status, "dirty.txt") {
		t.Fatalf("user status changed: %q", status)
	}
	if current := strings.TrimSpace(git(t, repo, "rev-parse", "--abbrev-ref", "HEAD")); current != "main" {
		t.Fatalf("user branch = %q, want main", current)
	}
}

// TestCreateWorktree_Dependencies verifies dependencies are real read-only
// copies, not writable links.
func TestCreateWorktree_Dependencies(t *testing.T) {
	repo := initRepo(t)
	depFile := filepath.Join(repo, "node_modules", "pkg", "index.js")
	if err := os.MkdirAll(filepath.Dir(depFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(depFile, []byte("module.exports = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	wt, err := CreateWorktree(WorktreeOptions{
		RepoRoot:     repo,
		Slug:         "deps",
		BaseDir:      t.TempDir(),
		Dependencies: []string{"node_modules"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := wt.Remove(); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	copied := filepath.Join(wt.Path, "node_modules", "pkg", "index.js")
	info, err := os.Lstat(filepath.Join(wt.Path, "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("dependency is a symlink, not a read-only copy")
	}
	data, err := os.ReadFile(copied)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "module.exports = 1;\n" {
		t.Fatalf("content = %q", data)
	}
	fileInfo, err := os.Stat(copied)
	if err != nil {
		t.Fatal(err)
	}
	if fileInfo.Mode().Perm()&0o222 != 0 {
		t.Fatalf("copied file is writable: %v", fileInfo.Mode())
	}
	original, err := os.Stat(depFile)
	if err != nil {
		t.Fatal(err)
	}
	if original.Mode().Perm()&0o200 == 0 {
		t.Fatal("original dependency was made read-only")
	}
}

// TestCreateWorktree_MissingDependency verifies a missing dependency is an
// error and the partial worktree is cleaned up.
func TestCreateWorktree_MissingDependency(t *testing.T) {
	repo := initRepo(t)
	_, err := CreateWorktree(WorktreeOptions{
		RepoRoot:     repo,
		Slug:         "missing",
		BaseDir:      t.TempDir(),
		Dependencies: []string{"node_modules"},
	})
	if !errors.Is(err, ErrDependencyMissing) {
		t.Fatalf("error = %v, want ErrDependencyMissing", err)
	}
	if out := git(t, repo, "branch", "--list", "teammate/missing"); strings.TrimSpace(out) != "" {
		t.Fatalf("branch left behind: %q", out)
	}
	if out := git(t, repo, "worktree", "list", "--porcelain"); strings.Contains(out, "teammate/missing") {
		t.Fatalf("worktree left behind: %q", out)
	}
}

// TestCreateWorktree_BranchExists verifies an existing branch is not reused.
func TestCreateWorktree_BranchExists(t *testing.T) {
	repo := initRepo(t)
	git(t, repo, "branch", "teammate/taken")
	_, err := CreateWorktree(WorktreeOptions{RepoRoot: repo, Slug: "taken", BaseDir: t.TempDir()})
	if !errors.Is(err, ErrBranchExists) {
		t.Fatalf("error = %v, want ErrBranchExists", err)
	}
	if !strings.Contains(err.Error(), "git branch -D teammate/taken") {
		t.Fatalf("error does not name the cleanup command: %v", err)
	}
}

// TestWorktreeRemove verifies both the worktree and branch are removed.
func TestWorktreeRemove(t *testing.T) {
	repo := initRepo(t)
	base := t.TempDir()
	wt, err := CreateWorktree(WorktreeOptions{RepoRoot: repo, Slug: "remove-me", BaseDir: base})
	if err != nil {
		t.Fatal(err)
	}
	path := wt.Path
	if err := wt.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("worktree still exists: %v", err)
	}
	if out := git(t, repo, "branch", "--list", wt.Branch); strings.TrimSpace(out) != "" {
		t.Fatalf("branch still exists: %q", out)
	}
}

// TestDetectDependencies covers the manifest-driven dependency list.
func TestDetectDependencies(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  []string
	}{
		{"none", nil, nil},
		{"node", []string{"package.json"}, []string{"node_modules"}},
		{"python no venv", []string{"requirements.txt"}, nil},
		{"python venv", []string{"pyproject.toml", ".venv/keep"}, []string{".venv"}},
		{"both", []string{"package.json", "requirements.txt", ".venv/keep"}, []string{"node_modules", ".venv"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, file := range tt.files {
				full := filepath.Join(root, file)
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte("{}"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got := DetectDependencies(root)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("deps = %q, want %q", got, tt.want)
			}
		})
	}
}
