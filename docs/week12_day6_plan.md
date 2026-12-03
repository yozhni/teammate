# Week 12 Day 6 — index diagnostics and a working “Index now” (plan for review)

Status: **plan only — nothing implemented.** Base commit `bd79e51`. The plan is
open for review; no code, no `npm install`, no commit will happen until it is
approved.

Goal: close Week 12 task 6 from `teamMate.md` — on open/save/workspace change,
tell the user when `.teammate/index` is missing or older than the source tree,
and make `teammate.indexNow` actually rebuild it. No semantic-linter claim.

## 0. What exists today (evidence)

| Claim | Evidence |
|---|---|
| `teammate.indexNow` is a stub | `vscode/src/extension.ts:101` shows `“Index Now is not wired yet.”` |
| There is no diagnostics module | `ls vscode/src/diagnostics` → no such directory; `grep -ri diagnostic vscode/src` → 0 hits |
| Presence is `…/index/vector` | `cmd/teammate/status.go:74` `indexExists()` stats `<indexPath>/vector` |
| Index artifacts | A real index holds `vector` (file), `graph.db` (SQLite), `bm25/` (directory) |
| The index path comes from config | `cfg.Indexing.IndexPath` (`internal/config/config.go:253`), resolved against cwd |
| The file set comes from one collector | `internal/index/filecollector.go` `CollectFiles` + `filterTestFiles(cfg)` in `indexer.go:88` |
| The MCP `status` tool is unusable for this | `internal/mcp/ready.go` `Get()` blocks on a channel that `startBackgroundIndexLoad` (`cmd/teammate/serve.go`) only closes after a successful load — with a missing index it never returns, and the client timeout is 30 s (`client.ts:41`) |

So the current extension cannot answer “is the index fresh?” without either
duplicating the index layout in TypeScript or hanging on the MCP server.

## 1. Decision to review: compute freshness in Go, not in TypeScript

**Recommended:** add a machine-readable freshness payload to the existing
`teammate status` command (`status --json`), and have the extension spawn it.

**Rejected alternatives:**

| Option | Why not |
|---|---|
| TS stats `.teammate/index/vector` and walks the workspace | Duplicates the index layout, the configured `index_path`, the exclude list and the source-extension registry (the registry is built from `grammars.AllLanguages()` — a hardcoded TS list would violate the 3a static review). A custom `index_path` in YAML would be silently wrong. |
| Call the MCP `status` tool | Blocks on `ReadyIndexer.Get()`; with no index the call hangs for the full client timeout (30 s). Would need a separate readiness protocol. |
| New MCP tool `index_status` | Same readiness problem, plus it grows the tool list the agent and external clients see. |

Rationale: the Go side already owns “what is a source file”, “what is excluded”,
and “where is the index”. One source of truth, unit-testable without the
editor, and the extension stays a thin client — the same shape Week 12 chose
for chat and hover.

## 2. Go side — `teammate status --json`

New file: `internal/index/freshness.go`

```go
// Freshness reports whether the index is present and newer than the sources.
type Freshness struct {
    Exists      bool      `json:"exists"`
    IndexPath   string    `json:"index_path"`
    IndexedAt   time.Time `json:"indexed_at,omitempty"`
    NewestSrc   time.Time `json:"newest_source,omitempty"`
    SourceFiles int       `json:"source_files"`
    Stale       bool      `json:"stale"`
}

// CheckFreshness compares the index artifacts with the collected source files.
func CheckFreshness(cfg *config.Config, root string) (Freshness, error)
```

Rules, all derived from config and the shared collector:

- `IndexPath` = `filepath.Join(abs(root), cfg.Indexing.IndexPath)`.
- `Exists` = the same rule as `status.go` `indexExists` (`vector` present).
- `IndexedAt` = newest mtime under the index directory (5 entries; bounded walk).
- `NewestSrc` = newest mtime of `CollectFiles(root)` after `filterTestFiles(cfg)`.
- `Stale` = `Exists && NewestSrc.After(IndexedAt)`.
- Test files and excluded dirs do not make the index stale, because the same
  collector and filter decide what indexing saw.
- To keep one construction path, extract `createFileCollector(cfg)` from
  `CreateIndexer` (`indexer.go:82-86`) and call it from both places.

`cmd/teammate/status.go`:

- Build one `statusReport` struct (config, index, graph stats) and render it to
  text or JSON; the current `printConfigStatus`/`printIndexStatus` printers stay
  as the text renderer. `--json` is additive, matching `check --json`.
- JSON shape:

```json
{
  "config": { "path": "…", "model": "qwen2.5:3b" },
  "index": {
    "index_path": "/work/repo/.teammate/index",
    "exists": true,
    "indexed_at": "2026-12-01T10:00:00Z",
    "newest_source": "2026-12-01T11:00:00Z",
    "source_files": 412,
    "stale": true
  }
}
```

- `status --json` still exits 0 when the index is missing (`exists:false`); only
  errors (bad config, unreadable root) exit non-zero. Diagnostics must be able
  to distinguish “missing” from “failed”.

**Known limitation, documented in the code and report:** freshness is an mtime
comparison. A `git checkout` that rewrites file mtimes marks the index stale
even when content matches, and a restored backup can look fresh. Both are
acceptable for a warning; content-hash freshness is a separate change (the
indexer already keeps `hashcache.go` and could compare hashes instead).

## 3. Extension side

New files:

