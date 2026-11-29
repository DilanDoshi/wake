#!/usr/bin/env bash
# Films clips one at a time and keeps a take only if it played at full speed.
#
#   ./film.sh 03-broadcast 24-teams            WANT_AGENTS overrides a clip's fleet size
#
# A take filmed under load drops frames and plays fast, so before every attempt this waits
# for a calm machine, deletes the clip's old recording (a failed attempt must never pass on a
# stale mp4), ends a VHS that hangs, and keeps the take only if takecheck.py passes it: as
# filmed at 94% of its script or more; under that it is filmed again, and on the last attempt
# a take of 60% or more is stretched back to its script's length (--retime; it assumes the
# dropped frames were spread evenly, so look at the result), anything shorter fails.
# record.sh does the recording, counts the staged fleet and ends it.
#
# Refuses on battery power, and under macOS Low Power Mode: either drops frames however calm the
# machine looks. FILM_ALLOW_BATTERY=1 and FILM_ALLOW_LOWPOWER=1 film anyway, and takes then
# come out short, so expect the last attempt to stretch one. CALM_BELOW (default 5) is the
# load a take waits for.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$here"
tries=${FILM_TRIES:-3}
calm_below=${CALM_BELOW:-5}
limit=${FILM_LIMIT:-900} # seconds one attempt may run before it is ended
poll=${FILM_POLL:-5}    # seconds between looks at the load, and at a running take

# The fleet record.sh must find staged: 22 (the big fleet's 21 and the manager) when the tape
# sources stage-fleet.tape, 2 for the workflow view, else record.sh's own 7.
agents_for() {
  if grep -q 'stage-fleet\.tape' "$here/tapes/$1.tape" 2>/dev/null; then echo 22
  elif [ "$1" = 14-workflow-view ]; then echo 2
  else echo 7; fi
}

load1() { # the one-minute load average
  if [ -r /proc/loadavg ]; then cut -d' ' -f1 /proc/loadavg
  else sysctl -n vm.loadavg | awk '{print $2}'; fi
}

# Load under calm_below for three samples in a row; gives up after half an hour.
wait_calm() {
  local calm=0 deadline=$((SECONDS + ${FILM_CALM_WAIT:-1800}))
  until [ "$calm" -ge 3 ]; do
    if awk -v l="$(load1)" -v t="$calm_below" 'BEGIN { exit !(l < t) }'; then calm=$((calm + 1)); else calm=0; fi
    [ "$calm" -ge 3 ] && break
    [ "$SECONDS" -lt "$deadline" ] || { echo "film.sh: the machine never calmed (load stayed at $calm_below or over)" >&2; return 1; }
    sleep "$poll"
  done
}

# Every PID under $1, children before their parents.
descendants() {
  local child
  for child in $(pgrep -P "$1" 2>/dev/null || true); do
    descendants "$child"
    echo "$child"
  done
}

# Ends what a hung recorder started (its vhs and that vhs's ttyd), by the PIDs listed under
# it: never by name, which could reach another session's. record.sh then sees vhs fail and
# ends its fleet on the way out.
end_hung() {
  local pid
  for pid in $(descendants "$1"); do kill -9 "$pid" 2>/dev/null || true; done
}

# Waits for record.sh to finish its cleanup, but not for ever: after FILM_GRACE seconds (60) it
# is asked to stop (TERM runs its EXIT trap) and, a moment later, made to.
settle() {
  local pid=$1 until=$((SECONDS + ${FILM_GRACE:-60}))
  while kill -0 "$pid" 2>/dev/null && [ "$SECONDS" -lt "$until" ]; do sleep "$poll"; done
  if kill -0 "$pid" 2>/dev/null; then
    kill -TERM "$pid" 2>/dev/null || true
    sleep "$poll"
    kill -KILL "$pid" 2>/dev/null || true
  fi
  wait "$pid" 2>/dev/null
}

