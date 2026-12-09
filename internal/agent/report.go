package agent

import (
	"fmt"
	"strings"
	"time"
)

// Feature report statuses are derived from measurements only.
const (
	// StatusGreen means the final configured test run passed.
	StatusGreen = "green"
	// StatusRed means the final configured test run failed or timed out.
	StatusRed = "red"
	// StatusUnverified means no test command was configured.
	StatusUnverified = "unverified"
	// StatusRejected means the plan was not approved.
	StatusRejected = "rejected"
	// StatusFailed means the harness stopped on a safety or infrastructure
	// error before a final test verdict.
	StatusFailed = "failed"
)

// FileChange is one applied edit in the report.
type FileChange struct {
	Path       string `json:"path"`
	SnapshotID string `json:"snapshot_id"`
	Hash       string `json:"hash"`
	Bytes      int    `json:"bytes"`
	Created    bool   `json:"created"`
}

// FeatureReport is the review surface. Every verdict below comes from a tool
// result, never from model prose.
type FeatureReport struct {
	Requirement string        `json:"requirement"`
	Branch      string        `json:"branch"`
	Worktree    string        `json:"worktree,omitempty"`
	Plan        *FeaturePlan  `json:"plan,omitempty"`
	Tests       []string      `json:"tests,omitempty"`
	Files       []FileChange  `json:"files,omitempty"`
	TestCommand []string      `json:"test_command,omitempty"`
	TestExit    int           `json:"test_exit"`
	TestOutput  string        `json:"test_output,omitempty"`
	Truncated   bool          `json:"test_output_truncated,omitempty"`
	TimedOut    bool          `json:"test_timed_out,omitempty"`
	DiffStat    string        `json:"diff_stat,omitempty"`
	Commit      *CommitResult `json:"commit,omitempty"`
	Push        *PushResult   `json:"push,omitempty"`
	PushError   string        `json:"push_error,omitempty"`
	Status      string        `json:"status"`
	ModelClaim  string        `json:"model_claim,omitempty"`
	Risks       []string      `json:"risks,omitempty"`
	Duration    time.Duration `json:"duration"`
}

// Success reports a green, verified run with no failed push.
func (r FeatureReport) Success() bool {
	return r.Status == StatusGreen && r.PushError == ""
}

// Summary renders the measured report for the CLI and the commit body.
//
//nolint:gocognit // rendering is a flat sequence of optional sections.
func (r FeatureReport) Summary() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Requirement: %s\n", strings.TrimSpace(r.Requirement))
	if r.Branch != "" {
		fmt.Fprintf(&sb, "Branch: %s\n", r.Branch)
	}
	fmt.Fprintf(&sb, "Status: %s\n", r.Status)
	if len(r.TestCommand) > 0 {
		fmt.Fprintf(&sb, "Tests: %s (exit %d", strings.Join(r.TestCommand, " "), r.TestExit)
		if r.TimedOut {
			sb.WriteString(", timed out")
		}
		sb.WriteString(")\n")
	} else {
		sb.WriteString("Tests: not run\n")
	}
	if len(r.Files) > 0 {
		fmt.Fprintf(&sb, "Files: %d changed\n", len(r.Files))
		for _, file := range r.Files {
			action := "modified"
			if file.Created {
				action = "created"
			}
			fmt.Fprintf(&sb, "- %s (%s, %d bytes)\n", file.Path, action, file.Bytes)
		}
	}
	if stat := strings.TrimSpace(r.DiffStat); stat != "" {
		fmt.Fprintf(&sb, "Diff:\n%s\n", stat)
	}
	if r.Commit != nil {
		fmt.Fprintf(&sb, "Commit: %s %s\n", r.Commit.Hash, r.Commit.Message)
	}
	switch {
	case r.Push != nil:
		fmt.Fprintf(&sb, "Push: %s -> %s\n", r.Push.Branch, r.Push.Remote)
	case r.PushError != "":
		fmt.Fprintf(&sb, "Push: failed (%s); branch stays local\n", r.PushError)
	default:
		sb.WriteString("Push: not pushed\n")
	}
	if len(r.Risks) > 0 {
		sb.WriteString("Risks:\n")
		for _, risk := range r.Risks {
			fmt.Fprintf(&sb, "- %s\n", risk)
		}
	}
	if r.Duration > 0 {
		fmt.Fprintf(&sb, "Duration: %s\n", r.Duration.Round(time.Second))
	}
	return sb.String()
}
