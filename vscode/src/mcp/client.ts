import { encodeMessage } from "./framing";
import type { Transport } from "./transport";

/** One tool as returned by `tools/list`. */
export interface McpTool {
  name: string;
  description?: string;
  inputSchema?: unknown;
}

/** Result of `tools/call`; content is passed through as the server sent it. */
export interface ToolCallResult {
  content?: Array<{ type: string; text?: string }>;
  isError?: boolean;
}

interface PendingRequest {
  resolve: (value: unknown) => void;
  reject: (error: Error) => void;
  timer: ReturnType<typeof setTimeout>;
}

interface JsonRpcResponse {
  id?: number;
  result?: unknown;
  error?: { code?: number; message?: string };
}

const PROTOCOL_VERSION = "2025-06-18";
const CLIENT_INFO = { name: "teammate-vscode", version: "0.1.0" };

/** A small MCP client: one in-flight map, per-request timeouts, no retries. */
export class McpClient {
  private nextId = 1;
  private readonly pending = new Map<number, PendingRequest>();
  private closed = false;
  private tools: McpTool[] = [];

  constructor(
    private readonly transport: Transport,
    private readonly requestTimeoutMs = 30000,
    private readonly log: (line: string) => void = () => undefined,
  ) {
    transport.onLine((line) => this.handleLine(line));
    transport.onExit((code, signal) => {
      this.close(
        new Error(
          `teammate serve exited (code=${code ?? "null"}, signal=${signal ?? "none"})${this.stderrSuffix()}`,
        ),
      );
    });
  }

  /** Performs the MCP handshake and the initialized notification. */
  async initialize(timeoutMs = this.requestTimeoutMs): Promise<{ protocolVersion: string }> {
    const result = (await this.request(
      "initialize",
      { protocolVersion: PROTOCOL_VERSION, capabilities: {}, clientInfo: CLIENT_INFO },
      timeoutMs,
    )) as { protocolVersion?: string };

    this.transport.send(encodeMessage({ jsonrpc: "2.0", method: "notifications/initialized", params: {} }));
    return { protocolVersion: result.protocolVersion ?? "" };
  }

  /** Lists the server's tools and remembers them for status display. */
  async listTools(): Promise<McpTool[]> {
    const result = (await this.request("tools/list", {}, this.requestTimeoutMs)) as { tools?: McpTool[] };
    this.tools = result.tools ?? [];
    return this.tools;
  }

  /** Returns the tools from the last successful `tools/list`. */
  knownTools(): McpTool[] {
    return this.tools;
  }

  /** Calls one tool and returns the raw result. */
  async callTool(
    name: string,
    args: Record<string, unknown>,
    timeoutMs = this.requestTimeoutMs,
  ): Promise<ToolCallResult> {
    return (await this.request("tools/call", { name, arguments: args }, timeoutMs)) as ToolCallResult;
  }

  /** Rejects every pending request and refuses further sends. */
  close(reason?: Error): void {
    if (this.closed) {
      return;
    }
    this.closed = true;
    for (const [id, pending] of this.pending) {
      clearTimeout(pending.timer);
      pending.reject(reason ?? new Error("MCP client closed"));
      this.pending.delete(id);
    }
  }

  private request(method: string, params: unknown, timeoutMs: number): Promise<unknown> {
    if (this.closed) {
      return Promise.reject(new Error(`MCP client is closed; cannot send ${method}`));
    }
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`${method} timed out after ${timeoutMs} ms${this.stderrSuffix()}`));
      }, timeoutMs);
      this.pending.set(id, { resolve, reject, timer });
      this.transport.send(encodeMessage({ jsonrpc: "2.0", id, method, params }));
    });
  }

  private handleLine(line: string): void {
    let message: JsonRpcResponse;
    try {
      message = JSON.parse(line) as JsonRpcResponse;
    } catch {
      this.log(`ignoring non-JSON line: ${line.slice(0, 200)}`);
      return;
    }
    if (message.id === undefined) {
      return;
    }
    const pending = this.pending.get(message.id);
    if (!pending) {
      return;
    }
    this.pending.delete(message.id);
    clearTimeout(pending.timer);
    if (message.error) {
      pending.reject(new Error(message.error.message ?? `MCP error ${message.error.code ?? "unknown"}`));
      return;
    }
    pending.resolve(message.result);
  }

  private stderrSuffix(): string {
    const tail = this.transport.stderrTail().trim();
    return tail === "" ? "" : `; stderr: ${tail.slice(-400)}`;
  }
}

/** Joins the text parts of a tool result. */
export function textOf(result: ToolCallResult): string {
  return (result.content ?? [])
    .filter((part) => part.type === "text" && typeof part.text === "string")
    .map((part) => part.text)
    .join("\n");
}
