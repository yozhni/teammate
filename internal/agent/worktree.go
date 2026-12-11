package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Worktree errors are compared with errors.Is.
var (
	// ErrDependencyMissing means a required dependency directory is absent and
	// the run must not install it.
	ErrDependencyMissing = errors.New("project dependency directory is missing")
	// ErrBranchExists means the feature branch is already taken.
	ErrBranchExists = errors.New("feature branch already exists")
)

// branchPrefix is the only namespace the agent may create and push.
const branchPrefix = "teammate/"

// branchPattern is the accepted slug form after branchPrefix.
var branchPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// WorktreeOptions configures one feature worktree.
type WorktreeOptions struct {
	// RepoRoot is the user's project root; it is never modified.
	RepoRoot string
	// BaseDir holds the worktree; empty uses a temporary directory.
	BaseDir string
	// Slug names the branch: teammate/<slug>.
	Slug string
	// Dependencies are untracked dependency directories copied read-only.
	Dependencies []string
}

// Worktree is a feature branch checked out outside the user's tree.
type Worktree struct {
	// RepoRoot is the source repository.
	RepoRoot string
	// Path is the worktree root the agent may write to.
	Path string
	// Branch is the created branch, teammate/<slug>.
	Branch string
	// Dependencies lists the directories copied read-only.
	Dependencies []string
}

// BranchName validates slug and returns teammate/<slug>.
func BranchName(slug string) (string, error) {
	cleaned := strings.TrimSpace(strings.ToLower(slug))
	if !branchPattern.MatchString(cleaned) {
		return "", fmt.Errorf("invalid feature slug %q: use lowercase letters, digits and dashes", slug)
	}
	return branchPrefix + cleaned, nil
}

// CreateWorktree creates teammate/<slug> from HEAD and copies dependency
// directories read-only. The user's working tree and index are untouched.
//
//nolint:gocognit // setup steps are sequential with per-step cleanup.
func CreateWorktree(opts WorktreeOptions) (*Worktree, error) {
	if opts.RepoRoot == "" {
		return nil, fmt.Errorf("repository root is empty")
	}
	repoRoot, err := filepath.Abs(opts.RepoRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve repository root: %w", err)
	}
	if info, statErr := os.Stat(repoRoot); statErr != nil || !info.IsDir() {
		return nil, fmt.Errorf("repository root is not a directory")
	}

	branch, err := BranchName(opts.Slug)
	if err != nil {
		return nil, err
	}
	if err := ensureBranchFree(repoRoot, branch); err != nil {
		return nil, err
	}

	baseDir := opts.BaseDir
	if baseDir == "" {
		baseDir, err = os.MkdirTemp("", "teammate-worktree-")
		if err != nil {
			return nil, fmt.Errorf("create worktree base: %w", err)
		}
	}
	path := filepath.Join(baseDir, strings.TrimPrefix(branch, branchPrefix))

	if err := runGit(repoRoot, "worktree", "add", "-b", branch, path, "HEAD"); err != nil {
		return nil, fmt.Errorf("create worktree: %w", err)
	}
	worktree := &Worktree{RepoRoot: repoRoot, Path: path, Branch: branch}
	if err := worktree.ignoreSnapshotDir(); err != nil {
		if removeErr := worktree.Remove(); removeErr != nil {
			return nil, fmt.Errorf("%w (cleanup: %v)", err, removeErr)
		}
		return nil, err
	}
	if err := worktree.copyDependencies(opts.Dependencies); err != nil {
		if removeErr := worktree.Remove(); removeErr != nil {
			return nil, fmt.Errorf("%w (cleanup: %v)", err, removeErr)
		}
		return nil, err
	}
	return worktree, nil
}

