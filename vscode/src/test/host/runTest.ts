import * as assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { runTests } from "@vscode/test-electron";
import { missingChecks, parseSuiteResult } from "./suiteResult";

const EXTENSION_ROOT = path.resolve(__dirname, "../../..");
const FIXTURES = path.join(EXTENSION_ROOT, "test-fixtures");
const FAKE_SERVER_DIR = path.join(FIXTURES, "fake-teammate");
const MARKER_DIR = ".teammate-test";
const STOP_TIMEOUT_MS = 5000;

/**
 * Runs the extension inside a real VS Code instance against a fake MCP server.
 * Copies the fixture workspace to a temp directory so the repository stays
 * clean, then checks that the extension stopped the server on exit.
 */
async function main(): Promise<void> {
  const workspace = mkdtempSync(path.join(tmpdir(), "teammate-host-"));
  const binDir = mkdtempSync(path.join(tmpdir(), "teammate-host-bin-"));
  try {
    cpSync(path.join(FIXTURES, "workspace"), workspace, { recursive: true });

    const fake = buildFakeServer(binDir);
    const settingsDir = path.join(workspace, ".vscode");
    mkdirSync(settingsDir, { recursive: true });
    writeFileSync(
      path.join(settingsDir, "settings.json"),
      `${JSON.stringify({ "teammate.binaryPath": fake }, null, 2)}\n`,
    );

    const stateDir = path.join(workspace, MARKER_DIR);
    mkdirSync(stateDir, { recursive: true });
    const now = Date.now();
    writeFileSync(
      path.join(stateDir, "status.json"),
      `${JSON.stringify(
        {
          config: { path: "", model: "fake" },
          index: {
            exists: true,
            index_path: path.join(workspace, ".teammate", "index"),
            indexed_at: new Date(now - 3600_000).toISOString(),
            newest_source: new Date(now).toISOString(),
            source_files: 1,
            stale: true,
          },
        },
        null,
        2,
      )}\n`,
    );

    await runTests({
      extensionDevelopmentPath: EXTENSION_ROOT,
      extensionTestsPath: path.resolve(__dirname, "suite.js"),
      launchArgs: [workspace],
    });

    const checks = readSuiteResult(
      path.join(workspace, MARKER_DIR, "suite-passed.json"),
    );
    const missing = missingChecks(checks);
    assert.deepEqual(missing, [], `the host suite did not report: ${missing.join(", ")}`);
    console.log(`host suite passed: ${checks.join(", ")}`);

    await assertServerStopped(path.join(workspace, MARKER_DIR, "fake-started.json"));
    console.log("host test passed");
  } finally {
    rmSync(binDir, { recursive: true, force: true });
    rmSync(workspace, { recursive: true, force: true });
  }
}

/**
 * Builds the Go fake server so one native executable serves every platform.
 * The suffix comes from `go env GOEXE`, not a platform branch, so Windows gets
 * `fake-teammate.exe` without a shebang, a shell or a chmod.
 */
function buildFakeServer(binDir: string): string {
  try {
    const suffix = execFileSync("go", ["env", "GOEXE"], {
      cwd: FAKE_SERVER_DIR,
      encoding: "utf8",
    }).trim();
    const target = path.join(binDir, `fake-teammate${suffix}`);
    execFileSync("go", ["build", "-o", target, "."], {
      cwd: FAKE_SERVER_DIR,
      stdio: "inherit",
    });
    return target;
  } catch (error) {
    const reason = error instanceof Error ? error.message : String(error);
    throw new Error(
      `cannot build the fake MCP server with Go: ${reason}\n` +
        "The host test needs Go 1.26 or newer on PATH.",
    );
  }
}

/** Reads the suite completion record; a missing file means it did not finish. */
function readSuiteResult(resultPath: string): string[] {
  let raw: string;
  try {
    raw = readFileSync(resultPath, "utf8");
  } catch (error) {
    if (isMissingFile(error)) {
      throw new Error(
        `the host suite wrote no result at ${resultPath}; it did not run to completion`,
      );
    }
    throw error;
  }
  return parseSuiteResult(raw);
}

/** Fails when the fake server outlived the extension host. */
async function assertServerStopped(markerPath: string): Promise<void> {
  const pid = readPid(markerPath);
  assert.ok(pid !== undefined, `the fake server marker ${markerPath} is missing`);
  if (await waitForExit(pid, STOP_TIMEOUT_MS)) {
    return;
  }
  try {
    process.kill(pid, "SIGKILL");
  } catch (error) {
    if (!isMissingProcess(error)) {
      throw error;
    }
  }
  throw new Error(`fake teammate server ${pid} was still running after the host test`);
}

/** Reads the fake server pid; a missing marker means it never started. */
function readPid(markerPath: string): number | undefined {
  let raw: string;
  try {
    raw = readFileSync(markerPath, "utf8");
  } catch (error) {
    if (isMissingFile(error)) {
      return undefined;
    }
    throw error;
  }
  const parsed = JSON.parse(raw) as { pid?: unknown };
  assert.equal(typeof parsed.pid, "number", `${markerPath} has no pid`);
  return parsed.pid as number;
}

/** Polls `kill(pid, 0)` until the process is gone or the timeout expires. */
async function waitForExit(pid: number, timeoutMs: number): Promise<boolean> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (!isRunning(pid)) {
      return true;
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  return !isRunning(pid);
}

function isRunning(pid: number): boolean {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    if (isMissingProcess(error)) {
      return false;
    }
    throw error;
  }
}

function isMissingProcess(error: unknown): boolean {
  return error instanceof Error && "code" in error && error.code === "ESRCH";
}

function isMissingFile(error: unknown): boolean {
  return error instanceof Error && "code" in error && error.code === "ENOENT";
}

void main().catch((error: unknown) => {
  console.error(error);
  process.exitCode = 1;
});
