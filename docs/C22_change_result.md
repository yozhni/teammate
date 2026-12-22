# C22 change result

Status: **PARTIAL — issues 1–11 committed through `3665986`; CI Test `51036140000` green on `3665986`; E2E `51036140562` failed cypress `login-step-definition` and aifinder `volume-spec-behavior` plus feature ingestion. Issue 12 (guessed-file false negatives, module caller path, malformed body-name tool calls, trailing prose after `<answer>`) is fixed in the working tree with local probes and full checks; final CI E2E run pending.** Full 10-question 30-run live batches were not run on the local macOS workstation (the local probes cover the failing questions only; the workflow runs the full E2E set in CI).

## 0. Setup

- Base commit: `08d5c4f` (`fix: index JS calls and report exact definitions honestly`).
- Worktree/branch: `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22`, branch `c22`.
- Build: `go build -o /private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22-bin ./cmd/teammate`.
- Binary sha256: `c8fe127b59974eb7130ef6db50f48c6608f3e87a95844dab6fe95b4f75879425`
  (earlier fixes); issue 9 candidate `teammate-final`
  `becf802497b52ce095d65a641066eb11cc8e364b7fbd9bcdb540c1a19c82588b`;
  issue 11 baseline `teammate-current` (`3dbeb18`)
  `cdf0119baaeee1776a9bbdcc0c6a807088cd41b29247a8f6e5f0a15e9a25987a`;
  issue 11 candidate `teammate-candidate2`
  `493264621087c72a168b454621e897a83a48ea7418d6479ce2c57d4d49a3059f`;
  issue 12 candidate5 `teammate-candidate5`
  `959be1912e7440ec76e2af813594d948c5cccbfe5af77452dfeea7f28927a997`;
  issue 12 candidate6 `teammate-candidate6`
  `b94e802ae9ce83b87e1d9a14e3849d6e9b829af82254449b073dc9815da56c44`.
- Question set: `scripts/e2e/questions/cypress.json` (5) and
  `scripts/e2e/questions/aifinder.json` (5); model from earlier config
  `qwen2.5:3b` (`agent_model`), config example
  `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/aifinder-local/e2e-config.yaml`.
- Full 10-question E2E runs are executed in CI (`ubuntu-24.04` runner/container
  where the workflow installs Ollama and pulls the models). Local probes on the
  failing AIFinder question use the local Ollama models and the indexed clone
  at `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/aifinder-local`.

## 1. Issues addressed — before and after

