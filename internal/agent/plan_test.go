package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yozhni/teammate/internal/config"
)

// validPlan returns a plan that passes validation.
func validPlan() FeaturePlan {
	return FeaturePlan{
		Requirement:   "add Sub",
		Summary:       "add a function",
		Files:         []string{"calc/sub.go"},
		Tests:         []TestSpec{{Path: "calc/sub_test.go", Name: "Sub", Content: "package calc\n"}},
		MaxFiles:      5,
		MaxSteps:      10,
		BudgetMinutes: 5,
	}
}

// TestFeaturePlan_Validate covers the safety and completeness rules.
func TestFeaturePlan_Validate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*FeaturePlan)
		want   error
	}{
		{"valid", func(*FeaturePlan) {}, nil},
		{"no requirement", func(p *FeaturePlan) { p.Requirement = "" }, ErrInvalidPlan},
		{"no tests", func(p *FeaturePlan) { p.Tests = nil }, ErrInvalidPlan},
		{"test traversal", func(p *FeaturePlan) { p.Tests[0].Path = "../x_test.go" }, ErrInvalidPlan},
		{"test name", func(p *FeaturePlan) { p.Tests[0].Name = " " }, ErrInvalidPlan},
		{"empty test", func(p *FeaturePlan) { p.Tests[0].Content = "" }, ErrInvalidPlan},
		{"duplicate test", func(p *FeaturePlan) { p.Tests = append(p.Tests, p.Tests[0]) }, ErrInvalidPlan},
		{"go test without package", func(p *FeaturePlan) {
			p.Tests[0].Content = "\nfunc TestSub(t *testing.T) {}\n"
		}, ErrInvalidPlan},
		{"go test syntax error", func(p *FeaturePlan) {
			p.Tests[0].Content = "package calc\n\nfunc TestSub( {\n"
		}, ErrInvalidPlan},
		{"non-go test is not parsed", func(p *FeaturePlan) {
			p.Tests[0].Path = "web/sub.test.js"
			p.Tests[0].Content = "test('sub', () => {})\n"
		}, nil},
		{"file traversal", func(p *FeaturePlan) { p.Files = []string{"../x.go"} }, ErrInvalidPlan},
		{"zero budget", func(p *FeaturePlan) { p.MaxFiles = 0 }, ErrInvalidPlan},
		{"too many files", func(p *FeaturePlan) { p.MaxFiles = 1; p.Files = []string{"a.go", "b.go"} }, ErrBudgetExceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := validPlan()
			tt.mutate(&plan)
			err := plan.Validate()
			if tt.want == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

// TestValidateDraftedPlanBounds covers the one-test bound that keeps a plan
// reply inside the 600-token cap and the 5m model timeout.
func TestValidateDraftedPlanBounds(t *testing.T) {
	goTest := func(functions ...string) string {
		body := "package calc\n\n"
		for _, name := range functions {
			body += "func " + name + "(t *testing.T) {}\n"
		}
		return body
	}
	tests := []struct {
		name string
		plan FeaturePlan
		want bool
	}{
		{"one test function", FeaturePlan{Tests: []TestSpec{{Path: "calc/sub_test.go", Content: goTest("TestSub")}}}, false},
		{"no test file", FeaturePlan{}, true},
		{"two test files", FeaturePlan{Tests: []TestSpec{
			{Path: "calc/sub_test.go", Content: goTest("TestSub")},
			{Path: "calc/add_test.go", Content: goTest("TestAdd")},
		}}, true},
		{"two test functions", FeaturePlan{Tests: []TestSpec{{Path: "calc/sub_test.go", Content: goTest("TestSub", "TestSubOverflow")}}}, true},
		{"no test function", FeaturePlan{Tests: []TestSpec{{Path: "calc/sub_test.go", Content: "package calc\n"}}}, true},
		{"shadows t", FeaturePlan{Tests: []TestSpec{{Path: "calc/sub_test.go", Content: "package calc\n\nfunc TestSub(t *testing.T) {\n\tt := 1\n\t_ = t\n}\n"}}}, true},
		{"oversized", FeaturePlan{Tests: []TestSpec{{Path: "calc/sub_test.go", Content: "package calc\n" + strings.Repeat("// pad\n", maxDraftedTestBytes)}}}, true},
		{"non-go test", FeaturePlan{Tests: []TestSpec{{Path: "calc/test_sub.py", Content: "def test_sub():\n    assert True\n"}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateDraftedPlanBounds(tt.plan)
			if (err != nil) != tt.want {
				t.Fatalf("error = %v, wantErr = %v", err, tt.want)
			}
			if err != nil && !errors.Is(err, ErrInvalidPlan) {
				t.Fatalf("error = %v, want ErrInvalidPlan", err)
			}
		})
	}
}

// TestRepairMissingPackage covers the plan repair for a test body that starts
// with an import. Run 49519876005 failed both plan attempts with
// "expected 'package', found 'import'" even after the correction prompt; the
// harness now prepends the package clause and records it as a risk.
func TestRepairMissingPackage(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		content     string
		wantContent string
		wantRisk    bool
	}{
		{
			name:        "starts with import",
			path:        "calc/sub_test.go",
			content:     "import \"testing\"\n\nfunc TestSub(t *testing.T) {}\n",
			wantContent: "package calc\n\nimport \"testing\"\n\nfunc TestSub(t *testing.T) {}\n",
			wantRisk:    true,
		},
		{
			name:        "comment then package is untouched",
			path:        "calc/sub_test.go",
			content:     "// behaviour\npackage calc\n\nfunc TestSub(t *testing.T) {}\n",
			wantContent: "// behaviour\npackage calc\n\nfunc TestSub(t *testing.T) {}\n",
		},
		{
			name:        "already has package",
			path:        "calc/sub_test.go",
			content:     "package calc\n\nfunc TestSub(t *testing.T) {}\n",
			wantContent: "package calc\n\nfunc TestSub(t *testing.T) {}\n",
		},
		{
			name:        "function body without import is left for the retry",
			path:        "calc/sub_test.go",
			content:     "func TestSub(t *testing.T) {}\n",
			wantContent: "func TestSub(t *testing.T) {}\n",
		},
		{
			name:        "non-go test is untouched",
			path:        "web/sub.test.js",
			content:     "test('sub', () => {})\n",
			wantContent: "test('sub', () => {})\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := FeaturePlan{Tests: []TestSpec{{Path: tt.path, Content: tt.content}}}
			repairMissingPackage(&plan)
			if got := plan.Tests[0].Content; got != tt.wantContent {
				t.Fatalf("content = %q, want %q", got, tt.wantContent)
			}
			if got := len(plan.Risks) > 0; got != tt.wantRisk {
				t.Fatalf("risks = %v, want risk = %v", plan.Risks, tt.wantRisk)
			}
			if err := validateGoTestContent(plan.Tests[0].Path, plan.Tests[0].Content); tt.wantRisk && err != nil {
				t.Fatalf("repaired test does not parse: %v", err)
			}
		})
	}
}

// TestPackageNameForTestPath pins the package name the repair derives when the
// plan carries no package clause.
func TestPackageNameForTestPath(t *testing.T) {
	tests := []struct{ path, want string }{
		{"calc/sub_test.go", "calc"},
		{"internal/types/x_test.go", "types"},
		{"my-pkg/x_test.go", "my_pkg"},
		{"sub_test.go", "main"},
	}
	for _, tt := range tests {
		if got := packageNameForTestPath(tt.path); got != tt.want {
			t.Fatalf("packageNameForTestPath(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

// TestFeaturePlan_ValidateCountsTestsAgainstMaxFiles verifies visible tests are
// part of the file budget at review time. Otherwise a plan with MaxFiles tests
// passes review and dies on its first implementation edit with a generic error.
func TestFeaturePlan_ValidateCountsTestsAgainstMaxFiles(t *testing.T) {
	plan := validPlan()
	plan.MaxFiles = 2
	plan.Files = []string{"calc/sub.go"}
	plan.Tests = []TestSpec{
		{Path: "calc/sub_test.go", Name: "Sub", Content: "package calc\n"},
		{Path: "calc/sub_more_test.go", Name: "Sub more", Content: "package calc\n"},
	}
	err := plan.Validate()
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("error = %v, want ErrBudgetExceeded", err)
	}
	if !strings.Contains(err.Error(), "agent.max_files") {
		t.Fatalf("error does not name agent.max_files: %v", err)
	}
}

// TestPlanGate verifies manual approval is required and auto mode records.
func TestPlanGate(t *testing.T) {
	plan := validPlan()

	if err := (PlanGate{Mode: config.PlanManual}).Review(context.Background(), plan); !errors.Is(err, ErrPlanApprovalRequired) {
		t.Fatalf("manual without approver = %v", err)
	}

	rejecting := PlanApproverFunc(func(context.Context, FeaturePlan) (bool, error) { return false, nil })
	if err := (PlanGate{Mode: config.PlanManual, Approver: rejecting}).Review(context.Background(), plan); !errors.Is(err, ErrPlanRejected) {
		t.Fatalf("rejected = %v", err)
	}

	approving := PlanApproverFunc(func(context.Context, FeaturePlan) (bool, error) { return true, nil })
	if err := (PlanGate{Mode: config.PlanManual, Approver: approving}).Review(context.Background(), plan); err != nil {
		t.Fatalf("approved = %v", err)
	}

	if err := (PlanGate{Mode: config.PlanAuto}).Review(context.Background(), plan); err != nil {
		t.Fatalf("auto = %v", err)
	}

	invalid := plan
	invalid.Tests = nil
	if err := (PlanGate{Mode: config.PlanAuto}).Review(context.Background(), invalid); !errors.Is(err, ErrInvalidPlan) {
		t.Fatalf("auto accepted an invalid plan: %v", err)
	}
}

// TestFeaturePlan_ApprovalSummary verifies the review shows the visible tests,
// files and risks.
func TestFeaturePlan_ApprovalSummary(t *testing.T) {
	plan := validPlan()
	plan.Risks = []string{"touches public API"}
	summary := plan.ApprovalSummary()
	for _, want := range []string{"calc/sub_test.go", "calc/sub.go", "touches public API", "5 files"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}
}

// TestAdjustConflictingTestPaths verifies the harness moves a drafted test off
// an existing path without touching the model's content. Measured live:
// qwen2.5:3b planned the repository's own acceptance file twice, and an
// explicit correction moved the implementation path instead of the test path.
func TestAdjustConflictingTestPaths(t *testing.T) {
	tests := []struct {
		name     string
		existing []string
		path     string
		want     string
		wantRisk bool
	}{
		{name: "no conflict", path: "calc/sub_test.go", want: "calc/sub_test.go"},
		{
			name:     "existing oracle",
			existing: []string{"calc/sub_acceptance_test.go"},
			path:     "calc/sub_acceptance_test.go",
			want:     "calc/sub_acceptance_test_model.go",
			wantRisk: true,
		},
		{
			name:     "model sibling already taken",
			existing: []string{"calc/sub_acceptance_test.go", "calc/sub_acceptance_test_model.go"},
			path:     "calc/sub_acceptance_test.go",
			want:     "calc/sub_acceptance_test_model2.go",
			wantRisk: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, rel := range tt.existing {
				full := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte("package calc\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			plan := FeaturePlan{
				Requirement: "add Sub",
				Files:       []string{"calc/sub.go"},
				Tests:       []TestSpec{{Path: tt.path, Name: "behaviour", Content: "package calc\n"}},
			}
			if err := adjustConflictingTestPaths(&plan, root); err != nil {
				t.Fatalf("adjust: %v", err)
			}
			if got := plan.Tests[0].Path; got != tt.want {
				t.Fatalf("path = %q, want %q", got, tt.want)
			}
			if got := plan.Tests[0].Content; got != "package calc\n" {
				t.Fatalf("content changed: %q", got)
			}
			if hasRisk := len(plan.Risks) > 0; hasRisk != tt.wantRisk {
				t.Fatalf("risks = %v, want risk=%v", plan.Risks, tt.wantRisk)
			}
		})
	}
}

// TestAdjustConflictingTestPathsUpdatesFiles verifies a test path that already
// exists is renamed in plan.Files too. Batch 49504589391 planned
// calc/calc_test.go, the guard renamed the test to calc/calc_test_model.go,
// but Files kept calc/calc_test.go; preloadPlanFiles then put the existing
// TestAdd body in the first prompt and 29/30 runs looped on a no-op edit.
func TestAdjustConflictingTestPathsUpdatesFiles(t *testing.T) {
	root := t.TempDir()
	existing := filepath.Join(root, "calc", "calc_test.go")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte("package calc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := FeaturePlan{
		Requirement: "add Sub",
		Files:       []string{"calc/calc.go", "calc/calc_test.go"},
		Tests:       []TestSpec{{Path: "calc/calc_test.go", Name: "behaviour", Content: "package calc\n"}},
	}
	if err := adjustConflictingTestPaths(&plan, root); err != nil {
		t.Fatalf("adjust: %v", err)
	}
	if got := plan.Tests[0].Path; got != "calc/calc_test_model.go" {
		t.Fatalf("test path = %q, want calc/calc_test_model.go", got)
	}
	for _, file := range plan.Files {
		if stateKey(file) == "calc/calc_test.go" {
			t.Fatalf("Files still lists the pre-adjustment test path: %v", plan.Files)
		}
	}
	dropVisibleTestsFromFiles(&plan)
	for _, file := range plan.Files {
		if stateKey(file) == "calc/calc_test_model.go" {
			t.Fatalf("visible test still in Files after drop: %v", plan.Files)
		}
	}
}

// TestValidateDraftedTestSymbols verifies a drafted test that redeclares an
// existing top-level function in the same package is rejected with a clear
// error instead of an opaque compiler failure.
func TestValidateDraftedTestSymbols(t *testing.T) {
	tests := []struct {
		name     string
		existing map[string]string
		drafted  string
		wantErr  bool
	}{
		{
			name:     "duplicate test function",
			existing: map[string]string{"calc/calc_test.go": "package calc\n\nfunc TestAdd(t *testing.T) {}\n"},
			drafted:  "package calc\n\nfunc TestAdd(t *testing.T) {}\n",
			wantErr:  true,
		},
		{
			name:     "duplicate helper function",
			existing: map[string]string{"calc/calc.go": "package calc\n\nfunc add(a, b int) int { return a + b }\n"},
			drafted:  "package calc\n\nfunc add(a, b int) int { return a + b }\n",
			wantErr:  true,
		},
		{
			name:     "duplicate const",
			existing: map[string]string{"calc/calc.go": "package calc\n\nconst limit = 3\n"},
			drafted:  "package calc\n\nconst limit = 4\n",
			wantErr:  true,
		},
		{
			name:     "duplicate var",
			existing: map[string]string{"calc/calc.go": "package calc\n\nvar errBad = errors.New(\"bad\")\n"},
			drafted:  "package calc\n\nvar errBad = errors.New(\"worse\")\n",
			wantErr:  true,
		},
		{
			name:     "duplicate type",
			existing: map[string]string{"calc/calc.go": "package calc\n\ntype Result struct{ Value int }\n"},
			drafted:  "package calc\n\ntype Result struct{ Value int }\n",
			wantErr:  true,
		},
		{
			name:     "duplicate grouped var",
			existing: map[string]string{"calc/calc.go": "package calc\n\nvar (\n\terrBad = errors.New(\"bad\")\n)\n"},
			drafted:  "package calc\n\nvar (\n\terrBad = errors.New(\"worse\")\n\tlimit  = 3\n)\n",
			wantErr:  true,
		},
		{
			name:     "method on another receiver",
			existing: map[string]string{"calc/calc.go": "package calc\n\nfunc (r Result) add() Result { return r }\n"},
			drafted:  "package calc\n\nfunc (r Other) add() Other { return r }\n",
		},
		{
			name:     "different package",
			existing: map[string]string{"calc/calc_test.go": "package calc\n\nfunc TestAdd(t *testing.T) {}\n"},
			drafted:  "package calc_test\n\nfunc TestAdd(t *testing.T) {}\n",
		},
		{
			name:     "unique function",
			existing: map[string]string{"calc/calc_test.go": "package calc\n\nfunc TestAdd(t *testing.T) {}\n"},
			drafted:  "package calc\n\nfunc TestSub(t *testing.T) {}\n",
		},
		{
			name:    "non-go test",
			drafted: "def test_add():\n    assert True\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range tt.existing {
				full := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			path := "calc/sub_test.go"
			if !strings.HasSuffix(tt.drafted, ".go\n") && !strings.Contains(tt.drafted, "package ") {
				path = "calc/test_sub.py"
			}
			plan := FeaturePlan{
				Requirement: "add Sub",
				Files:       []string{"calc/sub.go"},
				Tests:       []TestSpec{{Path: path, Name: "behaviour", Content: tt.drafted}},
			}
			err := validateDraftedTestSymbols(&plan, root)
			if tt.wantErr && !errors.Is(err, ErrDuplicateTestSymbol) {
				t.Fatalf("error = %v, want ErrDuplicateTestSymbol", err)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
