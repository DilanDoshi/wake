"""Tests for the landing site's page layout (page.py) and its words (pagecopy.py).

    python3 -m unittest discover -s demo

They render the two pages from the copy, with no ffmpeg and no network, and hold
what the repo can check: the order the front page leads in, that every clip has a
well-formed tape it was filmed from, that a cut never runs past its recording, and
that the words do not still say what a review proved false. They cannot check a
sentence against the code it describes; that is a human's (or a reviewer's) job, and
RETIRED is where each sentence one caught goes so it cannot come back.
"""

import contextlib
import io
import json
import os
import re
import sys
import tempfile
import unittest
from html import escape
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import page  # noqa: E402
import cardcopy  # noqa: E402
import keycopy  # noqa: E402
import keyspage  # noqa: E402
import pagecopy  # noqa: E402
import shiftkeys  # noqa: E402

CLIPS = [c.clip for c in page.cuts()]

# The owner's list (2026-11-27): the mention-and-narrowing clip leads and the sidebar is sixth;
# friends follows, as its own section.
FRONT_PAGE = [
    "37-mention",
    "24-teams",
    "29-channels",
    "03-broadcast",
    "09-manager",
    "38-sidebar",
    "10-board",
    "05-blocked",
    "34-drag",
    "33-jump",
]

# Sentences found false or misleading in review, each as a phrase that must not
# come back: what it claimed, and what the code does (the adversarial review of
# the v0.1.17 refresh, checked against #249-#257).
RETIRED = [
    # Wake keeps no layout on disk: panes and columns are not restored (decisions, 2026-12-09).
    "team groups, the layout and the friend you picked",
    # A conversation is Wake's drawing of a headless session, so it looks and works like
    # Claude Code; it is not Claude Code itself (the owner's pick, 2026-11-28).
    "Open it, and you're in Claude Code",
    "Open it, and you&#x27;re in Claude Code",
    "as the real Claude Code conversation",
    "opens as a full Claude&nbsp;Code conversation",
    # ↵ opens as a click does; ⌃B and ⌃D are placements of their own.
    "exactly as a click on its row does",
    # An agent with no /color draws its drag tag in Wake's accent.
    "in its own colour",
    # The board keeps its plain dividers; only the roster draws boxes.
    "the board shelves them the same way",
    # Esc clears the filter only while the bar holds the keys.
    "until <code>esc</code> clears it",
    # No agent in the film has a colour, and the film has 21 agents, not fifty.
    "Fifty agents. Type three letters.",
    # A search-bar press takes no selection either.
    "on every surface it draws",
    # Fork is /fork; ⌃F is the finder.
    "<code>⌃F</code> forks",
    "⌃F forks",
    # The owner's plain-language rule (2026-11-27): words from CLAUDE.md, not a reader's.
    "a roster that ranks agents",
    "at Claude&nbsp;Code fidelity",
    "One airlock",
    "an attention-ranked roster",
    "drawn as records",
    "Mention one. Open one",
    # The adversarial review of the revamp (2026-11-27), each checked against the Go source:
    # a bare `wake` starts a NEW fleet, so the way back is `wake --fleet <name>`.
    "Run <code>wake</code> again",
    "<code>wake status</code> from any",
    # /login shows the status and the command to run; Wake never runs `claude auth login`.
    "hands the terminal to Claude Code's own sign-in",
    # Wake sends @all unchanged to every live agent, one turn each; nothing keeps them quiet.
    "they stay quiet unless they have something to say",
    # The manager runs with no connectors; Bash edits are not checkpointed; the trim fires at 3,000.
    "available to every agent Wake starts",
    "restore the files the agent changed since",
    "grows past 3,000 messages",
    # v0.1.19: /team adds a team and keeps the rest (an agent is on several), and a
    # `⌃Q⌃Q` fleet comes back as it was left on the next `wake --fleet`.
    "moves an agent from one box to another",
    "moving one is a single command",
    "brings any of them back later",
]


def sections(html: str) -> list[str]:
    """The clip ids of a page's sections, in the order the page draws them."""
    return re.findall(r'<section id="([^"]+)"', html)


def cards() -> list:
    return [c for _, _, group in cardcopy.CARD_GROUPS for c in group]


def card_prose(title: str) -> str:
    return next(c.prose for c in cards() if c.title == title)


