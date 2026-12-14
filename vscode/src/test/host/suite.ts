import * as assert from "node:assert/strict";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import * as path from "node:path";
import * as vscode from "vscode";
import { HOST_CHECKS } from "./suiteResult";

const MARKER_DIR = ".teammate-test";
const TIMEOUT_MS = 15000;
const POLL_INTERVAL_MS = 200;
const COMMANDS = ["teammate.openChat", "teammate.askSymbol", "teammate.indexNow", "teammate.runFeature"];

interface Marker {
  pid: number;
  initialized: boolean;
}

/**
 * The host suite: activation, command registration, the fake MCP handshake,
 * the TypeScript CodeLens and the hover path through `find_definition`.
 */
export async function run(): Promise<void> {
  const folder = vscode.workspace.workspaceFolders?.[0];
  assert.ok(folder, "the host test needs one workspace folder");
  const root = folder.uri.fsPath;

  const extension = vscode.extensions.getExtension("yozhni.teammate-vscode");
  assert.ok(extension, "extension yozhni.teammate-vscode is not available");
  await extension.activate();

  const registered = await vscode.commands.getCommands(true);
  for (const id of COMMANDS) {
    assert.ok(registered.includes(id), `${id} is not registered`);
  }

  const marker = await waitForMarker(root);
  assert.equal(marker.initialized, true, "the fake server did not finish the handshake");

  const sample = vscode.Uri.file(path.join(root, "sample.ts"));
  const document = await vscode.workspace.openTextDocument(sample);
  const character = document.lineAt(0).text.indexOf("greet");
  assert.ok(character >= 0, "sample.ts line 1 has no greet symbol");

  const lens = await waitFor(async () => {
    const lenses = await vscode.commands.executeCommand<vscode.CodeLens[]>(
      "vscode.executeCodeLensProvider",
      sample,
    );
    return (lenses ?? []).find(
      (entry) =>
        entry.command?.title === "Ask TeamMate" &&
        entry.command.command === "teammate.askSymbol",
    );
  });
  assert.ok(lens, "no Ask TeamMate CodeLens on sample.ts");
  assert.deepEqual(lens.command?.arguments, ["greet", "sample.ts", 1]);

  const position = new vscode.Position(0, character);
  const hover = await waitFor(async () => {
    const hovers = await vscode.commands.executeCommand<vscode.Hover[]>(
      "vscode.executeHoverProvider",
      sample,
      position,
    );
    return (hovers ?? []).find((entry) =>
      entry.contents.some((content) => markdownOf(content).includes("sample.ts:1-3")),
    );
  });
  assert.ok(hover, "no TeamMate hover for greet");

  const hoverText = hover.contents.map(markdownOf).join("\n");
  assert.match(hoverText, /\*\*greet\*\* — function/);
  assert.match(hoverText, /export function greet/);

  const callsBefore = countToolCalls(root);
  assert.ok(callsBefore > 0, "the hover did not reach find_definition");
  const repeated = await vscode.commands.executeCommand<vscode.Hover[]>(
    "vscode.executeHoverProvider",
    sample,
    position,
  );
  assert.ok(
    (repeated ?? []).some((entry) =>
      entry.contents.some((content) => markdownOf(content).includes("sample.ts:1-3")),
    ),
    "the cached hover is missing on the second request",
  );
  assert.equal(countToolCalls(root), callsBefore, "the cached hover made another tool call");

  const missingCharacter = document.lineAt(0).text.indexOf("name");
  assert.ok(missingCharacter >= 0, "sample.ts line 1 has no name parameter");
  const fallback = await vscode.commands.executeCommand<vscode.Hover[]>(
    "vscode.executeHoverProvider",
    sample,
    new vscode.Position(0, missingCharacter),
  );
  assert.ok(
    (fallback ?? []).every((entry) =>
      entry.contents.every((content) => !markdownOf(content).includes("sample.ts:1-3")),
    ),
    "a missing definition still produced a TeamMate hover",
  );

  const rootUri = vscode.Uri.file(root);
  const staleDiagnostic = await waitFor(async () => {
    return vscode.languages
      .getDiagnostics(rootUri)
      .find((entry) => entry.source === "teammate-index");
  });
  assert.ok(staleDiagnostic, "no teammate-index diagnostic for a stale payload");
  assert.match(staleDiagnostic.message, /older than the source tree/);

  await vscode.commands.executeCommand("teammate.indexNow");
  const cleared = await waitFor(async () => {
    const remaining = vscode.languages
      .getDiagnostics(rootUri)
      .some((entry) => entry.source === "teammate-index");
    return remaining ? undefined : true;
  });
  assert.equal(cleared, true, "the teammate-index diagnostic did not clear after indexNow");
  assert.ok(
    existsSync(path.join(root, MARKER_DIR, "indexed")),
    "teammate.indexNow did not run the fake teammate index command",
  );

  writeFileSync(
    path.join(root, MARKER_DIR, "suite-passed.json"),
    `${JSON.stringify({ checks: HOST_CHECKS })}\n`,
  );
  console.log(
    "host suite passed: activation, commands, handshake, CodeLens, hover, cache, fallback, diagnostics, indexNow",
  );
}

/** Waits for the fake server marker, written after `notifications/initialized`. */
async function waitForMarker(root: string): Promise<Marker> {
  const markerPath = path.join(root, MARKER_DIR, "fake-started.json");
  const marker = await waitFor(async () => {
    try {
      return JSON.parse(readFileSync(markerPath, "utf8")) as Marker;
    } catch (error) {
      if (isMissingFile(error) || error instanceof SyntaxError) {
        return undefined;
      }
      throw error;
    }
  });
  assert.ok(marker, `the fake server marker ${markerPath} never appeared`);
  return marker;
}

/** Retries `probe` until it returns a value or the timeout expires. */
async function waitFor<T>(probe: () => Promise<T | undefined>): Promise<T | undefined> {
  const deadline = Date.now() + TIMEOUT_MS;
  let last: T | undefined;
  while (Date.now() < deadline) {
    last = await probe();
    if (last !== undefined) {
      return last;
    }
    await new Promise((resolve) => setTimeout(resolve, POLL_INTERVAL_MS));
  }
  return last;
}

/** Counts `tools/call` lines in the fake server log. */
function countToolCalls(root: string): number {
  const logPath = path.join(root, MARKER_DIR, "fake.log");
  let log: string;
  try {
    log = readFileSync(logPath, "utf8");
  } catch (error) {
    if (isMissingFile(error)) {
      return 0;
    }
    throw error;
  }
  return log.split("\n").filter((line) => line === "tools/call").length;
}

function markdownOf(
  content: vscode.MarkdownString | vscode.MarkedString,
): string {
  if (typeof content === "string") {
    return content;
  }
  return content.value;
}

function isMissingFile(error: unknown): boolean {
  return error instanceof Error && "code" in error && error.code === "ENOENT";
}
