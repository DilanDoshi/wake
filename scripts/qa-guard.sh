# Sourced by qa-start.sh and qa-wake.sh (docs/release-qa.md): the one place the QA recipe's
# guards live. Leaves $root, $proot, confine(), a scrubbed environment and the candidate's
# PATH behind, or exits 2 with the reason.
#   QA_ROOT      scratch root under /tmp (default /tmp/wake-qa), yours, not a symlink
#   WAKE_SOCKET  required, inside the root: never ~/.wake, never an inherited fleet
#   QA_HOME      a scratch HOME inside the root (no login there, so no model turns); with
#                QA_NOSOCK=1 for the verbs that name a fleet (`wake fleets`, --fleet, /wake-name).
#                QA_NOSOCK=1 without QA_HOME is refused: the real ~/.wake would be the fleet.
#   QA_SAFE_MODE=1  gives the agents CLAUDE_CODE_SAFE_MODE=1 (the scrub drops the caller's)
# The real HOME is kept otherwise: the login lives there.
root=${QA_ROOT:-/tmp/wake-qa}
case "$root" in *..*) echo "QA_ROOT has a ..: $root"; exit 2 ;; /tmp/*) ;; *) echo "QA_ROOT must be under /tmp: $root"; exit 2 ;; esac
[ -L "$root" ] && { echo "QA_ROOT is a symlink: $root"; exit 2; }
export QA_ROOT=$root
umask 077 # what the driver writes holds everything that was on the screen
mkdir -p "$root"
[ -O "$root" ] || { echo "QA_ROOT is not yours: $root"; exit 2; }
proot=$(cd "$root" && pwd -P)
case "$proot" in /tmp/*|/private/tmp/*) ;; *) echo "QA_ROOT resolves outside /tmp: $proot"; exit 2 ;; esac

# confine WHAT PATH: PATH is inside the root as written (no ..) and where it really is, checked
# on its nearest existing ancestor before anything is made, so a symlink in the root cannot make
# a directory somewhere else.
confine() {
  case "$2" in *..*) echo "$1 has a ..: $2"; exit 2 ;; "$root"/*) ;; *) echo "$1 is not under $root: $2"; exit 2 ;; esac
  up=$2
  while [ ! -d "$up" ]; do up=$(dirname "$up"); done
  case "$(cd "$up" && pwd -P)" in "$proot"|"$proot"/*) ;; *) echo "$1 resolves outside $root: $2"; exit 2 ;; esac
  mkdir -p "$2" || exit 2
  case "$(cd "$2" && pwd -P)" in "$proot"|"$proot"/*) ;; *) echo "$1 resolves outside $root: $2"; exit 2 ;; esac
}

sock=${WAKE_SOCKET:-}
if [ -n "${QA_HOME:-}" ]; then
  confine QA_HOME "$QA_HOME"
elif [ "${QA_NOSOCK:-}" = 1 ]; then
  echo "QA_NOSOCK=1 needs QA_HOME: without a scratch HOME the real ~/.wake is the fleet"; exit 2
fi
[ "${QA_NOSOCK:-}" = 1 ] && sock=
if [ -n "$sock" ]; then
  confine WAKE_SOCKET "$(dirname "$sock")"
  case "$sock" in "$HOME"/.wake/*) echo "WAKE_SOCKET is in ~/.wake"; exit 2 ;; esac
elif [ "${QA_NOSOCK:-}" != 1 ]; then
  echo "WAKE_SOCKET is unset: a bare wake would open the real fleet"; exit 2
fi

for v in $(env | cut -d= -f1 | grep -E '^(ANTHROPIC|CLAUDE|CMUX|WAKE_|TERM_PROGRAM|WEZTERM_PANE|KITTY_WINDOW_ID|ALACRITTY_|TMUX|STY|ZELLIJ|NVIM|VIM_TERMINAL|GHOSTTY_)'); do unset "$v"; done
if [ -n "$sock" ]; then export WAKE_SOCKET=$sock; fi
if [ "${QA_SAFE_MODE:-}" = 1 ]; then export CLAUDE_CODE_SAFE_MODE=1; fi
export TERM=xterm-256color WAKE_NO_UPDATE_CHECK=1
if [ -n "${QA_HOME:-}" ]; then export HOME=$QA_HOME; fi
export PATH="$root/bin:$HOME/.local/bin:/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin"
