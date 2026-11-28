# Week 12 Day 4 — test record (interim, not the C19 delivery report)

Scope: the “Ask TeamMate” CodeLens on branch `week12`. Base commit `ddc5ae7`
(Day 3). No Go code changed.

## 0. Setup

| Item | Value |
|---|---|
| Base commit | `ddc5ae7` |
| Go build | unchanged; no Go diff |
| Binary | `$T` was cleaned after Day 3; not rebuilt because this change is TypeScript-only |
| Config / corpus | not needed for the unit checks; Day 5 owns the host test |

## 1. Before and after

**Before:** there was no CodeLens. A symbol could only be sent to chat by
opening the panel and typing the question.

**After:** `SymbolCodeLensProvider` asks the language's own
`vscode.executeDocumentSymbolProvider` for the document's symbols, flattens
both the hierarchical `DocumentSymbol` form and the flat `SymbolInformation`
form, keeps functions and types, and places one **“Ask TeamMate”** lens above
each one. The lens invokes `teammate.askSymbol(name, relativePath, line)`,
which opens the existing chat panel with:

```
Explain <symbol> in <relative path>:<line>
```

The provider does not hardcode Go, Python, JavaScript or TypeScript: it uses
whatever document-symbol provider the language extension registers. The only
filter is by `SymbolKind`.

Askable kinds: `Class`, `Method`, `Constructor`, `Enum`, `Interface`,
`Function`, `Struct`. Excluded: `Variable`, `Constant`, `Field`, `Property`,
`EnumMember`, and everything else, so locals get no lens.

## 2. Tests added

| File | Tests | Asserts |
|---|---|---|
| `src/test/symbols.test.ts` | 5 | `DocumentSymbol` tree flattening and `selectionRange`; flat `SymbolInformation` fallback to `location.range`; symbols without a range are skipped; only function/type kinds are askable; exact prefilled prompt |

Total suite: **46/46**, including Days 1–3.

## 3. Old and new tests

| Check | Command | Result |
|---|---|---|
| TypeScript compile | `npm run compile` | exit 0 |
| All unit tests | `npm test` | 46/46 pass, 540 ms |
| Go tree | no diff | Day 3 artifact record stands |
| Host test | not run | no `code` CLI; Day 5 owns `@vscode/test-electron` |

## 4. Acceptance

| Criterion | Result |
|---|---|
| Lens appears on Go/Python/JS/TS symbols | **not host-verified.** The provider delegates to the language's document-symbol provider and filters by kind; the flatten/filter logic is unit-tested. Actual rendering needs the Day 5 host test. |
| Opens a prefilled prompt | **partially verified.** `symbolPrompt` is unit-tested; `ChatPanel.showWithPrompt` is compile-checked and already handles a panel that is not ready. The webview insertion is not host-tested. |
| No lens on locals | **verified for variables/constants/fields/properties/enum members** by `isAskableKind`. Nested functions are still functions and keep a lens; this is deliberate. |

## 5. Full checks

- Clean compile.
- 46 unit tests pass.
- No Go code touched, so no Go gate or agent batch applies.
- CodeLens rendering, command wiring and webview insertion remain
  compile-checked only. This is the same host-test limitation carried from
  Days 1–3 and is owned by Day 5.

## 6. Measurement

**Agent batches: not applicable.** No prompt, tool or Go code changed. The
measured surface is symbol flattening, kind filtering and prompt construction,
covered by the five new tests.

## 7. Comparison with the previous commit

`ddc5ae7` → working tree: additive TypeScript only (`src/providers/codeLens.ts`,
`src/util/symbols.ts`, one test file, `extension.ts` wiring). No Go question
path changed, so no agent regression is possible; Fisher is not applicable.

## 8. Decision and artifacts

- **Day 4 implementation ready for review.**
- Uncommitted on `week12`; not pushed.
- Day 5 must prove the actual lens in a real VS Code window for Go, Python,
  JavaScript and TypeScript, and prove the prefilled prompt reaches the panel.
- Limitation carried forward: provider glue and webview insertion are not
  exercised by `node --test`.

## 9. Report retention

Not applicable: Day 4 checkpoint, not a delivered change report.
