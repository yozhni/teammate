# End-to-end CI — local test record (2026-12-03)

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

| Repo | Index | Source files | Questions | Feature re-index | Feature question | Verdict |
|---|---|---|---|---|---|---|
| cypress-cucumber `1e21768` | 23.3 s | 7 | 4/4 first attempt | 22.6 s | pass | **PASS** |
| AIFinder `3b9f4ae` | 49.1 s | 23 | 4/4 first attempt | 52.9 s | pass | **PASS** |

The reports are `/tmp/teammate-e2e/reports/{cypress,aifinder}/report.md` and
`report.json`; every attempt is under `answers/`.

Questions used:

- cypress: `homeSaucePage`, `clickLogin`, `typePassword` (all
  `cypress/pages/LoginPage.js`), and the three methods of `homeSaucePage`.
- AIFinder: `get_product`, `get_connection`, `_extract_volume_spec` (all
  `core/database.py`) and `resolve_product_name` (`core/search.py`).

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

## 4. What this record does not prove

- The Linux run is green, but the workflow is nightly/manual; it is not a
  per-PR gate. PRs still use the fast fake-binary host suite.
- The feature step proves **ingestion** of a new file, not agent code
  generation. The agent remains read-only.
- Two attempts per question absorb model variance; a systematic wrong answer
  still fails the job and keeps the full transcript.

## 5. Follow-up

1. Keep the 14-day artifact and the `::error` annotations as the bug record.
2. Re-run on a schedule; a failure should be triaged from the artifact before
   changing the question set.
3. If the Linux host run fails on sandbox/display flags, fix the flags rather
   than skipping the installed-extension check.
