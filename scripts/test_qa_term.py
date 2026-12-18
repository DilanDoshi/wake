"""The QA screen driver against a program that only echoes the bytes it is sent.

Not part of `make ci` (like demo/'s tests): run with the venv python from
docs/release-qa.md, `$QA_ROOT/venv/bin/python -m unittest scripts/test_qa_term.py`.
No claude and no wake: a pty and `cat -v`.
"""
import os
import shutil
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

    def test_a_verb_refuses_a_name_that_climbs(self) -> None:
        out = self.run_verb("status", "../x")
        self.assertNotEqual(out.returncode, 0)
        self.assertIn("NAME is", out.stderr)

    def test_quit_ends_the_client_and_status_says_so(self) -> None:
        self.serve("s", ECHO)
        self.assertIn('"alive": true', self.run_verb("status", "s").stdout)
        self.run_verb("quit", "s")
        self.assertNotEqual(self.run_verb("status", "s").returncode, 0)


class Launcher(unittest.TestCase):
    """qa-start.sh's refusals: each one before anything starts. They run without pyte."""

    START = os.path.join(HERE, "qa-start.sh")

    def setUp(self) -> None:
        self.root = tempfile.mkdtemp(dir="/tmp", prefix="qa-launch-test-")
        self.outside = tempfile.mkdtemp(dir="/tmp", prefix="qa-launch-outside-")
        self.env = {k: v for k, v in os.environ.items() if k != "WAKE_SOCKET"}
        self.env.update(QA_ROOT=self.root, QA_VENV="/nonexistent")

    def tearDown(self) -> None:
        shutil.rmtree(self.root, ignore_errors=True)
        shutil.rmtree(self.outside, ignore_errors=True)

    def start(self, socket: str | None = None, cwd: str | None = None, **extra: str) -> subprocess.CompletedProcess:
        env = {**self.env, **extra}
        if socket is not None:
            env["WAKE_SOCKET"] = socket
        cmd = [self.START, "x", "80", "10", cwd or os.path.join(self.root, "proj"), "--", "true"]
        return subprocess.run(cmd, env=env, capture_output=True, text=True, timeout=30)

    def refused(self, out: subprocess.CompletedProcess, why: str) -> None:
        self.assertEqual(out.returncode, 2, out.stdout + out.stderr)
        self.assertIn(why, out.stdout + out.stderr)
        self.assertFalse(os.path.exists(os.path.join(self.root, "drv", "x.ctl")))

    def test_a_name_is_a_file_name_and_nothing_else(self) -> None:
        sock = self.root + "/f/s"
        for bad in ("../x", "a/b", "", "a b"):
            self.refused(subprocess.run([self.START, bad, "80", "10", self.root + "/proj", "--", "true"], env={**self.env, "WAKE_SOCKET": sock}, capture_output=True, text=True, timeout=30), "NAME is")

    def test_an_inherited_or_missing_socket_is_refused(self) -> None:
        self.refused(self.start(socket=os.path.expanduser("~/.wake/fleets/x/daemon.sock")), "not under")
        self.refused(self.start(), "WAKE_SOCKET is unset")

    def test_a_dot_dot_cannot_climb_out_of_the_root(self) -> None:
        self.refused(self.start(socket=self.root + "/../" + os.path.basename(self.outside) + "/s"), "has a ..")

    def test_a_symlink_inside_the_root_cannot_lead_out_of_it(self) -> None:
        os.symlink(self.outside, os.path.join(self.root, "link"))
        self.refused(self.start(socket=self.root + "/link/s"), "resolves outside")
        self.assertEqual(os.listdir(self.outside), [])  # nothing was made over there

    def test_the_project_directory_and_config_home_stay_in_the_root(self) -> None:
        sock = self.root + "/f/s"
        self.refused(self.start(socket=sock, cwd=self.outside), "CWD is not under")
        self.refused(self.start(socket=sock, QA_XDG=self.outside), "QA_XDG is not under")

    def test_a_scratch_home_must_be_in_the_root_too(self) -> None:
        self.refused(self.start(QA_HOME=self.outside, QA_NOSOCK="1"), "QA_HOME is not under")


if __name__ == "__main__":
    unittest.main()
