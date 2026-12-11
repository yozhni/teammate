package agent

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Delivery errors are compared with errors.Is.
var (
	// ErrTestsRed means a commit was refused because the suite did not pass.
	ErrTestsRed = errors.New("tests are not green")
	// ErrProtectedBranch means the branch may not be committed or pushed.
	ErrProtectedBranch = errors.New("protected branch")
	// ErrNoChanges means there is nothing to commit.
	ErrNoChanges = errors.New("no staged changes")
	// ErrInvalidMessage means the commit message is empty or malformed.
	ErrInvalidMessage = errors.New("invalid commit message")
	// ErrInvalidRemote means the remote name is not a plain git remote.
	ErrInvalidRemote = errors.New("invalid git remote")
)

// protectedBranches can never be committed to or pushed by the agent.
var protectedBranches = map[string]bool{
	"main":   true,
	"master": true,
}

// remotePattern is a plain remote name, never a URL or a flag.
var remotePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// credentialPattern matches userinfo in a URL so it can be redacted.
var credentialPattern = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@\s]+@`)

// GitOps performs commit and push operations inside one worktree.
type GitOps struct {
	worktree string
	remote   string
}

// CommitResult describes a successful commit.
type CommitResult struct {
	Branch  string `json:"branch"`
	Hash    string `json:"hash"`
	Message string `json:"message"`
	Files   int    `json:"files"`
}

// PushResult describes a successful push.
type PushResult struct {
	Branch string `json:"branch"`
	Remote string `json:"remote"`
}

// NewGitOps creates the delivery client for a worktree.
func NewGitOps(worktree, remote string) (*GitOps, error) {
	if worktree == "" {
		return nil, fmt.Errorf("git worktree is empty")
	}
	if remote == "" {
		remote = "origin"
	}
	if !remotePattern.MatchString(remote) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidRemote, remote)
	}
	return &GitOps{worktree: worktree, remote: remote}, nil
}

// CurrentBranch returns the checked-out branch.
func (g *GitOps) CurrentBranch() (string, error) {
	output, err := g.git("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(output), nil
}

// HasChanges reports whether the worktree differs from HEAD.
func (g *GitOps) HasChanges() (bool, error) {
	output, err := g.git("status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(output) != "", nil
}

// DiffStat returns the measured diff summary against HEAD.
func (g *GitOps) DiffStat() (string, error) {
	return g.git("diff", "--stat", "HEAD")
}

// Commit stages exactly the given paths and commits them. A red suite is a
// hard refusal, so no delivery path can bypass verification.
func (g *GitOps) Commit(message string, paths []string, green bool) (CommitResult, error) {
	if !green {
		return CommitResult{}, ErrTestsRed
	}
	if err := validateCommitMessage(message); err != nil {
		return CommitResult{}, err
	}
	if len(paths) == 0 {
		return CommitResult{}, ErrNoChanges
	}
	branch, err := g.CurrentBranch()
	if err != nil {
		return CommitResult{}, err
	}
	if err := validateDeliveryBranch(branch); err != nil {
		return CommitResult{}, err
	}

	addArgs := []string{"add", "--"}
	for _, path := range paths {
		rel, err := validateAgentPath(path)
		if err != nil {
			return CommitResult{}, fmt.Errorf("stage %q: %w: %v", path, ErrOutsideProject, err)
		}
		if rel == "." || rel == "" {
			return CommitResult{}, fmt.Errorf("stage %q: path must name a file", path)
		}
		// Literal pathspec: the path is bytes on disk, never a pattern.
		addArgs = append(addArgs, ":(literal)"+rel)
	}
	if _, err := g.git(addArgs...); err != nil {
		return CommitResult{}, err
	}
	if _, err := g.git("diff", "--cached", "--quiet"); err == nil {
		return CommitResult{}, ErrNoChanges
	}

	if _, err := g.git("commit", "-m", message); err != nil {
		return CommitResult{}, err
	}
	hash, err := g.git("rev-parse", "HEAD")
	if err != nil {
		return CommitResult{}, err
	}
	return CommitResult{
		Branch:  branch,
		Hash:    strings.TrimSpace(hash),
		Message: message,
		Files:   len(paths),
	}, nil
}

// Push pushes the feature branch to the configured remote. Force, tags and
// non-feature branches are structurally impossible.
func (g *GitOps) Push(branch string) (PushResult, error) {
	if err := validateDeliveryBranch(branch); err != nil {
		return PushResult{}, err
	}
	current, err := g.CurrentBranch()
	if err != nil {
		return PushResult{}, err
	}
	if current != branch {
		return PushResult{}, fmt.Errorf("checked-out branch %q is not %q", current, branch)
	}

	cmd := newGitCommand("-C", g.worktree, "push", "--set-upstream", g.remote, branch)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return PushResult{}, fmt.Errorf("push %s to %s: %w: %s", branch, g.remote, err, redactCredentials(strings.TrimSpace(string(output))))
	}
	return PushResult{Branch: branch, Remote: g.remote}, nil
}

// validateDeliveryBranch accepts only teammate/<slug> and rejects protected
// names and refspec syntax.
func validateDeliveryBranch(branch string) error {
	if protectedBranches[strings.ToLower(branch)] {
		return fmt.Errorf("%w: %s", ErrProtectedBranch, branch)
	}
	if !strings.HasPrefix(branch, branchPrefix) {
		return fmt.Errorf("%w: %s is not a %s branch", ErrProtectedBranch, branch, branchPrefix)
	}
	slug := strings.TrimPrefix(branch, branchPrefix)
	if !branchPattern.MatchString(slug) {
		return fmt.Errorf("%w: invalid branch %q", ErrProtectedBranch, branch)
	}
	return nil
}

// validateCommitMessage rejects empty or control-character messages.
func validateCommitMessage(message string) error {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return ErrInvalidMessage
	}
	if len(trimmed) > 2000 {
		return fmt.Errorf("%w: message is too long", ErrInvalidMessage)
	}
	for _, ru := range trimmed {
		if ru == 0 || (ru < 0x20 && ru != '\n' && ru != '\t') {
			return fmt.Errorf("%w: control character", ErrInvalidMessage)
		}
	}
	return nil
}

// redactCredentials removes userinfo from URLs in git output.
func redactCredentials(output string) string {
	return credentialPattern.ReplaceAllString(output, "${1}***@")
}

// git runs one git command in the worktree.
func (g *GitOps) git(args ...string) (string, error) {
	cmd := newGitCommand(append([]string{"-C", g.worktree}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, redactCredentials(strings.TrimSpace(string(output))))
	}
	return string(output), nil
}
