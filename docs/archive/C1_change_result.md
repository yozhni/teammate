# C1 change result — `printQueryResult`

Date: 2026-11-17. Nothing committed. This file records the isolated test of
**C1 only**; it is not a test of the full working tree.

## 1. What C1 is

**Problem:** `query --agent` computed an answer but never printed it. `runQuery`
ended with a bare `fmt.Println()`, so the user saw a blank line. The answer was
dropped by the print path, not missing from the model.

**Change (only this, on a clean `HEAD` export):**

`cmd/teammate/query.go`
```diff
-	fmt.Println()
+	if err := printQueryResult(os.Stdout, opts.useAgent, result.Response); err != nil {
+		return fmt.Errorf("print answer: %w", err)
+	}
```
plus:
```go
// printQueryResult writes the final answer. Streamed answers were already
// printed chunk by chunk, so only a newline is written; agent answers are
// returned whole and must be printed here.
func printQueryResult(w io.Writer, useAgent bool, response string) error {
	if useAgent {
		_, err := fmt.Fprintln(w, response)
		return err
	}
	_, err := fmt.Fprintln(w)
	return err
}
```
and the `io` import. Test added: `cmd/teammate/query_output_test.go`
(`TestPrintQueryResult`).

**What was tested:** `$T/c1only` = `git archive HEAD` + the change above.
`diff` against `HEAD` showed no other source difference.
Binary: `$T/teammate-c1only`, sha256
`52b0c1c0ddcce1b776704e0d3f1a306d3672c9f739a47c8a193cdcd5b4ec7462`.

**What was NOT in the tested tree:** C2–C10 and W1–W7. No debug trace
(`TEAMMATE_DEBUG` has no effect), no parser rewrite, no format retries, no
project-root handling, no `agent_model`.

## 2. Build, unit, full suite

- `go build ./...` — OK.
- `TestPrintQueryResult` — PASS: agent mode writes `answer + "\n"`; streamed
  mode writes `"\n"` only.
- `go test -count=1 ./...` — **18 packages ok**.
- **1 package failed:** `tests/integration` → `TestParseRealProjectLatency`:
  - `command.go` wall 70.5 ms vs CPU 37.9 ms
  - `context.go` wall 129.8 ms vs CPU 29.2 ms
  - `gin.go`, `tree.go`, `form_mapping.go` also above the 20 ms gap
  - This test compares wall time to CPU time, so it trips under machine load.
  - **Evidence it is not C1:** passed on clean `HEAD`, then passed on re-run in
    the same `$T/c1only` tree. Swap was 7.8 GB used of 8 GB.

No functional test failed.

## 3. Preliminary smoke test (5 runs)

Not the protocol; recorded because it led to the 30-run check.

| Run | Question | Correct | Observation |
|---|---|---|---|
| a1 | Execute | yes | names `command.go` |
| a2 | PositionalArgs | no | "persistent issues with parsing the JSON responses" |
| a3 | Command struct | no | claims it is not defined in the project |
| a4 | GenBashCompletionV2 | yes | `bash_completionsV2.go` |
| a5 | GenManTree | yes | `doc/man_docs.go` |

Single-turn (no `--agent`): exit 0, 1547 B, correct `ParseFlags` explanation —
streaming output is unaffected.

## 4. Full 30-run check (10 questions × 3)

Method: protocol set, one run at a time, from `$T/project`, config
`$T/teammate-3b.yaml` (`chat_model: qwen2.5:3b`, `chat_timeout: 5m`).
Artifacts: `$T/measure/c1only/summary.tsv`, 30 `.out`/`.err` pairs.

**Adaptation:** C1-only has no C2 trace, so there is no `outcome:` line in
stderr. Verdict rule used: exit 0 + expected file name in stdout + stdout is
not a raw tool call; EMPTY if stdout empty. Every failure was then read by
hand.

### Mechanical result

20 CORRECT / 9 WRONG / 1 ERROR / 0 EMPTY.

### After manual review (protocol-strict)

**17 CORRECT / 12 WRONG / 1 ERROR / 0 EMPTY**

The script's 20 included one clear false positive and two format failures:

- `q4-r2` scored CORRECT because the string `command.go` appears, but the
  answer says: *"Based on the contents of the `command.go` file, it does not
  directly define a `Command` struct."* It is **WRONG**.
- `q1-r1` and `q2-r2` name the right file in prose but end with a raw
  `graph_query` tool call instead of an answer; counted WRONG under the rule
  "stdout is not a raw tool call".

If those two are accepted as answers and only `q4-r2` is corrected, the result
is **19 CORRECT / 10 WRONG / 1 ERROR**. Both numbers are recorded; the strict
one is the protocol verdict.

### Per question

| Q | Question | Expected | Runs | Strict correct |
|---|---|---|---|---|
| q1 | `Execute` method | `command.go` | C W W | 0/3 |
| q2 | `ParseFlags` method | `command.go` | W C C | 1/3 |
| q3 | `PositionalArgs` type | `args.go` | C C W | 2/3 |
| q4 | `Command` struct | `command.go` | W C C | 1/3 |
| q5 | `GenBashCompletionV2` | `bash_completionsV2.go` | W C C | 2/3 |
| q6 | `NoArgs` function | `args.go` | C C W | 2/3 |
| q7 | `MarkFlagsMutuallyExclusive` | `flag_groups.go` | C C C | 3/3 |
| q8 | `GenManTree` function | `doc/man_docs.go` | W C C | 2/3 |
| q9 | `EnablePrefixMatching` var | `cobra.go` | E W C | 1/3 |
| q10 | `SetFlagErrorFunc` method | `command.go` | C C C | 3/3 |

