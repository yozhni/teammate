# TeamMate - Implementation Plan (v2)

> Local-First Autonomous Code Companion

## Executive Summary

TeamMate is an open-source, local-first code companion that understands your project's architecture and provides intelligent assistance without sending code to the cloud. Built in **Go**, it uses AST-based code analysis, hybrid search (vector + BM25), and small local LLMs via Ollama to deliver fast, private, and project-aware coding assistance.

**Key Principles:**

- 100% local-first (no cloud dependency)
- Privacy-focused (code never leaves your machine)
- Multi-project ecosystem support (5-10 projects)
- Incremental updates (no full re-indexing)
- Cross-platform (macOS, Linux, Windows)
- Internet blocking mode for air-gapped environments

---

## Repository

- **URL:** https://github.com/yozhni/teammate (private)
- **Module:** `github.com/yozhni/teammate`
- **Language:** Go 1.26
- **Key dependency:** gotreesitter v0.20.5 (205 embedded grammars)

## Current Status (June 27, 2026)

| Phase | Status | Notes |
|-------|--------|-------|
| Phase 0: Spike | ✅ Complete | AST parsing, heuristic chunker, incremental cache |
| Phase 1: Parser | ✅ Complete | Go/Python/JS/TS, 205 grammars via heuristic |
| Phase 2: Embedding | 🔲 Not started | Next: Ollama + CodeRankEmbed, chromem-go + Bleve |
| Phase 3: MCP Server | 🔲 Not started | |
| Phase 4: LLM | 🔲 Not started | |
| Phase 5: VS Code | 🔲 Not started | |
| Phase 6: Multi-Project | 🔲 Not started | |

---

## Why Go Over Rust?

| Factor | Go | Rust | Verdict |
|--------|-----|------|---------|
| **Learning curve** | Days to productive | Weeks to months | Go (solo dev needs speed) |
| **Compile time** | 2-10 seconds | 30-120 seconds | Go (faster iteration) |
| **Single binary** | Yes | Yes | Tie |
| **Memory safety** | GC (safe, automatic) | Ownership (safe, manual) | Tie |
| **Performance** | 80-90% of Rust | Baseline | Rust (but irrelevant here) |
| **Concurrency** | Goroutines (easy) | Tokio (powerful but complex) | Go (simpler mental model) |
| **Ecosystem** | Excellent for this use case | Excellent for this use case | Tie |
| **Solo dev velocity** | High | Lower | Go |

**Key insight:** The performance bottleneck is LLM inference (Ollama), not the agent code. Go's ~10-20% performance deficit vs Rust is negligible when the LLM takes 1-5 seconds per query. If optimization is needed later, hot paths can be rewritten in Rust via FFI.

**When to revisit:** If TeamMate scales to 50+ concurrent projects or needs real-time editor integration (sub-millisecond parsing), consider Rust migration.

---

## Technology Stack

### Core Agent (Go)
| Component | Technology | Rationale |
|-----------|------------|-----------|
| Language | **Go** | Fast iteration, single binary, sufficient performance |
| AST Parsing | gotreesitter (pure Go) | No CGO; 90x faster incremental edits than CGO bindings |
| Code Chunking | Heuristic pattern matching | Works across 205 gotreesitter grammars |
| Embeddings | CodeRankEmbed via Ollama (GGUF) | 137M params, code-specific, no new deps |
| Vector DB | chromem-go | Pure Go, in-memory, fast, simple |
| BM25 Search | Bleve (pure Go) | Persistent, mature, BM25 scoring |
| Hybrid Search | Custom Reciprocal Rank Fusion | Merge vector + BM25 results |
| Dependency Graph | SQLite (go-sqlite3) | Lightweight, embedded, proven |
| File Watching | fsnotify | Native Go, cross-platform, production-ready |
| Git Integration | go-git | Pure Go, no C dependencies |
| Config | TOML (BurntSushi/toml) | Human-readable, widely supported |

### MCP Server
| Component | Technology | Rationale |
|-----------|------------|-----------|
| MCP SDK | mcp-go (mark3labs) | 8.8k stars, most popular, high-level API |
| Transport | stdio + Streamable HTTP | stdio for local, HTTP for remote |
| Protocol | MCP 2025-11-25 | Current stable specification |

