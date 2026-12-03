/**
 * Pure helpers for index diagnostics. No `vscode` import: the editor glue is
 * in `indexStatus.ts`, so these functions are unit-tested without a host.
 */

/** The `index` section of a `teammate status --json` payload. */
export interface IndexFreshness {
  exists: boolean;
  index_path: string;
  indexed_at?: string;
  newest_source?: string;
  source_files: number;
  stale: boolean;
}

/** The condition the status bar and the Problems panel act on. */
export type IndexState = "ok" | "missing" | "stale";

/** A status bar presentation the extension applies while the index has a problem. */
export interface StatusPresentation {
  text: string;
  tooltip: string;
}

/**
 * Parses the `index` section of a `teammate status --json` payload. Returns
 * `undefined` for anything that is not a complete, well-typed payload, so a
 * broken binary produces no diagnostic instead of a misleading one.
 */
export function parseIndexFreshness(raw: string): IndexFreshness | undefined {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return undefined;
  }
  if (typeof parsed !== "object" || parsed === null) {
    return undefined;
  }
  const index = (parsed as { index?: unknown }).index;
  if (typeof index !== "object" || index === null) {
    return undefined;
  }
  const candidate = index as Partial<IndexFreshness>;
  if (
    typeof candidate.exists !== "boolean" ||
    typeof candidate.stale !== "boolean" ||
    typeof candidate.source_files !== "number" ||
    typeof candidate.index_path !== "string"
  ) {
    return undefined;
  }
  return {
    exists: candidate.exists,
    stale: candidate.stale,
    source_files: candidate.source_files,
    index_path: candidate.index_path,
    indexed_at: typeof candidate.indexed_at === "string" ? candidate.indexed_at : undefined,
    newest_source: typeof candidate.newest_source === "string" ? candidate.newest_source : undefined,
  };
}

/** Classifies a parsed payload. */
export function indexState(freshness: IndexFreshness): IndexState {
  if (!freshness.exists) {
    return "missing";
  }
  return freshness.stale ? "stale" : "ok";
}

/** Formats an ISO timestamp as `YYYY-MM-DD HH:MM`; anything else passes through. */
export function formatTimestamp(iso: string | undefined): string {
  if (!iso) {
    return "unknown";
  }
  const separator = iso.indexOf("T");
  if (separator <= 0 || iso.length < separator + 6) {
    return iso;
  }
  return `${iso.slice(0, separator)} ${iso.slice(separator + 1, separator + 6)}`;
}

/** Builds the one-line diagnostic message for a missing or stale index. */
export function diagnosticMessage(freshness: IndexFreshness): string {
  if (!freshness.exists) {
    return "TeamMate has no index for this workspace. Run “TeamMate: Index Now” to build one.";
  }
  return (
    `TeamMate's index is older than the source tree ` +
    `(indexed ${formatTimestamp(freshness.indexed_at)}, ` +
    `newest source ${formatTimestamp(freshness.newest_source)}). ` +
    `Run “TeamMate: Index Now” to rebuild it.`
  );
}

/**
 * Returns the status bar override for a problem state, or `undefined` when the
 * server state should show instead. A healthy index never overrides the status
 * bar, so the tool count stays visible.
 */
export function statusPresentation(freshness: IndexFreshness | undefined): StatusPresentation | undefined {
  if (!freshness || indexState(freshness) === "ok") {
    return undefined;
  }
  if (!freshness.exists) {
    return {
      text: "$(warning) TeamMate: no index",
      tooltip: "TeamMate has no index for this workspace. Run “TeamMate: Index Now”.",
    };
  }
  return {
    text: "$(warning) TeamMate: index stale",
    tooltip: diagnosticMessage(freshness),
  };
}