def prose() -> str:
    """Every word of copy the site carries, for a claim to be searched for."""
    parts = [s.heading + " " + s.prose + " " + s.label for s in pagecopy.SHOTS]
    parts += [c.title + " " + c.prose for c in cards()]
    parts += [pagecopy.FRIENDS_PROSE] + [d for _, d in pagecopy.META.values()]
    return " ".join(parts)


def rendered() -> str:
    """Both pages as served, hero and head included."""
    return page.index_page() + page.features_page()


def tape(clip: str) -> list[str]:
    with open(os.path.join(HERE, "tapes", clip + ".tape"), encoding="utf-8") as fh:
        return [
            line.strip() for line in fh if line.strip() and not line.startswith("#")
        ]


class TheFrontPage(unittest.TestCase):
    def test_it_carries_the_home_sections_in_the_owners_order(self):
        self.assertEqual(
            [c for c in sections(page.index_page()) if c != "friends"], FRONT_PAGE
        )

    def test_it_leads_with_the_mention_and_narrowing_clip(self):
        self.assertEqual(sections(page.index_page())[0], "37-mention")

    def test_the_first_section_says_what_the_clip_shows(self):
        first = pagecopy.SHOTS[0]
        self.assertEqual(first.clip, "37-mention")
        self.assertIn("Mention one agent", first.heading)
        self.assertIn("Claude Code", first.heading)
        for words in ("<code>@omar</code>", "Delete the name, or send the message"):
            self.assertIn(words, first.prose)

    def test_it_carries_every_shot_in_order(self):
        self.assertEqual([s.clip for s in pagecopy.SHOTS], FRONT_PAGE)

    def test_a_clip_on_the_features_page_is_not_also_on_the_front_page(self):
        home = page.index_page()
        for card in cards():
            if card.cut:
                self.assertNotIn(f'src="media/{card.cut.clip}.mp4"', home)

    def test_the_hero_names_the_finder_and_the_drag_to_place_panes(self):
        hero = page.hero()
        self.assertIn("<code>⌃F</code>", hero)
        self.assertIn("drag-to-place panes", hero)

    def test_the_page_still_carries_what_a_visitor_needs_after_the_clips(self):
        index = page.index_page()
        for heading in ("what you need", "how it's built", "there's more"):
            self.assertIn(heading, index)


class TheFeaturesPage(unittest.TestCase):
    SEVEN = (
        "11-leaving",
        "14-workflow-view",
        "26-question",
        "30-bang",
        "31-wake-help",
        "35-search",
        "36-boxes",
    )

    def test_it_has_thirty_five_cards_in_groups_of_10_8_10_3_3_1(self):
        self.assertEqual(
            [len(group) for _, _, group in cardcopy.CARD_GROUPS], [10, 8, 10, 3, 3, 1]
        )
        self.assertEqual(len(cards()), 35)

    def test_seven_cards_carry_a_clip_and_they_are_the_named_seven(self):
        self.assertEqual(sorted(c.cut.clip for c in cards() if c.cut), list(self.SEVEN))

    def test_every_card_is_drawn_with_its_title_and_words(self):
        html = page.features_page()
        for card in cards():
            with self.subTest(title=card.title):
                self.assertIn(f"<h3>{card.title}</h3>", html)
                self.assertIn(card.prose, html)
                self.assertGreaterEqual(len(card.prose), 30)

    def test_a_card_with_a_clip_plays_it_small_under_its_words(self):
        html = page.features_page()
        self.assertEqual(html.count('<figure class="mini">'), len(self.SEVEN))
        for clip in self.SEVEN:
            card = re.search(
                rf'<div class="feat" id="{clip}">(.*?)</figure>', html, re.S
            )
            self.assertIsNotNone(card, clip)
            self.assertLess(card.group(1).index("<p>"), card.group(1).index("<video"))

    def test_no_clip_is_on_both_the_front_page_and_the_features_page(self):
        home = {s.clip for s in pagecopy.SHOTS} | {f.clip for f in pagecopy.FRIENDS}
        self.assertEqual(home & {c.cut.clip for c in cards() if c.cut}, set())

    def test_it_points_to_the_front_page_and_the_keys_page(self):
        html = page.features_page()
        self.assertIn('<a href="index.html">home page</a>', html)
        self.assertIn('<a href="keys.html">', html)

    def test_it_is_six_groups_and_has_no_friends_section(self):
        self.assertEqual(
            sections(page.features_page()),
            ["talking", "seeing", "running", "trouble", "beyond", "keys"],
        )

    def test_the_keys_card_links_the_keys_page(self):
        self.assertIn('href="keys.html"', card_prose("Every key, one keystroke away"))


