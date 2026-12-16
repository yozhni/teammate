# C21 — agent feature delivery (change result)

Date: 2026-12-16. Base `7cd77ba` (C20 delivered); candidate `bafdaac` on branch
`c21-live-evidence`. Plan and pre-registered gates:
[`teamMate.md`](../teamMate.md) C21 (O1–O10, delivery gate, batch size).
Measured with [`tester.md`](../tester.md).

## 1. Issues addressed (before and after)

### Harness repairs — forced branch

Each row is a deterministic test that fails on the pre-fix code and passes now.
They are internal properties, proven by forcing the branch; the live batches in
§5 are the regression check.

| Defect | Test that forces it | Failure on the old code | After |
|---|---|---|---|
| Plan unbounded: cold plan wrote several test functions (batch 49447670409: 2957 chars / 1200-token truncation; batch 49450795266 run 1: 300.1 s timeout) | `TestValidateDraftedPlanBounds`, `TestLLMFeatureModel_PlanRetriesMultipleTestFunctions`, `TestLLMFeatureModel_PlanCapFitsOneTest`, `TestLLMFeatureModel_TruncatedPlanAsksForSmallerPlan` | without `validateDraftedPlanBounds`, the two-function reply is accepted in one call (`plan tests = [{Path:calc/sub_test.go Content:package calc … func TestSub(t *testing.T) {} … func TestSubOverflow(t *testing.T) {} Name:sub}]`); without the `t` guard, `shadows_t` returns `error = <nil>, wantErr = true` | plan cap 600 for plan and next; exactly one test file, one `func Test`, at most 1200 bytes, no assignment to `t`; a truncated plan retries at 600 asking for a smaller plan, while next keeps its one-time doubling |
| Visible drafted test preloaded as implementation (batch 2: 1/30; 29/30 copied `TestSub` into `calc/sub.go`) | `TestRunFeature_DoesNotPreloadVisibleTest` | first prompt carried the `TestSub` body; the plan listed the visible test path and the risk explained the copy | `dropVisibleTestsFromFiles` removes it and `preloadPlanFiles` skips visible tests; batch 3 was 29/30 |
| Stale test path in `Files` after a rename (batch 49504589391: 0/30) | `TestAdjustConflictingTestPathsUpdatesFiles` | `Files still lists the pre-adjustment test path: [calc/calc.go calc/calc_test.go]` | `renamePlanFile` updates the `Files` entry before `dropVisibleTestsFromFiles`; `calc/calc_test.go` is no longer preloaded |
| Drafted test assigns to its `testing.T` (smoke 49517834670: `t := tc.a - tc.b`, `t.Errorf undefined (type int has no field or method Errorf)`) | `TestValidateDraftedPlanBounds/shadows_t` | accepts a test that assigns to `t` (`error = <nil>, wantErr = true` without the guard) | `validateTestDoesNotShadowT` rejects it at plan validation; prompt asks for direct assertions and forbids tables |
| Drafted test has no `package` clause (smoke 49519876005: `expected 'package', found 'import'`) | `TestLLMFeatureModel_PlanRepairsMissingPackage`, `TestRepairMissingPackage`, `TestPackageNameForTestPath` | `plan is still invalid after 2 attempts: ... calc/sub_test.go:1:1: expected 'package', found 'import'` | `repairMissingPackage` prepends the package name derived from the test directory and records a risk; only fires when the body imports `"testing"`; a clause behind a comment is untouched |
| Malformed inline Go body (smoke 49522556200: `missing ',' before newline in argument list`) | `TestLLMFeatureModel_PlanPromptExampleIsValid` | prompt had rules only; both attempts produced malformed Go | plan prompt carries a neutral JSON example (`greet`/`Hello`) with package clause, `import "testing"`, one `func Test` and one direct assertion; the test decodes the example from the prompt and requires it to pass `Validate` and `validateDraftedPlanBounds` |
| O5: MCP write tools registered without edit permission | `TestCreateMCPServer_WriteToolsFollowPolicy`, `TestWritePolicyFor`, `TestHandleWriteFile`, `TestHandleApplyPatch`, `TestHandleRunTests` | write tools exposed by the default server | zero value is read-only; `ask` needs `--allow-edits`; `deny` cannot be overridden; escape, symlink, oversize, stale hash and unconfigured command are refused |
| O6: no VS Code feature UI | `vscode/src/test/featureRunner.test.ts`, `featureView.test.ts` | no extension runner, approval handshake or webview | NDJSON approval handshake, runner spawn/stream/cancel, plan/diff/report webview, workspace-trust and `agent.edits` gate, script uses only `textContent` |
| O7: no CI feature smoke | `scripts/test_feature_smoke.py`, `.github/workflows/feature-smoke.yml`, `.github/workflows/test.yml` | no smoke job; no weekly eval | nightly `feature-smoke.yml` (2 runs by default, 30 on dispatch, `--require-green` for gated calls), weekly `feature-eval.yml` (gated on `FEATURE_EVAL_ENABLED`), and a single-run `smoke` job in `test.yml` (observational: a red feature run is a recorded result, only a broken driver/Ollama fails the job); reports uploaded even on failure; exit 2 on missing report |
| O4: Docker sandbox unexercised | `TestDockerSandbox_RunsFixture`, `TestDockerSandbox_Isolation`, `TestDockerSandbox_UsesModuleCache` in the CI `sandbox` job | no container suite run in CI | sandbox job green (1m33s–1m58s); isolation, read-only root, `--network none`, offline module cache verified |
| O9: model/credentials not config-driven | `TestAgentChatConfigAppliesModelTimeout`, `internal/llm/keys_test.go`, `factory_test.go` | `agent_model` copied into `chat_model`; plaintext `api_key` used | `agent_model` first-class; env > keychain > plaintext-with-warning; `teammate auth set-key\|clear\|status`; keys never in logs, reports, events or diffs |

