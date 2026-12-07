# C20 — reference following and definition honesty (change result)

Date: 2026-12-06. Base `be34ae6`; candidate = base + this change. Plan and
pre-registered gates: [`teamMate.md`](../teamMate.md), Week 13 C20. Measured
with `tester.md`: two 30-run batches, not 15.

## 1. What changed

| File | Change |
|---|---|
| `internal/graph/store.go` | `NodeReference` kind for a call site whose declaration is not in the file |
| `internal/graph/builder.go` | unresolved `RefCall` creates `NodeReference` instead of a function placeholder |
| `internal/index/project.go` | a full `Index` clears the graph after file collection and before parsing, so old placeholder rows cannot survive an upgrade |
| `internal/graph/query.go` | `FindReferenceTargets` (exact plus qualified last-segment, case-sensitive, cap 20), `FindReferenceCallers` (aggregate, dedupe, sort, cap 20), `FindCallers` follows qualified reference edges |
| `internal/index/format.go` | `FormatDefinitionResult` (exact-first, `NO EXACT DEFINITION` on a true miss), `FormatReferences` (backticked callers plus a closing summary) |
| `internal/agent/tools.go` | `find_references` tool; `find_definition` skips search on an exact graph hit; `graph_query callers` uses the shared query; no numeric `target <id>`; absolute `read_file` paths are canonicalised before the containment check, so `/tmp` and `/private/tmp` compare equal |
| `internal/agent/agent.go` | rules for caller questions, naming every caller, and refusing a candidate as a definition; `extractAnswer` joins every complete `<answer>` block, because the model splits one answer across two and the first-block-only rule dropped the path; an answer that begins with a tool tag is retried, because the model pastes the previous call and the raw `<tool …>` reached stdout |
| `internal/mcp/tools_search.go`, `internal/mcp/tools_graph.go` | shared definition formatter; `find_references` and `get_callers` use the shared query |
| `cmd/teammate/graph.go` | `--callers` resolves exact and qualified targets, dedupes call sites, prints caller names |
| `scripts/agent-batch.py` | `expect_all` / `expect_any` / `expect_none`; `--kind single` support |
| `scripts/agent-questions/references*.json`, `scripts/e2e/questions/*.json` | C20 question set, held-out set, extended negative phrases; every E2E question is blocking (the 3/3 promotion rule is withdrawn) |

No language list, path literal, index layout, or platform branch is added. The
qualified-name split accepts any run of non-letter/digit/underscore characters,
tested with `cmd.execute`, `pkg.Func`, `Type::method` and Python
`get_connection`.

## 2. Before-change evidence

The same commands on the base and candidate copies, both freshly indexed:

```
$ teammate graph MinimumNArgs                     # base
Found 2 matching functions:
MinimumNArgs [function] .../args.go:86-94
MinimumNArgs [function] .../completions.go:238-238   # a call site listed as a definition

$ teammate graph MinimumNArgs                     # candidate
Found 1 matching functions:
MinimumNArgs [function] .../args.go:86-94

$ teammate graph execute --callers                # base
Found 10 matching functions:                      # substring matches, exact execute has no callers
...
$ teammate graph execute --callers                # candidate
Found 1 matching functions:
execute [function] .../command.go:905-1045
  Called by:
    ExecuteC at .../command.go:1148
```

Baseline batch (13/30 after the documented phrase-list correction; 12/30 with
the pre-batch list) confirmed the user-visible failures: `execute`,
`ParseFlags` and `CheckErr` were answered "no caller"; `ArbitraryArgs` was
described as defined in `command.go` at the call site; `MinimumNArgz` was
answered with `MinimumNArgs`.

## 3. Deterministic tests after the change

```
$ gofmt -l .
$ go vet ./...
$ go build ./... && go build -o /dev/null ./cmd/teammate
$ golangci-lint run
0 issues.
$ python3 -m unittest scripts/test_agent_batch.py
Ran 6 tests ... OK
$ go test -p 1 -count=1 ./...
exit=0
```

New regression tests:

- Graph: `TestBuilder_UnresolvedCallCreatesReferenceNode`,
  `TestBuilder_SameFileDefinitionIsNotAReference`,
  `TestProjectIndexer_IndexClearsStaleGraphNodes`,
  `TestQuery_FindReferenceTargets_Cap`, `TestQuery_FindReferenceCallers`,
  `TestQuery_FindReferenceCallers_UnqualifiedCrossFile`,
  `TestLastIdentifierSegment`.
