# C8 change result — project root for the path tools

Date: 2026-11-19. Base: `e8d731f` (C1–C4 committed) plus C6, which the review
kept as a correctness rule (`docs/archive/C6_change_result.md` §8). Worktree
`$T/wt-c8`. Measured binary `$T/teammate-c8`, sha256
`afa3ccfd237a417e2f526bea9e80f2bd4e3b9b67e44a437e372acbbeff3dae6f`.

Status: **measured twice** on the shipped bytes (batches `c8a`, `c8b`).
**57/60 answer-correct, 57/60 clean**, versus **52/60** for the C6 tree. The
first attempt at measuring it was voided: it exposed a defect C8 itself had
introduced (§1.2), which is fixed and re-measured.

## 1. Issue addressed, before and after

### 1.1 The defect

`search` printed each result's absolute `FilePath`; `read_file` rejected every
absolute path (`validateAgentPath`). So the model was shown a path it was then
forbidden to read. It either gave up, retried absolute paths, or invented a
relative name.

Evidence in the C6 baseline (60 runs, §5.1 census): **18 `read_file` calls, 5
succeeded**; **6 rejections with `absolute paths not allowed` in 2 runs**; 7
`no such file` errors in 3 runs. `c6f/q5-r1` spent 4 steps on rejected
absolute reads, then read 4 files and still ran out of budget (max steps) — the
mismatch costs a step budget even when the model eventually recovers.

Same scripted reply to both binaries (`$T/fake_ollama.py`, fixture
`$T/smoke-abs.json`: reply 1 = `search "ParseFlags"`, reply 2 = `read_file` on
the **absolute** path `/…/project2/command.go:1867-1870`, reply 3 = answer):

```
C6 (3154adb9…)
  [agent] tool search took=4ms ok
  [agent] tool read_file took=0s error: absolute paths not allowed
  step 1 reqChars=2212

C8 (afa3ccfd…)
  [agent] tool search took=2ms ok
  [agent] tool read_file took=0s ok
  step 1 reqChars=1960
```

The prompt is 252 chars smaller because search now prints `command.go` instead
of the absolute path. stdout is identical (`ParseFlags is defined in
command.go`) and identical with tracing on and off
(`$T/smoke-abs.c8.on.out` / `.off.out`).

### 1.2 Defect introduced by C8 and fixed before measuring

The first C8 build (`87d26eb2…`) resolved the path to `root + rel` and passed
that to `os.Stat`/`os.ReadFile`, so the `*os.PathError` text contained the
absolute root:

```
[agent] tool read_file took=1ms error: stat /private/…/project2/cmd/add.go: no such file or directory
```

That leaks the root to the model and re-teaches absolute paths — exactly the
behaviour C8 exists to remove. `pathErrorCause` now unwraps `*os.PathError` and
the error names the project-relative path:

```
[agent] tool read_file took=0s error: cannot read cmd/nope.go: no such file or directory
```

`TestReadFileTool_ErrorDoesNotLeakRoot` pins it. Verified against the pre-fix
code in a scratch copy (fix reverted, test kept):

```
project_root_test.go:150: error "stat /var/folders/…/TestReadFileTool_ErrorDoesNotLeakRoot…/cmd/add.go:
  no such file or directory" leaks the project root "…/TestReadFileTool_ErrorDoesNotLeakRoot…"
--- FAIL: TestReadFileTool_ErrorDoesNotLeakRoot
```

The first batch (`29/30`, binary `87d26eb2…`) and the one run of the second
batch were **discarded**, both batch directories were cleared, and `c8a`/`c8b`
were re-run from zero on `afa3ccfd…`. The numbers below are the shipped bytes
only.

### 1.3 What C8 does not fix

- Search ranking: q4 (`Command` struct) is unchanged at 3/6 — see §6.
- Invented filenames: they are now rejected relatively, not absolutely; the
  model still invents `cmd.go` / `main.go` (4 `no such file` errors in 3 runs).