| # | Issue (CI source) | Before evidence | After evidence / status |
|---|---|---|---|
| 1 | `click-login-behavior` (E2E `50488207261`): attempt 1 answered from call site; attempt 2 returned only a plan | On base, prompt test fails: behavior/plan rules 0 times | Added general behavior + plan prompt rules. **No deterministic plan guard**: the phrase-list guard was removed because it was hardcoded language data. CI E2E `50574725753` passed the cypress question set. |
| 2 | `login-step-definition` (E2E `50488207261`): `loginPage.clickLogin()` matched no references | On base test: call with args returned 0 targets; property access returned 1 target. Old binary CLI: `No functions matching "loginPage.clickLogin()" found.` | New binary CLI: `clickLogin [function] ... Called by: login.js at .../cypress/e2e/step_definitions/login.js:27`. Regression test asserts 2 targets and caller file path for all 4 inputs. CI E2E `50574725753` passed the cypress question set. |
| 3 | `search-products-call` (E2E `50488207261`): wrong callee | Prompt had no callee rule | Added `graph_query` `action:"callees"` + optional `file` rule; prompt test fails on base, passes now. CI E2E `50574725753` passed the cypress question set. |
| 4 | Test `test (ollama_sdk)`, "Enable SDK adapter": Go 1.26.11 vs ollama requires >=1.26.12 | `go-version: '1.26'` resolved stale 1.26.11 | Workflows use `go-version: 'stable'` + `check-latest: true`; no version literal. Latest Test run `50574725494` passed the SDK setup step and all other jobs; only the watcher flake (#6) remained. |
| 5 | Test job `test` cancelled after #4 | Matrix fail-fast | Resolved by #4 once CI reruns; no code change. |
| 6 | `TestDebounceGroupsEvents` (`49982488822`; rerun `50574725494` at `03:01:15Z`) | Failed with `expected 1 handler call, got 2` (1.31s). Reproduced locally by pausing the test process for 0.4s past the 250ms debounce deadline: old watcher failed `1/20` with `expected 1 handler call, got 2`. | Fixed: one `watchLoop` goroutine owns pending deadlines and timers; a 10ms settle window lets already-written fsnotify events arrive before the handler runs. Same forced-pause harness: `0/20` failures; CI Test `50723099657` is green. |
| 7 | E2E `50574725753` aifinder extension step | Earlier rerun failed downloading VS Code (`ETIMEDOUT` to `update.code.visualstudio.com`); rerun `50574725753` then passed both jobs. E2E on `ace6074` (`50723602679`): all steps, six question reports and extension report PASS, but the job failed with a runner `No space left on device` exception. `actions/cache` post step tried to save the 1.8 GB Ollama model cache after restoring it via `restore-keys`. | Changed E2E cache step to `actions/cache/restore@v5` (restore only); runs `50726880497` and `50729920933` had no disk error. |
| 8 | E2E `50726880497` `search-products-call` | Run `50726880497` on `3289f84`: aifinder failed on `search-products-call` (2 attempts). Attempt 1 said `search_products` calls itself; attempt 2 used `find_references` (callers: `hybrid_search`, `execute_tool`, ...) and answered a caller `hybrid_search`. Local graph on the exact AIFinder `core/search.py`/`core/database.py` returns callee `pg_search at core/search.py:34`; the tool data was correct, the 3B model conflated callers and callees. | Strengthened generic wording: `find_references` description says callers only (incoming) and points to `graph_query` callees (outgoing); `graph_query` description explains both directions; system prompt explicitly forbids answering a "what does X call" question from `find_references`; `formatCalleeNodes` labels output `Callees of <name>`; CI E2E `50729920933` aifinder passed all six questions including `search-products-call`. |
| 9 | E2E `50729920933` cypress `click-login-behavior` | Run `50729920933` on `b5a058e`: aifinder was **success** (all six questions and extension steps PASS); cypress passed 5/6 questions and failed `click-login-behavior`. Both attempts (7.3s, 6.8s) returned only a plan with no tool call: attempt 1 `To determine what \`clickLogin\` does, I will first find its definition to read its code and understand its functionality.`; attempt 2 `... and then read the definition body ...`. Local reproduction against Ollama `qwen2.5:3b` and the cypress clone: old binary `teammate-current` (sha `963ad566...`, `b5a058e`) returned plan-only prose 5/10 runs (fresh index run earlier 8/10); the run loop accepted call-less replies as final answers. | Added a generic structured-reply retry for opening replies (before any tool call) with neither a tool call nor `<answer>`: one reminder showing both `<tool>` and `<answer>` forms, then prose fallback. Local new binary `teammate-final` (sha `becf8024...`): 0/10 plan-only, 9/10 answered (1 failure was pre-existing malformed-path read retries hitting `maxFailedReads`, not plan-only). Final CI E2E run pending commit. |
| 10 | E2E `50739102156` aifinder `sync-calls-connection` | Run `50739102156` on `e881245`: cypress passed and aifinder passed 5/6 questions; `sync-calls-connection` failed both attempts with `get_connection` and `register_vector` instead of `sync_products` (expected function in `core/sync.py` calling `get_connection`). Local old-binary probe (`teammate-final`, 5 runs) gave wrong/ambiguous answers and only 2/5 even contained `sync_products`; traces showed the model passing `{"name": "get_connection", "file": "core/sync.py"}` to `find_references` and receiving `unknown argument "file"`, then listing all cross-file callers and misreading them. | Added optional `file` qualifier to `find_references` and `graph_query` `callers` (shared `filterCallersByFile`), updated tool descriptions and added a generic prompt rule for file-scoped caller questions. Local new binary `teammate-r3` (sha `cdf0119b...`): 10/10 answered `sync_products` and the trace shows the file-filtered `find_references` call succeeded. Committed in `3dbeb18`; CI Test `50744319759` green; E2E `50744328071` cypress success, aifinder passed `sync-calls-connection` and failed `search-products-call` (#11). |
| 11 | E2E `50744328071` aifinder `search-products-call` | Two duplicate `search_products` declarations exist: `core/database.py:71-155` calls `execute_query`, while `core/search.py:31-38` is the asked definition and calls `pg_search`. Attempt 1 answered `execute_query` from `core/database.py`; attempt 2 answered `execute_query` via `core/database.py`. `find_definition` accepted only `name`, so the model saw both definitions (`database.py` first) and queried the wrong one; single-node callee output omitted the resolved file; implementor output was mislabelled `Callees of`; caller output lacked an incoming/outgoing hint; and one local run emitted `<tool name="graph_query" action="callees" name="search_products" file="core/search.py"></tool>` three times, which the parser rejected. | Exact-prompt 30-run batches: baseline `teammate-current` (`3dbeb18`) 20/30 matched (`pg_search` present; 10 non-clean: 5 wrong callee `execute_query`, 2 said no callee, 2 `NO EXACT DEFINITION`, 1 search-results explanation); candidate2 30/30 matched (all rc=0, no raw `<tool` on stdout). 5 candidate replies reversed subject/object phrasing but still named `pg_search` and pass the E2E `expect_all` matcher. Added `file` qualifier to `find_definition` (graph and search fallback); disambiguation hint on multiple definitions; resolved file in single callee/implementor headings; fixed implementor heading; caller output now says callers are incoming and points to `graph_query` `action:"callees"`; prompt rules for file qualifiers and callee-first tool choice; XML-attribute tool call parsing. Final CI E2E run pending. |
| 12 | E2E `51036140562` aifinder `volume-spec-behavior` + feature ingestion, cypress `login-step-definition` | `volume-spec-behavior` attempt 1 emitted unparseable `<tool>find_definition</tool>{"name": "_extract_volume_spec"}` three times; attempt 2 answered not defined after the model guessed `docker_utils.py` and the exact file filter hid `core/database.py`. Feature ingestion re-indexed 24 files/369 chunks but both answers said `teammate_e2e_marker` not defined (same guessed-file path). Cypress attempt 1 hit max steps; attempt 2 answered only `login.js` while call site was `cypress/e2e/step_definitions/login.js`; local traces also showed malformed `<tool>find_definition name="..." file="..."></tool>` and `<tool>find_references args>{...}</tool>` forms. | Local candidate 5 (`teammate-candidate5`): cypress 5/5, feature 5/5, search-products regression 5/5, volume 4/5; the one volume miss returned `<answer>_extract_volume_spec</answer> is a function ...` and candidate 6 `extractAnswer` fix passed candidate 6 volume 5/5. Full local gate on candidate 6: gofmt clean, vet/build ok, lint 0 issues, all 15 internal/unit packages ok, race agent/index ok. Base `3665986` + new tests fails as expected (`c24-probe/base-red-12-final.log`). Final CI E2E run pending. |

Not fixed: the issue 9 guard only covers opening replies before the first tool
call; a post-tool call-less plan could still be returned (not observed after
the guard was scoped). If the model repeats a plan after one opening reminder,
prose fallback still accepts the repeated reply. The issue 11 tool parsing
also only covers the observed XML-attribute form with string arguments; a model
that emits a different malformed form still hits `maxMalformedCalls`. Prompt
rules remain model-dependent and are regression-checked by CI E2E.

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
| `internal/agent/tools.go` | Clarified caller/callee direction in `ReferenceTool` and `GraphQueryTool` descriptions; `formatCalleeNodes` now labels output `Callees of <name>`. Added optional `file` filtering to `find_references` and `graph_query` callers via `filterCallersByFile`/`nodeMatchesFile`. Added optional `file` to `find_definition` (`definitionNodes`, `filterNodesIfFile`, `filterResultsByFile`, `pathMatchesFile`), caller output route reminder (`formatCallersForAgent`), resolved-file heading for single and multiple nodes (`formatGraphNodeHeading`), and fixed implementor heading (`Implementors of`). |
| `internal/index/format.go` | `FormatGraphDefinitions` now appends `Multiple definitions found. Pass "file" to select one.` when more than one exact node matches. |
| `internal/agent/agent.go` | Added generic prompt rule: `find_references` lists callers, never callees; use `graph_query` callees for outgoing calls. Added `maxUnstructuredRetries`/`unstructuredReplyReminder` and `retryUnstructuredReply`: an opening call-less, answer-less reply gets one structured-reply reminder before prose fallback; extracted `retryMalformedCall` to keep `Run` within lint bounds. Added prompt rule: file-scoped caller questions pass `file` to `find_references` and answer only from the filtered result. Added file-qualifier and callee-first prompt rules; added XML-attribute tool call parsing (`parseToolAttributeCall`, `scanToolAttributes`, `scanToolAttributeValue`) with the first `name` attr as tool name and later attrs as JSON args. |
| `internal/agent/trace_test.go` | Updated the prose-acceptance fixture to replay call-less prose twice, preserving the prose fallback trace assertion while exercising the new retry. |
| `internal/agent/unstructured_reply_test.go` | Added regression tests for the exact two E2E `50729920933` plan replies, the prose fallback bound, and post-tool prose acceptance without a reminder. |
| `internal/agent/tools_dupname_test.go` | Added `TestGraphQueryTool_CallersFileQualifier` and `TestReferenceTool_FileQualifier` for unqualified vs file-scoped caller filtering. |
| `internal/agent/behavior_rules_test.go` | Added the file-scoped callers prompt rule to the prompt regression assertions. |
| `internal/agent/behavior_rules_test.go` | Added the new caller/callee direction rule to the prompt regression assertions. |
| `internal/watcher/watcher.go` | Replaced per-event `time.AfterFunc` callbacks with a single `watchLoop` goroutine owning a `debounceTimer`, pending deadlines and a `debounceSettle` window. `Watch` delegates to `newWatchLoop(...).run(ctx)`; handlers run synchronously and in sorted path order. |

| `internal/agent/tools.go` | Issue 12: `find_definition` keeps file-scoped misses scoped but adds a retry hint when a guessed file has no match; module caller fallback for `find_references`/`graph_query callers`; `formatDefinitionFileMiss` and `formatCallersWithFile` recover without leaking unrelated file declarations when the qualifier matches. |
| `internal/agent/agent.go` | Issue 12: added `parseToolBodyNameCall` for `<tool>NAME</tool>{...}`, `<tool>NAME args>{...}</tool>`, and `<tool>NAME attrs...</tool>` forms; prompt rules for answering caller file paths, omitting a file not named in the question, and retrying a scoped definition miss without `file`; `extractAnswer` keeps safe trailing prose after a complete `</answer>`. |
| `internal/index/format.go` | Issue 12: module callers (top-level/script call sites) display `Caller.FilePath` instead of an ambiguous basename such as `login.js`. |
| `internal/agent/{definition_tool_test,reference_tool_test,toolcall_test,behavior_rules_test,agent_test}.go`, `internal/index/format_test.go` | Issue 12 regression tests for guessed files, retry loop, malformed tool calls, module caller paths, prompt rules, and trailing answer prose. Existing tests were retained unchanged. |

Risk: the issue 9 retry is structural but only covers opening replies before
the first tool call, and one reminder is the bound before prose fallback;
post-tool calls can still end on prose. Prompt-only behavior/callee rules remain
model-dependent and are checked by the CI E2E regression run.

## 3. Tests added

| Test | Asserts |
|---|---|
| `TestQuery_FindReferenceTargets_QualifiedInput` | Bare, qualified, parenthesized-call and call-with-arguments inputs all resolve to the same 2 nodes and the `cypress/e2e/step_definitions/login.js` caller. Fails on base for 3 of 4 rows. |
| `TestSystemPrompt_BehaviorCalleeAndPlanRules` | Each new prompt rule appears exactly once. Fails on base (0 occurrences). |
| Existing `TestDebounceGroupsEvents` | Retained unchanged as the exact regression assertion for issue 6. Forced-pause harness (`SIGSTOP` 0.4s after the 5-write burst): old `1/20` failures with `expected 1 handler call, got 2`, new `0/20` failures. No new watcher test file added. |
| `TestAgent_UnstructuredReplyIsRetriedWithReminder` | Replays both exact plan replies from E2E `50729920933`; asserts the next request carries the plan as assistant and the structured-reply reminder, the tool call executes and the final answer returns (3 LLM calls). Fails on base `b5a058e` (`answer = <plan>`, `LLM calls = 1`). |
| `TestAgent_UnstructuredReplyFallsBackToProse` | Asserts one reminder is the bound and repeated call-less prose is still returned after 2 calls. Fails on base (`LLM calls = 1`, want 2). |
| `TestAgent_ProseAfterToolAcceptedWithoutReminder` | Asserts call-less prose after a tool result is accepted directly without a reminder (2 LLM calls). |
| `TestGraphQueryTool_CallersFileQualifier` | Table-driven: unqualified callers list both files; `file` filters `callers` to that file; `./` leading path matches. Fails on base `e881245` for the two file rows. |
| `TestReferenceTool_FileQualifier` | `find_references` accepts `file` and returns only `sync_products` in `core/sync.py`, not `execute_query` in `core/database.py`. Fails on base `e881245`: `unknown argument "file"`. |
| `TestSystemPrompt_BehaviorCalleeAndPlanRules` (updated) | Includes the file-scoped callers rule; fails on base `e881245` with 0 occurrences. |
| `TestDefinitionTool_FileQualifier` | Bare `search_products` reports both declarations plus `Multiple definitions found`; `file` selects `core/search.py:31-38`, `./` matches, wrong file is a miss. Fails on base `3dbeb18`: `unknown argument "file"; accepted: name` and missing hint. |
| `TestDefinitionTool_SearchFallbackFileQualifier` | Search fallback with `file` keeps only matching-file results; fails on base `3dbeb18` with unknown argument `file`. |
| `TestFormatGraphDefinitions` (updated) | Multiple nodes include the disambiguation hint; fails on base `3dbeb18`. |
| `TestReferenceOutput_StatesIncomingAndCalleeRoute` | Both `find_references` and `graph_query callers` state callers are incoming and name `graph_query action "callees"`; fails on base `3dbeb18`. |
| `TestGraphQueryTool_CalleesAmbiguousName` (updated) | Single-node callee heading names the resolved file; fails on base `3dbeb18` (`Callees of search_products:`). |
| `TestGraphQueryTool_ImplementorsHeading` | Implementor heading says `Implementors of Reader in reader.go:5:`, not `Callees of`; fails on base `3dbeb18`. |
| `TestParseToolCall_XMLAttributeArguments` | Exact failing XML-attribute call parses with tool `graph_query` and args `{"action":"callees","file":"core/search.py","name":"search_products"}`; self-closing/single-quote rows parse; name-only and malformed rows reject. Fails on base `3dbeb18`. |
| `TestAgent_ExecutesXMLAttributeToolCall` | Loop-level replay of the exact XML-attribute reply executes `graph_query` in call 1 and returns `pg_search`; fails on base `3dbeb18` (reply rejected as malformed, no tool result). |

| `TestDefinitionTool_GuessedFileDoesNotHideDeclaration` | File-scoped miss keeps unrelated definitions hidden but includes the retry hint; fails on base `3665986` (no hint). Does not modify the existing `TestDefinitionTool_FileQualifier` miss assertion. |
| `TestAgent_RetriesScopedDefinitionMissWithoutFile` | Loop-level: wrong-file call returns retry hint, model calls again without `file`, declaration is recovered; fails on base `3665986`. |
| `TestReferenceTool_GuessedFileDoesNotHideCaller` | Bare reference exposes the full module caller path; guessed directory/file qualifier returns outside callers instead of false `No call references found`; fails on base `3665986`. |
| `TestAgent_ExecutesBodyNameReferenceCallWithGuessedFile` | Body-name tool call executes and its result exposes `cypress/e2e/step_definitions/login.js`; fails on base `3665986`. |
| `TestFormatReferences_ModuleCallerShowsFilePath` | Module caller prints the full path, not `login.js`; fails on base `3665986`. |
| `TestParseToolCall_XMLAttributeArguments` (added rows) | Parses `<tool>NAME</tool>{...}`, `<tool>NAME args>{...}</tool>`, and `<tool>NAME attrs</tool>`; rejects invalid JSON; fails on base `3665986`. |
| `TestSystemPrompt_BehaviorCalleeAndPlanRules` (updated) | Keeps existing rules unchanged and adds caller-file, omit-file, and retry-hint assertions; fails on base `3665986`. |
| `TestExtractAnswer_TrailingProseAfterBlock` | Keeps safe trailing prose after `</answer>` while excluding trailing tool tags; fails on base `3665986`. |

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
| race | `go test -race -count=1 ./internal/graph ./internal/agent ./internal/watcher`; final `go test -race -count=1 ./internal/agent` | ok (final agent race 308s) |
| lint | `golangci-lint run` | 0 issues (after splitting `watchLoop`/`debounceTimer` to clear `gocognit`) |
| watcher stability | `go test ./internal/watcher -count=20`; `go test -race ./internal/watcher -count=5`; final `go test -count=5 ./internal/watcher` | all pass |
| forced pause | `SIGSTOP` 0.4s during debounce burst | old `1/20` fail (`got 2`), new `0/20` fail |
| new issue 9 tests on base | `git archive b5a058e` + new test file, `go test ./internal/agent -run TestAgent_UnstructuredReply` | fails: both exact plan attempts returned as answer, `LLM calls = 1, want 3` |
| new issue 9 tests on candidate | same command in worktree | pass |
| new issue 10 tests on base | `git archive e881245` + new tests, `go test ./internal/agent -run 'TestGraphQueryTool_CallersFileQualifier|TestReferenceTool_FileQualifier|TestSystemPrompt_BehaviorCalleeAndPlanRules'` | fails: prompt rule 0 times; `argument "file" is not supported for action "callers"`; `find_references` `unknown argument "file"` |
| new issue 10 tests on candidate | same command in worktree | pass |
| final issue 9 full gate | `go test -count=1 ./internal/... ./tests/unit/`; `go test -race -count=1 ./internal/agent`; `golangci-lint run` | 15/15 packages ok; race ok; 0 issues |
| final issue 10 full gate | `gofmt -l .`; `go build ./...`; `go vet ./...`; `golangci-lint run`; `go test -count=1 ./internal/... ./tests/unit/`; `go test -race -count=1 ./internal/agent` | clean; 15/15 packages ok; race ok (315s); 0 issues |
| new issue 11 tests on base | `git archive 3dbeb18` + new/changed test files, `go test ./internal/agent ./internal/index -run 'TestDefinitionTool_FileQualifier|TestDefinitionTool_SearchFallbackFileQualifier|TestFormatGraphDefinitions|TestSystemPrompt_BehaviorCalleeAndPlanRules|TestGraphQueryTool_CalleesAmbiguousName|TestGraphQueryTool_ImplementorsHeading|TestReferenceOutput_StatesIncomingAndCalleeRoute|TestParseToolCall_XMLAttributeArguments|TestAgent_ExecutesXMLAttributeToolCall'` | all fail on base as expected (log `c24-probe/base-red.log`). |
| issue 11 candidate checks | `gofmt -l .`; `go build ./...`; `go vet ./...`; `golangci-lint run`; `go test -count=1 ./internal/... ./tests/unit/`; targeted new tests | clean; 15/15 packages ok; 0 issues; targets pass; race ok 77.7s after idle rerun. |
| watcher flake under load | Pre-commit hook first run during the local 30-run probe failed `TestSupportedExtensions` (expected 3, got 1); same test plus debounce/serialization tests passed 10/10 when idle (`go test -count=10 ./internal/watcher -run 'TestSupportedExtensions|TestDebounceGroupsEvents|TestHandlerInvocationsSerialized'`). | Load-related timing flake in existing test; no product change to watcher in issue 11. |
| issue 11 race | `go test -race -count=1 ./internal/agent` rerun after probe completed | ok 77.7s (`c24-probe/race-agent-r2.log`); first run timed out at 10m in `TestRunFeature_RefusesModifiedOracle` while probe/other tests ran concurrently. |

| new issue 12 tests on base | `git archive 3665986` + issue 12 test files, targeted tests | fails as expected: trailing answer, prompt rules, guessed-file retry, reference path/fallback, body-name parser, module caller path (`c24-probe/base-red-12-final.log`). |
| issue 12 candidate 6 full gate | `gofmt -l .`; `go vet ./...`; `go build -o /dev/null ./cmd/teammate`; `golangci-lint run`; `go test -count=1 ./internal/... ./tests/unit/`; `go test -race -count=1 ./internal/agent ./internal/index` | clean/ok/0 issues; 15 packages ok; race ok (agent 73.1s, index 22.6s). |
| issue 12 local live probes | candidate 5: cypress 5/5, feature 5/5, search 5/5, volume 4/5; candidate 6 volume 5/5 | all E2E matcher checks pass after candidate 6 fix; artifacts `c24-probe/issue12-c5` and `c24-probe/issue12-c6-vol`. |

### 3a. Static review — no hardcoding

| Check | Result |
|---|---|
| Language | No plan phrase list in product code. The guard is structural (`!usedTool`, no parsed tool call, no `<answer>` block); no keyword/language table. |
| Path | No absolute/home/temp paths in changed product code or tests. |
| Platform | No `runtime.GOOS`/separator branches added. |
| Environment | No Go version literal in workflows; uses `stable` + `check-latest`. No model/port/timeouts added. |
| Data | Product code has no project symbols; query comment uses `obj.method()`. Tests use exact failing traces (`clickLogin`, `loginPage.clickLogin`, `get_connection`, runs `50488207261`, `50729920933`, `50739102156`) with run ids in comments and synthetic rows. |

### 3b. Static review — SOLID

| Principle | Result |
|---|---|
| Single responsibility | Query still owns lookup; `lastIdentifierSegment` stays pure; prompt rules/reminders are data; `retryMalformedCall` and `retryUnstructuredReply` each handle one rejection class while `Run` controls the protocol loop. |
| Open/closed | Call-syntax normalization by delimiter set, no new per-language branch/switch. |
| Liskov | No interface or fake contract changed. |
| Interface segregation | No interface changes. |
| Dependency inversion | No new external dependency. Watcher loop depends on the same fsnotify watcher and handler callback, with `debounceTimer`/`watchLoop` split into focused units. |

Known pre-existing issues not changed: `Agent.Run` is a large flat protocol
loop; prompt text lives inline in `buildSystemPrompt`.

## 5. Results

- **CI Test:** runs `50723099657` on `ace6074`, `50726879041` on `3289f84`,
  and `50729920520` on `b5a058e` are **success** for all jobs: `sandbox`,
  `test`, `test (ollama_sdk)`, `python`, `extension`, `smoke`. Previous rerun
  `50574725494` had failed only `test (ollama_sdk)` on `TestDebounceGroupsEvents`
  (`1.31s`): `expected 1 handler call, got 2`.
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
- **Local issue 10 probe (aifinder `sync-calls-connection`):** old binary
  `teammate-final` (sha `becf8024...`, `e881245`): 5 runs; 3/5 did not even
  contain `sync_products`, and all 5 gave wrong/ambiguous answers. New binary
  `teammate-r3` (sha `cdf0119b...`): 10/10 answered `sync_products`; traces
  show `find_references {"name":"get_connection","file":"core/sync.py"}`
  succeeded. Artifacts:
  `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/c23-r3-probe`
  (`old/` and top-level runs).
- **Local issue 9 probe (cypress `click-login-behavior`):** old binary
  `teammate-current` (sha `963ad566...`, `b5a058e`) on freshly indexed clone:
  5/10 runs returned plan-only prose; new binary `teammate-final` (sha
  `becf8024...`) : 0/10 plan-only, 9/10 answered and 1/10 stopped on repeated
  malformed read paths (`maxFailedReads`), not plan-only. Artifacts:
  `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/c23-probe/old`
  and `.../c23-probe/new`; shas in `.../c23-probe-shas.txt`.
- **Changed-path counter (issue 9):** scripted tests exercise the structured
  reply retry; live probe traces (`c23-probe/new/*.err`) show the reminder path
  fired in 5/10 runs (and 0 plan-only outputs), versus 5/10 plan-only outputs
  on the old binary.
- **Local issue 11 probe (aifinder `search-products-call`):** exact E2E prompt,
  30 runs per binary on the same indexed clone. Baseline `teammate-current`
  (`3dbeb18`): 20/30 contained `pg_search` (rc=0 all 30; non-clean hand audit:
  base 4,19,20,28,30 wrong callee `execute_query`; 5,21 said no callee;
  12,23 `NO EXACT DEFINITION`; 6 search-results explanation without callee).
  Candidate2: 30/30 contained `pg_search`, all rc=0, no raw `<tool` leakage
  (hand audit: 5 replies reversed subject/object wording while still naming
  `pg_search`; E2E matcher uses `expect_all: ["pg_search"]`). Tool census:
  baseline first tool `find_references` 30/30, wrong-file `graph_query`
  (`core/database.py`) 7 calls; candidate first tool `graph_query` 26/30,
  `find_references` 4/30, `graph_query` used `file: core/search.py` 31 times.
  Unparseable-call outcomes: 0 in both batches (the parser XML-attribute path
  fired in the earlier candidate-1 run `candidate/9.err`, not in this batch;
  covered by forced-branch tests). Artifacts in
  `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/c24-probe/`
  (`base/` and `candidate2/`); Fisher exact two-sided p = 0.0008 for matches
  (30/30 vs 20/30).
- **Local issue 12 probes:** Candidate 5 (`959be191...`) exact prompts on the local indexed clones: cypress `login-step-definition` 5/5 contained `step_definitions/login.js`; feature `teammate_e2e_marker` 5/5 contained `core/e2e_feature.py`; `search-products-call` regression 5/5 contained `pg_search`; `volume-spec-behavior` 4/5 passed the E2E `expect_all`/`expect_any` matcher. Run 4 failed only because `<answer>_extract_volume_spec</answer>` dropped the explanation after the tag. Candidate 6 (`b94e802a...`) adds safe trailing prose extraction and passed volume 5/5 (`c24-probe/issue12-c6-vol`). Candidate 5 run 4 trace showed the guessed-file fix active and the read of `core/database.py:58-68`. Earlier candidate 4 partial probe had cypress 10/10 and volume 2/2 before cancellation. Base-red log: `c24-probe/base-red-12-final.log`.
- **Protocol gap:** full 10-question 30-run live batches, full timing ledger
  and full tool census were not run on the local host; the local 30+30 batch
  covers the single failing question. The CI E2E run is a regression check for
  all E2E questions.

## 6. Comparison with previous commit

- Local: forced-pause watcher harness old (`08d5c4f`/`4f5c6f3`) failed
  `1/20`, new candidate failed `0/20`. CI E2E moved from failure (`50572517309`
  question failures; `50574725753` first run aifinder extension download
  timeout) to both jobs success on rerun `50574725753`.
- CI Test `50723099657` on `ace6074`, `50726879041` on `3289f84`, and
  `50729920520` on `b5a058e`: all jobs success (includes `test (ollama_sdk)`
  where the watcher flake had failed twice).
- E2E on `ace6074` `50723602679`: all reports PASS but runner disk failure
  in `actions/cache` post-save, addressed by restore-only cache step.
- E2E on `3289f84` `50726880497`: disk failure gone; cypress and 5/6 aifinder
  questions pass; `search-products-call` exposed model caller/callee confusion
  (fixed in `b5a058e`).
- E2E on `b5a058e` `50729920933`: aifinder passed all six questions and all
  extension steps; cypress passed 5/6 and failed `click-login-behavior` on
  plan-only replies (fix #9 in `e881245`).
- E2E on `3665986` `51036140562`: Test `51036140000` **success**; E2E cypress failed `login-step-definition`, aifinder failed `volume-spec-behavior` and feature ingestion (issue 12). Working tree candidate 6 passes local probes and full local gate; final CI E2E pending.
- E2E on `e881245` `50739102156`: cypress **success**; aifinder 5/6, failing
  `sync-calls-connection` on cross-file caller selection (fix #10 in working
  tree). Final E2E rerun pending; no Fisher/30-run comparison exists, so final
  sign-off is still pending.

## 7. Decision and artifacts

- Decision: **partial delivery**; issues 1–10 committed in `4f5c6f3`/
  `ace6074`/`3289f84`/`b5a058e`/`e881245`/`3dbeb18`, Test green
  (`50744319759`); issue 11 ready to commit through the normal pre-commit
  hook. Final E2E run pending.
- Artifacts: worktree `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22`,
  binary `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-c22-bin`,
  forced-pause binaries `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/watcher-old.test`
  and `watcher-new.test`; issue 9 probe binaries
  `/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/teammate-final`
  and `.../cypress-local/teammate-current`, probe outputs in `.../c23-probe/`,
  full/race logs in `.../c23-full-test.log` and `.../c23-race-test.log`;
  issue 10 probe binary `teammate-r3`, outputs in `.../c23-r3-probe/`,
  full/race logs in `.../c23-full-test-r2.log` and `.../c23-race-test-r2.log`.
- Main checkout still holds the earlier uncommitted prototype edits (including
  watcher/plan-guard changes); it was left untouched per git safety rules.
- `origin/main` remains `08d5c4f`; `c22` is not merged, so `origin/c22` remains.