### Real-run counts (same task, `qwen2.5:3b`, GitHub `ubuntu-24.04` runner)

| Batch | Commit | Result | Wall time | Notes |
|---|---|---|---|---|
| 49447670409 (batch 3) | `6bbc8be` | 29/30 | 30 runs | run 1 cold truncated at 1200 tokens / 2957 chars; warm plan 14–21 s |
| 49450795266 (batch 4) | `ad8b7db` | 29/30 | 30 runs | run 1 cold timed out at exactly 300.1 s; the 2400-token retry never ran |
| 49504589391 (batch 5) | `4227484` | 0/30 | 30 runs | every plan reused `calc/calc_test.go`; 29/30 ended on 3 identical refusals, run 1 on the 20-step budget |
| 49780598679 (batch 6) | `bafdaac` | **30/30** | 31m36s | run 1 cold 96.2 s (plan 48.3 s); warm 56.5–59.8 s; 2 next calls per run; 0 retries, 0 slow calls |
| 49786380453 (batch 7) | `bafdaac` | **30/30** | 10m26s | run 1 cold 44.1 s (plan 26.3 s); warm 16.6–16.8 s; 1 next call per run; 0 retries, 0 slow calls |

Single-run canaries in `test.yml`: 49517834670 red (`t` shadow), 49519876005 red
(no package clause), 49522556200 red (malformed call), 49779817298 green
(143.2 s, one 268-byte direct-assertion test, committed).

**What this does not fix.**

- Go is the only language whose drafted test body is parsed and validated. A
  drafted test for another language (`web/sub.test.js` is a unit fixture) is
  passed to the configured test command unchecked.
- The model still authors Go text. The prompt example and validators closed the
  four measured defects, but a future malformed body is rejected/retried rather
  than rendered by the harness. The structural option — model supplies cases,
  harness renders the test file — is recorded in `teamMate.md` and not done.
