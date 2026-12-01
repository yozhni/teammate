# C15 change result — invented paths get a correction, and a bounded read budget

Date: 2026-11-21 (batches started 2026-11-20, host suspended mid-run). Base
commit `c44a10b` (the `tester.md` commit; its code is identical to `2315cb8`,
C12). Measured binary: `$T/teammate-c15`, sha256
`4f724eef9b2d5f7f550a2c59de571a8a51730874ec02df0dd05d6dd335571c86`
(rebuilt at the end: identical). Branch `c15` in `$T/wt-c15`, uncommitted:
`agent.go` +60/−8, `tools.go` +171/−0, new `read_failure_test.go`.

Status: **delivered** as `7ae1a5d` on 2026-11-21. Verdict: **keep as a correctness and
robustness guard**, with one criterion miss reported in §6: the 60-run batches
did not exercise the change at all, and answer-correct came out 3 lower than the
C12 baseline (55/60 vs 58/60, Fisher p = 0.44).

The corpus was already repaired and still matches the C4–C12 baseline:
`$T/project2` is 66 project files / 36 `.go` (77 files including
`.teammate/` state), all six target files present, index newer than the tree,
`tester.md` §0 smoke with this binary: `search ok` → `command.go`, exit 0,
12 s.

## 1. Issue addressed, before and after

**The defect.** `read_file` rejects an invented path and says only "no such
file", so the model guesses again. In `c12b/q4-r1` that cost five reads and all
ten steps (max-steps error, no answer). In `c8b/q4-r3` and `c6g/q4-r2` the same
shape appears with `cmd/command.go`, `cmd.go`, `third_party/…`.

### Scripted model, model held constant

Same bytes to both binaries, corpus `$T/project2`, fake Ollama on port 11502.
The "adaptive" server reads the tool error and answers with the suggested file
when a suggestion is present; "always-invent" never stops guessing.

| Fixture | `teammate-c12` (`2315cb8`) | `teammate-c15` (this change) |
|---|---|---|
| one invented read `path/to/cobra.go`, then a fixed answer | `error: cannot read path/to/cobra.go: no such file or directory` | same, plus `; closest existing paths: cobra.go` |
| adaptive: read until a suggestion, then answer | never gets a hint → **10 steps, exit 1**, `max steps (10)` | **2 steps, exit 0**, stdout `cobra.go` |
| always-invent | **10 steps, exit 1**, `max steps (10)` | **3 reads, exit 1**: `agent could not read 3 files in a row; last error: cannot read cmd/command.go: …; closest existing paths: command.go` |

The second row is the point of the change: the correction turns an infinite
guessing loop into one retry. The third row is the backstop when the model
ignores it. Both runs printed nothing on stdout on the failure path, so the C12
raw-output class is not reintroduced.

### Real-run counts

| Metric | C12 baseline (60) | C15 (60) |
|---|---|---|
| runs where a suggestion was shown | n/a (code absent) | **0** |
| runs stopped by the read budget | n/a | **0** |
| `read_file` errors | 9 | **3** |
| max consecutive failed reads in a run | 5 | **2** |

