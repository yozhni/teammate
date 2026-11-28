import * as vscode from "vscode";
import { flattenSymbols, isAskableKind } from "../util/symbols";

/**
 * Adds an “Ask TeamMate” lens above functions and types. The symbol list comes
 * from the language's own document-symbol provider, so the extension does not
 * hardcode any language grammar.
 */
export class SymbolCodeLensProvider implements vscode.CodeLensProvider {
  /** Returns one lens per askable symbol in the document. */
  async provideCodeLenses(
    document: vscode.TextDocument,
    token: vscode.CancellationToken,
  ): Promise<vscode.CodeLens[]> {
    const symbols = await vscode.commands.executeCommand<
      Array<vscode.DocumentSymbol | vscode.SymbolInformation>
    >("vscode.executeDocumentSymbolProvider", document.uri);
    if (!symbols || token.isCancellationRequested) {
      return [];
    }

    const relativePath = vscode.workspace.asRelativePath(document.uri, false);
    return flattenSymbols(symbols)
      .filter((symbol) => isAskableKind(symbol.kind))
      .sort((a, b) => a.selectionRange.start.line - b.selectionRange.start.line)
      .map((symbol) => {
        const line = symbol.selectionRange.start.line;
        return new vscode.CodeLens(new vscode.Range(line, 0, line, 0), {
          title: "Ask TeamMate",
          command: "teammate.askSymbol",
          arguments: [symbol.name, relativePath, line + 1],
        });
      });
  }
}
