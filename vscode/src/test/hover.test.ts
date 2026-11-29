import assert from "node:assert/strict";
import { test } from "node:test";
import {
  hoverCacheKey,
  hoverMarkdown,
  isInsideRoot,
  parseDefinition,
  snippet,
  stripRoot,
} from "../util/hover";

test("parses the graph definition format", () => {
  const text = [
    "Graph definitions:",
    "- Command [type] /repo/internal/cli/command.go:50-260",
    "1. /repo/internal/cli/command.go:50-260 [type] Command (score: 0.1234)",
  ].join("\n");

  assert.deepEqual(parseDefinition(text), {
    name: "Command",
    kind: "type",
    path: "/repo/internal/cli/command.go",
    startLine: 50,
    endLine: 260,
  });
});

test("parses the numbered search-result format", () => {
  const text = [
    "Code search results:",
    "1. /repo/internal/cli/command.go:1867-1889 [function] ParseFlags (score: 0.9876)",
  ].join("\n");

  assert.deepEqual(parseDefinition(text), {
    name: "ParseFlags",
    kind: "function",
    path: "/repo/internal/cli/command.go",
    startLine: 1867,
    endLine: 1889,
  });
});

test("returns undefined when the tool found no definition", () => {
  assert.equal(parseDefinition("No definitions found."), undefined);
  assert.equal(parseDefinition(""), undefined);
});

test("strips the project root and leaves siblings alone", () => {
  assert.equal(stripRoot("/repo/internal/cli/command.go", "/repo"), "internal/cli/command.go");
  assert.equal(stripRoot("/repo2/internal/cli/command.go", "/repo"), "/repo2/internal/cli/command.go");
  assert.equal(stripRoot("internal/cli/command.go", "/repo"), "internal/cli/command.go");
});

test("checks workspace containment without matching a sibling prefix", () => {
  assert.equal(isInsideRoot("/repo/internal/cli/command.go", "/repo"), true);
  assert.equal(isInsideRoot("/repo", "/repo"), true);
  assert.equal(isInsideRoot("/repo2/internal/cli/command.go", "/repo"), false);
  assert.equal(isInsideRoot("/elsewhere/command.go", ""), false);
});

test("caps the snippet at twenty lines and the end of the file", () => {
  const lines = Array.from({ length: 40 }, (_, index) => `line ${index + 1}`);
  assert.equal(snippet(lines, 1, 40).length, 20);
  assert.equal(snippet(lines, 35, 40).length, 6);
  assert.deepEqual(snippet(lines, 2, 2), ["line 2"]);
  assert.deepEqual(snippet(lines, 100, 120), []);
});

test("builds Markdown with the relative location and fenced source", () => {
  const markdown = hoverMarkdown({
    name: "greet",
    kind: "function",
    relativePath: "sample.ts",
    startLine: 1,
    endLine: 3,
    lines: ["export function greet(): string {", "  return \"hi\";", "}"],
    languageId: "typescript",
  });

  assert.equal(
    markdown,
    [
      "**greet** — function",
      "sample.ts:1-3",
      "```typescript",
      "export function greet(): string {",
      "  return \"hi\";",
      "}",
      "```",
    ].join("\n"),
  );
});

test("returns empty Markdown when the range is outside the file", () => {
  assert.equal(
    hoverMarkdown({
      name: "missing",
      kind: "function",
      relativePath: "sample.ts",
      startLine: 40,
      endLine: 44,
      lines: ["one"],
      languageId: "typescript",
    }),
    "",
  );
});

test("cache keys separate document versions and symbols", () => {
  const first = hoverCacheKey("file:///repo/a.go", 1, "Command");
  const second = hoverCacheKey("file:///repo/a.go", 2, "Command");
  const third = hoverCacheKey("file:///repo/a.go", 1, "ParseFlags");

  assert.notEqual(first, second);
  assert.notEqual(first, third);
  assert.equal(first, hoverCacheKey("file:///repo/a.go", 1, "Command"));
});
