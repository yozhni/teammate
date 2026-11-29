/** One definition parsed from a `find_definition` tool result. */
export interface DefinitionLocation {
  readonly name: string;
  readonly kind: string;
  readonly path: string;
  readonly startLine: number;
  readonly endLine: number;
}

/** Input for the Markdown hover body. */
export interface HoverInput {
  readonly name: string;
  readonly kind: string;
  readonly relativePath: string;
  readonly startLine: number;
  readonly endLine: number;
  readonly lines: readonly string[];
  readonly languageId: string;
  readonly maxLines?: number;
}

const GRAPH_DEFINITION = /^- (.+?) \[(.+?)\] (.+):(\d+)-(\d+)\s*$/;
const SEARCH_RESULT = /^\d+\. (.+):(\d+)-(\d+) \[(.+?)\] (.+?) \(score: [\d.]+\s*\)\s*$/;

/**
 * Parses the first definition from either `find_definition` format:
 * the graph list (`- Name [kind] path:start-end`) or the numbered search
 * results (`1. path:start-end [kind] Name (score: …)`).
 */
export function parseDefinition(text: string): DefinitionLocation | undefined {
  for (const line of text.split(/\r?\n/)) {
    const graph = GRAPH_DEFINITION.exec(line);
    if (graph) {
      return {
        name: graph[1],
        kind: graph[2],
        path: graph[3],
        startLine: Number(graph[4]),
        endLine: Number(graph[5]),
      };
    }

    const search = SEARCH_RESULT.exec(line);
    if (search) {
      return {
        name: search[5],
        kind: search[4],
        path: search[1],
        startLine: Number(search[2]),
        endLine: Number(search[3]),
      };
    }
  }
  return undefined;
}

/** Strips a project-root prefix without touching a sibling like `/repo2`. */
export function stripRoot(filePath: string, root: string): string {
  const cleanRoot = root.replace(/[\\/]+$/, "");
  if (cleanRoot === "") {
    return filePath;
  }
  for (const separator of ["/", "\\"]) {
    const prefix = cleanRoot + separator;
    if (filePath.startsWith(prefix)) {
      return filePath.slice(prefix.length);
    }
  }
  return filePath;
}

/**
 * Reports whether `filePath` is the root itself or lives below it. Used to keep
 * hover requests inside the indexed workspace; a sibling `/repo2` does not
 * match `/repo`. Comparison is case-sensitive, matching POSIX paths.
 */
export function isInsideRoot(filePath: string, root: string): boolean {
  const cleanRoot = root.replace(/[\\/]+$/, "");
  if (cleanRoot === "") {
    return false;
  }
  if (filePath === cleanRoot) {
    return true;
  }
  for (const separator of ["/", "\\"]) {
    if (filePath.startsWith(cleanRoot + separator)) {
      return true;
    }
  }
  return false;
}

/**
 * Returns up to `maxLines` source lines for a 1-based definition range. The
 * range is clamped to the file and to the cap.
 */
export function snippet(
  lines: readonly string[],
  startLine: number,
  endLine: number,
  maxLines = 20,
): string[] {
  const start = Math.max(0, startLine - 1);
  const wantedEnd = Math.max(startLine, endLine);
  const end = Math.min(lines.length, wantedEnd, start + maxLines);
  return lines.slice(start, end);
}

/**
 * Builds the hover Markdown: a title, the relative location and up to
 * `maxLines` source lines in a fenced block. Returns an empty string when the
 * range falls outside the file, so the caller can fall back to the built-in
 * hover.
 */
export function hoverMarkdown(input: HoverInput): string {
  const body = snippet(input.lines, input.startLine, input.endLine, input.maxLines);
  if (body.length === 0) {
    return "";
  }
  const where =
    input.startLine === input.endLine
      ? `${input.relativePath}:${input.startLine}`
      : `${input.relativePath}:${input.startLine}-${input.endLine}`;
  const fence = "```";
  return [
    `**${input.name}** — ${input.kind}`,
    where,
    fence + input.languageId,
    ...body,
    fence,
  ].join("\n");
}

/** Builds the cache key for one document version and symbol. */
export function hoverCacheKey(uri: string, version: number, word: string): string {
  return `${uri}\n${version}\n${word}`;
}
