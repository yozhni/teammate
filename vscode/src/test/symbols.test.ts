import assert from "node:assert/strict";
import { test } from "node:test";
import {
  flattenSymbols,
  isAskableKind,
  symbolPrompt,
  type RangeLike,
  type RawSymbol,
} from "../util/symbols";

function range(startLine: number, endLine: number): RangeLike {
  return {
    start: { line: startLine, character: 0 },
    end: { line: endLine, character: 0 },
  };
}

test("flattens DocumentSymbol trees and keeps selection ranges", () => {
  const symbols: RawSymbol[] = [
    {
      name: "Command",
      kind: 22,
      range: range(10, 40),
      selectionRange: range(10, 10),
      children: [
        { name: "Execute", kind: 5, range: range(15, 20), selectionRange: range(15, 15) },
        { name: "local", kind: 12, range: range(18, 18), selectionRange: range(18, 18) },
      ],
    },
  ];

  const entries = flattenSymbols(symbols);
  assert.deepEqual(
    entries.map((entry) => entry.name),
    ["Command", "Execute", "local"],
  );
  assert.equal(entries[1].selectionRange.start.line, 15);
  assert.equal(entries[0].range.end.line, 40);
});

test("accepts flat SymbolInformation and falls back to its location range", () => {
  const symbols: RawSymbol[] = [
    { name: "ParseFlags", kind: 11, location: { range: range(1867, 1889) } },
  ];

  const [entry] = flattenSymbols(symbols);
  assert.equal(entry.name, "ParseFlags");
  assert.equal(entry.selectionRange, entry.range);
});

test("skips symbols without a range", () => {
  assert.deepEqual(flattenSymbols([{ name: "broken", kind: 11 }]), []);
});

test("only functions and types are askable", () => {
  for (const kind of [4, 5, 8, 9, 10, 11, 22]) {
    assert.equal(isAskableKind(kind), true, `kind ${kind} should be askable`);
  }
  for (const kind of [6, 7, 12, 13, 21]) {
    assert.equal(isAskableKind(kind), false, `kind ${kind} should be skipped`);
  }
});

test("builds the prefilled prompt", () => {
  assert.equal(
    symbolPrompt("ParseFlags", "command.go", 1867),
    "Explain ParseFlags in command.go:1867",
  );
});