# On Ctrl-C or TERM: end what the take started, ask record.sh to clean up after itself (it ends
# the staged fleet), and leave. Without this the recorder and its fleet outlive film.sh.
rec=""
stop_all() {
  trap '' INT TERM
  if [ -n "$rec" ] && kill -0 "$rec" 2>/dev/null; then
    end_hung "$rec"
    kill -TERM "$rec" 2>/dev/null || true
    settle "$rec" || true
  fi
  exit 130
}
trap stop_all INT TERM

film_one() {
  local clip=$1 out="$here/.work/out/$1.mp4" attempt started status stretch
  [ -f "$here/tapes/$clip.tape" ] || { echo "film.sh: no tape tapes/$clip.tape" >&2; return 1; }
  for attempt in $(seq 1 "$tries"); do
    wait_calm || return 1
    rm -f "$out"
    started=$SECONDS
    # Started directly, not in a subshell: $rec is record.sh itself, so a hung take ends only
    # what record.sh started and its EXIT trap still ends the staged fleet.
    WANT_AGENTS=${WANT_AGENTS:-$(agents_for "$clip")} ./record.sh "tapes/$clip.tape" &
    rec=$!
    while kill -0 "$rec" 2>/dev/null; do
      if [ $((SECONDS - started)) -gt "$limit" ]; then
        echo "$clip: attempt $attempt ran past ${limit}s, ending it" >&2
        end_hung "$rec"
        break
      fi
      sleep "$poll"
    done
    status=0
    settle "$rec" || status=$?
    rec=""
    stretch=""
    [ "$attempt" -eq "$tries" ] && stretch=--retime
    if [ -f "$out" ] && python3 "$here/takecheck.py" $stretch "$clip"; then
      echo "$clip: kept (attempt $attempt)"
      return 0
    fi
    echo "$clip: attempt $attempt of $tries gave no full-speed take (the recorder exited $status)" >&2
  done
  return 1
}

[ "$#" -gt 0 ] || { echo "usage: film.sh <clip>..." >&2; exit 2; }
# On AC power? A machine with no pmset (Linux) is taken to be; the output is captured first,
# since grep -q in a pipe under pipefail can fail the pipeline when it exits on a match.
on_ac() {
  local batt
  batt=$(pmset -g batt 2>/dev/null) || return 0
  case "$batt" in *"AC Power"*) return 0 ;; *) return 1 ;; esac
}
# macOS Low Power Mode (pmset's powermode 1) throttles the CPU: with it on, every take plays at
# about half speed even on AC power with the CPU idle. No pmset, no Low Power Mode.
low_power() {
  [ "$(pmset -g 2>/dev/null | awk '$1 == "powermode" || $1 == "lowpowermode" { print $2; exit }')" = 1 ]
}

# Two recorders in one checkout would end each other's fleet, and film_one deletes a clip's old
# take before record.sh would refuse: so look first, and touch nothing if one is running.
owner="$here/.work/record.pid"
if [ -f "$owner" ] && kill -0 "$(cat "$owner" 2>/dev/null)" 2>/dev/null; then
  echo "film.sh: another recording is running in this checkout (pid $(cat "$owner"))" >&2
  exit 1
fi
if command -v pmset >/dev/null && [ "${FILM_ALLOW_BATTERY:-}" != 1 ] && ! on_ac; then
  echo "film.sh: not on AC power; a take on battery drops frames (FILM_ALLOW_BATTERY=1 films anyway)" >&2
  exit 1
fi
if command -v pmset >/dev/null && [ "${FILM_ALLOW_LOWPOWER:-}" != 1 ] && low_power; then
  echo "film.sh: macOS Low Power Mode is on, which throttles the CPU so takes play at half speed (System Settings > Battery > Low Power Mode > Never; FILM_ALLOW_LOWPOWER=1 films anyway)" >&2
  exit 1
fi
for clip in "$@"; do
  film_one "$clip" || { echo "$clip: FAILED after $tries attempts" >&2; exit 1; }
done
