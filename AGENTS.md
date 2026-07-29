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