## 5. Every failure, read by hand

| Run | Verdict | Observed error |
|---|---|---|
| q1-r1 | WRONG (strict) | names `command.go`, then ends with `<tool name="graph_query" args>{…}` with no closing tag; raw call printed as the answer |
| q1-r2 | WRONG | no search; asks the user to provide the class/namespace |
| q1-r3 | WRONG | invents path `path_to_code_file`; malformed `<tool name="read_file" args={…}}` |
| q2-r1 | WRONG | vague prose ("might not be immediately clear… let's investigate"), no answer |
| q2-r2 | WRONG (strict) | says `ParseFlags` is in `command.go`, then ends with a raw `graph_query` call |
| q3-r3 | WRONG | prints `<tool name="search" args={"query": …}}` — `args={…}` plus an extra `}` and no closing `</tool>` |
| q4-r1 | WRONG | answers `doc/yaml_docs.go` (that file defines `cmdDoc`) |
| q4-r2 | WRONG | states `command.go` does **not** define `Command`; suggests a graph query |
| q5-r1 | WRONG | stdout is a bare `<tool name="search" …></tool>`; no answer. **Cause unresolved:** the exact string parses under `HEAD`'s parser in isolation, and no trace exists to show the step that produced it |
| q6-r3 | WRONG | promises future results ("The search results will provide…"), no answer |
| q8-r1 | WRONG | promises future results ("After it completes, I will inform you…"), no answer |
| q9-r2 | WRONG | asks for programming language and directory, then a raw `search` call with no closing tag |
| q9-r1 | ERROR | exit 1, 143 s: `agent reached max steps (10) without final answer` |

Grouping:

| Class | Runs | Count |
|---|---|---|
| Raw/unparsed tool call printed as answer | q1-r1, q2-r2, q3-r3, q5-r1, q9-r2 | 5 |
| Prose with no tool call and no answer | q1-r2, q2-r1, q6-r3, q8-r1 | 4 |
| Wrong file for q4 | q4-r1, q4-r2 | 2 |
| Max steps / invented path | q9-r1 (with q1-r3 as a related attempt) | 1 (+1) |

Only q4-r1 and q4-r2 are wrong *knowledge*; the rest are output-format or
loop-control failures.

## 6. Times and environment

| Metric | Value |
|---|---|
| Median | 16.9 s |
| Mean | 23.7 s |
| p90 | 36.2 s |
| Max | 143.0 s (the max-steps error) |
| Swap at start | ~7.8 GB used of 8 GB |
| Swap after | ~5.1 GB used of 8 GB |
| EMPTY | 0 |
| ENV-ERROR | 0 |

Swap differed by >1 GB during the batch, so **time comparisons are
unreliable**; correctness is the usable result.

## 7. What this proves and does not prove

Proved:
- C1 prints agent answers (non-empty stdout on 30/30 runs, including runs whose
  content was bad).
- C1 does not break the single-turn path or the test suite.

Not proved:
- Any answer-quality improvement. In isolation, C1 leaves 12/30 bad runs.
- A comparison with the earlier 27–28/30 batches: those used 5 questions × 6
  runs, not this 10-question set. There is no same-set before/after yet.

## 8. Relation to C2–C10 (analysis only, not measured)

Nothing below was verified in this test; C2–C10 were absent.

| Failure class | Related existing change | Honest status |
|---|---|---|
| Raw call with `args={…}}` or missing `</tool>` (q3-r3, q1-r1, q2-r2, q9-r2) | **C4** — balanced-JSON parser, accepts missing closing tag and `args={…}` | Targets exactly these forms; not isolated by a batch |
| q5-r1 bare tool call | none proven; C4 is the closest area | Cause unresolved here |
| Prose with no answer (q1-r2, q2-r1, q6-r3, q8-r1) | **C5** — format reminder, max 2 retries | Would remind the model, but C5 still accepts prose after retries; one such acceptance already produced raw tool text (q4-r4 in an earlier batch) |
| Wrong q4 file (q4-r1, q4-r2) | **none** of C2–C10 | Search-ranking/reasoning problem; also fails in full-tree batches (7/120, all q4) |
| Max steps / invented paths (q9-r1, q1-r3) | **C8** is about absolute-vs-relative paths, not invention; the direct guard was proposed but never implemented | Not fixed by C2–C10 |
| Answer printed at all | **C1** | Proven by this test |

C2, C3, C9 are diagnostics; C6 (tool call beats `<answer>`) did not occur in
these 30 runs; C7 (empty reply becomes an error) had nothing to catch (0 EMPTY);
C10 changes the default model and does not address any failure above.

## 9. Where the files are

```
$T/c1only                     clean HEAD + C1 source
$T/teammate-c1only            binary tested
$T/measure/c1only/summary.tsv 30-run verdicts
$T/measure/c1only/qN-rM.out   stdout per run
$T/measure/c1only/qN-rM.err   stderr per run
$T/c1-30run.py                driver
$T/patches/                   C2–C10 backup (tracked patch + untracked tar)
```
