# C19 — the agent sees the conversation history (plan for review)

Status: **plan only — nothing implemented.** Base commit `bd79e51`. No code, no
commit, no batch until this plan is approved.

Goal: `teammate query --agent --session <name>` must answer follow-up questions
using the earlier turns of that session. Today the CLI loads the session and
calls `Router.SetHistory`, but `RouteAgent` never passes it to the agent, so the
agent starts from zero every time. The VS Code chat panel passes
`--session teammate-vscode`, so its follow-ups are affected by the same gap.

## 0. What exists today (evidence)

| Claim | Evidence |
|---|---|
| Sessions are already loaded and passed to the router | `cmd/teammate/query.go:96` `r.SetHistory(hist.Messages)`; `internal/conv/history.go` |
| Non-agent routes insert history | `internal/router/router.go:161,188` call `withHistory(ctxResult.Messages, r.history)` |
| The agent route ignores it | `router.go:208` `RouteAgent` builds `agent.CreateAgent(...)` and calls `a.Run(ctx, query)`; no history is passed |
| The agent builds a fresh two-message prompt | `internal/agent/agent.go:113-116` `[{system}, {user: query}]` |
| History shape | `conv.History.Append` writes aligned `user`, `assistant` pairs, so `len(history)` is even |
| Trimming assumes index 1 is the query | `agent.go:408-427` |

## 1. Second defect found while reading `trimHistory` (must be fixed here)

`trimHistory` claims to keep the most recent reasoning:

```go
// Pairs are removed in order, so the most recent reasoning context survives.
```

but returns `msgs[:keep]`, i.e. it keeps the **oldest** prefix and drops the
**newest** pairs. In an agent loop the messages only grow, so once the budget is
crossed the step that just produced a tool result is trimmed away before the
next LLM call: the model re-issues the same call and the loop runs to
`maxSteps`.

The existing test does not catch it: `TestTrimHistory_OverBudgetDropsOldest`
only asserts that the system prompt and the query survive and that the result
fits the budget. Its name asserts the intent the code contradicts.

History makes this worse (the fixed prefix grows, so trimming starts earlier),
which is why the fix belongs in this change and not in a separate one.

Proven by a test that fails on `bd79e51` before the change (tester.md step 1,
same-input harness — no model needed): over budget with three
assistant/result pairs, the newest pair is absent from the trimmed slice.

## 2. Design

`internal/agent/agent.go`

- Add `history []types.Message` to `Agent` with
  `// SetHistory sets prior turns inserted after the system prompt.`
- `Run` builds `system` → `history` → `query`.
- Rewrite `trimHistory` with a fixed prefix instead of index 1:

```go
fixed := 1 + len(a.history) + 1 // system + history + current query
if len(msgs) <= fixed { return msgs }
total := estimateMessageTokens(msgs)
if total <= a.contextBudget { return msgs }

drop := fixed // first step pair
for total > a.contextBudget && drop+1 < len(msgs) {
    total -= estimateMessageTokens(msgs[drop : drop+2])
    drop += 2
}
out := make([]types.Message, 0, len(msgs)-(drop-fixed))
out = append(out, msgs[:fixed]...)
out = append(out, msgs[drop:]...)
return out
```

- Never drop the system prompt, the history block, or the current query.
- Keep the pair boundary, so an assistant tool call and its user result are
  dropped together.
- If the fixed prefix alone exceeds the budget, return the prefix unchanged and
  let the LLM layer report truncation — the same failure mode as today, but
  visible instead of silent.

`internal/router/router.go`

- `RouteAgent`: `a.SetHistory(r.history)`.
- `Route`/`RouteStream` keep using `withHistory`; no behaviour change there.

`internal/agent/agent.go` doc comment on `trimHistory` is corrected to match the
new behaviour.

## 3. Tests

Deterministic (no Ollama):

- `TestAgent_SecondRequestCarriesHistory` — scripted fake client, session with
  one turn, run `“Which file did you just name?”`; assert the second request's
  messages are `[system, user(turn 1), assistant(turn 1), user(follow-up)]` in
  that order and that no tool tag is injected.
- `TestAgent_EmptyHistoryNoOp` — with no history the request is byte-identical
  to today's `[system, query]`.
- `TestRouter_RouteAgent_PassesHistory` — `SetHistory` then `RouteAgent`,
  assert the fake client saw the turn.
