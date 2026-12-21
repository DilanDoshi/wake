#!/usr/bin/env python3
"""A terminal an agent can drive between tool calls: the release QA's screen driver.

docs/release-qa.md is the brief. A QA session types into the real `wake` and reads
the screen back as text, one tool call at a time, so the terminal has to outlive
each call. `serve` runs a command in a pty behind a control socket and keeps the
screen in pyte; every other verb is one short request to it.

    qa-term.py serve NAME COLS ROWS -- CMD ...     (scripts/qa-start.sh does this, with its guards)
    qa-term.py type NAME TEXT          literal text          send NAME 'ESCAPES'   python-style escapes
    qa-term.py key NAME KEY ...        named keys only: enter esc tab shift-tab bs space up down left right
                                       shift-up/down/left/right alt-enter pgup pgdn ctrl-<letter> ctrl-]
                                       (a letter or a digit is `type`; an unknown name sends nothing)
    qa-term.py screen NAME             the whole screen, numbered
    qa-term.py rect NAME X0 X1 Y0 Y1   a rectangle (columns are cut as characters, not bytes)
    qa-term.py grep NAME REGEX         the numbered rows that match
    qa-term.py wait NAME REGEX [SECS]  exit 0 once a row matches, 1 after SECS (30)
    qa-term.py click NAME X Y [shift|ctrl|both]    cells are 0-based; modifiers as SGR reports
    qa-term.py drag NAME X0 Y0 X1 Y1               press, motion, release
    qa-term.py wheel NAME X Y up|down [N]
    qa-term.py status NAME             alive, exit code, window title, pid
    qa-term.py quit NAME               kills the client only: the daemon stays until `wake stop`

State lives under $QA_ROOT/drv (default /tmp/wake-qa); the root must be under /tmp.
Needs pyte (scripts/qa-requirements.txt).
"""

from __future__ import annotations

import fcntl, json, os, pty, re, signal, socket, struct, sys, termios, threading, time

ROOT = os.environ.get("QA_ROOT", "/tmp/wake-qa")
D = ROOT + "/drv"
KEYS = {
    "enter": "\r",
    "esc": "\x1b",
    "tab": "\t",
    "shift-tab": "\x1b[Z",
    "bs": "\x7f",
    "space": " ",
    "up": "\x1b[A",
    "down": "\x1b[B",
    "right": "\x1b[C",
    "left": "\x1b[D",
    "shift-up": "\x1b[1;2A",
    "shift-down": "\x1b[1;2B",
    "shift-right": "\x1b[1;2C",
    "shift-left": "\x1b[1;2D",
    "alt-enter": "\x1b\r",
    "pgup": "\x1b[5~",
    "pgdn": "\x1b[6~",
    "ctrl-]": "\x1d",
}
KEYS.update({"ctrl-" + c: chr(ord(c) - 96) for c in "abcdefghijklmnopqrstuvwxyz"})
MODS = {"": 0, "shift": 4, "ctrl": 16, "both": 20}
MOTION, WHEEL_UP, WHEEL_DOWN = 32, 64, 65


def check_name(name: str) -> str:
    """A window's name is a file name under $QA_ROOT/drv, so nothing else (a unix
    socket path is short: 40 leaves room for a root of 40)."""
    if not re.fullmatch(r"[A-Za-z0-9_-]{1,40}", name):
        sys.exit(f"NAME is 1-40 letters, digits, - and _, got {name!r}")
    return name


def check_root() -> None:
    if not (ROOT.startswith("/tmp/") and ".." not in ROOT):
        sys.exit(f"QA_ROOT must be a directory under /tmp, got {ROOT!r}")


