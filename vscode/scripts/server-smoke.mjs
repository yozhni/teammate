#!/usr/bin/env node
// Day 2 smoke: start the server through ServerManager, list tools, call
// find_definition, stop, and report the final state.
import { textOf } from "../out/mcp/client.js";
import { ServerManager } from "../out/mcp/serverManager.js";

const [binary, root, configPath] = process.argv.slice(2);
if (!binary || !root) {
  console.error("usage: node server-smoke.mjs <binary> <project> [config]");
  process.exit(2);
}

const manager = new ServerManager({
  binaryPath: binary,
  root,
  configPath: configPath || undefined,
  log: (line) => console.error(`[server] ${line}`),
});

try {
  await manager.start();
  const tools = manager.tools();
  const result = await manager.callTool("find_definition", { name: "Command" }, 180000);
  const firstDefinition = textOf(result)
    .split("\n")
    .find((line) => line.startsWith("- Command "));

  console.log(
    JSON.stringify(
      {
        state: manager.currentState(),
        toolCount: tools.length,
        hasFindDefinition: tools.some((tool) => tool.name === "find_definition"),
        firstDefinition,
      },
      null,
      2,
    ),
  );
} finally {
  await manager.stop();
  console.log(`state after stop: ${manager.currentState()}`);
}
