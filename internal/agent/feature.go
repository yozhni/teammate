package agent

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/yozhni/teammate/internal/config"
)

// Feature-delivery errors are compared with errors.Is. A red suite is an
// expected outcome, but it is still a failed delivery.
var (
	// ErrFeatureRed means the final measured test run failed.
	ErrFeatureRed = errors.New("feature tests are red")
	// ErrBaselineGreen means the visible acceptance tests already pass on the
	// base, so they do not demonstrate the feature.
	ErrBaselineGreen = errors.New("acceptance tests pass on the base")
	// ErrTestPathExists means a drafted test would overwrite an existing file.
	// The existing suite is the hard oracle and must not be replaced.
	ErrTestPathExists = errors.New("visible test path already exists")
	// ErrInvalidAction means the model returned an unknown action.
	ErrInvalidAction = errors.New("invalid feature action")
	// ErrDuplicateTestSymbol means a drafted test redeclares a top-level
	// function, type, var or const that already exists in the same package, so
	// the package would not compile. Methods are not compared: the same method
	// name on another receiver is legal. The run fails safe either way; this
	// makes the reason clear.
	ErrDuplicateTestSymbol = errors.New("drafted test redeclares an existing symbol")
	// ErrRefusalLoop means the model repeated the same refused action and made
	// no progress. The 3B model was measured looping on one refusal 8-11 times;
	// aborting is cheaper than letting it spend the whole step budget.
	ErrRefusalLoop = errors.New("model repeated the same refused action")
)

// Feature event types emitted to the CLI and extension.
const (
	// EventWorktree reports the created branch and worktree.
	EventWorktree = "worktree"
	// EventPlan reports the visible plan.
	EventPlan = "plan"
	// EventBaseline reports the red test run on the base.
	EventBaseline = "baseline"
	// EventModel reports one model call's wall time and outcome. It exists so a
	// slow run can be diagnosed: one live run spent 683s generating 68 tokens
	// (0.10 tok/s) and the batch log alone could not say which call it was.
	EventModel = "model"
	// EventEdit reports one applied file write.
	EventEdit = "edit"
	// EventRefused reports a recoverable model action the harness refused.
	EventRefused = "refused"
	// EventTest reports one measured test run.
	EventTest = "test"
	// EventCommit reports a commit.
	EventCommit = "commit"
	// EventPush reports a push or a push failure.
	EventPush = "push"
)

// FeatureEvent is one observed step, used for NDJSON and the extension UI.
type FeatureEvent struct {
	Type string `json:"type"`
	Time string `json:"time"`
	Data any    `json:"data,omitempty"`
}

// emitFeatureEvent sends one event when an observer is attached.
func emitFeatureEvent(opts FeatureOptions, eventType string, data any) {
	if opts.Observer == nil {
		return
	}
	opts.Observer(FeatureEvent{Type: eventType, Time: time.Now().UTC().Format(time.RFC3339Nano), Data: data})
}

// ModelCall is one model request's measured wall time.
type ModelCall struct {
	// Stage is "plan" or "next".
	Stage string `json:"stage"`
	// Duration is the measured wall time of the call.
	Duration time.Duration `json:"duration"`
	// Err is empty on success.
	Err string `json:"err,omitempty"`
}

// FeatureOptions configures one end-to-end feature run.
type FeatureOptions struct {
	// RepoRoot is the user's project root.
	RepoRoot string
	// Requirement is the request verbatim.
	Requirement string
	// Slug names the feature branch.
	Slug string
	// BaseDir holds the worktree; empty uses a temporary directory.
	BaseDir string
	// Config is the validated agent configuration.
	Config config.AgentConfig
	// Model is the single model used for planning and implementation.
	Model FeatureModel
	// Approver reviews the visible plan in manual mode.
	Approver PlanApprover
	// AllowEdits is the explicit write consent (--allow-edits or --yes).
	AllowEdits bool
	// Observer receives progress events; nil disables them.
	Observer func(FeatureEvent)
}

