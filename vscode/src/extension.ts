import * as vscode from "vscode";
import { resolveBinary } from "./binary/resolve";
import { ChatPanel, type ChatPanelOptions } from "./chat/panel";
import { FeaturePanel } from "./feature/panel";
import { IndexRunner } from "./diagnostics/indexRunner";
import { IndexStatus } from "./diagnostics/indexStatus";
import type { StatusPresentation } from "./diagnostics/freshness";
import { ServerManager } from "./mcp/serverManager";
import { SymbolCodeLensProvider } from "./providers/codeLens";
import { SymbolHoverProvider } from "./providers/hover";
import { isInsideRoot } from "./util/hover";
import { symbolPrompt } from "./util/symbols";

let status: vscode.StatusBarItem | undefined;
let output: vscode.OutputChannel | undefined;
let manager: ServerManager | undefined;
let indexStatus: IndexStatus | undefined;
let indexPresentation: StatusPresentation | undefined;
let chatOptions: ChatPanelOptions | undefined;

const CHAT_UNAVAILABLE =
  "TeamMate: open a folder and install the teammate binary before opening chat.";

const INDEX_UNAVAILABLE =
  "TeamMate: open a folder and install the teammate binary before indexing.";

/** Activates the extension: resolves the binary and starts the MCP server. */
export function activate(context: vscode.ExtensionContext): void {
  indexStatus = undefined;
  indexPresentation = undefined;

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

    const log = (line: string): void => output?.appendLine(line);
    indexStatus = new IndexStatus({
      root: workspaceRoot,
      service: new IndexRunner({ binaryPath: resolution.path, root: workspaceRoot, configPath }),
      log,
      onStatus: (presentation) => {
        indexPresentation = presentation;
        renderStatus();
      },
    });
    indexStatus.start();
    context.subscriptions.push(indexStatus);

    context.subscriptions.push(
      vscode.workspace.onDidSaveTextDocument((document) => {
        if (isInsideRoot(document.uri.fsPath, workspaceRoot)) {
          indexStatus?.schedule();
        }
      }),
      vscode.window.onDidChangeActiveTextEditor((editor) => {
        if (editor && isInsideRoot(editor.document.uri.fsPath, workspaceRoot)) {
          indexStatus?.schedule();
        }
      }),
      vscode.workspace.onDidChangeWorkspaceFolders(() => indexStatus?.schedule()),
    );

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
      if (!indexStatus) {
        void vscode.window.showWarningMessage(INDEX_UNAVAILABLE);
        return;
      }
      void indexStatus.indexNow();
    }),
    vscode.commands.registerCommand("teammate.runFeature", () => runFeatureCommand(context)),
  );
}

/** Deactivates the extension and stops the server. */
export function deactivate(): void {
  void manager?.stop();
  indexStatus?.dispose();
  status?.dispose();
}

function renderStatus(): void {
  if (!status) {
    return;
  }
  const serverFailed = manager?.currentState() === "failed";
  if (indexPresentation && !serverFailed) {
    status.text = indexPresentation.text;
    status.tooltip = indexPresentation.tooltip;
    status.command = "teammate.indexNow";
    return;
  }
  status.command = "teammate.openChat";
  if (!manager) {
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

/**
 * Asks for a requirement and opens the feature panel. The run edits files and
 * executes agent.test_command, so an untrusted workspace is refused before
 * anything is spawned; the plan approval in the panel is the write consent.
 */
async function runFeatureCommand(context: vscode.ExtensionContext): Promise<void> {
  if (!chatOptions) {
    void vscode.window.showWarningMessage(CHAT_UNAVAILABLE);
    return;
  }
  if (!vscode.workspace.isTrusted) {
    void vscode.window.showWarningMessage(
      "TeamMate: trust this workspace before running a feature. The run edits files and executes the configured test command.",
    );
    return;
  }
  const requirement = await vscode.window.showInputBox({
    prompt: "Describe the feature to deliver",
    placeHolder: "e.g. Add a Sub function to package calc",
    ignoreFocusOut: true,
  });
  if (requirement === undefined || requirement.trim() === "") {
    return;
  }
  const panel = FeaturePanel.show(context, chatOptions, requirement.trim());
  panel.start();
}
