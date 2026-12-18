#!/bin/bash
# qa-start.sh NAME COLS ROWS CWD -- CMD...
#
# Starts CMD in a pty behind qa-term.py (docs/release-qa.md), with the recipe's guards:
#   QA_ROOT      scratch root, under /tmp (default /tmp/wake-qa); the venv, the driver's
#                files, the sockets and the scratch HOMEs all live under it
#   WAKE_SOCKET  required, and under $QA_ROOT: never ~/.wake, never an inherited fleet
#   QA_HOME      a scratch HOME under $QA_ROOT (no login there, so no model turns), with
#                QA_NOSOCK=1 for the verbs that name a fleet (`wake fleets`, --fleet, /wake-name)
#   QA_VENV      the venv holding pyte (default $QA_ROOT/venv)
#   QA_XDG       XDG_CONFIG_HOME (default $QA_ROOT/xdg-NAME)
# CWD, QA_HOME, the socket's directory and QA_XDG must all be inside QA_ROOT, as written (no ..)
# and as resolved (no symlink leads out). The real HOME is kept otherwise: the login lives there.
set -e
name=$1 cols=$2 rows=$3 cwd=$4
shift 5
case "$name" in ""|*[!A-Za-z0-9_-]*) echo "NAME is letters, digits, - and _ only: $name"; exit 2 ;; esac
root=${QA_ROOT:-/tmp/wake-qa}
case "$root" in *..*) echo "QA_ROOT has a ..: $root"; exit 2 ;; /tmp/*) ;; *) echo "QA_ROOT must be under /tmp: $root"; exit 2 ;; esac
export QA_ROOT=$root
mkdir -p "$root"
proot=$(cd "$root" && pwd -P)
# confine WHAT PATH: PATH is under the root as written (no ..) and where it really is
# (a symlink inside the root cannot lead out of it). The directory is made first, to be resolved.
confine() {
  case "$2" in *..*) echo "$1 has a ..: $2"; exit 2 ;; "$root"/*) ;; *) echo "$1 is not under $root: $2"; exit 2 ;; esac
  mkdir -p "$2" || exit 2
  case "$(cd "$2" && pwd -P)" in "$proot"/*|"$proot") ;; *) echo "$1 resolves outside $root: $2"; exit 2 ;; esac
}
if [ -n "$QA_HOME" ]; then
  confine QA_HOME "$QA_HOME"
  [ "$QA_NOSOCK" = 1 ] && unset WAKE_SOCKET
fi
if [ -n "$WAKE_SOCKET" ]; then
  confine WAKE_SOCKET "$(dirname "$WAKE_SOCKET")"
  case "$WAKE_SOCKET" in "$HOME"/.wake/*) echo "WAKE_SOCKET is in ~/.wake"; exit 2 ;; esac
elif [ "$QA_NOSOCK" != 1 ]; then
  echo "WAKE_SOCKET is unset: a bare wake would open the real fleet"; exit 2
fi
confine CWD "$cwd"
confine QA_XDG "${QA_XDG:-$root/xdg-$name}"
for v in $(env | cut -d= -f1 | grep -E '^(ANTHROPIC|CLAUDE|CMUX|TERM_PROGRAM|WEZTERM_PANE|KITTY_WINDOW_ID|ALACRITTY_|TMUX|STY)'); do unset "$v"; done
export TERM=xterm-256color WAKE_NO_UPDATE_CHECK=1
export PATH="$root/bin:$HOME/.local/bin:/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin"
[ -n "$QA_HOME" ] && export HOME=$QA_HOME
export XDG_CONFIG_HOME=${QA_XDG:-$root/xdg-$name}
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$root/drv"
cd "$cwd"
rm -f "$root/drv/$name.ctl"
nohup "${QA_VENV:-$root/venv}/bin/python" "$here/qa-term.py" serve "$name" "$cols" "$rows" -- "$@" >"$root/drv/$name.log" 2>&1 &
for _ in $(seq 1 40); do [ -S "$root/drv/$name.ctl" ] && break; sleep 0.1; done
[ -S "$root/drv/$name.ctl" ] || { echo "the driver did not start; see $root/drv/$name.log"; exit 1; }
cat "$root/drv/$name.pid"
