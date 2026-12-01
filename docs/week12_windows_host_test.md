# Week 12 follow-up — Windows-capable host fixture

Scope: replace the POSIX-only Node fake MCP server with a Go fixture so
`npm run test:host` can spawn one native executable on macOS, Linux and
Windows. Baseline `5aa8aaf`; prerequisite is the uncommitted
`@vscode/test-electron` 3.1.0 upgrade
(`docs/week12_upgrade_test_electron.md`). No extension runtime code changed.

## 0. Setup

| Item | Value |
|---|---|
| Base commit | `5aa8aaf` |
| Node | `v24.18.0` |
| Go | `go1.26.4 darwin/arm64` |
| Host | VS Code `1.148.0` (darwin-arm64), cached in `vscode/.vscode-test/` |
| Host command | `npm run test:host` from `vscode/` |

## 1. Before and after

**Before:** `vscode/test-fixtures/fake-teammate.js` started with
`#!/usr/bin/env node`; `runTest.ts` copied it into the workspace and called
`chmodSync(fake, 0o755)`. `ServerManager` spawns `teammate.binaryPath` with
`shell: false`, so a shebang script and `.cmd`/`.bat` shims cannot work on
Windows. The host test was macOS/Linux-only.

**After:** `vscode/test-fixtures/fake-teammate/main.go` is built by
`runTest.ts` into a temp directory and passed as `teammate.binaryPath`. The
executable suffix comes from `go env GOEXE` (`.exe` on Windows, empty
elsewhere), so there is no `process.platform` branch, no shell, no `chmod` and
no shebang. The Node fake is deleted; one fixture remains.

## 2. What changed

| Path | Change |
|---|---|
| `vscode/test-fixtures/fake-teammate/main.go` | New Go MCP stdio fake: `initialize`, `notifications/initialized`, `tools/list`, `tools/call`; marker, call log, stdin-close exit |
| `vscode/test-fixtures/fake-teammate/main_test.go` | 7 tests / 12 cases for the protocol, marker, log, invalid input and argv parsing |
| `vscode/src/test/host/suite.ts` | In-host assertions; writes `suite-passed.json` after the last one |
| `vscode/src/test/host/suiteResult.ts` | Required-check list plus a strict parser for the suite result |
| `vscode/src/test/host/suiteResult.test.ts` | 3 tests: valid result, unusable result, missing checks |
| `vscode/test-fixtures/fake-teammate.js` | Deleted (121 lines) |
| `vscode/src/test/host/runTest.ts` | Builds the fake with `go build`; requires the suite result and the server marker; cleans a second temp dir |

The Go fixture is a normal package, not under `testdata`, so `go test ./...`,
`go vet ./...` and `golangci-lint run` compile and lint it.

## 3. Tests

