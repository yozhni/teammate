import * as vscode from "vscode";
import type { FeatureReport } from "./protocol";
import { FeatureRunner, type FeatureResult } from "./runner";
import { describeEvent, planLines, renderFeatureHtml, reportLines } from "./view";

/** Construction options for the feature panel. */
export interface FeaturePanelOptions {
  binaryPath: string;
  root: string;
  configPath?: string;
  log?: (line: string) => void;
}

/** Messages the extension sends to the feature webview. */
type HostMessage =
  | { type: "state"; running: boolean; detail?: string }
  | { type: "event"; line: string }
  | { type: "approval"; id: string; lines: string[] }
  | { type: "approvalResolved"; id: string; approved: boolean }
  | { type: "report"; lines: string[] }
  | { type: "error"; message: string };

/** Messages the feature webview sends to the extension. */
type WebviewMessage =
  | { type: "ready" }
  | { type: "approve"; id: string }
  | { type: "reject"; id: string }
  | { type: "cancel" };

const VIEW_TYPE = "teammate.feature";

/**
 * Owns the feature webview: starts one `teammate feature --json` run, streams
 * progress, forwards the plan for approval, and renders the measured report.
 * The panel is the only place an approval leaves the extension, so a rejected
 * or unanswered plan can never reach the child as a write.
 */
export class FeaturePanel {
  private static current?: FeaturePanel;

  private readonly panel: vscode.WebviewPanel;
  private readonly runner: FeatureRunner;
  private readonly requirement: string;
  private readonly logLine?: (line: string) => void;
  private disposed = false;
  private ready = false;
  private started = false;
  private readonly queued: HostMessage[] = [];

  private constructor(
    panel: vscode.WebviewPanel,
    private readonly context: vscode.ExtensionContext,
    options: FeaturePanelOptions,
    requirement: string,
  ) {
    this.panel = panel;
    this.requirement = requirement;
    this.logLine = options.log;
    this.runner = new FeatureRunner({
      binaryPath: options.binaryPath,
      root: options.root,
      configPath: options.configPath,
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
        if (FeaturePanel.current === this) {
          FeaturePanel.current = undefined;
        }
      },
      undefined,
      context.subscriptions,
    );
  }

  /** Reports whether the current panel still has a child running. */
  isRunning(): boolean {
    return this.runner.isRunning();
  }

  /**
   * Opens the panel for a requirement. An active run is revealed instead of
   * being replaced, so a second command cannot spawn a competing child; a
   * finished panel is replaced so the command can be used again.
   */
  static show(
    context: vscode.ExtensionContext,
    options: FeaturePanelOptions,
    requirement: string,
  ): FeaturePanel {
    if (FeaturePanel.current && !FeaturePanel.current.disposed) {
      if (FeaturePanel.current.isRunning()) {
        FeaturePanel.current.panel.reveal();
        return FeaturePanel.current;
      }
      FeaturePanel.current.panel.dispose();
    }

    const panel = vscode.window.createWebviewPanel(
      VIEW_TYPE,
      "TeamMate Feature",
      vscode.ViewColumn.Beside,
      {
        enableScripts: true,
        retainContextWhenHidden: true,
        localResourceRoots: [vscode.Uri.joinPath(context.extensionUri, "media")],
      },
    );
    FeaturePanel.current = new FeaturePanel(panel, context, options, requirement);
    return FeaturePanel.current;
  }

  /** Starts the run once the webview has said it is ready. */
  start(): void {
    if (this.started) {
      return;
    }
    this.started = true;
    void this.run();
  }

  private async run(): Promise<void> {
    this.post({ type: "state", running: true, detail: "planning" });
    try {
      const result = await this.runner.run(this.requirement, {
        onEvent: (event) => this.post({ type: "event", line: describeEvent(event) }),
        onApprovalRequest: (request) =>
          this.post({ type: "approval", id: request.id, lines: planLines(request.plan) }),
        onStderr: (text) => this.log(text),
        onReport: (report, error) => this.postReport(report, error),
      });
      this.finish(result);
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      this.post({ type: "error", message });
      this.post({ type: "state", running: false, detail: "failed to start" });
      this.log(`feature failed to start: ${message}`);
    }
  }

  private finish(result: FeatureResult): void {
    this.postReport(result.report, result.error);
    if (result.cancelled) {
      this.post({ type: "state", running: false, detail: "cancelled" });
      return;
    }
    this.post({ type: "state", running: false, detail: result.error ? "failed" : "finished" });
  }

  private postReport(report: FeatureReport | undefined, error: string | undefined): void {
    this.post({ type: "report", lines: reportLines(report, error) });
  }

  private async handleMessage(message: WebviewMessage): Promise<void> {
    switch (message.type) {
      case "ready":
        this.ready = true;
        for (const queued of this.queued.splice(0)) {
          this.post(queued);
        }
        this.start();
        break;
      case "approve":
        this.answerApproval(message.id, true);
        break;
      case "reject":
        this.answerApproval(message.id, false);
        break;
      case "cancel":
        this.runner.cancel();
        this.post({ type: "state", running: true, detail: "cancelling" });
        break;
      default:
        break;
    }
  }

  private answerApproval(id: string, approve: boolean): void {
    const sent = this.runner.respond(id, approve);
    if (!sent) {
      this.post({ type: "error", message: "That approval is no longer pending." });
      return;
    }
    this.post({ type: "approvalResolved", id, approved: approve });
    this.log(`plan ${approve ? "approved" : "rejected"}`);
  }

  private post(message: HostMessage): void {
    if (!this.ready) {
      this.queued.push(message);
      return;
    }
    if (!this.disposed) {
      void this.panel.webview.postMessage(message);
    }
  }

  private log(line: string): void {
    const trimmed = line.trim();
    if (trimmed !== "") {
      this.logLine?.(trimmed);
    }
  }

  private renderHtml(): string {
    const webview = this.panel.webview;
    const mediaRoot = vscode.Uri.joinPath(this.context.extensionUri, "media");
    return renderFeatureHtml({
      scriptUri: webview.asWebviewUri(vscode.Uri.joinPath(mediaRoot, "feature.js")).toString(),
      styleUri: webview.asWebviewUri(vscode.Uri.joinPath(mediaRoot, "feature.css")).toString(),
      cspSource: webview.cspSource,
      nonce: createNonce(),
    });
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