- The Q&A C19/C20 question sets were not re-measured on this candidate. The
  shared paths touched are `validateAgentPath` (rejects `*?[` and leading `:`)
  and the LLM factory/key lookup; `internal/agent/agent.go` and the Q&A prompts
  are unchanged. The literal delivery-gate Q&A batch is still open.
- Docker isolation is exercised only when a Docker daemon is present; a missing
  daemon fails the CI job, never silently skips.
- One fixture (`add Sub` in `calc/calc.go`), one model and one runner do not
  measure breadth. No second language or task is claimed.

## 2. What changed (file-by-file)

79 files, +14,788/−188 against `7cd77ba`.

| Area | Files | Change |
|---|---|---|
| Feature pipeline | `internal/agent/feature.go`, `plan.go`, `model.go`, `report.go`, `tools.go` | plan validation and bounds, `repairMissingPackage`, one-test rule, JSON-mode plan/next, plan/next retries, visible-test preload skip, test-symbol validation, report with diff stat, measured status |
| Guards / snapshots / runner | `internal/agent/edits.go`, `testrunner.go`, `testintegrity.go`, `command_unix.go`, `command_other.go`, `process_unix.go`, `process_other.go` | root-relative edit guard, symlink/escape/oversize checks, snapshot-before-write and restore, stale-hash refusal, restricted argv test runner, oracle immutability, unix/other process handling |
| Worktree / git | `internal/agent/worktree.go`, `gitops.go`, `gitenv.go` | branch slug, dirty-clean user tree, commit only when green plus commit requested, push only `teammate/…` pushes from the current branch, no `--force`, env denylist |
| Sandbox | `internal/agent/sandbox_docker_test.go` (plus the image/cache handling in the runner) | Docker `--network none`, read-only root, tmpfs, module cache mount, missing daemon is an error |
| Config | `internal/config/config.go`, `config.yaml`, `agent_test.go` | `AgentConfig` keys: edits, plan, model_timeout, sandbox, min_free_bytes, etc.; legacy configs still load |
| LLM / keys / policy | `internal/llm/factory.go`, `keys.go`, `keyerrors.go`, `ollama.go`, `ollama_custom.go`, tests; `internal/router/router.go`, `agent_model_test.go` | hosted-provider key from env or keychain, plaintext warning, `agent_model` selection and timeout wiring |
| MCP write gating | `internal/mcp/policy.go`, `tools_write.go`, `server.go`, tests | `WritePolicy` (zero read-only); write tools only under allow/flag; `deny` final |
| CLI | `cmd/teammate/feature.go`, `edits.go`, `auth.go`, `root.go`, `serve.go`, tests | `teammate feature` (manual/auto, `--json`, `--allow-edits`, plan approval), `edits list/restore`, `auth set-key\|clear\|status` |
| Extension | `vscode/src/feature/runner.ts`, `protocol.ts`, `panel.ts`, `view.ts`, `extension.ts`, `media/feature.css`, `media/feature.js`, `package.json`, tests, `test/host/suite.ts` | spawn `teammate feature --json --allow-edits`, NDJSON stream, approval response, cancel, plan/diff/report webview, workspace-trust gate |
| CI / scripts | `.github/workflows/feature-smoke.yml`, `feature-eval.yml`, `test.yml`, `scripts/feature-smoke.py`, `scripts/test_feature_smoke.py`, `Makefile`, `.githooks/pre-commit` | smoke job and 30-run dispatch, weekly eval (gated), extension CI job, smoke parser unit tests, commit-check extension target, hook covers `cmd/...` |
| Docs | `teamMate.md`, `tester.md`, `docs/C20_change_result.md` | C21 schedule, measured defect analysis, trust rules, delivery gate |

Recent cold-run fixes, in order:

| Commit | Change |
|---|---|
| `6bbc8be` | `dropVisibleTestsFromFiles`; `preloadPlanFiles` skips visible tests |
| `ad8b7db` | reply cap doubles on a next-action truncation retry (plan later pinned to 600) |
| `601e398` | smoke `--warmup` load measurement (diagnostic; the nightly omits it so run 1 stays cold) |
| `4227484` | plan cap 600, one test file/one `func Test`/≤1200 B, truncation retry asks for a smaller plan, nightly keeps run 1 cold |
| `fad849f` | `renamePlanFile` keeps `plan.Files` in sync with the renamed test path |
| `adc207c` | `validateTestDoesNotShadowT`; prompt forbids tables and assigning to `t` |
| `9666ab1` | `repairMissingPackage` (only when `"testing"` is imported), recorded as a risk |
| `bafdaac` | neutral JSON example in the plan prompt, validated by `TestLLMFeatureModel_PlanPromptExampleIsValid` |

**Known risk and how it was checked.** The prompt example uses `greet`/`Hello`
so the model adapts names; batch 6 confirms every plan still names `calc`/`Sub`
in the fixture. `repairMissingPackage` derives the package from the test
directory (`calc` for `calc/sub_test.go`, `main` for a root path), which is the
usual convention; a package whose name differs from its directory would need
the sibling file's clause. `validateTestDoesNotShadowT` rejects any assignment
to `t` in a `Test…` function; a legitimate helper that reuses `t` as an int
would be rejected (safe, and the prompt now asks for direct assertions). The
validator runs in `LLMFeatureModel.Plan` only, not in `FeaturePlan.Validate`,
so it does not change review-time validation of stored plans.

## 3. Tests added

| Test | Asserts |
|---|---|
| `internal/agent/plan_test.go`: `TestValidateDraftedPlanBounds` | one test file, ≤1200 bytes, one `func Test`, no `t` assignment; oversized, two files, two functions, no function and `shadows t` are rejected; non-Go is not parsed |
| `internal/agent/plan_test.go`: `TestRepairMissingPackage`, `TestPackageNameForTestPath` | a body starting with `import "testing"` gets `package calc` and a risk; a comment then package is untouched; a body without a testing import is left for the retry; package derivation (`calc`, `types`, `my_pkg`, `main`) |
| `internal/agent/plan_test.go`: `TestAdjustConflictingTestPathsUpdatesFiles` | a renamed conflicting test path is renamed in `plan.Files` too, then dropped by `dropVisibleTestsFromFiles` |
| `internal/agent/model_test.go`: `TestLLMFeatureModel_PlanRetriesMultipleTestFunctions`, `PlanCapFitsOneTest`, `TruncatedPlanAsksForSmallerPlan`, `PlanRepairsMissingPackage`, `PlanPromptForbidsTableShadowing`, `PlanPromptExampleIsValid`, `AsksForJSONFormat`, `TruncationNamesTheTail` | plan/next cap and retry policy; missing package repair; prompt rules; example is valid JSON that passes `Validate` and the draft bounds; JSON format on the wire includes `format` |
| `internal/agent/feature_test.go`: `TestRunFeature_DoesNotPreloadVisibleTest`, `ReportsUnknownAction`, `NoPushWithoutCommit`, `StopsAtTamperedEdit` | first prompt has no visible-test body; refusals name the unknown action; no push without a commit; tampered oracle aborts |
| `internal/agent/edits_test.go`, `testintegrity_test.go`, `testrunner_test.go`, `worktree_test.go`, `gitops_test.go`, `gitenv_test.go`, `report_test.go` | path/symlink/escape/oversize, snapshot/restore, stale hash, oracle integrity, restricted argv runner, branch/commit/push policy, report measured status |
| `internal/mcp/policy.go` tests: `TestCreateMCPServer_WriteToolsFollowPolicy`, `TestWritePolicyFor`, `TestHandleWriteFile`, `TestHandleApplyPatch`, `TestHandleRunTests` | default read-only, `ask` needs the flag, `deny` final, every write guard refused without writing |
| `cmd/teammate/feature_test.go`, `auth_test.go`, `internal/config/agent_test.go`, `internal/router/agent_model_test.go`, `internal/llm/*_test.go` | JSON/CLI approval handshake, NDJSON event order and exit codes, env/keychain key precedence, `agent_model` timeout |
| `vscode/src/test/featureRunner.test.ts`, `featureView.test.ts` | split NDJSON records, one-line approval, unknown id refused, cancel escalation, webview only `textContent`, plan/diff/report render |
| `scripts/test_feature_smoke.py` | last report wins, stalls counted, a missing report exits 2, warmup durations parsed |