// ensureBranchFree refuses to reuse an existing local or remote branch.
func ensureBranchFree(repoRoot, branch string) error {
	cmd := newGitCommand("-C", repoRoot, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	err := cmd.Run()
	if err == nil {
		return fmt.Errorf("%w: %s (delete it with: git branch -D %s)", ErrBranchExists, branch, branch)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return nil
	}
	return fmt.Errorf("check branch %s: %w", branch, err)
}

// ignoreSnapshotDir keeps .teammate out of git status without touching the
// user's ignore files. A pre-existing .teammate directory is left untouched.
func (w *Worktree) ignoreSnapshotDir() error {
	dir := filepath.Join(w.Path, ".teammate")
	if _, err := os.Stat(dir); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*\n"), 0o600)
}

// copyDependencies copies each named directory from the repository root into
// the worktree and removes write permission. It never installs anything.
//
//nolint:gocognit // one loop with flat per-dependency validation.
func (w *Worktree) copyDependencies(names []string) error {
	for _, name := range names {
		rel, err := validateAgentPath(name)
		if err != nil {
			return fmt.Errorf("dependency %q: %w", name, err)
		}
		if rel == "." || strings.ContainsRune(rel, filepath.Separator) {
			return fmt.Errorf("dependency %q must be a top-level directory", name)
		}
		src := filepath.Join(w.RepoRoot, rel)
		info, err := os.Stat(src)
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s; install dependencies in the project first", ErrDependencyMissing, rel)
		}
		if err != nil {
			return fmt.Errorf("dependency %s: %w", rel, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("dependency %s is not a directory", rel)
		}
		dst := filepath.Join(w.Path, rel)
		if err := copyTree(src, dst); err != nil {
			return fmt.Errorf("copy dependency %s: %w", rel, err)
		}
		w.Dependencies = append(w.Dependencies, rel)
		if err := makeTreeReadOnly(dst); err != nil {
			return fmt.Errorf("make dependency %s read-only: %w", rel, err)
		}
	}
	return nil
}

// copyTree copies a directory tree, preferring a filesystem clone when the
// platform provides one.
func copyTree(src, dst string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("cp", "-c", "-R", src, dst)
	} else {
		cmd = exec.Command("cp", "-a", "--reflink=auto", src, dst)
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("cp: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

// makeTreeReadOnly clears every write bit without following symlinks.
func makeTreeReadOnly(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		mode := info.Mode().Perm() &^ 0o222
		if info.IsDir() {
			mode |= 0o500
		}
		if chmodErr := os.Chmod(path, mode); chmodErr != nil {
			return chmodErr
		}
		return nil
	})
}

// makeTreeWritable restores owner write permission so a read-only copy can be
// removed.
func makeTreeWritable(root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		mode := info.Mode().Perm() | 0o200
		if info.IsDir() {
			mode |= 0o700
		}
		if chmodErr := os.Chmod(path, mode); chmodErr != nil {
			return chmodErr
		}
		return nil
	})
}

// Remove deletes the worktree and its branch. Read-only dependency copies are
// made writable first, otherwise git and the OS cannot unlink them. It is safe
// to call after a failed creation.
func (w *Worktree) Remove() error {
	if w == nil || w.Path == "" {
		return nil
	}
	var problems []error
	for _, dep := range w.Dependencies {
		if err := makeTreeWritable(filepath.Join(w.Path, dep)); err != nil {
			problems = append(problems, fmt.Errorf("make dependency %s writable: %w", dep, err))
		}
	}
	if _, err := os.Stat(w.Path); err == nil {
		if err := runGit(w.RepoRoot, "worktree", "remove", "--force", w.Path); err != nil {
			problems = append(problems, err)
		}
	}
	if w.Branch != "" {
		cmd := newGitCommand("-C", w.RepoRoot, "branch", "-D", w.Branch)
		if output, err := cmd.CombinedOutput(); err != nil {
			problems = append(problems, fmt.Errorf("delete branch %s: %w: %s", w.Branch, err, strings.TrimSpace(string(output))))
		}
	}
	return errors.Join(problems...)
}

// DetectDependencies returns the untracked dependency directories a project
// needs, based on its manifests. Missing directories become a dependency error
// at worktree creation instead of an install.
func DetectDependencies(repoRoot string) []string {
	var deps []string
	if fileExists(filepath.Join(repoRoot, "package.json")) {
		deps = append(deps, "node_modules")
	}
	if fileExists(filepath.Join(repoRoot, "pyproject.toml")) || fileExists(filepath.Join(repoRoot, "requirements.txt")) {
		if fileExists(filepath.Join(repoRoot, ".venv")) {
			deps = append(deps, ".venv")
		}
	}
	return deps
}

// fileExists reports whether path exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// runGit runs git in dir and returns its combined output on failure.
func runGit(dir string, args ...string) error {
	cmd := newGitCommand(append([]string{"-C", dir}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}
