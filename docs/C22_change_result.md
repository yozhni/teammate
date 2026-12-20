# C22 change result

Status: **NOT DELIVERED — working tree only; live batches not yet run** (they run in CI, not on the local macOS workstation; no commit/push requested yet).

## 0. Setup

- Base commit: `08d5c4f` (`fix: index JS calls and report exact definitions honestly`).
- Worktree/branch: `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22`, branch `c22`.
- Build: `go build -o /private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22-bin ./cmd/teammate`.
- Binary sha256: `c8fe127b59974eb7130ef6db50f48c6608f3e87a95844dab6fe95b4f75879425`.
- Question set: `scripts/e2e/questions/cypress.json` (5) and
  `scripts/e2e/questions/aifinder.json` (5); model from earlier config
  `qwen2.5:3b` (`agent_model`), config example
  `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/cypress-local/e2e-config.yaml`.
- Corpus smoke/live runs: **not run yet** — they are executed in CI
  (`ubuntu-24.04` runner/container where the workflow installs Ollama and pulls
  the models), not on the local host. Requires commit/push and workflow dispatch.

## 1. Issues addressed — before and after

| # | Issue (CI source) | Before evidence | After evidence / status |
|---|---|---|---|
| 1 | `click-login-behavior` (E2E `50488207261`): attempt 1 answered from call site; attempt 2 returned only a plan | On base, prompt test fails: behavior/plan rules 0 times | Added general behavior + plan prompt rules. **No deterministic plan guard**: the phrase-list guard was removed because it was hardcoded language data; live E2E unverified. |
| 2 | `login-step-definition` (E2E `50488207261`): `loginPage.clickLogin()` matched no references | On base test: call with args returned 0 targets; property access returned 1 target. Old binary CLI: `No functions matching "loginPage.clickLogin()" found.` | New binary CLI: `clickLogin [function] ... Called by: login.js at .../cypress/e2e/step_definitions/login.js:27`. Regression test asserts 2 targets and caller file path for all 4 inputs. CI rerun pending. |
| 3 | `search-products-call` (E2E `50488207261`): wrong callee | Prompt had no callee rule | Added `graph_query` `action:"callees"` + optional `file` rule; prompt test fails on base, passes now. Live E2E unverified. |
| 4 | Test `test (ollama_sdk)`, "Enable SDK adapter": Go 1.26.11 vs ollama requires >=1.26.12 | `go-version: '1.26'` resolved stale 1.26.11 | Workflows use `go-version: 'stable'` + `check-latest: true`; no version literal. CI rerun pending. |
| 5 | Test job `test` cancelled after #4 | Matrix fail-fast | Resolved by #4 once CI reruns; no code change. |
| 6 | `TestDebounceGroupsEvents` (`49982488822`) | Expected 1 call, got 2 | **Not fixed / not reproduced.** Generation-counter change removed: it had no forced-branch evidence and did not explain filesystem events delivered after the debounce window. Needs reproduction on loaded Linux runner/trace. |

Not fixed: plan-only model replies can still occur if the model ignores the
prompt; #6 remains open; all live E2E/CI behavior is unverified until rerun.

## 2. What changed (file by file)

| File | Change |
|---|---|
| `internal/agent/agent.go` | Added three general prompt paragraphs: read definition body for behavior questions; use `graph_query` callees (+ optional `file`) for callee questions; do not reply with only a plan. Removed earlier hardcoded phrase-list guard. |
| `internal/graph/query.go` | `FindReferenceTargets` drops any bracketed tail (`(`, `[`, `{`) before `lastIdentifierSegment`, so call syntax with arguments does not resolve to an argument token. |
| `internal/graph/query_test.go` | Added `TestQuery_FindReferenceTargets_QualifiedInput` (exact failing trace input plus family rows). |
| `internal/agent/behavior_rules_test.go` | Added prompt regression test for the behavior, callee and plan rules. |
| `.github/workflows/test.yml` | Replaced `go-version: '1.26'` with `'stable'` + `check-latest: true` in 3 jobs. |
| `.github/workflows/feature-smoke.yml` | Same in feature-smoke job. |
| `internal/watcher/watcher.go` | Unchanged vs base (speculative change reverted in worktree). |

Risk: prompt-only attempt-2 handling is model-dependent; no deterministic
rejection of plan-only replies remains without hardcoded natural-language markers.

## 3. Tests added

| Test | Asserts |
|---|---|
| `TestQuery_FindReferenceTargets_QualifiedInput` | Bare, qualified, parenthesized-call and call-with-arguments inputs all resolve to the same 2 nodes and the `cypress/e2e/step_definitions/login.js` caller. Fails on base for 3 of 4 rows. |
| `TestSystemPrompt_BehaviorCalleeAndPlanRules` | Each new prompt rule appears exactly once. Fails on base (0 occurrences). |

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
| race | `go test -race -count=1 ./internal/graph ./internal/agent` | ok (graph 6.4s, agent 165.8s) |
| lint | `golangci-lint run` | 0 issues |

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
| Dependency inversion | No new external dependency; watcher speculative dependency/clock change removed. |

Known pre-existing issues not changed: `Agent.Run` is a large flat protocol
loop; prompt text lives inline in `buildSystemPrompt`.

## 5. Results

**Not run yet — CI pending.** The measurements belong in CI (container/Ubuntu
runner with Ollama installed by the workflow), not on the local macOS host. No
commit/push has been made yet, so no 30-run batches, tool-call census, ledger
or hand audit exist. Changed-path counter: scripted tests exercise 4/4 query
input rows and prompt-rule presence; live firing is unmeasured until CI runs.

## 6. Comparison with previous commit

**Pending CI.** No baseline/candidate 30-run batches and no Fisher comparison
yet; not signed off until the CI runs finish.

## 7. Decision and artifacts

- Decision: **not delivered**; review working tree first.
- Artifacts: worktree `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22`
  (uncommitted), binary `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22-bin`,
  patch backup `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/c22-working.patch`.
- Main checkout still holds the earlier uncommitted prototype edits (including
  watcher/plan-guard changes); it was left untouched per git safety rules.
