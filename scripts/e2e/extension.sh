#!/usr/bin/env bash
# End-to-end extension flow: uninstall, install, list, real-repo host suite,
# uninstall, list. Uses isolated extension and user-data directories so the
# operator's VS Code profile is untouched.
#
# Required environment:
#   TM_REPO        clone of the public repository
#   TM_BINARY      absolute path to the teammate binary
#   TM_VSIX        packaged extension
#   TM_CODE        VS Code CLI
#   TM_REPORT_DIR  report output directory
#   TM_FILE        relative file under test
#   TM_SYMBOL      symbol under test
#   TM_EXPECT      expected hover location, e.g. core/database.py:41-51
#   TM_LENS        JSON CodeLens arguments, e.g. ["get_product","core/database.py",45]
# Optional:
#   TM_CONFIG      teammate config path
#   TM_EXTENSIONS_DIR / TM_USER_DATA_DIR  isolated VS Code directories
set -u

EXTENSION_ID="yozhni.teammate-vscode"
EXTENSION_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)/vscode"
REPORT_DIR="${TM_REPORT_DIR:?TM_REPORT_DIR is required}"
EXTENSIONS_DIR="${TM_EXTENSIONS_DIR:-$(mktemp -d)}"
USER_DATA_DIR="${TM_USER_DATA_DIR:-$(mktemp -d)}"
HOST_RESULT="$REPORT_DIR/host-result.json"
STEPS="$REPORT_DIR/steps.tsv"
FAILED=0

mkdir -p "$REPORT_DIR" "$EXTENSIONS_DIR" "$USER_DATA_DIR"
: > "$STEPS"

record() {
  # record <step> <status> <detail>
  printf '%s\t%s\t%s\n' "$1" "$2" "$3" >> "$STEPS"
  if [ "$2" != "pass" ]; then
    FAILED=1
  fi
}

code_cli() {
  "$TM_CODE" --extensions-dir "$EXTENSIONS_DIR" --user-data-dir "$USER_DATA_DIR" "$@"
}

installed() {
  code_cli --list-extensions 2>/dev/null | grep -qx "$EXTENSION_ID"
}

cleanup() {
  # Always leave the isolated profile without the extension, even after a failure.
  code_cli --uninstall-extension "$EXTENSION_ID" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "== uninstall before install"
if code_cli --uninstall-extension "$EXTENSION_ID" >/dev/null 2>&1; then
  record "pre-uninstall" pass "removed a previous install"
else
  record "pre-uninstall" pass "nothing to remove"
fi

echo "== install $TM_VSIX"
if code_cli --install-extension "$TM_VSIX" --force >/dev/null 2>&1; then
  record "install" pass "$(basename "$TM_VSIX")"
else
  record "install" fail "code --install-extension failed"
fi

echo "== list after install"
if installed; then
  record "list-installed" pass "$EXTENSION_ID"
else
  record "list-installed" fail "$EXTENSION_ID is absent after install"
fi

echo "== real-repository host suite"
HOST_CMD=(npm run test:real)
if [ "$(uname -s)" = "Linux" ] && [ -z "${DISPLAY:-}" ] && command -v xvfb-run >/dev/null 2>&1; then
  HOST_CMD=(xvfb-run -a npm run test:real)
fi
HOST_DETAIL="hover, fresh-index diagnostic"
if [ -n "${TM_LENS:-}" ] && [ "$TM_LENS" != "skip" ]; then
  HOST_DETAIL="hover, CodeLens, fresh-index diagnostic"
fi
if (
  cd "$EXTENSION_ROOT" &&
  TM_ROOT="$TM_REPO" \
  TM_BINARY="$TM_BINARY" \
  TM_CONFIG="${TM_CONFIG:-}" \
  TM_RESULT="$HOST_RESULT" \
  TM_FILE="$TM_FILE" \
  TM_SYMBOL="$TM_SYMBOL" \
  TM_EXPECT="$TM_EXPECT" \
  TM_LENS="$TM_LENS" \
  TM_INSTALLED=1 \
  TM_CODE="$TM_CODE" \
  TM_EXTENSIONS_DIR="$EXTENSIONS_DIR" \
  TM_USER_DATA_DIR="$USER_DATA_DIR" \
  "${HOST_CMD[@]}"
); then
  record "host" pass "$HOST_DETAIL"
else
  record "host" fail "npm run test:real failed"
fi

echo "== uninstall"
if code_cli --uninstall-extension "$EXTENSION_ID" >/dev/null 2>&1; then
  record "uninstall" pass "removed"
else
  record "uninstall" fail "code --uninstall-extension failed"
fi

echo "== list after uninstall"
if installed; then
  record "list-removed" fail "$EXTENSION_ID is still installed"
else
  record "list-removed" pass "absent"
fi

python3 - "$REPORT_DIR" "$TM_REPO" "$TM_BINARY" "$TM_VSIX" "$TM_CODE" <<'PY'
import json
import pathlib
import sys

report_dir = pathlib.Path(sys.argv[1])
steps = []
for line in (report_dir / "steps.tsv").read_text(encoding="utf-8").splitlines():
    name, status, detail = line.split("\t", 2)
    steps.append({"step": name, "status": status, "detail": detail})

payload = {
    "repo": sys.argv[2],
    "binary": sys.argv[3],
    "vsix": sys.argv[4],
    "code": sys.argv[5],
    "passed": all(step["status"] == "pass" for step in steps),
    "steps": steps,
}
(report_dir / "extension.json").write_text(
    json.dumps(payload, indent=2) + "\n", encoding="utf-8"
)

lines = ["# Extension E2E report", "", "| Step | Result | Detail |", "| --- | --- | --- |"]
for step in steps:
    lines.append(f"| {step['step']} | {step['status'].upper()} | {step['detail']} |")
lines.append("")
(report_dir / "extension.md").write_text("\n".join(lines), encoding="utf-8")

summary = __import__("os").environ.get("GITHUB_STEP_SUMMARY")
if summary:
    with open(summary, "a", encoding="utf-8") as handle:
        handle.write("\n".join(lines) + "\n")
PY

if [ "$FAILED" -ne 0 ]; then
  echo "::error title=Extension E2E::one or more extension steps failed"
  echo "extension E2E: FAIL"
  exit 1
fi
echo "extension E2E: PASS"
