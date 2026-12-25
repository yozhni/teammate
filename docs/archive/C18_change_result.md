# C18 change result — `find_definition` in the agent (Option A for q4)

Status: **delivered as `1bd5e86`** on branch `c18` (based on `a70db8a`),
pushed to `origin/c18`. The measurement and the report are unchanged and open to
review; `main` was not touched.

## 0. Artifacts and what happened to the environment

| Item | Value |
|---|---|
| Baseline binary (measured) | `$T/teammate-c18-base`, sha256 `dd6d72a1d6ed22faac65a604bacacc2fd8515fc4ed50a97d4a973ae901d7afa3` |
| Candidate binary (measured) | `$T/teammate-c18`, sha256 `a26b466bf1d818444a28fb14c49e752f7e553ee46cf7aeb0ce9a003de8063b25` |
| Build flags | `-trimpath -buildvcs=false` for **both** binaries, so the only difference is the C18 source; VCS metadata and checkout path are excluded |
| Baseline batches | `$T/measure/c18base-a`, `$T/measure/c18base-b2`; `$T/measure/c18base-b` is logged as **invalid** (2 ENV-ERRORs, §5.1) |
| Candidate batches | `$T/measure/c18a`, `$T/measure/c18b` |
| Firing gate | `$T/measure/c18gate-q4` (6 q4 runs) |
| Driver | `$T/c18-run.py` (same trace census as `c14-30run.py`) |
| Config | `$T/teammate-3b.yaml` (`qwen2.5:3b`, CodeRankEmbed embeddings) |
| Corpus | cobra at `adbc8813`, restored from a fresh clone, index rebuilt (19 files, 873 chunks) |

Two measurement runs exist:

1. **Run 1 (2026-11-24/25, before the reset).** Baseline 54/60, q4 3/6;
   candidate 59/60, q4 6/6; 60/60 firing. The harness temp tree was then
   deleted by an environment reset, taking these batch files with it.
2. **Run 2 (2026-11-25, artifact-backed).** Baseline 54/60, q4 2/6; candidate
   60/60, q4 6/6; 60/60 firing. This report's tables use Run 2; Run 1 is kept
   as a confirmation and is quoted where it differs.

After the reset the C18 source was reconstructed from the recorded edits and
rebuilt: it reproduced the Run 1 candidate sha256
`9bffa463d8634e29038894aa433f8118dde56c068dce08d20db6420a1018829` exactly
(default build flags). Run 2 uses the `-trimpath` binaries above so baseline
and candidate are path- and VCS-independent.

Corpus fingerprint after the restore matches C14: `search "Command"` top-8 is
`README.md` (0.0270) and `site/content/user_guide.md`, in both binaries.

## 1. Issue addressed, before and after

q4: *"Which file defines the `Command` struct?"* → `command.go`.

Before (Run 2 baseline): **54/60, q4 2/6**, 5 wrong, 1 ENV error. Every wrong
q4 run began with `search "Command"`; the top-8 for that query is documentation,
and the declaration never appears. Runs then guessed from the docs or burned
steps on nonexistent paths:

> "The `Command` struct is likely defined in the Cobra package, which is
> typically imported and used in files like `cmd.go` or `user_guide.md`."
> — baseline q4 (Run 1)

After: **60/60, q4 6/6**, and `find_definition` fired in **60/60** candidate
runs. The tool returns the graph declaration as the first line:

> `Graph definitions:`
> `- Command [type] command.go:50-260`

### Corpus restoration (disclosed)

