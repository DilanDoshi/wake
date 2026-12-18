#!/bin/bash
# qa-start.sh NAME COLS ROWS CWD -- CMD...
#
# Starts CMD in a pty behind qa-term.py (docs/release-qa.md), under the guards of qa-guard.sh.
# NAME is a file name (letters, digits, - and _); CWD and QA_XDG (default $QA_ROOT/xdg-NAME) must
# be inside QA_ROOT, as written and as resolved. A CMD of `wake` needs the candidate at $QA_ROOT/bin/wake.
set -e
name=$1 cols=$2 rows=$3 cwd=$4
[ "$5" = -- ] || { echo "usage: qa-start.sh NAME COLS ROWS CWD -- CMD..."; exit 2; }
shift 5
case "$name" in ""|*[!A-Za-z0-9_-]*) echo "NAME is letters, digits, - and _ only: $name"; exit 2 ;; esac
here=$(cd "$(dirname "$0")" && pwd)
. "$here/qa-guard.sh"
confine CWD "$cwd"
confine QA_XDG "${QA_XDG:-$root/xdg-$name}"
export XDG_CONFIG_HOME=${QA_XDG:-$root/xdg-$name}
if [ "$1" = wake ] && [ ! -x "$root/bin/wake" ]; then
  echo "no candidate at $root/bin/wake: build it there first, or the owner's installed wake would run"; exit 2
fi
mkdir -p "$root/drv"
cd "$cwd"
rm -f "$root/drv/$name.ctl" "$root/drv/$name.pid"
nohup "${QA_VENV:-$root/venv}/bin/python" "$here/qa-term.py" serve "$name" "$cols" "$rows" -- "$@" >"$root/drv/$name.log" 2>&1 &
for _ in $(seq 1 40); do [ -S "$root/drv/$name.ctl" ] && break; sleep 0.1; done
[ -S "$root/drv/$name.ctl" ] || { echo "the driver did not start; see $root/drv/$name.log"; exit 1; }
cat "$root/drv/$name.pid"
