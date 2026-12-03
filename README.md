# TeamMate

Local autonomous code companion that understands your project's architecture and provides intelligent assistance.

## Key Principles

- **100% local** — no cloud dependency, no external API calls
- **Privacy-focused** — code never leaves your machine if you don't want to
- **Single binary** — pure Go, no CGO, cross-platform
- **Fast** — <15ms parse, <1ms search (goals)
- **Multi-language** — Go, Python, JavaScript, TypeScript + 205 languages via heuristic chunker

## Prerequisites

- **Go 1.26+**
- **Ollama** (for embeddings and search)

## Installation

### Install Ollama

```bash
curl -fsSL https://ollama.com/install.sh | sh
```

### Pull the embedding model

```bash
ollama pull hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0
```

### Install TeamMate

```bash
go install github.com/yozhni/teammate/cmd/teammate@latest
```

This installs the `teammate` binary to `$GOPATH/bin` which is in your PATH by default.

`@latest` installs the last released version. To use unreleased behaviour — for
example the `status --json` output the VS Code extension reads — build from
source instead:

```bash
make build-cli     # writes ./bin/teammate
```

## Quick Start

```bash
# Index your project
teammate index .

# Search your codebase
teammate search "authentication logic"

# Ask questions about your code
teammate query "where is the database connection?"
```

## Running the CLI

Ensure Go is in your PATH:

- **macOS/Linux (Brew):** `eval "$(/opt/homebrew/bin/brew shellenv)"` — add to `~/.zshrc` or `~/.bashrc`
- **macOS/Linux (manual):** `export PATH=$PATH:$(go env GOPATH)/bin`
- **Windows (PowerShell):** `$env:Path += ";$(go env GOPATH)\bin"`

Build and run:

```bash
make build-cli
./bin/teammate --help
```

## VS Code Extension

The extension in [`vscode/`](vscode/) is a thin client: chat runs
`teammate query --agent`, hover and CodeLens use the MCP server (`teammate
serve`), and index diagnostics use `teammate status --json`. It contains no LLM
code and no language grammars.

One command builds the binary, compiles the extension and installs it:

```bash
make extension-install
```

If the `code` CLI is not on your `PATH`, the Makefile checks the common install
locations and Spotlight's VS Code bundle automatically; `make extension-doctor`
prints what it found. Override only when detection fails:

```bash
CODE_BIN="/path/to/Visual Studio Code.app/Contents/Resources/app/bin/code" \
  make extension-install
```

The target runs `npm install`, `npm run compile`, `npx @vscode/vsce package` and
installs the resulting VSIX, then prints the binary path. Restart VS Code and run
**TeamMate: Index Now**, then **TeamMate: Open Chat**. Remove it with
`make extension-uninstall`; a project's `.teammate/` directory is separate and
can be deleted to test a clean, unindexed folder.

Update the binary the extension resolves from `~/go/bin` without reinstalling
the extension:

```bash
go install ./cmd/teammate
```

Development host without installing anything:

```bash
make build-cli
cd vscode && npm install && npm run compile
code --extensionDevelopmentPath="$PWD" --new-window /path/to/project
```

Install as a VSIX manually, the settings reference, usage, troubleshooting and
current limitations are in [`vscode/README.md`](vscode/README.md).

### End-to-end flow

`make e2e` clean-clones the two public test repositories, indexes each one,
asks questions with known answers, appends a deterministic function, re-indexes
and asks where it is. Reports and full answers land in
`/tmp/teammate-e2e/reports/<repo>/`. It needs a running Ollama with the
embedding and agent models.

The same flow runs nightly and on demand in
[`.github/workflows/e2e.yml`](.github/workflows/e2e.yml). The workflow also
packages the VSIX, installs it into an isolated VS Code profile, runs hover,
CodeLens and freshness checks against the installed extension, then uninstalls
it and asserts it is gone. The agent is read-only: the feature step proves
**ingestion** of new code, not code generation.

## CLI Commands