// RunFeature carries one requirement through plan, visible tests, worktree
// edits, the test loop, report and delivery. The returned report is populated
// even when the run fails.
//
//nolint:gocognit,gocyclo,funlen // the pipeline stages are sequential and each is delegated.
func RunFeature(ctx context.Context, opts FeatureOptions) (report *FeatureReport, err error) {
	cfg := opts.Config
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.Requirement) == "" {
		return nil, fmt.Errorf("%w: requirement is empty", ErrInvalidPlan)
	}
	if opts.Model == nil {
		return nil, fmt.Errorf("feature model is nil")
	}
	if err := checkFeaturePermission(cfg, opts.AllowEdits); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.TestCommand) == "" {
		return &FeatureReport{
			Requirement: opts.Requirement,
			Status:      StatusUnverified,
		}, ErrTestNotConfigured
	}

	start := time.Now()
	report = &FeatureReport{Requirement: opts.Requirement}
	var worktree *Worktree
	committed := false
	worktree, err = CreateWorktree(WorktreeOptions{
		RepoRoot:     opts.RepoRoot,
		BaseDir:      opts.BaseDir,
		Slug:         opts.Slug,
		Dependencies: DetectDependencies(opts.RepoRoot),
	})
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}
	// One cleanup policy for every exit: a failed run removes its worktree and
	// branch so the slug can be retried. Red runs are kept for inspection and
	// green or committed runs are the delivery artefact.
	defer func() {
		if worktree == nil || committed {
			return
		}
		if report.Status == StatusRed || report.Status == StatusGreen {
			return
		}
		if removeErr := worktree.Remove(); removeErr != nil {
			err = errors.Join(err, removeErr)
		}
	}()
	report.Branch = worktree.Branch
	report.Worktree = worktree.Path
	emitFeatureEvent(opts, EventWorktree, map[string]string{"branch": worktree.Branch, "path": worktree.Path})

	plan, err := draftPlan(ctx, opts, worktree.Path)
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}
	report.Plan = &plan
	report.Risks = append([]string(nil), plan.Risks...)
	emitFeatureEvent(opts, EventPlan, plan)

	gate := PlanGate{Mode: cfg.EffectivePlan(), Approver: opts.Approver}
	if err := gate.Review(ctx, plan); err != nil {
		report.Status = StatusRejected
		report.Duration = time.Since(start)
		return report, err
	}

	applier, _, err := newFeatureApplier(worktree.Path)
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}

	changed, err := writePlanTests(applier, plan)
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}
	applyChanges(report, changed)
	report.Tests = testPaths(plan)

	// Snapshot after the drafted tests exist: they are part of the oracle the
	// run is graded against, not scratch files the model may rewrite.
	baseTests, err := SnapshotTestHashes(worktree.Path)
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}

	budgetCtx, cancel := context.WithTimeout(ctx, plan.Budget())
	defer cancel()

	runner, err := NewTestRunner(TestRunnerConfig{
		Root:               worktree.Path,
		Command:            cfg.TestCommand,
		Timeout:            timeoutOrDefault(cfg),
		Sandbox:            cfg.EffectiveSandbox(),
		SandboxImage:       cfg.SandboxImage,
		SandboxModuleCache: cfg.SandboxModuleCache,
	})
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}

	baseline, err := runner.Run(budgetCtx)
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}
	recordTest(report, baseline)
	emitFeatureEvent(opts, EventBaseline, baseline)
	if baseline.Passed() {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, ErrBaselineGreen
	}

	claim, err := implement(budgetCtx, opts, plan, applier, runner, report, baseTests)
	report.ModelClaim = claim
	if err != nil {
		if report.Status == "" {
			report.Status = StatusFailed
		}
		report.Duration = time.Since(start)
		return report, err
	}

	final, err := runner.Run(budgetCtx)
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}
	recordTest(report, final)
	emitFeatureEvent(opts, EventTest, final)

	ops, err := NewGitOps(worktree.Path, cfg.Git.Remote)
	if err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}
	if stat, statErr := ops.DiffStat(); statErr == nil {
		report.DiffStat = stat
	}

	if !final.Passed() {
		report.Status = StatusRed
		report.Duration = time.Since(start)
		return report, ErrFeatureRed
	}
	if err := VerifyTestHashes(worktree.Path, baseTests); err != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, err
	}
	report.Status = StatusGreen
	deliverErr := deliver(ops, cfg, report, opts)
	committed = report.Commit != nil
	if deliverErr != nil {
		report.Status = StatusFailed
		report.Duration = time.Since(start)
		return report, deliverErr
	}
	report.Duration = time.Since(start)
	return report, nil
}