## 4. Old and new tests, full checks

| Check | Command | Result on `bafdaac` |
|---|---|---|
| format | `gofmt -l .` | no output |
| build | `go build ./...`; `go build -o /dev/null ./cmd/teammate` | ok |
| vet | `go vet ./...` | ok |
| lint | `golangci-lint run ./...` | 0 issues |
| unit + integration | `go test -count=1 ./internal/... ./cmd/... ./tests/unit/` | all packages ok (agent 65.4 s; full run under 5 min) |
| race | `go test -race -count=1 ./internal/agent ./internal/mcp ./internal/llm ./internal/config ./cmd/teammate` (default cache after `go clean -cache`, run on `e8048e2`; product code equals `bafdaac`) | all packages ok, exit 0 (agent 114.2 s, mcp 108.2 s) |
| smoke parser | `python3 -m unittest scripts/test_feature_smoke.py` | 13 tests OK |
| extension | `cd vscode && npm run compile && npm test` | 102 tests, 102 pass, 0 fail |
| CI | Test workflow `49779817298` on `bafdaac` | `test`, `test (ollama_sdk)`, `python`, `sandbox`, `smoke`, `extension` all success |

Red-before checks, quoted from the forced-branch runs on the pre-fix code:

- removing `validateDraftedPlanBounds`: `TestLLMFeatureModel_PlanRetriesMultipleTestFunctions` fails and prints the accepted two-function plan; restoring passes.
- removing the `shadows t` guard: `TestValidateDraftedPlanBounds/shadows_t: error = <nil>, wantErr = true`.
- removing `repairMissingPackage`: `TestLLMFeatureModel_PlanRepairsMissingPackage` fails with `plan is still invalid after 2 attempts: invalid feature plan: test calc/sub_test.go does not parse: calc/sub_test.go:1:1: expected 'package', found 'import'`; restoring passes.
- removing `renamePlanFile`: `TestAdjustConflictingTestPathsUpdatesFiles` fails with `Files still lists the pre-adjustment test path: [calc/calc.go calc/calc_test.go]`.

Local cache incident, recorded because the fresh-cache race pass was diagnostic only:
a red-before edit removed `validateDraftedPlanBounds` while an earlier background
`go test -race` was running, so the default `GOCACHE` persisted a race archive
compiled from the temporary edit under the clean source's key. On clean
`e8048e2`, the default cache deterministically failed
`TestLLMFeatureModel_PlanRetriesMultipleTestFunctions` (3/3), while a fresh
`GOCACHE` passed; the default binary's `(*LLMFeatureModel).Plan` had no call to
`validateDraftedPlanBounds`, the fresh binary did. The fresh-cache pass did not
prove the default cache was healthy. `go clean -cache` cleared the 2.5 GB cache,
after which the same default-cache command passed (targeted test and full
suite). Clean up the local cache; do not treat a fresh `GOCACHE` pass as a
replacement for re-running on the default cache.

### Static review — no hardcoding

`grep -RInE 'process\.platform|runtime\.GOOS|/Users/|/home/|/tmp/|[A-Za-z]:\\'` over changed product files finds only:

- `cmd/teammate/auth.go` — `runtime.GOOS == "darwin"` only prints a note that macOS passes the key to `security(1)` as an argument; the platform command selection lives in `internal/llm/keys.go` and both branches (`darwin`/`linux`) are table-tested in `internal/llm/keys_test.go`.
- `internal/agent/testrunner.go` — container paths `GOCACHE=/tmp/go-cache`, `GOMODCACHE=/tmp/go-modcache` inside the ephemeral Docker container (mount points chosen by the harness, not host paths).
- `.github/workflows/*.yml` — `/tmp/ollama.log` is the runner-local log location used only for the CI diagnostic artifact.
- Prompt strings (`model.go`, `plan.go`, `report.go`) — false positives from `\n` inside quoted prompt text.

