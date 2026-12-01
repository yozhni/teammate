# Which of C2–C16 are really needed

Date: 2026-11-19. Evidence base: **120 valid runs** — `c4f`+`c4g` (C4 on the
repaired corpus) and `c6f`+`c6g` (C6 on the same corpus), 10 questions × 3 runs
× 4 batches. Baselines: `docs/measurement-repair-result.md`,
`docs/archive/C6_change_result.md` §8.

This document answers one question only: **for each proposed change, how many
of the 120 observed failures does it own?** No code is changed by this review.

Status: **awaiting the decision in §7.**

## 1. The sample

| Metric | Value |
|---|---|
| runs | 120 (4 batches × 30) |
| answer-correct | 104 (86.7 %) |
| wrong | 13 (10.8 %) |
| error | 3 (2.5 %) |
| empty | 0 |
| steps/run | 2.48 mean, 10 max |
| tool calls | 181 — `search` 143, `read_file` 25, `graph_query` 12, `tool_name` 1 |
| tool errors | 20 — 10 absolute path, 9 no-such-file, 1 unknown tool |

Outcome × verdict:

| Ending | Correct | Wrong |
|---|---|---|
| `<answer>` | 69 | 7 |
| prose, no `<answer>` | **35** | 6 |
| max steps | 0 | 3 (error) |

The prose row is the single most important number in this review: **41 runs end
in prose without an `<answer>`, and 35 of them are correct.** Split by the last
reply: 39 have no tool call at all (35 correct, 4 wrong), and 2 contain an
**unparsed** call (both wrong). Any rule that treats "prose ending" as failure
would destroy 35 correct answers to catch 4.

Per question (correct /12): q1 10, q2 11, q3 11, **q4 5**, q5 11, q6 12, q7 12,
q8 11, q9 10, q10 11. q4 is the only real outlier (5/12 = 41.7 % vs 91.7 % for
everything else).

## 2. Every non-clean run, one owner each

16 runs are non-clean. Hand-classified from the traces; no "misc" row.

| Run | Verdict | What happened | Owner |
|---|---|---|---|
| c4f/q3-r2 | WRONG | valid `search` + filler `<answer>`, answered instead of run | C6 |
| c4f/q4-r3 | WRONG | same shape | C6 |
| c4f/q9-r2 | WRONG | same shape, plus a hallucinated `prefix_matching.go` | C6 |
| c4f/q9-r3 | WRONG | same shape | C6 |
| c4g/q2-r1 | WRONG | same shape, plus invented `<tool_name>` tags | C6 |
| c4f/q4-r1 | **ERROR** | invented `cmd/command.go`, 10 steps | C15 |
| c4g/q4-r1 | WRONG | 4 searches + `graph_query`, never read a file, denied the definition | C14 |
| c4g/q4-r3 | WRONG | read `command.go:1-50` (struct starts at **54**), invented `cobra/command.go`, concluded `cmd.go` | C14 |
| c6f/q1-r1 | WRONG | wrong claim (`cobra.go:186`) after 3 tools | — (answer quality) |
| c6f/q4-r1 | WRONG | invented `cobra/cmd`, 10 steps, prose ending | C15 |
| c6f/q4-r2 | WRONG | invented `cmd/root.go`, answered `cmd/root.go` | C15 |
| c6g/q1-r3 | WRONG | wrong answer from one search | — (answer quality) |
| c6g/q4-r2 | **ERROR** | invented 4 paths, 10 steps | C15 |
| c6g/q8-r1 | WRONG | invented the tool `tool_name`, raw call printed | C12 |
| c6g/q10-r1 | WRONG | first echo malformed, the clean second echo ignored, raw call printed | C12 |
| c6f/q5-r1 | **ERROR** | 4 reads rejected as absolute paths, then 4 good reads, max steps | C8 |

| Owner | Non-clean runs | of which errors |
|---|---|---|
| C6 (implemented) | 5 | 0 |
| C15 | 4 | 2 |
| C14 | 2 | 0 |
| C12 | 2 | 0 |
| C8 | 1 | 1 |
| no proposed change | 2 | 0 |

Split by half — this matters, because the C6 half is the tree we would build on
and the C4 half is not:

| Owner | C4 half (60 runs) | C6 half (60 runs) |
|---|---|---|
| C6 | 5 | 0 |
| C15 | 1 | **3** |
| C14 | 2 | **0** |
| C12 | 0 | **2** |
| C8 | 0 | **1** |
| no proposed change | 0 | 2 |

On the C6 half the remaining work is **6 runs: C15 3, C12 2, C8 1**. C14 owns
none of them — its two runs are C4-half only and both also involve an invented
path. That is why C14 is conditional in §7 and not simply "needed".

The last row matters: **2 of 16 failures are plain model reasoning errors on q1**
("Execute is called by `tmpl` in cobra.go line 186"), and none of C2–C16
addresses them. On the C6 half the ceiling is therefore **58/60**, not 60.

## 3. What each change is worth

Legend: **needed** = owns at least one observed failure and the fix is
well-defined; **keep** = no work left, but do not revert; **drop** = the data
contradicts it; **close** = the problem does not reproduce.

| # | Change | Evidence in the 120 runs | Verdict | Expected effect |
|---|---|---|---|---|
| C2 | debug trace | every audit in this document is built from it; 120 traces, 0 panics | **keep** (instrument) | none on answers |
| C3 | tool timing / status lines | produced the 20-error census out of 181 calls | **keep** (instrument) | none on answers |
| C4 | parser rewrite | 0 `parse args` errors in 120 runs (19 in C3's batches); 2 unparsed escapes left | **keep** (delivered, proven) | already banked (+12 on its own batch) |
| C5 | format retries | would re-prompt **39 runs, 35 of them correct**; the 2 target runs (`q8-r1`, `q10-r1`) are covered by C12 | **drop** | negative risk, ~0 gain |
| C6 | call wins over `<answer>` | fired 3/3 correctly; measured 52/60 vs 52/60 (p = 1.00); owns 5 baseline failures | **keep as correctness rule** | 0 measured delta |
| C7 | empty reply → error | 0 empty successes; the 3 empty-stdout runs already exit non-zero | **keep** (guard) | 0 |
| C8 | project root in path tools | **10 rejections in 5 runs** (0.44 per read attempt); 1 of the 3 errors; `search` still prints paths `read_file` refuses | **needed** | +1 correct, −10 tool errors, −0.1 steps/run |
| C9 | startup timing | diagnostic only | **keep** (done) | 0 |
| C10 | agent model default | config only; made the tested setup the default | **keep** (done) | 0 |
| C11 | test configs (outside repo) | infrastructure | **keep** | n/a |
| C12 | no unparsed call escapes | **2 runs**, both wrong (`q8-r1`, `q10-r1`); in `q10-r1` the second echo of the same call is valid and ignored | **needed, small** | +1 correct, +1 wrong→error |
| C13 | terminal fallback must be an error | as written it fires on **39 call-less prose endings, 35 correct**; the safe subset is the 2 unparsed runs, which are C12's | **drop as written; fold into C12** | 0 separate |
| C14 | wrong `Command` struct answer | q4 5/12; at the agent's default `top_k=5` the declaration chunk is not returned at all (§4.2). But **on the C6 half q4 is 3/6 and all 3 failures are invented paths**, and three of the six correct runs answered from the same top-5 results | **conditional — research after C15** | 0 to +2 |
| C15 | invented paths, bounded reads | **5 runs, 9 failed reads, 2 errors**; all invented paths are variants of `command.go`, which exists at the root | **needed** | +2 to +4 correct, errors 3 → 1 |
| C16 | reproduce `q5-r1` | 12 q5 runs: 11 correct, 1 error, **0 bare-call outputs**; the error is C8's class | **close** (not reproducible) | 0 |

## 4. The two findings that changed the plan

### 4.1 C13 as written is rejected by the data, not by taste

41 of 120 runs end as prose without `<answer>`; **35 are correct**. Of the 41,
39 contain no tool call at all and 2 contain an unparsed one. The model often
answers correctly in prose. Turning call-less prose into an error would convert
35 correct runs into errors to catch 4 wrong ones. The only defensible rule is
narrower: never accept a reply that contains **unparsed tool syntax** and never
accept an **empty** reply. On this sample that is 2 runs — exactly C12's set. So
C13 is not a separate change; it is C12's final guard.

### 4.2 C14's premise is real, and it is narrower than "the ranker is bad"

Earlier I suspected the ranker was fine because `command.go` appears at #1. That
was measured without the question's backticks. With the exact question the agent
receives — ``Which file defines the `Command` struct?`` — and the agent's default
`top_k=5`, the results are:

```
1. command.go        [type] Group (lines 44-48)
2. command.go        [function] Help (lines 517-523)
3. doc/yaml_docs.go  [type] cmdDoc (lines 37-46)
4. README.md         [doc_markdown] Commands
5. doc/yaml_docs.go  [type] cmdOption (lines 30-35)
```

The declaration `[type] Command (lines 50-260)` in `command.go` is **not in the
top 5, and not in the top 8 either** (positions 6–8 are `flagCompError`,
`Parent`, `Root`). Without backticks it lands at #5 — so the markdown quoting in
the question measurably degrades retrieval, and short chunks (`Group`,
`flagCompError`) outrank the long declaration chunk.

The corpus is correct: `type Command struct` is at `command.go:54`. The ranker
returns the right *file* and the wrong *chunk*.

Why that costs answers: in `c4g/q4-r3` the model read `command.go:1-50` and
concluded the file does not define `Command`, because the struct starts at line
54 and the search never showed it the `50-260` range. In `c4g/q4-r1` it ran four
searches and a `graph_query`, never opened a file, and answered "not clearly
identifiable".

So the ranking defect is real, reproducible (two identical runs), and it is
triggered by the exact question text. **But it is not sufficient to cause the
failure**: on the C6 half, three of the six q4 runs answered `command.go`
correctly from these same top-5 results, without ever reading the declaration
chunk — the `[type] Group`/`[function] Help` headers in `command.go` were enough.
The two runs where the missing declaration plausibly decided the answer
(`c4g/q4-r1`, `c4g/q4-r3`) are both in the C4 half, and both also invented a path.

So C14 is **conditional, not proven**: do C15 first, re-measure q4, and only if
q4 still fails with the declaration absent should the boost be written. Its
success test is already exact and cheap: *for the measured question,
`Search(..., 5)` must return `command.go:50-260 [type] Command`, ideally first*,
and no other question's ordering may move. The proposed declaration boost
(`type X struct` / `func (…) X(` when the query names X) is the right shape; a
file preference would be overfitting.

### 4.3 C12 was verified against the real parser, not inferred

`c6g/q10-r1` writes the same search twice; the first echo is missing a quote
(`{"query": "func SetFlagErrorFunc(_ error)}`), the second is valid.
`parseToolCall` takes the first `<tool` and stops. Run through the actual
function at `e8d731f`:

```
q10 echo 1 (broken)      parsed=false
q10 echo 2 (valid)       parsed=true  name="search"  args={"query": "func SetFlagErrorFunc(_ error)"}
q10 whole reply          parsed=false          <- the valid second echo is never examined
q8  invented tool        parsed=true  name="tool_name"   <- executes as an unknown tool
q8  second tag (no args) parsed=false
```

So C12's two parts do different jobs: "take the last parseable candidate" fixes
`q10-r1` (+1 correct); the "never return raw call text" guard only turns
`q8-r1` from a wrong answer into a clear error. The invented **tool name** is a
model error that C12 does not fix and should not pretend to.

## 5. C15 is where the errors are

9 failed reads in 5 runs, all q4, all invented paths:

| Run | Invented | Outcome |
|---|---|---|
| c4f/q4-r1 | `cmd/command.go` | 10 steps, ERROR |
| c4g/q4-r3 | `cobra/command.go` (after a successful read) | 10 steps, WRONG |
| c6f/q4-r1 | `cobra/cmd` | 10 steps, WRONG |
| c6f/q4-r2 | `cmd/root.go`, `cmd/command.go` | 7 steps, WRONG |
| c6g/q4-r2 | `cmd/root.go`, `cmd/root.go.go`, `third_party/go-internal/cobra/command.go`, `cmd.go` | 10 steps, ERROR |

Every one of these is a variant of `command.go`, which **exists at the project
root**. That is why a near-match suggestion ("no such file; did you mean
`command.go`?") has a realistic chance of recovering them, and why C15 is worth
more than its error count alone: 4 of the 5 runs would also spend fewer steps.

The honest caveat: C15's success criterion ("errors 0/30") may be met by turning
loops into fast failures without adding correct answers. The near-match
suggestion is the part that can add answers; it should be measured separately
from the stop-after-2 rule.

## 6. C8, in one paragraph

`read_file` is attempted 25 times in 120 runs. 10 of those attempts (40 %) are
rejected because `search` prints absolute paths and `read_file` refuses them —
5 runs, 1 error (`c6f/q5-r1`: four rejections, then four successful reads, then
max steps). No run is wrong *only* because of this, but it wastes steps on 5 % of
runs and it is a direct product inconsistency: the tool shows a path the next
tool will not accept. Small, contained, and it unblocks the read path that C14
and C15 depend on.

Note on delivery: the C8 code (`resolvePath`, `displayPath`, `SetProjectRoot`
chain) already sits **uncommitted** in the main working tree, mixed with
prototype edits. Delivering it means re-applying those hunks on `e8d731f` in a
clean worktree, not committing the current checkout.

## 7. Recommended plan — decision requested

**Needed (3 changes, then a decision):**

| Order | Change | Owns (C6 half) | Expected |
|---|---|---|---|
| 1 | **C8** — project root in path tools | 1 error, 10 rejections | +1, −10 tool errors |
| 2 | **C12** — last parseable call + never return raw call text (absorbs C13's safe guard) | 2 wrong | +1, +1 wrong→error |
| 3 | **C15** — invented paths: near-match + stop after 2 failed reads | 3 (1 error) | +2 to +3, errors → 1 |
| — | **re-measure** | — | decide C14 on fresh data |
| 4 (conditional) | **C14** — declaration boost so `[type] Command` is returned for the q4 question | 0 on the C6 half | 0 to +2 |

This preserves the relative order you fixed in D-G (C12 → C15 → C14) and only
removes C13 from it. Projection on the tree we would ship (C6 half, 52/60):
**56–57/60** from C8 + C12 + C15; the ceiling is 58/60 because 2 failures are
plain reasoning errors. C14 is done only if q4 still fails after C15.

Pooled over both halves the same three changes own 6 of the 16 non-clean runs;
the pooled 104/120 would rise to about 109/120, but that number mixes a tree we
are not shipping with the one we are.

**Drop:** C5 (41 runs re-prompted, 35 correct), C13 as a separate change (folded
into C12), C16 (not reproducible in 12 q5 runs).

**Keep, no work:** C2, C3, C4, C7, C9, C10, C11.

**One decision outstanding:** C6. The data says keep it as a correctness rule
with no measured delta (3/3 correct when fired, 52/60 = 52/60), or drop it now
because the measured benefit is zero. My recommendation is **keep**: a promise is
not an answer, and it costs ~0.2 steps/run.

### 7.1 Amendment after C8 was measured (2026-11-19/20)

C6 + C8 landed as `fe21fdd`; C8 measured **57/60** against C6's 52/60
(`docs/archive/C8_change_result.md`). Three consequences for the plan above:

- **C12 is next**, then **C15**, then a **new C17**, then the re-measure, then
  **C14** if q4 is still below 6/6.
- **C17 — reject unknown tool arguments.** `search` has no `path` parameter,
  yet the model sends one and the tool silently ignores it, returning the same
  unfiltered list; `c8b/q4-r3` repeated that call five times and ran out of
  steps. 7 C8 runs / 15 occurrences, pre-existing (5 C6 runs). Planned before
  C14 so the ranking change is not measured through that loop. Full definition:
  `docs/agent-change-log.md` §9.
- q4 is now the only question below 6/6 (3/6), and all three C8 non-clean runs
  are q4 — which is why C14 is conditional on fresh data after C17, not on this
  sample.

The projection above (56–57/60 from C8 + C12 + C15) was written before C8 was
measured; C8 alone delivered 57/60, so the projection is superseded by the
measured batches, not by arithmetic.

## 8. What this review does not prove

- It ranks *observed* failure classes in this 120-run sample on one corpus
  (cobra, 3B model). A class that did not occur here can still be real — C12's
  parser gaps were real in C1's traces and are rare now; C16's bare call was
  real once and does not reproduce.
- `+1` / `+2` are per-class estimates, not measurements. The noise band is ±3–4
  per 30-run batch, so only a change that fixes ≥4 runs can be *proven* by one
  batch; C15 and C14 are borderline and need the hand audit, not just totals.
- C14's boost must be validated on a second project (the plan already says gin)
  before it is accepted, or it risks learning "prefer short chunks that look
  like declarations" rather than the real signal.
