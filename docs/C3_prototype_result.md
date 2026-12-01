# C3 prototype result — tool timing (NOT DELIVERED)

> **PROTOTYPE — NOT DELIVERED.** C3 was first implemented in `$T/wt-c2` before
> the one-change-at-a-time rule was applied. This file is kept as evidence only:
> it discovered the parser panic (§4) and disproved the "tool call is slow"
> hypothesis (§5). The delivered version, re-applied on the approved C2 tree and
> re-measured, is in `docs/archive/C3_change_result.md`. Numbers below come from the
> prototype tree and must not be used as the C3 delivery result.

Date: 2026-11-17. Base: C1 + C2 on `$T/wt-c2` (C1 committed at `7a37ee8`).
C3 is measured on top of C2, so its comparison point is the C2 batch.

## 1. What C3 is

**Problem:** C2 could show LLM step time but not tool time, so long wall times
could not be attributed.

**Change (C3 only):**

| File | Change |
|---|---|
| `internal/agent/trace.go` | `traceTool(name, took, err)`; writes `[agent] tool <name> took=<d> <status>` |
| `internal/agent/agent.go` | times `executeTool` and calls `traceTool` |
| `internal/agent/trace_test.go` | asserts the `[agent] tool search took=` line |

No behavior change: one extra clock reading and a stderr write.

## 2. Build and tests

- `gofmt -l` clean; `go build ./...` OK; `go vet` on three packages OK.
- `go test -count=1 ./internal/agent ./internal/router ./cmd/teammate` — all ok.
- Sanity run: tool line appears when a tool is called.

## 3. 30-run result (same 10 questions × 3, same content rule)

- Mechanical: **19 CORRECT / 9 WRONG / 0 EMPTY / 2 ERROR**
- After reading every failure: **16 CORRECT / 12 WRONG / 0 EMPTY / 2 ERROR**

Three mechanical false positives (prose that mentions the expected file but is
not an answer, or ends in a raw tool call):

| Run | Why WRONG |
|---|---|
| q1-r2 | *"…the `command.go` file is located within the `cmd` directory. I will now use the search tool…"* — states no answer, run ends mid-thought |
| q4-r3 | prose then a raw `<tool_name read_file args>{…}` |
| q8-r3 | prose then a raw `<tool_name="read_file" args>{…}` |

The nine mechanical failures:

| Run | Error |
|---|---|
| q1-r1 | asks the user for language/context, no search |
| q3-r1 | raw/unparsed call (`args={…}`), no answer |
| q3-r2 | prose promise ("results will be provided once the tool is executed") |
| q3-r3 | raw/unparsed call, no answer |
| q4-r1 | wrong file (`doc/yaml_docs.go`) |
| q4-r2 | wrong: says command.go does not define `Command` |
| q5-r1 | garbled raw call with broken quotes, no answer |
| q6-r1 | prose promise, no answer |
| q8-r2 | gives up after argument-format errors; no file answer |

Per question (strict):

| Q | C3 |
|---|---|
| q1 | 0/3 (two wrong, one panic) |
| q2 | 2/3 (one panic) |
| q3 | 0/3 |
| q4 | 0/3 |
| q5 | 2/3 |
| q6 | 2/3 |
| q7 | 3/3 |
| q8 | 1/3 |
| q9 | 3/3 |
| q10 | 3/3 |

## 4. NEW BUG FOUND: parser panic

Runs `q1-r3` and `q2-r3` exited with code 2 and a Go stack trace:

```
panic: runtime error: slice bounds out of range [96:89]
github.com/yozhni/teammate/internal/agent.parseToolCall
    internal/agent/agent.go:189
```

**Cause, reproduced with a temporary test:** the model emitted a tool call
with no `>` and no arguments:

```
<tool name="search" args</tool>
```

`parseToolCall` takes the first `>` in the tag as the argument start. Here the
only `>` is the one in `</tool>`, so `argsStart > argsEnd`, and the slice
`tag[argsStart+1:argsEnd]` panics.

This is **pre-existing in `HEAD`'s parser**, not introduced by C2 or C3. It
appeared twice in this 30-run batch by chance. It is a hard crash, so it
counts as an AGENT-ERROR.

**Fix:** C4 replaces `parseToolCall` with the balanced-JSON parser, which
returns `false` when there is no `{` and cannot panic. C4 must include a
regression test with this exact string.

## 5. Tool timing: the stall is NOT the tool

Across the batch: 26 tool calls, all `search`/`read_file` at **0–91 ms**
(most 0 s, two at 64/91 ms). Yet two runs took ~8–10 minutes:

| Run | Wall | Sum of LLM steps | Tool time |
|---|---|---|---|
| q9-r3 | 578.5 s | ~13 s | 55 ms |
| q10-r1 | 469.8 s | ~18 s | 57 ms |

So the long wall times come from **outside the agent loop** — before step 0
(startup) or after the outcome (teardown/session). The earlier guess that the
search/embedding call was responsible is disproved. Finding the real location
needs the `[startup]` timers, which is **C9**.

Median 16.3 s, mean 41.9 s, p90 25.1 s (long runs inflate the mean), max 578.5 s.

## 6. Comparison with C2 (previous result)

| Step | Mechanical | Strict | Errors |
|---|---|---|---|
| C2 | 25/30 | 23/30 | 0 |
| C3 | 19/30 | 16/30 | 2 (panic) |

C3 adds only a clock reading and a trace line; behavior is identical. The drop
is therefore **not an effect of C3**. It is:
1. batch variance (±5 established by C1→C2), and
2. two random hits of the pre-existing parser panic.

This batch reinforces the noise finding: single 30-run batches cannot separate
a no-op from a small improvement. Comparisons must be repeated, and the panic
must be fixed before error counts are meaningful.

## 7. Decision

- C3 as a diagnostic change: **works** — tool timing now visible, and it
  disproved the embedding hypothesis.
- Kept in `$T/wt-c2`; not committed; superseded by the delivered
  `docs/archive/C3_change_result.md`.
- Next: **C4** (parser rewrite). It fixes the panic and the observed
  unparsed-call forms, and it is the first change expected to produce a
  behavioral effect.

## 8. Artifacts

```
$T/wt-c2                      C1 + C2 + C3 source (prototype)
$T/teammate-c3                binary tested (prototype, since overwritten)
$T/measure/c3/summary.tsv     30-run verdicts, outcomes, tool-call counts
$T/measure/c3/qN-rM.out|.err  stdout / stderr trace per run
$T/c3-30run.py                driver
```
