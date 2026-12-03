# Week 12 Day 6 — test record

Scope: index-freshness diagnostics and a working “Index Now” in the extension.
Base commit `bd79e51`. This is extension/CLI work; no agent behaviour changed,
so the two 30-run batches do not apply.

## 0. Setup

| Item | Value |
|---|---|
| Base commit | `bd79e51` |
| Go build | `go build -o $T/teammate ./cmd/teammate` (no `-trimpath`, local check only) |
| Config | `$T/cfg.yaml` with `indexing.index_path: ".teammate/index"`; defaults for everything else |
| TS compile | `tsc 5.9.3` from `teammate-week12/vscode/node_modules` (no `npm install` in this checkout) |
| Host | VS Code `1.148.0` via `@vscode/test-electron` cache in `teammate-week12/vscode/.vscode-test` |
| Agent batches | Not applicable — no router/agent code changed |

`npm install` was not run; the plan's `npm` commands were executed read-only
against the sibling checkout's `node_modules`, and the host test ran with
`NODE_PATH` pointing there.

## 1. Before and after

**Before**

- `vscode/src/extension.ts` registered `teammate.indexNow` but its handler only
  showed `“Index Now is not wired yet.”`.
- No diagnostics module existed (`ls vscode/src/diagnostics` → no such
  directory). Nothing told the user that the index was missing or older than the
  sources.
- `teammate status` had no machine-readable form; the extension could not learn
  the index state without duplicating the index layout or hanging on the MCP
  `status` tool.

**After — same-input harness.** One scratch tree, three index states, the same
binary and config (only mtimes and the presence of `.teammate/index` change):

```
=== STALE ===   index/vector mtime 10:00, pkg/a.go mtime 11:00
  "indexed_at":    "2026-12-01T10:00:00+08:00",
  "newest_source": "2026-12-01T11:00:00+08:00",
  "source_files": 1, "stale": true          exit=0

=== FRESH ===   index/vector mtime 12:00
  "indexed_at":    "2026-12-01T12:00:00+08:00",
  "newest_source": "2026-12-01T11:00:00+08:00",
  "stale": false                             exit=0

=== MISSING === .teammate removed
  "exists": false, "stale": false            exit=0
```

Text mode keeps the old output and adds one line:

```
  Status: stale (newest source 2026-12-01T11:00:00+08:00 is newer than index 2026-12-01T10:00:00+08:00)
  Status: fresh
```

Real corpus (`/Users/annagrigoryeva/Projects/teammate`, index from 2026-08-21):

```
  "indexed_at":    "2026-08-21T13:41:48+08:00",
  "newest_source": "2026-12-02T11:09:10+08:00",
  "source_files": 152, "stale": true
  wall time: 0.155 s (includes process start)
```

**After — editor.** A stale payload produces one warning in the Problems panel,
anchored on the workspace folder, source `teammate-index`, code `stale`; a
missing index produces the same with code `missing`; a fresh index clears the
collection and leaves the status bar alone. `set()` with a single-element array
replaces whatever was there, so repeated checks cannot accumulate entries. The
status bar shows `$(warning) TeamMate: no index` / `$(warning) TeamMate: index
stale` and points at `teammate.indexNow`. Running that command spawns
`teammate index <root>`, streams output, shows a cancellable progress
notification, and re-checks afterwards. The host suite proves the whole path:
stale payload → a `teammate-index` warning whose message says “older than the
source tree” → `indexNow` → marker file written and payload flipped fresh →
diagnostic cleared.

## 2. Files

| Path | Responsibility |
|---|---|
| `internal/index/freshness.go` | `Freshness`, `IndexExists`, `CheckFreshness`, bounded index-mtime walk |
| `internal/index/indexer.go` | Extracted `createFileCollector(cfg, docCollector)` so status and index collect the same files |
| `cmd/teammate/status.go` | `statusReport`/`statusConfig`, `--json`, freshness line in text mode; never opens the index |
| `cmd/teammate/status_json_test.go` | Missing / stale / fresh payloads, exit codes, text mode |
| `internal/index/freshness_test.go` | Seven table cases + `IndexExists` |
| `vscode/src/diagnostics/freshness.ts` | Pure parse, classify, timestamp formatting, messages, status-bar presentation |
| `vscode/src/diagnostics/indexRunner.ts` | `IndexService`; `execFile` for `status --json`, `spawn` for `index`, injected for tests, cancel, single-flight |
| `vscode/src/diagnostics/indexStatus.ts` | `DiagnosticCollection`, debounce 1500 ms, min interval 1000 ms, queued check, `withProgress` + Cancel, re-check |
| `vscode/src/extension.ts` | Controller wiring, save/editor/folder triggers, `teammate.indexNow`, status-bar override |
| `vscode/src/test/diagnostics.test.ts` | 11 tests for the pure helpers |
| `vscode/src/test/indexRunner.test.ts` | 8 tests with injected exec/spawn |
| `vscode/test-fixtures/fake-teammate/main.go` | `status --json` from `.teammate-test/status.json`; `index` writes a marker and flips the payload |
| `vscode/test-fixtures/fake-teammate/main_test.go` | 10 tests for the fixture modes |
| `vscode/src/test/host/{runTest,suite,suiteResult}.ts` | Pre-written stale payload, `diagnostics` and `indexnow` checks |

No `codeAction.ts`: the diagnostic is anchored on the folder URI, not on a text
document, so an in-editor quick fix is unreachable. The action is the palette and
status-bar command `teammate.indexNow`. This deviation was approved in the plan
review.