- Unknown tool arguments: the model sends `{"query": …, "path": "cmd/"}` to
  `search`, which has no `path` parameter; it is silently ignored, so five
  identical searches ran in `c8b/q4-r3`. This is pre-existing (5 C6 runs, 7 C8
  runs) and is not part of C8; flagged for a separate decision in §7.

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/tools.go` | `ReadFileTool.root` / `SearchTool.root`; `resolvePath` (absolute paths accepted only when inside the root, then `validateAgentPath`); `displayPath` (results printed relative to the root); `pathErrorCause` (no absolute path in tool errors) |
| `internal/agent/agent.go` | `projectRootSetter` interface; `Agent.SetProjectRoot` applies the root to every tool that implements it; no other loop change |
| `internal/router/router.go` | `Router.projectRoot` + `SetProjectRoot`; `RouteAgent` passes it to the agent |
| `cmd/teammate/query.go` | `filepath.Abs(opts.root)` once, passed to `SetProjectRoot` |
| `internal/agent/project_root_test.go` (new) | 18 cases in 8 test functions (§3) |

`git diff` against `e8d731f` (C6 included): 5 files, **+122/−29**, plus the two
new test files (`project_root_test.go` 226 lines, C6's `answer_order_test.go`
148 lines).

Path rules after the change:

| Input | Result |
|---|---|
| `command.go` | resolved against the project root |
| absolute path inside the root | converted to a relative path and read |
| absolute path outside the root | rejected: `path is outside the project` |
| `../secret.go`, `doc/../../secret.go` | rejected: `path contains '..'` |
| absolute path with no root configured | rejected: `absolute paths not allowed` (pre-C8 behaviour kept for direct tool use) |

## 3. Tests added

18 cases, 8 functions, all table-driven where the input is a path:

| Test | Asserts |
|---|---|
| `TestReadFileTool_ResolvePath` | 6 cases: relative kept, nested kept, absolute-inside→relative, absolute-outside rejected, `..` rejected, nested `..` rejected |
| `TestReadFileTool_AbsolutePathWithoutRootRejected` | direct tool use without a root still refuses absolute paths (no silent widening) |
| `TestReadFileTool_ExecuteFromRoot` | 2 cases: relative and absolute-inside both read real content through `Execute` |
| `TestReadFileTool_AbsolutePathOutsideRootRejected` | a real file outside the root cannot be read by absolute path, and the error does not print the outside path |
| `TestReadFileTool_ErrorDoesNotLeakRoot` | missing relative file: error names `cmd/add.go` and **does not contain the root** (fails on pre-fix code, §1.2) |
| `TestDisplayPath` | 5 cases: inside→relative, root→`.`, outside unchanged, relative unchanged, empty root unchanged |
| `TestSearchTool_ShowsPathsRelativeToRoot` | search output starts with `1. command.go:1-2` and contains no absolute root |
| `TestAgent_SetProjectRootReachesTools` | the agent wires the root into both `read_file` and `search` |

## 4. Old and new tests, full checks

All in `$T/wt-c8`:

| Check | Result |
|---|---|
| `gofmt -l .` | clean |
| `go build ./...` | OK |
| `go vet ./...` | OK |
| `go test -count=1 ./internal/... ./tests/unit/` | **15/15 packages ok** (all old tests + 8 new functions / 18 cases) |
| `go test -race ./internal/agent ./internal/router` | OK |
| `golangci-lint run` | **0 issues**. Earlier runs reported 6 `errcheck` findings from the **main checkout** — a stale golangci-lint cache keyed across worktrees; `golangci-lint cache clean` clears them and the touched code is unchanged |
| Rebuild at end | `afa3ccfd237a417e2f526bea9e80f2bd4e3b9b67e44a437e372acbbeff3dae6f`, unchanged |
| Scripted model, tracing on/off | stdout identical both ways; C6 rejects the absolute read, C8 reads it (§1.1) |
| Live run | q2 answered `command.go`; search → read path exercised (`$T/live-c8.err`) |

## 5. Results

Two 30-run batches, 10 questions × 3 runs, one at a time, same machine, model
`qwen2.5:3b` via `$T/teammate-3b.yaml`, corpus `$T/project2` (66 project
files, 77 including `.teammate/`, 36 `*.go`; the index built by the repair in
`docs/measurement-repair-result.md`). Artifacts: `$T/measure/c8a`,
`$T/measure/c8b` (`.out`, `.err`, `summary.tsv`), analysis
`$T/analyze_c8_vs_c6.py`.

### 5.1 Combined and per batch

| Batch | answer-correct | clean | wrong | error | empty | mean s | median s | max s |
|---|---|---|---|---|---|---|---|---|
| c8a (1) | 28/30 | 28 | 2 | 0 | 0 | 38.9 | 20.1 | 439.5 |
| c8b (2) | 29/30 | 29 | 0 | 1 | 0 | 40.2 | 28.5 | 250.1 |
| **C8 combined** | **57/60** | **57** | **2** | **1** | **0** | **39.5** | **24.1** | **439.5** |
| C6 (baseline, same corpus) | 52/60 | 52 | 6 | 2 | 0 | 28.5 | 19.2 | 143.4 |

Every non-clean run is q4; there are no empty answers and no panics.

Step and tool cost:

| Metric | C6 (60) | C8 (60) | Delta |
|---|---|---|---|
| mean steps/run | 2.58 | 2.40 | −0.18 |
| mean tool calls/run | 1.62 | 1.42 | −0.20 |
| tool errors | 14 (0.23/run) | **5 (0.08/run)** | −9 |
| `read_file` calls ok | 5/18 | 5/9 | calls halved |
| `absolute paths not allowed` | 6 (2 runs) | **0** | −6 |
| `no such file` | 7 (3 runs) | 4 (3 runs) | −3 |
| unknown tool `tool_name` | 1 | 1 | 0 (C12) |

Timing ledger (criterion 4 analogues): C6 wall 1709.0 s = steps 1678.4 (98.2 %)
+ tools 10.64 (0.62 %) + residual 20.0 (1.2 %). C8 wall 2373.0 s = steps 1838.8
(77.5 %) + tools 30.30 (1.28 %) + residual 503.6 (21.2 %).

The residual is one outlier: `c8a/q2-r3` took **439.5 s** wall with 21.8 s of
traced work — 417.5 s between process start and the first step (index/config
load outside the agent loop). The answer was correct, and it did not recur
(`c8b/q2-r3` 25.4 s). Excluding that run: wall 1933.5 s, residual 86.1 s
(4.5 %). Tools remain ~1.5 % of wall time; the extra wall time is LLM steps,
not the path change. Timing is not used for the verdict.

### 5.2 Per question (answer-correct /6, errors)

| Q | C6 | C8 | Verdict |
|---|---|---|---|
| q1 `Execute` | 4 | **6** | better |
| q2 `ParseFlags` | 6 | 6 | same |
| q3 `PositionalArgs` | 6 | 6 | same |
| q4 `Command` struct | 3 (err 1) | 3 (err 1) | same total, different causes (§5.3) |
| q5 `GenBashCompletionV2` | 5 (err 1) | **6** | better |
| q6 `NoArgs` | 6 | 6 | same |
| q7 `MarkFlagsMutuallyExclusive` | 6 | 6 | same |
| q8 `GenManTree` | 5 | **6** | better |
| q9 `EnablePrefixMatching` | 6 | 6 | same |
| q10 `SetFlagErrorFunc` | 5 | **6** | better |

**No question worse; four better.** q4 is now the only question below 6/6.

### 5.3 Every non-clean run, hand-audited

| Run | Verdict | What happened | Class |
|---|---|---|---|
| `c8a/q4-r2` | WRONG | 4 steps: `search "Command"`, `graph_query callees Command`, `search`; never called `read_file`. Answer: "the `Command` struct is not defined in the files we have analyzed" | **C14** — search/ranking, no path error |
| `c8a/q4-r3` | WRONG | 8 steps: 5 searches, one read of invented `main.go` (relative rejection), answer "likely defined in … `cmd.go` or `commands.go`" | **C14** (+ one invented name, C15 shape) |
| `c8b/q4-r3` | **ERROR** (max steps) | 10 steps: `graph_query`, then 6 searches of which 5 repeated the same query with an ignored `"path"` filter, read invented `cmd.go` (fails), then read `command.go` **successfully on the last step** and ran out of budget | **C14 + step budget**; the right file was one step away |

There is no unexplained run: 3 non-clean, 3 attributed, all q4.

Two observations worth recording:

- The `path` argument is silently dropped by `search` (no such parameter). Five
  identical searches in `c8b/q4-r3`; 15 occurrences across 7 C8 runs and 25
  across 5 C6 runs. Pre-existing, independent of C8, and a plausible cause of
  q4's step exhaustion.
- With C8 in place, q4's failures are no longer path failures: the model finds
  or names `command.go` but does not commit to it, or spends the budget
  searching. That is the defect C14 was written for, and it revives C14 from
  "conditional" to "needed".

### 5.4 Acceptance criteria and result

C8 had no numeric gate pre-registered in `docs/agent-change-log.md` (unlike C6
§7.2). The criteria below are recorded here for transparency; only the
mechanism criteria (2–5) follow directly from the defect, criterion 1 is the
regression floor.

| # | Criterion | Result | Verdict |
|---|---|---|---|
| 1 | answer-correct ≥ 52/60 (not worse than C6) | **57/60** | pass |
| 2 | absolute-path rejection class = 0 in 60 runs | **0** (was 6) | pass |
| 3 | `read_file` success ratio not worse, tool errors fall | 5/18 → 5/9; 14 → 5 | pass |
| 4 | no question worse; no new error class | 4 up, 6 same, 0 down; errors 2 → 1, same class (max steps) | pass |
| 5 | scripted before/after proves the swap; tracing does not change stdout | §1.1, stdout identical | pass |
| 6 | tool errors never print the project root | fixed and pinned by a test that fails on pre-fix code (§1.2) | pass |

## 6. Comparison with the previous commit

- Answer-correct **52 → 57** (Fisher p = **0.204**); clean 52 → 57; wrong 6 → 2;
  errors 2 → 1 (Fisher p = 1.000).
- The +5 is **outside the ±3–4 noise band** for a 30-run batch and points the
  right way, but it is not statistically significant at 60 runs. The report
  does not claim a measured win; it claims the defect is gone and nothing got
  worse.
- Mechanism evidence is the stronger part: the rejection class went 6 → 0, the
  `read_file` call count halved at the same success count, and the scripted
  before/after flips the exact failing call.
- q4 is the counter-example to "C8 fixes path errors": 3/6 in both trees,
  because its failures were never only path failures. With the noise removed,
  q4 now shows its true shape (C14).

Limits: 3B sampling dominates the totals; one batch (`c8a`) contains a 417 s
environment stall; tool-argument behaviour is unvalidated (§7).

## 7. Decision and artifacts

**Verdict: keep C8.** It removes the class it targets (absolute-path
rejections 6 → 0), does not make any question worse, cuts tool errors by 64 %
and steps by 0.18/run, and its own regression (root leak) is fixed, pinned and
re-measured. The total improvement is consistent with the mechanism but not
significant on 60 runs.

Delivery state: committed as **`fe21fdd`** on branch `c6-c8`, one commit for
**C6 + C8** (parent `e8d731f`), hook checks green, and **pushed to `main`** on
2026-11-20 (`e8d731f..fe21fdd`, fast-forward; `origin/main` = `fe21fdd`).

**Artifact note (2026-11-20).** A host restart cleared `$T` after this report
was written, including the worktrees, corpus and raw batches. The tree was
rebuilt from the recorded edit payloads and reproduces the measured sha256
`afa3ccfd…` exactly, so the committed source is the measured artifact. `$T/measure/c8a|c8b` files and step traces are gone; the per-run verdicts
survive in the session record and are summarised in §5, with every non-clean
run audited in §5.3. The reconstruction also matched the recorded diff: 5
files, +122/−29, both test files intact.

Next changes, in the approved order:

1. **C12** (unparsed call must not escape as the answer) — unchanged; the
   `tool_name` error appears once in each tree and is C12's class.
2. **C15** (invented paths, bounded read failures) — C8 supplies the root, so
   C15 now only has to handle near-miss names and the stop rule. Evidence:
   `c8a/q4-r3` (`main.go`), `c8b/q4-r3` (`cmd.go`).
3. **C14** (q4 answer) — **revived from conditional**: q4 is the only question
   under 6/6, and all three non-clean runs are q4 with the path noise gone.
4. **Planned as C17: search ignores unknown arguments.**
   `{"path": "cmd/"}` is silently dropped and the same query runs again (5
   times in `c8b/q4-r3`; 7 C8 runs, 5 C6 runs overall). C17 rejects arguments
   the tool does not implement and names the accepted ones; it does not add a
   path filter. Scheduled after C15 and before C14 — definition in
   `docs/agent-change-log.md` §9.

Artifacts: worktree `$T/wt-c8`; binary `$T/teammate-c8` sha256 `afa3ccfd…`;
batches `$T/measure/c8a`, `$T/measure/c8b`; drivers `$T/c8a-30run.py`,
`$T/c8b-30run.py`; analysis `$T/analyze_c8_vs_c6.py`; scripted fixtures
`$T/smoke-abs.json`, `$T/fake_ollama.py`; traces `$T/smoke-abs.c6.*`,
`$T/smoke-abs.c8.*`, `$T/live-c8.*`; regression proof in
`$T/wt-c8-prefix` (scratch copy, pre-fix `tools.go`).