| Command | Description |
|---------|-------------|
| `teammate index .` | Index the current directory |
| `teammate search "..."` | Search for code by natural language |
| `teammate query "..."` | Ask a question about your codebase (requires Ollama) |
| `teammate graph <func>` | Show callers, callees, and implementations of a function |
| `teammate status [--json]` | Show index status and config; `--json` adds a machine-readable freshness payload |
| `teammate watch` | Watch for file changes and re-index |
| `teammate backups` | List backups |
| `teammate restore [timestamp]` | Restore index from a specific backup (latest if omitted) |
| `teammate serve` | Start MCP server for LLM integration (stdio) |
| `teammate mcp-config` | Generate MCP config files for AI assistants |

### Running Commands in Parallel

Some commands can run at the same time, others cannot. The constraint is the **Bleve index** (powered by BoltDB) — BoltDB opens the index file with an exclusive lock, so **only one process can have the index open at a time**, whether for reading or writing.

**Commands that WRITE the index:** `index`, `watch`, `restore`
**Commands that READ the index:** `search`, `graph`, `status`, `query`, `check`, `serve`

#### Safe to run together

| Commands | Why |
|----------|-----|
| `search` + `graph` | Different stores (Bleve vs SQLite); both read-only — **wait, check below instead** |
| `backups` + any read command | Backups reads backup dir, not index dir |
| `mcp-config` + anything | Only writes `.cursor/`, `.codex/`, `.windsurf/` — no index overlap |

> **Important:** Even read-only commands are **NOT** safe to run in parallel with each other or with writers, because each opens the Bleve/Bolt index file exclusively. Running `search` while `watch` has the index open will fail with a Bolt lock error. See the safe patterns below for workarounds.

#### NOT safe to run together (same project)

| Commands | Result |
|----------|--------|
| `index` + `index` | Bolt file lock conflict |
| `index` + `watch` | Both write Bleve → panic or corruption |
| `watch` + `watch` | Two goroutines writing Bleve concurrently |
| `restore` + `index` | Restore overwrites index files mid-write |
| `serve` + `index` | Server holds Bleve open, index tries to write → conflict |
| `search` + `watch` | Search opens Bleve while watch writes → Bolt lock error |
| `check` + `watch` | Check opens Bleve while watch writes → Bolt lock error |
| any two index-using commands | Any combination → Bolt exclusive lock conflict |

#### Safe patterns

```bash
# ✅ OK: run commands sequentially
teammate index .
teammate search "auth"

# ✅ OK: search different projects (separate index files)
teammate search "handler" ~/project-a &
teammate search "auth" ~/project-b

# ✅ OK: backups + search (reads different directories)
teammate backups &
teammate search "handler"

# ✅ OK: generate MCP config while anything runs
teammate mcp-config
teammate index . &

# ❌ NOT OK: watch + check on same project
teammate watch &
teammate check                    # → Bolt lock error

# ❌ NOT OK: search + watch on same project
teammate watch &
teammate search "auth"            # → Bolt lock error

# ❌ NOT OK: two index commands on same project
teammate index . &
teammate index .                  # → Bolt lock conflict
```

## Architecture

```
┌─────────────┐     ┌──────────┐     ┌─────────────┐
│   Source     │────▶│  Parser  │────▶│   Chunker   │
│   Files      │     │(tree-sitter)│  │ (heuristic) │
└─────────────┘     └──────────┘     └─────────────┘
                                               │
                    ┌──────────────────────────┘
                    ▼
        ┌───────────────────┐
        │  ChunkEmbedder    │
        │ (OllamaClient +   │
        │  batch embed)     │
        └───────────────────┘
                    │
        ┌───────────┴───────────┐
        ▼                       ▼
┌──────────────┐       ┌──────────────┐
│  Vector DB   │       │    BM25      │
│ (chromem-go) │       │   (Bleve)    │
└──────────────┘       └──────────────┘
        │                       │
        └───────────┬───────────┘
                    ▼
        ┌───────────────────┐
        │  Hybrid Search    │
        │ (Reciprocal Rank  │
        │     Fusion)       │
        │  + Name Boost     │
        └───────────────────┘
                    │
                    ▼
            ┌───────────────┐
            │    Results    │
            └───────────────┘
```

