#!/usr/bin/env python3
"""Run the C21 feature smoke: N end-to-end ``teammate feature`` runs.

The smoke is a measurement, not a unit test. Each run creates a fresh fixture
repository (a ``calc`` package whose test fails on the base commit), invokes
the real CLI against the configured Ollama endpoint, and reads the final
NDJSON report. It writes ``summary.json`` and one ``run-N.ndjson`` per run so
CI can upload them.

Usage:
    python3 scripts/feature-smoke.py \
        --binary bin/teammate \
        --workdir "$RUNNER_TEMP/feature-smoke" \
        --runs 2

Exit codes:
    0  every run produced a report and --require-green is not set
    1  a required green run failed
    2  infrastructure problem, or a run produced no report at all

The nightly workflow runs without --require-green until the two 30-run
batches clear (O10); the weekly eval sets it.
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

REQUIREMENT = (
    "Add func Sub(a, b int) int to package calc in calc/calc.go. "
    "Sub returns a - b. Do not change the existing Add function."
)

GO_MOD = "module smoke\n\ngo 1.26\n"

CALC_GO = """package calc

// Add returns a + b.
func Add(a, b int) int { return a + b }
"""

CALC_TEST = """package calc

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("add")
	}
}
"""

CONFIG = """llm:
  provider: ollama
  base_url: {base_url}
  chat_model: {model}
  agent_model: {model}

agent:
  edits: allow
  plan: auto
  test_command: "go test ./..."
  test_timeout: 5m
  model_timeout: 5m
  sandbox: none
  max_files: 5
  max_steps: 20
  budget_minutes: 15
  git:
    commit: on_green
    push: off
