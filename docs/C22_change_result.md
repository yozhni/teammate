# C22 change result

Status: **PARTIAL — issues 1–6 committed (`4f5c6f3`, `ace6074`); E2E cache disk fix committed in `3289f84`; Test runs green (`50723099657`, `50726879041`). Issue 8 (caller/callee direction confusion in E2E `50726880497`) is fixed in the working tree; final E2E run pending.** Live 30-run batches were not run on the local macOS workstation (the workflow runs them in CI).

## 0. Setup

- Base commit: `08d5c4f` (`fix: index JS calls and report exact definitions honestly`).
- Worktree/branch: `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22`, branch `c22`.
- Build: `go build -o /private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22-bin ./cmd/teammate`.
- Binary sha256: `c8fe127b59974eb7130ef6db50f48c6608f3e87a95844dab6fe95b4f75879425`.
- Question set: `scripts/e2e/questions/cypress.json` (5) and
  `scripts/e2e/questions/aifinder.json` (5); model from earlier config
  `qwen2.5:3b` (`agent_model`), config example
  `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/cypress-local/e2e-config.yaml`.
- Corpus smoke/live runs: not run on the local host — they are executed in CI
  (`ubuntu-24.04` runner/container where the workflow installs Ollama and pulls
  the models), not on the local host. Requires commit/push and workflow dispatch.

## 1. Issues addressed — before and after

