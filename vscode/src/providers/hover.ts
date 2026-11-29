import * as vscode from "vscode";
import { textOf } from "../mcp/client";
import type { ServerManager } from "../mcp/serverManager";
import {
  hoverCacheKey,
  hoverMarkdown,
  isInsideRoot,
  parseDefinition,
  stripRoot,
} from "../util/hover";

const HOVER_TIMEOUT_MS = 2000;
const MAX_CACHE_ENTRIES = 100;
const MAX_SNIPPET_LINES = 20;

/**
 * Shows the indexed definition of the word under the cursor. The symbol comes
 * from the document's own word range, so no language grammar is hardcoded.
 * Every failure — server not ready, timeout, no definition — returns
 * `undefined` and lets the built-in hover run.
 */
export class SymbolHoverProvider implements vscode.HoverProvider {
  private readonly cache = new Map<string, string>();
  private readonly inFlight = new Map<string, Promise<string | undefined>>();
  private readonly versions = new Map<string, number>();

  constructor(
    private readonly manager: () => ServerManager | undefined,
    private readonly root: string,
    private readonly log: (line: string) => void = () => undefined,
  ) {}

  /** Resolves the definition for the word at `position`, if the index has one. */
  async provideHover(
    document: vscode.TextDocument,
    position: vscode.Position,
    token: vscode.CancellationToken,
  ): Promise<vscode.Hover | undefined> {
    const range = document.getWordRangeAtPosition(position);
    if (!range) {
      return undefined;
    }
    const word = document.getText(range);
    if (!hasIdentifierLetter(word) || !isInsideRoot(document.uri.fsPath, this.root)) {
      return undefined;
    }

    const manager = this.manager();
    if (!manager || manager.currentState() !== "ready") {
      return undefined;
    }

    const uriKey = document.uri.toString();
    this.forgetOtherVersions(uriKey, document.version);

    const key = hoverCacheKey(uriKey, document.version, word);
    const cached = this.cache.get(key);
    if (cached !== undefined) {
      return new vscode.Hover(new vscode.MarkdownString(cached), range);
    }

    let pending = this.inFlight.get(key);
    if (!pending) {
      pending = this.lookup(word, key, token).finally(() => {
        this.inFlight.delete(key);
      });
      this.inFlight.set(key, pending);
    }

    const markdown = await pending;
    if (!markdown || token.isCancellationRequested) {
      return undefined;
    }
    return new vscode.Hover(new vscode.MarkdownString(markdown), range);
  }

  private async lookup(
    word: string,
    key: string,
    token: vscode.CancellationToken,
  ): Promise<string | undefined> {
    const manager = this.manager();
    if (!manager) {
      return undefined;
    }
    try {
      const result = await manager.callTool(
        "find_definition",
        { name: word },
        HOVER_TIMEOUT_MS,
      );
      if (token.isCancellationRequested) {
        return undefined;
      }

      const definition = parseDefinition(textOf(result));
      if (!definition) {
        return undefined;
      }

      const target = await vscode.workspace.openTextDocument(
        vscode.Uri.file(definition.path),
      );
      if (token.isCancellationRequested) {
        return undefined;
      }

      const markdown = hoverMarkdown({
        name: definition.name,
        kind: definition.kind,
        relativePath: stripRoot(definition.path, this.root),
        startLine: definition.startLine,
        endLine: definition.endLine,
        lines: target.getText().split(/\r?\n/),
        languageId: target.languageId,
        maxLines: MAX_SNIPPET_LINES,
      });
      if (markdown === "") {
        return undefined;
      }

      this.remember(key, markdown);
      return markdown;
    } catch (error) {
      this.log(
        `hover ${word} failed: ${error instanceof Error ? error.message : String(error)}`,
      );
      return undefined;
    }
  }

  private remember(key: string, markdown: string): void {
    this.cache.set(key, markdown);
    while (this.cache.size > MAX_CACHE_ENTRIES) {
      const oldest = this.cache.keys().next().value;
      if (oldest === undefined) {
        break;
      }
      this.cache.delete(oldest);
    }
  }

  private forgetOtherVersions(uri: string, version: number): void {
    const known = this.versions.get(uri);
    this.versions.set(uri, version);
    if (known === undefined || known === version) {
      return;
    }
    const prefix = `${uri}\n`;
    for (const key of [...this.cache.keys()]) {
      if (key.startsWith(prefix)) {
        this.cache.delete(key);
      }
    }
  }
}

/** A word worth asking the index about: at least one letter, underscore or `$`. */
function hasIdentifierLetter(word: string): boolean {
  return /[\p{L}_$]/u.test(word);
}
