/** Checks the host suite must report before the parent accepts a run. */
export const HOST_CHECKS = [
  "activation",
  "commands",
  "handshake",
  "codelens",
  "hover",
  "cache",
  "fallback",
  "diagnostics",
  "indexnow",
] as const;

/**
 * Parses the suite result file written after the last in-host assertion.
 * Throws when the run produced no usable evidence.
 */
export function parseSuiteResult(raw: string): string[] {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    throw new Error("the host suite result is not valid JSON");
  }
  if (typeof parsed !== "object" || parsed === null || !("checks" in parsed)) {
    throw new Error("the host suite result has no checks");
  }
  const checks = (parsed as { checks?: unknown }).checks;
  if (!Array.isArray(checks) || checks.some((check) => typeof check !== "string")) {
    throw new Error("the host suite checks are not a string array");
  }
  return checks as string[];
}

/** Returns the required checks the suite did not report. */
export function missingChecks(actual: readonly string[]): string[] {
  const seen = new Set(actual);
  return HOST_CHECKS.filter((check) => !seen.has(check));
}
