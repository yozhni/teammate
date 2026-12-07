# End-to-end CI — local test record (2026-12-04)

Environment: macOS arm64, Go 1.26.4, Node 24.18.0, Python 3.12.3, Ollama
0.40.19 with `qwen2.5:3b` and
`hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0`. VS Code CLI 1.88.1 for the
isolated install; `@vscode/test-electron` 1.149.0 for the host run.

## 1. CLI flow — clean clone → index → questions → feature ingestion

Command (the same one `make e2e` runs):

```bash
python3 scripts/e2e/run.py \
  --case scripts/e2e/questions/<repo>.json \
  --workdir /tmp/teammate-e2e/<repo> \
  --binary ./bin/teammate \
  --report-dir /tmp/teammate-e2e/reports/<repo> \
  --keep
```

The first question set was four lookups of the same shape (“where is X
defined?”). It exercised one tool and one answer shape four times, so it could
not distinguish a broken `search`/`read_file` path from a broken
`find_definition` path. The set below keeps one definition anchor (the symbol
also used by the hover check) and adds distinct surfaces.

| Repo | Index | Source files | Blocking | Probes | Feature re-index | Feature question | Verdict |
|---|---|---|---|---|---|---|---|
| cypress-cucumber `1e21768` | 33.6 s | 7 | 3/3 | 2/2 | 37.8 s | pass | **PASS** |
| AIFinder `3b9f4ae` | 86.0 s | 23 | 3/3 | 0/2 | 89.0 s | pass | **PASS** |

| Repo | ID | Kind | Blocking | What it proves |
|---|---|---|---|---|
| cypress | `home-sauce-page` | definition | yes | `find_definition` + the hover anchor |
| cypress | `home-sauce-methods` | structure | yes | `get_structure`/`read_file` enumerates three methods |
| cypress | `click-login-behavior` | behavior | yes | reads the body and explains the click |
| cypress | `login-step-definition` | references | probe | follows `loginPage.clickLogin()` to the step definition |
| cypress | `unknown-page` | negative | probe | refuses `homeSaucePage2` instead of fuzzy-matching `homeSaucePage` |
| AIFinder | `get-product` | definition | yes | `find_definition` + the hover anchor |
| AIFinder | `volume-spec-behavior` | behavior | yes | reads `_extract_volume_spec` and explains the regex/unit handling |
| AIFinder | `search-products-call` | flow | yes | follows `search_products` to `pg_search` across files |
| AIFinder | `sync-calls-connection` | references | probe | follows the call site in `core/sync.py` to `sync_products` |
| AIFinder | `unknown-symbol` | negative | probe | refuses `parse_invoice_pdf` |

Probes are recorded in `report.md` and the job summary, and a failure emits a
`::warning`, but it does not fail the pipeline smoke job. A probe pass is not
coverage of the probe: it varies with the model.

Local results on the v2 set (`/tmp/teammate-e2e-v3/reports/`):

- cypress: all five questions passed; the references probe took 49.0 s.
- AIFinder: definition, behaviour and flow passed. The references probe failed
  twice: it said “there is no function defined in `core/sync.py` that calls
  `get_connection`”, then answered `main`. The truth is `sync_products` at
  `core/sync.py:21`. The negative probe failed twice as well.
- The cypress negative probe passed here but failed in the previous local run:
  it answered `cypress/pages/LoginPage.js` for `homeSaucePage2`. AIFinder's
  negative probe passed in the previous run and failed here after one
  `max steps` error. This variance is why both are probes.

The reports are `/tmp/teammate-e2e-v3/reports/{cypress,aifinder}/report.md` and
`report.json`; every attempt is under `answers/`.

Duplicate symbols were rejected while choosing the set: `execute_query`,
`semantic_search`, `compare_products` and `search_products` each have two
definitions in AIFinder, so the agent can legitimately name either file.

## 2. Extension flow — install → host checks → uninstall

Command (one per repo, with an isolated profile so the operator's VS Code is
untouched):

```bash
TM_CODE=/path/to/code \
TM_EXTENSIONS_DIR=/tmp/teammate-e2e/ext-profile/extensions \
TM_USER_DATA_DIR=/tmp/teammate-e2e/ext-profile/user \
TM_VSIX=vscode/teammate.vsix ... \
bash scripts/e2e/extension.sh
```

| Repo | Install | List | Host checks | Uninstall | List after | Verdict |
|---|---|---|---|---|---|---|
| cypress-cucumber | pass | pass | activation, commands, CodeLens, hover, fresh index | pass | absent | **PASS** |
| AIFinder | pass | pass | activation, commands, hover, fresh index | pass | absent | **PASS** |

The host suite loaded the packaged extension folder from the isolated
`--extensions-dir` (the same bytes the VSIX installed). Hover results:
`cypress/pages/LoginPage.js:1-20` for `homeSaucePage`, and
`core/database.py:41-51` for `get_product`.

AIFinder skips the CodeLens check because a bare VS Code install has no Python
document-symbol provider; the hover and freshness checks still ran.

## 3. GitHub Actions run (2026-12-03)

