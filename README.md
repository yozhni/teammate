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
go install github.com/yozhni/teammate/cmd/spike@latest
```

Or build from source:

```bash
git clone https://github.com/yozhni/teammate.git
cd teammate
make build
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
./teammate --help
```

## CLI Commands

| Command | Description |
|---------|-------------|
| `teammate index .` | Index the current directory |
| `teammate search "..."` | Search for code by natural language |
| `teammate graph <func>` | Show callers, callees, and implementations of a function |
| `teammate status` | Show index status and config |
| `teammate watch` | Watch for file changes and re-index |
| `teammate backups` | List backups |
| `teammate restore [timestamp]` | Restore index from a specific backup (latest if omitted) |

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
        │     Embedder      │
        │ (Ollama +         │
        │  CodeRankEmbed)   │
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
```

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
├── cmd/spike/           # CLI spike (working prototype)
├── internal/
│   ├── parser/          # AST parser + chunker + cache + references
│   ├── index/           # Vector store + BM25 + indexer
│   ├── graph/           # Dependency graph (SQLite)
│   ├── llm/             # Ollama embed client
│   ├── docs/            # Documentation collectors (Markdown, SQL, etc.)
│   └── config/          # YAML configuration
├── tests/
│   ├── unit/            # Unit tests
│   ├── integration/     # Integration tests (real projects)
│   └── eval/            # Evaluation queries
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
| `llm.ollama_url` | `http://localhost:11434` | Ollama API base URL |
| `llm.embed_timeout` | `5m` | Timeout per embedding request (e.g., `"30s"`, `"2m"`, `"5m"`) |
| `llm.embed_batch_size` | `32` | Number of chunks to embed per request |
| `indexing.exclude` | `.git`, `vendor`, `node_modules` | Directories to skip during indexing |
| `indexing.index_path` | `.teammate/index` | Where to store index files |
| `indexing.backup_path` | `.teammate/backups` | Where to store backup files |
| `indexing.max_backups` | `1` | Maximum number of backups to keep |
| `indexing.backup_version` | `0.0.1` | Backup format version (increment to force new backups) |
| `indexing.collect_docs` | `true` | Index documentation alongside code (Markdown, diagrams, API specs, etc.) |

### Why these defaults?

- **`embed_timeout: 5m`** — Model cold start can take 30-60s on first run. Large projects (50+ chunks) may take minutes to embed.
- **`embed_batch_size: 32`** — Balances request count vs. timeout risk. Ollama handles 32 embeddings quickly (~2-5s).
- **`backup_version: 0.0.1`** — Increment this when backup format changes. Old backups with earlier versions are superseded automatically.

## Security

- All indexing happens locally
- No code sent to external services
- Embeddings stored locally in memory
- LLM inference via local Ollama
- Path validation prevents directory traversal
- File size limits prevent memory exhaustion

## Current Status

- ✅ Week 1: AST parser, chunker, multi-language support, test infrastructure
- ✅ Week 2: Indexing + search (Ollama, chromem-go, Bleve, hybrid search)
- ✅ Week 2 (extra): Dependency graph in SQLite + quality tests
- ✅ Week 3 (partial): YAML configuration system, decoupled config from app
- 🔄 Week 4: CLI with cobra (in progress)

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
