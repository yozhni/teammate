package agent

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// Plan and budget errors are compared with errors.Is.
var (
	// ErrPlanRejected means the user did not approve the visible plan.
	ErrPlanRejected = errors.New("plan was rejected")
	// ErrPlanApprovalRequired means manual mode had no approver attached.
	ErrPlanApprovalRequired = errors.New("plan approval is required")
	// ErrInvalidPlan means the plan is empty or unsafe.
	ErrInvalidPlan = errors.New("invalid feature plan")
	// ErrBudgetExceeded means the run hit its file, step or time budget.
	ErrBudgetExceeded = errors.New("feature budget exceeded")
)

// TestSpec is one visible acceptance test file the agent will add.
type TestSpec struct {
	// Path is relative to the worktree root.
	Path string `json:"path"`
	// Content is the complete test file body.
	Content string `json:"content,omitempty"`
	// Name identifies the behaviour under test for the plan review.
	Name string `json:"name"`
}

// FeaturePlan is the reviewed artefact between requirement and code.
type FeaturePlan struct {
	// Requirement is the user's request verbatim.
	Requirement string `json:"requirement"`
	// Summary is the approach in the model's words.
	Summary string `json:"summary"`
	// Files are the files the implementation is expected to touch.
	Files []string `json:"files"`
	// Interfaces names the public surface the change adds or modifies.
	Interfaces []string `json:"interfaces,omitempty"`
	// Tests are the visible acceptance tests. At least one is required.
	Tests []TestSpec `json:"tests"`
	// Risks are unresolved concerns shown at review.
	Risks []string `json:"risks,omitempty"`
	// MaxFiles, MaxSteps and BudgetMinutes bound this run.
	MaxFiles      int `json:"max_files"`
	MaxSteps      int `json:"max_steps"`
	BudgetMinutes int `json:"budget_minutes"`
}

// PlanApprover reviews the visible tests and plan before any code is written.
type PlanApprover interface {
	Approve(ctx context.Context, plan FeaturePlan) (bool, error)
}

// PlanApproverFunc adapts a function to PlanApprover.
type PlanApproverFunc func(ctx context.Context, plan FeaturePlan) (bool, error)

// Approve implements PlanApprover.
func (f PlanApproverFunc) Approve(ctx context.Context, plan FeaturePlan) (bool, error) {
	return f(ctx, plan)
}

// PlanGate enforces the configured approval checkpoint.
type PlanGate struct {
	// Mode is config.PlanManual or config.PlanAuto.
	Mode string
	// Approver is required in manual mode.
	Approver PlanApprover
}

// Review validates the plan and, in manual mode, asks for approval.
func (g PlanGate) Review(ctx context.Context, plan FeaturePlan) error {
	if err := plan.Validate(); err != nil {
		return err
	}
	if g.Mode == config.PlanAuto {
		return nil
	}
	if g.Approver == nil {
		return ErrPlanApprovalRequired
	}
	approved, err := g.Approver.Approve(ctx, plan)
	if err != nil {
		return fmt.Errorf("approve plan: %w", err)
	}
	if !approved {
		return ErrPlanRejected
	}
	return nil
}

// Validate rejects an incomplete or unsafe plan before review.
//
//nolint:gocognit,gocyclo // independent validation rules, each a flat guard.
func (p FeaturePlan) Validate() error {
	if strings.TrimSpace(p.Requirement) == "" {
		return fmt.Errorf("%w: requirement is empty", ErrInvalidPlan)
	}
	if len(p.Tests) == 0 {
		return fmt.Errorf("%w: at least one visible test is required", ErrInvalidPlan)
	}
	seen := map[string]bool{}
	for _, test := range p.Tests {
		rel, err := validateAgentPath(test.Path)
		if err != nil || rel == "." || rel == "" {
			return fmt.Errorf("%w: test path %q is invalid", ErrInvalidPlan, test.Path)
		}
		if strings.TrimSpace(test.Name) == "" {
			return fmt.Errorf("%w: test %s has no name", ErrInvalidPlan, test.Path)
		}
		if seen[rel] {
			return fmt.Errorf("%w: test %s is listed twice", ErrInvalidPlan, rel)
		}
		seen[rel] = true
		if strings.TrimSpace(test.Content) == "" {
			return fmt.Errorf("%w: test %s has no content", ErrInvalidPlan, rel)
		}
		if err := validateGoTestContent(rel, test.Content); err != nil {
			return err
		}
	}
	for _, file := range p.Files {
		if _, err := validateAgentPath(file); err != nil {
			return fmt.Errorf("%w: file %q is invalid", ErrInvalidPlan, file)
		}
	}
	if p.MaxFiles <= 0 || p.MaxSteps <= 0 || p.BudgetMinutes <= 0 {
		return fmt.Errorf("%w: budgets must be positive", ErrInvalidPlan)
	}
	if len(p.Files)+len(p.Tests) > p.MaxFiles {
		return fmt.Errorf("%w: %d files and %d visible tests exceed agent.max_files %d",
			ErrBudgetExceeded, len(p.Files), len(p.Tests), p.MaxFiles)
	}
	return nil
}

