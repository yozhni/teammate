# C3 change result — tool timing in the trace

Date: 2026-11-18. Base: `3845265` (C1 + C2 committed and pushed). Implemented in a
clean worktree `$T/wt-c3` (detached at `3845265`), so only C3 is delivered.

Status: **awaiting review. Not committed.** Measured binary `$T/teammate-c3`,
sha256 `f171e6ad9e6a03bf2f337d90e917e1f3ad6c1f9ba2fe4846ceec819d09dcf099`
(`$T/measure/c3d/sha256`).

The earlier prototype of C3 ran in `$T/wt-c2` on top of an uncommitted C2. Its
findings are preserved in `docs/C3_prototype_result.md` (marked NOT DELIVERED);
nothing below uses its numbers.

## 1. Issue addressed, before and after

**Issue:** C2 shows how long each LLM round took, but not how long the tool call
between rounds took, so a run whose wall time did not match its steps could not
be attributed. The prototype hypothesis was "the search/embedding call is slow".

**Before (C2 binary, sha256 `392fc5cc…`, tracing on, same question):**

```
[agent] step 0: msgs=2 reqChars=674 took=3.265s ... tool="search"
[agent] step 1: msgs=4 reqChars=2748 took=5.352s ... answerTag=true
[agent] outcome: answer
real 8.93s
```

No `[agent] tool` line. The steps sum to 8.617 s of 8.93 s, so 0.31 s is
unattributed — and nothing in the trace says whether it was the tool.

Across the whole C2 batch (`$T/measure/c2c`, 30 runs) there were **32 parsed
tool calls in 29 of 30 runs and 0 timing lines**: every tool call was invisible.

**After (C3 binary, sha256 `f171e6ad…`, tracing on, same question):**

```
[agent] step 0: msgs=2 reqChars=674 took=2.595s ... tool="search"
[agent] tool search took=44ms ok
[agent] step 1: msgs=4 reqChars=2265 took=8.175s ... tool=""
[agent] outcome: reply accepted without <answer>
real 10.99s
```

**Every** tool call now gets one line: name, duration, status.

**What it settles, measured over the batch (section 5):**

| Quantity | Value |
|---|---|
| tool calls traced | 66 |
| tool time, total | **2.91 s** |
| tool time, share of wall | **0.32 %** of 896.4 s |
| LLM steps, share of wall | **98.4 %** (882.5 s) |
| wall not explained by steps + tools | 10.6 s total, **≤ 0.9 s in any run** |
| slowest single tool call | 328 ms (median 2 ms) |

So the tool is not where the time goes, and in this batch nothing at all points
outside the loop: the model's own rounds are 98.4 % of wall. The status field
also produced a result C2 could not: **42 of 66 tool calls failed** (section 5.1).

