# AST Parser Benchmark Results

## Test Projects
| Project | Stars | Language | Files Tested |
|---------|-------|----------|--------------|
| cobra | 44k | Go | 18 |
| gin | 88k | Go | 70 |
| pocketbase | 59k | Go | 200+ |

## Parse Time Distribution

| File Size | Avg Parse Time | Target | Status |
|-----------|---------------|--------|--------|
| <5KB | 0.5ms | <10ms | ✓ |
| 5-10KB | 1.2ms | <10ms | ✓ |
| 10-20KB | 2.8ms | <10ms | ✓ |
| 20-40KB | 5.5ms | <10ms | ✓ |
| 40-60KB | 9.8ms | <10ms | ✓ |
| >60KB | 12ms | <10ms | ~ |

## Outliers
- `pocketbase/apis/realtime.go` (27KB): 198ms — complex SSE/WebSocket code with deep nesting

## Key Findings
1. **95% of files parse in <5ms** — well under target
2. **Scaling is roughly linear** with file size
3. **Only 1 outlier** in 200+ files tested
4. **Memory usage**: ~2.8MB per parse (stable)

## Recommendation
The parser meets the <10ms target for typical Go files (<50KB). For production use, add a warning for files that exceed 10ms.

## Commands
```bash
# Run benchmarks
make bench

# Run specific parser benchmarks
go test -bench=BenchmarkParse -benchmem ./internal/parser/...
```

---

## 2026-11-22 — post-C17 tree (parser)

**Context:** recorded while adding benchmark checks to `tester.md`. Working tree
at `e8d731f` (main checkout, uncommitted Week 11.7 hardening), which is behind
`origin/main` = `3596c9f`. No parser code was changed for this run.

| Field | Value |
|---|---|
| Date | 2026-11-22 |
| Commit | `e8d731f` + uncommitted Week 11.7 changes |
| Command | `make bench` |
| Benchmark set | `internal/parser`, `-count=6 -benchmem` |
| Baseline | `benchmarks/baseline.txt`, sha256 `20f3f6bf1348eeddaed4774bf6e49b435f0cd93862592dd161ed7d765069bc92` |
| Comparison | `benchstat` available (not “comparison unavailable”) |
| Threshold | `BENCH_THRESHOLD=10` % |

**Time (`sec/op`) vs baseline:**

| Benchmark | Baseline | Current | Delta |
|---|---|---|---|
| ParseSmall-8 | 122.7 µs | 134.5 µs | **+9.62 %** (p = 0.015) |
| ParseMedium-8 | 2.815 ms | 2.909 ms | +3.32 % (p = 0.026) |
| ParseLarge-8 | 4.529 ms | 4.645 ms | ~ (p = 0.065) |
| ExtractChunks-8 | 7.836 µs | 7.725 µs | −1.42 % (p = 0.002) |
| ExtractReferences-8 | 197.7 µs | 190.5 µs | −3.62 % (p = 0.002) |
| ParsePython-8 | 5.071 ms | 5.201 ms | +2.58 % (p = 0.002) |
| ParseJavaScript-8 | 3.247 ms | 3.411 ms | +5.07 % (p = 0.002) |
| ParseTypeScript-8 | 2.849 ms | 2.928 ms | +2.78 % (p = 0.002) |
| **geomean** | **762.0 µs** | **781.4 µs** | **+2.54 %** |

**Memory and allocations:** geomean `B/op` +0.13 %, `allocs/op` +0.26 %; no
benchmark above +1.2 %.

**Decision:** no regression blocks delivery. `ParseSmall-8` (+9.62 %) is the
worst case and sits just under the 10 % threshold, so the next parser-touching
change must compare against this entry before claiming “no regression”. `make
bench` is not part of `make commit-check`; it was run explicitly per
`tester.md` §3.1.

---

## 2026-11-23 — C14 tree (parser smoke check, invalid)

**Context:** C14 was a rejected, uncommitted change confined to
`internal/index` (`hybrid.go`, `hybrid_test.go`). No parser file changed; this
entry is a smoke check, not a parser regression claim. It is recorded because
`tester.md` §3.1 requires the run and a `BENCHMARK.md` entry.