## 3. Go tests

`go test -count=1 ./internal/index ./cmd/teammate ./vscode/test-fixtures/fake-teammate`
passes as part of the full run below. New coverage:

| Test | Cases |
|---|---|
| `TestCheckFreshness` | missing index is not stale; index newer; source newer; changed `_test.go` does not count; changed file in an excluded dir does not count; custom `index_path`; empty tree |
| `TestIndexExists` | `vector` present vs absent |
| `TestStatusJSON_MissingIndex` | `exists:false`, `stale:false`, exit 0 |
| `TestStatusJSON_StaleIndex` | decoded timestamps, `stale:true`, `source_files` |
| `TestStatusJSON_FreshIndex` | `stale:false`, text mode still prints its old lines |

Full suite: `go test -count=1 ./...` — **every package passed**, including
`internal/index` (184 s), `tests/cli` (286 s), `tests/eval` (297 s) and
`tests/integration` (161 s).

## 4. TypeScript unit tests

Compiled with `tsc -p` (no type errors), then `node --test out/test/*.test.js`:
**74/74 pass**, 3.4 s at Day 6. Nineteen were new then:

- `diagnostics.test.ts` (11): fresh/missing/stale payloads, malformed JSON,
  missing `index` section, wrong field types, state classification, timestamp
  formatting, message text, status-bar suppression for `ok`, override for a
  problem.
- `indexRunner.test.ts` (8): `status` argv with and without `--config`, non-zero
  exit and non-payload stdout returning `undefined`, `index` argv and streamed
  output, non-zero exit rejection, cancel killing the child, second run refused.

A later chat test (`webview.test.ts`, 11 cases) runs the real `media/chat.js`
against a stub DOM and brings the suite to **88/88**; see
`docs/week12_verification.md` §1.

Existing assertions were not weakened.

## 5. Host test

`npm run test:host` equivalent against VS Code 1.148.0:

```
host suite passed: activation, commands, handshake, CodeLens, hover, cache,
fallback, diagnostics, indexNow
host test passed
```

`HOST_CHECKS` now includes `diagnostics` and `indexnow`, so a suite that skips
either check fails the run instead of silently passing.

## 6. Acceptance (from `teamMate.md` task 6)

| Criterion | Evidence | Result |
|---|---|---|
| Fresh index produces no diagnostic | `render()` clears the collection for `ok`; host suite waits for the diagnostic to disappear after `indexNow`; `diagnostics.test.ts` “a fresh index never overrides the status bar” | Pass |
| Deleting the index produces one warning | `TestStatusJSON_MissingIndex` + `TestCheckFreshness` missing case; `indexState` → `missing`; `indexRunner` returns the payload and `render()` publishes one entry. The host suite exercises the stale branch; the missing branch is unit-tested | Pass |
| The action runs `teammate index` and clears the warning | Host suite runs `teammate.indexNow`, asserts the fake wrote its `indexed` marker, and that the diagnostic clears | Pass (marker presence, not an invocation counter) |
| No semantic-linter claim | Messages say “older than the source tree” and name the timestamps; source is `teammate-index`; no per-file error claim | Pass |

## 7. Checks before delivery

| Check | Result |
|---|---|
| `gofmt -l .` | no files |
| `go build ./...` | ok |
| `go vet ./...` | ok |
| `golangci-lint run` | 0 issues |
| `go test -count=1 ./...` | all packages ok |
| `tsc` | no type errors |
| `node --test out/test/*.test.js` | 74/74 at Day 6; 88/88 after the webview tests |
| Host suite | passed, both new checks |
| 3a static grep (`process.platform`, `/Users/`, `/tmp/`, Windows drive paths) on `vscode/src/diagnostics` and the two new tests | 0 hits |
| 3a language-name grep on `vscode/src/diagnostics` | 0 hits |
| 3b purity | `freshness.ts` has no `vscode` import; the runner takes injected exec/spawn; only `indexStatus.ts` touches the editor API |

## 8. What this does not fix

- **mtime false positives.** A branch switch or `git checkout` rewrites mtimes
  and marks the index stale even when content matches; a restored backup can
  look fresh. This is a warning, not a guarantee. Content-hash freshness is a
  separate change and would use the existing `hashcache.go`.
- **Doc-only edits are invisible.** `CheckFreshness` compares code files from the
  configured collector; editing a Markdown file does not mark the index stale
  until hash freshness lands. Recorded in `teamMate.md`.
- **No automatic rebuild.** The user must run the command; nothing rebuilds on
  save.
- **A broken binary is silent.** Non-zero exit, timeout or malformed JSON logs
  to the output channel and publishes nothing, so the extension does not nag
  when TeamMate itself is misconfigured. There is no `error` diagnostic state.
- **Cost.** Each check walks the workspace file set (~150 ms on this repo) and
  spawns a process. Debounce, the 1 s minimum interval, single-flight and the
  5 s timeout bound it, but it is not free on very large trees.
- **Host coverage boundary.** The fake binary proves wiring, the stale→cleared
  path is host-tested, but the missing-index path and cancel-during-index are
  covered only by unit tests. No real `index` run was repeated in the editor
  because it needs the embedding model; the `teammate index` path itself is
  unchanged and already covered by CLI tests.

## 9. Decision

Accept Day 6. The Go side owns “what is a source file” and “where is the index”;
the extension knows only `teammate status --json` and stays a thin client. Both
deviations (folder anchor, code-only freshness) are deliberate and documented;
neither weakens the accepted behaviour. Nothing is committed or pushed.
