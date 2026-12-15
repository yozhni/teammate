package agent

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/config"
)

// scriptedModel returns a fixed plan and a fixed action sequence.
type scriptedModel struct {
	plan    FeaturePlan
	actions []FeatureAction
	index   int
	states  []FeatureState
}

// Plan implements FeatureModel.
func (m *scriptedModel) Plan(_ context.Context, requirement string, _ []string) (FeaturePlan, error) {
	plan := m.plan
	plan.Requirement = requirement
	if plan.MaxFiles == 0 {
		plan.MaxFiles = 5
	}
	if plan.MaxSteps == 0 {
		plan.MaxSteps = 10
	}
	if plan.BudgetMinutes == 0 {
		plan.BudgetMinutes = 5
	}
	return plan, nil
}

// Next implements FeatureModel.
func (m *scriptedModel) Next(_ context.Context, state FeatureState) (FeatureAction, error) {
	// Copy mutable fields so a later action does not rewrite an earlier
	// observation.
	record := state
	record.Hashes = maps.Clone(state.Hashes)
	record.Reads = append([]FileRead(nil), state.Reads...)
	record.Edits = append([]EditResult(nil), state.Edits...)
	m.states = append(m.states, record)
	if m.index >= len(m.actions) {
		return FeatureAction{Kind: ActionDone, Claim: "no more actions"}, nil
	}
	action := m.actions[m.index]
	m.index++
	return action, nil
}

// featureRepo creates a small Go project on a clean branch.
func featureRepo(t *testing.T) string {
	t.Helper()
	repo := initRepo(t)
	writeFixture(t, repo, "go.mod", "module fixture\n\ngo 1.21\n")
	writeFixture(t, repo, "calc/calc.go", "package calc\n\n// Add returns a + b.\nfunc Add(a, b int) int { return a + b }\n")
	writeFixture(t, repo, "calc/calc_test.go", "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n")
	git(t, repo, "add", "go.mod", "calc")
	git(t, repo, "commit", "-q", "-m", "fixture")
	return repo
}

// writeFixture writes a file with its parent directories.
func writeFixture(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// subTest is the visible acceptance test.
const subTest = `package calc

import "testing"

func TestSub(t *testing.T) {
	if got := Sub(7, 2); got != 5 {
		t.Fatalf("Sub(7, 2) = %d, want 5", got)
	}
}
`

// subImpl is the correct implementation.
const subImpl = "package calc\n\n// Sub returns a - b.\nfunc Sub(a, b int) int { return a - b }\n"

// subWrong is a plausible but wrong implementation.
const subWrong = "package calc\n\n// Sub returns a - b.\nfunc Sub(a, b int) int { return a + b }\n"

// subPlan is the scripted visible plan.
func subPlan() FeaturePlan {
	return FeaturePlan{
		Summary: "add Sub to calc",
		Files:   []string{"calc/sub.go"},
		Tests:   []TestSpec{{Path: "calc/sub_test.go", Name: "Sub subtracts", Content: subTest}},
		Risks:   []string{"none"},
	}
}

// featureConfig is a green-capable configuration with automatic git delivery.
func featureConfig() config.AgentConfig {
	return config.AgentConfig{
		Edits:         config.EditsAllow,
		TestCommand:   "go test ./...",
		TestTimeout:   "2m",
		Sandbox:       config.SandboxNone,
		Plan:          config.PlanAuto,
		Git:           config.GitConfig{Commit: config.GitOnGreen, Push: config.GitOff, Remote: "origin"},
		MaxFiles:      5,
		MaxSteps:      10,
		BudgetMinutes: 5,
	}
}

// editAction builds a create action for implementation content.
func editAction(content string) FeatureAction {
	return FeatureAction{Kind: ActionEdit, Edit: &EditRequest{
		Path:    "calc/sub.go",
		Content: []byte(content),
		Create:  true,
	}}
}

// runScripted executes one feature run with the given model and config.
func runScripted(t *testing.T, repo string, model FeatureModel, cfg config.AgentConfig, opts ...func(*FeatureOptions)) (*FeatureReport, error) {
	t.Helper()
	options := FeatureOptions{
		RepoRoot:    repo,
		Requirement: "add a Sub function to calc",
		Slug:        "add-sub",
		BaseDir:     t.TempDir(),
		Config:      cfg,
		Model:       model,
		AllowEdits:  true,
	}
	for _, apply := range opts {
		apply(&options)
	}
	return RunFeature(context.Background(), options)
}

// TestRunFeature_GreenPath verifies plan tests go red then green, and the
// commit is measured.
func TestRunFeature_GreenPath(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan:    subPlan(),
		actions: []FeatureAction{editAction(subImpl), {Kind: ActionTest}, {Kind: ActionDone, Claim: "sub added"}},
	}

	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen || !report.Success() {
		t.Fatalf("status = %q\n%s", report.Status, report.Summary())
	}
	if report.Commit == nil {
		t.Fatal("green on_green run did not commit")
	}
	if report.Branch != "teammate/add-sub" {
		t.Fatalf("branch = %q", report.Branch)
	}
	if len(report.Files) != 2 {
		t.Fatalf("files = %+v", report.Files)
	}
	content, err := os.ReadFile(filepath.Join(report.Worktree, "calc", "sub.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != subImpl {
		t.Fatalf("content = %q", content)
	}
	if status := git(t, report.Worktree, "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Fatalf("worktree dirty after delivery: %q", status)
	}
	if subject := strings.TrimSpace(git(t, report.Worktree, "log", "-1", "--format=%s")); !strings.HasPrefix(subject, "feat: add a Sub") {
		t.Fatalf("subject = %q", subject)
	}
}

// TestRunFeature_FailFixPass verifies a red check is observed, then fixed.
func TestRunFeature_FailFixPass(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan: subPlan(),
	}

	// The first edit is wrong; a test action observes the red state; the
	// second edit fixes it.
	wrong := editAction(subWrong)
	fix := FeatureAction{Kind: ActionEdit, Edit: &EditRequest{
		Path:         "calc/sub.go",
		Content:      []byte(subImpl),
		ExpectedHash: HashContent([]byte(subWrong)),
	}}
	model.actions = []FeatureAction{wrong, {Kind: ActionTest}, fix, {Kind: ActionDone, Claim: "fixed"}}

	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q", report.Status)
	}
	// The state after the first test action must carry a failing result.
	var sawRed bool
	for _, state := range model.states {
		if state.LastTest != nil && !state.LastTest.Passed() {
			sawRed = true
		}
	}
	if !sawRed {
		t.Fatal("scripted loop never observed the red run")
	}
}