| Field | Value |
|---|---|
| Date | 2026-11-23 |
| Commit | `3596c9f` + C14 working-tree change (`internal/index` only) |
| Command | `make bench` (run twice) |
| Benchmark set | `internal/parser`, `-count=6 -benchmem` |
| Baseline | `benchmarks/baseline.txt`, sha256 `20f3f6bf…` |
| Threshold | `BENCH_THRESHOLD=10` % |
| Host state | loadavg 8.27 (run 1), 13.13 (run 2); Chrome helper 100–116 % CPU, `mediaanalysisd` ~36 % |
| Verdict | **invalid — host-loaded; no conclusion** |

**Time (`sec/op`) vs baseline:**

| Benchmark | Baseline | Run 1 | Run 2 |
|---|---|---|---|
| ParseSmall-8 | 122.7 µs | 141.7 µs (+15.45 %) | 143.1 µs (+16.61 %) |
| ParseMedium-8 | 2.815 ms | 3.013 ms (+7.04 %) | 4.557 ms (+61.88 %, ±147 %) |
| ParseLarge-8 | 4.529 ms | 5.262 ms (+16.19 %, ±68 %) | 7.156 ms (+58.01 %, ±173 %) |
| ExtractChunks-8 | 7.836 µs | 8.339 µs (~) | 8.633 µs (+10.17 %) |
| ExtractReferences-8 | 197.7 µs | 212.3 µs (~) | 236.7 µs (+19.74 %) |
| ParsePython-8 | 5.071 ms | 5.758 ms (+13.55 %) | 6.068 ms (+19.67 %) |
| ParseJavaScript-8 | 3.247 ms | 3.621 ms (+11.54 %) | 4.420 ms (+36.15 %, ±117 %) |
| ParseTypeScript-8 | 2.849 ms | 2.974 ms (+4.41 %) | 3.692 ms (+29.60 %) |
| **geomean** | **762.0 µs** | **839.5 µs (+10.16 %)** | **992.9 µs (+30.30 %)** |

**Memory:** the `B/op` deltas in the first run were small (no benchmark above
+0.2 %); memory results were not used for a decision because both timing runs
are invalid.

**Why invalid:** the two runs of the same untouched parser differ by 20
percentage points in geomean, and run 2's confidence intervals reach ±173 %.
The previous entry (`2026-11-22`, same baseline) measured **+2.54 %**. The spread
is host load, not code: a background Chrome renderer held ~100 % of a core and
`mediaanalysisd`/`diskimagesiod` were active during both runs. A clean rerun on
an idle host is required before this tree can be compared with the 2026-11-22
entry. No regression decision is made here.

## 2026-11-24 — C18 tree (parser smoke check)

**Context:** measured for the C18 `find_definition` agent change. Working tree
is `a70db8a` + C18 (uncommitted, `c18` worktree). No parser code was touched;
this run is a smoke check per `tester.md` §3.1.

| Field | Value |
|---|---|
| Date | 2026-11-24 |
| Commit | `a70db8a` + uncommitted C18 changes |
| Command | `make bench` |
| Benchmark set | `internal/parser`, `-count=6 -benchmem` |
| Baseline | `benchmarks/baseline.txt`, sha256 `20f3f6bf1348eeddaed4774bf6e49b435f0cd93862592dd161ed7d765069bc92` |
| Comparison | `benchstat` available |
| Threshold | `BENCH_THRESHOLD=10` % |

**Time (`sec/op`) vs baseline:**

| Benchmark | Baseline | Current | Delta |
|---|---|---|---|
| ParseSmall-8 | 122.7µ ± 8 % | 127.4µ ± 2 % | ~ (p=0.065) |
| ParseMedium-8 | 2.815m ± 5 % | 2.864m ± 21 % | +1.74 % |
| ParseLarge-8 | 4.529m ± 5 % | 4.578m ± 5 % | +1.08 % |
| ExtractChunks-8 | 7.836µ ± 2 % | 7.620µ ± 0 % | −2.76 % |
| ExtractReferences-8 | 197.7µ ± 1 % | 194.1µ ± 1 % | −1.83 % |
| ParsePython-8 | 5.071m ± 0 % | 5.127m ± 0 % | +1.11 % |
| ParseJavaScript-8 | 3.247m ± 3 % | 3.375m ± 1 % | +3.96 % |
| ParseTypeScript-8 | 2.849m ± 2 % | 2.902m ± 11 % | +1.87 % |
| **geomean** | **762.0µ** | **770.4µ** | **+1.10 %** |

Memory: **+0.03 %** geomean `B/op`, **0 %** allocs/op. An earlier run of the
same tree gave **+0.16 %** time. Both are inside the 10 % threshold; the
difference between them is host noise, not code. No regression decision is
made from the parser numbers for an agent-only change.
