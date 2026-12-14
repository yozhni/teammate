import assert from "node:assert/strict";
import type { ChildProcess, SpawnOptions } from "node:child_process";
import { EventEmitter } from "node:events";
import test from "node:test";
import { buildFeatureArgs, FeatureRunner, type FeatureRunnerOptions } from "../feature/runner";

type Behavior = "ok" | "ignore-sigterm";

class FakeStdin extends EventEmitter {
  readonly written: string[] = [];
  destroyed = false;

  setDefaultEncoding(): this {
    return this;
  }

  write(chunk: string): boolean {
    this.written.push(chunk);
    return true;
  }
}

class FakeChild extends EventEmitter {
  readonly stdout = Object.assign(new EventEmitter(), { setEncoding: () => undefined });
  readonly stderr = Object.assign(new EventEmitter(), { setEncoding: () => undefined });
  readonly stdin = new FakeStdin();
  readonly signals: Array<NodeJS.Signals | undefined> = [];
  readonly pid = 6262;
  exitCode: number | null = null;
  signalCode: NodeJS.Signals | null = null;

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
    this.exitCode = code;
    this.signalCode = signal;
    this.emit("close", code, signal);
  }
}

interface Harness {
  runner: FeatureRunner;
  children: FakeChild[];
  spawnCalls: Array<{ command: string; args: string[]; options: SpawnOptions }>;
}

function harness(behavior: Behavior = "ok", overrides: Partial<FeatureRunnerOptions> = {}): Harness {
  const children: FakeChild[] = [];
  const spawnCalls: Array<{ command: string; args: string[]; options: SpawnOptions }> = [];
  const runner = new FeatureRunner({
    binaryPath: "/opt/bin/teammate",
    root: "/repo",
    cancelGraceMs: 10,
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

test("buildFeatureArgs passes the requirement after a flag terminator", () => {
  assert.deepEqual(buildFeatureArgs("Add Sub"), [
    "feature",
    "--json",
    "--allow-edits",
    "--",
    "Add Sub",
  ]);
  assert.deepEqual(buildFeatureArgs("-leading dash", "/repo/teammate.yaml"), [
    "feature",
    "--json",
    "--allow-edits",
    "--config",
    "/repo/teammate.yaml",
    "--",
    "-leading dash",
  ]);
});

test("streams events, forwards the approval and captures the report", async () => {
  const { runner, children, spawnCalls } = harness();
  const events: string[] = [];
  const approvals: Array<{ id: string; tests: string[] }> = [];
  const reports: Array<{ status?: string; error?: string }> = [];

  const run = runner.run("Add Sub", {
    onEvent: (event) => events.push(event.type),
    onApprovalRequest: (request) =>
      approvals.push({ id: request.id, tests: (request.plan.tests ?? []).map((t) => t.path) }),
    onReport: (report, error) => reports.push({ status: report?.status, error }),
  });

  const child = children[0];
  assert.equal(spawnCalls[0].options.stdio?.toString(), ["pipe", "pipe", "pipe"].toString());

  // Split one record across chunks to exercise the line buffer.
  child.out('{"type":"plan","data":{"summary":"add Sub"}}\n{"type":"approval_');
  child.out('request","id":"abc","summary":"s","plan":{"requirement":"add Sub","summary":"add Sub",');
  child.out('"tests":[{"path":"calc/sub_test.go","name":"sub"}]}}\n');

  assert.deepEqual(events, ["plan"]);
  assert.deepEqual(approvals, [{ id: "abc", tests: ["calc/sub_test.go"] }]);
  assert.equal(runner.pendingApprovals(), 1);

  assert.equal(runner.respond("abc", true), true);
  assert.equal(runner.respond("abc", true), false, "a repeated answer must not be written");
  assert.deepEqual(child.stdin.written, ['{"type":"approval","id":"abc","approve":true}\n']);
  assert.equal(runner.pendingApprovals(), 0);

  child.out('{"type":"report","report":{"status":"green"}}\n');
  child.finish(0);

  const result = await run;
  assert.equal(result.code, 0);
  assert.equal(result.error, undefined);
  assert.equal(result.report?.status, "green");
  assert.deepEqual(reports, [{ status: "green", error: undefined }]);
  assert.equal(runner.isRunning(), false);
});

test("a report error is surfaced even on exit 0", async () => {
  const { runner, children } = harness();
  const run = runner.run("Add Sub");
  const child = children[0];
  child.out('{"type":"report","report":{"status":"red"},"error":"auto-test red"}\n');
  child.finish(0);
  const result = await run;
  assert.equal(result.error, "auto-test red");
  assert.equal(result.report?.status, "red");
});

test("no report and a non-zero exit falls back to stderr", async () => {
  const { runner, children } = harness();
  const run = runner.run("Add Sub");
  const child = children[0];
  child.err("error: draft plan: model reply is not valid JSON\n");
  child.finish(1);
  const result = await run;
  assert.equal(result.report, undefined);
  assert.match(result.error ?? "", /draft plan/);
});

test("an unparseable line is reported and the run continues", async () => {
  const { runner, children } = harness();
  const lines: string[] = [];
  const run = runner.run("Add Sub", { onStderr: (text) => lines.push(text.trim()) });
  const child = children[0];
  child.out("not json\n");
  child.out('{"type":"report","report":{"status":"green"}}\n');
  child.finish(0);
  const result = await run;
  assert.equal(result.error, undefined);
  assert.equal(lines.length, 1);
  assert.match(lines[0], /unparseable NDJSON record/);
});

test("an answer for an unknown approval id is refused", () => {
  const { runner, children } = harness();
  void runner.run("Add Sub");
  assert.equal(runner.respond("nope", true), false);
  assert.deepEqual(children[0].stdin.written, []);
});

test("requires a non-blank requirement and one run at a time", async () => {
  const { runner, children } = harness();
  await assert.rejects(runner.run("   "), /requirement is empty/);
  const run = runner.run("Add Sub");
  await assert.rejects(runner.run("Another"), /already active/);
  children[0].finish(0);
  await run;
});

test("cancel escalates to SIGKILL when SIGTERM is ignored", async () => {
  const { runner, children } = harness("ignore-sigterm");
  const run = runner.run("Add Sub");
  const child = children[0];
  runner.cancel();
  assert.deepEqual(child.signals, ["SIGTERM"]);
  await new Promise((resolve) => setTimeout(resolve, 40));
  assert.deepEqual(child.signals, ["SIGTERM", "SIGKILL"]);
  child.finish(null, "SIGKILL");
  const result = await run;
  assert.equal(result.cancelled, true);
});
