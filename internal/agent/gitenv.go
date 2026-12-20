package agent

import (
	"os"
	"os/exec"
	"strings"
)

// gitEnvDenylist lists Git variables that override the -C directory. A hook or
// a wrapper can export them; when it does, `git -C <dir>` silently operates on
// the wrong repository. Measured: the pre-commit hook exports GIT_INDEX_FILE,
// and a nested test repository then committed into the parent's index
// ("invalid object ... for '.codex/config.json'").
var gitEnvDenylist = map[string]bool{
	"GIT_DIR":                          true,
	"GIT_WORK_TREE":                    true,
	"GIT_INDEX_FILE":                   true,
	"GIT_OBJECT_DIRECTORY":             true,
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	"GIT_COMMON_DIR":                   true,
	"GIT_PREFIX":                       true,
}

// sanitizedGitEnv returns the current environment without the variables that
// would override the repository selected by -C.
func sanitizedGitEnv() []string {
	env := os.Environ()
	kept := make([]string, 0, len(env))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if gitEnvDenylist[name] {
			continue
		}
		kept = append(kept, entry)
	}
	return kept
}

// NewGitCommand builds a git command whose repository comes only from -C.
// Callers outside this package use it so hook-exported Git variables cannot
// redirect a nested repository to the parent worktree.
func NewGitCommand(args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Env = sanitizedGitEnv()
	return cmd
}

// newGitCommand builds a git command whose repository comes only from -C.
func newGitCommand(args ...string) *exec.Cmd {
	return NewGitCommand(args...)
}
