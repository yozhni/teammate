#!/usr/bin/env python3
"""Synthetic tests for the agent-batch classifier.

The measurement driver is not part of the build, but its verdicts decide the
gates. These tests pin the expect_all / expect_any / expect_none semantics so a
question-set change cannot silently loosen a pass.

Run with: python3 -m unittest scripts/test_agent_batch.py
"""

from __future__ import annotations

import importlib.util
import sys
import unittest
from pathlib import Path

_MODULE_PATH = Path(__file__).with_name("agent-batch.py")
_SPEC = importlib.util.spec_from_file_location("agent_batch", _MODULE_PATH)
if _SPEC is None or _SPEC.loader is None:
    raise RuntimeError(f"cannot load {_MODULE_PATH}")
agent_batch = importlib.util.module_from_spec(_SPEC)
sys.modules["agent_batch"] = agent_batch
_SPEC.loader.exec_module(agent_batch)


def make_run(stdout: str, stderr: str = "") -> agent_batch.Run:
    return agent_batch.Run(
        turn=1,
        run=1,
        exit_code=0,
        seconds=0.0,
        stdout=stdout,
        stderr=stderr,
    )


class ClassifierTest(unittest.TestCase):
    def test_expect_all_requires_every_needle(self) -> None:
        run = make_run("defined in args.go")
        run.classify(expect_all=["args.go", "completions.go"])
        self.assertEqual(run.verdict, "WRONG")

        run = make_run("defined in args.go only")
        run.classify(expect_all=["args.go"])
        self.assertEqual(run.verdict, "CORRECT")

    def test_expect_any_requires_one_needle(self) -> None:
        run = make_run("this is not defined")
        run.classify(expect_any=["not defined", "not found"])
        self.assertEqual(run.verdict, "CORRECT")

        run = make_run("defined in args.go")
        run.classify(expect_any=["not defined", "not found"])
        self.assertEqual(run.verdict, "WRONG")

    def test_expect_none_rejects_a_needle(self) -> None:
        run = make_run("MinimumNArgs is defined in completions.go")
        run.classify(expect_all=["MinimumNArgs"], expect_none=["completions.go"])
        self.assertEqual(run.verdict, "WRONG")

        run = make_run("MinimumNArgs is defined in args.go")
        run.classify(expect_all=["MinimumNArgs"], expect_none=["completions.go"])
        self.assertEqual(run.verdict, "CORRECT")

    def test_raw_tool_tag_is_wrong(self) -> None:
        run = make_run('<tool name="find_definition" args>{"name": "Command"}</tool>')
        run.classify(expect_all=["Command"])
        self.assertEqual(run.verdict, "WRONG")

    def test_empty_stdout_is_empty(self) -> None:
        run = make_run("   ")
        run.classify(expect_any=["anything"])
        self.assertEqual(run.verdict, "EMPTY")

    def test_negative_phrase_list(self) -> None:
        run = make_run("CobraX is not defined in the index.")
        run.classify(expect_any=["not defined", "not found"])
        self.assertEqual(run.verdict, "CORRECT")


if __name__ == "__main__":
    unittest.main()