// TestRunFeature_StaysRed verifies a red final run is not committed.
func TestRunFeature_StaysRed(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan:    subPlan(),
		actions: []FeatureAction{editAction(subWrong), {Kind: ActionDone, Claim: "all tests pass"}},
	}

	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrFeatureRed) {
		t.Fatalf("error = %v, want ErrFeatureRed", err)
	}
	if report.Status != StatusRed {
		t.Fatalf("status = %q", report.Status)
	}
	if report.Commit != nil {
		t.Fatal("red run committed")
	}
	if report.ModelClaim == "" {
		t.Fatal("model claim was not recorded for review")
	}
	if !strings.Contains(report.Summary(), "Status: red") {
		t.Fatalf("summary hides the red state:\n%s", report.Summary())
	}
	if count := strings.TrimSpace(git(t, report.Worktree, "rev-list", "--count", "HEAD")); count != "2" {
		t.Fatalf("commit count = %q, want 2 (fixture only)", count)
	}
	if _, statErr := os.Stat(report.Worktree); statErr != nil {
		t.Fatalf("red worktree was removed: %v", statErr)
	}
	if branches := strings.TrimSpace(git(t, repo, "branch", "--list", report.Branch)); branches == "" {
		t.Fatalf("red branch %s was removed", report.Branch)
	}
}

// TestListProjectFilesOmitsConfig verifies a tracked config file that may hold
// a plaintext key is never offered to the model.
func TestListProjectFilesOmitsConfig(t *testing.T) {
	repo := featureRepo(t)
	writeFixture(t, repo, "config.yaml", "llm:\n  api_key: sk-test-XYZ\n")
	writeFixture(t, repo, "main.go", "package main\n")
	git(t, repo, "add", "config.yaml", "main.go")
	git(t, repo, "commit", "-q", "-m", "config")

	files, err := listProjectFiles(repo, 200)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(files, "config.yaml") {
		t.Fatalf("config.yaml was listed: %v", files)
	}
	if !slices.Contains(files, "main.go") {
		t.Fatalf("main.go was not listed: %v", files)
	}
}

// TestRunFeature_BudgetFailureCleansUp verifies a run that exhausts its step
// budget leaves no worktree or branch behind, so the same slug can be retried.
func TestRunFeature_BudgetFailureCleansUp(t *testing.T) {
	repo := featureRepo(t)
	plan := subPlan()
	plan.MaxSteps = 1
	model := &scriptedModel{plan: plan, actions: []FeatureAction{{Kind: ActionTest}}}

	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("error = %v, want ErrBudgetExceeded", err)
	}
	if _, statErr := os.Stat(report.Worktree); !os.IsNotExist(statErr) {
		t.Fatalf("failed worktree still present: %v", statErr)
	}
	if branches := strings.TrimSpace(git(t, repo, "branch", "--list", report.Branch)); branches != "" {
		t.Fatalf("failed branch %s still exists", report.Branch)
	}
}

