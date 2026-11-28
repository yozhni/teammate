# Week 12 Day 3 — test record (interim, not the C19 delivery report)

Scope: the chat panel and `queryRunner` on branch `week12`: a webview with
history, prompt input, Send/Cancel and Insert selection; one
`teammate query --agent` child per message. Base commit `8c9b6ec` (Day 2). No
Go code changed.

## 0. Setup

| Item | Value |
|---|---|
| Base commit | `8c9b6ec` |
| Go build | unchanged from Day 2: `$T/teammate-week12` |
| Binary sha256 | `a26b466bf1d818444a28fb14c49e752f7e553ee46cf7aeb0ce9a003de8063b25` (identical to the C18 measured artifact) |
| Config / corpus | `$T/teammate-3b.yaml`, cobra `adbc8813` at `$T/project2`, index present |
| Session file | `$T/project2/.teammate/sessions/teammate-vscode.json` (deleted before the smoke) |

The binary is byte-identical to C18, so no agent behaviour moved.

## 1. Before and after

**Before:** `teammate.openChat` only showed an information message; there was no
webview, no query child, no cancel path and no session reuse.

**After:** `teammate.openChat` opens a webview with:

- a scrolling history (user right, assistant left);
- a multi-line prompt box; Enter sends, Shift+Enter inserts a newline;
- Send, Cancel and Insert selection buttons; Cancel switches to “Cancelling…”
  and disables itself on the first click, before the child exits;
- a “Thinking…” bubble while the child runs;
- stdout chunks appended as they arrive (the agent path prints its whole answer
  at the end, so in practice the bubble fills once);
- non-zero exits rendered verbatim from stderr, with the exit code as fallback;
- `teammate query --agent --config <path> --session teammate-vscode -- <prompt>`
  run with `cwd` set to the workspace root and no shell.

The command adds a `--` terminator before the question so a prompt that starts
with `-` is not parsed as a flag. The real smoke confirmed Cobra accepts it.

## 2. Tests added

| File | Tests | Asserts |
|---|---|---|
| `src/test/queryRunner.test.ts` | 10 | exact argv with and without config, `--` terminator, `cwd`/`stdio`/`shell:false`, whole stdout collected and forwarded per chunk, stderr kept separate, non-zero exit with stderr, cooperative cancel → SIGTERM only, ignored SIGTERM → SIGKILL, busy refusal, spawn ENOENT message, blank question rejected without spawning |

Total suite: **41/41**, including Day 1 and Day 2.

One test-timing adjustment: the fake cooperative child used a 20 ms grace and
occasionally lost the race to the SIGKILL timer under parallel test load. The
harness now uses 100 ms for the cooperative case and 20 ms only for the
escalation case. The product default is 500 ms; no product code changed.

## 3. Old and new tests

| Check | Command | Result |
|---|---|---|
| TypeScript compile | `npm run compile` | exit 0 |
| All unit tests | `npm test` | 41/41 pass, 732 ms |
| Test repeatability | `npm test` ×3 | 41/41 each run |
| Webview script syntax | `node --check media/chat.js` | exit 0 |
| Go tree | hash-compared binary | identical to `a26b466b…` |
| Go tests | not re-run | no Go diff; C18 gate on the identical tree is the record |

## 4. Real smoke

Command:

```
node scripts/query-smoke.mjs \
  $T/teammate-week12 $T/project2 $T/teammate-3b.yaml \
  "Which file defines ParseFlags?"
```

Output:

```json
{
  "question": "Which file defines ParseFlags?",
  "code": 0,
  "answerHasCommandGo": true,
  "answer": "The `ParseFlags` function is defined in the file `/private/.../project2/command.go` on lines 1867-1889.",
  "stderrTail": "Response:",
  "followUpAnswer": "I need to know which specific symbol or function you're asking about in order to find its definition file. ...",
  "sessionTurnsBefore": 0,
  "sessionTurnsAfter": 2,
  "sessionTurnsAfterFollowUp": 4,
  "cancelled": true,
  "cancelMs": 7,
  "cancelFromStartMs": 125
}
```

Acceptance:

| Criterion | Result |
|---|---|
| q2 `ParseFlags` returns `command.go` | **pass** |
| Cancel ends the child within 1 s | **pass**, 7 ms from signal to close; 125 ms from spawn including the smoke’s 100 ms delay |
| A second message reuses the session file | **pass for persistence**: 0 → 2 → 4 messages under the same session name |
| The second message sees the first turn as context | **fail** (see §5) |