No project symbol, package name or answer is hardcoded in product code. Test fixtures use `calc`/`Sub` and a second non-Go fixture (`web/sub.test.js`) is used in the plan/validation tests and `TestFeaturePlan_Validate`.

### Static review — SOLID

| Principle | Check | Evidence |
|---|---|---|
| Single responsibility | plan validation, repair and bounds live in `plan.go`; prompt and retry policy in `model.go`; path guard in `edits.go`; package-name derivation and rendering in one place each | `TestValidateDraftedPlanBounds`/`TestRepairMissingPackage` run without the harness or an LLM; `TestLLMFeatureModel_*` use a fake client |
| Open/closed | the plan bounds are a short ordered check list, not a growing type switch; new validation rules are rows in the table and one function | table-driven tests; no language/OS switch added outside the existing `command_unix.go`/`process_unix.go` build files |
| Liskov | `fakeLLM` satisfies the same `Chat` contract as the real client; `FeatureModel` is an interface | `model_test.go` drives the same `Plan`/`Next` callers with the fake; no test-only branch in product code |
| Interface segregation | `FeatureModel` exposes only `Plan`/`Next`; `PlanApprover` only `ApprovePlan`; `CommandRunner` only `Run` | changed interfaces have no unused methods; consumers depend on them |
| Dependency inversion | worktree root, clock (test durations), command runner, HTTP client and edit applier are passed in | `NewLLMFeatureModel(client, …)`, `EditGuard(root)`, `TestRunner` and the scripted tests inject fakes |
| Duplication | one parser for plan/test content (`FeaturePlan.Validate` plus `validateDraftedPlanBounds` share the AST helpers); compression/format helpers are not duplicated | `go vet` and code review of the diff; no second parser added |

## 5. Results

Both batches ran the single pre-registered fixture (`Add func Sub(a, b int) int
to package calc in calc/calc.go. Sub returns a - b. Do not change the existing
Add function.`) with `qwen2.5:3b` in `.github/workflows/feature-smoke.yml` on
`ubuntu-24.04`, run 1 cold (no warmup).

| Batch | Run id | Commit | Green | Committed | Slow calls | Wall mean | Median | Max (run 1) |
|---|---|---|---|---|---|---|---|---|
| 6 | 49780598679 | `bafdaac` | 30/30 | 30/30 | 0 | 59.5 s | 58.5 s | 96.2 s |
| 7 | 49786380453 | `bafdaac` | 30/30 | 30/30 | 0 | 17.7 s | 16.8 s | 44.1 s |
| Combined | — | — | **60/60** | 60/60 | 0 | — | — | — |

Per question (only one task):

| Question | Batch 6 | Batch 7 | Pooled |
|---|---|---|---|
| add `Sub` to `calc` (visible test + implementation + measured suite + commit) | 30/30 | 30/30 | **60/60** (Wilson 95% lower 0.940) |

Non-clean hand audit: none. Every run in both batches has `status: green`,
`exit: 0`, `commit: true`, `test_exit: 0` and empty `stderr`; there is no
failure class to classify.

Tool/event census (from the 60 `run-*.ndjson`):

| Event | Batch 6 (per run) | Batch 7 (per run) |
|---|---|---|
| `plan` | 30 (1) | 30 (1) |
| `model` (`plan` + `next`) | 90 (3: 1 plan + 2 next) | 60 (2: 1 plan + 1 next) |
| `baseline` (red before) | 30 (1, `exit_code: 1`) | 30 (1, `exit_code: 1`) |
| `test` | 90 (3) | 60 (2) |
| `edit` | 60 (2, `calc/calc.go`) | 30 (1, `calc/calc.go`) |
| `commit` | 30 (1) | 30 (1) |
| `worktree` / `report` | 30 / 30 | 30 / 30 |
| `err` fields | 0 | 0 |
| slow calls / stalls | 0 | 0 |

