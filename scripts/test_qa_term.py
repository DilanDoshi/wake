"""The QA screen driver against a program that only echoes the bytes it is sent.

Not part of `make ci` (like demo/'s tests): run with the venv python from
docs/release-qa.md, `$QA_ROOT/venv/bin/python -m unittest scripts/test_qa_term.py`.
No claude and no wake: a pty and `cat -v`.
"""
import os
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
DRIVER = os.path.join(HERE, "qa-term.py")
ECHO = ["sh", "-c", "stty raw -echo; exec cat -v"]  # ESC shows as ^[
OSC11, DSR = r"\x1b]11;?\x1b\\", r"\x1b[6n"  # the two queries a terminal is asked


def asks(first: str, second: str) -> list[str]:
    """A program that asks a terminal two queries and prints the replies it got, in order."""
    return [
        sys.executable,
        "-c",
        "import os, time, tty\n"
        "tty.setraw(0)\n"
        f"os.write(1, b'{first}{second}')\n"
        "time.sleep(0.5)\n"
        "os.write(1, b'\\r\\nGOT ' + repr(os.read(0, 200)).encode() + b'\\r\\n')\n"
        "time.sleep(30)\n",
    ]


class Driver(unittest.TestCase):
    def setUp(self) -> None:
        self.root = tempfile.mkdtemp(dir="/tmp", prefix="qa-term-test-")
        self.env = {**os.environ, "QA_ROOT": self.root}
        self.servers: list[subprocess.Popen] = []

    def tearDown(self) -> None:
        for p in self.servers:
            p.kill()
            p.wait()
        shutil.rmtree(self.root, ignore_errors=True)

    def serve(self, name: str, cmd: list[str], cols: int = 60, rows: int = 8) -> None:
        proc = subprocess.Popen([sys.executable, DRIVER, "serve", name, str(cols), str(rows), "--", *cmd], env=self.env)
        self.servers.append(proc)
        ctl = os.path.join(self.root, "drv", name + ".ctl")
        for _ in range(100):
            if os.path.exists(ctl):
                return
            time.sleep(0.05)
        self.fail("the driver never made its control socket")

    def run_verb(self, *args: str) -> subprocess.CompletedProcess:
        return subprocess.run([sys.executable, DRIVER, *args], env=self.env, capture_output=True, text=True, timeout=30)

    def test_text_and_keys_reach_the_program_as_bytes(self) -> None:
        self.serve("a", ECHO)
        self.run_verb("type", "a", "hi")
        self.run_verb("key", "a", "up", "shift-left", "ctrl-]", "esc")
        found = self.run_verb("wait", "a", r"hi\^\[\[A\^\[\[1;2D\^\]\^\[", "5")
        self.assertEqual(found.returncode, 0, self.run_verb("screen", "a").stdout)

    def test_a_key_that_has_no_name_is_refused_and_nothing_is_sent(self) -> None:
        self.serve("k", ECHO)
        for keys in (["q"], ["enter", "q"], ["Enter"]):
            with self.subTest(keys=keys):
                out = self.run_verb("key", "k", *keys)
                self.assertNotEqual(out.returncode, 0)
                self.assertNotIn("Traceback", out.stderr)
                self.assertIn(f"unknown key {keys[-1]!r}", out.stderr)
                self.assertIn("type", out.stderr)
        self.run_verb("key", "k", "enter")  # the driver is alive, and no refused call sent its named key
        shown = self.run_verb("screen", "k").stdout
        self.assertEqual(shown.count("^M"), 1, shown)

    def test_key_with_no_keys_is_refused_not_a_silent_success(self) -> None:
        self.serve("n", ECHO)
        out = self.run_verb("key", "n")  # what an unquoted, empty $KEYS in zsh becomes
        self.assertNotEqual(out.returncode, 0)
        self.assertNotIn("Traceback", out.stderr)
        self.assertIn("named key", out.stderr)

    def test_a_click_is_a_press_and_a_release_with_its_modifier(self) -> None:
        self.serve("c", ECHO)
        self.run_verb("click", "c", "5", "2", "shift")
        found = self.run_verb("wait", "c", r"\^\[\[<4;6;3M\^\[\[<4;6;3m", "5")
        self.assertEqual(found.returncode, 0, self.run_verb("screen", "c").stdout)

    def test_a_drag_presses_moves_and_releases_where_it_ends(self) -> None:
        self.serve("d", ECHO, cols=120)
        self.run_verb("drag", "d", "1", "1", "4", "1")
        found = self.run_verb("wait", "d", r"<0;2;2M.*<32;3;2M.*<32;5;2M.*<0;5;2m", "5")
        self.assertEqual(found.returncode, 0, self.run_verb("screen", "d").stdout)

    def test_a_wheel_is_button_64_up_and_65_down(self) -> None:
        self.serve("w", ECHO)
        self.run_verb("wheel", "w", "3", "3", "up")
        self.run_verb("wheel", "w", "3", "3", "down", "2")
        found = self.run_verb("wait", "w", r"<64;4;4M.*<65;4;4M.*<65;4;4M", "5")
        self.assertEqual(found.returncode, 0, self.run_verb("screen", "w").stdout)

    def test_wait_gives_up_with_a_nonzero_exit(self) -> None:
        self.serve("t", ECHO)
        self.assertEqual(self.run_verb("wait", "t", "never-there", "0.5").returncode, 1)

    def test_terminal_queries_are_answered_in_the_order_they_arrive(self) -> None:
        for name, first, second, want in [("o", OSC11, DSR, ("]11;rgb", "[1;1R")), ("p", DSR, OSC11, ("[1;1R", "]11;rgb"))]:
            with self.subTest(first=name):
                self.serve(name, asks(first, second), cols=100)
                found = self.run_verb("wait", name, r"GOT", "5")
                self.assertEqual(found.returncode, 0, self.run_verb("screen", name).stdout)
                at = [found.stdout.find(w) for w in want]
                self.assertTrue(all(i >= 0 for i in at) and at[0] < at[1], found.stdout)

    def test_the_root_must_be_under_tmp(self) -> None:
        env = {**os.environ, "QA_ROOT": os.path.expanduser("~/qa-nope")}
        out = subprocess.run([sys.executable, DRIVER, "serve", "x", "10", "3", "--", "true"], env=env, capture_output=True, text=True)
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("under /tmp", out.stderr)

    def test_a_client_that_hangs_up_mid_request_does_not_end_the_driver(self) -> None:
        self.serve("h", ECHO)
        for _ in range(3):
            c = socket.socket(socket.AF_UNIX)
            c.connect(os.path.join(self.root, "drv", "h.ctl"))
            c.sendall(b'{"op":"screen"}\n')
            c.close()
        time.sleep(0.3)
        self.assertIn('"alive": true', self.run_verb("status", "h").stdout)

    def test_a_silent_client_does_not_block_the_next_one(self) -> None:
        self.serve("m", ECHO)
        silent = socket.socket(socket.AF_UNIX)
        silent.connect(os.path.join(self.root, "drv", "m.ctl"))
        started = time.time()
        self.assertIn('"alive": true', self.run_verb("status", "m").stdout)
        self.assertLess(time.time() - started, 15)
        silent.close()

    def test_what_the_driver_writes_is_private(self) -> None:
        self.serve("p", ECHO)
        drv = os.path.join(self.root, "drv")
        self.assertEqual(os.stat(drv).st_mode & 0o077, 0)
        self.assertEqual(os.stat(os.path.join(drv, "p.raw")).st_mode & 0o077, 0)

    def test_a_name_longer_than_forty_is_refused(self) -> None:
        out = subprocess.run([sys.executable, DRIVER, "serve", "n" * 41, "10", "3", "--", "true"], env=self.env, capture_output=True, text=True, timeout=30)
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("NAME is", out.stderr)

    def test_a_socket_path_too_long_fails_before_the_client_is_started(self) -> None:
        long_root = "/tmp/" + "r" * 90
        marker = "31.41592"  # only this test runs a `sleep` for this long
        try:
            out = subprocess.run(
                [sys.executable, DRIVER, "serve", "n", "10", "3", "--", "sleep", marker],
                env={**self.env, "QA_ROOT": long_root}, capture_output=True, text=True, timeout=30,
            )
            self.assertNotEqual(out.returncode, 0)
            left = subprocess.run(["pgrep", "-f", "sleep " + marker], capture_output=True, text=True).stdout.split()
            for pid in left:  # ours alone: nothing else sleeps for this long
                os.kill(int(pid), 9)
            self.assertEqual(left, [], "the client was started before the socket was bound")
        finally:
            shutil.rmtree(long_root, ignore_errors=True)

    def test_a_verb_refuses_a_name_that_climbs(self) -> None:
        out = self.run_verb("status", "../x")
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("NAME is", out.stderr)

    def test_quit_ends_the_client_and_status_says_so(self) -> None:
        self.serve("s", ECHO)
        self.assertIn('"alive": true', self.run_verb("status", "s").stdout)
        self.run_verb("quit", "s")
        gone = self.run_verb("status", "s")
        self.assertNotEqual(gone.returncode, 0)
        self.assertNotIn("Traceback", gone.stderr)
        self.assertIn("no window 's'", gone.stderr)

    def test_a_verb_on_a_window_never_started_says_so_without_a_traceback(self) -> None:
        for verb in (["status"], ["screen"], ["type", "x"], ["key", "enter"], ["click", "1", "1"]):
            with self.subTest(verb=verb[0]):
                out = self.run_verb(verb[0], "nowhere", *verb[1:])
                self.assertNotEqual(out.returncode, 0)
                self.assertNotIn("Traceback", out.stderr)
                self.assertIn("no window 'nowhere'", out.stderr)
                self.assertIn("qa-start.sh", out.stderr)

    def test_quit_on_a_window_that_is_already_gone_stays_quiet(self) -> None:
        out = self.run_verb("quit", "nowhere")  # cleanup runs it on windows it cannot tell are alive
        self.assertEqual((out.returncode, out.stderr), (0, ""))