| # | Issue (CI source) | Before evidence | After evidence / status |
|---|---|---|---|
| 1 | `click-login-behavior` (E2E `50488207261`): attempt 1 answered from call site; attempt 2 returned only a plan | On base, prompt test fails: behavior/plan rules 0 times | Added general behavior + plan prompt rules. **No deterministic plan guard**: the phrase-list guard was removed because it was hardcoded language data. CI E2E `50574725753` passed the cypress question set. |
| 2 | `login-step-definition` (E2E `50488207261`): `loginPage.clickLogin()` matched no references | On base test: call with args returned 0 targets; property access returned 1 target. Old binary CLI: `No functions matching "loginPage.clickLogin()" found.` | New binary CLI: `clickLogin [function] ... Called by: login.js at .../cypress/e2e/step_definitions/login.js:27`. Regression test asserts 2 targets and caller file path for all 4 inputs. CI E2E `50574725753` passed the cypress question set. |
| 3 | `search-products-call` (E2E `50488207261`): wrong callee | Prompt had no callee rule | Added `graph_query` `action:"callees"` + optional `file` rule; prompt test fails on base, passes now. CI E2E `50574725753` passed the cypress question set. |
| 4 | Test `test (ollama_sdk)`, "Enable SDK adapter": Go 1.26.11 vs ollama requires >=1.26.12 | `go-version: '1.26'` resolved stale 1.26.11 | Workflows use `go-version: 'stable'` + `check-latest: true`; no version literal. Latest Test run `50574725494` passed the SDK setup step and all other jobs; only the watcher flake (#6) remained. |
| 5 | Test job `test` cancelled after #4 | Matrix fail-fast | Resolved by #4 once CI reruns; no code change. |
| 6 | `TestDebounceGroupsEvents` (`49982488822`; rerun `50574725494` at `03:01:15Z`) | Failed with `expected 1 handler call, got 2` (1.31s). Reproduced locally by pausing the test process for 0.4s past the 250ms debounce deadline: old watcher failed `1/20` with `expected 1 handler call, got 2`. | Fixed: one `watchLoop` goroutine owns pending deadlines and timers; a 10ms settle window lets already-written fsnotify events arrive before the handler runs. Same forced-pause harness: `0/20` failures. New CI run pending commit. |
| 7 | E2E `50574725753` aifinder extension step | Earlier rerun failed downloading VS Code (`ETIMEDOUT` to `update.code.visualstudio.com`); rerun `50574725753` then passed both jobs. E2E on `ace6074` (`50723602679`): all steps, six question reports and extension report PASS, but the job failed with a runner `No space left on device` exception. `actions/cache` post step tried to save the 1.8 GB Ollama model cache after restoring it via `restore-keys`. | Changed E2E cache step to `actions/cache/restore@v5` (restore only). New E2E run pending commit. |
| 8 | E2E `50726880497` `search-products-call` | Run `50726880497` on `3289f84`: aifinder failed on `search-products-call` (2 attempts). Attempt 1 said `search_products` calls itself; attempt 2 used `find_references` (callers: `hybrid_search`, `execute_tool`, ...) and answered a caller `hybrid_search`. Local graph on the exact AIFinder `core/search.py`/`core/database.py` returns callee `pg_search at core/search.py:34`; the tool data was correct, the 3B model conflated callers and callees. | Strengthened generic wording: `find_references` description says callers only (incoming) and points to `graph_query` callees (outgoing); `graph_query` description explains both directions; system prompt explicitly forbids answering a "what does X call" question from `find_references`; `formatCalleeNodes` labels output `Callees of <name>`. New E2E run pending commit. |

Not fixed: plan-only model replies can still occur if the model ignores the
prompt. Issue #6 is fixed in the working tree and awaits a new CI Test run.
CI E2E is green on rerun `50574725753`.

## 2. What changed (file by file)

| File | Change |
|---|---|
| `internal/agent/agent.go` | Added three general prompt paragraphs: read definition body for behavior questions; use `graph_query` callees (+ optional `file`) for callee questions; do not reply with only a plan. Removed earlier hardcoded phrase-list guard. |
| `internal/graph/query.go` | `FindReferenceTargets` drops any bracketed tail (`(`, `[`, `{`) before `lastIdentifierSegment`, so call syntax with arguments does not resolve to an argument token. |
| `internal/graph/query_test.go` | Added `TestQuery_FindReferenceTargets_QualifiedInput` (exact failing trace input plus family rows). |
| `internal/agent/behavior_rules_test.go` | Added prompt regression test for the behavior, callee and plan rules. |
| `.github/workflows/test.yml` | Replaced `go-version: '1.26'` with `'stable'` + `check-latest: true` in 3 jobs. |
| `.github/workflows/feature-smoke.yml` | Same in feature-smoke job. |
| `.github/workflows/e2e.yml` | Ollama model cache restored with `actions/cache/restore@v5` only; no post-step save of the 1.8 GB cache on the runner. Restore-only run `50726880497` had no disk error (the failure moved to the model question below). |
| `internal/agent/tools.go` | Clarified caller/callee direction in `ReferenceTool` and `GraphQueryTool` descriptions; `formatCalleeNodes` now labels output `Callees of <name>`. |
| `internal/agent/agent.go` | Added generic prompt rule: `find_references` lists callers, never callees; use `graph_query` callees for outgoing calls. |
| `internal/agent/behavior_rules_test.go` | Added the new caller/callee direction rule to the prompt regression assertions. |
| `internal/watcher/watcher.go` | Replaced per-event `time.AfterFunc` callbacks with a single `watchLoop` goroutine owning a `debounceTimer`, pending deadlines and a `debounceSettle` window. `Watch` delegates to `newWatchLoop(...).run(ctx)`; handlers run synchronously and in sorted path order. |

Risk: prompt-only attempt-2 handling is model-dependent; no deterministic
rejection of plan-only replies remains without hardcoded natural-language markers.

## 3. Tests added

| Test | Asserts |
|---|---|
| `TestQuery_FindReferenceTargets_QualifiedInput` | Bare, qualified, parenthesized-call and call-with-arguments inputs all resolve to the same 2 nodes and the `cypress/e2e/step_definitions/login.js` caller. Fails on base for 3 of 4 rows. |
| `TestSystemPrompt_BehaviorCalleeAndPlanRules` | Each new prompt rule appears exactly once. Fails on base (0 occurrences). |
| Existing `TestDebounceGroupsEvents` | Retained unchanged as the exact regression assertion for issue 6. Forced-pause harness (`SIGSTOP` 0.4s after the 5-write burst): old `1/20` failures with `expected 1 handler call, got 2`, new `0/20` failures. No new watcher test file added. |

## 4. Old and new tests / checks

Base (`08d5c4f`) with new tests applied:

```
--- FAIL: TestQuery_FindReferenceTargets_QualifiedInput
    property_access: FindReferenceTargets("loginPage.clickLogin") returned 1 targets, want 2
    parenthesized_call: FindReferenceTargets("loginPage.clickLogin()") returned 0 targets, want 2
    call_with_arguments: FindReferenceTargets("loginPage.clickLogin({x: 1})") returned 0 targets, want 2
--- FAIL: TestSystemPrompt_BehaviorCalleeAndPlanRules
    system prompt contains rule 0 times, want 1
```

New worktree:

| Check | Command | Result |
|---|---|---|
| format | `gofmt -l .` | clean |
| build | `go build ./...` and `go build -o /dev/null ./cmd/teammate` | ok |
| vet | `go vet ./...` | clean |
| unit + integration | `go test -count=1 ./internal/... ./tests/unit/` | 15 packages ok (including `internal/types` no test files) |
| race | `go test -race -count=1 ./internal/graph ./internal/agent ./internal/watcher` | ok (watcher 5.5s; full-suite watcher race after final refactor) |
| lint | `golangci-lint run` | 0 issues (after splitting `watchLoop`/`debounceTimer` to clear `gocognit`) |
| watcher stability | `go test ./internal/watcher -count=20`; `go test -race ./internal/watcher -count=5`; final `go test -count=5 ./internal/watcher` | all pass |
| forced pause | `SIGSTOP` 0.4s during debounce burst | old `1/20` fail (`got 2`), new `0/20` fail |

### 3a. Static review — no hardcoding

| Check | Result |
|---|---|
| Language | Removed the `planOnlyReply` English phrase list. Remaining normalization uses generic delimiter characters in `strings.IndexAny`, not a language/symbol-kind table. |
| Path | No absolute/home/temp paths in changed product code or tests. |
| Platform | No `runtime.GOOS`/separator branches added. |
| Environment | No Go version literal in workflows; uses `stable` + `check-latest`. No model/port/timeouts added. |
| Data | Product code has no project symbols; query comment uses `obj.method()`. Test uses exact failing trace (`clickLogin`, `loginPage.clickLogin`, run `50488207261`) with run id in comment and synthetic argument row. |

### 3b. Static review — SOLID

| Principle | Result |
|---|---|
| Single responsibility | Query still owns lookup; `lastIdentifierSegment` stays pure; prompt rules are data in prompt builder; no new mixed I/O unit. |
| Open/closed | Call-syntax normalization by delimiter set, no new per-language branch/switch. |
| Liskov | No interface or fake contract changed. |
| Interface segregation | No interface changes. |
| Dependency inversion | No new external dependency. Watcher loop depends on the same fsnotify watcher and handler callback, with `debounceTimer`/`watchLoop` split into focused units. |

Known pre-existing issues not changed: `Agent.Run` is a large flat protocol
loop; prompt text lives inline in `buildSystemPrompt`.

## 5. Results

- **CI Test:** run `50723099657` on `ace6074` is **success** for all jobs:
  `sandbox`, `test`, `test (ollama_sdk)`, `python`, `extension`, `smoke`.
  Previous rerun `50574725494` had failed only `test (ollama_sdk)` on
  `TestDebounceGroupsEvents` (`1.31s`): `expected 1 handler call, got 2`.
- **CI E2E:** `50574725753` on `4f5c6f3` is **success** for both jobs
  (`e2e (aifinder)`, `e2e (cypress)`). On `ace6074`, run `50723602679`
  passed every step and report (all six aifinder questions, cypress, extension
  install/host/uninstall) but the job failed because the runner ran out of disk
  in the `actions/cache` post-save step (`No space left on device`, annotation
  on check-run `156521243198`). The workflow now restores the cache without
  saving (`3289f84`). Run `50726880497` on `3289f84`: cypress and all aifinder
  steps passed except `search-products-call`, where the 2 attempts answered
  `search_products` itself and a caller `hybrid_search` instead of callee
  `pg_search`; local graph query returns `pg_search` correctly. Generic
  caller/callee wording fix is in the working tree; new E2E run pending.
- **Local watcher evidence:** full unit/integration (`go test -count=1
  ./internal/... ./tests/unit/`) all packages ok; `internal/watcher`
  `-count=20` and `-race -count=5` ok; forced-pause old `1/20` failure vs new
  `0/20`.
- **Protocol gap:** two 30-run live batches, tool-call census, ledger and hand
  audit were not run on the local host; the CI E2E run is a regression check,
  not a 30-run rate measurement. Changed-path counter: scripted tests exercise
  4/4 query input rows and prompt-rule presence; live firing in a 30-run batch
  remains unmeasured.

## 6. Comparison with previous commit

- Local: forced-pause watcher harness old (`08d5c4f`/`4f5c6f3`) failed
  `1/20`, new candidate failed `0/20`. CI E2E moved from failure (`50572517309`
  question failures; `50574725753` first run aifinder extension download
  timeout) to both jobs success on rerun `50574725753`.
- CI Test `50723099657` on `ace6074` and `50726879041` on `3289f84`: all jobs
  success (includes `test (ollama_sdk)` where the watcher flake had failed
  twice).
- E2E on `ace6074` `50723602679`: all reports PASS but runner disk failure
  in `actions/cache` post-save, addressed by restore-only cache step.
- E2E on `3289f84` `50726880497`: disk failure gone; cypress and 5/6 aifinder
  questions pass; `search-products-call` exposed model caller/callee confusion
  (generic prompt/tool wording fix ready in working tree). Final E2E rerun
  pending; no Fisher/30-run comparison exists, so final sign-off is still
  pending.

## 7. Decision and artifacts

- Decision: **partial delivery**; issues 1–6 committed in `4f5c6f3`/
  `ace6074`, E2E cache fix committed in `3289f84`, Test green; caller/callee
  wording fix ready to commit through the normal pre-commit hook.
- Artifacts: worktree `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22`,
  binary `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22-bin`,
  forced-pause binaries `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/watcher-old.test`
  and `watcher-new.test`.
- Main checkout still holds the earlier uncommitted prototype edits (including
  watcher/plan-guard changes); it was left untouched per git safety rules.
- `origin/main` remains `08d5c4f`; `c22` is not merged, so `origin/c22` remains.