## Supported Languages

| Language | Status |
|----------|--------|
| Go | Full support |
| Python | Full support |
| JavaScript | Full support |
| TypeScript | Full support |
| + 201 more | Heuristic chunker (functions, classes, imports) |

The heuristic chunker works by pattern-matching on tree-sitter node type names, automatically supporting any language with a tree-sitter grammar.

## Documentation Collection

TeamMate indexes documentation alongside code.  **AST parsers** are used where available for accuracy. **Regex** is used for line-based formats where no mature parser exists.

| Collector | Parser | Rationale |
|-----------|--------|-----------|
| Markdown | goldmark (AST) | Handles nested backticks, inline code, links |
| go.mod | `golang.org/x/mod/modfile` | Official Go module parser |
| OpenAPI | yaml.v3 AST | Walks YAML tree structure |
| SQL | gotreesitter SQL grammar | Pure Go, multi-dialect, handles DDL |
| Mermaid | Regex | Line-based format, no parser exists |
| Dockerfile | Regex | Line-based format |
| Makefile | Regex | Line-based format |
| Tests | Regex | Simple function name patterns |



Enable documentation collection in `config.yaml`:

```yaml
indexing:
  collect_docs: true   # Index all documentation (default: true)
```

Supported documentation types:
- **Markdown** — headings, code blocks, function/type references
- **Mermaid/PlantUML** — diagram definitions, nodes, edges
- **OpenAPI/GraphQL** — endpoints, schemas, types
- **SQL** — table schemas, columns, foreign keys
- **Config files** — Docker services, CI steps, Makefile targets
- **Dependencies** — package names, versions from go.mod, package.json, pom.xml
- **Tests** — test-to-source function mapping

## MCP Server

TeamMate includes an MCP (Model Context Protocol) server that exposes search, graph, and project data to LLM applications.

### Query (LLM Integration)

Ask natural language questions about your codebase using a local LLM via Ollama.

```bash
# Pull the chat model (if not already installed)
ollama pull qwen2.5-coder:7b

# Ask a question
teammate query "explain the authentication flow"

# Use a different prompt template
teammate query "find bugs in the login handler" --prompt bug_detect

# Suggest refactoring
teammate query "how can I improve the error handling?" --prompt refactor

# Generate tests
teammate query "write tests for the user service" --prompt test_gen
```

**Available prompts:**

| Prompt | File | Purpose |
|--------|------|---------|
| `code_explain` | `configs/prompts/code_explain.md` | Explain code purpose and patterns |
| `bug_detect` | `configs/prompts/bug_detect.md` | Identify bugs, edge cases, security issues |
| `refactor` | `configs/prompts/refactor.md` | Suggest refactoring improvements |
| `test_gen` | `configs/prompts/test_gen.md` | Generate unit tests |

### Conversation sessions

`teammate query` is single-shot by default. Pass `--session <name>` to persist
prior turns (stored under `.teammate/sessions/<name>.json`) so follow-up
questions keep context; `--refresh` starts a fresh conversation.

```bash
teammate query "where is the auth logic?" --session work
teammate query "and how does it validate tokens?" --session work
teammate query "start over" --session work --refresh
```

The number of retained turns is capped by `llm.max_history_turns` (default 20);
older turns are dropped. (Summarization of older turns is planned.)

### Fallback model (optional)

If the primary chat model fails (not pulled, out of memory, timeout), TeamMate
can retry with a fallback — and uses it proactively when the primary does not
fit in RAM. Leave it unset to disable (errors are reported directly).

```yaml
llm:
  chat_model: "qwen2.5-coder:7b"
  fallback:
    model: "qwen2.5-coder:1.5b"   # same provider as above
    # provider/base_url/api_key for a different provider
```

### Start the MCP server

```bash
# Index your project first
teammate index .

# Start MCP server (stdio mode)
teammate serve
```

### Available Tools

