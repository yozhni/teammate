# End-to-end CI flow

Status: **implemented 2026-12-03** in `.github/workflows/e2e.yml`,
`scripts/e2e/`, and `vscode/src/test/host/{realSuite,runRealTest}.ts`. This
covers the flow requested on 2026-12-02:

> a) remove extension, remove project; b) get project; c) install extension;
> e) run indexing; d) ask the agent questions with known correct answers;
> f) ask it to add a new feature and check the feature; j) keep the report and
> the bugs.

## 0. What exists today

| Piece | State |
|---|---|
| Go tests | `.github/workflows/test.yml`: `go test ./...` on Ubuntu, with and without the Ollama SDK tag. Integration tests clone cobra/gin; Ollama-dependent tests skip when Ollama is absent. |
| Extension host test | `.github/workflows/vscode-host.yml`: Windows, fake binary, no Ollama, asserts activation/hover/CodeLens/diagnostics. |
| Real-repo testing | Manual only: AIFinder and cypress-cucumber runs in `docs/week12_verification.md` §3.0b, using a temporary host suite. |
| Question set | Does not exist. `tests/eval` embeds cobra questions in Go; the C19 plan proposes `scripts/agent-batch.py` + JSON sets, not implemented. |
| Agent tools | **Read-only**: `search`, `find_definition`, `find_references`, `read_file`, `list_files`, `get_structure`, graph tools, `status`. There is no write/edit tool. |

## 1. Feasibility per requested step

| Step | Feasible? | Notes |
|---|---|---|
| a. Remove extension / project | Yes | CI starts clean. To test removal, install the VSIX, assert `--list-extensions`, uninstall, assert it is gone. Project is a temp clone, deleted by the runner. |
| b. Get project | Yes | `git clone --depth 1` AIFinder and cypress-cucumber into `$RUNNER_TEMP`. Both are public. |
| c. Install extension | Yes | Build VSIX and install with the VS Code CLI. Linux needs the downloaded VS Code; the host test needs `xvfb-run`. |
| e. Run indexing | Yes | `bin/teammate index <repo>`; assert `status --json` reports `exists:true`, `stale:false`, `source_files>0`. |
| d. Ask known questions | Yes, with a flakiness budget | Use fixed questions whose answers contain stable file/symbol strings (verified manually on both repos). Record the full answer; assert required substrings. |
| f. Ask to add a feature and check it | **No, not as written** | The agent cannot write files. Three options below. |
| j. Keep report and bugs | Yes | Write JSON + Markdown, publish to `$GITHUB_STEP_SUMMARY`, upload as an artifact; annotate the job with `::error` lines for failed questions. |

## 2. Step f — the blocker and the options

The agent is a read-only code assistant. “Add a new feature” would require a
write/edit tool, a permission model, diff review, and a new measured change.
Options:

1. **Harness applies the feature, agent explains it (recommended for CI now).**
   Append a small, deterministic function to a source file in the clone,
   re-index, then ask where it is and what it does. This proves the index and
   agent pick up new code; it does **not** prove code generation. Name the step
   “feature ingestion”, not “agent adds a feature”.
2. **Ask for a patch without applying it.** Check that the answer contains the
   expected file, function name and a code block. Weak: no compilation or test.
3. **Add write/edit tools to the agent (separate product change).** Then the CI
   can ask for the feature, apply nothing itself, and run the project's tests.
   This needs its own plan, permissions and rollback design.

Recommendation: ship option 1 in the CI now; open a separate change for option 3
if agent-authored edits are a product goal.

## 3. Proposed design

### 3.1 Files

| Path | Purpose |
|---|---|
| `scripts/e2e/questions/aifinder.json` | Repo URL, ref, index assertions, questions, required substrings, feature patch. |
| `scripts/e2e/questions/cypress.json` | Same for cypress-cucumber. |
| `scripts/e2e/run.py` | Driver: clean clone → index → status → questions → feature patch → re-index → question → report. Uses only the `teammate` binary; no Python packages. |
| `scripts/e2e/extension.sh` | Build/install VSIX, `--list-extensions`, run the real-repo host suite, uninstall, assert removed. |
| `vscode/src/test/host/realSuite.ts` + runner | Parameterised by `TM_FILE`, `TM_SYMBOL`, `TM_EXPECT`, `TM_LENS`; asserts hover/lens/diagnostics on a real repo. |
| `.github/workflows/e2e.yml` | `workflow_dispatch` + nightly schedule; Ubuntu 24.04; Go, Node, Ollama, model cache, xvfb. |
| `docs/e2e_report.md` (generated, artifact) | Per-question result, timings, exit codes, full answers, failures. |

### 3.2 Question format

```json
{
  "repo": "https://github.com/yozhni/AIFinder.git",
  "ref": "3b9f4ae",
  "index": { "min_files": 20, "max_seconds": 180 },
  "questions": [
    {
      "id": "aifinder-get-product",
      "prompt": "Where is get_product defined? Answer with the file path.",
      "expect_all": ["core/database.py"],
      "timeout_seconds": 180
    }
  ],
  "feature": {
    "file": "core/e2e_feature.py",
    "append": "def teammate_e2e_marker():\n    return 42\n",
    "question": "Where is teammate_e2e_marker defined?",
    "expect_all": ["core/e2e_feature.py"]
  }
}
```

Rules:

- `expect_all` is a list of case-insensitive substrings; the full answer is kept
  in the report even when it passes.
- One retry on a failed question, recorded as `attempts`; a question passes if
  either attempt matches. This absorbs small-model variance without hiding a
  systematic failure.
- Index assertions are exact (`stale:false`, `source_files >= min_files`) and
  never model-dependent.

### 3.3 Flow