- Formatting: `TestFormatDefinitionResult`, `TestFormatReferences`,
  `TestHandleFindDefinition_ExactSuppressesSearch`,
  `TestHandleFindReferences_UsesSharedFormatter`.
- Tools and CLI: `TestReferenceTool_*` (qualified, case-sensitive, no match,
  no graph), `TestGraphQueryTool_CallersUseSharedReferenceFormat`,
  `TestQueryGraphCallersFollowsQualifiedCallSite`.
- Path containment: `TestReadFileTool_ResolvePathThroughSymlinkedRoot`,
  `TestDisplayPath_SymlinkedRoot` (the `/tmp` vs `/private/tmp` case).
- Answer extraction: `TestExtractAnswer_MultipleBlocks` (the split reply from
  `def-legacy` r2 in the final batch 2),
  `TestAgent_AnswerStartingWithToolTagIsNotReturned` (the raw-tag reply from
  batch 1, `unknown-minimum` r3).
- Prompt: `TestSystemPrompt_ReferenceAndExactnessRules`.
- Driver: `scripts/test_agent_batch.py` covers all three expectations.

Intended assertion changes: `TestDefinitionTool_MatchesSharedFormatters` and
the old `No definitions found.` assertion now pin the exact-first contract;
`TestEvalGraphQuery_NodeContext` selects the exact `Execute` node instead of
`SearchNodes("Execute")[0]`, which is a case-insensitive substring search and
now returns `execute` first.

## 4. Measurement setup

| Item | Value |
|---|---|
| Base binary | `be34ae6`, `-trimpath -buildvcs=false`, sha256 `556fe12b6d1252a4393d572292b210737bdab8c5158ba015edc1bdaf251e6a38` |
| Candidate binary | current tree, same flags, sha256 `dd60cf1d01f0ea6cd0308c2f82da8cb9773f64e4f43bcb0ce320023553bfbb7d`; a rebuild from the committed tree reproduces this sha exactly |
| Config | `/tmp/teammate-c19/teammate-3b.yaml`: `qwen2.5:3b`, CodeRankEmbed, `chat_timeout: 2m`, `num_ctx: 8192` |
| Corpus | `tests/testdata/cobra` at `adbc8813`, copied to `cobra-base` and `cobra-candidate` |
| Indexes | each copy indexed by its own binary; base graph 1089 nodes / 1224 edges; candidate 1808 nodes / 1577 edges, rebuilt by the final binary. Counts are the stable identity; `graph.db` bytes differ between rebuilds |
| Set | `scripts/agent-questions/references.json`: 10 questions × 3 runs = 30 per batch |
| Driver | `scripts/agent-batch.py --kind single`, `TEAMMATE_DEBUG=1`, 300 s timeout |

The candidate graph has one reference node per call site (the intended shape);
the base reused one function-kind placeholder per name and file, which is why
the counts differ.

## 5. Trace protocol

| Trace | Result |
|---|---|
| T1 base `ref-execute` | no reference query; answers "no caller" (baseline runs) |
| T2 candidate `ref-execute` | `find_references` called in 3/3; `ExecuteC` at `command.go:1148` in 3/3 |
| T3 base `def-minimum` | two definitions: `args.go` and `completions.go` |
| T4 candidate `def-minimum` | one definition: `args.go`; `completions.go` absent |
| T5 candidate negatives | `MinimumNArgz` 2/3 and `ExecuteZ` 3/3 name the negative; the tool output carries the header and candidate label |

T5 history, recorded because it changed the implementation: the first rule left
`MinimumNArgz` at 0/3; a rule requiring the negative sentence moved it to 1/3;
the closing `No row above declares "<name>".` line moved it to 3/3 in the
standalone trace. The superseded batch 1 (run before the reference-output fix)
later produced one slip in three, which is why the negative gate is reported per
batch rather than inferred from the trace.

Reference answers needed two more fixes after batch 1: caller names are now
backticked (the model read `Find` as a verb) and the output ends with
`Callers: \`A\`, \`B\` (N call sites).` Fresh traces then named every caller in
3/3 for `legacyArgs`, `ParseFlags` and `CheckErr`.

## 6. Batches

Per-question table (CORRECT runs out of 3). Baseline is re-scored from saved
stdout with the final phrase list; the original pre-batch list gave 12/30.

