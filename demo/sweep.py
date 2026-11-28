#!/usr/bin/env python3
"""What a frame of a clip must not show: an old version, or a path that names the machine.

    python3 sweep.py [--want 0.1.18] 03-broadcast 24-teams

Takes a frame a second from each clip (.work/out/<clip>.mp4), reads it with tesseract and
reports every frame that shows a Wake version other than --want (default: what
.work/bin/wake --version says), a /Users/<name> or /home/<name> path, or the home directory
or user name of the machine it was filmed on. Exit status 1 if there is anything to report.
"""

import getpass
import os
import re
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, ".work", "out")

# The banner draws v0.1.N; `wake --version` and `wake status` say "wake 0.1.N". Any case and any
# major version: OCR changes a letter's case, and a stale number is stale whatever it starts with.
VERSION = re.compile(r"(?:\bv|\bwake\s+)(\d+\.\d+\.\d+)\b", re.I)
HOME_PATH = re.compile(r"/(?:Users|home)/[A-Za-z0-9._-]+")


def version_problems(ocr: dict, want: str) -> list:
    """One line per version a frame shows that is not `want`."""
    problems = []
    for frame, text in ocr.items():
        for found in sorted(set(VERSION.findall(text))):
            if found != want:
                problems.append("%s: shows version %s (want %s)" % (frame, found, want))
    return problems


def path_problems(ocr: dict, forbidden: list) -> list:
    """One line per home-shaped path, or forbidden string (case-insensitive), a frame shows."""
    problems = []
    for frame, text in ocr.items():
        for path in sorted(set(HOME_PATH.findall(text))):
            problems.append("%s: shows a home path %s" % (frame, path))
        for word in forbidden:
            if word and word.lower() in text.lower():
                problems.append("%s: shows %r" % (frame, word))
    return problems


def ocr_problems(ocr: dict) -> list:
    """A clip whose frames all read empty passed nothing: a failed OCR must not look clean."""
    if not any(text.strip() for text in ocr.values()):
        return ["no text was read from any frame (OCR failed, or the clip is blank)"]
    return []


def read_text(path: str) -> str:
    done = subprocess.run(["tesseract", path, "stdout"], capture_output=True, text=True)
    if done.returncode:
        raise RuntimeError(
            "tesseract failed on %s: %s" % (path, done.stderr.strip()[:200])
        )
    return done.stdout


def read_frames(clip: str, tmp: str) -> dict:
    """OCR text of a frame a second from the clip, by frame name."""
    src = os.path.join(OUT, clip + ".mp4")
    subprocess.run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-i",
            src,
            "-vf",
            "fps=1",
            os.path.join(tmp, "f%04d.png"),
        ],
        check=True,
    )
    text = {}
    for name in sorted(os.listdir(tmp)):
        text["%s/%s" % (clip, name)] = read_text(os.path.join(tmp, name))
    return text


def wanted_version() -> str:
    out = subprocess.run(
        [os.path.join(HERE, ".work", "bin", "wake"), "--version"],
        capture_output=True,
        text=True,
        check=True,
    ).stdout
    return re.search(r"(\d+\.\d+\.\d+)", out).group(1)


def main(argv: list) -> int:
    want = None
    if argv[:1] == ["--want"]:
        want, argv = argv[1], argv[2:]
    if not argv:
        print("usage: sweep.py [--want X.Y.Z] <clip>...", file=sys.stderr)
        return 2
    want = want or wanted_version()
    forbidden = [os.path.expanduser("~"), getpass.getuser()]
    problems = []
    for clip in argv:
        with tempfile.TemporaryDirectory() as tmp:
            frames = read_frames(clip, tmp)
        found = ocr_problems(frames) + version_problems(frames, want)
        found += path_problems(frames, forbidden)
        print("%-18s %d frames, %d problems" % (clip, len(frames), len(found)))
        problems += found
    for line in problems:
        print("  " + line)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
