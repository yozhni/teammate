# C2 change result — debug trace

Date: 2026-11-17/18. Base: `7a37ee8` (C1 committed). C2 was rebuilt in a clean
worktree `$T/wt-c2only` (detached at `7a37ee8`) so that only C2 is delivered.
C3/C4 prototypes stay in `$T/wt-c2` and are **not** part of this deliverable.

Status: **awaiting review. Not committed.** Measured binary
`$T/teammate-c2`, sha256 `392fc5cc…` (full hash in `$T/measure/c2c/sha256`).

## 1. Issue addressed, before and after

**Issue:** the agent loop was a black box. A run that returned prose, a raw
tool echo, or ran out of steps looked identical from outside, and no failure
could be attributed to a step.

**Before (C1 binary, `TEAMMATE_DEBUG=1` set):** the variable does not exist in
C1, so stderr is 10 bytes (`Response:\n`); there are no step records.

**After (C2 binary, `TEAMMATE_DEBUG=1`):**

```
[agent] step 0: msgs=2 reqChars=672 took=7.093s done="stop" evalCount=173 answerTag=true toolTag=true tool="search"
[agent] outcome: answer
```

Same question, three invocations:

| Run | stderr bytes | `[agent]` lines |
|---|---|---|
| C1 + `TEAMMATE_DEBUG=1` | 10 | 0 |
| C2, debug off | 10 | 0 |
| C2, debug on | 920 | 3 |

**What the trace made possible in the measured batch** (each was invisible
before):

- **Parser rejections are counted automatically.** `toolTag=true tool=""`
  means "the reply contained a tool tag and the parser rejected it". In the
  final batch that is **9 runs** (8 of them wrong or crashed). Before, this
  required grepping stdout by hand.
- **The `q2-r1` chain** (earlier batch): step 0 was a *valid* call written as
  `args={…}>`, which the old parser silently reduced to empty arguments, so the
  tool failed on empty JSON; step 1's `<tool_name=…>` had no closing tag and did
  not parse at all. One run, two parser defects, both now visible in the trace.
- **Outcome census:** 15 prose endings, 14 `<answer>`, 1 crash. Without C2 this
  ratio is not measurable, and C5 (prose retries) has no baseline.
- 10-step exhaustion is now attributable (`q1-r2` in the previous batch reached
  `outcome: max steps (10) reached` after 10 parsed calls).

