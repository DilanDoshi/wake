#!/bin/bash
# qa-wake.sh ARGS...: the candidate's `wake ARGS` under the guards of qa-guard.sh. For the verbs
# a QA session runs outside a window (docs/release-qa.md): `status`, `status --team <t>`, `fleets`
# and `stop`. The socket goes on the same line, because an exported one does not survive a tool call:
#   WAKE_SOCKET=$QA_ROOT/s1/wake.sock scripts/qa-wake.sh status
set -e
here=$(cd "$(dirname "$0")" && pwd)
. "$here/qa-guard.sh"
[ -x "$root/bin/wake" ] || { echo "no candidate at $root/bin/wake: build it there first"; exit 2; }
confine QA_XDG "${QA_XDG:-$root/xdg-wake}"
export XDG_CONFIG_HOME=${QA_XDG:-$root/xdg-wake}
cd "$root"
exec "$root/bin/wake" "$@"
