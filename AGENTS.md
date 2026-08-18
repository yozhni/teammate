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

- Never start immediate fixes — always plan changes first, then ask for review, then implement if allowed
- Do not comfort the user — be fair and honest when something is wrong
- Do not guess — find proof for problem first in code (tests, logs, output) before claiming a fix
- **Always validate before changing** — measure impact, check existing behavior, prove the change is needed. Never assume a change is "minor" without evidence.

## Pre-commit Checks

Before committing, run:
```bash
make commit-check
```

Or install the git hook (already installed):
```bash
cp .githooks/pre-commit .git/hooks/pre-commit
chmod +x .git/hooks/pre-commit
```

Checks run automatically on `git commit`:
1. `go vet ./...` — compilation errors
2. `go build -o /dev/null ./cmd/teammate` — buildable
3. `golangci-lint run` — lint, SOLID, Go conventions
4. `go test -count=1 ./...` — tests pass (full mode)
5. `make bench` — parser benchmarks run without error

The hook source is tracked at `.githooks/pre-commit`; keep it in sync with the installed `.git/hooks/pre-commit`.

Lint config: `.golangci.yml`
