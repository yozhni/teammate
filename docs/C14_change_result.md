# C14 change result — declaration boost for definition questions

Date: 2026-11-23. Base commit `3596c9f`. Worktree `$T/wt-c14`.
Measured binary: `$T/teammate-c14`, sha256
`759023c722ac8525e9faa38deb0ba9036bfcbbeffd61c51711664cd9ed205471`.
Change: `internal/index/hybrid.go` +61, `internal/index/hybrid_test.go` +114
(uncommitted).

Status: **rejected, not delivered.** The ranker change does what it was written
to do on the benchmark question, but it **never fired in the 60-run batch**: no
executed `search` call contained `defines`/`defined` or a backticked symbol, so
`declaredSymbol` returned empty every time. The model reformulates q4 into
`search "Command"`, whose top-8 is documentation in both binaries. The 55/60
result is therefore a baseline re-measure, not a test of the boost, and q4 stays
broken for the query the agent actually sends.

## 1. Issue addressed, before and after

**The defect.** q4 (`Which file defines the \`Command\` struct?`) was the worst
question in the re-measure: **3/6** in the 60-run set and **18/30** in a dedicated
q4-only batch (21/36 cumulative, 58 %). The failures were a mix of a wrong file,
a denial that the struct is in the project, and invented `read_file` paths.

**Step 1 research (no code).** The declaration exists in the index as
`[type] Command (command.go:50-260)`, but it is outside the q4 top-8. The
benchmark wording ranks `[type] Group` in `command.go` first (0.0298), then
`Help`, `doc/yaml_docs.go`'s `cmdDoc` (which has a `Command *Command` field),
README, `cmdOption`, `flagCompError`, `Parent`, `Root`.

### Same input, ranker level (deterministic)

| Input | Before (`3596c9f`) | After (C14) |
|---|---|---|
| `search "Which file defines the \`Command\` struct?"` | top-1 `[type] Group` (0.0298); **no** `[type] Command` in the top 8 | top-1 `[type] Command (command.go:50-260)` (0.0378), then `Group`, `Help`, `cmdDoc` |
| other eight definition questions in the set | correct first file | correct first file unchanged |

### Real agent input (the reason for the verdict)

The agent does not send the benchmark question to `search`. The six q4 traces
contain these **executed** search calls (a reply may show the same call twice;
only the first is run):

| Query sent by the model | Calls | Triggers the boost? |
|---|---|---|
| `"Command"` | 4 | no — no `defines/defined` keyword |
| `"struct Command"` | 1 | no |
| `"Command struct definition"` | 1 | no — the trigger accepts the verb `defines/defined`, not the noun `definition` |
| `"import cobra"` | 1 | no |

The first three are the interesting ones: `"Command"` is what the model sends
most, and it is unchanged by C14. With both binaries its top-8 is README and
`site/content/user_guide.md`; the first `command.go` chunk is rank 12
(`[function] Parent`), and the `Command` declaration is not in the top 20. That
is why the model guessed `args.go`, guessed the external cobra package, or said
it could not tell.

Across **all 60 C14 runs** (not only q4), no executed search query contained
`defines`/`defined` or a backticked symbol, so `declaredSymbol` returned empty
on every call. The only queries containing the noun `definition` were
`"type PositionalArgs definition"`, `"Execute method definition"`,
`"Command struct definition"` and `"func MarkFlagsMutuallyExclusive () method
definition in source code"`; the trigger does not accept that form. The
intervention therefore fired **0 times** in the batch, and the 60-run result is
a baseline re-measure for every question, not just q4.

`tester.md` asks for a scripted-model table when possible. There is none here:
the ranker is deterministic and was checked directly with the same input, but a
scripted reply cannot test "did the model use the chunk" when the chunk is not
in the results, which is the case that actually occurred.

