# Agent measurement and test protocol

Applies to every change to the query agent. Each step is measured before and
after the change, with the same method, and logged in `docs/agent-change-log.md`.
The workflow around it (report sections, retention, checks) is `tester.md`.

Version 2 (2026-11-17): question set widened from 5×6 to 10×3; expected
answers verified against the project source; error classification, borderline
rule, and artifact locations added.

## 0. Artifacts and where they live

All measurement artifacts live in the session temp folder (NOT in the repo):

```
T=/private/var/folders/8c/bhrcj62s08d21ytjs7ztl73w0000gn/T/opencode/realtest
$T/project          copy of tests/testdata/cobra, indexed (19 Go files)
$T/measure/         per-batch results: <batch>/summary.tsv + per-run .out/.err
$T/measure/stats.py batch statistics script
$T/measure/bench.py model speed benchmark (copied from /tmp; /tmp may be wiped)
$T/mcp_run.py       MCP stdio client, calls all 13 tools (BIN = binary under test)
$T/cli_run_v2.sh    CLI command list run (B = binary under test)
$T/teammate-*       binaries built from specific states
```

If the temp folder is wiped, recreate before measuring:
1. `cp -R tests/testdata/cobra $T/project`
2. build binary from the tree under test into `$T/`
3. `<binary> index $T/project` (real Ollama embedding model)
4. rewrite the run scripts (they are small; the 30-run driver is in §2)
5. point `mcp_run.py` BIN and `cli_run_v2.sh` B at the binary under test

## 1. Before each change (baseline record)

| What | How | Why |
|---|---|---|
| Code state | `git rev-parse HEAD`, `git status --short`, `git diff --stat` | know exactly what is measured |
| Binary | build from current tree into `$T/`; record `shasum -a 256` | same binary for all runs of a step |
| Models | `ollama ps`, `ollama list`; config values `chat_model`, `agent_model`, `chat_timeout`, `max_output_tokens` | model/timeout are part of the result |
| Ollama env | `launchctl getenv OLLAMA_FLASH_ATTENTION`, `OLLAMA_KV_CACHE_TYPE` — must be EMPTY unless the step tests them (verified empty 2026-11-17) | settings must not silently differ between batches |
| Memory | `sysctl vm.swapusage` (record `used`) | swap explains slow runs |
| Unit tests | `go test -count=1 ./internal/agent/ ./internal/router/ ./cmd/teammate/` | code passes before measuring |
| Lint | `golangci-lint run` → 0 issues | gate |

## 2. The 30-run agent check (main measure)

10 questions × 3 runs each = 30 runs, sequential, one at a time.
Driver: `TEAMMATE_DEBUG=1 <binary> query --agent "<question>"` run from
`$T/project` (no `--config` unless the step tests config; defaults must match
the recorded config). Save per run: stdout → `<batch>/qN-rM.out`, stderr
(trace) → `.err`, exit code, wall seconds → `<batch>/summary.tsv`
(columns: id, question, run, exit, secs, verdict).

### Questions and expected answers

Every expected file was verified by grep against `$T/project` on 2026-11-17
(definition line in parentheses). Expected names are substring-safe: none is a
substring of another file name in the project (`completions.go` was excluded
for this reason — it is a substring of `bash_completions.go` etc.).

| # | Question | Expected file | Verified definition |
|---|---|---|---|
| q1 | Where is the `Execute` method defined? | `command.go` | `func (c *Command) Execute()` command.go:1070 |
| q2 | Where is the `ParseFlags` method defined? | `command.go` | command.go:1868 |
| q3 | Which file defines the `PositionalArgs` type? | `args.go` | args.go:22 |
| q4 | Which file defines the `Command` struct? | `command.go` | command.go:54 (known-hard: search ranks `doc/yaml_docs.go` highly) |
| q5 | Which file defines `GenBashCompletionV2`? | `bash_completionsV2.go` | bash_completionsV2.go:482 |
| q6 | Which file defines the `NoArgs` function? | `args.go` | args.go:42 |
| q7 | Which file defines the `MarkFlagsMutuallyExclusive` method? | `flag_groups.go` | flag_groups.go:65 |
| q8 | Which file defines the `GenManTree` function? | `doc/man_docs.go` | doc/man_docs.go:38 |
| q9 | Which file defines the `EnablePrefixMatching` variable? | `cobra.go` | cobra.go:55 |
| q10 | Which file defines the `SetFlagErrorFunc` method? | `command.go` | command.go:328 |

### Verdicts (per run)

| Verdict | Definition |
|---|---|
| CORRECT | exit 0 AND trace `outcome: answer` AND expected file name in stdout AND stdout is not a raw tool call / tool echo |
| WRONG | exit 0 and the CORRECT conditions are not all met (includes prose acceptance and raw tool-call echoes) |
| EMPTY | exit 0, empty stdout |
| AGENT-ERROR | exit ≠ 0, cause inside the agent (max steps, empty-reply error, invented paths) |
| ENV-ERROR | exit ≠ 0, cause outside the agent (Ollama connection refused/down, machine issue). Verify with `curl http://127.0.0.1:11434/api/version` and `ollama ps` |