**What C2 does *not* fix:** answers, parsing, retries, tool timing. It only
makes the loop observable. C2 fixes the observability issue completely; it
changes no answer.

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/trace.go` (new) | `SetDebug`, `traceStep`, `traceOutcome` |
| `internal/agent/agent.go` | `debug io.Writer`; step timer; `traceStep` after each LLM call; `traceOutcome` on answer / prose / max steps / LLM error |
| `internal/router/router.go` | `SetDebug(w io.Writer)`; passes the writer to the agent |
| `cmd/teammate/query.go` | `TEAMMATE_DEBUG` non-empty → `r.SetDebug(os.Stderr)` |
| `internal/agent/trace_test.go` (new) | 9 tests |
| `internal/router/router_debug_test.go` (new) | 2 tests |

`git diff -U0` against `7a37ee8` has **no deleted lines**: +12 in `agent.go`,
+7 in `router.go`, +3 in `query.go`, plus new files. The answer/tool branch
order is byte-identical to C1.

**The trace cannot change behavior.** Three rules enforce it:

1. `traceStep`/`traceOutcome` return immediately when the writer is nil, so a
   run without `TEAMMATE_DEBUG` does no tracing work at all.
2. `traceStep` parses a tool call only when the reply has a tool tag **and no
   `<answer>`** — exactly the replies the loop itself parses. A reply the loop
   answers is never parsed, so the pre-existing parser panic cannot be reached
   through the trace on such a reply.
3. A failing writer is dropped (`debug = nil`) instead of failing the run.

Rules 2 and 3 were added after the batch proved they were needed — see §5.1.

## 3. Tests added

Agent (`internal/agent/trace_test.go`), 9 tests:

| Test | Asserts |
|---|---|
| `TestAgent_DebugTraceRecordsEachStep` | step lines, `msgs=2/4`, `toolTag=true`, tool name, raw reply, `answerTag`, `outcome: answer` |
| `TestAgent_DebugTraceRecordsProseAcceptance` | `outcome: reply accepted without <answer>` |
| `TestAgent_DebugTraceRecordsMaxSteps` | `outcome: max steps (2) reached` |
| `TestAgent_DebugTraceMarksUnparsedToolTag` (2 subtests) | `toolTag=true tool=""` (tag rejected) vs `toolTag=false tool=""` (no tag) |
| `TestAgent_DebugTraceRecordsLLMError` | `outcome: llm error at step N: …` |
| `TestAgent_NoTraceWhenDisabled` | answer returned, writer never required |
| `TestAgent_TracingOffKeepsAnswerBeforeToolParse` | tracing off: answer wins over a malformed tag, no panic |
| `TestAgent_TracingOnDoesNotParseAnswerReplies` | tracing on: answer-bearing reply is not parsed; `toolTag=true tool=""`; `outcome: answer` |
| `TestAgent_BrokenDebugWriterDoesNotBreakRun` | failing writer is dropped, run returns its answer |

Router (`internal/router/router_debug_test.go`), 2 tests:

| Test | Asserts |
|---|---|
| `TestRouter_RouteAgent_DebugTrace` | the router's writer reaches the agent; answer unchanged |
| `TestRouter_RouteAgent_NoDebugByDefault` | no writer unless `SetDebug` is called |

No existing test was weakened or removed.

## 4. Old and new tests, full checks

All in `$T/wt-c2only`:

| Check | Result |
|---|---|
| `gofmt -l .` | clean |
| `go build ./...` / `go build -o /dev/null ./cmd/teammate` | OK |
| `go vet ./...` | OK |
| `go test -count=1 ./internal/... ./tests/unit/` | **15/15 test packages ok** (all old tests + 11 new; 3 packages have no tests) |
| `go test -race ./internal/agent ./internal/router` | OK |
| `golangci-lint run` | 6 errcheck findings, all **pre-existing** (`index/bm25.go`, `index/lock.go`, `index/readindex.go`, `llm/openai_compat.go`), none in touched files; 0 new |
| Live run, debug on | exit 0, trace with `toolTag`, answer printed |
| Live run, debug off | exit 0, stderr identical to C1 (10 bytes) |

## 5. Results — 10 questions × 3 runs

Binary `$T/teammate-c2` (sha256 `392fc5cc…`), from `$T/project`, config
`$T/teammate-3b.yaml`, one at a time, `TEAMMATE_DEBUG=1`.
Artifacts: `$T/measure/c2c/summary.tsv` + 30 `.out`/`.err`, driver
`$T/c2c-30run.py`.

**Two verdicts are recorded, because "right answer" and "clean run" are
different properties:**

| Verdict | Definition | Result |
|---|---|---|
| answer-correct | exit 0, expected file named affirmatively in stdout | **20/30** |
| clean-run | answer-correct **and** no raw `<tool` echo anywhere in stdout | **19/30** |

WRONG 9, ERROR 1, EMPTY 0. The single run that is answer-correct but not clean
is `q4-r3`: it names `command.go`, then prints
`<tool name="read_file" args={…}` as its last line.

Per question:

| Q | Expected | Result | answer-correct | clean |
|---|---|---|---|---|
| q1 | `command.go` | C C C | 3/3 | 3/3 |
| q2 | `command.go` | E C W | 1/3 | 1/3 |
| q3 | `args.go` | W W W | 0/3 | 0/3 |
| q4 | `command.go` | W W C | 1/3 | 0/3 |
| q5 | `bash_completionsV2.go` | C C C | 3/3 | 3/3 |
| q6 | `args.go` | C C W | 2/3 | 2/3 |
| q7 | `flag_groups.go` | C C C | 3/3 | 3/3 |
| q8 | `doc/man_docs.go` | C W C | 2/3 | 2/3 |
| q9 | `cobra.go` | W C C | 2/3 | 2/3 |
| q10 | `command.go` | C C C | 3/3 | 3/3 |

Failures, each read by hand:

| Run | Class | Evidence |
|---|---|---|
| q2-r1 | ERROR: panic | pre-existing parser panic (`slice bounds out of range [116:109]`), reply had a tool tag and no answer, so the loop's own parse crashes identically (see §5.1) |
| q2-r3 | prose, unparsed tag | "I don't have direct access … I would use the search tool", `unparsed=1` |
| q3-r1 | prose, unparsed tag | asks to search, `unparsed=1` |
| q3-r2 | wrong answer, hallucinated language | invents `models.py`, `utils.py`, `api.py`; ends with a filler "answer" |
| q3-r3 | prose, unparsed tag | ends with `<tool name="search" args={…}}` (no closing tag) |
| q4-r1 | wrong file | says `util.go` |
| q4-r2 | prose, unparsed tag | ends with `…args>{…}⟩` (odd `⟩` character, no closing tag) |
| q6-r3 | wrong file | says `utils.py` |
| q8-r2 | no tool call at all | `toolTag=false`; asks the user for context |
| q9-r1 | prose, unparsed tag | "I don't have direct access to a codebase", `unparsed=1` |

**Parser-rejection census:** 9 runs had exactly one `toolTag=true tool=""`
step; 8 of them are failures, and C4 (balanced-JSON parser) is the change that
addresses them.

Timing: median 25.85 s, mean 30.3 s, p90 51.8 s, max 100.0 s. Slower than the
previous C2 batch (median 12.45 s) with no code difference that can cause it —
machine/model state, not C2. Do not compare timing across batches.

### 5.1 A defect in the first version of this change, found by the batch

The first batch of the amended trace (`$T/measure/c2b`) crashed:

```
panic: slice bounds out of range [68:61]
  internal/agent.parseToolCall  agent.go:182
  internal/agent.(*Agent).traceStep  trace.go:38
