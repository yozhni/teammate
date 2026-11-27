import assert from "node:assert/strict";
import { test } from "node:test";
import { encodeMessage, takeLines } from "../mcp/framing";

test("splits complete lines and keeps the rest", () => {
  assert.deepEqual(takeLines("a\nb\nc"), { lines: ["a", "b"], rest: "c" });
});

test("keeps a partial frame intact", () => {
  assert.deepEqual(takeLines('{"id":1'), { lines: [], rest: '{"id":1' });
});

test("strips CR from CRLF frames", () => {
  assert.deepEqual(takeLines("a\r\nb\r\n"), { lines: ["a", "b"], rest: "" });
});

test("returns every frame when several arrive in one chunk", () => {
  assert.deepEqual(takeLines("one\ntwo\nthree\n"), { lines: ["one", "two", "three"], rest: "" });
});

test("an empty chunk changes nothing", () => {
  assert.deepEqual(takeLines(""), { lines: [], rest: "" });
});

test("encodeMessage appends exactly one newline", () => {
  assert.equal(encodeMessage({ id: 1 }), '{"id":1}\n');
});
