import assert from "node:assert/strict";
import { test } from "node:test";
import { HOST_CHECKS, missingChecks, parseSuiteResult } from "./suiteResult";

test("parses a complete suite result", () => {
  const raw = JSON.stringify({ checks: [...HOST_CHECKS] });
  assert.deepEqual(parseSuiteResult(raw), [...HOST_CHECKS]);
});

test("rejects unusable suite results", () => {
  const cases = [
    { name: "not JSON", raw: "not json" },
    { name: "not an object", raw: "[]" },
    { name: "no checks", raw: "{}" },
    { name: "checks is not an array", raw: '{"checks":"activation"}' },
    { name: "checks has a non-string", raw: '{"checks":[1]}' },
  ];
  for (const testCase of cases) {
    assert.throws(
      () => parseSuiteResult(testCase.raw),
      /host suite/,
      testCase.name,
    );
  }
});

test("reports every required check that is missing", () => {
  const cases = [
    { name: "none missing", actual: [...HOST_CHECKS], want: [] },
    { name: "empty", actual: [], want: [...HOST_CHECKS] },
    {
      name: "one missing",
      actual: HOST_CHECKS.filter((check) => check !== "fallback"),
      want: ["fallback"],
    },
    { name: "extra checks are ignored", actual: [...HOST_CHECKS, "extra"], want: [] },
  ];
  for (const testCase of cases) {
    assert.deepEqual(missingChecks(testCase.actual), testCase.want, testCase.name);
  }
});