class TheTapes(unittest.TestCase):
    def test_every_clip_has_a_tape_that_records_it_where_the_page_reads_it(self):
        for clip in CLIPS:
            with self.subTest(clip=clip):
                self.assertTrue(
                    os.path.exists(os.path.join(HERE, "tapes", clip + ".tape"))
                )
                self.assertIn(f"Output .work/out/{clip}.mp4", tape(clip))

    def test_every_tape_ends_after_a_show(self):
        # VHS runs a tape that never calls Show a second time: the second pass types
        # the whole staging into the room the first one left running.
        for clip in CLIPS:
            with self.subTest(clip=clip):
                lines = [line.split()[0] for line in tape(clip)]
                self.assertIn("Show", lines)
                if "Hide" in lines:
                    last_hide = len(lines) - 1 - lines[::-1].index("Hide")
                    self.assertIn("Show", lines[last_hide:])

    def test_a_retired_clip_has_no_tape(self):
        # 07-grid and 08-fork leave the site too, but build.sh's film still stitches their beats.
        for clip in ("12-filter", "25-done"):
            with self.subTest(clip=clip):
                self.assertFalse(
                    os.path.exists(os.path.join(HERE, "tapes", clip + ".tape"))
                )

    def test_no_clip_is_listed_twice(self):
        self.assertEqual(len(CLIPS), len(set(CLIPS)))


class TheGestures(unittest.TestCase):
    """A mouse tape and its gestures/<clip>.json say the same thing: the tape sets
    WAKE_GESTURES to the clip, types exactly the keys the file binds, and the file
    loads. A key typed but unbound reaches wake as itself; one bound but never typed
    is a gesture nobody films."""

    def files(self) -> list[str]:
        directory = os.path.join(HERE, "gestures")
        return sorted(f[:-5] for f in os.listdir(directory) if f.endswith(".json"))

    def test_there_is_a_gesture_file_for_each_tape_that_exports_one(self):
        exporting = [c for c in CLIPS if f'Type "export WAKE_GESTURES={c}"' in tape(c)]
        self.assertEqual(sorted(exporting), self.files())

    def test_a_tape_types_exactly_the_keys_its_file_binds(self):
        for clip in self.files():
            with self.subTest(clip=clip):
                path = shiftkeys.gesture_path(clip, os.path.join(HERE, "gestures"))
                bound = {b[0] + 0x60 for b in shiftkeys.load_gestures(path)}
                lines = tape(clip)
                body = lines[lines.index("Show") + 1 :]
                typed = {
                    ord(m.group(1).lower())
                    for line in body
                    if (m := re.fullmatch(r"Ctrl\+([A-Za-z])", line))
                }
                self.assertEqual(typed, bound)