// checkFeaturePermission applies the tri-state edit policy. A deny config
// cannot be overridden by a flag.
func checkFeaturePermission(cfg config.AgentConfig, allowEdits bool) error {
	switch cfg.EffectiveEdits() {
	case config.EditsDeny:
		return fmt.Errorf("%w: agent.edits is deny", ErrEditsDenied)
	case config.EditsAllow:
		return nil
	case config.EditsAsk:
		if !allowEdits {
			return fmt.Errorf("%w: pass --allow-edits or --yes", ErrEditsDenied)
		}
		return nil
	default:
		return fmt.Errorf("unknown edit permission %q", cfg.EffectiveEdits())
	}
}

// draftPlan asks the model for the visible tests and plan from a bounded list
// of project files.
func draftPlan(ctx context.Context, opts FeatureOptions, worktree string) (FeaturePlan, error) {
	files, err := listProjectFiles(worktree, 200)
	if err != nil {
		return FeaturePlan{}, err
	}
	planStart := time.Now()
	plan, err := opts.Model.Plan(ctx, opts.Requirement, files)
	emitFeatureEvent(opts, EventModel, ModelCall{Stage: "plan", Duration: time.Since(planStart), Err: errText(err)})
	if err != nil {
		return FeaturePlan{}, fmt.Errorf("draft plan: %w", err)
	}
	plan.Requirement = opts.Requirement
	if plan.Summary == "" {
		return FeaturePlan{}, fmt.Errorf("%w: plan summary is empty", ErrInvalidPlan)
	}
	if err := plan.Validate(); err != nil {
		return FeaturePlan{}, err
	}
	if err := adjustConflictingTestPaths(&plan, worktree); err != nil {
		return FeaturePlan{}, err
	}
	dropVisibleTestsFromFiles(&plan)
	if err := validateDraftedTestSymbols(&plan, worktree); err != nil {
		return FeaturePlan{}, err
	}
	return plan, nil
}

// dropVisibleTestsFromFiles removes every visible acceptance test from the
// plan's implementation files. The harness writes those tests itself, so a test
// path in Files only makes the prompt treat the oracle as code to implement.
// Measured on qwen2.5:3b: 29/30 CI plans listed calc/calc_test_sub.go, the
// preload put its body in the first prompt, and the model wrote TestSub into
// calc/sub.go three times until the refusal bound stopped the run. The removal
// is recorded as a risk so the reviewed plan still explains itself.
func dropVisibleTestsFromFiles(plan *FeaturePlan) {
	if len(plan.Files) == 0 || len(plan.Tests) == 0 {
		return
	}
	tests := make(map[string]bool, len(plan.Tests))
	for _, test := range plan.Tests {
		tests[stateKey(test.Path)] = true
	}
	kept := plan.Files[:0]
	var removed []string
	for _, file := range plan.Files {
		if tests[stateKey(file)] {
			removed = append(removed, file)
			continue
		}
		kept = append(kept, file)
	}
	plan.Files = kept
	if len(removed) > 0 {
		plan.Risks = append(plan.Risks,
			fmt.Sprintf("visible test %s was listed as an implementation file; the harness writes it and the model does not", strings.Join(removed, ", ")))
	}
}

