/**
 * Wire types for `teammate feature --json`.
 *
 * The CLI emits one JSON object per line on stdout: progress events, one
 * approval_request per manual plan, and a final report. The extension answers
 * each approval_request with one approval line on stdin. Nothing else may be
 * written to the child's stdin.
 */

/** One visible acceptance test in a plan. */
export interface FeatureTest {
  path: string;
  name: string;
  content?: string;
}

/** The reviewed artefact between requirement and code. */
export interface FeaturePlan {
  requirement: string;
  summary: string;
  files?: string[];
  interfaces?: string[];
  tests?: FeatureTest[];
  risks?: string[];
  max_files?: number;
  max_steps?: number;
  budget_minutes?: number;
}

/** One measured file change in a report. */
export interface FileChange {
  path: string;
  snapshot_id?: string;
  hash?: string;
  bytes?: number;
  created?: boolean;
}

/** The review surface; every verdict comes from the CLI's measurements. */
export interface FeatureReport {
  requirement?: string;
  branch?: string;
  worktree?: string;
  plan?: FeaturePlan;
  tests?: string[];
  files?: FileChange[];
  test_command?: string[];
  test_exit?: number;
  test_output?: string;
  test_output_truncated?: boolean;
  test_timed_out?: boolean;
  diff_stat?: string;
  commit?: { hash?: string; message?: string };
  push?: { branch?: string; remote?: string };
  push_error?: string;
  status?: string;
  model_claim?: string;
  risks?: string[];
  duration?: number;
}

/** One progress event from the pipeline. */
export interface FeatureEvent {
  type: string;
  time?: string;
  data?: unknown;
}

/** A manual-plan review request; answer it with `approvalLine`. */
export interface ApprovalRequest {
  type: "approval_request";
  id: string;
  summary: string;
  plan: FeaturePlan;
}

/** The final record of a run, with the run error when there was one. */
export interface ReportRecord {
  type: "report";
  report?: FeatureReport;
  error?: string;
}

/** Any parsed line from the child. */
export type FeatureRecord = FeatureEvent | ApprovalRequest | ReportRecord;

/** Builds the stdin line that answers one approval_request. */
export function approvalLine(id: string, approve: boolean, reason?: string): string {
  const response: { type: "approval"; id: string; approve: boolean; reason?: string } = {
    type: "approval",
    id,
    approve,
  };
  if (reason !== undefined && reason !== "") {
    response.reason = reason;
  }
  return JSON.stringify(response) + "\n";
}

/** Reports whether a record is an approval request. */
export function isApprovalRequest(record: FeatureRecord): record is ApprovalRequest {
  return record.type === "approval_request" && typeof (record as ApprovalRequest).id === "string";
}

/** Reports whether a record is the final report. */
export function isReportRecord(record: FeatureRecord): record is ReportRecord {
  return record.type === "report" && "report" in record;
}