| Path | Responsibility |
|---|---|
| `src/diagnostics/freshness.ts` | Pure: parse `status --json`, map to `ok / missing / stale / error`, build the message and the diagnostic data. No `vscode` import. |
| `src/diagnostics/indexStatus.ts` | `DiagnosticCollection`, debounce, single-flight, status-bar text, wiring to the runner. |
| `src/diagnostics/indexRunner.ts` | Spawn `teammate status --json` and `teammate index` with `execFile` (no shell), `cwd: root`, `--config` when set; injectable spawn for tests. |
| `src/diagnostics/codeAction.ts` | `CodeActionProvider` offering “TeamMate: Rebuild index” for diagnostics with `source === “teammate-index”`. |

Behaviour:

- **Triggers:** activation, `onDidSaveTextDocument`, `onDidChangeActiveTextEditor`,
  `onDidChangeWorkspaceFolders`. Debounce 1500 ms, minimum interval 1000 ms
  between checks, one check in flight; a newer request replaces a queued one.
- **Check:** `execFile(binary, [“status”, root, “--json”, …config], {cwd: root, timeout: 5000})`.
  Timeout or non-zero exit → log to the output channel and publish nothing
  (do not nag on a broken binary).
- **States and surfaces:**

| State | Status bar | Problems | Action |
|---|---|---|---|
| `ok` | `$(check) TeamMate` | none | — |
| `missing` | `$(warning) TeamMate: no index` | one warning, source `teammate-index` | “Index now” |
| `stale` | `$(warning) TeamMate: index stale` | one warning naming the newest changed file's time | “Index now” |
| `error` | `$(error) TeamMate: status failed` | none | — |

- **Diagnostic anchor:** publish on the workspace folder URI
  (`vscode.Uri.file(root)`), one entry, zero-length range at line 0. This keeps
  the Problems panel entry stable and does not follow the cursor from file to
  file.
  **Deviation from the written acceptance:** a quick-fix code action needs a
  text document, so with a folder-level anchor the action is only reachable from
  the status bar and the palette. If a real quick fix in the editor is required,
  the alternative is to anchor the diagnostic on the active editor's document
  instead — noisier, but the quick fix works. Decision requested below.
- **`teammate.indexNow`:** replace the stub. Runs `teammate index <root>` with
  `cwd: root` and `--config` when set, streams stdout/stderr to the output
  channel, shows `window.withProgress` with a Cancel button, kills the child on
  cancel and on `deactivate`, then re-runs the check. A second invocation while
  indexing is refused with an information message.
- **No hardcoded language or index layout in TypeScript:** the only string the
  extension knows is the command name `teammate status --json`.

## 4. Tests

Go (table-driven, no editor):

- `internal/index/freshness_test.go`: index missing; index newer than sources;
  one source newer by 1 s; only a test file changed (not stale); a file inside an
  excluded dir changed (not stale); custom `index_path`; empty tree.
- `cmd/teammate/status_json_test.go`: `--json` decodes into the struct, unknown
  index → `exists:false` and exit 0, text mode unchanged (golden substring).

TypeScript unit (`node --test`, no editor):

- `freshness.test.ts`: valid payloads for all four states; malformed JSON;
  missing fields; stale boundary (`newest_source == indexed_at` → not stale).
- `indexRunner.test.ts` with an injected spawn: argv for `status` and `index`,
  `cwd`, `--config` presence/absence, non-zero exit, timeout, cancel kills the
  child, no shell.

Host suite (`@vscode/test-electron`), new checks `diagnostics` and `indexnow`:

- The fake binary (`vscode/test-fixtures/fake-teammate`) gains a non-`serve`
  mode: `status … --json` prints a canned payload from
  `.teammate-test/status.json`, and `index …` writes `.teammate-test/indexed`
  and flips the payload to fresh.
- The suite asserts: a stale payload produces exactly one diagnostic with
  source `teammate-index`; `teammate.indexNow` runs the fake once, the marker
  file exists, and the diagnostic clears after the re-check.
- `HOST_CHECKS` in `suiteResult.ts` gains both names.

Manual smoke on `$T/project2`: delete `.teammate/index`, save a file → warning
within ~2 s; run “Index now” → index rebuilt, warning clears; edit a source
file after indexing → stale; touch a test file → not stale.

## 5. Checks before delivery

- `cd vscode && npm run compile && npm test && npm run test:host` (needs the
  operator's `npm install` approval; `node_modules` is absent in this checkout).
- `gofmt -l .`, `go build ./...`, `go vet ./...`, `go test -count=1 ./internal/... ./tests/unit/`, `golangci-lint run`.
- 3a static review on the changed files:
  `grep -RInE 'process\.platform|/Users/|/tmp/|[A-Za-z]:\\' vscode/src/diagnostics`
  and a language-name grep — expect zero hits.
- 3b: `freshness.ts` is pure and tested without the editor; the runner takes an
  injected spawn; `indexStatus.ts` owns only the VS Code wiring.

No agent behaviour change, so no 30-run batches for this item.

## 6. Risks

| Risk | Mitigation |
|---|---|
| Walking a large repo on every save | Debounce + min interval + single-flight + 5 s process timeout; the walk is the same one `index` already does |
| Diagnostic noise on every file | One entry on the workspace folder, not per file |
| `status` resolves the config from cwd | Spawn with `cwd: root` and pass `--config` when `teammate.configPath` is set |
| Indexing is long and the user cancels | Cancel kills the child; the check re-runs and reports what it finds |
| mtime false positives after a branch switch | Documented; a warning only, and “Index now” is one click |

## 7. Decisions requested before implementation

1. Go `status --json` (recommended) vs a TypeScript-only check?
2. Diagnostic anchor: workspace folder + palette command (recommended), or
   active document so an in-editor quick fix exists?
3. Accept the mtime rule for v1, with a content-hash follow-up, or require the
   hash comparison in this change?
