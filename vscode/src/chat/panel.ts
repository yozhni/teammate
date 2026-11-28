import * as vscode from "vscode";
import { QueryRunner } from "./queryRunner";
import type { ChatMessage, HostMessage, WebviewMessage } from "./protocol";

/** Construction options for the chat panel. */
export interface ChatPanelOptions {
  binaryPath: string;
  root: string;
  configPath?: string;
  log?: (line: string) => void;
}

const VIEW_TYPE = "teammate.chat";
const SESSION_NAME = "teammate-vscode";

/**
 * Owns the chat webview: renders history, sends one question at a time through
 * `teammate query --agent`, and cancels the child on request or on dispose.
 */
export class ChatPanel {
  private static current?: ChatPanel;

  private readonly panel: vscode.WebviewPanel;
  private readonly runner: QueryRunner;
  private readonly messages: ChatMessage[] = [];
  private nextId = 1;
  private disposed = false;
  private ready = false;
  private pendingPrompt?: string;

  private constructor(
    panel: vscode.WebviewPanel,
    private readonly context: vscode.ExtensionContext,
    private readonly options: ChatPanelOptions,
  ) {
    this.panel = panel;
    this.runner = new QueryRunner({
      binaryPath: options.binaryPath,
      root: options.root,
      configPath: options.configPath,
      session: SESSION_NAME,
    });

    panel.webview.html = this.renderHtml();
    panel.webview.onDidReceiveMessage(
      (message: WebviewMessage) => void this.handleMessage(message),
      undefined,
      context.subscriptions,
    );
    panel.onDidDispose(
      () => {
        this.disposed = true;
        this.runner.cancel();
        if (ChatPanel.current === this) {
          ChatPanel.current = undefined;
        }
      },
      undefined,
      context.subscriptions,
    );
  }

  /** Opens the panel, or reveals the existing one. */
  static show(context: vscode.ExtensionContext, options: ChatPanelOptions): ChatPanel {
    if (ChatPanel.current && !ChatPanel.current.disposed) {
      ChatPanel.current.panel.reveal();
      return ChatPanel.current;
    }

    const panel = vscode.window.createWebviewPanel(
      VIEW_TYPE,
      "TeamMate",
      vscode.ViewColumn.Beside,
      {
        enableScripts: true,
        retainContextWhenHidden: true,
        localResourceRoots: [vscode.Uri.joinPath(context.extensionUri, "media")],
      },
    );
    ChatPanel.current = new ChatPanel(panel, context, options);
    return ChatPanel.current;
  }

  /** Opens the panel with a prompt already in the input box. */
  static showWithPrompt(
    context: vscode.ExtensionContext,
    options: ChatPanelOptions,
    prompt: string,
  ): void {
    const panel = ChatPanel.show(context, options);
    if (panel.ready) {
      panel.post({ type: "insert", text: prompt });
    } else {
      panel.pendingPrompt = prompt;
    }
    panel.panel.reveal();
  }

  private async handleMessage(message: WebviewMessage): Promise<void> {
    switch (message.type) {
      case "ready":
        this.ready = true;
        this.post({ type: "history", messages: this.messages });
        if (this.pendingPrompt !== undefined) {
          this.post({ type: "insert", text: this.pendingPrompt });
          this.pendingPrompt = undefined;
        }
        break;
      case "send":
        await this.send(message.text);
        break;
      case "cancel":
        if (this.runner.isRunning()) {
          this.runner.cancel();
          this.post({ type: "cancelling" });
        }
        break;
      case "insertSelection":
        this.insertSelection();
        break;
      default:
        break;
    }
  }

  private async send(text: string): Promise<void> {
    const question = text.trim();
    if (question === "") {
      return;
    }
    if (this.runner.isRunning()) {
      this.post({ type: "running", running: true });
      return;
    }

    this.messages.push({ role: "user", text: question });
    this.post({ type: "user", text: question });

    const id = this.nextId++;
    let answer = "";
    this.post({ type: "assistantStart", id });
    this.post({ type: "running", running: true });

    try {
      const result = await this.runner.run(question, {
        onChunk: (chunk) => {
          answer += chunk;
          this.post({ type: "chunk", id, text: chunk });
        },
      });

      const error = result.cancelled
        ? undefined
        : result.code === 0
          ? undefined
          : result.stderr.trim() || `teammate exited with code ${result.code ?? "null"}`;

      this.messages.push({
        role: "assistant",
        text: answer,
        error: error !== undefined,
        cancelled: result.cancelled,
      });
      this.post({
        type: "assistantEnd",
        id,
        text: answer,
        error,
        cancelled: result.cancelled,
      });
    } catch (caught) {
      const error = caught instanceof Error ? caught.message : String(caught);
      this.messages.push({ role: "assistant", text: "", error: true });
      this.post({ type: "assistantEnd", id, text: "", error });
      this.options.log?.(`query failed: ${error}`);
    } finally {
      this.post({ type: "running", running: false });
    }
  }

  private insertSelection(): void {
    const editor = vscode.window.activeTextEditor;
    const selection = editor?.document.getText(editor.selection) ?? "";
    if (selection === "") {
      void vscode.window.showInformationMessage("TeamMate: select code in the editor first.");
      return;
    }
    this.post({ type: "insert", text: selection });
  }

  private post(message: HostMessage): void {
    if (!this.disposed) {
      void this.panel.webview.postMessage(message);
    }
  }

  private renderHtml(): string {
    const webview = this.panel.webview;
    const mediaRoot = vscode.Uri.joinPath(this.context.extensionUri, "media");
    const styleUri = webview.asWebviewUri(vscode.Uri.joinPath(mediaRoot, "chat.css"));
    const scriptUri = webview.asWebviewUri(vscode.Uri.joinPath(mediaRoot, "chat.js"));
    const nonce = createNonce();

    return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta http-equiv="Content-Security-Policy"
        content="default-src 'none'; style-src ${webview.cspSource}; script-src 'nonce-${nonce}';">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <link rel="stylesheet" href="${styleUri}">
  <title>TeamMate</title>
</head>
<body>
  <main id="messages" aria-live="polite"></main>
  <form id="composer">
    <textarea id="input" rows="3" placeholder="Ask about this codebase…" aria-label="Question"></textarea>
    <div class="actions">
      <button type="button" id="insert" class="secondary" title="Insert the current editor selection">Insert selection</button>
      <span class="spacer"></span>
      <button type="button" id="cancel" class="secondary" hidden>Cancel</button>
      <button type="submit" id="send">Send</button>
    </div>
  </form>
  <script nonce="${nonce}" src="${scriptUri}"></script>
</body>
</html>`;
  }
}

function createNonce(): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789";
  let nonce = "";
  for (let i = 0; i < 32; i++) {
    nonce += alphabet.charAt(Math.floor(Math.random() * alphabet.length));
  }
  return nonce;
}
