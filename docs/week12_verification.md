# Week 12 completion audit and manual test guide

Scope: prove Week 12 (extension core) is delivered, and describe how to run the
extension against **another** project. Base commit `bd79e51`, Day 6 delivered
2026-12-02.

## 1. Verdict

All six Week 12 tasks have delivered code and a test record. The delivery
commits are in `git log`; this audit describes the working tree that produced
them. Two acceptance items are structurally verified but not host-run for every
language, and one measured limitation is explicitly owned by C19, not Week 12.

| # | Task | Acceptance | Evidence | Verdict |
|---|---|---|---|---|
| 1 | Spike | handshake, `tools/list`, `find_definition("Command")` names `command.go`, clean exit | `docs/week12_day1_test.md` §1: 2 byte-identical transcripts, protocol `2025-06-18`, 13 tools | Pass |
| 2 | Scaffold + lifecycle | binary resolution, one server per workspace, no orphans, status bar | `resolve.test.ts` 8/8, `serverManager.test.ts` 8/8, real lifecycle smoke (13 tools, no `pgrep` hit), host suite activation | Pass (status-bar text is manual) |
| 3 | Chat panel | q2 `ParseFlags` → `command.go`; cancel < 1 s; second message reuses the session | `docs/week12_day3_test.md` §5: q2 **pass**, cancel 7 ms from signal, session 0 → 2 → 4 messages | Pass |
| 4 | CodeLens | lens on Go/Python/JS/TS symbols, prefilled prompt, none on locals | `SymbolCodeLensProvider` delegates to `vscode.executeDocumentSymbolProvider`; `symbols.test.ts`; host suite asserts a TS lens with args `["greet", "sample.ts", 1]` | Pass for TS host; other languages depend on their language extension (by design) |
| 5 | Hover | `Command` → `command.go:50`; warm < 300 ms; no request storm | `docs/week12_day5_test.md` §5: cold 169 ms, warm 43 ms, host suite counts `tools/call` unchanged on repeat, fallback on a missing definition | Pass |
| 6 | Diagnostics + Index Now | fresh → none; missing → one warning; action rebuilds and clears | `docs/week12_day6_test.md`: same-input harness, 7-case Go table, host suite stale → `indexNow` → cleared | Pass, with two documented deviations |

**Known limitation, not a Week 12 failure:** `Router.RouteAgent` does not pass
`r.history` to the agent, so a follow-up chat message does not see the previous
turn (measured on Day 3). This is the C19 Go change, planned in
`docs/C19_agent_history_plan.md`. The chat panel needs no change when C19 lands.

**Coverage boundaries:** the host suite runs the TypeScript lens/hover only; Go
and Python lens rendering needs those language extensions installed in the test
instance. The status bar text is not host-asserted. Both are checked by the
manual steps below. The chat **webview script** is no longer a boundary: 11 unit
tests run the real `media/chat.js` against a stub DOM (typing → send, Enter vs
Shift+Enter, Cancel, Insert selection, history and streamed replies). Only the
transport between the webview and the host is VS Code framework behaviour.

## 2. Automated proof (this checkout)

```bash
cd /Users/annagrigoryeva/Projects/teammate

# Go
gofmt -l .                  # no output
go build ./...
go vet ./...
go test -count=1 ./...      # all packages ok
golangci-lint run           # 0 issues

# Extension
cd vscode
npm install                 # once; requires approval, see §4
npm run compile             # tsc, no errors
npm test                    # 88/88
npm run test:host           # host suite passed: ... diagnostics, indexNow
```

Last run (2026-12-03): every package passed except the load-sensitive
`tests/integration/TestParseRealProjectLatency/gin` wall-vs-CPU check, which
failed under concurrent VS Code/Ollama load (47.3 ms wall vs 24.1 ms CPU) and
passed on an isolated re-run (worst gap 50 µs). TS 88/88, fixture host suite
passed. `npm ci` was run in this checkout for the E2E extension flow; the
earlier TS runs used the sibling `teammate-week12/vscode/node_modules`.

For a normal install, `make extension-install` runs all of the above (npm
install, compile, VSIX package, `go install`, extension install) in one command;
`make extension-uninstall` removes it; `make extension-dev
PROJECT=/path/to/project` opens a development host without installing.

## 3. Manual test on another project

### 3.0 Real-binary proof already run (2026-12-02)

