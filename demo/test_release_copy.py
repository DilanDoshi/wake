"""The words v0.1.21 added to the site: the platforms it runs on, /usage, /pause and a
closed conversation that comes back. test_page.py holds the page's layout; this holds
what these four claims say, so a rewrite cannot quietly drop one.

    python3 -m unittest discover -s demo
"""

import os
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import cardcopy  # noqa: E402
import keycopy  # noqa: E402
import page  # noqa: E402


def card_prose(title: str) -> str:
    cards = [c for _, _, group in cardcopy.CARD_GROUPS for c in group]
    return next(c.prose for c in cards if c.title == title)


def key_desc(name: str) -> str:
    return next(r.desc for _, g in keycopy.KEY_GROUPS for r in g if name in r.show)


class ThePlatforms(unittest.TestCase):
    # The owner's wording (2026-12-19): macOS and Linux supported; Windows and others
    # coming soon. WSL2 is named as what works today, never as native support.
    def test_the_hero_says_which_platforms_are_supported(self):
        hero = page.hero()
        self.assertIn("macOS and Linux", hero)
        self.assertIn("Windows and others coming soon", hero)

    def test_what_you_need_says_wsl2_is_how_windows_runs_it_today(self):
        needs = page.requirements_section()
        self.assertIn("macOS and Linux are supported", needs)
        self.assertIn("Windows and other platforms are coming soon", needs)
        self.assertIn("WSL2", needs)
        self.assertNotIn("native Windows is supported", needs)


class TheNewCommands(unittest.TestCase):
    def test_the_usage_card_says_what_the_menu_shows_and_that_it_writes_nothing(self):
        prose = card_prose("/usage")
        for words in ("five-hour", "weekly", "tokens", "/usage @", "nothing is sent"):
            self.assertIn(words, prose)

    def test_the_pause_card_says_what_it_leaves_alone(self):
        prose = card_prose("/pause")
        for words in ("<code>esc</code>", "a whole team", "queued", "waiting on you"):
            self.assertIn(words, prose)

    def test_the_closing_card_says_a_reopened_conversation_is_read_back(self):
        prose = card_prose("Close a conversation, come back to your place")
        for words in ("<code>⌃W</code>", "transcript", "draft", "older"):
            self.assertIn(words, prose)

    def test_the_close_key_says_reopening_puts_you_back(self):
        self.assertIn("puts you back", key_desc("⌃W"))


if __name__ == "__main__":
    unittest.main()
