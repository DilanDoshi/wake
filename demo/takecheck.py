#!/usr/bin/env python3
"""Did a take play at full speed?

    python3 takecheck.py 03-broadcast 24-teams

Under load VHS drops frames and the take plays fast: the recording comes out shorter than
its tape says it should. This compares a clip's recorded length (.work/out/<clip>.mp4) to
its tape's scripted length. At MIN_RATIO or more the take is as filmed. Under it, with
--retime, a take down to RETIME_MIN is stretched back to its script's length (see retime) and
anything shorter is to redo; without --retime anything under MIN_RATIO is to redo. Exit status
1 if any clip fails or has no recording.
"""

import os
import re
import subprocess
import sys

from page import OUT, recorded_length

HERE = os.path.dirname(os.path.abspath(__file__))

# Calibrated against the v0.1.17 refresh, whose good takes read 97% to 101% of their script
# and whose frame-dropping ones 67% to 87%.
MIN_RATIO = 0.94
# Below this a take dropped too much to stretch: at 60% it would play at 15 frames a second.
RETIME_MIN = 0.60
# The typing speed in force when a tape's visible part starts: the staging tapes end on it.
DEFAULT_TYPING_SECONDS = 0.055
# What one key press adds beyond its own Sleep: VHS pauses a moment after every command.
KEY_COST_SECONDS = 0.05

SLEEP = re.compile(r"^Sleep\s+([0-9.]+)(ms|s)\b")
SPEED = re.compile(r"^Set\s+TypingSpeed\s+([0-9.]+)(ms|s)\b")
TYPE = re.compile(r'^Type(?:@([0-9.]+)(ms|s))?\s+"(.*)"\s*$')
KEY = re.compile(
    r"^(?:Enter|Escape|Tab|Backspace|Delete|Space|Up|Down|Left|Right|PageUp|PageDown|"
    r"Home|End|(?:Ctrl|Alt|Shift)\+\S+)(?:@[0-9.]+(?:ms|s))?(?:\s+(\d+))?\s*$"
)


def seconds(number: str, unit: str) -> float:
    return float(number) / (1000 if unit == "ms" else 1)


def scripted_length(tape: str) -> float:
    """The seconds of a tape that end up in the recording: its Sleeps, its typing and its
    keys between a Show and the next Hide (a hidden stretch is staging and is not filmed).
    A tape files Source's staging under Hide, so the sourced files are not read."""
    visible, speed, total = True, DEFAULT_TYPING_SECONDS, 0.0
    for raw in tape.splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        if line.split()[0] in ("Hide", "Show"):
            visible = line.split()[0] == "Show"
        elif m := SPEED.match(line):
            speed = seconds(*m.groups())
        elif not visible:
            continue
        elif m := SLEEP.match(line):
            total += seconds(*m.groups())
        elif m := TYPE.match(line):
            each = seconds(m.group(1), m.group(2)) if m.group(1) else speed
            total += len(m.group(3)) * each
        elif m := KEY.match(line):
            total += KEY_COST_SECONDS * int(m.group(1) or 1)
    return total


def ratio(recorded: float, scripted: float) -> float:
    if scripted <= 0:
        raise ValueError(
            "the tape scripts no visible time, so a take cannot be checked"
        )
    return recorded / scripted


def passes(value: float) -> bool:
    return value >= MIN_RATIO


def verdict(value: float) -> str:
    """ok (as filmed), retime (short, but evenly enough to stretch) or redo."""
    if passes(value):
        return "ok"
    return "retime" if value >= RETIME_MIN else "redo"


def retime(clip: str, scripted: float, recorded: float) -> None:
    """Stretches a short take to its script's length. Under load VHS drops frames and plays
    the survivors at a fixed rate, so the video is short by about the same factor all the way
    through; stretched by it the clip runs at its real pace, at a lower frame rate. The take
    as recorded stays beside it as <clip>.raw.mp4. The stretch is encoded beside the clip and
    moved into place only when ffmpeg succeeds, so a failure leaves the take as it was."""
    src = os.path.join(OUT, clip + ".mp4")
    raw = os.path.join(OUT, clip + ".raw.mp4")
    work = os.path.join(OUT, clip + ".retiming.mp4")
    try:
        subprocess.run(
            [
                "ffmpeg",
                "-v",
                "error",
                "-y",
                "-i",
                src,
                "-vf",
                "setpts=PTS*%.6f" % (scripted / recorded),
                "-r",
                "25",
                "-an",
                "-c:v",
                "libx264",
                "-crf",
                "14",
                "-preset",
                "veryfast",
                "-pix_fmt",
                "yuv420p",
                work,
            ],
            check=True,
        )
    except BaseException:
        if os.path.exists(work):
            os.remove(work)
        raise
    os.replace(src, raw)
    os.replace(work, src)


def check(clip: str, retime_ok: bool = False) -> bool:
    """Print one clip's verdict line; whether it is kept (retimed in place when allowed)."""
    with open(os.path.join(HERE, "tapes", clip + ".tape"), encoding="utf-8") as fh:
        scripted = scripted_length(fh.read())
    try:
        recorded = recorded_length(clip)
    except (OSError, ValueError, subprocess.CalledProcessError) as err:
        print("%-18s no recording (%s)" % (clip, err))
        return False
    value = ratio(recorded, scripted)
    band = verdict(value)
    note = {"ok": "ok", "retime": "TOO SHORT: redo", "redo": "TOO SHORT: redo"}[band]
    if band == "retime" and retime_ok:
        try:
            retime(clip, scripted, recorded)
            stretched = recorded_length(clip)
        except (OSError, ValueError, subprocess.CalledProcessError) as err:
            print("%-18s retime failed (%s); the take stays as recorded" % (clip, err))
            return False
        if not passes(ratio(stretched, scripted)):
            print("%-18s retime gave %.1fs, not the script's %.1fs" % (clip, stretched, scripted))
            return False
        note = "retimed x%.2f to the script's %.1fs" % (scripted / recorded, scripted)
    print(
        "%-18s recorded %6.1fs  scripted %6.1fs  %5.1f%%  %s"
        % (clip, recorded, scripted, value * 100, note)
    )
    return band == "ok" or (band == "retime" and retime_ok)


def main(argv: list) -> int:
    flags = [a for a in argv if a.startswith("--")]
    clips = [a for a in argv if not a.startswith("--")]
    if not clips or [f for f in flags if f != "--retime"]:
        print("usage: takecheck.py [--retime] <clip>...", file=sys.stderr)
        return 2
    return 0 if all([check(c, "--retime" in flags) for c in clips]) else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
