# Week 12 Day 1 — test record (interim, not the C19 delivery report)

Scope: the `vscode/` scaffold (manifest, tsconfig, `extension.ts`,
`binary/resolve.ts`, `scripts/spike.mjs`, `src/test/resolve.test.ts`) on
branch `week12`, based on `1bd5e86` (C18). No agent behaviour changed.

This applies `tester.md` to a scaffold. Steps that assume an agent-behaviour
delta are marked **not applicable**, with the reason. The full C19 report comes
when Week 12 lands.

## 0. Setup

| Item | Value |
|---|---|
| Worktree | `../teammate-week12`, branch `week12` |
| Base commit | `1bd5e86` (C18, delivered on `c18`) |
| Go build | `go build -trimpath -buildvcs=false -o $T/teammate-week12 ./cmd/teammate` |
| Binary sha256 | `a26b466bf1d818444a28fb14c49e752f7e553ee46cf7aeb0ce9a003de8063b25` |
| Config | `$T/teammate-3b.yaml` (`qwen2.5:3b`, CodeRankEmbed) |
| Corpus | cobra `adbc8813` at `$T/project2`, index present |
| Node / npm | v24.18.0 / 11.16.0 |

The rebuilt binary is **byte-identical** to the C18 measured artifact
(`a26b466b…`), which is the evidence that this branch changes no Go code.

## 1. Before and after

**Before:** `vscode/` does not exist in `c18` (`git ls-tree c18 vscode/` → 0
entries). There is no extension to activate and no way to resolve the binary
from VS Code.

**After:** the manifest compiles (`tsc -p .` from a deleted `out/`), 8 unit
tests pass, and the MCP spike completes. Same-input harness: the spike was run
twice against the same binary, corpus and config; the two transcripts are
**byte-identical** (3 frames each, exit 1 on SIGTERM by design).

Real-run evidence from the transcript:

- `initialize` → protocol `2025-06-18`;
- `tools/list` → **13** tools, `find_definition` present;
- `tools/call find_definition("Command")` → first line
  `- Command [type] …/project2/command.go:50-260`.

**Not fixed / not tested:** the extension host is not exercised. `extension.ts`,
the status bar, command registration and activation are compile-checked only.
There is no `code` CLI in this environment, and the Day 5 plan owns
`@vscode/test-electron`. Chat, hover, CodeLens and diagnostics are placeholders.

## 2. Tests added

`src/test/resolve.test.ts` — table-driven, 8 cases:

| Case | Asserts |
|---|---|
| configured path wins | `teammate.binaryPath` beats PATH |
| missing configured path | hard error, no silent fallback |
| PATH order | first hit wins |
| empty PATH entries | skipped |
| `~/go/bin` fallback | GUI-launched app finds a Go install |
| Homebrew fallback | `/opt/homebrew/bin` |
| Windows | `teammate.exe` and `;`-separated PATH |
| not found | message names the `go install` command |

The Windows case is a real regression found by this test: the first version
used host `path.delimiter`/`path.join`, so `C:\bin` was split at the drive colon
into `C` and `\bin` (observed candidates: `C/teammate.exe`,
`\bin/teammate.exe`). The resolver now uses `path.win32` / `path.posix` by the
requested platform. Before: 7/8 pass, 1 fail. After: **8/8**.

Also fixed: `npm test` was `node --test out/test`, which Node 24 treats as a
test file, not a directory; it now globs `out/test/**/*.test.js`.

## 3. Old and new tests

| Check | Command | Result |
|---|---|---|
| TypeScript compile (clean `out/`) | `npm run compile` | exit 0 |
| New unit tests | `npm test` | **8/8 pass** |
| Protocol spike | `node scripts/spike.mjs …` | 2/2 runs, identical |
| `go vet ./...` | — | 0 findings |
| `internal/agent` | `go test -count=1 ./internal/agent/` | ok |
| Full Go suite | not re-run | binary is byte-identical to the C18 tree whose gate passed 19/19 packages |

The full Go suite was deliberately not repeated: the artifact hash proves the Go
tree is unchanged, and the C18 gate on `1bd5e86` is the record for it.

## 4. Full checks

- Built the binary from this tree and compared hashes: identical to the C18
  measured artifact.
- Compile and test run twice from a clean `out/`; both green.
- No live agent query was repeated: with a byte-identical binary it would
  measure the C18 agent, not this change. Tracing on/off is covered by the C18
  report.

## 5. Measurement

**Two 30-run batches: not applicable.** This change adds no agent code, no
prompt text and no tool. The agent binary is byte-identical, so an agent batch
would measure nothing new. The measurable surface is the scaffold: 8 unit tests
plus a 2-run protocol spike, both deterministic.

No tool census or timing ledger: the spike makes one `find_definition` call and
no model request.

## 6. Comparison with the previous commit

`1bd5e86` → `week12`: Go source unchanged (hash-equal binary), extension files
added. No question can regress because no question path changed. Fisher test is
not applicable.

## 7. Decision and artifacts

- **Scaffold is ready for Day 2**; the binary resolver has a tested Windows
  defect fix.
- Not committed. Files are untracked under `vscode/`; `node_modules/` and
  `out/` are ignored.
- Artifacts: `$T/spike-day1-1.json`, `$T/spike-day1-2.json`,
  `$T/teammate-week12` (`a26b466b…`).
- Limitation: activation and commands remain untested until the Day 5
  integration test.

## 8. Report retention

Not applicable: this is a Day 1 checkpoint, not a delivered change report.
