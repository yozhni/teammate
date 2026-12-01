# Week 11.7 recovery result — hardening kept, recent work preserved

Status: **recovered on branch `week11.7-hardening`**, based on `origin/main`
(`72054d1`). The uncommitted tree in the `main` checkout (last touched
2026-11-14 … 2026-11-25) was preserved verbatim and merged forward without
reverting any of the 21 commits between `e8d731f` and `72054d1`.

## 1. Why this change

The `main` checkout was still at `e8d731f`, 21 commits behind `origin/main`,
with 39 uncommitted entries:

- 23 modified + 1 deleted tracked file (23 of 24 matched no commit anywhere);
- 32 untracked files in 15 status entries (`docs/` collapses to one).

`git pull --ff-only` aborted because those changes would be overwritten. This
change recovers the unique work onto current `origin/main` instead of discarding
it or replaying the stale base.

## 2. Preservation (nothing was discarded)

| Artifact | Location |
|---|---|
| Verbatim snapshot commit | branch `wip/full-snapshot-2026-12-01` (`c742604`), parent `e8d731f` |
| Tarball of tracked diff + all untracked files | `$T/teammate-wip-backup-2026-12-01` |
| Snapshot verification | 0 blob mismatches against the working tree |

The snapshot holds **every** file, including the excluded agent draft, so no
last-3-weeks change is lost.

## 3. What was recovered

- Size caps: config 1 MB, backup manifest 50 MB, prompt templates 1 MB.
- Joined close errors via `closeInto` in `internal/index` and `internal/llm`;
  `removeTempIndex` warns on cleanup failure; lock probing.
- `filepath.Base` in user-facing errors (no full-path leaks).
- Startup stage trace (`TEAMMATE_DEBUG`), `agent_model` config and its routing.
- `teamMate.md` Document Map + Agent Hardening Track sections, corrected to
  2026-12-01 status.
- `BENCHMARK.md` 2026-11-22 entry; `SPIKE_RESULTS.md` moved to
  `docs/archive/SPIKE_RESULTS.md`.
- 30 untracked helpers/tests/reports, including the `C12`–`C18` reports and the
  `closeinto`/size-limit/idle-reader tests.

## 4. What was not merged, and why

| Path | Reason |
|---|---|
| `internal/agent/{agent,tools,trace,toolcall_test,trace_test}.go` | Local snapshot from 2026-11-16, older than `e8d731f` (2026-11-18). It reverts six delivered commits (`e8d731f`, `fe21fdd`, `2315cb8`, `7ae1a5d`, `3596c9f`, `1bd5e86`), deleting `argdecode.go`, `find_definition`, and five test files (2,273 deletions). |
| `internal/agent/project_root_test.go` | 226 lines smaller than the `origin/main` version. |
| `tester.md` | Older than `origin/main`; lacks the `3a/3b` hardcoding/SOLID sections and Week 12 benchmark rows. |

The only agent-local idea without a committed counterpart is
`maxFormatRetries`/`formatReminder`. It re-prompts **every** call-less reply,
while C12 measured that 35 of 39 call-less endings were correct prose answers.
If wanted, port it narrowly onto `origin/main`'s loop as its own measured change
(two 30-run batches, not 15).

## 5. Verification

| Check | Result |
|---|---|
| `gofmt -s` | clean |
| `go build ./...` | pass |
| `go vet ./...` | pass |
| `golangci-lint run` | 0 issues |
| `go test ./... -count=1` | all 20 packages pass (`make commit-check` exit 0) |
| `make bench` (recovery) | geomean **−0.19 %** vs baseline |
| `make bench` (`origin/main`) | geomean **−0.55 %** vs baseline |

The first benchmark run reported +12.02 % immediately after the 5-minute test
gate. A re-run after the machine settled returned −0.19 %, and an `origin/main`
run on the same machine returned −0.55 %. The parser source is byte-identical to
`origin/main` (`git diff origin/main -- internal/parser` is empty), so the first
number was environmental, not a regression.

## 6. Merge notes

3-way conflicts were mechanical:

- `cmd/teammate/query.go`: keep `timer.mark("router")`.
- `internal/router/router.go`: keep `agentClient`; drop the duplicate
  `SetProjectRoot` method because `origin/main` already had it.
- `teamMate.md`: keep the local Document Map / Agent Hardening sections, restore
  `origin/main`'s deferred session-history block, update status to merged.

No `internal/agent`, `tester.md`, `vscode`, `.github`, or `AGENTS.md` changes are
part of this branch; `git diff origin/main` for those paths is empty.

## 7. CI matrix finding

The first PR run passed the default job but failed `test (ollama_sdk)`:
`idle_reader_test.go` and `closeinto_test.go` referenced `idleTimeoutReader`
and `ollamaClient`, which exist only under `//go:build !ollama_sdk`. This is a
real portability gap the local non-SDK run could not see.

Fixed in `95934be`:

- added `//go:build !ollama_sdk` to `internal/llm/idle_reader_test.go`;
- moved `TestOllama_CloseErrorReported` into the tagged
  `internal/llm/closeinto_ollama_test.go`, keeping the common `closeInto` and
  OpenAI-compatible tests available in both builds.

`go list -tags ollama_sdk` confirms the custom-only files are excluded. The
second PR run passed both `test` (49 s) and `test (ollama_sdk)` (1 m 28 s).
