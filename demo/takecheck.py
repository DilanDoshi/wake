#!/usr/bin/env python3
"""Did a take play at full speed?

    python3 takecheck.py 03-broadcast 24-teams

Under load VHS drops frames and the take plays fast: the recording comes out shorter than
its tape says it should. This compares a clip's recorded length (.work/out/<clip>.mp4) to
its tape's scripted length, and a ratio under MIN_RATIO is a take to redo. Exit status 1 if
any clip fails or has no recording.
"""

import os
import re
import sys

from page import recorded_length

HERE = os.path.dirname(os.path.abspath(__file__))

# Calibrated against the v0.1.17 refresh, whose good takes read 97% to 101% of their script
# and whose frame-dropping ones 67% to 87%.
MIN_RATIO = 0.94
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


def check(clip: str) -> bool:
    """Print one clip's verdict line; whether it passes."""
    with open(os.path.join(HERE, "tapes", clip + ".tape"), encoding="utf-8") as fh:
        scripted = scripted_length(fh.read())
    try:
        recorded = recorded_length(clip)
    except (OSError, ValueError, FileNotFoundError) as err:
        print("%-18s no recording (%s)" % (clip, err))
        return False
    value = ratio(recorded, scripted)
    ok = passes(value)
    print(
        "%-18s recorded %6.1fs  scripted %6.1fs  %5.1f%%  %s"
        % (clip, recorded, scripted, value * 100, "ok" if ok else "TOO SHORT: redo")
    )
    return ok


def main(argv: list) -> int:
    if not argv:
        print("usage: takecheck.py <clip>...", file=sys.stderr)
        return 2
    return 0 if all([check(clip) for clip in argv]) else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
