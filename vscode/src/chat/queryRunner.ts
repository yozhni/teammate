import { spawn, type ChildProcess, type SpawnOptions } from "node:child_process";

/** Callbacks and construction options for one query process. */
export interface QueryRunnerOptions {
  binaryPath: string;
  root: string;
  configPath?: string;
  session?: string;
  cancelGraceMs?: number;
  spawnChild?: (command: string, args: string[], options: SpawnOptions) => ChildProcess;
}

/** Receives output while the child is running. */
export interface QueryHandlers {
  onChunk?: (text: string) => void;
  onStderr?: (text: string) => void;
}

/** Final state of one `teammate query --agent` run. */
export interface QueryResult {
  answer: string;
  stderr: string;
  code: number | null;
  signal: NodeJS.Signals | null;
  cancelled: boolean;
}

const DEFAULT_SESSION = "teammate-vscode";
const DEFAULT_CANCEL_GRACE_MS = 500;
const MAX_STDERR_CHARS = 8192;

interface ActiveRun {
  child: ChildProcess;
  cancelled: boolean;
  killTimer?: NodeJS.Timeout;
}

/**
 * Builds the argv for one agent query. The `--` terminator keeps a question
 * that starts with a dash from being parsed as a flag.
 */
export function buildQueryArgs(
  question: string,
  configPath?: string,
  session: string = DEFAULT_SESSION,
): string[] {
  const args = ["query", "--agent"];
  if (configPath) {
    args.push("--config", configPath);
  }
  args.push("--session", session, "--", question);
  return args;
}

/**
 * Runs one `teammate query --agent` child at a time. The agent prints its whole
 * answer at the end, so stdout is collected and forwarded as it arrives; the
 * panel shows a progress indicator until the process exits.
 */
export class QueryRunner {
  private active?: ActiveRun;

  constructor(private readonly options: QueryRunnerOptions) {}

  /** Returns true while a query child is alive. */
  isRunning(): boolean {
    return this.active !== undefined;
  }

  /**
   * Starts a query. Rejects when another query is already running, when the
   * question is blank, or when the child cannot be spawned.
   */
  run(question: string, handlers: QueryHandlers = {}): Promise<QueryResult> {
    const trimmed = question.trim();
    if (trimmed === "") {
      return Promise.reject(new Error("question is empty"));
    }
    if (this.active) {
      return Promise.reject(new Error("a query is already running"));
    }

    const args = buildQueryArgs(trimmed, this.options.configPath, this.options.session);
    const spawnChild = this.options.spawnChild ?? spawn;

    let child: ChildProcess;
    try {
      child = spawnChild(this.options.binaryPath, args, {
        cwd: this.options.root,
        stdio: ["ignore", "pipe", "pipe"],
        shell: false,
      });
    } catch (error) {
      return Promise.reject(new Error(`teammate could not start: ${messageOf(error)}`));
    }

    const active: ActiveRun = { child, cancelled: false };
    this.active = active;

    child.stdout?.setEncoding("utf8");
    child.stderr?.setEncoding("utf8");

    let answer = "";
    let stderr = "";

    child.stdout?.on("data", (chunk: string) => {
      answer += chunk;
      handlers.onChunk?.(chunk);
    });
    child.stderr?.on("data", (chunk: string) => {
      stderr = (stderr + chunk).slice(-MAX_STDERR_CHARS);
      handlers.onStderr?.(chunk);
    });

    return new Promise<QueryResult>((resolve, reject) => {
      let settled = false;
      const finish = (action: () => void): void => {
        if (settled) {
          return;
        }
        settled = true;
        if (active.killTimer) {
          clearTimeout(active.killTimer);
          active.killTimer = undefined;
        }
        if (this.active === active) {
          this.active = undefined;
        }
        action();
      };

      child.on("error", (error) => {
        finish(() => reject(new Error(`teammate could not start: ${messageOf(error)}`)));
      });
      child.on("close", (code, signal) => {
        finish(() =>
          resolve({
            answer,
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
   * Cancels the running query: SIGTERM first, then SIGKILL after the grace
   * period when the child ignores it. Cancelling without a run is a no-op.
   */
  cancel(): void {
    const active = this.active;
    if (!active || active.cancelled) {
      return;
    }
    active.cancelled = true;
    active.child.kill("SIGTERM");
    const graceMs = this.options.cancelGraceMs ?? DEFAULT_CANCEL_GRACE_MS;
    active.killTimer = setTimeout(() => {
      if (this.active === active) {
        active.child.kill("SIGKILL");
      }
    }, graceMs);
  }
}

function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