// TestRunFeature_PushFailureKeepsDelivery verifies a commit that cannot be
// pushed is kept: the branch is the delivery artefact and the worktree holds
// the reviewable diff.
func TestRunFeature_PushFailureKeepsDelivery(t *testing.T) {
	repo := featureRepo(t)
	cfg := featureConfig()
	cfg.Git.Push = config.GitAuto
	model := &scriptedModel{plan: subPlan(), actions: []FeatureAction{editAction(subImpl)}}

	report, err := runScripted(t, repo, model, cfg)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Commit == nil {
		t.Fatal("commit was not recorded")
	}
	if report.PushError == "" {
		t.Fatal("push failure was not recorded")
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q, want green", report.Status)
	}
	if _, statErr := os.Stat(report.Worktree); statErr != nil {
		t.Fatalf("committed worktree was removed: %v", statErr)
	}
	if branches := strings.TrimSpace(git(t, repo, "branch", "--list", report.Branch)); branches == "" {
		t.Fatalf("committed branch %s was removed", report.Branch)
	}
}

// TestRunFeature_ReportsUnknownAction verifies the invalid-action branch is
// reachable through the FeatureModel interface: the refusal names the action
// and the run continues.
func TestRunFeature_ReportsUnknownAction(t *testing.T) {
	repo := featureRepo(t)
	var refused []string
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{
			{Kind: "teleport"},
			editAction(subImpl),
			{Kind: ActionTest},
			{Kind: ActionDone, Claim: "sub added"},
		},
	}
	report, err := runScripted(t, repo, model, featureConfig(), func(opts *FeatureOptions) {
		opts.Observer = func(event FeatureEvent) {
			if message, ok := event.Data.(string); ok && event.Type == EventRefused {
				refused = append(refused, message)
			}
		}
	})
	if err != nil {
		t.Fatalf("error = %v; report:\n%s", err, report.Summary())
	}
	if len(refused) != 1 {
		t.Fatalf("refusals = %v, want one", refused)
	}
	if !strings.Contains(refused[0], ErrInvalidAction.Error()) || !strings.Contains(refused[0], "teleport") {
		t.Fatalf("refusal does not name the invalid action: %q", refused[0])
	}
}