The Nov 24 reset had wiped `$T/project2` (no Go sources, `graph.db` missing);
the Nov 25 reset wiped the second tree as well. The corpus was restored from a
fresh clone at the cached commit `adbc8813`, the index rebuilt, and the
`search "Command"` fingerprint compared with C14. The fresh baseline reproduced
C14's q4 failure (3/6 in Run 1, 2/6 in Run 2), so the comparison does not reuse
stale numbers.

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/tools.go` | New `DefinitionTool` (`find_definition`): exact-name graph lookup plus a 5-result search fallback; identifier normalization; `SetProjectRoot`; registered **first** in `CreateDefaultTools` |
| `internal/agent/agent.go` | One system-prompt rule: for "which file defines X" questions, call `find_definition` with the bare name before searching |
| `internal/agent/definition_tool_test.go` | Table-driven tests, formatter-parity test, nil-graph test, registry/prompt tests, loop-level q4 regression |

Mechanism: BM25 mass ranks documentation above the declaration for `"Command"`.
The graph keys on the exact symbol name and already holds
`Command [type] command.go:50-260` (the MCP tool returned this in the Week 12
probe). The agent simply had no way to ask that question. No ranker code, no
score boost, and no `internal/index` change are involved — the rejected C14
`hybrid.go` is not in this tree.

Formatting reuses `index.FormatGraphDefinitions` + `index.FormatSearchResults`,
the same functions MCP `handleFindDefinition` uses, so agent and MCP output
cannot drift. A parity test fails if they do.

Strict argument decoding is used (`decodeArgs`, accepted/required `name`), so a
model that sends `{"query": ...}` gets a corrective message naming the accepted
key instead of a silently unfiltered lookup.

## 3. Tests added

`internal/agent/definition_tool_test.go`:

- `TestDefinitionTool_Execute` — 13 cases: bare name; leading/trailing kind
  words; backticks; whitespace; method kind word; phrase token fallback
  (`"Command in cobra"`); kind-word-only rejection; empty name; unknown
  argument; malformed JSON; search fallback without a graph node; no match.
- `TestDefinitionTool_MatchesSharedFormatters` — output must equal the shared
  MCP formatters byte for byte.
- `TestDefinitionTool_NoGraphFallsBackToSearch` — a searcher with a nil graph.
- `TestNormalizeDefinitionName` — 10 normalization cases.
- `TestCreateDefaultTools_DefinitionIsFirst` — registry order.
- `TestSystemPrompt_DefinitionRule` — rule present exactly once.
- `TestAgent_FindDefinitionLoopsBack` — loop-level regression using the exact
  call string and question from the measured runs; asserts the tool result
  (`Command [type] command.go:50-260`) reaches the model and the answer names
  `command.go`.

These tests fail on `a70db8a` (the tool does not exist); the behavioral
before/after is the batch table in §5.

## 4. Old and new tests, full checks

| Check | Result |
|---|---|
| `gofmt -l .` | clean |
| `go vet ./...` | pass |
| `go build -o /dev/null ./cmd/teammate` | pass |
| `golangci-lint run` (cache cleaned first) | 0 issues |
| `go test -count=1 ./internal/... ./tests/unit/` | **15/15 packages ok** |
| `go test -race -count=1 ./internal/agent/` | pass |
| `make bench` | geomean **+0.16 %** and **+1.10 %** time across two runs, **+0.03 %** allocs; no benchmark above 10 % |
| Tracing on/off | traced batches answered `command.go`; two untraced runs answered `command.go`; no `<tool` on stdout |

Environment note: a stale golangci-lint result cache replayed issues recorded
in another worktree (`../wt-c12/...`). `golangci-lint cache clean` produced
`0 issues` in the same tree.

## 5. Results

### 5.1 Batches

**Run 2 (artifact-backed); invalid batch logged.**

| Batch | Binary | answer-correct | clean | wrong | error | empty |
|---|---|---|---|---|---|---|
| c18base-a | baseline | 28/30 | 28 | 2 | 0 | 0 |
| c18base-b | baseline | 26/30 | 26 | 2 | **2 ENV** | 0 |
| c18base-b2 (re-run of B) | baseline | 26/30 | 26 | 3 | 1 ENV | 0 |
| **baseline total (A + B2)** | | **54/60** | **54** | **5** | **1 ENV** | **0** |
| c18a | candidate | 30/30 | 30 | 0 | 0 | 0 |
| c18b | candidate | 30/30 | 30 | 0 | 0 | 0 |
| **candidate total** | | **60/60** | **60** | **0** | **0** | **0** |
| gate (q4 ×6) | candidate | 6/6 | 6 | 0 | 0 | 0 |

`c18base-b` is invalid per `tester.md` (two ENV-ERRORs: `connect to ollama …
context deadline exceeded` on q1-r2 and q8-r1, verified against a live
`/api/version`). It is kept on disk and excluded from the totals. `c18base-b2`
has one ENV-ERROR (q1-r3, Ollama timeout at step 4), allowed with verification.

**Run 1 (before the reset, batch files lost).**

| Batch pair | answer-correct | wrong | error |
|---|---|---|---|
| baseline (c18base-a/b) | 54/60 (28 + 26) | 4 | 2 |
| candidate (c18a/b) | 59/60 (29 + 30) | 0 | 1 (unparseable call, C12 class) |

Pooled across both runs: baseline **108/120**, q4 **5/12**; candidate
**119/120**, q4 **12/12**.

### 5.2 Per question (Run 2, answer-correct /6)

| Q | Baseline | Candidate | Delta |
|---|---|---|---|
| q1 | 5/6 | 6/6 | +1 |
| q2 | 5/6 | 6/6 | +1 |
| q3 | 6/6 | 6/6 | 0 |
| **q4** | **2/6** | **6/6** | **+4** |
| q5 | 6/6 | 6/6 | 0 |
| q6 | 6/6 | 6/6 | 0 |
| q7 | 6/6 | 6/6 | 0 |
| q8 | 6/6 | 6/6 | 0 |
| q9 | 6/6 | 6/6 | 0 |
| q10 | 6/6 | 6/6 | 0 |

Run 1 baseline q1 was 5/6 and q4 3/6; candidate q1 5/6 and q4 6/6. The two runs
differ only in which baseline questions lose a run — the q4 direction is the
same in both, and the candidate is 12/12 on q4 across runs.

### 5.3 Every non-clean run, hand-audited (Run 2)

| Batch/run | Verdict | Class | Evidence |
|---|---|---|---|
| c18base-a/q4-r1 | WRONG | doc guess; declaration absent from search | `graph_query:1; search:1`, answered from documentation |
| c18base-a/q4-r3 | WRONG | doc guess | `search:2`, no answer tag |
| c18base-b/q1-r2 | ENV ERROR | Ollama `context deadline exceeded` | batch invalid; excluded |
| c18base-b/q8-r1 | ENV ERROR | Ollama `context deadline exceeded` | batch invalid; excluded |
| c18base-b2/q1-r3 | ENV ERROR | Ollama timeout at step 4 (`search:2`, 2 read errors first) | allowed single ENV error; repeated `curl /api/version` OK |
| c18base-b2/q2-r3 | WRONG | answered from search without the declaration | `search:1` |
| c18base-b2/q4-r2 | WRONG | doc guess | `graph_query:1; search:1` |
| c18base-b2/q4-r3 | WRONG | doc guess; invented read | `search:2; read_file:1` |
| candidate | — | **none** | 60/60 clean |

Run 1's non-clean runs (all hand-audited at the time): baseline q1 prose answer,
three q4 doc guesses, two q4/q5 read-loop errors; candidate's single error was
a malformed `find_definition` call (missing `}`) — the C12 class, not the tool.

### 5.4 Tool census and timing (Run 2)

| Batch | `find_definition` | steps (mean) | tools (mean) | mean wall | median | max |
|---|---|---|---|---|---|---|
| c18base-a | 0 (tool absent) | 2.17 | 1.17 | 29.4 s | 23.2 s | 76.4 s |
| c18base-b2 | 0 (tool absent) | 2.37 | 1.40 | 33.2 s | 23.5 s | 170.4 s |
| c18a | **30/30 runs** | 2.00 | 1.00 | 20.8 s | 19.2 s | 32.5 s |
| c18b | **30/30 runs** | 2.03 | 1.03 | 17.9 s | 16.3 s | 48.1 s |

Both binaries ran under heavier host load than Run 1 (baseline max 170 s vs
95 s), so compare within the run: the candidate spends one tool call where the
baseline often spends two or three, and its tail is far shorter.

## 6. Comparison with the previous commit

Baseline: `a70db8a` (docs-only; code identical to `3596c9f`), measured fresh on
the same restored corpus, config and machine.

- **q4: 2/6 → 6/6 (Run 2); 3/6 → 6/6 (Run 1).** Pooled 5/12 → 12/12, with the
  tool firing in every candidate q4 run and returning `command.go` as the
  first line. This is the pre-registered target and it is met twice.
- **Total: 54/60 → 60/60 (Run 2); 54/60 → 59/60 (Run 1).** The baseline
  reproduced 54/60 in three independent batch pairs (two of them valid), which
  makes the comparison stable; the candidate is at or above the band in both
  runs.
- No question regressed in either run.
- Run 2 has zero non-clean runs; Run 1's single error was a malformed call by
  the model.

## 7. Benchmarks

`make bench` on the final tree, twice: geomean **+0.16 %** and **+1.10 %**
time, **+0.03 %** allocs on the final run; no benchmark above the 10 %
threshold. Parser untouched. `benchmarks/baseline.txt` was not modified
(sha256 `20f3f6bf…`). The agent-level timing evidence is the ledger in §5.4,
not benchstat.

## 8. Decision and artifacts

Recommendation: **keep**. Delivered as `1bd5e86` on branch `c18` and pushed to
`origin/c18` at your request; `main` is untouched. The intervention fires on the
observed input distribution (60/60 in each run), converts q4's failing path into
a single exact lookup, removes the long read-loop tail, and regresses nothing.

Caveats to weigh:

- The prompt rule is bundled with the tool. The tool alone was not measured; if
  you want attribution, that is a separate batch pair.
- All 10 questions now route through `find_definition` first. It did not hurt any
  question and removed the remaining q1/q2 losses in Run 2, but the prompt rule
  is a global behaviour change, not a q4-only switch.
- Run 1's raw batches are gone; Run 2's are on disk under the paths above and
  are the audit trail.

Not done, per the rules: no commit, no push, no merge of the dirty `main`
checkout, no pruning of the prunable worktrees.
