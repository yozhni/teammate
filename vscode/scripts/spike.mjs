#!/usr/bin/env node
// Day 1 spike: speak newline-delimited JSON-RPC to `teammate serve --transport
// stdio`, list the tools, and resolve Command through find_definition.
import { spawn } from "node:child_process";
import { writeFileSync } from "node:fs";
import { createInterface } from "node:readline";

const [binary, project, configPath, outputPath] = process.argv.slice(2);
if (!binary || !project) {
  console.error("usage: node spike.mjs <binary> <project> [config] [transcript]");
  process.exit(2);
}

const args = ["serve", project, "--transport", "stdio"];
if (configPath) {
  args.push("--config", configPath);
}

const child = spawn(binary, args, { stdio: ["pipe", "pipe", "pipe"] });
const pending = new Map();
let nextId = 1;
let stderr = "";
const frames = [];

createInterface({ input: child.stdout }).on("line", (line) => {
  const trimmed = line.trim();
  if (!trimmed) {
    return;
  }
  let message;
  try {
    message = JSON.parse(trimmed);
  } catch {
    frames.push({ unparsed: trimmed });
    return;
  }
  frames.push(message);
  if (message.id !== undefined && pending.has(message.id)) {
    const { resolve, timer } = pending.get(message.id);
    pending.delete(message.id);
    clearTimeout(timer);
    resolve(message);
  }
});

child.stderr.on("data", (chunk) => {
  stderr += chunk.toString();
});

function request(method, params, timeoutMs = 30000) {
  const id = nextId++;
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      pending.delete(id);
      reject(new Error(`${method} timed out after ${timeoutMs} ms`));
    }, timeoutMs);
    pending.set(id, { resolve, timer });
    child.stdin.write(`${JSON.stringify({ jsonrpc: "2.0", id, method, params })}\n`);
  });
}

function notify(method, params) {
  child.stdin.write(`${JSON.stringify({ jsonrpc: "2.0", method, params })}\n`);
}

function save(exitCode) {
  if (!outputPath) {
    return;
  }
  writeFileSync(
    outputPath,
    JSON.stringify({ frames, stderrTail: stderr.split("\n").slice(-20).join("\n"), exitCode }, null, 2),
  );
}

try {
  const init = await request("initialize", {
    protocolVersion: "2025-06-18",
    capabilities: {},
    clientInfo: { name: "teammate-spike", version: "0.1.0" },
  });
  notify("notifications/initialized", {});

  const listed = await request("tools/list", {});
  const tools = listed.result?.tools ?? [];
  const names = tools.map((tool) => tool.name);

  const call = await request(
    "tools/call",
    { name: "find_definition", arguments: { name: "Command" } },
    180000,
  );
  const text = (call.result?.content ?? []).find((part) => part.type === "text")?.text ?? "";

  console.log(
    JSON.stringify(
      {
        protocolVersion: init.result?.protocolVersion,
        toolCount: names.length,
        hasFindDefinition: names.includes("find_definition"),
        firstLines: text.split("\n").slice(0, 3),
      },
      null,
      2,
    ),
  );
} catch (error) {
  console.error(`spike failed: ${error instanceof Error ? error.message : String(error)}`);
  save(null);
  child.kill("SIGTERM");
  process.exit(1);
}

child.stdin.end();
child.kill("SIGTERM");
const exitCode = await new Promise((resolve) => {
  const timer = setTimeout(() => {
    child.kill("SIGKILL");
    resolve("killed");
  }, 5000);
  child.on("exit", (code) => {
    clearTimeout(timer);
    resolve(code);
  });
});
save(exitCode);
console.log(`server exit code: ${String(exitCode)} (SIGTERM exits 1 by design)`);