```

The trace parsed *every* reply to label the tool name, including
answer-bearing replies that the loop returns before parsing. With tracing on,
`<answer>…</answer><tool … args</tool>` would crash where C1 answers. That
violates rule 2 above.

The delivered version parses only replies the loop parses (tool tag, no
`<answer>`), and `TestAgent_TracingOnDoesNotParseAnswerReplies` pins it. The
pre-existing panic itself is unchanged and is what C4 fixes.

In the final batch the one panic (`q2-r1`) went through that same guard, which
means the reply had **no** `<answer>`; the loop's own `parseToolCall` would
crash at exactly the same point with tracing off. So it is a genuine pre-existing
crash, not a tracing artifact — this is now provable from the guard, not
assumed.

## 6. Comparison with C1 — is it worse?

| Metric | C1 (`measure/c1only`) | C2 (`measure/c2c`) | Change |
|---|---|---|---|
| answer-correct | 17 | 20 | +3 |
| clean-run | 17 | 19 | +2 |
| mechanical | 20 | 20 | 0 |
| wrong | 12 | 9 (answer) / 10 (clean) | −3 / −2 |
| errors | 1 | 1 | 0 |
| empty | 0 | 0 | 0 |
| median / mean / max | 16.9 / 23.7 / 143.0 s | 25.85 / 30.3 / 100.0 s | not comparable |

**Nothing got worse.** Same error count (both are the pre-existing max-steps /
panic class), same empty count, no new failure class, and the answer path is
identical by construction.

**The +2/+3 is not an effect of C2.** Three near-identical C2 binaries measured
in a row:

| Batch | mechanical | clean |
|---|---|---|
| `c2final` (before tag field) | 22 | 21 |
| `c2b` (tag field, unguarded parse) | 19 | 18 |
| `c2c` (delivered) | 20 | 19 |
| `c2d` (same binary as c2c, later control) | 18 | 18 |

Spread: **4 runs** across near-identical binaries, 2 runs for the *same* binary
(`c2c` 20 vs `c2d` 18). C2's own delta (+2/+3) is inside it. **Updated
2026-11-18:** the later C3 work added `c2d`; the practical band is ±3 and the
observed range is 4, so treat anything ≤ 4 as noise.

**Updated 2026-11-18 (error side):** this table covers answer-correct only.
Error counts are far noisier — the same C3 binary produced 0 panics in one batch
and 3 in the next. See `docs/archive/agent-measurement-protocol.md` and
`docs/C3_change_result.md` §6.

## 7. Decision and artifacts

- C2 as a diagnostic change: **works**; the issue is closed with before/after
  evidence in §1; no regression in §6.
- Awaiting review. Not committed.
- C3 is not started; only C2 exists on top of C1.

Environment note: the temp cleanup removed `$T/teammate-3b.yaml` between
batches, so two sanity runs silently fell back to repo defaults (7B, 45 s
timeout) and failed. The config was recreated with the same three overrides
(`chat_model: qwen2.5:3b`, absolute `prompt_dir`, `chat_timeout: 5m`) and
verified before the final batch. Those two failed runs are not agent failures.

```
$T/wt-c2only                     C1 + C2 only (deliverable)
$T/teammate-c2                   binary measured (sha256 392fc5cc…)
$T/measure/c2c/                  final 30 runs + sha256
$T/measure/c2b/                  batch that exposed the trace-panic defect
$T/measure/c2final/              earlier C2 batch (pre-tag-field)
$T/c2c-30run.py                  driver (records verdict, clean, toolTag census)
$T/ba-c1.err, ba-c2nodebug.err, ba-c2.err   before/after traces
```
