# C4 change result — balanced-JSON tool-call parser

Date: 2026-11-18. Base: `3845265` (C1 + C2 committed). The worktree `$T/wt-c3`
holds **C3 + C4** (C3 is deliberately uncommitted, as requested); C4 is the
second change on top of the approved C2.

Status: **awaiting review. Not committed.** Measured binary `$T/teammate-c4`,
sha256 `3ab4249f731cfd226d02cefbf613e34f58b7a5e12711b4a252e995c816e36a18`.

> **Environment note added 2026-11-19.** Later checking found that the corpus
> these batches ran in (`$T/project`) contained **0 files** and that every
> `read_file` call failed (0/17 here). The C2-vs-C4 comparison stays valid —
> both sides ran on the same corpus and index — but the absolute numbers are
> not a measure of repository navigation, and nothing in this report about
> paths should be relied on. Evidence and repair plan:
> `docs/agent-change-log.md` §7.0, `docs/archive/C6_change_result.md` §5.6.

## 1. Issues addressed, before and after

C4 fixes two defects of the old `parseToolCall`, both observed in measured runs:

**(a) Hard crash.** A reply with a truncated tag and no arguments —

```
<tool name="search" args</tool>
```

— has no `>` outside `</tool>`, so the old parser computed `argsStart > argsEnd`
and sliced backwards. That is a panic: exit 2, empty stdout, run lost. Observed
3 times in the C3 batches (`c3e` q1-r2, q3-r2, q6-r3) and twice in the prototype.

**(b) Recoverable calls rejected.** The old parser required `</tool>`, a `>`
after `args`, and `name="…"` with double quotes. The model also emits:

| Form (verbatim from a run) | Old parser | Consequence |
|---|---|---|
| `<tool name="search" args={"query": "x", "top_k": 8}}` | rejected (no `</tool>`) | call ignored, run returns the raw text as its answer |
| `<tool name="search" args>{"query": "x"} />` | rejected (no `</tool>`) | same |
| `<tool_name="read_file" …></tool_name>` | rejected | same |
| `<tool_name=read_file args>{"path": "x"}` | rejected | same |
| `<tool name="search" args={"query": "x"}></tool>` | accepted, **empty args** | tool errors `unexpected end of JSON input`, model retries, loops to max steps |

### Before/after with a scripted model

Both binaries were pointed at the same fake Ollama endpoint that replies with
one fixed string byte-for-byte (`$T/fake_ollama.py`, config `$T/fake-ollama-11501.yaml`),
so the only variable is the parser. `C3` = binary `f171e6ad…` (no C4).

**Case A — the crash string:**

```
reply: <tool name="search" args</tool>

C3: exit 2   panic: runtime error: slice bounds out of range [31:24]
             stdout: (empty)
C4: exit 0   stdout: <tool name="search" args</tool>
             [agent] step 0: … toolTag=true tool=""
             [agent] outcome: reply accepted without <answer>
```

**Case B — a call missing `</tool>` (two scripted replies: the call, then an answer):**

```
reply 1: To find it I will search. <tool name="search" args={"query": "PositionalArgs", "top_k": 8}}
reply 2: <answer>args.go</answer>

C3: exit 0   stdout: To find it I will search. <tool name="search" args={…}}   ← raw call, no answer
             [agent] step 0: … tool=""    [agent] outcome: reply accepted without <answer>

C4: exit 0   stdout: args.go
             [agent] step 0: … tool="search"
             [agent] tool search took=4ms ok
             [agent] step 1: … answerTag=true
             [agent] outcome: answer
```

So C4 converts one crash class into a normal reply and one "run ends with a raw
call" class into an executed tool call followed by the answer.

