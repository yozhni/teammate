#!/usr/bin/env node
// Day 3 smoke: run one agent query through QueryRunner, cancel a second one,
// and confirm the session file gained a turn.
import { readFile } from "node:fs/promises";
import * as path from "node:path";
import { QueryRunner } from "../out/chat/queryRunner.js";

const [binary, root, configPath, question] = process.argv.slice(2);
if (!binary || !root) {
  console.error("usage: node query-smoke.mjs <binary> <project> [config] [question]");
  process.exit(2);
}

const prompt = question || "Which file defines ParseFlags?";
const sessionPath = path.join(root, ".teammate", "sessions", "teammate-vscode.json");

async function sessionTurns() {
  try {
    const raw = await readFile(sessionPath, "utf8");
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed.messages) ? parsed.messages.length : 0;
  } catch {
    return 0;
  }
}

const runner = new QueryRunner({
  binaryPath: binary,
  root,
  configPath: configPath || undefined,
  session: "teammate-vscode",
  cancelGraceMs: 500,
});

const before = await sessionTurns();

const first = await runner.run(prompt);
const after = await sessionTurns();

const followUp = await runner.run("Which file did you just name?");
const afterFollowUp = await sessionTurns();

const cancelStart = Date.now();
let cancelAt = 0;
const second = runner.run("List every file in the repository.");
setTimeout(() => {
  cancelAt = Date.now();
  runner.cancel();
}, 100);
const cancelled = await second;
const cancelMs = Date.now() - cancelAt;
const cancelFromStartMs = Date.now() - cancelStart;

const report = {
  question: prompt,
  code: first.code,
  answerHasCommandGo: /command\.go/.test(first.answer),
  answer: first.answer.trim().slice(0, 600),
  stderrTail: first.stderr.trim().slice(-300),
  followUpAnswer: followUp.answer.trim().slice(0, 300),
  sessionTurnsBefore: before,
  sessionTurnsAfter: after,
  sessionTurnsAfterFollowUp: afterFollowUp,
  cancelled: cancelled.cancelled,
  cancelMs,
  cancelFromStartMs,
};

console.log(JSON.stringify(report, null, 2));

if (!report.answerHasCommandGo) {
  console.error("FAIL: the answer did not mention command.go");
  process.exit(1);
}
if (!cancelled.cancelled || cancelMs >= 1000) {
  console.error(`FAIL: cancel took ${cancelMs} ms or did not report cancellation`);
  process.exit(1);
}
if (after <= before || afterFollowUp <= after) {
  console.error("FAIL: the session file did not gain a turn per message");
  process.exit(1);
}