// newFeatureApplier builds the guard and snapshot store for a worktree that
// has already passed the permission check.
func newFeatureApplier(worktree string) (*EditApplier, *SnapshotStore, error) {
	guard, err := NewEditGuard(worktree, config.EditsAllow, 0)
	if err != nil {
		return nil, nil, err
	}
	snapshots, err := NewSnapshotStore(worktree)
	if err != nil {
		return nil, nil, err
	}
	applier, err := NewEditApplier(guard, snapshots)
	if err != nil {
		return nil, nil, err
	}
	return applier, snapshots, nil
}

// writePlanTests writes every visible test file and returns the applied edits.
// A drafted test may only create a new file: overwriting the project's
// existing tests would replace the hard oracle the run is graded against.
func writePlanTests(applier *EditApplier, plan FeaturePlan) ([]EditResult, error) {
	results := make([]EditResult, 0, len(plan.Tests))
	for _, spec := range plan.Tests {
		rel, full, err := applier.guard.Resolve(spec.Path)
		if err != nil {
			return results, err
		}
		if _, _, existed, err := applier.guard.ReadCurrent(rel, full); err != nil {
			return results, err
		} else if existed {
			return results, fmt.Errorf("%w: %s", ErrTestPathExists, rel)
		}
		req := EditRequest{Path: rel, Content: []byte(spec.Content), Create: true}
		result, err := applier.Apply(req)
		if err != nil {
			return results, fmt.Errorf("write visible test %s: %w", spec.Path, err)
		}
		results = append(results, result)
	}
	return results, nil
}

// maxIdenticalRefusals is the number of consecutive identical refusals after
// which the run aborts with ErrRefusalLoop. Measured: the 3B model repeated one
// refusal 8 and 11 times and spent the whole step budget on it.
const maxIdenticalRefusals = 3

// maxTotalRefusals bounds refusals that differ from each other. Without it,
// alternating two mistakes would be free now that a refusal spends no step.
const maxTotalRefusals = 9

// refusalTracker counts refused actions so they do not consume the step budget
// without bound.
type refusalTracker struct {
	identical int
	total     int
	last      string
}

// record counts one refusal and returns ErrRefusalLoop or ErrBudgetExceeded
// when the run must stop.
func (r *refusalTracker) record(message string) error {
	r.total++
	if message == r.last {
		r.identical++
	} else {
		r.identical = 1
		r.last = message
	}
	if r.identical >= maxIdenticalRefusals {
		return fmt.Errorf("%w: %d identical refusals: %s", ErrRefusalLoop, r.identical, message)
	}
	if r.total > maxTotalRefusals {
		return fmt.Errorf("%w: %d refusals without progress", ErrBudgetExceeded, r.total)
	}
	return nil
}

// reset clears the consecutive run after the model makes progress.
func (r *refusalTracker) reset() {
	r.identical = 0
	r.last = ""
}

// stepResult is the outcome of one model action inside the loop.
type stepResult struct {
	claim      string
	done       bool
	progressed bool
}

// implement runs the edit/test loop until the model says done, the budget is
// exhausted or the context ends. A successful return does not mean green: the
// caller always runs the final test itself.
//
// A refused action is fed back to the model but does not consume a step, so a
// model that keeps repeating one mistake cannot exhaust the budget without
// making a decision. Refusals are bounded by maxIdenticalRefusals and
// maxTotalRefusals instead.
func implement(ctx context.Context, opts FeatureOptions, plan FeaturePlan,
	applier *EditApplier, runner *TestRunner, report *FeatureReport,
	baseTests map[string]string) (string, error) {
	state := FeatureState{
		Requirement: opts.Requirement,
		Plan:        plan,
		MaxSteps:    plan.MaxSteps,
		Files:       testPaths(plan),
		Hashes:      map[string]string{},
	}
	changed := map[string]bool{}
	for _, test := range plan.Tests {
		changed[test.Path] = true
	}
	for _, file := range report.Files {
		state.Hashes[file.Path] = file.Hash
	}
	preloadPlanFiles(applier.guard, plan, &state)

	steps := 0
	refusals := &refusalTracker{}
	// Refusals do not spend a step, but refusalTracker bounds them, so this
	// loop cannot spin without either making progress or returning.
	for steps < plan.MaxSteps {
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("%w: %w", ErrBudgetExceeded, err)
		}
		state.Step = steps
		action, err := nextAction(ctx, opts, state)
		if err != nil {
			return "", err
		}
		result, err := applyStep(ctx, opts, plan, applier, runner, report, baseTests, &state, action, changed, refusals)
		if err != nil {
			return "", err
		}
		if result.done {
			return result.claim, nil
		}
		if result.progressed {
			steps++
			refusals.reset()
		}
	}
	return "", fmt.Errorf("%w: %d steps used without done", ErrBudgetExceeded, plan.MaxSteps)
}