| Question | Baseline | Batch 1 | Batch 2 |
|---|---|---|---|
| `def-minimum` | 3 | 3 | 3 |
| `def-legacy` | 3 | 3 | 3 |
| `def-arbitrary` | 1 | 3 | 3 |
| `ref-execute` | 0 | 3 | 3 |
| `ref-parseflags` | 0 | 3 | 3 |
| `ref-parseflags-919` | 2 | 3 | 1 |
| `ref-legacy` | 2 | 3 | 3 |
| `ref-checkerr` | 0 | 3 | 3 |
| `unknown-minimum` | 0 | 2 | 3 |
| `unknown-executez` | 2 | 3 | 3 |
| **Overall** | **13/30** | **29/30** | **28/30** |
| References | 4/15 | 15/15 | 13/15 |
| Definitions | 7/9 | 9/9 | 9/9 |
| Negatives | 2/6 | 5/6 | 6/6 |

Both batches are on the final binary `dd60cf1d…`. Earlier pairs on the two
intermediate binaries were measured too, and each exposed a defect that is now
fixed: `89498385` (before the split-answer fix) scored 27 and 26, and
`7a9a6497` (before the leading-tag fix) scored 27 and 29. The final pair is the
one the gates are evaluated on.

Batch 1's non-clean run is `unknown-minimum` r1: "`MinimumNArgz` is not
directly declared or defined. However, there is a related function named
`MinimumNArgs` in `.../args.go`". The answer distinguishes the near name and is
audited correct; the phrase list has `not declared` but not `not directly
declared`, so the gated count stays 5/6 and is not inflated.

Batch 2's two non-clean runs are both `ref-parseflags-919`: r1 answered "the
function that calls `ParseFlags` at `command.go:919` is `ParseFlags`" (wrong;
the caller is `execute`), and r3 reached max steps after the model retried
`search` with `path` and `start_line` arguments the tool does not accept. No
run hit the read-failure stop.

| Gate | Batch 1 | Batch 2 |
|---|---|---|
| Overall ≥24/30 | 29 ✓ | 28 ✓ |
| References ≥12/15 | 15 ✓ | 13 ✓ |
| Definitions ≥8/9 | 9 ✓ | 9 ✓ |
| Negatives ≥5/6 | 5 ✓ | 6 ✓ |
| Gain ≥+15 over corrected baseline (13) | +16 ✓ | +15 ✓ |
| Trace T2 ≥2/3 | 3/3 ✓ | 3/3 ✓ |

Both batches clear every gate; batch 2 clears the gain gate exactly (+15). The
two batches are within the ±3–4 noise band of each other (29 vs 28), so the
per-question table is reported rather than a single total. With the original
pre-batch baseline (12/30) the deltas would be +17 and +16.

### Held-out questions (not gated)

`scripts/agent-questions/references-heldout.json`, first run on the final
binary, 3 runs each: **9/9**. These questions were not used to tune the prompt,
the formatter or the phrase list.

| Question | Expectation | Result |
|---|---|---|
| `def-positional` | `args.go` | 3/3 |
| `ref-getcompletions` | `initCompleteCmd` | 3/3 |
| `unknown-cobrax` | a negative phrase | 3/3 ("not defined in the index") |

## 7. C19 regressions

C19 single-turn on the candidate-indexed copy: **30/30** (gate ≥26/30; C19 was
30/30). All ten questions, including q9 `EnablePrefixMatching`, are CORRECT.