So the batch proves the change is inert when the model names unrelated files
(`path/to/first_file.go`, `path/to/third_file.go` have no near match) and no
run reaches the budget. The value is carried by the fixtures above, exactly as
C12's was: the class occurred in the previous batches, not in this one.

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/tools.go` | On a missing file, the tool error now lists up to **3** existing project-relative paths ("closest existing paths"). Matching is by exact base name (case-insensitive), path suffix, or Levenshtein distance ≤ 2 on the base name; ranking is score, then path length, then lexical. The lookup walks the root with a **10 000-entry cap** and skips `.git`, `.hg`, `.svn`, `.teammate`. No index is consulted, so generated/unindexed files stay readable. Helpers: `missingFileError`, `suggestPaths`, `walkProjectFiles`, `rankSuggestions`, `pathMatchScore`, `editDistance`. |
| `internal/agent/agent.go` | `maxFailedReads = 3`. The loop counts consecutive failed `read_file` calls; a successful read resets the count; at the third failure it returns `agent could not read N files in a row; last error: …` (truncated to 200 bytes on a rune boundary) instead of continuing to max steps. The tool branch moved into `runToolCall` + `trackReadFailure` so `Run` stays under the lint complexity limit. |
| `internal/agent/read_failure_test.go` | New regression file, 7 tests (§3). |

**Two evidence-based deviations from the written proposal, both documented
rather than silent:**

1. **Stop at 3, not 2.** The proposal said "after 2". `c12b/q9-r1` failed the
   same invented path twice and then answered correctly; `c15a/q3-r1` in this
   batch did the same (`path/to/first_file.go`, `path/to/third_file.go`, then a
   correct search-backed answer). A hard stop at 2 would have converted those
   correct runs into errors. The stop is therefore at 3, with the suggestion
   doing the work at failure 1.
2. **Existence-inside-root was already enforced.** `checkFileSize` has stat'ed
   the path since C8, and `resolvePath` rejects `..` and absolute paths outside
   the root, so the proposal's first bullet needed only a test pinning the
   "unindexed file is readable" rule, not new containment code. The containment
   check stays lexical: a symlink inside the root that points outside is still
   followed. No measured run did that; resolving symlinks was not added because
   it would change behaviour for legitimately symlinked projects without
   evidence for the class.

## 3. Tests added

| Test | What it asserts | On `c44a10b` |
|---|---|---|
| `TestReadFileTool_MissingFileSuggestsNearMisses` (4 subtests) | `path/to/cobra.go` → `cobra.go`; `vendor/…/cobra/command.go` → `command.go`; `cmd/command.go` → `command.go`; `internal/doc/man_docs.go` → `doc/man_docs.go`; error never contains the root | **fails**: "want near-match suggestions" |
| `TestReadFileTool_SuggestionCountCapped` | five equally close names produce at most 3 suggestions plus the missing path | passes (guard) |
| `TestReadFileTool_NoSuggestionsForUnknownName` | `main.go` with no similar file stays a plain error | passes (guard) |
| `TestReadFileTool_ReadsUnindexedFile` | generated file readable with no index entry | passes (pins the requirement) |
| `TestAgent_MissingReadErrorSuggestsExistingPath` | end-to-end: the tool result the model sees names `cobra.go`, then the answer is `cobra.go` | **fails**: tool result has no suggestion |
| `TestAgent_StopsAfterRepeatedFailedReads` | 8 invented reads end in an error after exactly 3 LLM calls, empty stdout | **fails**: returns `done` after 8 reads |
| `TestAgent_TwoFailedReadsStillAllowAnswer` | two failed reads, then `<answer>cobra.go</answer>` still succeeds | passes (guards the q9-r1 shape) |

The three failing tests are the regression proof; the other four pin behaviour
that must not regress while the new rule is in place.

## 4. Old and new tests, full checks

In `$T/wt-c15` at `c44a10b` + the change:

| Check | Command | Result |
|---|---|---|
| format | `gofmt -l .` | 0 files |
| build | `go build ./...`, `go build -o /dev/null ./cmd/teammate` | OK |
| vet | `go vet ./...` | OK |
| unit + integration | `go test -count=1 ./internal/... ./tests/unit/` | **15/15 packages ok** |
| race | `go test -race -count=1 ./internal/agent` | OK |
| lint | `golangci-lint run` | **0 issues** (the first version tripped `gocognit` 28/28 and `nestif`; `runToolCall`, `trackReadFailure`, `walkProjectFiles` and `rankSuggestions` fixed it) |
| artifact | rebuild `teammate-c15` at the end | sha256 `4f724eef…`, identical to the measured binary |
| stdout parity | all 60 `.out` files searched for `<tool` | 0 |
| leak check | grep `/private/` in all 60 `.err` files | 0 |

## 5. Results

Two 30-run batches, one at a time, 10 questions × 3 runs, `$T/teammate-3b.yaml`,
`qwen2.5:3b`, `TEAMMATE_DEBUG=1`. Artifacts: `$T/measure/c15a`,
`$T/measure/c15b`.

### 5.1 Batches

| Batch | answer-correct | clean | wrong | error | empty | mean s | median s | max s |
|---|---|---|---|---|---|---|---|---|
| c15a | 28/30 | 28 | 2 | 0 | 0 | 148.3¹ | 14.9 | 1570.1¹ |
| c15b | 27/30 | 27 | 3 | 0 | 0 | 90.9¹ | 17.8 | 1381.2¹ |
| **combined** | **55/60** | **55** | **5** | **0** | **0** | **119.6¹** | **17.3** | **1570.1¹** |
| C12 baseline (same corpus) | 58/60 | 58 | 1 | 1 | 0 | 15.1 | 10.9 | 91.1 |

¹ **Host sleep contaminated six runs.** `c15a/q7-r3`, `q8-r1`, `q8-r2`,
`q8-r3` and `c15b/q10-r2`, `q10-r3` have residuals of 559–1554 s with 2 steps —
the process was suspended, not slow (the date rolled to 2026-11-21 during the
batch). Excluding them: c15a n=26 mean 15.1 / median 13.6 / max 30.6; c15b
n=28 mean 25.8 / median 17.5 / max 121.9; combined n=54 mean 20.6 / median
15.9 / max 121.9. All six affected runs answered correctly. Timing is not
comparable across batches in this series (C8's mean carries a 439.5 s outlier,
C6's median is 19.2 s, C12's 10.9 s), and the change adds no LLM step; its only
cost is the bounded suggestion walk, measured at 2 ms in the traces.

### 5.2 Per question (answer-correct /6, errors)

| Q | C12 | C15 | Verdict |
|---|---|---|---|
| q1 `Execute` | 6 | 6 | same |
| q2 `ParseFlags` | 6 | 5 | −1 (answer does not name the file) |
| q3 `PositionalArgs` | 6 | 6 | same |
| q4 `Command` struct | 4 (err 1) | **2** (err 0) | −2, still worst |
| q5 `GenBashCompletionV2` | 6 | 6 | same |
| q6 `NoArgs` | 6 | 6 | same |
| q7 `MarkFlagsMutuallyExclusive` | 6 | 6 | same |
| q8 `GenManTree` | 6 | 6 | same |
| q9 `EnablePrefixMatching` | 6 | 6 | same |
| q10 `SetFlagErrorFunc` | 6 | 6 | same |

q4's two correct runs both read `command.go`; the four failures never read it
(§5.3). That is the C14 failure C15 does not address.

### 5.3 Every non-clean run, hand-audited

| Run | Verdict | What happened | Class |
|---|---|---|---|
| `c15a/q4-r1` | WRONG | 2 searches, no read; "the `Command` struct is likely defined in the `commands.go` file within the `cmd` package. For a definitive answer, we would need to review…" | **C14** |
| `c15a/q4-r3` | WRONG | 2 searches, no read; "the `Command` struct is defined in the Cobra package … we can look at the `go.mod` file again" | **C14** |
| `c15b/q2-r3` | WRONG | one outside-root read rejected, then `command.go` read **ok**; reply prints the `ParseFlags` body but never names `command.go` | **C14** (answer never names the file) |
| `c15b/q4-r2` | WRONG | 2 searches + `graph_query`, no read; "no nodes were found matching `cobra.Command` … might not be directly imported" | **C14** |
| `c15b/q4-r3` | WRONG | 1 search + 2 `graph_query`, no read; "`site/content/user_guide.md` does not have any direct dependencies … unable to identify the file" | **C14** |

Five non-clean runs, all attributed, no "misc", no error and no empty run. None
is a C15 shape: no run reached three failed reads, and none of the invented
names had a near match, so the new error text never appeared.

### 5.4 Tool census and timing ledger

| Metric | C12 (60) | C15 (60) |
|---|---|---|
| calls ok | 76 — `search` 65, `graph_query` 7, `read_file` 4 | 78 — `search` 63, `graph_query` 11, `read_file` 4 |
| tool errors | 9 — all `read_file` | **3** — all `read_file`, 2 runs |
| `read_file` attempts | 13 | 7 |
| mean steps/run | 2.40 | 2.35 |
| mean tool calls/run | 1.42 | 1.35 |

The three read errors are `path/to/first_file.go`, `path/to/third_file.go`
(no near match → unchanged message) and one absolute path outside the root
(the C8 rejection). All messages are relative; **0** contain the root.

Ledger (all runs): wall 7176.1 s = steps 1185.3 (16.5 %) + tools 10.26 (0.14 %)
+ residual 5980.5 (83.3 %) — the residual is the host sleep, not compute.
Excluding the six suspended runs the ledger is unremarkable (steps dominate,
tool time <1 %).

## 6. Comparison with the previous commit

Baseline `2315cb8`/`c44a10b`, same corpus, same questions: **58/60**.

| | C12 | C15 | Delta |
|---|---|---|---|
| answer-correct | 58 | **55** | −3 |
| clean | 58 | 55 | −3 |
| wrong | 1 | 5 | +4 |
| error | 1 | **0** | −1 |
| empty | 0 | 0 | 0 |

- Fisher on 55/60 vs 58/60: **p = 0.439**; q4 2/6 vs 4/6: **p = 0.567**. Both
  inside the ±3–4 noise band.
- **The change did not run in any of the 60 runs** (0 suggestions shown, 0
  guard firings; the only code paths that differ from C12 fire on a missing
  path with a near match or on the third consecutive failed read). The −3 is
  sampling variation in the model, not an effect of this code. That is also why
  the pre-declared "CORRECT not lower than baseline" criterion is not met on
  the raw numbers: the criterion compares two samples of a model whose output
  varies by ±3–4 per batch, while the change under test was inert.
- The one error in C12 was the invented-path loop this change bounds; it did not
  recur here, so error 0 is not evidence of the guard either.
- **Median time criterion (+10 %) is not evaluable** on this data: six runs were
  host-suspended. No run spent an extra step because of C15, and the suggestion
  walk measured 2 ms.
- The change's evidence is the fixture table in §1: a model that uses the hint
  finishes in 2 steps instead of failing at 10, and a model that ignores it is
  stopped after 3 reads instead of 10.

## 7. Decision and artifacts

**Verdict: keep as a correctness/robustness guard.** It gives the model a way
to correct an invented path (3 suggestions, bounded walk, no index), stops the
max-steps burn when it does not, and the two-failure allowance is proven on
real runs (`c12b/q9-r1`, `c15a/q3-r1`). The honest limits: the batches did not
exercise it, answer-correct was 55/60 vs 58/60 (noise, p = 0.44), and the
timing criterion could not be evaluated because the host slept mid-batch.

Delivery: committed as **`7ae1a5d`** on branch `c15`, parent `c44a10b`, hook
checks green (vet, build, lint 0 issues, unit tests), and **pushed to `main`**
on 2026-11-21 (`c44a10b..7ae1a5d`, fast-forward; `origin/main` = `7ae1a5d`).

Artifacts: worktree `$T/wt-c15`; binary `$T/teammate-c15` sha256 `4f724eef…`;
batches `$T/measure/c15a`, `$T/measure/c15b`; driver `$T/c15-30run.py`; scripted
fixtures `$T/measure/c15-smoke/` (`old-one`, `new-one`, `old-adaptive`,
`new-adaptive`, `old-always-invent`, `new-always-invent`), servers
`$T/fake_ollama.py`, `$T/fake_ollama_c15.py`, config
`$T/fake-ollama-11502.yaml`; corpus and index `$T/project2`.

Retention (`tester.md` §8): C15 landed as `7ae1a5d`, so the last three delivered
commits are C6+C8 (`fe21fdd`), C12 (`2315cb8`) and C15 (`7ae1a5d`);
`docs/C4_change_result.md` has been moved to `docs/archive/`.
