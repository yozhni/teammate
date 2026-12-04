# C19 — the agent sees the conversation history (change result)

Date: 2026-12-04. Base `bd79e51`; candidate = base + this change. Plan:
[`docs/C19_agent_history_plan.md`](C19_agent_history_plan.md). Measured with
`tester.md`: two 30-run batches, not 15.

## 1. What changed

| File | Change |
|---|---|
| `internal/agent/agent.go` | `Agent.history`; `SetHistory` copies the slice; `Run` builds `system → history → query`; `trimHistory` keeps the fixed prefix (system + history + query) and drops the oldest step pairs instead of the newest |
| `internal/router/router.go` | `RouteAgent` calls `a.SetHistory(r.history)` |
| `internal/agent/agent_test.go` | `TestAgent_SecondRequestCarriesHistory`, `TestAgent_EmptyHistoryNoOp`, `TestTrimHistory_KeepsNewestPairs`, `TestTrimHistory_HistoryAndQueryPreserved` |
| `internal/router/router_test.go` | `TestRouter_RouteAgent_PassesHistory` |
| `scripts/agent-batch.py`, `scripts/agent-questions/{single,multi}.json` | Measurement driver and question sets, so the batches are reproducible from git |

The change adds no language list, no path literal and no platform branch. The
only new data is the history the CLI already loads from the session file and
passes through `Router.SetHistory`.

## 2. Before-change evidence

Two tests were written against `bd79e51` in a detached worktree and fail there:

```
$ go test -count=1 -run 'TestTrimHistory_KeepsNewestPairsBeforeC19|TestRouter_RouteAgent_PassesHistoryBeforeC19' ./internal/agent ./internal/router
--- FAIL: TestTrimHistory_KeepsNewestPairsBeforeC19 (0.00s)
    c19_before_test.go:28: newest step pair was dropped; got 10 messages: [{Role:system Content:sys} {Role:user Content:query} {Role:assistant Content:call 0} ...]
FAIL	github.com/yozhni/teammate/internal/agent	1.194s
--- FAIL: TestRouter_RouteAgent_PassesHistoryBeforeC19 (0.01s)
    c19_before_test.go:36: agent did not see history: [{Role:system Content:You are a code analysis agent...} {Role:user Content:Which package does that file belong to?}]
FAIL	github.com/yozhni/teammate/internal/router	1.193s
```

The first failure is the second defect in the plan: `trimHistory` returned
`msgs[:keep]`, so the newest assistant/result pair was the first to go. The
second is the reported gap: `RouteAgent` never called `SetHistory`, so the
follow-up request contained only the system prompt and the follow-up question.

## 3. Deterministic tests after the change

```
$ go test -count=1 ./internal/agent ./internal/router
ok  	github.com/yozhni/teammate/internal/agent	3.202s
ok  	github.com/yozhni/teammate/internal/router	2.201s

$ go test -race -count=1 ./internal/agent ./internal/router
ok  	github.com/yozhni/teammate/internal/agent	7.277s
ok  	github.com/yozhni/teammate/internal/router	4.439s
```

`TestAgent_SecondRequestCarriesHistory` asserts the exact request order
`[system, user(turn 1), assistant(turn 1), user(follow-up)]` and that the
follow-up is not replaced by a tool instruction. `TestAgent_EmptyHistoryNoOp`
keeps the no-history request at `[system, query]`.

## 4. Measurement setup

| Item | Value |
|---|---|
| Base binary | `bd79e51`, `-trimpath -buildvcs=false`, sha256 `cd95adb00870919414400e54973d33ca7f661124ce1d3d64aa0ed932631cc401` |
| Candidate binary | current tree, `-trimpath -buildvcs=false`, sha256 `556fe12b6d1252a4393d572292b210737bdab8c5158ba015edc1bdaf251e6a38` |
| Config | `/tmp/teammate-c19/teammate-3b.yaml`: Ollama, `qwen2.5:3b` for chat and agent, CodeRankEmbed for vectors, `chat_timeout: 2m`, `embed_timeout: 10m`, `keep_alive: 30m`, `num_ctx: 8192` |
| Corpus | `tests/testdata/cobra` at `adbc8813` (`adbc8813901bba65827259daa8e22ff94ec1f30e`) |
| Index | built once with the base binary; `vector` mtime 2026-12-03 12:16; fingerprint of all index files `7842cad77417eda23d751c77a3d36130d6d9a603e230787df66031e44de6d4d4` |
| Single-turn set | 10 questions × 3 runs = 30 per batch |
| Multi-turn set | 5 scenarios × 6 runs = 30 follow-ups per batch; turn 1 is a fresh session, turn 2 reuses it |
| Verdict rule | `CORRECT` = exit 0, expected substring present, no raw `<tool` tag on stdout; `WRONG` = exit 0 but the substring is absent or a tool tag leaked; `ENV-ERROR` = Ollama/connection/timeout; `AGENT-ERROR` = other non-zero exit |

Driver usage is committed with the question sets:

```
$ python3 scripts/agent-batch.py --help
usage: agent-batch.py [-h] --kind {single,multi} --questions QUESTIONS
                      --binary BINARY --repo REPO --config CONFIG --out OUT
                      --runs RUNS [--session-prefix SESSION_PREFIX]
                      [--timeout TIMEOUT] [--env-retries ENV_RETRIES]
...
```

Every query keeps its stdout and stderr as `<scenario>-r<run>-t<turn>.{out,err}`
next to `summary.json` and `summary.tsv`.