class TheWords(unittest.TestCase):
    def test_no_copy_on_the_site_says_lone(self):
        # CLAUDE.md's word for a bare @name; a reader takes it for nonsense (the owner,
        # 2026-11-27). Whole word, so "alone" is fine.
        words = (
            rendered()
            + prose()
            + " ".join(r.name + " " + r.desc for _, g in keycopy.KEY_GROUPS for r in g)
        )
        self.assertIsNone(re.search(r"\blone\b", words, re.I))

    def test_no_sentence_a_review_proved_false_has_come_back(self):
        text = rendered() + prose()
        for phrase in RETIRED:
            with self.subTest(phrase=phrase):
                self.assertFalse(phrase in text, f"the copy says {phrase!r} again")

    def test_no_words_say_the_finders_key_forks(self):
        # ⌃F is the agent finder; fork is /fork (the finder's own PR moved it).
        pattern = re.compile(
            r"(?:⌃F|Ctrl\+F|\^F)(?:</code>)?\s+(?:forks?|will fork|to fork)", re.I
        )
        self.assertIsNone(pattern.search(rendered()))
        with open(os.path.join(HERE, "captions.py"), encoding="utf-8") as fh:
            self.assertNotIn(
                '"^F"', fh.read(), "the film's fork caption still names ^F"
            )

    def test_the_fork_card_names_the_commands_that_fork(self):
        fork = card_prose("/fork")
        self.assertIn("<code>/fork</code>", fork)
        self.assertIn("<code>/fork @name</code>", fork)

    def test_the_selection_card_names_both_places_a_press_does_not_select(self):
        note = card_prose("Select and copy with the mouse")
        self.assertIn("agent's own row", note)
        self.assertIn("search bar", note)

    def test_the_search_card_says_where_esc_clears_the_filter(self):
        self.assertIn("click the bar again", card_prose("Search the sidebar in place"))

    def test_every_search_description_fits_a_results_page(self):
        for page_name, (title, description) in pagecopy.META.items():
            with self.subTest(page=page_name):
                self.assertLessEqual(len(description), 170)
                self.assertLessEqual(len(title), 70)

    def test_the_share_image_is_the_finders_poster_whichever_clip_leads(self):
        head = page.page("index.html", "")
        self.assertEqual(pagecopy.SHARE_IMAGE, "33-jump")
        self.assertIn(f"/media/{pagecopy.SHARE_IMAGE}.jpg", head)
        self.assertNotEqual(pagecopy.SHOTS[0].clip, pagecopy.SHARE_IMAGE)
        self.assertIn("finder", head.split("og:image:alt")[1].split(">")[0])


class ThePosters(unittest.TestCase):
    def test_a_poster_is_three_fifths_in_unless_a_shot_names_its_frame(self):
        self.assertAlmostEqual(page.poster_at("no-such-clip", 30), 18.0)
        with mock.patch.dict(pagecopy.POSTERS, {"no-such-clip": 4.5}):
            self.assertAlmostEqual(page.poster_at("no-such-clip", 30), 4.5)

    def test_a_named_frame_is_inside_its_clip(self):
        cuts = {s.clip: s.dur for s in pagecopy.SHOTS}
        for clip, at in pagecopy.POSTERS.items():
            with self.subTest(clip=clip):
                self.assertIn(clip, cuts)
                self.assertLess(at, cuts[clip])

    def test_encode_takes_the_poster_where_poster_at_says(self):
        with (
            mock.patch.object(page, "run") as run,
            mock.patch.object(page.os.path, "getsize", return_value=1),
            mock.patch.dict(pagecopy.POSTERS, {"no-such-clip": 4.5}),
        ):
            page.encode("no-such-clip", 1.0, 30, "/tmp/media")
        poster = run.call_args_list[1].args[0]
        self.assertEqual(poster[poster.index("-ss") + 1], "4.5")


class TheCuts(unittest.TestCase):
    def test_a_recording_as_long_as_every_cut_asks_is_fine(self):
        self.assertEqual(page.short_cuts(lambda clip: 1000.0), [])

    def test_a_cut_that_runs_past_its_recording_is_named(self):
        shot = pagecopy.SHOTS[0]
        have = shot.start + shot.dur - 1.0
        problems = page.short_cuts(lambda clip: have if clip == shot.clip else 1000.0)
        self.assertEqual(len(problems), 1)
        self.assertIn(shot.clip, problems[0])

    def test_a_rounding_of_a_fraction_of_a_second_is_not_a_short_cut(self):
        shot = pagecopy.SHOTS[0]
        have = shot.start + shot.dur - 0.1
        self.assertEqual(
            page.short_cuts(lambda clip: have if clip == shot.clip else 1000.0), []
        )

    def test_a_missing_recording_is_a_problem_not_a_traceback(self):
        def missing(clip: str) -> float:
            raise FileNotFoundError(clip)

        problems = page.short_cuts(missing)
        self.assertEqual(len(problems), len(CLIPS))
        self.assertIn("no recording", problems[0])


ICON_LINKS = (
    '<link rel="icon" href="favicon.svg" type="image/svg+xml" sizes="any">',
    '<link rel="icon" href="favicon-32.png" type="image/png" sizes="32x32">',
    '<link rel="icon" href="favicon-48.png" type="image/png" sizes="48x48">',
    '<link rel="apple-touch-icon" href="apple-touch-icon.png">',
)
ICON_FILES = ("favicon.svg", "favicon-32.png", "favicon-48.png", "apple-touch-icon.png")


