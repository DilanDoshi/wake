# 4. The lifecycle

There are several ways to stop something in Wake and they are genuinely different. Getting them
confused is the one mistake here that costs work, so this chapter is short and worth reading once.

## The distinction that matters

> **Park is about the agent. Detach is about you.**

**Park** stops an agent's `claude` process. It stops using CPU, memory and battery. Its conversation
stays on disk, and `/resume` brings it back with full context. The agent is not running and not
thinking.

**Detach** closes Wake. Every agent keeps running exactly as it was — the daemon holds them. Close
the terminal, shut the lid, come back tomorrow, and the work is done and waiting. Nothing about the
fleet changes; only your view of it goes away.

Park pauses an employee. Detach is you going home while they keep working.

## The verbs

| | What it does | Recoverable |
|---|---|---|
| **`⌃C`** | Park the agent in front of you (`/park @who` or `/park @team` from the composer) | **Yes** — `/resume <name>` or `/resume <team>` |
| **`⌃Q⌃Q`** | Park the whole fleet, then quit Wake (the first `⌃Q` arms, the second confirms) | **Yes** — next `wake --fleet <name>` brings the fleet back as you left it |
| **`⌃O`** | Detach: close Wake, leave everyone running | Nothing stopped |
| **`/quit`** | End the conversation you are in, and what it started | **No** — the live agent is gone; `/resume` can reopen its transcript |
| **`wake stop --fleet <name>`** | End every session and the daemon, forget the park book, remove the fleet | **No** — the same, for every agent, and nothing is parked for later |

`/quit` and `wake stop` end an agent for good: its `claude` process and what it started are gone,
and nothing parks it. What stays is the transcript on Claude's disk. `/resume` can find it and reopen the
conversation in a new process — but not what was running when it ended. That is the gap park was built
to close: a parked agent comes back as itself.

## Parking one agent

`⌃C` on the conversation with the keys. The process stops; the row stays in your roster, marked
parked; the transcript is untouched.

Bring it back with **`/resume sydney`** typed into the composer, or **`/resume all`**, or bare
**`/resume`**, which opens a picker over what is parked and the conversations saved on this
machine: type to search, `⇥` ticks a row, `⌃A` ticks every row the search shows (again, takes them back)
and `↵` brings the ticked ones back, or the row under the cursor when none is ticked. A fleet at its
`--max-agents` cap wakes every ticked parked session (a wake is not a new one) and gives the slots that are left to the
conversations saved on disk; the rest stay in the picker, named.

**`⌃C` is refused on a blocked agent**, and the refusal points you at `⎋`. That is not fussiness:
parking closes the agent's stdin, and closing stdin while it is waiting on a permission question is
recorded by the CLI as *you denying it* — a denial you never made, which survives the wake and
cannot be told apart from a real one afterwards. Interrupt with `⎋` first, then park.

## Pausing a turn

**`/pause @backend`** stops the turn of every backend agent that is mid-turn, as `⎋` does in one agent's
conversation. Each stays running, and what was queued behind its turn is still queued, so it reads that
next. An agent waiting on you, with a permission request or a question, is left alone: an interrupt would
take the request down as though you had said no. Main chat draws one line, such as
`paused 2 of @backend (kit, rhea) · 1 waiting on you, left alone`, and nothing asks you to confirm.

An agent waiting out a usage limit or a lost connection is idle, so it is left too, and it still resumes on
its own.

`/pause @maya` does one agent and `@maya /pause` means the same; a bare `/pause` pauses the agent `⎋` would
stop.
`/pause @manager` and `@manager /pause` stop the manager's turn, which a team's verbs never reach.

## Parking or quitting a team

**`/park @backend`** parks every live agent on the backend team at once. An agent blocked on a
permission question is skipped, for the reason above, and the notice names it. Once every one is
parked, the notice says `@backend is parked - /resume @backend brings it back`.

