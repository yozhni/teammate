import { existsSync, readFileSync, readdirSync } from "node:fs";
import * as path from "node:path";

/**
 * Resolves the executable inside a downloaded VS Code install.
 *
 * `@vscode/test-electron` 2.5.2 returns the pre-1.110 macOS binary name, while
 * recent builds renamed it. The fallback is layout-driven rather than
 * platform-gated: on Windows and Linux the returned path already exists, so
 * only a renamed bundle reaches the checks below.
 *
 * Order: the library's path, the bundle's `CFBundleExecutable`, then the sole
 * regular file next to the guessed path. Remove this helper once the
 * dependency is upgraded to `@vscode/test-electron` >= 3.1.0, which contains
 * the same resolution.
 */
export function resolveVSCodeExecutable(downloaded: string): string {
  if (existsSync(downloaded)) {
    return downloaded;
  }

  const directory = path.dirname(downloaded);
  const fromPlist = executableFromPlist(
    path.resolve(directory, "..", "Info.plist"),
    directory,
  );
  if (fromPlist) {
    return fromPlist;
  }

  let entries;
  try {
    entries = readdirSync(directory, { withFileTypes: true });
  } catch (error) {
    throw new Error(
      `VS Code executable not found at ${downloaded}: ${messageOf(error)}`,
    );
  }
  const files = entries.filter((entry) => entry.isFile());
  if (files.length === 1) {
    return path.join(directory, files[0].name);
  }

  throw new Error(
    `VS Code executable not found at ${downloaded}; ` +
      `the directory has ${files.length} regular files`,
  );
}

/** Reads the bundle's authoritative main-executable name. */
function executableFromPlist(
  plistPath: string,
  macosDirectory: string,
): string | undefined {
  let plist: string;
  try {
    plist = readFileSync(plistPath, "utf8");
  } catch (error) {
    if (isMissingFile(error)) {
      return undefined;
    }
    throw error;
  }

  const match = /<key>CFBundleExecutable<\/key>\s*<string>([^<]+)<\/string>/.exec(
    plist,
  );
  if (!match) {
    return undefined;
  }

  // Treat the plist as untrusted: the name must stay inside Contents/MacOS.
  const candidate = path.resolve(macosDirectory, match[1]);
  if (
    !candidate.startsWith(macosDirectory + path.sep) ||
    !existsSync(candidate)
  ) {
    return undefined;
  }
  return candidate;
}

function isMissingFile(error: unknown): boolean {
  return error instanceof Error && "code" in error && error.code === "ENOENT";
}

function messageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