| Tool | Description |
|------|-------------|
| `search` | Search indexed code and documentation by natural language |
| `find_definition` | Find where a function, type, or variable is defined |
| `find_references` | Find all usages/references of a function, type, or variable |
| `search_nodes` | Search functions and types by name pattern |
| `read_file` | Read file content with optional line range |
| `list_files` | List project files, optionally filtered by extension |
| `get_structure` | Get AST structure of a file (functions, types, imports) |
| `get_callers` | Find all functions that call a given function |
| `get_callees` | Find all functions that a given function calls |
| `get_implementors` | Find all types that implement a given interface |
| `get_dependencies` | Get package dependencies (all, external, or internal) |
| `get_node_context` | Get full context for a function: callers + callees |
| `status` | Get project index statistics |

### Available Resources

| Resource | Description |
|----------|-------------|
| `project://info` | Project metadata and index statistics |
| `project://graph` | Full dependency graph as JSON |
| `project://search/{query}` | Search results for a query |

### Available Prompts

| Prompt | Description |
|--------|-------------|
| `code_review` | Review code for issues, improvements, and best practices |
| `explain` | Explain what a function or file does |
| `refactor` | Suggest refactoring for a code section |

### Compatible Clients

TeamMate's MCP server is **client-agnostic** — it implements the open MCP protocol and works with any compatible client.

**Commercial:**
- Cursor — `.cursor/mcp.json` (auto-detected)
- Codex — `.codex/config.json` (auto-detected)
- Windsurf — `.windsurf/config.json` (auto-detected)

