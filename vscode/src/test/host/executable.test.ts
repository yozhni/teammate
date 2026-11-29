import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { test } from "node:test";
import { resolveVSCodeExecutable } from "./executable";

function withBundle(run: (macos: string) => void): void {
  const root = mkdtempSync(path.join(tmpdir(), "teammate-executable-"));
  const macos = path.join(root, "Visual Studio Code.app", "Contents", "MacOS");
  mkdirSync(macos, { recursive: true });
  try {
    run(macos);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
}

test("returns the library path when it exists", () => {
  withBundle((macos) => {
    const guessed = path.join(macos, "Electron");
    writeFileSync(guessed, "");

    assert.equal(resolveVSCodeExecutable(guessed), guessed);
  });
});

test("resolves the renamed binary from Info.plist", () => {
  withBundle((macos) => {
    const guessed = path.join(macos, "Electron");
    const code = path.join(macos, "Code");
    writeFileSync(code, "");
    writeFileSync(
      path.join(macos, "..", "Info.plist"),
      [
        "<plist><dict>",
        "<key>CFBundleExecutable</key>",
        "<string>Code</string>",
        "</dict></plist>",
      ].join("\n"),
    );

    assert.equal(resolveVSCodeExecutable(guessed), code);
  });
});

test("falls back to the sole regular file without a plist", () => {
  withBundle((macos) => {
    const guessed = path.join(macos, "Electron");
    const code = path.join(macos, "Code");
    writeFileSync(code, "");

    assert.equal(resolveVSCodeExecutable(guessed), code);
  });
});

test("ignores a traversal in CFBundleExecutable", () => {
  withBundle((macos) => {
    const guessed = path.join(macos, "Electron");
    const code = path.join(macos, "Code");
    writeFileSync(code, "");
    writeFileSync(
      path.join(macos, "..", "Info.plist"),
      "<key>CFBundleExecutable</key><string>../../evil</string>",
    );

    assert.equal(resolveVSCodeExecutable(guessed), code);
  });
});

test("throws when the directory has several candidates and no plist", () => {
  withBundle((macos) => {
    writeFileSync(path.join(macos, "Code"), "");
    writeFileSync(path.join(macos, "Electron"), "");

    assert.throws(
      () => resolveVSCodeExecutable(path.join(macos, "Missing")),
      /has 2 regular files/,
    );
  });
});