## 5. Correction to the approved multi-turn set

The plan's scenario 4 asked “Which file defines the `Flag` type?”. Cobra has no
`Flag` type: `Flag` comes from `spf13/pflag`, which is a dependency, not part of
the indexed cobra corpus. The scenario would have been unanswerable by
construction.

Scenario 4 now asks “Which file defines the `CompletionOptions` type?” →
“What is the name of that file's package?”. Evidence:
`completions.go:107` `type CompletionOptions struct`, package `cobra`. The other
four scenarios are unchanged.

The corpus was checked for every expected answer:

| Fact | Location |
|---|---|
| `type Command struct` | `command.go:54` |
| `func (c *Command) ParseFlags` | `command.go:1868` |
| `func (c *Command) ExecuteC` | `command.go:1084` |
| `type CompletionOptions` | `completions.go:107` |
| `cmd.execute(flags)` call site | `command.go:1148`, inside `ExecuteC` |

## 6. Results

### 6.1 Single-turn regression (30 runs per batch)

| Batch | Base | Candidate | Delta | Within ±3–4 |
|---|---|---|---|---|
| 1 | 30/30 | 30/30 | 0 | yes |
| 2 | 30/30 | 30/30 | 0 | yes |

Per question, both baseline and candidate were 3/3 on all ten in both batches.
The change does not alter a single-turn request: history is empty, so `Run`
still builds `[system, query]`.

### 6.2 Multi-turn follow-up (30 follow-ups per batch)

| Scenario | Turn 2 question | Base 1 | Base 2 | Cand 1 | Cand 2 |
|---|---|---|---|---|---|
| m1 | Which package does that file belong to? | 0/6 | 0/6 | 4/6 | 5/6 |
| m2 | What is the name of the type that method is attached to? | 1/6 | 1/6 | 6/6 | 6/6 |
| m3 | Is that file in the same package as `Command`? | 6/6 | 5/6 | 6/6 | 6/6 |
| m4 | What is the name of that file's package? | 0/6 | 0/6 | 6/6 | 5/6 |
| m5 | Which of those files did you just name? | 0/6 | 0/6 | 6/6 | 6/6 |
| **Total** | | **7/30** | **6/30** | **28/30** | **28/30** |

Turn-1 correctness was 26/30 in both baseline batches (four m5 turn-1 failures
and one `max steps`; the remaining m5 miss answered without the call). With
history it was 28/30 and 30/30: the candidate fixed most of the m5 turn-1
failures, and it did not regress the turn-1 check.

The six candidate follow-up misses are factual model errors, not lost context:
m1 and m4 answered `cmd` or `teammate` where the file declares `package
cobra`. The history was present; the model read the wrong package block. That
class also appears without this change and is not counted as a history failure.

### 6.3 Verdict classes

| Batch | CORRECT | WRONG | AGENT-ERROR | ENV-ERROR |
|---|---|---|---|---|
| Base multi 1 | 33 | 27 | 0 | 0 |
| Base multi 2 | 32 | 27 | 1 | 0 |
| Cand multi 1 | 56 | 4 | 0 | 0 |
| Cand multi 2 | 58 | 2 | 0 | 0 |

The single `AGENT-ERROR` is a `max steps (10)` run in m5 turn 1, not an
environment failure. No ENV timeouts occurred in either baseline batch.

Baseline m1 and m4 follow-ups are 0/12: without history the agent asks which
file the question refers to. m3 is answerable without history because the
question names `Command`, so most of its runs count for the baseline. That was
anticipated in the plan and is why the gate uses a delta over the measured
baseline rather than a zero baseline.

### 6.4 Gates

| Gate | Target | Result | Verdict |
|---|---|---|---|
| Follow-up correctness | ≥ 24/30 per batch | 28/30, 28/30 | **PASS** |
| Follow-up gain | ≥ +15 over baseline per batch | +21 (7→28), +22 (6→28) | **PASS** |
| Single-turn regression | within ±3–4 of 30/30 | 30/30, 30/30 (delta 0) | **PASS** |
| Turn-1 correctness | not below 26/30 | 28/30, 30/30 | **PASS** |
| New failure class | 0 unparseable, 0 over `maxFailedReads`, ≤1 ENV timeout | 0 unparseable, 0 `maxFailedReads`, 0 ENV | **PASS** |

All five pre-registered gates pass in both batches. The change is accepted.
The remaining 2/30 follow-up misses per batch are the package-name
hallucination described above; they are not caused by the history change and
are not hidden by this result.

## 7. Reproducibility

The driver and both question sets are committed, so the batches can be rerun
without the external `c18-run.py` that was lost twice:

```bash
python3 scripts/agent-batch.py --kind single \
  --questions scripts/agent-questions/single.json \
  --binary <binary> --repo tests/testdata/cobra \
  --config /tmp/teammate-c19/teammate-3b.yaml \
  --out <dir> --runs 3 --session-prefix <prefix>

python3 scripts/agent-batch.py --kind multi \
  --questions scripts/agent-questions/multi.json \
  --binary <binary> --repo tests/testdata/cobra \
  --config /tmp/teammate-c19/teammate-3b.yaml \
  --out <dir> --runs 6 --session-prefix <prefix>
```

Raw batches for this report:
`/tmp/teammate-c19/{base-single1,base-single2,cand-single1,cand-single2,base-multi1,base-multi2,cand-multi1,cand-multi2}/`.
