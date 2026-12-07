#!/usr/bin/env python3
"""Run the C19 agent measurement batches (single-turn and multi-turn).

The driver is a measurement tool, not part of the build. It invokes the same
``teammate query --agent`` command a user runs, records every stdout/stderr
pair, and classifies each run with the rule in the question set:

    CORRECT   exit 0, expected substring present, no raw <tool> tag on stdout
    WRONG     exit 0, but the expected substring is absent or a raw tool tag
              leaked onto stdout
    EMPTY     exit 0 with empty stdout
    AGENT-ERROR  non-zero exit caused by the agent
    ENV-ERROR    non-zero exit caused by Ollama or the machine

A multi-turn scenario runs turn 1 in a fresh session and turn 2 in the same
session. Only turn 2 counts toward the follow-up gate; turn 1 is recorded so a
change in the first answer is visible.

Usage:
    python3 scripts/agent-batch.py \
        --kind multi \
        --questions scripts/agent-questions/multi.json \
        --binary /tmp/teammate-c19/teammate-base \
        --repo tests/testdata/cobra \
        --config /tmp/teammate-c19/teammate-3b.yaml \
        --out /tmp/teammate-c19/base-multi \
        --runs 6 \
        --session-prefix c19base
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import time
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

ENV_PATTERNS = (
    "connect to ollama",
    "connection refused",
    "context deadline exceeded",
    "client.timeout exceeded",
    "ollama is not running",
)
STEP_PATTERN = re.compile(r"^\[agent\] step ", re.MULTILINE)
TOOL_PATTERN = re.compile(r"^\[agent\] tool ([A-Za-z_][A-Za-z0-9_]*) ", re.MULTILINE)


@dataclass
class Run:
    """One query invocation, with the raw streams kept on disk."""

    turn: int
    run: int
    exit_code: int
    seconds: float
    stdout: str
    stderr: str
    timed_out: bool = False
    verdict: str = ""
    expected: list[str] = field(default_factory=list)
    matched: bool = False
    steps: int = 0
    tools: int = 0
    outcome_answer: bool = False
    raw_tool: bool = False

    @property
    def correct(self) -> bool:
        return self.verdict == "CORRECT"

    def classify(
        self,
        expect_all: list[str] | None = None,
        expect_any: list[str] | None = None,
        expect_none: list[str] | None = None,
    ) -> None:
        """Sets the verdict from the captured streams.

        expect_all requires every needle, expect_any requires at least one,
        expect_none requires none. CORRECT needs all three plus no raw tool tag.
        """
        expect_all = list(expect_all or [])
        expect_any = list(expect_any or [])
        expect_none = list(expect_none or [])

        self.expected = expect_all + expect_any + expect_none
        text = self.stdout.lower()

        missing_all = [needle for needle in expect_all if needle.lower() not in text]
        has_any = not expect_any or any(needle.lower() in text for needle in expect_any)
        has_none = any(needle.lower() in text for needle in expect_none)
        self.matched = not missing_all and has_any and not has_none

        self.steps = len(STEP_PATTERN.findall(self.stderr))
        self.tools = len(TOOL_PATTERN.findall(self.stderr))
        self.outcome_answer = "outcome: answer" in self.stderr
        self.raw_tool = "<tool" in self.stdout

        if self.timed_out or self.exit_code != 0:
            combined = (self.stderr + self.stdout).lower()
            env = self.timed_out or any(p in combined for p in ENV_PATTERNS)
            self.verdict = "ENV-ERROR" if env else "AGENT-ERROR"
        elif not self.stdout.strip():
            self.verdict = "EMPTY"
        elif self.raw_tool or not self.matched:
            self.verdict = "WRONG"
        else:
            self.verdict = "CORRECT"


@dataclass
class Scenario:
    """A single-turn question or a two-turn follow-up scenario."""

    scenario_id: str
    turn1: str
    turn2: str = ""
    expect_turn1: list[str] = field(default_factory=list)
    expect_turn2: list[str] = field(default_factory=list)
    expect_all: list[str] = field(default_factory=list)
    expect_any: list[str] = field(default_factory=list)
    expect_none: list[str] = field(default_factory=list)


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--kind", choices=("single", "multi"), required=True)
    parser.add_argument("--questions", required=True, help="question-set JSON")
    parser.add_argument("--binary", required=True, help="teammate binary")
    parser.add_argument("--repo", required=True, help="indexed project directory")
    parser.add_argument("--config", required=True, help="teammate config")
    parser.add_argument("--out", required=True, help="batch output directory")
    parser.add_argument("--runs", type=int, required=True, help="runs per question/scenario")
    parser.add_argument("--session-prefix", default="c19", help="session name prefix")
    parser.add_argument("--timeout", type=float, default=300.0, help="seconds per query")
    parser.add_argument("--env-retries", type=int, default=1, help="retries for ENV-ERROR runs")
    return parser.parse_args()


def load_scenarios(path: Path, kind: str) -> tuple[list[Scenario], dict[str, Any]]:
    """Reads the question-set file and normalises both supported shapes."""
    data = json.loads(path.read_text(encoding="utf-8"))
    scenarios: list[Scenario] = []
    if kind == "single":
        for item in data["questions"]:
            scenarios.append(
                Scenario(
                    scenario_id=item["id"],
                    turn1=item["prompt"],
                    expect_all=list(item.get("expect_all", [])),
                    expect_any=list(item.get("expect_any", [])),
                    expect_none=list(item.get("expect_none", [])),
                )
            )
    else:
        for item in data["scenarios"]:
            scenarios.append(
                Scenario(
                    scenario_id=item["id"],
                    turn1=item["turn1"],
                    turn2=item["turn2"],
                    expect_turn1=list(item["expect_turn1"]),
                    expect_turn2=list(item["expect_turn2"]),
                )
            )
    return scenarios, data


def run_query(
    binary: str,
    repo: Path,
    config: str,
    prompt: str,
    session: str | None,
    timeout: float,
    refresh: bool = False,
) -> tuple[int, float, str, str, bool]:
    """Runs one query and returns exit, seconds, stdout, stderr, timed_out."""
    argv = [binary, "--config", config, "query", "--agent"]
    if session:
        argv.extend(["--session", session])
    if refresh:
        argv.append("--refresh")
    argv.append(prompt)

    env = dict(os.environ)
    env["TEAMMATE_DEBUG"] = "1"
    started = time.monotonic()
    try:
        completed = subprocess.run(
            argv,
            cwd=str(repo),
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            timeout=timeout,
            check=False,
            env=env,
        )
        return (
            completed.returncode,
            time.monotonic() - started,
            completed.stdout,
            completed.stderr,
            False,
        )
    except subprocess.TimeoutExpired as error:
        stdout = error.stdout or ""
        stderr = error.stderr or ""
        if isinstance(stdout, bytes):
            stdout = stdout.decode("utf-8", errors="replace")
        if isinstance(stderr, bytes):
            stderr = stderr.decode("utf-8", errors="replace")
        return 124, time.monotonic() - started, stdout, stderr, True


def write_run(out_dir: Path, scenario_id: str, run: int, turn: int, result: Run) -> None:
    """Keeps both streams next to the batch summary."""
    suffix = f"-t{turn}" if turn else ""
    (out_dir / f"{scenario_id}-r{run}{suffix}.out").write_text(result.stdout, encoding="utf-8")
    (out_dir / f"{scenario_id}-r{run}{suffix}.err").write_text(result.stderr, encoding="utf-8")


def is_env_error(exit_code: int, stdout: str, stderr: str, timed_out: bool) -> bool:
    """Reports whether a failed run looks like Ollama or the machine, not the agent."""
    if timed_out:
        return True
    if exit_code == 0:
        return False
    combined = (stderr + stdout).lower()
    return any(pattern in combined for pattern in ENV_PATTERNS)


def execute_with_retry(
    args: argparse.Namespace,
    repo: Path,
    prompt: str,
    session: str | None,
    refresh: bool,
) -> Run:
    """Runs a query, retrying only an ENV-ERROR once by default."""
    attempt = 0
    while True:
        exit_code, seconds, stdout, stderr, timed_out = run_query(
            args.binary,
            repo,
            args.config,
            prompt,
            session,
            args.timeout,
            refresh,
        )
        result = Run(
            turn=1,
            run=0,
            exit_code=exit_code,
            seconds=seconds,
            stdout=stdout,
            stderr=stderr,
            timed_out=timed_out,
        )
        if not is_env_error(exit_code, stdout, stderr, timed_out) or attempt >= args.env_retries:
            return result
        attempt += 1
        time.sleep(2)


def main() -> int:
    args = parse_args()
    out_dir = Path(args.out).resolve()
    out_dir.mkdir(parents=True, exist_ok=True)
    repo = Path(args.repo).resolve()
    scenarios, metadata = load_scenarios(Path(args.questions).resolve(), args.kind)

    summary: dict[str, Any] = {
        "kind": args.kind,
        "binary": str(Path(args.binary).resolve()),
        "repo": str(repo),
        "config": str(Path(args.config).resolve()),
        "runs": args.runs,
        "started": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "questions": metadata.get("name", Path(args.questions).stem),
        "scenarios": [],
    }

    for scenario in scenarios:
        records: list[dict[str, Any]] = []
        for run_number in range(1, args.runs + 1):
            session = None
            if args.kind == "multi":
                session = f"{args.session_prefix}-{scenario.scenario_id}-{run_number}"

            first = execute_with_retry(
                args, repo, scenario.turn1, session, refresh=args.kind == "multi"
            )
            if args.kind == "single":
                first.classify(scenario.expect_all, scenario.expect_any, scenario.expect_none)
            else:
                first.classify(expect_any=scenario.expect_turn1)
            first.turn = 1
            first.run = run_number
            write_run(out_dir, scenario.scenario_id, run_number, 1, first)
            record: dict[str, Any] = {"run": run_number, "turn1": run_record(first)}

            if args.kind == "multi":
                second = execute_with_retry(
                    args, repo, scenario.turn2, session, refresh=False
                )
                second.classify(expect_any=scenario.expect_turn2)
                second.turn = 2
                second.run = run_number
                write_run(out_dir, scenario.scenario_id, run_number, 2, second)
                record["turn2"] = run_record(second)
            records.append(record)
        summary["scenarios"].append(
            {
                "id": scenario.scenario_id,
                "turn1": scenario.turn1,
                "turn2": scenario.turn2,
                "expect_turn1": scenario.expect_turn1,
                "expect_turn2": scenario.expect_turn2,
                "expect_all": scenario.expect_all,
                "expect_any": scenario.expect_any,
                "expect_none": scenario.expect_none,
                "runs": records,
            }
        )

    summary["finished"] = datetime.now(timezone.utc).isoformat(timespec="seconds")
    summary["totals"] = totals(summary["scenarios"])
    (out_dir / "summary.json").write_text(
        json.dumps(summary, indent=2) + "\n", encoding="utf-8"
    )
    (out_dir / "summary.tsv").write_text(tsv(summary["scenarios"]), encoding="utf-8")
    print(json.dumps(summary["totals"], indent=2))
    return 0


def run_record(result: Run) -> dict[str, Any]:
    """Converts a Run to the JSON shape kept in the summary."""
    return {
        "exit": result.exit_code,
        "seconds": round(result.seconds, 1),
        "verdict": result.verdict,
        "expected": result.expected,
        "matched": result.matched,
        "steps": result.steps,
        "tools": result.tools,
        "outcome_answer": result.outcome_answer,
        "raw_tool": result.raw_tool,
        "timed_out": result.timed_out,
    }


def totals(scenarios: list[dict[str, Any]]) -> dict[str, Any]:
    """Counts correctness by turn and verdict class."""
    out = {
        "turn1_correct": 0,
        "turn1_total": 0,
        "followup_correct": 0,
        "followup_total": 0,
        "verdicts": {},
    }
    for scenario in scenarios:
        for run in scenario["runs"]:
            first = run["turn1"]
            out["turn1_total"] += 1
            if first["verdict"] == "CORRECT":
                out["turn1_correct"] += 1
            out["verdicts"][first["verdict"]] = out["verdicts"].get(first["verdict"], 0) + 1
            second = run.get("turn2")
            if second:
                out["followup_total"] += 1
                if second["verdict"] == "CORRECT":
                    out["followup_correct"] += 1
                out["verdicts"][second["verdict"]] = out["verdicts"].get(second["verdict"], 0) + 1
    return out


def tsv(scenarios: list[dict[str, Any]]) -> str:
    """Writes one line per query, the same columns as the C18 batches."""
    lines = ["scenario\trun\tturn\texit\tseconds\tverdict\tsteps\ttools"]
    for scenario in scenarios:
        for run in scenario["runs"]:
            for turn in ("turn1", "turn2"):
                record = run.get(turn)
                if not record:
                    continue
                lines.append(
                    "\t".join(
                        [
                            scenario["id"],
                            str(run["run"]),
                            turn,
                            str(record["exit"]),
                            f"{record['seconds']:.1f}",
                            record["verdict"],
                            str(record["steps"]),
                            str(record["tools"]),
                        ]
                    )
                )
    return "\n".join(lines) + "\n"


if __name__ == "__main__":
    sys.exit(main())
