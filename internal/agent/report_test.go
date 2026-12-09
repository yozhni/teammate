package agent

import (
	"strings"
	"testing"
)

// TestFeatureReport_RedNeverClaimsSuccess verifies model prose cannot turn a
// measured failure into a success.
func TestFeatureReport_RedNeverClaimsSuccess(t *testing.T) {
	report := FeatureReport{
		Requirement: "add Sub",
		Status:      StatusRed,
		TestCommand: []string{"go", "test", "./..."},
		TestExit:    1,
		ModelClaim:  "all tests pass, feature complete",
		Files:       []FileChange{{Path: "calc/sub.go", Bytes: 40, Created: true}},
		DiffStat:    " calc/sub.go | 5 +++++\n 1 file changed, 5 insertions(+)",
	}
	if report.Success() {
		t.Fatal("red report reported success")
	}
	summary := report.Summary()
	for _, want := range []string{"Status: red", "exit 1", "calc/sub.go", "1 file changed"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}
}

// TestFeatureReport_PushFailureIsPartial verifies a green local run with a
// rejected push is not a full success.
func TestFeatureReport_PushFailureIsPartial(t *testing.T) {
	report := FeatureReport{
		Status:    StatusGreen,
		PushError: "remote rejected",
	}
	if report.Success() {
		t.Fatal("failed push reported success")
	}
	if !strings.Contains(report.Summary(), "stays local") {
		t.Fatalf("summary hides the local branch:\n%s", report.Summary())
	}
}

// TestFeatureReport_Green verifies a measured green run with commit and push.
func TestFeatureReport_Green(t *testing.T) {
	report := FeatureReport{
		Status:      StatusGreen,
		TestCommand: []string{"go", "test", "./..."},
		TestExit:    0,
		Commit:      &CommitResult{Hash: "abc123", Message: "feat: add Sub"},
		Push:        &PushResult{Branch: "teammate/add-sub", Remote: "origin"},
	}
	if !report.Success() {
		t.Fatal("green report did not succeed")
	}
	summary := report.Summary()
	for _, want := range []string{"Status: green", "Commit: abc123", "Push: teammate/add-sub"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}
}