**What this does not fix.** Query formulation for short identifiers (the model's
own search query), docs/site content outranking source for a bare type name, the
C15 invented-path class, the C13 call-less prose class, and q1. The `graph_query`
route was tried by the model in two runs and still produced a wrong file.
`graph_query` has no `definition` action (only callers, callees, implementors,
dependencies); the MCP server's `find_definition` does return
`Command [type] command.go:50-260` first, but the agent has no such tool. That is
the concrete gap a later change would close.

## 2. What changed

| File | Change |
|---|---|
| `internal/index/hybrid.go` | `declaredSymbol(query)` recognises a definition question (`defines?`, `defined`, `definition`) and extracts a symbol from backticks, `where is X`, or `defines X`; stop words (`struct`, `type`, `file`, …) are rejected. `boostDeclarations` adds **one first-place RRF vote** (`1/(rrfK+1)`) to chunks whose `ChunkName` equals the symbol case-insensitively and whose `ChunkType` is `type` or `function`. Called between BM25 scoring and the merge. |
| `internal/index/hybrid_test.go` | New table-driven tests for symbol extraction, boost/no-boost ordering, exact-name matching, doc-chunk exclusion. |

**Risk and how it was checked.** The change touches ranking for every
definition-shaped query. The boost is exact-name and declaration-kind only, so
it cannot promote `cmdDoc` or a doc chunk. The other eight questions in the set
were run through `search` with the C14 binary and kept their correct first file.
The unsolved risk is different and decisive: the trigger is narrower than the
model's phrasing, so the common real query is unaffected.

## 3. Tests added

| Test | What it asserts | On the base |
|---|---|---|
| `TestDeclaredSymbol` (9 subtests) | backticked, bare `where`, bare `defines` forms extract `Command`/`Execute`/`ParseFlags`/`PositionalArgs`; non-definition, `what is`, `used`, and stop-word forms return `""` | does not compile — helper is new |
| `TestHybridSearcher_DeclarationBoost` | with both rankers putting `cmdDoc` first, `Command` last, the q4 question returns `Command` first | new API; behaviour proven by the CLI before/after in §1 |
| `TestHybridSearcher_NoBoostOutsideDefinitionQuestions` | `how do commands work?` keeps the old order | passes trivially, guard |
| `TestHybridSearcher_BoostIsExactNameOnly` | `CommandOptions` is not boosted above `Command` | new API |
| `TestHybridSearcher_BoostSkipsDocChunks` | a `doc_markdown` chunk named `Command` is not boosted above the type | new API |

These are new-API tests, not tests that fail on the old API: they exercise
`declaredSymbol`, which the base does not have. The pre-change ranking claim
rests on the old binary's `search` output quoted in §1, not on running these
tests against the base. This is acceptable only because the change is rejected;
a delivered change would need a behaviour-only regression test.

## 4. Old and new tests, full checks

In `$T/wt-c14` at `3596c9f` + the change:

| Check | Command | Result |
|---|---|---|
| format | `gofmt -l internal/index/hybrid.go internal/index/hybrid_test.go` | clean |
| build | `go build ./...`, `go build -o /dev/null ./cmd/teammate` | OK |
| vet | `go vet ./...` | OK |
| unit + integration | `go test -count=1 ./internal/... ./tests/unit/` | **15/15 packages ok** |
| race | `go test -race -count=1 ./internal/index` | OK |
| lint | `golangci-lint run` | **0 issues** |
| artifact | `go build -o $T/teammate-c14 ./cmd/teammate` | sha256 `759023c7…` |
| benchmarks | `make bench` (twice) | **invalid, host-loaded; see §7** |

No code changed after the binary was built.

## 5. Results

Two 30-run batches, one at a time, 10 questions × 3 runs, `$T/teammate-3b.yaml`,
`qwen2.5:3b`, `TEAMMATE_DEBUG=1`. Artifacts: `$T/measure/c14a`,
`$T/measure/c14b` (`.out`, `.err`, `summary.tsv`, logs). Corpus and index are the
same as the re-measure: 36 project `.go` files, all six target files present,
index newer than the tree.

### 5.1 Batches

