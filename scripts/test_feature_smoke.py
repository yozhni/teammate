#!/usr/bin/env python3
"""Synthetic tests for the feature-smoke parser.

The smoke driver is not part of the build, but its classification decides
whether a nightly run is reported green. These tests pin the NDJSON parsing so
a format change cannot silently turn every run into "no-report".

Run with: python3 -m unittest scripts/test_feature_smoke.py
"""

from __future__ import annotations

import importlib.util
import json
import sys
import unittest
from pathlib import Path

_MODULE_PATH = Path(__file__).with_name("feature-smoke.py")
_SPEC = importlib.util.spec_from_file_location("feature_smoke", _MODULE_PATH)
if _SPEC is None or _SPEC.loader is None:
    raise RuntimeError(f"cannot load {_MODULE_PATH}")
feature_smoke = importlib.util.module_from_spec(_SPEC)
sys.modules["feature_smoke"] = feature_smoke
_SPEC.loader.exec_module(feature_smoke)


def model_event(seconds: float) -> str:
    return json.dumps({"type": "model", "data": {"stage": "next", "duration": int(seconds * 1e9)}})


def report_event(status: str, **fields: object) -> str:
    report = {"status": status, **fields}
    return json.dumps({"type": "report", "report": report})


class ParseReportTests(unittest.TestCase):
    def test_returns_the_last_report(self) -> None:
        stdout = "\n".join([report_event("red"), "not json", report_event("green", test_exit=0)])
        report = feature_smoke.parse_report(stdout)
        self.assertIsNotNone(report)
        self.assertEqual(report["status"], "green")
        self.assertEqual(report["test_exit"], 0)

    def test_ignores_other_events(self) -> None:
        stdout = "\n".join([json.dumps({"type": "plan", "data": {}}), "{}"])
        self.assertIsNone(feature_smoke.parse_report(stdout))

    def test_tolerates_truncated_json(self) -> None:
        self.assertIsNone(feature_smoke.parse_report('{"type":"report","report":{'))


class SlowCallTests(unittest.TestCase):
    def test_counts_only_calls_at_or_above_five_minutes(self) -> None:
        stdout = "\n".join([model_event(299.9), model_event(300), model_event(683)])
        self.assertEqual(feature_smoke.count_slow_calls(stdout), 2)

    def test_ignores_other_events(self) -> None:
        stdout = "\n".join([report_event("green"), json.dumps({"type": "test", "data": {"duration": 10**12}})])
        self.assertEqual(feature_smoke.count_slow_calls(stdout), 0)


class WarmupTests(unittest.TestCase):
    def test_converts_nanoseconds_to_seconds(self) -> None:
        summary = feature_smoke.summarize_warmup({
            "load_duration": 250_000_000_000,
            "eval_duration": 1_500_000_000,
            "total_duration": 252_000_000_000,
        })
        self.assertEqual(summary, {
            "load_seconds": 250.0,
            "eval_seconds": 1.5,
            "total_seconds": 252.0,
        })

    def test_missing_durations_are_zero(self) -> None:
        self.assertEqual(feature_smoke.summarize_warmup({}), {
            "load_seconds": 0.0,
            "eval_seconds": 0.0,
            "total_seconds": 0.0,
        })


class FixtureTests(unittest.TestCase):
    def test_config_uses_one_model_everywhere(self) -> None:
        rendered = feature_smoke.CONFIG.format(base_url="http://127.0.0.1:11434", model="qwen2.5-coder:7b")
        self.assertEqual(rendered.count("qwen2.5-coder:7b"), 2)
        self.assertIn("http://127.0.0.1:11434", rendered)
        self.assertIn("sandbox: none", rendered)

    def test_requirement_names_the_api(self) -> None:
        # The plan model sees file paths only, so the requirement must carry the
        # signature; otherwise even a good model invents an API.
        self.assertIn("func Sub(a, b int) int", feature_smoke.REQUIREMENT)


if __name__ == "__main__":
    unittest.main()


class ExitCodeTests(unittest.TestCase):
    def test_a_run_without_a_report_is_an_infrastructure_failure(self) -> None:
        # A crashed or misconfigured pipeline must not look observational: the
        # nightly job would stay green while the feature never ran.
        rows = [{"run": 1, "status": "no-report", "error": "panic"}]
        self.assertEqual(feature_smoke.exit_code(rows, require_green=False), 2)

    def test_a_red_run_is_observational_without_the_gate(self) -> None:
        rows = [{"run": 1, "status": "failed"}, {"run": 2, "status": "red"}]
        self.assertEqual(feature_smoke.exit_code(rows, require_green=False), 0)

    def test_a_red_run_fails_the_gate(self) -> None:
        rows = [{"run": 1, "status": "failed"}, {"run": 2, "status": "green"}]
        self.assertEqual(feature_smoke.exit_code(rows, require_green=True), 1)

    def test_all_green_passes(self) -> None:
        self.assertEqual(feature_smoke.exit_code([{"status": "green"}], require_green=True), 0)
