# Week 0, Day 1-2: AST Parsing Spike Results

## Target
- Parse a 500-line Go file
- Extract functions, types, imports
- Measure parse time (target: <10ms)

## Results

| Metric | Result | Target | Status |
|--------|--------|--------|--------|
| Parse time (8KB file) | 3.9ms | <10ms | ✓ |
| Parse time (small) | 80μs | <10ms | ✓ |
| Extract time | 8ns | - | ✓ |
| Memory per parse | 2.8MB | - | ✓ |

## What Works
- Pure Go (no CGO) - cross-compiles anywhere
- Functions: named functions + method names with receivers
- Types: struct/interface declarations with names
- Imports: detected (single block for now)
- Variables: var declarations

## What Needs Work
- Import extraction: split into individual imports
- Variable names: extract all names from var blocks
- Error recovery: handle malformed files gracefully

## Files
```
internal/parser/
├── treesitter.go    # Parser wrapper
├── chunker.go       # AST extraction
└── parser_test.go   # Benchmarks
```

## Run It
```bash
go build -o bin/spike ./cmd/spike/
./bin/spike <file.go>
```