// validateGoTestContent rejects a drafted Go test file that does not parse.
// The drafted tests are written into the worktree before the baseline run, so a
// file that starts with a function instead of a package clause turns the whole
// package red ("expected 'package', found 'func'") and no implementation edit
// can make it green. Other languages are left to the configured test command.
func validateGoTestContent(path, content string) error {
	if !strings.HasSuffix(path, ".go") {
		return nil
	}
	if _, err := parser.ParseFile(token.NewFileSet(), path, content, parser.AllErrors); err != nil {
		return fmt.Errorf("%w: test %s does not parse: %v", ErrInvalidPlan, path, err)
	}
	return nil
}

// repairMissingPackage prepends the package clause when the model wrote only
// the test body. Run 49519876005 failed both plan attempts with
// "expected 'package', found 'import'" even after the correction prompt; the
// content was otherwise a valid test. The directory base is the package name
// for the calc fixture. The repair is recorded as a risk so the plan review
// still says what the model produced. A body without a testing import is left
// alone: it cannot compile, and prepending a package would hide that from the
// one allowed correction.
func repairMissingPackage(plan *FeaturePlan) {
	for i := range plan.Tests {
		test := &plan.Tests[i]
		if !strings.HasSuffix(test.Path, ".go") {
			continue
		}
		if hasPackageClause(test.Path, test.Content) {
			continue
		}
		// Only repair a body that already imports testing. A bare
		// "func TestX(t *testing.T)" without the import cannot compile, and
		// prepending a package clause would hide that from the retry.
		if !strings.Contains(test.Content, `"testing"`) {
			continue
		}
		pkg := packageNameForTestPath(test.Path)
		test.Content = "package " + pkg + "\n\n" + test.Content
		plan.Risks = append(plan.Risks,
			fmt.Sprintf("test %s had no package clause; prepended package %s", test.Path, pkg))
	}
}

// hasPackageClause reports whether content already starts with a package
// clause. PackageClauseOnly ignores leading comments and blank lines, so a test
// that starts with a comment and then "package calc" is left untouched.
func hasPackageClause(path, content string) bool {
	_, err := parser.ParseFile(token.NewFileSet(), path, content, parser.PackageClauseOnly)
	return err == nil
}

// packageNameForTestPath derives a Go package name from a test path. The
// directory base is the usual package name; a root test uses main.
func packageNameForTestPath(path string) string {
	dir := filepath.Dir(path)
	name := filepath.Base(dir)
	if name == "." || name == string(filepath.Separator) || name == "" {
		return "main"
	}
	var b strings.Builder
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
			b.WriteRune(r)
		case r >= '0' && r <= '9' && i > 0:
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "main"
	}
	return b.String()
}

// maxDraftedTestBytes bounds the test body a plan may put in one reply. The
// plan reply also pays the cold model load inside model_timeout; a 1200-byte
// body plus the JSON envelope fits the 600-token cap and leaves headroom on
// the slowest measured runner.
const maxDraftedTestBytes = 1200

