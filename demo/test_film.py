"""Tests for the filming tools: takecheck.py (did a take play at full speed), sweep.py (what
a frame must not show) and film.sh (the loop around record.sh). The slow parts, VHS, ffmpeg
and tesseract, are not run here.

    python3 -m unittest discover -s demo
"""

import os
import subprocess
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import sweep  # noqa: E402
import takecheck  # noqa: E402

FILM_SH = os.path.join(HERE, "film.sh")


class TheScriptedLength(unittest.TestCase):
    def test_a_tape_of_sleeps_scripts_their_sum(self):
        self.assertAlmostEqual(
            takecheck.scripted_length("Sleep 2s\nSleep 500ms\n"), 2.5
        )

    def test_typing_costs_the_characters_times_the_speed_in_force(self):
        tape = 'Set TypingSpeed 100ms\nType "abcd"\nType@10ms "ab"\n'
        self.assertAlmostEqual(takecheck.scripted_length(tape), 0.4 + 0.02)

    def test_typing_before_any_speed_is_set_costs_the_staged_rooms_speed(self):
        self.assertAlmostEqual(
            takecheck.scripted_length('Type "ab"\n'),
            2 * takecheck.DEFAULT_TYPING_SECONDS,
        )

    def test_a_hidden_stretch_is_not_in_the_recording(self):
        tape = "Hide\nSleep 30s\nSource .work/stage.tape\nShow\nSleep 1s\n"
        self.assertAlmostEqual(takecheck.scripted_length(tape), 1.0)

    def test_a_speed_set_while_hidden_still_applies_after_show(self):
        tape = 'Hide\nSet TypingSpeed 200ms\nShow\nType "ab"\n'
        self.assertAlmostEqual(takecheck.scripted_length(tape), 0.4)

    def test_each_key_costs_a_fixed_time_and_a_count_repeats_it(self):
        got = takecheck.scripted_length("Enter\nBackspace 5\nCtrl+Y\n")
        self.assertAlmostEqual(got, 7 * takecheck.KEY_COST_SECONDS)

    def test_comments_settings_and_outputs_cost_nothing(self):
        tape = "# note\n\nOutput .work/out/x.mp4\nSet FontSize 21\nSource .work/head.tape\n"
        self.assertEqual(takecheck.scripted_length(tape), 0)

    def test_a_real_tape_has_a_plausible_length(self):
        with open(
            os.path.join(HERE, "tapes", "03-broadcast.tape"), encoding="utf-8"
        ) as fh:
            self.assertGreater(takecheck.scripted_length(fh.read()), 10)


class TheVerdict(unittest.TestCase):
    def test_the_ratio_is_recorded_over_scripted(self):
        self.assertAlmostEqual(takecheck.ratio(9, 10), 0.9)

    def test_a_take_with_nothing_scripted_cannot_be_checked(self):
        with self.assertRaises(ValueError):
            takecheck.ratio(5, 0)

    def test_under_point_94_fails_and_point_94_passes(self):
        self.assertEqual(takecheck.MIN_RATIO, 0.94)
        self.assertFalse(takecheck.passes(takecheck.ratio(93, 100)))
        self.assertTrue(takecheck.passes(takecheck.ratio(94, 100)))
        self.assertTrue(takecheck.passes(takecheck.ratio(101, 100)))


class TheSweep(unittest.TestCase):
    def test_a_frame_that_reads_an_old_version_is_a_problem(self):
        got = sweep.version_problems({"f1.png": "Wake  v0.1.17  ready"}, "0.1.18")
        self.assertEqual(len(got), 1)
        self.assertIn("f1.png", got[0])
        self.assertIn("0.1.17", got[0])

    def test_the_wanted_version_and_a_frame_with_none_are_fine(self):
        frames = {
            "a.png": "Wake v0.1.18",
            "b.png": "no version here",
            "c.png": "wake 0.1.18+a7f3aef",
        }
        self.assertEqual(sweep.version_problems(frames, "0.1.18"), [])

    def test_a_version_printed_by_wake_version_counts_too(self):
        self.assertEqual(
            len(sweep.version_problems({"s.png": "wake 0.1.17+f603a09"}, "0.1.18")), 1
        )

    def test_a_longer_number_is_not_the_wanted_version(self):
        self.assertEqual(
            len(sweep.version_problems({"s.png": "v0.1.180"}, "0.1.18")), 1
        )

    def test_a_home_path_in_a_frame_is_a_problem(self):
        for text in ("cd /Users/someone/project", "cat /home/someone/x"):
            with self.subTest(text=text):
                self.assertEqual(len(sweep.path_problems({"p.png": text}, [])), 1)

    def test_the_neutral_paths_are_fine(self):
        text = "~/harbor/api  /tmp/wake-take.abc12/wake.sock"
        self.assertEqual(sweep.path_problems({"p.png": text}, []), [])

    def test_a_forbidden_string_in_a_frame_is_a_problem(self):
        got = sweep.path_problems({"q.png": "hello SecretName"}, ["secretname"])
        self.assertEqual(len(got), 1)
        self.assertIn("q.png", got[0])


class TheFilmScript(unittest.TestCase):
    def source(self) -> str:
        with open(FILM_SH, encoding="utf-8") as fh:
            return fh.read()

    def test_film_sh_is_valid_shell_and_executable(self):
        subprocess.run(["bash", "-n", FILM_SH], check=True)
        self.assertTrue(os.access(FILM_SH, os.X_OK))

    def test_it_never_kills_a_process_by_name(self):
        for word in ("pkill", "killall"):
            self.assertNotIn(word, self.source())

    def test_it_ends_a_hung_take_by_the_pids_it_listed_under_its_own_recorder(self):
        self.assertIn("pgrep -P", self.source())

    def test_it_deletes_a_clips_old_recording_before_each_attempt(self):
        text = self.source()
        self.assertLess(text.index('rm -f "$out"'), text.index('./record.sh "tapes'))

    def test_the_power_check_is_not_a_pipe_into_grep_q(self):
        # Under pipefail, grep -q exiting on its first match can fail the pipeline, so a
        # machine on AC power would be refused.
        self.assertNotIn("pmset -g batt |", self.source())

    def test_it_waits_for_a_calm_machine_and_checks_every_take(self):
        text = self.source()
        self.assertIn("loadavg", text)
        self.assertIn("takecheck.py", text)


if __name__ == "__main__":
    unittest.main()
