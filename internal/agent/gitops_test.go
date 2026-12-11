package agent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGitOps_Commit verifies exact-path staging and the recorded commit.
func TestGitOps_Commit(t *testing.T) {
	repo := initRepo(t)
	wt := newTestWorktree(t, repo, "commit-ok", "")
	if err := os.WriteFile(filepath.Join(wt.Path, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ops, err := NewGitOps(wt.Path, "origin")
	if err != nil {
		t.Fatal(err)
	}
	result, err := ops.Commit("feat: change a", []string{"a.txt"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Branch != wt.Branch || result.Hash == "" || result.Files != 1 {
		t.Fatalf("result = %+v", result)
	}
	if subject := strings.TrimSpace(git(t, wt.Path, "log", "-1", "--format=%s")); subject != "feat: change a" {
		t.Fatalf("subject = %q", subject)
	}
	if status := git(t, wt.Path, "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Fatalf("worktree dirty after commit: %q", status)
	}
}

// TestGitOps_CommitRefusals verifies red, empty and traversal commits are
// refused.
func TestGitOps_CommitRefusals(t *testing.T) {
	repo := initRepo(t)
	wt := newTestWorktree(t, repo, "commit-refuse", "")
	if err := os.WriteFile(filepath.Join(wt.Path, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ops, err := NewGitOps(wt.Path, "origin")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := ops.Commit("red", []string{"a.txt"}, false); !errors.Is(err, ErrTestsRed) {
		t.Fatalf("red error = %v, want ErrTestsRed", err)
	}
	if _, err := ops.Commit("", []string{"a.txt"}, true); !errors.Is(err, ErrInvalidMessage) {
		t.Fatalf("message error = %v, want ErrInvalidMessage", err)
	}
	if _, err := ops.Commit("escape", []string{"../outside"}, true); !errors.Is(err, ErrOutsideProject) {
		t.Fatalf("path error = %v, want ErrOutsideProject", err)
	}
	if count := strings.TrimSpace(git(t, wt.Path, "rev-list", "--count", "HEAD")); count != "1" {
		t.Fatalf("commit count = %q, want 1", count)
	}
}

// TestGitOps_CommitRefusesGlobPaths verifies a path with pathspec magic cannot
// stage the rest of the worktree. Without a refusal, `git add -- *` stages
// every file and the following commit ships them.
func TestGitOps_CommitRefusesGlobPaths(t *testing.T) {
	repo := initRepo(t)
	wt := newTestWorktree(t, repo, "commit-glob", "")
	for _, name := range []string{"*", "other.txt"} {
		if err := os.WriteFile(filepath.Join(wt.Path, name), []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ops, err := NewGitOps(wt.Path, "origin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Commit("feat: star", []string{"*"}, true); !errors.Is(err, ErrOutsideProject) {
		t.Fatalf("error = %v, want ErrOutsideProject", err)
	}
	if count := strings.TrimSpace(git(t, wt.Path, "rev-list", "--count", "HEAD")); count != "1" {
		t.Fatalf("commit count = %q, want 1", count)
	}
	if status := git(t, wt.Path, "status", "--porcelain"); !strings.Contains(status, "other.txt") || !strings.Contains(status, "*") {
		t.Fatalf("worktree changed after the refusal: %q", status)
	}
}

// TestGitOps_CommitNoChanges verifies an empty change set is reported.
func TestGitOps_CommitNoChanges(t *testing.T) {
	repo := initRepo(t)
	wt := newTestWorktree(t, repo, "commit-empty", "")
	ops, err := NewGitOps(wt.Path, "origin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Commit("nothing", []string{"a.txt"}, true); !errors.Is(err, ErrNoChanges) {
		t.Fatalf("error = %v, want ErrNoChanges", err)
	}
}

// TestGitOps_RemoteValidation verifies only plain remote names are accepted.
func TestGitOps_RemoteValidation(t *testing.T) {
	for _, remote := range []string{"", "-flag", "https://user:token@example.com/repo.git", "a/b", "has space"} {
		t.Run(remote, func(t *testing.T) {
			if remote == "" {
				if _, err := NewGitOps("/tmp", remote); err != nil {
					t.Fatalf("empty remote should default: %v", err)
				}
				return
			}
			if _, err := NewGitOps("/tmp", remote); !errors.Is(err, ErrInvalidRemote) {
				t.Fatalf("error = %v, want ErrInvalidRemote", err)
			}
		})
	}
}

// TestGitOps_Push verifies a feature branch reaches the remote.
func TestGitOps_Push(t *testing.T) {
	repo := initRepo(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, repo, "init", "-q", "--bare", remote)
	git(t, repo, "remote", "add", "origin", remote)

	wt := newTestWorktree(t, repo, "push-ok", "")
	if err := os.WriteFile(filepath.Join(wt.Path, "a.txt"), []byte("pushed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ops, err := NewGitOps(wt.Path, "origin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Commit("feat: push", []string{"a.txt"}, true); err != nil {
		t.Fatal(err)
	}
	result, err := ops.Push(wt.Branch)
	if err != nil {
		t.Fatal(err)
	}
	if result.Branch != wt.Branch || result.Remote != "origin" {
		t.Fatalf("result = %+v", result)
	}
	ref := strings.TrimSpace(git(t, remote, "rev-parse", wt.Branch))
	if ref == "" {
		t.Fatal("remote branch missing")
	}
}

// TestGitOps_PushRejected verifies a rejected push is an error and the branch
// stays local.
func TestGitOps_PushRejected(t *testing.T) {
	repo := initRepo(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, repo, "init", "-q", "--bare", remote)
	git(t, repo, "remote", "add", "origin", remote)
	hook := filepath.Join(remote, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	wt := newTestWorktree(t, repo, "push-rejected", "")
	if err := os.WriteFile(filepath.Join(wt.Path, "a.txt"), []byte("rejected\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ops, err := NewGitOps(wt.Path, "origin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Commit("feat: rejected", []string{"a.txt"}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Push(wt.Branch); err == nil {
		t.Fatal("expected the push to fail")
	}
	if out := git(t, remote, "branch", "--list", wt.Branch); strings.TrimSpace(out) != "" {
		t.Fatalf("rejected branch exists on the remote: %q", out)
	}
	if out := strings.TrimSpace(git(t, wt.Path, "rev-parse", wt.Branch)); out == "" {
		t.Fatal("local branch was lost")
	}
}

// TestGitOps_RefusesProtectedBranches verifies main, master and non-feature
// refspecs are refused before any git operation.
func TestGitOps_RefusesProtectedBranches(t *testing.T) {
	for _, branch := range []string{"main", "master", "feature/x", "teammate/UPPER", "teammate/a+b", "teammate/a:main"} {
		t.Run(branch, func(t *testing.T) {
			ops, err := NewGitOps(t.TempDir(), "origin")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ops.Push(branch); !errors.Is(err, ErrProtectedBranch) {
				t.Fatalf("error = %v, want ErrProtectedBranch", err)
			}
		})
	}
}

// TestRedactCredentials verifies tokens in remote URLs never reach logs.
func TestRedactCredentials(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"https://user:token@github.com/repo.git", "https://***@github.com/repo.git"},
		{"fatal: https://x-access-token:abc@github.com/repo", "fatal: https://***@github.com/repo"},
		{"ssh://git@github.com/repo.git", "ssh://***@github.com/repo.git"},
		{"no credentials here", "no credentials here"},
	}
	for _, tt := range tests {
		if got := redactCredentials(tt.in); got != tt.want {
			t.Errorf("redact(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestGitOps_DiffStat verifies the report reads git's measured summary.
func TestGitOps_DiffStat(t *testing.T) {
	repo := initRepo(t)
	wt := newTestWorktree(t, repo, "diff-stat", "")
	if err := os.WriteFile(filepath.Join(wt.Path, "a.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ops, err := NewGitOps(wt.Path, "origin")
	if err != nil {
		t.Fatal(err)
	}
	stat, err := ops.DiffStat()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stat, "a.txt") || !strings.Contains(stat, "1 file changed") {
		t.Fatalf("stat = %q", stat)
	}
	if changed, err := ops.HasChanges(); err != nil || !changed {
		t.Fatalf("HasChanges = %v, %v", changed, err)
	}
}

// newTestWorktree creates and registers cleanup for a worktree.
func newTestWorktree(t *testing.T, repo, slug, _ string) *Worktree {
	t.Helper()
	wt, err := CreateWorktree(WorktreeOptions{RepoRoot: repo, Slug: slug, BaseDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := wt.Remove(); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	return wt
}
