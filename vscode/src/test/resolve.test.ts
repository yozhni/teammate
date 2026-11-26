import assert from "node:assert/strict";
import * as path from "node:path";
import { test } from "node:test";
import { resolveBinary } from "../binary/resolve";

interface Case {
  name: string;
  configured?: string;
  pathEnv?: string;
  home?: string;
  platform?: NodeJS.Platform;
  existing: string[];
  wantPath?: string;
  wantMessage?: string;
}

const cases: Case[] = [
  {
    name: "configured path wins over PATH",
    configured: "/opt/bin/teammate",
    pathEnv: "/usr/bin",
    existing: ["/opt/bin/teammate", "/usr/bin/teammate"],
    wantPath: "/opt/bin/teammate",
  },
  {
    name: "a missing configured path is an error, not a silent fallback",
    configured: "/nope/teammate",
    pathEnv: "/usr/bin",
    existing: ["/usr/bin/teammate"],
    wantMessage: "does not exist",
  },
  {
    name: "PATH is searched in order",
    pathEnv: "/a:/b",
    existing: ["/b/teammate"],
    wantPath: "/b/teammate",
  },
  {
    name: "empty PATH entries are skipped",
    pathEnv: ":/a::/b",
    existing: ["/a/teammate"],
    wantPath: "/a/teammate",
  },
  {
    name: "home Go bin is a fallback when PATH misses it",
    home: "/Users/me",
    existing: ["/Users/me/go/bin/teammate"],
    wantPath: "/Users/me/go/bin/teammate",
  },
  {
    name: "Homebrew is a fallback for GUI-launched apps",
    existing: ["/opt/homebrew/bin/teammate"],
    wantPath: "/opt/homebrew/bin/teammate",
  },
  {
    name: "Windows looks for teammate.exe",
    platform: "win32",
    pathEnv: "C:\\bin;D:\\tools",
    existing: [path.win32.join("C:\\bin", "teammate.exe")],
    wantPath: path.win32.join("C:\\bin", "teammate.exe"),
  },
  {
    name: "nothing found names the install command",
    existing: [],
    wantMessage: "go install github.com/yozhni/teammate",
  },
];

for (const tc of cases) {
  test(tc.name, () => {
    const found = new Set(tc.existing);
    const result = resolveBinary(
      tc.configured ?? "",
      tc.pathEnv,
      tc.home,
      tc.platform ?? "linux",
      (candidate) => found.has(candidate),
    );

    if (tc.wantPath !== undefined) {
      assert.equal(result.ok, true);
      assert.equal(result.ok ? result.path : "", tc.wantPath);
      return;
    }
    assert.equal(result.ok, false);
    if (!result.ok && tc.wantMessage) {
      assert.match(result.message, new RegExp(tc.wantMessage.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")));
    }
  });
}
