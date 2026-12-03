import { execFile, spawn, type ChildProcess } from "node:child_process";
import { parseIndexFreshness, type IndexFreshness } from "./freshness";

/** The result of a finished child command. */
export interface CommandResult {
  stdout: string;
  stderr: string;
  code: number;
}

/** Options for the one-shot command used by `check`. */
export interface ExecOptions {
  cwd: string;
  timeoutMs: number;
}

/** Injected for tests; the default shells out with `execFile`. */
export type ExecCommand = (
  command: string,
  args: string[],
  options: ExecOptions,
) => Promise<CommandResult>;

/** Injected for tests; the default uses `spawn`. */
export type SpawnChild = (
  command: string,
  args: string[],
  options: { cwd: string },
) => ChildProcess;

/** What the diagnostics controller needs from the binary; lets it depend on an abstraction. */
export interface IndexService {
  check(): Promise<IndexFreshness | undefined>;
  index(onOutput: (line: string) => void): Promise<void>;
  cancel(): void;
  dispose(): void;
}

/** Construction options for {@link IndexRunner}. */
export interface IndexRunnerOptions {
  binaryPath: string;
  root: string;
  configPath?: string;
  timeoutMs?: number;
  exec?: ExecCommand;
  spawnChild?: SpawnChild;
}

const DEFAULT_TIMEOUT_MS = 5000;
const KILL_WAIT_MS = 2000;
const MAX_OUTPUT_BUFFER = 1 << 20;

/** Runs `teammate status --json` and `teammate index` for the diagnostics layer. */
export class IndexRunner implements IndexService {
  private current?: ChildProcess;
  private pendingReject?: (error: Error) => void;

  constructor(private readonly options: IndexRunnerOptions) {}

  /** Returns the parsed freshness payload, or `undefined` when the command fails. */
  async check(): Promise<IndexFreshness | undefined> {
    const result = await this.execCommand(
      this.options.binaryPath,
      ["status", this.options.root, "--json", ...this.configArgs()],
      { cwd: this.options.root, timeoutMs: this.options.timeoutMs ?? DEFAULT_TIMEOUT_MS },
    );
    if (result.code !== 0) {
      return undefined;
    }
    return parseIndexFreshness(result.stdout);
  }

  /** Runs `teammate index`, streaming its output to `onOutput`. */
  index(onOutput: (line: string) => void): Promise<void> {
    if (this.current) {
      return Promise.reject(new Error("indexing is already running"));
    }
    const args = ["index", this.options.root, ...this.configArgs()];
    return new Promise<void>((resolve, reject) => {
      let settled = false;
      const finish = (error?: Error): void => {
        if (settled) {
          return;
        }
        settled = true;
        this.current = undefined;
        this.pendingReject = undefined;
        if (error) {
          reject(error);
        } else {
          resolve();
        }
      };

      const child = this.spawnChild(this.options.binaryPath, args, { cwd: this.options.root });
      this.current = child;
      this.pendingReject = finish;

      child.stdout?.on("data", (chunk: Buffer) => onOutput(chunk.toString()));
      child.stderr?.on("data", (chunk: Buffer) => onOutput(chunk.toString()));
      child.on("error", (error) => finish(error));
      child.on("exit", (code, signal) => {
        if (code === 0) {
          finish();
          return;
        }
        finish(new Error(`teammate index exited (code=${code ?? "null"}, signal=${signal ?? "none"})`));
      });
    });
  }

  /** Stops a running `teammate index`; the pending promise rejects with `cancelled`. */
  cancel(): void {
    const child = this.current;
    if (!child) {
      return;
    }
    const reject = this.pendingReject;
    child.kill();
    const timer = setTimeout(() => child.kill("SIGKILL"), KILL_WAIT_MS);
    timer.unref();
    this.current = undefined;
    reject?.(new Error("cancelled"));
  }

  /** Cancels any running index and releases the runner. */
  dispose(): void {
    this.cancel();
  }

  private configArgs(): string[] {
    return this.options.configPath ? ["--config", this.options.configPath] : [];
  }

  private execCommand(command: string, args: string[], options: ExecOptions): Promise<CommandResult> {
    if (this.options.exec) {
      return this.options.exec(command, args, options);
    }
    return execOnce(command, args, options);
  }

  private spawnChild(command: string, args: string[], options: { cwd: string }): ChildProcess {
    if (this.options.spawnChild) {
      return this.options.spawnChild(command, args, options);
    }
    return spawn(command, args, { cwd: options.cwd, stdio: ["ignore", "pipe", "pipe"] });
  }
}

/** Default one-shot execution: `execFile` with no shell and a hard timeout. */
function execOnce(command: string, args: string[], options: ExecOptions): Promise<CommandResult> {
  return new Promise((resolve) => {
    execFile(
      command,
      args,
      { cwd: options.cwd, timeout: options.timeoutMs, maxBuffer: MAX_OUTPUT_BUFFER },
      (error, stdout, stderr) => {
        resolve({ stdout, stderr, code: exitCodeOf(error) });
      },
    );
  });
}

/** Maps an `execFile` error to a process exit code. */
function exitCodeOf(error: unknown): number {
  if (!error) {
    return 0;
  }
  const code = (error as { code?: unknown }).code;
  return typeof code === "number" ? code : 1;
}
