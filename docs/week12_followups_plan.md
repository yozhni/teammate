# Week 12 follow-up plan

Baseline: Day 5 committed as `d64d96e` on `week12` (not pushed). This plan
covers the three items left open by the Day 5 report. No extension runtime
behaviour changes in items 1 and 3.

## 1. Upgrade `@vscode/test-electron` to ^3.1.0

**Status:** done (2026-11-30). See `docs/week12_upgrade_test_electron.md`.
The helper and its five tests are deleted; the unit suite is 55/55 and the
host test passes.

**Goal:** delete the local executable resolver and let the library resolve the
VS Code binary.

**Why:** 3.1.0 contains the same fix as
`vscode/src/test/host/executable.ts`: `resolveDarwinAppExecutable` reads
`CFBundleExecutable` from `Info.plist`, then uses the sole regular file in
`Contents/MacOS`, then the legacy `Electron` name. Keeping the local copy means
owning dependency internals.

**Evidence gathered before planning:**

- 3.1.0 `out/util.js` has the three-tier resolver; 2.5.2 hardcodes
  `Contents/MacOS/Electron`.
- `package.json` dependencies are identical to 2.5.2 and are already installed.
- The `runTests` API diff is additive (`stdout`/`stderr` options); the
  `runTests` and `downloadAndUnzipVSCode` signatures are unchanged.
- 3.1.0 requires Node >=22; the machine runs Node 24.

**Steps:**

1. `npm install --save-dev @vscode/test-electron@^3.1.0` (needs approval).
2. Delete `vscode/src/test/host/executable.ts` and
   `vscode/src/test/host/executable.test.ts`.
3. In `vscode/src/test/host/runTest.ts`, drop the `downloadAndUnzipVSCode`
   import and the `vscodeExecutablePath` option; `runTests` downloads and
   resolves the binary itself.
4. Run `npm run compile`, `npm test` (expect 55/55), and `npm run test:host`
   (expect exit 0).
5. Confirm the resolved path is `…/Contents/MacOS/Code` without any local
   fallback.
6. Record the result in `docs/week12_upgrade_test_electron.md` and remove the
   resolver limitation from the Day 5 report.

**Acceptance:**

- Host test passes on macOS; unit suite is 55/55.
- `git grep -n "Contents/MacOS/Electron"` finds no project code.
- No `process.platform` branch or executable-name fallback remains under
  `vscode/src/test/host/`.

**Risks and rollback:**

- Major version bump: lockfile churn or a changed download/cache layout. The
  host test exercises download, launch and shutdown; if it fails, reinstall
  2.5.2 and restore the helper from `d64d96e`.
- Node >=22 must be documented for contributors; the current machine satisfies
  it.

## 2. Commit Day 5 as-is

**Status:** done as `d64d96e`. It keeps the local resolver and is the green
baseline for items 1 and 3. Nothing else is required here.

The commit includes the hover provider, host test, fixtures, smoke script,
report, plan and the Day 5 `teamMate.md` trigger update. It is not pushed.

## 3. Windows host fixture

**Status:** implemented and green on Windows (run `46571050500`). See
`docs/week12_windows_host_test.md`. The Node fake is replaced by a Go fixture
built with `go build`; the host test passes on macOS, the fake cross-compiles
for Windows, and `.github/workflows/vscode-host.yml` ran on `windows-latest`.
The first run built `fake-teammate.exe`, completed the handshake and exited 0;
a follow-up adds `suite-passed.json` evidence, and the second run is pending.

**Goal:** `npm run test:host` passes on Windows as well as macOS and Linux.

**Blocker:** `ServerManager` spawns `binaryPath` with `shell: false`. A
`.cmd`/`.bat` shim cannot be spawned directly, and a `.js` file with a shebang
is POSIX-only. `chmod` is also a no-op on Windows.

**Options:**

| Option | Approach | Cost | Recommendation |
|---|---|---|---|
| A. Go fake server | Port the fake to Go; `runTest.ts` builds a native `fake-teammate[.exe]` and points `teammate.binaryPath` at it | ~150 lines of Go, a `go build` step in `test:host` | Recommended when Windows CI is a goal |
| B. Test-only command/args | Add an optional `binaryArgs`/`command` to `ServerManager`, default unchanged; the host test passes `node <script>` | Small production API change | Only if wrappers are a real user need |
| C. Defer | Document macOS/Linux-only and revisit with Windows CI | None | Acceptable for Week 12 |

**Steps for option A:**

1. Add `vscode/test-fixtures/fake-teammate/main.go` speaking newline-delimited
   JSON-RPC: `initialize`, `notifications/initialized`, `tools/list`,
   `tools/call`; write the marker/log files; exit on stdin close and on the
   transport's kill signal.
2. In `runTest.ts`, build the fake with `go build -o <temp>/fake-teammate[.exe]`
   and use `path.join`/`filepath` everywhere.
3. Keep the existing host suite assertions unchanged.
4. Add a `windows-latest` CI job that runs compile, unit tests and the host
   test; cache Go modules.
5. Run the host test on macOS before adding CI.

**Acceptance:**

- Host suite passes on macOS and Windows; no orphan fake server.
- No shebang, `chmod` or shell assumption in the fixture path.
- The extension build is unchanged; only `test:host` gains the Go build.

**Risks:**

- Windows signal semantics differ; the fake must exit on stdin close and on
  whatever signal `ServerManager` sends.
- JSON-RPC text must use native paths so the hover parser sees the same shape.
- CI time and toolchain setup; the repo already requires Go.

## 4. Process follow-up — `tester.md`

The static review for hardcoding and SOLID is added under step 3 (`3a`/`3b`).
It applies to items 1 and 3: the upgrade must remove a platform-name workaround,
and the Windows fake must not hardcode paths, languages or shell assumptions.

## Order

1. Day 5 commit (`d64d96e`) — done.
2. Upgrade `@vscode/test-electron` — small, removes the helper.
3. Windows host fixture — done; second run pending the suite-evidence check.
4. Day 6 (diagnostics and “Index now”) continues after the tooling follow-ups,
   or in parallel if the upgrade is deferred.

## Out of scope

- Pushing the branch.
- Extension runtime behaviour.
- Multi-root and remote workspaces.
- Installing language extensions into the host.
