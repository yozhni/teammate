import { spawn, type ChildProcess, type SpawnOptions } from "node:child_process";
import { McpClient, type McpTool, type ToolCallResult } from "./client";
import { childTransport, type Transport } from "./transport";

/** Lifecycle states shown in the status bar. */
export type ServerState = "stopped" | "starting" | "ready" | "failed";

/** Receives every state transition. */
export type StateListener = (state: ServerState, detail?: string) => void;

/** Construction options; spawn and transport are injectable for tests. */
export interface ServerManagerOptions {
  binaryPath: string;
  root: string;
  configPath?: string;
  handshakeTimeoutMs?: number;
  stopTimeoutMs?: number;
  log?: (line: string) => void;
  spawnChild?: (command: string, args: string[], options: SpawnOptions) => ChildProcess;
  transportFor?: (child: ChildProcess) => Transport;
}

const DEFAULT_HANDSHAKE_TIMEOUT_MS = 60000;
const DEFAULT_STOP_TIMEOUT_MS = 5000;
const KILL_WAIT_MS = 1000;
const MAX_RESTARTS = 1;

/**
 * Owns one `teammate serve --transport stdio` child: spawn, handshake, tool
 * calls, one restart after an unexpected exit, and a SIGTERM→SIGKILL stop.
 */
export class ServerManager {
  private state: ServerState = "stopped";
  private detail = "";
  private client?: McpClient;
  private transport?: Transport;
  private child?: ChildProcess;
  private restarts = 0;
  private stopping = false;
  private exited = false;
  private starting?: Promise<void>;
  private readonly listeners: StateListener[] = [];
  private readonly exitResolvers: Array<() => void> = [];

  constructor(private readonly options: ServerManagerOptions) {}

  /** Registers a listener for every state transition. */
  onStateChange(listener: StateListener): void {
    this.listeners.push(listener);
  }

  /** Returns the current lifecycle state. */
  currentState(): ServerState {
    return this.state;
  }

  /** Returns the detail attached to the current state. */
  currentDetail(): string {
    return this.detail;
  }

  /** Returns the tools from the last successful handshake. */
  tools(): McpTool[] {
    return this.client?.knownTools() ?? [];
  }

  /** Starts the server if it is not already running or starting. */
  start(): Promise<void> {
    if (this.state === "ready") {
      return Promise.resolve();
    }
    if (this.starting) {
      return this.starting;
    }
    this.restarts = 0;
    this.stopping = false;
    this.starting = this.launch().finally(() => {
      this.starting = undefined;
    });
    return this.starting;
  }

  /** Stops the server, escalating to SIGKILL if SIGTERM is ignored. */
  async stop(): Promise<void> {
    if (this.state === "stopped" && !this.transport) {
      return;
    }
    this.stopping = true;
    await this.shutdown();
    this.stopping = false;
    this.setState("stopped");
  }

  /** Calls one MCP tool; fails fast when the server is not ready. */
  async callTool(
    name: string,
    args: Record<string, unknown>,
    timeoutMs?: number,
  ): Promise<ToolCallResult> {
    if (this.state !== "ready" || !this.client) {
      throw new Error(`teammate server is ${this.state}; cannot call ${name}`);
    }
    return this.client.callTool(name, args, timeoutMs);
  }

  private async launch(): Promise<void> {
    this.setState("starting", "spawning teammate serve");
    const args = ["serve", this.options.root, "--transport", "stdio"];
    if (this.options.configPath) {
      args.push("--config", this.options.configPath);
    }

    const spawnChild = this.options.spawnChild ?? spawn;
    const child = spawnChild(this.options.binaryPath, args, {
      cwd: this.options.root,
      stdio: ["pipe", "pipe", "pipe"],
    });
    this.child = child;

    const transport = (this.options.transportFor ?? childTransport)(child);
    this.transport = transport;
    this.exited = false;
    const timeoutMs = this.options.handshakeTimeoutMs ?? DEFAULT_HANDSHAKE_TIMEOUT_MS;
    const client = new McpClient(transport, timeoutMs, this.log);
    this.client = client;
    transport.onExit((code, signal) => this.handleExit(code, signal));

    try {
      await client.initialize(timeoutMs);
      await client.listTools();
      this.setState("ready", `${client.knownTools().length} tools`);
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      this.stopping = true;
      await this.shutdown();
      this.stopping = false;
      this.setState("failed", message);
      throw error;
    }
  }

  private handleExit(code: number | null, signal: NodeJS.Signals | null): void {
    this.exited = true;
    const resolvers = this.exitResolvers.splice(0);
    for (const resolve of resolvers) {
      resolve();
    }
    if (this.stopping) {
      return;
    }

    this.client?.close(new Error("teammate serve exited"));
    if (this.restarts >= MAX_RESTARTS) {
      this.setState("failed", `server exited again (code=${code ?? "null"}, signal=${signal ?? "none"})`);
      return;
    }
    this.restarts++;
    this.setState("starting", "restarting after an unexpected exit");
    void this.launch().catch(() => undefined);
  }

  private async shutdown(): Promise<void> {
    this.client?.close(new Error("teammate server stopped"));
    if (!this.transport) {
      this.client = undefined;
      return;
    }

    this.exited = false;
    this.transport.kill("SIGTERM");
    const stopped = await this.waitForExit(this.options.stopTimeoutMs ?? DEFAULT_STOP_TIMEOUT_MS);
    if (!stopped) {
      this.transport.kill("SIGKILL");
      await this.waitForExit(KILL_WAIT_MS);
    }
    this.client = undefined;
    this.transport = undefined;
    this.child = undefined;
  }

  private waitForExit(timeoutMs: number): Promise<boolean> {
    if (this.exited) {
      return Promise.resolve(true);
    }
    return new Promise((resolve) => {
      const timer = setTimeout(() => resolve(false), timeoutMs);
      this.exitResolvers.push(() => {
        clearTimeout(timer);
        resolve(true);
      });
    });
  }

  private setState(state: ServerState, detail = ""): void {
    this.state = state;
    this.detail = detail;
    for (const listener of this.listeners) {
      try {
        listener(state, detail);
      } catch (error) {
        this.log(`state listener failed: ${error instanceof Error ? error.message : String(error)}`);
      }
    }
  }

  private log(line: string): void {
    this.options.log?.(line);
  }
}
