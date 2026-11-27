/** Splits a growing buffer into complete newline-delimited lines. */
export function takeLines(buffer: string): { lines: string[]; rest: string } {
  const parts = buffer.split("\n");
  const rest = parts.pop() ?? "";
  const lines = parts.map((line) => (line.endsWith("\r") ? line.slice(0, -1) : line));
  return { lines, rest };
}

/** Encodes one JSON-RPC message as a single newline-terminated frame. */
export function encodeMessage(message: object): string {
  return `${JSON.stringify(message)}\n`;
}