// validateDraftedPlanBounds keeps a model-drafted plan small enough for one
// call. Batch 49447670409 measured the failure: the cold plan wrote several
// test functions (2957 chars, at least TestSub and TestSubZeroOverflowNegative)
// while every warm plan wrote one 211-char TestSub. The token cap and the 5m
// model timeout then truncated the cold reply. One short test function with
// direct assertions is the bound that fits both; the table variant the cold
// model wrote in run 49517834670 shadowed t and did not compile.
func validateDraftedPlanBounds(plan FeaturePlan) error {
	if len(plan.Tests) != 1 {
		return fmt.Errorf("%w: draft exactly one test file, got %d", ErrInvalidPlan, len(plan.Tests))
	}
	test := plan.Tests[0]
	if len(test.Content) > maxDraftedTestBytes {
		return fmt.Errorf("%w: test %s is %d bytes; keep it under %d",
			ErrInvalidPlan, test.Path, len(test.Content), maxDraftedTestBytes)
	}
	if !strings.HasSuffix(test.Path, ".go") {
		return nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), test.Path, test.Content, parser.AllErrors)
	if err != nil {
		return fmt.Errorf("%w: test %s does not parse: %v", ErrInvalidPlan, test.Path, err)
	}
	functions := 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
			functions++
		}
	}
	if functions != 1 {
		return fmt.Errorf("%w: test %s has %d test functions; write exactly one function",
			ErrInvalidPlan, test.Path, functions)
	}
	return validateTestDoesNotShadowT(test.Path, file)
}

// validateTestDoesNotShadowT rejects a drafted Go test that assigns to its
// testing.T parameter. The cold model wrote `t := tc.a - tc.b` inside a table
// (run 49517834670); the file parsed but did not compile, so the baseline
// failed and the model could not edit the oracle. A direct-assertion test
// keeps t as the *testing.T.
func validateTestDoesNotShadowT(path string, file *ast.File) error {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Body == nil {
			continue
		}
		for _, param := range fn.Type.Params.List {
			for _, name := range param.Names {
				if name.Name == "t" && assignsIdent(fn.Body, "t") {
					return fmt.Errorf("%w: test %s assigns to t; keep the testing.T parameter", ErrInvalidPlan, path)
				}
			}
		}
	}
	return nil
}