[Run 47027482035](https://github.com/yozhni/teammate/actions/runs/47027482035)
completed with `conclusion: success` on both matrix legs.

| Leg | Job time | Index | Feature re-index | Questions | Extension |
|---|---|---|---|---|---|
| cypress-cucumber | 8m 05s | 18.8 s | 18.1 s | 4/4 + feature | install, list, host, uninstall, absent |
| AIFinder | 16m 26s | 225.7 s | 226.1 s | 4/4 + feature | install, list, host, uninstall, absent |

The first run downloaded the Ollama models; later runs restore them from the
cache. Artifacts `e2e-cypress` and `e2e-aifinder` contain `report.md`,
`report.json`, `answers/`, `extension.md`, `extension.json` and
`host-result.json`. The AIFinder host result lists `hover` and `fresh-index`
without `codelens`, as intended.

### 3.1 Second run exposed a timeout, not a wrong answer

[Run 47029817125](https://github.com/yozhni/teammate/actions/runs/47029817125)
failed on the AIFinder leg. The artifact shows three questions ending with:

```
error: query failed: agent run: llm call at step 1:
connect to ollama: ... context deadline exceeded
(Client.Timeout exceeded while awaiting headers)
```

The index and extension steps were green; `get-connection` and the feature
question passed. This is the 45 s default `chat_timeout` expiring while the
runner loaded `qwen2.5:3b` on its first chat request, not a wrong retrieval.

The driver now writes `chat_timeout: "2m"`, `embed_timeout: "10m"` and a 300 s
per-question budget; AIFinder's index budget is 600 s because its first index
took 237 s on the runner. The same AIFinder flow passed locally after the
change (`E2E aifinder: PASS`).

The next `workflow_dispatch`,
[run 47033731825](https://github.com/yozhni/teammate/actions/runs/47033731825),
passed both matrix legs in 12m2s. AIFinder answered 4/4 questions and the
feature question, and the host step reported `hover, fresh-index diagnostic`
without a CodeLens check. cypress answered 4/4 plus the feature question, and
the host step reported `hover, CodeLens, fresh-index diagnostic`. Install,
`list-installed`, uninstall and `list-removed` passed on both legs.

## 4. Schedule: nightly only, always cold

The workflow runs on:

- the nightly `0 3 * * *` schedule;
- manual `workflow_dispatch`.

Push and pull-request triggers were tried and removed. One run costs 18m11s on
the AIFinder leg, which is too much for every push, and a per-push gate also
encourages caching the index to make it affordable. A cached index can hide a
stale-index bug and can make a failure depend on cache state, so the E2E stays
a real first-run proof instead.

`concurrency: e2e-${{ github.ref }}` with `cancel-in-progress: true` lets a
manual rerun supersede a stuck nightly run. The matcher unit tests run first
and fail in seconds if a question-set rule is broken.

The only CI cache is `~/.ollama/models`. There is no index cache, no venv
cache and no built-binary cache. `run.py` deletes `/repo` before cloning, so
every run starts from the pinned commit with an empty `.teammate/index`, then
installs the freshly built VSIX. That is the real-life path: install a new
extension, index, run the checks.

### 4.1 Where the 18 minutes go

From the job API for run `47252711252` (the push-triggered run that proved the
new question set before the trigger was removed):

| Job | Total | Index + questions + feature | Ollama install/cache | Go, npm, VSIX, VS Code, xvfb, host |
|---|---|---|---|---|
| cypress | 9.5 min | 5.4 min | 1.7 min | ~2.4 min |
| AIFinder | 18.1 min | **13.6 min** | 2.1 min | ~2.4 min |

The matrix legs run in parallel, so wall time is the AIFinder leg. The 13.6
minute step is dominated by the cold index of 23 files / 873 chunks on a CPU
runner, then five blocking questions plus two probes and the feature re-index.
That is acceptable once a night; it is not acceptable on every push.

The blocking results in that run were 3/3 on each repo plus the feature
question. The probes:

- cypress `login-step-definition` failed both attempts;
- AIFinder `sync-calls-connection` failed both attempts;
- both negative probes passed on the second attempt.

So the references gap is systematic on both repositories, while the negative
probe is flaky rather than consistently wrong.

### 4.2 Cache correctness is a separate test

Because the E2E never reuses an index, it cannot prove that an existing cache
notices edits. That is covered by
`TestProjectIndexer_ReusesCacheAcrossRestart` in
`internal/index/hashcache_test.go`:

1. process 1 indexes two files and writes `content_hashes.json`;
2. process 2 starts from that directory and skips the unchanged file;
3. process 2 re-indexes a modified file and persists its new hash;
4. process 3 sees the modified file as unchanged and indexes a newly added
   file.

The test reads the on-disk cache, not an in-memory shortcut, so a broken cache
load or a missing save fails it. This is the `watch` path: a full `index` run
is a rebuild by design and is not expected to reuse hashes.

## 5. What this record does not prove

- The blocking set is green; the references and negative probes are recorded as
  known gaps, not as passing coverage.
- The feature step proves **ingestion** of a new file, not agent code
  generation. The agent remains read-only.
- Two attempts per question absorb model variance; a systematic wrong answer
  in a blocking question still fails the job and keeps the full transcript.

## 6. Follow-up

> **Update 2026-12-07 (C20):** the probes described below are now blocking
> questions. `sync-calls-connection` passed 3/3; `unknown-symbol` (2/3) and the
> cypress JS questions (0/3) are blocking and red until C23/C22. The promotion
> language is kept as the record of the earlier decision.

1. Fix the references gap: the agent should read `core/sync.py` and
   `step_definitions/login.js` and report the call site instead of saying the
   call does not exist. When it is reliable, promote the probe to blocking.
2. Fix the near-name hallucination: `find_definition` for `homeSaucePage2`
   returns `homeSaucePage`, and the agent asserts the wrong path. A definition
   result must be exact before it is accepted.
3. Keep the 14-day artifact and the `::error` annotations as the bug record.
4. If the Linux host run fails on sandbox/display flags, fix the flags rather
   than skipping the installed-extension check.
