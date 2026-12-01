# Post-C17 re-measure — `3596c9f` (2026-11-23)

Status: **complete.** This is a measurement of the delivered tree, not a change.
It exists to give C14 an honest baseline and to check that `3596c9f` still
behaves like the C17 batch when run again on the same machine.

## 1. Artifact identity

| Field | Value |
|---|---|
| Commit | `3596c9f` (worktree `$T/wt-c17`, clean) |
| Build | `go build -o $T/teammate-remeasure ./cmd/teammate` |
| Binary sha256 | `f7c0e95d42301eb78e419cb4da6990fee23d7f269ee9016b11b6b0c2acec8e52` |
| Previous sha256 | same value as the shipped C17 binary — the artifact is identical |
| Config | `$T/teammate-3b.yaml` (`qwen2.5:3b`, repo `configs/prompts`) |
| Corpus | `$T/project2`, 36 `.go` files (25 at the top level) |
| Index | `$T/project2/.teammate/index`, vector dated 2026-11-20; newer than every source file (2026-08-18) |
| Runner | copy of `c17-30run.py` with only `BIN` changed (`remeasure-30run.py`) |
| Batches | `$T/measure/rem-a`, `$T/measure/rem-b` (`.out`, `.err`, `summary.tsv`, logs) |

Before the batches:

- all six expected answer files exist (`command.go`, `args.go`,
  `bash_completionsV2.go`, `flag_groups.go`, `cobra.go`, `doc/man_docs.go`);
- the index is newer than the tree;
- the scripted-model smoke run read `command.go` with a project-relative path:
  `[agent] tool read_file took=0s ok`, `outcome: answer`, stdout
  `ParseFlags is defined in command.go`;
- Ollama 0.40.16 was warm (`qwen2.5:3b` loaded before run 1).

## 2. Results

| Batch | Correct | Clean | Wrong | Error | Empty | Median | Mean | Max |
|---|---|---|---|---|---|---|---|---|
| `rem-a` | 28/30 | 28/30 | 0 | 2 | 0 | 9.8 s | 14.7 s | 92.5 s |
| `rem-b` | 28/30 | 28/30 | 2 | 0 | 0 | 10.3 s | 13.3 s | 29.5 s |
| **combined** | **56/60** | **56/60** | **2** | **2** | **0** | **10.1 s** | **14.0 s** | **92.5 s** |

Per question (correct /6):

| Question | Correct | Wrong | Error |
|---|---|---|---|
| q1 `Execute` | 5/6 | 1 | 0 |
| q2 `ParseFlags` | 6/6 | 0 | 0 |
| q3 `PositionalArgs` | 6/6 | 0 | 0 |
| q4 `Command` struct | **3/6** | 1 | 2 |
| q5 `GenBashCompletionV2` | 6/6 | 0 | 0 |
| q6 `NoArgs` | 6/6 | 0 | 0 |
| q7 `MarkFlagsMutuallyExclusive` | 6/6 | 0 | 0 |
| q8 `GenManTree` | 6/6 | 0 | 0 |
| q9 `EnablePrefixMatching` | 6/6 | 0 | 0 |
| q10 `SetFlagErrorFunc` | 6/6 | 0 | 0 |

q4 is 1/3 in `rem-a` and 2/3 in `rem-b`. Every non-q4 answer is correct except
one q1 run.

## 3. Every non-clean run, hand-audited

| Run | Verdict | Class | Evidence |
|---|---|---|---|
| `rem-a/q4-r1` | ERROR | invented paths, C15 guard | Reads `cmd/cobra/cobra.go`, `github.com/spf13/cobra/cobra.go`, `main.go`; all missing; `outcome: stopped after 3 failed reads`; stdout empty |
| `rem-a/q4-r3` | ERROR | invented paths + max steps | Reads `cobra/command.go` twice and `cmd/cobra.go` (missing); one `unknown argument "package"; accepted: query, top_k` (C17 fired); `outcome: max steps (10) reached`; stdout empty |
| `rem-b/q1-r3` | WRONG | prose accepted without `<answer>` (C13 class) | Two calls, no `<answer>`: “the `main.Execute` method is found in the `main.go` file … likely defined in … `cmd/main.go`”; `outcome: reply accepted without <answer>` |
| `rem-b/q4-r1` | WRONG | answer without evidence / no file | Two searches, no `read_file`: “most probable file … `cobra/cmd` or `cobra/command`”; `outcome: answer`; expected `command.go` absent |

No raw `<tool` text, no unparsed tags, no malformed calls in 60 runs.

## 4. Tool census and timing

- 80 tool calls: 73 ok, 7 errors.
- ok: `search` 62, `graph_query` 7, `read_file` 4.
- errors: `read_file` 6 (`no such file`), `search` 1 (`unknown argument "package"`).
- mean steps 2.30 (`rem-a` 2.47, `rem-b` 2.13).
- max wall time 92.5 s is `rem-a/q4-r3` (max-steps loop); the next largest is
  37.4 s (`rem-a/q4-r1`). No suspended or timed-out runs.

