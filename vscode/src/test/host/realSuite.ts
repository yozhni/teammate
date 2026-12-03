import * as assert from "node:assert/strict";
import { mkdirSync, writeFileSync } from "node:fs";
import * as path from "node:path";
import * as vscode from "vscode";

const COMMANDS = ["teammate.openChat", "teammate.askSymbol", "teammate.indexNow"];
const TIMEOUT_MS = 30000;
const POLL_INTERVAL_MS = 250;
const DIAGNOSTIC_SETTLE_MS = 3000;

interface RealCase {
  file: string;
  symbol: string;
  expect: string;
  lens: [string, string, number] | null;
}

interface RealResult {
  ok: boolean;
  checks: string[];
  failure?: string;
  case: RealCase;
}

/**
 * The real-repository host suite. It opens a clone of a public repository,
 * activates the extension with the real `teammate` binary, and checks the
 * CodeLens, hover definition and fresh-index diagnostic on one symbol.
 */
export async function run(): Promise<void> {
  const testCase = readCase();
  const resultPath = process.env.TM_RESULT || path.join(process.cwd(), "host-result.json");
  const checks: string[] = [];
  try {
    const folder = vscode.workspace.workspaceFolders?.[0];
    assert.ok(folder, "the host test needs one workspace folder");
    const root = folder.uri.fsPath;

    const extension = vscode.extensions.getExtension("yozhni.teammate-vscode");
    assert.ok(extension, "extension yozhni.teammate-vscode is not available");
    await extension.activate();
    checks.push("activation");

    const registered = await vscode.commands.getCommands(true);
    for (const id of COMMANDS) {
      assert.ok(registered.includes(id), `${id} is not registered`);
    }
    checks.push("commands");

    const uri = vscode.Uri.file(path.join(root, testCase.file));
    const document = await vscode.workspace.openTextDocument(uri);
    const position = findSymbol(document, testCase.symbol);

    if (testCase.lens) {
      const lens = await waitFor(async () => {
        const lenses = await vscode.commands.executeCommand<vscode.CodeLens[]>(
          "vscode.executeCodeLensProvider",
          uri,
        );
        return (lenses ?? []).find(
          (entry) =>
            entry.command?.command === "teammate.askSymbol" &&
            JSON.stringify(entry.command.arguments) === JSON.stringify(testCase.lens),
        );
      });
      if (!lens) {
        const lenses = await vscode.commands.executeCommand<vscode.CodeLens[]>(
          "vscode.executeCodeLensProvider",
          uri,
        );
        const seen = (lenses ?? [])
          .filter((entry) => entry.command?.command === "teammate.askSymbol")
          .map((entry) => entry.command?.arguments);
        assert.fail(
          `no Ask TeamMate CodeLens ${JSON.stringify(testCase.lens)} on ${testCase.file}; ` +
            `saw ${JSON.stringify(seen)}`,
        );
      }
      checks.push("codelens");
    }

    const hover = await waitFor(async () => {
      const hovers = await vscode.commands.executeCommand<vscode.Hover[]>(
        "vscode.executeHoverProvider",
        uri,
        position,
      );
      return (hovers ?? []).find((entry) =>
        entry.contents.some((content) => markdownOf(content).includes(testCase.expect)),
      );
    });
    assert.ok(
      hover,
      `no hover containing ${testCase.expect} for ${testCase.symbol} in ${testCase.file}`,
    );
    checks.push("hover");

    await new Promise((resolve) => setTimeout(resolve, DIAGNOSTIC_SETTLE_MS));
    const diagnostic = vscode.languages
      .getDiagnostics(vscode.Uri.file(root))
      .find((entry) => entry.source === "teammate-index");
    assert.equal(
      diagnostic,
      undefined,
      `a fresh index still produced a teammate-index diagnostic: ${diagnostic?.message}`,
    );
    checks.push("fresh-index");

    writeResult(resultPath, { ok: true, checks, case: testCase });
    console.log(`real host suite passed: ${checks.join(", ")}`);
  } catch (error) {
    const failure = error instanceof Error ? error.message : String(error);
    writeResult(resultPath, { ok: false, checks, failure, case: testCase });
    throw error;
  }
}

/** Reads the test case from the environment; the CI driver sets all values. */
function readCase(): RealCase {
  const file = required("TM_FILE");
  const symbol = required("TM_SYMBOL");
  const expect = required("TM_EXPECT");
  const lensRaw = process.env.TM_LENS ?? "";
  if (lensRaw === "" || lensRaw === "skip") {
    // Languages without a document-symbol provider (for example Python in a
    // bare VS Code install) cannot show the CodeLens; hover still applies.
    return { file, symbol, expect, lens: null };
  }
  let lens: unknown;
  try {
    lens = JSON.parse(lensRaw);
  } catch (error) {
    throw new Error(`TM_LENS is not valid JSON: ${String(error)}`);
  }
  if (
    !Array.isArray(lens) ||
    lens.length !== 3 ||
    typeof lens[0] !== "string" ||
    typeof lens[1] !== "string" ||
    typeof lens[2] !== "number"
  ) {
    throw new Error("TM_LENS must be [symbol, relativePath, line]");
  }
  return { file, symbol, expect, lens: lens as [string, string, number] };
}

/** Returns the position of the first occurrence of the symbol on a line. */
function findSymbol(document: vscode.TextDocument, symbol: string): vscode.Position {
  for (let line = 0; line < document.lineCount; line += 1) {
    const character = document.lineAt(line).text.indexOf(symbol);
    if (character >= 0) {
      return new vscode.Position(line, character);
    }
  }
  throw new Error(`${symbol} does not occur in ${document.uri.fsPath}`);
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

function markdownOf(content: vscode.MarkdownString | vscode.MarkedString): string {
  if (typeof content === "string") {
    return content;
  }
  return content.value;
}

function required(name: string): string {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is required`);
  }
  return value;
}

function writeResult(target: string, result: RealResult): void {
  mkdirSync(path.dirname(target), { recursive: true });
  writeFileSync(target, `${JSON.stringify(result, null, 2)}\n`);
}
