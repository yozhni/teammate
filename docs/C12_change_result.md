# C12 change result — an unparseable tool call cannot reach stdout

Date: 2026-11-20. Base commit `fe21fdd` (C6 + C8, the shipped `main`).
Measured binary: `$T/teammate-c12`, sha256
`f714b0a069a977d456260ef605698911d449fa0577e572530df65ae032c49284`
(rebuilt after the docs: identical). Branch `c12` in `$T/wt-c12`,
uncommitted: `agent.go` +89, `trace.go` +1/−1, `toolcall_test.go` +9/−5, new
`unparsed_call_test.go`.

Status: **delivered** as `2315cb8` on 2026-11-20. Verdict: **keep** — a correctness guard
whose value is proven by the exact C6 replay and the scripted fixture, not by a
batch delta (the guard did not fire in 60 runs; the class it removes did not
occur in the C8 baseline either).

Environment rebuilt 2026-11-20 after the host restart cleared `$T`
(`docs/agent-change-log.md` §1): corpus `$T/project2` = `tests/testdata/cobra`
without `.git`/`testdata`, 66 files / 36 `.go`; index built with the shipped
binary, **19 files / 873 chunks**, identical to the C4/C6/C8 corpus; config
`$T/teammate-3b.yaml` (`qwen2.5:3b`); `tester.md` §0 smoke: relative read `ok`,
absolute read `ok` (C8 holding), live 3B run `search ok` → `command.go`.

## 1. Issue addressed, before and after

**The defect.** When no call parses and no `<answer>` is present, the loop
returned the whole reply — including the call text — as the answer. C6
measured one such run (`c6g/q10-r1`: broken first echo, valid second echo
ignored, raw call printed). C1-only measured five (`q1-r1`, `q2-r2`, `q3-r3`,
`q5-r1`, `q9-r2`).

### Scripted model, exact failing strings, model held constant

Same bytes to both binaries, same corpus, fake Ollama on port 11502:

| Fixture | `teammate-c8` (`fe21fdd`) | `teammate-c12` (this change) |
|---|---|---|
| truncated call, then `<answer>args.go</answer>` | stdout `<tool name="search" args</tool>`, exit 0 | stdout `args.go`, exit 0 |
| truncated call repeated 12× | stdout `<tool name="search" args</tool>`, exit 0 | stdout empty, exit 1: `agent produced 3 unparseable tool calls in a row; last reply: <tool name="search" args</tool>` |
| **C6 `q10-r1` shape**: malformed first echo + valid second echo, then `<answer>command.go</answer>` | stdout is the whole reply, both echoes printed, exit 0 | stdout `command.go`, exit 0 (one correction, then the answer) |

Tracing on vs off on the new binary: stdout byte-identical
(`diff` empty), so the trace adds no parse side effect.

### Real-run counts

| Metric | C8 baseline (60 runs) | C12 (60 runs) |
|---|---|---|
| runs printing `<tool` on stdout | **0** | **0** |
| trace `toolTag=true tool=""` (parser rejected a tag) | 0 | **0** |
| unparseable-call outcomes | 0 | **0** (guard never fired) |

So the batch confirms the absence of the defect; it cannot demonstrate a
frequency drop, because the C8 baseline had none. That is the honest limit of
this measurement, and it is why the fixture above carries the verdict.

**What this does not fix.**
- `c6g/q8-r1`'s invented **tool name** (`tool_name`) is a model error: the call
  parses and executes as an unknown tool. C12 neither creates nor removes it.
- The original C12 proposal's second half — "scan `<tool` candidates and take
  the last parseable one" — is **not** delivered. A reply with a broken first
  echo and a valid second one is now rejected and retried instead of executing
  the second echo. No raw text escapes, but one step is spent; see §6 for why
  it stayed out of this change.
