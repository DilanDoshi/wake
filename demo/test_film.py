"""Tests for the filming tools: takecheck.py (did a take play at full speed), sweep.py (what
a frame must not show) and film.sh (the loop around record.sh). The slow parts, VHS, ffmpeg
and tesseract, are not run here.

    python3 -m unittest discover -s demo
"""

import os
import shutil
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import page  # noqa: E402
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


class TheRetime(unittest.TestCase):
    """VHS under load drops frames and plays the survivors at a fixed rate, so a take comes out
    short by about the same factor throughout: stretched by it, the clip runs at its real pace.
    """

    def test_the_verdict_has_three_bands(self):
        self.assertEqual(takecheck.verdict(0.94), "ok")
        self.assertEqual(takecheck.verdict(1.02), "ok")
        self.assertEqual(takecheck.verdict(0.939), "retime")
        self.assertEqual(takecheck.verdict(0.60), "retime")
        self.assertEqual(takecheck.verdict(0.599), "redo")
        self.assertEqual(takecheck.RETIME_MIN, 0.60)

    @unittest.skipUnless(
        shutil.which("ffmpeg") and shutil.which("ffprobe"), "needs ffmpeg"
    )
    def test_a_short_take_is_stretched_to_its_scripted_length_and_the_original_kept(
        self,
    ):
        with tempfile.TemporaryDirectory() as tmp:
            src = os.path.join(tmp, "x.mp4")
            subprocess.run(
                [
                    "ffmpeg",
                    "-v",
                    "error",
                    "-f",
                    "lavfi",
                    "-i",
                    "testsrc=size=320x180:rate=25",
                    "-t",
                    "2",
                    "-pix_fmt",
                    "yuv420p",
                    src,
                ],
                check=True,
            )
            with mock.patch.object(takecheck, "OUT", tmp):
                takecheck.retime("x", scripted=2.5, recorded=2.0)
            length = float(
                subprocess.run(
                    [
                        "ffprobe",
                        "-v",
                        "error",
                        "-show_entries",
                        "format=duration",
                        "-of",
                        "csv=p=0",
                        src,
                    ],
                    capture_output=True,
                    text=True,
                    check=True,
                ).stdout
            )
            self.assertAlmostEqual(length, 2.5, delta=0.15)
            self.assertTrue(os.path.exists(os.path.join(tmp, "x.raw.mp4")))

    CLIP = "03-broadcast"

    def scripted(self) -> float:
        with open(
            os.path.join(HERE, "tapes", self.CLIP + ".tape"), encoding="utf-8"
        ) as fh:
            return takecheck.scripted_length(fh.read())

    def check_with(self, ratio: float, retime_ok: bool, after: float = 1.0, **retime_kw):
        """check() on a clip recorded at `ratio` of its script; `after` is what the stretched
        clip then measures, as a share of the script."""
        scripted = self.scripted()
        with mock.patch.object(
            takecheck,
            "recorded_length",
            side_effect=[scripted * ratio, scripted * after],
        ):
            with mock.patch.object(takecheck, "retime", **retime_kw) as retime:
                return takecheck.check(self.CLIP, retime_ok=retime_ok), retime

    def test_a_take_in_the_retime_band_is_retimed_only_when_asked(self):
        kept, retime = self.check_with(0.80, retime_ok=True)
        self.assertTrue(kept)
        retime.assert_called_once()
        kept, retime = self.check_with(0.80, retime_ok=False)
        self.assertFalse(kept)
        retime.assert_not_called()

    def test_the_stretch_is_by_the_script_over_the_recording_not_the_other_way(self):
        _, retime = self.check_with(0.80, retime_ok=True)
        scripted = self.scripted()
        retime.assert_called_once_with(self.CLIP, scripted, scripted * 0.80)

    def test_a_stretch_that_comes_out_short_is_not_kept(self):
        kept, _ = self.check_with(0.80, retime_ok=True, after=0.64)
        self.assertFalse(kept)

    def test_a_stretch_that_fails_is_not_kept_and_says_so(self):
        err = subprocess.CalledProcessError(1, "ffmpeg")
        with mock.patch("builtins.print") as printed:
            kept, _ = self.check_with(0.80, retime_ok=True, side_effect=err)
        self.assertFalse(kept)
        self.assertIn("retime failed", str(printed.call_args_list))

    def test_a_clip_ffprobe_cannot_read_is_no_recording(self):
        with tempfile.TemporaryDirectory() as tmp:
            with open(os.path.join(tmp, self.CLIP + ".mp4"), "wb") as fh:
                fh.write(b"not a video")
            with mock.patch.object(takecheck, "OUT", tmp), mock.patch.object(
                page, "OUT", tmp
            ), mock.patch("builtins.print") as printed:
                kept = takecheck.check(self.CLIP, retime_ok=True)
        self.assertFalse(kept)
        self.assertIn("no recording", str(printed.call_args_list))

    def test_a_failed_encode_leaves_the_take_where_it_was(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = os.path.join(tmp, "out")
            stubs = os.path.join(tmp, "stubs")
            os.makedirs(out)
            os.makedirs(stubs)
            # An ffmpeg that writes part of its output, then fails.
            stub = os.path.join(stubs, "ffmpeg")
            with open(stub, "w", encoding="utf-8") as fh:
                fh.write('#!/bin/sh\nfor last; do :; done\necho partial > "$last"\nexit 1\n')
            os.chmod(stub, 0o755)
            clip = os.path.join(out, "x.mp4")
            with open(clip, "wb") as fh:
                fh.write(b"original")
            env = {**os.environ, "PATH": stubs + os.pathsep + os.environ["PATH"]}
            with mock.patch.dict(os.environ, env), mock.patch.object(
                takecheck, "OUT", out
            ):
                with self.assertRaises(subprocess.CalledProcessError):
                    takecheck.retime("x", scripted=2.5, recorded=2.0)
            self.assertEqual(os.listdir(out), ["x.mp4"])
            with open(clip, "rb") as fh:
                self.assertEqual(fh.read(), b"original")

    @unittest.skipUnless(
        shutil.which("ffmpeg") and shutil.which("ffprobe"), "needs ffmpeg"
    )
    def test_check_stretches_a_real_clip_and_measures_the_result(self):
        with tempfile.TemporaryDirectory() as tmp:
            subprocess.run(
                [
                    "ffmpeg", "-v", "error", "-f", "lavfi", "-i",
                    "testsrc=size=320x180:rate=25", "-t", "2", "-pix_fmt", "yuv420p",
                    os.path.join(tmp, self.CLIP + ".mp4"),
                ],
                check=True,
            )  # fmt: skip
            with mock.patch.object(takecheck, "OUT", tmp), mock.patch.object(
                page, "OUT", tmp
            ), mock.patch.object(takecheck, "scripted_length", return_value=2.5):
                kept = takecheck.check(self.CLIP, retime_ok=True)
                length = page.recorded_length(self.CLIP)
        self.assertTrue(kept)
        self.assertAlmostEqual(length, 2.5, delta=0.15)

    def test_a_take_below_the_floor_is_redone_not_retimed(self):
        kept, retime = self.check_with(0.50, retime_ok=True)
        self.assertFalse(kept)
        retime.assert_not_called()

    def test_a_full_speed_take_is_left_alone(self):
        kept, retime = self.check_with(0.98, retime_ok=True)
        self.assertTrue(kept)
        retime.assert_not_called()



class TheMain(unittest.TestCase):
    def test_no_clip_or_an_unknown_flag_is_a_usage_error(self):
        with mock.patch("sys.stderr"):
            self.assertEqual(takecheck.main([]), 2)
            self.assertEqual(takecheck.main(["--retime"]), 2)
            self.assertEqual(takecheck.main(["--bogus", "x"]), 2)

    def test_the_retime_flag_reaches_every_clip_and_its_absence_does_not(self):
        with mock.patch.object(takecheck, "check", return_value=True) as check:
            takecheck.main(["--retime", "a", "b"])
            takecheck.main(["a"])
        self.assertEqual(
            check.call_args_list,
            [mock.call("a", True), mock.call("b", True), mock.call("a", False)],
        )

    def test_one_failing_clip_fails_the_run_and_the_rest_are_still_checked(self):
        with mock.patch.object(takecheck, "check", side_effect=[False, True]) as check:
            self.assertEqual(takecheck.main(["a", "b"]), 1)
        self.assertEqual(check.call_count, 2)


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

    def test_other_spellings_of_an_old_version_are_caught_too(self):
        for text in ("V0.1.17", "Wake 0.1.17", "v1.0.0", "WAKE 0.1.17+f603a09"):
            with self.subTest(text=text):
                self.assertEqual(
                    len(sweep.version_problems({"s.png": text}, "0.1.18")), 1
                )

    def test_a_clip_whose_frames_all_read_empty_is_a_problem_not_a_clean_pass(self):
        self.assertEqual(
            len(sweep.ocr_problems({"c/f1.png": "", "c/f2.png": "  \n"})), 1
        )
        self.assertEqual(len(sweep.ocr_problems({})), 1)
        self.assertEqual(
            sweep.ocr_problems({"c/f1.png": "", "c/f2.png": "Wake v0.1.18"}), []
        )

    def test_a_failing_tesseract_is_an_error_not_empty_text(self):
        with tempfile.TemporaryDirectory() as tmp:
            stub = os.path.join(tmp, "tesseract")
            with open(stub, "w", encoding="utf-8") as fh:
                fh.write("#!/bin/sh\necho 'no tessdata' >&2\nexit 1\n")
            os.chmod(stub, 0o755)
            old = os.environ["PATH"]
            os.environ["PATH"] = tmp + os.pathsep + old
            try:
                with self.assertRaises(RuntimeError):
                    sweep.read_text("frame.png")
            finally:
                os.environ["PATH"] = old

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


class TheWatchdog(unittest.TestCase):
    """A hung take ends what the recorder started and lets the recorder clean up after itself:
    record.sh's EXIT trap is what ends the staged fleet, so it must not be killed."""

    def test_a_hung_take_loses_its_children_but_the_recorder_runs_its_exit_trap(self):
        with tempfile.TemporaryDirectory() as tmp:
            os.makedirs(os.path.join(tmp, "tapes"))
            open(os.path.join(tmp, "tapes", "fake.tape"), "w").close()
            shutil.copy(FILM_SH, os.path.join(tmp, "film.sh"))
            mark = os.path.join(tmp, "cleaned")
            # A sleep length no other run shares, so a parallel run's cleanup cannot find it.
            nap = 20000 + os.getpid()
            with open(os.path.join(tmp, "record.sh"), "w", encoding="utf-8") as fh:
                fh.write(
                    "#!/usr/bin/env bash\n"
                    "trap 'echo cleaned > \"$MARK\"' EXIT\n"
                    f"sleep {nap} &\n"
                    "wait\n"
                )
            os.chmod(os.path.join(tmp, "record.sh"), 0o755)
            with open(os.path.join(tmp, "takecheck.py"), "w", encoding="utf-8") as fh:
                fh.write("import sys\nsys.exit(1)\n")
            try:
                done = subprocess.run(
                    ["bash", os.path.join(tmp, "film.sh"), "fake"],
                    capture_output=True,
                    text=True,
                    timeout=90,
                    env={
                        **os.environ,
                        "MARK": mark,
                        "FILM_ALLOW_BATTERY": "1",
                        "FILM_ALLOW_LOWPOWER": "1",
                        "CALM_BELOW": "100000",
                        "FILM_TRIES": "1",
                        "FILM_LIMIT": "1",
                        "FILM_POLL": "0.2",
                    },
                )
            finally:
                left = subprocess.run(
                    ["pgrep", "-f", f"sleep {nap}"], capture_output=True, text=True
                ).stdout.split()
                for pid in left:  # only the test's own uniquely-timed sleep, by PID
                    os.kill(int(pid), signal.SIGKILL)
            self.assertEqual(done.returncode, 1, done.stderr)
            self.assertIn("ran past 1s", done.stderr)
            self.assertTrue(
                os.path.exists(mark), "record.sh was killed before its EXIT trap ran"
            )
            self.assertEqual(left, [], "the recorder's child was left running")


class Workspace:
    """A scratch copy of film.sh beside a fake record.sh and takecheck.py, so film.sh runs for
    real without VHS: record_body is what the fake recorder does, takecheck_exit its verdict.
    """

    def __init__(self, tmp: str, record_body: str, takecheck_exit: int = 1):
        self.dir = tmp
        os.makedirs(os.path.join(tmp, "tapes"))
        os.makedirs(os.path.join(tmp, ".work", "out"))
        open(os.path.join(tmp, "tapes", "fake.tape"), "w").close()
        shutil.copy(FILM_SH, os.path.join(tmp, "film.sh"))
        record = os.path.join(tmp, "record.sh")
        with open(record, "w", encoding="utf-8") as fh:
            fh.write("#!/usr/bin/env bash\n" + record_body)
        os.chmod(record, 0o755)
        with open(os.path.join(tmp, "takecheck.py"), "w", encoding="utf-8") as fh:
            fh.write(
                "import os, sys\n"
                "log = os.environ.get('ARGV_LOG')\n"
                "if log:\n"
                "    open(log, 'a').write(' '.join(sys.argv[1:]) + '\\n')\n"
                f"sys.exit({takecheck_exit})\n"
            )

    def env(self, **extra):
        return {
            **os.environ,
            "FILM_ALLOW_BATTERY": "1",
            "FILM_ALLOW_LOWPOWER": "1",
            "CALM_BELOW": "100000",
            "FILM_TRIES": "1",
            "FILM_POLL": "0.2",
            **extra,
        }

    def start(self, **extra):
        return subprocess.Popen(
            ["bash", os.path.join(self.dir, "film.sh"), "fake"],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            env=self.env(**extra),
        )

    def run(self, timeout: int = 30, **extra):
        proc = self.start(**extra)
        try:
            out, err = proc.communicate(timeout=timeout)
        except subprocess.TimeoutExpired:
            proc.kill()
            out, err = proc.communicate()
            err += "\n[film.sh did not finish in %ds]" % timeout
        return proc.returncode, out, err


class TheFilmLoop(unittest.TestCase):
    def test_it_will_not_delete_a_kept_take_while_another_recorder_runs(self):
        with tempfile.TemporaryDirectory() as tmp:
            ws = Workspace(tmp, 'echo should-not-run > "$MARK"\n')
            kept = os.path.join(tmp, ".work", "out", "fake.mp4")
            open(kept, "w").write("a kept take")
            other = subprocess.Popen(
                ["sleep", "60"]
            )  # a live process standing in for the recorder
            try:
                with open(os.path.join(tmp, ".work", "record.pid"), "w") as fh:
                    fh.write(str(other.pid))
                code, _, err = ws.run(MARK=os.path.join(tmp, "ran"))
            finally:
                other.kill()
                other.wait()
            self.assertEqual(code, 1, err)
            self.assertIn("another recording is running", err)
            self.assertTrue(os.path.exists(kept), "the kept take was deleted")
            self.assertFalse(os.path.exists(os.path.join(tmp, "ran")))

    def test_a_signalled_film_sh_ends_its_recorder_cleanly(self):
        with tempfile.TemporaryDirectory() as tmp:
            nap = 30000 + os.getpid()
            body = (
                "trap 'exit 143' TERM\n"
                "trap 'echo cleaned > \"$MARK\"' EXIT\n"
                f"sleep {nap} &\n"
                'echo up > "$UP"\n'
                "wait\n"
            )
            ws = Workspace(tmp, body)
            up, mark = os.path.join(tmp, "up"), os.path.join(tmp, "cleaned")
            proc = ws.start(MARK=mark, UP=up, FILM_LIMIT="600")
            try:
                for _ in range(100):
                    if os.path.exists(up):
                        break
                    time.sleep(0.1)
                self.assertTrue(os.path.exists(up), "the fake recorder never started")
                proc.terminate()
                proc.communicate(timeout=20)
            finally:
                if proc.poll() is None:
                    proc.kill()
                left = subprocess.run(
                    ["pgrep", "-f", f"sleep {nap}"], capture_output=True, text=True
                ).stdout.split()
                for pid in left:
                    os.kill(int(pid), signal.SIGKILL)
            self.assertTrue(os.path.exists(mark), "record.sh's EXIT trap never ran")
            self.assertEqual(left, [], "the recorder's child was left running")

    def test_a_machine_that_never_calms_fails_the_clip_without_recording(self):
        with tempfile.TemporaryDirectory() as tmp:
            ws = Workspace(tmp, 'echo ran > "$MARK"\n')
            code, _, err = ws.run(
                timeout=20,
                MARK=os.path.join(tmp, "ran"),
                CALM_BELOW="0",
                FILM_CALM_WAIT="1",
            )
            self.assertEqual(code, 1, err)
            self.assertIn("never calmed", err)
            self.assertFalse(os.path.exists(os.path.join(tmp, "ran")))

    def test_only_the_last_attempt_may_stretch_a_short_take(self):
        # A calmer retry gives a true-speed take; a stretch is the last resort.
        with tempfile.TemporaryDirectory() as tmp:
            log = os.path.join(tmp, "argv.log")
            ws = Workspace(os.path.join(tmp, "ws"), "touch .work/out/fake.mp4\n")
            code, _, err = ws.run(ARGV_LOG=log, FILM_TRIES="3")
            self.assertEqual(code, 1, err)
            with open(log, encoding="utf-8") as fh:
                self.assertEqual(
                    fh.read().splitlines(), ["fake", "fake", "--retime fake"]
                )

    def test_a_take_is_kept_only_if_takecheck_passes(self):
        record = "touch .work/out/fake.mp4\n"
        for verdict, want_code, want_text in ((0, 0, "kept"), (1, 1, "FAILED")):
            with self.subTest(takecheck=verdict):
                with tempfile.TemporaryDirectory() as tmp:
                    ws = Workspace(tmp, record, takecheck_exit=verdict)
                    code, out, err = ws.run()
                    self.assertEqual(code, want_code, err)
                    self.assertIn(want_text, out + err)


class TheFleetSize(unittest.TestCase):
    """How many agents record.sh must find staged: what the tape's own staging brings up."""

    def sizes(self, clips: list) -> dict:
        body = subprocess.run(
            ["awk", "/^agents_for\\(\\)/,/^}/", FILM_SH],
            capture_output=True,
            text=True,
            check=True,
        ).stdout
        script = f'here="{HERE}"\n{body}\n' + "".join(
            f'echo "{c} $(agents_for {c})"\n' for c in clips
        )
        out = subprocess.run(
            ["bash", "-c", script], capture_output=True, text=True, check=True
        )
        return {
            line.split()[0]: int(line.split()[1]) for line in out.stdout.splitlines()
        }

    def test_a_clip_gets_the_fleet_its_tape_stages(self):
        got = self.sizes(
            [
                "37-mention",
                "38-sidebar",
                "33-jump",
                "34-drag",
                "36-boxes",
                "35-search",
                "03-broadcast",
                "24-teams",
                "14-workflow-view",
                "32-friends",
            ]
        )
        self.assertEqual(
            got,
            {
                "37-mention": 7,
                "38-sidebar": 22,
                "33-jump": 22,
                "34-drag": 22,
                "36-boxes": 22,
                "35-search": 22,
                "03-broadcast": 7,
                "24-teams": 7,
                "14-workflow-view": 2,
                "32-friends": 7,
            },
        )


class ThePowerCheck(unittest.TestCase):
    """film.sh, copied beside a fake recorder and given a stub pmset, asked for a clip that has no
    tape: it gets past the power check or says it did not, and nothing is ever filmed.
    """

    def run_film(self, battery: bool, low_power: bool = False, pmset_lines=None, **env):
        with tempfile.TemporaryDirectory() as tmp:
            ws = Workspace(
                os.path.join(tmp, "ws"), "exit 0\n"
            )  # never reached: no such clip
            source = "Battery Power" if battery else "AC Power"
            lines = pmset_lines or [" sleep 0", " powermode            %d" % low_power]
            stubs = os.path.join(tmp, "stubs")
            os.makedirs(stubs)
            stub = os.path.join(stubs, "pmset")
            # Only the two calls film.sh may make: any other fails, as an unknown pmset would.
            with open(stub, "w", encoding="utf-8") as fh:
                fh.write(
                    "#!/bin/sh\n"
                    'case "$*" in\n'
                    f"  \"-g batt\") echo \"Now drawing from '{source}'\" ;;\n"
                    f'  "-g") printf "%s\\n" {" ".join(repr(x) for x in lines)} ;;\n'
                    "  *) echo \"pmset: unexpected call: $*\" >&2; exit 64 ;;\n"
                    "esac\n"
                )
            os.chmod(stub, 0o755)
            host = {
                k: v
                for k, v in os.environ.items()
                if k not in ("FILM_ALLOW_BATTERY", "FILM_ALLOW_LOWPOWER")
            }
            return subprocess.run(
                ["bash", os.path.join(ws.dir, "film.sh"), "no-such-clip"],
                capture_output=True,
                text=True,
                env={**host, "PATH": stubs + os.pathsep + host["PATH"], **env},
            )

    def test_on_battery_it_refuses_before_looking_for_the_clip(self):
        got = self.run_film(battery=True)
        self.assertEqual(got.returncode, 1)
        self.assertIn("not on AC power", got.stderr)

    def test_low_power_mode_on_ac_is_refused_too(self):
        # macOS Low Power Mode throttles the CPU: every take plays at about half speed even
        # with the CPU idle (found 2026-11-28, after a night of failed takes).
        got = self.run_film(battery=False, low_power=True)
        self.assertEqual(got.returncode, 1)
        self.assertIn("Low Power Mode", got.stderr)
        self.assertNotIn("no tape", got.stderr)  # it stopped, it did not carry on

    def test_only_the_value_one_allows_low_power_mode(self):
        for value in ("0", "no", "false"):
            with self.subTest(value=value):
                got = self.run_film(
                    battery=False, low_power=True, FILM_ALLOW_LOWPOWER=value
                )
                self.assertEqual(got.returncode, 1)
                self.assertIn("Low Power Mode", got.stderr)

    def test_the_profile_in_force_is_the_one_asked_about(self):
        # pmset -g is the profile in force; the stub fails any other call, so a check that
        # asked for another (pmset -g custom lists both profiles) would let a take through.
        got = self.run_film(battery=False, low_power=True)
        self.assertNotIn("unexpected call", got.stderr)
        self.assertIn("Low Power Mode", got.stderr)

    def test_a_listing_that_names_powermode_twice_is_still_refused(self):
        got = self.run_film(
            battery=False,
            pmset_lines=[" lowpowermode         1", " powermode            1"],
        )
        self.assertEqual(got.returncode, 1)
        self.assertIn("Low Power Mode", got.stderr)

    def test_other_power_modes_are_not_low_power_mode(self):
        for lines in ([" powermode            2"], [" highpowermode        1"]):
            with self.subTest(lines=lines):
                got = self.run_film(battery=False, pmset_lines=lines)
                self.assertNotIn("Low Power Mode", got.stderr)
                self.assertIn("no tape tapes/no-such-clip.tape", got.stderr)

    def test_the_overrides_the_owner_exports_for_filming_do_not_change_the_tests(self):
        with mock.patch.dict(
            os.environ, {"FILM_ALLOW_LOWPOWER": "1", "FILM_ALLOW_BATTERY": "1"}
        ):
            low = self.run_film(battery=False, low_power=True)
            batt = self.run_film(battery=True)
        self.assertIn("Low Power Mode", low.stderr)
        self.assertIn("not on AC power", batt.stderr)

    def test_the_owner_can_allow_low_power_mode(self):
        got = self.run_film(battery=False, low_power=True, FILM_ALLOW_LOWPOWER="1")
        self.assertNotIn("Low Power Mode", got.stderr)
        self.assertIn("no tape tapes/no-such-clip.tape", got.stderr)

    def test_normal_power_mode_on_ac_goes_on_to_the_clip(self):
        got = self.run_film(battery=False, low_power=False)
        self.assertNotIn("Low Power Mode", got.stderr)

    def test_only_the_value_one_allows_battery(self):
        for value in ("0", "no", "false"):
            with self.subTest(value=value):
                got = self.run_film(battery=True, FILM_ALLOW_BATTERY=value)
                self.assertEqual(got.returncode, 1)
                self.assertIn("not on AC power", got.stderr)

    def test_on_ac_it_goes_on_to_the_clip(self):
        got = self.run_film(battery=False)
        self.assertNotIn("not on AC power", got.stderr)
        self.assertIn("no tape tapes/no-such-clip.tape", got.stderr)

    def test_the_owner_can_allow_battery_and_it_goes_on_to_the_clip(self):
        got = self.run_film(battery=True, FILM_ALLOW_BATTERY="1")
        self.assertNotIn("not on AC power", got.stderr)
        self.assertIn("no tape tapes/no-such-clip.tape", got.stderr)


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
