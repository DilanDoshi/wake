"""Tests for scripts/scrub-fixtures.py's handling of an initialize reply's commands.

    python3 -m unittest discover -s scripts

Not part of `make ci`: internal/core/corpus_test.go's guard holds the corpus to what
this writes, and that is the gate. These hold the scrubber to the same words on the
hostile shapes an operator's skills can have.
"""

import importlib.util
import json
import pathlib
import unittest

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("scrub", HERE / "scrub-fixtures.py")
scrub = importlib.util.module_from_spec(spec)
spec.loader.exec_module(scrub)

SECRETS = ("billing", "secret", "production", "Déploie", "部署")


def scrubbed(*entries, mapping=None):
    body = {"commands": list(entries)}
    scrub.scrub_reply(body, mapping or {})
    return body["commands"]


class CommandEntries(unittest.TestCase):
    def test_an_entry_keeps_its_name_and_its_texts_as_the_scrubbers_own(self):
        [entry] = scrubbed({"name": "deploy", "description": "Deploy billing to production", "menuDescription": "Deploy billing"})
        self.assertEqual(entry["name"], "deploy")
        self.assertTrue(entry["description"].startswith("Made-up description for /deploy: "))
        self.assertEqual(entry["menuDescription"], "Made-up menu line for /deploy")

    def test_no_word_of_the_operators_survives_whatever_its_shape(self):
        hostile = [
            {"name": "deploy", "description": "Déploie la facturation 部署 billing secret"},
            {"name": "deploy", "description": {"x": "billing secret"}},
            {"name": "deploy", "menuDescription": ["billing secret"]},
            {"name": "deploy", "argumentHint": "<secret>", "aliases": ["secret"], "source": "user",
             "descriptionEnding": " (secret)", "Description": "secret", "menu_description": "secret"},
        ]
        for entry in hostile:
            text = json.dumps(scrubbed(entry), ensure_ascii=False)
            for word in SECRETS:
                self.assertNotIn(word, text, f"{word!r} survived {entry}")

    def test_an_empty_text_is_dropped_not_made_up(self):
        [entry] = scrubbed({"name": "deploy", "description": "", "menuDescription": None})
        self.assertEqual(entry, {"name": "deploy"})

    def test_a_name_that_is_not_command_shaped_takes_its_entry_with_it(self):
        for name in ("My Private Skill", "BillingDeploy", "déploie", "plugin:billing/secret"):
            self.assertEqual(scrubbed({"name": name, "description": "x"}), [], name)

    def test_an_operators_command_name_is_the_placeholder_everywhere_it_appears(self):
        [entry] = scrubbed({"name": "deploy", "description": "x"}, mapping={"deploy": "alpha25"})
        self.assertEqual(entry["name"], "alpha25")
        self.assertIn("/alpha25:", entry["description"])
        self.assertNotIn("deploy", json.dumps(entry))

    def test_an_operators_underscore_name_is_placeholdered_like_any_other(self):
        text = json.dumps({"type": "control_response", "response": {"response": {
            "commands": [{"name": "_acme-skill", "description": "x"}, {"name": "__remote-workflow"}]}}})
        names = set(scrub.slash_names(text))
        self.assertEqual(names, {"_acme-skill", "__remote-workflow"})
        mapping = scrub.build_slash_mapping({"_acme-skill"}, {"__remote-workflow"})
        [entry] = scrubbed({"name": "_acme-skill", "description": "x"}, mapping=mapping)
        self.assertNotIn("acme", json.dumps(entry))
        self.assertEqual(scrubbed({"name": "__remote-workflow"}, mapping=mapping), [{"name": "__remote-workflow"}])

    def test_scrubbing_twice_changes_nothing(self):
        once = scrubbed({"name": "deploy", "description": "x", "menuDescription": "y"})
        self.assertEqual(scrubbed(*once), once)


if __name__ == "__main__":
    unittest.main()