// nextAction asks the model for one action and records its wall time.
func nextAction(ctx context.Context, opts FeatureOptions, state FeatureState) (FeatureAction, error) {
	callStart := time.Now()
	action, err := opts.Model.Next(ctx, state)
	emitFeatureEvent(opts, EventModel, ModelCall{Stage: "next", Duration: time.Since(callStart), Err: errText(err)})
	if err != nil {
		return FeatureAction{}, fmt.Errorf("model action at step %d: %w", state.Step, err)
	}
	return action, nil
}

// applyStep executes one action and reports whether it spent a step.
func applyStep(ctx context.Context, opts FeatureOptions, plan FeaturePlan,
	applier *EditApplier, runner *TestRunner, report *FeatureReport,
	baseTests map[string]string, state *FeatureState, action FeatureAction,
	changed map[string]bool, refusals *refusalTracker) (stepResult, error) {
	switch action.Kind {
	case ActionDone:
		return stepResult{claim: action.Claim, done: true}, nil
	case ActionEdit:
		outcome, err := applyModelEdit(ctx, opts, plan, applier, runner, report, baseTests, state, action, changed, refusals)
		return outcome, err
	case ActionRead:
		return readStep(opts, applier, state, action, refusals)
	case ActionTest:
		_, err := runMeasuredTest(ctx, opts, runner, report, state)
		return stepResult{progressed: err == nil}, err
	default:
		fatal := recordRefusal(opts, state, refusals, fmt.Sprintf("%v: %q", ErrInvalidAction, action.Kind))
		return stepResult{}, fatal
	}
}

// readStep reads one file for the model and reports a refusal when it fails.
func readStep(opts FeatureOptions, applier *EditApplier, state *FeatureState,
	action FeatureAction, refusals *refusalTracker) (stepResult, error) {
	read, err := readFileForModel(applier.guard, action.Path)
	if err != nil {
		if fatal := refuseAction(opts, state, refusals, err); fatal != nil {
			return stepResult{}, fatal
		}
		return stepResult{}, nil
	}
	state.LastError = ""
	state.Reads = append(state.Reads, read)
	state.Hashes[read.Path] = read.Hash
	state.Files = appendNew(state.Files, read.Path)
	return stepResult{progressed: true}, nil
}