class TheIcon(unittest.TestCase):
    def test_every_page_links_exactly_the_four_icons(self):
        pages = {
            "index": page.index_page(),
            "features": page.features_page(),
            "keys": page.keys_page(),
            "releases": page.page("releases.html", ""),
        }
        for name, html in pages.items():
            with self.subTest(page=name):
                found = re.findall(r'<link rel="[^"]*icon[^"]*"[^>]*>', html)
                self.assertEqual(found, list(ICON_LINKS))

    def test_the_apple_icons_ground_is_the_sites_light_ground(self):
        import favicon

        light = re.search(r"--ground:(#[0-9a-fA-F]{6})", page.CSS).group(1)
        self.assertEqual(favicon.GROUND, light.lower())


class Built:
    """What one run of main() did to a scratch checkout."""

    def __init__(self, stubs, written, icons, stdout, exit):
        self.stubs, self.written, self.icons = stubs, written, icons
        self.stdout, self.exit = stdout, exit


class TheBuild(unittest.TestCase):
    def build(self, *flags, media=True, root=None, target=lambda d: d, stale=()):
        """Run main() into a scratch checkout with the slow parts stubbed out.

        Reading a recording or calling ffmpeg is an AssertionError wherever the test
        runs, so a machine with recordings cannot hide one.
        """
        with tempfile.TemporaryDirectory() as dest:
            if media:
                os.mkdir(os.path.join(dest, "media"))
                for name in stale:
                    with open(os.path.join(dest, "media", name), "wb") as fh:
                        fh.write(b"x")
            out, stubs, caught = io.StringIO(), {}, None
            with contextlib.ExitStack() as stack:
                stack.enter_context(
                    mock.patch.object(sys, "argv", ["page.py", target(dest), *flags])
                )
                stack.enter_context(contextlib.redirect_stdout(out))
                if root is not None:
                    stack.enter_context(mock.patch.object(page, "ROOT", root))
                for name, result in (
                    ("fetch_releases", []),
                    ("short_cuts", []),
                    ("encode", 1024),
                ):
                    stubs[name] = stack.enter_context(
                        mock.patch.object(page, name, return_value=result)
                    )
                for name in ("recorded_length", "run"):
                    stubs[name] = stack.enter_context(
                        mock.patch.object(page, name, side_effect=AssertionError(name))
                    )
                try:
                    page.main()
                except SystemExit as err:
                    caught = err
            written = sorted(os.listdir(dest))
            if "media" in written:
                written[written.index("media")] = "media/" + ",".join(
                    sorted(os.listdir(os.path.join(dest, "media")))
                )
            icons = {}
            for name in ICON_FILES:
                if name in written:
                    with open(os.path.join(dest, name), "rb") as fh:
                        icons[name] = fh.read()
        return Built(stubs, written, icons, out.getvalue(), caught)

    def test_a_pages_only_run_encodes_no_clip_and_reads_no_recording(self):
        run = self.build("--pages-only")
        self.assertIsNone(run.exit)
        run.stubs["encode"].assert_not_called()
        run.stubs["short_cuts"].assert_not_called()
        self.assertIn("media/", run.written)  # still there, and still empty

    def test_a_pages_only_run_writes_the_pages_and_the_icons(self):
        import favicon

        run = self.build("--pages-only")
        for name in (
            "index.html",
            "features.html",
            "releases.html",
            "keys.html",
            "robots.txt",
            "sitemap.xml",
        ):
            self.assertIn(name, run.written)
        self.assertEqual(run.icons, favicon.files(os.path.dirname(HERE)))

    def test_a_pages_only_run_does_not_say_it_made_media(self):
        out = self.build("--pages-only").stdout
        self.assertIn("media untouched", out)
        self.assertNotIn("MB of media", out)

    def test_a_pages_only_run_needs_the_clips_its_pages_link_to(self):
        run = self.build("--pages-only", media=False)
        self.assertIn("media", str(run.exit))
        self.assertEqual(run.written, [])
        run = self.build("--pages-only", target=lambda d: os.path.join(d, "missing"))
        self.assertIn("media", str(run.exit))

    def test_a_full_run_still_encodes_every_clip_and_writes_the_icons(self):
        run = self.build(media=False)
        self.assertIsNone(run.exit)
        self.assertEqual(run.stubs["encode"].call_count, len(page.cuts()))
        self.assertTrue(any(w.startswith("media/") for w in run.written))
        self.assertEqual(sorted(run.icons), sorted(ICON_FILES))

    def test_a_full_run_prunes_media_no_page_links_and_says_what_it_removed(self):
        run = self.build(stale=("99-retired.mp4", "99-retired.jpg", "33-jump.mp4"))
        self.assertIsNone(run.exit)
        # media/ is listed as one entry: only the linked file is left in it.
        self.assertIn("media/33-jump.mp4", run.written)
        self.assertIn("removed 99-retired.jpg", run.stdout)
        self.assertIn("removed 99-retired.mp4", run.stdout)
        self.assertNotIn("removed 33-jump", run.stdout)

    def test_pages_only_and_releases_only_runs_never_prune(self):
        stale = ("99-retired.mp4", "99-retired.jpg")
        kept = "media/99-retired.jpg,99-retired.mp4"
        self.assertIn(kept, self.build("--pages-only", stale=stale).written)
        self.assertIn(kept, self.build("--releases-only", stale=stale).written)

    def test_a_releases_only_run_writes_the_releases_page_and_nothing_else(self):
        run = self.build("--releases-only", media=False)
        self.assertIsNone(run.exit)
        self.assertEqual(run.written, ["releases.html"])

    def test_pages_only_and_releases_only_together_are_refused(self):
        run = self.build("--pages-only", "--releases-only")
        self.assertIn("--pages-only", str(run.exit))

    def test_a_misspelt_option_is_refused_not_taken_for_the_checkout(self):
        run = self.build("--pages-onyl", media=False)
        self.assertIn("--pages-onyl", str(run.exit))
        self.assertEqual(run.written, [])
        run.stubs["fetch_releases"].assert_not_called()

    def test_an_icon_that_cannot_be_built_stops_a_full_run_before_anything_is_written(
        self,
    ):
        with tempfile.TemporaryDirectory() as empty_root:
            run = self.build(root=empty_root, media=False)
        self.assertIn("icon", str(run.exit))
        self.assertEqual(run.written, [])
        run.stubs["fetch_releases"].assert_not_called()
        run.stubs["encode"].assert_not_called()

    def test_an_icon_that_cannot_be_built_stops_a_pages_only_run_too(self):
        with tempfile.TemporaryDirectory() as empty_root:
            run = self.build("--pages-only", root=empty_root)
        self.assertIn("icon", str(run.exit))
        self.assertEqual(run.written, ["media/"])


