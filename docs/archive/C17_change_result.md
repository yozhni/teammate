# C17 change result — reject unknown tool arguments instead of silently ignoring them

Date: 2026-11-21 (batches ran 2026-11-21; report finished 2026-11-22). Base
commit `7ae1a5d` (C15). Measured binary:
`$T/teammate-c17`, sha256
`f7c0e95d42301eb78e419cb4da6990fee23d7f269ee9016b11b6b0c2acec8e52`
(rebuilt at the end: identical). Branch `c17` in `$T/wt-c17`, delivered as
`3596c9f`: `tools.go` +6/−6, new `argdecode.go` (55 lines), new
`strict_args_test.go` (175 lines).

Status: **delivered** as `3596c9f` on 2026-11-22, pushed to `main`. Verdict:
**keep as a schema-correctness
guard.** The 60-run batches did not send a single unknown argument (0
rejections), so the change was inert there; the attribution evidence is the
scripted fixture, and two of the pre-declared batch criteria are literally
missed on raw numbers (§6). Every miss belongs to the invented-path class
(C8/C14/C15), not to this change.

## 1. Issue addressed, before and after

**The defect.** All three tools decoded with `json.Unmarshal`, which silently
drops keys that are not in the destination struct. `search` has no `path`
parameter, yet the model sent one and received the same unfiltered list, so it
concluded the filter had not been applied and sent it again. `c8b/q4-r3`
(ERROR, max steps) repeated the identical unfiltered `search "Command cmd"`
**five times** with different `path` values before its first `read_file`;
across the C8 batches that is **7 runs / 15 occurrences** (`docs/archive/C8_change_result.md`
§5.3 and §7). C15's 60 runs and the 60 runs measured here contain **zero** such
calls, so this report attributes the fix through the fixture, exactly as the
C12 and C15 reports did for their classes.

### Scripted model, model held constant

Same reply bytes to both binaries; corpus `$T/project2`; fake Ollama on port
11502 proxies embedding requests to the real Ollama so `search` actually
succeeds (the plain zero-vector stub makes every similarity call fail, which
would hide whether the call ran). Chat replies are scripted.

| Fixture | `teammate-c15` (`7ae1a5d`) | `teammate-c17` (this change) |
|---|---|---|
| sends `{"query":"GenManTree","top_k":8,"path":"doc/"}`, then the corrected call without `path`, then the answer | **2 searches, both ok**, exit 0, stdout `doc/man_docs.go` | **1 rejection**: `unknown argument "path"; accepted: query, top_k`, then 1 search ok, exit 0, **same stdout** |
| sends the `path` call **three times**, then the answer | 3 searches ok, 0 errors, 4 steps, exit 0 | 3 rejections, 3 tool errors, **still 4 steps**, exit 0, same stdout |
| tracing off (`TEAMMATE_DEBUG` unset) on the first fixture | — | exit 0, stdout **byte-identical** to the traced run; stderr empty (10 bytes) |

The second row is the risk case from the proposal, measured: a model that
refuses to drop the harmless key spends the same number of steps it already
spent re-sending the ignored call; strict decoding does not add a step, it
turns a silent no-op into an error that names the accepted keys. No extra loop
guard was added, because no loop was observed in the 60-run batch (§5) and the
proposal's fallback (descriptions only) was conditional on a loop.

### Real-run counts

| Metric | C8 evidence (old tree) | C15 (60) | C17 (60) |
|---|---|---|---|
| unknown-argument rejections | code absent (calls silently ran) | 0 (code absent) | **0** |
| runs with a repeated unknown argument | 7 | n/a | **0** |
| missing-required rejections | code absent | n/a | **0** |

The class did not occur in this sample. The batch therefore neither confirms nor
refutes criterion 1; the fixture and the unit tests carry it.