### LLM Inference
| Component | Technology | Rationale |
|-----------|------------|-----------|
| Runtime | Ollama | Easy setup, local-first, wide model support |
| Primary Model | qwen2.5-coder:7b | Fast, 8GB RAM, good for all tasks |
| Fallback Model | qwen2.5-coder:1.5b | For machines with <8GB RAM |

### IDE Integration (Phase 4)
| Component | Technology | Rationale |
|-----------|------------|-----------|
| VS Code Extension | TypeScript + React | Largest user base, MIT license |
| JetBrains Plugin | -- | Optional/Future (community contribution) |

---

## Project Structure

```
teammate/
├── go.mod
├── go.sum
├── main.go                    # CLI entry point
├── Makefile                   # Build + test commands
├── cmd/
│   ├── root.go               # Root command (cobra)
│   ├── init.go               # Project initialization
│   ├── index.go              # Index command
│   ├── query.go              # Query command
│   ├── watch.go              # Watch command
│   ├── serve.go              # MCP server command
│   ├── project.go            # Project management
│   ├── config.go             # Config management
│   ├── spike/                # AST parsing spike
│   │   ├── main.go
│   │   └── testdata/
│   │       ├── sample.go
│   │       ├── sample.py
│   │       ├── sample.js
│   │       └── large_sample.go
│   └── update.go             # Library doc updates
├── internal/
│   ├── parser/
│   │   ├── treesitter.go     # Multi-language parser (gotreesitter)
│   │   ├── chunker.go        # Heuristic-based AST chunking
│   │   ├── cache.go          # Tree cache with incremental parsing
│   │   ├── config.go         # Parser config (thresholds)
│   │   ├── helpers.go        # Utilities
│   │   ├── testdata/         # Test fixtures
│   │   │   ├── sample.go
│   │   │   ├── sample.py
│   │   │   ├── sample.js
│   │   │   └── large_sample.go
│   │   └── languages/        # (removed — using heuristic chunker)
│   ├── index/
│   │   ├── indexer.go        # Main indexer
│   │   ├── embeddings.go     # Embedding generation (onnxer)
│   │   ├── vectorstore.go    # chromem-go wrapper
│   │   ├── bm25.go           # Bleve BM25 index
│   │   ├── graph.go          # Dependency graph (SQLite)
│   │   └── incremental.go    # Incremental update logic
│   ├── query/
│   │   ├── router.go         # Query routing
│   │   ├── hybrid.go         # Hybrid search (vector + BM25)
│   │   └── context.go        # Context assembly
│   ├── agent/
│   │   ├── agent.go          # Core agent logic
│   │   ├── filewatcher.go    # File watching (fsnotify)
│   │   └── gitmonitor.go     # Git branch detection (go-git)
│   ├── llm/
│   │   ├── client.go         # Ollama client
│   │   └── prompts.go        # Prompt templates
│   ├── mcp/
│   │   ├── server.go         # MCP server setup
│   │   ├── tools.go          # MCP tools (query, search, index)
│   │   ├── resources.go      # MCP resources
│   │   └── prompts.go        # MCP prompt templates
│   ├── config/
│   │   ├── config.go         # Config struct
│   │   ├── loader.go         # TOML loader
│   │   └── defaults.go       # Default values
│   └── network/
│       ├── firewall.go       # Internet blocking
│       └── whitelist.go      # URL whitelist
├── tests/
│   ├── unit/
│   │   └── parser_test.go
│   └── integration/
│       └── project_test.go
├── docs/
├── benchmarks/
└── README.md
```

---

## Implementation Phases

### Phase 0: Spike / Prototyping (Week 0) ✅ COMPLETE

**Goal:** Validate core assumptions before committing to full build.

#### Day 1-2: AST Parsing Spike ✅
- [x] Set up gotreesitter with Go grammar
- [x] Parse a 500-line Go file
- [x] Extract functions, types, imports
- [x] Measure parse time (target: <10ms) — achieved: cobra avg 2ms, gin avg 0.9ms

#### Day 3-4: Embedding + Vector Search Spike
- [ ] Load CodeRankEmbed via onnxer
- [ ] Generate embeddings for 100 code chunks
- [ ] Store in chromem-go
- [ ] Query and measure latency (target: <100ms)

#### Day 5: BM25 Spike
- [ ] Index 1000 code chunks with Bleve
- [ ] Query and measure latency (target: <10ms)