- `TestTrimHistory_KeepsNewestPairs` — **fails on `bd79e51`**, passes after.
- `TestTrimHistory_HistoryAndQueryPreserved` — over budget with history: system,
  every history message and the query survive; the oldest step pair is gone.
- Existing tests (`TestTrimHistory_UnderBudget`, `TestTrimHistory_ShortMessages`)
  are kept unchanged.

## 4. Measurement (tester.md, two 30-run batches — not 15)

Pre-registered before the first run:

| Item | Value |
|---|---|
| Base | `bd79e51`, candidate = base + this change |
| Binaries | `-trimpath -buildvcs=false`, sha256 recorded for both |
| Config | `$T/teammate-3b.yaml` (`qwen2.5:3b`, CodeRankEmbed), corpus cobra at `adbc8813`, index rebuilt and fingerprinted |
| Single-turn set | the existing 10 questions × 3 runs = 30 per batch (regression) |
| Multi-turn set | 5 scenarios × 6 runs = 30 follow-ups per batch; turn 1 is a fresh session, turn 2 depends on it |

Multi-turn scenarios (turn 1 → turn 2), all answerable from the cobra corpus:

1. “Which file defines the `Command` struct?” → “Which package does that file belong to?”
2. “Where is `ParseFlags` defined?” → “What is the name of the type that method is attached to?”
3. “Which file defines `ExecuteC`?” → “Is that file in the same package as `Command`?”
4. “Which file defines the `Flag` type?” → “What is the name of that file's package?”
5. “Which functions in `command.go` call `execute`?” → “Which of those files did you just name?”

Gates:

- Follow-up correctness: candidate **≥ 24/30**, and at least **+15** over the
  baseline. The baseline is expected to be near zero but is measured, not
  assumed; if retrieval accidentally answers a follow-up, that run counts for
  the baseline.
- Single-turn: candidate within **±3–4** of the baseline, the band used for C18.
- Turn-1 correctness unchanged.
- No new failure class: 0 unparseable tool calls, 0 runs over `maxFailedReads`,
  at most one verified ENV timeout per batch (as in C18).

Report: `docs/archive/C19_change_result.md` with the batch tables, the two failing
before-change tests quoted with their output, and the exact counters.

## 5. Reproducibility gap to close (decision requested)

The C14/C18 driver (`$T/c18-run.py`) lived outside the repo and was wiped by an
environment reset twice; Run 1 of C18 lost its artifacts that way. Two 30-run
batches are not reproducible if the driver and the question set are not in git.

**Recommended:** commit `scripts/agent-batch.py` plus
`scripts/agent-questions/{single,multi}.json` (question, expected answer,
verdict rule) and record `--help` output in the report. The script stays out of
the build and the test gate; it is a measurement tool.

Alternative: keep the driver external but record its sha256, the question set
inline in the report, and the exact verdict rules.

## 6. Checks before delivery

- `gofmt -l .`, `go build ./...`, `go vet ./...`,
  `go test -count=1 ./internal/... ./tests/unit/` (15/15 packages),
  `go test -race -count=1 ./internal/agent ./internal/router`,
  `golangci-lint run` (report the delta, not the absolute).
- 3a: the change introduces no language list, no path literal and no platform
  branch; the only new data is config-provided history.
- 3b: history enters through `SetHistory`, the agent does not read the session
  file itself; `trimHistory` stays a pure function of messages and budget.
- Live run with `TEAMMATE_DEBUG=1` and without: identical answer, tracing adds
  no parse side effects; binary sha256 unchanged after the final rebuild.

## 7. Risks

| Risk | Mitigation |
|---|---|
| History eats the context budget | Fixed-prefix trim with a drop-oldest policy; `MaxHistoryTurns` already bounds the session file |
| A past answer was wrong, and the model anchors on it | Out of scope: history is what the user saw; the prompt already tells the model to verify with tools |
| Follow-up gain is noise | 30 follow-ups per batch, pre-registered +15 threshold, two batches |
| Trimming drops a tool call and its result separately | Drop in pairs from `fixed`; test with an odd message count |

## 8. Decisions requested before implementation

1. Include the `trimHistory` fix in this change (recommended) or split it into
   its own measured change?
2. Commit the measurement driver and question set to `scripts/` (recommended) or
   keep them external?
3. Approve the 5 multi-turn scenarios above, or replace them with the questions
   you want the demo to cover?