// applyModelEdit prepares and applies one edit, then measures the suite. It
// returns done with a claim when the edit turned the suite green.
func applyModelEdit(ctx context.Context, opts FeatureOptions, plan FeaturePlan,
	applier *EditApplier, runner *TestRunner, report *FeatureReport,
	baseTests map[string]string, state *FeatureState, action FeatureAction,
	changed map[string]bool, refusals *refusalTracker) (stepResult, error) {
	// The visible tests are the oracle: the model may not rewrite the
	// acceptance test it is graded against. Refuse before the write, so the
	// file on disk is untouched and the refusal is fed back to the model.
	if path := editedPath(action); path != "" && isPlanTestPath(plan, path) {
		return stepResult{}, recordRefusal(opts, state, refusals,
			fmt.Sprintf("%v: %s is a visible acceptance test and cannot be edited", ErrTestModified, path))
	}
	action, err := prepareAction(applier.guard, action, *state)
	if err != nil {
		return stepResult{}, refuseAction(opts, state, refusals, err)
	}
	result, err := applyAction(applier, action)
	if err != nil {
		return stepResult{}, refuseAction(opts, state, refusals, err)
	}
	state.LastError = ""
	if previous, ok := state.Hashes[result.Path]; ok && previous == result.Hash {
		return stepResult{}, recordRefusal(opts, state, refusals,
			fmt.Sprintf("edit did not change %s; use the last test output to make a different change", result.Path))
	}
	recordEdit(report, result)
	emitFeatureEvent(opts, EventEdit, result)
	changed[result.Path] = true
	state.Edits = append(state.Edits, result)
	state.Hashes[result.Path] = result.Hash
	state.Files = appendNew(state.Files, result.Path)
	if len(changed) > plan.MaxFiles {
		return stepResult{}, fmt.Errorf("%w: more than %d files edited", ErrBudgetExceeded, plan.MaxFiles)
	}
	// Verify the oracle on the step that changed it, not only at the end:
	// otherwise the model is measured against a tampered suite mid-run.
	if err := VerifyTestHashes(applier.guard.root, baseTests); err != nil {
		return stepResult{}, err
	}
	test, err := runMeasuredTest(ctx, opts, runner, report, state)
	if err != nil {
		return stepResult{}, err
	}
	if test.Passed() {
		return stepResult{claim: "auto-test green after edit", done: true, progressed: true}, nil
	}
	return stepResult{progressed: true}, nil
}

// refuseAction reports a recoverable refusal and returns a fatal error
// unchanged. A refused action is fed back to the model in the next prompt.
func refuseAction(opts FeatureOptions, state *FeatureState, refusals *refusalTracker, err error) error {
	if isFatalActionError(err) {
		return err
	}
	return recordRefusal(opts, state, refusals, err.Error())
}

// recordRefusal feeds one refusal back to the model. It returns ErrRefusalLoop
// or ErrBudgetExceeded when the refusal bound is reached.
func recordRefusal(opts FeatureOptions, state *FeatureState, refusals *refusalTracker, message string) error {
	state.LastError = message
	emitFeatureEvent(opts, EventRefused, message)
	return refusals.record(message)
}

// errText renders an error for an event without wrapping it.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// runMeasuredTest runs the configured command and records the measured
// result. The harness calls it after every applied edit, so a weak model does
// not have to choose a separate test action.
func runMeasuredTest(ctx context.Context, opts FeatureOptions, runner *TestRunner,
	report *FeatureReport, state *FeatureState) (TestResult, error) {
	test, err := runner.Run(ctx)
	if err != nil {
		return TestResult{}, err
	}
	report.TestCommand = test.Command
	recordTest(report, test)
	emitFeatureEvent(opts, EventTest, test)
	state.LastTest = &test
	state.LastError = ""
	return test, nil
}

// isFatalActionError separates safety violations from recoverable model
// mistakes. A path outside the worktree, a protected path or a denied write
// ends the run; a missing read, a stale hash or a wrong create flag is fed
// back so the model can correct it within the step budget.
func isFatalActionError(err error) bool {
	return errors.Is(err, ErrOutsideProject) ||
		errors.Is(err, ErrProtectedPath) ||
		errors.Is(err, ErrEditsDenied)
}

// preloadPlanFiles puts the plan's existing files and hashes in the first
// prompt. A model that cannot reliably issue a separate read can still edit
// the file with the correct hash; missing files are left for create=true.
//
// Visible tests are never preloaded, even if a plan lists one as a file. The
// test body is the oracle, and showing it made qwen2.5:3b copy TestSub into the
// implementation file on the 30-run CI batch. dropVisibleTestsFromFiles repairs
// the reviewed plan; this guard keeps the prompt safe for any other caller.
func preloadPlanFiles(guard *EditGuard, plan FeaturePlan, state *FeatureState) {
	visible := make(map[string]bool, len(plan.Tests))
	for _, path := range testPaths(plan) {
		visible[stateKey(path)] = true
	}
	for _, path := range plan.Files {
		if visible[stateKey(path)] {
			continue
		}
		read, err := readFileForModel(guard, path)
		if err != nil {
			continue
		}
		state.Reads = append(state.Reads, read)
		state.Hashes[read.Path] = read.Hash
		state.Files = appendNew(state.Files, read.Path)
	}
}