**What C4 does *not* fix:** absolute-path tool errors (C8), prose/filler answers
(C5/C6), wrong-file answers, step time. It changes only which replies are
recognised as tool calls.

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/agent.go` | `parseToolCall` rewritten; new `jsonObject` (balanced-brace scan that ignores strings/escapes, rejects invalid JSON) and `toolNamePattern` (accepts `name="x"`, `name=x`, `name x`); `regexp` import |
| `internal/agent/toolcall_test.go` (new) | 5 tests: a 20-form table, a no-panic guard, two end-to-end runs, and the 7 real C3 rejection strings |
| `internal/agent/trace_test.go` | one fixture updated: the C2 "unparsed tag" case used a form C4 now accepts, so it uses a tag with no JSON object instead |

`git diff` against `3845265` (C3 + C4): `agent.go` +61/−16, `trace.go` +27/−0,
`trace_test.go` +108/−2, `toolcall_test.go` +275 (new). C3's own part is the
+2 lines in `agent.go` and all of `trace.go`.

**Answer path unchanged otherwise:** `extractAnswer` still wins over a tool call
(C6 not delivered), the answer/tool branch order is untouched, and `executeTool`
still receives `json.RawMessage(call.Args)` — now guaranteed to be valid JSON.

**Known risk, stated:** the new parser takes the first `<tool` and the first `{`
after it, so a prose reply that mentions `<tool` and later contains a JSON object
would be treated as a call. A false call reaches `executeTool` as
`unknown tool: …` and is fed back to the model; it cannot crash. This did not
appear in either measured batch.

## 3. Tests added

`internal/agent/toolcall_test.go` (new, 275 lines):

| Test | Asserts |
|---|---|
| `TestParseToolCall_Forms` (20 subtests) | the documented form; missing `</tool>`; ` />`; `tool_name="…"`; `tool_name=…`; `tool_name …`; `>` inside JSON; braces inside a JSON string; escaped quote; preamble with an earlier `{…}`; first of two calls; and rejections: truncated tag, `<tool_name`, empty args, no tag, no name, unbalanced JSON, invalid JSON, trailing comma |
| `TestParseToolCall_NoPanicOnTruncatedTag` | 5 truncated inputs return `false` without panicking (the C3 crash) |
| `TestAgent_RecoversFromMalformedToolCall` | end-to-end: a call without `</tool>` runs the tool and the next answer is returned |
| `TestAgent_TruncatedCallNoLongerCrashes` | end-to-end: the crash string is returned as prose, trace still written, no panic |
| `TestParseToolCall_C3MeasuredRejections` (7 subtests) | the 7 call strings the C3 binary actually rejected in `c3d`/`c3e`, copied verbatim from the traces (including the stray `⟩`/`腮` glyphs), all parse under C4 |

The last test is the one that ties the fix to evidence rather than to a
synthetic idea: each of its 7 inputs is a reply that C3 lost, named by batch and
run. Added after the C4 binary was built; a rebuild produced the identical
sha256 (`3ab4249f…`), so the measured artifact did not change.

`trace_test.go` fixture change (1 test, `TestAgent_DebugTraceMarksUnparsedToolTag`):
its "tag present but unparsed" case used `tool_name="search"`, which C4 now
parses; the fixture is now `<tool name="search" args></tool>` — still rejected
(no JSON object) — and the assertion is unchanged. No assertion was weakened.

## 4. Old and new tests, full checks

All in `$T/wt-c3`:

| Check | Result |
|---|---|
| `gofmt -l .` | clean |
| `go build ./...` / `go build -o /dev/null ./cmd/teammate` | OK |
| `go vet ./...` | OK |
| `go test -count=1 ./internal/... ./tests/unit/` | **15/15 test packages ok** (all old tests + 5 new tests, 27 subtests) |
| `go test -race ./internal/agent ./internal/router` | OK |
| `golangci-lint run` | **0 issues**. The "6 pre-existing errcheck findings" seen during this work were a stale golangci-lint cache from the main checkout; a cleared cache reports none |
| Scripted model, case A | C3 panics, C4 returns prose (see §1) |
| Scripted model, case B | C3 returns the raw call, C4 executes the tool and answers |
| Live run, tracing on | tool line present, answers unchanged |

## 5. Results — two batches, 10 questions × 3 runs each

Binary `$T/teammate-c4` (sha256 `3ab4249f…`), from `$T/project`, config
`$T/teammate-3b.yaml`, one at a time, `TEAMMATE_DEBUG=1`.
Artifacts: `$T/measure/c4d/`, `$T/measure/c4e/` (30 `.out`/`.err` each,
`summary.tsv`), drivers `$T/c4d-30run.py`, `$T/c4e-30run.py`, analysis
`$T/analyze_c4.py`.

| Batch | answer-correct | clean | wrong | errors | empty |
|---|---|---|---|---|---|
| `c4d` | 27/30 | 27/30 | 3 | 0 | 0 |
| `c4e` | 23/30 | 23/30 | 6 | 1 | 0 |
| **C4, 60 runs** | **50/60** | **50/60** | **9** | **1** | **0** |

The two batches differ by 4 answer-correct runs (27 vs 23) — the same
within-binary spread seen with C2 (`c2final` 22 … `c2d` 18). That is why the
comparison below uses the 60-run totals and why no single batch is quoted alone.

Per question, 6 runs each:

| Q | Expected | C2 (c2c+c2d) | C3 (c3d+c3e) | **C4 (c4d+c4e)** | C4 vs C2 |
|---|---|---|---|---|---|
| q1 | `command.go` | 5/6, 0 err | 3/6, 1 err | **5/6, 0 err** | = |
| q2 | `command.go` | 2/6, 1 err | 3/6, 0 err | **3/6, 0 err** | +1 |
| q3 | `args.go` | 1/6, 1 err | 2/6, 1 err | **5/6, 0 err** | +4 |
| q4 | `command.go` | 3/6, 0 err | 3/6, 0 err | **5/6, 1 err** | +2 |
| q5 | `bash_completionsV2.go` | 4/6, 0 err | 5/6, 0 err | **6/6, 0 err** | +2 |
| q6 | `args.go` | 3/6, 0 err | 4/6, 1 err | **4/6, 0 err** | +1 |
| q7 | `flag_groups.go` | 5/6, 0 err | 4/6, 1 err | **6/6, 0 err** | +1 |
| q8 | `doc/man_docs.go` | 5/6, 0 err | 4/6, 0 err | **5/6, 0 err** | = |
| q9 | `cobra.go` | 5/6, 0 err | 5/6, 1 err | **6/6, 0 err** | +1 |
| q10 | `command.go` | 5/6, 0 err | 6/6, 0 err | **5/6, 0 err** | = |

**No question is worse than C2.** Three are equal (q1, q8, q10) and seven are
better; q1 also lost its error.

### 5.1 The parser defect, measured

The status field (C3) lets both sides be counted from the traces. "Genuine
parser rejection" = a reply with a tool tag, no `<answer>`, and no parsed call;
that is a call the loop dropped. Replies that carry an `<answer>` are excluded,
because the loop returns on the answer before parsing — a distinction the first
version of my driver got wrong (it counted answer+call replies as unparsed, so
its `unparsed` column shows 3 in `c4d` and 5 in `c4e` — 8 runs, none of them a
parser failure).

| | C3 (60 runs) | C4 (60 runs) |
|---|---|---|
| replies with a call that was dropped | **7** (`c3d` 3, `c3e` 4) | **0** |
| tool calls failing with `parse args: …` | **19** of 97 calls (20 %) | **0** of 80 |
| tool calls total / failed | 97 / 53 | 80 / 17 |
| — `absolute paths not allowed` | 25 | 12 |
| — `no such file or directory` | 9 | 5 |

So C4 removes both parser failure modes: the 7 dropped calls and the 19
`parse args` tool errors. Everything left in the tool column belongs to C8
(path handling), not to C4.

### 5.2 Timing ledger (60 runs)

| Component | Total | Share | Per-run max |
|---|---|---|---|
| LLM steps | 1 264 s | 98.0 % | 115.8 s (`c4e` q4-r1, 10 steps) |
| tool calls | 6.52 s | 0.51 % | 0.71 s |
| unexplained residual | 19.3 s | 1.5 % | **1.1 s** |

Unchanged conclusion from C3: the tools are not where the time goes. Batch 2 was
slower than batch 1 (median 23.2 s vs 13.6 s) with the same binary and the same
questions, so no cross-batch timing claim is made.

### 5.3 Every non-clean run, read by hand (10 of 60)

| Batch-run | Class | Evidence |
|---|---|---|
| c4d q2-r1 | answer-wins | reply has a valid `search` call **and** an `<answer>`; the answer ("The search results will provide me with…") is returned, nothing named |
| c4d q6-r3 | answer-wins | same shape; the answer invents `utils.py` (`NoArgs` is in `args.go`) |
| c4d q10-r1 | answer-wins | same shape; filler answer about `SetFlagErrorFunc` |
| c4e q1-r3 | no call at all | `toolTag=false`: asks the user which class/namespace `Execute` means |
| c4e q2-r1 | answer-wins | valid `search` call + filler `<answer>` |
| c4e q2-r3 | prose returned | search ok, `read_file` on an absolute path rejected, then prose ("we can see that `ParseFlags` is a function within the `Command` struct…") |
| c4e q3-r3 | answer-wins | valid call + `<answer>` describing what the results will show |
| c4e q4-r1 | **max steps** | 10/10 steps: 3 × absolute path, 2 × `no such file`, 5 parsed calls; empty stdout, exit 1 |
| c4e q6-r2 | answer-wins | valid call + `<answer>` ("Please wait while the search is performed") |
| c4e q8-r1 | answer-wins | valid call + `<answer>` describing the future results |

Class totals over these 10 runs: **answer-wins 7**, prose returned 1, no call 1,
max steps 1, panic **0**, `parse args` **0**. (One more answer-wins reply,
`c4e` q4-r2, was answer-correct and clean — the answer happened to name the
file — so it is not in the table.) C4 has **no correct-but-not-clean runs at
all**: clean 50 = correct 50, whereas C3 had one. For comparison, C3's 22
non-clean runs were 3 panics, 2 max-steps, 3 hallucinated answers, 6 filler
answers, 7 prose/unparsable-call, 1 no-call. C4 removes the panics, the
dropped-call class and the raw-call echo outright; the answer-vs-tool ordering
cases that remain are C6's scope (C6 not delivered).

## 6. Comparison with C2 — and with C3

All binaries have 60 runs over the same 10 questions, 3 runs per batch, 2
batches. C2 = `c2c` (the batch in the C2 report) + `c2d` (contemporaneous
control run after C3 was measured, C3 code absent).

| Metric | C1 | C2 (60) | C3 (60) | **C4 (60)** | C4 vs C2 |
|---|---|---|---|---|---|
| answer-correct | 17/30 | 38/60 | 39/60 | **50/60** | **+12** (Fisher p = 0.022) |
| clean-run | 17/30 | 37/60 | 38/60 | **50/60** | **+13** |
| wrong | 12/30 | 20/60 | 16/60 | **9** | −11 |
| errors | 1/30 | 2/60 | 5/60 | **1** | −1 (p = 1.00) |
| empty | 0 | 0 | 0 | 0 | 0 |

C4 vs C3: +11 answer-correct (p = 0.036), errors 1 vs 5 (p = 0.21).

### 6.1 Is the gain real, or batch luck?

The honest limits and why the gain survives them:

1. **The within-binary spread is 4 runs** (27 vs 23), which is the ±3–4 band
   measured on near-identical C2 binaries. A 12-run gain is outside it.
2. **C4's worse batch (23) is still above every C2 batch** (22, 19, 20, 18).
   The gain does not depend on the good batch.
3. **The mechanism matches the measurement.** The two things C4 changes are
   measurable in the traces and both went to zero (§5.1), and the failure
   classes C4 owns — panics, dropped calls, `parse args` loops — are gone from
   both batches. The classes that still produce non-clean runs (answer-vs-tool
   ordering, absolute paths) are untouched by C4 by design.
4. **What is not claimed:** C4 does not fix answer-vs-tool ordering — 7 of the 9
   remaining wrong runs are exactly that — and it does not touch path handling.
   Those are C6 and C8.

### 6.2 Error count

1 error in 60 runs (`c4e` q4-r1), against C2's 2 and C3's 5. It is a max-steps
loop caused by absolute-path `read_file` rejections — the class C1 already had
(`q9-r1`) and C8 targets. **No panic and no dropped call in either batch**, which
is the part C4 owns. With 1-vs-2 this is not a claim of improvement; it is the
absence of the classes C4 was meant to remove.

### 6.3 Known risk, checked against the runs

The risk stated in §2 — first `<tool` plus first `{` can create a call from
prose — did not occur: 80 tool calls, **0 `unknown tool` errors** (nothing was
over-parsed into a failing call) and **0 genuine rejections** (nothing was
dropped). The counters are in `$T/measure/c4d`/`c4e` and were read by hand, not
just by the driver.

## 7. Decision and artifacts

- **C4: implemented, tested, measured on two 30-run batches; awaiting review,
  not committed.** C3 stays uncommitted underneath it in the same worktree, as
  requested.
- The two issues of §1 are fixed and proven twice: with a scripted model (exact
  bytes in, exact behaviour out) and in the real batches (7 dropped calls → 0,
  19 `parse args` errors → 0).
- Results against C2: +12 answer-correct, +13 clean, no question worse, errors
  2 → 1. The remaining failures are C6 (answer ordering) and C8 (paths).
- Recommendation: keep C3 + C4, deliver **C6** next (answer vs tool call in one
  reply), then C8.

```
$T/wt-c3                        C1 + C2 + C3 + C4 (deliverable; C3, C4 uncommitted)
$T/teammate-c4                  binary measured (sha256 3ab4249f…)
$T/measure/c4d/, c4e/           the two batches + sha256
$T/c4d-30run.py, c4e-30run.py   drivers
$T/analyze_c4.py                combined metrics, census, ledger
$T/fake_ollama.py, fake-replies.json, fake-ollama-11501.yaml
                                scripted model for the before/after in §1
$T/measure/c3d/, c3e/, c2c/, c2d/   comparison batches
$T/teammate-c3, teammate-c2     comparison binaries
docs/archive/C3_change_result.md  C3 report incl. the error analysis used here
```