// assignsIdent reports whether body contains an assignment or short variable
// declaration whose left side is the identifier name.
func assignsIdent(body *ast.BlockStmt, name string) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if found {
			return false
		}
		assign, ok := node.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, lhs := range assign.Lhs {
			if id, ok := lhs.(*ast.Ident); ok && id.Name == name {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// Budget returns the plan's wall-clock budget.
func (p FeaturePlan) Budget() time.Duration {
	return time.Duration(p.BudgetMinutes) * time.Minute
}

// ApprovalSummary is the exact text shown for manual approval: the visible
// tests and the plan, with no hidden additions.
func (p FeaturePlan) ApprovalSummary() string {
	var sb strings.Builder
	sb.WriteString("Requirement: ")
	sb.WriteString(strings.TrimSpace(p.Requirement))
	sb.WriteString("\n\nPlan: ")
	sb.WriteString(strings.TrimSpace(p.Summary))
	sb.WriteString("\n\nVisible acceptance tests:\n")
	for _, test := range p.Tests {
		fmt.Fprintf(&sb, "- %s (%s)\n", test.Path, test.Name)
	}
	if len(p.Files) > 0 {
		sb.WriteString("\nExpected files:\n")
		for _, file := range p.Files {
			fmt.Fprintf(&sb, "- %s\n", file)
		}
	}
	if len(p.Risks) > 0 {
		sb.WriteString("\nRisks:\n")
		for _, risk := range p.Risks {
			fmt.Fprintf(&sb, "- %s\n", risk)
		}
	}
	fmt.Fprintf(&sb, "\nBudget: %d files, %d steps, %d minutes\n", p.MaxFiles, p.MaxSteps, p.BudgetMinutes)
	return sb.String()
}

// Slugify derives a valid branch slug from a requirement. It lowercases,
// keeps letters, digits and dashes, collapses the rest and caps the length.
func Slugify(requirement string) string {
	var sb strings.Builder
	lastDash := false
	for _, ru := range strings.ToLower(requirement) {
		switch {
		case ru >= 'a' && ru <= 'z', ru >= '0' && ru <= '9':
			sb.WriteRune(ru)
			lastDash = false
		default:
			if !lastDash && sb.Len() > 0 {
				sb.WriteByte('-')
				lastDash = true
			}
		}
		if sb.Len() >= 40 {
			break
		}
	}
	slug := strings.Trim(sb.String(), "-")
	if slug == "" {
		return "feature"
	}
	return slug
}

// Feature action kinds.
const (
	// ActionEdit writes one file.
	ActionEdit = "edit"
	// ActionRead returns one file's content and hash.
	ActionRead = "read"
	// ActionTest runs the configured test command.
	ActionTest = "test"
	// ActionDone ends implementation; the harness still runs the tests.
	ActionDone = "done"
)

// FileRead is one file returned after a read action.
type FileRead struct {
	// Path is relative to the worktree root.
	Path string `json:"path"`
	// Content is the file body, capped for the prompt.
	Content string `json:"content"`
	// Hash is the hash of the full file, used for a later edit.
	Hash string `json:"hash"`
	// Truncated reports that Content was capped.
	Truncated bool `json:"truncated,omitempty"`
}

// FeatureAction is one model decision inside the implementation loop.
type FeatureAction struct {
	// Kind is "read", "edit", "test" or "done".
	Kind string `json:"kind"`
	// Path is set for a read action.
	Path string `json:"path,omitempty"`
	// Edit is set for "edit".
	Edit *EditRequest `json:"edit,omitempty"`
	// Patch is set for an edit expressed as a unified diff.
	Patch *PatchRequest `json:"patch,omitempty"`
	// Claim is the model's stated outcome for "done"; it is never trusted.
	Claim string `json:"claim,omitempty"`
}

// FeatureModel is the single model used for planning and implementation.
type FeatureModel interface {
	// Plan drafts the visible tests and the plan from the requirement.
	Plan(ctx context.Context, requirement string, files []string) (FeaturePlan, error)
	// Next chooses the next action from the observed state.
	Next(ctx context.Context, state FeatureState) (FeatureAction, error)
}

// FeatureState is the measured context handed back to the model.
type FeatureState struct {
	Requirement string            `json:"requirement"`
	Plan        FeaturePlan       `json:"plan"`
	Edits       []EditResult      `json:"edits"`
	LastTest    *TestResult       `json:"last_test,omitempty"`
	Step        int               `json:"step"`
	MaxSteps    int               `json:"max_steps"`
	Files       []string          `json:"files"`
	Hashes      map[string]string `json:"hashes,omitempty"`
	Reads       []FileRead        `json:"reads,omitempty"`
	// LastError is the corrective message from the previous action. Recoverable
	// mistakes (missing read, stale hash, wrong create flag) are returned to the
	// model instead of ending the run; safety violations are fatal.
	LastError string `json:"last_error,omitempty"`
}

// maxPathAdjustments bounds how many alternative names the harness tries for
// one drafted test file.
const maxPathAdjustments = 20

// adjustConflictingTestPaths keeps a drafted test's content but moves it off an
// existing path. The repository's own tests are the oracle and must never be
// overwritten. The model cannot reliably avoid a path it has been shown:
// measured on qwen2.5:3b, it planned "calc/sub_acceptance_test.go" on two
// attempts with that file in the listing, and an explicit correction moved the
// implementation path instead. The path is bookkeeping, so the harness owns it;
// the content stays the model's.
func adjustConflictingTestPaths(plan *FeaturePlan, root string) error {
	if len(plan.Tests) == 0 {
		return nil
	}
	guard, err := NewEditGuard(root, config.EditsAllow, 0)
	if err != nil {
		return err
	}
	used := make(map[string]bool, len(plan.Tests))
	for i := range plan.Tests {
		spec := &plan.Tests[i]
		rel, _, err := guard.Resolve(spec.Path)
		if err != nil {
			return err
		}
		if used[rel] {
			return fmt.Errorf("%w: duplicate drafted test path %s", ErrInvalidPlan, rel)
		}
		used[rel] = true
		taken, err := pathTaken(guard, rel)
		if err != nil {
			return err
		}
		if !taken {
			continue
		}
		free, err := freeTestPath(guard, rel, used)
		if err != nil {
			return err
		}
		spec.Path = free
		used[free] = true
		// The model may have listed the test in Files as well. Rename that
		// entry too, so dropVisibleTestsFromFiles can still remove it.
		renamePlanFile(plan, rel, free)
		plan.Risks = append(plan.Risks,
			fmt.Sprintf("test path %s already existed; visible test written to %s", rel, free))
	}
	return nil
}

// renamePlanFile replaces a Files entry that matched a test path before
// adjustConflictingTestPaths renamed the test. Batch 49504589391 planned
// calc/calc_test.go, renamed the test to calc/calc_test_model.go, and left
// calc/calc_test.go in Files; preloadPlanFiles then put the existing TestAdd
// body in the first prompt and 29/30 runs looped on a no-op edit.
func renamePlanFile(plan *FeaturePlan, from, to string) {
	for i, file := range plan.Files {
		if stateKey(file) == stateKey(from) {
			plan.Files[i] = to
		}
	}
}

// pathTaken reports whether rel already exists in the worktree.
func pathTaken(guard *EditGuard, rel string) (bool, error) {
	resolved, full, err := guard.Resolve(rel)
	if err != nil {
		return false, err
	}
	_, _, existed, err := guard.ReadCurrent(resolved, full)
	if err != nil {
		return false, err
	}
	return existed, nil
}

// freeTestPath returns the first free sibling of rel with a "_model" marker
// before the extension, so it keeps the file's test suffix.
func freeTestPath(guard *EditGuard, rel string, used map[string]bool) (string, error) {
	dir := filepath.Dir(rel)
	base := filepath.Base(rel)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i <= maxPathAdjustments; i++ {
		name := stem + "_model" + ext
		if i > 1 {
			name = fmt.Sprintf("%s_model%d%s", stem, i, ext)
		}
		candidate := name
		if dir != "." {
			candidate = filepath.ToSlash(filepath.Join(dir, name))
		}
		if used[candidate] {
			continue
		}
		taken, err := pathTaken(guard, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%w: no free test path for %s", ErrInvalidPlan, rel)
}

// Patterns for one-line top-level declarations. Grouped declarations are
// handled by goDeclaredNames.
var (
	goFuncPattern  = regexp.MustCompile(`(?m)^func\s+([A-Za-z_][A-Za-z0-9_]*)\s*[\[(]`)
	goTypePattern  = regexp.MustCompile(`(?m)^type\s+([A-Za-z_][A-Za-z0-9_]*)`)
	goValuePattern = regexp.MustCompile(`(?m)^(?:var|const)\s+([A-Za-z_][A-Za-z0-9_]*)`)
)

// goPackagePattern matches the package clause.
var goPackagePattern = regexp.MustCompile(`(?m)^package\s+([A-Za-z_][A-Za-z0-9_]*)`)

// goBlockKinds are the declaration keywords that can open a parenthesised
// group.
var goBlockKinds = []string{"var", "const", "type"}

// validateDraftedTestSymbols rejects a drafted test that redeclares a
// top-level function, type, var or const already present in the same package.
// Methods are not compared: the same method name on another receiver is legal.
// Measured risk: when a drafted test is moved off an existing path, its symbol
// can still collide with the file that stayed, and the package then fails to
// compile with an opaque error. Go is checked; other languages are left to the
// test command.
func validateDraftedTestSymbols(plan *FeaturePlan, root string) error {
	declared := make(map[string]map[string]string) // "dir/pkg" -> symbol -> path
	for i := range plan.Tests {
		spec := &plan.Tests[i]
		if !strings.HasSuffix(spec.Path, ".go") {
			continue
		}
		pkg, symbols := goSymbols([]byte(spec.Content))
		if pkg == "" {
			continue
		}
		dir := filepath.Dir(spec.Path)
		key := dir + "\x00" + pkg
		if declared[key] == nil {
			existing, err := existingPackageSymbols(root, dir, pkg)
			if err != nil {
				return err
			}
			declared[key] = existing
		}
		for _, symbol := range symbols {
			if owner, ok := declared[key][symbol]; ok {
				return fmt.Errorf("%w: %s declares %s, already defined in %s",
					ErrDuplicateTestSymbol, spec.Path, symbol, owner)
			}
			declared[key][symbol] = spec.Path
		}
	}
	return nil
}

// existingPackageSymbols returns the top-level names already defined in dir
// for the given Go package.
func existingPackageSymbols(root, dir, pkg string) (map[string]string, error) {
	symbols := map[string]string{}
	full := filepath.Join(root, filepath.FromSlash(dir))
	entries, err := os.ReadDir(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return symbols, nil
		}
		return nil, fmt.Errorf("read package directory %s: %w", dir, err)
	}
	for _, entry := range entries {
		if err := collectPackageSymbols(full, dir, pkg, entry, symbols); err != nil {
			return nil, err
		}
	}
	return symbols, nil
}

// collectPackageSymbols adds one file's top-level names to symbols when it
// belongs to pkg.
func collectPackageSymbols(full, dir, pkg string, entry fs.DirEntry, symbols map[string]string) error {
	if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
		return nil
	}
	info, err := entry.Info()
	if err != nil {
		return err
	}
	if info.Size() > maxEditFileSize {
		return nil
	}
	content, err := os.ReadFile(filepath.Join(full, entry.Name()))
	if err != nil {
		return err
	}
	filePkg, names := goSymbols(content)
	if filePkg != pkg {
		return nil
	}
	rel := filepath.ToSlash(filepath.Join(dir, entry.Name()))
	for _, name := range names {
		symbols[name] = rel
	}
	return nil
}

// goSymbols returns the package clause and top-level names of a Go source
// file: functions, types, vars and consts, including grouped declarations.
// Methods are excluded on purpose because the scanner does not track receivers
// and a same-named method on another type is legal. It is a lexical scan, not a
// full parse: enough to catch a redeclaration before the compiler does.
func goSymbols(content []byte) (string, []string) {
	pkgMatch := goPackagePattern.FindSubmatch(content)
	if pkgMatch == nil {
		return "", nil
	}
	return string(pkgMatch[1]), goDeclaredNames(string(content))
}

// goDeclaredNames returns the top-level identifiers declared in source.
func goDeclaredNames(source string) []string {
	scanner := &goSymbolScanner{names: make([]string, 0, 8)}
	for _, line := range strings.Split(source, "\n") {
		scanner.scan(line)
	}
	return scanner.names
}

// goSymbolScanner accumulates top-level names while walking source lines.
type goSymbolScanner struct {
	names []string
	block string
	depth int
}

// scan consumes one source line.
func (s *goSymbolScanner) scan(line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "//") {
		return
	}
	if s.block != "" {
		s.scanBlockLine(trimmed)
		return
	}
	if opensBlock(trimmed) {
		s.block = strings.Fields(trimmed)[0]
		return
	}
	if name := topLevelName(line); name != "" {
		s.names = append(s.names, name)
	}
}

// scanBlockLine consumes one line of a grouped var, const or type declaration;
// it ignores indented fields and methods inside a braced type body.
func (s *goSymbolScanner) scanBlockLine(trimmed string) {
	if s.depth > 0 {
		s.depth += strings.Count(trimmed, "{") - strings.Count(trimmed, "}")
		return
	}
	if trimmed == ")" {
		s.block = ""
		return
	}
	if name := leadingIdentifier(trimmed); name != "" {
		s.names = append(s.names, name)
		s.depth += strings.Count(trimmed, "{") - strings.Count(trimmed, "}")
	}
}

// opensBlock reports whether a line starts a grouped var, const or type
// declaration.
func opensBlock(line string) bool {
	fields := strings.Fields(line)
	if len(fields) != 2 || fields[1] != "(" {
		return false
	}
	for _, kind := range goBlockKinds {
		if fields[0] == kind {
			return true
		}
	}
	return false
}

// topLevelName returns the declared name of a one-line top-level declaration.
func topLevelName(line string) string {
	for _, pattern := range []*regexp.Regexp{goFuncPattern, goTypePattern, goValuePattern} {
		if match := pattern.FindStringSubmatch(line); match != nil {
			return match[1]
		}
	}
	return ""
}

// leadingIdentifier returns the first identifier on a trimmed line.
func leadingIdentifier(line string) string {
	end := 0
	for end < len(line) {
		c := line[end]
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			end > 0 && c >= '0' && c <= '9' {
			end++
			continue
		}
		break
	}
	return line[:end]
}