| Batch | answer-correct | clean | wrong | error | empty | mean s | median s | max s |
|---|---|---|---|---|---|---|---|---|
| c14a | 28/30 | 28 | 1 | 1 | 0 | 13.6 | 11.4 | 38.5 |
| c14b | 27/30 | 27 | 3 | 0 | 0 | 25.3 | 20.4 | 82.0 |
| **combined** | **55/60** | **55** | **4** | **1** | **0** | **19.5** | **14.8** | **82.0** |
| baseline (`3596c9f`) | 56/60 | 56 | 2 | 2 | 0 | 14.0 | 10.1 | 92.5 |

### 5.2 Per question (answer-correct /6)

| Q | Baseline | C14 | Verdict |
|---|---|---|---|
| q1 `Execute` | 5 | 5 | same |
| q2 `ParseFlags` | 6 | 6 | same |
| q3 `PositionalArgs` | 6 | 6 | same |
| q4 `Command` struct | **3** | **2** | −1, the target question |
| q5 `GenBashCompletionV2` | 6 | 6 | same |
| q6 `NoArgs` | 6 | 6 | same |
| q7 `MarkFlagsMutuallyExclusive` | 6 | 6 | same |
| q8 `GenManTree` | 6 | 6 | same |
| q9 `EnablePrefixMatching` | 6 | 6 | same |
| q10 `SetFlagErrorFunc` | 6 | 6 | same |

Only q4 moved, and it moved down within the noise band. No other question
regressed.

### 5.3 Every non-clean run, hand-audited

| Run | Verdict | What happened | Class |
|---|---|---|---|
| `c14a/q4-r1` | ERROR | Search `"Command"`; reads `cmd/command.go` (error, hint `command.go`), `internal/command.go` (same hint), `main.go` (missing) → C15 guard stops after 3 failed reads; stdout empty | invented paths, C15 guard |
| `c14a/q4-r2` | WRONG | Search `"Command"` + `graph_query`; “we cannot definitively determine which file defines the `Command` struct using the current tools”; no file read | call-less prose accepted (C13) |
| `c14b/q1-r3` | WRONG | Three `read_file` calls ok, but answers about lowercase `execute` inside `ExecuteC`, quoting `1148: err = cmd.execute(flags)`; expected `Execute` in `command.go` | wrong symbol / prose acceptance |
| `c14b/q4-r1` | WRONG | Two `graph_query` + `read_file`; claims `args.go` defines the struct because line 29 mentions `Command` | reference mistaken for declaration |
| `c14b/q4-r2` | WRONG | Two executed `"Command"` searches (four call lines), one `"import cobra"` search, one `graph_query`; concludes the struct is defined in `github.com/spf13/cobra`, “likely … `main.go` or `cmd.go`” | import mistaken for declaration; no file read |

No "misc" row. The two q4 correct runs (`c14a/q4-r3`, `c14b/q4-r3`) answered
from search only; neither read `command.go`, and neither sent a query that
triggered the boost (`"struct Command"`, `"Command struct definition"`).

### 5.4 Tool census and timing

| Metric | C14 (60) | Baseline (60) |
|---|---|---|
| tool calls | 78 | 80 |
| calls ok | 73 — `search` 61, `read_file` 8, `graph_query` 4 | 73 — `search` 62, `graph_query` 7, `read_file` 4 |
| tool errors | **5** — all `read_file` `no such file` | 7 — `read_file` 6, `search` 1 |
| mean steps/run | 2.28 | 2.30 |
| mean / median / max wall | 19.5 / 14.8 / 82.0 s | 14.0 / 10.1 / 92.5 s |
| unparsed tags / malformed calls | 0 / 0 | 0 / 0 |

