import type { FeatureEvent, FeaturePlan, FeatureReport } from "./protocol";

/** URIs and nonce needed to render the feature webview. */
export interface FeatureHtmlOptions {
  scriptUri: string;
  styleUri: string;
  cspSource: string;
  nonce: string;
}

/**
 * Renders the feature webview shell. All dynamic text is inserted by
 * `media/feature.js` with textContent, so the shell itself is static and the
 * only interpolated values are webview URIs and the nonce.
 */
export function renderFeatureHtml(options: FeatureHtmlOptions): string {
  return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta http-equiv="Content-Security-Policy"
        content="default-src 'none'; style-src ${options.cspSource}; script-src 'nonce-${options.nonce}';">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <link rel="stylesheet" href="${options.styleUri}">
  <title>TeamMate Feature</title>
</head>
<body>
  <header>
    <h1 id="requirement">Feature run</h1>
    <span id="state" class="state">starting</span>
  </header>
  <section id="approval" class="approval" hidden>
    <h2>Approve this plan?</h2>
    <pre id="approval-summary"></pre>
    <div class="actions">
      <button type="button" id="reject" class="secondary">Reject</button>
      <button type="button" id="approve">Approve and write</button>
    </div>
  </section>
  <section>
    <h2>Progress</h2>
    <ol id="events" class="events"></ol>
  </section>
  <section>
    <h2>Report</h2>
    <pre id="report" class="report">No report yet.</pre>
  </section>
  <div class="actions">
    <button type="button" id="cancel" class="secondary" hidden>Cancel run</button>
  </div>
  <script nonce="${options.nonce}" src="${options.scriptUri}"></script>
</body>
</html>`;
}

/** Formats one progress event as a single line for the event list. */
export function describeEvent(event: FeatureEvent): string {
  const data = event.data;
  switch (event.type) {
    case "worktree": {
      const value = asRecord(data);
      return `Worktree ${textOf(value, "branch") ?? ""} at ${textOf(value, "path") ?? ""}`.trim();
    }
    case "plan": {
      const plan = asRecord(data);
      return `Plan: ${textOf(plan, "summary") ?? "(no summary)"}`;
    }
    case "baseline":
    case "test": {
      const result = asRecord(data);
      const label = event.type === "baseline" ? "Baseline" : "Test";
      return `${label}: exit ${numberOf(result, "exit_code") ?? "?"}`;
    }
    case "edit":
      return `Edit: ${textOf(data, "path") ?? "(unknown)"}`;
    case "refused":
      return `Refused: ${typeof data === "string" ? data : "(unspecified)"}`;
    case "model": {
      const call = asRecord(data);
      const stage = textOf(call, "stage") ?? "model";
      const seconds = Math.round((numberOf(call, "duration") ?? 0) / 1e9);
      const err = textOf(call, "err");
      return `Model ${stage}: ${seconds}s${err ? ` (${err})` : ""}`;
    }
    case "commit":
      return `Commit: ${textOf(data, "hash") ?? "(unknown)"}`;
    case "push": {
      const value = asRecord(data);
      const error = textOf(value, "error");
      return error ? `Push failed: ${error}` : "Pushed";
    }
    default:
      return event.type;
  }
}

/** Lists the plan's visible tests and expected files for the approval card. */
export function planLines(plan: FeaturePlan): string[] {
  const lines: string[] = [];
  lines.push(`Plan: ${plan.summary || "(no summary)"}`);
  if (plan.tests && plan.tests.length > 0) {
    lines.push("", "Visible acceptance tests:");
    for (const test of plan.tests) {
      lines.push(`- ${test.path} (${test.name})`);
    }
  }
  if (plan.files && plan.files.length > 0) {
    lines.push("", "Expected files:");
    for (const file of plan.files) {
      lines.push(`- ${file}`);
    }
  }
  if (plan.risks && plan.risks.length > 0) {
    lines.push("", "Risks:");
    for (const risk of plan.risks) {
      lines.push(`- ${risk}`);
    }
  }
  return lines;
}

/** Renders the final measured report, or the run error when there is none. */
export function reportLines(report?: FeatureReport, error?: string): string[] {
  if (!report) {
    return error ? [`No report was produced.`, "", error] : ["No report was produced."];
  }
  const lines: string[] = [];
  lines.push(`Status: ${report.status ?? "unknown"}`);
  if (report.branch) {
    lines.push(`Branch: ${report.branch}`);
  }
  if (report.test_command && report.test_command.length > 0) {
    const timedOut = report.test_timed_out ? ", timed out" : "";
    lines.push(`Tests: ${report.test_command.join(" ")} (exit ${report.test_exit ?? "?"}${timedOut})`);
  }
  if (report.files && report.files.length > 0) {
    lines.push(`Files: ${report.files.length} changed`);
    for (const file of report.files) {
      lines.push(`- ${file.path} (${file.created ? "created" : "modified"}, ${file.bytes ?? 0} bytes)`);
    }
  }
  if (report.diff_stat && report.diff_stat.trim() !== "") {
    lines.push("", "Diff:", report.diff_stat.trimEnd());
  }
  if (report.commit?.hash) {
    lines.push(`Commit: ${report.commit.hash}`);
  }
  if (report.push?.branch) {
    lines.push(`Push: ${report.push.branch} -> ${report.push.remote ?? ""}`.trimEnd());
  } else if (report.push_error) {
    lines.push(`Push failed: ${report.push_error}; the branch stays local`);
  }
  if (report.risks && report.risks.length > 0) {
    lines.push("", "Risks:");
    for (const risk of report.risks) {
      lines.push(`- ${risk}`);
    }
  }
  if (error) {
    lines.push("", `Error: ${error}`);
  }
  return lines;
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  return typeof value === "object" && value !== null ? (value as Record<string, unknown>) : undefined;
}

function textOf(value: unknown, key: string): string | undefined {
  const record = asRecord(value);
  const field = record?.[key];
  return typeof field === "string" ? field : undefined;
}

function numberOf(value: unknown, key: string): number | undefined {
  const record = asRecord(value);
  const field = record?.[key];
  return typeof field === "number" ? field : undefined;
}
