#!/usr/bin/env node
// Day 5 smoke: real find_definition through ServerManager, parsed with the
// same helpers the hover provider uses. Prints cold and warm timings.
import { readFileSync } from "node:fs";
import { performance } from "node:perf_hooks";
import { textOf } from "../out/mcp/client.js";
import { ServerManager } from "../out/mcp/serverManager.js";
import { hoverMarkdown, parseDefinition, stripRoot } from "../out/util/hover.js";

const [binary, root, configPath, name = "Command"] = process.argv.slice(2);
if (!binary || !root) {
  console.error("usage: node hover-smoke.mjs <binary> <project> [config] [name]");
  process.exit(2);
}

const TIMEOUT_MS = 2000;
const WARM_TIMEOUT_MS = 180000;

async function timed(manager, symbol) {
  const started = performance.now();
  try {
    const result = await manager.callTool(
      "find_definition",
      { name: symbol },
      TIMEOUT_MS,
    );
    return { ms: performance.now() - started, text: textOf(result) };
  } catch (error) {
    return {
      ms: performance.now() - started,
      error: error instanceof Error ? error.message : String(error),
    };
  }
}

const manager = new ServerManager({
  binaryPath: binary,
  root,
  configPath: configPath || undefined,
  log: (line) => console.error(`[server] ${line}`),
});

try {
  await manager.start();
  const cold = await timed(manager, name);
  let warm = cold;
  if (cold.error) {
    // The embedding model was cold; give the provider budget a fair retry.
    await manager.callTool("find_definition", { name }, WARM_TIMEOUT_MS);
    warm = await timed(manager, name);
  } else {
    warm = await timed(manager, name);
  }

  const definition = warm.text ? parseDefinition(warm.text) : undefined;
  const report = {
    name,
    state: manager.currentState(),
    coldMs: Math.round(cold.ms),
    coldError: cold.error ?? null,
    warmMs: Math.round(warm.ms),
    warmError: warm.error ?? null,
    rawFirstLines: (warm.text ?? "").split("\n").slice(0, 4),
  };

  if (definition) {
    const lines = readFileSync(definition.path, "utf8").split(/\r?\n/);
    report.definition = definition;
    report.relativePath = stripRoot(definition.path, root);
    report.markdownHead = hoverMarkdown({
      name: definition.name,
      kind: definition.kind,
      relativePath: report.relativePath,
      startLine: definition.startLine,
      endLine: definition.endLine,
      lines,
      languageId: "go",
      maxLines: 20,
    })
      .split("\n")
      .slice(0, 8);
  }

  console.log(JSON.stringify(report, null, 2));
} finally {
  await manager.stop();
  console.log(`state after stop: ${manager.currentState()}`);
}
