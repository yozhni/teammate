import assert from "node:assert/strict";
import { test } from "node:test";
import { McpClient, textOf } from "../mcp/client";
import type { Transport } from "../mcp/transport";

interface SentMessage {
  jsonrpc: string;
  id?: number;
  method?: string;
  params?: Record<string, unknown>;
}

class FakeTransport implements Transport {
  readonly sent: string[] = [];
  stderr = "";
  private readonly lineHandlers: Array<(line: string) => void> = [];
  private readonly exitHandlers: Array<(code: number | null, signal: NodeJS.Signals | null) => void> = [];

  sentMessages(): SentMessage[] {
    return this.sent.map((line) => JSON.parse(line) as SentMessage);
  }

  send(line: string): void {
    this.sent.push(line);
  }

  onLine(handler: (line: string) => void): void {
    this.lineHandlers.push(handler);
  }

  onExit(handler: (code: number | null, signal: NodeJS.Signals | null) => void): void {
    this.exitHandlers.push(handler);
  }

  kill(): boolean {
    return true;
  }

  stderrTail(): string {
    return this.stderr;
  }

  emitJson(message: unknown): void {
    for (const handler of this.lineHandlers) {
      handler(JSON.stringify(message));
    }
  }

  emitLine(line: string): void {
    for (const handler of this.lineHandlers) {
      handler(line);
    }
  }

  emitExit(code: number | null, signal: NodeJS.Signals | null): void {
    for (const handler of this.exitHandlers) {
      handler(code, signal);
    }
  }
}

test("initialize sends the handshake and the initialized notification", async () => {
  const transport = new FakeTransport();
  const client = new McpClient(transport);
  const pending = client.initialize(1000);
  const [initialize] = transport.sentMessages();

  assert.equal(initialize.method, "initialize");
  assert.equal(initialize.params?.protocolVersion, "2025-06-18");

  transport.emitJson({ jsonrpc: "2.0", id: initialize.id, result: { protocolVersion: "2025-06-18" } });
  assert.deepEqual(await pending, { protocolVersion: "2025-06-18" });

  const messages = transport.sentMessages();
  assert.equal(messages.length, 2);
  assert.equal(messages[1].method, "notifications/initialized");
  assert.equal(messages[1].id, undefined);
});

test("listTools returns and remembers tools", async () => {
  const transport = new FakeTransport();
  const client = new McpClient(transport, 1000);
  const pending = client.listTools();
  const [request] = transport.sentMessages();
  assert.equal(request.method, "tools/list");

  transport.emitJson({
    jsonrpc: "2.0",
    id: request.id,
    result: { tools: [{ name: "find_definition" }, { name: "search" }] },
  });

  assert.deepEqual(await pending, [{ name: "find_definition" }, { name: "search" }]);
  assert.equal(client.knownTools().length, 2);
});

test("callTool forwards the arguments and textOf joins text parts", async () => {
  const transport = new FakeTransport();
  const client = new McpClient(transport, 1000);
  const pending = client.callTool("find_definition", { name: "Command" });
  const [request] = transport.sentMessages();
  assert.equal(request.method, "tools/call");
  assert.deepEqual(request.params, { name: "find_definition", arguments: { name: "Command" } });

  transport.emitJson({
    jsonrpc: "2.0",
    id: request.id,
    result: {
      content: [
        { type: "text", text: "Graph definitions:" },
        { type: "text", text: "- Command [type] command.go:50-260" },
      ],
    },
  });

  assert.equal(textOf(await pending), "Graph definitions:\n- Command [type] command.go:50-260");
});

test("a request that gets no reply times out", async () => {
  const transport = new FakeTransport();
  const client = new McpClient(transport, 20);
  await assert.rejects(client.listTools(), /tools\/list timed out after 20 ms/);
});

test("close rejects every pending request", async () => {
  const transport = new FakeTransport();
  const client = new McpClient(transport, 1000);
  const first = client.listTools();
  const second = client.initialize(1000);
  client.close(new Error("gone"));

  await assert.rejects(first, /gone/);
  await assert.rejects(second, /gone/);
});

test("a process exit rejects pending requests and names stderr", async () => {
  const transport = new FakeTransport();
  transport.stderr = "port already in use";
  const client = new McpClient(transport, 1000);
  const pending = client.initialize(1000);

  transport.emitExit(1, null);

  await assert.rejects(pending, /teammate serve exited \(code=1, signal=none\).*port already in use/s);
});

test("a non-JSON line is logged and ignored", async () => {
  const logs: string[] = [];
  const transport = new FakeTransport();
  const client = new McpClient(transport, 1000, (line) => logs.push(line));
  const pending = client.listTools();
  const [request] = transport.sentMessages();

  transport.emitLine("this is not json");
  assert.match(logs[0] ?? "", /ignoring non-JSON line: this is not json/);

  transport.emitJson({ jsonrpc: "2.0", id: request.id, result: { tools: [] } });
  assert.deepEqual(await pending, []);
});

test("a JSON-RPC error rejects with the server message", async () => {
  const transport = new FakeTransport();
  const client = new McpClient(transport, 1000);
  const pending = client.listTools();
  const [request] = transport.sentMessages();

  transport.emitJson({ jsonrpc: "2.0", id: request.id, error: { code: -32601, message: "method not found" } });

  await assert.rejects(pending, /method not found/);
});

test("a response for an unknown id is ignored", () => {
  const transport = new FakeTransport();
  const client = new McpClient(transport, 1000);
  transport.emitJson({ jsonrpc: "2.0", id: 999, result: { tools: [] } });
  assert.deepEqual(client.knownTools(), []);
});
