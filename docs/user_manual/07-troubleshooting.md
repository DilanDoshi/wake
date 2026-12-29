# 7. When something goes wrong

Wake tries to make every refusal say **when** you can do the thing, rather than only that you
cannot. If you get a message that just says no, that is a bug worth reporting.

## "`claude` is not on your PATH"

Every Wake agent is a Claude Code session, so Wake checks for `claude` before it starts one. Install
Claude Code ([setup](https://code.claude.com/docs/en/setup)), sign in, open a new terminal, and run
`wake` again.

## Copying does nothing on Linux or in WSL2

A copy goes to the terminal as OSC 52, which many terminals turn into a clipboard write and some
(Terminal.app, GNOME Terminal's default) do not. On Linux Wake also copies through the tool for your
session when it is installed: `wl-copy` on Wayland (WSLg included), or `xclip` or `xsel` on X11.
Install `wl-clipboard` or `xclip` with your package manager. With no display at all (a plain ssh
session) only OSC 52 is left, and it needs your terminal's permission to write the clipboard. A
`DISPLAY` left over from an earlier ssh session makes every copy say `system clipboard unavailable`;
`unset DISPLAY` in that shell.

## "Claude Code is not signed in" is pinned at the foot of main chat

Wake asked claude (`claude auth status`) when main chat opened, and it said nobody is signed in, so
every agent would answer "Not logged in". Run `claude auth login` in a terminal, or type `/login` to
see the same command. The warning goes by itself once you are signed in: when Claude's config file
changes to name an account and claude confirms it, when `/login` reports you signed in, or when any
agent's turn goes through. An API key, a token or a cloud provider count as signed in when the
terminal running `wake` has them, since the question is asked of claude there: a window opened from a
terminal without your `ANTHROPIC_API_KEY`, say, to a fleet that was started with it, warns until an
agent's turn goes through. A claude Wake cannot ask (not found, or too old to know `claude auth`)
gets no warning at all.

## "ANTHROPIC_API_KEY is rejected"

Claude Code uses `ANTHROPIC_API_KEY` (or `ANTHROPIC_AUTH_TOKEN`) ahead of your claude.ai login whenever
one is set, and every agent inherits it from the shell that started the fleet. Wake says so once, in
a notice, when the first agent of a window starts on one, and `/status` shows each agent's `Login`
(`claude.ai login`, `API key (environment)`, `auth token (environment)`). When the API rejects it, the
agent's turn fails and the notice at the foot of main chat names the variable instead of sending you
to `/reauth`: a restarted agent inherits the same environment and fails the same way, so Wake does not
mark it for `/reauth` or park it either. Quit the fleet with `⌃Q⌃Q`, `unset` the variable (or remove
the line that exports it from your shell's startup file), and start the fleet again from that shell
with `wake --fleet <name>`.

To make a fleet use your claude.ai login whatever the shell holds, start it with `wake --no-api-key`,
or put `export WAKE_NO_API_KEY=1` in your shell's startup file (it applies to `wake`, `new`, `attach`,
`manager`, `fork` and `import`). The agents the fleet starts from then
on run without both variables; ones already running keep theirs until they are parked and woken or
the fleet restarts. `wake status` says when a fleet is doing this.

## Agents ask about everything

Wake starts every agent in `auto` permission mode, which Claude Code offers only on some accounts
and models. Where it is not offered, Claude Code starts the agent in `default` instead and each tool
use becomes a question card. `⇧⇥` shows and changes the mode; see Claude Code's permission-modes
page for who gets auto mode.

## "this fleet's daemon runs wake … and this is wake …"

You upgraded while that fleet was running, and its daemon is still the old build. `⌃Q⌃Q`, then
`wake --fleet <name>`, and `/resume all` if main chat opens empty — see [Upgrading](04-lifecycle.md#upgrading). "The wake binary
was replaced while its fleet's daemon kept running" on a spawn is the same thing, found by an agent.

## "session … is parked, so its process has stopped"

You tried to `wake attach` an agent you parked by hand, or one a crash or an older build left. Parking stops the
process, so there is no live conversation to attach to. (After a `⌃Q⌃Q`, `wake attach <name>`
reopens the fleet first, so the agents it left running are live again.)

Bring it back with `/resume <name>` from inside Wake, then attach.

## A fork or a wake was refused

Both check things first, and both name the condition:

- **"mid-turn / running a tool / blocked"** — only an idle agent whose turn has finished is recorded
  as safe to fork. Wait for it, or `⎋` to interrupt first.
- **"… has no conversation to fork yet: send it a message first."** — claude writes a session's conversation on its first turn, so a
  fresh agent nobody has messaged, a fork before its first turn and a `/clear`'s successor before its first turn have none to copy.
  Send it a message, then fork.
- **"this daemon does not know where session … ran"** — Wake will not resume a session without
  knowing its directory. Claude locates a transcript by the directory it started in, so resuming in
  the wrong one produces an *empty* session under the right id with nothing saying the history is
  missing. Refusing is the safe answer.
- **"something already holds this session id"** — a process is still using that id. Wake will not
  start a second one, because two live processes on one id corrupt the transcript **silently**, with
  no error and no way to detect it afterwards.

## `⌃C` was refused on a blocked agent

Deliberate. Parking closes stdin, and closing stdin under an outstanding permission question is
recorded by the CLI as *you denying it* — a denial you never made, which survives the wake and
cannot be distinguished from a real one afterwards.

Press `⎋` to interrupt the ask, then `⌃C`.

## Every agent starts failing with a 401 at once

A fleet of 15–30 sessions on one Max-plan login can lose auth together: the shared OAuth token
expires, the sessions race to refresh it, and the ones that lose the race hold a dead login and end
every turn `401`. This is an upstream Claude Code bug rather than Wake's — Wake just runs enough
concurrent sessions to trigger it. A live `claude` process never picks up a fresh token, so logging
in elsewhere does not heal one.

Wake surfaces the 401 as an infrastructure notice — not as something an agent said — and marks the
sessions it hit. To recover:

1. Run **`/reauth`**. It parks the marked sessions in place: the stale process stops, the transcript
   is kept.
2. They wake on their own once the login is shown to work: the next turn any other agent gets
   through, or `/login` reporting you signed in. If you are signed out, run `claude auth login` in a
   terminal, then `/login`. `/resume all` still brings them back by hand. No full-fleet kill.

A session that keeps hitting a 401 long enough to be a dead login rather than a blip is auto-parked
to end the retry hang, and wakes the same way. If one fails again after waking, only `/login` (or
`/resume`) wakes it the next time.

## A usage limit

Before one, claude warns, and Wake says which limit and how full it is on the notice row: `! usage limit approaching · weekly 78% used · resets Wed 12am`, or `session 90% used · resets 3:40pm` for the five-hour window. The figure and the reset are claude's; "approaching" is claude's verdict, not a threshold of Wake's. A status past the warning would read `usage limit reached`, though claude has not been seen to send one: a stop itself is the notice below.

A session or weekly usage limit is not a broken login, so Wake neither parks the agent nor asks for
`/reauth`. The notice row keeps `@x: You've hit your session limit · resets … — Wake resumes it at the
reset, or when you sign in to another account` until a turn goes through.

You don't have to send anything. Wake writes `continue` to every agent the limit stopped, once, either
when the reset it named has passed or as soon as you sign in to a different Claude account in any
other terminal (`/login` in another Claude Code session counts). It shows as `↻ resumed after the
usage limit`, not as your words. Claude's config file can name the new account before it can be used, so on a
login Wake first asks `claude auth status` whether it reads. While it says signed out Wake looks up to four times (at once, then after 2, 4
and 8 seconds) and resumes anyway 16 seconds after the fourth. A resume that a process still on the old login answers ("Not logged in", or the
same limit again) is tried after 15 seconds, 1 minute and 5 minutes. Main chat tells every resume as it goes:
`↻ resuming kit after the usage limit…`, then `↻ kit resumed after the usage limit` once the agent's own words arrive;
`↻ kit: the new login isn't ready yet - trying again in 1m` when the login was not usable yet (or `… stopped trying until the
next login or the reset` when no try is left); and `… - and stopped again` when the resumed turn failed another way. When an agent is resumed, answers, and is
stopped by the limit again after another account switch, main chat folds the resumes into one line, `↻ … resumed after the usage limit ×3`; a resume
that fails at once is told by that line (`… stopped again`, `isn't ready yet`) and is not counted. Main chat
narrowed to one agent or team draws only that agent's own. If you message the agent first, the resume waits for that turn, and
if it goes through nothing more is sent; `esc` on the agent cancels the resume. Signing in again to the same account changes nothing — only
a different account, or the reset, lifts the limit.

## The network dropped mid-turn

With the network gone, claude retries a request ten times over about three minutes before it gives
up. While it retries, the agent's working row says so — in its conversation
`⚠ API unreachable · retrying in 38s (attempt 3 of 10 · 1m 12s)`, in main chat
`⚠ API unreachable · retrying 3/10 for 1m 12s`, and `⚠` on its roster row. A retry the API answered
with a status reads `API error 529` instead.

When claude gives up, the notice row keeps `@x: … — Wake resumes it when the connection is back`. You
don't have to send anything: Wake writes `continue` to the agent once, as soon as another agent's turn
goes through or the machine reports a network change, and draws it as
`↻ resumed after the connection came back` (first `↻ resuming … after the connection came back…`), not as your words.

## A key does nothing

Check it is on the list in [chapter 3](03-keyboard.md) — if it is not there, Wake does not bind it,
and the list is enforced by a test rather than maintained by hand.

If it *is* on the list and does nothing, the likely causes are your terminal or a multiplexer:

- **`⌃C` kills Wake instead of parking.** Your terminal is delivering it as a signal. Wake puts the
  terminal in raw mode to prevent that; under tmux or ssh it is worth checking first.
- **`⌃W`, `⌃R`** are claimed by some terminals and shells (delete-word, reverse-search).
- **`⇧⇥`** is the most likely of all to be intercepted.

## `wake status` says there is no daemon, but agents are running

That is the orphan case and `wake status` reports it on purpose: the daemon died — crashed, killed,
or the machine rebooted — and left its children behind.

Starting Wake again will reap them on the way up. Their conversations are on disk regardless.

## Wake is using CPU while nothing is happening

That is a bug, not tuning. Wake is meant to be cheap to leave open next to 15–30 `claude` processes;
anything that costs per frame rather than per change is a design regression. Report it with what was
on screen.

## The spinner and the seconds step slowly in a window I am not looking at

By design. A window whose terminal says it lost focus (a tmux pane you switched away from counts when tmux has `focus-events on`; a window on a second monitor counts when its terminal
reports losing focus) steps the working line's shimmer and spinner, the friend and the counting seconds once a
second instead of twenty times, which is most of what a window with agents working, left in the background, would cost. Messages
are not delayed: a reply, a question or a notice draws when it arrives. A refocus, or a key typed in the
window, brings the fast steps back at once and the elapsed time reads true again; a terminal that never
reports focus is always drawn as in front.

## There is no key legend under the box

By design. The line under the box shows a cue only while a key is armed (`↵ detach` / `⌃O cancel`, `esc clear draft`,
`esc rewind`, `⌃Q park all & quit`); `/wake-help` lists every key and command, read from the build itself.

## Something looks wrong and you want to report it

The useful report is: **what you did, what you saw, what you expected**, your terminal, and
`claude --version`. A screenshot beats prose for anything visual.

`docs/live-testing.md` is the standing list of things only a person at a real terminal can check —
if what you hit is on it, saying so is genuinely useful, because none of that list has been
confirmed by a human yet.

## Recovering a conversation Wake cannot reach

Your conversations are Claude's, not Wake's: `~/.claude/projects/<directory>/<session-id>.jsonl`.
`wake status` prints the first characters of each id. Even if Wake has lost track of a session, the
transcript is a file you can read.
