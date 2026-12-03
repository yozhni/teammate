import assert from "node:assert/strict";
import type { ChildProcess } from "node:child_process";
import { EventEmitter } from "node:events";
import { test } from "node:test";
import { IndexRunner, type CommandResult, type ExecOptions } from "../diagnostics/indexRunner";

/** A stand-in child process with piped stdout/stderr and a recorded kill(). */
class FakeChild extends EventEmitter {
  readonly stdout = new EventEmitter();
  readonly stderr = new EventEmitter();
  readonly signals: string[] = [];

  kill(signal?: string): boolean {
    this.signals.push(signal ?? "SIGTERM");
    return true;
  }
}

interface ExecCall {
  command: string;
  args: string[];
  options: ExecOptions;
}

function recordingExec(result: CommandResult): { calls: ExecCall[]; exec: (command: string, args: string[], options: ExecOptions) => Promise<CommandResult> } {
  const calls: ExecCall[] = [];
  return {
    calls,
    exec: async (command, args, options) => {
      calls.push({ command, args, options });
      return result;
    },
  };
}

const statusJSON = JSON.stringify({
  config: { path: "", model: "qwen2.5:3b" },
  index: {
    exists: true,
    index_path: "/work/.teammate/index",
    indexed_at: "2026-12-01T10:00:00Z",
    newest_source: "2026-12-01T11:00:00Z",
    source_files: 4,
    stale: true,
  },
});

test("check builds the status argv and parses the payload", async () => {
  const { calls, exec } = recordingExec({ stdout: statusJSON, stderr: "", code: 0 });
  const runner = new IndexRunner({
    binaryPath: "/bin/teammate",
    root: "/work",
    configPath: "/work/teammate.yaml",
    exec,
  });

  const freshness = await runner.check();

  assert.equal(freshness?.stale, true);
  assert.equal(freshness?.source_files, 4);
  assert.deepEqual(calls, [
    {
      command: "/bin/teammate",
      args: ["status", "/work", "--json", "--config", "/work/teammate.yaml"],
      options: { cwd: "/work", timeoutMs: 5000 },
    },
  ]);
});

test("check omits --config when none is configured", async () => {
  const { calls, exec } = recordingExec({ stdout: statusJSON, stderr: "", code: 0 });
  const runner = new IndexRunner({ binaryPath: "/bin/teammate", root: "/work", exec });

  await runner.check();

  assert.deepEqual(calls[0].args, ["status", "/work", "--json"]);
});

test("check returns undefined on a non-zero exit", async () => {
  const { exec } = recordingExec({ stdout: "", stderr: "boom", code: 2 });
  const runner = new IndexRunner({ binaryPath: "/bin/teammate", root: "/work", exec });

  assert.equal(await runner.check(), undefined);
});

test("check returns undefined when stdout is not a status payload", async () => {
  const { exec } = recordingExec({ stdout: "Index: not found", stderr: "", code: 0 });
  const runner = new IndexRunner({ binaryPath: "/bin/teammate", root: "/work", exec });

  assert.equal(await runner.check(), undefined);
});

test("index spawns, streams output and resolves on exit 0", async () => {
  let args: string[] = [];
  let options: { cwd: string } | undefined;
  const child = new FakeChild();
  const runner = new IndexRunner({
    binaryPath: "/bin/teammate",
    root: "/work",
    configPath: "/cfg.yaml",
    spawnChild: (command, childArgs, childOptions) => {
      assert.equal(command, "/bin/teammate");
      args = childArgs;
      options = childOptions;
      return child as unknown as ChildProcess;
    },
  });

  const lines: string[] = [];
  const running = runner.index((line) => lines.push(line));
  child.stdout.emit("data", Buffer.from("Found 12 source files.\n"));
  child.stderr.emit("data", Buffer.from("warning: skipped 1 file\n"));
  child.emit("exit", 0, null);
  await running;

  assert.deepEqual(args, ["index", "/work", "--config", "/cfg.yaml"]);
  assert.equal(options?.cwd, "/work");
  assert.deepEqual(lines, ["Found 12 source files.\n", "warning: skipped 1 file\n"]);
});

test("index rejects on a non-zero exit", async () => {
  const child = new FakeChild();
  const runner = new IndexRunner({
    binaryPath: "/bin/teammate",
    root: "/work",
    spawnChild: () => child as unknown as ChildProcess,
  });

  const running = runner.index(() => undefined);
  const rejected = assert.rejects(running, /code=3/);
  child.emit("exit", 3, null);
  await rejected;
});

test("cancel kills the child and rejects the pending run", async () => {
  const child = new FakeChild();
  const runner = new IndexRunner({
    binaryPath: "/bin/teammate",
    root: "/work",
    spawnChild: () => child as unknown as ChildProcess,
  });

  const running = runner.index(() => undefined);
  const rejected = assert.rejects(running, /cancelled/);
  runner.cancel();
  await rejected;

  assert.ok(child.signals.includes("SIGTERM"), `signals = ${child.signals.join(",")}`);
});

test("a second index run is refused while one is running", async () => {
  const child = new FakeChild();
  const runner = new IndexRunner({
    binaryPath: "/bin/teammate",
    root: "/work",
    spawnChild: () => child as unknown as ChildProcess,
  });

  const running = runner.index(() => undefined);
  await assert.rejects(runner.index(() => undefined), /already running/);
  child.emit("exit", 0, null);
  await running;
});