class TheKeysPage(unittest.TestCase):
    def outside_scripts(self) -> str:
        return re.sub(r"<script.*?</script>", "", page.keys_page(), flags=re.S)

    def test_the_list_is_in_the_page_without_javascript(self):
        body = self.outside_scripts()
        for _, rows in keycopy.KEY_GROUPS:
            for row in rows:
                with self.subTest(keys=row.show):
                    for chip in row.show:
                        self.assertIn(f"<code>{escape(chip)}</code>", body)
                    self.assertIn(escape(row.name), body)
                    self.assertIn(escape(row.desc), body)

    def test_the_finder_is_hidden_until_the_script_runs(self):
        self.assertIn('class="k-finder" hidden', page.keys_page())

    def test_every_element_the_script_looks_up_is_in_the_page(self):
        body = keyspage.keys_body()
        ids = re.findall(r'getElementById\("([^"]+)"\)', keyspage.KEYS_JS)
        self.assertGreaterEqual(len(ids), 8)
        for found in ids:
            with self.subTest(id=found):
                self.assertIn(f'id="{found}"', body)
        for cls in re.findall(
            r'querySelector(?:All)?\("\.([A-Za-z0-9_-]+)"\)', keyspage.KEYS_JS
        ):
            with self.subTest(cls=cls):
                self.assertIn(cls, body)

    def test_the_page_carries_the_script_after_the_data_it_reads(self):
        html = page.keys_page()
        self.assertIn(keyspage.KEYS_LOGIC_JS + keyspage.KEYS_JS, html)
        self.assertLess(html.index('id="keys-data"'), html.index(keyspage.KEYS_JS))
        self.assertIn('<input type="checkbox" id="k-capture" checked>', html)

    def test_the_embedded_data_is_the_key_groups(self):
        found = re.search(
            r'<script type="application/json" id="keys-data">(.*?)</script>',
            page.keys_page(),
            re.S,
        )
        expected = [
            [
                title,
                [
                    {
                        "show": list(r.show),
                        "seqs": [list(s) for s in r.seqs],
                        "name": r.name,
                        "desc": r.desc,
                    }
                    for r in rows
                ],
            ]
            for title, rows in keycopy.KEY_GROUPS
        ]
        self.assertEqual(json.loads(found.group(1)), expected)

    def test_the_embedded_data_cannot_end_or_reopen_the_script_block(self):
        row = keycopy.KeyRow(("x",), (("x",),), "name", "</script><!--<script>alert(1)")
        with mock.patch.object(keyspage, "KEY_GROUPS", [("group", [row])]):
            data = keyspage.data_json()
        self.assertNotIn("<", data)
        self.assertEqual(json.loads(data)[0][1][0]["desc"], row.desc)

    def test_the_page_claims_no_more_than_it_lists(self):
        words = (page.keys_page() + " ".join(pagecopy.META["keys.html"])).lower()
        self.assertNotIn("every key wake reads", words)

    def test_every_page_links_keys_after_releases(self):
        pages = (
            page.index_page(),
            page.features_page(),
            page.keys_page(),
            page.page("releases.html", ""),
        )
        for html in pages:
            nav = re.search(r'<nav class="top">.*?</nav>', html, re.S).group(0)
            self.assertEqual(
                re.findall(r'<a [^>]*href="([a-z]+\.html)"', nav),
                ["index.html", "features.html", "releases.html", "keys.html"],
            )

    def test_the_keys_page_is_current_only_on_itself(self):
        self.assertIn('<a href="keys.html" aria-current="page">', page.keys_page())
        self.assertNotIn('aria-current="page">Keys', page.index_page())

    def test_the_sitemap_lists_the_keys_page(self):
        with tempfile.TemporaryDirectory() as dest:
            page.write_crawl_files(dest, {})
            with open(os.path.join(dest, "sitemap.xml"), encoding="utf-8") as fh:
                self.assertIn(f"<loc>{page.SITE}/keys</loc>", fh.read())

    def test_the_keys_style_is_on_the_keys_page_alone(self):
        self.assertIn(".k-finder", page.keys_page())
        self.assertNotIn(".k-finder", page.index_page())


