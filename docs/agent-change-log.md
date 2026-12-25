# Agent change log

Every change made to the query agent since the last commit (`f38fbc4`).
Status: **KEPT**, **REVERTED**, **TO DECIDE**, or **PROPOSED** (planned, no code written).
C1–C4 are committed (`e8d731f`); **C6 + C8 landed as `fe21fdd`**, and **C12 as
`2315cb8`**, both pushed to `main` on 2026-11-20. Measurement method:
`docs/archive/agent-measurement-protocol.md`.

Audited 2026-11-17: every row below was re-checked against the code, the
saved batch results, and the machine state. Corrections found in the audit are
listed in §4.

## 1. Environment changes (not in git)

| # | Change | Problem it tried to solve | Measured result | Status |
|---|---|---|---|---|
| E1 | `launchctl setenv OLLAMA_FLASH_ATTENTION=1`, `OLLAMA_KV_CACHE_TYPE=q8_0`, Ollama restarted | Slow 7B model: 1.5 tok/s generation at ctx 8800 | 7B: 3.3–3.7 tok/s (≈2.3×). 3B: unchanged (~17.5 tok/s; already fit in RAM). 30-run agent batch got worse: 3 agent-errors, median 19.5 s (vs 11 s without). Settings cleared and Ollama restarted 2026-11-16; re-run still had 3 agent-errors → settings were NOT the cause of the errors. Env verified clean 2026-11-17: both vars empty, serve process has neither. | **REVERTED** |

**2026-11-20 host restart.** The harness temp tree `$T` was deleted, taking
`$T/project2`, its index, all measured batches and the worktrees. The C6 + C8
tree was rebuilt from the recorded edit payloads and reproduces the measured
binary sha256 `afa3ccfd…` exactly, so the delivered source is the measured
one. Before the next batch (C12), `$T/project2` and its index must be rebuilt
from `tests/testdata/cobra` and the `tester.md` §0 search→read check re-run.
**Done 2026-11-20:** rebuilt with the shipped binary, 66 files / 19 indexed /
873 chunks (identical to the C4–C8 corpus); relative and absolute smoke reads
both `ok`; the C12 batches ran on it.

## 2. Code changes in the agent / query path

All rows verified present in the working tree on 2026-11-17 (markers grepped).

| # | Change | File(s) | Problem it solved | Measured effect | Status |
|---|---|---|---|---|---|
| C1 | `printQueryResult`: agent answer printed to stdout | `cmd/teammate/query.go`, `query_output_test.go` | Agent answers were never printed (blank line only) — the original "agent not answering" symptom. Introduced in `0bc182c`; `cf358e1` printed correctly. | Answers print; verified by unit test + real CLI runs. Isolated 30-run check on clean `HEAD` + C1 only: 17/30 strict (20/30 mechanical), 0 empty, 1 max-steps error — see `docs/archive/C1_change_result.md` | **KEPT** (clear fix) |
| C2 | Debug trace `TEAMMATE_DEBUG=1` (per-step raw reply, timing, outcome) | `internal/agent/trace.go`, `agent.go`, `router.go`, `query.go` | No visibility into agent steps | Used for all diagnosis; stderr only, no effect on answers | **KEPT** (diagnostic) |
| C3 | Tool timing lines in trace | `trace.go` (`traceToolStart`, `traceTool`), `agent.go` (2 lines), `trace_test.go` | Could not attribute slowness | Tools **2.91 s of 896 s (0.32 %)**, steps 98.4 %, unexplained ≤ 0.9 s/run. Status field gave the tool-error census: **42 of 66 calls failed** (23 absolute-path, 8 no-such-file, 11 parser). Error count 5/60 vs C2's 2/60, all pre-existing, not error-neutral (see doc §6) | **COMMITTED** `45d56f4` (2026-11-19) |
| C4 | Parser rewrite: balanced-JSON extraction; accepts missing `</tool>` and `args={…}`; rejects invalid JSON | `agent.go` (`parseToolCall`, `jsonObject`, `toolNamePattern`), `toolcall_test.go` | Two defects: truncated `<tool … args</tool>` crashed the run (panic, exit 2); calls without `</tool>` were dropped and the raw text returned as the answer | **Fixed both, proven twice**: scripted-model before/after (C3 panics vs C4 replies; C3 raw call vs C4 executes then answers) and 60 real runs — dropped calls **7 → 0**, `parse args` tool errors **19 → 0**; 3 panics in C3's batches → 0. Answer-correct 38 → **50/60** vs C2. 5 new tests incl. the 7 rejected strings copied from the C3 traces | **COMMITTED** `e8d731f` (2026-11-19) |
| C5 | Format retries: reply with no tool call and no `<answer>` gets a reminder, max 2, then accepted as answer | `agent.go` (`formatReminder`, `maxFormatRetries`) | Prose replies accepted as final answers | The retry path fired once in measured batches: `ollama-reverted` q4-r4 ended `outcome: reply without <answer> accepted after retries` and returned a tool-call echo (`<tool_name=read_file …>`), which the filename-based verdict wrongly scored CORRECT. Re-graded: q4-r4 is WRONG (see §4–5). Otherwise all runs ended `outcome: answer` | **NOT DELIVERED — deprioritised**, see §7.1: 24 of 60 C4 runs would be retried, 22 of them correct today; the target class is 2 runs |
| C6 | Tool call wins over `<answer>` in the same reply | `agent.go` (check order) | Filler `<answer>` text accepted while a search call in the same reply was ignored | Fixed that case. Included in all 30-run batches; never isolated | **MEASURED (2026-11-19)** on the repaired corpus: **52/60, identical to the baseline**, errors 2 vs 1 (both pre-existing loop classes, 0 answer+call steps), branch correct 3/3 when fired. Not a measured improvement; recommendation: keep as a correctness rule, awaiting the merge decision (`docs/archive/C6_change_result.md` §8) |
| C7 | Empty reply after retries → error, not empty success | `agent.go`, `toolcall_test.go` | Empty reply returned as successful empty answer | No EMPTY verdicts in the four 30-run batches | **KEPT** |
| C8 | Project root: `SetProjectRoot` through router→agent→tools; `read_file` accepts absolute paths only inside root, resolves relative paths against root; search results printed relative to root; tool errors keep the relative name | `agent/tools.go` (`resolvePath`, `displayPath`, `pathErrorCause`), `agent.go`, `project_root_test.go`, `router.go`, `query.go` | (a) model copied absolute paths from search output → `read_file` rejected → max-steps error; (b) relative paths were resolved against the process CWD, not the project | **MEASURED (2026-11-19)** vs the C6 tree, same corpus: **57/60 vs 52/60** (Fisher p = 0.204; above the ±3–4 band, not significant), clean 57 vs 52, wrong 2 vs 6, errors 1 vs 2. Absolute-path rejections **6 → 0**; `read_file` ok 5/18 → 5/9; tool errors 14 → 5; steps 2.58 → 2.40. No question worse, 4 better; q4 unchanged at 3/6 and now purely C14-shaped. C8's own root-leak regression was found in the first batch, fixed (`pathErrorCause`) and both batches re-run on `afa3ccfd…`. Landed with C6 as `fe21fdd` | **KEPT** (measured; `docs/archive/C8_change_result.md`) |
| C9 | Startup timing lines `[startup]` | `cmd/teammate/startup.go`, `query.go` | Unexplained wall-time gap in slow runs | Startup ≈ 60 ms total → gap is not startup; attributed to swap pressure (correlation, not isolated) | **KEPT** (diagnostic) |
| C10 | `llm.agent_model` config (default `qwen2.5:3b`); agent uses it, single-turn keeps `chat_model` (7B) | `config/config.go`, `config/config.yaml`, `router/router.go`, `router/agent_model_test.go` | Agent on 7B was too slow (2.4 tok/s at ctx 8800 on 8 GB M1) | Agent 30-run batch on 3B default: 28/30 correct, median 11 s. Previous batch already used 3B via config override, so C10 itself changed no measured behavior — it made the tested setup the default | **KEPT** (not isolated) |
| C11 | Test override configs (`teammate.yaml`, `teammate-3b.yaml`) | outside repo (`$T/`) | Pick model / prompt_dir without touching repo defaults | n/a | Outside repo |
| C18 | `find_definition` tool in the agent (graph exact-name lookup + 5-result search fallback), registered first; one system-prompt rule for definition questions | `internal/agent/tools.go` (`DefinitionTool`, `normalizeDefinitionName`, `exactDefinitionNodes`), `agent.go` (prompt), `definition_tool_test.go` | q4: the agent had no way to ask the graph for a declaration; `search "Command"` returns documentation and never `command.go` | **DELIVERED (2026-11-25)** as `1bd5e86`, branch `c18`, pushed to `origin/c18`. Two runs, fresh baseline: **60/60 vs 54/60** (Run 2; 59/60 vs 54/60 in Run 1), q4 **6/6 vs 2/6** (Run 2; 6/6 vs 3/6 in Run 1), 0 wrong vs 5, 0 errors vs 1 ENV; `find_definition` fired in **60/60** runs in both runs (6/6 q4 in the gate). Details: `docs/archive/C18_change_result.md` | **DELIVERED, not merged** |

