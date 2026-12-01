# C6 change result — a tool call wins over an `<answer>` in the same reply

Date: 2026-11-19. Base: `e8d731f` (C1 + C2 + C3 + C4 committed). Worktree
`$T/wt-c6`.

Status: **measured twice.** The first run (§5–§7) was on an empty corpus and is
void for verdict purposes; the valid run is §8 (repaired corpus, 52/60 —
identical to the C4 baseline). Measured binary `$T/teammate-c6`, sha256
`3154adb9893437bf569b2dc6ea4313f8b3c11c62d20f53772c03d2d8e32c75f9`
(rebuilt after the docs: identical).

Delivery: reviewed 2026-11-19 and **kept as a correctness rule**, not as a
measured win; committed together with C8 as **`fe21fdd`** on branch `c6-c8` and
**pushed to `main` 2026-11-20** (`e8d731f..fe21fdd`, fast-forward).
The tree was rebuilt after a host restart cleared `$T` and reproduces C6's
recorded diff exactly (`agent.go` +21/−15, `trace.go` +5/−5, new test file);
raw batches are gone, their per-run summaries remain in the session record.

## 1. Issue addressed, before and after

**Before.** `Run` returned `extractAnswer(content)` before calling
`parseToolCall`, so a reply that contained both a valid call and an `<answer>`
returned the answer and dropped the call. In the C4 batches this shape produced
**7 of the 9 wrong runs**: the answer was a promise ("the search results will
provide…") or an invention (`utils.py` for `NoArgs`), while the call in the same
reply was valid.

| Batch-run | What the `<answer>` said | What the dropped call was |
|---|---|---|
| c4d q2-r1 | "the search results will provide me with…" | `search "ParseFlags"` |
| c4d q6-r3 | "`NoArgs` is found in `utils.py`" (wrong file) | `search "def NoArgs"` |
| c4d q10-r1 | "the search result will provide files…" | `search "def SetFlagErrorFunc"` |
| c4e q2-r1 | "the search tool has been executed…" (it had not) | `search "ParseFlags"` |
| c4e q3-r3 | "the search results will provide…" | `search "PositionalArgs"` |
| c4e q6-r2 | "please wait while the search is performed" (nothing ran) | `search "NoArgs"` |
| c4e q8-r1 | "the search results will provide…" | `search "def GenManTree()"` |

### Before/after with a scripted model

Same bytes to both binaries, model held constant (`$T/fake_ollama.py`, fixture
`$T/fake-replies-c6.json`: reply 1 = the verbatim c4e q8-r1 mixed reply, reply 2
= `<answer>doc/man_docs.go</answer>`), config `$T/fake-ollama-11502.yaml`:

```
C4 (e8d731f, 3ab4249f…)
  exit 0
  stdout: The search results will provide the files where the `GenManTree` function is defined…
  [agent] step 0: … answerTag=true toolTag=true tool=""
  [agent] outcome: answer
  → the answer wins, the valid call never runs

C6 (3154adb9…)
  exit 0
  stdout: doc/man_docs.go
  [agent] step 0: … answerTag=true toolTag=true tool="search"
  [agent] tool search took=2ms ok
  [agent] step 1: … answerTag=true toolTag=false tool=""
  [agent] outcome: answer
  → the call runs, its result goes back to the model, the real answer is returned
```

**What C6 does not fix:** a reply with a broken call and an `<answer>` is still
answered (correct — the call carries no usable arguments), and a call that is
quoted *inside* an `<answer>` block is executed too. The C4 traces contain **0**
tool tags inside an answer block, so the latter is a theoretical risk; C12 is
scheduled to narrow it.

## 2. What changed

| File | Change |
|---|---|
| `internal/agent/agent.go` | branch order: parse the tool call first and execute it; the answer is returned only when there is no call. No change to tool execution, history trimming or max steps |
| `internal/agent/trace.go` | the trace now parses every reply with a tool tag, not only replies without `<answer>` — otherwise the log would show no tool while the loop runs one. `parseToolCall` is total after C4, so parsing cannot affect behaviour |
| `internal/agent/answer_order_test.go` (new) | 4 regression tests, one using the verbatim c4e q8-r1 reply |

`git diff` against `e8d731f`: `agent.go` +21/−15, `trace.go` +5/−5,
`answer_order_test.go` +148 (new).

## 3. Tests added

| Test | Asserts |
|---|---|
| `TestAgent_ToolCallBeatsAnswerSameReply` | the exact c4e q8-r1 reply: the search runs **once** with the parsed args, its result is fed back, the final answer is `doc/man_docs.go`, the filler text is not returned, and the trace names the executed tool |
| `TestAgent_AnswerOnlyStillReturnsAnswer` | a reply with no call is answered and no tool runs |
| `TestAgent_CallAfterAnswerStillRuns` | block order inside the reply does not matter: `<answer>` first, call second still executes the call |
| `TestAgent_MalformedCallStillAllowsAnswer` | a broken call plus an `<answer>` is answered, does not execute anything, does not panic (keeps C4's guarantee) |

Two existing tests, `TestAgent_TracingOffKeepsAnswerBeforeToolParse` and
`TestAgent_TracingOnDoesNotParseAnswerReplies`, use a **malformed** call
(`<tool name="search" args</tool>`), so the answer still wins under C6 and both
keep passing unchanged. Their names describe the old rule; the fixtures do not.

## 4. Old and new tests, full checks

All in `$T/wt-c6`:

| Check | Result |
|---|---|
| `gofmt -l .` | clean |
| `go build ./...` / `go build -o /dev/null ./cmd/teammate` | OK |
| `go vet ./...` | OK |
| `go test -count=1 ./internal/... ./tests/unit/` | **15/15 test packages ok** (all old tests + 4 new) |
| `go test -race ./internal/agent ./internal/router` | OK |
| `golangci-lint run` | **0 issues**. The "6 pre-existing errcheck findings" reported during this work were a stale golangci-lint cache from the main checkout; a cleared cache reports none |
| Scripted model | C4 returns the promise, C6 runs the tool and answers (§1) |
| Live run | 60 runs in two batches (§5); answer and tracing behaviour identical in the scripted harness |

## 5. Results

Two 30-run batches, 10 questions × 3 runs, one at a time, same machine, model
`qwen2.5:3b` via `$T/teammate-3b.yaml`, questions and config identical to the C4
batches. Artifacts: `$T/measure/c6d`, `$T/measure/c6e` (`.out`, `.err`,
`summary.tsv`), binary `$T/teammate-c6` sha256 `3154adb9…`.

### 5.1 Combined and per batch

| Batch | answer-correct | clean | wrong | error | empty | mean s | median s | max s |
|---|---|---|---|---|---|---|---|---|
| c6d (1) | 22/30 | 22 | 6 | 2 | 0 | 31.8 | 16.8 | 134.7 |
| c6e (2) | 24/30 | 24 | 4 | 2 | 0 | 26.4 | 16.4 | 108.5 |
| **C6 combined** | **46/60** | **46** | **10** | **4** | **0** | **29.1** | **16.5** | **134.7** |
| C4 (for comparison) | 50/60 | 50 | 9 | 1 | 0 | 21.5 | — | — |

Step cost (criterion 4):

| Metric | C4 (60) | C6 (60) | Delta |
|---|---|---|---|
| mean steps/run | 2.32 | 3.02 | **+0.70** |
| mean tool calls/run | 1.33 | 2.08 | +0.75 |
| tool errors | 17 (0.28/run) | **55 (0.92/run)** | +38 |
| mean wall time | 21.5 s | 29.1 s | +7.6 s |

Timing ledger, C6: LLM steps 1716.7 s (98.3 %), tools 5.28 s (0.30 %),
residual 24.0 s (1.4 %, per-run max 11.8 s = the Ollama 500 on `c6e/q7-r3`).
Tools are still 0.3 % of the wall time; the extra time is extra LLM steps.

### 5.2 Per question (answer-correct /6, errors)

| Q | C4 | C6 | Verdict |
|---|---|---|---|
| q1 `Execute` | 5 | 3 | **worse** (3 prose clarification replies, see 5.3) |
| q2 `ParseFlags` | 3 | **6** | better — the C6 shape |
| q3 `PositionalArgs` | 5 | 4 (err 0→1) | worse |
| q4 `Command` struct | 5 (err 1) | 4 (err 1) | worse |
| q5 `GenBashCompletionV2` | 6 | 6 | same |
| q6 `NoArgs` | 4 | **6** | better — the C6 shape |
| q7 `MarkFlagsMutuallyExclusive` | 6 | 3 (err 0→1) | worse (unparsed replies + one Ollama 500) |
| q8 `GenManTree` | 5 | 5 | same |
| q9 `EnablePrefixMatching` | 6 | 4 (err 0→1) | worse |
| q10 `SetFlagErrorFunc` | 5 | 5 | same |

"No question worse" **fails**: q1, q3, q4, q7 and q9 are worse; q2 and q6 are
better.

### 5.3 Every non-clean run, hand-audited

| Run | Verdict | Reply fragment | Class | Owner |
|---|---|---|---|---|
| c6d/q1-r1 | WRONG | "I need to know the context… Could you please provide more information" | prose ending, no call | C13 |
| c6d/q3-r1 | **ERROR** (10 steps) | step 1 answer names `args.go` **and** calls `read_file` on an absolute path; 8 failing reads, then max steps | answer+call with a failing call | **C6 + C8** |
| c6d/q3-r2 | WRONG | "we would need to search… Could you provide me…" | prose ending | C13 |
| c6d/q4-r1 | WRONG | "The `Command` struct is likely defined within the `cobra` package… without direct access… cannot provide" after 6 failing reads | path loop → wrong answer | C8 |
| c6d/q7-r2 | WRONG | `<tool name="search" args>{"query": "def MarkFlagsMutuallyExclusive` | unterminated JSON echoed as the answer | C12 |
| c6d/q9-r2 | WRONG | "there are no nodes found that match `EnablePrefixMatching`… might not be defined" | prose ending, wrong claim | C13 |
| c6d/q9-r3 | **ERROR** (10 steps) | prose names `cobra.go`, then `read_file` on absolute paths, 10 steps | path loop | C8 |
| c6d/q10-r2 | WRONG | `args={"query": "def SetFlagErrorFunc\s+.+\n"}` — `\s` is not a JSON escape | invalid JSON echoed as the answer | C12 |
| c6e/q1-r2 | WRONG | "I need to know the context… could you provide more information" | prose ending | C13 |
| c6e/q1-r3 | WRONG | "I don't have a specific codebase… Could you please provide me" | prose ending | C13 |
| c6e/q4-r2 | **ERROR** (10 steps) | prose names `command.go` then `read_file` on absolute paths, 10 steps | path loop | C8 |
| c6e/q7-r2 | WRONG | unterminated JSON call echoed | C12 |
| c6e/q7-r3 | **ERROR** (0 steps) | `ollama error (status 500): prediction aborted, token repeat limit reached` | model/harness fault, no agent step ran | harness |
| c6e/q8-r1 | WRONG | `{"query": "def GenManTree(\w+):"}` — `\w` is not a JSON escape | invalid JSON echoed as the answer (`<tool` text in stdout) | C12 |

Error decomposition: **1** instance of the new shape (c6d/q3-r1: an answer was
present and the failing call won), **2** pre-existing path loops of the class
that already produced C4's single error (c6d/q9-r3, c6e/q4-r2), **1** Ollama 500
with no agent step.

### 5.4 Mechanism: what the new branch actually did

The branch fires when a reply carries both a call and an `<answer>`. Across the
60 C6 runs that happened in **5 runs, 15 steps**:

| Run | Mixed reply's `<answer>` | Call on that step | Outcome |
|---|---|---|---|
| c6d/q2-r3 | "I couldn't directly pinpoint the exact file… we would need to specify the language" | `search` ok | CORRECT after 8 steps (126 s) |
| c6d/q3-r1 | "The `PositionalArgs` type is defined as a function…" (no file named) | `read_file` fails | **ERROR**, max steps (135 s) |
| c6e/q3-r1 | "The search results will provide the files…" | `search` ok | CORRECT |
| c6e/q5-r3 | prose, unclosed tag | `search` ok | CORRECT |
| c6e/q6-r1 | "The search result will provide the files where `NoArgs` is defined" | `search` ok | CORRECT |

**In all five the answer was unusable** — filler, a clarification request, or a
definition with the file name left in the prose outside the tag. C6 discarded
all five correctly; four ended correct, one burned the step budget on failing
`read_file` calls that C8 exists to fix.

**Correction to an interim reading.** The seven C4 runs that C6 was aimed at did
not recur as the same replies in these batches: those reply shapes never
appeared, so their flips to CORRECT are sampling, not attribution. The only
attributable evidence is the five runs above plus the scripted-model harness in
§1.

### 5.5 Success criteria, as pre-declared in the change log §7.2

| # | Criterion | Result | Verdict |
|---|---|---|---|
| 1 | answer-correct ≥ 47/60 | **46/60** | **FAIL** |
| 2 | ≥ 4 of the 7 answer-wins runs become correct | those exact replies did not recur; on the same shape, 4 of 5 exposures became correct | **PASS on shape, not evaluable by run id** |
| 3 | errors ≤ 1/60, no panic | **4 errors** (1 new shape, 2 pre-existing path loops, 1 Ollama 500); no panic | **FAIL** |
| 4 | step cost reported; +1.0 explained | +0.70 steps/run, +0.75 tool calls/run, +38 tool errors; explained by the 5 exposures | **PASS** |
| 5 | scripted before/after shows the swap; answer-only unchanged | §1, plus `TestAgent_AnswerOnlyStillReturnsAnswer` | **PASS** |

### 5.6 Measurement corpus defect (found while checking the C8 recommendation)

The review question "why would C8 help?" was checked against the filesystem and
falsified the premise of this report's first draft. **The corpus the 60 runs
were measured on contains no files at all.**

| Check | Value |
|---|---|
| regular files under `$T/project` (excluding `.git/`, `.teammate/`) | **0** |
| `*.go` files | **0** |
| target files present (`command.go`, `args.go`, `cobra.go`, `doc/man_docs.go`, `flag_groups.go`, `bash_completionsV2.go`) | **0/6** |
| `assets/`, `doc/`, `site/` | empty directories, mtime 2026-11-18 03:38 — before the first measured batch (`c2c`, 10:03) |
| `read_file` calls that succeeded, all batches | `c3d` 0/35, `c3e` 0/3, `c4d` 0/8, `c4e` 0/9, `c6d` 0/37, `c6e` 0/18 → **0/110** |

The index is older than the emptied tree: `graph.db` / `vector` are from
2026-11-14 and still contain `command.go`, `args.go`, `cobra.go`,
`man_docs.go`, so `search` returns snippets (100 % ok in every batch) while
every `read_file` fails — first with `absolute paths not allowed`, then with
`no such file or directory`, because the file is not there either way.

Consequences, stated plainly:

- All four measured series (C2, C3, C4, C6) ran on the same broken environment,
  so **the C4-vs-C6 comparison is still internally valid** — same corpus, same
  index, same questions.
- **Absolute quality claims are not.** "answer-correct" here means "the reply
  named the canonical cobra file", grounded in search snippets and the model's
  priors, not in a file it read. The 50/60 and 46/60 are not evidence that the
  agent can locate code in a repository.
- **Every path-related conclusion is unsupported**, including this report's
  first recommendation. C8 resolves relative paths against the project root and
  admits absolute paths inside it; with 0 files on disk that changes the error
  text from `absolute paths not allowed` to `no such file`, not the outcome.
  C6's q3-r1/d q4-r2/q9-r3 loops would burn the same 10 steps.
- The real corpus exists at `tests/testdata/cobra` (36 `*.go` files including all
  six targets); the copy used for measurement lost its contents before the C2
  batch.

## 6. Comparison with the previous commit

- Answer-correct **50 → 46** (Fisher p = 0.49), clean **50 → 46** (p = 0.49).
  The delta is inside the ±3–4 noise band and not significant in either
  direction; it is **not** an improvement and **not** signed off.
- Errors **1 → 4** (Fisher p = 0.36). Per `tester.md` §6 a 1-vs-4 count alone is
  not evidence, so the class mix above is the actual finding: one new instance
  in the max-steps class, one harness fault, one extra pre-existing path loop.
- Question-level: two improved (q2, q6), five got worse (q1, q3, q4, q7, q9).
  A total that hides five lost questions is not a gain.
- Limits: 3B model sampling dominates; the batches cannot separate C6's effect
  from reply variance, and the one shape C6 controls appears in only 5/60 runs.
  Timing is not comparable across batches and is not used for the verdict.

## 7. Decision and artifacts

**Verdict: C6 fails its own pre-declared criteria (1 and 3). It is not merged
and stays uncommitted in `$T/wt-c6`.**

The mechanism is proven (scripted harness §1; all five real exposures had
unusable answers and were correctly discarded), but its measured effect on the
60-run totals is inside noise, and its one new failure mode — a failing call in
an answer+call reply consuming the whole budget — came from a corpus with no
files, so C8 could not have fixed it either (§5.6).

**The first draft of this section recommended "C8 next, as C6's
prerequisite". That recommendation was wrong** and is withdrawn: C8 cannot help
a corpus with 0 files (§5.6). No path-related change can be measured or judged
until the measurement tree is restored.

Recommendation, in order:

1. **Do not commit C6** — it fails its criteria and the environment it was
   measured in cannot support the "path loop" half of the verdict either.
2. **Repair the measurement environment first**: copy `tests/testdata/cobra`
   (without `.git` and `testdata`) into a fresh work directory, rebuild the
   index, and prove in one smoke run that `read_file` on a path `search`
   returned **succeeds**. Add that proof to `tester.md` §0 so this cannot
   recur.
3. **Re-run the C4 baseline** on the repaired corpus (60 runs). Every number in
   `docs/archive/C4_change_result.md` is then superseded for absolute claims; the old
   batches stay on disk as the record of the broken environment.
4. **Re-measure C6** against the new baseline, then decide keep/drop. Do not
   start C8, C12 or C15 before step 2–3: with no files on disk, their success
   criteria cannot be expressed, let alone met.

Steps 1–3 are done (2026-11-19): `$T/project2` is indexed and C4 is re-baselined
at **52/60**, with `read_file` 1/7 ok and 6 tool errors (was 17). The re-baseline
also strengthened C6's case from the other side — 5 of the 8 non-clean runs are
a valid call plus a filler `<answer>`. See
`docs/measurement-repair-result.md`.

Artifacts: worktree `$T/wt-c6` (base `e8d731f`, uncommitted: `agent.go` +21/−15,
`trace.go` +5/−5, new `answer_order_test.go` +148), binary `$T/teammate-c6`
sha256 `3154adb9893437bf569b2dc6ea4313f8b3c11c62d20f53772c03d2d8e32c75f9`,
batches `$T/measure/c6d`, `$T/measure/c6e`, analysis
`$T/analyze_c6_vs_c4.py`, scripted harness `$T/fake_ollama.py` +
`$T/fake-replies-c6.json` + `$T/fake-ollama-11502.yaml`.

## 8. Second measurement — repaired corpus (the valid one)

The corpus defect in §5.6 invalidated the first run. The same binary was
re-measured on `$T/project2` (66 files, index rebuilt, `read_file` proven by
smoke) with the same questions, config and two 30-run batches: `$T/measure/c6f`,
`$T/measure/c6g`. Baseline: the C4 run on the same corpus (`c4f`+`c4g`,
`docs/measurement-repair-result.md`).

### 8.1 Results

| | C4 baseline (60) | C6 (60) |
|---|---|---|
| answer-correct | 52 | **52** |
| clean | 52 | 52 |
| wrong | 7 | 6 |
| error | 1 | **2** |
| empty | 0 | 0 |
| steps/run | 2.38 | 2.58 |
| tools/run | 1.40 | 1.62 |
| tool errors | 6 (0.10/run) | 14 (0.23/run) |

Per batch: `c6f` 26/30 (3 wrong, 1 error), `c6g` 26/30 (3 wrong, 1 error).
Fisher on answer-correct: **p = 1.00**; on errors: p = 1.00.

### 8.2 Per question (correct /6)

| Q | C4 | C6 | |
|---|---|---|---|
| q1 `Execute` | 6 | 4 | worse |
| q2 `ParseFlags` | 5 | 6 | better |
| q3 `PositionalArgs` | 5 | 6 | better |
| q4 `Command` | 2 (e1) | 3 (e1) | better |
| q5 `GenBashCompletionV2` | 6 | 5 (e1) | worse |
| q6 `NoArgs` | 6 | 6 | same |
| q7 `MarkFlagsMutuallyExclusive` | 6 | 6 | same |
| q8 `GenManTree` | 6 | 5 | worse |
| q9 `EnablePrefixMatching` | 4 | 6 | better |
| q10 `SetFlagErrorFunc` | 6 | 5 | worse |

Four questions better, four worse, two unchanged — a wash, as the total says.

### 8.3 How often the branch fired

Only **3 times in 60 runs**, all three ending correct:

| Run | Mixed reply's call | Result |
|---|---|---|
| c6f/q10-r3 | `search` ok | CORRECT |
| c6f/q8-r3 | `search` ok | CORRECT |
| c6g/q7-r1 | `search` ok | CORRECT |

The C4 baseline produced the same shape in **6 runs (5 of them wrong)**; C6's
own runs produced it 3 times, all correct. So the branch was right every time it
was used, but the shape is rare and its frequency varies by sample — 3 events
cannot move a 60-run total.

### 8.4 Every non-clean run, hand-audited

| Run | Verdict | Cause | Owner |
|---|---|---|---|
| c6f/q1-r1 | WRONG | wrong claim about `cobra.go` line 186 after 3 tools | C14 |
| c6f/q4-r1 | WRONG | 10 steps, ends in prose; one invented path `cobra/cmd` | C13/C15 |
| c6f/q4-r2 | WRONG | answered `cmd/root.go` | C14 |
| c6f/q5-r1 | **ERROR** | 4 × `absolute paths not allowed`, then 4 good reads, never answers → max steps | C8/C13 |
| c6g/q1-r3 | WRONG | wrong answer, 1 tool | C14 |
| c6g/q4-r2 | **ERROR** | invented `cmd.go`, `cmd/root.go`, `third_party/…/command.go` → max steps | C15 |
| c6g/q8-r1 | WRONG | used `tool_name` as the tool (unknown tool), recovered, still wrong | C14 |
| c6g/q10-r1 | WRONG | first call has unterminated JSON, the valid one after it is ignored, raw text printed | **C12** |

**Neither error involves C6**: both have **0** answer+call steps; they are
pre-existing path/loop failures (C8/C15) and a prose ending (C13).

### 8.5 Criteria, re-applied to the valid data

| # | Criterion | Result |
|---|---|---|
| 1 | ≥ 47/60 | 52/60 — **passes**, but equal to the baseline, not an improvement |
| 2 | ≥ 4 of the 7 answer-wins runs recovered | not evaluable: those replies did not recur; branch fired 3/3 correct |
| 3 | errors ≤ 1/60, no panic | **2 errors → fails by count**; no new class (0 answer+call steps in both), no panic |
| 4 | step cost reported | +0.20 steps/run, +0.22 tools/run — reported |
| 5 | scripted before/after | passes (§1) |

### 8.6 Verdict

**By the letter of the pre-declared criteria: not signed off** (criterion 3).
**By class: no new failure mode** — both errors are pre-existing loop classes
that C6 does not touch, and the branch was correct in 3 of 3 firings.

What the data says in one line: C6 fixes a real bug, but the bug appears in
about 5 % of runs, so it cannot be proven with 60 runs, and it does not harm
them either.

Recommendation: **keep the code, do not call it a win.** Re-measure after C13
and C15 remove the path/prose loops that dominate the non-clean runs; if the
shape is still rare then, keep it as a correctness rule on unit-test evidence
and stop spending batches on it. If you prefer strict rule-following, the
alternative is to drop it now — the measured benefit is zero.
