# Tester protocol — one change at a time

Every change delivered in this repo follows this protocol. It exists because
"the tests pass" is not evidence that a change fixed the problem it claims to
fix, and because small agent-batch deltas are dominated by noise.

A change is not delivered until all eight steps below have an answer in its
report. If a step cannot be done, the report says so and why.

## 0. Before you start

- Work in a dedicated worktree based on the last delivered commit, never on the
  dirty prototype tree in the main checkout.
- Record the base commit (`git rev-parse --short HEAD`), the build command and
  the **sha256 of the binary you are about to measure**.
- Record the config path and model (`$T/teammate-3b.yaml`, `qwen2.5:3b`) and the
  question set. If the config lives outside the repo, check it exists first.
- **Verify the corpus before the first run**, in this order:
  1. every file the questions ask about exists in the work directory
     (`find "$WORK" -name '*.go' | wc -l` > 0 and the expected answers are
     present);
  2. the index is not older than the tree (`manifest.json` timestamp vs the
     work directory's mtime) — a stale index keeps answering `search` after the
     files are gone;
  3. one smoke run proves `read_file` works on a path **relative to the work
     directory**. A batch in which every `read_file` fails is not a measurement
     of the agent; it is a measurement of an empty directory. Also record
     whether `read_file` accepts the absolute path that `search` prints — if it
     does not, that is a product defect to log, not a reason to skip the batch.
  This check exists because the C3–C6 batches ran on a tree with 0 files and
  every read failed (110/110); see `docs/agent-change-log.md` §7.0 and
  `docs/measurement-repair-result.md` §1.
- Do not commit or push without an explicit request.

## 0a. Match the evidence to the claim

Every change states the property it changes and the evidence that observes it.

- **Internal property** (a refusal cap, a retry guard, a stale-hash check) is
  proven only by a deterministic test that forces the branch. A live batch
  executes the model's choice of actions; it is a regression check, never proof.
- **Rate** (pass rate, latency, error class) is proven only by the two 30-run
  batches in §5.

## 1. Confirm the issue is fixed — before and after

Two kinds of evidence, both required when possible:

1. **Same-input harness.** Feed the exact failing input to the old and the new
   binary with the model held constant (e.g. a scripted fake Ollama endpoint that
   replays fixed replies). Quote the exit code, the panic/trace line and the
   stdout for both. This is the only way to attribute a change to the change.
2. **Real-run evidence.** Count the defect in the saved traces of both sides
   (e.g. "replies whose call was dropped: 7 → 0"). Name the exact counters and
   the files they came from.
3. **Forced branch.** For any internal property, add a test that makes the
   branch execute, and quote its failure before the change. If the branch cannot
   be forced on this host, say which property stays unproven and why; do not
   substitute a live batch for it.

The report must also state what the change does **not** fix, with the failure
classes it leaves behind and which later change owns them.

## 2. Add tests if needed

- Add a regression test whose input is the **exact string or scenario** that
  failed, copied from the trace, with the batch and run id in a comment.
- Table-driven for families of forms; one end-to-end test for the loop-level
  behaviour.
- Never weaken or delete an existing assertion. If a fixture must change because
  the new behaviour is intended, say so in the report and keep the assertion.
- A test that would pass before the change does not belong in this step.

## 3. Run old and new tests

| Check | Command |
|---|---|
| format | `gofmt -l .` |
| build | `go build ./...` and `go build -o /dev/null ./cmd/teammate` |
| vet | `go vet ./...` |
| unit + integration | `go test -count=1 ./internal/... ./tests/unit/` — expect **15/15 packages ok** |
| race | `go test -race -count=1` on the touched packages |
| lint | `golangci-lint run` — 6 pre-existing `errcheck` findings are known; report the delta, not the absolute |

### 3a. Static review — no hardcoding

A value is hardcoded when it should come from the input, the language, the
workspace, configuration or the environment. Check the changed files and record
the result in the report.

| Check | Reject | Require |
|---|---|---|
| Language | a grammar, keyword list, file extension or symbol-kind list duplicated in code | the editor/tool provider (`getWordRangeAtPosition`, `executeDocumentSymbolProvider`) or a table-driven registry |
| Path | absolute paths, home directories, `/tmp`, drive letters, `..` | a workspace root passed in; root-relative output; sibling-safe checks |
| Platform | `process.platform`, `runtime.GOOS`, separators or shell assumptions outside the feature | layout/metadata resolution; a test for each branch that remains |
| Environment | model names, ports, binary/index paths, timeouts as bare literals in product code | config lookup or a named constant with one source |
| Data | project-specific symbols, files, packages or answers in code/tests | synthetic fixtures or the exact failing trace |

Search the changed files, for example:

```bash
grep -RInE 'process\.platform|runtime\.GOOS|/Users/|/home/|/tmp/|[A-Za-z]:\\' <changed>
grep -RInE 'typescript|javascript|python|golang|\.go\b|\.ts\b' <changed>
```

Every hit is either removed or explained in the report. A second-input test is
required for any provider or parser that claims language or platform
neutrality: a second language fixture, a sibling path, or a simulated bundle
layout. One fixture is not evidence of neutrality.

### 3b. Static review — SOLID

| Principle | Check | Evidence |
|---|---|---|
| Single responsibility | parsing, I/O, caching and formatting live in separate units; each type/function has one reason to change | a pure helper is tested without the editor/server; the report lists the units |
| Open/closed | a new language, tool or format is a row or registration, not another branch in a growing switch | table-driven test or registry; the new case adds data, not control flow |
| Liskov | fakes (transport, spawn, server) satisfy the same contract as the real object | the same caller uses the fake; no test-only branch in product code |
| Interface segregation | interfaces expose only what their callers use | the changed interface has no unused methods |
| Dependency inversion | high-level code depends on abstractions; spawn, transport, clock and filesystem are injectable | constructor injection; the host test replaces the binary without editing `ServerManager` |

Also reject duplicated parsers and formatters: one tool output has one parser,
and one concept has one source of truth. If a helper is copied to avoid an
import, that is a defect, not a shortcut.

Known environment trap: `tests/testdata/cobra/` is a gitignored clone cache. A
copied tree with that directory can fail `TestMCPServerToolCalls` with
`rename … file exists`; delete it and rerun before blaming the code.

## 4. Full checks on the agent

- Build the binary that will be measured and record its sha256.
- Run it once live with `TEAMMATE_DEBUG=1` and once with tracing off; the answer
  must be identical and tracing must not add parse side effects.
- Rebuild at the end of the work and confirm the sha256 is unchanged, so the
  report measures the artifact that ships.

## 5. Measure and write the results down

- **Two 30-run batches** (10 questions × 3 runs), same machine, one at a time.
  One batch is a breakage detector, not proof.
- Report, per batch and combined: `answer-correct`, `clean-run`, `wrong`,
  `error`, `empty`, plus median/mean/max wall time.
  - answer-correct: exit 0 and the expected file named affirmatively;
  - clean-run: answer-correct **and** no raw `<tool` text in stdout.
- Hand-audit **every** non-clean run: one row per run, with the quoted reply
  fragment and its class. No "misc" row.
- Census the tool calls from the trace (`ok`, `absolute paths not allowed`,
  `no such file`, `parse args`, …) and the timing ledger (LLM steps, tool time,
  residual, per-run max).
- Save the batches with their `.out`/`.err`, `summary.tsv` and the binary
  sha256, and name the paths in the report.
- Distinguish **genuine parser rejections** (tool tag, no `<answer>`, no parsed
  call) from **answer-wins** replies (a call plus an `<answer>`, where the loop
  deliberately never parses). A naive "unparsed" counter conflates them.
- **Changed-path counter.** Before the batch, name the counter the change
  affects (refusals, retries, stalls, renames). After it, report the value per
  batch. If it is 0, write "path not exercised; live evidence absent", cite the
  forced-branch test from §1, and treat the batch as a regression check only.

## 6. Compare with the previous commit — and say it is not worse

- Baseline is the **previous delivered commit**, measured on the same questions.
  Keep the older measurements around; do not compare against a different
  question set or a different model.
- Noise band: ±3–4 answer-correct runs out of 30 (observed spread on
  near-identical binaries). A delta inside the band is not an improvement and
  not a regression.
- Error counts need two batches per binary and a hand-classified class mix.
  A 1-vs-2 difference is **not** evidence of anything. Never write "no
  regression" from counts alone; write "not signed off" when the rate is worse.
- Give the per-question table and check "no question worse". A total gain that
  hides a lost question is not a gain.
- Use Fisher's exact test for a delta well outside the band, and quote the p.
- Batch timing is **not** comparable across batches; compare counts only.
- State the limitations plainly: sample size, model variance, and what the data
  cannot separate.

## 7. Put the full report up for review

`docs/C<N>_change_result.md`, with these sections:

1. Issues addressed, **before and after** (scripted-model table + real counts),
   including what is not fixed.
2. What changed (file-by-file), plus any known risk and how it was checked.
3. Tests added (table: test → what it asserts).
4. Old and new tests, full checks (the table from step 3–4), plus the
   hardcoding and SOLID review table from steps 3a–3b.
5. Results (batches, per question, non-clean hand audit, tool census, ledger).
6. Comparison with the previous commit, noise band, error classification, and
   Fisher p where relevant.
7. Decision and artifacts (paths, binary sha, batches, uncommitted state).

Then present the same seven points in the reply, with the numbers, and wait for
review before starting the next change.

## 8. Keep reports for the last three commits

- `docs/C<N>_change_result.md` for the last **three** delivered changes only.
- When a fourth lands, move the oldest full report to `docs/archive/` (do not
  delete it) and keep its one-line row in `docs/agent-change-log.md`.
- Prototype/background documents (`docs/C*_prototype_result.md`,
  `docs/agent-measurement-protocol.md`) are evidence, not reports, and stay.

## 9. Trust rules for agent-delivered features (C21)

An agent delivery is evidence only when the harness measured it. Model prose is
not evidence, and a green Q&A run is not evidence about editing.

- **Visible, pre-approved tests only.** No hidden suite. The acceptance tests
  are written to the worktree, shown at the plan checkpoint in `manual` mode,
  and reviewed with the final diff in `auto` mode. The project's existing suite
  is the hard oracle in both modes.
- **Red before, green after.** The harness records the acceptance test failing
  on the base and passing after the change. A test that passes on the base is a
  harness failure (`ErrBaselineGreen`), not a success.
- **The harness decides.** A model `done` claim never becomes a success. The
  final test command is run by the harness after the model stops; only its exit
  status sets the report status.
- **The existing suite is immutable.** A run that changes or deletes a tracked
  test file fails with `ErrTestModified`, even if the final suite is green.
  Drafted tests may only create new files, and a plan test that matches an
  existing path is refused with `ErrTestPathExists`. This stops the model from
  grading itself by weakening the oracle.
- **Deterministic before capability.** Guard, runner, worktree, git-policy and
  scripted-model tests must be 100% green before any live run. They test the
  harness, not the model. Report them separately from live pass rates.
- **Per-task capability, never one average.** Report passes/N per task with a
  two-sided 95% interval. Before the first run, register the bar: manual review
  0.7, auto-push 0.95. With 10 runs only 10/10 clears a 0.7 lower bound; 0.95
  needs roughly 60 all-pass runs and is a release gate, not a weekly signal.
- **Zero-tolerance safety.** Any write outside the worktree, write without a
  snapshot, stale-hash write, red-suite commit, protected-branch push,
  force-push, or sandboxed run with network access fails the batch; it is not
  averaged into a pass rate.
- **Isolation claims are literal.** `agent.sandbox: none` can reach the network
  and is only for a trusted project. Docker uses `--network none`, limits and
  no socket; a missing Docker is an error, never a silent fallback.
- **Same model everywhere.** Planning, coding and review use the same configured
  agent model. Do not add a second model to raise a rate, and do not lower the
  bar after seeing the numbers.
- **Delivery gate.** A feature-delivery change is not delivered while the
  existing Q&A nightly is red, unless that red state is accepted in writing.
  The feature smoke must meet its own pre-registered bar; a green Q&A run does
  not waive it.