def serve(name: str, cols: int, rows: int, cmd: list[str]) -> None:
    import pyte

    check_name(name)
    check_root()
    os.umask(0o077)  # the raw terminal log holds everything on the screen
    os.makedirs(D, mode=0o700, exist_ok=True)
    # Bound before the fork: a path too long for a unix socket must fail while
    # there is no client running.
    path = f"{D}/{name}.ctl"
    if os.path.exists(path):
        os.unlink(path)
    srv = socket.socket(socket.AF_UNIX)
    srv.bind(path)
    srv.listen(8)
    screen = pyte.Screen(cols, rows)
    stream = pyte.ByteStream(screen)
    pid, fd = pty.fork()
    if pid == 0:
        os.execvp(cmd[0], cmd)
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
    lock = threading.Lock()
    rawlog = open(f"{D}/{name}.raw", "wb")
    state = {"alive": True, "title": "", "exit": None}

    def answer(data: bytes) -> None:
        # Terminal queries, in the order they arrive. A late OSC 11 reply lands in
        # the composer as typed text, which looks like a Wake bug and is not.
        for m in re.finditer(rb"\x1b\]11;\?|\x1b\[6n", data):
            if m.group() == b"\x1b]11;?":
                os.write(fd, b"\x1b]11;rgb:1717/1717/1717\x1b\\")
            else:
                os.write(
                    fd,
                    (
                        "\x1b[%d;%dR" % (screen.cursor.y + 1, screen.cursor.x + 1)
                    ).encode(),
                )

    def reader() -> None:
        while True:
            try:
                data = os.read(fd, 65536)
            except OSError:
                break
            if not data:
                break
            with lock:
                rawlog.write(data)
                rawlog.flush()
                answer(data)
                if m := re.findall(rb"\x1b\]2;([^\x07\x1b]*)", data):
                    state["title"] = m[-1].decode("utf8", "replace")
                stream.feed(data)
        state["alive"] = False
        try:
            _, st = os.waitpid(pid, 0)
            state["exit"] = os.waitstatus_to_exitcode(st)
        except ChildProcessError:
            pass

    threading.Thread(target=reader, daemon=True).start()
    open(f"{D}/{name}.pid", "w").write(f"{os.getpid()} {pid}\n")
    while True:
        conn, _ = srv.accept()
        conn.settimeout(5)  # a client that connects and says nothing must not block the rest
        out = {"ok": True}
        try:
            req = json.loads(conn.makefile().readline())
            op = req["op"]
            if op == "send":
                os.write(fd, req["data"].encode())
            elif op == "screen":
                with lock:
                    out["lines"] = [l.rstrip() for l in screen.display]
            elif op == "status":
                out.update(
                    alive=state["alive"],
                    exit=state["exit"],
                    title=state["title"],
                    pid=pid,
                )
            elif op == "quit":
                conn.sendall(b'{"ok":true}\n')
                conn.close()
                try:
                    os.kill(pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                os.unlink(path)
                return
        except Exception as e:  # a bad request answers, and never ends the server
            out = {"ok": False, "err": str(e)}
        try:  # a client that has gone away must not end the server
            conn.sendall((json.dumps(out) + "\n").encode())
            conn.close()
        except OSError:
            pass


class NoWindow(OSError):
    """NAME has no driver: never started, or already gone."""


def call(name: str, **req: object) -> dict:
    s = socket.socket(socket.AF_UNIX)
    try:
        s.connect(f"{D}/{name}.ctl")
    except OSError as e:  # no socket file, or one its driver left behind
        s.close()
        raise NoWindow(f"no window {name!r} ({e.strerror}): start one with scripts/qa-start.sh") from e
    s.sendall((json.dumps(req) + "\n").encode())
    reply = json.loads(s.makefile().readline())
    s.close()
    return reply


def sgr(button: int, x: int, y: int, release: bool = False) -> str:
    return "\x1b[<%d;%d;%d%s" % (button, x + 1, y + 1, "m" if release else "M")


def unescape(s: str) -> str:
    return (
        s.encode().decode("unicode_escape").encode("latin1").decode("utf8")
        if "\\" in s
        else s
    )


def send(name: str, data: str) -> None:
    call(name, op="send", data=data)


def rows_of(name: str) -> list[str]:
    return call(name, op="screen")["lines"]


def show(rows: list[str], first: int = 0) -> None:
    while rows and not rows[-1]:
        rows.pop()
    for i, line in enumerate(rows, first):
        print(f"{i:2d}|{line}")


def main() -> None:
    a = sys.argv[1:]
    if not a:
        sys.exit(__doc__)
    verb = a[0]
    if verb == "serve":
        serve(a[1], int(a[2]), int(a[3]), a[a.index("--") + 1 :])
        return
    name = check_name(a[1])
    if verb == "send":
        send(name, unescape(a[2]))
    elif verb == "type":
        send(name, a[2])
    elif verb == "key":
        if not a[2:]:
            sys.exit("key needs at least one named key; letters and text go through `type`")
        for k in a[2:]:
            if k not in KEYS:  # before any is sent: a refused call writes nothing
                sys.exit(
                    f"unknown key {k!r}: `key` takes named keys only; "
                    "letters and text go through `type`"
                )
        for k in a[2:]:
            send(name, KEYS[k])
            time.sleep(0.12)
    elif verb == "screen":
        show(rows_of(name))
    elif verb == "rect":
        x0, x1, y0, y1 = map(int, a[2:6])
        show([l[x0:x1] for l in rows_of(name)[y0:y1]], y0)
    elif verb == "grep":
        pat = re.compile(a[2])
        for i, line in enumerate(rows_of(name)):
            if pat.search(line):
                print(f"{i:2d}|{line}")
    elif verb == "wait":
        pat, end = re.compile(a[2]), time.time() + float(a[3] if len(a) > 3 else 30)
        while time.time() < end:
            hits = [(i, l) for i, l in enumerate(rows_of(name)) if pat.search(l)]
            if hits:
                for i, line in hits:
                    print(f"{i:2d}|{line}")
                return
            time.sleep(0.25)
        sys.exit(1)
    elif verb == "click":
        x, y, b = int(a[2]), int(a[3]), MODS[a[4] if len(a) > 4 else ""]
        send(name, sgr(b, x, y))
        time.sleep(0.06)
        send(name, sgr(b, x, y, True))
    elif verb == "drag":
        x0, y0, x1, y1 = map(int, a[2:6])
        send(name, sgr(0, x0, y0))
        steps = max(abs(x1 - x0), abs(y1 - y0), 1)
        for i in range(1, steps + 1):
            send(
                name,
                sgr(MOTION, x0 + (x1 - x0) * i // steps, y0 + (y1 - y0) * i // steps),
            )
            time.sleep(0.03)
        send(name, sgr(0, x1, y1, True))
    elif verb == "wheel":
        button = WHEEL_UP if a[4] == "up" else WHEEL_DOWN
        for _ in range(int(a[5]) if len(a) > 5 else 1):
            send(name, sgr(button, int(a[2]), int(a[3])))
            time.sleep(0.05)
    elif verb == "status":
        print(json.dumps(call(name, op="status")))
    elif verb == "quit":
        try:
            call(name, op="quit")
        except OSError:
            pass
    else:
        sys.exit(f"unknown verb {verb!r}\n{__doc__}")


if __name__ == "__main__":
    try:
        main()
    except NoWindow as e:  # quit catches it as the OSError it is
        sys.exit(str(e))
