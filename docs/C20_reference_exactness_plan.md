# C20 — reference following and unknown-symbol honesty (plan for review)

Status: **plan only — nothing implemented.** Starts after C19 is measured and
merged. Week 13, first item, before C21 (agent-authored edits). No code, no
commit and no batch until this plan is approved.

## 1. Evidence

From E2E run
[47252711252](https://github.com/yozhni/teammate/actions/runs/47252711252)
and the local v2 set (`/tmp/teammate-e2e-v3/`):

| Probe | Repo | What happened | Truth |
|---|---|---|---|
| `sync-calls-connection` | AIFinder | “there is no function defined in `core/sync.py` that calls `get_connection`”, then answered `main` | `sync_products` calls it at `core/sync.py:21` |
| `login-step-definition` | cypress | could not follow `loginPage.clickLogin()`; answered the definition file | the call is at `cypress/e2e/step_definitions/login.js:27` |
| `unknown-page` | cypress | answered `cypress/pages/LoginPage.js` for `homeSaucePage2` | `homeSaucePage2` does not exist |
| `unknown-symbol` | AIFinder | passed in CI, failed locally after one `max steps` run | flaky, not consistently wrong |

Both references probes failed on both repositories in CI. The negative probe
passed in CI and failed locally, so it is flaky rather than always wrong.

These are real gaps, not question-set artifacts: the questions ask for facts
that exist in the indexed corpus and the agent's answer is wrong.

## 2. Root cause (code)

`internal/agent/tools.go`:

- `CreateDefaultTools` exposes `find_definition`, `search`, `graph_query` and
  `read_file`. There is no dedicated reference tool.
- `GraphQueryTool` with action `callers` already returns
  `- <Caller.Name> calls target <id> at <CallSite>` (`formatCallerResults`).
  The system prompt never tells the model to use it for “who calls X”, and the
  observed trace shows the model does not.
- `DefinitionTool.Execute` always concatenates
  `FormatGraphDefinitions(exact)` with `FormatSearchResults(results)`, even
  when `exact` is empty. The search fallback returns near names
  (`homeSaucePage2` → `homeSaucePage`) with no “not a declaration” marker, so
  the model treats the nearest text as the definition.

The negative failure is therefore explained by the tool contract, not by an
unlucky sample. The references failure needs the trace to decide between a
prompt-only fix and a tool change.

## 3. Design

### 3.1 Trace first

Run both questions with `TEAMMATE_DEBUG=1` against the indexed corpus and keep
`*.err`/`*.out`. Record every tool call and result in the report. No prompt
change is written before the trace shows which tool returned what.

### 3.2 Exact definition

When `exactDefinitionNodes` returns nothing:

```
NO EXACT DEFINITION for "homeSaucePage2".
The lines below are search candidates, not declarations of this name.
```

Add a prompt rule: if the header is present, answer that the symbol is not
defined; never substitute a candidate. Keep the token fallback (`struct
Command` → `Command`) unchanged.

### 3.3 References

Add a prompt rule: for “which function calls X”, call `graph_query` with
action `callers`, then read the call site before naming the caller.

If the trace shows the caller name or site is missing or ambiguous, add a
dedicated `find_references` agent tool that wraps the same graph query and
returns `caller — file:line`. Do not add both a prompt rule and a tool unless
the trace proves the prompt alone does not fire.

### 3.4 Tests

Table-driven, no Ollama:

- `DefinitionTool`: exact hit; near-name miss returns the header and no
  declaration; token fallback still resolves `struct Command`; searcher
  without a graph still answers from search.
- `GraphQueryTool`: callers returns the caller name and call site.
- Prompt: both rules are present in `buildSystemPrompt`.

## 4. Measurement (tester.md, two 30-run batches)

Pre-registered before the first run:

| Item | Value |
|---|---|
| Base | the C19 merge commit; candidate = base + C20 |
| Binaries | `-trimpath -buildvcs=false`, sha256 for both |
| Config | the C19 config: `qwen2.5:3b`, CodeRankEmbed, 2-minute chat timeout |
| Corpus | cobra `adbc8813`, plus the two E2E repositories for the live probes |
| New set | `scripts/agent-questions/references.json`: 10 questions × 3 runs = 30 per batch |
| Regression | C19 single-turn 30 and multi-turn 30, unchanged |

The new set mixes:

- call-site questions (`core/sync.py`, `step_definitions/login.js` in the E2E
  repos; cobra callers in the local corpus);
- near-name negatives (`homeSaucePage2`, `homeSaucePage2`-style names);
- exact-name controls.

Gates:

- References and negatives: **≥ 24/30 per batch**.
- Gain over the measured C19 baseline: **≥ +15** per batch. The baseline is
  measured, not assumed.
- C19 follow-up and single-turn: unchanged (within ±3–4 for single-turn).
- No new failure class: 0 unparseable calls, 0 runs over `maxFailedReads`, at
  most one verified ENV timeout per batch.

Report: `docs/C20_change_result.md`.

## 5. Exit criteria

When both batches pass:

1. Flip `blocking` to true on the four reference/negative E2E questions.
2. Re-run the nightly E2E; a regression now fails the job.
3. Record the decision and the before/after probe results.

## 6. Risks

| Risk | Mitigation |
|---|---|
| A prompt-only fix does not move a 3B model | The trace decides; add the dedicated tool if the prompt rule fires zero times |
| The exactness header confuses legitimate search-only symbols | Keep the search fallback, label it as candidates, and test the no-graph path |
| The negative probe is flaky | Two batches and a 24/30 gate, not a single run |
| References eat the context budget | The existing `trimHistory` fix keeps the newest tool result |
| Scope grows into a general retrieval rewrite | Cap C20 at these two behaviours; no re-ranking, no new index |

## 7. Decisions requested

1. Approve C20 as the first Week 13 item, before C21 agent-authored edits.
2. Approve the trace-first rule and the dedicated `find_references` tool only
   if the trace proves the prompt alone is insufficient.
3. Approve promoting the four probes to blocking after the two batches pass.
