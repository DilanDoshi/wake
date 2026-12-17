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
# The real HOME is kept otherwise, because the login lives there.
set -e
name=$1 cols=$2 rows=$3 cwd=$4
shift 5
root=${QA_ROOT:-/tmp/wake-qa}
case "$root" in /tmp/*..*) echo "QA_ROOT has a .."; exit 2 ;; /tmp/*) ;; *) echo "QA_ROOT must be under /tmp: $root"; exit 2 ;; esac
export QA_ROOT=$root
if [ -n "$QA_HOME" ]; then
  case "$QA_HOME" in "$root"/*) ;; *) echo "QA_HOME is not under $root"; exit 2 ;; esac
  [ "$QA_NOSOCK" = 1 ] && unset WAKE_SOCKET
fi
if [ -n "$WAKE_SOCKET" ]; then
  case "$WAKE_SOCKET" in "$root"/*) ;; *) echo "WAKE_SOCKET is not under $root: $WAKE_SOCKET"; exit 2 ;; esac
  case "$WAKE_SOCKET" in "$HOME"/.wake/*) echo "WAKE_SOCKET is in ~/.wake"; exit 2 ;; esac
elif [ "$QA_NOSOCK" != 1 ]; then
  echo "WAKE_SOCKET is unset: a bare wake would open the real fleet"; exit 2
fi
for v in $(env | cut -d= -f1 | grep -E '^(ANTHROPIC|CLAUDE|CMUX|TERM_PROGRAM|WEZTERM_PANE|KITTY_WINDOW_ID|ALACRITTY_|TMUX|STY)'); do unset "$v"; done
export TERM=xterm-256color WAKE_NO_UPDATE_CHECK=1
export PATH="$root/bin:$HOME/.local/bin:/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin"
[ -n "$QA_HOME" ] && export HOME=$QA_HOME
export XDG_CONFIG_HOME=${QA_XDG:-$root/xdg-$name}
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$XDG_CONFIG_HOME" "$cwd" "$root/drv"
cd "$cwd"
rm -f "$root/drv/$name.ctl"
nohup "${QA_VENV:-$root/venv}/bin/python" "$here/qa-term.py" serve "$name" "$cols" "$rows" -- "$@" >"$root/drv/$name.log" 2>&1 &
for _ in $(seq 1 40); do [ -S "$root/drv/$name.ctl" ] && break; sleep 0.1; done
[ -S "$root/drv/$name.ctl" ] || { echo "the driver did not start; see $root/drv/$name.log"; exit 1; }
cat "$root/drv/$name.pid"
