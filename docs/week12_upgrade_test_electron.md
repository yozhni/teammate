# Week 12 follow-up — `@vscode/test-electron` 3.1.0

Scope: upgrade `@vscode/test-electron` from 2.5.2 to 3.1.0 and delete the local
VS Code executable resolver. Base commit `5aa8aaf`. No extension runtime
behaviour changed.

## 0. Setup

| Item | Value |
|---|---|
| Base commit | `5aa8aaf` |
| Node | `v24.18.0` |
| Package | `@vscode/test-electron@3.1.0`, engine `node >=22` |
| Host | VS Code `1.148.0` (darwin-arm64), cached in `vscode/.vscode-test/` |
| Reinstall | `npm install --save-dev @vscode/test-electron@^3.1.0` |

## 1. Before and after

**Before:** 2.5.2 returns
`…/Visual Studio Code.app/Contents/MacOS/Electron`, which no longer exists in
VS Code 1.148. `vscode/src/test/host/executable.ts` (89 lines) and five tests
worked around it by reading `CFBundleExecutable`, then using the sole regular
file in the executable directory.

**After:** 3.1.0 resolves the bundle itself. `runTest.ts` passes no
`vscodeExecutablePath`; `runTests` downloads and resolves. The local resolver
and its five tests are deleted.

Resolution proof:

```
✔ Found existing install in …/.vscode-test/vscode-darwin-arm64-1.148.0
resolved: …/Visual Studio Code.app/Contents/MacOS/Code
```

## 2. What changed

| Path | Change |
|---|---|
| `vscode/package.json` | `@vscode/test-electron` `^2.4.1` → `^3.1.0` |
| `vscode/package-lock.json` | 2.5.2 → 3.1.0; engine `>=16` → `>=22`; dependency set unchanged |
| `vscode/src/test/host/runTest.ts` | drop `downloadAndUnzipVSCode` and `vscodeExecutablePath`; six lines removed |
| `vscode/src/test/host/executable.ts` | deleted (89 lines) |
| `vscode/src/test/host/executable.test.ts` | deleted (5 tests, 81 lines) |

Net: 7 insertions, 181 deletions across the code and lockfile.

## 3. Tests

| Check | Command | Result |
|---|---|---|
| Compile | `npm run compile` | exit 0 |
| Unit tests | `npm test` | 55/55 pass |
| Host test | `npm run test:host` | exit 0; `host suite passed: activation, commands, handshake, CodeLens, hover, cache, fallback` |
| Resolution | `downloadAndUnzipVSCode()` | `…/Contents/MacOS/Code` |
| Stale-output check | `rm -rf out && npm run compile` | 55/55; the first run showed 60/60 because `tsc` does not delete output for removed sources |

The host test still covers activation, command registration, the fake
handshake, the TypeScript CodeLens, hover, cache reuse, fallback and no orphan
server.

## 4. Static review

### 3a. No hardcoding

| Check | Result |
|---|---|
| Platform/paths | `grep -RInE 'process\.platform\|runtime\.GOOS\|/Users/\|/home/\|/tmp/\|[A-Za-z]:\\\|Contents/MacOS\|Electron' vscode/src/test/host/runTest.ts` — no hits |
| Languages | `grep -RInE 'typescript\|javascript\|python\|golang\|\.go\b\|\.ts\b' vscode/src/test/host/runTest.ts` — no hits |
| Duplicate resolver | `grep -RInE 'executable\|downloadAndUnzipVSCode' vscode/src/test/host vscode/package.json` — no hits |

The macOS-specific names now live only in the dependency, not in project code.
This change removes a provider-shaped workaround, so it adds no new
language-neutrality claim that needs a second fixture; the host test's
TypeScript fixture still covers the extension wiring.

### 3b. SOLID

| Principle | Evidence |
|---|---|
| Single responsibility | `runTest.ts` now only sets up the fixture and asserts shutdown; resolution belongs to `@vscode/test-electron` |
| Open/closed | a future executable rename is handled by the dependency, not by another local branch |
| Liskov | the host test uses the library's public `runTests` contract; no test-only branch in product code |
| Interface segregation | no new interface; the deleted helper had a single exported function |
| Dependency inversion | the runner depends on the library API, not on a bundle layout |
| Duplication | the local copy of the resolver is removed; one source of truth remains |

## 5. Risks and limitations

- The host test now requires Node >=22. Contributors on older Node cannot run
  it; the extension build itself is unaffected.
- The Windows fixture remains POSIX-only; that is plan item 3, unchanged by this
  upgrade.
- A regression in 3.1.0 would affect every host run. Rollback: reinstall 2.5.2
  and restore the helper from `d64d96e`.
- The dependency's changelog is stale (it stops at 2.5.2); the 3.1.0 resolver
  was verified from the published package source and by running it.

## 6. Decision

Upgrade accepted. The local resolver is gone, the host test passes on the same
VS Code build, and the unit suite is 55/55. The change is uncommitted pending
review.
