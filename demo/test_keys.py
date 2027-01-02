"""Tests for keys.py: the keys the landing site lists, read from Wake's Go source.

python3 -m unittest discover -s demo
"""

import os
import re
import shutil
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
sys.path.insert(0, HERE)

import keys  # noqa: E402
import keycopy  # noqa: E402

# legendEntries in the order the legend draws them (⌃V, the image paste, was added after v0.1.18).
LEGEND = [
    "↵",
    "⌃]",
    "esc",
    "⌃O",
    "⌃C",
    "⇥",
    "⇧⇥",
    "⌃X",
    "↑↓",
    "⇧↑↓",
    "⇧←→",
    "⌃D",
    "⌃Y",
    "⌃B",
    "⌃W",
    "⌃R",
    "⇞⇟",
    "End",
    "Home",
    "⌃E",
    "⌃V",
    "⌃F",
    "⌃Q",
    "⌃T",
    "⌃A",
]

SOURCE = """package ui
const (
	sendGlyph = "↵"
)
var legendEntries = []legendEntry{
	{sendGlyph, "send", "x"},
	// {"⌃Z", "a comment is not an entry", "no"},
	{"⌃]", "send now", "y"},
}
"""


def scratch_root(change=None) -> str:
    """A copy of the three Go files keys.py reads, each passed through change(name, text)."""
    root = tempfile.mkdtemp()
    os.makedirs(os.path.join(root, "internal", "ui"))
    for rel in (keys.LEGEND, keys.COMPOSER, keys.HELP):
        with open(os.path.join(ROOT, rel), encoding="utf-8") as fh:
            text = fh.read()
        if change:
            text = change(rel, text)
        with open(os.path.join(root, rel), "w", encoding="utf-8") as fh:
            fh.write(text)
    return root


class TheLegend(unittest.TestCase):
    def test_it_reads_every_legend_glyph_from_the_real_source(self):
        self.assertEqual(keys.glyphs(ROOT), LEGEND)

    def test_an_identifier_resolves_through_the_files_own_constants(self):
        self.assertEqual(keys.legend_glyphs(SOURCE), ["↵", "⌃]"])

    def test_a_comment_cannot_declare_an_entry(self):
        self.assertNotIn("⌃Z", keys.legend_glyphs(SOURCE))

    def test_an_expression_it_cannot_read_is_an_error_not_a_guess(self):
        source = SOURCE.replace("{sendGlyph,", '{sendGlyph + "x",')
        with self.assertRaises(ValueError):
            keys.legend_glyphs(source)

    def test_an_identifier_the_file_does_not_declare_is_an_error(self):
        with self.assertRaises(ValueError):
            keys.legend_glyphs(SOURCE.replace("{sendGlyph,", "{undeclaredGlyph,"))

    def test_a_source_with_no_legend_is_an_error(self):
        with self.assertRaises(ValueError):
            keys.legend_glyphs("package ui\n")


class ThePinnedKeys(unittest.TestCase):
    def check(self, change):
        root = scratch_root(change)
        self.addCleanup(shutil.rmtree, root)
        return root

    def test_the_real_source_passes(self):
        keys.check_pinned(ROOT)

    def test_a_changed_newline_binding_is_an_error(self):
        root = self.check(
            lambda rel, text: (
                text.replace('"alt+enter", "ctrl+j"', '"alt+enter", "ctrl+k"')
                if rel == keys.COMPOSER
                else text
            )
        )
        with self.assertRaises(ValueError):
            keys.check_pinned(root)

    def test_a_missing_emergency_exit_row_is_an_error(self):
        root = self.check(
            lambda rel, text: (
                text.replace("⌃C⌃C", "⌃C ⌃C") if rel == keys.HELP else text
            )
        )
        with self.assertRaises(ValueError):
            keys.check_pinned(root)

    def test_a_commented_out_newline_binding_does_not_count(self):
        stale = (
            '// InsertNewline = key.NewBinding(key.WithKeys("alt+enter", "ctrl+j"))\n'
        )
        root = self.check(
            lambda rel, text: (
                stale + text.replace('"alt+enter", "ctrl+j"', '"alt+enter", "ctrl+k"')
                if rel == keys.COMPOSER
                else text
            )
        )
        with self.assertRaises(ValueError):
            keys.check_pinned(root)

    def test_a_commented_out_emergency_exit_row_does_not_count(self):
        root = self.check(
            lambda rel, text: (
                '// helpRow{lead: "⌃C⌃C"}\n' + text.replace('"⌃C⌃C"', '"⌃C ⌃C"')
                if rel == keys.HELP
                else text
            )
        )
        with self.assertRaises(ValueError):
            keys.check_pinned(root)

    def test_glyphs_checks_the_pinned_keys_first(self):
        root = self.check(
            lambda rel, text: (
                text.replace("⌃C⌃C", "⌃C ⌃C") if rel == keys.HELP else text
            )
        )
        with self.assertRaises(ValueError):
            keys.glyphs(root)


class TheKeyRows(unittest.TestCase):
    def rows(self):
        return [row for _, group in keycopy.KEY_GROUPS for row in group]

    def test_every_legend_glyph_has_a_row_and_no_row_names_another_key(self):
        shown = {key for row in self.rows() for key in row.show}
        self.assertEqual(
            shown, set(keys.glyphs(ROOT)) | set(keycopy.KEYS_BEYOND_THE_LEGEND)
        )

    def test_the_groups_are_the_four_the_page_draws_in_order(self):
        self.assertEqual(
            [(title, len(group)) for title, group in keycopy.KEY_GROUPS],
            [("Sending", 11), ("Finding and moving", 9), ("Panes", 4), ("Leaving", 4)],
        )

    @staticmethod
    def ways_to_press(chip: str) -> set:
        """The chord sequences a drawn chip stands for: ↑↓ is two keys, esc esc one sequence."""
        two = re.fullmatch(r"([⌃⌥⇧]*)([↑↓←→⇞⇟])([↑↓←→⇞⇟])", chip)
        if two:
            return {(two.group(1) + two.group(2),), (two.group(1) + two.group(3),)}
        pair = re.fullmatch(r"(⌃[A-Z])(⌃[A-Z])", chip)
        if pair:
            return {(pair.group(1), pair.group(2))}
        return {tuple(chip.split(" "))}

    def test_a_rows_chords_are_exactly_what_its_chips_say_to_press(self):
        for row in self.rows():
            with self.subTest(keys=row.show):
                want = set().union(*(self.ways_to_press(chip) for chip in row.show))
                self.assertEqual(set(row.seqs), want)

    def test_every_row_has_a_name_and_a_sentence_and_a_chord_per_key(self):
        for row in self.rows():
            with self.subTest(keys=row.show):
                self.assertTrue(row.name.strip())
                self.assertGreaterEqual(len(row.desc), 20)
                self.assertTrue(row.seqs and all(seq for seq in row.seqs))


if __name__ == "__main__":
    unittest.main()
