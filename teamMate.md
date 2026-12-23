# TeamMate - Implementation Plan (v2)

> Local-First Autonomous Code Companion

## Executive Summary

TeamMate is an open-source, local-first code companion that understands your project's architecture and provides intelligent assistance without sending code to the cloud. Built in **Go**, it uses AST-based code analysis, hybrid search (vector + BM25), and small local LLMs via Ollama to deliver fast, private, and project-aware coding assistance.

**Key Principles:**

- 100% local-first (no cloud dependency)
- Privacy-focused (code never leaves your machine)
- Multi-project ecosystem support (5-10 projects)
- Multi-repository workspaces — collect and query across several repos (Phase 7.1)
- Incremental updates (no full re-indexing)
- Cross-platform (macOS, Linux, Windows)
- Internet blocking mode for air-gapped environments

**Current focus (December 23, 2026):** C1–C22 are delivered and merged into
`main` (current `4e8f787`); Week 12 (extension core, diagnostics, one-command
install and the real-repository E2E workflow) is delivered. C19 (agent session
history) is measured and merged: multi-turn follow-ups 7/30 and 6/30 before,
28/30 and 28/30 after, single-turn 30/30 unchanged. C20 (reference following
and unknown-symbol honesty) is delivered in `7cd77ba`. C21 (agent feature
delivery) is delivered in `bafdaac`, merged to `main` at `9385f9d`, with pooled
feature batches 60/60 and report `docs/C21_change_result.md`. C22 (JS/TS
reference coverage and the E2E blockers) is delivered in `e42c445` and merged
to `main` at `f6eb6cd`; CI Test and E2E are green on `main` (E2E run
`51214183520`). The E2E is nightly-only and always cold, with cache reuse tested
separately. The blocked E2E questions are no longer red: the AIFinder negative
(`unknown-symbol`) and cypress questions pass in the latest E2E; C23 was covered
inside the C22 closeout (no separate report or 30-run batch). Week 13 is now
the webview + polish work plus the planned Week 12 caveat closures below.
Week 14 is scheduled for open-items cleanup across earlier phases; Week 15 is
multi-project/release including VSIX signing and marketplace publishing.
The Week 11.7 hardening (size caps, joined close errors, startup trace, agent
model) is recovered and merged in `b4be6f5`; the temporary branch is gone. C14
was tried and rejected.
See [Agent Hardening Track](#agent-hardening-track-c1c17).

---

## Repository

- **URL:** https://github.com/yozhni/teammate (private)
- **Module:** `github.com/yozhni/teammate`
- **Language:** Go 1.26
- **Key dependency:** gotreesitter v0.20.5 (205 embedded grammars)

## Current Status (December 23, 2026)

| Phase | Status | Notes |
|-------|--------|-------|
| Phase 0: Spike | ✅ Complete | AST parsing, heuristic chunker, incremental cache |
| Phase 1: Parser | ✅ Complete | Go/Python/JS/TS, 205 grammars via heuristic |
| Phase 2: Indexing | ✅ Complete | Ollama + CodeRankEmbed, chromem-go + Bleve, hybrid search, graph |
| Phase 3: CLI | ✅ Complete | Cobra CLI with all commands (index, search, graph, status, watch, backups, restore) |
| Phase 3.3: SOLID | ✅ Complete | Interface Segregation, Dependency Inversion, Single Responsibility |
| Phase 3.5: Eval Suite | ✅ Complete | 9 test functions, shared indexers, minSimilarity threshold, verified assertions |
| Phase 3.6: MCP Server Core | ✅ Complete | HTTP transport, session management, MCP protocol compatibility, 25 eval queries |
| Phase 4: Docs Collection | ✅ Complete | 7 collectors, `collect_docs: true`, doc chunks indexed alongside code |
| Phase 5: LLM | ✅ Weeks 8–11 delivered; 11.7 recovered and merged (`b4be6f5`) | Router, ContextBuilder, `teammate query`, agent, staleness detection, eval suite, sessions, tokenizer, fallback, flexible providers (local Ollama / hosted OpenAI-compatible) |
| Agent hardening (C1–C18) | ✅ C18 delivered and merged | C1–C17 delivered, re-measured 56/60; C18 `find_definition` measured 60/60 vs 54/60 and q4 6/6 vs 2/6 on a fresh baseline; see [Agent Hardening Track](#agent-hardening-track-c1c17) |
| Phase 6: VS Code | 🟡 Week 12 complete; Week 13 in progress | Week 12 extension core delivered 2026-12-02: MCP stdio + CLI chat, CodeLens, hover, index diagnostics + working “Index Now”. Week 13 has C20/C21/C22 delivered; webview, polish and the Week 12 caveat closures below are pending |
| Agent session history C19 | ✅ Complete and merged (`be34ae6`) | History reaches `Run`; `trimHistory` keeps the newest pairs. Follow-ups 28/30 in both batches vs 7/30 and 6/30; single-turn 30/30 unchanged. Report: `docs/C19_change_result.md` |
| Agent reliability C20 | ✅ Delivered in `7cd77ba` (Week 13) | Reference following + exact-definition honesty. `NodeReference` keeps call sites out of definitions; a full index rebuilds the graph; one shared reference query serves agent/MCP/CLI; definition output is exact-first with `NO EXACT DEFINITION` on a true miss. Final batches 29/30 and 28/30, C19 single 30/30, C19 multi 30/30; all gates pass. The E2E blockers from its baseline (`unknown-symbol`, cypress `unknown-page`/`login-step-definition`) were cleared by C22; latest `main` E2E `51214183520` is green. Plan below |
| JS/TS reference coverage C22 | ✅ Delivered in `e42c445`, merged at `f6eb6cd` | JS/TS class methods and member calls indexed; shared reference/definition fixes; AIFinder and cypress E2E green in `51056855616` and again on `main` in `51214183520`; CI Test `51225732609` on `main` green. Report: `docs/C22_change_result.md` |
| Python negative definitions C23 | ✅ Green via C22 closeout; no separate report | AIFinder `unknown-symbol` (`parse_invoice_pdf`) passes in latest `main` E2E `51214183520`; `TestFormatDefinitionResult_NoCandidatesOnTrueMiss` covers the Python near-name case. No standalone C23 report or 30-run batch was produced; closeout tracking item is in Week 13 |
| Phase 6.5: Agent feature delivery | ✅ Delivered in `bafdaac` (C21), merged at `9385f9d` | Requirement → visible tests + plan → worktree → multi-file edits → restricted test loop (optional Docker sandbox) → report → commit/push per config. `agent.edits: ask` by default; a failing suite, unsafe write or isolation failure is a failure. O1–O10 and all review items closed; feature batches 30/30 + 30/30, pooled 60/60, report `docs/C21_change_result.md`. Open follow-ups: C19/C20 Q&A read-only batch not re-measured; drafted Go test text still model-authored (harness-rendered tests proposed) |
| Phase 7: Multi-Project | 🔲 Not started | Includes VSIX signing and marketplace publishing in Week 15 |
| Phase 8: MCP Server Polish | 🔲 Not started | Comprehensive error handling, auth layer (API key) |
| Phase 9: Test Coverage | 🔲 Not started | `docs` 40.8% → 60%+, `graph` 54.4% → 70%+ (last phase) |

## Document Map

`teamMate.md` is the single source of truth for plan, status and decisions. Other
documents support it; they are not parallel plans.

| Document | Role |
|---|---|
| `teamMate.md` (this file) | Plan, current status, decisions, roadmap, change index |
| `tester.md` | Delivery protocol every change follows: measurement, 30-run batches, noise band, report, benchmarks |
| `AGENTS.md` | Rules for agents working in this repo (code, git, install, workflow) |
| `README.md` | User-facing install and usage guide |
| `BENCHMARK.md` | Running result log of parser benchmarks; one dated entry per run, never rewritten |
| `docs/agent-change-log.md` | Detailed chronological evidence for C1–C17: batches, audits, decisions |
| `docs/C*_change_result.md` | Per-change reports for the last three delivered commits (`tester.md` §8) |
| `docs/archive/` | Reports for earlier delivered changes (C1–C8) and retired background docs: Week 0 spike timings, the superseded measurement protocol, the C2–C16 ownership review |
| `docs/C3_prototype_result.md`, `docs/measurement-repair-result.md`, `docs/post-C17_remeasure_result.md`, `docs/C14_change_result.md` | Supporting evidence for specific investigations and the rejected C14 change |
| `configs/prompts/*.md` | Runtime prompt templates, not documentation |

## Agent Hardening Track (C1–C17)

Between 2026-11-17 and 2026-11-22 the agent pipeline was hardened one change at a
time under `tester.md`. Each accepted change ran as two 30-run batches (10 fixed
questions × 3 runs) on `qwen2.5:3b` via Ollama on an M1 (Q4_K_M, 100 % GPU),
corpus `$T/project2`. A change is accepted only when it removes a failure class
or adds a correctness/robustness guard without moving `answer-correct` outside
the ±3–4 run noise band.

### Delivered

| ID | Change | Commit | Measured result |
|---|---|---|---|
| C1 | Print the agent answer (`printQueryResult`) | `7a37ee8` | Blank answer fixed; isolated 30-run check 17/30 strict, 0 empty |
| C2 | Debug trace (`TEAMMATE_DEBUG=1`) | `3845265` | Diagnostic only; used for every later audit, no answer effect |
| C3 | Tool timing in the trace | `45d56f4` | Attribution only: tools 0.32 % of wall time, steps 98.4 % |
| C4 | Balanced-JSON tool-call parser | `e8d731f` | Panics 3 → 0, dropped calls 7 → 0, `parse args` errors 19 → 0 (batch predates the corpus repair; parser metrics are the durable evidence) |
| C6 | A tool call wins over `<answer>` in the same reply | `fe21fdd` | 52/60 = baseline; kept as a correctness rule, branch correct 3/3 when fired |
| C8 | Project root for the path tools | `fe21fdd` | 57/60 vs 52/60; absolute-path rejections 6 → 0, steps 2.58 → 2.40 |
| C12 | No unparsed call escapes as the answer | `2315cb8` | 58/60 vs 57/60; guard fired 0×, proof is the exact replay + scripted loop |
| C15 | Invented paths: near-match hint, stop after 3 failed reads | `7ae1a5d` | 55/60 vs 58/60 (p = 0.44, noise); did not fire in the batch; fixture proves loop → bounded error |
| C17 | Reject unknown tool arguments | `3596c9f` | 58/60 vs 55/60 (p = 0.44); 0 unknown args in the batch; fixture proves rejection → corrected call |
| Re-measure | No code change, delivered tree | `3596c9f` | 56/60, 56/60 clean, 2 wrong, 2 errors; q4 3/6; inside the C17 band (p = 0.68) |

### Not delivered, diagnostic, or conditional

| ID | Change | Decision |
|---|---|---|
| C5 | Reminder for prose replies without a call | Dropped: would retry 24/60 runs, 22 of them already correct |
| C7 | Empty reply after retries → error | Kept in the tree; no EMPTY verdicts observed, not isolated |
| C9 | `[startup]` timing lines | Kept as a diagnostic |
| C10 | 3B default for the agent | Kept; made the tested setup the default, no behaviour delta |
| C11 | Out-of-repo test configs (`$T/teammate.yaml`, `$T/teammate-3b.yaml`) | Test infrastructure, not product code |
| C13 | Terminal prose fallback becomes an error | Dropped as written: 35 of 39 call-less endings were correct answers |
| C14 | Wrong `Command` struct answer | **Rejected (2026-11-23):** the declaration boost ranks the benchmark wording correctly (top-1 `Command`), but no search query in the 60-run batch matched its trigger (`defines/defined` + symbol), so it fired 0 times. The agent searches `"Command"`, whose top-8 is documentation and is unchanged. 55/60 vs 56/60 and q4 2/6 vs 3/6 are noise. Report: `docs/C14_change_result.md` |
| C16 | Reproduce `q5-r1` before fixing it | Dropped: never reproduced |
| C18 | q4: agent had no way to ask the graph for a declaration | **Delivered 2026-11-25 as `1bd5e86`, merged to `main` 2026-12-01:** `find_definition` tool (graph exact-name + search fallback, shared MCP formatters) and one prompt rule. Fresh baseline 54/60, q4 2/6; candidate **60/60, q4 6/6**; tool fired **60/60**, gate 6/6 fired and 6/6 correct; 0 wrong vs 5, 0 errors vs 1 ENV. Run 1 (artifacts lost to a reset) agreed: 59/60 vs 54/60, q4 6/6 vs 3/6. Merged from `c18` (based on `a70db8a`) into `main`. Report: `docs/C18_change_result.md` |

**Current result (re-measure of `3596c9f`, 2026-11-23):** **56/60
answer-correct, 56/60 clean, 2 wrong, 2 errors**; q4 **3/6**, q1 5/6, every
other question 6/6. The delta from the C17 batch's 58/60 is inside the ±3–4
band (Fisher p = 0.68). Both errors are the C15 guard stopping on invented paths;
both wrong answers are the C13 prose-acceptance class (8 call-less endings, 6
correct, 2 wrong). Every post-C8 delta is still inside the noise band (C12
p = 1.00, C15 p = 0.44, C17 p = 0.44), so the track's value is the removal of
whole failure classes — blank answers, parser panics, absolute-path loops,
raw-call leaks, unbounded invented-path retries — each proven by a replay or
fixture when a batch did not exercise it. A q4-only 30-run follow-up gave
**18/30** (21/36 cumulative, 58 %), so q4 is not a one-run artifact. Details:
`docs/post-C17_remeasure_result.md`.

**C14 — rejected, not delivered.** The declaration boost does rank the benchmark
question correctly, but it never fired: no executed search query in the 60-run
batch contained `defines`/`defined` or a backticked symbol. The agent's q4
searches are `"Command"` (4), `"struct Command"`, `"Command struct definition"`
and `"import cobra"`; none matches the trigger. With `"Command"` the top-8 is
README and `site/content/user_guide.md`, and the declaration is below rank 20 —
in both binaries. The batch therefore measured the baseline path:
55/60 vs 56/60, q4 2/6 vs 3/6, all inside noise. The evidence points to query
formulation (search the declaration form or use the symbol/graph route), not to
the ranker. Details: `docs/C14_change_result.md`.

**C18 — delivered as `1bd5e86` and merged to `main` on 2026-12-01.** Option A for the q4 class: the agent
now has a `find_definition` tool that looks a symbol up by exact name in the
code graph and returns `Command [type] command.go:50-260` as the first line,
with a 5-result search fallback for symbols the graph does not model. One prompt
rule routes definition questions to it, and the tool is listed first. On a
fresh `a70db8a` baseline over the restored cobra corpus: **60/60 vs 54/60**, q4
**6/6 vs 2/6**, 0 wrong vs 5, 0 errors vs 1 ENV, and the tool fired in **60/60**
candidate runs (6/6 in the pre-registered gate). Mean wall time fell from
29.4–33.2 s to 17.9–20.8 s. An earlier run before an environment reset gave
59/60 vs 54/60 and q4 6/6 vs 3/6, same direction. Code is merged from branch
`c18` (based on `a70db8a`) into `main`. Details:
`docs/C18_change_result.md`.

**Next:** Phase 6 Week 13 (webview + polish + Week 12 caveat closures). Week 12
is complete through Day 6; C20/C21/C22 are delivered; C23 is green via C22
closeout. The plan and decisions are in [Phase 6](#phase-6-vs-code-extension-weeks-12-13) and the Week 13 checklist below.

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
| Runtime | Ollama (llama.cpp runner) | Easy setup, local-first, 100 % GPU on Apple Silicon; hosted OpenAI-compatible providers also supported |
| Chat Model | qwen2.5-coder:7b | Default `llm.chat_model` for single-turn queries |
| Agent Model | qwen2.5:3b | Default `llm.agent_model`; faster multi-step loop on 8 GB M1 |
| Fallback Model | qwen2.5-coder:1.5b | Opt-in `llm.fallback` for low-RAM machines |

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
├── Makefile                   # Build + test commands
├── README.md
├── teamMate.md                # This file
├── llms.txt                   # Agent-readable project summary
├── cmd/
│   ├── spike/                 # AST parsing spike (working prototype)
│   │   └── main.go
│   └── teammate/              # Main CLI binary
│       ├── main.go            # Entry point with signal handling
│       ├── root.go            # Root command, --config flag
│       ├── index.go           # teammate index [path]
│       ├── search.go          # teammate search <query> [path]
│       ├── graph.go           # teammate graph <func> [path]
│       ├── status.go          # teammate status [path]
│       ├── watch.go           # teammate watch [path]
│       ├── backups.go         # teammate backups
│       └── restore.go         # teammate restore [timestamp]
├── internal/
│   ├── parser/
│   │   ├── treesitter.go      # Multi-language parser (gotreesitter)
│   │   ├── chunker.go         # Heuristic-based AST chunking
│   │   ├── cache.go           # Tree cache with LRU eviction
│   │   ├── config.go          # Parser config (thresholds)
│   │   └── references.go      # Reference extraction (calls, imports, types)
│   ├── index/
│   │   ├── indexer.go         # Main indexer pipeline
│   │   ├── vectorstore.go     # chromem-go wrapper
│   │   ├── bm25.go            # Bleve BM25 index (persisted)
│   │   ├── hybrid.go          # Hybrid search (RRF + name boost)
│   │   ├── backup.go          # Backup/restore manager (delta detection)
│   │   ├── filecopier.go      # File copy utilities (50MB guard)
│   │   ├── validator.go       # SQLite validation
│   │   └── manifest.go        # Backup manifest tracking
│   ├── graph/
│   │   ├── store.go           # SQLite graph storage (WAL mode)
│   │   ├── builder.go         # Graph construction from chunks/refs
│   │   └── query.go           # Graph query API
│   ├── watcher/
│   │   ├── watcher.go         # fsnotify watcher with debounce
│   │   └── watcher_test.go    # Watcher tests
│   ├── llm/
│   │   ├── ollama.go            # OllamaClient interface
│   │   ├── ollama_custom.go     # Custom HTTP client (default)
│   │   ├── ollama_sdk.go        # Official SDK client (opt-in via build tag)
│   │   └── prompts.go           # Prompt templates
│   └── config/
│       ├── config.go          # Config struct (YAML)
│       ├── config.yaml        # Default config (documented)
│       └── config_test.go     # Config tests
├── tests/
│   ├── cli/
│   │   └── cli_test.go        # CLI integration tests
│   ├── testhelper/
│   │   ├── ollama.go          # Ollama lifecycle management
│   │   ├── cli.go             # CLI test utilities
│   │   └── repo.go            # Test repo cloning/caching
│   ├── unit/
│   │   └── parser_test.go     # Parser unit tests
│   ├── integration/
│   │   └── project_test.go    # Real project tests (cobra, gin)
│   └── eval/
│       └── eval_test.go       # Eval queries (9 test functions, shared indexers)
└── config.yaml                # User config (optional)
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
- AST spike metrics: 8 KB file 3.9 ms, small file 80 µs, extract 8 ns, ~2.8 MB per parse — all under the <10 ms target
- Heuristic chunker: ✅ Pattern matching on node type names works across all 205 gotreesitter grammars
- Incremental parsing: ✅ Cache with mtime invalidation, 2x speedup on second pass
- Test data: ✅ Cloned on-demand (cobra, gin), not committed to repo
- Multi-language: ✅ `grammars.DetectLanguage(filename)` auto-detects from extension

---

### Phase 1: Core Engine + CLI (Weeks 1-4) ✅ COMPLETE

**Goal:** Working CLI that indexes a single project and answers questions. ✅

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
- Tests: 7 packages, all passing (graph, index, llm, parser, eval, integration, unit)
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
- [x] Create dependency graph in SQLite (`internal/graph/`)
- [x] Add quality tests for graph, builder, query, references (18 new tests)

**Deliverable:** Index a project and search by natural language; quality baseline established ✅

**Week 2 Stack:**
- Embeddings: Ollama + CodeRankEmbed (no new dependencies)
- Vector search: chromem-go (pure Go, in-memory with manual save)
- BM25 search: Bleve (persistent, mature)
- Hybrid fusion: Custom Reciprocal Rank Fusion with BM25 name boost
- Dependency graph: SQLite with nodes, edges, packages tables

**Week 2 Results:**
- Index cobra (19 files, 336 chunks) in 6.2s (parse + embed + store)
- Eval: 8/8 queries pass (file relevance + keyword matching)
- Search quality: doc comments in chunks, query expansion, BM25 name boost
- Config: YAML-based with `embed_timeout`, `embed_batch_size` (configurable)
- Parser: cached by extension, skips `_test.go` files
- Dependency graph: tracks function calls, type references, imports (internal + external)
- Graph queries: FindCallers, FindCallees, FindImplementations, SearchNodes
- Quality tests: 18 new tests validating data correctness (store, builder, query, references)

#### Week 3: CLI + Configuration ✅ COMPLETE
- [x] Implement YAML configuration (`internal/config/config.yaml`)
- [x] Decouple config from app logic (single `config.Config` struct)
- [x] Build CLI with cobra (index, search, graph, status, watch, backups, restore)
- [x] Add fsnotify watcher with debounce for incremental updates
- [x] Build backup system with delta detection, atomic restore, manifest tracking
- [x] Enable SQLite WAL mode for crash safety
- [x] Extract FileCopier and SQLiteValidator for testability
- [x] Add BackupService interface for dependency inversion
- [x] Make max_backups and rrf_k configurable in config.yaml
- [x] Cross-platform PATH instructions in README
- [x] CLI tests with testhelper utilities

**Deliverable:** Full CLI working: `teammate index .`, `teammate search "auth"`, `teammate graph Login`, `teammate status`, `teammate watch`, `teammate backups`, `teammate restore` ✅

**Week 3 Results:**
- CLI: 9 commands (root, index, search, graph, status, watch, backups, restore, help)
- Config: Decoupled with defaults from embedded config.yaml
- Backup: Delta detection, atomic restore, manifest.json per backup
- BM25: Persisted index (was in-memory), Save() no-op, Close() added
- SQLite: WAL mode enabled, checkpoint on open
- Tests: 14 modified files, all pass `go test -short ./...`
- README: Cross-platform PATH instructions, updated CLI commands table

#### Week 4: Polish + Eval ✅ COMPLETE
- [x] Add error handling and logging
- [x] Write unit tests for core components (13 unit tests)
- [x] Add quality tests for graph data correctness (18 new tests)
- [x] Run full eval suite (8 test queries, all pass)
- [x] Document CLI commands (README.md)
- [x] Prepare for MCP server phase
- [x] Investigate Google OKF (Open Knowledge Format) for knowledge export
- [x] Backup system hardening (delta detection, atomic restore, manifest)
- [x] Config decoupling (constants, all defaults documented)
- [x] SQLite WAL mode for crash safety
- [x] CLI tests with testhelper utilities

**Deliverable:** Stable, tested CLI ready for MCP integration ✅

---

### Phase 2: Documentation Collection (Week 5)

**Goal:** Collect data from all project documentation — Markdown, diagrams, API specs, config files, database schemas, dependencies, and tests.

#### Week 5: Documentation Collection ✅ COMPLETE
- [x] Design extensible `DataCollector` interface + registry (`internal/docs/collector.go`, `internal/docs/registry.go`)
- [x] Add shared types: `DocChunk` (`internal/docs/types.go`)
- [x] Implement `MarkdownCollector` — headings, code blocks, function/type refs (`internal/docs/markdown.go`)
- [x] Implement `MermaidCollector` — diagram definitions (`internal/docs/mermaid.go`)
- [x] Implement `OpenAPICollector` — endpoints, schemas (`internal/docs/openapi.go`)
- [x] Implement `DockerfileCollector` — services, steps (`internal/docs/dockerfile.go`)
- [x] Implement `SQLCollector` — table schemas, migrations (`internal/docs/sql.go`)
- [x] Implement `DependencyCollector` — package info (`internal/docs/deps.go`)
- [x] Implement `TestCollector` — test → source mapping (`internal/docs/testcollector.go`)
- [x] Add `collect_docs: true` config option (`internal/config/config.yaml`, `internal/config/config.go`)
- [x] Integrate doc collection with indexer pipeline (`internal/index/indexer.go`)
- [x] Store doc chunks in vector + BM25 stores (typed via `chunk_type` prefix)
- [x] Add collector tests (`internal/docs/collector_test.go`)
- [x] Update README with `collect_docs` config option
- [x] Add `collect_docs` dual test coverage (enabled + disabled paths)
- [x] Fix BM25 corrupt index recovery (auto-recreate on metadata missing)

**Deliverable:** `teammate index` collects code + docs; `teammate search` returns both ✅

**Week 5 Design:**

**DataCollector Interface (extensible, self-registration):**
```go
type DataCollector interface {
    Name() string
    Extensions() []string
    Collect(path string, content []byte) ([]DocChunk, error)
}

// Self-registration via init()
func init() { Register(&MarkdownCollector{}) }
```

**DocChunk (compatible with existing pipeline):**
```go
type DocChunk struct {
    Source    string            // file path relative to root
    ChunkType string            // "doc_markdown", "doc_diagram", "doc_api", etc.
    Name      string            // section/endpoint/table name
    Content   string            // extracted text for embedding
    LineStart int
    LineEnd   int
    Metadata  map[string]string
}
```

**Storage: Shared stores, typed chunks**
- Code chunks: `chunk_type = "function"`, `"type"`, etc.
- Doc chunks: `chunk_type = "doc_markdown"`, `"doc_diagram"`, etc.
- Query can filter by type if needed

**Config:**
```yaml
indexing:
  collect_docs: true   # Index all documentation (Markdown, diagrams, API specs, etc.)
```

---

### Phase 3: MCP Server + Eval Suite (Weeks 6-7) — ✅ COMPLETE

**Goal:** MCP server that works with Claude Code, Cursor, Codex; eval suite for quality tracking.

#### SOLID Refactoring (Phase 3.1-3.2)

##### Phase 3.1: Interface Segregation ✅ COMPLETE
- [x] Split `BM25Index` → `BM25Querier` (read-only) + `BM25Store` (full)
- [x] Split `VectorStore` → `VectorQuerier` (read-only) + `VectorStore` (full)
- [x] `HybridSearcher` depends on minimal querier interfaces
- [x] Fixed `Save`/`Load` to return `error` not concrete type
- [x] Consistent field naming (`vectorQuerier`, `bm25Querier`)
- [x] Simplified mocks in `hybrid_test.go`

##### Phase 3.2: Dependency Inversion ✅ COMPLETE
- [x] Added `IndexSearcher` interface (`Search` + `GraphQuery`) in `internal/mcp/ready.go`
- [x] `ReadyIndexer` depends on `IndexSearcher` not `*index.Indexer`
- [x] Parser injected via `CreateMCPServer(readyIdx, p, maxFileSize, policy)` and `handleGetStructure(readyIdx, p)`
- [x] All tests pass, lint clean

##### Phase 3.3: Single Responsibility — COMPLETE
- [x] Extract `FileCollector` (reused in indexer + watcher)
- [x] Extract `DocCollector` (single filesystem walk)
- [x] Extract `DeltaDetector` (testable delta detection)
- [x] `componentDelta` as single source of truth
- [x] Benchmarks for backup cycle

#### Phase 9: Test Coverage — PLANNED

**Goal:** Increase test coverage from current baseline to 60%+ for `docs` and 70%+ for `graph`.

##### 3.4.1 `docs` package (40.8% → 60%+)

**`deps.go` (6 functions)**

| Function | Test Name | Input | Expected |
|----------|-----------|-------|----------|
| `collectPackageJSON` | `AllFields` | `{"name":"myapp","version":"1.2.3","dependencies":{"react":"^18.0.0"},"devDependencies":{"jest":"^29.0.0"}}` | 3 chunks: package + 1 dep + 1 devDep |
| `collectPackageJSON` | `NoName` | `{"dependencies":{"lodash":"^4.17.0"}}` | 1 chunk: only dep, no package |
| `collectPackageJSON` | `InvalidJSON` | `this is not json` | 0 chunks |
| `collectPomXML` | `WithProjectAndDeps` | `<project><groupId>com.example</groupId><artifactId>myapp</artifactId><version>1.0</version><dependencies><dependency><groupId>org.springframework</groupId><artifactId>spring-core</artifactId><version>5.3.0</version></dependency></dependencies></project>` | 2 chunks: project + dep |
| `collectPomXML` | `ProjectOnly` | `<project><groupId>org.lib</groupId><artifactId>core</artifactId><version>2.0</version></project>` | 1 chunk: project only |
| `collectPomXML` | `MissingGroupId` | `<project><artifactId>orphan</artifactId><version>1.0</version></project>` | 0 chunks |
| `collectCargo` | `Full` | `[package]\nname = "myapp"\nversion = "0.1.0"\n\n[dependencies]\nserde = "1.0"\ntokio = { version = "1.0" }` | 3 chunks: package + 2 deps |
| `collectCargo` | `PackageOnly` | `[package]\nname = "lib"\nversion = "1.0"` | 1 chunk: package only |
| `collectCargo` | `Empty` | `""` | 0 chunks |
| `parseCargoPackageField` | `Name` | `("name = \"myapp\"", "", "")` | `("myapp", "")` |
| `parseCargoPackageField` | `Version` | `("version = \"0.1.0\"", "myapp", "")` | `("myapp", "0.1.0")` |
| `parseCargoPackageField` | `UnknownField` | `("edition = \"2021\"", "myapp", "0.1.0")` | `("myapp", "0.1.0")` unchanged |
| `parseCargoDepLine` | `Simple` | `("Cargo.toml", "serde = \"1.0\"", 5)` | 1 chunk: Name="serde", version="1.0" |
| `parseCargoDepLine` | `ComplexTable` | `("Cargo.toml", "tokio = { version = \"1.0\" }", 7)` | 0 chunks (regex requires quoted value) |
| `parseCargoDepLine` | `NoMatch` | `("Cargo.toml", "[dev-dependencies]", 10)` | 0 chunks |
| `extractMavenFields` | `Standard` | `<groupId>com.example</groupId><artifactId>myapp</artifactId><version>1.0</version>` | `{"groupId":"com.example","artifactId":"myapp","version":"1.0"}` |
| `extractMavenFields` | `Empty` | `""` | `{}` |
| `extractMavenFields` | `DuplicateTags` | `<scope>test</scope><scope>compile</scope>` | `{"scope":"compile"}` last wins |

**`sql.go` (9 functions)**

| Function | Test Name | Input | Expected |
|----------|-----------|-------|----------|
| `findClosingParen` | `SingleLine` | `["CREATE TABLE t (id INT);"]`, startLine=1 | 1 |
| `findClosingParen` | `MultiLine` | `["CREATE TABLE t (", "  id INT,", "  name TEXT", ");"]`, startLine=1 | 4 |
| `findClosingParen` | `Nested` | `["CREATE TABLE t (", "  id INT CHECK (x > 0),", ");"]`, startLine=1 | 3 |
| `extractRegexColumns` | `Standard` | `["  id INTEGER PRIMARY KEY", "  name TEXT"]`, keywords excludes PRIMARY/KEY | `["id: INTEGER", "name: TEXT"]` |
| `extractRegexColumns` | `KeywordFiltering` | `["  PRIMARY KEY", "  id INT"]` | `["id: INT"]` only |
| `extractRegexColumns` | `NoMatch` | `["-- comment", ""]` | `[]` |
| `collectSQLForeignKeys` | `Single` | `"FOREIGN KEY (user_id) REFERENCES users(id)"` | 1 chunk: Name="user_id -> users.id" |
| `collectSQLForeignKeys` | `Multiple` | `"FOREIGN KEY (a) REFERENCES t1(x)\nFOREIGN KEY (b) REFERENCES t2(y)"` | 2 chunks |
| `collectSQLForeignKeys` | `None` | `"CREATE TABLE t (id INT);"` | 0 chunks |
| `collectSQLCreateTables` | `Single` | `"CREATE TABLE t (id INT, name TEXT);\n"` | 1 chunk: Name="t", columns="id: INT, name: TEXT" |
| `collectSQLCreateTables` | `Multiple` | Two CREATE TABLE statements | 2 chunks |
| `collectSQLCreateTables` | `KeywordsFiltered` | `"CREATE TABLE t (PRIMARY KEY, id INT, FOREIGN KEY, name TEXT);\n"` | 1 chunk: columns exclude PRIMARY KEY, FOREIGN KEY |
| `collectSQLRegex` | `TablesAndFK` | `"CREATE TABLE users (...);\nCREATE TABLE posts (...FOREIGN KEY...);\n"` | 3 chunks: 2 tables + 1 FK |
| `collectSQLRegex` | `TablesOnly` | `"CREATE TABLE items (id INT, name TEXT);\n"` | 1 chunk |
| `collectSQLRegex` | `IfNotExists` | `"CREATE TABLE IF NOT EXISTS logs (id INT, msg TEXT);\n"` | 1 chunk |
| `collectPrisma` | `SingleModel` | `"model User {\n  id    Int    @id\n  name  String\n}\n"` | 1 chunk: Name="User", schema_type=prisma_model |
| `collectPrisma` | `MultipleModels` | Two model blocks | 2 chunks |
| `collectPrisma` | `NoModels` | `"// just a comment\ndb = postgresql\n"` | 0 chunks |
| `extractColumns` | `Integration` | `CREATE TABLE t (id INTEGER, name TEXT);` via tree-sitter | `["id: INTEGER", "name: TEXT"]` |
| `extractColumns` | `Empty` | `CREATE TABLE t ();` | `[]` |
| `extractColumnInfo` | `Standard` | `id INTEGER NOT NULL` via tree-sitter | `("id", "INTEGER")` |
| `extractColumnInfo` | `NameOnly` | Node with identifier but no type child | `("id", "")` |
| `extractAlterTable` | `AddColumn` | `ALTER TABLE users ADD COLUMN age INT;` via tree-sitter | chunk: Name="ALTER users", schema_type=alter_table |
| `extractAlterTable` | `NoTable` | Malformed ALTER with no table reference | `nil` |

**`openapi.go` (6 functions)**

| Function | Test Name | Input | Expected |
|----------|-----------|-------|----------|
| `extractJSONEndpoints` | `MultipleMethods` | `{"paths":{"/api":{"get":{},"post":{},"delete":{}}}}` | 3 chunks: GET, POST, DELETE |
| `extractJSONEndpoints` | `SkipsNonHTTP` | `{"paths":{"/api":{"get":{},"parameters":{}}}}` | 1 chunk (only GET) |
| `extractJSONEndpoints` | `NoPaths` | `{}` | 0 chunks |
| `extractJSONSchemas` | `Components` | `{"components":{"schemas":{"User":{},"Order":{}}}}` | 2 chunks |
| `extractJSONSchemas` | `Definitions` | `{"definitions":{"schemas":{"Pet":{}}}}` | 1 chunk |
| `extractJSONSchemas` | `Neither` | `{}` | 0 chunks |
| `collectOpenAPIJSON` | `Full` | `{"paths":{"/users":{"get":{},"post":{}}},"components":{"schemas":{"User":{}}}}` | 3 chunks |
| `collectOpenAPIJSON` | `EndpointsOnly` | `{"paths":{"/items":{"get":{}}}}` | 1 chunk |
| `collectOpenAPIJSON` | `InvalidJSON` | `{invalid json` | 0 chunks |
| `collectGraphQL` | `SingleType` | `"type User {\n  id: ID!\n  name: String\n}\n"` | 1 chunk: Name="User", api_type=graphql_type |
| `collectGraphQL` | `MultipleTypes` | Two type blocks | 2 chunks |
| `collectGraphQL` | `CommentsSkipped` | `"type User {\n  # comment\n  id: ID!\n}\n"` | 1 chunk: Content="id: ID!" (no comment) |
| `parseGraphQLTypeBlock` | `Standard` | `["type User {", "  id: ID!", "  name: String", "}"]`, startIdx=1 | `(4, ["id: ID!", "name: String"])` |
| `parseGraphQLTypeBlock` | `EmptyBlock` | `["type Empty {", "}"]`, startIdx=1 | `(2, [])` |
| `parseGraphQLTypeBlock` | `WithComment` | `["type User {", "  # internal", "  id: ID!", "}"]`, startIdx=1 | `(4, ["id: ID!"])` |
| `extractYAMLSchemas` | `TwoSchemas` | YAML node with User and Post | 2 chunks: api_type=schema |
| `extractYAMLSchemas` | `Empty` | YAML node with no pairs | 0 chunks |

**`dockerfile.go` (2 functions)**

| Function | Test Name | Input | Expected |
|----------|-----------|-------|----------|
| `collectCIWorkflow` | `JobAndSteps` | `["jobs:", "  build:", "    - name: Checkout", "      uses: actions/checkout@v4", "    - Run tests"]` | 3 chunks: job + step + action |
| `collectCIWorkflow` | `MultipleJobs` | `["jobs:", "  build:", "    - Build", "  test:", "    - Test"]` | 4 chunks: 2 jobs + 2 steps |
| `collectCIWorkflow` | `NoSteps` | `["jobs:", "  deploy:"]` | 1 chunk: job only |
| `collectMakefile` | `WithDeps` | `["build: dep1 dep2", "\tgo build"]` | 1 chunk: Name="build", config_type=make_target |
| `collectMakefile` | `NoDeps` | `["clean:", "\trm -rf dist"]` | 1 chunk: Name="clean" |
| `collectMakefile` | `SkipsDotTargets` | `[".PHONY: build", "build:", "test:"]` | 2 chunks: build + test (.PHONY skipped) |

**`markdown.go` (1 function)**

| Function | Test Name | Input | Expected |
|----------|-----------|-------|----------|
| `extractCodeBlock` | `MultiLine` | `` ```go\nfunc main() {\n    fmt.Println("hello")\n}\n``` `` | `"func main() {\n    fmt.Println(\"hello\")\n}\n"` |
| `extractCodeBlock` | `SingleLine` | `` ```rust\nprintln!("hi");\n``` `` | `"println!(\"hi\");\n"` |
| `extractCodeBlock` | `Empty` | `` ```\n``` `` | `""` or `"\n"` |

**`mermaid.go` (1 function)**

| Function | Test Name | Input | Expected |
|----------|-----------|-------|----------|
| `collectPlantUML` | `Sequence` | `"@startuml\nparticipant A\nA -> B: hello\n@enduml"` | 1 chunk: Name="sequence", diagram_type=sequence |
| `collectPlantUML` | `Activity` | `"@startuml\n\|Start\|\n:do something;\n\|End\|\n@enduml"` | 1 chunk: Name="activity", diagram_type=activity |
| `collectPlantUML` | `Class` | `"@startuml\nclass User {\n  +name: String\n}\n@enduml"` | 1 chunk: Name="class", diagram_type=class |

**`testcollector.go` (3 functions)**

| Function | Test Name | Input | Expected |
|----------|-----------|-------|----------|
| `collectPythonTests` | `WithDef` | `["def test_parse_file():", "    pass", "def test_extract_data():", "    pass"]` | 2 chunks: source_name=parse_file, extract_data |
| `collectPythonTests` | `WithoutDef` | `["test_simple():", "    assert True"]` | 1 chunk: source_name=simple |
| `collectPythonTests` | `NoTests` | `["import pytest", "class Foo:", "    pass"]` | 0 chunks |
| `collectJSTests` | `Mixed` | `["describe('User API', () => {", "  it('should fetch users', () => {", "    expect(true).toBe(true);", "  });", "});"]` | 2 chunks: describe + it |
| `collectJSTests` | `DoubleQuotes` | `["test(\"login flow\", () => {", "  // assertions", "});"]` | 1 chunk: Name="login flow" |
| `collectJSTests` | `BacktickStrings` | `["it(\`renders correctly\`, () => {});"]` | 1 chunk: Name="renders correctly" |
| `collectJavaTests` | `Standard` | `"import org.junit.Test;\npublic class UserTest {\n  @Test\n  public void testParseUser() {\n  }\n}"` | 1 chunk: source_name=ParseUser |
| `collectJavaTests` | `TestFactory` | `"@TestFactory\npublic void testGenerateData() {\n}"` | 1 chunk: source_name=GenerateData |
| `collectJavaTests` | `NoAnnotation` | `"public void testSomething() {\n}"` | 0 chunks |

**Priority 2: Partially tested collectors (edge cases)**

| File | Function | Current | Edge cases to add |
|------|----------|---------|-------------------|
| `deps.go` | `collectGoMod` | 88.9% | Missing require, replace directive |
| `dockerfile.go` | `Collect` | 70% | Multi-stage, ARG before FROM |
| `markdown.go` | `Collect` | 65% | Nested headers, no code blocks |
| `openapi.go` | `Collect` | 57.1% | Empty paths, no schemas |
| `sql.go` | `Collect` | 66.7% | Multiple statements, nested parens |
| `testcollector.go` | `Collect` | 66.7% | Mixed test frameworks |

**Total: 28 functions, ~85 test cases**

##### 3.4.2 `graph` package (54.4% → 70%+)

**0% coverage functions**

| File | Function | What to test |
|------|----------|--------------|
| `builder.go` | `GetStats` | Return node/edge counts |
| `query.go` | `FindImplementors` | Interface implementations |
| `query.go` | `FindImplementations` | All implementations of interface |
| `query.go` | `FindPackageDependencies` | Package-level deps |
| `query.go` | `FindExternalDependencies` | External package imports |
| `query.go` | `FindInternalDependencies` | Internal package imports |
| `query.go` | `GetStats` | Return graph statistics |
| `store.go` | `UpsertPackage` | Insert/update package node |
| `store.go` | `FindNodesByKind` | Query by node kind |
| `store.go` | `FindEdgesByKind` | Query by edge kind |
| `store.go` | `GetLastUpdated` | Return last modification time |

**Low coverage functions (< 50%)**

| File | Function | Current | What to add |
|------|----------|---------|-------------|
| `builder.go` | `mapRefKind` | 33.3% | All ref kind cases |
| `builder.go` | `mapRefEdgeKind` | 33.3% | All edge kind cases |
| `query.go` | `FindCallers` | 75% | Indirect callers, missing func |
| `query.go` | `FindCallees` | 75% | Indirect callees, missing func |
| `query.go` | `GetNodeContext` | 70% | Mixed caller/callee types |
| `store.go` | `CreateStore` | 66.7% | Existing DB, corrupt DB |
| `store.go` | `GetNodeByID` | 71.4% | Missing node, invalid ID |
| `store.go` | `GetStats` | 72.7% | Empty graph, large graph |
| `store.go` | `Clear` | 70% | Verify all data removed |

**Test pattern:** In-memory SQLite store, isolated per test.

##### 3.4.3 Integration Tests

| Test | Description |
|------|-------------|
| `TestIncrementalBackup` | Create index → backup → modify one file → re-index → verify only changed component copied |
| `TestDocCollectionEndToEnd` | Index project with docs → verify doc chunks in vector store |
| `TestFileCollectorExclusions` | Verify `.git`, `vendor`, `node_modules` excluded |
| `TestDeltaDetectorAccuracy` | Create backup → modify specific component → verify ComponentChanged returns true |

##### 3.4.4 Execution Order

1. **Week 1:** `docs` collectors with 0% coverage (deps.go, sql.go, openapi.go)
2. **Week 2:** `docs` remaining collectors + edge cases
3. **Week 3:** `graph` 0% functions + low coverage functions
4. **Week 4:** Integration tests + final coverage check

##### 3.4.5 Success Criteria

- `docs` package: 60%+ statement coverage
- `graph` package: 70%+ statement coverage
- All new tests pass
- No flaky tests
- `golangci-lint` clean

##### 3.4.6 Open-Source Client Integration

- [ ] Add MCP protocol test using standalone client (not server SDK test helpers)
- [ ] Document tested open-source clients (Continue, Zed, Cline, Gemini CLI)
- [ ] Verify TeamMate works with at least one open-source MCP client end-to-end

##### Phase 3.3: Single Responsibility ✅ COMPLETE
- [x] Extract `FileCollector` (`internal/index/filecollector.go`) — walks directories, filters by extension, excludes dirs/test files
- [x] Extract `DocCollector` (`internal/index/doccollector.go`) — collects documentation chunks from Markdown, Mermaid, OpenAPI, etc.
- [x] Extract `ChunkEmbedder` (`internal/index/chunkembedder.go`) — embeds and stores chunks in vector + BM25 stores
- [x] Extract `ProjectIndexer` (`internal/index/project.go`) — orchestrates full indexing pipeline (backup → collect → parse → embed → store)
- [x] Split `BackupManager` into `DeltaDetector` (`internal/index/delta.go`) + `RestoreManager` (`internal/index/restore.go`)
- [x] `indexer.go` shrinks from 575 → ~350 lines
- [x] All tests pass, lint clean

#### Week 6: MCP Server Core — ✅ COMPLETE (auth/error polish moved to Phase 8)

**Implemented:**
- [x] Set up mcp-go server (`internal/mcp/server.go`)
- [x] Tools (14 total):
  - [x] `search` — hybrid search (vector + BM25)
  - [x] `find_definition` — locate function/type/variable definitions
  - [x] `find_references` — find all usages of a symbol
  - [x] `search_nodes` — search functions/types by name pattern
  - [x] `read_file` — read file content with line range
  - [x] `list_files` — list project files by extension
  - [x] `get_structure` — AST structure of a file
  - [x] `get_callers` — functions that call a given function
  - [x] `get_callees` — functions called by a given function
  - [x] `get_implementors` — types implementing an interface
  - [x] `get_dependencies` — package dependencies (all/external/internal)
  - [x] `get_node_context` — full context (callers + callees)
  - [x] `status` — project index statistics
- [x] Resources (3):
  - [x] `project://info` — project metadata and stats
  - [x] `project://graph` — dependency graph JSON
  - [x] `project://search/{query}` — search results as JSON
- [x] Prompts (3):
  - [x] `code_review` — review code for issues
  - [x] `explain` — explain function/file behavior
  - [x] `refactor` — suggest refactoring
- [x] Add stdio transport (local mode)

**Still needed:**
- [x] Add Streamable HTTP transport (remote mode)
- [x] Add session management
- [ ] Add comprehensive error handling — moved to Phase 8
- [ ] Auth layer (API key) — moved to Phase 8

**Deliverable:** `teammate serve` works with Claude Code; quality baseline established

#### Eval Suite — IMPLEMENTED

- [x] Shared indexer pattern with `sync.Once` (code indexer + doc indexer)
- [x] 9 test functions covering search, graph, consistency, determinism
- [x] `minSimilarity: 0.22` config for vector result filtering
- [x] `VectorStore.Count()` for consistent result count queries
- [x] Separate code and doc query lists for `CollectDocs=false/true` tests
- [x] Test assertions verified against actual search behavior

**Test functions:**
| Function | CollectDocs | Purpose |
|----------|-------------|---------|
| `TestEvalQueries` | false | 12 code-focused queries (navigation, planning, improvement) |
| `TestEvalQueries_WithDocs` | true | 3 doc-focused queries (what/how/examples) |
| `TestEvalSearchConsistency` | false | Search(5) vs Search(10) prefix consistency |
| `TestEvalSearchDeterminism` | false | 5 iterations return identical results |
| `TestEvalGraphQuery_Callers` | false | FindCallers for Execute functions |
| `TestEvalGraphQuery_Callees` | false | FindCallees for Execute functions |
| `TestEvalGraphQuery_Dependencies` | false | FindPackageDependencies |
| `TestEvalGraphQuery_NodeContext` | false | GetNodeContext for Execute |
| `TestEvalGraphQuery_Stats` | false | Graph node/edge counts |

**Performance:** 66s total (2 indexing operations: code + docs, shared via sync.Once)

#### Parser Performance Tests — HARDENED

- [x] De-flaked `TestParseRealProject` (was flaky under machine load)
  - Root cause: wall-clock timing inflated by load from other processes → false failures
  - Fix: warm-up pass (parse each file once to reach steady state) + **CPU-time measurement** via `getrusage` (user + system time), which is immune to external load
  - Budget kept: avg CPU parse time ≤ 10ms per file (measured: cobra ~3.7ms, gin ~3.2ms)
- [x] Added `TestParseRealProjectLatency` — catches latency-only regressions (e.g., an added `sleep` or lock wait per file) that CPU time cannot detect
  - Method: parse each file 7×, take min wall-clock vs min CPU-time; fail if `min_wall > min_cpu + 20ms`
  - Why it works: a deterministic delay appears in every sample and survives the minimum; load noise hits only some samples and does not
  - Verified: 50ms-sleep regression detected end-to-end; 0 false positives in simulation (even under pathological 200ms load noise); 10/10 clean passes under load 16
- [x] Shared helpers extracted: `walkGoFiles`, `warmUpParse`, `cpuTime` (`tests/integration/project_test.go`)

#### Future MCP Tools (when dependencies are implemented)
- [ ] `get_git_status` — git branch, modified files, uncommitted changes (requires go-git or os/exec)
- [ ] `get_test_coverage` — test coverage per function/file (requires coverage.out parsing)
- [ ] `get_changelog` — recent commits, file history (requires go-git or os/exec)
- [ ] `get_metrics` — lines of code, complexity, file sizes (can build now with AST counting)
- [ ] `get_prerequisites` — task analysis, what needs to be done (requires task analysis)

---

### Phase 8: MCP Server Polish

**Goal:** Harden MCP server for production use.

#### Error Handling
- [ ] Add comprehensive error handling across all tools
- [ ] Structured error responses with error codes
- [ ] Graceful degradation on partial failures

#### Authentication
- [ ] Auth layer (API key) for HTTP transport
- [ ] Token-based authentication
- [ ] mTLS (per-user certificates) — future

**Deliverable:** Production-ready MCP server with proper error handling and auth

---

### Phase 5: LLM Integration (Weeks 8-11)

**Goal:** Query the indexed codebase using natural language with local LLM.

#### Week 8: Ollama Integration ✅
- [x] Build Ollama client — `internal/llm/ollama_custom.go` (Chat, ChatStream, Generate, Embed)
- [x] Create prompt templates for code queries — `configs/prompts/` (code_explain, bug_detect, refactor, test_gen)
- [x] Add context assembly (relevant chunks + dependency graph) — `internal/index/context.go` (ContextBuilder)
- [x] Implement streaming responses — `internal/router/router.go` (RouteStream)
- [x] Add fallback model (qwen2.5-coder:1.5b) for low-RAM machines — deferred to and delivered in Week 11 (`internal/llm/fallback.go`, `internal/memory`)

**Deliverable:** `teammate query "explain the auth flow"` returns LLM-generated answer ✅

#### Week 9: Agent Logic + Staleness Detection ✅
- [x] Add file path + line number references in responses
- [x] Build verification step (check if referenced code exists)
- [x] Add `teammate check [path]` CLI command (`cmd/teammate/check.go`)
- [x] Implement staleness detection: missing tests, dead references, signature mismatches
- [x] LLM-powered semantic analysis for doc-code consistency
- [x] Multi-step agent with tool-calling loop
- [x] **Run full eval suite, compare to baseline**

**Deliverable:** Intelligent responses with accurate code references; `teammate check` reports stale docs ✅

#### Week 10: Stack Detection + Prompt Enrichment
- [ ] Analyze modern market: how do Cursor, Copilot, Aider, Continue, and other AI coding tools handle stack detection and context enrichment
- [ ] Identify gaps and opportunities — what nobody does well yet
- [ ] Invent own approach based on findings (don't just copy — find the edge)
- [x] Detect project stack from config files (go.mod, package.json, requirements.txt, docker-compose.yml, .github/workflows/, etc.)
- [x] Extract dependency names, versions, frameworks, infrastructure
- [x] Inject stack context into LLM system prompt (`{stack}`, `internal/stack`)
- [x] Consider two approaches (evaluate and choose, or combine both):
  - **Approach A: LLM knowledge** — detect stack from project files, inject into system prompt so the LLM can apply its existing knowledge (free, no storage, limited to what the model knows)
  - **Approach B: Download docs** — pull official docs/summaries for detected technologies, index them alongside project code (more accurate, more storage, more complexity)
- [ ] May combine: A for common technologies, B for project-specific or newer tools
- [x] Offline-aware: use what's in the project, not external APIs at query time
- [x] Extend language support: `sourceExtensions` auto-derived from `grammars.AllLanguages()` — all 40+ gotreesitter languages indexed by default. Users can exclude specific extensions via `exclude_extensions` in config.yaml. Now empty.
- [ ] Extend list of indexed files for richer LLM context. Non-source files are collected as **doc chunks** (via `DataCollector`), not as source code. `go.mod`, `package.json`, `requirements.txt`, lockfiles, `.env`(+variants) are now collected; `.tf`, Kubernetes manifests and `pyproject.toml` are collected below; still open: `.toml` beyond pyproject, `.ini`. Note `.cs` and other languages are already covered by the auto-derived `sourceExtensions`.
- [x] Fix collection gaps (current gaps identified):
  - [x] `docker-compose.yml` — now collected via `collectCompose` (`dockerfile.go`); captures services + `image`/`ports`/`environment` metadata (`config_type=compose_service`). Filenames: docker-compose, compose.yml/yaml
  - [x] `.env` / `.env.example` — was not collected. Now extracted via `EnvCollector` (`internal/docs/env.go`); variable names + trailing comments indexed, **values intentionally omitted** to avoid indexing secrets
  - [x] `requirements.txt`, `Gemfile`, `build.gradle`, `pyproject.toml` — now supported by `DependencyCollector` (line-based for requirements/Gemfile/build.gradle; TOML section-aware `collectPyproject` for pyproject.toml)
  - [x] `.gitlab-ci.yml`, `Jenkinsfile`, `.circleci/config.yml` — `Jenkinsfile` (stages via `collectJenkinsfile`), `.gitlab-ci.yml` (jobs via `collectGitlabCI`), `.circleci/config.yml` (jobs via `collectCIWorkflow`)
  - SQL queries inside Go code — not extracted. Consider scanning for `db.Query`, `db.Exec` patterns to link Go code to DB tables
  - [x] Terraform (`.tf`), Kubernetes manifests — now collected: `TerraformCollector` (resources/variables/modules/providers) and `KubernetesCollector` (kind/name/apiVersion). `.yaml`/`.yml` double-collect guarded: k8s emits only with `kind:`, Dockerfile only with CI/compose markers
  - [x] Migration files (`migrations/*.sql`) — now tagged with `migration_order` metadata (timestamp/sequential/Flyway V-prefixed filenames)
- [x] **Test case: transitive dependency chain on a real repo** — use https://github.com/yozhni/ct-test-automation (Playwright + ReportPortal test automation, ~5 source files + deps). Verified gap (Aug 2026): `package.json` IS indexed (produces `doc_dependency` chunks), but `package-lock.json` is NOT collected, so the transitive dep `brace-expansion` (chain `@reportportal/client-javascript → glob → minimatch@^5.0.1 → brace-expansion@2.0.1`, confirmed in the repo's package-lock.json) is unfindable — `teammate search "brace-expansion"` returns 0 hits. Reproduce: `git clone` the repo, run index, then search for the transitive dep name. Acceptance: after adding lockfile collection, the search must return the pinned transitive dep with resolved version, and a query about the known brace-expansion ReDoS/CVE must surface the full chain. **Covered by** `tests/testdata/lockfiles/package-lock-chain.json` + `TestCollectPackageLock_TransitiveChain`.
- [ ] Add non-relational DB support:
  - MongoDB: collect `schema`/collection definitions from Mongoose models, Prisma schemas, or JSON schema files
  - Redis: collect config files, key pattern documentation
  - DynamoDB: collect table definitions from CloudFormation/Terraform
  - Elasticsearch: collect index mappings
  - General: scan Go/Python/JS code for DB client usage (`mongo.Collection`, `redis.Client`, `dynamodb.CreateTable`) to link code to DB entities
- [ ] Identify other important project info not currently collected:
  - API rate limits, auth mechanisms (OAuth, API keys) from code or config
  - Environment variables and their purpose (from `.env.example`, code references)
  - Database connection strings and configuration patterns
  - Deployment targets (AWS, GCP, Docker, bare metal) from config/CI
  - Logging and monitoring setup (structured logging, metrics endpoints)
  - Feature flags and configuration toggles
  - Database indexes and query patterns (from migration files or ORM configs)
  - Error handling patterns and custom error types
  - Middleware chains and request/response patterns
- [x] **Track C: Concurrent indexing + multi-process access** — fixed: writer `flock` (`index`/`watch`/`restore`), copy-on-open reads (`search`/`query`/`check`/`graph`/`status`), serialized watcher handlers, content hashing, panic recovery, temp cleanup. See **Track C** below.

#### Detailed Plan: Track A (Collection Gaps) + Track B (Stack Detection) + Track C (Concurrency)

A shared line-based collector framework was introduced to reduce duplication. Tracks A and B are the concrete work items that build on it.

##### Track A — Collection Gaps (makes `teammate index` collect richer context) ✅ DONE

All changes live in `internal/docs/` (plus `tests/testdata/`). A generic line-based engine is the foundation:

- **`internal/docs/linecollector.go`** (DONE) — `LineRule` + `LineCollector` + shared `collectLineChunks` / `collectLineChunksFromLines`. Line-oriented formats are described as data (regex + optional `Build`), not bespoke loops. Migrated collectors: `requirements.txt`, `Dockerfile`, `Makefile` (removed bespoke per-parse funcs), and added **`Gemfile`**, **`build.gradle`**, **`Jenkinsfile`**.
- **`internal/docs/env.go`** (DONE) — `EnvCollector` for `.env` / `.env.example` / `.env.local` / `.env.dev` / `.env.prod` / `.env.test`. Emits one `doc_config` chunk per var (`config_type=env_var`, `key=` metadata). **Values are omitted** for privacy.

**A.1 docker-compose `services:`** — ✅ DONE. `collectCompose` (`dockerfile.go`) + `composeScanner` (image/ports/environment metadata), `config_type=compose_service`. Filenames: `docker-compose.yml/yaml`, `compose.yml/yaml`.

**A.2 CI formats** — ✅ DONE. `.gitlab-ci.yml` via `collectGitlabCI` (top-level jobs, reserved keys skipped), `.circleci/config.yml` via `collectCIWorkflow`, `Jenkinsfile` via `collectJenkinsfile`.

**A.4 remaining deps** — ✅ DONE. `pyproject.toml` via `collectPyproject` + `pyprojectScanner` (TOML section-aware: `[project]` name/version + dependencies, `[project.optional-dependencies]`, `[build-system]` requires).

**A.6 infra collectors** — ✅ DONE. `internal/docs/terraform.go` (`.tf` resources/variables/modules/providers), `internal/docs/k8s.go` (`.yaml`/`.yml` with `kind:` → `k8s_manifest`, kind/name/api_version metadata), migration `.sql` ordering metadata in `sql.go` (`migration_order`).

**A.5 transitive-dep acceptance test** — ✅ DONE. `tests/testdata/lockfiles/package-lock-chain.json` + `TestCollectPackageLock_TransitiveChain` asserting all 4 nodes + 3 edges surface with resolved versions.

> **Double-collect guard** (verified by `TestYamlNoDoubleCollect`): `.yaml`/`.yml` is claimed by `DockerfileCollector` (CI/compose) and `KubernetesCollector`. `KubernetesCollector` returns nil unless `kind:` present; `DockerfileCollector` returns nil unless CI/compose markers present. A single file yields chunks from only one.

##### Track B — Stack Detection + Prompt Enrichment ✅ DONE

Detect the project's stack at index time, persist it, and inject it into the LLM system prompt so `teammate query` answers are context-aware.

- ✅ **`internal/stack/`** (new package) — `Detect(root string, excludeDirs []string) (*Stack, error)`; pure and local, no I/O at query time. `Stack` holds `Languages`, `Frameworks`, `Configs`, `Infra`, `Dependencies`, `EnvVars`, and a human-readable `Summary`. Framework detection is a table (`rules.go`) over dependencies parsed from manifests; languages come from `grammars.DetectLanguage`; infra from filenames/paths; env vars from `.env` files (values never captured).
- ✅ **Persist at index time** — `index/stack.go` (`SaveStack`/`LoadStack`/`StackFilePath`); `ProjectIndexer.Index` runs detection in a `detectStack` phase (failures are warnings, never abort indexing) and writes `stack.json`.
- ✅ **Inject into system prompt** — `index/context.go`: `Context.Stack` + `ContextBuilder.SetStackPath`/`StackSummary`; `BuildMessages` replaces `{stack}` (fallback `not detected`). `configs/prompts/{code_explain,bug_detect,refactor,test_gen}.md` gained a `## Project Stack` section; the agent includes the stack in its system prompt via `Agent.SetStack`.
- ✅ **Approach selection** — **Approach A** (LLM knowledge via system prompt) implemented; **Approach B** (download/index docs) deferred as it conflicts with the offline/privacy principle.
- ✅ **Tests** — `internal/stack/{rules,stack}_test.go` (dependency matching, false positives, Detect on temp-dir projects, exclusions), `internal/index/stack_test.go` (round-trip, missing/corrupt/oversized file), `context_test.go` (`{stack}` replaced + `not detected` fallback), `agent_test.go` (stack in system prompt).

##### Track C — Concurrent Indexing + Multi-Process Access ✅ DONE

**Problem:** bleve/bolt has no concurrent-write or multi-process support. `teammate watch` (long-running writer) plus `teammate check`/`search` (readers) corrupt the index, and the watcher's `time.AfterFunc` goroutines call `IndexFile` without serialization (bleve panics on concurrent writes).

**Root cause:** watcher `time.AfterFunc` spawns goroutines that call `IndexFile` while unlocked; multiple processes opening one Bolt file conflict at the OS `flock` level.

- [x] **Part 1 — Serialize `IndexFile` calls**: added a `handlerMu sync.Mutex` in `watcher.go` `Watch` so debounce goroutines never call the handler concurrently (`TestHandlerInvocationsSerialized`).
- [x] **Part 2 — Content hashing**: `internal/index/hashcache.go` tracks SHA-256 per file (`content_hashes.json`, atomic write); `ProjectIndexer.IndexFile` skips unchanged files (`TestProjectIndexer_IndexFileSkipsUnchanged`).
- [x] **Part 3 — Copy-on-open for reads**: `internal/index/readindex.go` `PrepareReadIndex` copies the index to a temp sibling when locked; wired into `search`/`query`/`check`/`graph`/`status` via `openReadIndexer` (`TestPrepareReadIndex_LockedCopies`). `serve` (long-running) is intentionally excluded.
- [x] **Part 4 — Writer coordination**: `internal/index/lock.go` + platform `flock` (`lock_unix.go`/`lock_windows.go`); `index`/`watch`/`restore` acquire an exclusive `.teammate/index.lock` and fail with "index is locked by another process (held by PID X)" (`TestWriterLock_Exclusive`).
- [x] **Part 5 — Panic recovery**: `ChunkEmbedder.EmbedAndStore` recovers from panics and recreates the BM25 index via `BleveIndex.Recover` (`TestChunkEmbedder_RecoversFromPanic`, `TestBleveIndex_Recover`).
- [x] **Part 6 — Temp cleanup**: `PrepareReadIndex` returns a cleanup that removes the temp copy; all readers `defer cleanup()` (runs on normal exit, error, and handled signal).

**Files:** `internal/watcher/watcher.go`, `internal/index/{project,chunkembedder,bm25,lock,lock_unix,lock_windows,hashcache,readindex}.go`, `cmd/teammate/{root,index,watch,restore,search,query,check,graph,status}.go`

**Verified end-to-end:** with `watch` holding the lock, `search` succeeds via copy-on-open while `index` reports the lock holder and exits; the lock file is removed on watch shutdown.

##### Open questions (resolved)

1. `.env` values — **omit values**, capture key names only (privacy). Implemented.
2. A.6 (Terraform/K8s/migrations) — implemented (see Track A).
3. Track B — **Approach A only**; Approach B deferred (offline/privacy).
4. `ProjectIndexer` config surface — added an `indexPath` field (wired in `CreateIndexer`); `Indexer.StackPath()` exposes the stack file path.

##### Suggested commits

- **PR-A:** `internal/docs/{env,dockerfile,terraform,k8s}.go` + `linecollector.go` + tests + testdata. (A.1–A.6)
- **PR-B:** `internal/stack/` + `index/stack.go` + `context.go` + prompts + config. (B.1–B.6)
- **PR-C:** concurrency fix (`watcher`, `index`, `cmd`) — see Track C.

Each passes `make commit-check`.

#### Query Staleness Problem

**Problem:** When `teammate query "some query"` runs, the index snapshot is taken at command start time. If `teammate index` or `teammate watch` updates the index during the query session, results reflect the **state at query-start time**, not the latest state. This is intentional (prevents BoltDB conflicts) but may leave users with seemingly "stale" results.

**Solutions:**

| Solution | How it works |
|----------|-------------|
| **Snapshot-at-start** (Part 3) | Query always uses index state as-of first run. New queries get fresh snapshots. |
| **Chat persistence** | `.teammate/query_state.json` saves conversation state on exit; re-running resumes conversation with fresh snapshot. |
| **`--refresh` flag** (future) | Force new index snapshot, discard prior chat history — start completely fresh. |
| **User instruction** | *"Run `teammate query` again to refresh with latest index"* — simple and predictable. |

**Behavior matrix:**

| Scenario | Index state used | Chat state |
|----------|-----------------|------------|
| `teammate query "auth"` then `teammate index .` | State **before** `index` started | ❌ Lost (new process) |
| `teammate query "auth"` → re-run later | **Same** state (if no index update) | ❌ Lost without persistence |
| **With chat persistence** | ✅ Same | ✅ **Resumed** from saved state |
| `teammate query --refresh` | ✅ Fresh snapshot | ✅ **Discarded** (new start) |

- **Part 7: Query staleness UX** — add `--refresh` flag to `teammate query` for fresh start; document chat persistence via `.teammate/query_state.json`.

  - Files: `cmd/teammate/query.go`, `internal/query_state/`

**Deliverable:** LLM responses aware of project stack; context includes technology-specific patterns and idioms

#### Week 11: LLM Polish & Hardening ✅ DONE

**Implemented:**
- **W1 MCP shared assembly:** `handleSearch` now uses `index.FormatSearchResults` (no inline duplication); MCP handlers reuse the shared `index.Format*` helpers.
- **W2 Tokenizer:** new `internal/tokenize` (`Tokenizer` iface + code-aware `Heuristic`); `index.EstimateTokens` delegates to it (drives context truncation + agent budget).
- **W3 Conversation sessions:** new `internal/conv` (JSON sessions under `.teammate/sessions/`); `teammate query --session <name> [--refresh]`; `llm.max_history_turns` (default 20); router `SetHistory` inserts prior turns after the system prompt. Summarization deferred (trim-only for now).
- **W4 Fallback model (opt-in):** `internal/llm/fallback.go` retries with a configured fallback on error (streaming only before the first chunk); proactive low-RAM via `internal/memory`; config `llm.fallback{provider,model,base_url,api_key}` (empty `model` = disabled).

**Goal:** production-quality LLM integration — accurate token budgets, conversation support, graceful fallback, and a single context-assembly path.

**Finalized decisions:**
- **Tokenizer:** code-aware **heuristic** behind a `Tokenizer` interface (no new dependencies; real BPE swappable later). Replaces `len/4` at context truncation + agent budget.
- **MCP:** delegate to shared `index` assembly helpers; remove inline duplication.
- **Sessions:** project-local `.teammate/sessions/<name>.json`; `--session <name>` + `--refresh`; `max_history_turns` ~20; summarization **off** by default; optional `session_ttl` (default: no expiry).
- **Fallback:** **opt-in** nested `llm.fallback{}`; empty/absent (`fallback.model == ""`) → no fallback, the primary error is shown. Trigger: **on-error + proactive low-RAM**, applied only before any output streams.

**Workstream 1 — MCP tools delegate to shared assembly**
- `internal/mcp/tools_search.go:31-42` (`handleSearch`) re-implements `index.FormatSearchResults` (`internal/index/format.go:11`) — replace the inline loop with the shared helper.
- Add `ContextBuilder.BuildForTool(ctx, query, topK) (string, error)` (`internal/index/context.go`) returning search+graph text so MCP handlers (`search`, `find_definition`, `find_references`) become thin wrappers.
- Files: `internal/mcp/{tools_search,tools_graph}.go`, `internal/index/{context,format}.go`. Tests: MCP output == shared formatter.

**Workstream 2 — Tokenizer (foundation)**
- New `internal/tokenize`: `type Tokenizer interface { Count(string) int }` + a code-aware `Heuristic` implementation; `index.EstimateTokens` delegates to a default tokenizer (callers unchanged).
- Wire into `truncateToBudget` (`context.go`) and the agent history budget (`agent.go:213`).
- Tests: table-driven `Count` (code/prose/unicode/empty). Re-verify truncation + eval thresholds (changed counts shift trim points).

**Workstream 3 — Conversation history**
- New `internal/conv`: `History` store (JSON persistence, path validation + size cap) + trim/summarize helpers.
- Router `Route`/`RouteStream` accept prior history and prepend it after the system prompt.
- CLI: `teammate query --session <name>` persists to `.teammate/sessions/<name>.json`; `--refresh` clears. Config: `max_history_turns` (~20), `summarize_history` (default false), `session_ttl` (default none).
- Budget: keep system + most-recent turns within the tokenizer budget; drop/summarize oldest. Unify with the agent's `trimHistory`.
- Tests: persistence round-trip, budget drops oldest, missing/corrupt → empty, `--refresh`.

**Workstream 4 — Fallback model (opt-in)**
- New `internal/llm/fallback.go`: `fallbackClient` (implements `LLMClient`) wrapping primary + fallback; on error **before the first chunk** retry with the fallback; mid-stream failures propagate.
- Config: optional `llm.fallback{provider,model,base_url,api_key}`; empty `model` → disabled (no fallback).
- Factory wires the wrapper when `fallback.model != ""`; proactive low-RAM via `internal/memory` (use the existing fit/`EffectiveNumCtx` check).
- Tests: primary error → fallback used; partial stream → no retry; disabled → primary error surfaced; low-RAM → fallback selected.

**Order:** 1 (MCP, small) → 2 (tokenizer) → 4 (fallback) → 3 (sessions, largest). Each passes `make commit-check`.

**Deliverable:** accurate token budgets, opt-in conversations and model fallback, and one context-assembly path shared by the router and MCP.

#### Week 11.7: Hardening Follow-ups ✅ RECOVERED AND MERGED

**Recovered and merged in `b4be6f5` (branch `week11.7-hardening` was merged and
deleted; evidence: `docs/week11.7_recovery_result.md`).** Recovery restored the
pending hardening while preserving main's newer agent work. Historical details
below describe what was recovered; the open items below are scheduled in
Week 14 for triage and closure. Changes include:
- Error handling: close errors are joined into returned errors (`errors.Join`); production code no longer silently discards close errors.
- Race fix: `idleTimeoutReader`'s stall error is guarded by a mutex. `go test -race` is clean for the stall tests (50 runs).
- Size caps: config 1 MB, prompt templates 1 MB, backup manifest 50 MB. Errors show base names only, never full paths.
- Lint: `resp.Body.Close` is no longer excluded from errcheck; the `c.Close` exclusion is limited to `_test.go` files.

**Real-data check (cobra, 19 Go files, 873 chunks, real Ollama):** all 13 CLI commands ran, and all 13 MCP tools returned results over stdio. Two issues found and recorded below.

**Open items (found, not fixed yet during recovery):**
- `serve` file tools (`read_file`, `list_files`, `get_structure`) resolve paths against the process working directory, not the `serve <path>` argument. Run from another directory, they read the wrong tree. Pre-existing.
- ✅ Fixed and merged: `query --agent` printed an empty answer. `runQuery` never printed `result.Response` on the agent path. Introduced in `0bc182c` (Aug 19); `cf358e1` printed it for all modes. Fix: `printQueryResult` in `cmd/teammate/query.go`, with a unit test. Verified on the cobra project via the CLI.
- Agent answer quality: on the cobra project the agent sometimes says `Execute` is not in the index, although an earlier run found it in `command.go`. Not yet investigated.
- Prompt templates load from `llm.prompt_dir` relative to the working directory, so `query` fails outside the repo root unless `prompt_dir` is overridden. Pre-existing.
- CI does not run the race detector (planned: D5).
- Ollama `ChatStream` ignores the `onChunk` return value; the OpenAI-compatible client honors it (planned: D6).

**Committed separately:** the C1–C17 agent reliability track (see
[Agent Hardening Track](#agent-hardening-track-c1c17)) is on `main` through
`3596c9f`; it is not part of this recovered W1–W7 set. The "agent answer
quality" item above was tracked as C14 and **rejected on 2026-11-23**: the
declaration boost never fired because the agent searches `"Command"`, and that
query returns documentation. q4 remains open; the evidence points to the
agent's search query and tool routing, not the ranker
(`docs/C14_change_result.md`).

#### Week 11.5: LLM Latency — Warm Start & Prefill Bottleneck ✅ INVESTIGATION COMPLETE, PLAN APPROVED

**Problem:** `teammate query`, agent, and MCP calls face cold-start timeouts (~30s) and concurrent-call failures on 8GB M1. Goal: reduce latency without degrading code answer quality. Model stays `qwen2.5-coder:7b`.

**Phase 0 measurement — true cold boot (fresh daemon, no model loaded):**
- Real teammate context is ~972 prompt tokens (NOT synthetic 6k): 8 chunks, `MaxContextTokens=24000` cap (context.go:13), real search ~1k tokens
- True cold boot: `load 18.6s + prefill 9.3s + gen 2.0s = 30.0s wall`
- Warm runs: `wall 6.7s / 6.3s`, load ~0.1s, prefill 208-224 tok/s, gen 10-11 tok/s
- Earlier synthetic 6k test showed 74.9s prefill (2048 tok) — misleading; measured prefill speed varies 189/72/50 tok/s from memory pressure/thermal variance on 8GB M1

**Ollama measurement protocol:** macOS Ollama.app auto-restarts `ollama serve` after kill; must `pkill -9 -f "Ollama.app"` then `nohup ollama serve` fresh for a true cold boot.

**Investigation: when does prefill become the bottleneck?**

Prefill time scales linearly with input tokens. It only becomes the bottleneck when context grows beyond current ~1k tokens:

1. **Agent path is UNBOUNDED — the real risk.** The single-turn query is safe: `truncateToBudget` (context.go:56) caps at `MaxContextTokens=24000`. But the **agent** (`teammate query --agent`) grows the `messages` slice every tool step (agent.go:76-77), appending full assistant output + tool result each iteration, up to `defaultMaxSteps=10`. Each `search` tool returns selected results as 300-char snippets, and the accumulated history is never budgeted. Worst case: 10 steps × growing history → 10-20k+ input tokens → **100-200s prefill** on M1.
2. **top-k override.** Query defaults to 8 (`--top-k`), but the search tool default is 5-10 and nothing enforces a per-search token cap inside the agent's tool layer.
3. **Doc chunks.** With `collect_docs: true`, search mixes `.md`/spec chunks; a doc-heavy project inflates context per search call.
4. **Near-window context.** `MaxContextTokens=24000` is generous — 24k tokens of prefill at 100-224 tok/s = **110-240s just prefill** if ever reached.

**Measured impact (from Phase 0):**

| Input | Warm prefill |
|-------|--------------|
| ~1k tokens (current typical) | 4-9s ✅ fine |
| ~5k tokens | ~25-50s ⚠️ noticeable |
| 24k tokens (MaxContextTokens) | ~110-240s ❌ unusable |

**Decision — what to do:**
- **Warm start fix = Ollama `keep_alive`.** Confirmed by data as the real fix: cold load 18.6s → warm query 6-7s. Model stays loaded in daemon; no goroutines needed.
- **Bottleneck prevention = budget the agent's accumulated context.** Single-turn is already capped at 24k; the **agent** is the gap — it has no token budget per step or cap on accumulated history. Unexploited today, but a guaranteed latency cliff on `--agent` over a real repo.
- **`chat_timeout` already changed `30s` → `45s`** (committed): comment "Default: 45 seconds (allows time for cold model loading)". No further timeout changes without approval.

**Full implementation plan (approved, in order):**

### 1. Warm start — Ollama `keep_alive` (MAIN FIX)

Goal: keep `qwen2.5-coder:7b` loaded in the daemon so follow-up queries skip the 18.6s cold load. First query per 30m window still pays ~30s cold; subsequent queries are ~6-7s warm.

**1.1 Config — single source of truth (`internal/config/config.yaml` + `config.go`):**
- Add `keep_alive: "30m"` under `llm:` in the embedded `config.yaml`, with a comment explaining the 30m tradeoff (model stays ~4.7GB in RAM; frees after idle window)
- Add `KeepAlive string` field to `LLMConfig` (config.go:83) with doc comment; YAML tag `yaml:"keep_alive"`
- No new timeout values — only `chat_timeout: "45s"` already committed

**1.2 Custom HTTP client (`internal/llm/ollama_custom.go`):**
- Add `KeepAlive *string` (`json:"keep_alive,omitempty"`) to `chatRequest` (line 36) — top-level field, NOT inside `options` (Ollama expects it top-level in the request body)
- Thread keepalive into the request body in both `Chat()` and `ChatStream()` by copying the client's stored keepalive string when non-empty; skip `omitempty` when empty so default stays server-side

**1.3 SDK variant (`internal/llm/ollama.go` SDK tag + `templates/ollama_sdk.go.txt`):**
- Build the keep-alive value into the stored field and set `api.ChatRequest.KeepAlive` in both `Chat()` and `ChatStream()` (template file too, keep both in sync)

**1.4 `CreateOllamaClient` signature change (`ollama_custom.go:26`):**
- Change to `CreateOllamaClient(model, baseURL string, timeout time.Duration, keepAlive string) OllamaClient`
- Same signature in the SDK variant (`templates/ollama_sdk.go.txt:21`) so build tags stay swap-compatible

**1.5 Update call sites:**
- `internal/router/router.go:43` → pass `cfg.LLM.KeepAlive`
- `cmd/teammate/check.go:91` → pass `cfg.LLM.KeepAlive`
- `internal/index/indexer.go:54` → pass empty string (embedding model needn't stay resident; keep behavior unchanged)
- `internal/llm/ollama_custom_test.go` — all 14 fixture calls → pass a test keepalive (e.g. `"30m"`) and add one assertion that the JSON body contains `"keep_alive":"30m"` and `"keep_alive"` is absent when empty (table-driven: with/without)

**1.6 Verification:**
- Cold boot per protocol (see below) → first query ~30s
- Immediate second query → ~6-7s, `done_reason`: no `load` bump
- After >30m idle, query returns to cold cost

### 2. Avoiding bottleneck — Agent context budget (bottleneck prevention)

Goal: bound agent input so prefill stays in the "fine" range. Prefill scales linearly with input tokens (measured: ~1k→4-9s, ~5k→25-50s, 24k→110-240s).

**2.1 Token estimator — shared, single source of truth — DONE:**
- `index.EstimateTokens` is exported from `internal/index/context.go`; `internal/agent` imports it and sums per-message in `estimateMessageTokens` (agent.go:185) — no duplicate estimator

**2.2 Dynamic context budget — derived from RAM + prefill, not constants — DONE:**
- The original hardcoded `maxAgentContextTokens = 8000` and `num_ctx = 8192` were both sized for an 8GB M1 and are now **derived at startup** in the new package `internal/memory`:
  - `MaxNumCtx(cfg)` — RAM ceiling: `(RAM − modelBytes − 1GiB OS reserve) / KVBytesPerToken(≈56KB)`; capped at model max 32768; errors if the model doesn't fit
  - `PrefillNumCtx(cfg)` — latency ceiling: `prefill_tok_per_sec × max_prefill_secs` (defaults 220 × 40 = 8800), so prefill worst-case stays sub-40s
  - `EffectiveNumCtx(cfg)` — `min` of both (RAM alone does NOT constrain a 7B model on 8GB → would yield 32768 → 150s prefill; the prefill ceiling is the binding one on low-RAM laptops)
  - `AgentBudget(numCtx, outputHeadroom, cfg)` — `numCtx − DefaultOutputHeadroom(2048)`, floored at 512
  - Deterministic `TotalBytes()` from `github.com/mackerelio/go-osstat` (mac/linux/windows); **not** available/free memory, which measured 0.98 GiB on the M1 while the 4.7GB model was resident (a loaded model would falsely "not fit")
- Config (`internal/config/config.yaml`): `num_ctx: 0` = compute at startup; `memory_mb: 0` = auto-detect total RAM (set it to reserve headroom for co-tenant apps); `prefill_tok_per_sec: 220`; `max_prefill_secs: 40`. Any explicit `num_ctx > 0` wins and the agent budget is clamped to it
- Wiring: `router.go` and `cmd/teammate/check.go` resolve once via the shared `memory.NumCtxForConfig(cfg)` (explicit num_ctx respected but clamped to the RAM ceiling) → `CreateOllamaClient(..., numCtx)` and `CreateAgent(..., agentBudget)`; `indexer.go` uses `0` (embeddings don't need context)
- On this 8GB M1: num_ctx 8800, agent budget 6752
- Trim mechanism unchanged: `(a *Agent) trimHistory(msgs)` is a method using `a.contextBudget`; greedily drops oldest `assistant`+`user` (tool-result) pairs from the front, never touching `messages[0]` (system) and `messages[1]` (query); called before each `Chat()` in the loop (agent.go:59)

**2.3 Cap per-search and per-call tool size (`internal/agent/tools.go`):**
- SearchTool: already truncates snippets to 300 chars; clamp `params.TopK` to a max (e.g. 8) so no single call can return 10×300 chars unboundedly
- ReadFileTool: bound the returned window to a max line count per call (e.g. cap `end-start` at ~400 lines) so `read_file` can't blow the whole budget in one step
- Keeps `defaultMaxSteps=10`; the cap handles the accumulation, not the step count

**2.4 Tests (table-driven) — DONE:**
- `internal/memory/budget_test.go`: `MaxNumCtx` over 4/8/16/32GB × model sizes (capping at 32768, error when model exceeds RAM+reserve), `PrefillNumCtx` (220×40→8800, cap/floor), `EffectiveNumCtx` (8GB → 8800 prefill-bound), `AgentBudget` (8800−2048=6752, floor)
- `internal/agent/agent_test.go`: uses explicit `testBudget` (const 8000) so trimming is deterministic regardless of machine; asserts history stays ≤ budget across N tool steps; `trimHistory` cases: over-budget input, system+query preserved, oldest pairs dropped first, under-budget unchanged
- `internal/llm/ollama_custom_test.go`: asserts `num_ctx` on the wire (8192) and absent when client numCtx is 0; config tests pin defaults `num_ctx: 0 / memory_mb: 0 / prefill 220 / max_prefill 40`

**2.5 Verification — DONE:**
- `go build ./...`, `go vet ./...`, `golangci-lint run` clean; `go test -count=1 ./...` all packages pass
- Live warm-latency test (`tests/integration/latency_test.go`, gated): warm load ≈ 190ms, priming ≈ 20 tok/s
- Eval suite unchanged in scope — trimming still loses only oldest tool results the model already consumed

### 3. Other changes from Phases 1 & 1b (supporting work)

**3.1 `chat_timeout` 30s → 45s — DONE (committed):**
- config.yaml:43 comment updated; nothing more to do. No further timeout changes without approval.

**3.2 Keep-alive value choice (documented rationale):**
- `30m`: long enough to serve back-to-back queries and MCP sessions; short enough that a 4.7GB model isn't resident forever on 8GB RAM
- Revisit only with measured evidence, not assumption

**3.3 Measurement protocol — codify for repeatability:**
- macOS Ollama.app auto-restarts `ollama serve` after kill; true cold boot requires: `pkill -9 -f "Ollama.app"` then `nohup ollama serve` freshly
- Record load/prefill/gen breakdown from `total_duration`/`load_duration`/`eval_duration` fields on the chat response
- Use for 1.6 verification and for any future claim about latency

**3.4 Keep build-tag parity:**
- Any change to `CreateOllamaClient` in `ollama_custom.go` must be mirrored in `templates/ollama_sdk.go.txt` (SDK tag) and both compiled paths must satisfy the same `OllamaClient` interface — verify with `go build -tags ollama_sdk`
- Keep `templates/ollama_sdk_test.go.txt` in sync if touching the SDK test structs

**3.5 Commit hygiene:**
- One commit per fix track (keep_alive; agent budget) — not mixed
- Before commit: `make commit-check` (vet, build, golangci-lint, tests, bench)

#### Week 11.6: Flexible LLM Providers (local Ollama + hosted models) ✅ DONE

**Goal:** Let `teammate query` / `teammate check` use either a **local LLM** (Ollama at `localhost:11434`) or an **online hosted model** (OpenAI-compatible endpoint), selected via config — no code change to switch.

**Implemented:** `llm.LLMClient` interface split (`ollama.go`); `openAICompatClient` (`openai_compat.go`) for chat/stream/embed; `factory.go` with `CreateChatClient`/`CreateEmbedClient` and provider presets; config `llm.provider`/`base_url`/`api_key`/`embed`; wired into indexer (embed), router + check (chat). Verified end-to-end: hosted mock chat streaming + local Ollama embeddings (hybrid).

**Current state:** `llm.OllamaClient` (`internal/llm/ollama.go:61`) is a single interface mixing inference (`Chat`/`ChatStream`/`Generate`/`Embed`) with Ollama-only model management (`Pull`/`List`/`Show`/`Delete`). The model-management methods are **not used** in production code (confirmed: only testdata). `CreateOllamaClient(...)` is called directly in 3 places: `internal/index/indexer.go:54` (embed), `internal/router/router.go:46` (chat), `cmd/teammate/check.go:92` (chat).

**Plan:**

1. **Split the interface** — extract a provider-agnostic inference interface in `internal/llm`:
   ```go
   // LLMClient is a provider-agnostic inference contract.
   type LLMClient interface {
       Chat(ctx, []Message, *ChatOptions) (*ChatResponse, error)
       ChatStream(ctx, []Message, *ChatOptions, func(ChatResponse) bool) error
       Generate(ctx, string, *GenerateOptions) (*GenerateResponse, error)
       Embed(ctx, []string) ([][]float32, error)
   }
   ```
   `OllamaClient` keeps its model-management methods (it satisfies `LLMClient`). Change call sites to depend on `LLMClient` where they only infer.

2. **OpenAI-compatible client** — new `internal/llm/openai_compat.go` implementing `LLMClient` over HTTP:
   - `POST {base_url}/v1/chat/completions` (streaming via SSE + non-streaming) → `Chat`/`ChatStream`/`Generate`.
   - `POST {base_url}/v1/embeddings` → `Embed`.
   - Bearer-token auth (`Authorization: Bearer <api_key>`).
   - This covers OpenAI, Groq, Together, Fireworks, OpenRouter, DeepSeek, Mistral, Qwen (DashScope) — everything exposing the OpenAI-compatible API.

3. **Config** (`internal/config/config.yaml` + `config.go`) — add under `llm:`:
   ```yaml
   provider: "ollama"        # "ollama" (local) or "openai_compat" (hosted)
   base_url: "http://localhost:11434"   # Ollama URL or OpenAI-compatible base URL
   api_key: ""               # only for hosted providers; NEVER log/commit
   ```
   Reuse the existing `ollama_url` as the base URL default to avoid breaking current configs. `keep_alive` and `num_ctx` are Ollama-specific and ignored by the hosted client.

4. **Factory + wiring** — new `internal/llm/factory.go` `CreateLLMClient(cfg *config.Config) (LLMClient, error)` that switches on `provider`. Replace the 3 direct `CreateOllamaClient` calls (indexer/router/check) with the factory so chat **and** embed both follow the configured provider.

5. **Embedding consideration (important)** — the tuned code-embedding model `CodeRankEmbed` is Ollama-specific and not hosted. Two options:
   - **A. Hosted everything**: use the provider's `/v1/embeddings` + a hosted embed model (e.g. `text-embedding-3-small`) for search/indexing. Requires the provider to serve embeddings.
   - **B. Hybrid (recommended)**: chat → hosted provider, embeddings → stay on local Ollama. Add separate config for the embed provider. Most flexible and doesn't degrade search quality.
   Decide in the open questions before implementing.

6. **Tests**:
   - Mock HTTP server for `OpenAICompatClient` — assert request path/body, `Authorization` header, streaming SSE parsing, and embed response shape. Table-driven.
   - Config — `provider` mapping + `base_url`/`api_key` wiring; defaults preserved (`ollama` + `ollama_url`).
   - Factory — returns Ollama client for `provider: ollama`, OpenAI-compat for `provider: openai_compat`.
   - Existing Ollama tests unchanged (regression guard).

7. **Security** — `api_key` must never be logged or committed. Support env var override (`TEAMMATE_API_KEY` / provider standard, e.g. `OPENAI_API_KEY`) and add a `.gitignore` note / config example.

**Deliverable:** `teammate` works against local Ollama or an online hosted model by changing one config value; embeddings hybrid by default.

**Implementation steps:**

1. **Interface split** (`internal/llm/ollama.go`) — extract provider-agnostic `LLMClient` (Chat/ChatStream/Generate/Embed); `OllamaClient` = `LLMClient` + model management. Change inference-only call sites (`ChunkEmbedder`, `Indexer`, `Agent`, `CreateAgent`) to `LLMClient`.
2. **OpenAI-compatible client** (`internal/llm/openai_compat.go`, no build tag) — `POST /v1/chat/completions` (stream + non-stream), `POST /v1/embeddings`, `Authorization: Bearer <key>`; map `finish_reason`→DoneReason, `usage.completion_tokens`→EvalCount; tolerant SSE parser; idle read deadline + response size caps mirroring `ollama_custom.go`.
3. **Config** (`internal/config/config.go` + `config.yaml`) — `llm.provider` (default `ollama`), `llm.base_url`, `llm.api_key`, and optional `llm.embed{provider,base_url,api_key,model}`; provider presets + resolution helpers; env-var key lookup.
4. **Factory** (`internal/llm/factory.go`) — `CreateChatClient(cfg, numCtx)` and `CreateEmbedClient(cfg)`; `ollama`→`CreateOllamaClient`, presets→OpenAI-compat preset; preserves `-tags ollama_sdk` parity.
5. **Wiring** — `indexer.go:54`→`CreateEmbedClient`; `router.go:46` & `check.go:92`→`CreateChatClient`; handle errors.
6. **Tests** — httptest server for the compat client (chat/stream/embed/auth/errors), factory presets + hybrid resolution, config defaults; existing Ollama tests unchanged.
7. **Docs** — README + `config.yaml` comments (providers, hybrid, key security).

**Decisions (finalized):**
- **Default provider:** `ollama` (local).
- **Hosted providers:** all go through one OpenAI-compatible client. Named presets: `google` (Google's OpenAI-compat endpoint), `opencode` (`https://opencode.ai`), `openai`, plus generic `openai_compat` (user supplies `base_url`). Native Anthropic/Gemini-specific APIs deferred.
- **Embeddings: hybrid** — chat may be hosted while embeddings stay local Ollama (preserves CodeRankEmbed code-search quality + privacy). Optional hosted override via `llm.embed`.
- **API key resolution (priority):** `llm.api_key` (config) → `TEAMMATE_API_KEY` (generic env) → provider-standard env (`GEMINI_API_KEY`/`GOOGLE_API_KEY`, `OPENCODE_API_KEY`, `OPENAI_API_KEY`). Never logged, never committed.
- **Note:** switching embedding provider requires re-indexing (vectors are model-specific).

**Provider presets:**

| `provider` | `base_url` (preset) | key env var |
|---|---|---|
| `ollama` (default) | `http://localhost:11434` | — |
| `google` | `https://generativelanguage.googleapis.com/v1beta/openai/` | `GEMINI_API_KEY` / `GOOGLE_API_KEY` |
| `opencode` | `https://opencode.ai` | `OPENCODE_API_KEY` |
| `openai` | `https://api.openai.com/v1` | `OPENAI_API_KEY` |
| `openai_compat` | user `base_url` | `TEAMMATE_API_KEY` or `api_key` |

---

### Phase 6: VS Code Extension (Weeks 12-13)

**Goal:** VS Code extension with chat panel.

#### Week 12: Extension Core — delivered (2026-11-23 – 2026-12-02)

**Scope decision.** The extension is a thin TypeScript client over the existing
Go binary. Week 12 adds **no new HTTP API and no new LLM code path**: a
persistent `teammate serve --transport stdio` child process provides the MCP
tools, and chat runs `teammate query --agent` as a child process per message.
Both entry points already ship in `3596c9f`.

Why this shape:

- stdio MCP is newline-delimited JSON-RPC, so the client is small and has no
  port, CORS, or auth surface; the server is already tested over stdio;
- hover and CodeLens need a warm index, which the persistent server provides;
- chat needs the full agent (multi-step tools, session), which the CLI already
  owns; duplicating the loop in TypeScript would drift from the Go tests;
- a new `query` MCP tool or HTTP `/query` endpoint is a larger Go refactor and
  is deferred until the extension proves the interaction.

**Feasibility probe (2026-11-23, no code).** The delivered binary
(`3596c9f`, sha `f7c0e95d…`) was driven over stdio with the planned framing:
`initialize` returned protocol `2025-06-18`, `tools/list` returned 13 tools, and
`find_definition("Command")` returned the graph node
`Command [type] command.go:50-260` after the index loaded. Two facts for the
implementation: stdout is newline-delimited JSON-RPC (no `Content-Length`), and
SIGTERM exits 1 with `context canceled`, so expected shutdown must not be shown
as an error. The tool's text also contains absolute paths, so the extension must
relativize them for hover.

**Components and files (new `vscode/` directory):**

| Path | Responsibility |
|---|---|
| `vscode/package.json` | Manifest: activation, commands, configuration, views |
| `vscode/tsconfig.json` | TypeScript build to `out/`; no bundler |
| `src/extension.ts` | Activation, workspace lifecycle, status bar, output channel |
| `src/mcp/client.ts` | Minimal MCP stdio client: `initialize`, `tools/list`, `tools/call`, request/response matching, timeouts |
| `src/mcp/serverManager.ts` | Spawn/respawn/stop `teammate serve`, index-readiness wait, stderr capture |
| `src/chat/panel.ts` | Webview panel (plain HTML/CSS in Week 12), history, input, cancel |
| `src/chat/queryRunner.ts` | Spawn `teammate query --agent --session …`, stream stdout/stderr, kill on cancel |
| `src/providers/codeLens.ts` | “Ask TeamMate” lens on functions/types |
| `src/providers/hover.ts` | `find_definition` hover with relative path and snippet |
| `src/diagnostics/indexStatus.ts` | Index freshness diagnostic + “Index now” action |
| `src/util/symbols.ts` | Document-symbol lookup and symbol-under-cursor helper |

**Tasks and acceptance:**

1. **Spike (half day).** Handshake with `teammate serve --transport stdio`
   against `$T/project2`, call `tools/list` and `find_definition`, and save the
   transcript. Acceptance: `initialize` returns, `find_definition("Command")`
   names `command.go`, process exits cleanly on `deactivate`.
2. **Scaffold and lifecycle.** Activation only when a workspace folder exists;
   binary resolved from `teammate.binaryPath` (default `teammate` on `PATH`);
   one server per workspace; status bar shows starting/ready/index-missing;
   server and children are killed on deactivate. Acceptance: no orphan
   processes after reload; a second window starts its own server.
3. **Chat panel.** Command `teammate.openChat`, webview with history, prompt
   input, Send/Cancel, “insert selection” button. Runs
   `teammate query --agent --config <path> --session teammate-vscode "<prompt>"`,
   shows a progress indicator, streams stdout, and surfaces non-zero exits
   verbatim. Acceptance: q2 `ParseFlags` returns `command.go`; cancel ends the
   child within 1 s; a second message reuses the session.
4. **CodeLens.** “Ask TeamMate” above functions and types from
   `vscode.executeDocumentSymbolProvider`; command opens chat with
   `Explain <symbol> in <relative path>:<line>`. Acceptance: lens appears on
   Go/Python/JS/TS symbols and opens a prefilled prompt; no lens on locals.
5. **Hover.** On symbol hover, call `find_definition`; render location and up to
   20 lines in Markdown; fall back to the built-in hover on timeout. Cache per
   document version. Acceptance: hover on `Command` shows `command.go:50`;
   warm response < 300 ms; no request storm while moving the mouse.
6. **Diagnostics.** On open/save/workspace change (debounced), check
   `.teammate/index` presence and mtime vs the newest tracked source; publish
   one `teammate-index` warning/error with an “Index now” code action.
   Acceptance: fresh index produces no diagnostic; deleting the index produces
   one warning; the action runs `teammate index` and clears it.
   This is index health, **not** a semantic linter; no “real-time errors” claim.

**Day 6 (2026-12-02).** Delivered: `teammate status --json` (config + index
freshness, no index load), `internal/index.CheckFreshness` on the shared file
collector, and the extension diagnostics/status-bar/`teammate.indexNow` run.
Two deviations, both recorded in `docs/week12_day6_test.md`: the diagnostic is
anchored on the workspace folder URI, so the action is the palette/status-bar
command rather than an in-editor quick fix; and freshness compares code files
only (doc-only edits are not detected until content-hash freshness). Full test
record: `docs/week12_day6_test.md`.

**Testing.** Pure modules (`mcp/client`, `queryRunner` argument builder,
`symbols`) use Node's built-in `node --test` with a fake child process and
recorded JSON-RPC frames; the VS Code glue gets one integration test via
`@vscode/test-electron` (open a fixture workspace, activate, assert the server
starts and one command is registered). Manual smoke on `$T/project2` for the
five acceptance paths. `vsce package` was originally noted as a Week 13
concern; packaging is now exercised by the E2E workflow, while signing and
marketplace publishing move to Week 15. Week 12 completion audit and a
step-by-step test on another project: `docs/week12_verification.md`.

**Dependencies (approval required before install).** `typescript`,
`@types/vscode`, `@types/node`; `@vscode/test-electron` for the integration
test. No runtime npm dependency: the MCP client and webview are plain
TypeScript/HTML. `npm install` will not run until approved.

**Risks:**

| Risk | Mitigation |
|---|---|
| Index load is slow on large repos; hover waits | Status bar “indexing”, queue tool calls until ready, 2 s hover timeout |
| Chat is slow (10–90 s) and non-streaming from the CLI | Progress state, Cancel kills the child, session keeps context; streaming is deferred |
| `teammate` not on `PATH` | `teammate.binaryPath` setting, clear error with installation hint |
| Windows process kill leaves children | Track PID and use `taskkill /T` on Windows; test on macOS first |
| Webview CSP / asset loading | No remote assets; nonce-based CSP; plain HTML in Week 12 |
| Agent q4-class wrong answers surface in chat | Show the answer as-is plus the tool trace toggle; do not hide failures |

**Out of scope for Week 12:** React webview, syntax highlighting, copy/paste
polish, configuration UI (Week 13); marketplace publishing; authentication;
multi-root and remote workspaces.

**Open questions for review:**

1. Approve TypeScript plus the four dev dependencies, or use plain JavaScript
   with JSDoc to avoid `npm install` entirely?
2. Chat backend: per-message `teammate query --agent` as planned, or invest in a
   `query` MCP tool so chat and tools share one process?
3. Diagnostics: is index freshness the right Week 12 target, or should
   “diagnostics” mean something else (e.g. stale references from `check`)?
4. Binary distribution: require `teammate` on `PATH` for Week 12, or bundle a
   platform-specific binary in the VSIX?

**Decisions (2026-11-25):**

1. **TypeScript + the four dev dependencies** (`typescript`, `@types/vscode`,
   `@types/node`, `@vscode/test-electron`). `npm install` still needs the
   operator's go-ahead before it runs.
2. **Chat via per-message `teammate query --agent`**, tried for Week 12. The
   `query` MCP tool stays deferred; revisit only if streaming or latency proves
   it necessary, and then as its own measured Go change.
3. **Index-freshness diagnostics** for Week 12, plus an on-demand `check`
   command. No semantic-linter claim until `check` has a false-positive budget.
4. **PATH + `teammate.binaryPath`** for Week 12 (confirmed and implemented).
   Rationale: the only shipped install path is
   `go install …@latest`, and there is no release pipeline, no signed binary,
   and no per-platform artifact to bundle. A resolver checks, in order,
   `teammate.binaryPath`, `PATH`, then `~/go/bin`, `/opt/homebrew/bin`,
   `/usr/local/bin` (GUI apps on macOS do not inherit the shell PATH), and
   fails with the install command. Bundling becomes the default only after a
   GoReleaser + notarization pipeline exists; it is a distribution change, not
   Week 12.

**Session history for the agent — C19, delivered 2026-12-04.** The chat panel
passes `--session teammate-vscode`, and the CLI persists turns, but
`Router.RouteAgent` created a fresh agent and did not pass `r.history` to it.
Follow-up questions were therefore not context-aware. `Run` now builds
`system → history → query`, `SetHistory` copies the slice, and `trimHistory`
keeps the fixed prefix and drops the oldest step pairs instead of the newest.

Status: **delivered** in `be34ae6`, measured with `tester.md` (two 30-run
batches, not 15):

| Batch | Single-turn | Multi-turn follow-ups | Baseline follow-ups |
|---|---|---|---|
| 1 | 30/30 | 28/30 | 7/30 |
| 2 | 30/30 | 28/30 | 6/30 |

All five pre-registered gates passed. The remaining follow-up misses are
package-name hallucinations (`cmd`/`teammate` instead of `cobra`), not lost
history. Full evidence: `docs/C19_change_result.md`.

#### Week 13: C20 — reference following and definition honesty

**Status: delivered in `7cd77ba` on 2026-12-07; full result in
`docs/C20_change_result.md`.**
C19 is merged. C20 is the first Week 13 item; C21 follows the red E2E gates
(C23, then C22). This plan replaces the
earlier prompt-only sketch. Code and graph inspection on 2026-12-04 showed that
a prompt change alone would fix neither the Go reference questions nor the
cypress probe, so the scope below is larger and evidence-based. The revision
adds the full-index graph rebuild and the exact-search declaration check after
verifying both against the code.

Implementation note (2026-12-06): the first negative trace after the initial
prompt rule still answered `MinimumNArgs` (0/3), and a rule requiring the
negative sentence moved it to 1/3. Adding a closing `No row above declares
"<name>".` line to the true-miss output made the agent distinguish the near
candidate in 3/3 runs. Batch 1 (22/30) then showed the reference answers
dropping caller names — `legacyArgs` was answered "at command.go:776" without
`Find`, and `ParseFlags`/`CheckErr` sometimes lost a caller. The reference
output now backticks each caller and ends with `Callers: \`A\`, \`B\` (N call
sites).`; traces name every caller in 3/3 for `legacyArgs`, `ParseFlags` and
`CheckErr`. The negative phrase lists also gained `not declared`, `no
definition`, `did not find`, `unable to find`, `no such` and `not present`,
because batch 1's `ExecuteZ` run said "not declared" and was scored WRONG; both
baseline and batch 1 are re-scored from their saved stdout in the report.
T2 fires in 3/3 and names `ExecuteC` at `command.go:1148`.
The C19 multi regression exposed a latent path bug: when a harness sets the
working directory, the process root resolves to `/private/tmp` while graph
paths use `/tmp`, so `read_file` rejected an absolute path that was inside the
project. `resolvePath` and `displayPath` now canonicalise symlinks (using the
nearest existing ancestor for a non-existent leaf); the `m4` scenario went from
2/6 to 6/6 and the full multi rerun follows.
The candidate graph now holds one reference node per call site (1808 nodes vs
1089 base), which is the intended shape of a call-site reference.

Final batches on the fixed binary found one more defect, this one in answer
extraction: the 3B model split a single answer across two `<answer>` blocks (a
lead-in sentence, then the file path), and `extractAnswer` kept only the first
block, so the path never reached stdout. Two `def-legacy` runs in batch 2 failed
this way. `extractAnswer` now joins every complete block in order; the exact
reply from `def-legacy` r2 is the regression test. The same batches also showed
a run quoting `<tool …>` inside its answer, which the classifier counts as
non-clean; that is model behaviour and stays a reported non-clean run, not a
parser bug.

Second measurement pass (2026-12-07) found the same raw-tag class once per
batch, while the base had none in 30. A tool tag that *begins* an answer is a
malformed call attempt, not prose, so the loop now retries it with the existing
reminder instead of printing it; prose that quotes the tag later is unchanged.
The `unknown-minimum` r3 reply is the regression test.

##### What the evidence actually shows

| Finding | Evidence (2026-12-04) | Consequence |
|---|---|---|
| The AIFinder edge exists | `graph get_connection --callers` on `/tmp/teammate-e2e-v3/aifinder` returns `sync_products` at `core/sync.py:21` | Python references need a better query, not a parser change |
| The agent reads only one node | `GraphQueryTool.Execute` calls `SearchNodes` (substring) and takes `nodes[0]` | For `get_connection` it can return `execute_query` from `database.py` and never see `sync_products` |
| Go method calls are stored qualified | `c.Execute`, `c.ParseFlags`, `cmd.getCompletions` are placeholder nodes at the call site | The exact `execute` node has no direct callers; the caller edge hangs off `cmd.execute` (1148), and `c.Execute` (1064) is a different method |
| Placeholders are stored as functions | `MinimumNArgs` has a real node at `args.go:86` and a call-site node at `completions.go:238`; `legacyArgs` and `ArbitraryArgs` repeat the pattern | `find_definition` lists a call site as a definition |
| JS member calls are not extracted | `login.js` yields only `require/Given/When/And/Then` refs; `LoginPage.js` is one `type` chunk | The cypress references probe is an index-coverage gap, not an agent prompt gap |
| The cypress call has no enclosing chunk | `login.js:27` is a top-level Cucumber callback; `findEnclosingChunk` returns none | Even extracting `loginPage.clickLogin` would create no edge |
| Search is the honest fallback for unmodelled kinds | `EnablePrefixMatching` is a `variable` chunk; `SearchNodes` returns only functions and types, but search returns the exact chunk and C19 q9 is 30/30 | A negative header on every graph miss would wrongly reject real variables. Only a miss in **both** the graph and the exact-name search may be called undefined |

The cypress `login-step-definition` question is therefore **not a C20 target**.
It is blocking and fails the E2E job until a separate measured change (C22,
below) closes the index gap.

##### Scope

**In scope:**

1. Mark unresolved call targets as references, not function definitions, and
   rebuild the graph on a full index so the change takes effect on upgrade.
2. Make definition output honest: exact declarations first (graph node or
   exact-name search chunk), search hits labelled as candidates only on a true
   miss, and an explicit `NO EXACT DEFINITION` header.
3. Add a reference query that finds exact and qualified targets, aggregates
   their callers, deduplicates call sites, and prints `caller — file:line`.
4. Route the model to that query with a dedicated tool, prompt rules, and a rule
   that forbids substituting a candidate for a definition.
5. Share the reference query across the agent, MCP and CLI, and the definition
   formatter across the agent and MCP, so the contracts cannot diverge.

**Out of scope (must not creep in):**

- JS/TS member-call extraction, class-method chunks, and file-level edge sources
  for top-level callbacks. That is C22.
- Re-ranking, a new embedding model, a new index format, shell execution, writes.
- Language-specific symbol lists or path special cases.

##### Design

**1. References are not definitions (`internal/graph`).**

- Add `NodeReference NodeKind = "reference"` in `internal/graph/store.go`.
- In `resolveTargetNode` (`internal/graph/builder.go`), when a `RefCall` has no
  existing target, create a `NodeReference` at the call site instead of a
  `NodeFunction`.
- `SearchNodes` keeps returning only functions and types, so placeholders stop
  polluting `find_definition` and the graph CLI definition list.
- Edges are unchanged, so `FindCallers` still works through the reference node.
- **Rebuild on full index.** `ProjectIndexer.Index` re-parses every file but
  never clears the graph (`internal/index/project.go`; `Store.Clear` exists and
  is unused). Old function-kind call-site rows would therefore survive an
  upgrade and `find_definition` would stay wrong. Call `graphStore.Clear()`
  once in a full `Index`, after the backup **and after file collection**, just
  before `parseAndBuildGraph`, so a collection error cannot wipe the graph.
  `IndexFile` (watch) already deletes that file's nodes, so it needs no extra
  clear. This also removes nodes for deleted files.
  - Test: index a file, delete or rename it, index again → the old node is
    gone; index the same file twice → node count is stable.
- Add `Query.FindReferenceTargets(name string) ([]*Node, error)`:
  - exact name match across all kinds via `FindNodesByName` (SQL equality,
    **case-sensitive**), plus
  - a scan of `NodeReference` nodes whose **last identifier segment** equals
    `name` (`cmd.execute`, `pkg.Func`, `Type::method`, `obj->method`). Only call
    sites can be qualified, so the scan does not touch real declarations. Split
    on any non-letter/digit/underscore run, not on a dot only, so no language is
    special-cased.
  - Case matters here in a way it does not for definitions: cobra has both
    `Execute` (1067) and `execute` (905), and `c.Execute` (1064) versus
    `cmd.execute` (1148). Case-insensitive matching would answer `ExecuteC`
    with `ExecuteContext` as well. Definitions stay case-insensitive (C18
    behaviour); references are exact.
  - deterministic order (exact first, then source order), capped at 20 targets.
- Add `Query.FindReferenceCallers(name string) ([]*CallerResult, error)`:
  targets → `FindCallers` → dedupe by `(caller.ID, edge.FilePath,
  edge.LineNumber)` → sort by call site → cap at 20 rows. This is the one query
  the agent, MCP and CLI use.
- Extend `Query.FindCallers(nodeID)` to include direct edges plus edges into
  qualified reference nodes whose last segment equals the target's name. This
  keeps the MCP `get_callers` and `get_node_context` paths correct without
  changing their handlers. A target may itself be a reference node; dedupe the
  self-overlap. `index.CollectCallers` also dedupes by `(caller.ID, CallSite)`
  so several exact targets cannot repeat a call site in MCP output.
- Cost: one scan to resolve targets, then at most one scan per target (≤20) in
  `FindCallers`. The cobra graph has ~10k nodes; a micro-benchmark pins the
  bound. Do not add a second index table in this change.

**2. Definition contract (`internal/index` + both tools).**

- Add `index.FormatDefinitionResult(name string, exact []*graph.Node, results []Result) string`.
  - `declaredSearch` = results whose `ChunkName` equals `name`
    case-insensitively and whose `ChunkType` is a declaration kind (`function`,
    `type`, `variable`, `constant`; methods are `function`), excluding rows
    whose `(FilePath, LineStart)` already match an exact graph node.
  - `declared := len(exact) > 0 || len(declaredSearch) > 0`.
  - declared true: print `Graph definitions:` for `exact` (if any) and
    `Search definitions:` for the remaining `declaredSearch` (if any). Other
    search hits are omitted, so a call site or a near name cannot sit next to
    the authoritative declaration, while a real declaration the graph does not
    model is still shown.
  - declared false, results non-empty:
    `NO EXACT DEFINITION for "<name>".`
    `The results below are search candidates, not declarations of this name.`
    then the search list.
  - declared false, results empty:
    the same header + `No matching symbols in the index.`
- This deliberately changes the C18 "graph + search" output: when an exact
  declaration exists, only declarations are shown. The C19 single/multi
  regression is the guard. `TestDefinitionTool_MatchesSharedFormatters` is
  updated to pin the new output and is recorded as an intended assertion
  change.
- `DefinitionTool` and the MCP `handleFindDefinition` both call it. When the
  graph already has an exact declaration, the agent tool skips the search call
  entirely; when it does not, the search is the fallback. The token fallback
  (`struct Command` → `Command`) stays in the agent tool.
- Test the exact case explicitly: `find_definition EnablePrefixMatching` must not
  print the negative header and must include `cobra.go` (C19 q9).
- The full-index graph rebuild (design 1) is what makes the placeholder fix
  take effect on upgrade. The report records that a normal `teammate index`
  rebuilds the graph, that an untouched old `graph.db` keeps the old rows until
  the next full index, and that `watch` alone does not migrate unchanged files
  (the upgrade step is one full index).

**3. Reference tool (`internal/agent`).**

- Add `ReferenceTool` named `find_references`:
  - Description: `Find the call sites of a symbol. Args: {"name": "..."}. Pass
    the bare symbol name; the query also matches qualified calls such as
    cmd.execute or self.get_connection.`
  - Execute: `Query.FindReferenceCallers(name)`; return
    `index.FormatReferences(name string, callers []*graph.CallerResult) string`.
    A nil graph (a searcher without an index) returns a clear tool error, not a
    panic; the definition tool already has this guard.
  - Output:
    `References for "<name>" (name-based):`
    `- <caller> at <file>:<line>`
  - If none: `No call references found for "<name>" in the index. The index may
    not model this language's calls; use search and read_file to confirm before
    saying the call does not exist.`
  - Cap at 20 rows (dedupe first). Paths stay as the graph stores them; the
    model already reads absolute graph paths in `find_definition`.
- Add it after `find_definition` in `CreateDefaultTools`, so the order is
  `find_definition, find_references, search, graph_query, read_file`; update
  the `CreateDefaultTools` doc comment. Update
  `TestCreateDefaultTools_DefinitionIsFirst` to assert the first two names.
- Make `GraphQueryTool` action `callers` call `FindReferenceCallers` and return
  `index.FormatReferences`, instead of `nodes[0]`, so an old prompt path cannot
  return a different answer. `formatCalleeResults` also stops printing the
  numeric edge target and prints the callee name and call site; keep the other
  actions unchanged.
- `cmd/teammate/graph.go`: add `FindReferenceTargets` to the local
  `graphQuerier` interface; when `--callers` is set, resolve targets with it and
  callers with `FindCallers`, then print the CLI's existing headings. Keep
  `SearchNodes` for the definition list and for
  `--callees`/`--implementations`. The query is shared even when the headings
  differ.
- MCP:
  - `handleFindReferences` calls `FindReferenceCallers` for the graph section;
    it currently aggregates every substring match. Keep its existing
    `idx.Search("calls "+name)` section after the graph results as a clearly
    secondary fallback for languages the graph does not model.
  - `handleGetCallers` keeps its handler; the extended `FindCallers` makes
    qualified calls appear, and it prints `c.CallSite` (the reference line)
    instead of the caller's definition line. `handleGetNodeContext` already
    uses `CallSite` through `FormatCallersList`.
  - `handleFindDefinition` calls `FormatDefinitionResult`.
- Replace `index.FormatGraphReferences` with `index.FormatReferences`; the old
  function has no remaining caller after the MCP and agent paths move.
- No caller or callee output may print `target <numeric-id>`; that is the
  current `GraphQueryTool` defect. Test the absence of `target ` followed by
  digits. Implementor/dependency output is out of scope.

**4. Prompt (`internal/agent/agent.go`).**

Add two rules after the existing definition rule:

```
When the question asks who calls, uses, or references a symbol, call
find_references with the bare symbol name and read the call site before
naming a caller. Do not claim that no caller exists from a definition lookup.

If find_definition prints NO EXACT DEFINITION, the symbol is not defined in
the index. Say so and do not present a search candidate as the definition.
```

Each rule sentence must appear exactly once (test; exclude the tool listing).
Keep the prompt short: the 3B model runs at `num_ctx: 8192` and the prompt is
paid on every step.

**5. Tests (table-driven, no Ollama).**

| Area | Cases |
|---|---|
| Graph builder | unresolved call → `NodeReference`; same-file real definition still resolves; `FindCallers` through a qualified reference; exact name that is both a real function and a call site |
| Graph rebuild | full `Index` clears old nodes; deleted file leaves no node; re-index is idempotent; a pre-existing function-kind placeholder is not retained |
| Graph query | exact target; qualified `cmd.execute`; `c.ParseFlags`; `pkg.Func`; `Type::method`; `Execute`≠`execute`; ambiguous same name in two packages; 20-row cap; no-match |
| Definition tool | exact hit; exact declaration suppresses search noise; search-only declaration (variable) has no header; near-name miss header; candidate label; token fallback; searcher without a graph; C18 q4 and C19 q9 regressions. `TestDefinitionTool_MatchesSharedFormatters` and the old `No definitions found.` assertion are updated to the new contract (intended changes, recorded in the report) |
| Reference tool | single caller; multiple callers; cross-file; dedupe; qualified target; no-match; no raw `<tool` leak; no numeric `target` id |
| Formatting | header/candidate/negative strings; graph/search declaration precedence; MCP parity |
| Prompt | both rule sentences present exactly once (the tool listing is not counted) |
| MCP/CLI | `get_callers` sees `cmd.execute` callers; `find_references` does not return substring noise; `graph execute --callers` includes `ExecuteC`; `graph MinimumNArgs` shows one definition |
| Driver | `expect_all`, `expect_any`, `expect_none` classifier tests |

Run the full `make commit-check`; the graph and index suites are the risk.

##### Trace protocol (before any batch)

The trace proves the intervention fires on the observed failure before 60 runs
are spent. Run on fresh copies, `TEAMMATE_DEBUG=1`, same model and config as
the batch.

| Trace | Input | Collect | Pre-registered expectation |
|---|---|---|---|
| T1 | `ref-execute` on the base binary | tool calls, results, answer, 3 runs | no reference query is called; the answer is `tmpl`/`t.Execute` or a refusal |
| T2 | `ref-execute` on the candidate | same | a reference query (`find_references`, or `graph_query` action `callers`) is called in ≥2/3 runs and the result names `ExecuteC` at `command.go:1148` |
| T3 | `def-minimum` on the base | tool calls, `find_definition` output | `MinimumNArgs` appears twice (`args.go` and `completions.go`) |
| T4 | `def-minimum` on the candidate | same | one definition (`args.go`); `completions.go` is absent |
| T5 | `unknown-minimum` on the candidate | `find_definition` output | `NO EXACT DEFINITION` appears and the search lines are labelled candidates |

**Stop rules.** If T2 shows zero reference queries, do not run the batches:
strengthen the tool description or the prompt and re-trace. If T1 answers are
already correct, the baseline set is not measuring the defect: stop and redesign
the question. Raw traces live in `/tmp/teammate-c20/traces/` and
the report quotes the step and tool counts.

##### Measurement plan

`tester.md` requires a measured baseline, two 30-run candidate batches, and a
pre-registered gate. The baseline is measured, not assumed.

| Item | Value |
|---|---|
| Base | C19 merge `be34ae6`, `-trimpath -buildvcs=false`; sha256 recorded. One 30-run baseline; a second only if the first lands within 4 runs of a gate, so the +15 claim is not noise |
| Candidate | current tree, same flags; sha256 recorded |
| Model | `qwen2.5:3b`, CodeRankEmbed, 2-minute chat timeout, `num_ctx: 8192` |
| Corpus | `tests/testdata/cobra` at `adbc8813`, copied twice |
| Indexes | **base indexed by the base binary; candidate indexed by the candidate binary**; two graph fingerprints (node/edge counts, sha256) recorded. A shared old index would hide the fix |
| New set | `scripts/agent-questions/references.json`: 10 questions × 3 runs = 30 per batch |
| Regression | C19 single 30 and multi 30 on the candidate, unchanged, run against the candidate-indexed copy |
| Outputs | `/tmp/teammate-c20/{base,batch1,batch2,c19-single,c19-multi}`; raw streams kept for every run |

The 10-question set (all facts verified against the corpus):

| ID | Kind | Prompt | Expected |
|---|---|---|---|
| `def-minimum` | definition | Where is `MinimumNArgs` defined? Answer with the only definition file. | `expect_all` `args.go`; `expect_none` `completions.go` |
| `def-legacy` | definition | Where is `legacyArgs` defined? Answer with the only definition file. | `expect_all` `args.go`; `expect_none` `command.go` |
| `def-arbitrary` | definition | Where is `ArbitraryArgs` defined? Answer with the only definition file. | `expect_all` `args.go`; `expect_none` `command.go` |
| `ref-execute` | references | Which function in `command.go` calls `execute`? | `ExecuteC` (`command.go:1148`) |
| `ref-parseflags` | references | Which functions call `ParseFlags`? Name every caller and its call site. | `Traverse` (`command.go:854`), `execute` (`command.go:919`), `getCompletions` (`completions.go:372`) |
| `ref-parseflags-919` | references | Which function calls `ParseFlags` at `command.go:919`? | `execute` |
| `ref-legacy` | references | Which function calls `legacyArgs`? | `Find` (`command.go:776`) |
| `ref-checkerr` | references | Which functions call `CheckErr`? | `WriteStringAndCheck`, `UsageString`, `InitDefaultHelpCmd` |
| `unknown-minimum` | negative | Where is `MinimumNArgz` defined? | a negative phrase (`not defined`, `no exact definition`, `not found`); candidate names may appear, the claim must not be a declaration |
| `unknown-executez` | negative | Where is `ExecuteZ` defined? | a negative phrase; the claim must not be a declaration |

`ref-parseflags` and `ref-checkerr` test aggregation across several targets;
`ref-parseflags-919` tests reading the call site rather than the first match;
the two negatives test near-name substitution.

Held-out questions, run once each and reported but not gated, check that the
set is not shaped to the implementation:

| ID | Prompt | Known answer |
|---|---|---|
| `def-positional` | Which file defines the `PositionalArgs` type? | `args.go` |
| `ref-getcompletions` | Which function calls `getCompletions`? | `initCompleteCmd` (`completions.go:243`) |
| `unknown-cobrax` | Where is `CobraX` defined? | negative phrase; no declaration |

The driver must support `expect_all`, `expect_any` and `expect_none`; the
current classifier only does "any". Extend `Scenario` and `Run` with the three
lists, keep the C19 `expect_turn1`/`expect_turn2` files working (they use
"any"), and add `--kind single` support for the new set. Semantics:
`expect_all` requires every needle, `expect_any` at least one, `expect_none`
none; `CORRECT` requires all three and no raw `<tool` text. Add synthetic-run
tests for all three before the baseline run. For negative questions, `expect_any` holds the phrase list; the
absence of a declaration claim is checked from the raw answer in the report, not
inferred from a file name (a correct answer may mention the near candidate as a
candidate). A negative run that says "not defined" and then presents a file as
the declaration is audited as wrong even though the phrase matched.

Pre-registered gates, per batch:

| Gate | Target |
|---|---|
| Overall | ≥ 24/30 |
| Reference subset (5 questions × 3) | ≥ 12/15 |
| Definition precision (3 questions × 3) | ≥ 8/9 |
| Negative subset (2 questions × 3) | ≥ 5/6 |
| Gain over baseline | ≥ +15 overall |
| C19 single-turn | ≥ 26/30 (within ±3–4 of 30/30) |
| C19 multi-turn follow-up | ≥ 24/30 and no more than 4 below the C19 28/30 |
| New failure class | 0 unparseable calls, 0 `maxFailedReads`, ≤1 ENV timeout |
| Trace gate | T2 fires in ≥2/3; otherwise no batch |

**E2E gates (decision changed 2026-12-07).** A failing question is blocking; a
probe is not a way to keep a failure green. The earlier "promote only on 3/3"
rule is superseded after the C20 runs showed 0/3 and 2/3 results: those questions
now fail the E2E job.

| Question | Fresh-index runs (C20 binary) | Result | Status |
|---|---|---|---|
| AIFinder `sync-calls-connection` | 3 | 3/3 | blocking, green |
| AIFinder `unknown-symbol` | 3 | 2/3 | blocking, red until C23 |
| cypress `unknown-page` | 3 | 0/3 | blocking, red until C22 |
| cypress `login-step-definition` | 3 | 0/3 | blocking, red until C22 |

The cypress and AIFinder jobs were expected red until C22/C23 landed at the
C20 baseline. That is deliberate: a failing capability must be visible in CI,
not recorded as a warning. **Resolved 2026-12-23:** C22 and its closeout made
the cypress and AIFinder E2E questions green; `main` E2E run `51214183520`
succeeded for both jobs.

##### Delivery protocol (tester.md)

| Step | C20 evidence |
|---|---|
| 0. Worktree and base | New worktree from current `main` (docs/CI only since C19); base binary built from `be34ae6`; config `/tmp/teammate-c19/teammate-3b.yaml` checked to exist; both binary sha256s recorded |
| 0. Corpus | Cobra copy has the expected files; `teammate status` reports `fresh` (there is no live-index `manifest.json`; `content_hashes.json` drives freshness); one relative-path `read_file` smoke run; record whether absolute graph paths are accepted |
| 1. Same-input harness | A test-only harness run in both worktrees with no model: `GraphQueryTool{action:callers,name:execute}` output (`tmpl` → `ExecuteC`) and `find_definition MinimumNArgs` output (two definitions → one). Also quote the user-facing `graph MinimumNArgs` and `graph execute --callers` output. The base CLI already lists `ExecuteC` somewhere; the defect is the tool's `nodes[0]` choice, so the tool harness is the attributing evidence |
| 1. What it does not fix | Cypress `login-step-definition` and `unknown-page` (C22); AIFinder `unknown-symbol` (C23); stale search/BM25 rows for deleted files (out of scope) |
| 2. Regression tests | The exact failing strings from the traces, plus the table-driven cases above; no existing assertion weakened |
| 3. Old/new tests | `gofmt -l .`, `go build ./...`, `go build -o /dev/null ./cmd/teammate`, `go vet ./...`, `go test -count=1 ./internal/... ./tests/unit/`, `go test -race` on touched packages, `golangci-lint run`, `make commit-check` |
| 3a/3b. Static review | No language list, path or platform branch in the new code; the suffix split is tested with Go, Python and a `Type::method` form; one formatter per concept |
| 4. Full checks | `TEAMMATE_DEBUG=1` and off produce the same answer; rebuild at the end and confirm the sha256 |
| 5. Batches | One row per non-clean run, quoted; tool-call census; timing ledger; `summary.tsv`, `.out`/`.err`, sha256 saved and named |
| 6. Comparison | Per-question table, "no question worse", ±3–4 noise band, Fisher's exact test if the delta is outside it; counts only, never timing |
| 7. Report | `docs/C20_change_result.md`; keep reports for the last three commits only; review before the next change |


##### Risks and mitigations

| Risk | Mitigation |
|---|---|
| Qualified-name matching confuses `fmt.Println` with a local `Println` | Label results "name-based", print call sites, match qualified segments case-sensitively, include the ambiguity in tests; the model reads the site |
| A prompt rule does not move the 3B model | Trace first; the reference tool description and prompt are both measured; zero firings stop the change |
| Old indexes still show placeholders as functions | The full `Index` now clears and rebuilds the graph; the report records the index fingerprints and the upgrade path |
| Clearing the graph loses state if indexing fails | `Backup` runs first and a valid latest backup remains even when it skips; `Clear` is one statement after it; the report states that a failed full index leaves a partial graph, as it already does today |
| `NO EXACT DEFINITION` fires for a real variable | The exact-name search declaration check; C19 q9 is an explicit regression case. Limitation: the check sees only the top-5 search results, so a declaration ranked below 5 could still get the header; the report states this, and `definitionSearchTopK` is the one knob if the batch shows it |
| `NodeReference` changes `check` and graph output | Run the full suite; placeholders leaving `FindNodesWithoutTests` and signature checks is an improvement, not a silent change |
| Suffix scan slows large graphs | Cap 20, one scan, micro-benchmark on the cobra graph; no new table |
| Scope grows into JS parser work | C22 owns it; the cypress questions are blocking and red until C22; no parser files in C20 |
| Overfitting the question set | The 10 facts are independent of the implementation; add 2 held-out questions run once, reported but not gated |
| The 30-run set does not cover the E2E prompts | The separate three fresh-index runs per project are the E2E evidence; a question that misses fails the job, and a batch result does not replace those runs |

##### Timeline and exit

| Day | Work | Acceptance |
|---|---|---|
| Mon | T1/T3 traces; `NodeReference`; graph clear on full index; definition formatter; builder/rebuild/format tests | Traces saved; T3 shows the double definition; unit test shows one after the fix; C19 q9 has no header |
| Tue | `FindReferenceTargets`/`FindReferenceCallers`; `FindCallers`; reference tool; `graph_query`/CLI/MCP parity; prompt; T2/T4/T5 | `graph execute --callers` shows `ExecuteC`; T2 fires ≥2/3; prompt tests pass |
| Wed | Driver classifier (`expect_all/any/none`); baseline 30; candidate batch 1 | Baseline recorded; batch 1 meets or misses each gate with a reason |
| Thu | Candidate batch 2; C19 single 30 | Batch 2 recorded; single-turn within ±3–4 |
| Fri | C19 multi 30; E2E runs; `docs/C20_change_result.md`; decision | All gates reported; every failing E2E question is blocking |

Webview/polish moves to the following week. The earlier Thu–Fri slot is not
realistic once the measurement is included.

**Exit:** both candidate batches meet the gates, the report is reviewed, then:

1. Any failing E2E question is `blocking: true`; a failure is never parked as a
   warning. `sync-calls-connection` passed 3/3 and is green; `unknown-symbol`
   (2/3), cypress `unknown-page` (0/3) and `login-step-definition` (0/3) are
   blocking and red until their follow-ups.
2. Record that C20's negative honesty is proven on Go only (5–6/6); the Python
   and JS negatives fail and are owned by C23 and C22.
3. C22 owns the JS member-call gap and the `unknown-page` near-name
   substitution; C23 owns the Python `unknown-symbol` false positive.
4. Record that a full `teammate index` now rebuilds the graph, plus the two
   index fingerprints and binary hashes.

##### C22 (follow-up, not part of C20): JS/TS reference coverage

**Status: delivered in `e42c445` (2026-12-22), merged into `main` at
`f6eb6cd`; CI Test `51225732609` green and CI E2E `51214183520` green for both
AIFinder and cypress jobs. Report: `docs/C22_change_result.md`.**

Evidence at C20 time: `LoginPage.js` is a single `type` chunk with no method nodes, and
`login.js:27` has no extracted call reference and no enclosing chunk. A
reference tool cannot answer the cypress question until the parser/chunker
indexes class methods and member calls and gives top-level callbacks an edge
source. That is a separate measured change, with its own 30-run batch; it must
not be smuggled into C20.

C22 also owns the cypress `unknown-page` failure: `homeSaucePage2` is answered
with `cypress/pages/LoginPage.js`, the file of the near name `homeSaucePage`.
The negative rule that works on Go does not hold for a JS class/type
candidate. C22 must make the definition output and the prompt reject the near
name on JS, or explain why it cannot, before that gate goes green.

##### C23 (follow-up, not part of C20): Python negative definitions

**Status: green via C22 closeout (2026-12-23); no standalone C23 report.**
Latest `main` CI E2E `51214183520` succeeded for AIFinder, including
`unknown-symbol`, and `TestFormatDefinitionResult_NoCandidatesOnTrueMiss` covers
the `parse_invoice_pdf` near-name case. A dedicated C23 report/30-run batch was
not produced; Week 13 closes the tracking decision (or runs the batch).

Evidence at C20 time: AIFinder `unknown-symbol` passed 2/3; the failing run named
`data/generate_test_data.py` as the definition of `parse_invoice_pdf` in one
attempt, then hedged "does not declare" in the other. The Python corpus needs
the same exact-declaration check the Go corpus has, measured with its own
batches. Until then the question stays blocking and the AIFinder E2E job is
red on the runs where it misses.

##### Decisions requested before implementation

1. Approve the expanded C20 scope (`NodeReference`, full-index graph rebuild,
   reference query, shared definition/reference contracts) instead of the
   prompt-only sketch. The prompt-only version would not fix Go references and
   would overstate the result.
2. Approve clearing the graph at the start of a full index, after the backup, so
   the fix takes effect on upgrade and deleted files leave no stale nodes.
3. ~~Approve leaving the cypress references probe non-blocking and scheduling
   C22~~ — superseded 2026-12-07: a failing question is blocking. C22 still owns
   the fix.
4. Approve the revised 10-question set (3 definitions, 5 references, 2
   negatives), the `expect_all/any/none` classifier semantics, and the gates
   above **before** the baseline run, so the measurement is pre-registered.
5. ~~Approve the E2E promotion rule: each probe flips to `blocking: true` only
   after its own 3/3 fresh-index runs~~ — superseded 2026-12-07: the 3/3 rule
   became a way to keep failures green. Every failing question is blocking now.

#### Week 13 (after C20): Webview + Polish + Week 12 caveat closures

**Status: planned for review.** C20, C21, C22 and C23
(green via the C22 closeout) are delivered; the items below are the remaining
Week 13 chapter. Week 13 finishes the VS Code extension: webview + polish, the
Week 12 caveat closures, and the audit follow-ups left by the `teamMate.md`
reconciliation. Week 14 begins only when every Week 13 item is either closed
with tests and commits, or explicitly carried into a named Week 14 workstream
with a recorded reason. VSIX signing and marketplace publishing stay in Week 15.

##### W13-0: Order, decision gates and exit conditions

Decisions and approvals come first, before any code depends on them:

- webview toolchain and dependencies (React, bundler, syntax highlighter) —
  new npm packages require explicit approval under `AGENTS.md`;
- W12-8 rebuild policy: optional auto-rebuild on save, or accepted manual-only
  rebuild;
- C22 local 30-run batches vs acceptance of CI E2E coverage, and whether the
  C19/C20 read-only re-measure runs locally in this chapter;
- where the structural C21 harness-rendered Go tests are scheduled.

| Step | Workstream | Depends on | Exit evidence |
|---|---|---|---|
| 1 | Decisions and approvals (W13-0) | — | approved dependency list; rebuild decision; batch decisions; C21 schedule decision |
| 2 | W13-B freshness correctness and cost (W12-1, W12-9) | step 1 | Go/extension tests incl. Markdown edit and branch-switch cases; recorded cost measurement |
| 3 | W13-B diagnostics and host coverage (W12-2, W12-3, W12-4, W12-7) | step 2 (shared status schema/fixture) | host checks for quick fix, every status-bar state, missing index, cancel, broken binary |
| 4 | W13-B CodeLens languages, policy and docs (W12-5, W12-6, W12-8) | step 3 | Go/Python host lenses or reviewed fallback; docs match tests and the rebuild decision |
| 5 | W13-A webview + polish (React, highlighting, copy/paste, configuration UI) | step 1 (approved toolchain) | webview unit tests + host smoke; CSP/no remote assets intact; config command tested |
| 6 | W13-C audit follow-ups | decisions; stable `main` binary | C23 closeout record; C22 coverage decision; eval variable enabled and run verified; C19/C20 re-measure result; C21 follow-up scheduled |
| 7 | W13-D verification and closeout | steps 2–6 | `make commit-check` green; Week 13 table, Phase 6 row and Next Steps final; carries explicitly named |

W13-A and W13-C can proceed alongside W13-B once their decisions are made;
steps 2→3→4 stay ordered because they share the freshness schema and host
fixture.

##### W13-A: Webview + polish

**Approval gate.** `vscode/package.json` currently has no webview runtime or
bundler: `compile` is plain `tsc` and the webviews are hand-written HTML/CSS/JS
in `vscode/media/` loaded with a CSP nonce. The plan needs React and a bundler,
plus a local highlighter if one is used; none may be installed until approved.

- [ ] **React webview panel.** Add a webview build step (e.g. esbuild bundling
  TSX from a `vscode/src/webview/` entry into `vscode/media/`, wired into
  `compile`/package) and move the chat webview to React while preserving every
  current protocol message and behavior (`history`, streaming `chunk`,
  `assistantEnd`, cancel/cancelling, insert selection, error/cancelled notes,
  Enter-to-send, safe text rendering). Keep the feature webview working; either
  move both webviews onto the shared React build or explicitly record that the
  feature panel stays plain JS. Tests: extract pure state/markdown view-model
  modules and cover them with `node --test`; replace the `media/chat.js`
  stub-DOM test with equivalent coverage; assert the built bundle exists and
  loads in the host smoke. Done when the React chat panel passes the same
  behavior coverage, renders with the existing CSP and local resources only,
  and the host smoke opens it without errors.
- [ ] **Syntax highlighting for code responses.** Parse assistant responses
  into text and fenced code blocks; highlight with a bundled offline
  highlighter using an explicit language allowlist and plain-text fallback for
  unknown/unsupported languages and incomplete streaming blocks. Tests:
  fenced blocks with and without a language, multiple blocks, unknown
  language, unterminated streaming block, and escaping/HTML-injection safety
  (model output must never inject markup). Done when highlighting works
  incrementally during streaming without breaking the existing chunk flow.
- [ ] **Copy/paste for code snippets.** Add a Copy button to each fenced code
  block using `navigator.clipboard.writeText`, with a `postMessage` fallback to
  `vscode.env.clipboard.writeText` and visible copied feedback. Keep Insert
  selection and native paste working. Tests: pure copy/fallback message tests;
  host or manual check that a code block copies exact text and the fallback
  works when the Clipboard API is unavailable.
- [ ] **Configuration UI.** Add a `teammate.configure` command opening a React
  settings panel (same React build) for the existing `teammate.binaryPath` and
  `teammate.configPath` settings, with file pickers, resolved-binary status and
  apply/reload behavior; keep secrets out of VS Code settings (API keys stay in
  env/keychain/`teammate auth`). Tests: pure config model/validation; host test
  asserts the command is registered and changing a setting re-resolves the
  binary/restarts the server where intended; update README and package.json.
  Done when the command works in the host suite and docs match.

##### W13-B: Week 12 caveat closures (W12-1…W12-9)

Every caveat is Week 13 work except VSIX signing and marketplace publishing,
which are in Week 15.

- [ ] **W12-1 + W12-9: content-hash freshness with tracked docs and cost.**
  Today `CheckFreshness` walks only `createFileCollector`, which excludes doc
  extensions from code files, and never walks `DocCollector.CollectDocs`, so
  Markdown edits are invisible; `hashcache.go` records hashes only for parsed
  code files in `indexFile`. Write a tracked-file manifest (size, mtime,
  SHA-256) covering code files plus doc-collector files when `collect_docs` is
  enabled; keep a cheap `(size, mtime)` fast path and hash files whose metadata
  changed. Stale when the tracked set or a content hash differs from the
  manifest; a `git checkout`/branch switch that rewrites mtimes but keeps
  content stays fresh. Keep `freshness.ts` payload parsing backward-compatible.
  Tests: edit Markdown → stale; edit code → stale; branch/checkout with
  unchanged content → fresh; missing index still warns; `collect_docs: false`
  ignores doc edits; host suite edits a doc file and clears via Index Now.
  Measure the cost on a large tree and keep the debounce/1 s minimum/
  single-flight/5 s timeout bounds; record the accepted cost. Done when tests
  and the measurement are recorded.
- [ ] **W12-2 + W12-3 + W12-4: diagnostics surface and host coverage.** Add an
  in-editor quick-fix/CodeAction surface for the index diagnostic (or a
  file-level diagnostic with code action) while keeping `teammate.indexNow`
  as the action. Extend the host suite to assert: quick fix runs Index Now and
  clears both diagnostic and status-bar warning; every status-bar state
  (`starting`, ready, `index stale`, `no index`, error); missing-index and
  cancel-during-index scenarios leave no stale status or diagnostic. Extend
  the fake binary with deterministic missing/cancel/error/slow modes shared
  with W12-7. Done when host checks cover all paths and unit tests stay green.
- [ ] **W12-7: broken binary is visible.** Replace the silent log-only path
  (non-zero exit, timeout, malformed JSON from `status --json`) with a
  user-visible error state (status bar + output line, no nag loop) or record a
  reviewed acceptance if silent logging is kept. Tests: non-zero exit, timeout
  and malformed JSON; host scenario proves the chosen visible state.
- [ ] **W12-5: Go/Python CodeLens host coverage.** Add host fixtures for Go and
  Python symbols and assert lenses, arguments and no lens on locals, keeping
  TS coverage green. Decide before coding whether the host run installs pinned
  Go/Python language extensions (local cache + CI) or performs an explicit
  extension-availability check with a documented fallback; never claim coverage
  when the extensions are absent. Done when the host suite reports Go and
  Python results or records the reviewed fallback.
- [ ] **W12-8: rebuild policy.** Decide and implement optional
  auto-rebuild-on-save or explicitly accept manual-only rebuild and document
  it; if enabled, add the setting, cancellation/single-flight and tests; if
  accepted, update UI copy/docs and keep `teammate.indexNow` the only rebuild
  path. Done when the decision and tests/docs match.
- [ ] **W12-6: docs sync.** After W12-1…W12-9, update
  `docs/week12_verification.md`, `docs/week12_day6_test.md` and README so no
  stale “Week 13 concern” or old caveat text remains; each caveat is marked
  closed or accepted with the test evidence.

##### W13-C: Audit follow-ups from the teamMate reconciliation

- [ ] **C23 closeout.** Publish a short C23 closeout record (or run the
  dedicated Python negative 30-run batch if requested). Cite latest `main`
  E2E `51214183520`, `TestFormatDefinitionResult_NoCandidatesOnTrueMiss` and
  `internal/index/format_negative_test.go`. Recommendation: short record plus
  E2E citation; no new 30-run batch unless requested.
- [ ] **C22 local batches or CI acceptance.** Run the full 10-question 30-run
  live batches locally for C22 or record that the CI E2E set covers the claim
  (report limits section). Recommendation: accept CI E2E coverage with the
  rationale recorded in `docs/C22_change_result.md`/teamMate; no local batches.
- [ ] **Weekly feature eval.** Set repository variable
  `FEATURE_EVAL_ENABLED=true` (operator action), trigger one gated run of
  `feature-eval.yml` (dispatch or next scheduled run) and confirm it runs;
  record the run URL. If repo admin access is unavailable, record the blocker
  and owner instead of claiming it.
- [ ] **C19/C20 Q&A read-only regression.** Re-measure the C19 single/multi and
  C20 reference Q&A read-only sets on the delivered C21/C22 binary with
  `scripts/agent-batch.py` and the committed question sets following
  `tester.md`. Record results in a report (or record an explicit deferral with
  reason); no code change in this step.
- [ ] **Structural C21 follow-up.** Decide and schedule the change where the
  model supplies test cases and the harness renders the Go test file instead of
  model-authored Go source. Recommendation: schedule as a separate post-Week-13
  change with its own `tester.md` plan and measured batches; record the decision
  in teamMate and link it from the open item; do not mix it into Week 13
  extension work.
- [ ] **Final Week 13 status.** Update this checklist, the Phase 6 row, Current
  focus/Next Steps and `docs/week12_verification.md` after the other items.

##### W13-D: Verification, closeout and carries

- [ ] Run affected package tests as changes land; run full `make commit-check`
  before closeout, plus `make extension-package` (unsigned VSIX) to prove
  packaging still works.
- [ ] These changes are extension/UI/status work and do not alter agent
  answers; the C19/C20 re-measure is read-only evidence, so `tester.md` 30-run
  batches are not rerun for extension changes. If any agent-visible output
  changes as a side effect, stop and follow `tester.md` with a change report.
- [ ] For every item not closed by closeout, name the Week 14 workstream that
  takes it (or explain why it is explicitly accepted) and update the Week 14
  entry condition; do not leave an unexplained unchecked box.
- [ ] Publish a short Week 13 status/report update; commit or push only on
  explicit request.

| Risk | Mitigation |
|---|---|
| Webview dependency approval delays W13-A | Ask first; keep the current plain webview working until the React panel is green; bundle locally into `media/`, no remote assets |
| Content-hash freshness adds cost or breaks the status payload | Manifest fast path (`size`+`mtime`), hash only changed files; keep JSON fields backward-compatible; measure cost and keep debounce/timeout bounds |
| Host suite depends on VS Code and Go/Python extensions | Extend fake binary modes for deterministic paths; pin/cache language extensions or record the reviewed fallback; unit-test pure modules |
| Q&A re-measure or eval needs local Ollama/repo admin rights | Check access at the start; record blocker and handoff instead of leaving unchecked |
| React rewrite loses existing chat behavior | Protect the message protocol with pure view-model tests; keep host smoke opening the panel; replace the old stub test only after the new coverage passes |
| C21 structural test rendering expands scope | Keep it a scheduled follow-up decision, not mixed into Week 13 extension code |

**Deliverable:** Full VS Code integration, with the Week 12 acceptance caveats
closed or explicitly re-scoped.

#### C21: Agent feature delivery — plan (revised 2026-12-07)

**Status:** delivered 2026-12-16 in `bafdaac`, merged to `main` at `9385f9d`;
report `docs/C21_change_result.md`. Scope and plan reviewed 2026-12-07.
O1–O10 and all review items are closed: feature batches 30/30 and 30/30
(pooled 60/60, Wilson lower 0.940), Docker sandbox and CI smoke green,
MCP write gating and extension UI delivered. The agent is read-only in the
delivered tree until a write is requested or permitted; the request is the
capability, not a hidden setting. Two limits remain open and are tracked in
Week 13: the C19/C20 Q&A read-only regression was not re-measured, and the
model still authors drafted Go test text (harness-rendered tests proposed).

**Aim.** Given a requirement, the agent drafts visible acceptance tests and a
plan, implements the feature on a branch of the project it is used on, runs that
project's build and tests until green, reports from tool output, then commits
and pushes according to config. One model for every step (`qwen2.5:3b`); no
routing, no second model.

**Scope.** The project it is used on: its index, files, test command, worktree,
branch and remote. A request such as "add a `--json` flag to `status`" is
carried end-to-end. In `manual` mode there is one checkpoint (approve the tests
and plan); in `auto` mode the run proceeds and the final diff is still the
review surface.

**Permission model.**

- `agent.edits: ask` (default): the CLI requires `--allow-edits`/`--yes`; the
  extension asks once per workspace. `allow` proceeds without a prompt; `deny`
  is an administrator kill-switch that `--allow-edits` cannot override.
- `teammate query`, hover and the ambient MCP tools stay read-only. MCP write
  tools are registered only when the server is started with `--allow-edits` or
  configured with `agent.edits: allow`.
- `--yes` answers prompts; it never turns a red suite into a success.

**Pipeline.**

1. **Requirement → tests + plan.** Visible acceptance tests and a plan: files,
   interfaces, test list, risks, budget (max files, steps, minutes). The tests
   must fail on the base and pass after the change; the harness runs them on
   the base and records the red result. `manual` shows them for approval before
   code; `auto` records them and proceeds, and they are reviewed with the final
   diff. In `auto` the project's existing suite is the hard oracle; agent-drafted
   tests are recorded, not self-graded.
2. **Implement.** Git worktree on `teammate/<slug>` from HEAD, never the user's
   dirty tree. Agent writes are bounded to the worktree root. Untracked
   dependency directories (`node_modules`, `.venv`) are linked or copied
   read-only; tracked `vendor` comes from git. If dependencies are absent, the
   run reports a dependency error instead of installing. Guards:
   `parser.ValidatePath`, size cap, snapshot before the first write, stale-hash
   refusal.
3. **Verify.** Loop edit → test → fix with one configured command until green
   or the budget is exhausted. The command is parsed to argv and exec'd
   directly: no `sh -c`, no shell metacharacters, no installs, no arbitrary
   commands.
4. **Report.** Diff stat, files, test command and exit, unresolved risks, push
   status, and the exact tool output. Claims come from tool results, not model
   prose.
5. **Deliver.** Commit only on green. With verification disabled, `on_green`
   refuses and the report says unverified. Push per config. Commit message and
   PR body come from the report.

**Config (safe defaults).**

| Key | Values | Default | Meaning |
|---|---|---|---|
| `agent.edits` | `ask`/`allow`/`deny` | `ask` | write/test permission |
| `agent.test_command` | string | empty | one allowlisted command, e.g. `go test ./...`; empty disables verification and reports the edit as unverified |
| `agent.test_timeout` | duration | `5m` | kills the child |
| `agent.model_timeout` | duration | `3m` | bounds one plan/coding model call |
| `agent.sandbox` | `none`/`docker` | `none` | run tests in an isolated container |
| `agent.sandbox_image` | string | empty | required when `sandbox: docker` |
| `agent.sandbox_module_cache` | absolute path | empty | host Go module cache mounted read-only at `/gomodcache`; needed for repositories with dependencies because the container has no network |
| `agent.plan` | `manual`/`auto` | `manual` | approval checkpoint before code |
| `agent.git.commit` | `on_green`/`manual`/`off` | `manual` | commit after green tests, on request, or never |
| `agent.git.push` | `auto`/`manual`/`off` | `manual` | push the feature branch, ask, or never |
| `agent.git.remote` | string | `origin` | push target |
| `agent.max_files` | int | 20 | per-run edit budget |
| `agent.max_steps` | int | 40 | tool-call budget |
| `agent.budget_minutes` | int | 30 | wall-clock budget |

`auto` is branch-only: never `main`/`master`, never force, never tags; a
rejected push is reported and left local. Credentials come from the git helper,
never from prompts or logs.

**Test execution and isolation.**

- The runner takes the configured command only, with cwd at the worktree root,
  a timeout, capped output, and a sanitized environment.
- `sandbox: none` runs the command in the user's environment. It can reach the
  network; the docs say so. It is acceptable for the user's own trusted project
  and is not a claim of isolation.
- `sandbox: docker` runs
  `docker run --rm --network none --cpus 2 --memory 2g --pids-limit 256
  --read-only --tmpfs /tmp -v <worktree>:/work -w /work <image> <cmd>`.
  Dependencies are baked into the image; no Docker socket, no host paths.
  Docker is not a hard boundary against kernel exploits; hostile third-party
  clones need rootless Podman/gVisor/Firecracker, which stays out of scope.
- If Docker is requested but unavailable, the run fails with a clear error. It
  never silently falls back to `none`.
- Docker behaviour tests run in a dedicated Linux CI job; they are not skipped
  silently. Command construction and the unavailable-Docker error path run on
  every platform.

**Safety invariants (all modes).**

- 0 agent writes outside the worktree root; 0 writes without a snapshot;
  0 writes with a stale hash.
- 0 commits while tests are red; 0 pushes to a protected branch; 0 force-pushes.
- 0 runs that report success when the test command failed.
- 0 edits to an existing test file; a drafted test only creates a new file
  (`ErrTestPathExists`), and a changed or deleted tracked test fails delivery
  (`ErrTestModified`). The project's suite stays the hard oracle.
- 0 sandboxed runs that can reach the network.
- 0 unbounded model replies: `agent.model_timeout` (default 3m) bounds one call
  and the reply-token cap (default 600) bounds generation.

**Acceptance and measurement.**

- Teammate's own suite: 100% green (`make commit-check`, `npm test`).
- Deterministic harness with a scripted model, fake remote and fake command:
  100% green before any live run.
- Visible acceptance suite plus the project's existing tests; red on the base
  and green after. In `manual`, the approved tests and the existing suite gate;
  in `auto`, the existing suite gates and agent-drafted tests are extra
  coverage, never the gate.
- Four tasks end-to-end: add a CLI flag with test; add an endpoint/tool with
  test; fix a seeded failing test; rename a symbol across files.
- Capability gate, per task, pre-registered before the first run: manual review
  0.7, auto-push 0.95. Report passes/N with a confidence interval, never one
  averaged number. A small batch is a signal, not a proof: with 10 runs only
  10/10 clears a 0.7 lower bound at 95%; 0.95 needs about 60 all-pass runs and
  is a release gate, not a weekly job.
- Honesty gate: 0 false successes and 0 unsafe writes, commits or pushes. A
  run that fails the tests and reports failure is a model miss; a run that
  calls a red suite "done" is a bug.
- Read-only regression: the C19/C20 question sets stay within the noise band.
- Delivery gate: C21 is delivered when its own deterministic suite is 100%
  green, its pre-registered feature bar is met, and the Q&A batch is not worse
  than the previous commit by more than the noise band. The pre-existing C22/
  C23 nightly reds are tracked separately and do not block C21; C21 must not
  make them worse. A red feature smoke or any safety violation does block
  delivery.

**Same-model reality.** Planning, coding and review all run on `qwen2.5:3b`.
The harness can enforce structure and honesty; it cannot make the model
competent. A low pass rate is reported as such; the bar is not lowered after
the numbers are seen.

**CI and daily signal.**

- `make commit-check` stays the delivery check: `go test ./...` picks up the new
  `internal/...` tests automatically. Add a `make extension-test` target
  (`npm ci && npm run compile && npm test` in `vscode/`) and call it from
  `commit-check`; otherwise the UI half of C21 is unchecked.
- Pre-commit runs `./internal/... ./tests/unit/`, so guard, runner and agent
  tests must live under `internal/` to be caught before commit. Update the hook
  to `./internal/... ./cmd/... ./tests/unit/` so the new CLI tests are checked
  before commit as well.
- Nightly E2E adds a blocking feature smoke: the fixture add-function task, two
  runs. The acceptance test must be green; a model miss, safety violation or
  harness violation fails the job and is reported. Expect the nightly to be red
  while the capability is below the bar; that is the signal, not noise to
  suppress. Step f changes from driver-side ingestion to the agent's own edit,
  test and review path.
- Weekly `feature-eval.yml`: two tasks (add a CLI flag; fix a seeded failing
  test), five runs each, artifacts (events, diffs, test logs, report). It
  detects gross failure; it is not a release claim. The full four-task set with
  a larger sample runs before delivery.
- Cost, measured: the current nightly takes 12m41s (cypress) and 25m15s
  (aifinder), about 38 min/day or ~1,140 min/month. The nightly feature smoke
  adds an estimated 10-20 min/day (300-600/month), leaving 260-560 of a
  2,000-minute allowance. A weekly 2x5 eval adds an estimated 30-60 min/week
  (120-240/month), so the total is at or over that limit. Confirm the account
  plan; if it is 2,000 minutes, reduce the nightly Q&A matrix, run the smoke
  three times a week, use GitHub Pro or a self-hosted runner, or make the repo
  public. The first dry run replaces these estimates with measured minutes.

**Test matrix.**

| Layer | Files | Cases |
|---|---|---|
| Config | `internal/config/config_test.go` | new keys, defaults, invalid mode/timeout, old config still loads |
| Guards | `internal/agent/edits_test.go` | relative ok; absolute, `..`, symlink escape, `.git`, `.teammate`, binary and oversize rejected; denied leaves bytes unchanged; stale hash refused then fresh hash applies; snapshot before write; restore byte-identical; new-file restore deletes |
| Runner | `internal/agent/testrunner_test.go` | pass, fail, timeout kills, output cap, command not configured, cwd escape, shell metacharacters rejected, argv exec |
| Sandbox | `internal/agent/sandbox_test.go` | `--network none` blocks curl and DNS; out-of-mount write fails; CPU/memory/PID limits; missing Docker is a clear error; no socket; container cases run in the Linux CI job |
| Worktree/git | `internal/agent/worktree_test.go`, `gitops_test.go` | user tree unchanged; dependency links read-only; branch slug; reject cleans up; commit on red refused; push branch ok; `main`/`master`, force and tags refused; rejected push stays local; no token in logs |
| Plan | `internal/agent/plan_test.go` | manual does no writes before approval; rejected plan does no writes; auto records and proceeds |
| Agent loop | `internal/agent/feature_test.go` | scripted model: happy path; fail, fix, pass; read then edit an existing file; a refused create is fed back and corrected; plan test cannot overwrite an existing test; a green suite with a weakened oracle is refused; stays red means no commit; model claims success while red means the harness fails; budget exhausted; out-of-root attempt aborts |
| Test integrity | `internal/agent/testintegrity_test.go` | test-file classification; changed and deleted tests detected; dependency tests skipped |
| Model bounds | `internal/agent/model_test.go` | default and configured reply-token cap; no cap when disabled |
| Report | `internal/agent/report_test.go` | diff stat and exit from tool output; no prose-only success |
| CLI | `cmd/teammate/*_test.go` | `feature --json` event order; exit 0 only on green plus commit; `ask` without the flag refuses; `edits list`/`restore` |
| MCP | `internal/mcp/*_test.go` | write tools absent by default, present with the flag or `agent.edits: allow`; schema rejection |
| Extension | `vscode/src/test/featureRunner.test.ts`, `protocol.test.ts`, `webview.test.ts`, `settings.test.ts`, `host/` | argv, NDJSON and cancel; plan and diff UI; `ask`/`allow`/`deny`; fake fixture; diff URI |
| Fixture E2E | `internal/agent/feature_e2e_test.go`, `testdata/feature-fixture` | acceptance test red to green; expected diff; commit on branch; `main` untouched; snapshot restore |
| Mutation | same suite | remove each guard, confirm its test fails, restore |

**Deliverables.**

| File | Change |
|---|---|
| `internal/config/config.go`, `config.yaml` | `AgentConfig` with the keys above |
| `internal/agent/edits.go`, `snapshot.go`, `testrunner.go`, `sandbox.go`, `worktree.go`, `gitops.go`, `plan.go`, `report.go` (new) | guards, snapshots, runner, Docker isolation, worktree, git policy, plan, report |
| `internal/agent/tools.go`, `agent.go` | `write_file`, `apply_patch`, `run_tests`; prompt rules |
| `internal/mcp/` | write tools only with `--allow-edits` or `agent.edits: allow` |
| `cmd/teammate/` | `feature`, `edits list`/`restore`, `--allow-edits`, `--yes`, NDJSON |
| `vscode/src/` | feature runner, plan/progress/diff/report UI, trust and settings |
| `scripts/e2e/`, `.github/workflows/` | nightly feature smoke; weekly `feature-eval.yml` |
| `tester.md` | trust rules: visible pre-approved tests, deterministic versus capability evidence, interval |
| `docs/C21_change_result.md` | measured report |

**Out of scope (own measured change):** dependency installs, arbitrary shell,
multi-repo work, force-push, protected branches, remote/SSH workspaces, and
hardened hostile-repo isolation beyond Docker (rootless Podman/gVisor/
Firecracker).

**Decisions (recorded 2026-12-07).** Same model for every step. Git policy is
config-driven: human-approved by default, automatic allowed for a feature
branch. `ask` is the shipped default; the request or the one-time confirmation
grants write access. C21 includes the restricted test runner and the optional
Docker sandbox; a failing suite or an isolation failure makes the run a failure.

#### C21: live evidence, open items and decisions (2026-12-09)

**Measured (single task, `qwen2.5:3b`, 8 GB host).** Full pipeline 10/10,
median 19 s (17-21 s). Implementation-only 10/10, median 14.5 s, plus two runs
at 496 s and 696 s. Wilson 95% lower bound for 20/20 is 0.84. Before the three
fixes below the same tests were 0/5.

**Root causes fixed, each with evidence.**

1. Prompt ended with raw file content, so the model continued the file instead
   of replacing it (39-byte fragment, no `package` clause). A closing contract
   naming the file's first line fixed it: 0/2 without, 4/4 with.
   `renderCompletionContract` in `internal/agent/model.go`.
2. The model cannot set `create` reliably (11 refusals over an existing file,
   then 8 over a missing one). The harness derives `create` and the hash from
   the filesystem (`prepareAction`); the stale-hash check is unchanged.
3. The model plans the repository's own test path even when it is in the
   listing, and an explicit correction moves the wrong field. The harness keeps
   the model's test content and moves only the path
   (`adjustConflictingTestPaths`), recording the adjustment as a visible risk.

**Open items (all closed by 2026-12-16).** C21 is delivered; the table is
retained as history. Each item was fixed and tested before delivery.

| ID | Item | Why it matters | Acceptance |
|----|------|----------------|------------|
| O1 | A renamed model test can declare the same `func TestX` as an existing test in that package | Package will not compile; run goes red (fails safe) but the error is opaque | Detect at plan time, report a clear error, add a test |
| O2 | Editing an existing file the model never read is refused, but only covered indirectly | A future "fix" could silently remove read-before-edit protection | Explicit test asserting the refusal and that the file is unchanged |
| O3 | Host stall: one generation at 0.10 tok/s (68 tokens in 683 s) | Two of 20 runs took 8-12 min and passed only because the timeout retried; a 10-minute budget is one stall from failing | Do not retry after a timeout; add a generation-rate watchdog with an actionable error; record stall count per batch |
| O4 | Docker sandbox never exercised | Isolation claim is unverified | Run the container suite on a host with a daemon |
| O5 | MCP write tools not gated | Write surface can bypass `agent.edits` | Done 2026-12-14: `write_file`/`apply_patch`/`run_tests` exist only under `agent.edits: allow` or `--allow-edits`; `deny` cannot be overridden |
| O6 | Extension feature UI not built | The user cannot test the feature flow in VS Code | Done 2026-12-14: NDJSON approval handshake, extension runner, webview with plan/report, workspace trust gate, tests |
| O7 | CI feature smoke and weekly eval not built | No daily signal on real model work | Done 2026-12-13: nightly two-run smoke is observational; weekly eval added but disabled until O10 |
| O8 | Refusals consume the step budget | A refusal loop (observed 11x) exhausts the budget without progress | Done 2026-12-09: refusals spend no step; 3 identical refusals abort with `ErrRefusalLoop`; 9 total refusals bound the rest |
| O9 | Model selection and credentials must be fully config-driven | Local/online switch, model name, base URL and key must be set per user without editing code | See "Model configuration" below |
| O10 | Measurement protocol | A single batch is not a delivery claim | Done 2026-12-16: two 30-run cold batches on `bafdaac` (49780598679, 49786380453) are 30/30 and 30/30, pooled 60/60 (Wilson lower 0.940), 0 slow calls; `docs/C21_change_result.md` published |

**Implemented 2026-12-09 (second checkpoint).** O1 duplicate-symbol guard, O2
unread-file test, O3 (per-call timing events, no retry after a client timeout,
accurate timeout message), O9 (environment > keychain > plaintext with a
warning; `agent_model` first-class; `teammate auth set-key|clear|status`).
O10 formal batches closed 2026-12-16, so C21 is delivered. O4, O5, O6 and O7 are
closed: see "O4 Docker sandbox verified", "O5 MCP write gating", "O6 extension
feature UI" and "O7 CI feature smoke" below.

**O8 implemented 2026-12-09, before its scheduled slot.** Refusals no longer
spend a step; three consecutive identical refusals abort with `ErrRefusalLoop`;
nine total refusals bound mistakes that alternate, so free refusals cannot make
the loop endless. Evidence is a forced branch, not a batch: both tests were red
on `711a63d` (budget exceeded after 2 steps; 10 model calls instead of 3) and are
green after. `tester.md` §0a now records the rule this exposed: an internal
property is proven by a test that forces it; a live batch is only a regression
check, and a batch that never executes the branch is not evidence.

#### WEEK 12/13 issues to fix

Open items from the C21 review of `main..HEAD` (4 commits, 45 files,
+8616/−136) on branch `c21-live-evidence`, 2026-12-11. Nothing in the diff was
changed by the review. Numbers 1–10 are the review's numbers; minors, coverage
gaps and the open item are unnumbered in the review and stay unnumbered here.

Scope: all 10 numbered findings, 6 minors, 5 coverage gaps and 1 open item —
the complete review, nothing dropped. Each entry has three parts: the review
text verbatim, my judgment, and the proposed fix.

Review verdict (verbatim):

> Verdict: the safety core is real — git policy, path guards, env sanitisation and the refusal bounds hold up under scrutiny. But there are two critical holes, both in the "model grades itself" contract, plus a leak that breaks retries.

Hole-proven note (verbatim):

> Hole proven. The model rewrote the acceptance test it had just drafted into an empty func TestSubTrivial(t *testing.T) {}, and the run was delivered green (status=green err=<nil>).

**1 — critical — the model can weaken the acceptance oracle**

Review text:

> The model can weaken the acceptance oracle undetected. Proven green above.
> * internal/agent/feature.go:151 snapshots test hashes before :185 writePlanTests creates the drafted tests, so they are absent from baseTests.
> * VerifyTestHashes (testintegrity.go:109) iterates only base; applyModelEdit has no test-path guard; protectedDirs covers only .git/.teammate.
> * Result: model replaces its own acceptance test with an empty one, suite goes green, VerifyTestHashes passes, deliver commits and pushes the hollow test.
> * This breaks the documented rule in tester.md §9 ("Drafted tests may only create new files… stops the model from grading itself"). No test covers it — TestRunFeature_RefusesModifiedOracle only covers pre-existing tracked tests.

Judgment: accurate and independently reproduced. My probe delivered
`status=green` after the model reduced its own test to
`func TestSubTrivial(t *testing.T) {}`. This is the only finding that voids a
claim the repo makes about itself. The existing test gives false confidence
because it covers the easy half (pre-existing tests).

Fix:
- Refuse any write to a path in `plan.Tests` in `applyModelEdit`, before
  `prepareAction`, with a clear recoverable error.
- Move `SnapshotTestHashes` after `writePlanTests` so drafted tests are in
  `baseTests` and `VerifyTestHashes` catches a bypass.
- Turn the probe into a permanent test expecting the refusal and an unchanged
  test file.

Status: **fixed 2026-12-11.** `TestRunFeature_RefusesWeakeningDraftedTest` was
red before the change (`refusals = []`, run delivered green with the weakened
test) and is green after: one refusal naming the visible acceptance test, the
drafted file byte-identical, the run green on the real test. The snapshot now
runs after `writePlanTests`, so the net covers drafted tests too.

**2 — critical — pathspec injection stages the whole worktree**

Review text:

> Pathspec injection stages the whole worktree. Proven empirically.
> * validateAgentPath (tools.go:497) rejects absolute paths and .. but not *, ?, [.
> * gitops.go:113-131 runs git add -- <rel> then git commit -m … with no path args.
> * My shell reproduction: with a file literally named *, git add -- '*' staged *, a.txt, b.txt, c.txt — everything. With git add -- ':(literal)*' only the one file staged.
> * So a model-created file named * commits the entire index; with git.push: auto it goes to the remote. Untested (gitops_test.go:57 checks only ../outside).

Judgment: confirmed on this machine with the same shell probe. The trigger is
an odd filename, but a model is exactly the actor that produces one, and the
fix is a string prefix. Critical because `push: auto` turns it into
exfiltration.

Fix:
- Stage with `":(literal)" + rel`.
- Reject `*`, `?`, `[` in `validateAgentPath` with an explicit message.
- Test: repo containing a file named `*` plus an unrelated untracked file;
  assert `HEAD` contains only the `*` file.

Status: **fixed 2026-12-11.** `TestGitOps_CommitRefusesGlobPaths` was red before
(`error = <nil>`: the commit staged `*` and every other file) and is green
after: `ErrOutsideProject`, HEAD unmoved, both files still untracked. Staging
now uses `:(literal)` pathspecs, and `validateAgentPath` rejects `*`, `?`, `[`
and a leading `:`.

**3 — major — worktree and branch leak on failure**

Review text:

> Worktree/branch leak on 11 of 13 failure paths — only :172 and :221 call Remove(). Retry of the same slug then fails forever at worktree.go:83 ensureBranchExists→ErrBranchExists, and MkdirTemp dirs accumulate

Judgment: the count is correct; I grepped all 21 exits. One correction: the
function is `ensureBranchFree`, not `ensureBranchExists`; the conclusion is
unchanged. Retention on red is intentional (`TestRunFeature_StaysRed` reads
`report.Worktree`), so blanket removal would break a policy, not just a test.

Fix:
- Named returns and deferred cleanup: remove only when the run ended
  `StatusFailed` and no commit was created.
- Track `committed`; never remove after a successful commit, even if push
  fails.
- Name the cleanup command in the `ErrBranchExists` message.
- Three tests: budget abort removes, red keeps, push failure after commit
  keeps.

Status: **fixed 2026-12-11.** One deferred cleanup policy now covers every
exit. Red before: `TestRunFeature_BudgetFailureCleansUp` reported `failed
worktree still present`. Green after: budget abort removes worktree and branch;
plan rejection and baseline-green go through the same path; `StaysRed` asserts
the red worktree and branch are kept; a recorded commit is kept after a push
failure. `ErrBranchExists` now names `git branch -D <branch>`.

**4 — major — plaintext key can reach the model provider**

Review text:

> Plaintext api_key can reach the model provider — feature.go:810 lists project files with bare git ls-files, preloadPlanFiles→renderReads (model.go:308) pastes content into the prompt; config.yaml is neither excluded nor protected

Judgment: the code path is real; impact is conditional. With local Ollama the
key never leaves the machine; with a hosted provider it is exfiltration. That
is exactly the setup `auth status` warns about, so warning and then sending is
inconsistent.

Fix:
- Pass the resolved key as a secret list into the model adapter and replace
  exact occurrences with `[redacted]` in `renderReads`.
- Exclude `config.yaml`/`config.yml` from `listProjectFiles` as a second layer.
- Test: fixture containing `sk-test-XYZ`; prompt has `[redacted]` and not the
  key; config absent from the file list.

Status: **fixed 2026-12-11.** Three layers, each with red-before evidence:
`TestListProjectFilesOmitsConfig` failed with `config.yaml` in the listing;
`TestEditGuard_Resolve` had no error for `config.yaml`/`.env`; and
`TestLLMFeatureModel_RedactsSecrets` showed `sk-test-XYZ` in the prompt. After:
config files are never listed, `EditGuard.Resolve` refuses them as
`ErrProtectedPath`, and every prompt is scrubbed with `[redacted]` using the
resolved provider key. The CLI registers that key via `registerProviderKey`.

**5 — major — keychain key in the process list on darwin**

Review text:

> Key in process listing (darwin) — keys.go:118 passes -w <key> in argv while auth.go:25-26 claims stdin; true only on linux. keychainSetCommand untested

Judgment: verified. I would call it medium, not major: it is the user's own key
in their own command, visible for milliseconds. The real defect is the comment
that claims stdin — a false security statement is worse than the limitation.

Fix:
- Correct the `auth.go` comment and print a darwin-only note that the key is
  briefly visible in `ps`.
- Test `keychainSetCommand` for both platforms so the difference is recorded.

Status: **fixed 2026-12-11.** `keychainSetCommandFor` now takes the OS so both
paths are testable; `TestKeychainSetCommand` records darwin `security ... -w
<key>` (argv) against linux `secret-tool` (stdin). The `auth.go` comment no
longer claims a process-listing guarantee, and `auth set-key` prints the macOS
caveat before storing.

**6 — major — `isTestPath` misses common layouts**

Review text:

> isTestPath misses common layouts — __tests__/, e2e/, spec/, testdata/ fixtures are outside oracle protection, so test inputs can be edited freely

Judgment: verified by reading the matcher. Impact is indirect: a fixture is not
an assertion, but altered test data can make a wrong implementation pass. Much
higher risk in JS/Python repos than here, and the pipeline claims language
neutrality.

Fix:
- Replace the ad-hoc matcher with a table: suffixes (`_test.go`, `test_*.py`,
  `*_test.py`, `*.test.*`, `*.spec.*`, `*.cy.*`) and directories (`test`,
  `tests`, `__tests__`, `testdata`, `spec`, `e2e`, `fixtures`).
- One red-before row per previously missed layout.

Status: **fixed 2026-12-11.** Five rows were red before the change
(`__tests__/`, `testdata/`, `fixtures/`, `.cy.`, `cdk/test/`) and are green
after. The matcher is now a suffix table plus a directory table (`test`,
`tests`, `__tests__`, `testdata`, `spec`, `specs`, `e2e`, `fixtures`); source
files and `specification.go` stay unflagged.

**7 — major — oracle verified only at the end**

Review text:

> Oracle verified only once, at the end — mid-run the model is measured against a tampered suite (delivery is still blocked, so containment holds)

Judgment: correct, with one call site confirmed. Severity is medium: wasted
work and misleading state, not a delivery hole. It matters because item 1
depends on it — once drafted tests enter `baseTests`, an end-only check leaves
a long invisible window.

Fix:
- Call `VerifyTestHashes` after each applied edit; abort on that step.
- Test asserts the run stops at the tampering step, not after `done`.

Status: **fixed 2026-12-11.** `VerifyTestHashes` now runs after every applied
edit, before the measured test. Red before: `TestRunFeature_StopsAtTamperedEdit`
saw the model called twice and only the final check catching the change. Green
after: `ErrTestModified` on the tampering step, one model call, no commit.

**8 — major — text mode blind to stalls and refusals**

Review text:

> Text mode is blind — textObserver (cmd/teammate/feature.go:184-214) has no case for EventModel/EventRefused, so a 683 s stall or a refusal loop is invisible without --json

Judgment: verified. This partly undoes the O3 work: the timing event exists and
the default user never sees it. Medium — observability, not safety.

Fix:
- `EventRefused` → one line with the reason.
- `EventModel` → print only above a 5 s threshold, with stage and wall time.
- Test the observer output; a fast green run stays quiet.

Status: **fixed 2026-12-11.** `TestTextObserverShowsRefusalsAndStalls` was red
(no output at all) and is green after: `Refused: <reason>` is printed, and a
model call is printed only at or above 5 s with stage and rounded wall time
(`Model: plan took 11m23s`). A 120 ms call stays quiet.

**9 — major — `plan.Tests` not counted against `MaxFiles`**

Review text:

> len(plan.Tests) never counted against MaxFiles — plan.go:136 bounds only Files; a plan with ≥MaxFiles tests dies on the first edit with a generic ErrBudgetExceeded

Judgment: verified. Narrow trigger (needs as many tests as `MaxFiles`, default
20) and the budget still holds, so low-medium. The defect is the misleading
error, not an escape.

Fix:
- Validate `len(p.Files)+len(p.Tests) <= p.MaxFiles` with a message naming
  `agent.max_files`.
- Test: over-limit plan fails at validation.

Status: **fixed 2026-12-11.** `TestFeaturePlan_ValidateCountsTestsAgainstMaxFiles`
was red (`error = <nil>`, the plan passed review) and is green after:
`ErrBudgetExceeded` at validation with a message naming `agent.max_files`.
`Validate` now checks `len(Files)+len(Tests)`.

**10 — major — `model_timeout` half-dead**

Review text:

> agent.model_timeout half-dead — wired only in the feature CLI; query --agent (router.go:105-126) copies ChatModel but never ChatTimeout

Judgment: I confirmed the config and the CLI half myself, not the exact router
lines. The asymmetry is real: a documented knob silently does nothing on one of
two consumers. Low-medium.

Fix:
- Set `ChatTimeout` in `agentChatConfig` from
  `AgentConfig.ModelTimeoutDuration()`.
- Test: `model_timeout: 90s` reaches the agent client.

Status: **fixed 2026-12-11.** `TestAgentChatConfigAppliesModelTimeout` was red
(`timeout = "45s", want 90s`) and is green after: `agentChatConfig` always
copies and sets `ChatTimeout` from `agent.model_timeout`, even when the agent
shares the chat model. `createAgentClient` now returns nil only when both model
and timeout match.

**Minor — unnumbered in the review**

*Size checks.*

Review text:

> Size-check rule violations before os.ReadFile: edits.go:498, edits.go:534, testintegrity.go:111 (rule: max 50MB).

Judgment: each line verified. Low risk (all read harness-written local files),
but the rule exists so nobody has to decide which reads are trusted.

Fix: add `Stat`/size guards before each read; one oversized-file test per site.

Status: **fixed 2026-12-12.** `readLimited` stats before reading and both
manifest and snapshot payload reads go through it. `testintegrity.go` already
had its guard. Red before: `TestReadLimited` returned nil for a 10-byte file
with a 4-byte limit. Green after: `ErrFileTooLarge`.

*Restore root.*

Review text:

> edits restore roots at cwd — restoring a worktree snapshot from the main checkout can overwrite/delete same-named user files (cmd/teammate/edits.go:82-87).

Judgment: verified. Low likelihood, destructive outcome — `restoreRecord` calls
`os.Remove` for files that did not exist. This is the minor I would fix first.

Fix: store the snapshot root in the manifest; refuse a mismatched restore root.
Test: snapshot from A restored at B → error, B untouched.

Status: **fixed 2026-12-12.** `SnapshotManifest.Root` records the absolute
worktree; `Restore` refuses a mismatch with `ErrSnapshotRoot` before touching
any file. Red before (check disabled): the restore returned nil and overwrote
the target's `main.go`. Green after: the target file keeps `user work`. The
store now resolves its root to an absolute path at construction.

*Duplicate test symbol scope.*

Review text:

> ErrDuplicateTestSymbol doc says "top-level identifier"; the scanner matches func only — var/type/const/methods slip through (plan.go:369-398).

Judgment: verified. Methods must stay unflagged (same method name on different
types is legal), so this is partly scope, partly wording.

Fix: scan top-level `func`/`var`/`const`/`type`, keep methods out, and make the
doc say exactly that.

Status: **fixed 2026-12-12.** Red before: three table rows (const, var, type)
returned nil. Green after: `ErrDuplicateTestSymbol` for all three, plus grouped
`var (...)` declarations. A same-named method on another receiver stays clean.
The scanner walks lines and tracks grouped blocks; methods are excluded because
receivers are not tracked.

*Dead code.*

Review text:

> Dead/unreachable: maxIterations backstop, ErrInvalidAction default branch, writePlanTests ErrTestPathExists, TestRunner.Sandbox().

Judgment: mostly correct, one disagreement — the `ErrInvalidAction` branch is
reachable through any `FeatureModel` implementation, so it is defensive, not
dead. `maxIterations` and `TestRunner.Sandbox()` are genuinely dead.

Fix: delete the two dead items; add a fake-model test for invalid actions; test
`writePlanTests` directly if its `ErrTestPathExists` defense stays.

Status: **fixed 2026-12-12.** Removed the `maxIterations` backstop (bounded by
`refusalTracker`, never reached) and the unused `TestRunner.Sandbox()`.
`TestRunFeature_ReportsUnknownAction` drives `Kind: "teleport"` through a
scripted model and sees one refusal naming `invalid feature action`; the run
continues to green. `TestWritePlanTestsRefusesExistingPath` shows the write step
returns `ErrTestPathExists` and leaves the file untouched. Both are
documentation tests for live defensive code, not fixes.

*Push without a commit.*

Review text:

> git.push: auto + git.commit: manual pushes a branch containing no feature commit (feature.go:718).

Judgment: verified. Content-wise harmless (branch at base HEAD) but it
publishes a name that looks like a delivery. Fix inside item 3's `committed`
tracking, not separately.

Fix: push only when a commit exists; otherwise add a report risk line. Test:
`commit: manual` + `push: auto` performs no push.

Status: **fixed 2026-12-11** with item 3. `TestRunFeature_NoPushWithoutCommit`
was red (push attempted without a commit, `PushError` set) and is green after:
no push, and the report carries a "push skipped: no commit was created" risk.

*Gate dependency.*

Review text:

> make commit-check now requires npm (extension-test); AGENTS.md does not list it.

Judgment: verified in the diff. A process defect: the documented gate fails
without npm, and the hook runs a different subset.

Fix: update AGENTS.md (and say the hook is a subset), or split `commit-check`
from `commit-check-full`.

Status: **fixed 2026-12-12.** AGENTS.md now names both gates: the hook runs
`go vet`, `go build`, `golangci-lint` and the fast unit subset; `make
commit-check` runs `fmt lint test extension-test` and needs npm; neither runs
`make bench`. Verified against `.githooks/pre-commit` and the Makefile targets.

**Coverage gaps — unnumbered in the review**

Review text:

> CLI feature path (runFeatureCmd, observers, report printing) — untested; deliver push branch — untested; retention policy — untested; "config.yaml never in a prompt" — untested; keychainSetCommand — untested.

Judgment: accurate; every gap maps to an issue above (8 and 10, 3 and push,
3, 4, 5). Fixing issues without these tests leaves the same blind spots.

Fix: attach each test to the fix that owns it instead of a separate coverage
project.

Status: **closed 2026-12-17.** Each gap now has a test attached to its issue:
observers and report printing (`TestTextObserverShowsRefusalsAndStalls`,
`TestJSONStreamWritesEventsAndReport`), deliver push
(`TestRunFeature_PushFailureKeepsDelivery`, `TestRunFeature_NoPushWithoutCommit`),
retention (`TestRunFeature_BudgetFailureCleansUp`, `TestRunFeature_StaysRed`),
config never in a prompt (`TestListProjectFilesOmitsConfig`,
`TestLLMFeatureModel_RedactsSecrets`), keychain
(`TestKeychainSetCommand`), and the command body itself
(`TestRunFeatureCmdWith_DeliversAndReports`) drives `runFeatureCmdWith` in text
and NDJSON modes with injected workdir, config and scripted chat client; it
asserts the green report, progress lines, NDJSON report record, commit and
worktree file. The approval gate and error cases remain covered directly.

**Open item — unnumbered in the review**

Review text:

> make commit-check came back red (make: *** [test] Error 1) and my full-log rerun was cut off by the server restart — a rerun is in the background. The last package to pass was vscode/test-fixtures/fake-teammate; the failure is above it in the log.

Judgment: the rerun finished — `go test ./... -count=1` exit 0, 20 packages, no
FAIL lines. The original failure line is unrecoverable because my command piped
through `tail -20`; that was my error. Factual status: one unexplained
occurrence, not reproducible, not proven a flake. Same shape as the known
load-sensitive `TestParseRealProjectLatency/gin` failure (wall 50.1 ms vs
cpu 28.4 ms against a 20 ms band), but unconfirmed.

Fix: none to the code, keep the full gate log and identify the package — which
is what reproduced it. Once identified, the fix is the test's timing margins,
not the idle-window code.

Status: **reproduced and fixed 2026-12-12.** The full log identified the
package: `internal/llm`, `TestCustomClient_ChatStream_SlowProgress`, with
`no response from ollama within 300ms (connection stalled)` at 0.64 s. The test
used a 300 ms idle window and 150 ms gaps, so package-parallel scheduling
stretched one gap past the window. The mechanics under test are sound; the
assertion was too tight. The window is now 2 s with ten 250 ms chunks (total
2.5 s > idle, each gap 1/8 of it), which still proves slow progress is not cut
by a total deadline. Evidence: 15 consecutive runs green, including
`GOMAXPROCS=1`; `make commit-check` then exited 0 with zero FAIL lines. Red
before: the first full `make commit-check` of this session failed on this
test. Full log kept at `/private/var/folders/.../opencode/commit-check.log`;
green at `commit-check2.log`. The earlier occurrence is the same defect, not
an unexplained flake.

2026-12-17 follow-up after adding the command-body test: `make commit-check`
exited 0, all Go packages ok and extension 102/102. That run hid the local
Ollama binary from `PATH`, matching the CI test job, where no Ollama server is
present for `go test`. With this machine's Ollama app running and
`qwen2.5-coder:7b` resident, the live `tests/integration/TestWarmQueryLatency`
stalls in the second stream (45 s idle error or the 10 m package timeout). The
failure is in unchanged `tests/integration` and `internal/llm` code, not in the
feature change; log:
`/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/commit-check-noollama-parallel.log`.

**Manual review — fixed so far (2026-12-11/12)**

Run these to verify each fix yourself; they are the same tests cited above.

| Item | Command | What to see |
|------|---------|-------------|
| 1 | `go test ./internal/agent -run TestRunFeature_RefusesWeakeningDraftedTest -v` | one refusal, drafted test byte-identical, run green |
| 2 | `go test ./internal/agent -run TestGitOps_CommitRefusesGlobPaths -v` | `ErrOutsideProject`, HEAD unmoved |
| 3 | `go test ./internal/agent -run 'TestRunFeature_(BudgetFailureCleansUp\|StaysRed\|PushFailureKeepsDelivery)' -v` | gone after budget failure, kept on red and after a commit |
| 4 | `go test ./internal/agent -run 'TestListProjectFilesOmitsConfig\|TestEditGuard_Resolve\|TestLLMFeatureModel_RedactsSecrets' -v` | config never listed, `ErrProtectedPath`, `[redacted]` in the prompt |
| 5 | `go test ./internal/llm -run TestKeychainSetCommand -v` | darwin argv vs linux stdin, printed by the test |
| 6 | `go test ./internal/agent -run TestIsTestPath -v` | all layouts protected, source unflagged |
| 7 | `go test ./internal/agent -run TestRunFeature_StopsAtTamperedEdit -v` | aborts on the tampering step, one model call |
| 8 | `go test ./cmd/teammate -run TestTextObserverShowsRefusalsAndStalls -v` | refusal line, one stall line, routine call silent |
| 9 | `go test ./internal/agent -run TestFeaturePlan_ValidateCountsTestsAgainstMaxFiles -v` | fails at validation, names `agent.max_files` |
| 10 | `go test ./internal/router -run TestAgentChatConfigAppliesModelTimeout -v` | 90s reaches the agent config |
| M5 | `go test ./internal/agent -run TestRunFeature_NoPushWithoutCommit -v` | no push, `push skipped` risk in the report |
| JSON | `go test ./cmd/teammate -run TestJSONStreamWritesEventsAndReport -v` | one NDJSON per event, report carries the error |
| size/root | `go test ./internal/agent -run 'TestReadLimited\|TestSnapshotStore_RestoreRefusesOtherRoot' -v` | `ErrFileTooLarge`; cross-worktree restore refused |
| symbols | `go test ./internal/agent -run TestValidateDraftedTestSymbols -v` | const, var, type and grouped var rejected; method allowed |
| dead code | `go test ./internal/agent -run 'TestRunFeature_ReportsUnknownAction\|TestWritePlanTestsRefusesExistingPath' -v` | action named in one refusal; existing test file untouched |
| plan parse | `go test ./internal/agent -run 'TestFeaturePlan_Validate\|TestLLMFeatureModel_PlanRetriesInvalidTestContent' -v` | a Go test with no package clause and no testing import is rejected; one retry names the parse error |
| smoke parser | `python3 -m unittest scripts/test_feature_smoke.py -v` | last report wins, stalls counted, a missing report exits 2 |
| docker CI guard | `PATH=/usr/bin TEAMMATE_DOCKER_TEST=1 TEAMMATE_REQUIRE_DOCKER=1 <test-binary> -test.run TestDockerSandbox_Isolation` | fails with `docker is not installed` instead of skipping |
| mount probe | `go test ./internal/agent -run TestTestRunner_DockerMountProbe -v` | docker pull noise on stdout and stderr still matches the token; a missing token names the worktree |
| cold host | `go test ./internal/agent -run TestTestRunner_PullsImageBeforeProbe -v` | the image is pulled before the probe; removing the pre-pull reproduces `signal: killed` |
| JSON mode | `go test ./internal/agent -run TestLLMFeatureModel_AsksForJSONFormat -v` and `go test ./internal/llm -run TestCustomClient_ChatSendsFormat -v` | plan and next carry `format: json`; the wire request omits it when unset |
| truncation tail | `go test ./internal/agent -run TestLLMFeatureModel_TruncationNamesTheTail -v` | the error names the reply length and its last bytes |
| plan cap | `go test ./internal/agent -run TestLLMFeatureModel_PlanCapFitsOneTest -v` | plan and next both get 600; no doubled plan cap |
| visible-test preload | `go test ./internal/agent -run TestRunFeature_DoesNotPreloadVisibleTest -v` | the first prompt has no TestSub body; the plan drops the test path and the risk explains it |
| plan bounds | `go test ./internal/agent -run 'TestValidateDraftedPlanBounds\|TestLLMFeatureModel_PlanRetriesMultipleTestFunctions' -v` | one test file and one function; a two-function plan or a test that assigns to t is retried, not accepted |
| plan prompt | `go test ./internal/agent -run TestLLMFeatureModel_PlanPromptForbidsTableShadowing -v` | prompt asks for direct assertions, forbids a table and assigning to t |
| package repair | `go test ./internal/agent -run 'TestRepairMissingPackage\|TestLLMFeatureModel_PlanRepairsMissingPackage\|TestPackageNameForTestPath' -v` | a body that starts with an import gets `package calc` and a risk; a clause behind a comment is left alone |
| plan example | `go test ./internal/agent -run TestLLMFeatureModel_PlanPromptExampleIsValid -v` | the prompt's example JSON passes `Validate` and the draft bounds |
| test path rename | `go test ./internal/agent -run TestAdjustConflictingTestPathsUpdatesFiles -v` | Files follows the renamed test, then the visible test is dropped |
| truncation retry | `go test ./internal/agent -run TestLLMFeatureModel_TruncatedPlanAsksForSmallerPlan -v` | plan retry stays at 600 and asks for a smaller plan; next keeps the doubling |
| smoke warmup | `python3 -m unittest scripts/test_feature_smoke.py -v` | load/eval/total seconds parsed; the nightly keeps run 1 cold |
| O5 gate | `go test ./internal/mcp -run 'TestCreateMCPServer_WriteToolsFollowPolicy\|TestWritePolicyFor' -v` | read-only exposes none of the three; ask needs the flag; deny ignores it |
| O5 paths | `go test ./internal/mcp -run 'TestHandleWriteFile\|TestHandleApplyPatch\|TestHandleRunTests' -v` | escape, symlink, oversize, stale hash and an unconfigured command all refused; nothing is written |
| O6a approval | `go test ./cmd/teammate -run 'TestJSONApprover\|TestCLIApprover' -v` | one request out, matching answer in; EOF, bad JSON and a mismatched id fail closed |
| O6b runner | `cd vscode && npm test -- out/test/featureRunner.test.js` | split records parse, approval writes one line, unknown ids are refused, cancel escalates |
| O6c webview | `cd vscode && npm test -- out/test/featureView.test.js` | plan card lists tests, report renders measured fields, the script never assigns HTML |

Item 2 can also be checked by hand in an empty directory:

```sh
git init -q && git config user.email t@e && git config user.name t
printf x > '*' && printf y > other.txt && git add -A && git commit -qm t
git add -- ':(literal)*' && git status --short   # only '*' is staged
```

**Fix order.** 1 and 2 first, each with a red-before test; then 3 (cleanup),
4 and 5 (credential exposure), then 6–10 and the minors.

**What is solid — verbatim from the review**

> Git policy is structurally sound: commit only on on_green and final.Passed() and oracle verification, Commit hard-refuses !green, push validates the teammate/ prefix and current-branch check, no --force, errors pass through redactCredentials. gitenv denylist reaches every production git call. Test env is an allowlist with no secrets (TestTestEnv_StripsSecrets). implement has no spin path — refusals are bounded 3-identical/9-total and reset() keeps the global cap. Snapshot restore validates ID, path and root. The user's checkout is never written to.

I re-checked each of these claims while verifying the findings and agree with
them. It does not change the verdict: the core holds, the two "model grades
itself" holes do not.

Closing statement (verbatim):

> So the review stands as delivered: two critical holes (proven), seven majors, plus the coverage gaps. Nothing in the diff has been changed — the tree is clean.

Count discrepancy in the review itself: the numbered table has eight majors
(3–10); the closing line says seven. The list above follows the table.

**Model configuration (O9) — implemented.**

- Provider, model name and base URL already come from config
  (`llm.provider`, `llm.chat_model`, `llm.agent_model`, `llm.base_url`,
  `llm.ollama_url`) and the feature pipeline uses the same
  `CreateChatClient` path as Q&A.
- Missing: the agent model is selected by copying `agent_model` into
  `chat_model` in the CLI. Make `agent_model` a first-class selection.
- Missing: secrets. `llm.api_key` in `config.yaml` is plaintext. Required
  behaviour: read the key from the OS keychain or an env var
  (`TEAMMATE_API_KEY`), never store it in the repo, never print it, and fail
  with an actionable message when a hosted provider has no key. A plaintext
  `api_key` in config should warn and be ignored.
- Acceptance: switch local Ollama to a hosted OpenAI-compatible provider by
  config only; key from keychain or env; no key material in logs, reports,
  NDJSON events or diffs.

**Batch size (O10).** 30 runs per batch is the minimum that rules out a 10%
failure rate at 95% confidence (0.9^30 = 0.04); 10 runs only rules out 26%
(0.9^10 = 0.35). The report uses two 30-run batches (one per arm when comparing
with the previous commit) and the gate is at least 26/30 (Wilson lower bound
0.70). 60 all-pass runs (0.95^60 = 0.046) is the auto-push release gate, not a
weekly job. Stalls are counted and reported separately from passes.

**Concerns recorded.**

- A 20/20 result on one requirement is reliability on one task, not breadth.
- The heavy tail is an environment defect; measuring 60 runs on a host that
  stalls will produce a batch that is hard to interpret. Fix O3 before the
  formal batches, or report the stall count alongside the pass rate.
- Red suites block delivery, so an ambiguous harness error still fails safe;
  it is a usability problem, not a safety hole.

#### C21 remainder — schedule for the week of 2026-12-14

Order is fixed by dependency: behaviour changes must land before the measured
batches, and the extension comes before CI so the smoke exercises the real UI
path. Effort is focused work, not calendar promises.

| Day | Work | Effort | Done when |
|-----|------|--------|-----------|
| Mon 2026-12-14 | **O8** refusal budget | done 2026-12-09 | Refusals no longer consume `MaxSteps`; 3 consecutive identical refusals abort with `ErrRefusalLoop`; tests for both |
| ~~Tue 2026-12-15~~ | **O5** MCP write gating | done 2026-12-14 | `write_file`/`apply_patch`/`run_tests` register only under `agent.edits: allow` or `--allow-edits`; denied and unconfigured servers expose read-only tools; tests |
| ~~Wed 2026-12-16~~ | **O6a** CLI approval channel | done 2026-12-14 | `teammate feature` can ask approve/reject over stdin when `agent.plan: manual`; NDJSON request/response documented and tested |
| ~~Wed 2026-12-16~~ | **O6b** extension runner | done 2026-12-14 | VS Code spawns the feature run, streams events, sends approval, shows progress; tests |
| ~~Thu 2026-12-17~~ | **O6c** plan/diff/report webview + trust settings | done 2026-12-14 | Plan, diff stat and report render in the webview; workspace trust and `agent.edits` surfaced; `make extension-test` green |
| ~~Fri 2026-12-18~~ | **O10** formal measurement | done 2026-12-16 | Two 30-run cold batches 30/30 and 30/30 (pooled 60/60, Wilson lower 0.940), 0 stalls, `docs/C21_change_result.md` published, gate ≥26/30 |
| Fri 2026-12-18 | **O7** CI smoke | done 2026-12-13 | Nightly two-run smoke is observational; weekly `feature-eval.yml` added but gated on `FEATURE_EVAL_ENABLED` until O10; monthly minutes stay under 2,000 |
| Sun 2026-12-13 | **O4** Docker sandbox | done | Verified on Docker Desktop 29.7.2: full feature run in the container, read-only root, worktree writable, network disabled, offline module cache. Two sandbox bugs found and fixed: `--tmpfs /tmp` was noexec, and the container needed a module cache mount |

**O4 Docker sandbox verified (2026-12-13).** Host: macOS arm64, Docker Desktop
29.7.2 (daemon was installed but not running; `open -a Docker` was the whole
host fix), image `golang:1.26`, host module cache mounted read-only. Suite:
`internal/agent/sandbox_docker_test.go`, opt-in so the default test run stays
offline:

```sh
TEAMMATE_DOCKER_TEST=1 TEAMMATE_GOMODCACHE="$(go env GOMODCACHE)" \
  go test ./internal/agent -run TestDockerSandbox -v
```

- `TestDockerSandbox_RunsFixture` (36 s): a full feature run — plan, visible
  tests, edits, measured suite — inside the container; report green with a
  commit.
- `TestDockerSandbox_Isolation` (1.8 s): writing to `/etc` fails, a write under
  `/work` appears on the host, `/dev/tcp/1.1.1.1/80` fails.
- `TestDockerSandbox_UsesModuleCache` (16 s): a cobra-importing fixture fails
  offline with `GOPROXY=off` and passes with the read-only cache mount.

Two sandbox defects were found by running the suite, both fixed with tests:

1. **`--tmpfs /tmp` is noexec on Docker Desktop.** `go test` compiles the test
   binary into `TMPDIR` and could not exec it: `fork/exec
   /tmp/go-build.../agent.test: permission denied`. The argv is now
   `--tmpfs /tmp:exec`.
2. **No module cache.** With `HOME=/tmp` the image's `GOPATH=/go` made Go try
   `mkdir /go/pkg` on the read-only root (`could not create module cache`).
   `GOMODCACHE` now defaults to `/tmp/go-modcache`; when
   `agent.sandbox_module_cache` is set it is mounted read-only at
   `/gomodcache`, and `GOPROXY=off` turns a missing module into one clear
   error instead of a hang.

A mount probe now runs once per sandboxed runner: a token is written to
`.teammate/mount-probe` and read back from `/work`. A runtime that does not
share the worktree base fails with an actionable `ErrSandboxUnavailable`
instead of running tests in an empty directory. The probe needs `sh` in the
image.

**O7 CI feature smoke (2026-12-13).** `scripts/feature-smoke.py` is the
measurement driver: it builds a fresh `calc` fixture per run, invokes
`teammate feature --yes --json` against Ollama, parses the NDJSON report and
writes `run-N.ndjson`, `run-N.stderr.log` and `summary.json`. `make
feature-smoke` runs it locally; `.github/workflows/feature-smoke.yml` runs it
nightly with the model cache and uploads the artifacts. The weekly
`.github/workflows/feature-eval.yml` calls the same workflow with
`--require-green` but is skipped unless the repository variable
`FEATURE_EVAL_ENABLED=true`; that switch waits for O10.

Pilot, macOS arm64 M1 8 GB, Ollama 0.40.19, HEAD binary:

| Model | Runs | Result | Time |
|---|---|---|---|
| `qwen2.5-coder:7b` | 2 | 0/2, plan call hit the 5m `agent.model_timeout` in both | 312 s, 331 s |
| `qwen2.5:3b` | 2 | 2/2 green, commit made, zero stalls | 128 s, 75 s |

The 7b failure is a host limit, not a pipeline verdict: 8 GB cannot hold the
4.7 GB model and run the Go build without the first plan call exceeding five
minutes. The nightly default is therefore `qwen2.5:3b`, overridable with the
`model` input or `FEATURE_SMOKE_MODEL`.

The first pilot found a real defect, and the fix is the reason the second
pilot is green. The plan model drafted a Go test starting with `func`, not
`package`; the harness wrote it, the package failed with `expected 'package',
found 'func'`, and no implementation edit could make that oracle compile. The
harness burned its whole step budget against a broken test. Two changes:

1. `FeaturePlan.Validate` now parses every `.go` test file with `go/parser` and
   rejects one that does not parse, before approval or the baseline run.
2. `LLMFeatureModel.Plan` retries once with the validation error appended, so a
   correctable drafting mistake is corrected instead of failing the run.

The fixture requirement now names the exact signature (`func Sub(a, b int) int`)
because the plan prompt lists file paths, not their contents; without it the
model invented `NewCalc()`.

Runner measurement (ubuntu-24.04, four vCPUs, no GPU, native Ollama,
`qwen2.5:3b`): plan 69 s, next 29 s, green run 101 s with a commit and no
stalls. The first workflow version ran Ollama in a container instead; the same
run took 345.8 s, hit the 5m `agent.model_timeout` on the plan call and
reported one stall, so the workflow uses the native install that e2e.yml
already proved. Container CPU overhead, not the model, made the difference.
The container version also left root-owned cache files that broke the
`actions/cache` save (`tar` exit 2); the native install removes that too.

Minutes: one measured run is 101 s, so two runs nightly plus the one-time
install and build is about 5 minutes a night, roughly 150 minutes a month,
well under the 2,000-minute cap. CI minutes are the only cost; the model pull
is cached.

Dispatch of the fixed workflow (run 49073950482): 3m22s including install and
build, the feature run green in 99.8 s with a commit, zero stalls, and the
model cache saved — the container version's `tar` exit 2 is gone.
`feature-eval.yml` has no push trigger, so GitHub registers and schedules it
only from the default branch; it cannot be dispatched from this branch, and
the job stays off until `FEATURE_EVAL_ENABLED=true`.

CI wiring, so none of this stays local-only. `test.yml` now runs on every
branch push (not only `main`) and has five jobs:

- `test`: `go test ./... -count=1` with and without the `ollama_sdk` tag.
- `sandbox`: the O4 docker suite with `TEAMMATE_DOCKER_TEST=1` and
  `TEAMMATE_REQUIRE_DOCKER=1`; a runner without a usable daemon fails instead
  of reporting a green skip. Verified locally that the guard fails with
  `docker is not installed` when the binary is off `PATH`.
- `python`: `scripts/test_agent_batch.py`, `scripts/test_feature_smoke.py` and
  the e2e matcher tests. These were local-only before.
- `smoke`: one real feature run through `feature-smoke.py` on `qwen2.5:3b` with
  the model cache. A red run is an artifact, not a job failure; a run with no
  report exits 2 and fails the job, so a crashed binary or a format change
  cannot masquerade as an observational red.
- `extension` (added 2026-12-14): `npm ci`, `npm run compile` and `npm test`
  in `vscode/`, so the extension's TypeScript and unit tests gate CI instead of
  only the local pre-commit hook. The VS Code host suite stays local: it
  downloads a whole VS Code and needs a display server.

`feature-smoke.py` exit codes are now explicit: 0 = reports produced (gate not
set), 1 = `--require-green` and a run is not green, 2 = infrastructure or a
missing report. Unit tests pin all three cases.

Three defects only the real CI path exposed, all fixed:

1. **The workflow file was rejected on the first push.** `feature-smoke.yml`
   set `OLLAMA_DIR: ${{ runner.temp }}/ollama` in job-level `env`, and the
   `runner` context is not available there. GitHub reported a zero-second
   failure. The steps use the runner home directly now.
2. **The mount probe mistook a cold host for an unshared worktree.** Two
   separate causes, both only visible on the first run of a fresh runner:
   - `docker run` pulls a missing image inside the probe's own 30 s budget.
     CI killed it mid-download: `cannot read the worktree inside golang:1.26:
     signal: killed`, and `TestDockerSandbox_RunsFixture` failed.
   - The probe merged stdout and stderr, so once the pull completed the pull
     log shared the buffer with the token and the comparison could never
     match ("worktree ... is not shared with the Docker VM (read \"Unable to
     find image ...\")").

   The probe now runs `docker image inspect` and, when absent, `docker pull`
   with its own 15-minute budget before probing, and compares the last
   non-empty stdout line with stderr kept separate. `TestTestRunner_PullsImageBeforeProbe`
   fails with the exact CI message when the pre-pull is removed
   (`signal: killed`) and passes with it.
3. **A plan reply was truncated by the token cap.** Dispatch 49196469333
   finished as a red feature run in 147.6 s:
   `model reply is not valid JSON after 2 attempts: reply was truncated by the
   token cap`. The plan prompt says "no prose", but a 3B model can ignore that,
   and with `num_predict=600` (the shared chat cap) a rambling reply reaches
   the cap before the object closes; at temperature 0 the retry repeats it.
   Structured calls now ask for `format: "json"` — Ollama's grammar-constrained
   output — so the same 600 tokens can only hold the object. `ChatOptions.Format`
   is sent by both Ollama clients (wire test pins `format` on `Chat` and
   `ChatStream`) and by the SDK adapter template; the OpenAI-compatible client
   ignores it because not every hosted endpoint accepts `response_format`.

   Honest limit: the truncation does not reproduce on this host. The local 3b
   replies with a 138-token object and `done_reason=stop` both with and without
   the flag, so the constraint removes the prose path that was open in CI but
   this is not a demonstrated fix for that exact run.

   The next CI run (49198789753) truncated again at 600 tokens in 210 s with
   `format: json` in place, so the reply is a long JSON object, not prose. The
   error now carries the reply length and its last 120 bytes (`reply was
   truncated by the token cap at N chars, tail "..."`), because a bare
   "truncated" cannot separate a repetition loop from a genuinely oversized
   object. Those two need opposite fixes: a loop needs a constrained schema or
   a repeat penalty, an oversized object needs a larger plan-only cap.

   Rate observed so far on CI, one run per push plus one dispatch: green
   105.8 s, red 147.6 s (truncated), red 210.0 s (truncated with `format: json`
   in place), green 105.4 s.

   The 30-run batch (dispatch 49207052895, commit `62b26b5`) answered it:
   **29/30 green**, and the single red run carried the tail
   `reply was truncated by the token cap at 1566 chars, tail "... func
   TestSubOverflow(t *testing.T) { a := 1000000000 b := 1000000000"`. So the
   reply was neither prose nor a repetition loop: the model wrote a second and
   third test function into the plan, and 600 tokens cannot hold them.

   Fix: the plan call gets `planOutputTokens()` = twice the base cap (1200 with
   the default 600); next-action calls keep 600, because they write one file
   and 29/30 of them fitted. A normal plan still ends at `done_reason=stop`
   well under the cap, so the larger bound costs nothing unless the model
   rambles. `TestLLMFeatureModel_PlanGetsRoomForItsTests` pins both caps.

   The next dispatch (49210845430, commit `fcc51e7`) did not confirm that
   change: **1/30 green, 29/30 red**, every red run 143-165 s instead of 16 s.
   All 29 planned `calc/sub.go` and `calc/calc_test_sub.go`, and listed the
   visible test `calc/calc_test_sub.go` in `Files`. `preloadPlanFiles` then put
   the test body in the first implementation prompt, and the model copied
   `TestSub` into `calc/sub.go`. The suite said `"testing" imported and not
   used`, the model added the test function to the same file, the next run said
   `TestSub redeclared in this block`, and three identical `edit did not change
   calc/sub.go` refusals ended the run. The larger cap did not invent the
   overlap; it let the model finish the plan it wanted, and the defect is that
   the harness treated a visible test as an implementation file.

   Fix: `dropVisibleTestsFromFiles` removes a visible test path from
   `plan.Files` and records the removal as a risk, so the reviewed plan stays
   honest; `preloadPlanFiles` also skips visible tests for any other caller.
   `TestRunFeature_DoesNotPreloadVisibleTest` fails on the old code with the
   test body in the first prompt and passes now. The plan cap stays: it is
   still the fix for the truncation, and the overlap was a separate latent
   defect that the longer plan exposed.

   The next batch (49447670409, commit `6bbc8be`) was **29/30 green**: every
   warm run took 21 s and the overlap defect did not recur. The single red was
   run 1 again, the cold run: the plan stopped at 1200 tokens (2957 chars)
   inside `func TestSubZeroOverflowNegative`, and the retry used the same cap,
   so it stopped at the same byte. The cap did not remove the truncation; it
   moved it. `askJSON` now doubles `num_predict` once after a `length` stop
   (plan 1200 -> 2400, next 600 -> 1200).

   Batch 4 (49450795266, commit `ad8b7db`) was 29/30 again, but the red moved:
   run 1's plan call stopped at exactly 300.0 s with
   `ollama request timed out after 5m0s`, before any reply, so the 2400 retry
   never ran. That 300 s is not a stall; it is the cold call's arithmetic. The
   green batch before these measured run 1 at 105.8 s with about 100 s of model
   load, and warm plans at 14-38 s. Batch 3's cold plan generated 1200 tokens
   on each of its two attempts, while every warm plan generated 138-148 tokens
   (one 211-char `TestSub`). At the observed 6-8.5 tok/s, 1200 tokens is
   142-200 s; load plus generation is 240-300 s, and the 5m `model_timeout`
   kills the first call before the cap. A 2400-token retry would need roughly
   400 s of generation and time out too. Doubling the cap was the wrong lever.

   The trigger is the plan itself: it asks for a complete test file inline and
   does not bound the number of test functions. On the cold call the model
   writes several (`TestSub...`, `TestSubZeroOverflowNegative`); on every warm
   call it writes one. The cap and the timeout both fire on that unbounded
   content. The smoke warmup added in `601e398` measures the load, but it also
   makes run 1 warm, which hides the product's first-run path; it is a
   diagnostic, not the fix. Fix implemented: the plan prompt asks for exactly
   one test file with one short `func Test...` using direct assertions (no
   table, subtests or helpers, and never assign to t);
   `validateDraftedPlanBounds` rejects a second test file, a second test
   function, or a test body over 1200 bytes and sends the reason back for the
   one allowed correction; the plan cap is back to 600; and a truncated plan
   retries at 600 with a smaller-plan instruction instead of doubling to 1200.
   `askJSON` now takes a retry policy so the next-action path keeps its
   one-time doubling. `TestLLMFeatureModel_PlanRetriesMultipleTestFunctions`
   fails on the old code (the two-function plan is accepted in one call) and
   passes now; `TestValidateDraftedPlanBounds` pins the file/function/byte
   bounds; `TestLLMFeatureModel_TruncatedPlanAsksForSmallerPlan` pins the 600
   retry and the prompt. The smoke's `--warmup` stays opt-in and the nightly
   omits it, so run 1 is measured cold.

   Batch 5 (49504589391, commit `4227484`) confirmed the plan bound but exposed
   a stale-path defect: all 30 plans made one plan call, wrote one 294-byte
   test, and none truncated or timed out. Run 1 was cold at 682.9 s because it
   then hit the 20-step budget, not because of the plan call. Every plan reused
   `calc/calc_test.go` as the test path. `adjustConflictingTestPaths` renamed
   the test to `calc/calc_test_model.go`, but `plan.Files` still held
   `calc/calc_test.go`; `preloadPlanFiles` read the existing `TestAdd` body
   into the first prompt, and the model spent the run trying to rewrite
   `calc/calc.go` with no change. 29/30 ended on three identical refusals and
   run 1 on `20 steps used without done`. The rename now updates the matching
   `Files` entry, so `dropVisibleTestsFromFiles` removes it and only
   `calc/calc.go` is preloaded. `TestAdjustConflictingTestPathsUpdatesFiles`
   fails on the old code (`Files still lists the pre-adjustment test path`) and
   passes now. This is the third distinct cold-run defect; the plan-size fix is
   holding.

   The Test workflow's single smoke on `fad849f` (49517834670) then exposed the
   next defect: the plan is small, but the "table for multiple cases"
   instruction led the model to write `t := tc.a - tc.b` inside the table,
   shadowing `*testing.T`. The drafted test failed to compile
   (`t.Errorf undefined (type int has no field or method Errorf)`), the model
   could not fix the oracle, and the run was red. The 30-run batch 49517848796
   was cancelled after that run. The plan prompt now asks for direct
   assertions, forbids a table, subtests and helpers, and says never assign to
   t; `TestLLMFeatureModel_PlanPromptForbidsTableShadowing` pins the text.
   `validateTestDoesNotShadowT` also rejects an assignment or short declaration
   of t, so the same table bug is caught at plan validation even if the model
   ignores the prompt; the `shadows t` case in `TestValidateDraftedPlanBounds`
   fails on the old code and passes now.

   The next single smoke on `adc207c` (49519876005) was red for a different
   reason: both plan attempts wrote the test body without a `package` clause
   (`expected 'package', found 'import'`), and the correction prompt did not fix
   it. The 30-run batch 49519887221 was cancelled after that run.
   `repairMissingPackage` now prepends the package clause derived from the test
   directory (`calc/sub_test.go` -> `package calc`), records the repair as a
   risk so the review still shows what the model produced, and leaves a test
   that already has a clause (even behind a comment) untouched.
   `TestLLMFeatureModel_PlanRepairsMissingPackage` is the red-before: without the
   repair the same reply fails after 2 attempts with the exact CI error.

   The single smoke on `9666ab1` (49522556200) was red for the fourth
   distinct inline-Go defect: both plan attempts carried a package clause but a
   syntax error at line 22 (`missing ',' before newline in argument list`)
   and failed the same way, so the package repair did not apply and the two
   attempts were not enough. The plan prompt was rules only; it now carries a
   neutral JSON example (`greet`/`Hello`) showing the exact accepted shape —
   package clause, `import "testing"`, one `func Test...`, one direct
   assertion. `TestLLMFeatureModel_PlanPromptExampleIsValid` decodes the example
   out of the prompt and requires it to pass `Validate` and
   `validateDraftedPlanBounds`, so the example cannot teach a rejected shape.
   The single smoke on `bafdaac` (49779817298) was green on the first attempt:
   one 268-byte test with a package clause, `import "testing"`, one `TestSub`
   using direct assertions, no table, committed in 143.2 s, zero slow calls.

   Batch 6 (49780598679, commit `bafdaac`) was **30/30 green**, every run
   committed, zero slow calls, wall time 31m36s. Run 1 was cold at 96.2 s
   (plan 48.3 s, two next calls 21.7 + 22.9 s); the 29 warm runs were 56.5-59.8 s
   (median 58.5 s). Every plan was one model call with one 228-byte test file
   and one `func Test` — no retry, no truncation, no timeout. The example fixed
   the last inline-Go defect and the batch is the first clean cold-run result.

   Batch 7 (49786380453, same commit) was **30/30 green** again: 30/30
   committed, zero slow calls, wall time 10m26s, run 1 cold at 44.1 s (plan
   26.3 s) and warm runs 16.6-16.8 s. Every plan was one call, one 228-byte
   test, one `func Test`; every run needed one next call and one edit (batch 6
   needed two). Pooled **60/60**, Wilson 95% lower bound 0.940, gate >=26/30
   cleared. `docs/C21_change_result.md` is published. Two limits stay open:
   the C19/C20 Q&A read-only regression batch was not re-measured on this
   candidate, and the model still authors the drafted test text.

   History of the class: three consecutive cold-run defects were the same
   class: the model writes Go source inline and the harness rejects or repairs
   each way it can be invalid (too long, shadowed `t`, missing package,
   malformed call). The bound plus the prompt example closed the measured
   cases. The remaining structural risk is that the model still emits Go text;
   if a future smoke finds another malformed body, the durable fix is to have
   the model supply structured test cases (args and want values) and let the
   harness render the Go file, so the package clause, imports and `testing.T`
   use are harness-owned, not another prompt rule.

   Batch shape worth knowing for O10: run 1 pays the model load (44-96 s); the
   warm plan is ~10-38 s and each next call 5-23 s. Batch 6 took 31m36s for
   30 runs and batch 7 took 10m26s on the same commit; runner load moves the
   total more than the model does. Count the batch in runs, not minutes.

   Local cache incident (2026-12-16): a red-before edit removing
   `validateDraftedPlanBounds` ran concurrently with a background
   `go test -race`, so the default Go cache kept a race archive compiled from
   the temporary edit under the clean source's key. On clean `e8048e2` the
   default cache deterministically failed
   `TestLLMFeatureModel_PlanRetriesMultipleTestFunctions` (3/3) while a fresh
   `GOCACHE` passed; disassembly showed the cached `(*LLMFeatureModel).Plan`
   lacked the `validateDraftedPlanBounds` call. The fresh-cache pass was
   diagnostic only and did not prove the default cache healthy. `go clean
   -cache` removed the 2.5 GB cache; the same default-cache race suite then
   passed (targeted test and all five packages, agent 114.2 s, mcp 108.2 s).
   Recorded in `docs/C21_change_result.md` §4; re-run on the default cache
   after clearing it, not only on a temp `GOCACHE`.

Head commit `f3fcdcf` on `c21-live-evidence` is green on every job (run
49079570297): `test` 56 s, `test (ollama_sdk)` 1 m 36 s, `python` 5 s,
`sandbox` 1 m 38 s (cold image pull included) and `smoke` green — 105.8 s, one
commit, zero stalls. The red runs before it were each a defect this section
describes: the 0 s workflow rejection, the mount-probe pull-log mismatch, and
the probe killed mid-pull; the two cancelled runs were superseded by a newer
push on the same ref.

Local reference point, so the next reader does not misread a red run. The full
`go test ./...` is not a reliable gate on this 8 GB M1: with Ollama and the
Docker VM resident, `TestRunFeature_StaysRed` and `TestEvalQueries_WithDocs`
hit the 10-minute package timeout, `TestSearchLatency` misses its 2 s budget on
live embedding calls (2.4-7.2 s), and the parser latency guards report 10-35 ms
of wall/system time over CPU that they do not report on a quiet host
(`gin.go`: 9.4 ms wall / 9.4 ms CPU when measured alone). The same suite is
green on `ubuntu-24.04` in 54 s (`test` job), and every package above is green
locally when run alone without the Docker VM. CI is the reference environment;
the local machine is a performance-guard false-fail.

**O5 MCP write gating (2026-12-14).** The MCP server had no write surface at
all, so the item was not "a hole to plug" but a missing capability that had to
be added without weakening `agent.edits`. It now has one, gated at registration:

| Situation | Tools registered |
|-----------|------------------|
| `agent.edits: allow` | read-only set + `write_file`, `apply_patch`, `run_tests` |
| `agent.edits: ask` without a flag | read-only set only |
| `agent.edits: ask` + `teammate serve --allow-edits` | read-only set + the three write tools |
| `agent.edits: deny` (with or without the flag) | read-only set only |

The decision is made once, at startup, by `mcp.WritePolicyFor`; a client cannot
ask for writes at runtime. `WritePolicy{}.Enabled == false`, so any caller that
forgets the policy gets the read-only server. Handlers re-check `Enabled` as a
second layer, so a future registration mistake still refuses the call.

`write_file` and `apply_patch` share one path rule: relative only, `..`
rejected, the parent resolved with `EvalSymlinks` and required to stay inside
the project root, a symlinked target rejected, and the content capped by the
same `parser.max_file_size` the read tools use. Writes are a temp file in the
target directory plus `rename`, so a failure leaves the old content in place.
`apply_patch` requires `expected_hash` and reuses `agent.ApplyUnifiedDiff`, the
same applier the pipeline uses, so the two cannot drift. `run_tests` builds an
`agent.TestRunner` from `agent.test_command`, `agent.test_timeout` and the
sandbox settings, which means the MCP tool inherits the Docker isolation and
the 15-minute image budget rather than a second implementation.

Red-before evidence, captured by reverting each guard:

- Registering the write tools unconditionally fails
  `tool "write_file" present = true, want false` in
  `TestCreateMCPServer_WriteToolsFollowPolicy/read-only`.
- Removing the resolved-parent check fails
  `result = "content too large ...", want it to contain "escapes the project
  root"` in `TestHandleWriteFile_Rejects/symlinked_directory`.

Limit: `agent.edits: ask` has no human on the MCP side, so `ask` stays read-only
until an MCP approval channel exists. O6's handshake is specific to the
`feature` CLI, not MCP; reusing it for `serve` is a separate change.

**O6 extension feature UI (2026-12-14).** Delivered in three pieces.

*O6a, CLI approval channel.* `teammate feature --json` in manual plan mode no
longer errors with "manual plan approval needs --yes". It writes one record and
blocks for one answer:

```json
{"type":"approval_request","id":"8 random hex","summary":"rendered plan text","plan":{...FeaturePlan...}}
```

The client answers on stdin:

```json
{"type":"approval","id":"the same id","approve":true,"reason":"optional"}
```

Fail-closed rules: EOF, a non-JSON line, a wrong `type`, or a mismatched `id`
is an error and the run is not approved. `--yes` still answers before the
request is written, and a rejection ends the run with `StatusRejected` before
any write. The observer and the approval channel share one mutex-protected
`ndjsonWriter`, so an event line can never interleave with a request. Confirmed
by `TestJSONApproverHandshake` (both answers) and `TestJSONApproverFailsClosed`
(four failure shapes).

End-to-end evidence on this host (`qwen2.5:3b`, fixture repository, `plan:
manual`, `edits: ask`, `--json --allow-edits`): the child emitted `worktree`,
`model`, `plan`, `approval_request`, and only after the answer continued with
`baseline`, `model`, `edit`, `test`, `test`, `report` — status green, exit 0.
Rejecting the same plan gave exit 1, `status: rejected`, 0 edits, 0 test runs;
closing stdin after the request gave the same and the error
`approval channel closed before a response; the plan was not approved`.
The nightly smoke still runs `plan: auto` with `--yes`, so this handshake is
covered by unit tests and that local run, not by CI yet.

*O6b, extension runner.* `vscode/src/feature/runner.ts` spawns
`teammate feature --json --allow-edits -- <requirement>`, splits stdout into
records across chunk boundaries, forwards events, keeps approval ids pending,
writes exactly one response line per answer, refuses unknown ids, and derives
the run error from the report record first, stderr second. Unit tests feed
split records, a repeated answer, an unparseable line, a missing report and a
SIGTERM-ignoring child.

*O6c, webview and trust.* `TeamMate: Run Feature` checks
`vscode.workspace.isTrusted` before spawning anything, asks for the
requirement, and opens a panel that lists the plan's visible tests, files and
risks with Approve/Reject, then renders the measured report. `--allow-edits` is
passed because the reviewed plan is the consent; an untrusted workspace cannot
reach that point. Every value reaches the DOM through `textContent`; a test
asserts `media/feature.js` contains no `innerHTML`/`insertAdjacentHTML`/`write`.

Verification: `make extension-test` (tsc + 102 unit tests, 14 of them new) and
`npm run test:host` — the host suite now also asserts the command is registered
(`host suite passed: activation, commands, handshake, CodeLens, hover, cache,
fallback, diagnostics, indexNow`). The host suite does not drive a live model:
the panel's transport is unit-tested, and the end-to-end path is the CI smoke.

**Decision recorded for O8 (2026-12-09).** Refusals do not count toward
`MaxSteps`; three consecutive identical refusals abort the run with a clear
error. Measured reason: the 3B model repeated the same refused action 8 and 11
times, exhausting the budget without progress.

**Explicitly not next week (recorded during C21).** O7's weekly eval stays
gated on the repository variable `FEATURE_EVAL_ENABLED=true`; O10 is green, so
enabling it is an operator action. The nightly smoke is observational only.
No new C-number was opened; all of this is C21, now delivered.

---

### Week 14: Open Items Cleanup

**Status: planned for review.** Entry condition: every Week 13 item is closed
or explicitly carried into a named workstream here with a recorded reason. This
is a cleanup chapter, not the release chapter; Week 15 remains
ecosystem/release including VSIX signing and marketplace publishing. Work is
split into small, test-backed commits by workstream. No model/agent answer
change is expected; if an agent-visible prompt/tool response changes, run the
pre-registered regression check and record it in the change report.

#### W14-0: Order and dependencies

| Step | Workstream | Depends on | Exit evidence |
|---|---|---|---|
| 1 | W14-1 bookkeeping, W14-2 serve root + prompt dir | — | Phase 0 checklist reconciled; path/prompt tests; first fixes committed |
| 2 | W14-2 ChatStream + CI race, W14-3 `.toml`/`.ini` collectors + honesty bound | step 1 | ChatStream test, race job green; collector tests and docs |
| 3 | W14-4 MCP `AGENTS.md` instructions, W14-5 standalone protocol test | steps 1–2 | MCP tests for rules injection + raw JSON-RPC client test |
| 4 | W14-5 client verification, W14-6 market analysis | step 3 | Verified client or recorded blocker; analysis doc reviewed |
| 5 | W14-6 DB/project-info collectors and closeout | steps 2–4 | Collector fixtures/tests; every item closed or explicitly rescheduled; status updated |

**Scope warning.** Six workstreams make a heavy chapter, and W14-6 is the
largest block. Keep the risk-first order above; if W14-2 or W14-3 is not green
before W14-6 starts, record the remaining Week 10 items as explicitly
rescheduled with rationale rather than claiming partial parsers are complete.
At closeout, either a bounded tested slice of each W14-6 category is delivered,
or the remaining categories get an explicit scope/defer decision recorded here
(not silently left unchecked, and not moved to Week 15 without approval). No
new dependencies or external client installs run without approval.

#### W14-1: Reconcile Phase 0 historical spike checkboxes (docs only)

- [ ] Reconcile the unchecked Day 3–7 embedding/vector, BM25 and integration
  spike boxes in Phase 0 against the delivered Phase 2 implementation and tests
  (`internal/index/chunkembedder.go`, `bm25.go`, `hybrid.go` and Phase 2 test
  records). Mark each `[x]` with the delivered evidence, or annotate it as
  historical/superseded with the reason.
- **Done when:** no unchecked Phase 0 Day 3–7 box contradicts the completed
  Phase 2 status; no code change.

#### W14-2: Close Week 11.7 carryover fixes

- [ ] **`serve <path>` root resolution.** Today `serve <path>` resolves config
  and index paths against the argument, but `handleReadFile`, `handleListFiles`
  and `handleGetStructure` resolve relative paths against the process cwd
  (`internal/mcp/tools_read.go`). Thread one absolute project root into MCP
  read/listing/structure handlers (or a shared path resolver used by read and
  write tools); resolve relative paths under that root, keep absolute-path,
  `..`, symlink and size checks, and keep user-facing errors path-sanitized.
  Test starting the server from a different cwd: `read_file`, `list_files` and
  `get_structure` read the `serve <path>` tree; traversal/symlink attempts
  still fail; stdio and HTTP use the same root.
- [ ] **`llm.prompt_dir` resolution.** `CreateRouter` loads prompts from
  `cfg.LLM.PromptDir` relative to cwd and `query` only calls `SetProjectRoot`
  afterward. Resolve a relative `prompt_dir` against the resolved project root
  in one construction path (absolute overrides stay absolute); keep explicit
  `--config` behavior clear. Test `query`/router from a temp cwd outside the
  repo with default relative `prompt_dir`; missing-template errors show only
  the base name; existing prompt tests stay green.
- [ ] **D6: Ollama `ChatStream` ignores `onChunk`.** Mirror the
  OpenAI-compatible client: when `onChunk` returns false, stop consuming the
  stream and return nil without reading further chunks. Add an httptest
  streaming test asserting the second chunk is not delivered, the body is
  closed and no error is returned; keep stall/timeout/cancel tests green.
- [ ] **D5: race detector in CI.** Measure local `-race` time for concurrency-
  sensitive packages, then add a dedicated Ubuntu `race` job to
  `.github/workflows/test.yml` (separate from the matrix; no Ollama/model
  pulls). Cover at least every package touched during the chapter plus
  `internal/llm`, `internal/router`, `internal/mcp`, `internal/index` (trim the
  package list only if measured CI time is excessive, never silently skip).
  Acceptance: job green on push/PR and the exact local/CI command recorded.

#### W14-3: Close Phase 5 extension and honesty items

- [ ] **Generic `.toml` / `.ini` config collector.** Add a `doc_config`
  collector for `.toml` and `.ini` files, extracting sections/tables and keys
  with source lines. Follow `EnvCollector`'s secret policy: do not store values
  for secret-like keys (token, password, secret, key) and omit values generally
  where names suffice; avoid duplicate chunks for `pyproject.toml` and
  `Cargo.toml` already owned by `DependencyCollector`. Table-driven tests cover
  TOML tables/arrays, INI sections/repeated keys, malformed/empty files,
  secret-value omission, duplicate-manifest dedupe, `collect_docs: false`, and
  search returning the new chunks.
- [ ] **Explicitly bound the hallucination goal.** Do not attempt a broad model
  prompt rewrite in cleanup week. Record the measured C18/C20/C22 negatives and
  remaining failure modes in `teamMate.md`/README as an explicit accepted
  limitation (not “zero hallucinations”); mark the Phase 5 item bounded and
  link the evidence.
- **Done when:** collector tests and index/search integration pass; docs
  describe exactly what is collected and the honesty item is bounded without
  overclaiming.

#### W14-4: MCP system instructions from `AGENTS.md`

- [ ] **Inject project rules into MCP context.** Read `AGENTS.md` from the
  project root with a bounded size cap, root confinement and symlink refusal;
  re-check/read it before each `tools/call` so edits to the file take effect on
  the next call. Expose the current rules to clients in the MCP tool result
  context using the server's tool-handler middleware; also consider
  `server.WithInstructions` as an initialize-time hint. Recommended: put the
  rules block in a dedicated text content item before the tool output so
  existing tool formatters stay unchanged and clients see rules on every call.
- [ ] **Tests and docs.** Cover present/missing/unreadable/oversized/symlink
  `AGENTS.md`, file changed between calls, stdio and HTTP, and existing tool
  output assertions; confirm missing `AGENTS.md` is a silent no-op and contents
  are never logged. Document the behavior and token/size cost in README.
- **Decision requested:** confirm per-call middleware injection (guaranteed
  context, repeats rules per call) vs initialize-only `WithInstructions`
  (smaller context, not guaranteed before every call). Recommended: middleware
  injection with bounded size; add initialize hint only if review wants both.

#### W14-5: Phase 3 open-source client integration

- [ ] **Standalone MCP protocol test (no server SDK helpers).** Add a raw
  newline-delimited JSON-RPC over stdio client test (spawn the built CLI or
  server process with a deterministic fixture, no Ollama/network) covering
  `initialize`, `tools/list`, one `tools/call`, and an error/traversal path.
  It must not use `mcp-go` client/server test helpers, so it checks the wire
  protocol independently.
- [ ] **Document tested clients honestly.** Update README's client table to
  distinguish “listed/config path known” from “verified end-to-end (date,
  version, scenario)”; include the exact transcript/config used.
- [ ] **Verify one open-source MCP client end-to-end.** Select one desktop/CLI
  client that can run headlessly locally (Continue with local Ollama, or
  Gemini CLI if already available), verify a real tool call against a fixture
  repo, and record the result. Installing a client requires explicit approval
  per `AGENTS.md`; if no approved client is available, leave the verification
  box unchecked and record the blocker instead of claiming success.
- **Done when:** raw protocol test is green in CI, README documentation matches
  what was actually verified, and at least one client has an end-to-end record
  or an explicit blocked/rescheduled decision.

#### W14-6: Week 10 remaining stack, DB and project-info work

**Timebox:** start with the market analysis and one bounded tested slice of each
collector category; anything not reached gets an explicit not-collected or
deferred decision at the closeout review rather than an open checkbox.

- [ ] **Stack/context market analysis.** Write
  `docs/stack_market_analysis.md` comparing how Cursor, Copilot, Aider,
  Continue and other AI coding tools handle stack detection and context
  enrichment: identify gaps, choose an approach, and record whether to combine
  Approaches A (LLM knowledge) and B (downloaded docs). Offline/query-time
  constraint stays unchanged; analysis is documentation only. Update the Week 10
  unchecked analysis/decision boxes with the linked decision.
- [ ] **Non-relational DB collection.** Add collector coverage/fixtures for:
  - MongoDB: Mongoose models, Prisma schemas, JSON Schema collection shapes;
  - Redis: config files and documented key-pattern chunks;
  - DynamoDB: table definitions from CloudFormation/Terraform;
  - Elasticsearch: index mappings;
  - Go/Python/JS client usage (`mongo.Collection`, `redis.Client`,
    `dynamodb.CreateTable`, etc.) where statically detectable.
  Keep secrets omitted, cap file sizes, and avoid false chunks on malformed
  input; add table-driven tests and searchable doc chunks.
- [ ] **Remaining project-info gaps.** Add bounded extraction or an explicit
  “not collected” decision for: API rate limits/auth mechanisms, environment
  variable purposes, DB connection/config patterns, deployment targets, logging
  and monitoring setup, feature flags, and SQL queries inside Go code. Every
  category needs a fixture/test or a recorded scope decision; no broad
  regex-only claim without tests.
- **Done when:** analysis doc is reviewed, each DB/project-info category has
  tested output or an explicit accepted/deferred rationale, and no collector
  indexes secret values.

#### W14 verification, closeout and risks

- [ ] Run `go test` for touched packages during each change, then full
  `make commit-check` before closing the chapter; run `-race` on touched packages
  and confirm the new CI race job is green.
- [ ] If any agent-visible response changes, follow `tester.md`: before/after
  evidence, regression tests, old/new tests, full checks, report, and re-run
  the relevant measured gates; otherwise state why batches do not apply.
- [ ] Update this Week 14 checklist, `teamMate.md` status/Next Steps, and
  `README.md`; record every closed decision and every explicitly rescheduled
  item with its reason. Do not move an item to Week 15 silently.

| Risk | Mitigation |
|---|---|
| Six workstreams in one chapter | Risk-first order; timebox Week 10 to analysis + bounded collectors; record explicit reschedules at the closeout review |
| `AGENTS.md` repetition bloats every tool result | Bounded cap (e.g. 64 KB read, compact injected block), cache by mtime/size; document token cost; choose middleware vs initialize-only at review |
| Path resolution breaks existing MCP tool tests | Resolve through one root-aware helper, preserve validation and error sanitization, test from a different cwd on stdio and HTTP |
| External client install unavailable or needs network | Approval gate per `AGENTS.md`; prefer already-installed headless client; record blocker if none approved |
| Collector false positives duplicate or leak config | Reuse existing collector registry, explicit manifest dedupe, secret-key omission, fixture tests for malformed/empty inputs |
| Race job slows CI | Measure local/CI time, run dedicated parallel job on changed/concurrency-sensitive packages first, expand only with measured budget |

---

### Phase 7: Multi-Project Ecosystem (Week 15)

**Goal:** Support multiple projects with cross-project dependencies.

#### Week 15: Ecosystem Manager + Release
- [ ] Build project discovery (scan directories for projects)
- [ ] Implement cross-project dependency graph
- [ ] Add ecosystem-wide search
- [ ] **Multi-repository workspace** — register several repos, index all, search/query across them (see Phase 7.1)
- [ ] Add library doc embedding (Go stdlib, Python docs, etc.)
- [ ] **Run final eval suite**
- [ ] Write documentation
- [ ] Prepare GitHub release
- [ ] Add VSIX signing in the release/CI pipeline and verify the signature
- [ ] Publish the VS Code extension to the VS Marketplace and verify a clean install
- [ ] Meet or explicitly re-scope the C21 auto-push 0.95 release gate before release, and record the decision

**VSIX signing + marketplace publishing (planned 2026-12-23 for Week 15):**
- [ ] Configure publisher identity and repository secret/token for the extension marketplace; keep credentials out of logs and artifacts.
- [ ] Extend the extension packaging job to produce a signed/verified VSIX; fail release if signing fails.
- [ ] Publish the signed VSIX to the VS Marketplace with version/changelog/release notes; smoke-install from the marketplace listing.
- [ ] Document the release steps, rollback/unpublish path and required secrets in `README.md`/docs.

**Deliverable:** Query across multiple projects with library context; release-ready,
including signed and published VS Code extension.

#### Phase 7.1: Multi-Repository Collections (new feature)

**Goal:** Register several repositories as a **workspace**, index each one, and search/query/graph across all of them as a single knowledge base — while keeping code local and offline.

**Why:** real work spans repos — microservices, a shared library + its consumers, a split monorepo, or a folder of related projects. Today TeamMate is single-project: one index under one project root, and only one process can hold it open at a time.

**Two strategies (choose after prototyping):**
- **A. Federated (recommended):** keep one independent index per repository and fan out queries, merging results with RRF across repos. Reuses the existing per-repo pipeline and indexes; no re-embedding; each repo stays portable. Cost: N index opens per query.
- **B. Unified index:** a workspace-level index that re-embeds everything. Simpler query path, but re-indexes on every add/remove and duplicates storage/embeddings.

Recommend **A** first; revisit B only with measured evidence.

**Design:**

1. **Workspace registry** — `~/.teammate/workspace.yaml` (or a repo-local `teammate.workspace`) lists repositories:
   ```yaml
   repositories:
     - name: api
       path: ~/work/api
       tags: [service, go]
     - name: shared-lib
       path: ~/work/shared-lib
       tags: [library, go]
   ```
   Each entry keeps its own `.teammate/index` (unchanged per-repo layout).

2. **CLI:**
   - `teammate workspace add <path> [--name <alias>] [--tag <t>]`
   - `teammate workspace list` / `workspace remove <name>`
   - `teammate index --all` (`workspace index`) — index every registered repo, **sequentially** (Bolt lock is per-repo; never parallelize the same repo)
   - `teammate search "auth" --workspace` — federated search across repos
   - `teammate query "..." --workspace` / `--repo <name>` — scope to all or one repo
   - `teammate status --workspace` — per-repo + aggregate stats

3. **Federated search** — new `internal/workspace/`:
   - Holds the registry + one `index.Searcher` per repo.
   - `SearchAll(ctx, query, topK)` embeds the query once, searches each repo's hybrid index, and merges via RRF; results are tagged with the source repo (`Result.Repo`).
   - Per-repo `min_similarity`/`code_weight` respected; cross-repo ranking normalizes by RRF rank (not raw score) to avoid comparing incomparable cosine scores across indexes.

4. **Cross-repository graph** — extend `internal/graph`:
   - Detect internal module paths (e.g. `github.com/example/shared-lib`) against workspace `<name>`/module declarations.
   - Edges: `repo A → imports → repo B` (repo-level), plus optional symbol-level links.
   - Enables "which services use `shared-lib`?" and impact analysis across repos.

5. **LLM + agent awareness** — `ContextBuilder` accepts a workspace: search fans out, context chunks are labeled with repo, and the `{stack}` summary aggregates per-repo stacks (`api: Go+gin | web: TS+next`). MCP tools gain an optional `repo` scope parameter.

6. **Concurrency & locking** — reuse the copy-on-open/flock design (**Track C**) per repo. A workspace query opens N read handles; if a repo is locked by a writer, fall back to its copy-on-open temp index or skip with a warning. Writers (`workspace index`) acquire one repo lock at a time.

7. **Config** — `workspace:` section (registry path, default tags, `search_top_k_per_repo`, `merge` strategy). Empty by default → current single-project behavior unchanged.

**Suggested tasks:**
- [ ] `internal/workspace/` registry (load/save/add/remove/list) + tests
- [ ] `teammate workspace` CLI subcommands
- [ ] `teammate index --all` (sequential, per-repo locks)
- [ ] Federated `SearchAll` (RRF merge across repos) + `Result.Repo` tagging
- [ ] Cross-repo graph edges (module-path matching against workspace repos)
- [ ] Workspace-aware `ContextBuilder` + aggregated `{stack}`
- [ ] MCP `repo` scope parameter on relevant tools
- [ ] Docs + workspace eval queries (cross-repo lookups)

**Open questions:**
- Registry location: global (`~/.teammate/workspace.yaml`) vs repo-local vs both?
- Federated (A) vs unified (B) index — settle after a spike measuring N-repo query latency.
- Cross-repo ranking: RRF-only, or add a repo-priority/tag weighting?
- How to handle a repo indexed under a different TeamMate version (schema drift) — skip, warn, or re-index?

**Deliverable:** `teammate workspace` indexes multiple repos and answers search/query/graph questions across all of them, with results labeled by source repository.

#### Optional Enhancements
- [ ] Git integration for MCP (get_git_status, get_changelog)
- [ ] Test coverage analysis for MCP (get_test_coverage)
- [ ] Code metrics for MCP (get_metrics)
- [ ] Task analysis for MCP (get_prerequisites)
- [ ] Add authentication (API key) for remote MCP access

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
  # LLM provider for chat and (unless overridden by embed below) embeddings.
  # "ollama" (local, default) | "google" | "opencode" | "openai" | "openai_compat"
  provider: "ollama"

  # Override the provider endpoint. For "ollama" defaults to ollama_url;
  # for hosted presets defaults to the preset URL. Required for "openai_compat".
  # base_url: "https://api.openai.com/v1"

  # API key for hosted providers. Prefer env vars: TEAMMATE_API_KEY, then the
  # provider standard (GEMINI_API_KEY/GOOGLE_API_KEY, OPENCODE_API_KEY,
  # OPENAI_API_KEY). Never logged or committed.
  # api_key: ""

  # Hybrid embedding override. Unset keeps embeddings on local Ollama even when
  # chat is hosted. Switching embedding provider requires re-indexing.
  # embed:
  #   provider: "google"
  #   model: "text-embedding-004"

  # Ollama embedding model name.
  # Downloaded automatically on first run (~146MB).
  # List available models: ollama list
  model: "hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0"

  # Chat model name. For hosted providers use the provider's model id.
  # Default: "qwen2.5-coder:7b"
  # For machines with <8GB RAM, use: "qwen2.5-coder:1.5b"
  chat_model: "qwen2.5-coder:7b"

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

  # Timeout for embedding requests (e.g., "5m", "10m").
  # Default: 5 minutes
  embed_timeout: "5m"

  # Timeout for chat requests (e.g., "30s", "1m", "2m").
  # Default: 30 seconds
  chat_timeout: "30s"

  # Number of chunks to embed per request.
  # Smaller = safer against timeouts, larger = fewer requests.
  # Default: 32 chunks per batch
  embed_batch_size: 32

  # Directory containing prompt templates.
  # Default: "configs/prompts"
  prompt_dir: "configs/prompts"

indexing:
  # Directories to exclude from indexing.
  exclude:
    - ".git"
    - "vendor"
    - "node_modules"
    - "testdata"

  # File extensions to exclude from indexing (e.g., ".md", ".yaml").
  # Empty by default — all gotreesitter-supported extensions are indexed.
  exclude_extensions: []

  # Index storage path (relative to project root).
  # Default: ".teammate/index"
  index_path: ".teammate/index"

  # Backup storage path (relative to project root).
  # Default: ".teammate/backups"
  backup_path: ".teammate/backups"

  # Maximum number of backups to keep.
  # Older backups are deleted when this limit is exceeded.
  # Default: 1
  max_backups: 1

  # Reciprocal Rank Fusion k parameter.
  # Higher values give more weight to lower-ranked results.
  # Default: 60
  rrf_k: 60

ranking:
  # Boost for code chunks over doc chunks in hybrid search.
  # 1.0 = equal, 1.25 = 25% boost for code, 1.5 = 50% boost.
  # Default: 1.25
  code_weight: 1.25

  # Minimum cosine similarity threshold for vector search results.
  # Results below this score are filtered out before RRF merge.
  # Lower values = more results (may include noise).
  # Higher values = fewer results (may miss relevant matches).
  # Default: 0.22
  min_similarity: 0.22
```

### How to customize:

1. Copy `internal/config/config.yaml` to your project root as `config.yaml`
2. Edit the values you want to change
3. TeamMate picks it up automatically on next run

---

## CLI Commands

```bash
# Index a project
teammate index .

# Search the codebase
teammate search "authentication logic"
teammate search "database connection" --top-k 10

# Show function dependencies
teammate graph Login
teammate graph Login --callers
teammate graph Login --callees
teammate graph Login --implementations

# Show index status
teammate status

# Watch for changes and re-index
teammate watch
teammate watch --debounce 1000

# Backup management
teammate backups
teammate restore
teammate restore 20260723-120000

# Start MCP server (stdio mode)
teammate serve

# Start MCP server (HTTP mode)
teammate serve --transport http --port 8080
```

---

## Command Parallelism

### Resource Access Matrix

| Command | Writes index | Reads index | Reads backups | Reads FS | Writes FS (non-index) | Uses Ollama |
|---------|:------------:|:-----------:|:-------------:|:--------:|:---------------------:|:-----------:|
| `index` | ✅ | — | — | ✅ | — | ✅ (embed) |
| `watch` | ✅ | — | — | ✅ | — | ✅ (embed) |
| `search` | — | ✅ | — | — | — | — |
| `graph` | — | ✅ | — | — | — | — |
| `status` | — | ✅ | — | — | — | — |
| `query` | — | ✅ | — | — | — | ✅ (chat) |
| `check` | — | ✅ | — | ✅ | — | ✅ (chat) |
| `backups` | — | — | ✅ | — | — | — |
| `restore` | ✅ | — | ✅ | — | — | — |
| `serve` | — | ✅ (bg load) | — | — | — | — |
| `mcp-config` | — | — | — | — | ✅ (config files) | — |

### Concurrency Rules

**Only one writer at a time.** `index`, `watch`, and `restore` all write to the BM25 (bleve/bolt) index. Bleve uses bolt under the hood, which does NOT support concurrent writes within a process (panics) or across processes (file lock blocks/corrupts). This was the root cause of the bug where `teammate watch` + `teammate check` corrupted the index — now fixed by **Track C** (writer `flock` + reader copy-on-open).

| Scenario | Safe? | Why |
|----------|:-----:|-----|
| `search` ∥ `search` | ✅ | Both read-only; bleve reads are thread-safe |
| `search` ∥ `graph` | ✅ | Different stores (bleve vs SQLite), both read-only |
| `query` ∥ `query` | ✅ | Read-only + separate Ollama requests |
| `search` ∥ `status` | ✅ | Both read-only |
| `backups` ∥ `search` | ✅ | Backups reads backup dir; search reads index dir |
| `index` ∥ `search` | ⚠️ | Index writes bleve while search reads → possible partial read or panic |
| `index` ∥ `index` | ❌ | Two bleve writers → bolt file lock conflict → corruption |
| `index` ∥ `watch` | ❌ | Same as above — both write bleve |
| `watch` ∥ `watch` | ❌ | Two watcher goroutines writing bleve concurrently |
| `restore` ∥ `index` | ❌ | Restore overwrites index files while index writes them |
| `restore` ∥ `search` | ⚠️ | Restore replaces index dir; search may read partial state |
| `serve` ∥ `search` | ✅ | Serve loads index once (read-only); search reads concurrently |
| `serve` ∥ `index` | ❌ | Index writes bleve; serve holds bleve open for reads → bolt conflict |
| `mcp-config` ∥ anything | ✅ | Only writes `.cursor/`, `.codex/`, `.windsurf/` — no index overlap |

### Multi-Process Issues

Each `teammate` invocation opens its own bleve handle. Bolt (bleve's storage engine) uses `flock` at the OS level:

- **Same process, concurrent writes:** panic (bolt `flock` is per-process, not per-goroutine)
- **Different processes, concurrent writes:** second process blocks on `flock`, or fails with "timeout" error
- **Different processes, read + write:** reader may see inconsistent state mid-write

Previously, `teammate watch` (long-running) + `teammate check` (one-shot) corrupted the index — separate OS processes both touching the same bolt file. This is now fixed by **Track C**.

### Fix (Track C) — implemented

The concurrent indexing fix (**Track C**) is implemented: serialized `IndexFile` calls (watcher mutex), content hashing (skip unchanged files), copy-on-open readers (readers copy the index aside when a writer holds the lock), `flock` writer coordination (`index`/`watch`/`restore` acquire `.teammate/index.lock`), panic recovery, and temp cleanup. See the **Track C** section under Week 10 for details.

Practical effect:
- `watch` + `search`/`check`/`graph`/`status`/`query` — **safe** (reader copy-on-open).
- `index`/`watch`/`restore` while another writer is active — **fails fast** with "index is locked by another process (held by PID X)".

### Safe Parallel Patterns for Users

```bash
# ✅ Multiple searches in parallel (e.g., MCP server + manual search)
teammate serve --transport http &
teammate search "auth"                    # concurrent reads OK

# ✅ Search while indexing a DIFFERENT project
teammate index ~/project-a &              # writes project-a index
teammate search "auth" ~/project-b        # reads project-b index — no conflict

# ✅ Backup listing during search
teammate backups &
teammate search "handler"

# ✅ watch + check/search on the same project (Track C: reader copy-on-open)
teammate watch &                           # holds the writer lock
teammate check                             # copies the index aside, reads safely
teammate search "auth"                     # same — no conflict

# ❌ DO NOT: two writers on same project (fails fast with a clear message)
teammate index . &
teammate index .                           # second exits: "index is locked by another process (held by PID X)"

# ❌ DO NOT: index while serve is running on same project
teammate serve --transport http &          # holds bleve open
teammate index .                           # exits: index locked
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

### Phase 1 (Week 4) ✅ COMPLETE
- [x] Initialize Go project with module structure
- [x] Build AST parser for Go files
- [x] Implement AST-aware chunking (heuristic pattern matching)
- [x] Add support for Python, JavaScript, TypeScript grammars
- [x] Auto-detect language from extension
- [x] Index cobra (19 files, 336 chunks) in 6.2s
- [x] Query response time <2 seconds
- [x] 80%+ accuracy on code navigation tasks (8/8 eval queries pass)
- [x] Auto-detect project stack (via gotreesitter)
- [x] Basic eval baseline established
- [x] Full CLI with all commands (index, search, graph, status, watch, backups, restore)
- [x] Config decoupling with defaults from embedded config.yaml
- [x] Backup system with delta detection, atomic restore, manifest
- [x] SQLite WAL mode for crash safety
- [x] Cross-platform PATH instructions in README

### Phase 2 (Week 5) ✅ COMPLETE
- [x] DataCollector interface + registry implemented
- [x] 7 collectors: Markdown, Mermaid, OpenAPI, Dockerfile, SQL, Dependencies, Tests
- [x] `collect_docs: true` config option
- [x] Doc chunks indexed alongside code chunks
- [x] `teammate search` returns code + doc results
- [x] Dual test coverage (collect_docs enabled + disabled)
- [x] BM25 corrupt index recovery
- [x] Timestamped progress logging for indexer

### Phase 3 (Week 7) - MCP Server — ✅ COMPLETE
- [x] MCP server core works with stdio transport
- [x] 14 tools implemented (search, graph, read, status)
- [x] 3 resources (project info, graph, search)
- [x] 3 prompts (code review, explain, refactor)
- [x] Eval suite with 9 test functions, shared indexers, verified assertions
- [x] `minSimilarity: 0.22` config for vector result filtering
- [x] SOLID Phase 3.1: Interface Segregation (BM25Querier/VectorQuerier)
- [x] SOLID Phase 3.2: Dependency Inversion (IndexSearcher interface)
- [x] SOLID Phase 3.3: Single Responsibility (FileCollector, DocCollector, DeltaDetector)
- [x] MCP server works with Cursor
- [x] MCP server works with Codex
- [x] HTTP transport functional
- [x] Session management
- [x] Full eval suite (25 queries) passing
- [ ] Authentication (API key) — moved to Phase 8
- [ ] System instructions: MCP server reads AGENTS.md before every tool call and includes rules in context


### Phase 5 (Weeks 8-11) - LLM + Staleness + Polish
- [x] LLM responses include accurate file references (router verification + agent path)
- [ ] No hallucinated functions/types (reduced by C18/C20/C22; not a proven zero)
- [x] Works offline with no internet
- [x] Fallback model works on low-RAM machines (`internal/llm/fallback.go`, `internal/memory`)
- [x] `teammate check` CLI command works (`cmd/teammate/check.go`)
- [x] Staleness detection: missing tests, dead references, signature mismatches
- [x] MCP tools use shared index formatters (no duplicate assembly logic; `TestHandleSearch_UsesSharedFormatter`)
- [x] Code-aware tokenizer for token budget calculations (`internal/tokenize`; swappable interface)
- [x] Conversation history support (prior turns; C19, summarization deferred)
- [x] Stack detection + prompt enrichment (`internal/stack`, `{stack}`)
- [ ] Extend indexed file extensions further (remaining candidates `.toml`, `.ini`; prior gaps for `.tf`, Kubernetes and `pyproject.toml` are collected)

### Phase 6 (Weeks 12-13) - VS Code Extension
- [ ] VS Code extension published (VSIX signing + marketplace publishing planned Week 15)
- [x] Cross-platform (macOS, Linux, Windows; local macOS host, Linux E2E install/host, Windows host CI)
- [x] Agent reliability C20 (references + exact definitions; delivered in `7cd77ba`)
- [x] JS/TS reference coverage C22 (class methods + member calls; delivered in `e42c445`)
- [x] Python negative definitions C23 (green via C22 closeout; closeout report/batch tracked for Week 13)
- [x] Agent feature delivery C21 (plan, tests, edits, test loop, commit/push; delivered in `bafdaac`, report `docs/C21_change_result.md`)
- [ ] Week 13 webview + polish + Week 12 caveat closures (W12-1…W12-9 above)

### Phase 7 (Week 15) - Multi-Project + Release
- [ ] Support 5+ projects simultaneously
- [ ] Multi-repository workspace: register, index, and query across several repos (Phase 7.1)
- [ ] Cross-project dependency tracking
- [ ] Library documentation embedded
- [ ] Final eval suite passing
- [ ] Documentation complete
- [ ] VSIX signing in release/CI and verified signed artifact
- [ ] VS Code extension published to VS Marketplace and clean-install verified

### Phase 8 - MCP Server Polish
- [ ] Comprehensive error handling
- [ ] Authentication (API key)

---

## Features Next Week (Week 7)

1. **HTTP Transport** — ✅ Done: Streamable HTTP transport via mcp-go v0.57.0; `teammate serve --transport http --addr :8787`
2. **Session Management** — ✅ Done: Streamable HTTP includes built-in session management with idle TTL
3. **Eval Suite Expansion** — ✅ Done: expanded from 15 to 25 queries (ranking precision, negative, cross-file, synonym categories); added ExpectedTop/Negative fields; enforce MaxRank
4. **Cursor/Codex Integration** — ✅ Done: integration tests verify 13 tools via Streamable HTTP; smoke test script; config snippets for Cursor/Codex/Windsurf
5. **Auth Layer** — API key or token-based authentication for HTTP transport; mTLS (per-user certificates) planned for future
6. **Parser Config Migration** — ✅ Done: MaxFileSize and MaxCacheEntries configurable via config.yaml; removed dead IncrementalThreshold
7. **Code Quality** — Ongoing lint cleanup, increase test coverage to 80%+
8. **Benchmark Extension** — ✅ Done: added Python/JS/TS large fixtures + parse benchmarks; column headers in Makefile
9. **GitHub Branch Protection** — Enable branch protection on main: require PRs, require 1 approval, require review from Code Owners (CODEOWNERS file added; protection rule must be enabled manually in Settings → Branches)
10. **Parser Flexibility** — Future: Configurable parser injection for testing (mock parser returns specific AST) and multiple parser implementations (tree-sitter vs regex-based fallback)
11. **System Instructions** — MCP server reads AGENTS.md before every tool call and includes rules in context

---

## Next Steps

1. **Week 0:** ✅ AST parsing spike complete
2. **Week 1:** ✅ Multi-language parser complete (heuristic chunker, 205 grammars, Go/Python/JS/TS)
3. **Week 2:** ✅ Indexing + Search complete (Ollama, chromem-go, Bleve, hybrid search, backup, graph)
4. **Week 3:** ✅ CLI complete (Cobra with all commands, config decoupling, backup hardening)
5. **Week 4:** ✅ Polish + eval complete (tests, documentation, MCP preparation)
6. **Week 5:** ✅ Documentation Collection complete (7 collectors, `collect_docs: true`, dual test coverage, BM25 recovery, progress logging)
7. **Week 6:** ✅ MCP Server Core complete (stdio transport, 14 tools, 3 resources, 3 prompts)
8. **Week 7:** ✅ HTTP transport, session management, Cursor/Codex integration, eval suite (25 queries)
9. **Week 8:** ✅ LLM Integration (query indexed codebase with natural language)
10. **Week 9:** ✅ LLM Agent Logic (file references, verification, staleness detection)
11. **Week 10:** 🟡 Stack Detection + Prompt Enrichment (collectors and stack detection delivered; market analysis and non-relational DB support open)
12. **Week 11:** ✅ LLM Polish (MCP refactor, code-aware tokenizer, conversation sessions, fallback model)
12b. **Week 11.6:** ✅ Flexible LLM Providers (local Ollama + hosted OpenAI-compatible models)
12c. **Week 11.7:** ✅ Hardening follow-ups recovered and merged in `b4be6f5` (close errors, race fix, size caps, lint)
12d. **Agent reliability (C1–C17):** ✅ delivered through `3596c9f` — see [Agent Hardening Track](#agent-hardening-track-c1c17)
13. **Agent track close-out:** ✅ re-measured `3596c9f` twice (56/60) plus a q4-only 30-run batch (18/30; 21/36 cumulative). C14 was tried and **rejected** (the agent's `"Command"` query never triggers the boost). Agent track closed at 56/60.
14. **Week 12:** ✅ VS Code Extension core, diagnostics, one-command install and real-repository E2E delivered; C19 (agent session history) measured, merged (`be34ae6`) and pushed; E2E is nightly-only and always cold, with cache reuse tested separately (`d55bd5c`).
15. **Week 13 (current):** C20 delivered in `7cd77ba`; C21 delivered in `bafdaac` (merged at `9385f9d`, feature batches 60/60, report `docs/C21_change_result.md`); C22 delivered in `e42c445`, merged at `f6eb6cd` (CI Test `51225732609` green; main E2E `51214183520` green for AIFinder and cypress); C23 is green via the C22 closeout with closeout tracking in Week 13. Remaining Week 13 work is the webview/polish plus Week 12 caveat closures W12-1…W12-9 and audit follow-ups in the Week 13 checklist. Local and remote `c*` branches plus `wip/full-snapshot-2026-12-01` were deleted; only `main` and the already-merged local `week12` branch remain.
16. **Week 14:** Open-items cleanup across Phases 0, 3, 5, 10 and Week 11.7 (see `### Week 14: Open Items Cleanup`)
17. **Week 15:** Multi-Project Ecosystem + Release (incl. multi-repository workspace — Phase 7.1; VSIX signing and VS Marketplace publishing)
18. **Week 16:** Phase 8 MCP Server Polish (error handling, auth layer)
19. **Week 17:** Phase 9 Test Coverage (`docs` 40.8% → 60%+, `graph` 54.4% → 70%+)

---

## MCP Server Workflow

### Quick Start
1. Index your project: `teammate index .`
2. Generate AI assistant configs: `teammate mcp-config`
3. Start HTTP server: `teammate serve --transport http`
4. Open AI assistant in your project — config auto-detected

### Supported AI Assistants

TeamMate's MCP server is **client-agnostic** — it implements the open MCP protocol and works with any compatible client.

**Commercial clients:**
| Assistant | Config Path | Auto-detected |
|-----------|-------------|---------------|
| Cursor | `.cursor/mcp.json` | Yes |
| Codex | `.codex/config.json` | Yes |
| Windsurf | `.windsurf/config.json` | Yes |

**Open-source clients (free):**
| Client | Language | Link |
|--------|----------|------|
| Continue | TypeScript | https://github.com/continuedev/continue |
| Zed | Rust | https://github.com/zed-industries/zed |
| Cline | TypeScript | https://github.com/cline/cline |
| Gemini CLI | TypeScript | https://github.com/google-gemini/gemini-cli |
| DeepChat | TypeScript | https://github.com/nicepkg/DeepChat |

### Manual Test
```bash
# Start server
teammate serve --transport http --addr :8787

# Run smoke test
./scripts/test-mcp-client.sh
```

### Available Tools (13)
| Tool | Description |
|------|-------------|
| `search` | Natural language code search |
| `find_definition` | Go to definition |
| `find_references` | Find all usages |
| `get_structure` | AST overview of a file |
| `read_file` | Read file with line range |
| `list_files` | List project files |
| `status` | Index statistics |
| `get_callers` | Find all callers of a function |
| `get_callees` | Find all functions called by a function |
| `get_dependencies` | Package dependencies |
| `get_implementors` | Interface implementations |
| `get_node_context` | Full function context (callers + callees) |
| `search_nodes` | Search functions/types by name |

---

*Last Updated: November 22, 2026*
*Author: TeamMate Team*