#### Day 6-7: Integration Spike
- [ ] Pipeline: Parse → Chunk → Embed → Store → Query
- [ ] End-to-end latency for 1000-file project
- [ ] Identify bottlenecks

**Decision gate:** If any spike fails or latency is unacceptable, evaluate alternatives before proceeding.

**Week 0 Results:**
- AST parsing: ✅ All files under 10ms (worst case: 61KB command.go at 11-13ms)
- Heuristic chunker: ✅ Pattern matching on node type names works across all 205 gotreesitter grammars
- Incremental parsing: ✅ Cache with mtime invalidation, 2x speedup on second pass
- Test data: ✅ Cloned on-demand (cobra, gin), not committed to repo
- Multi-language: ✅ `grammars.DetectLanguage(filename)` auto-detects from extension

---

### Phase 1: Core Engine + CLI (Weeks 1-4)

**Goal:** Working CLI that indexes a single project and answers questions.

#### Week 1: Project Setup + AST Parsing ✅ COMPLETE
- [x] Initialize Go project with module structure (`github.com/yozhni/teammate`)
- [x] Build AST parser for Go files (gotreesitter v0.20.5)
- [x] Implement AST-aware chunking (heuristic pattern matching)
- [x] Add support for Python, JavaScript, TypeScript grammars
- [x] Auto-detect language from extension via `grammars.DetectLanguage()`
- [x] 205 grammars supported via heuristic — no per-language code needed
- [x] Private repo: https://github.com/yozhni/teammate

**Deliverable:** Parse Go/Python/JS/TS files into semantic chunks; auto-detect language ✅

**Week 1 Results:**
- Parse time: Go cobra avg 2ms, gin avg 0.9ms; Python/JS/TS all under 10ms
- Heuristic chunker: pattern matches `"function"`, `"class"`, `"import"`, `"var"` in node type names
- Incremental parsing: cache with mtime invalidation, 2x speedup on second pass
- Tests: 15 unit (Go/Python/JS/TS) + 2 integration (cobra, gin)
- Benchmarks: ExtractChunks 2.7µs, small file 74µs, medium file 2.1ms
- Test data: cloned on-demand, not committed to repo

#### Week 2: Indexing + Search ✅ COMPLETE
- [x] Set up Ollama embed API client (`internal/llm/embed.go`)
- [x] Integrate CodeRankEmbed via Ollama embed API (GGUF, 146MB)
- [x] Set up chromem-go for vector search (`internal/index/vectorstore.go`)
- [x] Set up Bleve for BM25 text search (`internal/index/bm25.go`)
- [x] Build hybrid search with Reciprocal Rank Fusion (`internal/index/hybrid.go`)
- [x] Build basic indexer (`internal/index/indexer.go`)
- [x] Add basic eval: 8 test queries, all pass
- [ ] Create dependency graph in SQLite

**Deliverable:** Index a project and search by natural language; quality baseline established ✅

**Week 2 Stack:**
- Embeddings: Ollama + CodeRankEmbed (no new dependencies)
- Vector search: chromem-go (pure Go, in-memory with manual save)
- BM25 search: Bleve (persistent, mature)
- Hybrid fusion: Custom Reciprocal Rank Fusion with BM25 name boost

**Week 2 Results:**
- Index cobra (19 files, 336 chunks) in 6.2s (parse + embed + store)
- Eval: 8/8 queries pass (file relevance + keyword matching)
- Search quality: doc comments in chunks, query expansion, BM25 name boost
- Config: YAML-based with `embed_timeout`, `embed_batch_size` (configurable)
- Parser: cached by extension, skips `_test.go` files

#### Week 3: CLI + Configuration (partial) ✅ COMPLETE
- [x] Implement YAML configuration (`internal/config/config.yaml`)
- [x] Decouple config from app logic (single `config.Config` struct)
- [ ] Build CLI with cobra (index, query, watch commands)
- [ ] Add project management (list, add, remove)
- [ ] Build incremental update logic
- [ ] Add git branch detection
- [ ] Implement network blocking mode

**Deliverable:** `teammate index .` and `teammate query "where is auth?"` work

#### Week 4: Polish + Eval (partial)
- [x] Add error handling and logging
- [x] Write unit tests for core components (13 unit tests)
- [x] Run full eval suite (8 test queries, all pass)
- [x] Document CLI commands (README.md)
- [x] Prepare for MCP server phase
- [x] Investigate Google OKF (Open Knowledge Format) for knowledge export
- [ ] Complete CLI with cobra