**Open-source (free):**
- [Continue](https://github.com/continuedev/continue) — AI code assistant (VS Code, JetBrains)
- [Zed](https://github.com/zed-industries/zed) — Code editor with built-in MCP
- [Cline](https://github.com/cline/cline) — VS Code AI coding agent
- [Gemini CLI](https://github.com/google-gemini/gemini-cli) — Google's open-source CLI agent
- [DeepChat](https://github.com/nicepkg/DeepChat) — Multi-model chat with MCP

## Development

### Run Tests

```bash
# Unit tests only
make unit

# Integration tests (clones cobra/gin for real-world testing)
make integration

# All tests
make test

# Benchmarks
make bench

# Full rebuild + re-index (clean index, build, re-index)
make re-index
```

> **Note:** Some tests involve AST parsing, embedding, and hybrid search which are CPU-intensive. On slower machines or CI environments with limited CPU, tests may take longer to complete. The MCP server tests require Ollama to be running for full coverage.

### Testing with Ollama

Integration tests that use Ollama are automatically skipped if Ollama is not installed. To run them:

```bash
# Start Ollama (if not running)
ollama serve

# Pull the embedding model
ollama pull hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0

# Run all tests including Ollama integration
make test
```

### Project Structure

```
teammate/
├── cmd/teammate/          # CLI commands (index, search, serve, etc.)
├── internal/
│   ├── parser/            # AST parser + chunker + cache + references
│   ├── index/             # Vector store + BM25 + indexer
│   ├── graph/             # Dependency graph (SQLite)
│   ├── llm/               # Ollama client (Chat, Generate, Embed) + prompt templates
│   ├── docs/              # Documentation collectors (Markdown, SQL, etc.)
│   ├── mcp/               # MCP server (tools, resources, prompts)
│   ├── watcher/           # File watcher for auto re-indexing
│   └── config/            # YAML configuration
├── tests/
│   ├── unit/              # Unit tests
│   ├── integration/       # Integration tests (real projects)
│   └── eval/              # Evaluation queries
└── Makefile
```

## How It Works

1. **Parse** — tree-sitter parses code into AST (supports 205 languages)
2. **Chunk** — heuristic pattern matching extracts functions, types, imports with doc comments
3. **Extract** — references extracted (function calls, type references, imports)
4. **Embed** — CodeRankEmbed via Ollama generates vector embeddings
5. **Store** — vectors stored in chromem-go, text indexed in Bleve, graph in SQLite
6. **Search** — hybrid search merges vector similarity + BM25 text matching with name boost
7. **Query** — dependency graph enables impact analysis and code navigation

## Configuration

TeamMate reads `config.yaml` from your project root (or `~/.teammate/config.yaml`).
All values have sensible defaults — edit as needed.

| Key | Default | Description |
|-----|---------|-------------|
| `llm.model` | `hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0` | Ollama embedding model |
| `llm.chat_model` | `qwen2.5-coder:7b` | Ollama chat model |
| `llm.ollama_url` | `http://localhost:11434` | Ollama API base URL |
| `llm.embed_timeout` | `5m` | Timeout per embedding request (e.g., `"30s"`, `"2m"`, `"5m"`) |
| `llm.chat_timeout` | `30s` | Timeout per chat request |
| `llm.embed_batch_size` | `32` | Number of chunks to embed per request |
| `llm.prompt_dir` | `configs/prompts` | Directory containing prompt templates |
| `indexing.exclude` | `.git`, `vendor`, `node_modules`, `testdata` | Directories to skip during indexing |

To exclude additional directories, add them to `indexing.exclude` in `config.yaml`:
```yaml
indexing:
  exclude:
    - ".git"
    - "vendor"
    - "node_modules"
    - "testdata"
    - "my_custom_dir"
```
| `indexing.index_path` | `.teammate/index` | Where to store index files |
| `indexing.backup_path` | `.teammate/backups` | Where to store backup files |
| `indexing.max_backups` | `1` | Maximum number of backups to keep |
| `indexing.backup_version` | `0.0.1` | Backup format version (increment to force new backups) |
| `indexing.collect_docs` | `true` | Index documentation alongside code (Markdown, diagrams, API specs, etc.) |
| `ranking.code_weight` | `1.25` | Boost for code chunks over doc chunks in hybrid search (1.0 = equal, 1.25 = 25% boost) |
| `ranking.min_similarity` | `0.22` | Minimum cosine similarity threshold for vector search results |
| `indexing.rrf_k` | `60` | Reciprocal Rank Fusion k parameter |
| `parser.max_file_size` | `52428800` (50MB) | Maximum file size for parsing |
| `parser.max_cache_entries` | `1000` | LRU cache size for parsed ASTs |
| `mcp.host` | `127.0.0.1` | MCP server listen host |
| `mcp.port` | `8787` | MCP server listen port |
| `mcp.transport` | `stdio` | MCP transport type (`stdio` or `http`) |

### Why these defaults?

- **`embed_timeout: 5m`** — Model cold start can take 30-60s on first run. Large projects (50+ chunks) may take minutes to embed.
- **`chat_timeout: 30s`** — Chat responses are typically faster than embedding large batches.
- **`embed_batch_size: 32`** — Balances request count vs. timeout risk. Ollama handles 32 embeddings quickly (~2-5s).
- **`backup_version: 0.0.1`** — Increment this when backup format changes. Old backups with earlier versions are superseded automatically.

## Security

- All indexing happens locally
- No code sent to external services
- Embeddings stored locally in memory
- LLM inference via local Ollama
- Path validation prevents directory traversal
- File size limits prevent memory exhaustion

## Remote Access

TeamMate runs locally by default (127.0.0.1). For remote access, use an SSH tunnel.

### Remote Server Setup

```bash
# SSH into remote server
ssh user@remote-server

# Install TeamMate
go install github.com/yozhni/teammate/cmd/teammate@latest

# Index your project
teammate index .

# Start HTTP server (binds to localhost only)
teammate serve --transport http --addr 127.0.0.1:8787
```

### Local Machine (SSH Tunnel)

```bash
# Create SSH tunnel (run on your local machine)
ssh -L 8787:localhost:8787 user@remote-server
```

### Connect AI Assistant

```
┌─────────────────┐     SSH tunnel      ┌─────────────────┐
│  Local Machine  │ ◄──────────────────► │ Remote Server   │
│                 │                      │                 │
│  AI Assistant   │                      │ TeamMate Server │
│  connects to    │                      │ running on      │
│  localhost:8787 │                      │ 127.0.0.1:8787  │
└─────────────────┘                      └─────────────────┘
```

### Generate AI Assistant Configs

```bash
teammate mcp-config
# Creates .cursor/mcp.json, .codex/config.json, .windsurf/config.json
```

### Future: mTLS (Stronger Security)

For production deployments with per-user certificates, mTLS support is planned.

## LLM Configuration

### Providers (local or hosted)

TeamMate defaults to a **local Ollama** model. You can switch chat to a hosted
**OpenAI-compatible** provider (Google, opencode.ai, OpenAI, Groq, OpenRouter,
DeepSeek, ...) with one config change.

```yaml
llm:
  provider: "ollama"        # ollama (default) | google | opencode | openai | openai_compat
  # base_url: "..."         # override the endpoint (required for openai_compat)
  # api_key: "..."          # avoid committing secrets; prefer env vars
  chat_model: "qwen2.5-coder:7b"
```

| `provider` | Endpoint (default) | Key env var |
|------------|--------------------|-------------|
| `ollama` (default) | `http://localhost:11434` | — |
| `google` | Google OpenAI-compat endpoint | `GEMINI_API_KEY` / `GOOGLE_API_KEY` |
| `opencode` | `https://opencode.ai/v1` | `OPENCODE_API_KEY` |
| `openai` | `https://api.openai.com/v1` | `OPENAI_API_KEY` |
| `openai_compat` | your `base_url` | `TEAMMATE_API_KEY` or `api_key` |

**API key lookup (in order):** `llm.api_key` → `TEAMMATE_API_KEY` → the
provider-standard env var. Keys are never logged or committed.

**Embeddings stay local (hybrid) by default** — so code search keeps using the
code-specialized CodeRankEmbed model while chat can be hosted. To also host
embeddings (requires re-indexing), set `llm.embed`:

```yaml
llm:
  provider: "google"
  chat_model: "gemini-2.0-flash"
  embed:
    provider: "google"
    model: "text-embedding-004"
```

### Build Options

TeamMate supports two Ollama client implementations:

| Build Command | Client | Dependencies | CVEs | Use Case |
|---------------|--------|--------------|------|----------|
| `make build-cli` | Custom HTTP | 0 external | 0 | Recommended for most users |
| `make build-sdk` | Official SDK | 60+ modules | 8 | Full model management features |

**Default (recommended):** Custom HTTP client
- Implements full `OllamaClient` interface (Chat, ChatStream, Generate, Embed, Pull, List, Show, Delete)
- Zero external dependencies
- No known vulnerabilities
- Fast builds

**Opt-in:** Official SDK
- Implements full `OllamaClient` interface via official Ollama Go SDK
- Heavier dependency tree (60+ modules)
- 8 known CVEs in the module (mostly server-side, but Go modules are all-or-nothing)
- Use if you need SDK-specific features beyond the standard interface

### Quick Start

```bash
# Install Ollama
curl -fsSL https://ollama.com/install.sh | sh

# Pull models
ollama pull hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0  # embeddings
ollama pull qwen2.5-coder:7b                                 # chat (optional)

# Build and run (default client)
make build-cli
./bin/teammate index .
```

### Building

```bash
# Default build (custom HTTP client, zero dependencies)
make build-cli
# or: go build -o bin/teammate ./cmd/teammate/

# Build with official SDK (must enable first)
make enable-sdk
make build-sdk
# or: go build -tags ollama_sdk -o bin/teammate ./cmd/teammate/

# Disable SDK (restores clean go.mod)
make disable-sdk

# Development mode (no binary)
go run ./cmd/teammate index .
```

### Testing

```bash
# Test default client (custom HTTP)
make test
# or: go test ./... -v -count=1

# Enable SDK, test SDK client
make enable-sdk
make test-sdk
# or: go test -tags ollama_sdk ./... -v -count=1

# Test both (auto-enables, tests, disables)
make test-all

# Check SDK status
make sdk-status
```

### Configuration

Add to your `config.yaml`:

```yaml
llm:
  # Embedding model (required)
  model: "hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0"

  # Chat model (for future LLM integration)
  chat_model: "qwen2.5-coder:7b"

  # Ollama server URL
  ollama_url: "http://localhost:11434"

  # Timeouts
  embed_timeout: "5m"    # embedding requests
  chat_timeout: "30s"    # chat requests

  # Embedding batch size
  embed_batch_size: 32

  # Prompt templates directory
  prompt_dir: "configs/prompts"
```

### Prompt Templates

Customize prompts by editing files in `configs/prompts/`:

| File | Purpose |
|------|---------|
| `code_explain.md` | Code explanation |
| `bug_detect.md` | Bug detection |
| `refactor.md` | Refactoring suggestions |
| `test_gen.md` | Test generation |

Use `{variable}` syntax for dynamic content.

Example prompt file:
```markdown
You are a senior software engineer explaining code to a developer.

## Context
{context}

## Code
{code}

## Task
Explain what this code does, its purpose, and any important patterns or gotchas.
Be concise and technical.
```

### Makefile Targets

| Target | Description |
|--------|-------------|
| `make build-cli` | Build with default client (custom HTTP) |
| `make build-sdk` | Build with official SDK |
| `make enable-sdk` | Copy SDK adapter into source tree, add ollama dep |
| `make disable-sdk` | Remove SDK adapter, clean go.mod |
| `make sdk-status` | Check if SDK adapter is enabled |
| `make test` | Test with default client |
| `make test-sdk` | Test with official SDK |
| `make test-all` | Test both clients |
| `make unit` | Run unit tests only |
| `make integration` | Run integration tests |
| `make bench` | Run parser benchmarks |
| `make lint` | Run golangci-lint |
| `make fmt` | Format code |
| `make commit-check` | Run fmt, lint, and test |
| `make clean` | Remove build artifacts and index |
| `make install` | Install to `$GOPATH/bin` |

### Interface

The `OllamaClient` interface defines all Ollama operations:

```go
type OllamaClient interface {
    // Inference
    Chat(ctx context.Context, messages []Message, opts *ChatOptions) (*ChatResponse, error)
    ChatStream(ctx context.Context, messages []Message, opts *ChatOptions, onChunk func(ChatResponse) bool) error
    Generate(ctx context.Context, prompt string, opts *GenerateOptions) (*GenerateResponse, error)
    Embed(ctx context.Context, texts []string) ([][]float32, error)

    // Model management
    Pull(ctx context.Context, model string) error
    List(ctx context.Context) ([]ModelInfo, error)
    Show(ctx context.Context, model string) (*ModelInfo, error)
    Delete(ctx context.Context, model string) error
}
```

Both clients implement the full `OllamaClient` interface. The default client uses custom HTTP calls (zero dependencies). The SDK client delegates to the official Ollama Go SDK.

## Current Status

- ✅ Week 0-1: AST parser, chunker, multi-language support, test infrastructure
- ✅ Week 2: Indexing + search (Ollama, chromem-go, Bleve, hybrid search)
- ✅ Week 2 (extra): Dependency graph in SQLite + quality tests
- ✅ Week 3: CLI with cobra, YAML configuration system, decoupled config from app
- ✅ Week 4: Error handling, unit tests, quality tests, eval suite, documentation
- ✅ Week 5: Documentation collection (Markdown, Mermaid, OpenAPI, SQL, Dockerfile, etc.)
- ✅ Week 6: MCP server core (13 tools, 3 resources, 3 prompts)
- ✅ Week 7: LLM — unified OllamaClient interface, custom HTTP (default) + SDK (opt-in), prompt templates
- ✅ Week 8: LLM Integration — Router, ContextBuilder, `teammate query` command

### Search Quality Features

- Doc comments included in chunks for better context
- Query expansion with synonyms (flag→pflag, completion→bash, execute→run)
- BM25 name match boost (1.5x) for better relevance
- Snippet size increased to 500 chars for better text matching
- Relaxed eval expectations (file relevance + keywords, not strict chunk matching)

### Dependency Graph Features

- Track function calls, type references, and imports
- SQLite storage with indexes for fast queries
- Query API: FindCallers, FindCallees, FindImplementations, SearchNodes
- Internal + external dependency tracking
- Integrated with indexer (built during indexing)

## License

Apache 2.0
