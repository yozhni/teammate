import assert from "node:assert/strict";
import { test } from "node:test";
import {
  diagnosticMessage,
  formatTimestamp,
  indexState,
  parseIndexFreshness,
  statusPresentation,
  type IndexFreshness,
} from "../diagnostics/freshness";

function payload(index: unknown): string {
  return JSON.stringify({ config: { path: "", model: "qwen2.5:3b" }, index });
}

const fresh: IndexFreshness = {
  exists: true,
  index_path: "/work/repo/.teammate/index",
  indexed_at: "2026-12-01T10:00:00Z",
  newest_source: "2026-12-01T09:00:00Z",
  source_files: 12,
  stale: false,
};

test("parses a complete fresh payload", () => {
  assert.deepEqual(parseIndexFreshness(payload(fresh)), fresh);
});

test("parses a missing index", () => {
  const parsed = parseIndexFreshness(
    payload({ exists: false, index_path: "/w/.teammate/index", source_files: 0, stale: false }),
  );
  assert.ok(parsed);
  assert.equal(parsed?.exists, false);
  assert.equal(parsed?.indexed_at, undefined);
});

test("parses a stale index with ISO timestamps", () => {
  const parsed = parseIndexFreshness(
    payload({
      exists: true,
      index_path: "/w/.teammate/index",
      indexed_at: "2026-12-01T10:00:00.123456789+08:00",
      newest_source: "2026-12-01T11:00:00Z",
      source_files: 3,
      stale: true,
    }),
  );
  assert.equal(parsed?.stale, true);
  assert.equal(parsed?.newest_source, "2026-12-01T11:00:00Z");
});

test("rejects malformed JSON", () => {
  assert.equal(parseIndexFreshness("not json"), undefined);
});

test("rejects a payload without an index section", () => {
  assert.equal(parseIndexFreshness(JSON.stringify({ config: {} })), undefined);
  assert.equal(parseIndexFreshness(JSON.stringify([])), undefined);
  assert.equal(parseIndexFreshness("null"), undefined);
});

test("rejects a payload with wrong field types", () => {
  for (const broken of [
    { exists: "yes", index_path: "/w", source_files: 1, stale: false },
    { exists: true, index_path: 7, source_files: 1, stale: false },
    { exists: true, index_path: "/w", source_files: "1", stale: false },
    { exists: true, index_path: "/w", source_files: 1, stale: "no" },
  ]) {
    assert.equal(parseIndexFreshness(payload(broken)), undefined, JSON.stringify(broken));
  }
});

test("classifies the three states", () => {
  assert.equal(indexState({ ...fresh, stale: false }), "ok");
  assert.equal(indexState({ ...fresh, stale: true }), "stale");
  assert.equal(indexState({ ...fresh, exists: false }), "missing");
});

test("formats ISO timestamps for the diagnostic", () => {
  assert.equal(formatTimestamp("2026-12-01T10:42:00Z"), "2026-12-01 10:42");
  assert.equal(formatTimestamp(undefined), "unknown");
  assert.equal(formatTimestamp("not-a-time"), "not-a-time");
});

test("builds a message that names the action", () => {
  const missing = diagnosticMessage({ ...fresh, exists: false });
  assert.match(missing, /no index/);
  assert.match(missing, /Index Now/);

  const stale = diagnosticMessage({ ...fresh, stale: true });
  assert.match(stale, /older than the source tree/);
  assert.match(stale, /2026-12-01 10:00/);
  assert.match(stale, /2026-12-01 09:00/);
  assert.match(stale, /Index Now/);
});

test("a fresh index never overrides the status bar", () => {
  assert.equal(statusPresentation(fresh), undefined);
  assert.equal(statusPresentation(undefined), undefined);
});

test("a problem state overrides the status bar", () => {
  const missing = statusPresentation({ ...fresh, exists: false });
  assert.deepEqual(missing?.text, "$(warning) TeamMate: no index");

  const stale = statusPresentation({ ...fresh, stale: true });
  assert.deepEqual(stale?.text, "$(warning) TeamMate: index stale");
});