**Deliverable:** Stable, tested CLI ready for MCP integration

---

### Phase 2: MCP Server + Eval Suite (Weeks 5-6)

**Goal:** MCP server that works with Claude Code, Cursor, Codex; eval suite for quality tracking.

#### Week 5: MCP Server Core
- [ ] Set up mcp-go server
- [ ] Implement tools: query, search, index, dependencies
- [ ] Implement resources: project info, file content, dependency graph
- [ ] Implement prompts: code review, refactoring, explanation
- [ ] Add stdio transport (local mode)
- [ ] **Add eval suite: 20+ test queries with expected results**
- [ ] Evaluate OKF integration: export project knowledge as OKF bundle for cross-agent consumption

**Deliverable:** `teammate serve` works with Claude Code; eval baseline established

#### Week 6: HTTP Transport + Polish
- [ ] Add Streamable HTTP transport (remote mode)
- [ ] Add session management
- [ ] Add authentication (API key)
- [ ] Test with Cursor, Codex, and other MCP clients
- [ ] Add comprehensive error handling
- [ ] **Run eval suite, identify quality issues**

**Deliverable:** Full MCP server; quality regression detection

---

### Phase 3: LLM Integration (Weeks 7-8)

**Goal:** Query the indexed codebase using natural language with local LLM.

#### Week 7: Ollama Integration
- [ ] Build Ollama client
- [ ] Create prompt templates for code queries
- [ ] Add context assembly (relevant chunks + dependency graph)
- [ ] Implement streaming responses
- [ ] Add fallback model (qwen2.5-coder:1.5b) for low-RAM machines

**Deliverable:** `teammate query "explain the auth flow"` returns LLM-generated answer

#### Week 8: Agent Logic
- [ ] Add file path + line number references in responses
- [ ] Build verification step (check if referenced code exists)
- [ ] Add internet blocking enforcement
- [ ] **Run full eval suite, compare to baseline**

**Deliverable:** Intelligent responses with accurate code references

---

### Phase 4: VS Code Extension (Weeks 9-10)

**Goal:** VS Code extension with chat panel.

#### Week 9: Extension Core
- [ ] Create VS Code extension with chat panel
- [ ] Add CodeLens integration ("Ask about this function")
- [ ] Implement hover provider for context-aware docs
- [ ] Add real-time diagnostics

#### Week 10: Webview + Polish
- [ ] Build webview panel with React
- [ ] Add syntax highlighting for code responses
- [ ] Implement copy/paste for code snippets
- [ ] Add configuration UI

**Deliverable:** Full VS Code integration

---

### Phase 5: Multi-Project Ecosystem (Weeks 11-12)

**Goal:** Support multiple projects with cross-project dependencies.

#### Week 11: Ecosystem Manager
- [ ] Build project discovery (scan directories for projects)
- [ ] Implement cross-project dependency graph
- [ ] Add ecosystem-wide search
- [ ] Build project switching UI

#### Week 12: Library Documentation + Release Prep
- [ ] Add library doc embedding (Go stdlib, Python docs, etc.)
- [ ] Implement doc update mechanism
- [ ] Build library-aware context assembly
- [ ] Add `teammate update docs` command
- [ ] **Run final eval suite**
- [ ] Write documentation
- [ ] Prepare GitHub release

**Deliverable:** Query across multiple projects with library context; release-ready

---

### Optional: JetBrains Plugin (Future)

**Status:** Deferred. If community requests it, accept contributions.

**Rationale:**
- IntelliJ Platform SDK is complex (JVM-based)
- Requires Kotlin/Java knowledge
- Maintenance burden doubles
- VS Code covers 70%+ of developers

---

## Configuration

TeamMate uses a YAML configuration file (`config.yaml`) with sensible defaults.
All values are optional — an empty file or no file at all works out of the box.

### Config file locations (searched in order):
1. `./config.yaml` (project root)
2. `~/.teammate/config.yaml` (global default)

### Default configuration (`internal/config/config.yaml`):