ENV-ERROR runs do not count against a change: repeat that single run; if a
batch has ≥ 2 ENV-ERRORs, re-run the whole batch and log both.

### Metrics per batch

correct / wrong / empty / agent-error counts; invented-path count (trace
`read_file … no such file`); steps per run; wall time median, mean, p90, max;
swap `used` before and after; models loaded.

### Reading results

- Every WRONG, EMPTY, AGENT-ERROR run is read by hand (stdout + trace) and its
  cause is written in the log. Counts alone are not a result.
- **Verdict must be outcome-aware.** File-name matching alone is insufficient:
  in `ollama-reverted` q4-r4 the stdout was a raw tool-call echo containing
  `command.go` and was wrongly scored CORRECT by the early scripts. Always
  require `outcome: answer` in the trace before scoring CORRECT.
- **Noise rule:** a difference of ≤ 2 correct out of 30 is noise.
  **Updated 2026-11-17:** C2 (trace only, behavior-identical to C1) moved the
  strict count by 6 (17 → 23) across two 30-run batches, so ±5 was adopted.
  **Updated 2026-11-18:** three near-identical C2 binaries measured 22/19/20
  mechanical and 21/18/19 clean; a fourth batch of the same delivered binary
  (`c2d`) gave 18/18. Use **±3** as the practical band (observed range 4, and 2
  for the same binary); a change must exceed it or be repeated before it is
  called an improvement. Treat 30-run batches as breakage detectors, not as proof
  of small gains.
- **Borderline rule:** if CORRECT is within ±2 of the 27 threshold, or the
  keep/revert verdict hinges on a single run, repeat the batch once and use
  the repeat.
- **Error counts are not comparable at 30 runs.** Observed 2026-11-18: the same
  C3 binary produced **0 panics in one batch and 3 in the next**, and 2 vs 3
  total errors; the same C2 binary produced 1 and 1. Compare at least two
  batches per binary (60 runs), classify every error by hand (panic, max steps,
  timeout, LLM error), and report the class mix — a 1-vs-2 difference is not
  evidence of anything. Never write "no regression" on an error delta unless the
  rate comparison supports it; say "not signed off" instead.
- **Time comparisons are only valid** when swap `used` differed by < 1 GB at
  batch start. Otherwise mark the time comparison unreliable.

## 3. Success criteria (fixed before each change)

Defaults, unless a step states otherwise in advance:

- AGENT-ERROR: **0 of 30**.
- WRONG + EMPTY: **no more than the baseline batch**, and CORRECT ≥ 27/30.
- Time: median ≤ baseline + 10%; max ≤ baseline max + 20 s.

A step is **KEPT** only if it meets all criteria; otherwise **REVERTED**
(code restored, baseline re-measured to confirm recovery), and both outcomes
are logged with numbers.

## 4. After each change

1. `go test -count=1` on touched packages + the new tests for the change.
2. `golangci-lint run` → 0 issues.
3. `git diff` reviewed line by line against the step's stated goal.
4. The 30-run check (§2) with the step's binary.
5. Compare against the step's baseline (§1) and criteria (§3).
6. Log entry in `docs/agent-change-log.md`: problem, change, before/after
   numbers, decision, reason.

## 5. Milestone checks (end of a group of steps; before any commit)

- `go test -count=1 ./...` — all packages. Known flake: `tests/cli`
  `TestIndexCommand` can hit its 60 s subprocess timeout under load; if it
  fails, re-run that package alone before treating it as real.
- `go test -race -count=1` on `internal/agent`, `internal/llm`, `internal/index`,
  `internal/config`, `internal/router`, `cmd/teammate`. Known: `tests/unit`
  `TestParseTimeUnder10ms` fails under `-race` (timing test); it is excluded
  from race runs and covered by the normal run.
- MCP tools: `python3 $T/mcp_run.py` with BIN pointed at the current build —
  all 13 tools must return OK.
- CLI: `$T/cli_run_v2.sh` — all commands; `query` and `query --agent` outputs
  read by hand. Note: `backups` takes no path argument (run it from inside the
  project dir).
- Single-turn: one `query` (no `--agent`) with a question whose answer is
  checkable against source; confirm non-empty, sensible output.

## 6. Model / Ollama checks (only for steps that touch them)

- Speed: `python3 $T/measure/bench.py <model> <num_ctx> "<label>"` before and
  after (prompt tok/s, gen tok/s, load, wall).
- Placement: `ollama ps` GPU/CPU split before and after.
- Any `launchctl setenv/unsetenv` + Ollama restart is a system change:
  requires explicit user approval, is logged, and is reverted after measuring.

## 7. Limits

- 30 runs, one machine, one project: can show clear changes, cannot prove a
  small error rate precisely.
- CORRECT checks the expected file name plus the trace outcome — not line
  numbers, not reasoning quality. A prose acceptance can still contain the
  right file name and be scored WRONG (correctly).
- The 3B model invents file paths in a minority of runs; until that is fixed
  in code, AGENT-ERROR > 0 is expected on some batches. Judge changes against
  the baseline, not against zero in absolute terms, unless the step targets
  exactly that.