## 3. Other uncommitted work (Week 11.7 hardening — not agent-related)

Listed so a revert decision covers it explicitly. Verified in working tree 2026-11-17.

| # | Change | Files | Status |
|---|---|---|---|
| W1 | Close errors joined (`errors.Join`), `closeInto` helpers | `llm/*`, `index/*` | Uncommitted; tests+lint pass |
| W2 | Race fix: mutex in `idleTimeoutReader` | `llm/ollama_custom.go`, `idle_reader_test.go` | Uncommitted. NOTE: the race was introduced by W1's `stall()` change; HEAD has none (0/30 race runs). W1+W2 must be kept or reverted together |
| W3 | Size caps (config 1 MB, prompts 1 MB, manifest 50 MB); base names in errors | `config`, `llm/prompts.go`, `index/manifest.go`, `index/filecopier.go` | Uncommitted; tests pass |
| W4 | Doc comments for 9 symbols | `llm/ollama_custom.go`, `cmd/teammate/check.go` | Uncommitted |
| W5 | Lint exclusions narrowed (`resp.Body.Close` removed; `c.Close` test-only) | `.golangci.yml` | Uncommitted; lint 0 issues |
| W6 | Temp-index cleanup warns instead of silent discard | `index/readindex.go` | Uncommitted |
| W7 | `teamMate.md` Week 11.7 section | `teamMate.md` | Uncommitted; some bullets predate C1/C6/C8 results → **needs rewrite after revert decision** |

## 4. Measurement record (30-run batches; details in `$T/measure/*/summary.tsv`)

Two question sets are in use. The four batches below used the original
5 questions × 6 runs. From 2026-11-17 the protocol uses 10 questions × 3 runs;
batches with that set are listed after the table.

| Batch | Config | Correct | Wrong | Empty | Agent-err | Median | Max | Swap at start |
|---|---|---|---|---|---|---|---|---|
| `baseline` | C1–C9 applied (incl. root change C8), C10 NOT yet; 3B via override config | 27/30 | 3 (all q4) | 0 | 0 | 13.5 s | 46 s | ~4.3 GB |
| `agent3b` | + C10 (3B default, no override) | 28/30 | 2 (all q4) | 0 | 0 | 11 s | 30 s | — |
| `ollama-kv` | + E1 (Ollama KV/flash on) | 26/30 | 1 (q4) | 0 | 3 (q1,q4,q4) | 19.5 s | 135 s | ~5.1 GB |
| `ollama-reverted` | E1 reverted | 26/30 | 1 (q4) | 0 | 3 (q1,q2,q4) | 15 s | 82 s | ~5.1 GB |

Verdicts in this table use the **outcome-aware** rule: exit 0 AND trace
`outcome: answer` AND expected file name in stdout. The original scripts used
file-name matching only, which scored `ollama-reverted` q4-r4 as CORRECT even
though its stdout was a raw tool-call echo and its outcome was a prose
acceptance. Re-grading moves q4-r4 from CORRECT to WRONG, changing that batch
from 27 to 26 correct. Totals become 107/120 correct (89%), 7 wrong, 6
agent-errors, 0 empty.

### 10-question batches (10 × 3)

| Batch | Tree / binary | Correct | Wrong | Empty | Error | Grading |
|---|---|---|---|---|---|---|
| `measure/c1only` | `HEAD` + C1 only | 17/30 (20 mechanical) | 12 | 0 | 1 (max steps) | content rule + manual read (no trace existed) |
| `measure/c2c10-baseline` | working tree C1–C10 + W | 29/30 | 1 (q4-r1) | 0 | 0 | outcome-aware |
| `measure/rem-a` | `3596c9f`, `teammate-remeasure` sha `f7c0e95d…` | 28/30 | 0 | 0 | 2 (q4: invented paths) | outcome-aware |
| `measure/rem-b` | same | 28/30 | 2 (q1-r3, q4-r1) | 0 | 0 | outcome-aware |
| `measure/c14a` | `3596c9f` + C14 (uncommitted), `teammate-c14` sha `759023c7…` | 28/30 | 1 (q4-r2) | 0 | 1 (q4-r1, invented paths) | outcome-aware |
| `measure/c14b` | same | 27/30 | 3 (q1-r3, q4-r1, q4-r2) | 0 | 0 | outcome-aware |
| `measure/c18base-a` | `a70db8a`, `teammate-c18-base` sha `dd6d72a1…` | 28/30 | 2 (q4-r1, q4-r3) | 0 | 0 | outcome-aware |
| `measure/c18base-b` | same | 26/30 | 2 (q1-r3, q9-r1) | 0 | 2 ENV (q1-r2, q8-r1: Ollama timeout) — **invalid batch** | outcome-aware |
| `measure/c18base-b2` | same (re-run of B) | 26/30 | 3 (q2-r3, q4-r2, q4-r3) | 0 | 1 ENV (q1-r3) | outcome-aware |
| `measure/c18a` | `a70db8a` + C18, `teammate-c18` sha `a26b466b…` | 30/30 | 0 | 0 | 0 | outcome-aware |
| `measure/c18b` | same | 30/30 | 0 | 0 | 0 | outcome-aware |

Re-measure 2026-11-23 (`docs/post-C17_remeasure_result.md`): **56/60** vs the
C17 batch's 58/60 (Fisher p = 0.68), clean 56/60, q4 **3/6** vs 5/6, q1 5/6,
all other questions 6/6. Both errors are the C15 guard on invented paths; both
wrong answers are the C13 prose-acceptance class (8 call-less endings, 6
correct). A q4-only 30-run follow-up gave **18/30** (21/36 cumulative, 58 %), so
the q4 gate was genuinely triggered.