```yaml
# TeamMate Configuration
# All values have sensible defaults — edit as needed.

llm:
  # Ollama embedding model name.
  # Downloaded automatically on first run (~146MB).
  # List available models: ollama list
  model: "hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0"

  # Ollama API base URL.
  # Default: "http://localhost:11434"
  #
  # Why 11434? It's the port Ollama listens on by default when you run:
  #   ollama serve
  #
  # To change the port:
  #   1. Stop Ollama
  #   2. Start with custom port:
  #        OLLAMA_HOST=0.0.0.0:9999 ollama serve
  #   3. Set this URL to match:
  #        ollama_url: "http://localhost:9999"
  #
  # To run Ollama on a remote machine:
  #   1. Start Ollama on the remote machine:
  #        OLLAMA_HOST=0.0.0.0:11434 ollama serve
  #   2. Set this URL to the remote address:
  #        ollama_url: "http://192.168.1.100:11434"
  ollama_url: "http://localhost:11434"

indexing:
  # Directories to exclude from indexing.
  exclude:
    - ".git"
    - "vendor"
    - "node_modules"
```

### How to customize:

1. Copy `internal/config/config.yaml` to your project root as `config.yaml`
2. Edit the values you want to change
3. TeamMate picks it up automatically on next run

---

## CLI Commands

```bash
# Initialize project (auto-detects stack)
teammate init

# Index a project
teammate index .

# Query the codebase
teammate query "where is the authentication logic?"
teammate query "explain the error handling flow"
teammate query "find all API endpoints"

# Watch for changes
teammate watch

# Start MCP server (stdio mode)
teammate serve

# Start MCP server (HTTP mode)
teammate serve --transport http --port 8080

# Manage projects
teammate project list
teammate project add /path/to/project
teammate project remove my-api

# Configuration
teammate config show
teammate config set network.mode offline

# Update library docs
teammate update docs

# Evaluation
teammate eval --project my-api
teammate eval --compare baseline.json
```

---

## Security Features

### Network Blocking
```toml
[network]
mode = "offline"

# Enforcement:
# - All network calls blocked at application level
# - Blocked attempts logged for transparency
# - Can be overridden per-session with --network=full
```

**Three modes:**
- `offline`: No internet access at all
- `restricted`: Only whitelisted URLs (library docs, updates)
- `full`: Unrestricted access

**Use cases:**
- Corporate environments
- Air-gapped systems
- Privacy-conscious developers
- Prevent model frustration from failed internet requests

### Data Privacy
- All indexing happens locally
- No code sent to external services
- Embeddings stored locally in chromem-go
- LLM inference via local Ollama

### Audit Logging
```bash
teammate audit --last 24h
# Shows: network attempts, queries, file accesses
```

---

## Project Stack Detection

### Auto-Detection Logic

```go
// Stack detection based on project files
func detectStacks(projectPath string) []string {
    stacks := []string{}
    
    if fileExists(filepath.Join(projectPath, "go.mod")) {
        stacks = append(stacks, "go")
    }
    if fileExists(filepath.Join(projectPath, "package.json")) {
        stacks = append(stacks, "javascript", "typescript")
    }
    if fileExists(filepath.Join(projectPath, "requirements.txt")) {
        stacks = append(stacks, "python")
    }
    if fileExists(filepath.Join(projectPath, "Cargo.toml")) {
        stacks = append(stacks, "rust")
    }
    if fileExists(filepath.Join(projectPath, "pom.xml")) {
        stacks = append(stacks, "java")
    }
    if fileExists(filepath.Join(projectPath, "go.mod")) {
        // Check for monorepo patterns
        if hasSubdirectories(projectPath, "cmd", "pkg", "internal") {
            stacks = append(stacks, "go-monorepo")
        }
    }
    
    return stacks
}
```

### Language-Specific Behavior

| Stack | Grammar | Chunking Strategy | Library Docs |
|-------|---------|-------------------|--------------|
| Go | gotreesitter-go | Functions, methods, types | stdlib, gin, echo |
| Python | gotreesitter-python | Functions, classes, modules | stdlib, fastapi, django |
| JavaScript | gotreesitter-javascript | Functions, classes, modules | node, express, react |
| TypeScript | gotreesitter-typescript | Functions, classes, interfaces | node, express, react |
| Rust | gotreesitter-rust | Functions, structs, traits | stdlib, tokio, actix |
| Java | gotreesitter-java | Classes, methods, interfaces | stdlib, spring |
| + 199 more | gotreesitter (205 total) | Heuristic pattern matching | per-project |

### Heuristic Chunker Approach

Instead of per-language chunking files, TeamMate uses a **heuristic pattern matcher** that works across all 205 gotreesitter grammars:

**How it works:**
1. `grammars.DetectLanguage(filename)` auto-detects language from file extension
2. Tree-sitter parses the file into an AST with language-specific node types
3. `classifyNodeType(nodeType)` pattern-matches on node type name substrings:
   - Contains `"function"`, `"func"`, `"method"` → function chunk
   - Contains `"class"`, `"type"`, `"struct"`, `"interface"` → type declaration chunk
   - Contains `"import"`, `"use_declaration"` → import chunk
   - Contains `"var"`, `"let"`, `"const"`, `"assignment"` → variable chunk
4. Only extracts **top-level** declarations (direct children of root node)
5. `extractName()` finds the first child with type containing `"identifier"` or `"name"`

**Why this works:** Tree-sitter grammars use consistent naming conventions for node types across languages. The heuristic approach requires zero per-language code and automatically supports any new grammar gotreesitter adds.

**API:**
```go
// Auto-detect language from filename
p := parser.New()
tree, src, lang, err := p.ParseFileAuto("foo.py")

// Explicit language
lang, _ := grammars.DetectLanguage("foo.rs")
p := parser.NewForLanguage(lang)
tree, src, err := p.ParseFile("foo.rs")
```

---

## Network Blocking Implementation

### Configuration

```toml
[network]
mode = "restricted"  # offline | restricted | full

# Only used in "restricted" mode
whitelist = [
    "docs.python.org",
    "pkg.go.dev",
    "crates.io",
    "docs.rs"
]

# Blocking behavior
block_all_by_default = true
log_blocked = true
log_file = "~/.teammate/logs/network.log"
```

### Enforcement

```go
type NetworkFirewall struct {
    mode       string
    whitelist  []string
    logBlocked bool
}

func (f *NetworkFirewall) AllowRequest(url string) bool {
    switch f.mode {
    case "offline":
        f.logBlock(url)
        return false
    case "restricted":
        allowed := f.isWhitelisted(url)
        if !allowed {
            f.logBlock(url)
        }
        return allowed
    case "full":
        return true
    default:
        return false
    }
}

func (f *NetworkFirewall) logBlock(url string) {
    if f.logBlocked {
        log.Printf("BLOCKED: %s", url)
    }
}
```

### CLI Override

```bash
# Override config for single command
teammate update docs --network=full

# Check what would be blocked
teammate audit --network --last 24h
```

---

## Evaluation Strategy

### Metrics
- **Precision@5:** How many of the top 5 results are relevant?
- **Recall:** How many relevant results were found?
- **Latency:** Query response time (target: <2s)
- **Accuracy:** Are file paths and line numbers correct?

### Eval Schedule
| Week | Action | Purpose |
|------|--------|---------|
| 0 | Define metrics + test queries | Baseline |
| 2 | Basic eval after indexing | Catch early issues |
| 5 | Full eval suite (20+ queries) | Quality baseline |
| 6 | Run eval after MCP server | Regression detection |
| 8 | Run eval after LLM integration | End-to-end quality |
| 12 | Final eval before release | Release gate |

### Test Query Examples
```json
[
  {
    "query": "Where is the authentication logic?",
    "expected_files": ["auth/login.go", "middleware/auth.go"],
    "expected_functions": ["Login", "ValidateToken"]
  },
  {
    "query": "What database is used?",
    "expected_files": ["db/postgres.go", "config/config.go"],
    "expected_keywords": ["postgres", "pgx", "database"]
  }
]
```

---

## Vector DB Fallback Strategy

| Priority | Backend | When to Use |
|----------|---------|-------------|
| 1 | chromem-go | Default (pure Go, simple) |
| 2 | LanceDB Go | If chromem-go has issues (CGO, more mature) |
| 3 | memory (in-memory) | For small projects (<10k chunks) or testing |

**Configuration:**
```toml
[vectorstore]
backend = "chromem"  # chromem | lancedb | memory
```

---

## Model Strategy

| Model | Use Case | RAM Required |
|-------|----------|--------------|
| qwen2.5-coder:7b | Primary (all tasks) | 8GB |
| qwen2.5-coder:1.5b | Fallback (low-RAM machines) | 4GB |
| qwen2.5-coder:14b | Future (complex analysis) | 12GB |

**Start with:** `qwen2.5-coder:7b` only
**Add later:** `1.5b` for fallback, `14b` for deep analysis (if needed)