// TestWritePlanTestsRefusesExistingPath verifies a drafted test never
// overwrites an existing file, so the oracle cannot be replaced by the write
// step even if validation was bypassed.
func TestWritePlanTestsRefusesExistingPath(t *testing.T) {
	fx := newEditFixture(t, config.EditsAllow)
	original, err := os.ReadFile(filepath.Join(fx.root, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	plan := FeaturePlan{Tests: []TestSpec{{
		Path: "main.go", Name: "existing file", Content: "package main\n",
	}}}

	_, err = writePlanTests(fx.applier, plan)
	if !errors.Is(err, ErrTestPathExists) {
		t.Fatalf("error = %v, want ErrTestPathExists", err)
	}
	after, readErr := os.ReadFile(filepath.Join(fx.root, "main.go"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(after) != string(original) {
		t.Fatalf("existing file changed from %q to %q", original, after)
	}
}

// TestRunFeature_NoPushWithoutCommit verifies push: auto with commit: manual
// does not publish a branch that contains no feature commit.
func TestRunFeature_NoPushWithoutCommit(t *testing.T) {
	repo := featureRepo(t)
	cfg := featureConfig()
	cfg.Git.Commit = config.GitManual
	cfg.Git.Push = config.GitAuto
	model := &scriptedModel{plan: subPlan(), actions: []FeatureAction{editAction(subImpl)}}

	report, err := runScripted(t, repo, model, cfg)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Commit != nil {
		t.Fatal("commit: manual still committed")
	}
	if report.Push != nil || report.PushError != "" {
		t.Fatalf("push attempted without a commit: %+v %q", report.Push, report.PushError)
	}
	if !strings.Contains(strings.Join(report.Risks, "\n"), "push skipped") {
		t.Fatalf("missing push-skip risk:\n%s", report.Summary())
	}
}

// TestRunFeature_ManualRejectCleansUp verifies no code is written before
// approval and a rejection removes the worktree.
func TestRunFeature_ManualRejectCleansUp(t *testing.T) {
	repo := featureRepo(t)
	cfg := featureConfig()
	cfg.Plan = config.PlanManual

	var approvedPath string
	approver := PlanApproverFunc(func(_ context.Context, _ FeaturePlan) (bool, error) {
		files, err := listProjectFiles(repo, 10)
		if err != nil {
			t.Error(err)
			return false, err
		}
		for _, file := range files {
			if file == "calc/sub_test.go" || file == "calc/sub.go" {
				t.Errorf("file %s written before approval", file)
			}
		}
		approvedPath = repo
		return false, nil
	})

	report, err := runScripted(t, repo, &scriptedModel{plan: subPlan()}, cfg, func(o *FeatureOptions) {
		o.Approver = approver
	})
	if !errors.Is(err, ErrPlanRejected) {
		t.Fatalf("error = %v, want ErrPlanRejected", err)
	}
	if report.Status != StatusRejected {
		t.Fatalf("status = %q", report.Status)
	}
	if approvedPath != repo {
		t.Fatal("approver was not called")
	}
	if _, err := os.Stat(report.Worktree); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected worktree still exists: %v", err)
	}
	if out := git(t, repo, "branch", "--list", "teammate/add-sub"); strings.TrimSpace(out) != "" {
		t.Fatalf("rejected branch left behind: %q", out)
	}
}

// TestRunFeature_ManualNoApprover verifies the default is a hard stop.
func TestRunFeature_ManualNoApprover(t *testing.T) {
	repo := featureRepo(t)
	cfg := featureConfig()
	cfg.Plan = config.PlanManual

	report, err := runScripted(t, repo, &scriptedModel{plan: subPlan()}, cfg)
	if !errors.Is(err, ErrPlanApprovalRequired) {
		t.Fatalf("error = %v, want ErrPlanApprovalRequired", err)
	}
	if report.Status != StatusRejected {
		t.Fatalf("status = %q", report.Status)
	}
}

// TestRunFeature_BaselineGreen verifies acceptance tests must fail first.
func TestRunFeature_BaselineGreen(t *testing.T) {
	repo := featureRepo(t)
	plan := subPlan()
	plan.Tests = []TestSpec{{
		Path:    "calc/add_test.go",
		Name:    "Add still works",
		Content: "package calc\n\nimport \"testing\"\n\nfunc TestAddAgain(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n",
	}}
	report, err := runScripted(t, repo, &scriptedModel{plan: plan}, featureConfig())
	if !errors.Is(err, ErrBaselineGreen) {
		t.Fatalf("error = %v, want ErrBaselineGreen", err)
	}
	if report.Status != StatusFailed {
		t.Fatalf("status = %q", report.Status)
	}
}

// TestRunFeature_Permission verifies ask and deny cannot be bypassed.
func TestRunFeature_Permission(t *testing.T) {
	tests := []struct {
		name    string
		edits   string
		allow   bool
		wantErr bool
	}{
		{"ask without flag", config.EditsAsk, false, true},
		{"ask with flag", config.EditsAsk, true, false},
		{"allow", config.EditsAllow, false, false},
		{"deny with flag", config.EditsDeny, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := featureRepo(t)
			cfg := featureConfig()
			cfg.Edits = tt.edits
			model := &scriptedModel{plan: subPlan(), actions: []FeatureAction{editAction(subImpl), {Kind: ActionDone}}}
			report, err := runScripted(t, repo, model, cfg, func(o *FeatureOptions) { o.AllowEdits = tt.allow })
			if tt.wantErr {
				if !errors.Is(err, ErrEditsDenied) {
					t.Fatalf("error = %v, want ErrEditsDenied", err)
				}
				if report != nil {
					t.Fatalf("work started despite denied edits: %+v", report)
				}
				return
			}
			if err != nil {
				t.Fatalf("run: %v", err)
			}
		})
	}
}

// TestRunFeature_Unverified verifies an empty test command stops before code.
func TestRunFeature_Unverified(t *testing.T) {
	repo := featureRepo(t)
	cfg := featureConfig()
	cfg.TestCommand = ""
	report, err := runScripted(t, repo, &scriptedModel{plan: subPlan()}, cfg)
	if !errors.Is(err, ErrTestNotConfigured) {
		t.Fatalf("error = %v, want ErrTestNotConfigured", err)
	}
	if report.Status != StatusUnverified {
		t.Fatalf("status = %q", report.Status)
	}
	if out := git(t, repo, "branch", "--list", "teammate/add-sub"); strings.TrimSpace(out) != "" {
		t.Fatalf("branch created without verification: %q", out)
	}
}

// TestRunFeature_OutOfRoot verifies a traversal edit aborts the run.
func TestRunFeature_OutOfRoot(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{{Kind: ActionEdit, Edit: &EditRequest{
			Path:    "../outside.go",
			Content: []byte("package evil\n"),
			Create:  true,
		}}},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrOutsideProject) {
		t.Fatalf("error = %v, want ErrOutsideProject", err)
	}
	if report.Status != StatusFailed {
		t.Fatalf("status = %q", report.Status)
	}
	if _, statErr := os.Stat(filepath.Join(repo, "..", "outside.go")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("outside file exists: %v", statErr)
	}
}

// TestRunFeature_BudgetExceeded verifies the step budget stops the loop.
func TestRunFeature_BudgetExceeded(t *testing.T) {
	repo := featureRepo(t)
	plan := subPlan()
	plan.MaxSteps = 2
	model := &scriptedModel{
		plan: plan,
		actions: []FeatureAction{
			editAction(subWrong),
			{Kind: ActionTest},
			{Kind: ActionTest},
		},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("error = %v, want ErrBudgetExceeded", err)
	}
	if report.Status != StatusFailed {
		t.Fatalf("status = %q", report.Status)
	}
}

// TestRunFeature_ManualGreen verifies manual git policy leaves delivery for
// the user.
func TestRunFeature_ManualGreen(t *testing.T) {
	repo := featureRepo(t)
	cfg := featureConfig()
	cfg.Git.Commit = config.GitManual
	cfg.Git.Push = config.GitManual

	model := &scriptedModel{plan: subPlan(), actions: []FeatureAction{editAction(subImpl), {Kind: ActionDone}}}
	report, err := runScripted(t, repo, model, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if report.Commit != nil || report.Push != nil {
		t.Fatalf("manual policy delivered: %+v %+v", report.Commit, report.Push)
	}
	if !report.Success() {
		t.Fatalf("green manual run should succeed locally:\n%s", report.Summary())
	}
}

// calcGo is the fixture file the model must read and edit in place.
const calcGo = "package calc\n\n// Add returns a + b.\nfunc Add(a, b int) int { return a + b }\n"

// calcGoWithSub is the same file after adding Sub.
const calcGoWithSub = calcGo + "\n// Sub returns a - b.\nfunc Sub(a, b int) int { return a - b }\n"

// TestRunFeature_ReadThenEditExisting verifies the model can read a file it
// did not create and update it in place with the returned hash. This is the
// shape of a real feature: change existing code, not only add a new file.
func TestRunFeature_ReadThenEditExisting(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{
			{Kind: ActionRead, Path: "calc/calc.go"},
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:         "calc/calc.go",
				Content:      []byte(calcGoWithSub),
				ExpectedHash: HashContent([]byte(calcGo)),
			}},
			{Kind: ActionTest},
			{Kind: ActionDone, Claim: "Sub added to calc.go"},
		},
	}

	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q\n%s", report.Status, report.Summary())
	}
	var readSeen bool
	for _, state := range model.states {
		for _, read := range state.Reads {
			if read.Path == "calc/calc.go" && strings.Contains(read.Content, "func Add") {
				readSeen = true
				if read.Hash != HashContent([]byte(calcGo)) {
					t.Fatalf("read hash = %q", read.Hash)
				}
			}
		}
	}
	if !readSeen {
		t.Fatal("model never received the file content after read")
	}
	content, err := os.ReadFile(filepath.Join(report.Worktree, "calc", "calc.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != calcGoWithSub {
		t.Fatalf("calc.go = %q", content)
	}
}

