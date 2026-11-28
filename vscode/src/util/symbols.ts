/** Minimal position shape shared by VS Code's Position. */
export interface PositionLike {
  readonly line: number;
  readonly character: number;
}

/** Minimal range shape shared by VS Code's Range. */
export interface RangeLike {
  readonly start: PositionLike;
  readonly end: PositionLike;
}

/**
 * Structural subset of `vscode.DocumentSymbol` and `vscode.SymbolInformation`.
 * Keeping this module free of the `vscode` import lets the helpers run under
 * plain `node --test`.
 */
export interface RawSymbol {
  readonly name: string;
  readonly kind: number;
  readonly range?: RangeLike;
  readonly selectionRange?: RangeLike;
  readonly location?: { readonly range: RangeLike };
  readonly children?: readonly RawSymbol[];
}

/** One flattened symbol with the range needed to place a CodeLens. */
export interface SymbolEntry {
  readonly name: string;
  readonly kind: number;
  readonly range: RangeLike;
  readonly selectionRange: RangeLike;
}

// Numeric values mirror vscode.SymbolKind.
const CLASS = 4;
const METHOD = 5;
const CONSTRUCTOR = 8;
const ENUM = 9;
const INTERFACE = 10;
const FUNCTION = 11;
const STRUCT = 22;

// Variables, constants, fields, properties and enum members are deliberately
// excluded so locals get no lens.
const ASKABLE_KINDS: ReadonlySet<number> = new Set([
  CLASS,
  METHOD,
  CONSTRUCTOR,
  ENUM,
  INTERFACE,
  FUNCTION,
  STRUCT,
]);

/** Returns true when a symbol kind is a function or a type. */
export function isAskableKind(kind: number): boolean {
  return ASKABLE_KINDS.has(kind);
}

/**
 * Flattens the hierarchical `DocumentSymbol` form and the flat
 * `SymbolInformation` form into one list. Symbols without a range are skipped.
 */
export function flattenSymbols(symbols: readonly RawSymbol[]): SymbolEntry[] {
  const entries: SymbolEntry[] = [];
  const visit = (symbol: RawSymbol): void => {
    const range = symbol.range ?? symbol.location?.range;
    if (range) {
      entries.push({
        name: symbol.name,
        kind: symbol.kind,
        range,
        selectionRange: symbol.selectionRange ?? range,
      });
    }
    for (const child of symbol.children ?? []) {
      visit(child);
    }
  };
  for (const symbol of symbols) {
    visit(symbol);
  }
  return entries;
}

/** Builds the prompt used by the “Ask TeamMate” CodeLens. */
export function symbolPrompt(name: string, relativePath: string, line: number): string {
  return `Explain ${name} in ${relativePath}:${line}`;
}
