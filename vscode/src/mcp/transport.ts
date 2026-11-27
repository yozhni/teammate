import type { ChildProcess } from "node:child_process";
import { takeLines } from "./framing";

/** Minimal stdio transport: newline-delimited frames out, lines in. */
export interface Transport {
  /** Writes one already-encoded frame. */
  send(line: string): void;
  /** Registers a handler for complete stdout lines. */
  onLine(handler: (line: string) => void): void;
  /** Registers a handler for process exit. */
  onExit(handler: (code: number | null, signal: NodeJS.Signals | null) => void): void;
  /** Sends a signal to the child. */
  kill(signal?: NodeJS.Signals): boolean;
  /** Returns the bounded tail of stderr for error messages. */
  stderrTail(): string;
}

const MAX_STDERR_CHARS = 8192;

/** Wraps a child process in the line-based transport the client speaks. */
export function childTransport(child: ChildProcess): Transport {
  const lineHandlers: Array<(line: string) => void> = [];
  const exitHandlers: Array<(code: number | null, signal: NodeJS.Signals | null) => void> = [];
  let stdoutBuffer = "";
  let stderr = "";

  child.stdout?.setEncoding("utf8");
  child.stdout?.on("data", (chunk: string) => {
    const { lines, rest } = takeLines(stdoutBuffer + chunk);
    stdoutBuffer = rest;
    for (const line of lines) {
      if (line.trim() === "") {
        continue;
      }
      for (const handler of lineHandlers) {
        handler(line);
      }
    }
  });
  child.stderr?.setEncoding("utf8");
  child.stderr?.on("data", (chunk: string) => {
    stderr = (stderr + chunk).slice(-MAX_STDERR_CHARS);
  });
  child.on("exit", (code, signal) => {
    for (const handler of exitHandlers) {
      handler(code, signal);
    }
  });

  return {
    send(line: string): void {
      if (child.stdin && !child.stdin.destroyed) {
        child.stdin.write(line);
      }
    },
    onLine(handler: (line: string) => void): void {
      lineHandlers.push(handler);
    },
    onExit(handler: (code: number | null, signal: NodeJS.Signals | null) => void): void {
      exitHandlers.push(handler);
    },
    kill(signal: NodeJS.Signals = "SIGTERM"): boolean {
      return child.kill(signal);
    },
    stderrTail(): string {
      return stderr;
    },
  };
}
