# Measurement repair result — corpus restored, C4 re-baselined

Date: 2026-11-19. Base commit `e8d731f` (C1–C4). **No code changed in this
step**; this report covers the environment repair required by
`docs/agent-change-log.md` §7.0 and the re-baseline that follows it.

Status: **complete, awaiting review.** Binary `$T/teammate-c4`, sha256
`3ab4249f731cfd226d02cefbf613e34f58b7a5e12711b4a252e995c816e36a18` (rebuilt at
the end: identical). Corpus `$T/project2`, index built 2026-11-19, 19 source
files / 873 chunks.

## 1. Issue addressed, before and after

**Before.** `$T/project` — the corpus every batch from C2 to C6 ran in —
contained **0 files** outside `.git/` and `.teammate/`. The index was older
(2026-11-14) and still held the real paths, so `search` worked while every
`read_file` failed. See the change log §7.0 for how this was found.

| Check | `$T/project` (broken) | `$T/project2` (repaired) |
|---|---|---|
| regular files | 0 | 66 |
| `*.go` files | 0 | 36 (19 indexed source files) |
| target files present | 0/6 | 6/6 |
| `read_file` ok / calls, whole series | 0/110 | **1/7** |
| tool errors, 60 runs | 17 (0.28/run) | **6 (0.10/run)** |

### Scripted-model smoke test (the check `tester.md` §0 now requires)

Same bytes to the same binary, model held constant (`$T/fake_ollama.py`,
port 11502), cwd `$T/project2`:

```
smoke-rel  (read_file "command.go")
  [agent] tool search    took=3ms ok
  [agent] tool read_file took=0s  ok          <- the tool works on the repaired corpus
  stdout: ParseFlags is defined in command.go

smoke-abs  (read_file "<abs>/project2/command.go", the exact path `search` prints)
  [agent] tool read_file took=0s  error: absolute paths not allowed   <- still C8's job
  stdout: ParseFlags is defined in command.go
```

**What the repair does not fix.** `search` prints absolute paths and C4's
`read_file` rejects them, so a model that copies the path it was shown still
fails; the one successful read in the batches came from a model-chosen relative
path. The agent also rarely reads at all (7 attempts in 60 runs) and invents
paths when it does (`cmd/command.go`, `cobra/command.go`). Those are C8 and C15.

## 2. What changed

| Item | Change |
|---|---|
| corpus | new `$T/project2` = `tests/testdata/cobra` without `.git` and `testdata` (66 files) |
| index | rebuilt with the C4 binary: `teammate index` → 19 source files, 873 chunks, 37.7 s |
| drivers | `$T/c4f-30run.py`, `$T/c4g-30run.py` (same questions, `BIN=teammate-c4`, `WORK=project2`) |
| protocol | `tester.md` §0: verify corpus files exist, index not older than the tree, and one `read_file` of a `search` result succeeds, before any batch |

Known risk, and why the comparison needs the class mix as well as the counts:
the old index was built from the **real** cobra tree on 2026-11-14, so `search`
returned genuine snippets even after the files were deleted. The model therefore
had almost the same information in both environments; only `read_file` and the
error messages were broken. That is why the answer count barely moves (§6) while
the failure classes change completely.

## 3. Tests added

No code change, so no regression tests. The equivalent is the two scripted
fixtures above (`$T/smoke-rel.json`, `$T/smoke-abs.json`), which pin the two
facts that matter: a relative read succeeds, an absolute read is still rejected
until C8. Their outputs are quoted in §1.

## 4. Old and new tests, full checks

All in `$T/wt-c3` at `e8d731f`:

| Check | Command | Result |
|---|---|---|
| format | `gofmt -l .` | 0 files |
| build | `go build ./...`, `go build -o /dev/null ./cmd/teammate` | OK |
| vet | `go vet ./...` | OK |
| unit + integration | `go test -count=1 ./internal/... ./tests/unit/` | **15/15 packages ok** |
| race | `go test -race ./internal/agent ./internal/router` | OK |
| lint | `golangci-lint run` | 6 issues, all pre-existing `errcheck`, **0 new** |
| artifact | rebuild `teammate-c4` | sha256 identical to the measured binary |

## 5. Results

Two 30-run batches, 10 questions × 3 runs, same config (`$T/teammate-3b.yaml`,
`qwen2.5:3b`). Artifacts: `$T/measure/c4f`, `$T/measure/c4g`.

### 5.1 Batches

| Batch | answer-correct | clean | wrong | error | empty | mean s | median s | max s |
|---|---|---|---|---|---|---|---|---|
| c4f | 25/30 | 25 | 4 | 1 | 0 | 35.0 | 31.1 | 180.6 |
| c4g | 27/30 | 27 | 3 | 0 | 0 | 46.5 | 36.9 | 237.7 |
| **combined** | **52/60** | **52** | **7** | **1** | **0** | 40.7 | 31.8 | 237.7 |

Tool census: 84 calls — `search` 72 (72 ok), `graph_query` 5 (5 ok), `read_file`
7 (**1 ok**, 4 `absolute paths not allowed`, 2 `no such file`).
Timing ledger: LLM steps 2317 s (94.8 %), tools 43.9 s (1.8 %), residual 83 s
(3.4 %, per-run max 3.1 s).