class ThePrune(unittest.TestCase):
    def site(self, files, others=()):
        """A scratch site checkout: media/ holding files, and `others` beside and below it."""
        root = tempfile.TemporaryDirectory()
        self.addCleanup(root.cleanup)
        dest = os.path.join(root.name, "site")
        os.makedirs(os.path.join(dest, "media", "sub"))
        for rel in [os.path.join("media", f) for f in files] + list(others):
            with open(os.path.join(dest, rel), "wb") as fh:
                fh.write(b"x")
        return dest

    def listing(self, dest, sub="media"):
        return sorted(os.listdir(os.path.join(dest, sub)))

    def test_it_removes_an_unreferenced_clip_and_its_poster(self):
        dest = self.site(["a.mp4", "a.jpg", "b.mp4", "b.jpg"])
        gone = page.prune_media(dest, {"b.mp4", "b.jpg"})
        self.assertEqual(gone, ["a.jpg", "a.mp4"])
        self.assertEqual(self.listing(dest), ["b.jpg", "b.mp4", "sub"])

    def test_it_keeps_every_referenced_file(self):
        dest = self.site(["a.mp4", "a.jpg"])
        self.assertEqual(page.prune_media(dest, {"a.mp4", "a.jpg"}), [])
        self.assertEqual(self.listing(dest), ["a.jpg", "a.mp4", "sub"])

    def test_it_removes_only_clips_and_posters_directly_in_media(self):
        # A note, a file in a subdirectory, and files beside media/ all survive.
        dest = self.site(
            ["a.mp4", "notes.txt", "sub/c.mp4"], others=["favicon.svg", "index.html"]
        )
        self.assertEqual(page.prune_media(dest, set()), ["a.mp4"])
        self.assertEqual(self.listing(dest), ["notes.txt", "sub"])
        self.assertEqual(self.listing(dest, "media/sub"), ["c.mp4"])
        self.assertEqual(
            self.listing(dest, "."), ["favicon.svg", "index.html", "media"]
        )

    def test_it_never_follows_a_link_out_of_media(self):
        dest = self.site([], others=["outside.mp4"])
        os.symlink(
            os.path.join(dest, "outside.mp4"), os.path.join(dest, "media", "link.mp4")
        )
        self.assertEqual(page.prune_media(dest, set()), [])
        self.assertTrue(os.path.exists(os.path.join(dest, "outside.mp4")))

    def test_it_never_follows_a_media_directory_that_is_a_link(self):
        # A linked media/ would send the deletes outside the checkout.
        with tempfile.TemporaryDirectory() as root:
            elsewhere = os.path.join(root, "elsewhere")
            os.makedirs(elsewhere)
            with open(os.path.join(elsewhere, "a.mp4"), "wb") as fh:
                fh.write(b"x")
            dest = os.path.join(root, "site")
            os.makedirs(dest)
            os.symlink(elsewhere, os.path.join(dest, "media"))
            self.assertEqual(page.prune_media(dest, set()), [])
            self.assertEqual(os.listdir(elsewhere), ["a.mp4"])

    def test_the_share_images_poster_is_always_wanted(self):
        with mock.patch.object(page, "SHARE_IMAGE", "99-share"):
            self.assertIn("99-share.jpg", page.wanted_media())

    def test_a_directory_named_like_a_clip_is_left_alone_and_does_not_stop_the_run(
        self,
    ):
        dest = self.site([])
        os.makedirs(os.path.join(dest, "media", "x.mp4"))
        self.assertEqual(page.prune_media(dest, set()), [])
        self.assertIn("x.mp4", self.listing(dest))

    def test_it_touches_nothing_without_a_media_directory(self):
        with tempfile.TemporaryDirectory() as dest:
            self.assertEqual(page.prune_media(dest, set()), [])
            self.assertEqual(os.listdir(dest), [])

    def test_the_wanted_files_are_a_clip_and_a_poster_for_every_cut(self):
        want = page.wanted_media()
        for clip in CLIPS:
            self.assertIn(clip + ".mp4", want)
            self.assertIn(clip + ".jpg", want)
        self.assertEqual(len(want), 2 * len(CLIPS))