Timing ledger: batch 6 plan mean 34.8 s, median 34.2 s, max 48.3 s (run 1);
next mean 12.2 s, median 13.9 s, max 22.9 s; wall mean 59.5 s (`run 1 =
96.2 s`, warm mean 58.3 s, min 56.5 s, max 59.8 s). Batch 7 plan mean 12.1 s,
median 11.6 s, max 26.3 s (run 1); next mean 5.2 s, median 4.9 s, max 15.4 s;
wall mean 17.7 s (`run 1 = 44.1 s`, warm 16.6–16.8 s). The `baseline` test took
2.89 s in run 1 of batch 6 and sub-second afterwards; each `test` event is
≤0.28 s. Batch 6 needed two next calls (edit, then auto-test green) in every
run; batch 7 needed one.

## 6. Comparison with the previous commit, noise band and Fisher

The previous delivered commit is C20 (`7cd77ba`); it has no feature-flow code,
so the same-fixture baseline is the pre-fix feature batch (`4227484`, batch 5:
0/30). On the same task, model and runner the candidate is 30/30 (batch 6) and 30/30
(batch 7), pooled 60/60.

- Delta 0/30 → 30/30 is 30 runs, far outside the ±3–4 run noise band. Two-sided
  Fisher exact test on `[[0,30],[30,0]]`: **p = 1.5e-14**.
- Per question, the single task improved from 0/30 to 30/30; no question is
  worse.
- Error classes on the baseline: 0/30 was one harness defect (stale test path),
  not a rate; after the fix the same input is 30/30 with no errors.
- Intermediates: batch 3 and batch 4 were 29/30 each; the cold-run defect was a
  separate class (truncation then timeout), not a rate change.

Limits stated plainly: one fixture, one model, one runner; 30 runs per batch
rule out a 10% failure rate (0.9^30 = 0.04), 60 runs pooled rule out roughly a
5% rate (0.95^60 = 0.046). Wilson 95% lower bounds: a single 30/30 batch
0.886, pooled 60/60 0.940. The auto-push 0.95 release gate is a release gate, not
claimed by this delivery. The Q&A read-only regression gate was not re-measured
(§1).

## 7. Decision and artifacts

Decision (2026-12-16): O10 is met and C21's feature bar is cleared at the
pre-registered gate — batch 6 **30/30**, batch 7 **30/30**, pooled **60/60**
(Wilson 95% lower bound 0.940), every run committed, zero slow calls, zero
failures. Both batches are on `bafdaac`. O10 is marked delivered in
[`teamMate.md`](../teamMate.md). Two limits stay open and are not hidden: the
C19/C20 Q&A read-only regression batch was not re-measured on this candidate
(§1, §6), and the model still authors the drafted Go test text (the prompt
example and validators closed the four measured defects; harness-rendered
tests remain the structural follow-up). This report is up for review before
any next change.

Artifacts:

- CI batches: GitHub Actions artifacts `feature-smoke` for runs
  `49780598679` (batch 6) and `49786380453` (batch 7) on
  `c21-live-evidence`; local downloads at
  `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/batch6`
  and `.../batch7` (`summary.json`, `run-*.ndjson`, `run-*/*`, `ollama.log`).
- Earlier baseline artifacts in the same directory tree: `batch3`, `batch4`,
  `batch5` (run 1 evidence for truncation, timeout and stale path).
- Candidate commit `bafdaac`; local `-trimpath` build sha256
  `b68b3dc840323319545ceb39f27e00d358a413c9a7697c4058f1968386d5cb11`.
  CI builds its own `bin/teammate` from the same commit in the workflow.
- Uncommitted state: this report and the `teamMate.md` update are the only
  working-tree changes; all product code is in `bafdaac`.