### 5.2 Per question (correct /6, errors)

| Q | broken (c4d+c4e) | repaired (c4f+c4g) | |
|---|---|---|---|
| q1 `Execute` | 5 | **6** | better |
| q2 `ParseFlags` | 3 | **5** | better |
| q3 `PositionalArgs` | 5 | 5 | same |
| q4 `Command` struct | 5 (err 1) | **2** (err 1) | **worse** |
| q5 `GenBashCompletionV2` | 6 | 6 | same |
| q6 `NoArgs` | 4 | **6** | better |
| q7 `MarkFlagsMutuallyExclusive` | 6 | 6 | same |
| q8 `GenManTree` | 5 | **6** | better |
| q9 `EnablePrefixMatching` | 6 | **4** | worse |
| q10 `SetFlagErrorFunc` | 5 | **6** | better |

"no question worse" fails: q4 and q9 are worse, five questions improved.

### 5.3 Every non-clean run, hand-audited

| Run | Verdict | Reply fragment | Class | Owner |
|---|---|---|---|---|
| c4f/q3-r2 | WRONG | "Since the search tool returned no results, we might need to refine our search…" + **two valid `search` calls** in the same reply | answer beats call | **C6** |
| c4f/q4-r1 | **ERROR** (10 steps) | searches and `graph_query`, then `read_file cmd/command.go` → no such file, max steps | invented path + step budget | C15, C13 |
| c4f/q4-r3 | WRONG | "Please wait while I retrieve the information." + valid `search` call | answer beats call | **C6** |
| c4f/q9-r2 | WRONG | "`prefix_matching.go` appears to be a likely candidate" (no such file) + valid `search` call | answer beats call (and a hallucinated file) | **C6** |
| c4f/q9-r3 | WRONG | "we will receive up to 8 files … we can deduce" + valid `search` call | answer beats call | **C6** |
| c4g/q2-r1 | WRONG | "I will use the search tool…" + valid `search` call + hallucinated `<tool_name>` tags | answer beats call | **C6** |
| c4g/q4-r1 | WRONG (6 steps) | "the exact file … are not clearly identifiable from the given information" | prose ending after searching docs | C13 |
| c4g/q4-r3 | WRONG (10 steps) | "likely defined in a file like `cmd.go`" after a successful read and 5 more searches | wrong chunk / step budget → wrong answer | C14, C13 |

**5 of the 8 non-clean runs are exactly the answer+call shape C6 targets** —
more direct evidence than the 5 exposures in C6's own 60 runs on the broken
corpus. One further run with the shape (`c4g/q10-r3`) still ended correct.

## 6. Comparison with the previous measurement

Same binary, same questions, only the corpus changed:

| Metric | broken | repaired | |
|---|---|---|---|
| answer-correct | 50/60 | **52/60** | +2, Fisher **p = 0.80** — inside the ±3–4 noise band, not evidence of an improvement |
| clean | 50/60 | 52/60 | p = 0.80 |
| wrong | 9 | 7 | |
| error | 1 | 1 | p = 1.00 |
| tool errors | 17 (0.28/run) | **6 (0.10/run)** | |
| `read_file` ok | 0/17 | **1/7** | |
| steps/run | 2.32 | 2.38 | unchanged |
| wall time | 21.5 s mean | 40.7 s mean | not comparable across environments; the repaired runs do real searches |

The honest reading: **the repair did not buy answers, it bought a valid
experiment.** With the stale index holding real content, the model could already
reach roughly the same answer quality; what changes is that the tools now behave
like tools, the error messages mean what they say, and the remaining failures
belong to identifiable changes (C6 five times, C13/C14/C15 once each).

## 7. Decision and artifacts

**`$T/project2` with the 52/60 C4 measurement is the new baseline.** The
`c4d`/`c4e` numbers stay on disk and in the reports as the record of the broken
environment; they must not be used for absolute claims.

Order changes on this evidence:

1. **C6 re-measure, next.** It has the strongest support now: 5 of 8 non-clean
   runs are a valid call plus a filler `<answer>`, and its own failure mode
   (failing reads inside an answer+call reply) is now rare because reads are
   rare.
2. **C13** (prose without a call or `<answer>` must not be a success) covers
   c4g/q4-r1 and the two step-budget endings; it also subsumes C7.
3. **C8** is demoted from "prerequisite": `read_file` is used 7 times in 60
   runs and the rejections are 4 absolute paths. Worth doing, but it fixes a
   minority of runs, not the error class I claimed earlier.
4. **C15** (invented paths, bounded failed reads) owns c4f/q4-r1's error.
5. **C14** owns q4, which is now the worst question (2/6) — the answers land on
   documentation files and then guess `cmd.go`.

Artifacts: corpus `$T/project2`; index `$T/project2/.teammate/index`; batches
`$T/measure/c4f`, `$T/measure/c4g`; drivers `$T/c4f-30run.py`,
`$T/c4g-30run.py`; analysis `$T/analyze_rebaseline.py`; smoke fixtures
`$T/smoke-rel.json`, `$T/smoke-abs.json`; binary sha
`3ab4249f731cfd226d02cefbf613e34f58b7a5e12711b4a252e995c816e36a18`.