Timing is not comparable across batches; c14b ran while the host was loaded
(median 20.4 s vs c14a's 11.4 s) and is reported only for completeness.

## 6. Comparison with the previous commit

Baseline `3596c9f` on the same questions, same corpus: **56/60**, q4 **3/6**.

| | Baseline | C14 | Delta |
|---|---|---|---|
| answer-correct | 56 | 55 | −1 |
| clean | 56 | 55 | −1 |
| wrong | 2 | 4 | +2 |
| error | 2 | 1 | −1 |
| q4 | 3/6 | 2/6 | −1 |

Fisher's exact test: 55/60 vs 56/60 **p = 1.00**; q4 2/6 vs 3/6 **p = 1.00**.
Both are inside the ±3–4 run noise band.

The comparison is weaker than a normal A/B because the intervention **did not
fire**: no executed search in the 60 runs matched `defines?|defined` plus a
symbol (and none contained a backticked symbol), so the ranked lists were the
baseline lists. The −1 q4 and −1 total are sampling, not a measured effect. The
ranker-level change is proven (§1), but the agent-level change is not exercised
anywhere in the batch.

**Pre-declared criteria (from `docs/agent-change-log.md` §9):**

1. *q4 ≥ 5/6 in the 60-run set* — **not met** (2/6), and the trigger did not
   fire, so the criterion cannot be met by this implementation.
2. *Total CORRECT ≥ baseline* — **not met** (55 < 56), though inside noise.
3. *No other question worse* — **met** (only the target question moved).
4. *Ranker tests* — **met** at the unit level.
5. *Validate on a second project* — **not done**, because the change was
   rejected after the trigger analysis.

## 7. Benchmarks

Two `make bench` runs on the final tree, both against
`benchmarks/baseline.txt` (sha256 `20f3f6bf…`). The parser package is untouched
by C14 (the diff is confined to `internal/index`), so these are smoke checks,
not a parser gate.

| Run | Host state | Geomean | Worst benchmark | Verdict |
|---|---|---|---|---|
| 1 | loadavg 8.27; Chrome helper ~116 % CPU | 762.0 µs → 839.5 µs, **+10.16 %** | `ParseLarge` +16.19 % ±68 % | invalid |
| 2 | loadavg 13.13; Chrome ~100 %, `mediaanalysisd` ~36 % | 762.0 µs → 992.9 µs, **+30.30 %** | `ParseLarge` +58.01 % ±173 %, `ParseMedium` +61.88 % ±147 % | invalid |

The variance (±68 % to ±173 %) is larger than the effect, and the same package
measured +2.54 % on the previous entry. Nothing here can be attributed to C14.
No regression decision is claimed; both runs are appended to `BENCHMARK.md`
with the host-load caveat and marked **invalid**.

## 8. Decision and artifacts

**Verdict: reject, do not deliver.** The ranker works only when the query
contains `defines`/`defined` plus the symbol (or a backticked symbol), which the
benchmark question does. The agent instead sends `"Command"` — a bare identifier
that returns documentation in the top 8 and puts the declaration below rank 20.
The change therefore does not address the observed failure, and it fired **0
times** in the 60-run batch, so that batch is a baseline re-measure rather than
a test. Total 55/60 vs 56/60 and q4 2/6 vs 3/6 are sampling noise, not a
regression.

The evidence points away from the ranker and toward the agent's search query:
for definition questions the loop should search the declaration form
(`type Command struct`) or use the symbol/graph route, rather than the bare
name. That is a different change with a different trigger and must be proposed
and measured separately; it is not part of C14.

Artifacts: worktree `$T/wt-c14` (base `3596c9f`, 2 modified files, uncommitted);
binary `$T/teammate-c14` sha256 `759023c7…`; batches `$T/measure/c14a`,
`$T/measure/c14b`; driver `$T/c14-30run.py`; baseline batches
`$T/measure/rem-a`, `$T/measure/rem-b`, `$T/measure/rem-q4`; corpus and index
`$T/project2`.

Nothing was committed or pushed. Retention (`tester.md` §8): no commit landed,
so the last three delivered changes remain C12 (`2315cb8`), C15 (`7ae1a5d`) and
C17 (`3596c9f`); no report is archived.