"""

SLOW_CALL_NS = 300 * 1_000_000_000  # five minutes


def fail(message: str) -> int:
    print(f"feature-smoke: {message}", file=sys.stderr)
    return 2


def check_ollama(base_url: str) -> str | None:
    try:
        with urllib.request.urlopen(base_url.rstrip("/") + "/api/tags", timeout=10) as resp:
            if resp.status != 200:
                return f"ollama returned HTTP {resp.status}"
    except (urllib.error.URLError, TimeoutError) as err:
        return f"ollama is not reachable at {base_url}: {err}"
    return None


def write(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def git(cwd: Path, *args: str) -> None:
    subprocess.run(["git", *args], cwd=cwd, check=True, capture_output=True)


def make_fixture(root: Path, base_url: str, model: str) -> None:
    write(root / "go.mod", GO_MOD)
    write(root / "calc" / "calc.go", CALC_GO)
    write(root / "calc" / "calc_test.go", CALC_TEST)
    write(root / "config.yaml", CONFIG.format(base_url=base_url, model=model))
    git(root, "init", "-q")
    git(root, "config", "user.email", "smoke@teammate.local")
    git(root, "config", "user.name", "teammate smoke")
    git(root, "add", "go.mod", "calc")
    git(root, "commit", "-q", "-m", "fixture")


def parse_report(stdout: str) -> dict | None:
    for line in reversed(stdout.splitlines()):
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        if event.get("type") == "report":
            report = event.get("report")
            if isinstance(report, dict):
                return report
    return None


def count_slow_calls(stdout: str) -> int:
    slow = 0
    for line in stdout.splitlines():
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        if event.get("type") != "model":
            continue
        data = event.get("data") or {}
        if isinstance(data, dict) and data.get("duration", 0) >= SLOW_CALL_NS:
            slow += 1
    return slow


def summarize_warmup(body: dict) -> dict:
    """Return the load, eval and total seconds from one Ollama generate reply."""
    return {
        "load_seconds": round((body.get("load_duration") or 0) / 1e9, 1),
        "eval_seconds": round((body.get("eval_duration") or 0) / 1e9, 1),
        "total_seconds": round((body.get("total_duration") or 0) / 1e9, 1),
    }


def warmup(base_url: str, model: str, timeout: int) -> dict:
    """Load the model with a one-token generate and report where the time went.

    The first feature call otherwise pays the model load inside
    ``agent.model_timeout``. On the 30-run batch 49450795266 the cold plan
    stopped at exactly 5m while the warm plan took 38s, so the load and the
    generation were being charged to the same budget.

    The nightly does not set this flag: run 1 must stay cold, because the first
    plan is the case that failed. Use it only for a manual load measurement on
    a fresh runner.
    """
    payload = json.dumps({
        "model": model,
        "prompt": "Reply with OK.",
        "stream": False,
        "options": {"num_predict": 1},
    }).encode("utf-8")
    request = urllib.request.Request(
        base_url.rstrip("/") + "/api/generate",
        data=payload,
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(request, timeout=timeout) as resp:
        body = json.loads(resp.read().decode("utf-8"))
    return summarize_warmup(body)


def run_one(binary: Path, workdir: Path, index: int, timeout: int) -> dict:
    root = workdir / f"run-{index}"
    if root.exists():
        shutil.rmtree(root)
    root.mkdir(parents=True)
    make_fixture(root, ARGS.base_url, ARGS.model)

    started = time.monotonic()
    try:
        proc = subprocess.run(
            [str(binary), "feature", REQUIREMENT, "--yes", "--json"],
            cwd=root,
            capture_output=True,
            text=True,
            timeout=timeout,
        )
        stdout, stderr, code = proc.stdout, proc.stderr, proc.returncode
    except subprocess.TimeoutExpired as err:
        stdout = err.stdout or ""
        stderr = (err.stderr or "") + f"\ntimeout after {timeout}s"
        code = -1
    seconds = round(time.monotonic() - started, 1)

    write(workdir / f"run-{index}.ndjson", stdout)
    write(workdir / f"run-{index}.stderr.log", stderr)
    report = parse_report(stdout)

    result = {
        "run": index,
        "exit": code,
        "seconds": seconds,
        "status": (report or {}).get("status", "no-report"),
        "commit": bool((report or {}).get("commit")),
        "test_exit": (report or {}).get("test_exit"),
        "files": len((report or {}).get("files") or []),
        "slow_calls": count_slow_calls(stdout),
        "risks": (report or {}).get("risks") or [],
        "error": (report or {}).get("model_claim") or "",
    }
    if report is None:
        tail = stderr.strip().splitlines()[-3:]
        result["error"] = " | ".join(tail) or "no report event"
    return result


def exit_code(rows: list[dict], require_green: bool) -> int:
    """Return the process exit code for a finished batch.

    A missing report is not an observational red: it means the binary crashed,
    the fixture is wrong or the report format changed. That always fails, even
    in an observational nightly run.
    """
    if any(row.get("status") == "no-report" for row in rows):
        return 2
    if require_green and any(row.get("status") != "green" for row in rows):
        return 1
    return 0


def print_summary(rows: list[dict]) -> None:
    header = f"{'run':>3} {'exit':>4} {'status':>9} {'sec':>7} {'files':>5} {'slow':>4} commit"
    lines = [header]
    for row in rows:
        lines.append(
            f"{row['run']:>3} {row['exit']:>4} {row['status']:>9} "
            f"{row['seconds']:>7} {row['files']:>5} {row['slow_calls']:>4} "
            f"{'yes' if row['commit'] else 'no'}"
        )
    print("\n".join(lines))

    green = sum(1 for row in rows if row["status"] == "green")
    print(f"\ngreen: {green}/{len(rows)}")
    for row in rows:
        if row["status"] != "green" and row["error"]:
            print(f"run {row['run']}: {row['error']}")

    summary_path = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary_path:
        with open(summary_path, "a", encoding="utf-8") as handle:
            handle.write("### Feature smoke\n\n```\n" + "\n".join(lines) + "\n```\n")
            handle.write(f"\ngreen: {green}/{len(rows)}\n")


def main() -> int:
    binary = Path(ARGS.binary).resolve()
    if not binary.is_file():
        return fail(f"binary not found: {binary}")
    if shutil.which("git") is None:
        return fail("git is not installed")
    if (err := check_ollama(ARGS.base_url)) is not None:
        return fail(err)

    workdir = Path(ARGS.workdir).resolve()
    workdir.mkdir(parents=True, exist_ok=True)
    summary: dict = {"generated_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())}
    if ARGS.warmup:
        try:
            summary["warmup"] = warmup(ARGS.base_url, ARGS.model, ARGS.warmup_timeout)
        except (urllib.error.URLError, TimeoutError, OSError, json.JSONDecodeError) as err:
            return fail(f"warmup failed: {err}")
        print(f"warmup: {summary['warmup']}")
    try:
        rows = [run_one(binary, workdir, index, ARGS.timeout) for index in range(1, ARGS.runs + 1)]
    except (OSError, subprocess.CalledProcessError) as err:
        return fail(f"could not prepare a fixture: {err}")
    summary["runs"] = rows

    (workdir / "summary.json").write_text(json.dumps(summary, indent=2), encoding="utf-8")
    print_summary(rows)

    code = exit_code(rows, ARGS.require_green)
    if code == 2:
        print("feature-smoke: at least one run produced no report", file=sys.stderr)
    return code


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, help="path to the teammate binary")
    parser.add_argument("--workdir", required=True, help="directory for fixtures and artifacts")
    parser.add_argument("--runs", type=int, default=2, help="number of feature runs (default 2)")
    parser.add_argument("--timeout", type=int, default=2400, help="seconds per run (default 2400)")
    parser.add_argument("--model", default="qwen2.5:3b", help="Ollama chat model")
    parser.add_argument("--base-url", default="http://127.0.0.1:11434", help="Ollama endpoint")
    parser.add_argument("--require-green", action="store_true", help="exit non-zero unless every run is green")
    parser.add_argument("--warmup", action="store_true", help="load the model before the measured runs")
    parser.add_argument("--warmup-timeout", type=int, default=600, help="seconds allowed for the model load (default 600)")
    ARGS = parser.parse_args()
    sys.exit(main())
