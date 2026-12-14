# TeamMate for VS Code

A thin VS Code client over the TeamMate Go binary:

- **Chat** — “TeamMate: Open Chat” runs `teammate query --agent` and streams the
  answer.
- **Hover** — hovering a symbol shows its definition location and a short
  snippet, with the built-in hover as fallback.
- **CodeLens** — “Ask TeamMate” above functions and types opens chat with a
  prefilled question.
- **Index health** — a `teammate-index` warning when the index is missing or
  older than the source tree, plus **TeamMate: Index Now**.
- **Feature runs** — **TeamMate: Run Feature** asks for a requirement, runs
  `teammate feature --json --allow-edits`, shows the plan's visible tests and
  waits for Approve or Reject, then renders the measured report. The workspace
  must be trusted, because the run edits files and executes
  `agent.test_command`.

The extension contains no LLM code and no language grammars: it asks the Go
binary for definitions and the language's own document-symbol provider for
symbols.

## Requirements

| Item | Notes |
|---|---|
| Go 1.26+ | to build the binary |
| Node.js 20+ / npm | to build and package the extension |
| Ollama | embeddings for indexing and the chat model; see the root `README.md` |
| VS Code 1.85+ | the manifest declares `engines.vscode: ^1.85.0` |
| `teammate` binary | built from this repository for now, see below |

The extension is **not on the Marketplace yet**. Use the one-command install or
one of the manual paths below.

## Quick install (one command)

From the repository root:

```bash
make extension-install
```

This builds and installs the `teammate` binary to `$(go env GOPATH)/bin`,
installs the extension's npm dependencies, compiles it, packages a VSIX and
installs it into VS Code. Restart VS Code afterwards, then run **TeamMate: Index
Now** and **TeamMate: Open Chat**.

If the `code` CLI is not on your `PATH`, the Makefile also checks the common
install locations and Spotlight's VS Code bundle. To see what it found:

```bash
make extension-doctor
```

Override only when detection fails:

```bash
CODE_BIN="/Users/you/Downloads/Visual Studio Code.app/Contents/Resources/app/bin/code" \
  make extension-install
```

Remove it again with:

```bash
make extension-uninstall
```

To open a development host without installing anything:

```bash
make extension-dev PROJECT=/absolute/path/to/your/project
```

## 1. Build the binary

From the repository root:

```bash
make build-cli          # writes ./bin/teammate
./bin/teammate status . --json   # must print an "index" object
```

`go install ...@latest` installs the last released binary, which may not yet
contain `status --json` and `index` reporting used by the diagnostics. Update the
installed binary from this checkout with:

```bash
go install ./cmd/teammate   # $(go env GOPATH)/bin/teammate
```

When in doubt, point the extension at the locally built `bin/teammate`.

## 2. Build the extension

```bash
cd vscode
npm install             # once; needs network access
npm run compile         # tsc → out/
npm test                # unit tests, no VS Code needed
```

## 3. Install it

### Option A — run from source (best while developing)

This opens a separate VS Code window with the development extension loaded:

```bash
code --extensionDevelopmentPath="/absolute/path/to/teammate/vscode" \
     --new-window "/absolute/path/to/your/project"
```

If `code` is not on your `PATH`, use the full path to the CLI, for example on
macOS:

```bash
"/Users/you/Downloads/Visual Studio Code.app/Contents/Resources/app/bin/code" \
  --extensionDevelopmentPath="/Users/you/Projects/teammate/vscode" \
  --new-window "/Users/you/Projects/my-project"
```

The window title shows `[Extension Development Host]`. If the extension does not
appear, run **Developer: Reload Window** and check **Developer: Show Running
Extensions** for `yozhni.teammate-vscode`.

### Option B — install a VSIX (normal install)

Requires `@vscode/vsce` (network install):

```bash
cd vscode
npx @vscode/vsce package          # writes teammate-vscode-0.1.0.vsix
code --install-extension teammate-vscode-0.1.0.vsix
```

Restart VS Code afterwards. Re-run both commands after pulling new changes.

### Remove the extension

```bash
make extension-uninstall
```

or, with the CLI directly:

```bash
code --uninstall-extension yozhni.teammate-vscode
```

A development host leaves nothing installed: close that window. To test a clean
project, also remove the index and generated files from the project:

```bash
rm -rf /path/to/project/.teammate
```

## 4. Point the extension at the binary

Open **Settings (JSON)** and add:

```json
{
  "teammate.binaryPath": "/absolute/path/to/teammate/bin/teammate"
}
```

`teammate.binaryPath` takes precedence over `PATH` and the common install
locations (`~/go/bin`, `/opt/homebrew/bin`, `/usr/local/bin`). If the binary is
not found, the extension shows an error naming the `go install` command.

Optional, when the project has no `config.yaml` at its root:

```json
{
  "teammate.configPath": "/absolute/path/to/teammate.yaml"
}
```

The extension passes `--config` to both `status` and `index`, and runs commands
with the workspace folder as the working directory.

## 5. Use it

1. **Index the project.** Either run `teammate index .` in the project or open
   the command palette and run **TeamMate: Index Now**. The index is written to
   `.teammate/index` unless `indexing.index_path` says otherwise.
2. **Ask questions.** Command palette → **TeamMate: Open Chat**, type a question,
   press Enter. **Cancel** stops the child process. The first message is
   independent; follow-up turns do not yet see the previous turn (see
   Limitations).
3. **Hover** any symbol to see its definition. **Ask TeamMate** above a function
   or type opens chat with `Explain <symbol> in <path>:<line>` prefilled.

The status bar shows the extension state. A `$(warning) TeamMate: index stale`
or `no index` entry is also published once in **Problems** (source
`teammate-index`) with the timestamps; run **TeamMate: Index Now** to clear it.

## 6. Troubleshooting

| Symptom | Fix |
|---|---|
| `TeamMate binary not found` | set `teammate.binaryPath` to the absolute path of `bin/teammate` |
| `status failed` in the TeamMate output channel | the binary is older than this extension; rebuild with `make build-cli` |
| Problems stays empty | run `bin/teammate status <project> --json`; a broken binary publishes nothing by design and logs to the output channel |
| Hover shows nothing | index the project first and wait for the server to become ready; check the TeamMate output channel |
| Chat errors | Ollama is not running or the chat model is missing; the CLI error is shown verbatim |
| Index Now finishes but the warning stays | the index command failed; the output channel has the reason |
| No “Ask TeamMate” lens | the file type has no document-symbol provider installed (Go and Python need their language extensions; JavaScript/TypeScript are built in) |

## 7. Limitations

- Index freshness is an mtime comparison of **code** files. Branch switches can
  produce a false “stale”, and documentation-only edits are not detected.
- Chat follow-up context is not carried between messages yet (Go change C19).
- Multi-root workspaces, remote workspaces and a webview UI beyond plain
  HTML/CSS are out of scope for this version.
- The extension is not signed or published; use the VSIX or the development
  host.