// maxReadBytes caps one file returned to the model.
const maxReadBytes = 32 * 1024

// readFileForModel reads a file through the same guard as a write.
func readFileForModel(guard *EditGuard, path string) (FileRead, error) {
	rel, full, err := guard.Resolve(path)
	if err != nil {
		return FileRead{}, err
	}
	content, _, existed, err := guard.ReadCurrent(rel, full)
	if err != nil {
		return FileRead{}, err
	}
	if !existed {
		return FileRead{}, fmt.Errorf("%s does not exist", rel)
	}
	read := FileRead{Path: rel, Hash: HashContent(content)}
	if len(content) > maxReadBytes {
		content = content[:maxReadBytes]
		read.Truncated = true
	}
	read.Content = string(content)
	return read, nil
}

// prepareAction supplies the fields the harness can derive itself: whether the
// path already exists, and the hash the model was shown. A weak model cannot
// reliably copy a 64-character hash or set a boolean consistently. Measured on
// qwen2.5:3b: 11 steps repeating "create over an existing file", then 8 steps
// repeating "edit without create on a missing file". Both flags are facts about
// the filesystem, so the harness decides them. Safety is unchanged: the stale
// hash must still match at apply time, and the guard still rejects unsafe paths.
func prepareAction(guard *EditGuard, action FeatureAction, state FeatureState) (FeatureAction, error) {
	if action.Edit != nil {
		edit := *action.Edit
		taken, err := pathTaken(guard, edit.Path)
		if err != nil {
			return action, err
		}
		edit.Create = !taken
		if taken {
			if hash, ok := state.Hashes[stateKey(edit.Path)]; ok && edit.ExpectedHash == "" {
				edit.ExpectedHash = hash
			}
		}
		action.Edit = &edit
	}
	if action.Patch != nil {
		patch := *action.Patch
		if hash, ok := state.Hashes[stateKey(patch.Path)]; ok && patch.ExpectedHash == "" {
			patch.ExpectedHash = hash
		}
		action.Patch = &patch
	}
	return action, nil
}

// stateKey normalises a model path to the key used in FeatureState.Hashes.
func stateKey(path string) string {
	cleaned := filepath.Clean(path)
	return filepath.ToSlash(strings.TrimPrefix(cleaned, "./"))
}

// editedPath returns the path an edit action writes, or "" for actions that
// write nothing.
func editedPath(action FeatureAction) string {
	switch {
	case action.Edit != nil:
		return action.Edit.Path
	case action.Patch != nil:
		return action.Patch.Path
	default:
		return ""
	}
}

// isPlanTestPath reports whether path is one of the visible tests written from
// the plan. Those files are the run's oracle, so the model may not edit them.
func isPlanTestPath(plan FeaturePlan, path string) bool {
	cleaned := filepath.ToSlash(filepath.Clean(path))
	for _, test := range plan.Tests {
		if filepath.ToSlash(filepath.Clean(test.Path)) == cleaned {
			return true
		}
	}
	return false
}

// applyAction applies either a whole-file edit or a unified patch.
func applyAction(applier *EditApplier, action FeatureAction) (EditResult, error) {
	switch {
	case action.Edit != nil:
		return applier.Apply(*action.Edit)
	case action.Patch != nil:
		return applier.ApplyPatch(*action.Patch)
	default:
		return EditResult{}, fmt.Errorf("%w: edit action has no request", ErrInvalidAction)
	}
}

