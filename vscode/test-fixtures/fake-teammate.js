#!/usr/bin/env node
"use strict";

// Minimal fake `teammate serve --transport stdio` for the VS Code host test.
// It speaks newline-delimited JSON-RPC and answers only what the extension
// needs: initialize, tools/list and find_definition.

const fs = require("node:fs");
const path = require("node:path");

const root = process.argv[3] || process.cwd();
const stateDir = path.join(root, ".teammate-test");
const markerPath = path.join(stateDir, "fake-started.json");
const logPath = path.join(stateDir, "fake.log");

function record(line) {
  try {
    fs.mkdirSync(stateDir, { recursive: true });
    fs.appendFileSync(logPath, `${line}\n`);
  } catch (error) {
    process.stderr.write(`fake-teammate: cannot write log: ${error.message}\n`);
  }
}

function writeMarker() {
  try {
    fs.mkdirSync(stateDir, { recursive: true });
    fs.writeFileSync(
      markerPath,
      JSON.stringify({ pid: process.pid, root, initialized: true }),
    );
  } catch (error) {
    process.stderr.write(`fake-teammate: cannot write marker: ${error.message}\n`);
  }
}

function send(message) {
  process.stdout.write(`${JSON.stringify(message)}\n`);
}

function handle(line) {
  let message;
  try {
    message = JSON.parse(line);
  } catch (error) {
    process.stderr.write(`fake-teammate: ignoring non-JSON line: ${error.message}\n`);
    return;
  }

  record(message.method ?? "response");
  switch (message.method) {
    case "initialize":
      send({
        jsonrpc: "2.0",
        id: message.id,
        result: {
          protocolVersion: "2025-06-18",
          capabilities: { tools: {} },
          serverInfo: { name: "fake-teammate", version: "0.0.0" },
        },
      });
      return;
    case "notifications/initialized":
      writeMarker();
      return;
    case "tools/list":
      send({
        jsonrpc: "2.0",
        id: message.id,
        result: {
          tools: [
            {
              name: "find_definition",
              description: "Find where a function, type, or variable is defined",
              inputSchema: {
                type: "object",
                properties: { name: { type: "string" } },
                required: ["name"],
              },
            },
          ],
        },
      });
      return;
    case "tools/call": {
      const name = message.params?.arguments?.name ?? "";
      const text =
        name === "greet"
          ? `Graph definitions:\n- ${name} [function] ${path.join(root, "sample.ts")}:1-3\n`
          : "No definitions found.";
      send({
        jsonrpc: "2.0",
        id: message.id,
        result: { content: [{ type: "text", text }] },
      });
      return;
    }
    default:
      if (message.id !== undefined) {
        send({ jsonrpc: "2.0", id: message.id, result: {} });
      }
  }
}

let buffer = "";
process.stdin.setEncoding("utf8");
process.stdin.on("data", (chunk) => {
  buffer += chunk;
  let index = buffer.indexOf("\n");
  while (index >= 0) {
    const line = buffer.slice(0, index).trim();
    buffer = buffer.slice(index + 1);
    if (line !== "") {
      handle(line);
    }
    index = buffer.indexOf("\n");
  }
});
process.stdin.on("end", () => process.exit(0));
process.on("SIGTERM", () => process.exit(0));
process.on("SIGINT", () => process.exit(0));
