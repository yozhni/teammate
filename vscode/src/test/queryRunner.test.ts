import assert from "node:assert/strict";
import type { ChildProcess, SpawnOptions } from "node:child_process";
import { EventEmitter } from "node:events";
import { test } from "node:test";
import { buildQueryArgs, QueryRunner, type QueryRunnerOptions } from "../chat/queryRunner";

type Behavior = "ok" | "ignore-sigterm";

class FakeChild extends EventEmitter {
  readonly stdout = Object.assign(new EventEmitter(), { setEncoding: () => undefined });
  readonly stderr = Object.assign(new EventEmitter(), { setEncoding: () => undefined });
  readonly signals: Array<NodeJS.Signals | undefined> = [];
  readonly pid = 5151;

  constructor(private readonly behavior: Behavior) {
    super();
  }

  kill(signal: NodeJS.Signals = "SIGTERM"): boolean {
    this.signals.push(signal);
    if (this.behavior === "ignore-sigterm" && signal !== "SIGKILL") {
      return true;
    }
    setImmediate(() => this.emit("close", null, signal));
    return true;
  }

  out(text: string): void {
    this.stdout.emit("data", text);
  }

  err(text: string): void {
    this.stderr.emit("data", text);
  }

  finish(code: number | null, signal: NodeJS.Signals | null = null): void {
    this.emit("close", code, signal);
  }

  fail(error: Error): void {
    this.emit("error", error);
  }
}

interface Harness {
  runner: QueryRunner;
  children: FakeChild[];
  spawnCalls: Array<{ command: string; args: string[]; options: SpawnOptions }>;
}

function harness(behavior: Behavior, overrides: Partial<QueryRunnerOptions> = {}): Harness {
  const children: FakeChild[] = [];
  const spawnCalls: Array<{ command: string; args: string[]; options: SpawnOptions }> = [];
  const runner = new QueryRunner({
    binaryPath: "/opt/bin/teammate",
    root: "/repo",
    session: "teammate-vscode",
    cancelGraceMs: 100,
    ...overrides,
    spawnChild: (command, args, options) => {
      spawnCalls.push({ command, args, options });
      const child = new FakeChild(behavior);
      children.push(child);
      return child as unknown as ChildProcess;
    },
  });
  return { runner, children, spawnCalls };
}

test("builds the documented argv with a flag terminator", () => {
  assert.deepEqual(buildQueryArgs("Which file defines ParseFlags?"), [
    "query",
    "--agent",
    "--session",
    "teammate-vscode",
    "--",
    "Which file defines ParseFlags?",
  ]);
  assert.deepEqual(buildQueryArgs("-leading dash", "/repo/teammate.yaml", "custom"), [
    "query",
    "--agent",
    "--config",
    "/repo/teammate.yaml",
    "--session",
    "custom",
    "--",
    "-leading dash",
  ]);
});

test("spawns with the workspace root and no shell", async () => {
  const { runner, spawnCalls, children } = harness("ok", { configPath: "/repo/teammate.yaml" });
  const promise = runner.run("Where is ParseFlags?");
  assert.deepEqual(spawnCalls[0], {
    command: "/opt/bin/teammate",
    args: [
      "query",
      "--agent",
      "--config",
      "/repo/teammate.yaml",
      "--session",
      "teammate-vscode",
      "--",
      "Where is ParseFlags?",
    ],
    options: {
      cwd: "/repo",
      stdio: ["ignore", "pipe", "pipe"],
      shell: false,
    },
  });
  children[0].finish(0);
  await promise;
});

test("collects the whole stdout as the answer", async () => {
  const { runner, children } = harness("ok");
  const chunks: string[] = [];
  const promise = runner.run("Where is ParseFlags?", { onChunk: (text) => chunks.push(text) });

  children[0].out("ParseFlags is defined in ");
  children[0].out("command.go:50.\n");
  children[0].finish(0);

  const result = await promise;
  assert.equal(result.answer, "ParseFlags is defined in command.go:50.\n");
  assert.deepEqual(chunks, ["ParseFlags is defined in ", "command.go:50.\n"]);
  assert.equal(result.code, 0);
  assert.equal(result.cancelled, false);
});

test("keeps stderr separate from the answer", async () => {
  const { runner, children } = harness("ok");
  const stderr: string[] = [];
  const promise = runner.run("Where is ParseFlags?", { onStderr: (text) => stderr.push(text) });

  children[0].err("Response:\nTokens used: 42\n");
  children[0].out("command.go\n");
  children[0].finish(0);

  const result = await promise;
  assert.equal(result.answer, "command.go\n");
  assert.equal(result.stderr, "Response:\nTokens used: 42\n");
  assert.deepEqual(stderr, ["Response:\nTokens used: 42\n"]);
});

test("reports a non-zero exit with its stderr", async () => {
  const { runner, children } = harness("ok");
  const promise = runner.run("Where is ParseFlags?");
  children[0].err("load index (run 'teammate index' first): missing\n");
  children[0].finish(1);

  const result = await promise;
  assert.equal(result.code, 1);
  assert.match(result.stderr, /load index/);
});

test("cancel sends SIGTERM and resolves as cancelled", async () => {
  const { runner, children } = harness("ok");
  const promise = runner.run("Where is ParseFlags?");
  runner.cancel();

  const result = await promise;
  assert.equal(result.cancelled, true);
  assert.deepEqual(children[0].signals, ["SIGTERM"]);
  assert.equal(runner.isRunning(), false);
});

test("cancel escalates to SIGKILL when SIGTERM is ignored", async () => {
  const { runner, children } = harness("ignore-sigterm", { cancelGraceMs: 20 });
  const promise = runner.run("Where is ParseFlags?");
  runner.cancel();

  const result = await promise;
  assert.equal(result.cancelled, true);
  assert.deepEqual(children[0].signals, ["SIGTERM", "SIGKILL"]);
});

test("refuses a second run while one is active", async () => {
  const { runner, children } = harness("ok");
  const first = runner.run("first");
  await assert.rejects(runner.run("second"), /a query is already running/);

  children[0].finish(0);
  await first;
  assert.equal(runner.isRunning(), false);
});

test("rejects a spawn error with a readable message", async () => {
  const { runner, children } = harness("ok");
  const promise = runner.run("Where is ParseFlags?");
  setImmediate(() => children[0].fail(new Error("spawn teammate ENOENT")));

  await assert.rejects(promise, /teammate could not start: spawn teammate ENOENT/);
  assert.equal(runner.isRunning(), false);
});

test("rejects a blank question without spawning", async () => {
  const { runner, spawnCalls } = harness("ok");
  await assert.rejects(runner.run("   "), /question is empty/);
  assert.equal(spawnCalls.length, 0);
});