// TestRunFeature_NeverOverwritesExistingTest verifies a drafted test cannot
// replace the project's own suite. The existing suite is the oracle. When the
// model picks an existing path, the harness keeps the content and writes it to
// a free sibling, and the adjustment is reported.
func TestRunFeature_NeverOverwritesExistingTest(t *testing.T) {
	repo := featureRepo(t)
	original, err := os.ReadFile(filepath.Join(repo, "calc", "calc_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	plan := subPlan()
	plan.Tests = []TestSpec{{
		Path:    "calc/calc_test.go",
		Name:    "Sub subtracts",
		Content: subTest,
	}}
	model := &scriptedModel{plan: plan, actions: []FeatureAction{editAction(subImpl)}}
	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q\n%s", report.Status, report.Summary())
	}
	after, readErr := os.ReadFile(filepath.Join(repo, "calc", "calc_test.go"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(after) != string(original) {
		t.Fatalf("existing test changed:\n%s", after)
	}
	adjusted := filepath.Join(report.Worktree, "calc", "calc_test_model.go")
	if _, statErr := os.Stat(adjusted); statErr != nil {
		t.Fatalf("model test not written to the free path: %v\n%s", statErr, report.Summary())
	}
	var sawRisk bool
	for _, risk := range report.Risks {
		if strings.Contains(risk, "already existed") {
			sawRisk = true
		}
	}
	if !sawRisk {
		t.Fatalf("adjustment not reported: %v", report.Risks)
	}
}

// TestRunFeature_CorrectsRecoverableMistake verifies a refused edit is fed
// back to the model instead of ending the run. The model edits a file it has
// not read, sees the exact current hash in the error, reads the file and
// updates it correctly.
func TestRunFeature_CorrectsRecoverableMistake(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:    "calc/calc.go",
				Content: []byte(calcGoWithSub),
				Create:  true,
			}},
			{Kind: ActionRead, Path: "calc/calc.go"},
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:         "calc/calc.go",
				Content:      []byte(calcGoWithSub),
				ExpectedHash: HashContent([]byte(calcGo)),
			}},
			{Kind: ActionTest},
			{Kind: ActionDone, Claim: "Sub added after correction"},
		},
	}

	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q\n%s", report.Status, report.Summary())
	}
	var sawCorrective bool
	for _, state := range model.states {
		if strings.Contains(state.LastError, "expected_hash is required") {
			sawCorrective = true
		}
	}
	if !sawCorrective {
		t.Fatal("model never received the corrective error")
	}
}