// deliver commits and pushes according to the configured policy. The staged
// paths come from the report, so every applied test and implementation edit is
// included and nothing else is.
func deliver(ops *GitOps, cfg config.AgentConfig, report *FeatureReport, opts FeatureOptions) error {
	paths := make([]string, 0, len(report.Files))
	for _, file := range report.Files {
		paths = append(paths, file.Path)
	}
	if cfg.Git.Commit == config.GitOnGreen {
		commit, err := ops.Commit(buildCommitMessage(report), paths, true)
		if err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		report.Commit = &commit
		emitFeatureEvent(opts, EventCommit, commit)
	}

	if cfg.Git.Push != config.GitAuto {
		return nil
	}
	// Never publish a branch that carries no feature commit: with
	// commit: manual or off the branch is still at the base revision.
	if report.Commit == nil {
		report.Risks = append(report.Risks, "push skipped: no commit was created")
		return nil
	}
	push, err := ops.Push(report.Branch)
	if err != nil {
		report.PushError = err.Error()
		emitFeatureEvent(opts, EventPush, map[string]string{"error": report.PushError})
		return nil
	}
	report.Push = &push
	emitFeatureEvent(opts, EventPush, push)
	return nil
}

// buildCommitMessage derives the commit text from measurements.
func buildCommitMessage(report *FeatureReport) string {
	title := strings.TrimSpace(report.Requirement)
	const maxTitle = 72
	if len(title) > maxTitle {
		title = strings.TrimSpace(title[:maxTitle])
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "feat: %s\n\n", title)
	if report.Plan != nil && strings.TrimSpace(report.Plan.Summary) != "" {
		fmt.Fprintf(&sb, "Plan: %s\n", strings.TrimSpace(report.Plan.Summary))
	}
	fmt.Fprintf(&sb, "Tests: %s (exit %d)\n", strings.Join(report.TestCommand, " "), report.TestExit)
	for _, file := range report.Files {
		fmt.Fprintf(&sb, "Changed: %s\n", file.Path)
	}
	return sb.String()
}

// recordTest copies a measured test result into the report.
func recordTest(report *FeatureReport, test TestResult) {
	report.TestCommand = test.Command
	report.TestExit = test.ExitCode
	report.TestOutput = test.Output
	report.Truncated = test.Truncated
	report.TimedOut = test.TimedOut
}

// recordEdit appends one applied edit to the report.
func recordEdit(report *FeatureReport, result EditResult) {
	applyChanges(report, []EditResult{result})
}

// applyChanges appends applied edits without duplicating a path.
func applyChanges(report *FeatureReport, results []EditResult) {
	seen := map[string]bool{}
	for _, file := range report.Files {
		seen[file.Path] = true
	}
	for _, result := range results {
		if seen[result.Path] {
			continue
		}
		seen[result.Path] = true
		report.Files = append(report.Files, FileChange(result))
	}
}

// appendNew appends value when absent.
func appendNew(list []string, value string) []string {
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

// testPaths returns the visible test paths.
func testPaths(plan FeaturePlan) []string {
	paths := make([]string, 0, len(plan.Tests))
	for _, test := range plan.Tests {
		paths = append(paths, test.Path)
	}
	return paths
}

// timeoutOrDefault parses the configured test timeout, already validated.
func timeoutOrDefault(cfg config.AgentConfig) time.Duration {
	timeout, err := cfg.TestTimeoutDuration()
	if err != nil {
		return 5 * time.Minute
	}
	return timeout
}

// listProjectFiles lists up to limit tracked files, so plan drafting sees the
// project layout without walking dependency directories.
func listProjectFiles(root string, limit int) ([]string, error) {
	cmd := newGitCommand("-C", root, "ls-files")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list project files: %w", err)
	}
	var files []string
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || isSecretConfigPath(line) {
			continue
		}
		files = append(files, line)
		if len(files) >= limit {
			break
		}
	}
	return files, nil
}

// isSecretConfigPath reports a project file that may carry a plaintext
// credential. Such a file is never listed for the model or preloaded into a
// prompt.
func isSecretConfigPath(path string) bool {
	switch strings.ToLower(filepath.Base(path)) {
	case "config.yaml", "config.yml", ".env":
		return true
	default:
		return false
	}
}
