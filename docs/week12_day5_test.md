# Week 12 Day 5 — test record

Scope: the hover provider and the first real VS Code host test on branch
`week12`. Base commit `9a32766` (Day 4). No Go code changed.

## 0. Setup

| Item | Value |
|---|---|
| Base commit | `9a32766` |
| Go build | `go build -trimpath -buildvcs=false -o $T/teammate-week12 ./cmd/teammate` (no source diff) |
| Config / corpus | `$T/teammate-3b.yaml`; cobra `v1.10.2` at `$T/project2`; index rebuilt: 19 files, 867 chunks in 1m22.7s |
| Index location | `$T/project2/.teammate/index` |
| Host | VS Code `1.148.0` (darwin-arm64) via `@vscode/test-electron` `2.5.2`, cache `.vscode-test/` |
| Ollama | `qwen2.5:3b` chat, `CodeRankEmbed-Q8_0` embeddings, local |

`$T` is `/private/var/folders/8c/…/T/teammate-day5`; it was rebuilt after the
Day 3 cleanup.

The downloaded bundle is resolved by `src/test/host/executable.ts` instead of
trusting the library's guessed path. `@vscode/test-electron` 2.5.2 still
returns the pre-1.110 macOS name `Contents/MacOS/Electron`, while VS Code 1.148
ships `Contents/MacOS/Code`. The resolver has no `process.platform` branch: it
returns the library path when it exists (Windows and Linux), otherwise reads
`CFBundleExecutable` from the bundle's `Info.plist`, then falls back to the
sole regular file in the executable directory. Five unit tests cover the tiers,
including a path-traversal attempt. For the downloaded bundle the resolver
returns `…/Visual Studio Code.app/Contents/MacOS/Code`.

**Follow-up (2026-11-30):** this report describes commit `d64d96e`. The local
resolver was then removed after upgrading `@vscode/test-electron` to 3.1.0; the
dependency now performs the same resolution. See
`docs/week12_upgrade_test_electron.md`.

## 1. Before and after

**Before:** Day 4 had CodeLens only. Hovering a symbol showed the built-in
language hover and nothing from the index.

**After:** hovering an identifier in a workspace file:

- selects the word with `document.getWordRangeAtPosition`, so no language
  grammar is hardcoded;
- asks `find_definition` with the provider's 2 s timeout;
- parses both real tool formats (graph list and numbered search results);
- shows `**Name** — kind`, the root-relative location and up to 20 source
  lines in a fenced block using the target document's `languageId`;
- caches per `(uri, version, word)` with 100-entry LRU eviction and in-flight
  dedupe, so moving the mouse cannot start a request storm;
- returns `undefined` on timeout, error, a non-ready server or
  “No definitions found.”, so the built-in hover still runs.

The provider only runs for files inside the workspace root. A sibling path
such as `/repo2` does not match `/repo`.

## 2. Files

| Path | Responsibility |
|---|---|
| `vscode/src/providers/hover.ts` | `SymbolHoverProvider`: word, readiness, cache, in-flight dedupe, Markdown |
| `vscode/src/util/hover.ts` | Pure parsing, root stripping/containment, snippet window, Markdown, cache key |
| `vscode/src/test/hover.test.ts` | 9 unit tests for the pure helpers |
| `vscode/src/test/host/runTest.ts` | Temp fixture workspace, settings, `runTests`, orphan check |
| `vscode/src/test/host/executable.ts` | Layout-driven VS Code executable resolution, no `process.platform` branch (removed in the 3.1.0 follow-up) |
| `vscode/src/test/host/executable.test.ts` | 5 tests: existing path, plist name, sole file, traversal, ambiguity |
| `vscode/src/test/host/suite.ts` | In-host assertions: activation, commands, handshake, CodeLens, hover, cache, fallback |
| `vscode/test-fixtures/fake-teammate.js` | Newline JSON-RPC fake server; answers only `initialize`, `tools/list`, `find_definition` (replaced by the Go fixture in the Windows follow-up) |
| `vscode/test-fixtures/workspace/sample.ts` | One function and one class for the built-in TypeScript provider |
| `vscode/scripts/hover-smoke.mjs` | Real `find_definition` through `ServerManager`, parsed with the hover helpers |
| `vscode/src/extension.ts` | Registers the hover provider for `{ scheme: "file" }` |
| `vscode/package.json` | Adds `test:host` |
| `vscode/.gitignore` | Ignores `.vscode-test/` |

## 3. Unit tests

`npm test`: **60/60 pass**, 144 ms. Fourteen new tests: nine for the hover
helpers and five for the host executable resolver.

Hover helpers:

| Test | Asserts |
|---|---|
| graph format | `- Command [type] /abs/command.go:50-260` parses |
| search format | `1. /abs/command.go:50-260 [type] Command (score: …)` parses |
| no definition | `No definitions found.` and empty text return `undefined` |
| root stripping | `/repo/...` is relative; `/repo2/...` and already-relative paths are unchanged |
| containment | root itself and descendants match; a sibling prefix and an empty root do not |
| snippet cap | 20-line cap, file-end clamp, single-line range, out-of-range empty |
| Markdown | title, `sample.ts:1-3`, `typescript` fence, source lines |
| empty Markdown | a range outside the file returns `""` |
| cache key | versions and symbols produce distinct keys; identical input is stable |