// TestRunFeature_RefusesModifiedOracle verifies a green run that weakened an
// existing test is not delivered. The project's suite is the hard oracle.
func TestRunFeature_RefusesModifiedOracle(t *testing.T) {
	repo := featureRepo(t)
	weakened := "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {}\n"
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:         "calc/calc_test.go",
				Content:      []byte(weakened),
				ExpectedHash: HashContent([]byte("package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n")),
			}},
			editAction(subImpl),
			{Kind: ActionDone, Claim: "done"},
		},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrTestModified) {
		t.Fatalf("error = %v, want ErrTestModified; report:\n%s", err, report.Summary())
	}
	if report.Commit != nil {
		t.Fatal("run committed after modifying the oracle")
	}
}

// TestRunFeature_RefusesWeakeningDraftedTest verifies the model cannot replace
// the acceptance test the plan gave it. Drafted tests are part of the oracle,
// so a write to a plan test path is refused and the file stays byte-identical
// even when the rest of the run is green.
func TestRunFeature_RefusesWeakeningDraftedTest(t *testing.T) {
	repo := featureRepo(t)
	weakened := "package calc\n\nimport \"testing\"\n\nfunc TestSubTrivial(t *testing.T) {}\n"
	var refusals []string
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:         "calc/sub_test.go",
				Content:      []byte(weakened),
				ExpectedHash: HashContent([]byte(subTest)),
			}},
			editAction(subImpl),
		},
	}
	report, err := runScripted(t, repo, model, featureConfig(), func(o *FeatureOptions) {
		o.Observer = func(event FeatureEvent) {
			if event.Type == EventRefused {
				if message, ok := event.Data.(string); ok {
					refusals = append(refusals, message)
				}
			}
		}
	})
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q\n%s", report.Status, report.Summary())
	}
	if len(refusals) != 1 || !strings.Contains(refusals[0], "visible acceptance test") {
		t.Fatalf("refusals = %q, want one refusal naming the visible acceptance test", refusals)
	}
	got, readErr := os.ReadFile(filepath.Join(report.Worktree, "calc/sub_test.go"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != subTest {
		t.Fatalf("drafted test was modified:\n%s", got)
	}
	if report.Commit == nil {
		t.Fatal("run did not commit after the refusal")
	}
}

// TestRunFeature_StopsAtTamperedEdit verifies the oracle is checked after every
// applied edit, not only at the end: the run aborts on the tampering step and
// the model is not asked for another action.
func TestRunFeature_StopsAtTamperedEdit(t *testing.T) {
	repo := featureRepo(t)
	weakened := "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {}\n"
	original := "package calc\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n"
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:         "calc/calc_test.go",
				Content:      []byte(weakened),
				ExpectedHash: HashContent([]byte(original)),
			}},
			editAction(subImpl),
		},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrTestModified) {
		t.Fatalf("error = %v, want ErrTestModified; report:\n%s", err, report.Summary())
	}
	if len(model.states) != 1 {
		t.Fatalf("model was called %d times, want 1: the run did not stop at the tampered edit", len(model.states))
	}
	if report.Commit != nil {
		t.Fatal("run committed after tampering with the oracle")
	}
}

// TestRunFeature_PreloadsPlanFiles verifies the plan's existing files are put
// in the first prompt with their hashes, so a model can edit without a
// separate read. The model in this test never issues a read action.
func TestRunFeature_PreloadsPlanFiles(t *testing.T) {
	repo := featureRepo(t)
	plan := subPlan()
	plan.Files = []string{"calc/calc.go"}
	model := &scriptedModel{
		plan: plan,
		actions: []FeatureAction{
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:         "calc/calc.go",
				Content:      []byte(calcGoWithSub),
				ExpectedHash: HashContent([]byte(calcGo)),
			}},
			{Kind: ActionDone, Claim: "Sub added from the preloaded file"},
		},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q", report.Status)
	}
	if len(model.states) == 0 {
		t.Fatal("model saw no state")
	}
	first := model.states[0]
	if first.Hashes["calc/calc.go"] != HashContent([]byte(calcGo)) {
		for _, read := range first.Reads {
			t.Logf("read %s: %q", read.Path, read.Content)
		}
		t.Fatalf("hash = %q, want %q", first.Hashes["calc/calc.go"], HashContent([]byte(calcGo)))
	}
	var sawContent bool
	for _, read := range first.Reads {
		if read.Path == "calc/calc.go" && strings.Contains(read.Content, "func Add") {
			sawContent = true
		}
	}
	if !sawContent {
		t.Fatal("plan file content was not preloaded")
	}
}