## 5. Comparison with C17 (`3596c9f`, measured 2026-11-21)

| Metric | C17 batch | Re-measure | Delta |
|---|---|---|---|
| Answer-correct | 58/60 | 56/60 | −2 (inside ±3–4) |
| Clean | 58/60 | 56/60 | −2 |
| Wrong | 0 | 2 | +2 |
| Error | 2 | 2 | 0 |
| q4 | 5/6 | 3/6 | −2 (inside noise) |
| q1 | 5/6 | 5/6 | 0 |
| Mean steps | 2.38 | 2.30 | −0.08 |

Fisher's exact test on 56/60 vs 58/60 gives p = 0.68; the difference is not
evidence of a regression. The same two error classes remain (invented paths,
C15 guard), and the two wrong answers are the C13 class that was already known
to survive by design: 8 call-less prose endings were accepted, 6 correct and 2
wrong in this sample.

## 5.1 q4-only follow-up (30 runs)

The six q4 runs in the main batches are too few to separate “one bad run” from a
real rate. A dedicated 30-run q4 batch was run with the same binary, config and
corpus (`$T/measure/rem-q4`).

| Metric | Value |
|---|---|
| Correct | **18/30** |
| Clean | 18/30 |
| Wrong | 7 |
| Error | 5 |
| Median / mean / max | 27.4 s / 40.7 s / 96.5 s |
| Mean steps | 3.83 |
| Tool calls | 90 (66 ok, 24 errors) |
| Errors by tool | `read_file` 20, `search` 4 |

Cumulative q4 across the re-measure + follow-up: **21/36 = 58 %** (C17's q4 was
5/6, a 6-run sample).

The 12 misses are consistent:

- 5 errors: 4 invented-path stops (`cmd`, `cmd/command.go`, `main.go`,
  `src/github.com/spf13/cobra/command.go`, `cmd/root.go`) and 1 max-steps run
  after four successful reads;
- 7 wrong, all prose or answers without `command.go`: “cannot definitively
  identify”, “likely in the Cobra package”, “likely `util.go`”, “not defined in
  the codebase”, “part of the documentation”, and two “`main.go`/`pkg/cmd`”
  guesses;
- only 8 of 90 calls were `read_file`; 20 of 24 errors were invented
  `read_file` paths.

So q4 is not a one-run artifact: the 3B model usually does not receive the
`type Command struct` chunk, then either guesses a file or invents a path.

## 6. C14 gate and ranker check

The agreed gate was “C14 only if q4 is still below 6/6”. The re-measure gives
q4 **3/6**, so the gate is triggered. The ranking evidence is real:

- the q4 query's top-8 contains **no** `[type] Command` chunk; rank 1 is
  `[type] Group` in `command.go`, then `Help`, `doc/yaml_docs.go` (`cmdDoc`),
  README, `cmdOption`, `flagCompError`, `Parent`, `Root`;
- the declaration chunk exists — `[type] Command (command.go:50-260)`;
- it appears at rank 7 for `type Command struct`, rank 3 for
  `Command struct definition`, and outside the top 8 for the actual q4 wording.

However, the failures are not purely ranking failures:

- `rem-a/q4-r1` and `q4-r3` invented paths after search (C15/C17 class);
- `rem-b/q4-r1` answered prose without reading any file, despite `command.go`
  already being the top search result's file;
- the three correct q4 runs also answered from search only, without reading
  `command.go`.

The original review estimate for C14 was **0 to +2 answer-correct runs per 30**.
The q4-only batch makes that look conservative: 21/36 cumulative (58 %), and the
misses are dominated by answers produced without the declaration chunk. A
declaration boost (candidate 1 in `docs/agent-change-log.md` §9) is the
least-risk intervention with a concrete test, but it changes ranking for every
question and must prove “no question worse”.

## 7. Decision

**Measurement verdict:** `3596c9f` still passes the delivery bar — 56/60, 2
wrong, 2 errors, inside the C17 noise band.

**C14:** gate triggered and confirmed by the q4-only batch (q4 **21/36**, 58 %).
Recommendation: **implement candidate 1**, the declaration-shaped boost, because
the failures are dominated by answers produced without the `Command` declaration
chunk. Success criterion: q4 clearly above the 58 % baseline (target ≥ 5/6 in
the 60-run set) and **no other question worse**; a ranking change that gains q4
by losing q1/q2/q5/q7/q10 is rejected.

If that is approved, C14 follows `tester.md`: declaration-shaped boost in
`internal/index/hybrid.go`, ranker unit tests (q4 declaration above
`doc/yaml_docs.go`; q1/q2/q5/q7/q10 order unchanged), two fresh 30-run batches
and a report. Phase 6 (VS Code extension) comes after C14 lands or is rejected.

**Update 2026-11-23:** C14 was implemented and measured, then **rejected**. The
boost ranks the benchmark wording correctly, but no executed search query in the
60-run batch matched its trigger; the agent searches `"Command"`, whose top-8 is
documentation and is unchanged. See `docs/C14_change_result.md`. Phase 6 is next.
