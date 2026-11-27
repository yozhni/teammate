# Week 12 Day 2 — test record (interim, not the C19 delivery report)

Scope: the MCP client and server lifecycle on branch `week12`: framing,
transport, client, `ServerManager`, and the `activate` wiring. Base commit
`ab3e990` (Day 1). No Go code changed.

## 0. Setup

| Item | Value |
|---|---|
| Base commit | `ab3e990` |
| Go build | `go build -trimpath -buildvcs=false -o $T/teammate-week12 ./cmd/teammate` |
| Binary sha256 | `a26b466bf1d818444a28fb14c49e752f7e553ee46cf7aeb0ce9a003de8063b25` (identical to the C18 measured artifact) |
| Config / corpus | `$T/teammate-3b.yaml`, cobra `adbc8813` at `$T/project2`, index rebuilt (19 files, 873 chunks) |

The binary is byte-identical to C18, so no agent behaviour moved.

## 1. Before and after

**Before:** Day 1 could only drive the server through a standalone spike
script; there was no client, no timeout, no restart and no shutdown path.

**After:** 31 unit tests and a real lifecycle smoke:
`ServerManager.start()` → `ready`, 13 tools, `find_definition("Command")` →
`- Command [type] …/command.go:50-260`, `stop()` → `stopped`, and
`pgrep -fl "teammate-week12 serve"` finds **no orphan**.

Not tested: the VS Code host (activation, status bar rendering) still has no
`code` CLI here; the Day 5 `@vscode/test-electron` test owns it. Restart is
proven against a fake child only, not by killing the real server.

## 2. Tests added

| File | Tests | Asserts |
|---|---|---|
| `src/test/framing.test.ts` | 6 | partial frame, several frames per chunk, CRLF, empty chunk, exact newline |
| `src/test/client.test.ts` | 9 | handshake + initialized notification, tools/list, callTool arguments and `textOf`, timeout, close rejects pending, exit rejects with stderr, non-JSON line logged and ignored, JSON-RPC error, unknown id ignored |
| `src/test/serverManager.test.ts` | 8 | exact argv, config passthrough, handshake timeout → failed + killed, SIGTERM→SIGKILL escalation, one restart after unexpected exit, second exit → failed, refusal while not ready, idempotent stop |

Total suite: **31/31**, including the 8 Day 1 resolver tests.

## 3. Old and new tests

| Check | Command | Result |
|---|---|---|
| TypeScript compile | `npm run compile` | exit 0 |
| All unit tests | `npm test` | 31/31 pass, 449 ms |
| Go tree | hash-compared binary | identical to `a26b466b…` |
| Go tests | not re-run | no Go diff; C18 gate on the identical tree is the record |

One implementation defect surfaced at compile time: `listTools` called
`request` without the timeout argument (TS2554). Fixed before any test ran; it
was a wiring mistake, not a caught behavioural bug.

## 4. Full checks

- Clean compile; unit suite green twice (compile + test run).
- Real smoke against the restored corpus: `ready`, 13 tools, declaration
  returned, `stopped`, no orphan process.
- The server's expected exit 1 on SIGTERM is treated as a normal stop; the
  manager reached `stopped` without surfacing an error.

## 5. Measurement

**Agent batches: not applicable.** No prompt, tool or Go code changed; the
binary is hash-identical. The measured surface is the client/lifecycle
behaviour, covered by the 31 tests and the smoke.

## 6. Comparison with the previous commit

`ab3e990` → working tree: additive TypeScript only (`vscode/src/mcp/*`,
tests, smoke script, `extension.ts` wiring). No question path changed, so no
agent regression is possible; Fisher is not applicable.

## 7. Decision and artifacts

- **Ready for Day 3** (chat panel + `queryRunner`).
- Uncommitted on `week12`.
- Artifacts: `$T/teammate-week12` (`a26b466b…`), `$T/project2`,
  `$T/teammate-3b.yaml`, `$T/index.log`.
- Limitation carried forward: activation and status bar are compile-checked
  only until the Day 5 host test.

## 8. Report retention

Not applicable: Day 2 checkpoint, not a delivered change report.
