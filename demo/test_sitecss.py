"""The site's stylesheet and long code, checked: a link in the prose is the accent colour, and
the install command wraps inside its column. Run with the rest:

    python3 -m unittest discover -s demo
"""

import os
import re
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import page  # noqa: E402


def declarations(css: str, selector: str) -> str:
    """The declarations of every rule whose selector list names `selector`."""
    found = []
    for rule in re.finditer(r"([^{}]+)\{([^{}]*)\}", css):
        if selector in [x.strip() for x in rule.group(1).split(",")]:
            found.append(rule.group(2))
    return ";".join(found)


class TheLinksAndLongCode(unittest.TestCase):
    """A link in the prose is the accent colour (the browser's blue and purple clashed with the
    page), and the install command wraps inside its column instead of running over the next."""

    def test_links_in_prose_are_the_accent_colour_and_never_the_browsers_blue(self):
        for selector in ("footer a", ".note a", ".sub a", ".feat a"):
            with self.subTest(selector=selector):
                self.assertIn(
                    "color:var(--accent)", declarations(page.CSS, selector)
                )

    def test_a_link_shows_its_focus_and_hover_underline_like_the_notes_do(self):
        for selector in (".sub a:hover", ".feat a:hover", ".sub a:focus-visible"):
            with self.subTest(selector=selector):
                self.assertIn(
                    "border-bottom-color:var(--accent)",
                    declarations(page.CSS, selector),
                )

    def test_the_install_command_can_break_at_every_path_slash(self):
        html = page.index_page()
        got = re.search(r'<h3>Install</h3>\s*<p><code>(.*?)</code>', html, re.S)
        self.assertIsNotNone(got)
        code = got.group(1)
        self.assertEqual(code.replace("<wbr>", ""), page.INSTALL)  # copies as written
        longest = max(len(run) for run in re.split(r"<wbr>|\s+", code))
        self.assertLessEqual(longest, 28)  # a run that fits the narrowest note column

    def test_long_code_in_a_note_or_a_card_wraps_rather_than_overflowing(self):
        for selector in (".note code", ".feat code"):
            with self.subTest(selector=selector):
                self.assertIn(
                    "overflow-wrap:anywhere", declarations(page.CSS, selector)
                )


if __name__ == "__main__":
    unittest.main()
