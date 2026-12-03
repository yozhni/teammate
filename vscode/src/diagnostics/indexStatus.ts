import * as vscode from "vscode";
import {
  diagnosticMessage,
  indexState,
  statusPresentation,
  type IndexFreshness,
  type StatusPresentation,
} from "./freshness";
import type { IndexService } from "./indexRunner";

/** The diagnostic source and collection name for index health. */
export const DIAGNOSTIC_SOURCE = "teammate-index";

/** Construction options for {@link IndexStatus}. */
export interface IndexStatusOptions {
  root: string;
  service: IndexService;
  log: (line: string) => void;
  onStatus: (presentation: StatusPresentation | undefined) => void;
  debounceMs?: number;
  minIntervalMs?: number;
}

const DEFAULT_DEBOUNCE_MS = 1500;
const DEFAULT_MIN_INTERVAL_MS = 1000;

/**
 * Owns the index-health diagnostic, the status bar override and the
 * "Index Now" run for one workspace.
 */
export class IndexStatus implements vscode.Disposable {
  private readonly diagnostics: vscode.DiagnosticCollection;
  private readonly debounceMs: number;
  private readonly minIntervalMs: number;
  private timer?: ReturnType<typeof setTimeout>;
  private inFlight = false;
  private queued = false;
  private lastCheckAt = 0;
  private indexing = false;
  private disposed = false;

  constructor(private readonly options: IndexStatusOptions) {
    this.diagnostics = vscode.languages.createDiagnosticCollection(DIAGNOSTIC_SOURCE);
    this.debounceMs = options.debounceMs ?? DEFAULT_DEBOUNCE_MS;
    this.minIntervalMs = options.minIntervalMs ?? DEFAULT_MIN_INTERVAL_MS;
  }

  /** Runs the first check; triggers are registered by the caller. */
  start(): void {
    this.schedule(0);
  }

  /** Queues a check, respecting the debounce and the minimum interval. */
  schedule(delayMs = this.debounceMs): void {
    if (this.disposed) {
      return;
    }
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = undefined;
    }
    const sinceLast = Date.now() - this.lastCheckAt;
    const wait = Math.max(delayMs, this.minIntervalMs - sinceLast, 0);
    this.timer = setTimeout(() => {
      this.timer = undefined;
      void this.checkNow();
    }, wait);
  }

  /** Checks now, or queues one check if another is already running. */
  async checkNow(): Promise<void> {
    if (this.disposed) {
      return;
    }
    if (this.inFlight) {
      this.queued = true;
      return;
    }
    this.inFlight = true;
    this.lastCheckAt = Date.now();
    try {
      const freshness = await this.options.service.check();
      if (this.disposed) {
        return;
      }
      if (freshness === undefined) {
        this.options.log("index check returned no usable status");
        return;
      }
      this.render(freshness);
    } catch (error) {
      this.options.log(`index check failed: ${messageOf(error)}`);
    } finally {
      this.inFlight = false;
      if (this.queued && !this.disposed) {
        this.queued = false;
        this.schedule(0);
      }
    }
  }

  /** Rebuilds the index with progress and a cancel button, then re-checks. */
  async indexNow(): Promise<void> {
    if (this.disposed) {
      return;
    }
    if (this.indexing) {
      void vscode.window.showInformationMessage("TeamMate is already indexing this workspace.");
      return;
    }
    this.indexing = true;
    const outcome: { failure?: Error } = {};
    try {
      await vscode.window.withProgress(
        {
          location: vscode.ProgressLocation.Notification,
          title: "TeamMate: rebuilding the index",
          cancellable: true,
        },
        async (_progress, token) => {
          token.onCancellationRequested(() => this.options.service.cancel());
          try {
            await this.options.service.index((line) => this.options.log(line.trimEnd()));
          } catch (error) {
            if (!token.isCancellationRequested) {
              outcome.failure = error instanceof Error ? error : new Error(String(error));
            }
          }
        },
      );
    } finally {
      this.indexing = false;
    }
    if (outcome.failure) {
      this.options.log(`index failed: ${outcome.failure.message}`);
      void vscode.window.showErrorMessage(
        `TeamMate: rebuilding the index failed: ${outcome.failure.message}`,
      );
    }
    await this.checkNow();
  }

  /** Stops a running index and releases the diagnostic collection. */
  dispose(): void {
    if (this.disposed) {
      return;
    }
    this.disposed = true;
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = undefined;
    }
    this.options.service.dispose();
    this.diagnostics.dispose();
    this.options.onStatus(undefined);
  }

  /** Publishes or clears the one workspace-level diagnostic. */
  private render(freshness: IndexFreshness): void {
    if (indexState(freshness) === "ok") {
      this.diagnostics.clear();
      this.options.onStatus(undefined);
      return;
    }
    const diagnostic = new vscode.Diagnostic(
      new vscode.Range(0, 0, 0, 0),
      diagnosticMessage(freshness),
      vscode.DiagnosticSeverity.Warning,
    );
    diagnostic.source = DIAGNOSTIC_SOURCE;
    diagnostic.code = indexState(freshness);
    this.diagnostics.set(vscode.Uri.file(this.options.root), [diagnostic]);
    this.options.onStatus(statusPresentation(freshness));
  }
}

/** Extracts a message from an unknown thrown value. */
function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
