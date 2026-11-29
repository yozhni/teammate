import * as vscode from "vscode";
import { resolveBinary } from "./binary/resolve";
import { ChatPanel, type ChatPanelOptions } from "./chat/panel";
import { ServerManager } from "./mcp/serverManager";
import { SymbolCodeLensProvider } from "./providers/codeLens";
import { SymbolHoverProvider } from "./providers/hover";
import { symbolPrompt } from "./util/symbols";

let status: vscode.StatusBarItem | undefined;
let output: vscode.OutputChannel | undefined;
let manager: ServerManager | undefined;
let chatOptions: ChatPanelOptions | undefined;

const CHAT_UNAVAILABLE =
  "TeamMate: open a folder and install the teammate binary before opening chat.";

/** Activates the extension: resolves the binary and starts the MCP server. */
export function activate(context: vscode.ExtensionContext): void {
  output = vscode.window.createOutputChannel("TeamMate");
  context.subscriptions.push(output);

  status = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 100);
  status.command = "teammate.openChat";
  status.text = "$(sync~spin) TeamMate";
  status.tooltip = "Resolving the teammate binary";
  status.show();
  context.subscriptions.push(status);

  const workspaceRoot = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
  const configured = vscode.workspace.getConfiguration("teammate");
  const resolution = resolveBinary(
    configured.get<string>("binaryPath", ""),
    process.env.PATH,
    process.env.HOME,
  );

  if (!workspaceRoot) {
    status.text = "$(warning) TeamMate";
    status.tooltip = "Open a folder to use TeamMate.";
  } else if (!resolution.ok) {
    status.text = "$(warning) TeamMate";
    status.tooltip = resolution.message;
    output.appendLine(resolution.message);
  } else {
    const configPath = configured.get<string>("configPath", "") || undefined;
    chatOptions = {
      binaryPath: resolution.path,
      root: workspaceRoot,
      configPath,
      log: (line) => output?.appendLine(line),
    };
    manager = new ServerManager({
      binaryPath: resolution.path,
      root: workspaceRoot,
      configPath,
      log: (line) => output?.appendLine(line),
    });
    manager.onStateChange(() => renderStatus());
    output.appendLine(`teammate binary: ${resolution.path}`);
    void manager.start().catch((error: unknown) => {
      output?.appendLine(`server start failed: ${error instanceof Error ? error.message : String(error)}`);
    });
    context.subscriptions.push({
      dispose: () => {
        void manager?.stop();
      },
    });
    renderStatus();
  }

  context.subscriptions.push(
    vscode.commands.registerCommand("teammate.openChat", () => {
      if (!chatOptions) {
        void vscode.window.showWarningMessage(CHAT_UNAVAILABLE);
        return;
      }
      ChatPanel.show(context, chatOptions);
    }),
    vscode.commands.registerCommand(
      "teammate.askSymbol",
      (name: unknown, relativePath: unknown, line: unknown) => {
        if (typeof name !== "string" || typeof relativePath !== "string" || typeof line !== "number") {
          return;
        }
        if (!chatOptions) {
          void vscode.window.showWarningMessage(CHAT_UNAVAILABLE);
          return;
        }
        ChatPanel.showWithPrompt(context, chatOptions, symbolPrompt(name, relativePath, line));
      },
    ),
    vscode.languages.registerCodeLensProvider({ scheme: "file" }, new SymbolCodeLensProvider()),
    vscode.languages.registerHoverProvider(
      { scheme: "file" },
      new SymbolHoverProvider(
        () => manager,
        workspaceRoot ?? "",
        (line) => output?.appendLine(line),
      ),
    ),
    vscode.commands.registerCommand("teammate.indexNow", () => {
      vscode.window.showInformationMessage("TeamMate: Index Now is not wired yet.");
    }),
  );
}

/** Deactivates the extension and stops the server. */
export function deactivate(): void {
  void manager?.stop();
  status?.dispose();
}

function renderStatus(): void {
  if (!status || !manager) {
    return;
  }
  const state = manager.currentState();
  switch (state) {
    case "ready":
      status.text = "$(check) TeamMate";
      status.tooltip = `teammate: ${manager.tools().length} tools`;
      break;
    case "starting":
      status.text = "$(sync~spin) TeamMate";
      status.tooltip = manager.currentDetail() || "starting teammate serve";
      break;
    case "failed":
      status.text = "$(error) TeamMate";
      status.tooltip = manager.currentDetail() || "teammate serve failed";
      break;
    default:
      status.text = "$(circle-slash) TeamMate";
      status.tooltip = "teammate server stopped";
      break;
  }
}