---

## Design Budget ($25-50)

| Item | Cost | Tool/Source |
|------|------|-------------|
| Logo Design | $15-25 | Fiverr or Canva Pro |
| Documentation Site | $0 | Docusaurus (free) |
| Icons | $0 | Lucide Icons (free) |
| UI Components | $0 | shadcn/ui (free) |
| Color Palette | $0 | Tailwind CSS (free) |
| **Total** | **$15-25** | |

### Design Assets

**Logo Concept:**
- Simple, memorable icon
- TeamMate: two brackets `< >` forming a team/partnership
- Colors: Blue (#3B82F6) primary, Green (#10B981) secondary

**Typography:**
- Headers: Inter
- Code: JetBrains Mono

---

## Open Source Strategy

### Licensing
- **Core Agent:** Apache 2.0 (permissive, enterprise-friendly)
- **IDE Extensions:** MIT
- **Documentation:** CC-BY-4.0

### Repository Structure
```
github.com/yozhni/teammate/
├── core/                    # Go core library
├── extensions/
│   └── vscode/              # VS Code extension
├── server/                  # MCP server
├── docs/                    # Documentation site
├── benchmarks/              # Performance benchmarks
├── eval/                    # Evaluation suite
└── examples/                # Example configurations
```

### Community Building
1. **README:** Clear, concise, with quick-start guide
2. **CONTRIBUTING.md:** Guidelines for contributors
3. **Issue Templates:** Bug reports, feature requests
4. **Discussions:** GitHub Discussions for questions
5. **Blog Posts:** Technical deep-dives on architecture

---

## Risk Mitigation

| Risk | Impact | Mitigation |
|------|--------|------------|
| Small model hallucination | Medium | Include file paths + line numbers; verification step |
| Stale index after git ops | High | Git branch detection + automatic re-index |
| Large project performance | Medium | Lazy loading, pagination, streaming |
| Multi-language support | Low | Start with Go/Python/JS, add incrementally |
| Community adoption | Medium | Strong docs, MCP integration, examples |
| Go memory usage | Low | 200-400MB is acceptable for dev tool |
| chromem-go instability | Medium | Fallback to LanceDB Go or in-memory |
| Quality regression | High | Eval suite from Week 2, run on every change |

---

## Success Metrics

### Phase 0 (Week 0) ✅
- [x] All spikes pass latency targets
- [x] Decision: proceed with gotreesitter + heuristic chunker approach

### Phase 1 (Week 4)
- [x] Initialize Go project with module structure
- [x] Build AST parser for Go files
- [x] Implement AST-aware chunking (heuristic pattern matching)
- [x] Add support for Python, JavaScript, TypeScript grammars
- [x] Auto-detect language from extension
- [ ] Index 1000-file project in <30 seconds
- [ ] Query response time <2 seconds
- [ ] 80%+ accuracy on code navigation tasks
- [ ] Auto-detect project stack
- [ ] Basic eval baseline established

### Phase 2 (Week 6)
- [ ] MCP server works with Claude Code
- [ ] MCP server works with Cursor
- [ ] stdio and HTTP transports functional
- [ ] Full eval suite (20+ queries) passing

### Phase 3 (Week 8)
- [ ] LLM responses include accurate file references
- [ ] No hallucinated functions/types
- [ ] Works offline with no internet
- [ ] Fallback model works on low-RAM machines

### Phase 4 (Week 10)
- [ ] VS Code extension published
- [ ] Cross-platform (macOS, Linux, Windows)

### Phase 5 (Week 12)
- [ ] Support 5+ projects simultaneously
- [ ] Cross-project dependency tracking
- [ ] Library documentation embedded
- [ ] Final eval suite passing
- [ ] Documentation complete

---

## Next Steps

1. **Week 0:** ✅ AST parsing spike complete
2. **Week 1:** ✅ Multi-language parser complete (heuristic chunker, 205 grammars, Go/Python/JS/TS)
3. **Week 2 (now):** Embedding + Vector Search Spike (CodeRankEmbed via onnxer, chromem-go)
4. **Week 3:** BM25 Spike (Bleve), Integration Spike (full pipeline)
5. **Week 4:** CLI + configuration + network blocking
6. **Week 5:** Polish + eval + prepare for MCP

---

*Last Updated: June 27, 2026*
*Author: TeamMate Team*