C14 was then implemented and measured: **55/60**, q4 **2/6**, q1 5/6, all other
questions 6/6. The declaration boost ranks the benchmark wording correctly
(top-1 `[type] Command`), but the agent's q4 searches are `"Command"`,
`"struct Command"`, `"Command struct definition"` and `"import cobra"` — none
trigger the `defines/defined` rule. With `"Command"` the top-8 is README and
`site/content/user_guide.md` in both binaries, and the declaration is below rank
20. The change therefore never fired in the 60-run batch; 55/60 vs 56/60 and q4 2/6
vs 3/6 are noise. **Verdict: reject** (`docs/C14_change_result.md`).

`measure/c1only` is the result of `docs/archive/C1_change_result.md`. It has no C2
trace, so it cannot use the outcome-aware rule; its verdicts come from exit
code + expected file + "not a raw tool call", with every failure read by hand.
`measure/c2c10-baseline` is the reference for the C12–C17 proposals and for
the incremental rebuild. The two numbers are **not** directly comparable:
different trees and different grading rules.

Incremental rebuild (C1 committed at `7a37ee8`; each step adds one change on
top and is compared with the previous step, using the C1 content rule so the
comparison is like-for-like):

| Step | Tree | Result | Compared with |
|---|---|---|---|
| C1 | `HEAD` + C1 | 17/30 strict | — |
| C2 | C1 + C2 (trace) | 19/30 clean, 20/30 answer-correct, 1 error | C1: not worse (clean 19 vs 17, answer-correct 20 vs 17; spread of three C2 batches is 3 runs, so +2 is noise; diff is additive, answer path identical) |
| C3 | C2 + C3 (tool timing) | 60 runs: 38/60 clean, 39/60 answer-correct, 5 errors | C2 (60 runs: 37 clean, 38 correct, 2 errors): answers/clean not worse (+1, Fisher p=1.0); **errors worse in this sample, 5 vs 2** (p=0.44), all pre-existing classes — 3 are the C4 panic (same binary: 0 in batch 1, 3 in batch 2), 2 are max-steps tool/path loops (same class as C1's q9-r1). Not signed off as error-neutral; C4 next, then re-measure |
| C4 | C3 + C4 (parser) | 60 runs: **50/60 clean, 50/60 answer-correct, 9 wrong, 1 error** | C2 (60 runs: 37 clean, 38 correct, 2 errors): **+12 answer-correct (Fisher p = 0.022), +13 clean, no question worse, errors 2 → 1**. Batches 27/30 and 23/30 (spread 4 = the C2 noise band); the worse batch still beats every C2 batch (max 22). Mechanism confirmed in the traces: dropped calls 7 → 0, `parse args` tool errors 19 → 0. Remaining failures are answer-vs-tool ordering (7; C6) and path handling (C8) |

**Delivery state:** C1 `7a37ee8`; C2 `3845265`; C3 `45d56f4`; C4 `e8d731f`
(pushed 2026-11-19). **C6 + C8 landed together as `fe21fdd`** and **C12 as
`2315cb8`**, both pushed to `main` on 2026-11-20. C6 is kept as a correctness
rule with no measured delta (52/60 = 52/60; `docs/archive/C6_change_result.md` §8);
C8 measured 57/60 vs 52/60 and C12 58/60 vs 57/60
(`docs/archive/C8_change_result.md`, `docs/archive/C12_change_result.md`). **C15 landed as
`7ae1a5d`** on 2026-11-21 (`docs/archive/C15_change_result.md`): 55/60 vs 58/60
(p = 0.44), errors 0 vs 1, but the change did not fire in the batch (0
suggestions shown, 0 stops), so its verdict rests on the scripted fixtures.
**C17 landed as `3596c9f`** on 2026-11-22
(`docs/archive/C17_change_result.md`): 58/60 vs
55/60 (p = 0.44), 0 wrong, 2 errors, and again **0 firings** in the batch (0
unknown arguments); the fixture carries the evidence. **The delivered tree was
then re-measured (56/60) and a q4-only batch confirmed the q4 gap (18/30);
C14 was implemented and rejected** because the agent's `"Command"` search never
triggers the declaration boost (`docs/C14_change_result.md`). **Next is Phase 6
(VS Code extension).** C5, C9 and
C10 are skipped or deferred per §7.1. Reports: `docs/archive/C12_change_result.md`,
`docs/archive/C15_change_result.md`, `docs/archive/C17_change_result.md`; C14 (rejected) in
`docs/C14_change_result.md`; C6, C8 and earlier
reports are in `docs/archive/`.
The protocol is `tester.md`. The old prototype findings (parser panic, "the
tool call is not slow") stay on record in `docs/C3_prototype_result.md`.

Failure patterns (read from traces):
- **Wrong (7 total, ALL on q4 "Command struct"):** model names `doc/yaml_docs.go`,
  says "not found", or (once) returns a raw tool-call echo after the retry path
  fires — search-ranking / reasoning failure on that question.
- **Agent-errors (6 total, on q1/q2/q4):** model invents file paths
  (`YourFilePath.cs`, `group.go`, `cmd/command.go`, `MethodFinder.cs`,
  `completions/_index.md`) or sends `..`; `read_file` correctly rejects; run
  burns steps to the 10-step max. NOT caused by E1 (present with and without).
  Whether C8 contributed is UNVERIFIED — no pre-C8 30-run batch exists.
- Earlier one-off observations (15-run batches, pre-protocol): 1 empty-answer
  run (cause not captured — stderr was discarded by the script; not reproduced
  in 120 runs since), 1 wrong answer (fixed by C6).

## 5. Audit corrections (2026-11-17)

Claims in earlier versions of this log / in conversation that were wrong or
imprecise, now corrected above:
1. Batch `baseline` was labeled "Before C8/C10" — wrong: C8 (root change) WAS
   applied; only C10 was not.
2. The old table had no Wrong column; "Errors 0" could be misread as "no
   failures" (baseline had 3 wrong answers).
3. "top_k 8" described as a setting — there is no top_k setting; the agent
   search tool defaults to 5, caps at 8, and the model requested 8 in 37/40
   traced calls.
4. "Errors clustered on one question" — wrong: WRONG answers cluster on q4;
   AGENT-ERRORs are spread over q1/q2/q4.
5. E1 "7B to ~3.5 tok/s" — replaced with measured 3.3–3.7.
6. Claim that the race in `idleTimeoutReader` was pre-existing — false; it was
   introduced by W1 and fixed by W2 (verified: HEAD 0/30 race runs).
7. Claim that the agent empty-answer bug meant "model returns empty output" —
   false; the answer was computed and dropped by the print path (C1).
8. C5 row claimed no prose endings in any batch — false: `ollama-reverted`
   q4-r4 ended with a prose acceptance and a raw tool-call echo.
9. Batch verdicts were file-name-only; the `ollama-reverted` table row was
   scored 27 CORRECT, but the outcome-aware rule gives 26. Corrected above
   (#5, §4). All four batch rows now use the outcome-aware rule.

## 6. Open decisions (nothing happens until these are answered)

| # | Decision | Options | State |
|---|---|---|---|
| D-A | **Revert scope** before the research phase | (a) revert C2–C10, keep C1; (b) revert C4–C8, keep C1/C2/C3/C9/C10 (diagnostics + display + model default); (c) revert nothing, proceed from current state | **UNANSWERED** — user asked for "revert, then research, then plan, then step-by-step changes"; scope was never confirmed |
| D-B | Week 11.7 work (W1–W7) | keep as separate commit candidate / revert with the rest | UNANSWERED (W1+W2 only make sense together) |
| D-C | Invented-path guard (proposed, not approved) | e.g. `read_file` rejects paths not present in the index and replies with near-matches; stop-after-2-failed-reads rule | PROPOSED as **C15** (§9); scheduled after C12/C13 |
| D-D | Strict prose mode (require `<answer>`) | decide after trace data shows prose endings | PROPOSED as **C13** (§9): after retries, prose becomes an error instead of an answer. Evidence: `ollama-reverted` q4-r4 and four C1-only runs |
| D-E | `teamMate.md` bullets rewrite (W7) | after D-A | PENDING |
| D-F | Ollama/system options (MLX, llama.cpp, hosted) | hosted conflicts with free/local-first goal (user stated); others need install approval | PARKED |
| D-G | **C12–C17 scope** | (a) not in this sequence; (b) dropped; (c) implement in order after C8 | **ANSWERED 2026-11-19:** implement **in order** (C12 → C13 → C15 → C14 → C16) after C8, and keep them in this doc. Earlier note in §7.1 claiming they were "out of scope" was wrong and has been removed. **Amended 2026-11-20:** the approved order is **C12 → C15 → C17 → re-measure → C14 if needed**; C13 and C16 are dropped, C17 added from the C8 measurement |

## 7. Process from here (agreed with user)

1. Decide D-A/D-B → execute revert (or not) → re-measure baseline per protocol
   (§1–2) on the resulting state. **No batch results exist yet for the
   10-question set; the first baseline must be run with it.**
2. Deep research phase (read-only): agent loop, tools, prompts, search ranking
   (why q4 fails), existing traces. Output: findings doc, no code changes.
3. Plan: one change per step, each with problem statement + success criteria
   written BEFORE the change.
4. Implement step by step; after each step run protocol §4; keep only if
   criteria met; log every step here.

### 7.0 Measurement environment defect (2026-11-19) — blocks all path work

Found while answering "why would C8 help?". `$T/project`, the corpus every
measured batch ran in, contains **0 regular files** outside `.git/` and
`.teammate/`, and **0 `*.go` files**; `assets/`, `doc/` and `site/` were emptied
on 2026-11-18 03:38, before the first measured batch (`c2c`, 10:03). The index is
older (2026-11-14) and still holds `command.go`, `args.go`, `cobra.go`,
`man_docs.go`, so `search` returns snippets while `read_file` fails every time.

| Series | `read_file` ok / calls |
|---|---|
| c3d / c3e | 0/35, 0/3 |
| c4d / c4e | 0/8, 0/9 |
| c6d / c6e | 0/37, 0/18 |

What stays valid: comparisons between series (same corpus, same index, same
questions), so C4-vs-C6 is still a fair comparison. What does not: any absolute
quality claim ("answer-correct" = named the canonical file from snippets and
priors, not from a file it read) and any path-related conclusion. C8 would turn
`absolute paths not allowed` into `no such file`; it cannot make the reads
succeed.

**Repair done 2026-11-19** (`docs/measurement-repair-result.md`): new corpus
`$T/project2` (66 files, 36 `*.go`, all six targets), index rebuilt (19 source
files, 873 chunks), C4 re-baselined over 60 runs — **52/60 answer-correct,
7 wrong, 1 error** (broken corpus: 50/60, 9 wrong, 1 error; Fisher p = 0.80),
tool errors 17 → 6, `read_file` 0/17 → 1/7. Scripted smoke: relative read **ok**,
absolute read still rejected (C8). The check is now in `tester.md` §0.

The repair did not buy answers — the stale index held genuine snippets, so the
model had nearly the same information — it bought a valid experiment: the
failure classes are now attributable. 5 of the 8 non-clean runs are the
answer+call shape (C6), 1 is a prose ending (C13), 1 an invented path (C15),
1 a wrong-chunk answer (C14).

### 7.1 Delivery order and what can be skipped (updated 2026-11-19)

Basis: the measured baseline is **C4 on the repaired corpus — 60 runs,
52/60 answer-correct, 52/60 clean, 7 wrong, 1 error**
(`docs/measurement-repair-result.md`). C6 has now been re-measured on that
corpus: **52/60, exactly equal**, branch correct 3/3 when fired, errors 2 vs 1
in pre-existing classes (`docs/archive/C6_change_result.md` §8). It is a correctness
rule with no measured delta, not a win. **Approved order (2026-11-19):
C8 — done → C12 — delivered (`2315cb8`) → C15 — delivered (`7ae1a5d`) →
C17 → re-measure → C14 if needed.** C5, C13-as-written and C16 are dropped;
C13's safe subset is the same two runs as C12.

| Order | Change | Why now / why skip | Expected effect |
|---|---|---|---|
| **1 (done)** | **C6 (re-measured)** | 52/60 vs the baseline's 52/60 (p = 1.00); per question 4 up, 4 down, 2 same; errors 2 vs 1, both pre-existing path/prose loops with **0** answer+call steps; the branch fired 3 times, all correct. No measured harm, no measured gain | Keep as a correctness fix (a promise is not an answer) or drop; decision needed |
| **2 (done)** | **C8** — project root in the path tools | Measured against the C6 tree on the repaired corpus: **57/60 vs 52/60** (Fisher p = 0.204), absolute-path rejections **6 → 0**, tool errors 14 → 5, steps 2.58 → 2.40, no question worse and 4 better. C8's own root leak in tool errors was found in the first batch, fixed, and both batches re-run on `afa3ccfd…` | Removed the search→read mismatch (`docs/archive/C8_change_result.md`) |
| **3 (done)** | **C12** — no unparsed call escapes | **MEASURED (2026-11-20)** vs `fe21fdd`: **58/60 vs 57/60** (Fisher p = 1.00, inside the ±3–4 band), clean 58 vs 57, wrong 1 vs 2, errors 1 vs 1; q4 3 → 4, no question worse. The guard fired **0** times in 60 runs because the class had already disappeared from the batch; the proof is the exact C6 `q10-r1` replay (raw reply → `command.go`) and the scripted loop (raw tag → bounded error). Landed as `2315cb8`; `docs/archive/C12_change_result.md` | Closes the "raw call printed as answer" class |
| **dropped** | **C13** — terminal fallback must be an error (as written) | **Rejected on evidence:** 39 call-less prose endings across the batches, **35 of them correct** — converting the terminal fallback to an error would destroy 35 correct answers to fail 4. The only safe subset is the same two runs C12 already covers. Superseded | None; do not implement as written |
| **4 (done)** | **C15** — invented paths and bounded read failures | **MEASURED (2026-11-21)** vs `2315cb8`: **55/60 vs 58/60** (Fisher p = 0.44, inside noise), errors **0 vs 1**, q4 2 vs 4 (p = 0.57), q2 5/6. The change **did not fire** in 60 runs (0 suggestions, 0 stops): the proof is the scripted adaptive model (10-step failure → 2-step answer) and the always-invent model (10-step failure → bounded error after 3 reads). Stop is at **3** failed reads, not 2, because `c12b/q9-r1` and `c15a/q3-r1` recovered after exactly two. Landed as `7ae1a5d`; `docs/archive/C15_change_result.md` | Removes the loop-to-max-steps failure on invented paths |
| **5 (done)** | **C17** — reject unknown tool arguments | **MEASURED (2026-11-21)** vs `7ae1a5d`: **58/60 vs 55/60** (Fisher p = 0.44, inside noise), q4 **5/6 vs 2/6** (p = 0.24), q1 5/6 (one more error), 0 wrong, 2 errors. **0 unknown-argument rejections in 60 runs**, so the change was inert; the proof is the fixture (old: 2 unfiltered searches; new: `unknown argument "path"; accepted: query, top_k`, then a corrected search, same stdout) and the always-path case (same 4 steps). Mean steps 2.38 vs 2.35 (+0.03), errors 10 vs 3, all pre-existing invented-path/unknown-tool classes. Landed as `3596c9f`; `docs/archive/C17_change_result.md` | Fewer wasted steps on q4; errors the model can correct |
| **6 (if needed)** | **C14** — wrong `Command` struct answer | **After C17: q4 5/6 and q1 5/6**, the only questions below 6/6 (q4 was 2/6 after C15, 4/6 after C12). Both C17 non-clean runs are invented-path errors, one on each question. Only one of q4's five correct runs read `command.go`; the rest answered from search results, so q4 is now mostly a ranking/chunk question. **Next: re-measure `3596c9f`, then C14 if q4 is still below 6/6** | Improves the worst-scoring question |
| **dropped** | **C16** — reproduce `q5-r1` before fixing | Cannot be planned until reproduced; would fold into C12 if it ever reproduces | Unknown until reproduced |
| **not scheduled** | **C7** — empty reply becomes an error | 0 `EMPTY` verdicts in 180 runs (C2 60 + C3 60 + C4 60); C13 was dropped, so there is no branch that needs the guard | No measured change expected |
| **dropped** | **C5** — format retries (reminder, max 2, then accept raw reply) | Measured exposure on C4: **24 of 60 runs would be retried and 22 of those are correct today** (534 s of 1 290 s wall); the class it targets is 2 wrong runs. Its terminal behaviour (returning the raw reply) is what C13 replaces | Superseded by C13; revisit only if a product requirement needs `<answer>`-enforced output |
| **skip** | **C9** — `[startup]` timing lines | Diagnostic only. Startup measured ≈ 60 ms total; the wall-time gap it was meant to explain is attributed to swap pressure, and no slow-run class remains in the C4 batches | None on answers; the diagnostic already exists in the prototype tree |
| **defer** | **C10** — `llm.agent_model` default 3B | Config/product decision, not an agent-quality fix: every measured batch already used 3B through `$T/teammate-3b.yaml`, so there is no behaviour delta to measure. Shipping a default model belongs with a release decision, not the C-sequence | None measurable with the current harness |
| **keep as-is** | **C11** — test override configs outside the repo | Not a code change; keeps the repo defaults untouched | n/a |

Consequences for the record:

- Retention (`tester.md` §8): C17 landed as **`3596c9f`**, so the last three
  delivered commits are C12 (`2315cb8`), C15 (`7ae1a5d`) and C17
  (`3596c9f`). The C6+C8 report (`fe21fdd`) is therefore moved to
  `docs/archive/`; C12, C15 and C17 reports stay in `docs/` because they
  document those three commits.
- Candidate from C8's measurement, **delivered as C17 (§9)**: `search`
  silently ignores unknown arguments. The model sends `{"query": "Command
  cmd", "path": "cmd/"}`, the tool has no `path` parameter, so five identical
  searches ran in `c8b/q4-r3`. Pre-existing (5 C6 runs, 7 C8 runs). **Landed as
  `3596c9f` on 2026-11-22** (`docs/archive/C17_change_result.md`); it ran after C15
  and before C14 so C14 is measured without that loop.
- C3's status stays "committed but not signed off as error-neutral"; C4 removed
  the class that drove its extra errors (panics), which is the re-measurement
  C3 §6.1 asked for.

### 7.2 C6 — success criteria, written before the change

**Problem.** `Run` returns `extractAnswer(content)` before `parseToolCall`, so a
reply that contains both a valid call and an `<answer>` returns the answer and
drops the call. In C4's batches that produced 7 wrong runs whose answer was a
promise ("the search results will provide…") or an invention (`utils.py` for
`NoArgs`), while the call in the same reply was valid.

**Change.** In `internal/agent/agent.go`: parse the tool call first; if one is
present, execute it (the answer in the same reply is not final). Answer-only
replies still return the answer; tool-only replies still execute. No other
behaviour moves.

**Success criteria (decided now, not after seeing the data):**

1. answer-correct ≥ **47/60** on the same 10 questions × 3 runs × 2 batches
   (C4's 50 minus the ±3 noise band) — anything lower is a reject.
2. Of the 7 answer-wins wrong runs in `docs/archive/C4_change_result.md` §5.3, **at
   least 4 become correct**; the report names each one.
3. No new error class: errors ≤ 1/60, and no panic.
4. Step cost is reported (mean steps per run vs C4's 2.3); no limit is set, but
   a rise above +1.0 step/run must be explained.
5. The scripted-model before/after shows the intended swap on the exact
   answer+call reply, and an answer-only reply is unchanged.

**Not in scope.** The answer text itself, path handling (C8), and any retry
behaviour (C5 skipped).

**Result, second and valid measurement (repaired corpus, `docs/archive/C6_change_result.md` §8).**
**52/60 — identical to the C4 baseline** (Fisher p = 1.00), 6 wrong vs 7, errors
**2 vs 1** (both pre-existing path loops, no answer+call step, no panic), steps
2.58 vs 2.38, tool errors 14 vs 6. Per question 4 better, 4 worse, 2 same. The
branch fired **3 times in 60 runs and was correct 3/3**. By the pre-declared
criteria it fails #3 by count and passes #1 only in the trivial sense; by class
it introduces nothing new. Recommendation: keep as a correctness rule, not as a
measured win.

**Result, first measurement (broken corpus — void for verdicts, kept as the record).**
Criteria 1 and 3 failed:
**46/60** answer-correct (C4: 50/60; Fisher p = 0.49) and **4 errors**
(C4: 1: one new answer+call-with-failing-read instance, two pre-existing path
loops, one Ollama 500). Criterion 4 passed with +0.70 steps/run, 2.08 tool
calls/run and 0.92 tool errors/run (C4: 2.32 / 1.33 / 0.28). Criterion 2 is only
evaluable by shape: the exact C4 replies did not recur; on the shape itself the
new branch fired in 5 runs / 15 steps and **every one of those five answers was
unusable**, so discarding them was right — 4 ended correct, 1 (c6d/q3-r1) burned
10 steps on failing `read_file` calls and exited 1. q2 and q6 went 3/6 → 6/6 and
4/6 → 6/6; q1, q3, q4, q7 and q9 got worse. **Not merged**; re-measure after C8.

### 7.3 C8 — criteria and result

C8 had no numeric gate pre-registered here (unlike §7.2). The criteria are
recorded with the result in `docs/archive/C8_change_result.md` §5.4; only the mechanism
criteria follow from the defect, the 52/60 floor is the regression guard.

**Problem.** `search` printed absolute paths and `read_file` rejected every
absolute path, so the model was shown a path it could not read, then either
retried it or invented a relative name.

**Change.** One project root resolved at the CLI, passed router → agent → tools;
`resolvePath` accepts absolute paths only inside the root; `displayPath` prints
results relative to it; `pathErrorCause` keeps the root out of tool errors.

**Result (shipped binary `afa3ccfd…`, batches `c8a` + `c8b`).** **57/60
answer-correct, 57/60 clean**, versus the C6 tree's **52/60** on the same corpus
(Fisher p = 0.204 — above the ±3–4 band, not significant), wrong 6 → 2, errors
2 → 1. Mechanism: absolute-path rejections **6 → 0**, `read_file` ok 5/18 →
5/9, tool errors 14 → 5, steps 2.58 → 2.40, tool calls 1.62 → 1.42. No question
worse, four better (q1, q5, q8, q10); q4 unchanged at 3/6.

**Verdict: keep.** The targeted class is gone, nothing got worse, and the
scripted before/after flips the exact failing call (C6: `error: absolute paths
not allowed`; C8: `ok`) with identical stdout tracing on and off.

**Landed: `fe21fdd`** on branch `c6-c8` — one commit for C6 + C8, parent
`e8d731f`, pre-commit checks green (vet, build, lint 0 issues, unit tests).
**Pushed to `main` 2026-11-20** with the user's approval (`e8d731f..fe21fdd`,
fast-forward; `origin/main` = `fe21fdd`). A host restart cleared `$T` after the
measurement, so the tree was rebuilt from the recorded edit payloads and
reproduces the measured sha256 `afa3ccfd…` exactly.

**Voided attempt.** The first batch (`29/30`, binary `87d26eb2…`) exposed a
defect C8 had introduced: resolved read errors printed the absolute root
(`stat /private/…/project2/cmd/add.go`). Fixed with `pathErrorCause`, pinned by
`TestReadFileTool_ErrorDoesNotLeakRoot` (fails on the pre-fix code), both batch
directories cleared and re-run on `afa3ccfd…`. Only the re-run is reported.

**What C8 moved to later changes.** All three non-clean C8 runs are q4:
`c8a/q4-r2` "not defined", `c8a/q4-r3` "`cmd.go` or `commands.go`",
`c8b/q4-r3` max steps after a successful read of `command.go`. That revived
**C14** from conditional to needed and left **C15** the invented names
(`main.go`, `cmd.go`) plus a bound on failed reads. (C14 was later tried and
rejected; see §9.) A new observation is
recorded in §7.1: `search` silently ignores an unsupported `path` argument.

## 8. Honest summary

- **C1** fixed the original symptom: answers were never printed.
- **C4 is now isolated with a before/after measurement**, which was the gap this
  section recorded on 2026-11-17: 60 runs against C2's 60, **38 → 50
  answer-correct** (Fisher p = 0.022), 37 → 50 clean, errors 2 → 1, no question
  worse. Its mechanism is counted in the traces, not inferred: dropped calls
  7 → 0, `parse args` tool errors 19 → 0, panics 3 → 0.
- **C3 is committed but not signed off as error-neutral** (5 errors/60 vs C2's
  2/60, all pre-existing classes; same binary swung 0→3 panics between batches).
  C4 removed the class that drove that delta.
- **The measurement corpus was empty** (§7.0): 0 files on disk, 0/110
  `read_file` calls succeeded across C3–C6, while the stale index kept
  `search` working. Repaired 2026-11-19 (`$T/project2`, 66 files) and C4
  re-baselined at **52/60** (broken: 50/60, p = 0.80), tool errors 17 → 6. The
  repair bought a valid experiment rather than answers: the old index already
  held genuine snippets.
- **C6 is a correctness rule with no measured delta.** On the repaired corpus:
  **52/60, identical to the baseline** (p = 1.00), errors 2 vs 1 (both
  pre-existing loop classes, 0 answer+call steps), 4 questions up and 4 down.
  It fired 3 times and was right 3/3. The earlier 46/60 was measured on an
  empty corpus and is void. Not a win; recommendation is to keep it on
  correctness grounds and stop spending batches on a 5 % shape.
- **C7** still rests on unit tests (0 empty replies in 180 runs); it is folded
  into C13. **C8 is measured**: 57/60 vs 52/60 (p = 0.204), absolute-path
  rejections 6 → 0, `read_file` 5/18 → 5/9, tool errors 14 → 5, 4 questions up
  and none down. It exposed and fixed its own root leak before the reported
  batches.
- **q4 is now the only question below 6/6** (3/6 in both trees), and C8 removed
  the path noise that used to explain it: all three C8 non-clean runs are q4
  ranking/budget failures. C14 is revived; `search` also silently ignores the
  `path` argument the model keeps sending.
- **C5, C9, C10** are skipped or deferred with reasons and numbers in §7.1.
  C5 in particular: 24 of 60 C4 runs would be retried and 22 of them are already
  correct.
- **C10** made the already-tested 3B setup the default; no behavior delta.
- **E1** (Ollama settings) did not help the agent and was reverted.
- Historical note: across the four early 30-run batches (120 runs), the
  outcome-aware verdict was 107 correct, 7 wrong (all q4), 6 agent-errors, 0
  empty — measured before the C2/C3/C4 protocol runs. Those numbers are not
  comparable with the 60-run C2/C3/C4 batches (different tree, different
  question set).

## 9. Changes C12–C17 (scheduled — decision D-G)

Status: **C8 is done** (kept, `docs/archive/C8_change_result.md`); **C12 is delivered**
as `2315cb8` (`docs/archive/C12_change_result.md`); **C15 is delivered as `7ae1a5d`**
(`docs/archive/C15_change_result.md`); **C17 is delivered as `3596c9f`**
(`docs/archive/C17_change_result.md`). In
the rest of this section, the order below still applies. C12's parser-coverage
half was delivered early as C4; C14 is not implemented. C13 and C16 are
dropped (§7.1). C17 was added on 2026-11-20 from the C8 measurement.

**Sections by number:** C12 and C14/C15/C17 are live plans below; C13 and C16
are dropped (§7.1) and kept only as evidence of what the data rejected.

**Numbering:** C11 is already used in §2 for the out-of-repo test-config row,
so proposals start at C12. C12, C15 and C17 exist in the tree (C17 delivered as
`3596c9f`); C14 is still only a plan.

**Prerequisite for all of them:** a 30-run baseline of the tree the change will
be applied to, using the 10-question set in `docs/archive/agent-measurement-protocol.md`.
The only 10-question batch so far is C1-only (`docs/archive/C1_change_result.md`,
17/30 strict); it cannot serve as a baseline for changes applied on top of
C2–C10.

**Map to the failure classes from the C1 test:**

| Class | Failure | Proposed |
|---|---|---|
| A | raw/unparsed tool call printed as answer (5/30) | C12 |
| B | prose with no tool call and no answer (4/30) | C13 |
| C | wrong `Command` struct file (2/30) | C14 |
| D | max steps / invented paths (1 error + 1 attempt) | C15 |
| E | `q5-r1` unexplained (bare valid-looking call) | C16 (dropped) |
| F | tool arguments silently ignored (C8 batch) | C17 |

Order of work (approved 2026-11-19, amended 2026-11-21): **C12 → C15
(delivered) → C17 (delivered) → re-measure → C14 (if needed)**.
C13 and C16 are dropped; C17 ran before C14 so
C14 is measured without the ignored-`path` loop. C14 needs read-only research
first.

### C12 — parser coverage, and no unparsed call escapes (class A)

**Status 2026-11-20: delivered as `2315cb8`.** Escape guard shipped on `main`
(see `docs/archive/C12_change_result.md`): 58/60 vs the 57/60 baseline, guard fired 0
times, exact C6 string now returns an answer. The proposal's "take the last
parseable candidate" half is **not** delivered — it changes which call the loop
executes and needs its own measurement; the retry already prevents the leak.

**Status 2026-11-18: parser gaps delivered as C4.** Both gaps listed below were
closed in the delivered C4 (`name=x`, `tool_name=x`, and 7 real rejected forms
now parse — `docs/archive/C4_change_result.md` §3); only the "first `<tool` wins" part
of gap 2 remains by design, with the risk described there. The proposal is kept
as the original problem statement.

**Problem.** Five C1-only runs printed a raw tool call as the final answer
(`q1-r1`, `q2-r2`, `q3-r3`, `q5-r1`, `q9-r2`). Current C4 accepts
`args={…}` and a missing `</tool>`, but it has two verified gaps:

1. It requires a quoted name: `name="x"`. The q4-r4 trace shows the model
   emitting `<tool_name=read_file args>{…}</tool_name>` (no quotes), which C4
   rejects. Verified with a temporary test: `parsed=false`.
2. It only takes the first `<tool` in the reply. Models often echo the same
   call twice; a broken first echo hides a valid second one.

**Proposed change.**
`internal/agent/agent.go` — `parseToolCall` / `toolNamePattern`:
- accept `name="x"` and `name=x` and the `<tool_name=x …>` form;
- scan candidate `<tool` occurrences from the end and return the last
  parseable call;
- ignore an extra `}` after the balanced JSON object (already happens);
- keep rejecting invalid JSON;
- on failure, return the offending snippet so the caller can quote it back
  (used by C13).

**Tests.** Table-driven in `internal/agent/toolcall_test.go` with the exact
saved strings from `q1-r1`, `q2-r2`, `q3-r3`, `q9-r2`, and q4-r4 step 1, plus
negative cases: prose that mentions `<tool>` without args, malformed JSON, and
an `<answer>` containing tool syntax.

**Success criteria (on top of the C2–C10 baseline).**
- raw-tool-call verdicts: 0/30 (baseline: 5/30 on C1-only; must re-measure on
  C2–C10);
- AGENT-ERROR not higher than baseline;
- CORRECT not lower than baseline minus the noise band (≤2);
- unit tests cover every saved malformed form.

**Risk.** Parsing a call the model merely *describes* could execute an
unintended tool. Mitigation: require valid JSON, take the last occurrence, and
never parse inside `<answer>`. Test the prose-only replies from `q6-r3`,
`q8-r1` to confirm no call is extracted.

### C13 — terminal fallback must be an error (class B)

**Problem.** C5 retries twice, then **returns the raw content as the answer**.
Four C1-only runs came back as prose promises (`q1-r2`, `q2-r1`, `q6-r3`,
`q8-r1`), and in an earlier batch `q4-r4` returned raw tool-call text through
this path. A wrong answer is worse than a clear failure.

**Proposed change.**
`internal/agent/agent.go`:
- after the retries, if the reply has no valid tool call and no `<answer>`,
  return a typed error (e.g. `ErrNoFinalAnswer`) instead of `content`;
- if the reply contains a malformed call, the reminder quotes that snippet and
  the accepted syntax, then retries (uses C12's snippet);
- keep C7's empty-reply error;
- `cmd/teammate/query.go` already surfaces the error and exits non-zero, so no
  print-path change is needed.

This **supersedes C5's acceptance branch**; if accepted, C5's row must be
updated from KEPT to "superseded by C13".

**Tests.** Unit tests: prose-only → error; raw tool text → error; empty →
error; valid `<answer>` → answer; valid call → tool result.

**Success criteria.** 0/30 runs whose stdout is a raw tool call or prose
acceptance; WRONG + EMPTY not higher than baseline; error count is allowed to
rise, and must be reported (visible, not silent).

**Risk.** More hard errors on questions the model cannot finish. Combined with
C12 and C15 that number should fall; measure C13 on top of C12, not alone.

### C14 — wrong `Command` struct answer (class C)

**Problem.** `q4-r1` answers `doc/yaml_docs.go`; `q4-r2` denies that
`command.go` defines `Command`. Across the 120 full-tree runs, all 7 wrong
answers were q4. None of C2–C10 targets this.

**Step 1 — research, no code.** Run the q4 query with the trace and record the
top-8 chunks. Confirm the hypothesis with data: `doc/yaml_docs.go` defines
`cmdDoc` with a `Command *Command` field, which matches the query lexically but
is not the declaration. Also check whether `type Command struct` is even in the
top-8.

**Step 2 — one intervention, chosen after the data.** Candidates, in order of
least risk:
1. **Declaration boost** in `internal/index/hybrid.go` (RRF merge, `Search`):
   when the query matches "defines? (the )?(type|struct) `?X`?", add a bonus to
   chunks matching `type X struct` / `func (… ) X(`.
2. **Symbol route** in `internal/agent/tools.go` / prompt: for definition
   questions, instruct the agent to use `get_structure` or `graph_query`
   instead of raw `search`.
3. **Hybrid rerank** using BM25 exact-term score as a tiebreaker for
   identifiers (bigger change, only if 1–2 fail).

**Tests.** Ranker unit tests with a fixed chunk set: q4 query must return
`command.go`'s declaration chunk above `doc/yaml_docs.go`; q1/q2/q5/q7/q10
queries must keep their ordering.

**Success criteria.** q4 ≥ 3/3 correct in the 30-run set (baseline 1/3 on
C1-only; must re-measure), and total CORRECT ≥ baseline, with no other
question regressing by more than the noise band.

**Risk.** Overfitting the test project. The boost must be declaration-shaped,
not "prefer `command.go`"; validate on a second project (e.g. gin) before
accepting.

**Status 2026-11-23: rejected, not delivered.** Implemented as the
declaration-shaped boost in `internal/index/hybrid.go` with five tests
(`docs/C14_change_result.md`). The boost does rank the benchmark question
correctly (top-1 `[type] Command`, 0.0378), but the agent never sends that
wording: its q4 searches are `"Command"` (4), `"struct Command"`,
`"Command struct definition"` and `"import cobra"` (1), none of which matches
the `defines?|defined` trigger. `search "Command"` is unchanged (top-8 is
documentation; the declaration is below rank 20), and no search query in the
60-run batch matched the trigger, so the change fired **0 times**. The 60-run
batches (55/60, q4 2/6) re-measured the baseline path and are inside noise. The
next attempt should target query formulation (search the declaration form or use
the symbol/graph route), not the ranker: the agent has only `search`,
`read_file` and `graph_query` (no definition action), while the MCP server's
`find_definition` already returns the graph node first.

### C15 — invented paths and unbounded read failures (class D)

**Status 2026-11-21: delivered as `7ae1a5d`.** `docs/archive/C15_change_result.md`:
near-match suggestions in the missing-file
error, and a stop after **3** consecutive failed reads (the proposal said 2;
`c12b/q9-r1` and `c15a/q3-r1` answer correctly after two, so 3 is the smallest
bound that does not lose them). 55/60 vs the 58/60 baseline (p = 0.44), errors
0 vs 1, but the batch did not exercise the change — the fixtures carry the
verdict.

**Problem.** `q9-r1` hit max steps (10) after 143 s; `q1-r3` invented
`path_to_code_file`; earlier full-tree batches had 6/120 agent errors from
invented names (`YourFilePath.cs`, `group.go`, `cmd/command.go`,
`MethodFinder.cs`, `completions/_index.md`). `read_file` correctly rejects
them, but the loop keeps trying until max steps.

**Proposed change.** `internal/agent/tools.go` + `internal/agent/agent.go`:
- in `ReadFileTool.Execute`, after resolving against the project root, require
  the path to exist on disk inside the root (no index-only rule, so generated
  files stay readable);
- on failure, return the nearest existing paths (prefix or edit-distance
  matches, at most 3) in the tool error, so the model can correct itself;
- in the agent loop, track consecutive failed read calls; after 2, stop and
  return a clear error instead of burning the remaining steps. *(Delivered as
  3: two failures are allowed because measured runs recover from exactly two —
  see the status line above.)*

**Tests.** Unit tests for containment (`..`, absolute outside root), existence,
near-match suggestions, and the two-consecutive-failure stop; an integration
test with a deliberately invented path.

**Success criteria.** AGENT-ERROR 0/30 on the 10-question set (baseline to be
measured); CORRECT not lower than baseline; median time not higher than
baseline +10%.

**Risk.** Blocking a legitimate file that is temporarily missing. Mitigation:
existence check only, not an index check; near-match message gives the model a
way forward.

### C16 — reproduce `q5-r1` before fixing it (class E)

**Problem.** `q5-r1` printed a bare `<tool name="search" …></tool>` as the
answer. That exact string **parses** under HEAD's parser when tested in
isolation (`parsed=true, name="search"`), so the recorded output does not
explain the failure. C1-only has no trace, so the step that produced it was
never captured. Any "fix" now would be a guess.

**Proposed change — investigation first, code only if a gap is proven.**
1. Re-run the q5 question on a tree with C2 trace (full tree, or C1+C2),
   capturing every raw reply and the per-step parse result.
2. If a reply fails to parse, save it verbatim and add it to C12's table.
3. If it parses but the loop still returns it, the bug is in the loop
   (termination/return); fix there and add a regression test.
4. If it does not reproduce in 10 runs, record it as an intermittent model
   output and keep the C13 safety net as the mitigation.

**Success criteria.** A written cause backed by a trace, or a documented
"not reproducible in 10 runs". No code change without one of the two.

### C17 — reject unknown tool arguments (class F)

**Problem.** Each tool decodes its arguments with `json.Unmarshal`, which
silently ignores fields that are not in the struct. The model can send a filter
the tool does not implement, receive unfiltered results, and believe the filter
was applied. `search` has no `path` parameter, yet the model sends
`{"query": "Command cmd", "top_k": 8, "path": "cmd/"}`; the tool returns the
same list and the model repeats the call.

**Evidence.** `c8b/q4-r3` (ERROR, max steps): one unfiltered `search "Command
cmd"`, then **five** searches with a `path` key (`cmd/`,
`src/your_project/main/`, `src/your_project/...`, `src/your_project/cmd/...`,
`src/your_project/pkg/.../cmd/...`), all executed as the same unfiltered
query — 7 steps burned before its first `read_file`. Across batches: **7 C8
runs / 15 occurrences**, **5 C6 runs / 25 occurrences**. All three tools use
the same decoder, so a misspelled required field (`"file"` for `"path"`)
currently becomes an empty-argument error rather than a schema error.

**Proposed change.**

1. Decode arguments with `json.Decoder.DisallowUnknownFields()` through one
   strict helper, returning e.g. `unknown argument "path"; accepted: query,
   top_k` (accepted keys sorted; do not echo the whole argument blob).
2. Reject missing required fields with the same text (`read_file` needs
   `path`, `graph_query` needs `action`).
3. Keep the JSON shape unchanged and do **not** add a search path filter in
   this change. A real filter is a search feature and needs its own
   measurement.

**Success criteria.**

1. No run sends the same unknown argument twice after one rejection (trace
   census: zero repeated-unknown pairs).
2. Answer-correct not worse than the tree C17 is applied to, and mean steps
   not higher than that tree's measured baseline.
3. No question worse; tool errors do not rise.
4. Table-driven tests: unknown key rejected for `search`, `read_file`,
   `graph_query`; a missing required key names the field and the accepted
   keys; valid arguments unchanged.
5. Scripted fixture: reply 1 sends `path`, reply 2 retries without it — one
   rejection, one successful search, run completes; stdout identical with
   tracing on and off.

**Risks.** Strict decoding turns silently ignored extras into errors, so a
model that always adds a harmless field would spend a step. The scripted and
60-run measurements must show the retry is recovered, not looped; if it loops,
fall back to naming the accepted arguments in the tool descriptions without
strict rejection.

**Not in scope.** Search ranking (C14), path resolution (C8), answer parsing
(C12).

**Order.** After C15, before C14: C17 changes how many steps q4 burns, so C14
must be measured on a tree where the ignored-filter loop is gone. Status:
**delivered as `3596c9f` (2026-11-22)** — 58/60 vs 55/60, 0 wrong, 2 errors,
but 0 unknown-argument rejections in the batch; `docs/archive/C17_change_result.md`.

### C18 — the agent can ask the graph for a declaration (class C, Option A)

C14 tried to fix q4 by boosting declaration-looking chunks in the ranker; the
trigger never occurred in 60 runs and it was rejected. C18 changes the retrieval
action instead: the agent gets `find_definition`, which looks a symbol up by
exact name in the code graph and falls back to a 5-result search for symbols the
graph does not model. The result is formatted with the same functions the MCP
tool uses, so agent and MCP cannot drift. One prompt rule routes "which file
defines X" questions to the tool; the tool is listed first.

Measured twice on 2026-11-24/25 against a fresh `a70db8a` baseline on the
restored cobra corpus (the Nov 24 reset had wiped `$T/project2`; restored from a
fresh clone at `adbc8813`, index rebuilt, `search "Command"` top-8 fingerprint
identical to C14). The artifact-backed Run 2 (both binaries built with
`-trimpath -buildvcs=false`):

- baseline **54/60**, q4 **2/6**, 5 wrong, 1 ENV error;
- candidate **60/60**, q4 **6/6**, 0 wrong, 0 errors;
- `find_definition` fired in **60/60** candidate runs; the 6-run gate fired
  **6/6** and answered **6/6**;
- no question regressed; q1 and q2 lost a baseline run each and are 6/6 in the
  candidate;
- mean wall time fell from 29.4–33.2 s to 17.9–20.8 s; baseline max 170.4 s vs
  candidate 48.1 s.

Run 1 (before the environment reset; batch files lost) gave the same direction:
baseline 54/60 with q4 3/6, candidate 59/60 with q4 6/6 and 60/60 firing. The
baseline reproduced 54/60 in three independent batch pairs, two of them valid.

The q4 claim rests on 5/12 → 12/12 pooled with full firing and the returned
declaration; the combined total is at or above the noise band in both runs but
is not claimed as a clean total win. Status: **delivered as `1bd5e86`** on
branch `c18` based on `a70db8a`, pushed to `origin/c18`; report
`docs/archive/C18_change_result.md`.

### What these proposals do not claim

C12, C15, C17 and C18 have been measured under this protocol; C14 was measured
and rejected. Each proposal must pass its own before/after 30-run check per
`docs/archive/agent-measurement-protocol.md` before it is kept.