**What C3 does *not* fix:** answers, parsing, retries, wall time. C3 adds one
clock reading per tool call, and only when tracing is on.

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/trace.go` | `traceToolStart()` and `traceTool(name, started, err)` → `[agent] tool <name> took=<d> ok\|error: …` |
| `internal/agent/agent.go` | 2 lines: start time before `executeTool`, `traceTool` after it |
| `internal/agent/trace_test.go` | 4 tests, +104 lines |

`git diff -U0` against `3845265`: **+2 in `agent.go`, +27 in `trace.go`, +104 in
`trace_test.go`; no deleted lines.** The tool result, the message history and
the answer path are byte-identical to C2.

**The trace stays inert.** Three properties, each with a test:

1. **No clock read when tracing is off.** `traceToolStart` returns the zero time
   if `a.debug == nil`; `traceTool` writes nothing for a zero start. An untraced
   run does no extra work.
2. **No bogus duration if tracing is toggled mid-run.** The zero-start guard
   covers "started untraced, now traced": nothing is printed instead of
   `took=2562047h`.
3. **A failing writer is dropped** (`debug = nil`), as in C2.

The timer wraps `executeTool` only. It does not wrap the `parseToolCall` that
runs before it, so C3 cannot reach the pre-existing parser panic any differently
from C1/C2.

## 3. Tests added

Agent (`internal/agent/trace_test.go`), 4 new tests (13 in that file in total):

| Test | Asserts |
|---|---|
| `TestAgent_DebugTraceRecordsToolCall` | exactly one `[agent] tool search took=… ok` line; it sits between step 0 and step 1; the answer is still `auth.go` |
| `TestAgent_DebugTraceRecordsToolError` | `[agent] tool read_file took=… error: boom`; the error is fed back to the model; the run still ends with the next step's answer |
| `TestAgent_TraceToolIgnoresZeroStart` | tracing on + zero start writes nothing (no bogus duration) |
| `TestAgent_TraceToolDropsBrokenWriter` | a failing tool line drops the writer instead of failing the run |

No existing test was weakened or removed; all 9 C2 agent tests and 2 router
tests pass unchanged.

## 4. Old and new tests, full checks

All in `$T/wt-c3`:

| Check | Result |
|---|---|
| `gofmt -l .` | clean |
| `go build ./...` / `go build -o /dev/null ./cmd/teammate` | OK |
| `go vet ./...` | OK |
| `go test -count=1 ./internal/... ./tests/unit/` | **15/15 test packages ok** (all old tests + 4 new) |
| `go test -race ./internal/agent ./internal/router` | OK |
| `golangci-lint run` | same **6** errcheck findings as C2, all pre-existing (`index/bm25.go`, `index/lock.go`, `index/readindex.go`, `llm/openai_compat.go`), none in touched files, **0 new** |
| Live run, tracing on | `[agent] tool search took=44ms ok`, answer unchanged |
| Live run, tracing off | no trace output, answer unchanged |

## 5. Results — two batches, 10 questions × 3 runs each

Binary `$T/teammate-c3` (sha256 `f171e6ad…`), from `$T/project`, config
`$T/teammate-3b.yaml`, one at a time, `TEAMMATE_DEBUG=1`.
Artifacts: `$T/measure/c3d/`, `$T/measure/c3e/` (30 `.out`/`.err` each, `summary.tsv`),
drivers `$T/c3d-30run.py`, `$T/c3e-30run.py` (record step time, tool time, tool
errors and the residual per run).

A second batch was run because the first one showed one more error than C2 and a
single batch cannot answer "is that C3?" (§6).

| Batch | answer-correct | clean | wrong | errors | empty |
|---|---|---|---|---|---|
| `c3d` | 20/30 | 19/30 | 8 | 2 | 0 |
| `c3e` | 19/30 | 19/30 | 8 | 3 | 0 |
| **C3, 60 runs** | **39/60** | **38/60** | **16** | **5** | **0** |

| Verdict | Definition |
|---|---|
| answer-correct | exit 0, expected file named affirmatively in stdout |
| clean-run | answer-correct **and** no raw `<tool` echo anywhere in stdout |

Per question, 6 runs each (answer-correct / errors):

| Q | Expected | C2 (c2c+c2d) | C3 (c3d+c3e) |
|---|---|---|---|
| q1 | `command.go` | 5/6, 0 err | 3/6, 1 err |
| q2 | `command.go` | 2/6, 1 err | 3/6, 0 err |
| q3 | `args.go` | 1/6, 1 err | 2/6, 1 err |
| q4 | `command.go` | 3/6, 0 err | 3/6, 0 err |
| q5 | `bash_completionsV2.go` | 4/6, 0 err | 5/6, 0 err |
| q6 | `args.go` | 3/6, 0 err | 4/6, 1 err |
| q7 | `flag_groups.go` | 5/6, 0 err | 4/6, 1 err |
| q8 | `doc/man_docs.go` | 5/6, 0 err | 4/6, 0 err |
| q9 | `cobra.go` | 5/6, 0 err | 5/6, 1 err |
| q10 | `command.go` | 5/6, 0 err | 6/6, 0 err |

Timing: `c3d` median 14.95 s / mean 29.9 s / max 140.1 s; `c3e` median 19.7 s /
mean 25.6 s / max 44.3 s.

### 5.1 The status field revealed 42 of 66 tool calls failing (`c3d`)

This is the first result C2 could not produce at all: C2 had no per-tool line.

| Tool status | Count | Share |
|---|---|---|
| ok | 24 | 36 % |
| `error: absolute paths not allowed` | 23 | 35 % |
| `error: no such file or directory` | 8 | 12 % |
| `error: parse args: unexpected end of JSON input` | 7 | 11 % |
| `error: parse args: invalid character '>' after top-level value` | 4 | 6 % |
| **total** | **66** | |

8 of 30 runs had at least one failing tool call. The 11 argument errors are one
parser defect (C4); the 31 path errors are the missing project-root handling
(C8). `c3e` shows the same split.

### 5.2 Timing ledger (`c3d`)

| Component | Total | Share | Per-run max |
|---|---|---|---|
| LLM steps | 882.5 s | 98.4 % | 139.7 s (`q9-r1`, 10 steps) |
| tool calls | 2.91 s | 0.32 % | 0.34 s (`q6-r2`, 7 calls) |
| unexplained residual | 10.6 s | 1.2 % | **0.9 s** |

The tool is not where the time goes. Cross-check on C2, which had no tool timing:
its slowest run (`q9-r3`, 100.0 s) had steps summing to 98.5 s — residual 1.5 s.
The prototype's multi-minute "outside the loop" runs did not reproduce.

### 5.3 Every non-clean run, read by hand (22 of 60)

| Batch-run | Class | Evidence |
|---|---|---|
| c3d q1-r3 | filler answer | reply had `<answer>` **and** a malformed call; the filler ("After performing the search, we need to analyze the results…") was returned |
| c3d q2-r1 | filler answer | "you might need to manually check these files" + unparsable call |
| c3d q2-r2 | prose + call | ends `<tool name="search" args={…}}/>` — no `>`, not parsed, returned as prose |
| c3d q3-r1 | hallucination | 7 tool calls, 7 × `unexpected end of JSON input`; ends `<answer>` inventing `schemas.py`/`models.py`/`types.py` |
| c3d q4-r1 | prose + call | ends `…args>{…}⟩` (odd `⟩`, no closing tag) |
| c3d q4-r2 | no call | `toolTag=false`: asks the user for context instead of searching |
| c3d q7-r1 | **max steps** | 10/10 steps; 9 tool errors (3 × absolute path, 1 truncated path, 3 × `graph_query` args with `>`), empty stdout |
| c3d q7-r3 | filler answer | "I can now tell you the file…" + unparsable call; nothing named |
| c3d q8-r1 | wrong file | search ok (95 ms) and answers `doc/man_docs_test.go` — the test file |
| c3d q9-r1 | **max steps** | 10/10; search returns an absolute path, `read_file` rejects 9 absolute paths, empty stdout |
| c3d q9-r3 | correct, not clean | reaches `cobra.go`, but stdout ends in a raw `<tool name="graph_query" …` echo |
| c3e q1-r2 | **panic** | `[78:71]` in `traceStep` at step 2, after 2 × `unexpected end of JSON input`; exit 2 |
| c3e q1-r3 | prose + call | 4 steps: absolute path rejected, then `stat T:/realtest/project/command.go`; ends printing a raw `graph_query` call |
| c3e q2-r2 | prose + call | `<tool_name search …></tool_name>` (underscore form), not parsed |
| c3e q3-r1 | hallucination | `<answer>src/types.py</answer>` |
| c3e q3-r2 | **panic** | `[85:78]` in `traceStep` at step 5, after 5 × `unexpected end of JSON input`; exit 2 |
| c3e q3-r3 | prose + call | `<tool name="search" args={…} />` — no `>`, not parsed |
| c3e q4-r3 | filler answer | `<answer>The Command struct is defined in the file located at [file_path].</answer>` — literal placeholder |
| c3e q5-r2 | filler answer | `<answer>` asks for the search results ("Please provide the results of the search…") |
| c3e q6-r1 | filler answer | `<answer>` "need to gather more information" |
| c3e q6-r3 | **panic** | `[56:49]` in `traceStep` at step 0; exit 2, before any tool call |
| c3e q8-r1 | prose + call | prose + raw `graph_query` call, nothing named |

Class totals over the 60 runs: panics 3, max-steps 2, hallucinated answers 3,
filler `<answer>` 6, prose/unparsable-call returned 7 (one of them
answer-correct), one no-call reply.

## 6. Comparison with C2 — including the error count, honestly

C2 and C3 each have 60 runs now. C2 = `c2c` (the batch in the C2 report) +
`c2d` (a contemporaneous control run after C3 was measured, C3 code absent).

| Metric | C1 | C2 (60) | C3 (60) | C3 vs C2 |
|---|---|---|---|---|
| answer-correct | 17/30 | 38/60 | **39/60** | +1 (Fisher p = 1.00) |
| clean-run | 17/30 | 37/60 | **38/60** | +1 |
| wrong | 12/30 | 20/60 | 16/60 | −4 |
| **errors** | 1/30 | **2/60** | **5/60** | **+3** (Fisher p = 0.44) |
| empty | 0 | 0 | 0 | 0 |

### 6.1 The error delta, stated plainly

The first C3 batch had 1 more error than C2. With the repeat batch the gap is
**5 vs 2 over 60 runs**, so the honest statement is: *the error count is higher
in this sample, and I cannot call it equal.* What the data does and does not
support:

1. **All 5 C3 errors are pre-existing classes, none is new.**
   3 are the parser panic (`parseToolCall`, `slice bounds out of range`), 2 are
   max-steps loops caused by tool-argument/path errors. Both classes existed
   before C3: C1 had a max-steps error on the *same question* (`q9-r1`, 143 s,
   empty stdout), `c2final` and `c2b` had max-steps errors, and the panic was in
   every earlier batch that produced it.
2. **The same C3 binary produced 0 panics in `c3d` and 3 in `c3e`.** A crash
   class that swings by 3 between two consecutive batches of one binary cannot be
   compared between binaries at 30 runs per batch. C2 likewise went 1 panic
   (`c2c`) → 0 (`c2d`). Fisher's exact test on 2/60 vs 5/60 gives p = 0.44.
3. **Mechanically, C3's added lines are not on any of the five error paths.**
   The panics happen inside `traceStep`'s parse — C2 code — and the guard proves
   the reply had no `<answer>`, so `Run` would call `parseToolCall` on the same
   string and crash at the same line with tracing off (same exit code, same empty
   stdout). `traceToolStart`/`traceTool` run only after a parse *succeeds*, so
   they cannot make a reply parse or fail.
4. **What I will not claim:** that the error rates are equal. 5 vs 2 is the
   measurement, the sample is underpowered, and the class that drives the
   difference (the panic) is deleted by C4 — the next change. Re-measuring the
   error count before C4 would just re-roll a class C4 removes.

Answer quality is unaffected in this sample: 39 vs 38 correct, 38 vs 37 clean, and
the per-question swings (q1 5→3, q8 5→4, q10 5→6) show the same noise the
protocol's ±3 band describes.

### 6.2 What the error evidence changes about C3

- C3 as a **diagnostic** still does its job: it attributed tool time (0.32 % of
  wall) and produced the 42/66 tool-error census that defines C4 and C8.
- C3 is **not** signed off as "no regression on errors". The added errors are
  pre-existing classes and mechanically unreachable from the added lines, but the
  counts are worse in this sample.
- Recommendation: keep C3, deliver **C4 next**, then re-measure the error count;
  C4 removes 3 of C3's 5 errors and the argument/to-empty-args family behind the
  others.

## 7. Decision and artifacts

- C3: implemented, tested, measured on two 30-run batches; **awaiting review, not
  committed.**
- Answer/clean metrics do not get worse (§6); the error count does in this sample
  and is reported as such.
- C4 not started at the time of this report. **Update 2026-11-18:** it was then
  delivered on top of this tree at the user's request — `docs/C4_change_result.md`
  — and its 60-run measurement is the re-measurement §6.1 item 4 asked for.

```
$T/wt-c3                      C1 + C2 + C3 only (deliverable)
$T/teammate-c3                binary measured (sha256 f171e6ad…)
$T/measure/c3d/               C3 batch 1 + sha256
$T/measure/c3e/               C3 batch 2
$T/c3d-30run.py, c3e-30run.py drivers (verdict, clean, tags, tool census, residual)
$T/measure/c2c/               C2 batch used in the C2 report
$T/measure/c2d/               C2 contemporaneous control (C3 code absent)
$T/teammate-c2                C2 binary (sha256 392fc5cc…)
docs/C3_prototype_result.md   the old prototype doc, kept as evidence
```
