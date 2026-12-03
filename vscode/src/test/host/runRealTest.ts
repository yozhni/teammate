import * as assert from "node:assert/strict";
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import * as path from "node:path";
import { downloadAndUnzipVSCode, runTests } from "@vscode/test-electron";

const EXTENSION_ROOT = path.resolve(__dirname, "../../..");

interface RealResult {
  ok: boolean;
  checks: string[];
  failure?: string;
}

/**
 * Runs the real-repository host suite against `TM_ROOT`. Writes the extension
 * settings for the supplied binary and config, then fails when the suite did
 * not report every check.
 */
async function main(): Promise<void> {
  const root = required("TM_ROOT");
  const binary = required("TM_BINARY");
  const resultPath = required("TM_RESULT");
  writeSettings(root, binary, process.env.TM_CONFIG);

  if (process.env.TM_INSTALLED === "1") {
    await runInstalled(root);
  } else {
    await runTests({
      extensionDevelopmentPath: EXTENSION_ROOT,
      extensionTestsPath: path.resolve(__dirname, "realSuite.js"),
      launchArgs: [
        root,
        "--disable-gpu",
        "--no-sandbox",
        "--disable-workspace-trust",
      ],
    });
  }

  const result = JSON.parse(readFileSync(resultPath, "utf8")) as RealResult;
  assert.equal(result.ok, true, result.failure || "the real host suite failed");
  assert.ok(result.checks.includes("hover"), "the real host suite did not check hover");
  const lens = process.env.TM_LENS ?? "";
  if (lens !== "" && lens !== "skip") {
    assert.ok(
      result.checks.includes("codelens"),
      "the real host suite did not check the CodeLens",
    );
  }
  assert.ok(
    result.checks.includes("fresh-index"),
    "the real host suite did not check the fresh-index diagnostic",
  );
  console.log(`real host test passed: ${result.checks.join(", ")}`);
}

/**
 * Runs the suite against the installed extension instead of a development
 * path. This is the proof that the packaged VSIX, not the source tree, works.
 */
async function runInstalled(root: string): Promise<void> {
  const extensionsDir = required("TM_EXTENSIONS_DIR");
  const userDataDir = required("TM_USER_DATA_DIR");
  const installed = readdirSync(extensionsDir).find((name) =>
    name.startsWith("yozhni.teammate-vscode-"),
  );
  assert.ok(
    installed,
    `the VSIX did not install into ${extensionsDir}: ${readdirSync(extensionsDir).join(", ")}`,
  );
  const vscodeExecutablePath = await downloadAndUnzipVSCode();
  await runTests({
    vscodeExecutablePath,
    // Load the packaged extension folder, i.e. the bytes the VSIX installed.
    extensionDevelopmentPath: path.join(extensionsDir, installed),
    extensionTestsPath: path.resolve(__dirname, "realSuite.js"),
    launchArgs: [
      "--extensions-dir",
      extensionsDir,
      "--user-data-dir",
      userDataDir,
      root,
      "--disable-gpu",
      "--no-sandbox",
      "--disable-workspace-trust",
    ],
  });
}

/** Writes workspace settings so the extension uses the supplied binary. */
function writeSettings(root: string, binary: string, configPath: string | undefined): void {
  const settingsDir = path.join(root, ".vscode");
  mkdirSync(settingsDir, { recursive: true });
  const settings: Record<string, string> = { "teammate.binaryPath": binary };
  if (configPath) {
    settings["teammate.configPath"] = configPath;
  }
  writeFileSync(
    path.join(settingsDir, "settings.json"),
    `${JSON.stringify(settings, null, 2)}\n`,
  );
}

function required(name: string): string {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is required`);
  }
  return value;
}

void main().catch((error: unknown) => {
  console.error(error);
  process.exitCode = 1;
});