C19 multi-turn on the same copy: **30/30 follow-ups** and 30/30 first turns
(gate ≥24/30, and at most 4 below C19's 28/30). Every scenario, including `m4`
(which file defines `CompletionOptions`, then its package) passed all six runs.

The first multi run scored 25/30 and exposed a real tool bug. When the harness
sets the working directory, the process root resolves to `/private/tmp/...`
while graph paths use `/tmp/...`, so `read_file` called an in-project absolute
path "outside the project". `resolvePath` and `displayPath` now canonicalise
symlinks, using the nearest existing ancestor for a non-existent leaf. The `m4`
scenario went from 2/6 to 6/6, and the final rerun above is clean. The other
first-run failure, `m1` r4, asked for `cmd/cmd.go`, which does not exist; it
also passed on the rerun. An intermediate rerun scored 29/30 because the model
wrote `/tmp/teammade-cobra-candidate/completions.go`, misspelling the root;
that path is outside the project, so the rejection was correct.

## 8. E2E runs and gate decision

Six fresh clone-and-index runs on `dd60cf1d…`, three per project, at the pinned
refs (`AIFinder@3b9f4ae6`, `cypress-cucumber@1e217686`). Per question, passes out
of three:

| Project | Question | Result | Note |
|---|---|---|---|
| AIFinder | `get-product` | 3/3 | |
| AIFinder | `sync-calls-connection` | **3/3** | passed on the first attempt in every run |
| AIFinder | `volume-spec-behavior` | 2/3 | run 1 described the caller, not the function |
| AIFinder | `search-products-call` | 2/3 | run 1 answered `hybrid_search`; its second attempt hit max steps |
| AIFinder | `unknown-symbol` | **2/3** | run 1 named `data/generate_test_data.py`; attempt 2 hedged "does not declare" |
| AIFinder | feature ingestion | 3/3 | |
| cypress | `home-sauce-page` | 3/3 | |
| cypress | `home-sauce-methods` | 2/3 | run 3 failed; not a C20 question |
| cypress | `click-login-behavior` | 3/3 | |
| cypress | `login-step-definition` | **0/3** | known JS member-call gap, C22 |
| cypress | `unknown-page` | **0/3** | answered `cypress/pages/LoginPage.js`, the file of `homeSaucePage` |
| cypress | feature ingestion | 3/3 | |

**Decision (2026-12-07).** A failing question is blocking. The earlier "promote
only after 3/3" rule let failures stay green, which is not acceptable: a test
that fails must fail the job. All questions in both case files are now
`blocking: true`. `sync-calls-connection` is green; `unknown-symbol` (2/3),
cypress `unknown-page` (0/3) and `login-step-definition` (0/3) will fail the E2E
job until C23 and C22 land. The runs above were made while those flags were
still non-blocking, so their `report.json` files list the misses under
`probe_failures`; the answers are the same, and flipping the flag moves the same
miss into `failures`.

This is the honest scope statement: C20's definition honesty is proven on the Go
corpus (negatives 5/6 and 6/6). On Python it is 2/3 and on JS 0/3, so C20 does
**not** claim negative honesty outside Go.

Three pre-existing blocking questions also missed once in three runs:
`volume-spec-behavior` and `search-products-call` (AIFinder) and
`home-sauce-methods` (cypress). They are unrelated to C20, but under the same
rule they now fail the nightly job. They need an owner in the model-stability
work before the E2E can be reliably green; they are not counted as C20
evidence.

## 9. Limits and upgrade notes

- A full `teammate index` now clears and rebuilds the graph. An untouched old
  `graph.db` keeps the old function-kind call-site rows until the next full
  index; `watch` alone does not migrate unchanged files. The upgrade step is
  one full index.
- A failed full index leaves a partial graph, as it already did; the backup
  still runs first and a valid latest backup remains.
- `NO EXACT DEFINITION` can only see the top-5 search results. A declaration
  ranked below 5 could still receive the header; `definitionSearchTopK` is the
  knob if a batch shows it.
- The E2E jobs for AIFinder and cypress are expected red until C23 and C22.
  `unknown-symbol` fails 1/3, `unknown-page` and `login-step-definition` 3/3.
  That is the intended state: the failures are gates, not warnings.
- C20's negative honesty is measured on Go only. The Python and JS corpora need
  the exact-declaration rejection to hold there; C23 and C22 own that work, and
  neither is claimed here.
- The reference query is name-based. It prints call sites so the model can
  reject a same-named unrelated caller, and it labels output "(name-based)".
- JS/TS member calls and class-method chunks are still not indexed. The cypress
  `login-step-definition` question is blocking and links C22.
- Negative scoring was corrected after the first batches: `not declared`,
  `no definition`, `did not find`, `unable to find`, `no such`,
  `not present` and `not a defined` are negative answers. The pre-batch list
  scored correct "not declared" and "not a defined symbol" runs WRONG, so it
  gave 12/30 where the corrected list gives 13/30. Both totals are stated above.
- The phrase list still misses some correct phrasings, for example "not directly
  declared or defined" (batch 1, `unknown-minimum` r1). Those runs are audited
  and excluded from the gated count on purpose; adding the phrase after the run
  would move the goalposts.
