# Week 12 Day 5 — plan for review

Status: implemented. Results, timings and host-test evidence are in
`docs/week12_day5_test.md`.

Goal: hover definitions and the first real VS Code host test. Base commit
`9a32766` (Day 4). No Go code changes.

## 1. Hover provider

New files:

| Path | Responsibility |
|---|---|
| `src/providers/hover.ts` | `HoverProvider`: word under cursor → `find_definition` → Markdown |
| `src/util/hover.ts` | Pure parsing, path relativisation, snippet window, cache key |
| `src/test/hover.test.ts` | Unit tests for the pure helpers |

Behaviour:

- `document.getWordRangeAtPosition(position)` selects the symbol; empty or
  punctuation-only words return `undefined`.
- Call `manager.callTool("find_definition", { name }, 2000)` only when the
  server is ready. On timeout, error, or “No definitions found.” return
  `undefined` so the built-in hover still runs.
- Parse both tool formats:
  - graph: `- Command [type] /abs/command.go:50-260`
  - search: `1. /abs/command.go:50-260 [type] Command (score: 0.1234)`
- Relativise the absolute path with `vscode.workspace.asRelativePath`; show the
  first definition only.
- Open the file with `workspace.openTextDocument` and show up to **20 lines**
  starting at the definition line, fenced with `document.languageId`.
- Markdown shape:

  `**Command** — type`  
  `command.go:50-260`  
  fenced source block

- Cache per `(uri, document.version, word)`, bounded to 100 entries. A version
  change drops that document’s entries. An in-flight map dedupes identical
  concurrent requests, so mouse movement cannot start a request storm.
- Warm target: < 300 ms; hard timeout: 2 s. Cancellation returns `undefined`.

Registration in `extension.ts`:

```ts
vscode.languages.registerHoverProvider(
  { scheme: "file" },
  new SymbolHoverProvider(() => manager, workspaceRoot),
)
```

No language is hardcoded; the word range and `languageId` come from the
document.

## 2. Host test (first real VS Code run)

The host test must not need Ollama, a real index, or a language extension.

- `vscode/test-fixtures/fake-teammate.js` — executable Node script that speaks
  newline JSON-RPC: answers `initialize`, `initialized`, `tools/list`, and
  `tools/call` for `find_definition`; stays alive until SIGTERM; writes a
  marker file when started.
- `vscode/test-fixtures/workspace/sample.ts` — one exported function and one
  class, enough for the built-in TypeScript document-symbol provider.
- `src/test/host/runTest.ts` — copies the fixture to a temp directory, writes
  `.vscode/settings.json` with the absolute fake-binary path, and calls
  `runTests` from `@vscode/test-electron`.
- `src/test/host/suite.ts` — exports `run()` and uses `node:assert/strict`
  (no Mocha dependency):
  1. activate the extension;
  2. assert `teammate.openChat`, `teammate.askSymbol` and `teammate.indexNow`
     are registered;
  3. wait for the fake-server marker, proving `ServerManager` spawned and
     handshook;
  4. execute `vscode.executeCodeLensProvider` on `sample.ts` and assert an
     “Ask TeamMate” lens whose command is `teammate.askSymbol`;
  5. execute `vscode.executeHoverProvider` on `greet` and assert the Markdown
     contains `sample.ts:1` and the source line, proving the full
     hover → fake `find_definition` → snippet path.

`package.json` gains `"test:host": "node out/test/host/runTest.js"`. The
existing `npm test` glob only picks `*.test.js`, so the host suite does not run
there.

Scope limit: the host test proves the extension wiring on TypeScript. Go,
Python and JavaScript lens/hover behaviour still needs a manual smoke with the
real binary and index; installing language extensions into the test host is a
later concern.

## 3. Tests and checks

| Check | Expected |
|---|---|
| `npm run compile` | exit 0 |
| `npm test` | ~52/52 (6 new hover helpers) |
| `npm run test:host` | activation, commands, fake handshake, TS CodeLens, TS hover |
| Real Go hover | `Command` → `command.go:50`; warm < 300 ms |
| Request storm | one call per `(uri, version, word)`; in-flight dedupe |
| Go tree | no diff; no agent batches |

The real Go hover smoke needs `$T` restored (binary, cobra corpus, index,
`teammate-3b.yaml`); `$T` was cleaned after Day 3.

## 4. Acceptance

1. Hover on `Command` shows `command.go:50` and up to 20 lines.
2. Warm hover is under 300 ms; repeated hovers on the same word make no new
   tool call.
3. Timeout or a missing definition falls back to the built-in hover.
4. Host test: extension activates, commands are registered, the fake server
   handshakes, the TS CodeLens appears, and the TS hover contains the
   definition.
5. No orphan fake server after the host test exits.

## 5. Risks and limitations

| Risk | Mitigation |
|---|---|
| Fake server proves wiring, not real MCP correctness | Day 2 covers the real server; host test targets extension glue |
| Real `find_definition` output differs from the two known formats | parser tests use both; fallback returns `undefined` |
| Hover latency on a cold index | 2 s timeout; built-in hover fallback |
| Absolute paths in tool text | relativise; test with a root prefix |
| Request storm while moving the mouse | versioned cache + in-flight dedupe |
| `@vscode/test-electron` downloads VS Code on first run | one-time network cost; document it |
| Go/Python/JS host coverage | manual smoke now; extensions in the host are a later change |

## 6. Out of scope

- Diagnostics / “Index now” (Day 6).
- Bundling the binary or `vsce package` (Week 13).
- Multi-root and remote workspaces.
- React webview or syntax highlighting.