Executable resolver:

| Test | Asserts |
|---|---|
| existing path | the library's path is returned unchanged |
| `Info.plist` | `CFBundleExecutable` selects the renamed binary |
| sole file | the only regular file is used when the plist is absent |
| traversal | `../../evil` is ignored and the sole file is used |
| ambiguity | two regular files and no plist throw with the count |

## 4. Host test

`npm run test:host` (after `npm run compile`): **exit 0**, twice. The suite
printed:

```
host suite passed: activation, commands, handshake, CodeLens, hover, cache, fallback
Exit code:   0
host test passed
```

It proves, in a real VS Code 1.148 extension host:

1. `yozhni.teammate-vscode` activates;
2. `teammate.openChat`, `teammate.askSymbol` and `teammate.indexNow` are
   registered;
3. the fake server spawns and completes `initialize` →
   `notifications/initialized` (marker file with pid);
4. `vscode.executeCodeLensProvider` returns an “Ask TeamMate” lens whose
   command is `teammate.askSymbol` with `["greet", "sample.ts", 1]`;
5. `vscode.executeHoverProvider` on `greet` contains `sample.ts:1-3`,
   `**greet** — function` and the source line, proving hover →
   `find_definition` → snippet;
6. a second hover on the same word makes no new `tools/call`;
7. a word the fake reports as “No definitions found.” produces no TeamMate
   hover, proving the fallback path;
8. after the host exits, the fake server pid is gone; otherwise the runner
   kills it and fails.

## 5. Real Go smoke

Command:

```
node scripts/hover-smoke.mjs $T/teammate-week12 $T/project2 \
  $T/teammate-3b.yaml Command
```

Output (trimmed):

```json
{
  "name": "Command",
  "state": "ready",
  "coldMs": 169,
  "coldError": null,
  "warmMs": 43,
  "warmError": null,
  "rawFirstLines": [
    "Graph definitions:",
    "- Command [type] /…/project2/command.go:50-260",
    "1. README.md:79-79 [doc_markdown] Commands (score: 0.0270)"
  ],
  "definition": {
    "name": "Command",
    "kind": "type",
    "path": "/…/project2/command.go",
    "startLine": 50,
    "endLine": 260
  },
  "relativePath": "command.go",
  "markdownHead": [
    "**Command** — type",
    "command.go:50-260",
    "```go",
    "// Command is just that, a command for your application.",
    "type Command struct {"
  ]
}
state after stop: stopped
```

The first call (169 ms) is inside the 2 s provider budget; the warm call is
43 ms, below the 300 ms target. The graph node starts at the doc comment
(line 50), not the `type Command struct` line (54); the 20-line window shows
both.

## 6. Acceptance

| Criterion | Evidence |
|---|---|
| Hover shows the definition and up to 20 lines | Real smoke: `command.go:50-260`, Markdown head; host hover on TS |
| Warm hover under 300 ms; repeat makes no new call | 43 ms real warm; host test counts `tools/call` before and after the second hover |
| Timeout / missing definition falls back | Missing-definition host assertion; provider returns `undefined` on error, timeout and non-ready |
| Host test: activate, commands, handshake, TS lens, TS hover | `host suite passed: …`; exit 0 |
| No orphan server | Marker pid checked after the host exits; 0 fake processes observed |
| No Go change | No Go diff; no agent batches run |

## 7. Limitations

- The host test uses a fake server, so it proves extension wiring, not real MCP
  correctness. Day 2 and the real smoke cover the real server.
- The host test covers TypeScript only. Go/Python/JavaScript CodeLens and hover
  still need a manual smoke with the real binary; installing language
  extensions into the test host is a later change.
- The real Go smoke validates the Go path at the MCP and parser level, not the
  rendered hover in a Go window.
- Hover is scoped to the first workspace folder. Multi-root and remote
  workspaces are out of scope.
- A truly cold embedding model can exceed the 2 s budget and fall back; the
  measured 169 ms was taken with the model warm from indexing.
- Negative results are not cached, so repeated hovers on unknown words re-call
  `find_definition`. The 2 s timeout and in-flight dedupe bound the cost.
- Resolved in the follow-up: the local resolver was removed after
  `@vscode/test-electron` 3.1.0 took over the same resolution; see
  `docs/week12_upgrade_test_electron.md`.
- Resolved in the follow-up: the Node fixture was replaced by a Go server that
  `runTest.ts` builds into a native executable, so no shebang or launcher is
  needed on Windows; see `docs/week12_windows_host_test.md`. The `windows-latest`
  job is added; its first run is pending.

## 8. Checks

| Check | Command | Result |
|---|---|---|
| Compile | `npm run compile` | exit 0 |
| Unit tests | `npm test` ×2 | 60/60 each |
| Host test | `npm run test:host` ×2 | exit 0, suite passed |
| Real Go hover | `node scripts/hover-smoke.mjs …` | cold 169 ms, warm 43 ms, `command.go:50-260` |
| Orphan fake server | host runner pid check | none |
| Go tree | no source diff | no agent batches |

## 9. Decision

Day 5 is accepted. The next extension item is Day 6 (diagnostics and
“Index now”). The deferred Go session-history change is unchanged; it runs as
its own measured change (two 30-run batches) before Day 6 only if a Week 12
demo needs follow-up questions.
