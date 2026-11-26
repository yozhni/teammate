import * as vscode from "vscode";
import { resolveBinary } from "./binary/resolve";

let status: vscode.StatusBarItem | undefined;

/** Activates the extension: resolves the binary and registers the commands. */
export function activate(context: vscode.ExtensionContext): void {
  const output = vscode.window.createOutputChannel("TeamMate");
  context.subscriptions.push(output);

  status = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 100);
  status.command = "teammate.openChat";
  status.text = "$(sync~spin) TeamMate";
  status.tooltip = "Resolving the teammate binary";
  status.show();
  context.subscriptions.push(status);

  const configured = vscode.workspace.getConfiguration("teammate").get<string>("binaryPath", "");
  const resolution = resolveBinary(configured, process.env.PATH, process.env.HOME);
  if (resolution.ok) {
    status.text = "$(check) TeamMate";
    status.tooltip = `teammate: ${resolution.path}`;
    output.appendLine(`teammate binary: ${resolution.path}`);
  } else {
    status.text = "$(warning) TeamMate";
    status.tooltip = resolution.message;
    output.appendLine(resolution.message);
  }

  context.subscriptions.push(
    vscode.commands.registerCommand("teammate.openChat", () => {
      vscode.window.showInformationMessage("TeamMate: the chat panel is not wired yet.");
    }),
    vscode.commands.registerCommand("teammate.indexNow", () => {
      vscode.window.showInformationMessage("TeamMate: Index Now is not wired yet.");
    }),
  );
}

/** Deactivates the extension. */
export function deactivate(): void {
  status?.dispose();
}