A scratch project outside the repository (two Go files, own `index_path`, and a
config setting `chat_model: qwen2.5:3b` with the default embedding model) was
driven with `bin/teammate`:

| Step | Observed |
|---|---|
| `status --json` before | `"exists": false`, `"source_files": 2` |
| `index` | `Indexed 2 files, 3 chunks in 720ms` (0.83 s wall) |
| `status --json` after | `"exists": true`, `"stale": false` |
| `touch util.go`, re-check | `"newest_source"` moved 1 s past `"indexed_at"`, `"stale": true` |
| `query --agent "Where is Greeter defined?"` | `The Greeter function is defined in the file main.go.` |

That proves the Go half (freshness, indexing, chat) on a project that is not
this repo. The editor half is the checklist below; the automated host suite is
the machine-checkable equivalent.

### 3.0b Real extension runs on AIFinder and cypress-cucumber (2026-12-02)

Both repositories were indexed with `bin/teammate` and opened in a real VS Code
1.148 extension host with the development extension and the **real** binary (no
fake server). Assertions came from a temporary host suite: hover text, CodeLens
arguments, `teammate.openChat` execution, and the `teammate-index` diagnostic.

| Repository | Index | Extension host result |
|---|---|---|
| [`yozhni/AIFinder`](https://github.com/yozhni/AIFinder) (`3b9f4ae` local) | 23 files, 669 chunks, 59.3 s | hover `get_product` → `core/database.py:41-51`; `teammate.openChat` executed; no diagnostic; after `touch core/database.py`: warning “older than the source tree (indexed 2026-12-02 11:39, newest source 11:43)”, cleared after restoring the mtime |
| [`yozhni/cypress-cucumber`](https://github.com/yozhni/cypress-cucumber) (`1e21768`) | 7 files, 534 chunks, 22.5 s | hover `homeSaucePage` → `LoginPage.js:1-20`; CodeLens “Ask TeamMate” with `["homeSaucePage","cypress/pages/LoginPage.js",1]`; `teammate.openChat` executed; no diagnostic |

Real `query --agent` answers on the same indexes:

- AIFinder: *“The 'get_product' function is defined in the file
  `core/database.py`.”*
- cypress-cucumber: correct description of `clickLogin` calling
  `elements.loginBtn().click()` in `LoginPage.js`.

Notes:

- AIFinder is Python; hover works because the provider selects the word under
  the cursor and asks `find_definition`, not because a Python extension is
  installed. The CodeLens needs a document-symbol provider, so Python lenses
  require the Python extension; JavaScript/TypeScript lenses are built in.
- Both runs created `.teammate/index` in the repositories. AIFinder does not
  ignore `.teammate/`; add it to that repository's `.gitignore` if it should not
  be committed.
- The ad-hoc host suite used for the first run is not committed; the
  parameterised `vscode/src/test/host/realSuite.ts` and the E2E workflow now
  cover the same hover, CodeLens and freshness paths.

### 3.1 Prerequisites

| Item | Check |
|---|---|
| Go toolchain | `go version` (the repo builds with the version in `go.mod`) |
| VS Code ≥ 1.85 | this machine has 1.88.1 at `~/Downloads/Visual Studio Code.app` |
| Ollama + models | `ollama list | grep qwen`; needed for the index and chat, not for hover on an existing index |
| Target project | any folder; Go/TS/Python files for hover and lenses |

### 3.2 Build a binary the extension can use

```bash
cd /Users/annagrigoryeva/Projects/teammate
go build -o bin/teammate ./cmd/teammate
./bin/teammate status . --json | head -20
```

The last command must print an `"index"` object. If it errors with
`unknown flag: --json`, the binary is stale.

> `~/go/bin/teammate` was rebuilt from this checkout with `go install
> ./cmd/teammate` on 2026-12-02 and now supports `status --json`. If it ever
> lags, run that command again or set `teammate.binaryPath` explicitly.

### 3.3 Launch the extension against the target project

```bash
CODE="/Users/annagrigoryeva/Downloads/Visual Studio Code.app/Contents/Resources/app/bin/code"
"$CODE" \
  --extensionDevelopmentPath="/Users/annagrigoryeva/Projects/teammate/vscode" \
  --new-window "/path/to/your/project"
```

If `code` is on your `PATH`, the same command is
`code --extensionDevelopmentPath=... --new-window ...`.

If the window does not pick up the extension, run **Developer: Reload Window**
from the palette and confirm it under **Developer: Show Running Extensions**
(entry `yozhni.teammate-vscode`).

Optional F5 setup: create `vscode/.vscode/launch.json`:

```json
{
  "version": "0.2.0",
  "configurations": [
    {
      "name": "Run TeamMate extension",
      "type": "extensionHost",
      "request": "launch",
      "args": [
        "--extensionDevelopmentPath=${workspaceFolder}",
        "/path/to/your/project"
      ]
    }
  ]
}
```

Then open the `vscode/` folder and press F5; change the last argument to the
project you want to test.

### 3.4 Point the extension at the binary

In the dev-host window, open **Settings (JSON)** and add:

```json
{
  "teammate.binaryPath": "/Users/annagrigoryeva/Projects/teammate/bin/teammate"
}
```

Add `"teammate.configPath": "/path/to/teammate.yaml"` only if the project has no
auto-discoverable config. Settings can be user-level or `.vscode/settings.json`
in the target project.

### 3.5 Checks and expected results

| Step | Action | Expected |
|---|---|---|
| 1 | Open the target folder | Status bar shows **TeamMate**; Output channel **TeamMate** exists |
| 2 | Command palette → **TeamMate: Index Now** on an unindexed project | Progress notification with Cancel; output streams; `.teammate/index` appears; at the end the `teammate-index` warning clears |
| 3 | Look at Problems | No `teammate-index` entry when `./bin/teammate status "$PWD" --json` reports `"stale": false` |
| 4 | Move the index away (`mv .teammate/index /tmp/idx-backup`), save any file | One warning “TeamMate has no index for this workspace…”, status bar `$(warning) TeamMate: no index` |
| 5 | Run **TeamMate: Index Now** | Index rebuilt, warning gone |
| 6 | After a fresh index, `touch` a tracked source file (or save it in the editor) | Within ~2 s: “TeamMate's index is older than the source tree (indexed …, newest source …)”, status bar `index stale`; warning clears after `Index Now` |
| 7 | Edit only a `.md` file | **No** warning — known limitation, code files only |
| 8 | Hover a defined symbol in a source file | TeamMate hover with kind, relative path and a short snippet; a local variable/parameter shows only the built-in hover |
| 9 | Look above functions/types | “Ask TeamMate” lens; clicking opens chat with `Explain <symbol> in <path>:<line>` prefilled; no lens on variables/constants/fields |
| 10 | **TeamMate: Open Chat**, ask “Where is `<symbol>` defined?” | Progress, streamed answer; Send/Cancel work; Cancel ends the child within ~1 s |
| 11 | Ask a second, unrelated question | Session file grows; follow-up context is **not** expected until C19 — this is the known limitation, not a regression |
| 12 | Close the window | `pgrep -fl "teammate serve"` returns nothing |

### 3.6 Troubleshooting

| Symptom | Cause / fix |
|---|---|
| “TeamMate binary not found” | `teammate.binaryPath` empty and no fresh binary on `PATH`/`~/go/bin`; run `go install ./cmd/teammate` or set it to `bin/teammate` |
| Status stays “status failed” in the output channel | Old binary without `status --json`; rebuild (§3.2) |
| No diagnostics ever | Run `bin/teammate status <root> --json`; a non-zero exit or malformed JSON is logged and publishes nothing by design |
| Hover is empty | Index missing/not loaded; check the status bar and the output channel; hover needs a warm `teammate serve` |
| Chat fails | Ollama not running or the configured model is absent; the panel shows the CLI error verbatim |
| Index Now finishes but the warning stays | The index command failed (permissions, model); the output channel has the reason |
| Extension not active in the dev window | Reload the window; confirm `yozhni.teammate-vscode` under Running Extensions |

## 4. What is still missing before “shippable”

- `npm ci` has been run in this checkout; a fresh clone still needs it before
  `npm run compile` / `npm test` / `npm run test:host`. The E2E workflow runs it
  automatically.
- A VSIX is packaged and exercised by the E2E workflow; signing and marketplace
  publishing are planned for Week 15 (not Week 13; see `teamMate.md`).
- C19 (follow-up chat context) is delivered in `be34ae6` (follow-ups 28/30 in
  both batches); it is no longer an open gap.
- Freshness is mtime-based and code-only; doc edits and branch switches can
  mislead, as documented in `docs/week12_day6_test.md` §8. This is tracked as
  Week 13 caveat W12-1 in `teamMate.md`.
