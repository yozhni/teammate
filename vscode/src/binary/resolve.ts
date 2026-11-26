import { existsSync } from "node:fs";
import * as path from "node:path";

/** Result of locating a teammate binary. */
export type BinaryResolution =
  | { ok: true; path: string }
  | { ok: false; message: string };

const HOME_DIRS = ["go/bin"];
const ABSOLUTE_DIRS = ["/opt/homebrew/bin", "/usr/local/bin"];

const INSTALL_HINT =
  "Install it with: go install github.com/yozhni/teammate/cmd/teammate@latest, then reload the window. " +
  "Or set teammate.binaryPath to an absolute path.";

/**
 * Resolves the teammate binary in a fixed order: the configured path, PATH,
 * then the common Go and Homebrew locations. The extra locations matter because
 * a Finder-launched VS Code does not inherit the shell PATH on macOS.
 */
export function resolveBinary(
  configured: string,
  pathEnv: string | undefined,
  home: string | undefined,
  platform: NodeJS.Platform = process.platform,
  exists: (candidate: string) => boolean = existsSync,
): BinaryResolution {
  const trimmed = configured.trim();
  if (trimmed !== "") {
    if (exists(trimmed)) {
      return { ok: true, path: trimmed };
    }
    return {
      ok: false,
      message: `teammate.binaryPath points at ${trimmed}, which does not exist.`,
    };
  }

  const binaryName = platform === "win32" ? "teammate.exe" : "teammate";
  const pathImpl = platform === "win32" ? path.win32 : path.posix;
  const candidates: string[] = [];
  for (const dir of (pathEnv ?? "").split(pathImpl.delimiter)) {
    if (dir !== "") {
      candidates.push(pathImpl.join(dir, binaryName));
    }
  }
  if (home) {
    for (const dir of HOME_DIRS) {
      candidates.push(pathImpl.join(home, dir, binaryName));
    }
  }
  if (platform !== "win32") {
    for (const dir of ABSOLUTE_DIRS) {
      candidates.push(pathImpl.join(dir, binaryName));
    }
  }

  for (const candidate of candidates) {
    if (exists(candidate)) {
      return { ok: true, path: candidate };
    }
  }
  return { ok: false, message: `teammate was not found. ${INSTALL_HINT}` };
}
