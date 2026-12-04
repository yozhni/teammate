#!/usr/bin/env python3
"""End-to-end driver: clean clone, index, known questions, feature ingestion.

Only the standard library is used. The driver treats the teammate binary as a
black box: it runs the same commands a user would, records every answer, and
fails when a required substring is missing from either attempt.

Usage:
    python3 scripts/e2e/run.py \
        --case scripts/e2e/questions/aifinder.json \
        --workdir /tmp/teammate-e2e/aifinder \
        --binary ./bin/teammate \
        --report-dir /tmp/teammate-e2e/reports/aifinder
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
import time
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

DEFAULT_CONFIG = """\
llm:
  provider: "ollama"
  model: "hf.co/awhiteside/CodeRankEmbed-Q8_0-GGUF:Q8_0"
  chat_model: "qwen2.5-coder:7b"
  agent_model: "qwen2.5:3b"
  ollama_url: "http://localhost:11434"
  # The CI runner is shared and the first request can spend a long time
  # loading the model. The 45 s default is enough for a warm machine and was
  # not enough on run 47029817125 (three questions hit step 1 at 45 s).
  chat_timeout: "2m"
  embed_timeout: "10m"
  keep_alive: "30m"
"""

ATTEMPTS = 2


@dataclass
class CommandResult:
    """One subprocess run, kept verbatim for the report."""

    argv: list[str]
    exit_code: int
    output: str
    seconds: float
    timed_out: bool = False


@dataclass
class QuestionResult:
    """The outcome of one question, including both attempts."""

    question_id: str
    prompt: str
    expect_all: list[str]
    kind: str = "definition"
    blocking: bool = True
    expect_any: list[str] = field(default_factory=list)
    expect_none: list[str] = field(default_factory=list)
    attempts: list[CommandResult] = field(default_factory=list)
    passed: bool = False

    @property
    def seconds(self) -> float:
        return sum(attempt.seconds for attempt in self.attempts)


@dataclass
class CaseReport:
    """Everything the CI job keeps as an artifact."""

    name: str
    repo: str
    ref: str
    commit: str = ""
    binary: str = ""
    index: CommandResult | None = None
    status: dict[str, Any] = field(default_factory=dict)
    questions: list[QuestionResult] = field(default_factory=list)
    feature_index: CommandResult | None = None
    feature_question: QuestionResult | None = None
    feature_file: str = ""
    failures: list[str] = field(default_factory=list)
    probe_failures: list[str] = field(default_factory=list)

    @property
    def passed(self) -> bool:
        return not self.failures


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--case", required=True, help="question-set JSON")
    parser.add_argument("--workdir", required=True, help="clone and config directory")
    parser.add_argument("--binary", required=True, help="teammate binary")
    parser.add_argument("--report-dir", required=True, help="report output directory")
    parser.add_argument("--config", help="teammate config; a temp Ollama config when omitted")
    parser.add_argument("--keep", action="store_true", help="keep the clone after the run")
    parser.add_argument("--skip-feature", action="store_true", help="skip feature ingestion")
    return parser.parse_args()


def run(argv: list[str], cwd: Path, timeout: float) -> CommandResult:
    """Runs a command, capturing combined output and never raising on exit."""
    started = time.monotonic()
    try:
        completed = subprocess.run(
            argv,
            cwd=str(cwd),
            stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT,
            text=True,
            timeout=timeout,
            check=False,
        )
        return CommandResult(
            argv=argv,
            exit_code=completed.returncode,
            output=completed.stdout,
            seconds=time.monotonic() - started,
        )
    except subprocess.TimeoutExpired as error:
        output = error.stdout or ""
        if isinstance(output, bytes):
            output = output.decode("utf-8", errors="replace")
        return CommandResult(
            argv=argv,
            exit_code=124,
            output=output,
            seconds=time.monotonic() - started,
            timed_out=True,
        )


def clone(case: dict[str, Any], workdir: Path) -> Path:
    """Clones the pinned ref into a clean directory without a partial history."""
    repo = workdir / "repo"
    shutil.rmtree(repo, ignore_errors=True)
    repo.mkdir(parents=True)

    steps = [
        ["git", "init", "--quiet"],
        ["git", "remote", "add", "origin", case["repo"]],
        ["git", "fetch", "--quiet", "--depth", "1", "origin", case["ref"]],
        ["git", "checkout", "--quiet", "FETCH_HEAD"],
    ]
    for argv in steps:
        result = run(argv, repo, 300)
        if result.exit_code != 0:
            raise RuntimeError(f"{' '.join(argv)} failed:\n{result.output}")
    return repo


def commit_of(repo: Path) -> str:
    result = run(["git", "rev-parse", "HEAD"], repo, 30)
    return result.output.strip()


def write_config(workdir: Path, explicit: str | None) -> Path:
    """Returns the config path; a temp file isolates the run from repo config."""
    if explicit:
        return Path(explicit).resolve()
    target = workdir / "teammate-e2e.yaml"
    target.write_text(DEFAULT_CONFIG, encoding="utf-8")
    return target


def index(repo: Path, binary: str, config: Path, timeout: float) -> CommandResult:
    return run([binary, "--config", str(config), "index", "."], repo, timeout)


def status(repo: Path, binary: str, config: Path) -> dict[str, Any]:
    result = run(
        [binary, "--config", str(config), "status", ".", "--json"],
        repo,
        120,
    )
    if result.exit_code != 0:
        raise RuntimeError(f"status --json failed:\n{result.output}")
    return json.loads(result.output)


def matches(
    output: str,
    expect_all: list[str] | None = None,
    expect_any: list[str] | None = None,
    expect_none: list[str] | None = None,
) -> bool:
    """Checks the answer against all, any and forbidden substrings.

    ``expect_all`` covers facts a good answer must contain; ``expect_any``
    covers equivalent phrasings; ``expect_none`` rejects a known wrong answer,
    such as a neighbouring file for a definition question.
    """
    lowered = output.lower()
    if expect_all and not all(needle.lower() in lowered for needle in expect_all):
        return False
    if expect_any and not any(needle.lower() in lowered for needle in expect_any):
        return False
    if expect_none and any(needle.lower() in lowered for needle in expect_none):
        return False
    return True


def expectation_text(question: QuestionResult) -> str:
    """Renders the pass rule for a report row or failure message."""
    parts: list[str] = []
    if question.expect_all:
        parts.append(f"all of {question.expect_all}")
    if question.expect_any:
        parts.append(f"any of {question.expect_any}")
    if question.expect_none:
        parts.append(f"none of {question.expect_none}")
    return "; ".join(parts) if parts else "(no expectation)"


def check_question(
    repo: Path,
    binary: str,
    config: Path,
    question: dict[str, Any],
) -> QuestionResult:
    result = QuestionResult(
        question_id=question["id"],
        prompt=question["prompt"],
        expect_all=list(question.get("expect_all", [])),
        kind=question.get("kind", "definition"),
        blocking=bool(question.get("blocking", True)),
        expect_any=list(question.get("expect_any", [])),
        expect_none=list(question.get("expect_none", [])),
    )
    timeout = float(question.get("timeout_seconds", 300))
    for attempt in range(1, ATTEMPTS + 1):
        run_result = run(
            [
                binary,
                "--config",
                str(config),
                "query",
                "--agent",
                "--refresh",
                "--session",
                f"e2e-{question['id']}-{attempt}",
                question["prompt"],
            ],
            repo,
            timeout,
        )
        result.attempts.append(run_result)
        if run_result.exit_code == 0 and matches(
            run_result.output,
            result.expect_all,
            result.expect_any,
            result.expect_none,
        ):
            result.passed = True
            break
    return result


def apply_feature(repo: Path, feature: dict[str, Any]) -> Path:
    """Writes the feature file into the clone; this is ingestion, not generation."""
    target = repo / feature["file"]
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(feature["content"], encoding="utf-8")
    return target


def append_step_summary(report: CaseReport, report_dir: Path) -> None:
    """Appends the Markdown report to the GitHub job summary when available."""
    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if not summary:
        return
    markdown = report_dir / "report.md"
    if markdown.exists():
        with open(summary, "a", encoding="utf-8") as handle:
            handle.write(markdown.read_text(encoding="utf-8"))
            handle.write("\n")


def write_report(report: CaseReport, report_dir: Path) -> None:
    report_dir.mkdir(parents=True, exist_ok=True)
    answers = report_dir / "answers"
    answers.mkdir(exist_ok=True)

    for question in report.questions:
        write_answers(answers, question)
    if report.feature_question:
        write_answers(answers, report.feature_question)

    payload = {
        "name": report.name,
        "repo": report.repo,
        "ref": report.ref,
        "commit": report.commit,
        "binary": report.binary,
        "passed": report.passed,
        "failures": report.failures,
        "probe_failures": report.probe_failures,
        "index": command_payload(report.index),
        "status": report.status,
        "questions": [question_payload(question) for question in report.questions],
        "feature": {
            "file": report.feature_file,
            "index": command_payload(report.feature_index),
            "question": question_payload(report.feature_question)
            if report.feature_question
            else None,
        },
    }
    (report_dir / "report.json").write_text(
        json.dumps(payload, indent=2) + "\n", encoding="utf-8"
    )
    (report_dir / "report.md").write_text(markdown_report(report), encoding="utf-8")


def write_answers(directory: Path, question: QuestionResult) -> None:
    lines = [
        f"# {question.question_id}",
        "",
        f"Prompt: {question.prompt}",
        f"Expected: {expectation_text(question)}",
        f"Passed: {question.passed}",
        "",
    ]
    for number, attempt in enumerate(question.attempts, start=1):
        lines.extend(
            [
                f"## Attempt {number}",
                "",
                f"Exit: {attempt.exit_code}",
                f"Seconds: {attempt.seconds:.1f}",
                "",
                "```",
                attempt.output.rstrip(),
                "```",
                "",
            ]
        )
    (directory / f"{question.question_id}.md").write_text(
        "\n".join(lines) + "\n", encoding="utf-8"
    )


def command_payload(result: CommandResult | None) -> dict[str, Any] | None:
    if result is None:
        return None
    return {
        "argv": result.argv,
        "exit_code": result.exit_code,
        "seconds": round(result.seconds, 1),
        "timed_out": result.timed_out,
        "output": result.output,
    }


def question_payload(question: QuestionResult | None) -> dict[str, Any] | None:
    if question is None:
        return None
    return {
        "id": question.question_id,
        "kind": question.kind,
        "blocking": question.blocking,
        "prompt": question.prompt,
        "expect_all": question.expect_all,
        "expect_any": question.expect_any,
        "expect_none": question.expect_none,
        "passed": question.passed,
        "attempts": [command_payload(attempt) for attempt in question.attempts],
    }


def markdown_report(report: CaseReport) -> str:
    verdict = "PASS" if report.passed else "FAIL"
    lines = [
        f"# E2E report: {report.name} — {verdict}",
        "",
        f"- Repository: {report.repo}",
        f"- Ref: {report.ref}",
        f"- Commit: {report.commit}",
        f"- Binary: {report.binary}",
        f"- Generated: {datetime.now(timezone.utc).isoformat(timespec='seconds')}",
        "",
        "## Index",
        "",
        "| Step | Exit | Seconds |",
        "| --- | --- | --- |",
    ]
    if report.index:
        lines.append(
            f"| index | {report.index.exit_code} | {report.index.seconds:.1f} |"
        )
    if report.feature_index:
        lines.append(
            f"| feature re-index | {report.feature_index.exit_code} | "
            f"{report.feature_index.seconds:.1f} |"
        )
    index_status = report.status.get("index", {})
    lines.extend(
        [
            "",
            f"- Exists: {index_status.get('exists')}",
            f"- Stale: {index_status.get('stale')}",
            f"- Source files: {index_status.get('source_files')}",
            "",
            "## Questions",
            "",
            "| ID | Kind | Blocking | Result | Attempts | Seconds | Expected |",
            "| --- | --- | --- | --- | --- | --- | --- |",
        ]
    )
    for question in report.questions:
        lines.append(question_row(question))
    if report.feature_question:
        lines.append(question_row(report.feature_question))

    lines.extend(["", "## Answers", ""])
    for question in report.questions:
        lines.extend(answer_block(question))
    if report.feature_question:
        lines.extend(answer_block(report.feature_question))

    if report.failures:
        lines.extend(["", "## Failures", ""])
        lines.extend(f"- {failure}" for failure in report.failures)
    if report.probe_failures:
        lines.extend(
            [
                "",
                "## Non-blocking probes",
                "",
                "These questions record known capability gaps. They do not fail "
                "the pipeline smoke job, but a pass should not be read as "
                "coverage of the probe.",
                "",
            ]
        )
        lines.extend(f"- {failure}" for failure in report.probe_failures)
    return "\n".join(lines) + "\n"


def question_row(question: QuestionResult) -> str:
    verdict = "PASS" if question.passed else "FAIL"
    blocking = "yes" if question.blocking else "probe"
    return (
        f"| {question.question_id} | {question.kind} | {blocking} | "
        f"{verdict} | {len(question.attempts)} | {question.seconds:.1f} | "
        f"{expectation_text(question)} |"
    )


def answer_block(question: QuestionResult) -> list[str]:
    last = question.attempts[-1] if question.attempts else None
    answer = last.output.strip() if last else "(no attempt)"
    if len(answer) > 1200:
        answer = answer[:1200] + "\n… (truncated; see answers/)"
    return [
        f"### {question.question_id}",
        "",
        f"Prompt: {question.prompt}",
        "",
        "````",
        answer,
        "````",
        "",
    ]


def main() -> int:
    args = parse_args()
    case_path = Path(args.case).resolve()
    case = json.loads(case_path.read_text(encoding="utf-8"))
    workdir = Path(args.workdir).resolve()
    workdir.mkdir(parents=True, exist_ok=True)
    report_dir = Path(args.report_dir).resolve()
    report = CaseReport(
        name=case.get("name", case_path.stem),
        repo=case["repo"],
        ref=case["ref"],
        binary=str(Path(args.binary).resolve()),
    )

    try:
        repo = clone(case, workdir)
        report.commit = commit_of(repo)
        config = write_config(workdir, args.config)

        index_case = case.get("index", {})
        report.index = index(repo, report.binary, config, float(index_case.get("max_seconds", 300)))
        if report.index.exit_code != 0:
            report.failures.append(f"index exited {report.index.exit_code}")
        else:
            report.status = status(repo, report.binary, config)
            check_index(report, index_case)

        for question in case.get("questions", []):
            result = check_question(repo, report.binary, config, question)
            report.questions.append(result)
            if not result.passed:
                message = (
                    f"question {result.question_id} did not satisfy: "
                    f"{expectation_text(result)}"
                )
                if result.blocking:
                    report.failures.append(message)
                else:
                    report.probe_failures.append(message)
                    print(f"::warning title=E2E probe {report.name}::{message}")

        feature = case.get("feature")
        if feature and not args.skip_feature:
            report.feature_file = feature["file"]
            apply_feature(repo, feature)
            report.feature_index = index(
                repo, report.binary, config, float(index_case.get("max_seconds", 300))
            )
            if report.feature_index.exit_code != 0:
                report.failures.append(
                    f"feature re-index exited {report.feature_index.exit_code}"
                )
            else:
                report.feature_question = check_question(
                    repo,
                    report.binary,
                    config,
                    {
                        "id": "feature-ingestion",
                        "kind": "feature",
                        "prompt": feature["question"],
                        "expect_all": feature.get("expect_all", []),
                        "expect_any": feature.get("expect_any", []),
                        "expect_none": feature.get("expect_none", []),
                        "timeout_seconds": feature.get("timeout_seconds", 300),
                    },
                )
                if not report.feature_question.passed:
                    report.failures.append(
                        "feature ingestion question did not satisfy: "
                        f"{expectation_text(report.feature_question)}"
                    )
    except Exception as error:  # noqa: BLE001 - the report must survive any failure
        report.failures.append(str(error))
    finally:
        write_report(report, report_dir)
        append_step_summary(report, report_dir)
        if not args.keep:
            shutil.rmtree(workdir / "repo", ignore_errors=True)

    if not report.passed:
        for failure in report.failures:
            print(f"::error title=E2E {report.name}::{failure}")
        print(f"E2E {report.name}: FAIL")
        return 1
    print(f"E2E {report.name}: PASS")
    return 0


def check_index(report: CaseReport, index_case: dict[str, Any]) -> None:
    """Applies the deterministic index assertions; no model is involved."""
    index_status = report.status.get("index", {})
    if not index_status.get("exists"):
        report.failures.append("status --json reports no index")
        return
    if index_status.get("stale"):
        report.failures.append("status --json reports a stale index")
    minimum = int(index_case.get("min_files", 1))
    files = int(index_status.get("source_files", 0))
    if files < minimum:
        report.failures.append(
            f"index has {files} source files, expected at least {minimum}"
        )


if __name__ == "__main__":
    sys.exit(main())