- q4's wrong answer and max-steps run are C14 and C15 (§5.3).

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/agent.go` | the terminal fallback checks `hasToolTagOutsideAnswer`; if a call tag remains, it sends `malformedCallReminder` back and retries, and after **2 corrections in a row** fails with `agent produced N unparseable tool calls in a row; last reply: …` (truncated to 200 bytes on a rune boundary). Replies with **no** call tag still return as prose — 35 of the 39 call-less endings measured were correct answers, so that path is untouched. `parseToolCall` now ignores tool syntax inside `<answer>`; new helpers `answerSpan`, `stripAnswer`, `hasToolTagOutsideAnswer`, `snippet`. |
| `internal/agent/trace.go` | `toolTag` uses the same answer-aware predicate as the loop, so the trace cannot claim a call the loop would not parse. |
| `internal/agent/toolcall_test.go` | `TestAgent_TruncatedCallNoLongerCrashes` keeps its no-panic and trace assertions but expects the **next reply's answer** (`done`) instead of the echoed tag. This is the intended behaviour change C12 makes; the old expectation was the defect. |
| `internal/agent/unparsed_call_test.go` | new regression file, 5 tests (§3). |

**Known risk and how it was checked.** Rejecting a reply that *mentions* tool
syntax in prose could burn a step. Two mitigations: syntax inside `<answer>` is
never treated as a call, and the retry is capped at 2. The 60-run batch shows
0 rejections, so the risk did not materialise; the scripted loop fixture proves
the cap terminates instead of running to max steps.

## 3. Tests added

| Test | What it asserts |
|---|---|
| `TestAgent_UnparseableCallIsNotReturnedAsAnswer` | exact C1/C3 string `<tool name="search" args</tool>`: the reply is not returned, the model gets a message containing "could not be parsed", and the next answer (`args.go`) is returned. Fails on `fe21fdd`. |
| `TestAgent_UnparseableCallStopsWithError` | 8 unparseable replies in a row end in an error naming "unparseable tool call", within 4 LLM calls — no loop to max steps, no raw text. Fails on `fe21fdd`. |
| `TestParseToolCall_IgnoresSyntaxInsideAnswer` | a call quoted inside `<answer>` is not parsed, and `extractAnswer` still returns the answer text. Fails on `fe21fdd`. |
| `TestHasToolTagOutsideAnswer` (6 subtests) | tag outside/before/after an answer block is a failure; tag inside the answer, prose that names tools, and an unclosed answer are pinned. |
| `TestSnippetKeepsRuneBoundary` | the 200-byte truncation never cuts a multi-byte rune. |

All five fail-or-are-meaningless on the base tree: the first three fail as
shown in §1; the helper tests cover new functions.

## 4. Old and new tests, full checks

In `$T/wt-c12` at `fe21fdd` + the change:

| Check | Command | Result |
|---|---|---|
| format | `gofmt -l .` | 0 files |
| build | `go build ./...`, `go build -o /dev/null ./cmd/teammate` | OK |
| vet | `go vet ./...` | OK |
| unit + integration | `go test -count=1 ./internal/... ./tests/unit/` | **15/15 packages ok** |
| race | `go test -race -count=1 ./internal/agent` | OK |
| lint | `golangci-lint run` (cache cleared) | **0 issues** |
| artifact | rebuild `teammate-c12` at the end | sha256 `f714b0a0…`, identical to the measured binary |
| trace parity | same fixture with `TEAMMATE_DEBUG=1` and off | stdout byte-identical |
| leak check | grep `/private/` in all 60 `.err` files | 0 occurrences |

## 5. Results

Two 30-run batches, one at a time, 10 questions × 3 runs, `$T/teammate-3b.yaml`,
`qwen2.5:3b`, `TEAMMATE_DEBUG=1`. Artifacts: `$T/measure/c12a`,
`$T/measure/c12b`.

### 5.1 Batches

| Batch | answer-correct | clean | wrong | error | empty | mean s | median s | max s |
|---|---|---|---|---|---|---|---|---|
| c12a | 29/30 | 29 | 1 | 0 | 0 | 12.9 | 9.7 | 32.6 |
| c12b | 29/30 | 29 | 0 | 1 | 0 | 17.3 | 12.1 | 91.1 |
| **combined** | **58/60** | **58** | **1** | **1** | **0** | **15.1** | **10.9** | **91.1** |
| C8 baseline (same corpus) | 57/60 | 57 | 2 | 1 | 0 | 39.5 | 24.1 | 439.5 |

Timing is not comparable across batches; the C8 mean carries one 439.5 s
outlier.

### 5.2 Per question (answer-correct /6, errors)

| Q | C8 | C12 | Verdict |
|---|---|---|---|
| q1 `Execute` | 6 | 6 | same |
| q2 `ParseFlags` | 6 | 6 | same |
| q3 `PositionalArgs` | 6 | 6 | same |
| q4 `Command` struct | 3 (err 1) | **4** (err 1) | +1, still worst |
| q5 `GenBashCompletionV2` | 6 | 6 | same |
| q6 `NoArgs` | 6 | 6 | same |
| q7 `MarkFlagsMutuallyExclusive` | 6 | 6 | same |
| q8 `GenManTree` | 6 | 6 | same |
| q9 `EnablePrefixMatching` | 6 | 6 | same |
| q10 `SetFlagErrorFunc` | 6 | 6 | same |

**No question worse; q4 +1.**

### 5.3 Every non-clean run, hand-audited

| Run | Verdict | What happened | Class |
|---|---|---|---|
| `c12a/q4-r1` | WRONG | 4 steps: `search "Command"`, `graph_query callees`, `search`; never called `read_file`. Answer: "the `Command` struct is not directly defined in any single file" | **C14** |
| `c12b/q4-r1` | **ERROR** (max steps, 91.1 s) | 10 steps: 4 searches, 1 `graph_query`, 5 failed `read_file` of invented paths (`vendor/github.com/spf13/cobra/command.go` ×3, `main.go`, `github.com/spf13/cobra`); no answer | **C15** |

Two non-clean runs, two attributed, no "misc". Both are the pre-existing q4
shape C8 already exposed.

### 5.4 Tool census and timing ledger

| Metric | C8 (60) | C12 (60) |
|---|---|---|
| calls ok | 84 | 76 — `search` 65, `graph_query` 7, `read_file` 4 |
| tool errors | 5 (4 `no such file`, 1 unknown tool) | **9** — all `read_file`, 4 runs |
| `read_file` ok / attempts | 5/9 | 4/13 |
| mean steps/run | 2.40 | 2.40 |
| mean tool calls/run | 1.42 | 1.42 |

The 9 read errors are pre-existing C15 shapes, concentrated in q4/q9:
`vendor/…/command.go` ×4 (2 runs), `path/to/cobra.go` ×2 (2 runs), `main.go`,
`github.com/spf13/cobra`, and one C8 outside-root rejection. All messages are
relative; **0** contain the root. C12 adds no tool-side behaviour, so the
error-count rise is model variance in q4/q9, not a C12 effect — but it is
reported rather than explained away.

Ledger: wall 906.5 s = steps 890.4 (98.2 %) + tools 5.07 (0.56 %) + residual
11.0 (1.2 %), per-run residual max 3.1 s. No timing outlier this time.

## 6. Comparison with the previous commit

Baseline `fe21fdd`, same corpus, same questions: **57/60**.

| | C8 | C12 | Delta |
|---|---|---|---|
| answer-correct | 57 | **58** | +1 |
| clean | 57 | 58 | +1 |
| wrong | 2 | 1 | −1 |
| error | 1 | 1 | 0 |
| empty | 0 | 0 | 0 |

- +1 is **inside the ±3–4 noise band** for 30-run batches; Fisher's exact test
  on 58/60 vs 57/60 gives **p = 1.00**. This is not an improvement claim.
- Errors: 1 vs 1, both max-steps on q4, both C15-shaped.
- No question worse; one question (q4) +1.
- The change's real evidence is the fixture table in §1: the exact C6 string
  flips from "raw call printed, exit 0" to "answer, exit 0", and the repeating
  model flips from "raw call printed" to a bounded error.

**Why the second half of the original proposal was not included.** "Take the
last parseable `<tool` candidate" would recover `c6g/q10-r1`'s second echo
instead of retrying it. It was left out because (a) the approved §7.1 scope for
C12 is the escape guard, (b) the shape did not occur in the C8 baseline or in
either C12 batch (q10 6/6 on both trees), and (c) it changes which call the
loop executes, which needs its own before/after. The retry already prevents the
leak. If the shape recurs, it is a separate, measurable change.

## 7. Decision and artifacts

**Verdict: keep.** The class-A leak is closed by construction: a reply with an
unparsed call outside `<answer>` can no longer be returned, the retry is
bounded, and syntax inside an answer is not executed. Measured delta +1
(noise), no question worse, errors equal, and the exact measured C6 reply now
returns `command.go` instead of the raw call.

Delivery: committed as **`2315cb8`** on branch `c12`, parent `fe21fdd`, hook
checks green (vet, build, lint 0 issues, unit tests), and **pushed to `main`**
on 2026-11-20 (`fe21fdd..2315cb8`, fast-forward; `origin/main` = `2315cb8`).

Artifacts: worktree `$T/wt-c12`; binary `$T/teammate-c12` sha256 `f714b0a0…`;
batches `$T/measure/c12a`, `$T/measure/c12b`; driver `$T/c12-30run.py`; scripted
fixtures `$T/c12-retry.json`, `$T/c12-loop.json`, `$T/c12-q10.json`, server
`$T/fake_ollama.py`, config `$T/fake-ollama-11502.yaml`; fixture outputs
`$T/measure/c12-smoke/`; corpus and index `$T/project2`.

Retention (`tester.md` §8): C12 landed as `2315cb8`, so the last three
delivered commits are C4 (`e8d731f`), C6+C8 (`fe21fdd`) and C12 (`2315cb8`);
`docs/C3_change_result.md` has been moved to `docs/archive/`.