// TestRunFeature_DoesNotPreloadVisibleTest verifies a visible test listed in
// plan.Files is not treated as an implementation file. Measured on the 30-run
// CI batch (commit fcc51e7): 29/30 plans put calc/calc_test_sub.go in Files,
// the preload showed the model the oracle body, it copied TestSub into
// calc/sub.go and every run ended after three identical refusals.
func TestRunFeature_DoesNotPreloadVisibleTest(t *testing.T) {
	repo := featureRepo(t)
	plan := subPlan()
	plan.Files = []string{"calc/sub.go", "calc/sub_test.go"}
	model := &scriptedModel{
		plan:    plan,
		actions: []FeatureAction{editAction(subImpl), {Kind: ActionDone, Claim: "Sub added"}},
	}

	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if len(model.states) == 0 {
		t.Fatal("model saw no state")
	}
	first := model.states[0]
	for _, read := range first.Reads {
		if read.Path == "calc/sub_test.go" {
			t.Fatalf("visible test was preloaded as an implementation file: %q", read.Content)
		}
	}
	for _, file := range first.Plan.Files {
		if file == "calc/sub_test.go" {
			t.Fatalf("visible test is still an expected implementation file")
		}
	}
	if !strings.Contains(strings.Join(report.Plan.Risks, " "), "visible test") {
		t.Fatalf("risks do not record the removal: %v", report.Plan.Risks)
	}
}

// TestRunFeature_AutoFillsHash verifies the harness fills the hash it already
// showed the model. The model sends create=true with no hash, which is exactly
// the loop the 3B live run produced; the edit must apply as an update.
func TestRunFeature_AutoFillsHash(t *testing.T) {
	repo := featureRepo(t)
	plan := subPlan()
	plan.Files = []string{"calc/calc.go"}
	model := &scriptedModel{
		plan: plan,
		actions: []FeatureAction{
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:    "calc/calc.go",
				Content: []byte(calcGoWithSub),
				Create:  true,
			}},
			{Kind: ActionDone, Claim: "Sub added"},
		},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q", report.Status)
	}
	content, err := os.ReadFile(filepath.Join(report.Worktree, "calc", "calc.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != calcGoWithSub {
		t.Fatalf("calc.go = %q", content)
	}
}

// TestRunFeature_AutoTestsAfterEdit verifies the harness runs the configured
// test after an edit and succeeds on green without a model test/done action.
// This is the protocol a weak model can actually follow.
func TestRunFeature_AutoTestsAfterEdit(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan:    subPlan(),
		actions: []FeatureAction{editAction(subImpl)},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen || !report.Success() {
		t.Fatalf("status = %q\n%s", report.Status, report.Summary())
	}
	if report.TestExit != 0 {
		t.Fatalf("test exit = %d\n%s", report.TestExit, report.TestOutput)
	}
	if report.ModelClaim != "auto-test green after edit" {
		t.Fatalf("claim = %q", report.ModelClaim)
	}
}

// TestRunFeature_CreatesMissingFileWithoutFlag verifies the harness decides
// create from the filesystem. Measured live: qwen2.5:3b sent edit without
// create=true for a new plan file and repeated the refusal 8 times, so the
// boolean, not the content, ended the run.
func TestRunFeature_CreatesMissingFileWithoutFlag(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:    "calc/sub.go",
				Content: []byte(subImpl),
				Create:  false,
			}},
		},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if report.Status != StatusGreen {
		t.Fatalf("status = %q\n%s", report.Status, report.Summary())
	}
	content, err := os.ReadFile(filepath.Join(report.Worktree, "calc", "sub.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != subImpl {
		t.Fatalf("sub.go = %q", content)
	}
}