### Where the cancel time goes

The first smoke reported 284 ms because it timed from before the 100 ms delay
that schedules the cancel, not from the signal. A separate timing run measured
signal-to-close directly:

| Cancel sent at | Signal → close | Exit |
|---|---|---|
| 80 ms | 5 ms | SIGTERM (handler not installed yet) |
| 303 ms | 23 ms | code 1, context canceled during the step-0 LLM call |
| 603 ms | 7 ms | code 1, same |
| 914 ms | 212 ms | code 1, same |
| 1329 ms | 7 ms | code 1, same |

All five cancellations landed in the step-0 Ollama request; none reached a
tool. The usual path is 5–25 ms. The 212 ms outlier is the Go HTTP client
tearing down an in-flight `/api/chat` request; the Ollama server has to
acknowledge the closed connection. The extension does not wait on Ollama
beyond that: SIGTERM is sent immediately, and SIGKILL is the 500 ms fallback,
so the UI is never blocked on a child that ignores the signal. The smoke now
reports both numbers so the delay cannot be mistaken for signal latency again.

## 5. Measured limitation: the agent path drops history

The follow-up “Which file did you just name?” asked for the symbol again even
though the first turn named `command.go`. The session file contains both turns:

```
user      Which file defines ParseFlags?
assistant The `ParseFlags` function is defined in .../command.go on lines 1867-1889.
user      Which file did you just name?
assistant I need to know which specific symbol or function you're asking about ...
```

Cause, proven in code: `Router.RouteAgent` (`internal/router/router.go:178-192`)
creates a fresh agent and calls `a.Run(ctx, query)`; it never passes
`r.history` to the agent. `Router.Route` and `Router.RouteStream` call
`withHistory`, but `RouteAgent` does not. So `--session` persists turns and the
extension reuses the same session name, but the agent does not read them.

This is a Go-layer gap, not a `queryRunner` or panel defect. Fixing it means
adding history to `Agent.Run` (insert after the system prompt) and teaching
`trimHistory` to preserve the system prompt, history and current query rather
than assuming index 1 is the query — a separate change with its own tests and
agent batches. It is not folded into Day 3 without review.

## 6. Full checks

- Clean compile; unit suite green three times.
- Webview JS parses; CSP uses a nonce and only the webview’s own CSS source.
- Real smoke: q2 answer, cancel, and session growth all as above.
- No orphan child after cancel (the process closed before the smoke exited).
- VS Code host still untested: there is no `code` CLI here; activation, panel
  rendering and the status bar remain compile-checked until the Day 5
  `@vscode/test-electron` test.

## 7. Measurement

**Agent batches: not applicable.** No prompt, tool or Go code changed; the
binary is hash-identical. The measured surface is process control and the
webview protocol, covered by the 10 new tests and the real smoke. The
follow-up-context failure is a property of the unchanged Go agent path, so it
is reported rather than attributed to this change.

## 8. Comparison with the previous commit

`8c9b6ec` → working tree: additive TypeScript and webview assets only
(`vscode/src/chat/*`, `vscode/media/*`, one test file, one smoke script,
`extension.ts` wiring, `package.json` script). No Go question path changed, so
no agent regression is possible; Fisher is not applicable.

## 9. Decision and artifacts

- **Day 3 implementation ready for review.**
- Uncommitted on `week12`; not pushed.
- Artifacts: `$T/teammate-week12` (`a26b466b…`), `$T/project2`,
  `$T/teammate-3b.yaml`, `$T/project2/.teammate/sessions/teammate-vscode.json`.
- Open decision for review: accept persistence-only chat for Week 12, or open a
  separate Go change to feed session history into `RouteAgent` before Day 4.
- **Decision (2026-11-28):** proceed with the extension core. The Go history
  change is deferred to its own measured change and recorded in `teamMate.md`
  (Phase 6, “Deferred Go change — session history for the agent”). It runs
  before Day 4 only if a Week 12 demo needs follow-ups. Measurement stays at
  two 30-run batches; no 15-run downgrade.
- Limitation carried forward: panel and status bar are compile-checked only
  until the Day 5 host test.

## 10. Report retention

Not applicable: Day 3 checkpoint, not a delivered change report.
