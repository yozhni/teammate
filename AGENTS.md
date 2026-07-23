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