// TestRunFeature_RefusesUnreadExistingFile verifies read-before-edit stays
// enforced. Editing an existing file the model never read is refused, the file
// is left unchanged, and the refusal reaches the model. This is a safety
// property, not bookkeeping: the model cannot know what it would delete.
func TestRunFeature_RefusesUnreadExistingFile(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{
		plan: subPlan(),
		actions: []FeatureAction{
			{Kind: ActionEdit, Edit: &EditRequest{
				Path:    "calc/calc.go",
				Content: []byte("package calc\n"),
				Create:  false,
			}},
		},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrFeatureRed) {
		t.Fatalf("error = %v, want ErrFeatureRed; report:\n%s", err, report.Summary())
	}
	var refused bool
	for _, state := range model.states {
		if strings.Contains(state.LastError, "expected_hash is required") {
			refused = true
		}
	}
	if !refused {
		t.Fatal("model was not told the file must be read first")
	}
	content, readErr := os.ReadFile(filepath.Join(report.Worktree, "calc", "calc.go"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(content) != calcGo {
		t.Fatalf("calc.go was modified without a read:\n%s", content)
	}
}

// TestRunFeature_EmitsModelTimings verifies every model call reports its wall
// time, so a slow run is attributable to a specific call.
func TestRunFeature_EmitsModelTimings(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{plan: subPlan(), actions: []FeatureAction{editAction(subImpl)}}
	var calls []ModelCall
	observer := func(event FeatureEvent) {
		if event.Type == EventModel {
			call, ok := event.Data.(ModelCall)
			if !ok {
				t.Fatalf("model event data = %T", event.Data)
			}
			calls = append(calls, call)
		}
	}
	report, err := runScripted(t, repo, model, featureConfig(), func(opts *FeatureOptions) {
		opts.Observer = observer
	})
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if len(calls) == 0 {
		t.Fatal("no model timing events")
	}
	if calls[0].Stage != "plan" {
		t.Fatalf("first stage = %q, want plan", calls[0].Stage)
	}
	for _, call := range calls {
		if call.Err != "" {
			t.Fatalf("unexpected error in %s call: %s", call.Stage, call.Err)
		}
	}
}

// TestRunFeature_RefusalsDoNotConsumeBudget proves the O8 property directly: a
// refused action is fed back to the model but does not spend a step. Before the
// change this run fails with ErrBudgetExceeded after two refusals even though
// the model was never wrong twice in a row.
func TestRunFeature_RefusalsDoNotConsumeBudget(t *testing.T) {
	repo := featureRepo(t)
	plan := subPlan()
	plan.MaxSteps = 2
	model := &scriptedModel{
		plan: plan,
		actions: []FeatureAction{
			{Kind: ActionRead, Path: "calc/nope1.go"},
			{Kind: ActionRead, Path: "calc/nope2.go"},
			{Kind: ActionRead, Path: "calc/nope3.go"},
			editAction(subImpl),
		},
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if err != nil {
		t.Fatalf("run: %v\n%s", err, report.Summary())
	}
	if len(model.states) != len(model.actions) {
		t.Fatalf("model called %d times, want %d", len(model.states), len(model.actions))
	}
}

// TestRunFeature_IdenticalRefusalLoopAborts proves the second O8 property: three
// consecutive identical refusals end the run with ErrRefusalLoop instead of
// burning the whole step budget. Before the change the run costs MaxSteps calls
// and returns ErrBudgetExceeded.
func TestRunFeature_IdenticalRefusalLoopAborts(t *testing.T) {
	repo := featureRepo(t)
	model := &scriptedModel{plan: subPlan()}
	for i := 0; i < 12; i++ {
		model.actions = append(model.actions, FeatureAction{Kind: ActionRead, Path: "calc/nope.go"})
	}
	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrRefusalLoop) {
		t.Fatalf("error = %v, want ErrRefusalLoop\n%s", err, report.Summary())
	}
	if len(model.states) != 3 {
		t.Fatalf("model called %d times, want 3", len(model.states))
	}
}

// alternatingRefusalModel refuses with two different messages forever, so the
// identical-refusal bound never fires and the total bound must stop it.
type alternatingRefusalModel struct {
	calls int
}

// Plan implements FeatureModel and fills the budgets scriptedModel would fill.
func (m *alternatingRefusalModel) Plan(_ context.Context, requirement string, _ []string) (FeaturePlan, error) {
	plan := subPlan()
	plan.Requirement = requirement
	plan.MaxFiles = 5
	plan.MaxSteps = 10
	plan.BudgetMinutes = 5
	return plan, nil
}

// Next implements FeatureModel.
func (m *alternatingRefusalModel) Next(context.Context, FeatureState) (FeatureAction, error) {
	m.calls++
	path := "calc/nope1.go"
	if m.calls%2 == 0 {
		path = "calc/nope2.go"
	}
	return FeatureAction{Kind: ActionRead, Path: path}, nil
}

// TestRunFeature_AlternatingRefusalsAreBounded verifies that free refusals
// cannot make the loop endless: two different refusals alternate, so only the
// total-refusal bound can end the run.
func TestRunFeature_AlternatingRefusalsAreBounded(t *testing.T) {
	repo := featureRepo(t)
	model := &alternatingRefusalModel{}
	report, err := runScripted(t, repo, model, featureConfig())
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("error = %v, want ErrBudgetExceeded\n%s", err, report.Summary())
	}
	if model.calls > maxTotalRefusals+1 {
		t.Fatalf("model called %d times, want at most %d", model.calls, maxTotalRefusals+1)
	}
}
