"""Tests for the E2E answer matcher.

Run with ``python3 -m unittest discover -s scripts/e2e -p 'test_*.py'``. The
matcher is the only part of the E2E driver that decides pass or fail, so it is
tested without a model or a repository.
"""

from __future__ import annotations

import unittest

from run import QuestionResult, expectation_text, matches


class MatchesTest(unittest.TestCase):
    """Covers the all / any / none rules used by the question sets."""

    def test_all_requires_every_expected_fact(self) -> None:
        self.assertTrue(matches("defined in core/database.py", ["core/database.py"]))
        self.assertFalse(matches("defined in core/search.py", ["core/database.py"]))
        self.assertFalse(
            matches("typeUsername only", ["typeUsername", "typePassword", "clickLogin"])
        )

    def test_all_is_case_insensitive(self) -> None:
        self.assertTrue(matches("Found in CORE/DATABASE.PY", ["core/database.py"]))

    def test_any_accepts_equivalent_phrasings(self) -> None:
        self.assertTrue(
            matches("I could not find that symbol", [], ["could not find", "not found"])
        )
        self.assertFalse(matches("It is in core/database.py", [], ["not found"]))

    def test_none_rejects_a_known_wrong_answer(self) -> None:
        self.assertTrue(
            matches("core/database.py", ["core/database.py"], expect_none=["core/search.py"])
        )
        self.assertFalse(
            matches(
                "core/database.py or core/search.py",
                ["core/database.py"],
                expect_none=["core/search.py"],
            )
        )

    def test_combined_rules(self) -> None:
        output = "The volume is parsed with a regex into 50 mL."
        self.assertTrue(
            matches(output, ["volume"], ["regex", "unit"], expect_none=["price"])
        )
        self.assertFalse(
            matches(output, ["volume"], ["price", "brand"], expect_none=["price"])
        )

    def test_empty_rules_accept_any_output(self) -> None:
        self.assertTrue(matches("anything"))


class ExpectationTextTest(unittest.TestCase):
    """The report must show the same rule the matcher applies."""

    def test_renders_each_rule(self) -> None:
        question = QuestionResult(
            question_id="q",
            prompt="p",
            expect_all=["volume"],
            expect_any=["mL", "unit"],
            expect_none=["price"],
        )
        self.assertEqual(
            expectation_text(question),
            "all of ['volume']; any of ['mL', 'unit']; none of ['price']",
        )

    def test_renders_negative_only_question(self) -> None:
        question = QuestionResult(
            question_id="q",
            prompt="p",
            expect_all=[],
            expect_any=["not found"],
        )
        self.assertEqual(expectation_text(question), "any of ['not found']")


if __name__ == "__main__":
    unittest.main()
