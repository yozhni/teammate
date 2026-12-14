import { spawn, type ChildProcess, type SpawnOptions } from "node:child_process";
import {
  approvalLine,
  isApprovalRequest,
  isReportRecord,
  type ApprovalRequest,
  type FeatureEvent,
  type FeatureRecord,
  type FeatureReport,
} from "./protocol";

/** Construction options for one feature run. */
export interface FeatureRunnerOptions {
  binaryPath: string;
  root: string;
  configPath?: string;
  cancelGraceMs?: number;
  spawnChild?: (command: string, args: string[], options: SpawnOptions) => ChildProcess;
}

/** Receives records while the run is alive. */
export interface FeatureHandlers {
  onEvent?: (event: FeatureEvent) => void;
  onApprovalRequest?: (request: ApprovalRequest) => void;
  onReport?: (report: FeatureReport | undefined, error: string | undefined) => void;
  onStderr?: (text: string) => void;
}

/** Final state of one `teammate feature --json` run. */
export interface FeatureResult {
  report?: FeatureReport;
  error?: string;
  stderr: string;
  code: number | null;
  signal: NodeJS.Signals | null;
  cancelled: boolean;
}

const DEFAULT_CANCEL_GRACE_MS = 500;
const MAX_STDERR_CHARS = 8192;

interface ActiveRun {
  child: ChildProcess;
  cancelled: boolean;
  pending: Set<string>;
  killTimer?: NodeJS.Timeout;
}

/**
 * Builds the argv for one feature run. `--json` is required for the approval
 * handshake, `--allow-edits` is the write consent the extension has already
 * taken from the trusted workspace and the reviewed plan, and `--` keeps a
 * requirement that starts with a dash from being parsed as a flag.
 */
export function buildFeatureArgs(requirement: string, configPath?: string): string[] {
  const args = ["feature", "--json", "--allow-edits"];
  if (configPath) {
    args.push("--config", configPath);
  }
  args.push("--", requirement);
  return args;
}

/**
 * Runs one `teammate feature --json` child at a time, parses its NDJSON stream
 * and answers manual-plan approval requests. The runner never approves on its
 * own: a request stays pending until `respond` is called, and the CLI fails
 * closed if the child's stdin closes first.
 */
export class FeatureRunner {
  private active?: ActiveRun;

  constructor(private readonly options: FeatureRunnerOptions) {}

  /** Returns true while a feature child is alive. */
  isRunning(): boolean {
    return this.active !== undefined;
  }

  /** Returns the number of approval requests still waiting for an answer. */
  pendingApprovals(): number {
    return this.active?.pending.size ?? 0;
  }

  /**
   * Starts a run. Rejects when another run is active, when the requirement is
   * blank, or when the child cannot be spawned.
   */
  run(requirement: string, handlers: FeatureHandlers = {}): Promise<FeatureResult> {
    const trimmed = requirement.trim();
    if (trimmed === "") {
      return Promise.reject(new Error("requirement is empty"));
    }
    if (this.active) {
      return Promise.reject(new Error("a feature run is already active"));
    }

    const args = buildFeatureArgs(trimmed, this.options.configPath);
    const spawnChild = this.options.spawnChild ?? spawn;

    let child: ChildProcess;
    try {
      child = spawnChild(this.options.binaryPath, args, {
        cwd: this.options.root,
        stdio: ["pipe", "pipe", "pipe"],
        shell: false,
      });
    } catch (error) {
      return Promise.reject(new Error(`teammate could not start: ${messageOf(error)}`));
    }

    const active: ActiveRun = { child, cancelled: false, pending: new Set<string>() };
    this.active = active;

    child.stdout?.setEncoding("utf8");
    child.stderr?.setEncoding("utf8");
    child.stdin?.setDefaultEncoding?.("utf8");

    let stdoutBuffer = "";
    let stderr = "";
    let report: FeatureReport | undefined;
    let reportError: string | undefined;

    child.stdout?.on("data", (chunk: string) => {
      stdoutBuffer += chunk;
      let newline = stdoutBuffer.indexOf("\n");
      while (newline !== -1) {
        const line = stdoutBuffer.slice(0, newline).trim();
        stdoutBuffer = stdoutBuffer.slice(newline + 1);
        if (line !== "") {
          const record = parseRecord(line);
          if (record === undefined) {
            handlers.onStderr?.(`unparseable NDJSON record: ${line.slice(0, 200)}\n`);
          } else if (isApprovalRequest(record)) {
            active.pending.add(record.id);
            handlers.onApprovalRequest?.(record);
          } else if (isReportRecord(record)) {
            report = record.report;
            reportError = record.error;
            handlers.onReport?.(record.report, record.error);
          } else {
            handlers.onEvent?.(record as FeatureEvent);
          }
        }
        newline = stdoutBuffer.indexOf("\n");
      }
    });

    child.stderr?.on("data", (chunk: string) => {
      stderr = (stderr + chunk).slice(-MAX_STDERR_CHARS);
      handlers.onStderr?.(chunk);
    });

    return new Promise<FeatureResult>((resolve, reject) => {
      let settled = false;
      const finish = (action: () => void): void => {
        if (settled) {
          return;
        }
        settled = true;
        if (this.active === active) {
          this.active = undefined;
        }
        if (active.killTimer) {
          clearTimeout(active.killTimer);
        }
        action();
      };

      child.on("error", (error: Error) => {
        finish(() => reject(new Error(`teammate could not start: ${error.message}`)));
      });

      child.on("close", (code: number | null, signal: NodeJS.Signals | null) => {
        finish(() =>
          resolve({
            report,
            error: deriveError(code, reportError, stderr),
            stderr,
            code,
            signal,
            cancelled: active.cancelled,
          }),
        );
      });
    });
  }

  /**
   * Answers one approval request. Returns false when the id is not pending, so
   * a repeated click cannot write a second line into the CLI's stdin.
   */
  respond(id: string, approve: boolean, reason?: string): boolean {
    const active = this.active;
    if (!active || !active.pending.has(id)) {
      return false;
    }
    if (!active.child.stdin || active.child.stdin.destroyed) {
      return false;
    }
    active.pending.delete(id);
    active.child.stdin.write(approvalLine(id, approve, reason));
    return true;
  }

  /** Sends SIGTERM, then SIGKILL after the grace period. */
  cancel(): void {
    const active = this.active;
    if (!active || active.cancelled) {
      return;
    }
    active.cancelled = true;
    const child = active.child;
    if (!child.kill("SIGTERM")) {
      return;
    }
    if (child.exitCode !== null || child.signalCode !== null) {
      return;
    }
    active.killTimer = setTimeout(() => {
      if (child.exitCode === null && child.signalCode === null) {
        child.kill("SIGKILL");
      }
    }, this.options.cancelGraceMs ?? DEFAULT_CANCEL_GRACE_MS);
  }
}

/** Parses one stdout line, returning undefined for anything that is not an object. */
function parseRecord(line: string): FeatureRecord | undefined {
  let value: unknown;
  try {
    value = JSON.parse(line);
  } catch {
    return undefined;
  }
  if (typeof value !== "object" || value === null || typeof (value as { type?: unknown }).type !== "string") {
    return undefined;
  }
  return value as FeatureRecord;
}

/** Derives the run error, preferring the report record's own error text. */
function deriveError(code: number | null, reportError: string | undefined, stderr: string): string | undefined {
  if (reportError) {
    return reportError;
  }
  if (code === 0) {
    return undefined;
  }
  return stderr.trim() || `teammate exited with code ${code ?? "null"}`;
}

function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