**`/resume backend`** (or `@backend`) wakes every parked member of the team, whether you parked it
in this daemon, parked it by hand before a `⌃Q`, or a crash left it. A park keeps all of an agent's teams, so a member on several comes back
on every one of them, however it is woken (`/resume <name>`, `/resume all` or a team's).

**`/quit @backend`** ends the team's live agents the way `/quit` ends one, so it asks first. A card over the
composer, drawn like a question from an agent, names who would end and says, under the choices, what the one the cursor is on does,
with its cursor on **never mind**: `↓` then `↵` quits them, and `↵` alone or `esc` does nothing. A quit ends
the live agents; their conversations stay, and `/resume` can reopen one. Members already parked stay parked,
and a card with room says so. In a short pane the card drops that line and the parked line first, then
counts the members instead of naming them, so the choice and its keys stay on screen. Each row leaves your roster once its ending lands.

In main chat, `@backend /park` and `@backend /quit` do the same. A live agent that happens to share the
team's name wins it, as it does for `@backend` messages. The manager is never part of a team's verbs:
`/manager` parks it and `/manager-stop` ends it.

## Parking everything and quitting

`⌃Q` parks the fleet and exits, and it is armed: the first press arms it (the cue reads
`⌃Q park all & quit`), a second confirms. The next `wake --fleet <name>` brings the fleet back as you
left it: main chat is not empty, the manager is there, and every agent that had taken a turn is back under
its own name, colour and teams.

- An agent that was **idle** comes back idle, and nothing is sent to it.
- An agent that was **mid-turn**, one waiting on a permission question included, is told `continue`
  once and picks the turn up. Main chat draws it as `↻ maya resumed after the fleet was reopened` (`↻ resuming maya after the fleet was reopened…` until maya speaks).
- An agent you **parked by hand** before you quit, if it had taken a turn, stays parked, a `▪` row, until you `/resume` it. The manager is the
  exception: every verb that opens main chat starts it again.
- Panes and layout are not restored.
- Under `--max-agents` the manager comes first, then the agents that were working, then the idle ones,
  the longest parked first. Whatever does not fit stays parked and a notice says so; `/resume <name>`
  wakes it, because a single resume is not held by the cap.

`wake new`, `import` and `attach <who>` on that fleet bring it back too, so `wake attach maya`
after a `⌃Q⌃Q` reopens the fleet and then opens maya's conversation (`wake fork` needs a fleet that is
already open). `wake status`, `wake stop` and `wake manager` reopen nothing. A fleet whose daemon crashed comes back empty, because a crash was not
your choice, and so does one that a build before v0.1.19 parked, since that build did not note what each agent
was doing: `/resume all` brings its agents back. `wake stop` is final, and nothing is reopened after it.

The line `⌃Q` leaves on your terminal counts what this `⌃Q` parks and what it found parked already: `Parking 4 agents (1 already parked)`, or `Parking nothing more (2 already parked)` when you had parked everything by hand.

A session that never took a turn has no transcript for claude to resume, so the reopen brings nothing back for it, and the window that opens the fleet says so, naming each one: `alex has no saved conversation to resume, so there was nothing to bring back`. A manager nobody spoke to is started afresh and not named.

**Anything still mid-turn when you press `⌃Q` is interrupted, as `⎋` would, and parked.** The turn
ends at once, and when the fleet is reopened the agent is told `continue` and picks the turn up.
(An agent you `/resume` by hand needs the word typed.) An agent waiting on a permission question has the question withdrawn, not denied. A message still
queued behind a turn is cancelled, and nothing can bring it back afterwards, so the line Wake leaves in
your terminal prints its words under the agent it was waiting at. A fleet whose daemon is still the
build before this one lets turns run to the end of a grace period instead, and the line says so.

## Detaching

`⌃O`. Wake closes, the fleet keeps working, your terminal is returned to you sane. Come back with
`wake --fleet <name>`.

This is what the background daemon exists for. If you only ever detach, you never lose anything —
but you also leave 30 `claude` processes running, which is what park is for.

## Ending one agent