```
1. uninstall extension (if present)          code --uninstall-extension yozhni.teammate-vscode
2. clone repo at ref                         git clone --depth 1 --branch/--no-checkout
3. build binary + VSIX                       make build-cli, make extension-package
4. install extension                         code --install-extension <vsix>
5. assert installed                          code --list-extensions | grep yozhni.teammate-vscode
6. index repo                                teammate index <repo> --config <temp config>
7. assert fresh                              teammate status <repo> --json
8. ask questions                             teammate query --agent --config … "<prompt>"
9. assert substrings                         report each answer
10. feature ingestion                        append file, teammate index, ask, assert
11. extension host on the same repo          xvfb-run … realSuite (hover/lens/diagnostics)
12. uninstall extension                      code --uninstall-extension …
13. assert removed                           code --list-extensions | grep -v …
14. write report + artifact + job summary
```

The extension job uses a **temp config** (`chat_model: qwen2.5:3b`, default
embedding model) so the repo's own `config.yaml` cannot change indexing.

### 3.4 CI topology

Two jobs, both `workflow_dispatch` and nightly (not on every PR: model pulls and
indexing dominate):

- **`cli`** (Ubuntu, no VS Code): steps 2, 3 (binary only), 6–10, 14.
- **`extension`** (Ubuntu + xvfb, `needs: cli`): steps 1–5, 11–14 using the same
  cloned repo and binary via artifacts.

Ollama:

- Install with the official script.
- Pull `hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0` and `qwen2.5:3b`.
- Cache `~/.ollama/models` keyed by both model names; first run downloads ~4 GB,
  later runs restore in ~1 min.
- `timeout-minutes: 45` on the job; per-question timeout 180 s.

If Ollama or the models are unavailable, the job **fails** (it is an E2E job),
unlike the unit suite which skips. A separate `workflow_dispatch` input
`skip_model_jobs` can run only the deterministic index/extension parts.

### 3.5 Report and bugs

- `docs/e2e_report.md` (artifact, 14-day retention) with a table:
  repo, step, question, expected, got (truncated), attempts, seconds, pass/fail.
- Full answers in `e2e_answers/*.txt`.
- `$GITHUB_STEP_SUMMARY` gets the same table; failures use `::error file=…`.
- Optional `gh issue create` on nightly failure (requires a token and a label);
  recommended only after the flow is stable, to avoid issue noise.

## 4. Determinism and cost

| Risk | Mitigation |
|---|---|
| Small-model answer variance | questions verified manually; substring checks; one retry; full transcript in the artifact |
| Model download size | cache `~/.ollama/models`; first run ~4 GB |
| Index time (AIFinder 59 s, cypress 23 s locally) | 3-minute cap per repo; fail with the index log |
| Linux host test needs a display | `xvfb-run -a`; the existing Windows workflow stays for fake-binary tests |
| Extension install pollutes the runner | ephemeral runner; explicit uninstall step still tested |
| Agent cannot write (step f) | feature ingestion (option 1) or a separate write-tool change (option 3) |

## 5. Acceptance for this CI change

1. `workflow_dispatch` run on `main` passes end to end on both repos.
2. A deliberately wrong expected substring fails the job and the artifact names
   the question and the full answer (prove by a dry run with a mutated question
   set, not committed).
3. Install → list → uninstall → list leaves no `yozhni.teammate-vscode`.
4. The report is downloadable and the job summary is readable without it.
5. No secrets; only public repos; the agent remains read-only.

## 6. Decisions requested

1. Step f: feature **ingestion** now (option 1), or a separate write/edit tool
   change first (option 3)?
2. Nightly + manual, or also on PRs touching `vscode/`/agent code? (Recommend
   nightly + manual; PRs keep the fast fake-binary suite.)
3. Both repos in one matrix job, or one job per repo? (Recommend matrix per
   repo; failures are isolated.)
4. Report retention 14 days and no automatic issue creation initially?

## 7. Decisions (2026-12-03)

1. **Step f is feature ingestion (option 1).** There is no write/edit tool in
   the agent today, and none is planned in the roadmap: Phase 7 is multi-repo
   collections, Phase 8 is MCP polish, Phase 9 is test coverage. The CI appends
   a deterministic function, re-indexes, and asks where it is. This proves the
   index and agent see new code; it does **not** claim code generation. Adding
   write/edit tools remains a separate product change with permissions, diff
   review and rollback.
2. **Nightly + manual, not per-PR.** Model pulls and indexing dominate; PRs keep
   the fast fake-binary host suite. `schedule` is `0 3 * * *`; `workflow_dispatch`
   runs on demand.
3. **One matrix job per repo, running the whole flow.** The earlier draft split
   `cli` and `extension` into two jobs. The implemented workflow keeps one job
   per repo so the extension test reuses the exact index and binary that the
   questions used, with one Ollama setup. Failures stay isolated by
   `fail-fast: false`.
4. **14-day artifact retention, no automatic issues.** Failed questions are
   `::error` annotations and full answers under `answers/`; the artifact and job
   summary are the record. Automatic issue creation is deferred until the flow
   is stable.
5. **CodeLens is skipped for the Python repo.** The lens comes from VS Code's
   document-symbol provider; a bare VS Code install has no Python provider.
   Hover, activation, commands and the fresh-index diagnostic still run on
   AIFinder. The JavaScript repo checks the lens as well.
6. **The installed VSIX is exercised, not just the source tree.**
   `runRealTest.ts` runs once with `extensionDevelopmentPath: []` against the
   extension installed in an isolated `--extensions-dir`/`--user-data-dir`
   profile, then the script uninstalls it and asserts it is gone.

Local evidence and timings are recorded in `docs/e2e_ci_test.md`.
