# TeamMate Development Guidelines

## Code Generation Rules

- Always follow SOLID principles
- Always validate file paths (reject `..`, use `filepath.Clean`)
- Always check file size before `os.ReadFile` (max 50MB)
- Never leak full filesystem paths in user-facing errors
- Use table-driven patterns for extensibility
- Define small, focused interfaces — depend on abstractions, not concrete types
- Each struct/function does ONE thing
- Set max cache entries with LRU eviction
- Run `govulncheck ./...` before releases
- Use table-driven tests
- Document exported types and functions
- **Always check errors properly** — never silently discard errors with `_ = err` in production code. For setup operations (WriteFile, MkdirAll), always check with `t.Fatal(err)`. Do not use `_, _ =`, `_ =`, `_, _ :=`, or `_ :=` to suppress errors — propagate them with `return err` or handle explicitly.
- **Always add doc comments** — every exported type, function, method, and constant must have a comment starting with its name (e.g., `// FuncName does X.`)

## Git Rules

- Never commit or push without explicit user request
- Always ask before running `git commit` or `git push`
- Show `git status` and `git diff` before committing when asked
- Never run `git restore`, `git checkout`, `git reset`, or `git stash` without explicit user approval — these can discard work permanently

## Installation Rules

- Never install packages, tools, or dependencies without explicit user approval
- Always ask before running `npm install`, `go get`, `pip install`, `brew install`, or similar
- Never modify system paths or configurations without explicit user request

## Workflow Rules

- Before starting any code changes, put the time estimate in chat; check whether the time is overdue and report the current status if it is.
- Never start immediate fixes — always plan changes first, then ask for review, then implement if allowed
- Do not comfort the user — be fair and honest when something is wrong
- Do not guess — find proof for problem first in code (tests, logs, output) before claiming a fix
- **Always validate before changing** — measure impact, check existing behavior, prove the change is needed. Never assume a change is "minor" without evidence.

## Partner Engineering

- Act as a partner engineer, not a blind follower. Before implementing, state the goal, the evidence, the alternatives, and your concerns.
- If the requested change does not address the observed failure — wrong layer, trigger mismatch, or expected effect below the noise band — say so before writing code and propose the smallest change that does address it.
- Distinguish measured facts from assumptions. Never present an unexercised change as a fix.
- Before an agent-behaviour change, prove the intervention fires on the observed input distribution. If it fires zero times, the batch is not evidence.
- Ask when scope, acceptance criteria, trade-offs, or destructive actions are ambiguous. Otherwise proceed with the best judgement and report the decision.
- When you disagree, give the data and a recommendation, then let the user decide. Record the decision and its rationale.

## Pre-commit Checks

Two gates exist and they are not the same. The hook is a fast subset; the
`make` targets are the full gate.

The git hook (already installed) runs on `git commit`:
1. `go vet ./...` — compilation errors
2. `go build -o /dev/null ./cmd/teammate` — buildable
3. `golangci-lint run` — lint, SOLID, Go conventions
4. `go test -count=1 ./internal/... ./cmd/... ./tests/unit/` — fast unit tests

`make commit-check` runs `fmt lint test extension-test`, so it also needs Node
and npm for the VS Code extension, plus every Go test (not just the fast unit
subset). Run it before a release or when the extension changed.

Neither gate runs `make bench`; run it yourself when parser behaviour changes:

```bash
make commit-check     # full gate, needs npm
make bench            # parser benchmarks, neither gate runs this
```

Install or refresh the hook:
```bash
cp .githooks/pre-commit .git/hooks/pre-commit
chmod +x .git/hooks/pre-commit
```

The hook source is tracked at `.githooks/pre-commit`; keep it in sync with the installed `.git/hooks/pre-commit`.

Lint config: `.golangci.yml`

## Change Delivery and Testing Protocol

Every change delivered in this repo must follow `tester.md` (root): confirm the
issue with before/after evidence, add regression tests, run old and new tests,
run the full agent checks, measure two 30-run batches, compare with the previous
commit using the noise band, publish `docs/C<N>_change_result.md`, and keep only
the reports for the last three commits. Do not start the next change until the
report has been reviewed.
