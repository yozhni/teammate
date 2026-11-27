import assert from "node:assert/strict";
import type { ChildProcess } from "node:child_process";
import { EventEmitter } from "node:events";
import { test } from "node:test";
import { textOf } from "../mcp/client";
import {
  ServerManager,
  type ServerManagerOptions,
  type ServerState,
} from "../mcp/serverManager";

type Behavior = "ok" | "silent" | "ignore-sigterm";

class FakeChild extends EventEmitter {
  readonly stdout = Object.assign(new EventEmitter(), { setEncoding: () => undefined });
  readonly stderr = Object.assign(new EventEmitter(), { setEncoding: () => undefined });
  readonly stdin: { destroyed: boolean; write: (line: string) => void };
  readonly pid = 4242;
  readonly signals: Array<NodeJS.Signals | undefined> = [];
  readonly received: Array<Record<string, unknown>> = [];
  exitCode: number | null = null;
  killed = false;

  constructor(private readonly behavior: Behavior) {
    super();
    this.stdin = {
      destroyed: false,
      write: (line: string) => {
        const message = JSON.parse(line) as { id?: number; method?: string };
        this.received.push(message as Record<string, unknown>);
        this.respond(message);
      },
    };
  }

  kill(signal: NodeJS.Signals = "SIGTERM"): boolean {
    this.signals.push(signal);
    this.killed = true;
    if (this.behavior === "ignore-sigterm" && signal !== "SIGKILL") {
      return true;
    }
    this.exitCode = 1;
    this.emit("exit", 1, signal);
    return true;
  }

  private respond(message: { id?: number; method?: string }): void {
    if (this.behavior === "silent" || message.id === undefined) {
      return;
    }
    switch (message.method) {
      case "initialize":
        this.reply(message.id, { protocolVersion: "2025-06-18" });
        break;
      case "tools/list":
        this.reply(message.id, { tools: [{ name: "find_definition" }, { name: "search" }] });
        break;
      case "tools/call":
        this.reply(message.id, {
          content: [{ type: "text", text: "- Command [type] command.go:50-260" }],
        });
        break;
      default:
        break;
    }
  }

  private reply(id: number, result: unknown): void {
    this.stdout.emit("data", `${JSON.stringify({ jsonrpc: "2.0", id, result })}\n`);
  }
}

interface Harness {
  manager: ServerManager;
  children: FakeChild[];
  spawnCalls: Array<{ command: string; args: string[] }>;
  states: ServerState[];
}

function harness(behavior: Behavior, overrides: Partial<ServerManagerOptions> = {}): Harness {
  const children: FakeChild[] = [];
  const spawnCalls: Array<{ command: string; args: string[] }> = [];
  const states: ServerState[] = [];
  const manager = new ServerManager({
    binaryPath: "/opt/bin/teammate",
    root: "/repo",
    handshakeTimeoutMs: 100,
    stopTimeoutMs: 20,
    ...overrides,
    spawnChild: (command, args) => {
      spawnCalls.push({ command, args });
      const child = new FakeChild(behavior);
      children.push(child);
      return child as unknown as ChildProcess;
    },
  });
  manager.onStateChange((state) => states.push(state));
  return { manager, children, spawnCalls, states };
}

async function waitFor(predicate: () => boolean, timeoutMs = 1000): Promise<void> {
  const start = Date.now();
  while (!predicate()) {
    if (Date.now() - start > timeoutMs) {
      throw new Error("condition was not met in time");
    }
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
}

test("start spawns the documented argv and reaches ready", async () => {
  const { manager, children, spawnCalls, states } = harness("ok");
  await manager.start();

  assert.equal(manager.currentState(), "ready");
  assert.deepEqual(spawnCalls[0], {
    command: "/opt/bin/teammate",
    args: ["serve", "/repo", "--transport", "stdio"],
  });
  assert.deepEqual(states, ["starting", "ready"]);
  assert.equal(manager.tools().length, 2);

  const result = await manager.callTool("find_definition", { name: "Command" });
  assert.match(textOf(result), /command\.go:50-260/);

  await manager.stop();
  assert.equal(manager.currentState(), "stopped");
  assert.deepEqual(children[0].signals, ["SIGTERM"]);
});

test("a config path is passed through", async () => {
  const { manager, spawnCalls } = harness("ok", { configPath: "/repo/teammate.yaml" });
  await manager.start();
  assert.deepEqual(spawnCalls[0].args, [
    "serve",
    "/repo",
    "--transport",
    "stdio",
    "--config",
    "/repo/teammate.yaml",
  ]);
  await manager.stop();
});

test("a silent server times out and is killed", async () => {
  const { manager, children } = harness("silent", { handshakeTimeoutMs: 20 });
  await assert.rejects(manager.start(), /initialize timed out after 20 ms/);
  assert.equal(manager.currentState(), "failed");
  assert.deepEqual(children[0].signals, ["SIGTERM"]);
});

test("stop escalates to SIGKILL when SIGTERM is ignored", async () => {
  const { manager, children } = harness("ignore-sigterm", { stopTimeoutMs: 20 });
  await manager.start();
  await manager.stop();

  assert.deepEqual(children[0].signals, ["SIGTERM", "SIGKILL"]);
  assert.equal(manager.currentState(), "stopped");
});

test("an unexpected exit restarts once", async () => {
  const { manager, children, spawnCalls } = harness("ok");
  await manager.start();

  children[0].kill("SIGTERM");
  await waitFor(() => spawnCalls.length === 2 && manager.currentState() === "ready");

  assert.equal(children.length, 2);
  await manager.stop();
  assert.deepEqual(children[1].signals, ["SIGTERM"]);
});

test("a second unexpected exit fails without a third spawn", async () => {
  const { manager, children, spawnCalls } = harness("ok");
  await manager.start();

  children[0].kill("SIGTERM");
  await waitFor(() => children.length === 2 && manager.currentState() === "ready");

  children[1].kill("SIGTERM");
  await waitFor(() => manager.currentState() === "failed");

  assert.equal(spawnCalls.length, 2);
  await manager.stop();
});

test("callTool refuses while the server is not ready", async () => {
  const { manager } = harness("ok");
  await assert.rejects(manager.callTool("find_definition", { name: "Command" }), /server is stopped/);
});

test("stop is idempotent", async () => {
  const { manager } = harness("ok");
  await manager.start();
  await manager.stop();
  await manager.stop();
  assert.equal(manager.currentState(), "stopped");
});