`/quit` ends the conversation you are in — it interrupts the agent as `esc` does, stops its process
and what it started, releases the name, and drops the row from your window. The turn in flight
ends at once, what you had typed ahead of it is cancelled, and a question it was waiting on is
withdrawn, not answered no — so `/quit` works on a blocked agent, where `⌃C` does not. A normal `/quit`
is done within a second or two; only an agent that ignores both the interrupt and the stop is killed,
and only after 30 seconds. What it started means the processes Wake can show are the agent's: its own
process group and the groups its background shells and hooks led while it ran. A command that left the
agent before the ending (`nohup cmd &` in a foreground call) is not reached.

A `/quit` also beats a `⌃C` park still waiting for the turn to end: the agent ends and is not parked.

That is the whole difference from `⌃C`: park pauses and `/resume` brings the agent back as itself;
`/quit` ends the live agent. Its transcript stays on disk, so `/resume` can still find the conversation
and open it in a new process. `@who /quit` from main chat ends that agent instead. The manager is
refused and pointed at `/manager-stop`, its one ending.

## Ending the fleet

```sh
wake stop
```

Ends every session and the daemon. Each agent is interrupted, then stopped, as `/quit` does it; only
an agent that ignores both is killed, after the same 30 seconds. It refuses to claim success unless it
can prove the fleet is actually down.

**It also forgets the park book** — a deliberate ending ends the parked half too. So `wake stop`
does not leave you a fleet to resume tomorrow. `⌃Q` does.

**A stopped named fleet leaves the list.** Once the daemon is confirmed down, `wake stop` removes the
fleet's directory and its log, and says so (`Removed fleet dev…`); the name is free for a new fleet, and
the transcripts stay where Claude wrote them. With no daemon running, `wake stop --fleet <name>` does the
same, naming each parked session it forgets. It keeps a fleet it
cannot call done — a daemon running on it again, a crash its next daemon has yet to hand over, a file
Wake did not write — and says what kept it. Either way it exits 0, since the stop happened. The unnamed
fleet (`~/.wake` itself) and a socket set by hand have no directory to remove.

`wake fleets` shows what each fleet is, one row each: `running` (its agents and its build), `running · not
answering` (stopping, or wedged), `crashed` (`wake --fleet <name>` recovers its sessions), `parked` (the
agents a `⌃Q` left, or only the manager), or `stopped` (`wake stop --fleet <name>` removes it, or what it
keeps). It reads files, never takes a lock, so it cannot disturb a daemon starting on a fleet.

## Upgrading

```sh
wake upgrade
```

Installs the newest release over the `wake` you ran it as, checked against the release's checksums.
Wake also looks when main chat opens, and again when you type in it an hour or more later - never
while it sits untouched - asking GitHub about once a day. A newer release is announced in the notice
row once a day and named at the end of the strip (`↑ wake 0.1.9`) for as long as that window runs, so a
window left open for days still finds out; `WAKE_NO_UPDATE_CHECK=1` turns that off.

**A fleet that is already running keeps the build it started from.** Its daemon is a process, and
replacing the file on disk does not change a process that is running. `wake upgrade` names the
fleets this applies to; a window opened over one says so, and so do `wake status` and `wake fleets`.
To move a fleet onto the new build:

1. `⌃Q⌃Q` in its main chat — parks everything and ends the daemon.
2. `wake --fleet <name>` — a fresh daemon on the new build. From v0.1.19 on it brings the fleet back as you
   left it; upgrading from an older build opens an empty main chat once, because that build did not note what
   each agent was doing.
3. `/resume` — what is not back yet: everything, when you upgrade from before v0.1.19, and afterwards only
   what you had parked by hand.

Nothing is lost on the way: parking keeps every transcript, and each agent picks up where it
stopped.

## What survives what

| | Transcript on disk | Resumable |
|---|---|---|
| Park (`⌃C`, `⌃Q`) | yes | yes |
| Detach (`⌃O`) | yes — nothing stopped | n/a |
| Interrupt (`⎋`) | yes — session lives | n/a |
| Stop (`wake stop`) | yes | **no** |

The last row is worth staring at. Your *conversation* survives `wake stop` — Claude wrote it to
`~/.claude/projects/…` — but Wake has no path back to it. What park adds is the bookkeeping that
makes a stopped process resumable.
