"""Tests for the keys page's script. Its logic is plain JavaScript run under node, with
no browser, against the real key rows; the DOM wiring around it is checked by hand
(plan Task 11).

    python3 -m unittest discover -s demo
"""

import json
import os
import shutil
import subprocess
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import keyspage  # noqa: E402


def run(body: str):
    """Evaluate `body` (which sets `out`) against KEYS_LOGIC_JS under node; the JSON out."""
    script = (
        '(() => { "use strict"; const module = {exports: {}};\n'
        + keyspage.KEYS_LOGIC_JS
        + "\nconst L = module.exports; let out;\n"
        + f"const GROUPS = {keyspage.data_json()};\n"
        + body
        + "\nconsole.log(JSON.stringify(out)); })();"
    )
    done = subprocess.run(["node", "-e", script], capture_output=True, text=True)
    if done.returncode:
        raise AssertionError("node failed:\n" + done.stderr)
    return json.loads(done.stdout)


def ev(key, code="", **mods):
    return {"key": key, "code": code, **mods}


class NodeCase(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if not shutil.which("node"):
            raise AssertionError("node is needed to test the keys page's script")


class TheChords(NodeCase):
    CASES = [
        (ev("f", "KeyF", ctrlKey=True), "⌃F"),
        # A non-QWERTY layout: the key labelled A sits where QWERTY has Q.
        (ev("a", "KeyQ", ctrlKey=True), "⌃A"),
        # A Mac: with option held, event.key is the symbol and only the code names the key.
        (ev("ƒ", "KeyF", altKey=True), "⌥F"),
        (ev("]", "BracketRight", ctrlKey=True), "⌃]"),
        # Tab is never taken, or the box would trap keyboard focus.
        (ev("Tab", "Tab", shiftKey=True), None),
        (ev("Tab", "Tab"), None),
        # AltGr is ctrl and alt together on Windows: it types a character on many layouts.
        (ev("@", "KeyQ", ctrlKey=True, altKey=True), None),
        (ev("Enter", "Enter", altKey=True), "⌥↵"),
        (ev("Escape", "Escape"), "esc"),
        (ev("ArrowUp", "ArrowUp", shiftKey=True), "⇧↑"),
        (ev("PageDown", "PageDown"), "⇟"),
        (ev("a", "KeyA"), None),
        (ev("A", "KeyA", shiftKey=True), None),
        (ev("Control", "ControlLeft", ctrlKey=True), None),
        (ev("r", "KeyR", metaKey=True), None),
        (ev("f", "KeyF", ctrlKey=True, metaKey=True), None),
    ]

    def test_each_event_is_the_chord_it_presses_or_none(self):
        got = run(f"out = {json.dumps([e for e, _ in self.CASES])}.map(L.chordOf);")
        for (event, want), have in zip(self.CASES, got):
            with self.subTest(event=event):
                self.assertEqual(have, want)


class TheTextKeys(NodeCase):
    def test_altgr_reported_by_the_modifier_state_is_text_not_a_chord(self):
        got = run("""
const altgr = {key: "@", code: "KeyQ", altKey: true, getModifierState: (m) => m === "AltGraph"};
const plain = {key: "f", code: "KeyF", altKey: true, getModifierState: () => false};
out = [L.chordOf(altgr), L.chordOf(plain)];
""")
        self.assertEqual(got, [None, "⌥F"])

    def test_a_chord_no_row_uses_is_shown_but_left_to_the_browser(self):
        # Undo, view source, the address bar: the page has no row for them, so it must not take them.
        for key in "zul":  # ⌃X, ⌃R and ⌃V are Wake keys, so they are not in this list
            with self.subTest(key=key):
                got = pressed([(ev(key, "Key" + key.upper(), ctrlKey=True), 0)])
                self.assertEqual(got["prevents"], [False])
                self.assertEqual(got["chips"], ["⌃" + key.upper()])

    def test_a_chord_a_row_uses_is_still_taken(self):
        for event in (CF, ESC, ev("c", "KeyC", ctrlKey=True)):
            with self.subTest(key=event["key"]):
                self.assertEqual(pressed([(event, 0)])["prevents"], [True])

    def test_a_held_unknown_chord_is_not_taken_either(self):
        got = pressed([(ev("z", "KeyZ", ctrlKey=True, repeat=True), 0)])
        self.assertEqual(got["prevents"], [False])

    def test_input_method_composition_is_text_not_a_chord(self):
        for event in (
            ev("Enter", "Enter", isComposing=True),
            ev("ArrowDown", "ArrowDown", isComposing=True),
            ev("Escape", "Escape", keyCode=229),
        ):
            with self.subTest(key=event["key"]):
                got = pressed([(event, 0)])
                self.assertEqual(got["prevents"], [False])
                self.assertEqual(got["chips"], [])

    def test_tab_leaves_the_box_with_capture_on(self):
        for event in (ev("Tab", "Tab"), ev("Tab", "Tab", shiftKey=True)):
            with self.subTest(shift=bool(event.get("shiftKey"))):
                got = pressed([(event, 0)])
                self.assertEqual(got["prevents"], [False])
                self.assertEqual(got["chips"], [])

    def test_the_idle_hint_says_tab_moves_focus_as_usual(self):
        self.assertIn("⇥ moves focus as usual; find it by name", keyspage.KEYS_JS)


def pressed(presses):
    """Press [(event, ms since the last press)] from a fresh state: (chips, prevents)."""
    return run(f"""
const pre = L.buildPrefixes(GROUPS);
let s = {{chips: [], lastAt: 0, capture: true, text: ""}}, t = 1000;
const prevents = [];
for (const [e, gap] of {json.dumps(presses)}) {{
  t += gap;
  const r = L.step(s, e, t, pre);
  s = r.state;
  prevents.push(r.prevent);
}}
out = {{chips: s.chips, text: s.text, prevents}};
""")


CF, CB, CC, CQ = (ev(k, "Key" + k.upper(), ctrlKey=True) for k in "fbcq")
ESC = ev("Escape", "Escape")


class TheSteps(NodeCase):
    def test_a_key_continues_a_sequence_only_when_the_pair_starts_one(self):
        for presses, want in (
            ([(ESC, 0), (ESC, 100)], ["esc", "esc"]),
            ([(CC, 0), (CC, 100)], ["⌃C", "⌃C"]),
            ([(CF, 0), (CB, 100)], ["⌃B"]),
            ([(CC, 0), (CQ, 100)], ["⌃Q"]),
            ([(ESC, 0), (ESC, 2000)], ["esc"]),
            ([(ESC, 0), (ESC, 100), (ESC, 100)], ["esc"]),
        ):
            with self.subTest(
                presses=[p[0]["key"] for p in presses], gaps=[p[1] for p in presses]
            ):
                self.assertEqual(pressed(presses)["chips"], want)

    def test_a_command_key_belongs_to_the_browser(self):
        for event in (
            ev("r", "KeyR", metaKey=True),
            ev("v", "KeyV", metaKey=True),
            ev("l", "KeyL", metaKey=True),
            # With a modifier or a named key the command key is what makes it the browser's:
            ev("i", "KeyI", metaKey=True, altKey=True),  # developer tools
            ev("ArrowLeft", "ArrowLeft", metaKey=True),  # back
        ):
            with self.subTest(key=event["key"]):
                got = pressed([(event, 0)])
                self.assertEqual(got["prevents"], [False])
                self.assertEqual(got["chips"], [])
        self.assertEqual(pressed([(CF, 0)])["prevents"], [True])

    def test_plain_typing_is_left_to_the_box(self):
        got = pressed([(ev("a", "KeyA"), 0), (ev("A", "KeyA", shiftKey=True), 50)])
        self.assertEqual(got["prevents"], [False, False])
        self.assertEqual(got["chips"], [])

    def test_a_held_chord_is_prevented_and_ignored(self):
        got = pressed([(CF, 0), ({**CF, "repeat": True}, 30)])
        self.assertEqual(got["prevents"], [True, True])
        self.assertEqual(got["chips"], ["⌃F"])

    def test_a_held_letter_is_not_prevented(self):
        got = pressed([(ev("a", "KeyA", repeat=True), 0)])
        self.assertEqual(got["prevents"], [False])

    def test_backspace_removes_the_last_chip_only_from_an_empty_box(self):
        chips = run("""
let s = {chips: ["esc", "esc"], lastAt: 0, capture: true, text: ""};
const back = {key: "Backspace", code: "Backspace"};
const a = L.step(s, back, 10, L.buildPrefixes(GROUPS));
const typed = L.step({...s, text: "ab"}, back, 10, L.buildPrefixes(GROUPS));
out = {a: a.state.chips, aPrevent: a.prevent, typedPrevent: typed.prevent, typedChips: typed.state.chips};
""")
        self.assertEqual(
            chips,
            {
                "a": ["esc"],
                "aPrevent": True,
                "typedPrevent": False,
                "typedChips": ["esc", "esc"],
            },
        )

    def test_with_capture_off_nothing_is_prevented_or_recorded(self):
        got = run(f"""
const pre = L.buildPrefixes(GROUPS);
const s = {{chips: [], lastAt: 0, capture: false, text: ""}};
out = {json.dumps([CF, ESC, ev("Tab", "Tab")])}.map(e => {{
  const r = L.step(s, e, 10, pre);
  return [r.prevent, r.state.chips];
}});
""")
        self.assertEqual(got, [[False, []]] * 3)

    def test_words_clear_the_chips_and_a_chord_clears_the_words(self):
        got = run(f"""
const pre = L.buildPrefixes(GROUPS);
const typed = L.typeText({{chips: ["⌃F"], lastAt: 5, capture: true, text: ""}}, "park");
const chord = L.step(typed, {json.dumps(CB)}, 10, pre).state;
out = {{typed: [typed.chips, typed.text], chord: [chord.chips, chord.text]}};
""")
        self.assertEqual(got, {"typed": [[], "park"], "chord": [["⌃B"], ""]})

    def test_step_leaves_the_state_it_was_given_alone(self):
        got = run(f"""
const s = Object.freeze({{chips: Object.freeze(["esc"]), lastAt: 1, capture: true, text: ""}});
const before = JSON.stringify(s);
L.step(s, {json.dumps(ESC)}, 50, L.buildPrefixes(GROUPS));
L.typeText(s, "x");
out = JSON.stringify(s) === before;
""")
        self.assertTrue(got)


class TheRowStates(NodeCase):
    def states(self, chips=(), text=""):
        return run(f"""
const s = {{chips: {json.dumps(list(chips))}, lastAt: 0, capture: true, text: {json.dumps(text)}}};
const out0 = {{}};
for (const row of GROUPS.flatMap(([, rows]) => rows)) out0[row.name] = L.stateOf(row, s);
out = out0;
""")

    def test_one_esc_hits_interrupt_and_starts_clear_or_rewind(self):
        got = self.states(chips=["esc"])
        self.assertEqual(got["Interrupt"], "hit")
        self.assertEqual(got["Clear or rewind"], "partial")
        self.assertEqual(
            sorted(k for k, v in got.items() if v), ["Clear or rewind", "Interrupt"]
        )

    def test_esc_esc_hits_clear_or_rewind_alone(self):
        got = self.states(chips=["esc", "esc"])
        self.assertEqual([k for k, v in got.items() if v], ["Clear or rewind"])
        self.assertEqual(got["Clear or rewind"], "hit")

    def test_words_hit_by_name_or_description(self):
        got = self.states(text="close pane")
        self.assertEqual([k for k, v in got.items() if v], ["Close pane"])

    def test_words_match_a_description_alone(self):
        got = self.states(text="does nothing else")
        self.assertEqual([k for k, v in got.items() if v], ["Complete"])

    def test_words_match_the_keys_a_row_shows(self):
        got = self.states(text="⌃F")
        self.assertEqual(got["Find an agent"], "hit")

    def test_nothing_typed_shows_everything(self):
        self.assertEqual(set(self.states().values()), {"all"})

    def test_a_key_with_no_shortcut_matches_nothing(self):
        self.assertEqual(set(self.states(chips=["⌃Z"]).values()), {None})


if __name__ == "__main__":
    unittest.main()