| Check | Command | Result |
|---|---|---|
| Fixture unit tests | `go test -count=1 ./vscode/test-fixtures/fake-teammate` | pass, 7 tests / 12 cases |
| Fixture vet | `go vet ./vscode/test-fixtures/fake-teammate` | exit 0 |
| Fixture lint | `golangci-lint run ./vscode/test-fixtures/fake-teammate/...` | 0 issues |
| Format | `gofmt -l` | no files listed |
| Windows build | `GOOS=windows GOARCH=amd64 go build -o …/fake-teammate.exe .` | `PE32+ executable (console) x86-64, for MS Windows` |
| Suffix | `GOOS=windows go env GOEXE` | `.exe` |
| Compile | `npm run compile` | exit 0 |
| Unit tests | `npm test` | 58/58 pass (55 at the first Windows run) |
| Host test | `npm run test:host` | exit 0; requires `suite-passed.json` and prints `host suite passed: …` |
| Orphan check | same run | the fake server exited with the host |
| Repository lint | `golangci-lint run ./...` after `cache clean` | 0 issues |
| Repository tests | `go test -count=1 ./...` | all reported packages pass except `internal/index`: `TestSearchLatency` exceeded its 2 s budget under parallel load, and the package passes alone in 13 s; the fixture package passes separately |
| Windows CI | [run 46571050500](https://github.com/yozhni/teammate/actions/runs/46571050500) | green, 1m22s: Go 1.26.1, Node 24, VS Code 1.148, 55/55 unit, fixture tests, host test exit 0 |

The host test was run six times on macOS before CI: one run failed before the
suite started (extension host exited with code 0, no suite output), and five
consecutive reruns passed, including one after `rm -rf out && npm run compile`.
The failed run produced no fixture or assertion output; the cause is not
established.

The first Windows run proved the spawn path but did **not** print the in-host
`host suite passed` line, so it could not distinguish "all assertions passed"
from "the host exited before the suite ran". `suite.ts` now writes
`.teammate-test/suite-passed.json` after the last assertion, and `runTest.ts`
fails unless every required check is present. The macOS run prints both the
in-host and parent lines; a second Windows run is pending.

## 4. Static review

### 3a. No hardcoding

| Check | Result |
|---|---|
| Platform | `grep -RInE 'process\.platform\|runtime\.GOOS' vscode/src/test/host vscode/test-fixtures/fake-teammate` — no hits |
| Paths | `grep -RInE '/Users/\|/home/\|/tmp/' …` — no hits; `path.join` and `filepath.Join` derive from the temp workspace and `serve <root>` |
| Shell | no `shell: true`, `.cmd`, `.bat`, `chmod`, `#!/`; the only mentions are comments explaining their removal |
| Executable name | `go env GOEXE`, not a literal `.exe` or a platform branch |
| Language | `sample.ts` names the fixture workspace file, not a supported-language list; the extension still uses `document.languageId` and the editor's word range |
| Environment | no port, model, binary path or home directory in the fixture |

The second-input evidence for language neutrality is unchanged from Day 5: the
hover helpers are unit-tested with a different `languageId`, and the fake
serves only the host suite's TypeScript workspace. This change makes no new
language claim.

### 3b. SOLID

| Principle | Evidence |
|---|---|
| Single responsibility | `main`/`serve` handle transport, `handle` dispatches one message, `record`/`writeMarker` own state files; `runTest.ts` builds, launches and checks shutdown |
| Open/closed | a new method is one `case` in `handle`; `runTest.ts` and the suite do not change |
| Liskov | the fake implements the subset of the real stdio server that `ServerManager` uses; the suite runs the same assertions against it |
| Interface segregation | no new production interface; the fixture exposes only the MCP methods under test |
| Dependency inversion | `runTest.ts` depends on the `go build` CLI contract and `ServerManager` on `binaryPath`, not on a script runtime |
| Duplication | the Node and Go fakes are not kept side by side; one fixture source remains |

## 5. Windows status

Executed on `windows-latest` (run `46571050500`, 1m22s): Go 1.26.1, Node 24,
VS Code 1.148 downloaded, `npm ci`, compile, 55/55 unit tests, fixture tests,
and `npm run test:host` with `Exit code: 0` / `host test passed`. The runner
spawned `fake-teammate.exe` directly with `shell: false`; the fixture built,
handshook and exited.

The first run did not forward the in-host suite line, so the harness now
requires `suite-passed.json`. The second run is pending and is the one that
will prove every assertion on Windows.

Remaining checks:

- Windows signal semantics are handled by default Go process termination on
  `SIGTERM` and by `TerminateProcess` for `SIGKILL`; the fake also exits on
  stdin close. The first run exercised this path.
- `process.kill(pid, 0)` in the orphan check is documented by Node to work on
  Windows; the first run's orphan check passed.
- Path casing is preserved because the fake echoes the `serve <root>` argument
  and the hover parser compares root-relative output produced by
  `filepath.Join`.

## 6. Decision

The fixture works on Windows: the first run built `fake-teammate.exe`, completed
the MCP handshake, ran the extension and exited cleanly. The evidence gap
(in-host assertions not visible in the Windows log) is closed by the
`suite-passed.json` requirement; the second run verifies it. The `week12`
branch trigger is temporary and can be narrowed to `workflow_dispatch` and PRs
touching the extension after that run.
