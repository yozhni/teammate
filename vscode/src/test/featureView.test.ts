import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as path from "node:path";
import test from "node:test";
import { describeEvent, planLines, renderFeatureHtml, reportLines } from "../feature/view";
import type { FeaturePlan, FeatureReport } from "../feature/protocol";

const PLAN: FeaturePlan = {
  requirement: "Add Sub",
  summary: "add Sub and a visible test",
  files: ["calc/calc.go"],
  tests: [{ path: "calc/sub_test.go", name: "sub" }],
  risks: ["none"],
};

test("renders a webview shell with a nonce-scoped CSP and both media URIs", () => {
  const html = renderFeatureHtml({
    scriptUri: "vscode-webview://x/media/feature.js",
    styleUri: "vscode-webview://x/media/feature.css",
    cspSource: "vscode-webview://x",
    nonce: "abc123",
  });
  assert.match(html, /script-src 'nonce-abc123'/);
  assert.match(html, /style-src vscode-webview:\/\/x/);
  assert.match(html, /src="vscode-webview:\/\/x\/media\/feature\.js"/);
  assert.match(html, /id="approval-summary"/);
  assert.match(html, /id="approve"/);
  assert.match(html, /id="reject"/);
  assert.match(html, /id="report"/);
});

test("describes each measured event without model prose", () => {
  assert.equal(
    describeEvent({ type: "worktree", data: { branch: "teammate/add-sub", path: "/tmp/wt" } }),
    "Worktree teammate/add-sub at /tmp/wt",
  );
  assert.equal(describeEvent({ type: "baseline", data: { exit_code: 1 } }), "Baseline: exit 1");
  assert.equal(describeEvent({ type: "test", data: { exit_code: 0 } }), "Test: exit 0");
  assert.equal(describeEvent({ type: "edit", data: { path: "calc/calc.go" } }), "Edit: calc/calc.go");
  assert.equal(describeEvent({ type: "refused", data: "path escapes the root" }), "Refused: path escapes the root");
  assert.equal(
    describeEvent({ type: "model", data: { stage: "plan", duration: 71_000_000_000 } }),
    "Model plan: 71s",
  );
  assert.equal(describeEvent({ type: "push", data: { error: "no remote" } }), "Push failed: no remote");
});

test("the approval card lists the visible tests, files and risks", () => {
  const lines = planLines(PLAN);
  const text = lines.join("\n");
  assert.match(text, /Visible acceptance tests:/);
  assert.match(text, /calc\/sub_test\.go \(sub\)/);
  assert.match(text, /Expected files:/);
  assert.match(text, /calc\/calc\.go/);
  assert.match(text, /Risks:/);
});

test("a green report renders the measured sections in order", () => {
  const report: FeatureReport = {
    status: "green",
    branch: "teammate/add-sub",
    test_command: ["go", "test", "./..."],
    test_exit: 0,
    files: [{ path: "calc/calc.go", created: false, bytes: 140 }],
    diff_stat: " calc/calc.go | 4 ++++",
    commit: { hash: "abc123" },
    push: { branch: "teammate/add-sub", remote: "origin" },
  };
  const text = reportLines(report).join("\n");
  assert.match(text, /Status: green/);
  assert.match(text, /Tests: go test \.\/\.\.\. \(exit 0\)/);
  assert.match(text, /- calc\/calc\.go \(modified, 140 bytes\)/);
  assert.match(text, /Commit: abc123/);
  assert.match(text, /Push: teammate\/add-sub -> origin/);
});

test("a run without a report shows the error instead of an empty panel", () => {
  assert.deepEqual(reportLines(undefined, "model reply is not valid JSON"), [
    "No report was produced.",
    "",
    "model reply is not valid JSON",
  ]);
});

test("the webview script never assigns HTML", () => {
  const script = readFileSync(path.join(__dirname, "..", "..", "media", "feature.js"), "utf8");
  assert.equal(/innerHTML|outerHTML|insertAdjacentHTML|document\.write/.test(script), false);
  assert.match(script, /textContent/);
  assert.match(script, /postMessage\(\{ type: "ready" \}\)/);
});