class TheMedia(unittest.TestCase):
    def test_every_clip_is_played_with_its_mp4_and_its_poster(self):
        html = page.index_page() + page.features_page()
        for cut in page.cuts():
            with self.subTest(clip=cut.clip):
                self.assertIn(f'src="media/{cut.clip}.mp4"', html)
                self.assertIn(f'poster="media/{cut.clip}.jpg"', html)

    def test_every_media_link_a_page_emits_is_a_file_the_build_keeps(self):
        # prune_media keeps only wanted_media(): a link outside it is a 404 the next build
        # makes worse by deleting the file.
        html = page.index_page() + page.features_page() + page.keys_page()
        links = set(re.findall(r"media/([A-Za-z0-9._-]+\.(?:mp4|jpg))", html))
        self.assertTrue(links)
        self.assertLessEqual(links, page.wanted_media())


class TheNav(unittest.TestCase):
    # Brand, four links and a button need about 420 px at the phone size, and a phone is 375
    # (320 on a small one): measured in a browser on 2026-11-27, when the Keys link was added.
    def test_the_nav_tightens_for_a_phone(self):
        self.assertRegex(page.CSS, r"@media \(max-width:420px\)[^@]*nav\.top \.wrap")

    def test_the_nav_drops_the_github_link_on_a_small_phone(self):
        self.assertRegex(page.CSS, r"@media \(max-width:340px\)[^@]*nav\.top a\[href")


class TheFiles(unittest.TestCase):
    # CLAUDE.md: 800 lines is the hard maximum for a source file.
    HARD_MAX = 800

    def test_no_demo_source_file_crosses_the_hard_max(self):
        for name in sorted(os.listdir(HERE)):
            if not name.endswith(".py"):
                continue
            with self.subTest(file=name):
                with open(os.path.join(HERE, name), encoding="utf-8") as fh:
                    self.assertLessEqual(sum(1 for _ in fh), self.HARD_MAX)


if __name__ == "__main__":
    unittest.main()