**What this does not fix.** Search ranking (C14), invented path
normalisation (C8) and the C15 read budget, and malformed tool names
(`q8-r2` sent `<tool name="tool_name" args>…`, which the parser accepts and
dispatch rejects as `unknown tool`). The two non-clean runs here are both the
invented-path class: `q4-r3` tried `cobra/command.go`, then
`github.com/spf13/cobra/command.go` twice; `q1-r1` sent
`github.com/spf13/cobra/command.go` three times. C15's suggestion fired on 7 of
the 9 `read_file` errors (`closest existing paths: command.go`), and its
3-failure guard stopped both repeated-path runs, so neither burned the full
step budget.

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/argdecode.go` | New `decodeArgs(args, dst, accepted, required)`. Unmarshals into `map[string]json.RawMessage` first, so it can (a) collect keys outside `accepted`, sort them, and name the first one in `unknown argument "key"; accepted: a, b`; (b) check each `required` key is present, not `null`, and not `""`, with `missing required argument "key"; accepted: a, b`; (c) only then unmarshal into the typed struct with the existing `parse args: …` wrapping for wrong value types. `isBlankJSONArg` implements the absent/null/empty-string test. No accepted list is longer than three keys, so the error text stays small and never echoes the argument blob. |
| `internal/agent/tools.go` | The three decoders call `decodeArgs` instead of `json.Unmarshal`: `search` accepts `query, top_k` (none required), `read_file` accepts `path, start_line, end_line` (`path` required), `graph_query` accepts `action, name` (`action` required). |
| `internal/agent/strict_args_test.go` | New table-driven regression file, 11 subtests in 3 tests (§3). |

**Deviations from the written proposal, both deliberate:**

1. **Map-first decoding instead of `DisallowUnknownFields`.** The proposal asked
   for `json.Decoder.DisallowUnknownFields()`, but its error is
   `json: unknown field "path"` — it cannot name the accepted keys, which is
   the point of the change. The map pass produces the same rejection with the
   key list, and the final typed unmarshal still rejects wrong value types.
2. **Key names are now case-sensitive.** `encoding/json` matches struct fields
   case-insensitively, so `{"Query": …}` used to work. Under the map-first
   schema it is an unknown argument. That is intentional — the model is told
   the exact lowercase keys — and no measured run sent a capitalised key. A
   whitespace-only string (`"path": "  "`) is not treated as missing; it falls
   through to path resolution and fails there as a directory/path error.

`search` still has no `path` filter; the proposal explicitly kept that out of
scope. The JSON shapes are otherwise unchanged.

## 3. Tests added

Table-driven, exact shapes from the traces and from the proposal:

| Test | What it asserts | On `7ae1a5d` |
|---|---|---|
| `TestToolArgs_RejectsUnknownArgument` (3 subtests) | `search` + `path` (the `c8b/q4-r3` shape) names `path` and `accepted: query, top_k`; `read_file` + `file` names `file` and the three read keys; `graph_query` + `depth` names `depth` and `action, name` | **fails** all 3 |
| `TestToolArgs_RejectsMissingRequired` (3 subtests) | `read_file` without `path`, with `""`, and `graph_query` without `action` name the field and the accepted keys | **fails** all 3 |
| `TestToolArgs_ValidArgumentsUnchanged` (5 subtests) | query only, query + `top_k`, read `path` only, read + line range, graph `action` + `name` all still work | passes (guard) |

Verified on a detached worktree at `7ae1a5d` with only the new test file
copied in: **6 failing subtests, 5 passing guard subtests**, then all 11 pass
with the change. The pre-change failures are not cosmetic: `read_file` without
`path` reached the filesystem as `read .: is a directory` and `graph_query`
without `action` returned a successful empty result.

## 4. Old and new tests, full checks

In `$T/wt-c17` at `7ae1a5d` + the change:

| Check | Command | Result |
|---|---|---|
| format | `gofmt -l .` | 0 changed Go files (the only hit is the pre-existing vendored `tests/testdata/gin/binding/binding_nomsgpack.go`) |
| build | `go build ./...`, `go build -o /dev/null ./cmd/teammate` | OK |
| vet | `go vet ./...` | OK |
| unit + integration | `go test -count=1 ./internal/... ./tests/unit/` | **15/15 packages ok** |
| full suite | `go test -count=1 ./...` | no `FAIL` lines |
| race | `go test -race -count=1 ./internal/agent` | OK |
| lint | `golangci-lint run` | **0 issues** |
| artifact | rebuild `teammate-c17` at the end | sha256 `f7c0e95d…`, identical to the measured binary |
| stdout parity | all 60 `.out` files searched for `<tool` | 0 |
| leak check | grep `/private/` in all 60 `.err` files | 0 |
| fixture parity | tracing on vs off | stdout byte-identical |

## 5. Results

Two 30-run batches, one at a time, 10 questions × 3 runs, `$T/teammate-3b.yaml`,
`qwen2.5:3b`, `TEAMMATE_DEBUG=1`. Artifacts: `$T/measure/c17a`,
`$T/measure/c17b`. Corpus checks before the first run: 36 project `.go` files,
all six target files present, index newer than the tree, live 3B smoke read
`args.go` with a project-relative path (exit 0).

### 5.1 Batches

| Batch | answer-correct | clean | wrong | error | empty | mean s | median s | max s |
|---|---|---|---|---|---|---|---|---|
| c17a | 29/30 | 29 | 0 | 1 | 0 | 14.2 | 10.2 | 43.3 |
| c17b | 29/30 | 29 | 0 | 1 | 0 | 16.9 | 12.2 | 55.7 |
| **combined** | **58/60** | **58** | **0** | **2** | **0** | **15.5** | **11.5** | **55.7** |
| C15 baseline (`7ae1a5d`) | 55/60 | 55 | 5 | 0 | 0 | 119.6¹ | 17.3¹ | 1570.1¹ |

¹ C15's timing is contaminated by six host-suspended runs; its no-sleep median
is 15.9 s (n=54). C17 had no suspended run (residual 10.2 s total over 60 runs,
1.1 % of wall), so mean 15.5 s / median 11.5 s is normal and close to C12's
15.1 s / 10.9 s.

### 5.2 Per question (answer-correct /6, errors)

| Q | C15 | C17 | Verdict |
|---|---|---|---|
| q1 `Execute` | 6 | **5** (err 1) | −1: invented path, C15 guard stopped it |
| q2 `ParseFlags` | 5 | **6** | +1 |
| q3 `PositionalArgs` | 6 | 6 | same |
| q4 `Command` struct | 2 (err 0) | **5** (err 1) | +3, still the worst together with q1 |
| q5 `GenBashCompletionV2` | 6 | 6 | same |
| q6 `NoArgs` | 6 | 6 | same |
| q7 `MarkFlagsMutuallyExclusive` | 6 | 6 | same |
| q8 `GenManTree` | 6 | 6 | same |
| q9 `EnablePrefixMatching` | 6 | 6 | same |
| q10 `SetFlagErrorFunc` | 6 | 6 | same |

q4's five correct runs answered from search results; only one of them
(`c17a/q4-r2`) actually read `command.go` after an invented-path retry. The
error run `q4-r3` read `cobra.go`, then invented `cobra/command.go` and
`github.com/spf13/cobra/command.go`. q1's miss never read the file.

### 5.3 Every non-clean run, hand-audited

| Run | Verdict | What happened | Class |
|---|---|---|---|
| `c17a/q4-r3` | ERROR | 2 searches ok, `read_file cobra.go` ok, then `cobra/command.go` (error + hint `command.go`), `github.com/spf13/cobra/command.go` **twice** (same error + hint three times in total) → C15 guard stops at 3 failed reads, exit 1, empty stdout | **C14** (invented path), bounded by C15 |
| `c17b/q1-r1` | ERROR | 3 searches ok, then `github.com/spf13/cobra/command.go` **three times**; every error carried `closest existing paths: command.go`; C15 guard stops at 3, exit 1 | **C14** (invented path), bounded by C15 |

Two non-clean runs, both attributed, no "misc", no wrong answer, no empty run.
Neither is a C17 shape: no unknown argument was sent in either trace. Both are
the same q4/q1 invented-path failure seen in C8 and C12, now with C15's hint and
bound holding the cost to 6–7 steps instead of 10.

### 5.4 Tool census and timing ledger

| Metric | C15 (60) | C17 (60) |
|---|---|---|
| calls ok | 78 — `search` 63, `graph_query` 11, `read_file` 4 | 75 — `search` 65, `read_file` 8, `graph_query` 2 |
| tool errors | 3 — all `read_file` | **10** — `read_file` 9 + `unknown tool` 1 |
| unknown-argument rejections | n/a | **0** |
| repeated-unknown pairs | n/a | **0** |
| mean steps/run | 2.35 | 2.38 |
| mean tool calls/run | 1.35 | 1.42 |

The 10 tool errors are all pre-existing classes, not this change: 6 `read_file`
errors are the two guard-stopped runs (3 each), 3 are recovered invented reads
in clean runs (`q4-r2` one, `q8-r2` two), and 1 is `q8-r2`'s
`unknown tool: tool_name`. All messages are relative; **0** contain the root.

Ledger (all runs): wall 932.1 s = steps 917.0 (98.4 %) + tools 4.94 (0.53 %) +
residual 10.2 (1.1 %). Tool time is under 1 % and the change adds no LLM step;
its only cost is one map pass per tool call, which is below trace resolution
(`took=0s` on the rejected calls).

## 6. Comparison with the previous commit

Baseline `7ae1a5d` (C15), same corpus, same questions: **55/60**.

| | C15 | C17 | Delta |
|---|---|---|---|
| answer-correct | 55 | **58** | +3 |
| clean | 55 | 58 | +3 |
| wrong | 5 | **0** | −5 |
| error | 0 | 2 | +2 |
| empty | 0 | 0 | 0 |

Fisher on 58/60 vs 55/60: **p = 0.439**; q4 5/6 vs 2/6: **p = 0.242**. Both are
inside the ±3–4 noise band. Because the change fired **0 times**, the +3 cannot
be attributed to it — it is model sampling, and the same is true of the +2
errors and the q1 miss.

**Pre-declared criteria, stated literally:**

1. *No repeated unknown argument after one rejection* — **met, but vacuously**:
   no run sent an unknown argument at all. The fixture shows the intended
   retry: one rejection, then a successful corrected search.
2. *Answer-correct not worse* — **met** (58 ≥ 55). *Mean steps not higher* —
   **not met by 0.03** (2.38 vs 2.35, two extra steps across 60 runs); with 0
   firings this cannot be an effect of the change, but the raw number is above
   the baseline, so it is reported as a miss rather than argued away.
3. *No question worse* — **not met**: q1 5/6 vs 6/6, a C15-guard error on
   repeated invented paths. *Tool errors do not rise* — **not met** in count
   (10 vs 3); every one belongs to a pre-existing class and **none** is a C17
   rejection. The rise is concentrated in the invented-path class (9 vs 3).
4. *Tests* — **met**: 6 subtests fail on the base, all pass after the change,
   plus 5 guard subtests.
5. *Scripted fixture* — **met**: one rejection, one successful search, run
   completes, stdout identical with tracing on and off.

## 7. Decision and artifacts

**Verdict: keep as a schema-correctness guard.** Silently dropping a filter is
the worst of the three behaviours: the model cannot tell that its filter did not
run. The change makes the rejection explicit, names the accepted keys, and no
longer reaches the filesystem for a missing required field. The honest limits:
the 60-run batch did not exercise it (0 rejections), so answer-correct 58/60 is
not evidence for it; the step-count criterion is 0.03 above the baseline; and
the error count rose with an unrelated class.

**Residual risk.** A model that always adds a harmless key now spends a step per
call on the rejection. The always-path fixture shows the step count is the same
as before (4 steps: 3 calls + answer), because the old binary also spent a step
per repeated call — it just returned unfiltered results. A whitespace-only
required value still falls through to path resolution; no measured run sent one.

Delivery: committed as **`3596c9f`** on branch `c17`, parent `7ae1a5d`, hook
checks green (vet, build, lint 0 issues, unit tests), and **pushed to `main`**
on 2026-11-22 (`7ae1a5d..3596c9f`, fast-forward; `origin/main` = `3596c9f`).

Artifacts: worktree `$T/wt-c17`; base worktree for the regression proof
`$T/wt-c17-base`; binary `$T/teammate-c17` sha256 `f7c0e95d…`; batches
`$T/measure/c17a`, `$T/measure/c17b`; driver `$T/c17-30run.py`; audit script
`$T/c17-audit.py`; scripted fixtures `$T/measure/c17-smoke/`
(`new-trace`, `new-notrace`, `always-old`, `always-new`), replies
`$T/c17-retry.json`, `$T/c17-always-path.json`, server
`$T/fake_ollama_proxy.py`; corpus and index `$T/project2`.

Retention (`tester.md` §8): C17 landed as `3596c9f`, so the last three delivered
commits are C12 (`2315cb8`), C15 (`7ae1a5d`) and C17 (`3596c9f`). The C6+C8
report (`fe21fdd`) has been moved to `docs/archive/`; the C12, C15 and C17
reports stay in `docs/`.