class Launcher(unittest.TestCase):
    """The guards of qa-start.sh and qa-wake.sh: each refusal comes before anything starts.
    They run without pyte."""

    START = os.path.join(HERE, "qa-start.sh")
    WAKE = os.path.join(HERE, "qa-wake.sh")

    def setUp(self) -> None:
        self.root = tempfile.mkdtemp(dir="/tmp", prefix="qa-launch-test-")
        self.outside = tempfile.mkdtemp(dir="/tmp", prefix="qa-launch-outside-")
        self.env = {k: v for k, v in os.environ.items() if k != "WAKE_SOCKET"}
        self.env.update(QA_ROOT=self.root, QA_VENV="/nonexistent")

    def tearDown(self) -> None:
        shutil.rmtree(self.root, ignore_errors=True)
        shutil.rmtree(self.outside, ignore_errors=True)

    def candidate(self) -> None:
        """A stand-in for the build under test, so the refusals before it can be told apart."""
        os.makedirs(self.root + "/bin")
        with open(self.root + "/bin/wake", "w") as f:
            f.write('#!/bin/sh\necho "ran:$WAKE_SOCKET:$HOME:$*"\n')
        os.chmod(self.root + "/bin/wake", 0o755)

    def run_script(self, script: str, args: list[str], socket: str | None = None, **extra: str) -> subprocess.CompletedProcess:
        env = {**self.env, **extra}
        if socket is not None:
            env["WAKE_SOCKET"] = socket
        return subprocess.run([script, *args], env=env, capture_output=True, text=True, timeout=30)

    def start(self, socket: str | None = None, cwd: str | None = None, cmd: str = "true", **extra: str) -> subprocess.CompletedProcess:
        return self.run_script(self.START, ["x", "80", "10", cwd or os.path.join(self.root, "proj"), "--", cmd], socket, **extra)

    def refused(self, out: subprocess.CompletedProcess, why: str) -> None:
        self.assertEqual(out.returncode, 2, out.stdout + out.stderr)
        self.assertIn(why, out.stdout + out.stderr)
        self.assertFalse(os.path.exists(os.path.join(self.root, "drv", "x.ctl")))

    def test_an_inherited_or_missing_socket_is_refused(self) -> None:
        self.refused(self.start(socket=os.path.expanduser("~/.wake/fleets/x/daemon.sock")), "not under")
        self.refused(self.start(), "WAKE_SOCKET is unset")

    def test_a_name_is_a_file_name_and_nothing_else(self) -> None:
        sock = self.root + "/f/s"
        for bad in ("../x", "a/b", "", "a b"):
            out = self.run_script(self.START, [bad, "80", "10", self.root + "/proj", "--", "true"], sock)
            self.refused(out, "NAME is")

    def test_a_dot_dot_cannot_climb_out_of_the_root(self) -> None:
        self.refused(self.start(socket=self.root + "/../" + os.path.basename(self.outside) + "/s"), "has a ..")

    def test_a_symlink_inside_the_root_cannot_lead_out_of_it(self) -> None:
        os.symlink(self.outside, os.path.join(self.root, "link"))
        for sock in ("/link/s", "/link/deeper/s"):
            self.refused(self.start(socket=self.root + sock), "resolves outside")
        self.assertEqual(os.listdir(self.outside), [])  # nothing was made over there

    def test_a_root_that_is_a_symlink_is_refused(self) -> None:
        link = self.outside + "-link"
        os.symlink(self.outside, link)
        try:
            out = self.run_script(self.START, ["x", "80", "10", link + "/p", "--", "true"], link + "/f/s", QA_ROOT=link)
            self.assertEqual(out.returncode, 2, out.stdout + out.stderr)
            self.assertIn("symlink", out.stdout + out.stderr)
        finally:
            os.unlink(link)

    def test_the_project_directory_and_config_home_stay_in_the_root(self) -> None:
        sock = self.root + "/f/s"
        self.refused(self.start(socket=sock, cwd=self.outside), "CWD is not under")
        self.refused(self.start(socket=sock, QA_XDG=self.outside), "QA_XDG is not under")

    def test_a_scratch_home_must_be_in_the_root_too(self) -> None:
        self.refused(self.start(QA_HOME=self.outside, QA_NOSOCK="1"), "QA_HOME is not under")

    def test_no_socket_needs_a_scratch_home(self) -> None:
        self.refused(self.start(QA_NOSOCK="1"), "needs QA_HOME")
        self.refused(self.start(socket=self.root + "/f/s", QA_NOSOCK="1"), "needs QA_HOME")

    def test_a_wake_window_needs_the_candidate_built(self) -> None:
        self.refused(self.start(socket=self.root + "/f/s", cmd="wake"), "no candidate")

    def test_wake_runs_the_candidate_on_the_scratch_socket_and_nothing_else(self) -> None:
        sock = self.root + "/f/s"
        self.assertEqual(self.run_script(self.WAKE, ["status"], os.path.expanduser("~/.wake/fleets/x/daemon.sock")).returncode, 2)
        self.assertEqual(self.run_script(self.WAKE, ["status"]).returncode, 2)  # no socket
        self.assertIn("no candidate", self.run_script(self.WAKE, ["status"], sock).stdout)
        self.candidate()
        out = self.run_script(self.WAKE, ["status", "--team", "t"], sock)
        self.assertEqual(out.stdout.strip(), f"ran:{sock}:{os.environ['HOME']}:status --team t", out.stderr)

    def test_the_scrub_leaves_the_scratch_socket_and_the_candidates_path(self) -> None:
        self.candidate()
        junk = dict(WAKE_FRIENDS_FILE="x", WAKE_PROJECTS="x", ZELLIJ="1", CLAUDECODE="1", ANTHROPIC_API_KEY="k", CMUX_X="1", GHOSTTY_RESOURCES_DIR="x", QA_SAFE_MODE="1")
        sock = self.root + "/f/s"
        out = subprocess.run(
            ["bash", "-c", f'. "{HERE}/qa-guard.sh"; env'],
            env={**self.env, **junk, "WAKE_SOCKET": sock},
            capture_output=True, text=True, timeout=30,
        )
        got = dict(l.split("=", 1) for l in out.stdout.splitlines() if "=" in l)
        for gone in ("WAKE_FRIENDS_FILE", "WAKE_PROJECTS", "ZELLIJ", "CLAUDECODE", "ANTHROPIC_API_KEY", "CMUX_X", "GHOSTTY_RESOURCES_DIR"):
            self.assertNotIn(gone, got)
        self.assertEqual(got["WAKE_SOCKET"], sock)
        self.assertEqual(got["CLAUDE_CODE_SAFE_MODE"], "1")  # given back on request, never inherited
        self.assertTrue(got["PATH"].startswith(self.root + "/bin:"), got["PATH"])


if __name__ == "__main__":
    unittest.main()
