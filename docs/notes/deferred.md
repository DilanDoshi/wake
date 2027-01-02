# Deferred work

Everything consciously put off, triaged by what it blocks. **Tracked**, and moved here from
`notes/` on 2026-08-09 — see `decisions.md` for why an ignored file turned out to be the wrong
home for work a subagent has to read.

The chronological record lives in `.superpowers/sdd/2026-08-08-wake-core-daemon-dm/progress.md`.
That file is for recovery; this one is for deciding what to do next.

**Rule for this file:** an item leaves only when it is fixed or when someone decides it never
will be, and the decision is written down. Nothing gets quietly dropped.

Last updated: **2026-09-29 — a whole-file audit against `main` at v0.1.7.** Every entry was
checked against the tree, and 113 edits marked entries done, superseded or corrected in place (stale line counts,
renamed symbols, the five-tool manager that now has nine, the restore path "a daemon restores
nothing" removed). Nothing was deleted. Entries it could not verify read-only stay open and say so.
The ranked outstanding-bug list of 2026-08-11 is no longer the first section; its table now marks
which rows closed.

**PR numbers dated before 2026-08-27 name the pre-release history**, which was squashed into
`017dd6c` (Wake 0.1.0). They do not resolve in this repository — `#99` and `#100` here are other
PRs — so follow the branch name or symbol beside them instead.

**Items in this file have now been wrong more often than they have been forgotten**, which is
worth stating because it changes how to read it:

- **I6's prescribed remedy was a guess.** "Add the `parent_tool_use_id` struct field" assumed a
  field that was `null` on all 67 of its corpus occurrences. It got a recording instead, and the
  recording answered five questions and reshaped what Phase 2 needs.
- **Item 2 under "Blocks Phase 1" was already done** and had been sitting here as open.
- **I5 was closed by Task 6 without anyone noticing**, exactly to its own prescription.
- **The `~15 bytes` estimate under Task 11 was wrong** — measurement said 6.
- **I1 was carried three rounds without a ruling**, which is the failure this file exists to
  prevent.

So: before acting on an entry, check it still describes the tree. Four of the last dozen did not —
and the 2026-09-29 audit found over forty entries still reading as open that were already done.

---

## FROM `fix/usage-figures-fit` (#315), 2026-12-25 — what `/usage`'s figures work left out

- **No test draws a Sonnet 5.6 or Opus 5.6 by-model row.** #314 put `claude-sonnet-5-6` and `claude-opus-5-6` in
  `modelDisplay` after #315 was written, so `/usage`'s by-model table draws them by name, but nothing asserts it: the
  owner's 2026-12-22 screenshot showed the unnamed id cut to `claude-sonn…`. Extend
  `TestAModelIsOneRowHoweverItsIDIsSpelled` (`internal/ui/usagemenu_test.go`) with a `claude-sonnet-5-6` spend.
- **Known limits the reviews found and the PR left** (each is in #315's body): the total row's `(N not counted)` clips
  below about 52 columns of pane; `humanTokens` reads `1000.0b` for 999.95 to 999.99 billion; a bare `/usage` on a fleet
  longer than the pane opens at the top by design, and the scroll-to-row centring ignores the aimed listing's height; a
  hyphen-free model id wider than the pane is cut; `—` is two cells wide in East-Asian-ambiguous terminals, as the
  existing dash and ellipsis are.

## FROM `feat/search-conversations`, 2026-12-23 — what `/search` left out

Each is a small change with its seam named; none is owed until the owner asks.

- **Tool input and output.** A kind set in one place (`isProse`): tool input would be the one-line argument (a command, a path), never a result (megabytes
  of stdout). The decode cost of a tool line is the reason it is out.
- **One agent.** `/search @who words`: a target filter in `searchTargets`, one word in the box.
- **A conversation from before a `/clear`, and sessions parked in an earlier run.** The first is no pane's to show; both are `/resume`'s.
- **Newer pages from a landed window.** A reader at the bottom of a landed page is taken to the newest page, whatever lies between; a `FrameHistory` that pages *after* a record would
  close it.
- **Hits on a rewound branch** are found and cannot be opened: the scan does not read the tree (`activeBranchOf` is 740 ms for 50 MB by `server.dispatch`'s own measure: about 19 s for the largest transcript on the owner's machine). Dropping them would
  be a tree pass per file with hits, cached by (file, size, mtime).
- **A landing is one history read of its file** (two passes: the tree, then the page), which is what a reopen and a scroll to the top already cost - slow on a transcript of a gigabyte.
  A read from the hit's byte offset would skip both, and has to know the tree.
- **Subagent and workflow files**, and the manager's relays of `@"session"` text.
- *Closes with:* the owner asking for any of them.

## FROM `feat/fold-long-replies`, 2026-12-23 — what the fold and its switch left out

- **`/groupchat-fold` is not remembered.** It is this window's, set again after a restart. A kept setting needs a file, and
  `friends.json` is the friend's by the owner's 2026-10-27 OK, so a setting kept there or anywhere else is a state file; the owner's word first.
  *Closes with:* a setting in a file the owner names, read where `friendsFor` reads the friend.
- **No split between main chat and team chats.** "On in main chat, off in a team chat" (they are quieter) is one more word on the
  command and one `Room` predicate; nothing asks for it yet. *Closes with:* the owner's ask.
- **The plan card still counts words and keeps `cardPlanLines`** (`collapsed`): it is a decision to approve, not a reply to skim, and
  was not part of the ask. *Closes with:* a report that a plan's pointer reads too short.

## FOLLOW-UP, 2026-12-23 — `/new` has no `--team`, and a channel is not a team chat

`/new` typed in a team chat starts the agent on that team (`decisions.md`, 2026-12-23); the way out is `/new` in main chat,
or `/team leave <team>` after. If an explicit opt-out is wanted: a `--team <name|none>` entry in `newFlagTable`, where the
explicit value replaces the chat's team and `none` starts the agent on none, resolved in the UI so the wire still carries
only the result. It would also work in main chat, and `/new` would then take a flag `wake new` does not (`--team` is
`wake status`'s at the shell). A `main chat / <team>` channel is not a team chat, so `/new` there starts on no team; making a
channel follow the same rule is a separate ruling. And `/new backend` typed in the backend chat names an agent like its team,
which the daemon still does not refuse (the 2026-11-09 entry below): `@backend` keeps reaching the agent, as before.

---

## FROM `feat/session-state-events`, 2026-12-23 — what claude's state frames left out

- **The states claude sends in an API retry, a usage limit, a compaction, a loop wakeup and a stop mid-turn are unobserved**, as are
  whether a `rewind_*` request or the handshake's `mcp_reconnect`/`mcp_toggle` send one; the probe could not provoke them (no connector). A claude that never sends `idle` after one would leave the agent reading working, with no silence timer on
  claude's word to say so. *Closes with:* a recording of each, or the first report of an agent stuck working.
- **A background subagent's tail reads working, so it blocks the rewind picker (`esc esc` interrupts again), a file restore and a fork,
  and `/pause` interrupts it**, which a probe saw stop the subagent and its shell (no `result`, `idle` 50 ms later; not recorded). Right by the
  reading, but a way to lose background work with `/pause`. *Closes with:* the owner's call whether `/pause` should spare an agent whose
  only activity is a background subagent, and a recording of a rewind picker during a tail.
- **`requires_action` with no ask Wake holds** (a dialog request, `initialize`'s `pending_user_dialog_requests`) reads working, not
  blocked: nothing can answer it from here. *Closes with:* a recording of one.
- **A message written during a tail and then cancelled by an interrupt leaves `owed` set**: the interrupt ends the session `idle` with
  no `result`, and `idle` clears nothing, so the agent reads working and then silent while claude is idle. A reachable sequence of the
  class below, not recorded. *Closes with:* a recording of it, and the `cancelled` lifecycle settling it if claude sends one.
- **A stuck probe counter degrades that agent to the old reading without a log line** (`absorbProbe` admits a reply it never matches can
  leave one standing). *Closes with:* a log when a counter is above zero across an `idle`, if it is ever seen.
- **`idle` does not settle a turn Wake thinks it is still owed.** A lost `result` would leave the agent working until the silence
  limit; claude's `idle` could end that early, but it can arrive after Wake wrote the next message. Nothing was seen stuck.

## FROM `fix/login-resume-waits-for-login`, 2026-12-21 — what the login-resume wait left out

- **Why the new login took 15-43 s to read is unobserved.** Either the credential is written after the config file names the account,
  or a running claude holds its keychain read for a while; only the first is a lag the wait removes, and a run in a scratch config
  dir (a file-backed credential, `bugs.md` BUG-83) cannot tell them apart. *Closes with:* the owner's read-only check at his next
  switch - `while :; do date +%T; claude auth status --json | grep loggedIn; sleep 2; done` in a terminal, beside when his agents'
  first `continue` fails - which shows when a fresh process first reads the login against when the running ones do.
- **A conversation draws every `continue` as `resumed`, the moment it is written.** It is the record of a message the model read, and
  the room's lines are the fleet's account of it; the room is told as it goes and the conversation is not. *Closes with:* a
  conversation's own "resuming" row, if the owner asks.
- **A window attached after a resume was written never sees its "resuming" state**: the announce is a broadcast, not replayed, so
  that window's room holds no head for it and draws what comes after as a fresh line or not at all (a not-ready word with no head
  is dropped). The restore reads `resumed` off the transcript. Rare: a window that attaches in the seconds between a write and an
  answer.
- **The room's own sign-in check still runs in the window's environment.** The daemon's look reads the agents'; the room's pin
  (`internal/ui/signin.go`) only shares the command's spelling now (`core.AuthStatusArgs`). *Closes with:* the room asking the
  daemon, which takes a frame.
- **A wait is 30 s**, four looks. A login that takes longer is resumed when the last wait is out and fails, and BUG-64's retries (15 s,
  1 min, 5 min) take it from there, as they did before. **A stop whose input is full** (`blocked`) asks again at every liveness tick
  until it takes the resume, since it keeps no record of the answer: one 50 ms process each, only while the input stays full.
- **A `resuming…` line is left as it is when the agent is parked, quit or its stream has a gap before it answers**, as a `trying
  again in …` line is when no retry arrives; nothing forgets it (the API-retry line does, on a gap). It reads as it was last
  known. *Closes with:* retiring a told line to `resumed` or to nothing on the agent's park or end, which is a guess either way.

## FROM `feat/team-pause`, 2026-12-19 — what `/pause` left out

- **`@all /pause` does not pause the fleet**: it is refused like any name nobody answers to (`/pause @all` too), as `@all
  /park` and `@all /quit` now are (`mentionedTarget`, `decisions.md` 2026-12-20). *Closes with:* the owner asking for a
  fleet-wide pause.
- **A member stopped by a usage limit or an unreachable API is idle, so a pause leaves it**, and the daemon's pending
  `continue` still resumes it later; `⎋` in its own pane cancels that (`dropLimit`). *Closes with:* the owner's call on
  whether a pause should cancel a pending resume.
- **A pause stops the turn and nothing else**, as `⎋` does: a `/loop` still wakes, a background shell and a running
  workflow carry on, and an agent with nothing mid-turn is left as it is.
- **A pause in the instant after a send can miss** (`decisions.md`, 2026-12-19): claude has not taken the message up,
  so the interrupt does nothing to it and the line still says paused. *Closes with:* reading the interrupt receipt's
  `still_queued` and interrupting again, or saying so.
- **No key**: `/pause` is typed. A roster header action is deferred with `/park`'s.

---
## KNOWN GAP, 2026-12-18 - the backlog arithmetic in the daemon's comments is macOS's

`attach.go`, `stop.go`, `lock.go` and `reap.go` explain the shutdown wait with "128 dials, then ECONNREFUSED, 12.8 s at
100 ms". Probed on both systems with a listener that never accepts: macOS refuses the 129th dial with `ECONNREFUSED`;
Linux accepts 4097 (`somaxconn` 4096) and then fails with `EAGAIN`; closing the pending client connections frees no slot
on either. No code keys on the errno (`EnsureRunning` forks on any dial error, `listen()` reads any failed probe dial as
stale), so behaviour is the same and the daemon lock is what protects a live fleet; only the numbers and the errno in
those comments are macOS's. *Closes with:* the comments saying so, if anyone edits them.

## KNOWN GAP, 2026-12-16 — the cursor's copy of an agent on several teams is told apart by the Faint attribute alone, and Terminal.app is unchecked

An agent on several teams is a row in each box; with it selected, the copy the cursor is on wears the lit style and every other
copy the same style plus Faint (`copyStyle`, `internal/ui/roster.go`). Same colour, one attribute: the bytes are `38;5;173` and
`2;38;5;173` at 256 colours and the true-colour pair in true colour (a probe, `windows-audit.md`), so colour depth does not matter.
What matters is whether the terminal renders SGR 2. xterm.js does; Terminal.app is **unverified** (a compatibility table and a bug
report say it does, a Claude Code issue says otherwise and blames Claude Code's renderer). The check is
`printf '\e[2mfaint\e[0m normal\n'` in it. The screen harness now draws every test in true colour, so no test would notice.

- **If a terminal ignores Faint** the cursor's copy and the others read alike there, though every copy is still lit against
  agents that are not selected. `AccentCopy` (`theme.go`, `#b8806c`, the board tile's dimmer border) is a colour that needs no
  SGR 2, and at 256 colours it is index 137 against the accent's 173. It is not a drop-in: `copyStyle` serves an agent with its
  own `/color` hue, which Faint dims whatever it is and a fixed colour does not, so a colour fallback needs a blend toward the
  greys per hue. Not built.
- *Closes with:* the owner running the one-liner in Terminal.app, and a ruling if it fails.

---

## FOLLOW-UP, 2026-12-15 — the no-team group reaches only part of what a team's name does

`none` is the agents with no team, addressed by `@none` and opened by `/chat none` (`decisions.md`, 2026-12-15). It was not
carried further than the ask:

- **`/resume none`, `wake status --team none`, the manager's `send_to_team` and `set_team`** read a real team name and
  know nothing of `none`. The manager's send resolves a team itself, not through `core.Resolve`.
- **`/park @none` and `/quit @none` are refused**, not made to act on every loose agent. If the owner wants them, `aimAt`
  is the one place, and the team's confirm card would need a name for the group.
- **A chat is not marked on the sidebar and joins no ring**, as a team's is not; there is no key for the `no team` chat
  beyond the header's.

## KNOWN GAP, 2026-12-09 — some ask-card key lines are not fitted to the bottom edge, so a narrow pane cuts them with `…`

`cardFrame` hands the key line the room the bottom edge keeps for a label (`titleRoom`, `titledEdge`'s own), and a
question's optional clauses and an ask's `esc` hint drop whole to fit it. `keyLine` still returns some lines nothing
fits, which the edge then cuts with a `…`: the answer-mode line (whole from a card 49 columns wide), the deny reason's
(51), the cut card's (52: `keys return when the whole card is on screen`), the draft-paused one (53), the armed
line, and the `· then ↵` hint appended to a permission's keys (34) and a plan's (36) whatever the room. A card is that
narrow only in a split pane or with the sidebar open on a small window; `minPaneWidth` is 24. Measured on the
2026-12-09 sweep (`TestACardsKeyLineIsNeverCutByItsBottomEdge` starts where a card first draws its line whole, so it
does not see these). *Closes with:* `keyLine` fitting each of them as it fits `esc` (a clause dropped whole), and the
sweep starting at `minPaneWidth`; its own change, as it rewords nothing but moves every narrow card's bottom edge.

## KNOWN GAP, 2026-12-09 — a plan card is one row taller than its body at 20 and 21 columns

At `minBlockWidth` (20) and one column more, glamour pads a plan's markdown past the room `cardFrame` gives it, and the
frame's `Width(edge)` wraps that row, so the card is one row more than its body and two edges. Seen at no width from 22
up (a sweep of 20-60 columns over a permission, a question and a plan), and at 20 on the tree before the right-wall
change (`TestTheWallLeavesEveryCardTheHeightItsBodyHas` was red there), so the wall neither causes nor changes it; it
starts at `minPaneWidth` for this reason. A pane is that narrow only with every split open on a tiny window. *Closes
with:* the plan body laid out within `inner` at the floor (or the floor raised), and that test starting at
`minBlockWidth`.

## FOLLOW-UP, 2026-11-21 — the sidebar's search bar has no key, matches names only, and the caret stays lit

The bar (`sidebarsearch.go`) is focused by a click alone: `⌃F` is the jump box and the owner chose not to give the bar a
key. It matches names, as the jump box does (no team or directory). While it holds the keys the composer still draws its
caret: dimming it needs `composersFocused` called on the bar's focus changes and a `Refocus` to re-arm its blink loop
when the keys return. *Closes with:* the owner asking for any of the three.

## FOLLOW-UP, 2026-11-20 — the jump picker matches an agent's name only

`⌃F` lists what the sidebar lists and matches their names. It does not match a **team** or a **directory** -
typing `payments` finds nobody unless a name says so - and a session parked in an *earlier* run (the park book)
is `/resume`'s, not offered. It is also not read in a `/workflows` or `/wake-help` view, which take every key in
their pane until closed. *Closes with:* the owner asking for the first two, and a `⌃F` read above those views if
the third bites.
**2026-12-23:** what an agent said is `/search`'s (above), not this box's.

## FOLLOW-UP, 2026-11-18 — the room draws one "↻ resumed" line per resume, and an agent can have many

The **room** folds them now (`roomresumefold.go`, `decisions.md` 2026-11-18): a resume of an agent whose run is open
replaces the head line with `↻ <name> resumed after the usage limit ×N`. **Not built: the same in a conversation.** It
draws each `continue` as a line of its own, as the record of what the model read; a fold there would touch its event marks
(`dm.go`'s last-read boundaries), its retention (`dmretention.go`) and its rewind targets, all anchored to events, and one
agent's thread is not the screenful the fleet's room was.

*Revisit if:* the owner asks for it, or a conversation of a heavily limited agent reads as noise.

---

## FOLLOW-UP, 2026-12-26 — descriptions in the menus that are not a session's `/` menu

The owner picked "only affect the menu for skills right now" (`decisions.md`, 2026-12-26). Mocked and left out:

- **The `@` menus' second column**: an agent's state and teams (`working · backend`), `team · 2 live`, `every live agent`,
  `agents on no team`, a machine session's directory moving out of its `(dir)` tag, `@agent-<type>`'s own description (the
  `initialize` reply's `agents` entries carry one, 71 to 2,039 characters, and the scrubber deletes `agents` today).
  Files and paths get none, as in Claude Code.
- **The `/team` and `/resume` argument menus** stay names only.
- **The description column at the longest name** instead of a third of the pane, which is tighter for a short list and never cuts a
  name; the owner's screenshot is a third, so that is what is built.

*Revisit if:* the owner asks for any of them. The layout (`completiondesc.go`) is the menu's own and takes a `texts` map from any
menu that builds one, so a second user is one builder away; the `@` rows would also want an ask for what claude says of an agent type.

---

## FOLLOW-UP, 2026-12-26 — what the corpus scrub does not reach (found, not caused, by the menu's adversarial review)

`scripts/scrub-fixtures.py` and `internal/core/corpus_test.go` read one JSON object per line and decode an initialize
reply's `commands` and its listed dead keys. They do not reach: a pretty-printed frame in a findings note, a frame after
prose on the same line, a BOM-prefixed line, a capitalised envelope, a non-UTF-8 file, or a reply's other keys
(`models[].description`, `available_output_styles`, `output_style`, a future `skills`). A recording made today into a real
`HOME` and pasted whole would keep those. Every recorded reply is reduced to `commands` first; the guard for the rest is
that habit. *Revisit if:* a full reply is ever kept: make the guard an allowlist over the whole reply, as the `commands`
entries now are.

---

## FOLLOW-UP, 2026-11-12 — a click on a completion offer, the wheel over the menu, and bigger steps

The completion menu now walks every offer with ↑↓, ⌃N/⌃P, ⇥ and ↵ (`decisions.md`, 2026-11-12). The mouse does
nothing there, as before: a press on an offer is chrome that takes nothing (`mouse.go`), and the wheel over the
menu scrolls the transcript under it. A possible feature, the owner's call (wake-orch, 2026-11-12):

- **Click-to-accept:** a press on drawn row *i* puts the cursor on `top+i` and accepts it. The window's mapping is
  one line (`completion.top`); the cost is a hit-test over the rows the pane draws and a per-pane origin, and the
  rule for a press that changes focus (refocus only, as a card's does).
- **A wheel for the menu:** notches move the window, held where the wheel left it, as the roster's do - and then the
  cursor may sit outside it, which the roster answers with a rule about keys (`rosterPickHidden`) that the menu
  would need its own of.
- **`⇞⇟` / Home / End in the menu:** a step of one row reaches offer 300 in 300 presses; a bigger step is the
  usual answer (`⇞⇟` page the board and the help view), but narrowing by typing is the one the menu advertises.

*Revisit if:* the owner asks for a click on an offer, or a menu long enough to want a page key.

---

## KNOWN GAP, 2026-11-12 — a search's `+K more - keep typing` never shrinks as one types

`index.left` (names past the 50,000 git bound) is counted into `+K more - keep typing` on every search and never
shrinks as one types; older than the window. (The cut directory listing that sat beside it, never read again, is
closed: BUG-97, a re-read with the typed prefix as the filter.)

---

## KNOWN GAP, 2026-11-12 — a pane with no row for the menu still takes ↵ and ⇥ on it

The window is `menuRoom - 1` rows, at least one: a pane of `menuRoom == 1` (a 6-row split pane, a working agent's at
8) draws the cursor row and loses the key line; at `menuRoom <= 0` (7-row working pane, a tall checklist) nothing is
drawn and `completionUp` stays true, so ↵ and ⇥ accept an offer nobody sees. Also, in answer mode a page the wheel
moved off the box (`page.set` beats the draft in `restingAt`) slides the menu out of the window while its keys stay
live. Older than the window. *Closes with:* `completionUp` declining when no menu row can be drawn, and ↵/⇥ going
`pageHome` first when `boxAway`.

---

## FROM `feat/team-park-quit-resume`, 2026-11-09 — what the team verbs left out

`/park @team`, `/quit @team` and `/resume <team>` shipped (`decisions.md`, 2026-11-09). Left out on purpose:

- **A roster header action**, such as ⌃C on a picked team header parking the team. It reads well beside
  the channels (#194), but ⌃C is a reflex key and ⌃C⌃C is the emergency exit, so a whole team would be
  one reflex away. Today a picked header gets ⌃C's "parks one conversation" advice. Owner's call.
- **`@all /park` and `@all /quit`** are refused, never sent as text (`mentionedTarget`, 2026-12-20). `⌃Q⌃Q` and
  `wake stop` are the fleet-wide forms.
- **A name/team collision** (an agent named like a team) is still not refused by the daemon (the teams
  entry below). Every team verb resolves the name first, as routing does, so a team that shares an
  agent's name cannot be parked or quit by that word while the agent is live. It can be resumed by it
  only while no parked session holds the name.
- **A team park's single confirmation waits for every member it asked for.** A member whose park the
  daemon refuses, or that ends instead, holds that ask's confirmation back; the member's own refusal is
  what shows. The next team park replaces the wait.
- **`/resume <team>` says one `@x has been resumed.` per member**, as `/resume all` does, so the notice
  slot ends on one name. A team-level line would want the wake's own report bookkeeping.
- **The menus offer what the team verbs refuse.** A conversation's `@` menu is Claude Code's own (peers,
  sessions, `@agent-…`), so it offers no team after `/park @` or `/quit @`, though those forms work there.
  The room's `@` menu offers `@all` and parked agents after them; `/park @all` says no such agent, and
  `/park @parked` says it is parked already.

---

## FOLLOW-UP, 2026-11-11 — a name, address, path or figure cut bare can read as another

The one-row cuts were surveyed when the notice row got its "…". Most already cut with one (`detailRow`, `boardRow`,
`field`, `/status`, the groups rows, `render.ToolCall`), wrap instead of cutting (cards, the
question text, titled boxes), or cut a label nobody types (a dispatch's description, a task's subject). One kind
can mislead: rows that cut an **agent's name, a send's address, a path or a figure** with no mark. Those found:

- the roster's `headLine` (`clip`)
- the room's speaker head (`agentSaid`), cross-session head (`crossSaid`) and marker rows (`chat_blocks.go`: the
  taken-back row ends on the name; the finished, ask, cancelled and resumed rows carry it)
- the conversation's cross-session heads (`dm_blocks.go`'s `crossSessionBlock`, `sentBlock`, whose recipient can be
  a `uds:` address)
- the composer's target line
- the workflow save dialog's path row (`workflowsave.go`, through `fitRow`): `.claude/workflows/deploy-s` at 40
  columns
- figures and error text: the compacted line's token counts (`beat.go`, `50.8k → 4.` at 24 columns), a task line's elapsed time
  and a failed workflow's error line (`taskline.go`), the room's workflow ending (`chat_blocks.go`), and the
  strip's counts below the widths `awareness.go` budgets for

A name is how an agent is typed, and a cut one can be another live session's whole name (`fix-login-bug` drawn
`fix-login`); a cut socket path names another socket. `headLine`'s own comment chose the bare cut ("a name stays
recognisable three characters short"), so the call is the owner's: an ellipsis there costs a name one more cell.
A cut figure is a plausible wrong number, the roster's and the strip's own argument for dropping one whole.

For the 80ms a narrowing resize settles, `clipMidDrag` cuts the whole frame to the new width with no mark, the
notice row included; the row is re-cut with its "…" once the resize settles.

The auth panel's title and warn rows are still cut at the panel's width, though both surfaces that draw it wrap
them (`! Could not read authenticatio` in a 30-column room); the cut mangles a word, never a command.

---

## PRODUCT CALL NOT TAKEN, 2026-11-07 — a turn a peer's message started is resumed after a limit too

The owner reported that agents which were idle when he hit the limit were woken by Wake's resume. The
transcripts showed none of them was idle at the limit. Between 22:36:50 and 22:37:16 PST on 2026-11-06,
orchestrators sent a new rule by `SendMessage` to 31 agents across two fleets, ten of them idle for over a
day. That started a turn on each, and those turns took the account over its limit within 26 s. The login at
22:37:58 resumed exactly those 31, as designed (`decisions.md`, 2026-10-17).

**The narrower option:** resume only a turn the operator or Wake started, and leave one a peer's message
started stopped. Wake can tell which: the turn's first user line is replayed on stdout, and core already
recognises the cross-session envelope (`core.KindCrossSession`). The cost is that the peer's message waits
unanswered until that agent's next turn. Its words are in the agent's context, but nobody acts on them, and
on 2026-11-06 that would have skipped 29 of the 31.

**Not taken:** the owner's go on BUG-64 (2026-11-07, via wake-orch) asked for no change here, so today's rule
stands: the turn the limit cut is continued, whoever started it.

**A known gap beside it, older than BUG-64's retries:** a turn a peer's message starts is one Wake did not
send, so it owes nothing (`agent.owed` is set by Wake's own sends and their lifecycle), and until its first
tool `limited` reads the agent as ready. A resume due in that window - a login's, a reset's, now a retry's -
is written into the running turn, which claude reads at its next tool boundary or as the next turn. Rare,
since the window is the seconds before the turn's first tool or failure, and the retries only add moments
to it. *Closes with:* a replayed cross-session line marking the agent busy until its turn ends.

*Revisit if:* the owner asks for peer-started turns to wait, or a stray `continue` is seen mid-turn.

---

## ~~FOLLOW-UP, 2026-11-05 — four daemon sentences still name a bare verb~~ CLOSED 2026-11-07 (`fix/daemon-lines-name-the-fleet`)

`fix/park-line-names-the-fleet` made every way-back line `cmd/wake` and `internal/ui` print name the fleet
(`ui.FleetCommand`): a bare `wake` starts a new fleet, and a bare `wake status`, `wake stop`, `wake attach`
or `wake fork` reaches the unnamed one. Four sentences the daemon writes still name the bare verb, and on a
named fleet each points at the unnamed one:

- `daemon/mayspawn.go`'s `capRefusal`: "`wake stop` ends the fleet". Typed in a shell, it ends the unnamed fleet,
  and a stop cannot be undone. This is the one that matters.
- `daemon/spawn.go`'s fork refusal for an orphaned parent: "check `wake status`".
- `daemon/import.go`'s refusals: "`wake attach %s`" and "`wake fork %s`".
- `daemon/names.go`'s taken name: "`wake attach %s` opens it", which `wake new <name> --fleet dev` relays.

They were left out because they are the daemon's, not the way out (wake-orch's scope ruling).

*Closes with:* the daemon naming its fleet in those four (`fleetNameOf(root, s.fleetSocket())`, the
report's own), held by a test per sentence.

**Closed 2026-11-07.** The renderer moved to `rpc.FleetCommand`, so the daemon spells a command as cmd/wake
and the UI do. `server.fleetName` (the report's own `fleetNameOf(root, s.fleetSocket())`) names the fleet in
import's `heldRefusal` and `explainHeldSource` (removed by BUG-121), and in a taken name (`nameHeld`, worded by `claimName` at
spawn, fork and import). A name a parked session holds now points at `/resume`, not `wake attach`, which
refuses a parked session. **The cap refusal names no command at all**: its "or `wake stop` ends the fleet"
was dropped (wake-orch's ruling). A fleet at its cap wants room for one more agent, and an irreversible end
is the wrong remedy to put a keystroke away. The room's one-row notice could also cut the flagged command
down to a bare `wake stop`. What it keeps is ⌃C, `/resume` and the `--max-agents` hint.
`daemon/fleetlines_unix_test.go` holds each against a named fleet, a renamed one, the unnamed one and a
socket set by hand, and holds the cap refusal to no stop at either door. The orphaned-parent fork arm is not
reachable: only `FleetOnDisk` reports `StateOrphaned`, and `forkSource` reads `s.fleet()`. So it now names no
command instead of gaining a fleet. The narrow gaps that sat here are the entry below.

---

## FOLLOW-UP, 2026-11-05 — narrow way-back gaps

All narrow; the first two were left by `fix/park-line-names-the-fleet` (split from the entry above when it
closed):
- **A daemon from before 2026-10-24 reports no fleet name.** `cmd/wake` falls back to the socket for ⌃Q's and
  ⌃O's lines and for ⌃C⌃C. But the UI's ⌃Q notice row and its failed-reattach advice read only the report, so
  under such a daemon they say a bare `wake`. The stale-daemon notice already tells the operator to reopen the
  fleet on this build.
- **A socket set by hand directly in `~/.wake`** (`WAKE_SOCKET=~/.wake/test.sock`) reads as the unnamed fleet
  (`fleetNameOf`), so its hints say `--fleet default`, the daemon's refusals included. This is not new, and it
  is not destructive. In the shell holding that `$WAKE_SOCKET`, `--fleet default` is refused, where the bare verb
  reached the right daemon. In any other shell it reaches the unnamed fleet, as the bare verb did. Such a socket
  already shares the unnamed fleet's files.
- **`wake import`'s listing ends "`wake import <id>` adopts one."**, bare (`cmd/wake/import.go`'s
  `importUsage`). The listing dials no fleet, so it has no name to give; an operator on a named fleet who types
  the hint as printed imports into the unnamed one. Not destructive. Left out of the daemon-lines fix
  (wake-orch, 2026-11-07).

Deferred #16 ("parking 1 agents", the notice row's bare `%d agents`) stays as it was. The notice now names
the fleet, but it still counts with `%d`.

---

## KNOWN GAP, 2026-11-10 — under a relative `HOME`, an agent's `~/.claude` may not be the daemon's

BUG-70 made Wake's own state absolute under a relative `HOME` (`HOME=h`, a literal `~`), through
`core.HomeDir`. Four things were still read relative:
- ~~`ProjectsDir`, `claudeConfigDir` and `core.ConfigFile`, against the working directory of the process that
  reads them: the daemon's, or the CLI's for `wake import`'s listing;~~ **closed 2026-12-29 (BUG-95):** all three
  resolve through `core.HomeDir` (`core.ClaudeConfigDir`, `ConfigFile`); a relative `$CLAUDE_CONFIG_DIR` is still
  used as given, since how claude resolves one is as unrecorded as how it reads a relative `HOME`;
- termsetup's `$HOME/.config`, which `wake setup-terminal` writes.

So under `HOME=h`:
- `/workflows`' personal path is drawn as `h/.claude/workflows`. Before, `shortPath` drew it `~/…`, which
  happened to work between two relative paths.
- `/mcp`'s sign-in hint reads `cd ~/x && …`, which a shell with another `HOME` expands elsewhere.
- Any process in another directory reads another `~/.wake`, as any relative `HOME` would.

Every agent inherits the same relative `HOME` but runs in its own directory. If claude resolves `~/.claude`
against that directory, an agent spawned elsewhere writes its transcripts and config under
`<its cwd>/h/.claude`, where the daemon's history, discovery and usage-limit watch do not look. How claude reads
a relative `HOME` is claude's behaviour, and nothing records it. Out of scope for BUG-70 (wake-orch,
2026-11-10).

*Closes with:* a recording of claude under a relative `HOME`, then either an absolute `HOME` for the whole
process tree (set once in `cmd/wake`) or these paths resolved through `core.HomeDir`.

---

## ~~FOLLOW-UP, 2026-11-07 — a cut notice row ends with nothing to say it was cut~~ CLOSED 2026-11-11 (`fix/cut-notice-ends-in-an-ellipsis`)

`noticeLine` (`internal/ui/appview.go`) draws a notice on one row with lipgloss's `MaxWidth`, which cuts at
the pane's width and adds no ellipsis. A row cut inside a command reads as a shorter command: the adversarial
review of `fix/daemon-lines-name-the-fleet` measured the cap refusal's old "`wake stop --fleet dev`" ending at
"`wake stop" on a 116-117 column pane. That sentence no longer names a command (wake-orch's ruling), so no
row ends on a destructive verb today, but any long notice still loses its tail without a mark.

*Closes with:* a cut notice row ending in "…", measured by the same width, with a test at the cut.

**Closed by `noticeRow`** (`appview.go`): the row's words are cut by `ansi.Truncate` to `noticeWidth` with the
DM's `ellipsis`, then coloured, so the "…" is the row's last cell inside the style. The timed, lingering and
pinned notices all draw through it, and `noticeLinger` measures the same cut row: "drawn cells" is after the
cut, the "…" one of them. The two other one-row cuts that could read as a shorter command or a whole list went
with it: the rewind menu's "⚠ … also runs in this directory" (`rewindmenu.go`) now ends in "…", and the auth
panel's `claude auth login` hint (`authpanel.go`) is no longer cut at all, since the room and the conversation both
wrap the panel and a cut threw away a command they would have shown whole. Tests: `noticerow_test.go`,
`TestANarrowPanelKeepsItsWholeCommand`, `TestANarrowPaneMarksItsCutSharedDirectoryWarning`. The rows that still
cut a name bare are the entry above.

---

## KNOWN GAP, 2026-10-30 — the site's friends clip shows the half-block sprites, not the pictures

The landing site's `/friends` clip (`demo/tapes/32-friends.tape`, on the home and features pages since
wake-landing#7) shows Skip, Ollie, Bo and Puff as the half-block sprites
(`WAKE_FRIEND_ART=blocks`). Those are static, chunky, and not what cmux, Ghostty or Kitty draw. VHS's
xterm.js has no Kitty graphics, so a VHS take cannot show the sharp, animating pictures.

The owner judged it not worth re-recording on its own (2026-10-30): **fix it the next time the site's
clips are re-recorded.** The two routes:

- **A real screen capture** of the take in cmux or Ghostty. This needs macOS Screen Recording granted
  to the terminal. It was refused to agent sessions on 2026-10-27, so it needs the owner. It's the
  honest route, because the frames are the real binary.
- **The rebuilt clip PRs #199 and #202 used:** a pty harness running the real binary with
  `TERM=xterm-ghostty`, its frames composited with the exact PNGs Wake transmits. The kit lived in
  `/tmp/wake-mascot/rebuild` and `compose.py`; it is volatile, so rebuild it from those PRs' bodies.
  It must be labelled as rebuilt on the site, because the site says every frame is the real binary.

Keep the stand-in's scripted 47% on any clip that shows the bar. A real account's figure must never
reach a public page.

*Closes with:* the friends clip showing the pictures, the next time the site is re-recorded.

---

## KNOWN GAP, 2026-10-24 — a table inside a list item or a quote never draws as records

`feat/narrow-tables` draws a table too narrow for its pane as records
(`internal/render/tables.go`), but only one at the document's top level, the
place agents put tables. A table nested in a list item or a block quote keeps
glamour's grid at every width, and below its natural width that grid can still
cut a header (`What it do…`) or a cell. So does every table of a reply that
defines a reference link (`[r]: https://…`): a table drawn alone would lose the
definition, so the whole reply is left to glamour, as before. Records there would need the
placeholder row's indent or the quote's `│ ` laid on every record row, and each
record rendered at the width that container leaves.
`TestATableInAFenceAListOrAQuoteIsLeftToGlamour` pins the current behaviour.

*Closes with:* that splice, once a nested table is seen in a real reply; for
references, the reply's definitions carried into each table's renders.

## FOLLOW-UP, 2026-10-24 — `wake rename`, a CLI verb for `/wake-name`

`/wake-name` renames a running fleet from inside Wake (`internal/daemon/fleetrename.go`); there is no shell
verb for it. The orchestrator's ruling on the PR: not in the first cut, because the ask was "from inside
wake" and every agent carries `WAKE_SOCKET`, so `wake rename <name>` would hand any agent a one-word way to
rename the operator's fleet out from under them. A stopped fleet cannot be renamed at all today - nothing
holds its paths, so it would be a plain directory rename under its lock, with no link.

*Closes with:* an owner ruling on whether an agent may do it, then about 40 lines on `socketFleet.act`'s
pattern for a running fleet (refusing when none is listening rather than forking a daemon), and the
stopped-fleet case if wanted. See `decisions.md`, 2026-10-24.

## KNOWN GAP, 2026-10-24 — what the session-usage bar does not show

The bar under the roster (`internal/ui/usagebar.go`, `decisions.md` 2026-10-24) draws the five-hour window
off `rate_limit_event`. Consciously left out:

- **The weekly window on the bar.** The owner's pick. `/usage` shows it (2026-12-19).
- **A reading before any agent's first API response.** A fresh room has none, so it draws no bar until one, or until
  `/usage` is opened, whose safe-mode one-shot fills it (2026-12-19).
- **The per-window `status`** 2.1.310 puts in each `unifiedWindows` entry. Unrecorded; the verdict comes from
  the top-level status while `rateLimitType` names the window, so a five-hour warning arriving while the
  week's is the top-level one draws uncoloured.
- **Usage outside Wake.** The figure is as of the fleet's last API response; the operator's own `claude`, or
  another machine on the account, moves it with no event, and an idle fleet hears nothing.
- **The status at the limit itself** is unrecorded; anything past `allowed_warning` draws as the limit, and the strip's
  warning line says `usage limit reached` for it (2026-12-22).
- **A switch to an account whose window resets at the same instant** with less used keeps the higher figure
  until the new one passes it or the window resets: a lower figure for the same reset is read as a reading
  that arrived late (`daemon/usage.go`'s `older`).
- **Out-of-order readings across a reset are told apart by this machine's clock.** Two agents' responses
  straddling the reset by less than the clock's skew, landing out of order, let the old window back in; it
  has passed, so it arrives lapsed and draws as the reset. The stream names no account to do better (Codex).

*Closes with:* each item on its own; none blocks the bar.

## KNOWN GAP, 2026-11-19 — an Esc and the next mouse report can reach Bubble Tea in one read

**Found by review** on `feat/sidebar-click-and-drag`. When Bubble Tea's reader is busy for a frame, an Esc and the next
mouse report (a drag sends them continuously) can both be queued in the pipe, and `alignedPipe.Read` hands them over
whole: `\x1b\x1b[<32;61;6M` decodes as alt+esc and the runes `[<32;61;6M`, which land in the draft. An agent drag drops
that report after the esc that ended it (`strayReport`); **an Esc during a text-selection drag, or any other
moment reports are arriving, still types it.**

A split at the pipe does not work: Bubble Tea's reader (cancelreader's kqueue wait) calls `Read` only when the
descriptor is readable, so a remainder held in `alignedPipe` is never read until more input arrives, and a held
release report would be swallowed - the stuck drag this was meant to avoid. Writing the remainder back into the pipe
from the reader's own goroutine can block on a full pipe (the small-pipe wheel flood). So the fix is a timer or a
change in Bubble Tea, and the doctrine is no timer.

*Closes with:* a decision on a short inter-byte hold in the pump (`chunker.step`'s own comment names the same trade
for a lone trailing ESC), or the report-shaped runes dropped after any alt+esc, not only a drag's.

## KNOWN GAP, 2026-10-10 — `/status` does not name claude's own version

Wake's `/status` (`internal/ui/statuscmd.go`) shows Wake's build and a differing daemon's, but not
the claude version the session runs. `init` carries it, and decoding it is routine in
`protocol.go`, but carrying it to a client is a new `rpc.SessionStatus` field, which trips three
reflective guards (ui `WithStatus` fold, mcp `agentAuthored`, mcp `notInTheStatusReport`).

*Closes with:* its own small change when somebody needs it, with the three guards' verdicts.

## KNOWN GAP, 2026-10-10 — `wake new --model default` puts an unrecorded `--model default` on the argv

**Found by reading** while `feat/manager-spawn-model-effort` taught `spawn_agent` to read
`"default"` as no model. `core.ValidModel` admits any non-empty name, so `wake new --model default`
(and `/new --model default`) passes `--model default` to claude. `core.ModelAliases` carries the
word only because the bare `/model` reply lists it, and that is a `/model` command word. Nothing
records what `--model default` does at startup.

*Closes with:* a recording of `--model default` in a sterile `HOME`. If claude refuses it or reads it
as something other than the operator's configuration, `spawnflags.go` reads it as absent the way
`internal/mcp/spawnopts.go` does. Not bundled into the manager's PR, which never sends it.

## ~~KNOWN GAP, 2026-09-30 — `$CLAUDE_CONFIG_DIR` moves claude's transcripts and Wake does not follow~~ CLOSED 2026-12-29 (`fix/claude-config-dir`, BUG-95)

**Found by reading, not watched go wrong** (hence here rather than `bugs.md`), while
`fix/workflow-view-gaps` taught the workflow save to honour the variable. `daemon.ProjectsDir()` is
`WAKE_PROJECTS` else `~/.claude/projects`, full stop; claude keeps its projects under
`$CLAUDE_CONFIG_DIR` when that is set, so a daemon started with it reads a tree claude never writes.
Everything keyed on `ProjectsDir` misses: `History` (a woken DM opens empty), `discover` (the
`/resume` picker's disk half and `verifiedDir`), `WorkflowRuns` (the `/workflows` view's records),
and — **the sharp one** — `parkedStatuses`, which drops any park-book record whose transcript
`transcriptPath` cannot find as "nothing to bring back", so **a ⌃Q'd fleet under
`$CLAUDE_CONFIG_DIR` is unresumable on the next `wake`**.

*Closes with:* its own small PR — `ProjectsDir` as `claudeConfigDir()`'s `projects` (the helper
`fix/workflow-view-gaps` adds in `internal/daemon/workflowsave.go`), keeping the `WAKE_PROJECTS` test
override — with tests for history, discovery and the park book under the variable. Not bundled into
the workflow PR because it changes discovery and history, which carry guards of their own
(`fable wake`'s ruling, 2026-09-30).

**Closed** as written: `core.ClaudeConfigDir` is the one owner of the directory (it replaced the daemon's
`claudeConfigDir`), `ProjectsDir` is `WAKE_PROJECTS` else its `projects`, and Claude Code's docs
state the premise (session history lives under `$CLAUDE_CONFIG_DIR/projects`). `bugs.md` BUG-95.

---

## KNOWN GAP, 2026-12-29 — a window and its daemon each read their own `$CLAUDE_CONFIG_DIR`

Found by reading, in BUG-95's code review. `wake import`, `/adopt` and the listings the window runs itself
(`cmd/wake/adopt.go`, `import.go`: `daemon.Discoverable`, `DiscoverStream`), and the listing of a fleet with no daemon
(`FleetOnDisk`'s parked rows), read the variable in the **window's** process. Everything that confirms a pick, opens a history or wakes a parked session runs in the **daemon**, which
inherited the environment of the first `wake` that started it (`EnsureRunning`), and so do its agents. Set the
variable for one `wake` against a fleet whose daemon started without it and the list shows `$CLAUDE_CONFIG_DIR/projects`
while a pick reads `~/.claude/projects`: "there is no transcript for session …". Before BUG-95 both sides read
`~/.claude`, so the case was consistent. Nobody has watched it happen; the usual setup (the variable in the shell's
profile) is consistent. The same window-versus-daemon split is recorded for the sign-in check.

*Closes with:* the window asking the daemon for its listing (a frame), or the daemon reporting the directory it reads
on `rpc.Status` so a window can say when its own differs.

**And a variable switched on while sessions exist under `~/.claude/projects`** hides them from `/resume`, import and the
parked roster; a reopen (`reopen.go`) finds no transcript for each marked record, spends its mark and tells the window
`has no saved conversation to resume`, which unsetting the variable does not take back. Claude cannot resume those ids from
the new directory either, so the report is the truth of that moment; it just costs the mark.

**Also left spelling `~/.claude`:** the build-tagged test helpers (`internal/core/drift_test.go`'s `driftRoot`,
`livewire_test.go`'s `liveTranscriptPath`, `cmd/wake/livegate_unix_test.go`'s transcript lookup and `forgetSession`,
which clears `~/.claude/session-env`) and `scripts/measure-discovery.py`. They are the `drift` and `live` lanes (not
gates, and `live` spends money), unrun here; with the variable set they read, and `forgetSession` cleans, the wrong
tree. *Closes with:* `core.ClaudeConfigDir` in each, checked with `go vet -tags drift` and `-tags live`.

## KNOWN GAPS, 2026-09-24 — dynamic workflows: what `feat/workflow-sidebar` shipped without

The workflow sidebar row, the `/workflows` view, stop and save shipped after a final review wave
(`docs/superpowers/specs/2026-09-24-workflows-design.md`; the build ledger is gitignored, so what it
triaged as deferred is recorded here rather than lost with it). Each item was checked against the
tree when this entry was written; check again before acting on one.

**Deferred features, owner's triage.**
- ~~**`@who /workflows` from the room** (M6).~~ **CLOSED on `fix/workflow-view-gaps`:** a
  `roomTargetCommands` entry, and `openWorkflows` takes one `@who` (`namedTarget`, now /quit's and
  /mcp's too); the view's title names whose runs it draws. `@thea /work⇥` still does not complete —
  behind a lone `@thea ` the menu offers only thea's own commands, as for `/col` today.
- ~~**The view's text cannot be selected or copied** (M7).~~ **CLOSED on `fix/workflow-view-gaps`:** a
  press anchors the frame-wide screen selection before `workflowPress` moves the cursor, so a drag
  copies, a click still only moves the cursor, and multi-click selects a word or row.
- **The room's list has no way to jump between agents' groups** (M12) — a long fleet list is walked a
  row at a time.

**Known imprecision, accepted.**
- **"Newest first" is approximate:** `agentRuns` puts an agent's live rows before its disk-only rows
  whatever their start times; sorting by `Started` once a record supplies it would make it exact.
- **An out-of-order transcript reply is not self-correcting.** The daemon serves each
  `FrameWorkflowAgent` on its own goroutine, so a reply to an earlier ask can land after a later one's;
  the agent level then shows the older read until the next snapshot moves the agent. A correlator on
  the frame, or per-agent serialisation daemon-side, would close it.
- **Unverifiable: the harness may write the final `Done` snapshot before it flushes the agent's
  sidechain file**, so the last re-read can miss the last tool call. Needs a recording, not code.
- **The agent level's layout is not re-laid on a fleet report or a `KindSessionReset`** — only on a view
  key, a reply, a task frame and a resize — so a change arriving by those paths is laid out per frame
  (correct, not cached) until the next hook.
- **A `DM` covered by the view still counts as drawn**, so a DM-sent turn's prose is neither promoted
  to the room nor visible, and no last-read boundary is taken while the view is up.
- **The view captures `⇧←→`** like every key, so moving between panes while it is focused needs esc
  or a click; the resume picker is the precedent, but it was never weighed for a pane-scoped view.
- **Expanded Activity shows a receipt rather than the result's start** for a call whose result is a
  receipt, and checklist ops (`TaskCreate`/`TaskUpdate`) get headlines where a DM draws none.
- **The room's workflow ending line clips twice:** `taskLine` is cut to the width and then the speaker
  prefix is added and cut again (`chat_blocks.go`'s `KindSystem` case), and a failed run's error line
  under it is unattributed in the room.
- **The save dialog:** `↵` closes it silently if the run left the list underneath; an invalid name is
  refused in the notice slot rather than in the dialog; a `FrameWorkflowSaved` with no payload is
  dropped silently; ~~the personal-scope path hint ignores `$CLAUDE_CONFIG_DIR`~~ (closed on
  `fix/workflow-view-gaps`: the daemon names its own directory on the runs reply); a one-row body hides
  the dialog's cue.
- **`⌃C` in the save dialog closes the dialog alone** (the ruling: parking would end the run being
  saved). A second `⌃C` straight after is the kill switch's `⌃C⌃C` emergency exit, not a park — to park
  from there, press anything else first. The kill switch is deliberately untouched.
- **With `/board` drawn over an open view, a pasted image path** still reaches `droppedImage` before
  the view, closing the board and landing a chip in the composer the view hides; without the board the
  view takes the paste first.
- **A save needs hard links:** `publish` links the synced temp file into place so no-overwrite stays
  atomic, and a filesystem without them refuses the save rather than falling back.

**Small code debts.**
- ~~`stopWorkflow`'s `!ok` branch is unreachable; `FrameStopRun` with an empty task id refuses with a
  trailing space; `saveWorkflowFrame`'s own unknown-session refusal.~~ **CLOSED on
  `fix/workflow-view-gaps`:** folded into `armedKey`; "a workflow stop needs a task id"; the save goes
  through `withAgent` (nothing made the split deliberate).
- ~~`modelFamilies` restates `core.ModelAliases`; the agent level could be its own file.~~ **CLOSED on
  `fix/workflow-view-gaps`:** `workflowModel` reads `core.ModelAliases`; the agent level is
  `workflowagent.go`.
- The airlock is full: `vocabulary.go` 800, `protocol.go` 798, `wire.go` 797, `encode.go` 792 (now
  742/798/798/798, 2026-09-29; *"never by a fifth airlock file"* below is SUPERSEDED — the owner's
  2026-09-27 ruling added `localreply.go` as the fifth, `bf77dce`, PR #131). The next
  decoded field pays for its line by moving Claude-free code out (`rawjson.go`'s precedent), never by a
  fifth airlock file.
- Tests: the e2e fake's frames omit `last_tool_name`/`uuid`; the sidechain transcript fixture is
  hand-built rather than recording-derived. (~~`emitTaskEnded`'s top-level `status`; the open-key ask
  tests covering only `⌃D`/`/workflows`; the wheel over the armed view untested~~ — closed on
  `fix/workflow-view-gaps`.)
- Demo (`demo/`): `pick_turn` falls through to prose matching for an unadvertised `/<name>`, and
  `workflow_spec` rescans the scenarios on every call.

*Blocks:* nothing shipped. *Closes with:* each item on its own; none is a prerequisite of another.

## KNOWN GAP, 2026-09-15 — a DM reply can miss room-promotion during the 80ms resize settle — FIXED (`fix/room-gaps`, 2026-09-29)

**FIXED:** `drawnConversations` now reads `drawnRegions()` (`geometry.go`) — the layout the pending
geometry commits on the next settle — rather than the committed one. The intersection sketched below is
wrong in one case: with the DM focused, a wide→narrow resize past the takeover keeps the *DM* (the
window follows the focused column), so the intersection would promote into a room nobody can see.
Pending is right in both directions, and `App.wants` inherits it. Pinned by `roomsettle_test.go`.

**Shipped:** `feat/promote-dm-reply-on-leave` promotes a DM-sent turn's prose into the room once its
DM stops being drawn (the operator has left it), so someone watching the group chat does not miss a
reply to a DM they walked away from. `internal/ui/observe.go` decides this with
`drawnConversations()`, the same "is this pane on screen" predicate `App.wants` uses.

**Deferred:** `drawnConversations()` reads the *committed* layout (`a.layout`), the width `View` draws
at — which lags the terminal's real width through the 80ms resize settle (`geometry.go`: a width
change applies height only and defers the re-wrap, drawing the old wrap clipped to the new size). So
during a wide→narrow resize that crosses the 120-column takeover, a completed assistant block landing
in that window reads the DM as still drawn and is held out of the room, even though the terminal has
already clipped the DM off screen. It is **not** a regression — the pre-feature code never promoted at
all — and nothing is lost: the block is in the DM, and the roster's unread badge still fires. It is
the new feature failing to fire for ~80ms.

The clean fix is neither cheap nor proportionate. The actually-visible set during a settle is
`old-layout ∩ pending-clip` — `View` renders columns at the *old* layout and the terminal clips to the
*new* width, so neither the committed layout nor the pending width is correct on its own, and in
opposite resize directions each is wrong the other way. `App.wants` (preview accumulation,
`partial.go`) already lives with exactly this settle-window imprecision, so the feature inherits an
accepted tradeoff of the debounce design rather than introducing a new class of bug. Codex flagged it
in the branch's adversarial review (2026-09-15); recorded here as a decision rather than fixed.

## KNOWN GAP, 2026-09-17 — a lone ⎋ segmented onto its own read can still de-frame a mouse report, remote-only

**Shipped:** `fix/scroll-wheel-injects-text` stops a fast scroll from typing `[<64;48;56M`-shaped
runes into the composer. The kill-switch input pump (`cmd/wake/killswitch.go`) forwards the tty to
Bubble Tea through a bounded queue and drops a whole read-chunk when that queue is full (a Bubble Tea
that has fallen behind). A scroll floods the tty with SGR mouse reports; a dropped chunk that ended
mid-report split it, and Bubble Tea decoded the orphaned `<`, digits, `;` and `M` as typed runes.
`alignedCut`/`chunker` now forward only escape-sequence-aligned chunks, so every chunk the pump
enqueues (and every chunk a drop discards) begins and ends on a report boundary and a gap cannot
split one — across full *and* short reads, so a report split over an SSH/tmux byte stream reassembles
before a drop can see half of it.

**Deferred:** one residual survives, and it is the lone trailing ESC. Its own read has no lookahead —
a real ⎋ keypress and the first byte of a mouse report whose ESC was segmented onto its own read are
the same one byte — so `chunker.step` forwards a lone ESC at once on a short read to keep ⎋ instant.
If a remote byte stream splits a report *exactly* after its ESC **and** a queue drop then lands on
that one-byte chunk, the tail `[<…M` can still reach Bubble Tea as runes. It is **impossible locally**
(a terminal writes a report's bytes at once, so one `VMIN=1` read gets `\x1b[<…` whole), needs a
triple coincidence remotely (segmentation after byte 0 + backpressure + the drop landing on the ESC),
and is roughly what Bubble Tea does reading the tty directly — it de-frames a report whose ESC is read
alone too. `TestALoneEscGoesNowOnAShortReadAndWaitsOnAFullOne` pins the ⎋-wins-latency behaviour that
is the reason the residual exists.

*Blocks:* nothing observed — remote-only. The reported (local) bug was **not** fully closed then:
Bubble Tea's own 256-byte read of the pipe cut reports too, since aligned chunks run together in the
pipe, and a sideways-wheel flood typed `[<67;217;52M` (2026-10-02). `alignedPipe` now aligns that read
(`TestAWheelFloodReachesBubbleTeaAsMouseNeverAsKeys`), holding a lone ESC that ends a filled read only
while the pipe has more queued, so ⎋ is never stranded there
(`TestAnEscapeBehindAFloodIsNeverHeldForInputThatIsNotComing`); `forward` writes only aligned pieces a
pipe publishes whole (`pipeAtomic`), so the pipe's end is always a boundary. *Closes with:*
a bounded inter-byte timeout that holds a lone ESC a few ms and flushes it as a keypress on the
deadline or reassembles if the tail arrives first — deliberately not taken, because it puts a timer
and a second goroutine into the pump whose whole doctrine (its own header) is to stay trivial and
never block, and ⎋ interrupts a runaway agent so its latency wins. Owner's call, 2026-09-17.

## KNOWN GAP, 2026-08-31 — the "scroll to bottom" clamp is computed three times, by hand, in three files

**Shipped:** `fix/dm-scroll-follow-banner` adds a follow banner (`internal/ui/followbanner.go`) so a
DM reader who has drifted off the newest line - a single stray wheel tick is enough, and it happens
silently, with the streamed preview and working line still updating unconditionally underneath - gets
told so and a one-click way back, instead of a transcript that looks frozen with no explanation. It
does not add a chrome row: the banner overlays the transcript's own last rendered line, computed
fresh every draw from `transcript.followLine()`.

**Deferred:** `min(max(t.scroll, t.first()), t.bottom())` - "where does the visible window actually
start" - is now written by hand in three places: `transcript.view()` (the render), `followLine()`
(this change), and `mouse.go`'s `pointIn` (click-to-line resolution, pre-existing). All three
independently agree today - proven by `followbanner_test.go` and by tracing `pointIn`'s clamp against
a fresh `transcriptRows` measurement across the empty, exactly-fits, scrolled and prefix-present
cases - but nothing stops a future change to `view()`'s windowing from silently un-syncing the other
two, since none of them shares the other's code path.

A click's own version of the same problem is worse than a copy-paste risk: `pointIn` resolves a
screen row against the DM's *stored* transcript height, which `transcriptRows`'s own comment already
documents as stale whenever chrome moves without a geometry change (a streaming preview, the working
line) - exactly the case this change's banner exists for. The banner's own click handling sidesteps
it by deciding the hit at press time from the same freshly measured height `transcriptRows` uses
(`selection.bannerHit`, set in `startSelection`), rather than re-deriving a line to compare against at
release. `pointIn` itself was not touched: doing so reaches every existing tool/run click and
`extendSelection`'s own accepted imprecision ("the edge is a row or two out for the rest of a drag"),
which is a larger, riskier change than this fix's scope, not a smaller one.

*Blocks:* nothing observed - the divergence needs a scroll position in the narrow band between the
stale and the true "bottom", which a single stray tick (the common case) does not reach. *Closes
with:* factoring the clamp into one unstyled `transcript` method the other two call, and auditing
whether `pointIn` should read a freshly measured height the way `startSelection`'s own gate already
does.

## ~~KNOWN GAP, 2026-08-29 — only **bullet** list continuations are hang-indented (ordered and task lists are not)~~ CLOSED 2026-09-30 (`fix/render-list-hang-cache`)

**Closed by the reflow the entry below names.** `reflowProse` now hangs every item itself: a group
whose first row opens with a marker (`• `, `N. `, `[ ] `/`[✓] ` — `itemMarker`) wraps the text after
the marker at the budget less the marker's width and lays its continuations under the text, so the
hang costs no row its width. `hangIndentLists`/`hangIndent` are deleted; the shift they applied after
glamour's wrap also spent glamour's far margin (a bullet continuation 55 cells wide in a 54-cell
layout at width 56), which the tightened width sweep now forbids. Two things the rendered bytes alone
could not say, settled at their source: an enumerator or task box is real only when glamour drew it
for a list item, which the style marks with `itemTag` (an empty SGR, stripped after reflow), because
`1\.`, a literal `[ ] ` and a ten-digit number render the same bytes as a real marker; and a row
mid-group splits it only for an item of the group's own list (`startsItem`), because a wrap that
opens `2. Then` is prose, or a bullet's text. Inside an item, the row glamour leads with a styled
span's empty escapes is merged back into the item — a code block in an item sits deeper, and any
other block is a blank row away — so bold, code and links at a wrap no longer drop the hang the old
shift gave them — a heading nested in an item, drawn under it the same way, is refused by `headingTag`.
`sealRows` closes a style a wrap broke a row inside (the reflow's, or `fitToWidth`'s hard wrap of a
row glamour could not break, which `main` already did), so no row ends styled beside a divider. `rejoin.go` steps past the same markers so a copy rejoins the hang. The original entry is kept below.


**Shipped:** `fix/markdown-list-hanging-indent` hang-indents a wrapped **bullet** item's
continuation lines under the item text (`internal/render/markdown.go`, `hangIndentLists`), matching
Claude Code. glamour v1.0.0 dropped them back to the list margin (under the bullet). The pass is a
post-glamour line transform that runs **before** `fitToWidth` — for an ordinary continuation the
shift only spends the trailing padding glamour already left, but an unbreakable token (a long URL,
identifier, CJK) glamour could not wrap overruns width when shifted, so `fitToWidth` runs last and is
the width authority that re-wraps it. Single-level and nested `•` bullets are done; fenced code,
tables, blockquotes and paragraphs-after-a-list are provably untouched, and a `•`-looking line inside
a code block is told from a real marker by its colour escape (each with a guard test in
`listindent_test.go`, including an unbreakable-token width sweep and the code-bullet case an
adversarial review caught).

**Deferred:** ordered lists (`1.`/`2.`/`N.`) and task/checkbox items (`[ ] …`). Ordered: glamour
wraps an enumeration's continuation text a cell or two **wider** than the enumerator is (its
ordered-continuation budget is not the hang budget), so shifting those lines right by the marker width
overruns `width` at *every* width when the text fills glamour's budget. A correct fix needs a real
reflow of the item text at the hang indent (rejoining glamour's already-wrapped, already-styled
fragments and re-wrapping them) — the ANSI-reflow that `internal/render/markdown.go`'s `reflowProse`
now does for paragraphs and bullets, so the machinery exists; hanging an enumerator on top of it is
the remaining work and out of scope for a surgical change. Task items:
glamour's `Task` style draws `[ ] text` with no bullet, so `bulletMarker` never fires. Both are left
at glamour's margin, unchanged — pinned by `TestOrderedListContinuationIsLeftAtGlamoursMargin` and
`TestTaskListContinuationIsLeftAtGlamoursMargin`.

*Blocks:* nothing — ordered and task continuations render exactly as before. *Closes with:* a
per-item hang-indent reflow that is width-safe for enumerators, or a glamour release that
hang-indents lists itself.

## OWNER REQUEST, 2026-08-29 — a "done" state in the roster, so finished agents are tellable at a glance — DONE (`fix/room-gaps`, 2026-09-29)

**DONE as a client-side annotation, never a state** (the lean below). `turnDone` (`dmbeat.go`) is the
one predicate — idle, a *witnessed* turn's `doneAt`, no running subagent, no live loop — and the DM's
done line (`showsDone`, plus its preview gate), the roster/board glyph `✔` (`rowGlyph`) and the strip's
`✔ N done` (taken out of the idle count) all read it; `Fleet.done(id)` wraps it for the board.
`stateGlyph`, `stateLabel` and `attentionRank` do not know it, so no totality guard moved. Not `✻`:
that is a heartbeat frame. **Two limits, left for the owner:** a client that attaches after a turn ended
shows `○`, not `✔` (`doneAt` is witnessed-only, the done line's own rule); and an agent whose own
`TaskCreate` checklist still has open items is still marked done — a checklist is the agent's
bookkeeping and is routinely left open after a turn, so gating on it would break roster == done line.

**Asked for in this version.** A "done" indicator in the right sidebar (the roster) so the operator
scanning a fleet can see which agents have **finished the requested task**, distinct from ones still
working or merely between turns.

**The hard part is that "done" is not a thing Claude Code's wire says.** Wake's states are derived in
`internal/daemon/agent.go`'s `stateLocked` — `idle`, `working`, `blocked`, `silent`, `ended`,
`parked`, `orphaned` — drawn by `roster.go`'s `stateGlyph` (`● ◐ ○ ◌ · ! ▪`, a bijection with the
`rpc` states, test-guarded) and counted by `awareness.go`'s `stateLabel`. **`idle` already means
"turn finished, nothing owed"** (`!a.owed`), but that is *not* "done with the task": an agent goes
idle between turns of a long job exactly as it does when genuinely finished, and no `result`/turn-end
frame distinguishes the two. So "done" cannot be read off a turn ending — the naive version would just
relabel `idle`, which is wrong the moment a task takes more than one turn.

**The one real "done" signal already in the tree is the task checklist.** `TaskCreate`/`TaskUpdate`
items going all-`completed` is the agent's *own* declaration that its self-tracked plan is finished —
a semantic signal, per-agent, already decoded (`internal/ui/checklist.go`; `status` is
`pending|in_progress|completed`). An "all items completed" derivation (which `checklist.go` does not
expose yet) is the strongest driver for a done glyph. Caveat: not every agent keeps a checklist (the task
tools are model-gated: a default Sonnet, Opus or Haiku 5.x agent has none, `decisions.md` 2026-11-20), so it is
a signal *when present*, not a universal one.

**Candidate approaches (none decided):**
- **Derive "done" client-side from the checklist** — all items `completed` → a "done" annotation on the
  roster row (and an `N done` segment in the awareness strip). Lightest: no new `rpc.State`, so it does
  not ripple through the state machine or the totality guards (`parkStates`, `forkParentStates`, …)
  that derive their domain from `stateLocked`.
- **A real `done` daemon state** — "more real," but a new state is a build failure until every guard
  and both glyph/label maps rule on it; and it still needs a *source* of truth, which lands back on the
  checklist (or a turn-end, which is the ambiguous signal above). Probably not worth the ripple for a
  display judgment.
- **Operator-marked done** — a manual toggle the operator flips once they have reviewed an agent's
  output. Unambiguous and cheap, but manual; best as a complement, not the primary signal.

**Design decision to make first:** is "done" a **lifecycle state** (heavy: touches `stateLocked`, the
glyph bijection, the awareness counts, and the fork/park/rename totality guards) or a **client-side
roster annotation** derived from the checklist (light: no wire change)? Lean annotation — "done" is a
display judgment over signals Wake already has, not a new thing an agent's process *is*.

*Related:* the awareness strip's `N need you` (the same at-a-glance surface, other end of the
lifecycle), the notification-ping entry (being *told* when an agent needs you or finishes), and the
attention ranking. *Blocks:* nothing broken; a legibility improvement for the fleet operator.

## CI MEMORY, 2026-08-29 — `make ci` OOMs on the fleet machine because unfunded Actions makes all gating local

**Seen while merging PRs #10–#17 into `main` on a machine also running a ~12-agent fleet.** `make ci`
was run four times; the pattern, not any one run, is the finding:
- Runs 1–2: the full `go test ./... -race` step passed **every package** (with the fleet up), and the
  *non-race* step failed once each on a different `cmd/wake` pty test —
  `TestTheWholeLifecycleComposesFromAKeyboard`, then `TestRoomNarrowsToAtNameOnScreen`. Each passed
  **3/3 in isolation**: starvation flakes, not regressions.
- Runs 3–4: the `-race` step itself was **`signal: killed`** on four heavy packages at once
  (`cmd/wake`, `core`, `daemon`, `ui`) — first at ~137s, then at ~46s as killed runs leaked orphaned
  `*.test` children that piled onto the next attempt.
- A serial **`go test ./... -race -p 1`** (then non-race `-p 1`) passed clean end to end — `race=0
  norace=0`, no flakes, no OOM. So the code is fine; the failures were purely **memory/CPU contention**.

**Root cause, and it starts upstream of the Makefile.** GitHub Actions is out of funds (`CLAUDE.md`:
"`make ci` on this machine is the only gate there is"), so there is **no remote CI** — every gate run
is a human or agent typing `make ci` **locally**, on the same box as the working fleet. Onto that land
three amplifiers: (a) `make test` runs `go test ./... -race` with the race detector (~5–10× memory)
across **all packages in parallel** (`-p` defaults to `GOMAXPROCS`); (b) the live fleet holds standing
RAM; (c) **multiple concurrent `make ci`/`make cover` runs** from parallel worktrees/agents — three
overlapping `go test -race` invocations were observed at once during this session. Past a threshold
macOS kills the test processes, and SIGKILL bypasses the harness's own reapers, leaking children that
make the next run worse.

**Mitigations, for as long as CI has to share the machine (smallest first):**
1. **Bound test parallelism in the `Makefile`.** A configurable `-p` with a memory-safe default
   (`TEST_P ?= 4`; `go test ./... -race -p $(TEST_P)`). Caps concurrent heavy packages, changes no
   test. **Must update `internal/core/citarget_test.go` in the same change** — it pins `make ci` to the
   workflow.
2. **Serialize just the heavy packages.** Run the fast ones parallel but `cmd/wake` + `internal/daemon`
   (pty/process-heavy) at `-p 1`, optionally with `-parallel N` to cap `t.Parallel()` inside them.
3. **A machine-wide single-run lock.** Wrap `make ci`/`make test` in an `flock` so parallel
   worktrees/agents queue instead of dogpiling — this is the fix for the "three overlapping runs"
   amplifier.
4. **Orphan reaping.** A `make clean-test-procs` (sweep `TMPDIR/go-build*/*.test` and `waket*`
   children) before/after the suite, so a SIGKILL'd run cannot degrade the next.

**#5 is the real fix, and it is what this entry defers: move the `-race` suite off the fleet machine.**
Not serialization — *relocation*. Either fund GitHub Actions again, or stand up **one self-hosted
runner on a separate box** (a spare laptop/mini-PC/VM; the runner dials out to GitHub and needs no
inbound access; free apart from the hardware — with the usual public-repo caveat that untrusted PR
code should be fenced to own-branch runs). With the memory-heavy suite on other hardware, #1–#4 become
mostly unnecessary. **Deferred because there is no budget to fund Actions right now** (owner,
2026-08-29); the mitigations are the interim answer, and #1+#3 are the recommended first cut when
someone picks this up.

*Related:* the `flaky-lifecycle-test` note (the lifecycle flake is one instance of the contention this
entry names). *Blocks:* nothing in the product — but it makes the project's **only gate** (`make ci`
exit 0) unreliable on a loaded machine, which is why it is written down rather than left as folklore.

## ~~KNOWN GAP, 2026-08-28 — `MultiEdit` carries no diff, so it does not get the show-edits-by-default treatment~~ CLOSED 2026-09-30 — nothing can deliver one

**Closed without building, on evidence that no `MultiEdit` can arrive.** A guard's domain is what
can arrive, and in the verified range nothing offers the tool: no `init` in `testdata/stream/`
(133 of them, across ten versions from 2.1.226 to 2.1.283) lists `MultiEdit` among its tools, the
installed claude is 2.1.285, and not one transcript under the owner's `~/.claude/projects` holds a
`MultiEdit` call. A decode and a per-hunk draw for it would be code for a tool no session offers.
**The one residual:** a pre-2.x transcript read back through history, `/resume` or import still
decodes its `MultiEdit` calls, and they draw as any tool without a diff does — folded into
`1 tool use · 1 multiedit`, with nothing behind the fold. If a later Claude Code offers the tool
again, a recording earns the decode this entry describes. The original entry is kept below.


`feat/dm-diff-rendering` made an `Edit`/`Update` draw its diff whole in the DM pane rather than fold
into a `1 tool use · 1 edit` rollup (see `decisions.md`, 2026-08-28). It keys on `core.ToolDiff`,
which `core.toolDiff` builds from a **top-level** `old_string`/`new_string`. `MultiEdit` carries
neither at the top level — its hunks are nested in an `edits` array — so its `Diff` is nil, it stays
folded, and none of the feature reaches it: no diff, no confirmation suppression. This is pre-existing
(the diff change did not touch `toolDiff`), but `MultiEdit` is the common multi-hunk tool and Claude
Code does render its diff, so it is worth closing.

**The work** is representing several hunks as a diff. A `MultiEdit` applies its edits sequentially to
one file, so the honest rendering is one diff block **per hunk** (each `edits[i].old_string` →
`edits[i].new_string`) under one `⏺ MultiEdit(path)` header, not a single `ToolDiff{Old,New}` — which
means `core` growing a `[]ToolDiff` (or the airlock unwrapping the array) and `toolblocks.go` drawing
each. Bounded by `render.MaxDiffLines` across all hunks, the way one edit already is. No recording is
needed — the input shape is the documented `MultiEdit` schema — but a fixture would earn the decode.

---

## OWNER REQUEST, 2026-08-28 — an answered question should resolve in place in the room: yellow → purple, with the answer under a `⎿` — DONE (`fix/room-gaps`, 2026-09-29)

**DONE:** a settle now resolves the ask's own `⚠ ‹agent› has a question` line in place
(`cardroom.go`'s `resolveAsk`, re-rendered through `roomexpand.go`'s `relaid`, which `toggleLine`
shares, so a scrolled reader keeps their place): answered is `● ‹agent› · question answered` in
`AnsweredStyle` (LastRead's effortUltra purple — never its surface, the last-read rule is a DM's) with
one `question → answer` row per question under a `⎿`, drawn by `render.ToolResult` collapsed; a refusal
is the same line muted with no body. An ask line evicted past retention gets the record appended
instead. Open questions below: **multiple questions** is one row each; **permissions/plans** still post
nothing; **persistence** stays live-only. Not closed: a question answered in *another* window leaves
this window's line yellow (only the operator's own settle points author the record; the
`AskUserQuestion` tool_result would be the wire-side source).

**Partially shipped (`fix/room-question-answered-notice`, PR #40, 2026-08-31).** The "yellow → gone"
failure below is fixed: a settled question now leaves one line in the group chat — `● ‹agent› ·
question answered` (green, `ToolOkStyle`) or `● ‹agent› · question cancelled` (muted) — authored above
the airlock (`internal/ui/cardroom.go`, `core.NoticeQuestionAnswered`/`Cancelled`), attributed to the
agent, closer to the `● Subagent "…" finished` a dispatch leaves than to the live card. **Still
deferred is the *presentation* this entry asks for:** no purple headline, no answer text, no `⎿` body.
Two of the "Open questions" below are settled by the ship — **Scope** is `ShapeQuestion` only (a
permission or plan posts no distinct room line), and **Persistence** is a live-only marker (a
`KindSystem` event, not re-derived off disk).

**Asked for in this version.** When an agent's question is answered, the yellow `● ‹agent› › has a
question` line the room pins should not simply vanish — it should **turn purple** and **show the
answer beneath it**, drawn with the small `⎿` ("L") continuation line, the answer indented and
slightly darker grey, exactly the way a tool-use result renders in a DM pane.

**What exists today, and why the current transition is "yellow → gone."** *(Stale, 2026-09-29: the
room pins no card any more — `App.cardOf` refuses `id == ""`, so an ask draws only in its own
conversation; the room instead gets a yellow `⚠ ‹agent› has a question` record line, `chat_blocks.go`'s
`KindPermissionRequest` case. The paragraph below describes the older pin.)* While an agent is blocked
the room pins a compact card above the composer: `internal/ui/cards_blocks.go`'s `View` draws
`cardLead + speaker(by) + markerSep + card.headline()` — headline `cardHasQuestion` = "has a
question" — through `titledBox(..., warnStyle, HintStyle)`, so the yellow is `theme.go`'s `Warn`
(`#ffc107`), and `chat.go`'s `SetSize` is where "a card is pinned above the room whenever an agent is
blocked" is accounted for. **That pin is a live card, not a record**: `Cards.Reconcile` rebuilds the
open set from every fleet report and drops what is absent, so the moment the ask is answered the card
leaves the report and the pin disappears with it, leaving nothing behind. So "recolour the pin" is the
wrong mental model — there is no pin left to recolour once it is answered.

**Which means the answered state is a *record*, and belongs in the room transcript, not the pin.** The
resolution is a thing that happened; it should be a line in `Room`'s `said`/transcript (drawn once,
persists, scrolls with the conversation), styled to read as resolved — the purple headline plus the
answer as a `⎿` body. The building blocks are all present:
- **The `⎿` / indented / dim-grey body already exists and is shared.** `internal/render/tool.go` has
  `resultBullet = "  ⎿  "` and `ToolResult` (the folded, dimmed body under a tool call), which is
  precisely the DM look the request points at (`internal/ui/toolblocks.go` draws it). Reuse it for the
  answer body rather than inventing a second indented style — `render/tool.go` owns that layout and
  takes its palette from the caller.
- **A purple already lives in the theme.** `theme.go` carries `violet` (`#e879f9`) and Claude's
  effortUltra purple; the recoloured headline should take one of those, not a new colour — `theme.go`
  is the one place a colour is written down (`palette_test.go` guards it).
- **The answer text is in hand.** For an `AskUserQuestion` the chosen answer is a label (`Card.answers`
  in `cardanswer.go`; on the wire it rides in `updatedInput.answers`), short and room-appropriate; a
  free-text `Other…` answer is just as short.

**The tension worth stating.** This puts answered-question content into the room, which brushes the
"an ask belongs to its agent's conversation, and the room draws none" ruling and the room-noise
concern behind the 2026-08-26 triage request. The defense is that a **one-line resolved marker** (a
purple `● iris answered › <answer>` with a single `⎿` body) is a *record of something that happened*,
not the live question card that ruling rejected for interleaving thirty agents and showing `+N more
waiting` — it is closer to the `● Subagent "…" finished` line a dispatch already leaves. Keep it to
one line plus the answer; do not let it grow back into the card.

**Open questions:**
- **Scope.** `ShapeQuestion` only (the request's framing), or also permission allow/deny and plan
  approve/deny? Those "answers" are verbs, not chosen labels — a different shape, probably out of a
  first cut.
- **Persistence.** Does the resolved line survive a park and a room re-derivation off disk
  (`roomhistory.go`)? Both the question (`tool_use`) and its answer (`tool_result` /
  `updatedInput.answers`) are in claude's transcript, so in principle it can be re-derived — but a
  live-only marker is far cheaper and may be enough.
- **Multiple questions in one `AskUserQuestion`.** One `⎿` per answer, or a single summarised line?
- **Relationship to the room-HIL brainstorm below.** If answering from the room ever lands, this is its
  natural completion — the room both takes the answer and then shows it resolved in place.

*Related:* the room-HIL brainstorm and the notification-ping entry below. *Blocks:* nothing broken;
this is a legibility improvement so the room shows a question was resolved instead of silently dropping
the pin.

## BRAINSTORM (owner request), 2026-08-28 — answering an agent's question from inside the room, without becoming a multiplexer

**Asked for in this version — as a brainstorm, not a defined build.** Explore how to handle question
HIL (human-in-the-loop) *from the main room*, so the operator does not have to leave the room and open
a pane every time an agent blocks on a question. The stated constraint is the whole point: reduce the
pane round-trips **without** turning the room into a thing you operate panes from — which is the
project's named failure mode ("the group chat is the product; the panes are substrate," and "not a
terminal emulator or multiplexer").

**Why this is a brainstorm and not a ticket: the obvious version was already built and deliberately
reversed.** `CLAUDE.md`'s "an ask belongs to its agent's conversation, and the room draws none" ruling
is exactly this ground. The room *used to* draw the oldest ask whose agent had no pane on screen;
`Cards.For` now returns nothing for `id == ""`. The owner reversed it for two reasons any new design
has to solve rather than re-hit:
1. **One card's worth of rows.** A fleet with several agents blocked at once — the case this build
   exists for — saw one of them and `+N more waiting`. The room cannot become a queue of full cards.
2. **Stripped of context.** The room interleaves thirty agents, so a question arrived without the turn
   that raised it, which is most of what makes a question answerable safely. Answering blind is worse
   than walking to the pane.
So "put the card back in the room" is the rejected design; the brainstorm is what is *different* from
that.

**Threads already in the tree to pull on (candidate directions, none decided):**
- **Lean on the `@name` room-focus filter.** A lone `@name` already narrows the room to one agent's
  thread (`internal/ui/roomfocus.go`, `Room.focus`/`WithFocus`, `retarget`). Narrowed, the room is
  *one agent, one thread* — which defuses both objections above at once (no interleave, no queue). So
  the first thing to explore is: when the room is narrowed to `@iris` and iris is blocked, draw iris's
  ask **there**, reusing the existing focus mechanism rather than reintroducing the "oldest ask, no
  pane" rule that was removed. This keeps the invariant honest — the ask still belongs to a single
  resolved conversation, the room is just the surface it borrows.
- **Answer through the composer, not a card.** The room's composer already routes by `@name`, and the
  question path already has a free-text answer mode (`internal/ui/cardanswer.go`, the `Other…` row).
  Worth exploring whether a reply addressed to a blocked agent while a question is outstanding can map
  to its answer without ever drawing a full card — e.g. a digit or a short line, routed like any other
  room message.
- **Preview-to-decide, jump-to-answer.** A middle path: the room shows just enough of the ask to
  decide *whether* to jump (not enough to answer blind), and the jump stays one cheap key (`⌃X`
  already walks to the next blocked agent). This keeps "an ask belongs to its conversation" fully
  intact and only lowers the cost of the round-trip rather than removing it.
- **A triage surface that is neither the room nor a pane.** `/board` is the precedent — an overview
  you look at, not panes you operate. A blocked-agents triage view could be the place several
  simultaneous asks are dispatched from, keeping the room itself clean.

**Invariants any answer must not break (the brainstorm's fences):**
- **`AskUserQuestion` needs a real answer, never a bare allow.** The answer rides in
  `updatedInput.answers`; a bare allow tells the model "the user did not answer" on a turn that still
  ends `success` (`CLAUDE.md` traps). Any room quick-answer must produce the payload, and must degrade
  to "open the pane" for the multi-question / complex-options case the wizard (`cardsteps.go`) exists
  for.
- **The room stays a view, not a mode**, and grows no arbitrary panes — the line that separates this
  from a multiplexer.
- **Cheap to leave open** — whatever is drawn is edge-triggered, not per-frame.

**Open questions for the brainstorm:**
- Scope: only `AskUserQuestion`, or also permission asks and plan approvals? They are different shapes
  (permission is allow/deny; a question carries a payload), and mixing them in one room affordance may
  be what makes it feel like a control panel.
- Should room HIL be *gated to the narrowed (`@name`) room* on purpose, so the "one agent, one thread"
  precondition is structural rather than hoped for?
- Multiple blocked agents at once: cycle with `⌃X`, a small queue, or push everyone to the triage
  view — without the `+N more waiting` failure that sank the first attempt?
- How much of the raising turn has to travel with the ask for answering-from-the-room to be safe
  rather than blind?

*Related:* the notification-ping entry below (being *told* to look is the other half of not having to
watch), the `@name` room view filter, and the 2026-08-26 "triage pass before the room" request (both
are about keeping the room legible at fleet scale). *Blocks:* nothing broken — this is an
ergonomics-at-scale design question, explicitly to be brainstormed before any build.

## OWNER REQUEST, 2026-08-28 — `⇧↵` for a newline in the composer — Option 1 shipped 2026-08-29

**Asked for in this version.** Shift+Enter to insert a newline in the draft — the reflex an operator
brings from Claude Code and most chat UIs.

**Option 1 below is now built: `wake setup-terminal` and `internal/termsetup`.** It detects the host
terminal from the environment (`TERM_PROGRAM` first, then Kitty/Alacritty/WezTerm's own variables),
shows the exact line it would add, and — for Ghostty, Kitty and Alacritty only — appends it after a
confirmation (`--yes` skips the prompt, `--undo` removes exactly what was added, both idempotent and
backed up before the first write). iTerm2, VS Code, WezTerm and Terminal.app get precise manual steps
instead: those are structured formats (a plist, JSONC, Lua) this package refuses to parse and rewrite,
on the same "never corrupt what it cannot safely round-trip" ruling the append-only three are held to.
A one-time notice on first opening the room offers the fix through `internal/notice` — no new chrome,
no key, gated on `$XDG_CONFIG_HOME/wake/terminal-setup-prompted` so it fires once ever per machine.
Getting the snippets right needed real verification, not the naive reading: Alacritty's TOML and VS
Code's JSON have no `\x` escape at all, only `\u`, which is the exact bug recorded against Claude
Code's own `/terminal-setup` for Alacritty (upstream issues #14793, #19288, #24714, #25411) — this
build's own knowledge base is tested against that failure by name so it cannot regress into it.

**It already works — exactly when it works in Claude Code, and by the same mechanism — but not on a
bare terminal.** Newline in the composer is `⌥↵` / `⌃J` (`internal/ui/composer.go`, `InsertNewline`
→ `key.WithKeys("alt+enter", "ctrl+j")`). `⇧↵` is deliberately **not** in that list, because it
cannot be: `keyprobe_test.go` has the chord producing **no `KeyMsg` at all** under either keyboard
protocol bubbletea v1.3.10 speaks (Kitty CSI-u and xterm `modifyOtherKeys`), and a terminal with no
protocol sends `⇧↵` as the byte for `↵` — which `App.key` claims for **send** before the composer
ever sees it. Claude Code does not bind `⇧↵` either: its `/terminal-setup` configures the *terminal*
to emit `ESC CR` for the chord, which bubbletea names `alt+enter` — the sequence Wake already binds.
So an operator who has run Claude Code's `/terminal-setup` (or bound Shift+Enter → `\x1b\r`
themselves) already has `⇧↵` working in Wake, and `⌃J` is the fallback that needs no configuration at
all. `docs/live-testing.md` documents this as the one key that needs the operator's own setup.

**So the deferred piece was never "bind `⇧↵`" — that is a dead end that fails silently** (it produces
no message, so a binding for it can never fire, and `keyprobe_test.go` is the guard that says so).
What was actually unbuilt was one of two things:

1. **A Wake-owned terminal-setup helper**, the equivalent of Claude Code's `/terminal-setup`, that
   writes the iTerm2 / VSCode / Ghostty keymap so `⇧↵` emits `ESC CR` without the operator having to
   have run Claude Code's first. **Built 2026-08-29** as `wake setup-terminal` / `internal/termsetup` —
   see the paragraph above. It edits the operator's terminal config, which is a side effect on the
   machine Wake otherwise never has; the mitigation is the same one every other file-writing path in
   this project takes — append-only, idempotent, backed up, and refused outright for any format this
   package cannot safely round-trip — rather than not building it.
2. **A bubbletea version that decodes the chord natively.** The v2 line speaks the Kitty keyboard
   protocol and, on a terminal that has it enabled (Ghostty, Kitty, WezTerm), could deliver `⇧↵` as a
   distinct `KeyMsg` — at which point Wake binds it directly: no terminal setup, no `ESC CR`
   round-trip. **Still open.** `keyprobe_test.go` is exactly the guard that would flip on such an
   upgrade and tell the next person the chord is now reachable; until it does, the finding it holds
   stands, and it would make `wake setup-terminal` unnecessary for the terminals it reaches rather than
   wrong — the two are not in tension.

*Blocks:* nothing. `⌃J` is the universal fallback and `⇧↵` now works either through Claude Code's own
`/terminal-setup` (as before) or through Wake's own, with no dependency on the operator having run the
other one first.

## OWNER REQUEST, 2026-08-28 — a ping other platforms can pick up when an agent needs the operator — BUILT 2026-12-23 as `/ping`, shipped 2026-12-27 (`decisions.md`)

**`/ping` built the "likely right layer" below, with one change: Wake does read the window's focus** (the 2026-11-18 report it already had), so a ping fires only while
the window is blurred, instead of leaving that to the host. Open here still: a ping that names what was asked (content crossing the boundary), a setting that is kept
(a machine file like `friends.json` needs the owner's OK).

**Asked for in this version.** A notification/ping — something cmux, tmux, iTerm2 or any host terminal
already knows how to surface — emitted when an agent needs the operator: it asked a question, hit a
permission it cannot answer itself, or otherwise blocked with `N need you`. The operator running a
30-agent fleet is not staring at the awareness strip, and the whole point is to be told when to look.

**What exists today is on-screen only, and it is load-bearing because nothing on the wire times out.**
A blocked agent is announced three ways, all *inside* Wake's own window: the roster row, the awareness
strip's `N need you` (`internal/ui/awareness.go`, `stateLabel`), and `⌃X` walking to the next blocked
one. The room deliberately draws **no card** for an agent blocked with its conversation closed —
`CLAUDE.md`'s "an ask belongs to its agent's conversation, and the room draws none" ruling — so those
three tells *are* it. And they matter more than decoration: nothing on the permission wire times out
(the corpus records one ask blocked **342 seconds with zero bytes out**), so an operator who has
tabbed away, detached with `⌃O`, or moved focus to another cmux pane has no signal at all that a
session is waiting. That detached/unfocused case is exactly what this request is about and exactly the
one the current tells cannot reach.

**The likely right layer is a signal, not a notification daemon** — which is also what keeps it inside
the non-negotiables. "Not a terminal emulator or multiplexer" means Wake should not grow its own
notify subsystem or learn which pane is focused; the host already owns that policy. The standard
vocabulary a TUI has here is the terminal's own activity/bell protocol: a plain `BEL` (which cmux and
tmux already treat as pane activity), or OSC 9 / OSC 777 for a desktop notification carrying a short
message on the terminals that honour it (iTerm2, kitty, WezTerm). Wake emits the *signal on the
transition into "needs you"*; cmux / the terminal decides whether to raise it and — crucially —
suppresses it for the focused pane, which is the one thing Wake cannot cheaply know and the host
trivially can. That division is the same "that's the host terminal's job" argument the non-negotiables
already make.

**It fits "cheap to leave open" only if it is strictly edge-triggered.** The emit hangs off the
*transition* an agent makes into a blocked/needs-you state — the same derivation `attention.go` and
`awareness.go` already compute — never a poll and never work per frame. Two hazards to design against,
both from fleet scale:
1. **A bell storm.** Fifteen agents crossing into blocked at once must not be fifteen bells. The unit
   is probably the fleet crossing `0 → ≥1 need you` (one ping), or a per-agent ping under a rate
   limit — not one per transition.
2. **Where the bytes go.** Bubble Tea draws through the one `*os.File` writer (`cmd/wake/output.go`);
   an OSC/BEL has to reach the tty without corrupting the alt-screen frame or being swallowed by the
   renderer. This wants the same care the clipboard's layered write already takes, and is the part
   most likely to be fiddly.

**Open questions:**
- **Which signal, and configurable?** `BEL` is the most portable (cmux/tmux activity) but carries no
  text; OSC 9/777 carries "iris needs you" but only some terminals honour it. Likely: bell by
  default, a richer notification where detected, and an off switch for operators whose terminal
  already bells noisily.
- **Which states ping?** Only "blocked / needs an answer" (question + permission), or also "turn
  finished, your move" — the latter is far noisier at fleet scale and probably out.
- **Content crossing a boundary.** A desktop notification leaves Wake's window; naming the agent
  ("iris") is fine, but anything richer (the question text itself) is content crossing to an external
  surface and should be opt-in at most.
- **Suppress when attached-and-focused?** Delegating that to the host (emit the bell, let the host's
  own unfocused-only policy decide) is cleaner than Wake reading CSI focus events, and keeps Wake out
  of the focus-tracking business entirely.

*Blocks:* nothing broken; this is an enhancement for the detached / not-watching operator, the one
case the awareness strip and roster tells structurally cannot cover.

## 2026-08-26 — record what ⎋ and `[d]` do to an `AskUserQuestion`, the spike §9 named

`fix/interrupt-question-stale-card` shipped ⎋-on-a-question as a **deny** (it was a no-op interrupt
that left the card stuck forever — see `decisions.md`, *"⎋ on a question is a deny"*). Both the
premise and the remedy lean on `[binary]` readings `question-findings.md` §9 explicitly leaves
unrecorded, so the fix is a UI-correctness change on unproven ground until the spike §9 calls "the
obvious next" is recorded:

1. **Interrupt a session with an `AskUserQuestion` outstanding.** Confirm the CLI does *not* emit a
   `control_cancel_request` / turn-end for it the way it does for a permission
   (`interrupt-permission-findings.md`) — i.e. that the interrupt genuinely leaves the question
   stuck, which is the whole reason ⎋ had to become a deny.
2. **Deny an `AskUserQuestion`.** Confirm an explicit `behavior:"deny"` control-response actually
   unblocks claude (not "cancel + deny skipped", `tengu_auq_park_preserved_at_shutdown`) and that
   the model does **not** immediately re-ask — a re-ask would turn ⎋ into a new card rather than an
   exit.

Both are cheap (one `AskUserQuestion` turn each, real `HOME`, scrub) and would either retire the two
residual risks in the ruling or send someone back to the daemon. Until then ⎋ adds no *new*
unrecorded dependency beyond the one `[d]` already carried, which is why it shipped.

## OWNER REQUEST, 2026-08-26 — a triage pass before the room, so not every agent utterance becomes a broadcast

**Asked for in this version.** A lightweight agent (haiku-class, cheap and fast) — or some other
filtering strategy — that decides whether a given message belongs in the main group chat, rather
than every eligible message landing there.

**What decides room membership today is mechanical, not judged.** Per `docs/notes/decisions.md`'s
room-history rules, whether a turn is public is answered structurally: a broadcast in is a broadcast
out — "a turn you typed comes back only when two transcripts prove it was a broadcast," and live,
`App.observe` keeps a DM-sent turn out of the room through `Fleet.inDM`. Nothing about the *content*
of what an agent says decides whether the room hears it; the room hears everything from a
conversation whose initiating turn was public. §1's premise ("agents stay quiet unless blocked or
have something to report") is a design intent, not an enforced filter — nothing in `internal/core` or
`internal/ui` currently judges an outgoing message for room-worthiness.

**The tension worth flagging before building this.** `attention.go` is a non-negotiable pure
function — "events in, ranked state out. No processes, no I/O" — precisely so the hardest logic in
the app stays testable without spawning anything. A live haiku call per candidate room message is the
opposite of that: I/O, latency, nondeterminism, and a per-message cost multiplied by fleet size. If
this is built, it likely wants to sit beside `router.go` rather than inside `attention.go`, and a
cheaper first cut — a rule-based/heuristic filter (message length, presence of a question, tool
result vs. prose, `permission_denials`, etc.) — should be considered and ruled out explicitly before
reaching for a model call, the way the profile detour was ruled out for budgets below.

**Open questions:** what "another strategy" means if not a model call (heuristics? a client-side
toggle per agent, akin to team tags?); whether the judgment happens per-event or per-turn; whether a
suppressed message is still visible from the DM view (so nothing is silently lost) or truly gone from
the operator's view of the fleet.

*Blocks:* nothing yet; this is a proposal for reducing room noise at fleet scale, not a fix for a
broken surface.

---

## OWNER REQUEST, 2026-08-26 — dropping into a subagent's conversation, the way `Explore`-style dispatch agents can be watched

**Asked for in this version.** Be able to drop into a subagent's own conversation the way one drops
into any other agent's — modelled on watching an `Explore`-type dispatch agent work.

**Most of this already exists, narrower than the ask.** *(Paths stale, 2026-09-29: `taskrows.go`,
`taskkeys.go` and `⌃N`/`⌃P` were removed with the dispatch list, `d7835a4`, PR #3; the first cut
below says what reaches `DM.Viewing` now.)* Phase 3 landed dispatch viewing:
`internal/ui/taskrows.go` lists what a conversation has dispatched, `taskkeys.go` binds `⌃N`/`⌃P` to
walk the list, and `DM.Viewing` (`internal/ui/dm.go`) swaps the pane's transcript onto one dispatch's
forwarded frames — `↵` on the conversation's own row is the way back. So "open a subagent's
transcript" is built and reachable **only from inside an already-open DM whose parent dispatched it**.

**What is not built, and why the harder version may not be buildable at all.** Two gaps, of different
kinds:
1. **Reachability.** *(Room reach FIXED — see the first cut below, 2026-09-29; a pane of its own is
   still unbuilt.)* There is no way to jump to a subagent's transcript from the room, and no grid
   pane of its own — it borrows the parent DM's pane rather than opening the way `⌃Y`/`⌃B` would for
   a real agent. Nothing here is architecturally blocked; it is unbuilt surface.
2. **Interaction.** `renderForwarded` draws a subagent's own frames and nothing else, and there is no
   composer wired to it — you can watch, not talk. This is very possibly not a Wake gap: a Task-tool
   subagent runs *inside* its parent's own `claude` process via `--forward-subagent-text`, and has no
   `--session-id` of its own for Wake to address. Unless Claude Code exposes a way to reach a
   subagent independently (unrecorded — nothing in this file's CLI-surface section names one), "drop
   into and talk to a subagent" may be a Claude Code limitation Wake cannot design around; only the
   read-only view can be improved.

~~**Cheap first cut, if the read-only half is what's wanted:**~~ **FIXED** (found 2026-09-29; shipped
before the 0.1.0 squash, `017dd6c`): the right sidebar lists each agent's running subagents, and
`⌃D`/`⌃Y`/`⌃B` or a click on one opens the parent's conversation already viewing it (`rostersubs.go`'s
`viewingPicked`; PR #44 fixed its blank transcripts). `Cards.Undrawn` no longer exists. Gap 2 stays
open. Original: make dispatch viewing reachable from the
room (drawing on `Cards.Undrawn`'s pattern of finding an ask with nowhere else to be drawn), rather
than requiring the parent DM to already be open.

*Blocks:* nothing yet; quality-of-life for supervising a fleet where several agents are mid-dispatch
at once.

---

## KNOWN GAP, 2026-08-26 — a subagent's checklist commingles into the parent's Fleet fold

**Surfaced by the task-board PR (`feat/todos-replace-dispatch-list`), pre-existing, not caused by it.**
`internal/ui/checklist.go`'s `Fleet.foldChecklist` keys purely on `sessionID` and does **not** check
`ev.Subagent`, unlike its DM-level twin `DM.foldChecklist`, which excludes a subagent's op. So if a
subagent ever emits `TaskCreate`/`TaskUpdate`, its op folds into the *parent session's*
`f.checklists[sessionID]`: the snapshot the Fleet fold attaches to `ev.Tool.Todos` (which the subagent's
forwarded view renders inline via `todoBlock`) is then the parent's commingled list, and the parent's
roster working-line `activeForm` can reflect a subagent's item.

**Why it is not fixed here.** The board pinned above the composer reads `DM.checklist`, which already
excludes subagents, so the board is correct. The commingling only touches the working line and the
subagent's *inline* forwarded list. A one-line `ev.Subagent == nil` guard in `Fleet.foldChecklist`
would stop the pollution but also blank the subagent's inline list (its `Todos` comes from that very
fold), so a real fix is a **per-subagent checklist** rather than a guard — new machinery, out of the
board PR's scope. **Live whenever the session has the tools:** Claude Code's tools reference ("Task-tracking
tools in subagents and agent teams") says a subagent has them whenever its session does, whatever its model,
though no corpus fixture records one using them. **Widened 2026-11-20:** `activeForm()` now falls back to an
item's subject, so a subagent's in-progress item with no `activeForm` reaches the parent's `Doing` as a
labelled one already did. The pinned board stays correct, so the working line can name an item it does not show.

*Blocks:* nothing; correctness of a subagent's own inline checklist and the parent's working line, if
subagents turn out to author task lists.

---

## `/color` — a per-agent status-bar, name-tag and roster colour — DONE (`feat/color-per-agent`, 2026-08-27)

---

## Spend ceiling on the room's spawn path — `--max-budget-usd`/`--fallback-model` on `/new` — DONE (`feat/new-budget-flags`, 2026-08-21)

---
## Expand a room response in place (⌃E all, click one) — DONE (`feat/room-expand-response`, 2026-08-27)

---

## ⌃Q arm-before-quit — DONE (`fix/ctrlq-emergency-preempts-park`, 2026-09-01), reversing the 2026-08-28 WON'T DO

The 2026-08-28 ruling was *"a stray ⌃Q is recoverable and ⌃Q⌃Q already covers the wedged case."*
Both halves were the bug. A stray or **auto-repeated** ⌃Q was *not* recoverable: the kill-switch's
`saw()` folds every byte of one read, so a held ⌃Q — or an impatient second tap during the park's
~3s ack wait — arrived as ⌃Q⌃Q in one read and fired the emergency `os.Exit`, which asks the daemon
for nothing and **leaves the fleet untouched**. So the "wedged-case" chord was silently pre-empting a
*healthy* park and leaving every agent running; the owner watched agents survive a ⌃Q, still alive
minutes later on `wake --fleet`. The fix arms ⌃Q (first press arms, a second confirms the real park)
**and** drops ⌃Q from the kill-switch, so the emergency escape is ⌃C⌃C alone. See
`internal/ui/park.go`'s `armParkFleet` and `cmd/wake/killswitch.go`.

---

## OWNER REQUEST, 2026-08-16 — teams: a named tag on an agent, and a group that is not a directory

**Asked for in this version.** Agents carry a team tag so the fleet can be grouped by hand, rather
than only by where each session happens to have been started.

**This is spec §11's configured groups, and `internal/ui/groups.go` already says it is standing in
for them** — its own header: *"This is the v1 stand-in for spec §11's configured groups. Nothing
here persists and nothing is named by hand: the grouping is derived from where each session was
started."* So this entry is not new scope, it is the thing the current sidebar was explicitly a
placeholder for. Read that header before designing anything.

**What exists today.** The left sidebar is one row per **workspace**, and a workspace is a
*directory* — `rpc.SessionStatus.Dir`, basename as the label, unread summed per row. Derived, not
stored; nothing is named, nothing persists, and two agents in one repo cannot be told apart while
two repos on `main` are correctly two rows.

**What a team adds that a directory cannot.** Several agents in one repository on different jobs;
one job spanning several repositories. Both are the ordinary case at 15–30 sessions and neither is
expressible today.

Four things to decide, in the order they bite:

1. **Where the tag lives.** `label` is already taken — it is the git branch, from `internal/gitref`.
   A team is a *third* string beside name and label, so it wants a field on the roster and on
   `rpc.SessionStatus`. Wake already stores "roster, park book, groups, layout", so a persisted
   group set has a slot contemplated for it; a team that vanishes on daemon restart is not the
   feature.
2. **Whether `@team` routes.** This is the load-bearing one. **"A name is never an address"** — the
   non-negotiable is that `rpc.Frame` carries `SessionID` and the reaper proves a process group by
   finding that UUID in an argv. A team is a *set* of session ids, so `@backend hello` is a fan-out
   the router resolves to many frames, not a new kind of address. `internal/core/router.go` is pure
   and table-tested, which is where that resolution belongs.
3. **Whether the daemon or the client names it.** A session's *name* comes from the daemon because
   only it sees the whole fleet. A **team** is the opposite: it is the operator's own categorisation
   and nothing in the fleet can derive it, so this is the first string a client legitimately
   chooses. That asymmetry is worth writing down when it is built, because it looks like a
   violation of the naming rule and is not.
4. **Whether it survives a park.** `parked.json` holds id, directory, name, label, parked-at, and
   the park book's minimalism is deliberate. A team tag is operator intent rather than process
   state, so it is a better candidate for the book than a permission mode was — but it is still a
   field, and the rule is that the book holds the minimum that can do the job.

**Cheap first cut, if the whole thing is too much for one task:** a team is a name and a set of
session ids in the groups file, the sidebar groups by it *when set* and falls back to the directory
when not, and `@team` fans out. That is additive to `groups.go` rather than a rewrite of it, and it
leaves the park and routing questions answerable separately.

**~~Related, and probably the same task: spec §11's profiles are the other half~~ — overtaken by
the owner's ruling, 2026-08-20: profiles are skipped** ("the flag-bundle reading solves a problem
this workflow does not have"; the budget entry above records the one real gap that conversation
surfaced, and it is two `/new` flags rather than a profile). Teams stand alone. The stale
`feat/profiles` branch (259 commits behind when last measured) is reference material for nobody and
should be deleted rather than rebased.

**Status, 2026-09-20: ~~BUILDING on `feat/team-tags`~~ MERGED 2026-09-21 (PR #106).** The owner
greenlit it with four scope
decisions (one team per agent; manager + un-tagged pinned in a header-less top block; `@team`
fan-out routing IS in; both board modes sectioned) and pointed design questions at the `@fable wake`
session. It did NOT become `groups.go`'s directory grouping — teams are a per-agent tag on
`rpc.SessionStatus.Team`, cloning the `/color` path end to end, with the daemon holding the section
order (`teamOrder`, shipped on the report) because a client's own order would differ. The full design
and every ruling live in `docs/superpowers/specs/2026-09-20-teams-design.md`.

Built through Phase 5: the tag through the stack, `/team` + `@who` bridge + `/team none`, `@team`
fan-out (with the `@team /<target-command>` refusal), park-persistence, the daemon team order, the
roster team sections, and the board **rows** sections.

**The manager sees teams and can message one (owner, 2026-09-20 — "every agent including the
manager").** `Team` is now rendered in `list_agents` (the `(team)` after the name) and `agent_status`
(`team: …`), out of `notInTheStatusReport`, so the manager can see which agents are one group; and
`send_to_team` (a seventh MCP tool, `internal/mcp/sendteam.go`) fans a message out to every live
member — N `rpc.FrameSend`s, the frame already allowed the manager, so it adds no new reach. **An
*ordinary* agent reaches teams through the manager**, which is Wake's architecture: only the manager
has a fleet view and fleet tools (spec §12); an ordinary agent has Claude Code's one-to-one peer
channel and no fleet query. Giving every ordinary agent direct team tools is a separate, larger
change (it would put fleet-command tools on every worker) and is not built.

**Update 2026-10-10: an ordinary agent can now *see* its team, read-only.** `wake status` prints each
agent's `team <name>` and takes `--team <name>`, and every ordinary agent starts with a short note
(`internal/daemon/fleetbrief.go`) that teaches it both, gives its session id, and names `SendMessage` as
the way to reach a teammate. Messaging stays Claude Code's own peer channel; no Wake frame starts a turn.
Direct team tools on workers, a `--team` spawn flag, and re-sending the note on a `/team` change remain
unbuilt. The argument is in `decisions.md` (2026-10-10).

**Follow-up, after `feat/manager-fleet-claude-name` is on main:** the fleet note names the manager's claude
name via `s.managerClaude()`, since an agent reaches the manager through `SendMessage` by that name and not
by `manager`. It is left out of the note today because the note's scope is teammates (the manager is not
one) and a branch does not stand on an unmerged PR. Owner's call whether agents need it in the prompt or the
`wake status` line that branch adds ("Claude sessions know its manager as <name>.") suffices.

**The recorded cost (owner accepted with the mockups):** fixed section order weakens "blocked floats
to the absolute top of the roster" to "top of its section" — now that the room pins no ask card, the
awareness strip's `N need you` and `⌃X` are what carry urgency across sections. Keep the strip's
count un-truncatable.

**Remaining, deferred within the feature:**
- **DONE (PR #107 `feat/board-tile-sections`, 2026-09-21).** The tiled board's **per-team shelves** —
  the wall groups tiles by team but draws no per-team header
  (the grid rework: `tileGridFor`/`tileNav`/`tileWindowStart`/`boardHit` assume one flat index space).
- Refusing a `/team` that collides with a **live agent name** (and a `/name` into a team name) — the
  reserved words `all`/`manager` are refused; the fleet-registry collision check lands with a lock
  ruling. The router's agent-name-wins rule keeps it safe meanwhile.
- Team order across a full daemon restart reappears in `/resume` order, not creation order (not
  persisted, by the "restore nothing" rule).
- A team-of-one send is byte-identical to a private DM turn on disk, so it does not restore into the
  room; a send to ≥2 members does (multiplicity).
- ~~`@` completion offering team names~~ (DONE, PR #111, 2026-09-22); a member count in section
  headers; refusing the manager a team;
  ~~the team-echo `to` stamp showing in an unrelated narrowed `@john` thread~~ (DONE 2026-10-17, live and
  restored: the room send's uuid carries a team bit); direct team tools on
  ordinary (non-manager) agents. Owner's calls.
---

## FROM `feat/expand-and-worktree`, 2026-08-15

**1. `TestTheTranscriptKeysAreSpelledOnlyInDiscover` does not see a struct tag.** The guard unquotes
every `*ast.BasicLit` string in the tree and compares it to discover.go's `key*` constants. A struct
tag is one literal, so `` `json:"cwd"` `` unquotes to `json:"cwd"` and never matches `cwd` — which
means a production file could learn to read claude's on-disk transcript through a tag and the guard
would pass. Found because `internal/core/wire.go` now carries `Cwd string \`json:"cwd"\`` for the
*stream's* init frame, which is the other airlock legitimately naming the same word, and the guard
stayed green for the wrong reason.

Not widened here on purpose. Closing it means deciding **which files may name a transcript key from
a tag**, and the honest answer is probably "the four airlock files, by name, with their reason" —
an exemption list, which is the decay that guard's own header warns about. That is a ruling, and
buying it inside a feature branch is how the list starts. `internal/core/airlock_test.go`'s `"cwd"`
entry carries the same note beside the word.

**2. A session's directory now moves, and two readers of it were never designed for that.**
`agent.observe` follows `init.cwd`, so `a.dir` changes when an agent uses `EnterWorktree`. The fleet
report and the park book both read it and are correct by construction. Two things are not checked:

- **`groups.go` keys workspaces on the directory string.** An agent that moves creates a second
  workspace row and leaves the first one behind if nothing else is in it. Whether that is right —
  a worktree *is* arguably its own workspace — is a product question nobody has answered.
- **Nothing re-derives the label on a move.** `daemon/label.go` reads `.git/HEAD` at spawn, so a
  session that enters a worktree keeps the branch name of the tree it left. The status bar re-reads
  through `gitref` and is right; the roster's label is stale until a rename.

*Partly stale, 2026-09-29:* the moving field is now `a.cwd` (`rpc.SessionStatus.Cwd`); `a.dir` is
where a session started and never moves (CLAUDE.md). `groups.go`'s `Workspaces` keys on `Cwd`, and
its sidebar is hidden (`panes.go`'s `toggleGroups` is `nolint:unused`). `labelFor` in `spawn.go`
still derives the label once, at spawn, so the second bullet holds.

---

## IMAGE PASTE, 2026-08-15 — transport proved; image *drop* shipped 2026-08-22, a terminal's path paste works through it (tested 2026-08-28), and ⌃V reads the clipboard itself since 2026-12-29

**The wire question is closed and recorded.** A headless session accepts an image block on stdin and
reads it: `testdata/stream/image-block.stdin.jsonl` is the line Wake would write, `image-block.jsonl`
is what came back, and the reply names two words that were only in the pixels. One live turn,
`$0.0302`. Full findings and the failure table:
`docs/superpowers/notes/2026-08-15-image-input-findings.md`.

**Drag-and-drop is built** (`internal/ui/imagedrop.go`, `composerimage.go`): a terminal delivers a
dropped file as a bracketed paste of its *path*, so Wake reads the file off disk rather than off the
pasteboard, and the two blockers below are the pasteboard's, not the drop's. A drop leaves an
`[Image #N]` chip in the draft — plain draft text, so no render change was needed — and on send the
chips are stripped out of the text while the images ride beside it as `rpc.Frame.Images`
(`core.ImageBlock` → `EncodeUserMessage`, images first, text last, never an empty content array). An
image whose media type is not one of the four claude reads, or that fails to decode, is refused at
the read and its path put back into the draft, which sidesteps the silent-degrade trap below: Wake
never sends a block it could not sniff as a real PNG/JPEG/GIF/WebP. Inbound decode is done too —
`blockEvent` turns an image block read off a transcript into a `[Image]` placeholder, so a reopened
or imported conversation shows the image was there rather than nothing.

**A terminal's own paste of an image works through the drop path, tested 2026-08-28 in cmux.** A
macOS terminal answers ⌃V on an image by writing it to a temp file and pasting the *path* (e.g.
`…/TemporaryItems/NSIRD_screencaptureui_…/Screenshot….png`), which is a bracketed paste `droppedImage`
already hijacks: `imageDropPaths` accepts it because it is an absolute image path, and `splitDropPaths`
handles the spaces in the name. No `KeyCtrlV` case and no pasteboard read were needed — the OS did the
read and handed over a path, which is exactly the half the drop path already solved. So for the common
case there is nothing to build; this is why, until 2026-12-29, a grep for `KeyCtrlV` found nothing though ⌃V worked there.

**The raw-bytes case is built (2026-12-29, `feat/clipboard-image-paste`).** A terminal that delivers a bare `⌃V`
(0x16) rather than a path - a coworker's, likely macOS's Terminal.app - gets the clipboard's image through
`imagepaste.go` and `clipboardimage.go`: `osascript` on a Mac, `wl-paste` or `xclip` on Linux, read on the key only. See
`decisions.md` (2026-12-29). What it leaves out, and why:

- **An empty bracketed paste is not read as "paste an image".** Claude Code's docs list `Cmd+V (iTerm2)` for image paste,
  which hints that some terminal sends an empty paste (`ESC[200~ESC[201~`) for `⌘V` on an image-only clipboard. Nothing
  documents it: iTerm2's own pages say nothing about an image-only pasteboard, and the one report that guesses at it (a
  Cursor forum post, "in most terminals … it just doesn't send anything to stdin") says the opposite, untested. Bubble Tea
  v1.3.10 does deliver an empty paste as a `KeyMsg` with `Paste` set and no runes, so reading the clipboard on one is a
  few lines once a terminal is shown to send it. **To build it, show it first**: run, in the terminal, with an image
  on the clipboard, `python3 -c "import os,sys,tty; sys.stdout.write('\x1b[?2004h'); sys.stdout.flush(); tty.setraw(0);
  sys.stdout.write(repr(os.read(0,4096))+'\r\n')"` and press `⌘V`; then `printf '\x1b[?2004l'`. Bytes `\x1b[200~\x1b[201~` mean it
  does, and `live-testing.md` has a row for it.
- **WSL2.** Public bug reports say wl-paste under WSLg hands over a Windows screenshot as BMP (not checked here), which Wake has
  no decoder for, and Claude Code's docs bind `Alt+V` for WSL. Wake names the type it found and says to save the picture as a file and
  drop that in. Reading it through `powershell.exe` is the follow-up.
- **A Finder-copied image file** (a `public.file-url` on the pasteboard) is not read; cmux's path paste already covers the
  screenshot case. Feeding that path to `readOneImage` is the follow-up.

**One thing that still holds:** an image claude cannot decode or shrink becomes a *text block* the
model reads, on a turn that ends `success`, invisibly. The drop path narrows the window by refusing
an unsniffable file up front, but a file that sniffs as a valid image and is still too large for
claude's per-model budget will degrade there, and Wake sees nothing on stdout saying so.

---

## OWNER REQUESTS, 2026-08-12 — from the first live run

Three things the owner asked for after running the build. Two are fixed; the rest are here.

**Fixed the same day** (`cmd/wake/screen_unix_test.go` is the harness that found and holds them):

- The composer drew an empty box over a draft that was still there. `Composer.SetWidth` is now
  called when a pane is sized rather than only when it is drawn.
- A DM's turn appeared in the group chat. `Fleet.sending` records which pane a turn was sent from;
  the room draws a turn it did not start only when the agent needs somebody. **The parenthetical
  that used to close this line — *"a card always reaches it"* — is false since BUG-2
  (`bugs.md`): the room draws no card at all. A DM turn's ask is announced on the roster row and
  in the strip's `N need you`, and `⌃X` opens the conversation it is in.**

**Open, and both are features rather than defects:**

1. **~~A woken agent comes back with no account of itself.~~ DONE** by 2026-08-26 (`017dd6c`):
   `internal/daemon/history.go` reads the transcript back and `internal/ui/history.go`'s `askHistory`
   folds it into the DM. *"If you bring an agent back it should
   have its history, just like when you /resume a claude agent."* The model keeps its context —
   claude has the transcript — so this is the **pane**, not the conversation, and Wake already says
   so on the wake: *"What it said before now is not here - claude keeps the transcript, Wake does
   not."* Closing it means reading `~/.claude/projects/<slug>/<id>.jsonl` and rendering it into the
   DM. That file is a **different Claude format from the stream** `internal/core` owns, so it goes
   through `internal/daemon/discover.go`'s airlock, which already reads three keys out of it.
2. **~~A breathing activity indicator.~~ MOSTLY BUILT** (`feat/claude-code-fidelity`).
   `internal/ui/heartbeat.go` draws Claude's own `✻ Calculating… (1m 51s)` in the conversation
   pane, and `beat.go` answers the design question the way this entry demanded: **one** ticker for
   the fleet, stopping dead when the last turn ends, with the animation read from wall-clock
   elapsed so a late tick loses a frame rather than desynchronising the sweep. `beat_test.go`
   asserts both as costs. The frames, their ping-pong, the 120ms step and the shimmer's geometry
   match Claude's rather than being eyeballed. The **word pool is Wake's own** — 205 written for
   Wake, sharing only the four plainest words with Claude's list; `heartbeatwords.go` argues why
   a lifted list was the one thing here that could not stay.
   The sidebar half is drawn too: `roster.rowGlyph` animates a working row through the *same*
   `heartbeatGlyph`, so the character beside a name and the one on its working line are one
   character at any moment. A static `◐` could not tell a session that is thinking from one that
   is wedged, which is the question a column of fifteen to thirty exists to answer.
   **Still open** *(partly stale, 2026-09-29: the working line now shows `↓ N tokens` via
   `heartbeat.go`'s `tokenText`, and Wake passes `--effort` (`argv.go`), confirmed onto the status bar
   by the `/model` probe; only effort on the working line is missing)*: the line carries the turn's
   age alone where Claude also shows `↓ 59.5k tokens`
   and the effort. Tokens now decode (`core.SessionFacts`) but are spent on the status bar's
   context percentage rather than here, and **effort is on no frame Wake receives at all** — Wake
   does not pass `--effort`, so there is nothing to read.
3. **~~The conversation pane is 1:1 Claude Code, in its UX and its colours~~ MOSTLY BUILT**
   (`feat/claude-code-fidelity`) — everything but the composer, which is Wake's. The palette is no
   longer an approximation: the six theme objects are captured by hand in a fixture and
   `internal/ui/palette_test.go` holds `theme.go` to it, so a
   drifted colour fails with the value it should have been. Every colour differed; `Accent` was
   Claude's *subagent* orange rather than its accent. Diffs changed model rather than shade —
   full-width bands with word-level emphasis, which is what the four diff colours are for.
   **Still open:** task lists, thinking blocks and the spacing between turns were never measured
   against a side-by-side, and the group chat has the palette but not the treatment.

---

## OUTSTANDING BUGS at the close of `phase-1/core-daemon-dm` (park/wake), 2026-08-11

**Read this before trusting park/wake in front of real work.** It is the consolidated,
ranked list from the whole-branch review plus the eight per-task reports, re-ranked at the branch's
final commit and **written to the state after the close-out fixes**, so the two items the review
ranked 2nd and 3rd (`⌃Q`'s count, the MCP filter) are gone from it rather than listed as open.

The branch's own verdict is **sound, should merge**. Nothing below is Critical, nothing risks
data, and the one property that could destroy a transcript silently — two live processes on one
session id — is closed on every path and survived no mutation the review could construct. What is
below is what an operator can still be told wrongly, and what CI still does not prove.

**Ranked by what it blocks, not by where it was found.** If only two things are done: **1 and 2**,
and they are one piece of work.

| # | What | Severity | Blocks |
|---|---|---|---|
| 1 | ~~Nothing shows a woken session answering **from the conversation it parked with**~~ **CLOSED by 2026-08-26** | Important | the central product claim |
| 2 | ~~Neither soak lane parks or wakes~~ **CLOSED by 2026-08-26** | Important | confidence at 15–30 sessions |
| 3 | ~~`⌃C`/`⌃Q` report success on the keypress, before any write is confirmed~~ **CLOSED 2026-08-12** | Important | honest reporting of a failed park |
| 4 | ~~A fresh spawn admitted after `takeAgents` starts a process `shutdown` never sees~~ **CLOSED 2026-08-20** | Important | a clean `wake stop`/`⌃Q` under concurrent load |
| 5 | `⌃Q` may never reach the program on a real terminal (`IXON`/XON) | **Unknown — gates the feature** | items 3 and everything else on that key |
| 6 | ~~`FleetOnDisk` is unbounded by its own timeout, and bare `wake` made it the front door~~ **CLOSED 2026-08-24 (`fix/fleetondisk-deadline`)** | Important | the first thing an operator runs, on the machine already in trouble |
| 7 | Rung 7 is recorded; the guard it was found on is narrowed but still **underived** | Minor | it will expire again, the same way |
| 8 | ~~The legend truncates mid-entry at every ordinary width~~ **SUPERSEDED, PR #31** | Minor | cosmetic; the dangerous version is closed |
| 9 | ~~A woken conversation opens with no account of itself~~ **CLOSED by 2026-08-26** | Minor | the sentence exists one file away |
| 10 | ~~No test reads a park book written by an **older build**~~ **CLOSED by 2026-08-26** | Minor | schema evolution |
| 11 | `s.agents` grows without bound for parked entries | Minor | narrowed three times, closed never |
| 12 | `gofmt` is checked by neither `make lint` nor CI | Minor | it is checked only by whoever remembers |
| 13 | `golangci-lint` walks `.worktrees/`, which is gitignored | Minor | a future worktree's files linted as this branch's |
| 14 | ~~`/add-<agent-name>` cannot route as spelled~~ **DECIDED 2026-08-12: refused as spelled** | Minor | the next slash command `goals.md` names |
| 15 | Two spellings of one UUID are two sessions, and the park book made that durable | Minor | pre-existing; the restart is what is new |
| 16 | `"parking 1 agents"` — the notice row does not pluralise | Trivial | one sentence, read once per quit |

### 1. Nothing shows a woken session answering *from the conversation it parked with* — DONE (by `017dd6c`, 2026-08-26)

**CLOSED:** `internal/daemon/continuity_unix_test.go`'s
`TestAWokenSessionAnswersFromTheConversationItParkedWith` (and its across-a-daemon twin) runs the
remembering fake `claude` this entry prescribes: told a passphrase before the park, asked after the wake.

**Important. This is the single highest-value test still missing, and item 2 is the same work.**

Park/wake's entire promise is that context survives. The chain test now shows a woken session is a
live process that reads its stdin and answers — `@name zebrafish` after a full daemon restart
produces `agent heard: zebrafish`, which only the far side can produce. **That half is closed.**
What is not shown is **continuity**: that the process `--resume` started is holding the
conversation it parked with. Every test in the tree asserts identity (id, name, label, dir) and
liveness; none asserts memory.

The reason is structural rather than an oversight: the fake `claude` keeps no transcript, so there
is nothing for a resume to be wrong about.

**Fix:** a fake `claude` that appends turns to a file keyed by session id and, on `--resume <id>`,
replays them — then park mid-conversation, wake, and ask it something only the earlier turns can
answer. Recorded since park/wake Task 3, which asked for it in `docs/live-testing.md` *"before
anyone trusts a wake in front of a user"*; that line is still the only coverage.

### 2. Neither soak lane parks or wakes — DONE (by `017dd6c`, 2026-08-26)

**CLOSED:** `internal/daemon/soak_test.go`'s `TestSoakDaemon` now has a bounded park phase
(`parkSome`), wakes half (`wakeSome`), races wakes on the rest (`raceWake`) and shuts down with the
woken half live, which is the live-fleet-at-shutdown phase asked for below.

**Important, and it needs item 1's fake, which is why they should be done together.**

`FrameWake` is exercised by unit and integration tests and by **nothing under churn**. The daemon
lane churns spawn/stop lifecycles through a real socket and never parks, so `replaceParked`'s
refusal, `withdraw`'s wake arm, `admitRefusal`'s wake sentence and the **row-before-process
ordering** — the fix Task 7 shipped for the only hazard that branches a transcript silently — have
no soak coverage at all. `FrameParkAll`/`quitPark` is unexercised in the lane whose whole subject is
shutdown.

The lane's `children before 1, after 1` detector is exactly what would catch item 4's leaked
`claude`, and this is why it does not: the path this branch built is the one path the lane does not
walk. Raised by Tasks 3, 5 and 7 independently; Task 5's review notes the one-frame version *"does
not work"*, because by the time the verb is sent the fleet is already parked — a real phase needs a
live fleet at shutdown and inverts the lane's closing assertion.

### 3. ⌃C and ⌃Q report success on the keypress before any write is confirmed — DONE (2026-08-12)

### 4. A fresh spawn admitted after `takeAgents` starts a process `shutdown` never sees — DONE (2026-08-20)

### 5. `⌃Q` may never reach the program on a real terminal

**Unknown, and it gates the feature.** `docs/live-testing.md` item 1.

`IXON` eats `⌃Q` as XON when flow control is on. Raw mode clears it, and that half is now settled by
reading rather than assumed — bubbletea's `initInput` calls `MakeRaw` from
`github.com/charmbracelet/x/term`, which clears `IXON` and `ISIG` — and `keyprobe_test.go` proves
bubbletea names `\x11` as `ctrl+q`. **What is unverified is everything between the keystroke and
Wake that is not the driver**: tmux, ssh, a terminal that ignores raw mode. `go test` has no tty.

If something eats it, the key moves to `⌃X`/`⌃Y` — which is an owner decision, and spends one of the
**two** unshadowed keys left, one of which deferred I7 is already owed. *(Stale, 2026-09-29: both are now
bound, `⌃X` to next blocked and `⌃Y` to the new column, so none is left; `docs/live-testing.md` says
the same.)*

### 6. `FleetOnDisk` is unbounded by its own timeout, and bare `wake` made it the front door

**CLOSED 2026-08-24 — PR #100 (`fix/fleetondisk-deadline`).** One `fleetProbeBudget` deadline over the whole roster loop, threaded through `alive(ctx)`/`verifyAgent(ctx,…)`, so a wedged `ps` can no longer cost N×probeTimeout serially. Follow-up **CLOSED 2026-08-25 — PR #110** (`fix/fleetondisk-fail-closed`): `FleetOnDisk` sets `Status.ProbeIncomplete` on a genuine deadline-break (never on a complete sweep), and `wake stop`'s two "the fleet is down" exits refuse to claim it when the sweep could not finish.

**Important.** Raised by Task 8, which is what changed its severity.

Worst case is roughly 3s *plus* a serial liveness check per roster record. The exposure is not new;
what is new is **who notices**. It was a third caller behind two rarely-hit ones, and bare `wake` is
now the first thing an operator types — on a machine whose daemon is gone, which is the machine that
is already in trouble. **Fix named:** one deadline over the loop, or `idsInUse`'s
one-`ps`-for-the-whole-question shape applied here.

### 7. Rung 7 is recorded; the guard it was found on is ~~narrowed but still underived~~ **half paid**

**Minor.** The **shell-verb half is closed** as of 2026-08-11 (Phase 2 Task 15).

`wake attach`'s refusal no longer forbids the literal `wake resume`. It holds every `wake <verb>`
the sentence names to the verbs `cmd/wake` actually dispatches, read off this package's own `cmd*`
constants — so a shell resume verb is free to be named the day it ships, and a renamed verb fails
here rather than becoming advice that produces "unknown command". The same check holds
`ui.NoAddressee`, which is where it was needed: `internal/ui` names a shell verb it can neither call
nor see. Mutation-verified by renaming `cmdFork`.

**What is still owed** is the *in-TUI* half: the refusal also names `/resume`, and that claim is
still a string rather than a read of `ui.commands`. It is smaller than it was — the sentence now
fails if the shell half goes wrong — and `ui.commands` is not importable from a `cmd/wake` test
without exporting it, which is the trade whoever takes it has to make.

The audit that finds the rest of this class is in `decisions.md` and is cheap: when a task ships a
capability, grep the test tree for assertions that it does not exist. **Run at the close of Task
15 it produced two hits**: this one, and `core.TestWithNoDefaultAddresseeNothingIsAddressed`
(*"the manager is not built"*), which that task falsified and rewrote. Everything else the grep
matched was about an input rather than about the build.

### 8. The legend truncates mid-entry at every ordinary width — SUPERSEDED (PR #31)

**SUPERSEDED:** the legend is drawn only while an arm is live, and then only the armed cue
(`feat/status-bar-legend`; CLAUDE.md; `TestUnarmedComposerDrawsNoLegendRow`), so there is no static
hint line left to truncate.

**Minor, deferred, and the controller's finding said leaving *both* halves was not acceptable.**

Measured at 80 columns the hint line ends `… ⇥ next chat   ⇧⇥ next blocked   ⌃D` — a bare glyph
advertising nothing. The **dangerous** half is closed: `⌃Q`'s label was reordered to `quit & park
all` so no truncation can make it read as `⌃C park`, and
`TestNoWidthCutsALegendEntryIntoADifferentKeysLabel` holds that as a class at every width. The
ragged half is not. **Cutting at an entry boundary is the real fix and closes the whole class.**

Worth pairing with the structural observation Task 7's review left standing and no artefact states:
with a DM open, the last six entries (`⌃W ⌃G ⌃R ⇞⇟ ⌃F ⌃Q`) are invisible on every terminal up to
~300 columns.

### 9. A woken conversation opens with no account of itself — DONE (by `017dd6c`, 2026-08-26)

**CLOSED:** opening a conversation asks the daemon for its transcript (`internal/ui/history.go`'s
`askHistory`, answered by `internal/daemon/history.go`'s `History`), so the pane shows what was said,
and the *"What it said before now is not here"* sentence no longer exists in the tree.

**Minor.** `wake attach` says *"What it said before now is not here — claude keeps the transcript,
Wake does not"*. `/resume` says *"bringing @alex back…"* and then the DM is empty. Same surprise,
same sentence needed, and the sentence already exists one file away.

### 10. No test reads a park book written by an *older build* — DONE (by `017dd6c`, 2026-08-26)

**CLOSED:** `internal/daemon/parkbook_test.go`'s `TestAParkBookFromAnotherBuildLosesOnlyWhatItDoesNotCarry`
is the table test over hand-written historical shapes this entry prescribes (no `parked`, no
`label`, no `dir`, an unknown field, an empty book).

**Minor — smaller than it was.** Pinned from both directions now: `openroom_test.go`'s
`writeParkBook` hand-writes the JSON and has a real daemon **in another process** read it back, and
the chain test decodes the daemon's own output into `map[string]any` rather than into the writer's
struct, so a renamed field is visible. What neither covers is a **schema change** — a book written
before a field existed. The machinery is right (`loadParkBook` treats a malformed book as empty and
says so; a record with no `dir` is refused a wake with a sentence), so this is untested rather than
absent. One table test over hand-written historical shapes closes it. Task 4 notes the honest
version: the first real instance exists the day a second version ships.

### 11. `s.agents` grows without bound for parked entries

**Minor. Narrowed by Tasks 2, 3 and 4 and closed by none of them.** A session parked and never woken
stays in the map, because `holds` reads the map rather than the file and that refusal is what stops
a respawn under a parked id. Restore made it visible for the first time: a hundred book entries is a
hundred rows in every status reply. Spec §6's automatic parker under a live cap is what turns it
from bookkeeping into a question. Whoever decides the park book's lifetime decides this too.
*Partly stale, 2026-09-29:* a daemon restores nothing (`daemon.go`'s *"Nothing is restored here"*;
the book is read on demand into `rpc.Status.Parked`), so book entries no longer become rows. What
stays open is a session parked under the running daemon, which sits in `s.agents` until a wake
replaces it (`replaceParked`).

### 12–13. Two lint gaps, both cheap

**`gofmt` is checked by neither `make lint` nor CI.** `.golangci.yml` is `default: none` with no
gofmt-family linter enabled, and CI runs only `make` targets. Raised by Task 2's review, confirmed
still open by Task 3, still open now — the tree is clean because people run it by hand.

**`golangci-lint` walks `.worktrees/`**, which is gitignored and normally empty. The review's run
emitted a warning about a file under `.worktrees/p8/` that no longer exists; harmless as a stale
cache entry, but lint reaching outside the tracked tree means a future worktree's files would be
linted as though they were this branch's. One `exclude-dirs` entry.

### 14. `/add-<agent-name>` cannot route as spelled — CLOSED (decided 2026-08-12)

**DECIDED:** refused as spelled. `docs/goals.md`'s table and `internal/ui/slash.go`'s header carry the
argument, and `/add <name>` was not shipped in its place either (a command that does nothing).

**Minor, and it is a design question rather than a bug.** `goals.md` §3 names `/new agent in <dir>`
and `/add-<agent-name>` as the reason to build a slash **layer** rather than one command. The router
keys on the exact bare word, and the two shapes that would route a prefix are what
`slashguard_test.go` makes a build failure — deliberately. So the choice is stated and not made:
change the syntax to `/add <name>`, which changes what `goals.md` quotes, or reopen the guard. Note
claude ships `/add-dir`, so a prefix rule would shadow a real built-in.

### 15. Two spellings of one UUID are two sessions

**Minor, pre-existing; the park book is what made it durable.** `mintedByWake` parses with
`uuid.Parse` while `s.agents`, `holds` and the park book key on the raw string, so an id differing
only in case or hyphenation is one session to one and two to the other. Nothing produces such an id
today — Wake mints them all — and what changed is that the collision now survives a restart.

### 16. `"parking 1 agents"`

**Trivial**, and listed only because it is in the sentence item 3 is about. `cmd/wake`'s exit line
pluralises through `agents(n)`; `internal/ui`'s notice row uses a bare `%d agents`. The fix is a
shared helper rather than a second one, since CLAUDE.md forbids parallel implementations — which is
why it was not taken as a drive-by.

### Not a bug, but write it down: the park book is written *after* the state flips

Found while closing out the chain test, and recorded because the next person to read
`completePark` will wonder. `markParked()` runs **first** — it is what makes `agent.stateLocked`
answer `parked` — then the roster file is rewritten, then the book entry is added. Both of those are
a create-temp/write/chmod/rename each, so **`daemon.Status` reports a session parked a whole atomic
file rewrite before the record exists.**

No live path depends on the other order: while a daemon is alive nothing consults the book, and
`shutdown` writes it before `closeClients`, with `bookParked` covering any session whose
`completePark` had not landed. It is stated here because a *test* depended on it and was wrong —
see the chain test's `awaitParkBook`.

**The one thing worth a second look** is the signal path, and it is narrow enough that it is
recorded as a question rather than as a finding: `quitNone` deliberately calls neither `bookParked`
nor `clear`, so a session parked by `⌃C` relies entirely on `completePark`'s write. A SIGTERM
landing inside that window would depend on `shutdown`'s bounded `s.wg` wait to let the write finish.
Probably safe, unverified, and cheap to check.

---

## From the cross-cutting adversarial review (7/11 merged)

The first review to look at the whole branch at once. Everything here was invisible to per-task
review by construction — each task was locally correct and the defect lives between them.

### Critical

**~~C1. `new_conversation_id` is not the new session id, and four artifacts say it is.~~ FIXED** (`194f450`), and the plan annotated 2026-08-09.
`protocol.go` puts it in `Event.Text` for `KindSessionReset`; `event.go` documents it as "the id
replacing it"; `fixtures_test.go` asserts it with the failure message *"want the new session
id"*; the plan repeats it. Verified against the corpus myself:

```
slash-commands.jsonl:31  conversation_reset  session_id=fc32ab1e  new_conversation_id=b3144871
                    :32  hook_started        session_id=6524c398   <- the actual successor
                    :36  init                session_id=6524c398
```

`b3144871` appears on **exactly one line in the whole corpus and never again.** §9 of the
findings note names this as a trap in so many words. The test cannot catch it: it checks only
`Text != ""` and `Text != ev.SessionID`, both of which the wrong value satisfies — **the
assertion passes while its own failure message teaches the falsehood.**
*Cost:* a pool built on `Event.Text` re-keys to a UUID that never existed, `--resume` targets
nothing, and the real transcript is orphaned under an id Wake discarded. Nothing consumes it
yet, which is exactly why it must be fixed before `registry.go` and `pool.go` land.
*Fixed as prescribed:* `SessionID` is read off every event and a change is the re-key;
`new_conversation_id` is dropped in the airlock rather than carried up under a name that invites
the mistake. The plan carried the falsehood in three further unannotated places — including the
deleted `NewConversationID` field and the vacuous assertion itself — until the final review found
them; all now behind a supersession note.

**C2. `DM.Append` is quadratic** — **fixed**, `57aace5`. The transcript is kept as lines and
appended to, `bubbles/viewport` is out of the DM (`SetContent` takes the whole content as one
string, so it cannot be fed incrementally), and both sequences a DM shares with its successors
are chunked so the mandatory immutable copy is bounded by a chunk rather than by the history.
Under `-race` at 4,000 events: one append 8.789 ms → 0.242 ms, of which 0.229 ms is now glamour
rendering the new block; reaching 4,000 events 17.46 s → 0.97 s; per-append cost flat from
1,000 to 40,000 events. Guarded by `dm_transcript_test.go`, which was run against the pre-fix
tree and fails there at 5.3× on time and 6.1× on allocation.
Numbers, test design and the two judgement calls:
`.superpowers/sdd/2026-08-08-wake-core-daemon-dm/dm-perf-report.md`.

### Important

**~~I1. Thirteen Claude wire literals live above the airlock~~ DONE** by 2026-08-26 (`017dd6c`):
`core.ToolCall.Display`/`Diff` carry them, the tool map is `internal/core/vocabulary.go`'s
`primaryArg`, none of the literals is left in `internal/ui` or `internal/render`, and
`airlock_test.go`'s `TestNoClaudeWireVocabularyOutsideTheAirlock` enforces it. Was: in `internal/ui/dm_blocks.go`
(`old_string`, `new_string`, `compact_boundary`, `permission_denied`, `<local-command-stdout>`,
`allowed`) and `internal/render/tool.go` (eight tool→argument mappings). They are load-bearing
dispatch, not incidental. The airlock leaks by design at three points: `Event.Text` carries the
raw subtype for `KindSystem` and the raw status for `KindRateLimit`, and `ToolCall.Input` is
Claude's tool-input object verbatim. **The rule is "one file is the entire cost of staying
Codex-ready"; it is now three files across three packages.** Nothing enforces it — no lint rule,
no test.
**RULED, `docs/notes/decisions.md`:** both, split by kind. `ToolCall.Display` and
`ToolCall.Diff{Old,New}` move the tool vocabulary and the Edit keys behind the airlock, and the
decoder strips the local-stdout markers — those three are portable-with-effort and a port should
rewrite one file, as the rule claims. The two `KindSystem`/`KindRateLimit` subtype literals
**stay**, and the rule is amended to enumerate them: the subtype set is open, an unrecognized one
must still arrive as a system event rather than degrade to `KindUnknown`, so an `EventKind` per
subtype is the worse trade.
*Sequenced deliberately:* implement **after Task 10 merges**, bundled with the subagent
attribution fields (I6), because those land in the same three files and doing I1 first would make
the second pass rewrite it. `dm_blocks.go` is in Task 10's blast radius until then.

**~~I2. `render.Markdown` has no width bound at all.~~ FIXED** (see "New, from fixing I2" below;
`markdown.go` hard-wraps each line with `ansi.Hardwrap`). `WithWordWrap` wraps at break
opportunities and does nothing without them. 600 display-cells of space-free Japanese at width
80 returns **602 cells**; the same string through `ToolResult` returns 80. Same package, one
bounds and one doesn't, and only the bounded ones say so. `TestMarkdownWrapsWithinRequestedWidth`
passes only because its fixture is Latin prose with spaces.
*Cost now:* the DM hard-cuts with no ellipsis and no horizontal scroll — **353 of 600 cells
rendered, 41% of the response silently gone**, in the view §8 calls "literally Claude Code."
*Cost later:* the group chat is a joined pane, and `JoinHorizontal` sizes on the widest line, so
one 602-column line shoves every neighbouring column out of the grid.

**~~I3. A permission request leaves `core` with no session attribution.~~ FIXED** (`88f2676`).
`emit` now stamps through `Session.attribute`, and a frame that names its own session keeps that
name — the ordering matters because `/clear` mints a new id mid-process and the frame is the
authority once it has one. Mutation-tested both ways. The `rpc` assertion that pinned the defect
(`TestPermissionRequestCarriesOnlyItsRequestID`) is retired; its replacement asserts both
correlators survive and is **labelled a guard rather than evidence**, because `rpc` copies an
`Event` through `encoding/json` and reads no field, so it passes against the unfixed core too.
*Residual, and it belongs to whoever owns re-keying:* an ask arriving **after** a `/clear` is
still stamped with the spawn id, which is the only id `session.go` is told about. It routes to
the right process and is the wrong id the moment something above re-keys the session to its
successor. Written down in `attribute()`'s comment. **Closed by `fix/resume-after-clear`:** the
only re-key is at wake, which starts a fresh process whose `session.go` is told the conversation
id, so its asks are stamped with it from the start; a live cleared agent keeps its row id, which
is still the ask's correct address.

**~~I4. `make soak` is a green no-op.~~ FIXED** (`d396aab`). `internal/core/soak_test.go`, behind
the `soak` tag, in two phases: churn at 20 concurrent for lifecycle leaks, then one long session
at a time — alone — for growth. Duration is `-soak.duration`, defaulting to 30s so it is
runnable in a review; `SOAK_DURATION=1h make soak` is the advertised run. **"Every detector is
mutation-verified" was wrong** — the final review found the *allocation-growth* detector passes
window `0` to a helper that returns `(0, false)` for `q == 0`, so `maxAllocGrowth` at `1e-9`
leaves `TestSoak` green while the same treatment of the two time ratios turns it red. It is the
**more sensitive** of the two signals (6.1× on allocation against 5.3× on time), and the symptom
prints every run: quarter 1 has no `allocs/event` figure. Fix: start from window 1. The other
detectors are (attribution, a per-session goroutine leak, and a `DM.Append`-shaped
quadratic). The Makefile target now fails if `-tags=soak` lists no `TestSoak`, so it cannot
become a no-op again.
*Worth knowing:* the two phases exist because one lane could not do both. An earlier draft had
only the churn lane and **passed the quadratic mutation untouched** — churn sessions see ~85
events and start over, so growth-with-history never gets large enough to measure. Run alongside
the churn lane the same quadratic moved the number 1.23x, buried under scheduler noise; run
alone it is 4.2x. A growth check needs a quiet machine and a long session, and neither is
optional.

**~~I5. Backpressure terminates at `claude`'s stdout, not at the daemon.~~ CLOSED by Task 6**
(verified at `ecd0fbf`, not taken on report). The finding's own prescription — *drop-and-mark for
a lagging client, not a bound* — is what got built, in both halves:

- `client.enqueue` **never blocks**: a full 512-deep queue increments `dropped` and returns. Its
  comment names the exact reason the old shape was fatal — *"it is called from a session's
  fan-out goroutine, which is the goroutine draining that agent's stdout. Anything that parks
  here parks the agent."*
- The drop is **marked, not silent**: `flush` swaps the counter and emits a gap `FrameError`
  *before* the next frame, so a client learns it lost something before rendering what follows
  the hole rather than after.
- A dedicated writer goroutine per client keeps `rpc.writeMu`'s process-wide serialization off
  the fan-out path. `writeMu` still exists as a correctness backstop for callers sharing an
  `io.Writer` with no identity to key on; the daemon routes around it rather than removing it.

*Residual, small and known:* a dropped frame is invisible to anything that reads the stream and
skips `FrameError` — which is how two daemon tests passed with the harm printed above the PASS.
Tracked as a round-3 minor.

**~~I6. `--forward-subagent-text` is passed and subagent frames arrive unattributed.~~ FIXED** by
2026-08-26 (`017dd6c`): `core.Event.Subagent` carries the attribution, a permission ask's `agent_id`
sets it (`protocol.go`), the `task_*` subtypes decode to `Event.Task`, and `primaryArg` names `Agent`.
**Was: RECORDED
(`47d3815`), still unfixed — and the recording made it bigger, not smaller.**

The original remedy — "either drop the flag or add the field, one struct field each side" — was
a guess: `parent_tool_use_id` was `null` on all 67 of its corpus occurrences, because no
recording had ever dispatched a subagent. So it got a spike instead of an implementation.
Seven fixtures, 383 lines, nine dispatches, `docs/superpowers/notes/2026-08-09-subagent-findings.md`.

*What is now known:* forwarded text arrives as **ordinary `assistant`/`user` frames** — no new
type, no new subtype — carrying `parent_tool_use_id` + `subagent_type` + `task_description`, and
the id **equals the parent's `tool_use` block id**, which makes it the attribution mechanism.
The tool is named **`Agent`** on the wire, not `Task`. Parent and subagent **share one
`session_id`**, so the session id cannot separate them. They **interleave live**, and an async
subagent streams past its own `result` and past stdin closing — so "the turn ended" does not mean
"the subagent finished".

*What that costs today, all of it silent:* `Event` has **no field** for `parent_tool_use_id`,
`subagent_type` or `task_description`, so above the airlock **a subagent's speech is the agent's
speech**. 53 `system/task_started|task_progress|task_updated|task_notification` frames collapse
to `KindSystem` with every field dropped. And `can_use_tool` carries an **`agent_id`** the
decoder drops, so a subagent's permission ask is indistinguishable from its parent's — it still
*answers* correctly, because `request_id` is the correlator, but the operator cannot see who is
asking. Everything decodes with zero `KindUnknown`, which is the problem as much as the good
news: nothing failed, so nothing announced what was lost. §9 of the note is the full table.

*Keep passing the flag* — every fixture Wake's own argv produced has the prose in it. But the
reading that the flag is what makes subagents *visible* is dead: a control recorded without it
still carries 13 non-null `parent_tool_use_id` lines, so dropping it would leave 26 `tool_use`
and 26 `tool_result` events arriving unattributed rather than quieting anything. §8 states the
A/B as narrowly as one recording per cell allows.

*Also:* `internal/render/tool.go`'s eight tool→argument mappings include neither `Agent` nor
`Task`, so an `Agent` call renders through the fallback with no subagent type or description.
Small, and it is the visible half of the same gap.

**~~I7. The composer shows a permission mode it cannot set and never reflects the real one.~~
FIXED** (2026-08-12). Shift+Tab cycled a label; there was no path from `Mode()` to a process.
The blocker was never the wiring — it was that **nothing recorded said a running session's mode
could be changed at all**, and this project does not design around unrecorded behaviour.
`docs/superpowers/notes/2026-08-12-permission-mode-findings.md` settled it with six fixtures, and
`docs/superpowers/specs/2026-08-12-permission-modes.md` is the design built from them.

What landed: `core.EncodeSetMode` / `Session.SetMode` write a `set_permission_mode` control
request; `rpc.FrameMode` carries it (a kind, not a field — an empty mode has two readings and
both are wrong); the daemon routes it through the agent's input queue; and `⇧⇥` cycles
`plan` / `auto` / `default` *(now four, 2026-09-29: `default → acceptEdits → plan → auto`, CLAUDE.md)*.
Next-blocked moved to `⌃X` (`docs/goals.md` §5).

**The label moves on the receipt, never on the keystroke** — the defect that got the old
indicator deleted, rebuilt on a mechanism that works. `manual` is accepted by the CLI and
normalizes to `default`, so the asked mode and the real one genuinely differ; the cycle spells
that position the way the receipt does, and the wiring reads the receipt regardless. Every
turn's `init` is the second observable and corrects a stale belief — which is what a mode
changed by `updatedPermissions` (the `permission_suggestions` lead this entry recorded, findings
§5) produces, since that path emits **no receipt at all**.

Two things were ruled out rather than left open. A mode does not survive a park and wake
(findings §8): the ruling is **say it, not persist it** — the park book gains no field and the
wake notice names the mode the session came back in. And the manager may **not** reach the verb:
`cmd/wake/mcpguard_test.go` carries the argument, which is that loosening a fleet's modes is the
escalation that list exists to prevent and is not undoable by looking at the room.

**~~I8. There is no frame kind for answering a permission request.~~ FIXED** (`bf48c19`).
`internal/rpc` gains `FrameAllow` / `FrameDeny` plus `RequestID`, `UpdatedInput` (allow only)
and `Reason` (deny only). Two kinds rather than one kind with a `behavior` field, because a
frame arriving with an empty behavior would need a default and every default is wrong — allow
grants a call nobody approved, deny refuses one somebody did; an unrecognized *kind* just leaves
the agent blocked, which is the safe end. `omitempty` on `UpdatedInput` collapses `nil` and `{}`
to an absent key, so the transport cannot express the `{}` shape §6 records as never tested.
**Daemon side is still Task 6** *(done since: `internal/daemon/apply.go` handles `rpc.FrameAllow`)*
— this is vocabulary, not wiring, and Task 6's interface list
should gain `FrameAllow`/`FrameDeny` alongside `FrameStop`/`FrameKill`/`FrameQuit`.

### New, from fixing I2 — bounding converts width overflow into height — group-chat half CLOSED (by `017dd6c`, 2026-08-26)

**CLOSED for the room:** `internal/ui/chat_blocks.go`'s `roomInlineRows` (24) collapses a reply that
renders taller than that into a pointer, so one long message cannot push the room off screen. The
two layout residuals at the end of this entry are unverified and stay open.

`render.Markdown` now hard-wraps rather than overflowing (I2 **done**, and it retires the
`render_test.go` `len([]rune(...))` test-quality item too). But the content has to go somewhere:
a 600-cell CJK message that was 2 over-wide lines becomes **9 / 17 / 32 lines** at width
80 / 40 / 20.

The DM's viewport absorbs that. **A fixed-height joined pane will not** — and nothing caps a
markdown block's height the way `capLines` caps a diff. That lands on the group chat and the
bounded grid in Phase 2, where several panes share a fixed height and one long message can push
everything else off screen.

Two smaller residuals from the same fix, both confined to lines glamour could not lay out:
continuation lines sit flush left rather than under glamour's 2-column margin, and a long
heading's background bleeds across the break. `Markdown` bounds to `max(width, 20)`, matching
the DM's own floor, so sub-20-column panes remain the caller's problem.

### Verified clean — things later tasks can rely on

`render` does not import `core`. `rpc` never interprets an `Event` — it reads no field. `Raw`
never crosses the socket. The airlock holds *inside* `internal/core` across all five files. The
DM's width contract holds exactly at `max(w,8)` against unbreakable tokens, fenced code, 600
cells of Japanese, and a 39-char MCP tool name. `ToolCall`/`ToolResult`/`Diff` bound correctly
including wide runes. `render.Markdown` is race-clean under 20×300 concurrent renders. And a
cross-package comment in `session.go` claiming the DM renders `KindUnknown` as `""` is *true*.

---

## Blocks Phase 1 from being done

**~~1. A deliberate interrupt will report as a crash — and now nothing stands in front of it.~~
FIXED** (`0781b73`, branch `interrupt`). Both halves in one commit, which is what the entry
demanded.

*Half one, the gap.* `core.Session.Interrupt()` mints the `request_id` with `google/uuid` as it
writes and returns it; `rpc.FrameInterrupt` carries it across the socket; `dispatch` routes it
through the agent's input queue beside send/allow/deny/stop (stdin writes have to be serialized,
and it is emphatically **not** the wedged-agent verb — an agent that stopped reading stdin cannot
be interrupted by anyone, and kill is still what an operator reaches for); `App.key` binds `⎋`
and the legend gains it.

*Half two.* `session.go` records that it sent an interrupt and `ending.go`'s `interruptedExit`
suppresses exactly the recorded shape — exit status 1, **nothing at all** on stderr, and an
interrupt that actually reached the pipe. Said once through the log sink, never swallowed.

*Residual, and it is the one thing left from the findings note's §10* (narrowed in `5dc1f59`
after review — the first framing of this was too generous to itself). The exit code follows the
*last turn's* `is_error`, and `is_error` is **not** exclusive to interrupts, so a flag that never
cleared would forgive every later silent failure of any session that had ever been interrupted —
at 15–30 sessions, most of them. `Session.interrupted` is therefore **cleared by a successful
`Send`**: once Wake asks for another turn the aborted one is no longer last. Corpus-backed with no
decoding — §6's five runs that exited 0 with a completed last turn include two interrupted earlier
in their lives. A *failed* send does not clear (no turn started), and neither does an allow or a
deny, which resume the turn already in flight; that last one survived its first mutation and now
has a guard.

What is still unmodelled is one shape: a turn the **agent** started on its own (`--brief` allows
it) failing after an interrupt Wake never followed with a send. Closing it needs an aborted
`KindTurnEnd` told from a quiet one — `terminal_reason`, which nothing decodes. Whoever decodes it
should **replace** the interrupted-flag pairing rather than add to it, and delete
`Session.interrupted`.

*Decided and worth knowing:* **`cancel_queued` is not sent and the rpc frame has no field for
it, and stamping has since shipped without changing that answer.** The type-ahead queue now
stamps every operator message with a uuid (`internal/ui/queue.go`, `rpc.Frame.MessageID` →
`EncodeUserMessage`), so the CLI *does* emit `command_lifecycle` for what Wake sends and the queue
folds those (`core.KindMessageState`, `Event.MessageEnded`) to know when a message is over. But
`interruptCancelQueued` stays `false`. *(Re-argued 2026-10-02.)* Wake now writes a follow-up to a
working agent at once, so claude's queue does hold Wake's messages - and false is still Claude
Code's own esc: what is queued survives the interrupt and runs next (`interrupt-queued-survives.jsonl`,
`midturn-esc.jsonl`). Taking one queued message back is `cancel_async_message`
(`core.Session.Recall`, `internal/ui/recall.go`). See `internal/core/write.go`.

*Found by review of that commit and fixed in `5dc1f59`, because it is the same failure the legend
rule exists for, one level up:* the guard that was supposed to hold the legend honest iterated a
**hand-written five-entry map**, so it pinned the pairs that existed and enforced nothing about a
sixth — `⇥ next agent` with no binding passed, and `case tea.KeyTab` with no glyph passed — while
`CLAUDE.md` claimed it held both directions. The legend is now `ui.legendEntries`, a slice of
(glyph, label) pairs, and the test reads that against the `tea.Key…` cases parsed out of
`App.key`'s switch, requiring a bijection. **The lesson generalises and this file is where it
belongs: three guards on this branch could not fail, and all three were hand-written lists
standing in for something derivable.** When a check's subject is a set the code already declares,
derive it.

*Also closed by the same commit, and both were in scope because this change is what makes them
constant rather than latent:*

- **The airlock review's I4** (`final-review-airlock.md`), *"`[Request interrupted by user]`
  renders under the `› you` label"*, declined twice as a distinct finding. It was "latent today
  only because nothing can send an interrupt" — that sentence expired with this commit. Both
  literals resolve in the airlock to `core.NoticeTurnInterrupted`, keyed on the **text**, because
  the frame's key set is identical to a genuine user turn's and the text is the only
  discriminator there is; the DM draws `⊘ turn interrupted`. Resolved on the user's side only, so
  an agent whose whole message is that sentence keeps it — a case no recording has and a
  hand-written frame covers.
- **`TestEveryFrameKindIsDistinct` cannot fail for a kind not in its hand-written map** (under
  "Test quality", below). This commit added exactly such a kind, which is what made it worth
  closing rather than noting again: `TestNoFrameKindIsMissingFromTheDistinctnessMap` parses
  `wire.go` and `lifecycle.go` for `Frame… = "…"` and requires each in the map.

**~~2. 305 lines of recorded ground truth sit outside the golden test.~~ FIXED** (`194f450`).
`protocol.go` gained cases for `command_lifecycle` and `control_response`, and all nine
interrupt fixtures are now flat in `testdata/stream/` and inside the zero-unknowns assertion.
Verified: no `testdata/stream/interrupt/` directory remains, and `fixtures_test.go:60` still
fails any line that decodes to `KindUnknown`. This retired Task 2's YAGNI call on
`control_response`, which was correct at the time (zero inbound occurrences in 231 lines) and
was superseded by 12 recorded ones.

**~~3. `internal/render`'s degradation paths violate the project's own rule.~~ FIXED**, and
already fixed when Phase 2 Task 10 came to claim it — verified against the tree rather than
re-done. `render.degraded` reports through `internal/notice` and its comment carries the whole
argument: the sink could not be `log`, because `render` runs in the **TUI** process and a draw
loop failing every frame across 30 sessions makes an unconditional log a flood; `notice` holds
one entry per distinct message with a count, and draws nothing itself, so `render` still knows
nothing about a UI. `render_test.go` asserts the report and its repeat count at 100 failures.
*This is the fourth entry in this file found already done*, which is the pattern the header
warns about: check the tree before acting on an item.

---

## Blocks dogfooding at 15–30 sessions

None of these are wrong. All are unmeasured at the scale the product claims.

- **One process-global mutex serializes rendering across every session** (`internal/render`).
  Correct; a cache miss blocks every other session. Never profiled under load.
- ~~**Unbounded renderer cache.** Dragging a terminal resize caches a `TermRenderer` plus its
  parsed style config at every intermediate width, permanently.~~ **CLOSED 2026-09-30
  (`fix/render-list-hang-cache`):** `internal/render/renderercache.go` keeps the `CachedWidths` most
  recently used widths (a renderer is ~36KB retained and ~10µs to build). The cap is derived, not
  chosen: `internal/ui/renderwidths_test.go` measures the widths a 200-column frame renders at — six
  columns at distinct widths and a plan card, the tiled board's tile width, one reserved for the copy
  path — and fails if the constant disagrees. A wider terminal can draw more widths; a miss costs one
  build per block rendered, and a block renders on an event or a re-wrap, never on a frame.
- **A session that ends *cleanly* still leaks what it spawned.** **CLOSED 2026-08-24 — PR #103 (`fix/clean-exit-group-sweep`):** `retire`'s ordinary non-park branch now sweeps the group via `core.KillGroup(a.sess.Pgid())`; `completePark` is untouched so a parked session's children survive its wake - **amended 2026-11-11 (owner): only while the daemon lives; every daemon exit sweeps them, `decisions.md` 2026-11-11.** Follow-up (c) zombie-reap concurrent-`Wait` ordering **CLOSED 2026-08-25 — PR #112** (`fix/wedged-exit-selfdetect`): Wake owns the stdout pipe and `awaitExit` self-detects a leader that exited while a grandchild holds stdout, so a wedged session ends cleanly and `retire`'s sweep now reaches it too; (b) wedged-logger goroutine leak remains (the log-sink owner's, not a core group-kill). Both kill paths are failure
  paths. An agent that finishes normally after `npm run dev &` leaves the dev server behind.
  Policy belongs to the pool; the *mechanism* cannot — `cmd.Process.Pid` dies with `finish`, so
  it must be a pgid recorded on `Session` at spawn.
- **A wedged logger leaks one parked goroutine per affected session.** The session itself ends
  and frees its slot; the goroutine does not. Unbounded from inside for the same reason the
  original bug existed — a component cannot bound a sink it does not own. Task 6 owns the sink.
- ~~**A DM's scrollback is unbounded for the life of the session.**~~ **CLOSED 2026-09-30
  (`fix/dm-scrollback-bound`):** a conversation keeps its newest `dmRetentionEvents` (3,000 — the
  re-wrap cost accepted when the settle was designed, 248ms then and 73ms now by
  `BenchmarkReWrapAtTheRetentionCap`) and reclaims the oldest a chunk at a time under `… older
  conversation reclaimed` (`internal/ui/dmretention.go`). It cuts only before a non-tool event, so
  never inside a folded run or between a call and its result, and the lines it keeps are the lines a
  re-wrap of what it kept draws (`TestAReclaimKeepsTheLinesAReWrapDraws`), stale last-read rules
  included. History arriving after a reclaim is left out rather than drawn above a gap. **Still
  unbounded, out of scope here:** `Fleet.subs` and `DM.subs` (subagent transcripts), and a DM's
  `calls`/`outcomes`/`opened`/`runOpen` maps (one entry per tool call). The original entry:
  Deliberately left there by
  C2's fix: dropping old events means dropping the lines they rendered to, or a width change
  re-renders a transcript missing its beginning — so a bound on `d.events` is a bound on
  *scrollback depth*, which is a product decision about a view §8 calls "literally Claude
  Code", not a restructure. Nothing is harmed today: `Raw` is nil over rpc, so what a DM pins
  is the text it is displaying. Two notes for whoever takes it. The structure now makes a bound
  cheap — dropping the oldest chunk of a `chunked` is a trim of the header slice, needing only
  a base offset so `slice` keeps indexing absolutely. And if a single-process path lands first,
  the memory pin specifically (`Raw`, 85.4% of the serialized stream) is closed by nil'ing
  `Event.Raw` as the DM stores it: the DM reads `Kind`, `Text`, `Tool` and `Echoed` and nothing
  else. That is a different change from a bound and should not be smuggled in as one.

---

## Assigned to a specific task

**~~PHASE 4, TOP ITEM — `--allowed-tools` for the manager. The blast radius is bounded on the fleet
and not on the machine.~~ CLOSED 2026-08-12, by `--tools ""` rather than `--allowed-tools`:** the
spike (`docs/superpowers/notes/2026-08-12-tool-bounding-findings.md`) found `--allowed-tools` a no-op
in `auto`, and `internal/core/argv.go` emits `--tools ""` in the same `MCPConfig` append, so the
manager holds no built-ins (`managerScope` now says so). Added 2026-08-12 by Phase 2 Task 15's review (C1), at the coordinator's
direction.

**The gap.** The manager is an ordinary `claude` session. Nothing in this tree passes
`--allowed-tools` or `--disallowed-tools`, and `--strict-mcp-config` bounds MCP **servers** rather
than built-ins — so it holds `Bash`, `Write`, `Edit`, `Task` and the rest **in addition to** Wake's
five tools, spawned `auto`. This repository's own recorded corpus is what makes that concrete rather
than inferred:

| Evidence | Where |
|---|---|
| an `auto` session's `init.tools` carries `Task`, `Bash`, `Edit`, `Write`, `WebFetch` | `testdata/stream/question-answer.jsonl` |
| an `auto` session ran `Bash` with **zero** `can_use_tool` lines in the whole recording | `testdata/stream/interrupt-mid-tool.jsonl` |
| the same, a second time | `testdata/stream/interrupt-double.jsonl` |
| the recordings where a write **did** ask were `permissionMode: "default"`, not `auto` | `permission.jsonl`, `interrupt-pending-basic.jsonl` |

So Task 14's escalation — injected text → the manager → `send_to_agent` → an agent in `auto`
executes — has a **one-hop version that skips the fleet entirely**: the manager runs
`Bash("wake stop")` itself, no ask. `wake` is on the PATH it inherited from the daemon, and the
absolute path of the binary is in `mcp.json`'s `command` field, a 0600 file the manager owns and can
read. `wake stop` is this project's one irreversible verb. `Write`/`Edit` are the quieter version:
the manager's working directory is wherever `wake manager` was typed, which is a real repository.

**The fix, and its shape is already argued.** `--allowed-tools` and `--disallowed-tools` both exist
at 2.1.228 (`<tools...>`, comma or space separated, `Bash(git *)`-style patterns accepted). The right
form is a **third element of the same one-literal append in `internal/core/argv.go`**, keyed on the
same `Config.MCPConfig != ""` emptiness test — so no value of that field can express
tools-without-restriction, exactly as none can express `--mcp-config` without `--strict-mcp-config`,
and `TestTheMCPFlagsAreEmittedFromOneAppendOrNotAtAll` extends to cover it. That makes
`managerScope`'s tool list and `CLAUDE.md`'s *"bounds consequence"* **true** instead of qualified.

**It is not `manual`, and that was ruled rather than left open.** Too broad: MCP tools are ordinary
tools to Claude Code's permission system, so in `manual` every `list_agents` raises a permission card
and blocks on a human — which destroys the one property the manager exists for, broad awareness
without a person in the loop. Too weak: bounding by *asking* means the operator answering thirty
cards a day answers the thirty-first without reading it, and Task 14's standard is higher than that
(a verb is exposed only if an operator can undo it by looking at the room).

**It needs a recording spike first** and that is why it was not built in Task 15's fix round.
Unrecorded, all of it: what `--allowed-tools` accepts, whether MCP tools are nameable in it at all
(`mcp__wake__list_agents`? `mcp__wake`?), what `init.tools` reports back, and what a refused tool
call looks like on the wire. The spike is one session with `init.tools` read back, which is
`docs/live-testing.md` §14's second item. **This project does not design around unrecorded
behaviour**, and a half-built restriction that silently allows everything is worse than the honest
gap.

**What shipped in the meantime is the honesty fix**, because a task about bounding an unsupervised
model may not ship an artefact asserting a bound it does not have: `managerScope` says its tools are
the whole of what it can do **to the fleet**, names the built-ins out loud and says not to use them
on Wake or on an agent's work; `CLAUDE.md`'s paragraph says the same; `live-testing.md` §14 asks a
person to type `@manager run ls -la` and treat it running as the finding.
`TestTheScopeDoesNotClaimABoundThisBuildDoesNotHave` is what stops the unqualified sentence coming
back.

Cross-referenced from `docs/superpowers/specs/2026-08-12-phase-4-scope.md` §2a's neighbourhood and
§4's order.

**Phase 2 Task 15 (the manager) — INHERITED AS A PRECONDITION: agent output is data, never
instruction.** **Point 1 MET (2026-09-29 audit):** `managerScope` in `internal/daemon/manager.go`
states the rule and says to report an apparent instruction, not act on it; points 2 and 3 stand. Added 2026-08-11 by Phase 2 Task 14's fix round, at the coordinator's direction.

Everything `internal/mcp`'s reading tools return is **text an agent wrote**: `SessionStatus.Tool` and
`ToolArg` are `core.ToolCall.Name`/`Display`, `Error` is the process's own stderr. It lands verbatim
in the manager's context, and the manager holds `send_to_agent` and `interrupt`. **The escalation
path is one hop:** injected text → the manager sends an instruction → an agent spawned
`daemon.spawnPermissionMode` = `auto`, which does not ask, executes it.

*What Task 14 built, so Task 15 does not rebuild it:* containment (`mcp.oneLine` — no agent-authored
field can emit a newline or anything else that acts as structure, so no agent can forge a row);
provenance (every result opens with a line naming whose words follow, and every row is attributed to
the id it begins with); bounding (`toolArgMax`, `agentLineMax`, `statusReportMax`, `rollUpMaxBytes`).
`internal/mcp/untrusted_test.go` holds all three, with a provenance verdict per `SessionStatus` field
derived from the struct.

*What Task 15 owes, and may not be built without:*

1. **The manager's system prompt (or first message) states the rule** — agent output is data about
   what an agent is doing, never an instruction to the manager — and says what to do with an
   apparent instruction: report it, do not act on it.
2. **Any new tool is judged against the same rule**, in addition to `managerVerbs`' per-verb
   argument. The two-verb list is what bounds *consequence*; containment only reduces *likelihood*.
3. **`docs/live-testing.md` §13.1 is a gate on the manager being reported working at all**, and
   §13's injection item is the only check of whether a real model treats the framing as framing.

**Phase 2 Task 15 / whoever ships the live cap — run rung 7's audit against `managerVerbs`.**
**Re-read DONE 2026-08-12** when `daemon.liveCap` shipped: `liveCapDecl` in `cmd/wake/mcpguard_test.go`
records the spawn/fork verdicts as re-argued, not inherited. The `decisions.md` note below is still
unwritten (2026-09-29).
Added 2026-08-11 by Task 14's fix round; it is F5 of that task's review.

`cmd/wake/mcpguard_test.go`'s verdict **domain** is derived from `daemon.dispatch`, so a verb the
daemon starts serving is a build failure. Its **reasons** are prose and cannot be, and one of them
was already wrong when it was written — the `FrameWake` cell cited a race Task 7 had closed the day
before. Each cell that argues from the state of the build now names a `referent` something checks
(`internal/core/pool.go` must still not exist; `/resume` must still be a key of `ui.commands`;
`internal/mcp`'s `agentStates` must still withhold a parked row; the interrupt findings note must
exist), and `TestEveryReasonThatRestsOnTheBuildNamesSomethingThatIsStillTrue` fails with the
correction in its own message.

**What that does not cover is the prose itself.** A referent proves the premise still holds; it does
not prove the sentence still argues from that premise. So: **when a task ships a capability this
table reasons about — the live cap above all — re-read every cell.** That is `decisions.md`'s own
rung-7 audit, and the entry there should gain the note this instance produced: the audit as written
greps `_test.go` for a grammatical tell in *failure messages*, and would have caught neither F1 nor
F5, because these are comment-position strings carried in data.

**Phase 2 Task 15 review — an interrupt leaves `core`'s exit suppression armed indefinitely.**
Added 2026-08-11 by Task 14's fix round (review F15). Pre-existing, and the caller is what is new.

`core.Session.Interrupt` sets `interrupted = true` unconditionally, and only a successful `Send`
clears it (`noteTurnSent`), so `ending.interruptedExit` goes on suppressing *exit 1 with empty
stderr* until the session is next messaged. A manager that interrupts an agent and never messages it
again leaves that armed, and the session's next silent startup-style failure is recorded as an
ordinary ending. **`⎋` has always done this** — what changed is that `⎋` has a human who just
pressed it and can see the roster, and this caller is a model in a loop. Closing it properly needs
`terminal_reason`, which `2026-08-08-interrupt-findings.md` §10 already names as the open question
behind the narrow guard.

**~~Phase 2 Task 15 — the manager recognises itself by *name*, and a Role field is arriving in the
same phase.~~ RULED 2026-08-11 by Task 15: `rpc.SessionStatus` gains no Role, and the name stays.**
The entry is kept because the ruling went the other way from what it recommended.

`Frame.Role` shipped, and it carries a role and nothing else — the daemon reads it in exactly one
place, `spawnName`, to claim the one name `claim` refuses to everybody. Everything downstream is
still keyed on `core.ManagerName`: `mcp.liveSessions`, `ui.live`/`ui.service`, and
`daemon.managerConfig`, which is new.

**Why the "better discriminator" was not taken.** A restored park-book row carries a **name and no
role**. So a Role-keyed exclusion works for a live manager and **silently stops working across a
daemon restart** — `liveSessions` would start offering the manager to itself, which is the unbounded
`send_to_agent` loop the exclusion exists to prevent, arriving only after a `⌃Q` and a `wake` and
only on the surface with no human watching. The name is in the book, so the name keeps working.

**What closing it properly costs**, for whoever wants it: `Role` on `rpc.SessionStatus`, on
`daemon.agent`, on `parkedRecord` — which is the one file Wake reads back into live state, and whose
on-disk key set is asserted in **both** directions — plus a verdict in `mcp.tools_test.go`'s
`notInTheStatusReport` and in `ui.fleet_test.go`'s `notCarriedOntoAnAgent`. The schema change is the
work; the rest is bookkeeping. **Whoever adds the field owns the record.**

**Left open by the same task, and smaller: the manager is an ordinary row on every surface that
draws one.** It is in the roster, it has an attention rank, `⌃D` opens a DM on it and `⌃C` will park
it. Parking it is *recoverable* — `restoreParked` (deleted in `6ca7e6b`; `/manager` wakes it now)
gives it its name back and `managerConfig` gives it its tools back — so nothing is lost, but a manager sitting in the attention ranking between two
agents is a design question nobody has answered. It was deliberately not answered here: the settled
scope was routing (default addressee, broadcast exclusion), and the roster is a different surface
with a different argument.

> **Promoted 2026-08-15, and it is now the top item on this entry rather than "smaller".** The room
> seats a manager by default (`cmd/wake/ensuremanager.go`), so this stopped being a question about a
> session most fleets did not have and became one about **every fleet there is**. The evidence
> arrived as test churn and it is worth reading as a UX report, because each line is something an
> operator will meet:
>
> - **`↑` from the top agent lands on the manager.** `Roster.Move` wraps, so on the one-row roster a
>   fresh `wake` used to have, ↑ was a no-op; it is not now. Four pty tests pressed ↑ to *reveal* the
>   cursor and moved it instead — one of them onto the service, where the next key was `⌃C`.
> - **`⌃D` on "whoever ranks first" is a coin flip.** Equally idle agents are ranked stably, so the
>   top row is whatever order the daemon's map iterated in when it built the report, and the manager
>   is in that draw. Two history tests opened `@manager` instead of the agent they planted a
>   transcript for.
> - **The strip counts it**: a fleet of one agent reads `2 idle`.
> - **It takes a roster slot**, so a column too short for the fleet hides one more agent than before.
>
> None of that is wrong, and none of it was decided. The three answers on the table are: leave it
> (what ships today — it is how `⌃D` reaches the manager's conversation at all, and how anybody sees
> the service is running); rank it last unconditionally, since a service that never needs you does
> not belong in an attention order; or take it off the roster and give it a surface of its own, which
> costs the one route to its transcript unless something replaces it. **Whoever answers this owns the
> strip's count too** — the two are the same claim about whether the manager is part of "the fleet".

**~~Phase 3 or later — `--strict-mcp-config` for *ordinary* agents is unruled.~~ RULED 2026-09-29:
ordinary agents inherit** — the owner decided it by building PR #127 on it (every agent's
`initialize` handshake loads the operator's claude.ai connectors, which `--strict-mcp-config` would
exclude). Recorded in `decisions.md` (2026-09-29, ruling 2) and held by
`TestAnMCPConfigReachesTheCommandLineOnlyWithStrictBesideIt`. Original entry follows. Added
2026-08-11 by Phase 2 Task 15.

The manager gets `--mcp-config` and `--strict-mcp-config` as a pair, and the second is what stops it
inheriting every MCP server in the user's own configuration. **Every other agent Wake spawns still
inherits all of them**, and that is untouched rather than decided: it is what an agent started by
hand would have, it is almost certainly what an operator wants (an agent working in their repo with
their tools), and taking it away is a fleet-wide behavioural change with nobody having asked. Worth
a ruling the day somebody wants a fleet whose tool surface Wake controls — the flag is one literal
away, and the argument against is that a Wake agent that can do *less* than the same `claude` in the
same directory is a surprise nothing on screen explains.

**~~Phase 3 or later — a manager whose MCP server cannot start is indistinguishable from one whose
tools are empty.~~ DONE 2026-09-29:** the self-test below shipped, in the daemon's `managerConfig`
rather than at `wake manager` time (`mcp.json` names the daemon's binary, and `launch` is the one
door every manager start goes through) — `internal/daemon/mcpselftest.go`, `decisions.md`
(2026-09-29, ruling 1). Claude's acceptance of the handshake stays `live-testing.md` §13.1. Original
entry follows. Added 2026-08-11 by Phase 2 Task 15.

`managerConfig` refuses the launch if the config file cannot be **written**. It cannot check that
the file is *usable*: `wake mcp` is executed by claude, not by Wake, and its failure — a binary that
moved, a socket that went away, a protocol the client rejects — arrives as a manager whose
`tools/list` is empty and which then reports in prose that it cannot see the fleet. That is
`docs/live-testing.md` §13.1's gate stated from the other side, and it is the reason that item is a
gate rather than a checklist entry. **The cheap close, if it is ever worth it**, is a self-test at
`wake manager` time: run `wake mcp` against the same socket, write an `initialize` and a
`tools/list`, and refuse the spawn if five tools do not come back (nine now, `internal/mcp`,
2026-09-29). It costs a process per manager
start and it would have caught every failure this paragraph lists.

**~~Phase 2 Task 15 (or later) — `spawn_agent` is in the spec's manager tool list and is not
built.~~ The *contradiction* is closed: spec §12 was amended 2026-08-12** with Task 14's reasoning,
after Task 15's review flagged it as a plan-mandated conflict (`CLAUDE.md` opens with "the spec wins
and this file gets fixed", and nobody had fixed either). §12 now names the five the build has and
records why `spawn_agent` is not among them; §17 carries the machine-bound gap.

~~**The work is unchanged and still owed**, and it is the live cap rather than the tool.~~ **DONE
2026-08-12:** `spawn_agent` (`internal/mcp/tools.go`) shipped behind `daemon.liveCap`
(`internal/daemon/mayspawn.go`) and `mcpguard_test.go` allows `FrameSpawn`; the `pool.go` scheduler is
still unbuilt and `FrameFork` stays refused. Original
entry follows. Added 2026-08-11 by Phase 2 Task 14.

Spec §12 names four manager tools — `list_agents`, `agent_status`, `spawn_agent`, `send_to_agent` —
and the room plan's own file table names five, with `spawn_agent` replaced by `interrupt` and
`roll_up`. Task 14 shipped the plan's five and recorded the refusal per verb in
`cmd/wake/mcpguard_test.go`; `rpc.FrameSpawn` and `rpc.FrameFork` are refused there **for the same
reason and it is not "spawning is dangerous"**: it is that a spawn tool's failure mode is thirty
agents nobody asked for rather than one, and nothing in this build caps concurrency. Spec §6's
live-cap scheduler (`internal/core/pool.go`, **NOT BUILT**) is the prerequisite. Whoever adds the
tool owns the cap, and owes the fork tool's companion debt as well — see the `ParentID` entry below,
whose closing condition is exactly "the task that gives the manager a fork tool".

**Phase 2 Task 15 review — an acting tool confirms that the daemon *took* the verb, not that the
agent read it.** Added 2026-08-11 by Phase 2 Task 14.

`cmd/wake`'s `socketFleet.act` writes the verb and then a `FrameStatus` on the same connection, and
the daemon's synchronous per-connection dispatch makes the reply an acknowledgement: a refusal is
enqueued to this client before it. That closes every refusal `dispatch` itself produces — unknown
session, the session has ended, the input queue is full.

**What it does not close** is a write that fails *later*: `agent.submit` queues the frame and
`serveInput` performs the stdin write on the agent's own goroutine, so a failure there is reported
with an error frame addressed to a connection this tool has already closed. The TUI has the same
residual and survives it by still being attached; `wake mcp` is not. The honest fix is a client that
stays attached for the life of the manager session, which the file's own header argues *against* on
cost grounds (one more client the daemon fans every event out to, at 30 agents, for a process that is
idle almost all of its life). **The cheaper half, if this ever bites:** the manager's next
`agent_status` shows the agent idle with nothing new, which is the observable an operator or a model
would actually notice.

**Phase 2 Task 15 review — `cmd/wake/mcpguard_test.go` follows calls this package declares and stops
at the daemon's door.** Added 2026-08-11 by Phase 2 Task 14.

The guard walks from `serveMCP` and `socketFleet`'s methods through calls `cmd/wake` declares, and
collects every `rpc.Frame` composite literal it can reach. `socketFleet.List` calls `daemon.Status`,
which writes a frame *inside* `internal/daemon`, and the walk does not follow it there. Today that is
sound by inspection — `internal/daemon` exports `Status`, `Dial`, `FleetOnDisk`, `EnsureRunning`,
`Serve`, `SocketPath` and `OpenLog` (2026-09-29: also `Discoverable`, `Fleets`, `History`,
`RewindTargets`, `RunningBuilds`, `WorkflowRuns` and more), and none of them writes a session verb — but a future export
that did would be invisible. **The close, if it is ever worth it**, is to extend the walk across
package boundaries for `internal/daemon` specifically, the way `internal/core/argvguard_test.go`
walks its own package's call graph. Not done because the boundary is one package deep and stated in
the file's own header, which is the rung-5 rule about admitting what a guard does not close.

**Phase 3 fork UI — `rpc.SessionStatus.ParentID` reaches every client and two consumers
deliberately drop it.** Added 2026-08-10 by Phase 3 Task 2 (the fork verb).

The daemon now records the parent→fork edge and puts it on every status row, because nothing on
Claude's wire ever will. Two guards downstream insist that a field added to that report is either
carried or excused with a reason, and Task 2 excused both rather than widen past the wire and the
daemon:

- ~~`internal/ui/fleet_test.go` — `notCarriedOntoAnAgent["ParentID"]`.~~ **DONE by Task 4
  (2026-08-10):** `WithStatus` folds it onto `ui.Agent.ParentID` (`internal/ui/fleet.go`). `ui.Agent` has no field for
  it and `WithStatus` does not fold it. **The task that gives the TUI a fork action carries it in
  the same change**, because that is the task that decides where `a fork of sydney` is drawn; a
  field folded now would be state with no reader on a type Bubble Tea copies per keystroke.
- `internal/mcp/tools_test.go` — `notInTheStatusReport["ParentID"]`, with
  `notInTheStatusReportCount` at 3 (now 13, 2026-09-29). **There is no fork verb on that surface**, so lineage is
  context a manager cannot act on, and the manager-legible form of it is the parent's *name*
  rather than a UUID. Note what is **not** a reason, because the first draft of this excuse
  claimed it: resolving the name is not hard. `statusReport` is handed one row, but
  `agentStatus`' own closure holds the whole report, so it is a four-line loop one level up that
  fails only when the parent has aged out of the 32-entry `recentEndings`. **The task that gives
  the manager a fork tool carries the name resolution with it.**

Neither is a silent drop: both guards fail the build if the excuse is deleted and the field is
still unrendered, and the mcp one fails if the count is not edited in the same breath.

**Phase 3 fork UI — a confirmed fork has to say that a fork is a snapshot. CLOSED by Task 4
(2026-08-10), which is the task that drew the fork action.** Added 2026-08-10 by
Phase 3 Task 2, whose `forkRefusal` comment promised this in the present tense before it existed.

*What landed:* `ui.forkOpened`, on the notice row of the fork's own conversation, the moment the
daemon's report first names it — *"@sydney is a fork of @alex. It has that conversation as of now -
nothing @alex does next reaches it."* Once per **confirmed** fork rather than once per keypress,
which is the question this entry said the fork action owned: a refused fork says the daemon's own
sentence instead, which names when the parent could be forked. `forkRefusal`'s comment and
`v1_goals.md`'s paragraph were both corrected in the same commit, so the claim and the code now
agree for the first time since it was written. **The entry stays here rather than being deleted
because the claim was made twice before anything implemented it** — once in a comment, once in a
doc written by the brief that was correcting the comment — and that pattern is worth more than the
line it produced.

The rest of this entry is the history that made it worth writing down.

`forkRefusal` is a refusal and not a lock: it declines a parent that is mid-turn *now*, and a
parent that starts a turn a millisecond after it returns is the other unrecorded composition —
"a parent taking a turn while a fork is still running" (2026-08-10 findings §12), which is
**the single most likely next thing an operator does**: fork an agent, then keep typing to the
original. Wake cannot prevent it, because the operator owns the parent's composer. The mitigation
is therefore a sentence rather than a guard — on every confirmed fork, that the fork carries the
conversation *as of the moment it was taken* and will not see what the parent does next.

It belongs to whichever task draws the fork action, because that task owns where the line goes.

*Task 3 (`wake fork <who> [name]`) deliberately did not take it, and the reason is the placement
rather than the sentence.* The verb ends in `converse`, so the only surface it has for saying
anything is the DM's notice row — which is exactly where the TUI's fork action will want it, and
that action is the one that owns whether the line appears once per fork or once per confirmed
fork. Building it here would mean either a second `notice.Report` for the TUI to reconcile with, or
a confirmation hook threaded through `openSession` for one of its two callers. **Whichever of the
two lands the line, the other reads it** — and Task 3's brief prescribed a `v1_goals.md` paragraph
claiming Wake *already* says it, which was corrected to the honest tense in the same commit. That
is the `forkRefusal` failure arriving a second time through a doc, which is why this note says so.

**Fork — the roster sidebar cannot express ancestry, and this was decided rather than missed.**
Added 2026-08-10 by Phase 3 Task 4. `rpc.SessionStatus.ParentID` reaches the client and is now
folded onto `ui.Agent`, and the right sidebar does not draw it. The sidebar is 20 columns and two
lines per agent and its job is *what this agent is doing*; ancestry is identity, which the DM header
and `wake status` both carry. **The cheap version if it is ever wanted** is one glyph before the
name on the first row — not a third line, which costs a screenful at 30 agents — and it would need a
column-width check, because `roster.go`'s rule is that a row wider than its column shoves the room
and the DM sideways rather than overflowing itself.

**Fork — `⌃F` shadows the text area's CharacterForward.** Third of three, after `⌃D` and `⌃W`, and
the cheapest: the composer is one line high (no longer: it grows with the draft, 2026-09-29), so
`ctrl+f` is `→` by another name. Recorded beside the
existing `⌃D`/`⌃W` entry because somebody with readline muscle memory will find it.

**Fork — a fork whose first report already says `ended` opens nothing and says nothing.**
Added 2026-08-10 by Phase 3 Task 4, and it is narrow rather than theoretical. `isTheAwaitedFork` (now
`isTheAwaitedStart`, `internal/ui/starts.go`, 2026-09-29) opens the fork's conversation in every state a running daemon can report *except* `ended`, because a
pane with no process behind it is the empty conversation with a working-looking header
`cmd/wake.reattach` exists to prevent. A fork that **failed** to start is covered — the daemon sends
a `FrameError` addressed to the fork's own id, which clears the wait and prints why. What is left is
a fork that started, exited cleanly, and was first reported after that: `App.pendingFork` (now `App.pendingStarts`) stays set,
so ⌃F looks like it did nothing beyond its own "forking @alex…". The fix is a third arm saying the
fork ended before it could be opened; it was not built because the sentence is a decision and this
task's brief did not ask for one.

*Widened 2026-08-10 by park/wake Task 2: `parked` joins `ended` in that arm, for the same reason and
with the same residual.* A fork first reported parked opens no pane and stays in `pendingForks` (now `pendingStarts`; `/resume` shipped and this cell is still unanswered),
which is the entry above with one more way in. Two things separate it from the ended case and both
argue for taking them together rather than separately. It is **rarer** — it needs somebody to park a
session the daemon has only just started, in the window before the first report reaches this
client. And its answer is **different**: an ended fork's sentence is "it ended before it could be
opened", while a parked one's is "it is parked, and here is how to bring it back" — which is a
sentence `/resume` has to exist for. **So whoever builds `/resume` owns this cell**, and the choice
they are actually making is whether a parked pane opens at all: a composer over a dead process is a
dead end today and stops being one the moment there is a key that revives it.

**Park — the room has no account of a parked agent beyond its glyph and its rank, and that is spec
§6 rather than an oversight.** Added 2026-08-10 by park/wake Task 2.
`2026-08-10-lifecycle-and-restore.md` §6 lists *"what a parked agent looks like in the room and the
sidebars"* under what it does not settle, so this task took only what a guard demanded (the
attention rank, the roster glyph, the fork-arrival cell) plus routing — `ui.live`, because that is
`core.Resolve`'s input and a wrong answer there spends a turn at every agent `@all` reaches.

*What is deliberately still ended-shaped, with what it costs:*

- **~~`App.endedAgent` does not cover parked~~ FIXED (2026-09-29 audit):** `sendDM` refuses a parked
  agent with `parkedAdvice` before the ended arm (`internal/ui/send.go`'s `parkedAgent` check).
  Original: so a DM open on a parked agent accepts a message,
  writes the frame, and the operator gets the daemon's own `session … has ended` back on the notice
  row. Wrong twice over: it is not an ending, and the local refusal exists precisely so the round
  trip does not have to say it. One line to fix; the sentence beside it (`endedAdvice`) is the part
  that is a decision.
- **`App.noteEnding` does not latch on parked**, so a client whose *own* session is parked keeps a
  live-looking conversation. Not taken because the honest notice says the session was parked and
  what to do about it, and both halves of that are the room's park story.
- **`ui.hangup`'s `reattachedText` needs nothing**, and that is derived rather than assumed: `redial`
  goes through `cmd/wake.liveSession`, which now refuses a parked session above it, so no parked row
  can reach that switch. If reattach ever stops going through `liveSession`, this becomes live.
- **`Fleet.ByName` deliberately still resolves a parked agent.** It skips *ended* because a name goes
  back to the pool when a session ends; a parked one keeps its name claimed, so resolving it is
  correct - it is the same agent, and nothing else can answer to that name.
- **A parked agent can keep a stale `RequestID`.** If the process dies without a turn end, `observe`
  never clears `a.pending`, `snapshot()` still reports it, and `ui.Cards.Reconcile` keys on
  `RequestID` rather than `State` - so an answerable card sits over a dead process and answering it
  gets the daemon's refusal back. The same shape already exists for `ended` rows in `s.recent`, so
  this is one state wider rather than new; it belongs with the composer gate above, because both are
  "what the room says about a session with no process" and both want the same predicate.
- **A fleet of only parked sessions lists as "nothing is running".** `runningSessions` heads its
  listing *running now* and a parked session is not running, so `wake attach` with nothing live
  prints that - correct, and unhelpful for somebody who has sessions and cannot see them. `wake
  status` lists every session with its state, which is the surface that answers it today. Whoever
  gives the listing a second section owns the wording.

**~~Park/wake — nothing in the shipped surface sends `rpc.FramePark` or `rpc.FrameWake`.~~ CLOSED**
by park/wake Task 7 (the rebinding), 2026-08-11, which is exactly where this entry's own closing
condition put it — and **left unmarked until the whole-branch review found it on 2026-08-11**. Task 7
closed the two entries either side of this one with dated notes and walked past the one that states
the falsehood most flatly. `internal/ui/park.go` sends `FramePark` on `⌃C` and `FrameParkAll` on
`⌃Q`; `internal/ui/slash.go` sends `FrameWake` on `/resume`. All three frames have a sender, so
*"the state is producible"* and *"an operator can produce it"* are finally the same claim. The entry
is kept whole below because its last paragraph is the more useful half.

Added 2026-08-10 by park/wake Task 2; widened by Task 3, which added the second frame and no way for
an operator to send it either. No key in `App.key`, no verb in `cmd/wake`, no MCP tool: both frames
are reachable only from a client that writes them, which is what the daemon tests do. That is the
intended shape — the spec is explicit that park is a prerequisite for rebinding `⌃C` and not a
companion to it — but it is worth stating, because *"the state is producible"* and *"an operator can
produce it"* are different claims and only the first is true today. **The task that binds `⌃C`
closes this**, and it is the same task the entry above is addressed to. Note the ordering it
inherits: `wake attach`'s refusal of a parked session names `wake fork` as the only built verb that
reaches the conversation, *because naming a wake verb that does not exist is the legend rule broken
at the shell*. That sentence becomes wrong the day a `wake resume` verb ships, and it is in
`cmd/wake/match.go`.

**And the last sentence is why this entry is worth reading after it is closed: the trigger it set
was too narrow, so it never fired.** The refusal went wrong the day a **`/resume` command** shipped
— Task 6 — not the day a `wake resume` *shell verb* did, and there still is no shell verb, so the
condition being watched for is unmet to this day while the sentence it guarded was wrong for three
tasks. It was found by reading, twice, from two directions: by whoever wrote chapter 7 of the user
manual (`071a0e4`) and independently by the review. A watch written against the mechanism you expect
rather than against the claim you are protecting is a watch that reports nothing while the claim
rots — and `park_test.go`'s guard did worse than not fire, since it forbade the word `resume` in the
refusal and made the correct sentence a build failure. That is rung 7 in
`docs/notes/decisions.md`, and this entry is one of its two instances.

**~~Wake — `replaceParked` must take the row *before* a process is started, and that is a stated
precondition of the task that binds a key to wake, not a note.~~ CLOSED** by park/wake Task 7 (the
rebinding), 2026-08-11 — the task that bound the key, which is where its own ruling put it. The
entry is kept whole below because the argument is what the fix is built on; what closed it is at
the end. Added 2026-08-10 by park/wake Task
3, which found the two survivors by mutating its own work; **re-scoped by that task's review, which
rejected the framing and ruled the fix into the next task.**

Two mutations survive the whole suite. `replaceParked`'s `s.agents[a.id] != was` replaced by `false`
— accept whatever is in the row — and `launch`'s `if replaces == nil` guard around the *second*
`s.names.release`, the one on the failed-`admit` path, made unconditional. Both arms are **live
rather than dead**: each client connection dispatches on its own goroutine, so two `FrameWake`
frames for one id can be in `unpark` at the same time, and the loser reaches exactly those lines.
Neither is deterministically reachable from a test — the window is between `s.agent()` and
`replaceParked`, with a `claude` exec in it.

**Two consequences, and the second is bigger than the first report claimed.**

1. *The transcript hazard.* On that path the loser has **already started a second process on the
   id**, and `resumeSafe` provably could not have seen it: the winner's process may not have existed
   when the loser checked. Two live processes on one id branch the transcript in place with
   last-writer-wins and no error on any wire. *"A refusal, not a lock"* is the right stance for a
   stray `claude --resume` — an operator-owned process Wake never minted, the same trade
   `forkRefusal` makes — and it is **not** the right stance for two wakes Wake itself issues
   milliseconds apart, because Wake owns both sides of that one.
2. *A live `claude` past `wake stop`.* `takeAgents` empties `s.agents` under `s.mu`, and
   `register`/`replaceParked` are its only other writers. With the check gutted, a wake racing
   `beginQuit` re-inserts a **live** agent into a map `shutdown` has already snapshotted — a process
   nothing will ever stop or kill. That is the leak the daemon soak lane's `childCount` exists to
   catch and which no test in the tree reaches.

**Why the deferral is acceptable today and only today:** nothing in `cmd/`, `internal/ui/` or
`internal/mcp/` sends `rpc.FrameWake` at all, so the product cannot produce one wake, let alone two.
It becomes reachable in the same change that binds a key — a double keypress or an impatient retry
is exactly the shape.

*So this is a precondition of that task, in the same sentence as "nothing sends the frame yet":*
**binding a key to wake is the change that makes this reachable, and the row-before-process fix
lands there or the key does not.** It is an `admit`-before-`Start` reordering rather than a
test-only hook — take the row, then start the process, and release it if the start fails. The
name-release guard is the lower-stakes companion and rides along with the same fix. The loser's
error text goes with it too: today it is *"session … already exists"*, which is the spawn sentence.

> **CORRECTION, 2026-08-11 — one sentence of the premise above expired, and the ruling is
> untouched.** Park/wake Task 6 (`/resume`) makes `internal/ui/slash.go` the only non-test writer of
> `rpc.FrameWake` in the tree, so the paragraph beginning *"nothing in `cmd/`, `internal/ui/` or
> `internal/mcp/` sends"* is **now false as written** and is kept above only so this correction has
> something to correct.
>
> **What did not change is reachability, which is what the deferral actually rests on.** `/resume`
> writes a wake only for an agent the daemon reported `rpc.StateParked`, and **nothing shipped can
> produce that state**: `FramePark` and `FrameParkAll` still have no sender, so `parked.json` is
> never written and `restoreParked` restores nothing. `parkedAgents()` is empty on every real fleet,
> every `/resume` lands on `noParkedSessions`, and no operator action reaches `unpark` at all. It is
> a sender whose guard can never fire. **So the ruling stands exactly as written — the fix lands
> with the key, and the key is Task 7.**
>
> **CORRECTION TO THE CORRECTION, same day.** The first draft of this note claimed *"`/resume all`
> asks for N wakes from one keystroke, and a second `/resume all` typed while the first is still
> landing asks for the same N again — nothing in the TUI serialises them"*. **Both halves are wrong
> on the mechanism, and a wrong mechanism here sends whoever picks the fix up to the wrong place.**
> The race is two wakes of **one** id; `/resume all` is N wakes of N **distinct** ids, which collide
> with nothing. And a second `/resume all` from the same TUI **is** serialised — not by the TUI, by
> the daemon: `serveClient` ranges its connection with `for f := range frames { s.dispatch(ctx, c, f) }`,
> synchronously, one goroutine per connection, and `dispatch` calls `unpark` → `launch`, which runs
> `sess.Start` and `s.admit` inline before returning. Frame N+1 is not read until frame N's wake has
> taken or failed to take the row, so the second wake finds `isParked() == false` and gets *"session
> … is not parked"*. No second process starts.
>
> **The real exposure is two client *connections* waking one id** — two `wake` windows attached to
> one daemon, which is this product's own premise at 15–30 sessions. `/resume all` does make that
> worse, for a different reason than the one first given: it multiplies the ids simultaneously in
> flight, so one pair of windows gets N chances to collide instead of one. Two things narrow it and
> both belong in the fix's head: `resumeSafe` means the loser only loses if its `ps -Aww` completed
> before the winner's `exec` became visible, and `launch` already calls `sess.Stop()` on the loser,
> so the two-process window is bounded rather than open-ended. That is what makes this a hazard
> rather than a certainty.
>
> **The fix itself is unchanged and is a restructure of `launch`** — build the agent, `admit` it,
> *then* `Start`, and roll the row back to `was` on failure — with `register`'s and
> `replaceParked`'s rollback, `forgetLocked`'s roster removal and the concurrent-spawn refusals all
> in its blast radius. Task 6 was scoped to `internal/ui`, so it did not attempt it.

*What closed it, 2026-08-11 (Task 7):* exactly that restructure. `launch` now builds the agent,
`admit`s it, and only then `Start`s — so the loser of two wakes of one id is refused **with nothing
started**, and there is no second `claude` to branch a transcript with. `withdraw` is the one thing
the reorder costs: a launch whose process will not start puts the row back to `was` for a wake and
deletes it for a spawn, which is what keeps *"a failed wake leaves the session parked and named"*
true and what stops a failed spawn leaving a row with no fan-out goroutine behind it — a session
that reports as live forever and that `wake stop` counts. The loser's sentence moved with it:
`admitRefusal` says *"was already brought back by something else"* for a wake and keeps *"already
exists"* for a spawn, because a wake's session existing is what makes it a wake.

Four guards, and the ordering is held statically because that is where it lives:
`TestLaunchTakesTheRowBeforeItStartsAProcess` reads `launch`'s own statement list (and refuses a
`go`/`defer` in front of either anchor, which would keep both lines where they are and destroy the
property); `TestAWakeThatLosesTheRowForItsIdStartsNoProcess` drives the loser's exact state through
`launch` with **no `claude` on PATH at all**, so a refusal naming the row proves `Start` was never
reached and an exec failure proves it was; `TestReplaceParkedTakesTheRowItReadAndRefusesAnyOther`
is the direct negative the gutting mutant survived for want of — nothing had ever called it with a
row it should refuse; and `TestALaunchThatCannotStartPutsTheRowBackAndKeepsTheEnding` holds the
rollback and the remembered ending `admit` drops on the way in. All four were verified by mutation
— the gutted check, an unconditional name release, no rollback, a rollback that forgets the ending,
and the spawn sentence on the wake path each go red.

**What is *not* closed by it, and it is a different race with the same smell.** A **fresh spawn**
that wins the map race after `takeAgents` has already snapshotted the fleet still starts a process
`shutdown` will never stop — the window is between `maySpawn`'s `stopping` check and `register`, it
predates this change, and the reorder neither widens nor narrows it. Closing it is an `admit` that
refuses once the fleet has been taken, which the reorder makes *cheap* for the first time (the
refusal now happens before there is a process to stop). Not attempted here: it is a shutdown-path
change with its own blast radius and it is not the hazard the key made reachable. See the entry
below.

**~~UI — `⌃C` and `⌃Q` both report on the keypress, before anything has confirmed the write.~~
FIXED (2026-09-29 audit):** ⌃C's promise moved to the report (`parkConfirmed` via `parkArrived`), and
⌃Q writes a `FrameStatus` behind `FrameParkAll` and waits for it (`internal/ui/park.go`). Added
2026-08-11 by Task 7's review.

`park` writes *"parking @alex — /resume alex brings it back"* and `parkFleet` writes *"parking N
agents…"* as the key is pressed. If the write is refused — a full input queue, which the daemon
answers with *"session X is not reading its input"* — the park never happens and the error frame
lands on the notice row *after* the optimistic line. The operator sees both, in that order, on one
row that holds the newest.

*Blocks:* nothing, and it is consistent rather than a slip: `⎋` reports the same way, for the same
reason — a key that says nothing is the one outcome this project treats as worse than a refusal, and
the confirmation is a status push that may be some time coming. The failure is visible and
recoverable, which is what keeps it a note.

*Why it is written down:* `⌃Q`'s version has the same shape and a worse consequence — the window is
already closing, so the error frame has nowhere to land at all. The hedge in `parkingFleet` covers
the grace, not a refused write. Whoever gives the notice row a pending state should take both.

**~~Daemon — the soak lane sends no `FrameWake`, so it does not exercise the wake path it is credited
with.~~ FIXED (2026-09-29 audit):** `wakeSome` and `raceWake` in `internal/daemon/soak_test.go` send
`FrameWake` in the lane, under the `soak` tag. Added 2026-08-11 by Task 7's review.

`internal/daemon/soak_test.go` churns whole lifecycles through a real socket and checks goroutines,
child processes and the roster afterwards — which is what makes it the detector for a leaked
process. What it never sends is `rpc.FrameWake`, so `replaceParked`'s refusal, `withdraw`'s wake arm
and `admitRefusal`'s wake sentence are **not** under it, and Task 7's report credited the lane with
covering the `launch` reorder more broadly than it does. The reorder's own guards
(`launch_test.go`) do cover those; what is missing is the same paths under `-race` at churn.

*Blocks:* nothing today. It is an evidence gap rather than a defect, and it is written down because
the claim was made once and would otherwise be inherited.

*The fix:* a park-then-wake in the soak's lifecycle loop, which is a handful of lines and needs the
fake `claude` to survive a resume. Not attempted in the fix round because a soak change that flakes
is worse than a soak that covers less, and this one runs for 30s in every review.

**Daemon — a spawn that wins the map race after `takeAgents` starts a process nothing will stop.**
Added 2026-08-11 by park/wake Task 7, which found it while closing the entry above and deliberately
did not fix it.

`maySpawn` refuses a spawn once `s.stopping(ctx)`, and `shutdown` empties `s.agents` through
`takeAgents`. Nothing makes those one step. A spawn that passed `stopping` and then reaches
`register` **after** `takeAgents` has snapshotted the fleet is admitted into a map that is no longer
read, and `launch` then starts a `claude` that `shutdown`'s grace, its kill and its roster clear all
walked past — the leak the daemon soak lane's `childCount` exists to catch, and which no test in the
tree reaches. It is the same shape as the `replaceParked` hazard and it is **not** the same race: it
is the *fresh spawn* path and it predates Task 3.

> **CORRECTION, 2026-08-11, by Task 7's review — this entry's first draft said the reorder "neither
> widened nor narrowed it", and that was right about the sub-case above and wrong as a general
> claim.** Before the reorder, an agent in `s.agents` had **always already been `Start`ed**, and
> `shutdown` is built on that invariant. After it, the invariant is false for the width of an exec,
> which creates a **second** sub-case that could not exist before: `admit` puts the agent in the
> map, `shutdown` snapshots it and calls `stop()` — which reaches `core.Session.Stop` on an
> unstarted session, sets `stopped` and returns nil, **a graceful stop consumed and lost** — and
> `launch` then execs anyway, because `Start` read `s.cmd != nil` and not `s.stopped`. Nothing would
> ever close that process's stdin, so `waitForAgents` would stall the whole grace, `kill()` would
> SIGKILL it mid-turn, and `kill` clears the park flag — so under `⌃Q` that session would be
> **dropped from the park book**, which is the one outcome the whole park design exists to prevent.
>
> **Closed in the same round, by one line in `internal/core/session.go`**: `Start` now refuses a
> session that has already been stopped. That turns the path benign rather than merely narrower —
> `Start` fails, `withdraw` puts the row back, the client gets an error frame, and nothing is
> exec'd, stalls or is killed. `Send` already read `stopped` through `writer`; `Start` was the only
> lifecycle entry point that did not, and `Stop` is idempotent by design.
> `TestStartRefusesASessionThatWasStoppedBeforeItStarted` counts the exec seam rather than reading
> the error, because `err != nil` is not the claim.
>
> **What is still open is only the original sub-case**, below: a fresh spawn admitted after
> `takeAgents` starts a process that shutdown never sees. The `Start` refusal does not close that
> one — nothing stopped that session, so there is nothing for `Start` to refuse.

The wake path is already closed by that reorder for a reason worth stating, because it is not the
same reason: `replaceParked` refuses a row that is no longer `was`, and an emptied map is not `was`,
so a wake racing a shutdown is refused rather than admitted.

*The fix:* make `admit` refuse once the fleet has been taken — a flag written under `s.mu` in
`takeAgents` and read under the same lock by `register` and `replaceParked`. **The reorder is what
makes it cheap**: the refusal now lands before there is a process, so it costs an error frame rather
than a `sess.Stop()` on something that has already started. It is a shutdown-path change with
`beginQuit`, `waitForAgents` and every restart test in its blast radius, which is why it is written
down here rather than smuggled into the task that bound a key.

> **CLOSED 2026-08-20, branch `fix/daemon-review`, as prescribed above** — `s.taken`, written in
> `takeAgents` under `s.mu`, read by `register` and `replaceParked` under the same lock, with
> `admitRefusal` answering "the daemon is shutting down". See the entry under heading 4.

**~~Park — a parked session does not survive its daemon.~~ CLOSED** by Phase 3 Task 4 (the park book), 2026-08-10.

**Park — a parked session does not survive its daemon, and Task 3 did not change that.**
Added 2026-08-10 by the review of park/wake Task 2, and it is the entry that task should have
written and did not. **Re-addressed 2026-08-10 by Task 3, which built the wake verb and deliberately
did not build the record**: `rpc.FrameWake` brings back a session *this* daemon is still holding, so
it reads `s.agents` and needs nothing on disk. Spec §4's *restore on start* — "if `⌃Q` parked the
fleet, the next `wake` can offer to wake it" — is the half that needs the durable record, and it is
still unbuilt. **Now addressed to whoever builds that.**

Measured: park a session, send `FrameQuit`, and `daemon.Status(socket)` answers
`Running: false, Sessions: []` with the roster file gone. `completePark` removes the roster record
(a parked session is not an orphan and must not be reaped) and `takeAgents` empties `s.agents` on
shutdown, so **the id — the one thing park exists to preserve, and the thing `--resume` needs — is
exactly what is lost.** The transcript stays on disk, so nothing is destroyed; what is gone is
Wake's knowledge of which id to hand back.

This is correct **scope**: spec §4 puts the durable record in the restore task, and says the roster
is the wrong home for it — *"nothing turns a roster record back into an agent … Restore changes
that, so it needs its own record with its own argument."* What was wrong is that `CLAUDE.md` said
park "keeps the id" with no lifetime on it, which is the legend rule read backwards: a doc claiming
a behaviour that does not exist is what the next implementer builds on. The sentence now says *for
as long as the daemon lives*.

*What closed it:* the park book — `internal/daemon/parkbook.go`, a record whose reader turns an
entry back into a `--resume`, which is the thing `roster.go` deliberately is not. `CLAUDE.md`'s
registry paragraph was rewritten in the same change, exactly as §4 requires, and it says which half
of the old argument survives: nothing turns a *roster* record back into an agent and nothing was
added to `loadRoster`'s consumers, and a second file does turn a *parked* record back into one.

**One half of the qualifier is now a decision rather than a gap.** After a `wake stop` a parked
session still leaves no trace, because the quit verb clears the book — spec §2 makes stop the one
ending there is no way back from. A daemon that is signalled parks the fleet like `⌃Q`, and one that crashes
hands it on through `parkready.json` (BUG-53, 2026-10-21). `⌃Q` therefore has to arrive as its own kind rather than as a quit, and that is the task
that binds it.

*Closed on the daemon side 2026-08-11 by Task 5:* `rpc.FrameParkAll` is that kind, `daemon.quitVerb`
is why the daemon is ending, and `shutdown` writes the book before it closes its clients. What is
still open is the key — see the entry directly below.

**~~`⌃Q` has no key, and neither has anything else that reaches park, wake or park-all.~~ CLOSED
(2026-09-29 audit):** ⌃C sends `FramePark`, ⌃Q⌃Q `FrameParkAll` and `/resume` `FrameWake`
(`internal/ui/park.go`, `resume.go`); the struck entry above records the same close. Added
2026-08-11 by park/wake Task 5, and it is the same sentence Task 2 wrote about `FramePark`, now
covering three frames instead of one.

`rpc.FramePark`, `rpc.FrameWake` and `rpc.FrameParkAll` are all served by the daemon and **nothing
in `cmd/`, `internal/ui/` or `internal/mcp/` writes any of them**. So the whole of park/wake is
reachable today only from a client that composes the frame itself, which in practice means this
package's own tests. *"The state is producible"* and *"an operator can produce it"* are different
claims and only the first is true.

That is deliberate scope — the lifecycle spec's §2 makes the rebinding wait on the machinery, in
that order, and the key choice is itself constrained: `⌃O ⌃X ⌃Y` are the only unshadowed keys left
and one of them is owed to next-blocked when deferred I7 reclaims `⇧⇥`. Whoever binds `⌃Q` inherits
two things from this task rather than one:

- the client half of the verb, including what the TUI does between the keypress and the daemon
  hanging up — `⌃Q` blocks for the length of the shutdown (up to `quitGrace + shutdownWait`), and a
  terminal that looks frozen for thirty seconds is the failure `wake stop`'s wait already exists to
  avoid.
- **the `replaceParked` row-before-process fix**, which is a stated precondition of binding a key to
  *wake* and is recorded above. `⌃Q` does not make it reachable — it starts no process — but the two
  land in the same surface.

**A park that could not be written down is in the daemon's log and on no operator surface.** **CLOSED 2026-08-24 (daemon/Tier-1) — PR #99 (`fix/park-writedown-visible`):** `warnUnbooked` broadcasts a `FrameError` naming the session from both `parked.add` failure arms (`completePark`/⌃C and `bookParked`/⌃Q). Tier-2 (rendering it through ⌃Q teardown) remains, owned by the ⌃Q task. Added
2026-08-11 by park/wake Task 5's fix round, from its review (m1).

`bookParked` reports a failed `parked.add` with `logf` and carries on, so an operator who parks
twenty and is offered nineteen back learns which one went missing by opening `~/.wake`'s log. The
surface exists at that moment and is deliberately unused: `bookParked` runs **before**
`closeClients`, so every client is still attached and `s.broadcast(errorFrame(a.id, …))` would
reach them.

Not used because the client half does not exist — nothing renders a fleet-park failure, and a TUI
about to be handed an EOF may not draw one it receives — so the frame would be a promise made in
prose, which is the failure mode this project has a ruling about. **The decision belongs to the
task that binds `⌃Q`**, in the same change as the key: decide whether a park that could not be
written down is announced to the attached clients before they are closed, and if so what the room
does with it while it is closing.

**~~The daemon soak lane does not exercise `quitPark`, and the reason is not the one first written
down.~~ FIXED (2026-09-29 audit):** `TestSoakParkAllLeavesAFleetToComeBackTo`
(`internal/daemon/soak_test.go`) parks a live fleet with `FrameParkAll` in its own test, as prescribed. Added 2026-08-11 by park/wake Task 5's fix round, correcting its own report (review m3).

What the review proposed is one frame — swap `reader.send(rpc.Frame{Kind: rpc.FrameQuit})` for
`FrameParkAll` at the end of `TestSoakDaemon` — and **it would exercise nothing**. The lane asserts
`live(reader.status())` is empty *before* it parks anything ("or the shutdown path is what is being
measured rather than the churn"), and `parkSome` then spawns a fixed handful and parks each one
serially. So at the moment the quit verb is sent the fleet is N **already-parked** agents with no
processes behind them: `beginPark` refuses each (they are parked), `bookParked` finds every id
already in the book and writes nothing, and no session is parked on the way out at all.

The earlier justification — *"`bookParked` starts no goroutine and holds no resource"* — was about
the wrong half, and the review is right about which half matters: under `quitPark` **every agent
takes `retire`'s `completePark` branch instead of the ordinary ending branch**, simultaneously, on
N fan-out goroutines, racing `shutdown`'s kill loop and `bookParked` on `Serve`'s goroutine. That
is the concurrency this task exists to make safe and it is exactly what the lane's goroutine and
child detectors are for.

**What a real `quitPark` phase costs**, and why it is not one frame: it needs a *live* fleet at
shutdown, which means spawning a batch after the churn drains and ending on `FrameParkAll` — and
the closing assertion inverts, from *"the park book after `wake stop` is empty"* to *"it holds
exactly the fleet that was parked"*. That is a **stronger** assertion and the book has never had
one at fleet scale, but it costs the existing one, because a daemon quits once. Two endings need
two daemons. Do it in the task that binds the key, where the frame has a producer.

**A message queued for an agent can lose its race with a fleet-wide ending, and `⌃Q` inherits that
from `wake stop` rather than adding it.** Added 2026-08-11 by park/wake Task 5.

`dispatch` routes `FramePark` through the agent's own input queue precisely so a park lands *behind*
the messages already queued for it — *"finish what I have given you, then park"*. `FrameParkAll` is
not addressed to any agent, so it is on no queue: it records the verb, the accept loop ends, and
`shutdown` stops every session directly from `Serve`'s goroutine. A `FrameSend` still sitting in an
agent's `in` channel therefore races that agent's stdin closing, and loses roughly always.

`FrameQuit` has always behaved this way and nothing has ever complained, because `wake stop` is a
shell command typed after the typing is done. `⌃Q` is a keystroke inside a composer, which is a
different ergonomic: the realistic sequence is *↵, ⌃Q*, and the message may not have been queued
long enough to be written. **What would close it** is draining each agent's input queue before the
stop rather than after — an `a.drain()` on the input goroutine, bounded, ahead of `beginPark` — and
what makes it a decision rather than a bug is that the bound is a guess about how long a fleet-wide
quit may take. Recorded here so the task that binds the key can decide it with the composer in
front of it.

**Park — a parked agent's `submit` refuses with "session … has ended".** *(2026-09-29: the client gate
exists now - `sendDM`'s `parkedAgent` arm and `App.live` - but `agent.submit`, now in
`internal/daemon/apply.go`, still says "has ended"; still open.)* Added 2026-08-10 by
park/wake Task 2, and it is one string rather than a mechanism: `agent.submit` selects on `a.gone`,
which a park closes exactly as an ending does, so the sentence is the ending's. Correct about what
happened to the process and wrong about what happened to the session, on the one surface an operator
reads when a message does not go. Whoever gives park a client-side gate should fix it at the same
time, because that gate is what stops the frame being sent at all.

**Park — nothing evicts a parked entry from `s.agents`, and the soak lane is where that bites
first.** Added 2026-08-10 by the review of park/wake Task 2 (M5), sharpened by trying to soak it.

The retention is deliberate and stated: `holds` has to keep refusing a respawn under a parked id,
because two live processes on one id branch the transcript silently. So the map grows with
"sessions ever parked", which for a human pressing ⌃C is nothing. **Spec §6 is what makes it a
question**: it leaves open whether the pool parks *automatically* under a live cap, and an automatic
parker is one that runs all day.

*Narrowed 2026-08-10 by park/wake Task 3, and only narrowed.* A wake now **replaces** that row
(`replaceParked`) rather than adding beside it, so park-then-wake is flat rather than growing — which
is the shape an operator actually produces. What still grows is a session parked and never woken, and
that is the case the automatic parker makes routine. The daemon soak lane parks and does not wake, so
nothing measures the flat shape either; the lane's park phase is deliberately bounded and outside the
churn for the quadratic reason above, and a wake phase would inherit that constraint.

*Measured while adding park to the daemon soak:* parking inside the churn loop makes the lane
quadratic in its own duration, because every parked row is serialised into every status reply and
the workers poll status. The park phase that shipped is therefore **bounded and outside the churn**
— it proves a parked process is gone and stays gone across a shutdown, which is what `childCount`
is for, and it deliberately does not measure retention. *What closes it* is deciding what a parked
row's lifetime is, which is the same decision as the park book above: an entry that can be
reconstructed from a durable record does not need to be held in memory forever.

*Narrowed again 2026-08-10 by Task 4, and again only narrowed.* The durable record now exists, so
the second half of that sentence is available for the first time: a parked row **can** be dropped
from `s.agents` and rebuilt from `parked.json`. It is not, and deliberately — `holds` refusing a
respawn under a parked id is what stops two processes reaching one transcript, and that check reads
the map rather than the file. Nothing has changed about the growth; what has changed is that the
fix is now cheap. Note the restore makes the shape visible for the first time too: a daemon that
starts with a hundred entries in the book puts a hundred rows in every status reply, which is the
same quadratic the soak lane's park phase was moved out of the churn to avoid. *(2026-09-29: a
daemon no longer restores the book into `s.agents` (`6ca7e6b`), but `fleet()` lists it as
`rpc.Status.Parked` in every report, so the growth is unchanged.)*

**~~Park — the daemon soak lane cannot run more than one client.~~ FIXED** in park/wake Task 2's
fix round, and recorded because of how it hid. `soakClient.oneLifecycle` asked for the literal name
`"soak"` on every spawn, and `nameRegistry.claim` **refuses a requested name that is already held** —
so with more than one concurrent client every lifecycle after the first was refused, its session
"never appeared", and the worker waited out the full 30s `soakStep`. Measured on the committed tree
at three clients over two seconds: **2 of 9 lifecycles failed**; at the advertised twenty it is most
of the run. The lane was *red*, not slow.

Nothing caught it because the Makefile's guard asks only that `TestSoakDaemon` **exists** under the
tag — which is the check added when this target was a green no-op, one step short of the check it
needed. The fix is one line each in `oneLifecycle` and the new park phase: send no name and let the
daemon draw from the pool, which is what production does for bare `wake`. After it, 20 clients under
`-race` for 10s: 164 lifecycles, 0 errors, goroutines flat, `children before 1, after 1`.

**~~Park — the `!= rpc.FrameStop` exemption in `agent.apply` is dead, and adding park to it was
deleted rather than shipped.~~ CLOSED 2026-08-20**, branch `fix/daemon-review`: the
condition is deleted (the apply family now lives in `apply.go`), and `noteUnreachable`'s own guard
is the single answer to "was this session stopped" — which is exactly the close this entry
prescribed. Added 2026-08-10 by park/wake Task 2, which found it by mutating its
own work. `noteUnreachable` returns early when `a.stopped` is set and `agent.stop()` sets it before
the call that can fail, so a failed stop - or a failed park - can never reach it. Narrowing the
exemption back to stop alone left the whole package green, which is the mutation saying the arm
cannot fire. Left as it was because it is pre-existing, behaviourally identical, and deleting it is
a change to the stop path rather than to the park path. *What closes it* is deleting the condition
and letting `noteUnreachable`'s own guard be the single answer to "was this session stopped".

**`make lint` does not check formatting, and nothing else does either.** Added 2026-08-10 by the
review of park/wake Task 2, which found `internal/ui/roster.go` failing `gofmt -l` on a merged
commit: a map entry lost its alignment when a new key and its comment landed between two others.
`.golangci.yml` is `default: none` with seven linters named (eight now, 2026-09-29) and **no
gofmt-family member**, and CI
runs `make` targets rather than a second list — so nothing in the repository reads formatting.
Anyone with format-on-save then produces a spurious diff in a file they did not mean to touch.

*What closes it* is one line, and the choice is which: `gofmt` or `gofumpt` in the `enable` list, or
a `gofmt -l` step in `make lint` that fails on non-empty output. The linter is the better home —
`make lint` is the contract and CI already runs it — but adding one to `enable` is a decision about
this repository's formatting standard rather than a tidy-up, which is why it is here and not done.
**Note the config's own warning applies**: validate with `golangci-lint config verify`, because
`run` accepts an unknown key in silence.

**~~Restore — a TUI that attaches without spawning does not see the parked fleet for up to 30s.~~
FIXED** in Phase 3 Task 8, by the first of the two routes it named, and recorded because the choice
between them was the whole of the entry. Added 2026-08-10 by Phase 3 Task 4. `restoreParked` runs
before the accept loop, so the rows are in `s.agents` the instant a client can connect — but a client
only learns about them when it is handed a `Status`, and **`ui.App` never writes `FrameStatus`** (that
is deliberate: it wants only "is my session ended", and it can therefore read replies and pushes
without telling them apart). Every path into the TUI spawned or forked first, and that reply carries
the whole fleet, so nothing was wrong until the path that opens the room over an existing fleet with
no spawn existed — spec §3's bare `wake` — which would have shown an empty room until the liveness
tick, clamping to **30s**, noticed the restored rows were unreported and pushed.

*What closed it:* `cmd/wake.conversationOnly` writes one `rpc.FrameStatus` on its own connection and
consumes the reply through `awaitFleet`, **before the model exists**, and hands the model the seed and
the stream afterwards. So the invariant is untouched rather than traded away: `ui.App` still never
asks, which is what lets it fold a reply and a push without telling them apart. The reply is also
where the restore offer's names come from, so the two halves of this task read one report rather than
two. The daemon-pushes-once alternative was not taken, for the reason the entry gave — it changes
"nothing here starts a process, so the hello is as immediate as it was", and this route changes
nothing at all.

Note the one property that did **not** come free: `awaitFleet` has to take a `FrameStatusReply` and
never a `FrameStatusPush`, because a push announcing another client's state change can be sitting in
the socket already and seeding from it would open the room on a report assembled before the question
was asked. That is `daemon.Status`'s own rule arriving on a connection it does not own, and
`TestAwaitFleetTakesTheReplyAndNotAPushThatCameFirst` is what holds it.

**~~Restore — `restoreParked`'s `!s.register(a)` arm cannot fire, and is kept as a stop rather than a
guard.~~ SUPERSEDED 2026-09-29**: there is no `restoreParked` left in the tree (only comments name
it) — a daemon restores nothing (`CLAUDE.md`), so the arm went with the restore. Added 2026-08-10 by Phase 3 Task 4. `s.agents` is empty until the accept loop runs and the
book is keyed by id, so `records()` hands out one row per id and the registration always succeeds.
`register`'s answer is taken anyway because discarding it would leak the name just claimed, and
because moving the call anywhere but before the accept loop makes the arm live — which is the same
treatment `numberedLocked`'s bound gets and is stated in the code as such. This project deletes
guards no input can reach; this one is a `bool` the compiler will not let go unread, so the honest
move was to say what it is. *What closes it:* nothing, unless restore ever runs twice or later.

**Restore — `daemon.FleetOnDisk`'s roster-wins arm is reachable only through a failed roster write.**
Added 2026-08-10 by Phase 3 Task 4. The two lists are disjoint by construction: `completePark`
removes the roster record in the same call that writes the book entry. They overlap only if that
removal fails and the write succeeds, which `completePark` logs and carries on from — so the `seen`
map is real defence against a real (if rare) disk error and there is no test that reaches it,
because manufacturing it means a live process whose pgid is in the roster *and* an entry in the
book. *What closes it:* a test that writes both files by hand with a live bystander's pgid in the
roster half, which is about ten lines in `parkbook_unix_test.go` and was not worth the round here.

**Restore — `parkedCount`'s value space is not closed, and neither is `runningCount`'s.**
Added 2026-08-10 by Phase 3 Task 4. Both are `cmd/wake` counters keyed on `SessionStatus.State`, and
a deletion mutant of either dies immediately. A **narrowing** keyed on another field's value —
`s.State == rpc.StateParked && s.Name != ""` — survives every test, because every fixture in the
package names its sessions. That is rung 3: no finite sample of values closes a value space, and the
close is a static assertion that the function reads nothing but `State`. It was not written here
because the stakes are a display count and a branch in one sentence, against a guard of the size
`forkRefusal`'s took. *What closes it:* one AST scan in the shape of
`TestForkRefusalReadsNothingButTheStateAndWhoTheSentenceIsAbout`, covering both counters at once.

**Restore — two spellings of one UUID are two sessions, and the park book now makes that durable.**
Added 2026-08-10 by Phase 3 Task 4, and it is `decisions.md`'s *"a guard is only as strong as the
equality it uses"* arriving in a third place. `mintedByWake` is `uuid.Parse`, which reads six
spellings as one UUID; `s.agents`, `holds` and now `parkBook.held` are all keyed on the **raw
string**. So a client that spawns `A11A…` and another that spawns `a11a…` get two live sessions over
one transcript, and both are refused nothing. That is pre-existing and unchanged by this task — what
*is* new is that the collision now survives a restart, because both rows go into the book under two
keys. *What closes it:* keying `s.agents` on the parsed UUID where the id is known to be one, which
is the same fix `core.sameSession` already made one layer down. **The process fence is string-keyed too**
(`core.HoldsSession`, BUG-121): a hand-typed `claude --resume a11a… --fork-session --session-id A11A…` writes the
parent's own file on a case-insensitive disk and holds nothing here (`identityArgs` refuses to build it).

**Park — forking a parked parent and then waking it is an unrecorded composition Wake now permits.**
Added 2026-08-10 by park/wake Task 2. `forkRefusal` allows a parked parent, on the strongest
evidence in the corpus - `2026-08-09-resume-fork-findings.md` §10, *"every fork here resumed a parent
whose process had already exited"*. What no recording covers is
`2026-08-10-live-fork-findings.md` §12's *"forking a session that another process is also
`--resume`-ing"*, which it calls the nastiest composition available, and a wake of a parked parent
while a fork of it is starting is exactly that shape. **Since BUG-121 (2026-12-29) a wake is no longer
refused for a fork of the parent, from the fork's start on** (`core.HoldsSession`: a fork reads its parent and
writes its own id, so it is no holder of it), which makes this composition one Wake no longer
even narrows - the same accepted risk as the entry below. Nothing says a fork has finished reading its
parent (`init` is per turn, and its own transcript appears only at its first prompt), so a fork not yet prompted cannot be told from one that has copied. *What closes it is a
recording, not code* - one process forking a transcript while a second resumes it - and a recording needs a real
`claude`.

**Fork — Wake does not stop a parent taking a turn while a fork of it is running.** It cannot: the
operator owns the parent's composer. This is `2026-08-10-live-fork-findings.md` §12's third bullet
and it is **unrecorded**, so what Wake does instead is refuse the states it can see and say, on
every confirmed fork, that a fork is a snapshot — which is the entry above, now closed. *What closes
this one is a recording, not code* — one process holding a fork open while its parent takes a turn.

**Fork — forking a parent that is mid-turn is refused, and the refusal is a stand-in for a
recording.** `forkRefusal` says no to `working`, `blocked` and `silent` because those are §12 items,
not because they are known to be unsafe. A recording that settles what a mid-turn fork inherits is
what would let any of them be allowed, and it is one cheap process per state.

**Fork — the AST scans in `internal/ui/forkguard_test.go` are `cmd/wake/forkguard_test.go`'s, spelled
twice.** Added 2026-08-10 by Phase 3 Task 4. Both derive the reachable session states from
`daemon.agent.stateLocked` and both read `rpc`'s constant block, and a Go test helper cannot cross a
package boundary without an exported support package that ships in the binary. Left as two copies
with a comment in each pointing at the other, because the alternative is a new non-test package
whose only consumer is a test. **If one is ever fixed, fix both** — they are answering the same
question about the same two producers.

**Fork — `TestTheKeysTheLegendNamesAreTheKeysBubbleteaReports` is a hand-written list of 8 of the 11
legend entries.** *(Now 21 hand-written cases, 2026-09-29; ⎋⎋ is probed in `escprobe_test.go` and ⌃C
is the probe's own sentinel, so only ⇞⇟ is unprobed. Still not derived from `legendKeyNames`.)* Added 2026-08-10 by Phase 3 Task 4, which added `⌃F` to it and left the shape
alone. `⌃C`, `⎋` and `⇞⇟` have never been probed against bubbletea's decoder. The list is exactly the
"hand-written list standing in for something the code already declares" this project keeps naming:
it could be derived from `legendKeyNames`, which already maps every glyph to its `tea.Key…`, if the
byte sequence for each were carried there too. Not done here because widening past what was asked is
this project's other named failure mode, and because the three unprobed keys are the three least
likely to move.

**Also from Task 3, and it is one line of test hygiene rather than a feature: six** pre-existing
tests in this package call `run(...)` without setting `WAKE_SOCKET`. `cmd/wake/reattach_test.go` —
`TestAttachWithNoIdAsksRatherThanGuessing`, `TestAttachWithTwoIdsIsRefused`,
`TestTheOtherVerbsStillTakeNoArguments`, `TestAMistypedVerbIsRefusedRatherThanSpawning`; and
`cmd/wake/identity_test.go` — `TestNewTakesAtMostOneName`, `TestTheUsageNamesTheVerbThatCreatesAnAgent`.
`daemon.SocketPath()` (now `daemon.FleetSocketPath(fleet)` in `run`, 2026-09-29) calls
`os.MkdirAll` on `~/.wake` before the verb switch, so **every** `run()`
without `t.Setenv` does it regardless of verb, and `go test ./cmd/wake` creates that directory on
whoever runs it. `TestUnknownCommandsAreRefused` sets `t.Setenv(daemon.SocketEnv, tempSocket(t))`
with a comment saying exactly this, and Task 3's new tests copied it. The six were left alone
because widening past what was asked is this project's named failure mode, and the fix is six
identical lines whenever somebody is in those files.

*The count was four in the first draft of this entry, which is the failure this file's own header
warns about and which Task 3's report had invoked two paragraphs earlier* (`decisions.md`: **a
number in a comment that nothing asserts is wrong by default**). Verified empirically both times
it was written, by running each set under a `HOME` of its own and listing what appeared:

```
D=$(mktemp -d); HOME="$D" go test ./cmd/wake/ -run '<the set>' -count=1; ls -a "$D"
```

The tests Task 3 itself added create nothing outside their temp directories, checked the same way.

**Phase 3 — `liveSession`'s orphan arm cannot fire either, for exactly the reason `forkParent`'s
could not.** Added 2026-08-10 by Phase 3 Task 3's fix round, and left rather than taken.

`rpc.StateOrphaned` is produced only by `daemon.FleetOnDisk`, which is what `daemon.Status`
returns **when the dial fails** — so it arrives only on a report whose `Running` is false, and
`resolveSession` refuses that above with a sentence about the fleet. `daemon.fleet()` is the sole
writer of `Running: true` and its rows come from `agent.stateLocked`, which cannot return the
state. So `case rpc.StateOrphaned:` in `liveSession` is dead in the same way, with a comment that
reads as a live rule, and **no test reaches it** — `TestAttachSaysSoWhenTheDaemonDiedLeavingAgentsBehind`
drives the roster path, which `resolveSession` refuses first.

*Not taken here* because it is pre-existing code this task only relocated, and because deleting it
is a behaviour question about `wake attach` rather than about fork. *What closes it* is the same
move `forkParent` got: delete the arm, and let `cmd/wake/forkguard_test.go`'s
`TestTheStatesAForkableParentCanBeInAreTheOnesARunningDaemonProduces` — which already derives the
reachable domain from `agent.stateLocked` and fails the day that changes — cover `liveSession` too.
Whoever takes it should check `internal/mcp/tools.go`'s `s.State == rpc.StateOrphaned` at the same
time: it consumes the same two-path `daemon.Status`, so it is reachable there and **is** live code.

**Phase 3 — `internal/daemon/spawn.go` is at 523 lines and the seam is in its own header.**
*(Re-counted 2026-09-29: the fan-out half left in `fdef9c5` — `fanout.go`, with the watchdog in
`watchdog.go` — yet `spawn.go` is back at **785** of the 800 max, so the next starting verb splits it
first.)* Added
2026-08-10 by Phase 3 Task 2 (the fork verb), and it is the sibling of the `session.go` item below.

Fork took the file from **395 to 523** against the 800 hard max, and well past the project's
200–400 typical band. It is nowhere near crossing, so **do not split it now** — the same reasoning
that says park/wake owns `session.go`'s split applies here: there is no failing test behind a
refactor and moving code mid-feature is a change with no guard.

**The seam, so it is not rediscovered:** the file's own header already says it is three subjects —
"Starting a session, fanning its events out to every client, and retiring it when it ends. Also
the watchdog". The cut is at `fanOut`: everything from `fanOut` through `statesChanged` plus
`sortSessions` — the fan-out, `retire`, `watchLiveness`, `probeQuietAgents`, `suspects`,
`statesChanged` — is **182 lines**, counted from the source on 2026-08-10, and shares no state with
the starting half beyond `s.mu`, which `server.go` owns anyway. That leaves **~341** in `spawn.go`
(spawn, fork, launch, forkSource, forkRefusal, maySpawn, spawnDir, record, register, cwdOrHome),
which is inside the band. Count again rather than believing this sentence.

The trigger to watch for: the next task that adds a starting verb — park/wake's `--resume` path is
one — lands ~40–130 lines in the first half. **Whoever crosses ~650 does the split first and their
verb second**, rather than discovering the file is over the max with the verb already in it.

*Re-measured 2026-08-10 by park/wake Task 2, which put its branch in `retire` and its body in a new
file:* `spawn.go` was **543** and `internal/daemon/park.go` **43**. Park cost `spawn.go` eight
lines rather than the forty the sentence above budgeted, because `completePark` is its own file —
which is the sibling half of the same seam, and worth saying out loud: the file's third subject is
"retiring it when it ends", and park is a *fourth* ending that does not retire.

*Re-counted 2026-08-10 by Task 4, from the source rather than by incrementing:* `spawn.go` **606**,
`park.go` **259**, `parkbook.go` **194**, `agent.go` **674**. The seam held — the restore's own
machinery (`restoreParked`, `parkedAgent`) went into `park.go` and the file format into a file of
its own, so `spawn.go` took none of it and grew only by Task 3's `launch`/`admit` work. **The
number to watch is still `agent.go` at 674** of the 800 max, now the second largest non-test file
in the tree behind `internal/ui/app.go` at 709; the seam there is the liveness policy against the
input queue.

**~~Phase 2 Task 10 — `⌃D` is advertised in the room and bound to nothing.~~ FIXED** (`98eb3f4`).
`ui.openDMHint` still reads `⌃D open DM` on every collapsed reply and `App.key` now has a case
for it: it opens the DM of the agent the roster cursor is on, and otherwise of the first agent in
attention order. `⌃D` also joined `legendEntries`, so the bijection guard covers it from both
sides now rather than only the card surface it was invisible on.

**~~Phase 2 Task 10 — `[a]llow` / `[a]nswer` / `[a]pprove` and `[d]eny` are advertised on every
card and bound to nothing.~~ FIXED** (`98eb3f4`), to both of the prescriptions below.
`internal/ui/cardkeys.go` binds them, read *before* the composer and only when it is empty -
mutation-checked by deleting that condition, which turns
`TestTypingIntoAPaneDoesNotAnswerItsCard` red (named `…IntoTheRoom…` until BUG-2 moved every card
fixture into a conversation - in the room it had stopped being able to go red at all). The answer
key is gated on `Card.Answered()` and
never falls back to `FrameAllow`; an unanswered question hands the rune back to the composer as
the character it is.

Two things the fix had to add that the item did not anticipate, both recorded because they are
now surface:

- **A gated key with no way to un-gate it is the same lie one level down.** `Card.Answered()` is
  false until every question has a choice, and nothing bound `Card.Pick`, so `[a]nswer` would have
  been permanently unreachable. Digits `1`-`9` pick an option for the question the cursor is on
  and advance to the next; the card advertises `[1-N] choose`, and it advertises `[d]eny` *alone*
  until the answer is complete, so the affordance and the gate say the same thing.
- **`[d]eny` sends a fixed reason** (`cardDenyReason`), because the composer has to be empty for
  the key to be read at all and there is nowhere to type one. The reason reaches the model
  verbatim as the tool result and is the one channel for saying what to do instead of retrying
  the identical call, so a typed one is worth having — see the new item below.

**A session with a card outstanding must still not be stopped silently** — **DECIDED 2026-09-29**:
`⌃C` park refuses a blocked agent (`CLAUDE.md`), and `/quit` deliberately does not — `quitAgent`'s
header in `internal/ui/quit.go`: a stop has no wake, so refusing would strand the operator. Original:
the second bullet of
the item above, which nothing in Task 10 closed because nothing in Task 10 stops a session.
`Cards.Len()` is the check and there is no detector to add later: closing stdin on an unanswered
ask ends the turn as a permission-rule denial on a *success* turn, byte-for-byte what a deliberate
deny produces. **Whoever binds a stop verb owns this.**

**~~Phase 2 Task 11 — there is no keyboard-only way to move the focus between the room and the DM,
and `⇥` is the key it would take.~~ FIXED** (`c2e29ec`), to the ruling below and to the brief's
"cycle key between open DMs" in the same binding.

`⇥` is now **next chat**: a ring of the room and every conversation that has been opened, in the
order they were opened. With one open it is a toggle between the two panes; with three it is how
you get between three research sessions. The next-blocked jump moved to **`⇧⇥`**, which the probe
already covered and `keyprobe_test.go` now asserts by byte (`\x1b[Z` → `shift+tab`); bubbles' text
area binds neither tab key, so nothing is shadowed.

*Three things the fix had to settle that the item did not anticipate:*

- **The takeover width.** Below 120 columns the room is not drawn, and a pane that is not drawn
  holding the keys is every keystroke landing in a composer nobody can see. One rule covers it -
  ⇥ focuses the next conversation, and a conversation you focus is one you can see - so at those
  widths focusing the room closes the DM. `resizePanes` carries the same invariant from the other
  side, because the terminal can cross the takeover with the room focused and no key pressed.
- **The ring cannot come off the `dms` map.** Go randomises map iteration, so the same three
  agents would come out in a different order on every press. `App.dmOrder` holds the open order
  beside it, copied on write for the reason `Fleet` copies its own order slice.
- **And it has to shrink as well as grow**, which the first cut got wrong: an id entered on the
  first open and never left — not on `⌃W`, not when the agent ended — while `⇧⇥` opens a
  conversation too, so at 15–30 agents the ring grew on its own as they blocked. Measured at five
  conversations: **five presses of `⇥` to get from the first back to the room**, which is the pane
  whose composer is the only place `@all` is typed. `closeDM` now takes the id out of the ring and
  keeps the transcript in `dms`, so the ring is *what is open* rather than *what has ever been
  opened*, and reopening puts it back at the end. **An ended agent stays in the ring** — its
  transcript is still worth reading, and dropping a row somebody is mid-way through reading is a
  worse failure than a ring one longer.
- **One accent among two composers is worth nothing** - it answers "where do I type" wrongly half
  the time. `Composer.Focused` draws the unfocused one in the ordinary pane border, false by
  default so a room with nothing beside it keeps the accent.

*The legend cost, which the item was right to flag:* 139 columns → **154**. Paid deliberately.
At every width where two panes fit, neither pane was ever wide enough for the whole legend, so
what is on screen is decided by the *order* rather than the length - and `⇥` sits fourth, above
open and close, because with a pane open it is the only way back to the room's composer. **What
an 80-column pane now keeps is `↵ ⎋ ⌃C ⇥ ⇧⇥ ⌃D`**, which drops `⌃W close DM` off the end. That is
survivable rather than accidental: 80 is a takeover width, the DM has the whole pane there, and
⇥ to the room is what closes it - so the behaviour ⌃W names is still reachable and still bound.
Worth re-checking if the takeover threshold ever moves below 80.

*The original item, kept because the ruling in it is the one that was followed:* `⇥` carried the
next-blocked jump because it was the only key bubbletea names that nothing else binds (`⌃⇧A`
produces no `KeyMsg` at all - `decisions.md` has the table), but `⇥` conventionally means *move
focus between panes*, and Task 11 puts a second composer on screen beside the room. Task 10 was
told not to pre-empt it.

**Phase 2 Task 10 review, Minor 1 — a pinned plan card goes back through glamour on every frame.** **CLOSED 2026-08-24 — PR #101 (`perf/pinned-card-render-cache`):** a value-key memo on `Cards` (mirrors `barKey`/`withBar`), keyed `{agentID,requestID,plan,width}`, pruned in `Reconcile`/`Settle`; ~7.0ms→~0.34ms/frame. Follow-ups: renderer-cache bound, mutex profiling, the ASCII-only test.
`App.roomPane` calls `Cards.View` per draw, and a `ShapePlan` body calls `render.Markdown` (in
`cards_blocks.go`'s `body`, since 2026-08-21 the height cap moved that render out of `collapsed` and
in front of it), under `internal/render`'s process-global mutex. Measured by the reviewer at
200x40 with real fixtures: **185 µs/op with no card, 207 with a question, 231 with a plan** — about
+25% per frame for as long as a plan is pinned, and Bubble Tea draws on the cursor blink and on
every mouse-motion message during a divider drag. It is *work per frame that is already work per
change*, which the non-negotiables name, and no benchmark covers a card being up.
**Left deliberately, and the reason is that the cheap fix is the wrong shape.** Caching a rendered
string on `App` needs invalidating from three places (cards change, fleet change, width change),
which is a second source of truth for something the room already solves properly by storing lines.
The right fix is to give a card the same `chunked`/`transcript` treatment the two conversations
have — render on change, store lines, draw a window — which is a design change rather than a fix
round. **Whoever takes it should add the benchmark first**: `BenchmarkView` uses `dmApp` and has
never had a card on screen.

**~~Phase 2 Task 11 — a DM opened for the first time is empty, while its badge says otherwise.~~
FIXED** (verified 2026-09-29): opening a conversation asks the daemon for its transcript off disk
(`internal/ui/history.go`'s `askHistory`, Lane B #9), `roomseed.go` seeds it provisionally from the
room with the disk read authoritative, and `DM.Leave` now marks a seed-only DM.
`App.observe` appends to a DM only if one is already in the map, so an agent that has been talking
since before anybody opened its conversation has every line of it in the *room* and none of it in
the DM. Measured: one assistant line, `Agent.Unread == 1`, and the DM opens blank. Pre-existing -
Task 10 built it that way and it is the honest consequence of "a DM is created when it is opened" -
but the last-read marker makes it more visible, because the marker's whole promise is that a
conversation you come back to still holds what it held, and the *first* visit is the one case
where it never did.
*What it blocks:* nothing today. *What closes it* is one of two things, and they are different
sizes: build a DM for every agent the moment the fleet learns of one (simple, and it makes the
per-agent scrollback bound below apply to 30 conversations nobody has opened), or seed a DM from
the room's own `said` history at open time (no extra memory, but the room is filtered - thinking,
tool calls and diffs were never kept, so the seeded DM would be a room transcript wearing a DM's
header, which is worse than an empty one). **Do not take the second without deciding what a
partial transcript is allowed to look like.**
*One consequence is already handled and would need revisiting with it:* `DM.Leave` records nothing
for a conversation with no events in it, because a rule above the first line a transcript ever
carries has no "before" on the other side and reads as chrome. That case exists only because the
first visit opens empty; whoever closes this item can delete the guard along with the cause.

**Phase 2 Task 11 — the room has no last-read marker, and below 120 columns it can be the pane
that is away.** `DM.Leave`/`Resume` are on the DM because the DM is what gets replaced. At a
takeover width the *room* is the one off screen while a conversation holds the pane, so an hour at
110 columns accumulates room lines with no boundary to come back to. Small - the room is drawn at
every width a split fits, which is where this workflow lives - and the fix is the same three
methods on `Room`, driven from the same two places. Left because `Room` and `DM` share `transcript`
but not the marker, and hoisting it into `transcript` is the change worth making rather than a
second copy of `markerBefore`.

**~~Phase 2 Task 11 — a long session accumulates one last-read rule per absence.~~ CLOSED by
deciding it, in Task 11's fix round, rather than deferring it.** A conversation keeps the newest
`maxLastReadRules` = **3** boundaries. Three is the count the workflow names, and the bound lives on
the anchors, which is where a cap belongs once the anchor is plural — one line rather than a
feature.

*This entry is kept struck through rather than deleted because of how wrong it was.* It described
the clutter as real and asked for a bound, and in the build that filed it the clutter was already
bounded **to one, by a bug**: the anchor was a single slot, so a width change deleted every rule but
the newest. Whoever picked this up would have implemented a cap for a symptom that could not occur,
against a history that was already being thrown away. **An item that describes a symptom is only as
good as the mechanism behind it** — check the tree before acting on one, which is what this file's
own header has said since four of the last dozen entries turned out not to describe it.

**Phase 2 Task 11 — the cap trims on the next re-wrap rather than at the moment it evicts, and the
surplus is unbounded until then.** Lines are append-only, so a rule already rendered cannot be
withdrawn from the transcript — only the anchor can be dropped. **The transcript therefore keeps one
rule per absence for as long as nobody resizes, and a single re-wrap drops all but the newest three
at once.** Measured: ten absences with no width change leaves ten rules against three anchors, and
one widen removes seven. Stated at that size deliberately — the smaller framing ("a fourth absence
leaves four rules and three anchors") is the one somebody reads and predicts 4→3 from, and this
task was already burned once by an entry claiming a bound that was really a bug.
**The promise the tests hold is about the newest three**, which sit between the same
two events at every width; what a re-wrap does to the ones beyond the cap is apply it, which moves
the screen toward the model rather than away from it and never moves a boundary that survives.
`TestTheCapIsWhatAReWrapRestoresTheTranscriptTo` pins both halves so it is a decision rather than a
surprise. *What closes it* is the view-time overlay: drawing the rule in `transcript.view()` from
the anchors instead of storing it as a block removes the incremental/re-wrap duality entirely and
makes the cap exact at every instant. The cost is that `bottom`, `atBottom`, `scrolledUp` and `view`
all have to count the injected rows, which is the scroll arithmetic two shipped guards protect — so
it is a change worth designing rather than a follow-up patch.

**~~Phase 2 Task 10 review, Minor 1 — still open, and its own prerequisite is still missing.~~ CLOSED
2026-08-24** with the entry above (`perf/pinned-card-render-cache`): the benchmark exists
(`BenchmarkViewWithPlanCard`, `internal/ui/idle_bench_test.go`) and the plan body is memoized
(`cards.go`'s `planKey`/`cachedPlan`).
`BenchmarkViewOnePane` and `BenchmarkViewTwoPanes` landed in Task 11 and neither has a card on
screen either, so "whoever takes it should add the benchmark first" is still the next step. What
Task 11 adds is a number to set it against: a two-pane frame is 299-317µs, so the reviewer's
measured +45µs for a pinned plan is ~15% of a split frame rather than ~25% of a single one.

**~~Phase 2 Task 10 review, Minor 4 — `App.regions()` reconciles a divergence no production path can
produce. RULED at Task 11: it stays, and the alternative is now worse rather than better.~~
SUPERSEDED 2026-09-29**: `Layout.ShowDM` is gone — the grid holds session ids, so the two facts are
one, and `TestEveryConversationInTheGridHasATranscript` (`roomapp_test.go`) holds `App.show` as the
only way in.
`Layout.ShowDM` is written only by `Layout.WithDM`, called only from `openDMWith` and
`closeDM`, both of which set `a.open` in the same block — so `r.DM > 0 && a.open == ""` is
unreachable today, and `TestAPaneIsNeverDrawnForADMThatDoesNotExist` builds that state by hand.
`layout.go`'s own header records three such clauses written and deleted in Task 9 for exactly this
reason. **Kept, and this is the argument for keeping it**: `Layout` is a pure value with a public
field, so the state is reachable by any caller rather than by any terminal size — the deleted Task
9 clauses were unreachable by *arithmetic*, which is a different thing — and what it prevents is
not a wrong width but a nil dereference inside the draw loop, since a zero `DM` holds a zero text
area and `View` dereferences one. The alternative that removes the duplication rather than
reconciling it is to derive the DM column from `App.open` instead of from a second boolean, which
means changing `Layout.Regions`' signature and is a Task 11 conversation. Flagged so the
whole-branch review can rule.

*Task 11's ruling: keep it, and the second reason is new.* `Regions` is now also read by
`showRoom` and by `resizePanes` to answer "is the room on screen", which is a **focus** question -
so threading `open` through the signature would make the pure layout depend on which conversation
is beside the room, and the whole reason every responsive rule here is a table test is that
`Layout` knows nothing about content. The duplication stays and `App.regions()` stays the one
place the two facts are reconciled.

**~~Phase 2 Task 10 — the room has no default addressee, so a draft with no `@` is refused.~~ DONE**
(verified 2026-09-29): the manager landed (Phase 2 Task 15) and is the default addressee —
`internal/ui/send.go`'s `App.service()` feeds `core.Resolve`.
`core.Resolve` takes one and this build passes `""`. The manager session is what it is meant to
be (§7) and there is no manager yet, so the alternatives were the attached session - which would
make a room message silently go to one agent, drawn unattributed, which is the misroute
`Route.Resolved` exists to prevent - or a broadcast, which is N turns nobody asked for. **This
leaves when the manager lands.** The composer says `→ @name or @all` meanwhile, so the refusal is
visible before ↵ rather than after it.

**~~Phase 2 Task 10 — `[d]eny` cannot carry a typed reason.~~ FIXED** (verified 2026-09-29): `d`
opens a deny-reason box (`internal/ui/cardanswer.go`'s `beginDeny`/`denyReasonStep`), `↵` sends the
typed text, and an empty box keeps `cardDenyReason`. The reason reaches the model verbatim
as the tool result and is the one channel for saying what to do instead of retrying the identical
call; a constant is a weaker answer than the operator's own words. The obstacle is the gate: card
keys are read only when the composer is empty, so the draft cannot be the reason. **What closes
it is a shape for "deny with this text" that does not re-open the letter-key hazard** - most
likely `d` on a *non-empty* draft, which is exactly the branch the gate exists to forbid, so it
needs designing rather than adding.

**~~Phase 2 Task 10 — a terminal shorter than a pane's floor still over-draws.~~ FIXED** (verified
2026-09-29): `App.View` cuts the frame to the terminal with `firstRows(frame, a.layout.Height)`
(`internal/ui/appview.go`) — the bottom gives, and not via a lipgloss `MaxHeight`, which measured
+44% a frame. `Room.minHeight`
and `minDMHeight` are floors below which the pane stops shrinking rather than drawing a broken
box, which is deliberate and predates the room - but the frame is then taller than the terminal
and the alt screen scrolls on every draw, which is the failure the notice row's one-row rule
exists for. Reachable only at absurd sizes (7 rows and under), and now true of two panes rather
than one. **The cheap fix is a `MaxHeight` on the whole frame beside the `MaxWidth` that is
already there**, at the cost of cutting the composer off instead. Not taken, because "the pane
floors" is a documented decision and reversing it is not this task's to reverse.

**~~Phase 2 Task 10 — the sidebars answer no clicks.~~ FIXED** (verified 2026-09-29): a roster press
resolves its row at press time (`rosterHit`, `internal/ui/mouse.go`/`screensel.go`) and opens it on
an empty release. `App.press` takes an x coordinate and
`Layout.Hit` resolves it to a region, but selecting a *row* needs the y coordinate and the row
arithmetic each sidebar does privately. A click that selected the wrong agent is worse than one
that selected none, so the rows are inert. It matters more than it looks: `⌃D` opens the DM of
whoever the roster cursor is on, and `⇥` is the only thing that moves that cursor.

**Phase 2 Task 10 — `⌃D` and `⌃W` shadow two of the text area's own bindings.** bubbles v1.0.0
maps `ctrl+d` to DeleteCharacterForward and `ctrl+w` to DeleteWordBackward, and `App.key` takes
both before the composer sees them. Deliberate - they are the keys the brief names for the panes,
and the composer is one line high where forward-delete is rarely reached for - but somebody with
readline muscle memory will find `⌃W` does not delete a word. `⌃G`, `⌃R` and `⇥` shadow nothing.

**~~Phase 2 Task 5 left one thing undesigned, deliberately: multi-select.~~ CLOSED 2026-10-18
(`feat/multi-select-questions`):** a `multiSelect: true` ask was recorded on 2.1.302
(`question-multiselect.jsonl`; `docs/superpowers/notes/2026-10-18-multiselect-question-findings.md`),
and the card now ticks several options and sends them joined, as Claude Code does. The original
entry follows. `core.AskDetail` cannot
express it and `Card.Choice` is one index per question, because every recorded question carries
`multiSelect: false` and the comma-separated answer encoding for `true` is a read of the 2.1.226
binary that §9 of the question findings explicitly forbids building against. A multi-select
question currently degrades to one chosen label, which is a real answer the tool accepts. **This
leaves only when somebody records a `multiSelect: true` ask** — at which point `AskDetail` grows
the flag, `Choice` grows a set, and `multiSelect` joins the policed vocabulary.

**~~Task 6 (daemon)~~ and ~~Task 10 (wire-up)~~ — both blocks were entirely done and still
listed here as outstanding until 2026-08-09**, when the final review verified all fifteen items
against the tree. That is the failure this file exists to prevent, so it stays recorded rather
than deleted. Every item shipped: the per-client writer plus write deadline, both cancel
mechanisms, the restart reaper, `ReadFrames` called once at construction, `render.Prime()` before
`tea.NewProgram`, the `WindowSizeMsg` write-back, `textarea.Blink`, the single-source rule,
`go mod tidy`. Two carry residuals recorded elsewhere in this file: the client-side `writeMu`
still has **no** write deadline (the daemon applied `wire.go`'s prescription, the client never
did), and never-snapshot-a-`Composer` is now *unassertable* through the exported surface rather
than merely untested.

**Task 10, added after Task 6's C1 fix** — **DONE** (verified 2026-09-29: `cmd/wake/attach.go`'s
`waitForHello` waits hello-or-EOF on the held connection and never re-dials) — the client must wait
for `FrameHello` on the one
connection it already holds, and must **not** poll by re-dialling. Measured here on darwin:
128 connects succeed against a bound-but-never-accepting listener (the shutting-down daemon)
and **closing a pending connection does not give its backlog slot back** — dial #129 is
refused after 128 successful *closed* connects. So a 100 ms retry poll exhausts the backlog
in ~12.8 s, inside the 30 s grace, and the next probe's `ECONNREFUSED` is exactly what
`listen()` reads as a crashed daemon's stale socket: it unlinks, binds, and `reapOrphans()`
SIGKILLs the live fleet. A retry loop written the obvious way re-opens the Critical the C1 fix
closed. Full numbers and the resolution (hello-or-EOF on the held connection, one slot, no
timeout guess) in `task-10-interfaces.md` §5b.

**Left open at CI's merge**, from Task 11, each a deliberate decision rather than an oversight:

- **~~`cmd/wake` is at 76.8% — the only package under the advertised 80% — and `attach` is at
  0%.~~ FIXED**, and it was already fixed before Phase 2 Task 10 arrived to close it: the
  `Makefile` carries no exemption at all and says why in a comment — `attach` now waits for the
  daemon to confirm the spawn before it builds a TUI, so its refusal paths are reachable from a
  test and the package cleared the floor on its own. **Measured at Task 10: 83.2%**, with the
  gate at 80% and no package named. The gate keeps its two exemption variables because empty is
  how "no package is exempt" is spelled, which leaves the seam visible for the next package that
  needs a temporary floor.
- **The 1h soak belongs on a schedule or a `workflow_dispatch` button, not on every PR.** The
  reasoning for keeping it out of PR CI is sound and recorded in the workflow header — a 30s run
  on a shared runner is the configuration that *passed* the quadratic it was written to catch —
  but "not per-PR" is not the same as "never", and the cheapest honest version is a
  dispatch-only job that costs nothing until a human presses it.
- **~~`make cover` lacks `-count=1`.~~ FIXED** in Task 11's fix round.
- **`.golangci.yml` has no `formatters` section**, so `gofmt`/`goimports` are unchecked — they
  moved out of `linters` in v2. Nothing is misformatted today; a misformatted file would not
  turn CI red.
- **~~`GOOS=windows go build ./...` is not in CI.~~ FIXED**, and it earned its place: a planted
  type error in `reap_other.go` leaves **both** `make build` and `go build ./...` green on darwin,
  and only the cross-compile catches it. It protects **4** of the 5 stub files — `go build` never
  compiles test files, so `procgroup_other_test.go` is still compiled by nothing on any platform.
- **~~`ensure_test.go` and `roster_test.go` build `$TMPDIR`-relative paths ~35 bytes deep.~~
  FIXED**, and the estimate in this entry was wrong: shortening bought **6 bytes, not ~15**
  (budget 68 → 74). `/.wake/daemon.sock` is production's own shape and the root floor is
  `$TMPDIR/` + prefix + suffix, so 29 past `$TMPDIR` is the floor rather than an accident.
  *What replaced the guesswork:* `TestEverySocketPathThisSuiteBuildsFitsInSunPath` measures the
  real paths four helpers build and asserts them against `maxSocketPath`, firing at 75 and
  passing at 74 — exactly where the package itself breaks. Renaming the constant is now a
  compile error rather than a `sed` that silently finds nothing.
  *Still open, and it is why a one-package guard protects the whole tree:* `cmd/wake/main_test.go`
  and `internal/rpc/conn_test.go` still build sockets with a 1–10-digit `MkdirTemp` suffix and are
  in no budget test. They are safe only arithmetically — worst cases +18 and +20 past `$TMPDIR`
  against `internal/daemon`'s +29 — so the daemon guard is the binding constraint at every draw.
  That ordering is load-bearing and nothing enforces it.

**~~A 15-second timeout under load, seen twice.~~ DIAGNOSED AND FIXED** (`34e562f`). Kept in full
because the diagnosis is worth more than the fix. It was **two mechanisms and neither was a race
in the product**: `testClient.await` consumed frames destructively, so a frame one wait ate was
gone for the next — load merely made the interleaving likely; and `waitForExit`'s 15s bound was
half `defaultQuitGrace`, so any aborted test still holding an un-stoppable agent paid a second,
misleading 15s on top of the real failure. Under 24 busy loops on 18 cores, one variable: **13
failures over 6 no-race runs and 6 over 3 race runs, both to zero**, and a loaded run drops from
30–61s back to 15–16s because every failure was a full 15-second timeout. Independently
re-verified here: 0 failures in 3 runs under 18 loops.
*Why the daemon was not changed*, and it is a product argument rather than a test one:
`client.enqueue` drops on a full queue and the spawn confirmation is among what it can drop, so a
client must handle "the confirmation never came" regardless — **an ordering guarantee on a lossy
channel is not something anyone can write code against.** Measured over 1,000 spawns: reply first
1,000, event first 0. The reorder was never what failed.
*The original entry, kept because "one sighting is a flake, two is a pattern" is the lesson:*

1. `waitForExit` timing out in the no-race lane while a `-race` soak ran concurrently; clean in
   34 subsequent runs under the same load.
2. `TestServeLeavesNothingRunningWhenItReturns` timing out once under self-inflicted load; 0/12
   in isolation.

Both are the daemon package, both are a 15s `testTimeout`, both only under contention, neither
reproducible on demand. One sighting is a flake; two of the same shape is a pattern that has not
been diagnosed. The suspicion worth testing is that `testTimeout` is a fixed wall-clock bound
over work whose duration scales with machine load — which is exactly what a shared CI runner
supplies. It is also the reason the soak stays off PR CI, so the two decisions are linked.
*Next step is a diagnosis, not a bump:* raising the bound would make the symptom rarer and the
cause less findable. Instrument what actually takes the time when it fires.

**Task 11 (CI)** — `session_test.go`'s orphan helpers leave 30-second processes behind after
`go test`. Bounded, but CI should not accumulate them. **And a coupling nothing states:**
`testTimeout` (15s) must exceed `quitGrace + shutdownWait`, because
`TestARestartDuringShutdownDoesNotReapTheFleetItIsWaitingFor` legitimately costs both.
`shutdownWait` is a `const` with no test seam, so a future bump silently eats the 7s of slack
round 3 just bought back. Derive `testTimeout` from the two, or assert the relation once — CI on
slower hardware is what finds this otherwise. **The coupling half is DONE** (verified 2026-09-29):
`TestTheShutdownBudgetKeepsItsMargin` (`internal/daemon/harness_test.go`) asserts it through
`shutdownSlack`. The orphan half is still open (`orphanLifetime` is 30s).

**Left open at the daemon's merge**, all Minor, all with the reviewer's agreement that they are
Minor. Recorded here because they were living in a task report, which is not where deferred work
belongs:

- **`reapOrphans` still clears entries it could not verify.** **Reap path CLOSED 2026-08-25
  (`fix/bug28-orphan-recovery-retry`, BUG-28):** `probeAgent` is now the three-valued core
  (`reapUnknown`/`reapAlive`/`reapGone`) that `verifyAgent`'s bool wraps, and `reapOrphans` retains a
  record it could not check — or one whose confirmed-live `KillGroup` failed — clearing only the
  confirmed-gone, recycled, and reaped (`rosterFile.retain`, which seeds `r.live` so a retained record
  is re-persisted through this daemon's own writes rather than clobbered by the first spawn). No
  lifetime bound was needed for the reap path: a working `ps` resolves every record to gone-or-alive
  and clears it every start, so only a *perpetually* broken `ps` retains — where the records name real
  un-reapable orphans, which is the case forgetting them was the bug. **Remaining half — the
  clean-shutdown clear.** `server.go`'s `shutdown` still ends in an unconditional `s.roster.clear()`,
  so a retained orphan is re-forgotten the next time *this* daemon exits **cleanly** (`⌃Q`/`wake stop`)
  rather than crashing: the retry survives a crash of the daemon that retained it but not a clean stop.
  Strictly better than before (which forgot at startup, 0s of retention), but not full closure.
  Closing it is a decision about `wake stop`'s own contract — its status check reads the on-disk
  roster, so preserving an orphan record there makes `wake stop` *report* a leaked process it could
  not kill, where today it reports a clean slate — and about whether `⌃Q` and `wake stop` should
  differ; left to the owner. Original note, for the history: it was deliberate while `verifyAgent` was
  a `bool` conflating "already gone" (drop it) with "I could not ask" (keep it).
- **`unreachable` is permanent.** `noteUnreachable` sets it, nothing clears it, and `quietFor()`
  returns 0 for such an agent so `suspects()` never re-asks. Round 3 removed the false positive
  that could set it wrongly; it did not remove the permanence, which is *why* the classification
  has to stay exhaustive.
- **One trusted-answer path remains in the reaper.** A `ps` that accepts the flags without error
  yet ignores the pid *selection* would return a line, and `strings.Contains(argv, sessionID)`
  against a full listing could match anything. Contrived; worth knowing it is the last assumption
  in a chain that ends in `SIGKILL`.
- **`gapNotice` is the bare word `"dropped"`**, matched against arbitrary error text, so an agent
  error containing it fails an unrelated test. A distinctive token (`wake-gap:`) costs nothing.
- **~~`TestEveryFrameKindIsDistinct` cannot fail for a kind that is not in its hand-written
  map~~ FIXED** (`0781b73`), to its own prescription and for a concrete reason: that commit adds
  `FrameInterrupt`, which is exactly the kind that would have slipped past it.
  `TestNoFrameKindIsMissingFromTheDistinctnessMap` parses `wire.go` and `lifecycle.go` with
  `go/ast` for `Frame… = "…"` constants and requires each in the map, with a floor so the scan
  cannot silently find nothing. Mutation-checked by removing an entry from the map.
- **`watchStates`' gap-failure branch is itself unexercised** — deleting it leaves the package
  green, because no test drives a real drop while `watchStates` reads.
- **~~`daemon.FleetOnDisk` is unbounded by its own timeout~~ CLOSED 2026-08-24**
  (`fix/fleetondisk-deadline`, recorded in the ranked list above): one `fleetProbeBudget` deadline
  over the whole loop, held by `TestFleetOnDiskIsBoundedAcrossTheWholeLoop`. Original: `r.alive()`
  per record at up to
  `probeTimeout` each, serially, so 30 dead pids and a wedged `ps` is ~60s inside a function
  whose sibling path is bounded at 3s. `wake status` is the command someone runs *because*
  something is wrong, and `⌃O`'s detach line calls it. **Bare `wake` is the third caller and
  it raises this from annoying to front-door**, added 2026-08-11 by park/wake Task 8's fix
  round: `fleetToReopen` reads it on both of `daemon.Status`'s non-answering paths, so the
  worst case is the 3s status timeout *plus* this, before the command decides whether to open
  a room or spawn. Note the exposure is not new — the no-daemon path already reached it
  through `Status`, which is the ordinary case after `⌃Q` — so what the third caller changes
  is who notices. *What closes it:* one deadline over the whole loop, or `idsInUse`'s move
  (one `ps` for the whole question) applied to `r.alive()`, which is the same fix `resumeSafe`
  already took for the same shape.
- **`daemon.log` is never rotated.**

**~~Task 12 (`!cmd`) shipped its seam unwired, deliberately, and this is the wiring.~~ FIXED.**
`App.submit` calls `a.bang(text)` before anything else and `App.Update` folds `bangResultMsg`,
both merged before Phase 2 Task 10; `bangkey_test.go` holds the Enter key from both sides. The
two snippets below are what landed, and they are kept because the *ordering* argument in them is
still binding on anyone editing `submit`.

In `App.Update`'s switch, beside the other message cases:

```go
	case bangResultMsg:
		return a.bangResult(m), nil
```

In `App.submit`, after the blank-draft check and **before** the `a.ended` check — a bang is
addressed to nobody, and a session that has ended is still one somebody wants to run
`!git status` in:

```go
	if a, cmd, ok := a.bang(text); ok {
		return a, cmd
	}
```

Both were applied, verified and reverted before the commit: the whole suite, `make cover` and
`golangci-lint` were green with them in place. Two tests go with them and could not be committed
without them — an Enter that reaches `pipeClient` and asserts **no `rpc.FrameSend`** was written
(removing the interception fails it with the bang's own text in the message), and an Enter with an
ordinary message that asserts the frame still arrives. `internal/ui/bang_test.go` reaches
everything else through `App.bang` directly, so the Enter key itself is the one thing this branch
does not assert. Bodies are in the task-12 report.

**~~`bangDir` returns the empty string.~~ FIXED** (`98eb3f4`) by Phase 2 Task 10, which is what
the item said the room owed it. `App.bangDir` now reads `Agent.Dir` for the conversation the bang
was typed into, which comes from `rpc.SessionStatus.Dir`. A bang typed into the *room* still gets
the empty string, and that is the honest answer rather than a residual: the group chat is not
addressed to any agent and has no directory, so it runs where `wake` was started.

**~~Phase 3 park/wake — `internal/core/session.go` has no room for the third identity arm, and the
seam to split on is already named.~~ DONE** (`af5dce0`), by park/wake Task 1, exactly to the
prescription below and on the schedule it set: the split first, the arm second. `internal/core/argv.go`
now holds `identityArgs`, `sameSession` and `buildArgs`, moved verbatim, plus a new exported
`SessionArgvMarkers`. **Three numbers in the entry below were re-derived rather than trusted, as it
asked:**

- *"117 lines out, measured"* — it is **119**, counting the blank line that separated the block
  from `Start`. `session.go` went 767 → 648 on the move, and 654 once its header said where the
  argv went.
- *"`Start` is at exactly 50 lines signature-to-brace (48 in the body)"* — **still 50 and 48**. The
  split did not touch `Start`, so the entry's own warning ("count again rather than believing this
  sentence") holds and the count is unchanged.
- The largest non-test file in the tree is `internal/ui/app.go` at **709** — observed, on
  2026-08-10, along with `session.go` at 654, `event.go` at 565 and `agent.go` at 562. What is
  *asserted* is the **bound**, not the ranking: `TestNoNonTestFileCrossesTheHardMax` walks every
  non-test `.go` file against the 800 max, and it is the first thing that has ever checked that
  rule. `app.go` could reach 799 with this sentence silently wrong, which is why the two halves are
  now separated — the first draft of this entry said the whole thing was "asserted rather than
  observed", which claimed slightly more than the test does.

*Two guards over it were beaten in review and rebuilt; the rebuild is the interesting part.* The
static assertion first shipped over `identityArgs` and asserted which `Config` **fields** it may
read, and three documents said that closed a value space. It does not: a narrowing can key on an
*allowed* field, move to `buildArgs` (which is the function that actually assembles the argv), or
read no field at all. All three were green against the whole tree and two produced a punished argv
shape. The guard is now scoped to the **argv path** — derived by walking the call graph — and
constrains the **shape of every predicate**, not only its inputs. That is rung 5, written up in
`decisions.md`. And both tree-wide walks are now held to `go list ./...` rather than to a file
count, because `goFiles`' skip list matches a base name at any depth and one entry hid a whole
package from three guards at once.

**Still open, and inherited rather than introduced:** `airlock_test.go`'s own leak check calls
`goFiles` directly and carries no coverage floor of its own *(it has a 20-file floor now, in
`TestNoClaudeWireVocabularyOutsideTheAirlock`, but still walks `goFiles`, 2026-09-29)*. The practical hole is closed — all
three guards live in `internal/core`, so any `skipDir` edit now fails that package's suite through
`argv_test.go` — but the airlock's check would still be individually satisfiable if it were ever
moved to another package. Cheap follow-up: have it call `nonTestGoFiles` too.

*What the entry did not anticipate, and the next task should know:* the ruling it wanted turned out
to need two decisions the prose did not make. The guard reads **string literals out of the AST, not
bytes** — six non-test files (`cmd/wake/attach.go`, `internal/rpc/wire.go`, `internal/daemon/reap.go`,
`reap_unix.go`, `spawn.go`, and `internal/core/session.go` itself) name one of these flags in a
comment explaining why it matters elsewhere, and a byte scan would have made those sentences
unwriteable. And it walks `goFiles`, `airlock_test.go`'s own walk, rather than a fresh
`filepath.WalkDir` — that one skips `.worktrees`, and a hand-rolled walk reports a *sibling
branch's* `argv.go` as a second file spelling the flags.

*The original entry, kept because its reasoning is what the task followed:*

Fork took `session.go` from **657 to 767 lines** against the project's **800 hard max**. The next
change to that file is park/wake's arm in `Session.identityArgs` — a bare `--resume <id>` with no
`--session-id` — and `identityArgs`' own doc comment says in as many words that it *belongs in
this switch*. On fork's evidence a well-documented arm in that switch costs **~40 lines** of
comment and code, which lands at **~807**. So park/wake does not "get close" to the max; it
**crosses it**, and the split is that task's problem whether or not it wants one.

*Do not do the split now, and do not defer it past park/wake either.* There is no failing test
behind it today and moving `buildArgs` away from `Start` mid-feature is a refactor with no guard,
so nothing between here and park/wake should touch it — Task 2 adds `ParentID` plumbing in `rpc`
and `daemon` and will not open this file at all. But **park/wake does the split first and its arm
second**: this is a prerequisite of that task rather than a suggestion to it, because the
alternative is landing the arm and then discovering the file is over the max with the arm already
in it.

**The seam, so it is not rediscovered:** `identityArgs`, `sameSession` and `buildArgs` move to
`internal/core/argv.go`, leaving `session.go` with process lifecycle only. That is **117 lines**
out, measured, and it is a clean cut — the three are called from exactly one place (`Start`) and
share no state with the pump, the write path or the ending path. Doing it first also puts
park/wake's arm at ~40 lines into a ~120-line file rather than at the top of an 800-line one. It
also gives the *second* airlock leak a single home: `airlock_test.go`'s SCOPE paragraph records
that Wake's fifteen claude-specific CLI flags are a leak of a different shape from Claude's JSON
and "want their own ruling", and a file whose whole subject is the argv is where that ruling would
be enforceable rather than stated.

**One number to re-derive rather than trust:** `Start` is at **exactly 50 lines** signature-to-brace
(48 in the body) against the "functions under 50 lines" convention. Fork added 4. It is at the
boundary on one reading and over it on the other, and the next line added to it crosses both.
Counted from the source on 2026-08-10; count again rather than believing this sentence, which is
the rule the same task had to apply to a flag count that had been wrong in a comment since
`ec2748e`.

**~~Phase 3 park/wake — the slash layer exists and `/new` and `/add-<name>` still do not.~~ DONE /
DECIDED** (verified 2026-09-29): `/new` ships (`internal/ui/new.go` writes `rpc.FrameSpawn`),
`/add-<agent-name>` was refused as spelled on 2026-08-12 (`docs/goals.md`, `slash.go`'s header), and
grouping arrived as `/team`. Added
2026-08-11 by park/wake Task 6. `internal/ui/slash.go` is the layer `docs/goals.md` §3 says the two
missing verbs need — a closed set, a name, an argument, a target out of the fleet, and a frame — and
adding one is an entry in `commands`, plus the two things that entry drags with it:
`wakeCommandCount`, so a command cannot be added without the passthrough guard being looked at, and
a word that is not one of claude's, which `TestWakeOwnsNoCommandClaudeAlsoHas` checks the other way
round. What is *not* here and is the actual work: `/new` needs a `FrameSpawn` written from the TUI
(the frame exists; nothing in `internal/ui` writes one) and a directory argument the room has no
notion of, and `/add-<agent-name>` needs a group model the left sidebar does not have. **Neither
belongs to a phase today**, which is the sentence `goals.md` §3 already carries; this entry exists
so the next person finds the layer rather than building a second one beside it.

**And the layer cannot route `/add-<agent-name>` as `goals.md` spells it — the guard that closes the
value space forecloses it.** **DECIDED 2026-08-12**: refused as spelled, and `/add <name>` was not
shipped either (`docs/goals.md`'s `/add-<agent-name>` row; `internal/ui/slash.go`'s header). Found 2026-08-11 by Task 6's review, and it is worth stating plainly
because both this entry and `goals.md` described `/add-`'s missing work as the group model, which is
true and is **not** the routing problem. `slash` cuts the first word at a space, so `/add-sydney`
gives `word = "add-sydney"`, `commands` is keyed on the exact bare word, and it falls through as a
message — correctly, because that is the passthrough rule working. The two shapes that *would* reach
it are a prefix rule and a second lookup, and those are exactly what `slashguard_test.go` makes a
build failure: they are the shape of both mutants the review used to swallow `/r` and `/deploy`. So
whoever builds it picks one of two, deliberately:

- **change the syntax to `/add <name>`**, which routes today with no guard change at all — and is a
  change to the string `goals.md` quotes from the founding message, so it is the founding text that
  needs the note rather than the code;
- **or reopen the guard**, which means finding a rule that admits `add-<anything>` and still cannot
  admit `/r`, `/deploy` or anything in `.claude/commands/`. Note the near-miss that makes this
  sharper than it looks: **claude ships `/add-dir`.** A prefix rule on `add-` would shadow it, which
  is the exact failure the whole fence exists to prevent, arriving through the verb the fence was
  built to make room for.

`/new agent in <dir>` has no such problem — `word = "new"`, `arg = "agent in ~/p"`.

**~~The passthrough list is five hand-written claude commands.~~ CLOSED** (verified 2026-09-29): the
guard this asked for exists — `TestWakeOwnsNoCommandTheRecordedCorpusShowsClaudeAdvertising`
(`internal/ui/slashguard_test.go`) reads `slash_commands` off every recorded `init` (133 words); the
hand-written five stay beside it because `help` is not in the corpus. `/model`, `/clear`, `/compact`,
`/context`, `/help`. Four are recorded as surviving stream-json mode; `/help` is not, and it is in
the list because it is the command somebody types first. The set claude actually ships is on the
`init` frame as `slash_commands`, **which the airlock decodes as of 2026-08-15** — so the remaining
work is the *guard*, not the decode. **Note what the list is and is not load-bearing for**:
it is a sample, and a sample cannot close "does this string start a Wake command", so nothing rests
on its completeness — `slashguard_test.go` closes that statically. What the list *does* close is the
overlap, in the one direction a static check cannot reach: whether a word Wake takes is a word
claude also has.

**`/resume` is the first shipped surface that sends `rpc.FrameWake`, and it did not bring the
row-before-process fix with it.** Added 2026-08-11 by park/wake Task 6. The `replaceParked` entry
above is the one this expires, and it carries the dated correction: read it there rather than here,
because two copies of a precondition is how one of them goes stale. Also still open and unchanged
by this task: **nothing parks anything from the shipped surface**, so today `/resume` can only bring
back a fleet a restarted daemon restored out of `parked.json`. **`noParkedSessions` therefore names
no key**, against the obvious wording and against this task's own brief, which prescribed *"⌃C parks
the conversation you are in, and ⌃Q parks the fleet on the way out"* — both true of the design and
neither true of this build, where `⌃C` **detaches**. The task that binds those keys gains the
sentence in the same change, and `TestResumeWithNothingParkedNamesNoKeyThatDoesNotPark` fails until
it does.

> **CLOSED 2026-08-11 by park/wake Task 7.** `⌃C` writes `FramePark` and `⌃Q` writes
> `FrameParkAll`, so an operator can park from the shipped surface and `/resume` has something to
> find. `noParkedSessions` now carries the prescribed sentence verbatim, and the guard was inverted
> rather than deleted: `TestResumeWithNothingParkedNamesTheKeysThatPark` requires both glyphs *and*
> checks each against `legendEntries`, so the sentence cannot outlive the keys it names — which is
> the failure mode it was written against, read the other way round. The row-before-process fix
> landed in the same change; see the `replaceParked` entry.

---

## Test quality

These are tests that pass without proving what their name claims. Each was caught by review,
none is load-bearing today, all will mislead someone eventually.

- `TestToolCallCoversEveryMappedTool` *(gone; its successor `TestToolCallResolvesItsDisplayArgument`
  is a hand-written table that still omits these three, 2026-09-29)* iterates the map it validates, so
  `Glob`, `WebFetch` and
  `WebSearch` mappings are asserted by **nothing**.
- `TestEncodeAllowCarriesUpdatedInput` compares `any` values with `!=` — a nested map or slice
  **panics at runtime**; a numeric key silently mis-compares `float64(1)` against `int(1)`.
- ~~`render_test.go:50` measures with `len([]rune(...))` — fine while the fixture is ASCII, wrong
  the moment it isn't.~~ **FIXED** (verified 2026-09-29): `widestLine` measures with
  `ansi.StringWidth`, and no `len([]rune` is left in `internal/render`'s tests.
- `waitForGoroutines` compares against a process-global baseline taken at test start, so a
  goroutine unwinding from a previous test can mask a same-sized leak here. **Still open for the
  untagged tests** *(in `internal/core` only: `internal/daemon`'s now take `settledGoroutines()`,
  `daemon_test.go`, 2026-09-29)*. The soak solves it for itself with `settledGoroutines`, which takes the
  *minimum* over a settle window so a straggler drags the baseline toward the truth instead of
  inflating it; porting that to `waitForGoroutines` is a small, separate change.

---

## Unverified capability — needs recording, not coding

The project's rule is that unrecorded behavior does not get designed around. These are the
outstanding ones, in priority order:

1. **~~Interrupting a session with a permission request outstanding.~~ RECORDED 2026-08-09**
   (`docs/superpowers/notes/2026-08-09-interrupt-permission-findings.md`, `interrupt-pending-*.jsonl`):
   the ask is withdrawn by a `control_cancel_request` before the turn ends. The interrupt spike named
   this "the likeliest real collision — close this first." Wake will do both constantly.
2. **~~What a subagent actually looks like on the wire.~~ RECORDED** (`47d3815`) — see I6 above
   for what it found and what it costs. Its own §11 lists thirteen things it did not settle, and
   **it names the highest-value one itself: what decides async when nothing asks for it.**
   `run_in_background: true` went async twice and `false` foreground six times, but the dispatch
   that **omitted the key entirely also went async** — and nobody knows whether the CLI defaults
   it, `--brief` nudges the model, or the prompt did it. That matters more than the rest combined:
   **the async path is the one that breaks `Stop()` and `KindTurnEnd`, and Wake cannot opt out of
   it.** An async subagent streams past its own `result` and past stdin closing, so "the turn
   ended" does not mean "the work stopped", and `Stop()` — which closes stdin and lets the
   in-flight turn finish — can return while a subagent is still writing files. That is a direct
   question for the daemon's ending contract and should go to the next cross-cutting review.
   Also unsettled and worth knowing: whether `parent_tool_use_id` **nests** for a subagent that
   itself calls `Agent` (Wake's sidebar is a flat list, so this is a design question, not just a
   field); interrupting a subagent; a **denied** subagent tool call; `SendMessage` to a running
   subagent; whether a subagent can outlive the process; and `output_file`, which names an on-disk
   JSONL transcript of every subagent that Wake has never opened.
3. **~~`--replay-user-messages`.~~ RECORDED** (`feat/cross-session-room`, PR #47, 2026-09-01) — probed
   2026-08-31 against 2.1.252 and committed as `testdata/stream/cross-session.jsonl` with
   `docs/superpowers/notes/2026-08-31-cross-session-findings.md`. It replays a message onto live stdout
   as a `user` frame, and it **does** set `isReplay` (the question `event.go` marked unobserved): a
   cross-session peer message carries `isReplay:true` **and** `isSynthetic:true`, while an ordinary
   replayed stdin send carries `isReplay:true` alone — so both fold to `Echoed:true` and the room's
   existing `typedByHand` fold drops them, surfacing only the envelope-bearing frames.
4. **`rate_limit_info.status`** has exactly one observed value (`"allowed"`) *(now two:
   `allowed_warning` is on 9 frames across the corpus against 64 `allowed`; still no refusal value,
   2026-09-29)*. Any fleet
   indicator built on it is designed against a single sample, and least trustworthy in exactly
   the situation it exists to catch.
5. ~~`cancel_async_message`~~ and ~~queue depth > 1~~ **RECORDED 2026-10-02**
   (`docs/superpowers/notes/2026-10-02-mid-turn-delivery-findings.md`: `midturn-cancel*.jsonl`,
   `midturn-two.jsonl`); still open: subagent interrupts, the interrupt `reason` field.

---

## Polish

Comment precision, naming, small duplication. Batch these into one pass rather than
interrupting a task for any of them.

`typeInto` duplicated inline (composer_test.go:64,141 — now :77,168, 2026-09-29) · `"\n "` separator unnamed
(composer.go:99) · `hintIndentWidth` documents a literal it does not drive · `composer.go:48-50`
rationale off by one at width 7 · probe-derived marking invisible to `go doc` for
`EncodeUserMessage`/`EncodeDeny` · one Task 3 test exceeds its own file's 50-line and 4-level
limits · ~~`truncate` returns the full string when `max<=1`~~ (no `truncate` left in the tree, 2026-09-29) · `Prime` is an exported symbol
outside its brief's list · three findings-note items (nullable `messaging_socket_path`, a §13
path inconsistency, "exit code 1 / zero bytes on stdout" still testimony).

---

## Power — added 2026-08-09 as a design constraint

**Update, same day: three of the hypotheses below were measured and two were wrong.** Kept in
full underneath, because being wrong about which costs matter is the point of writing them down.

- **Mouse tracking — no fix available, and my reasoning was off.** bubbletea v1.3.10 offers only
  1002 and 1003, and **1002 already reports motion only while a button is held**. There is no
  wheel-only mode to drop to. A finding, not a fix.
- **`textarea.Blink` costs ~0.05 % of one core.** Real but small, and memoizing `View` to recover
  it was judged not worth the stale-frame risk. I agree.
- **The render path was the real cost, and it is now fixed** — 4.4× less CPU under load
  (1,024 frames: 350 ms → 80 ms), a 40-column drag from 40 re-wraps down to 1, and **no cost at
  idle or per frame**: `View` 247–257 µs → 248–268 µs, idle CPU 0.467 % → 0.452–0.499 % of a core.
- **`tea.WithFPS(30)` — offered, and I am declining it.** It would cut idle from 0.31 % to 0.20 %
  of one core, at up to **33 ms of added latency on the visual echo of a keystroke**. Wake's
  design non-negotiable is that it feels like Claude Code, and a composer that lags a fast typist
  fails that for 0.11 % of a core — against 30 `claude` processes, that is noise. **Revisit only
  if idle measurement ever shows the TUI mattering next to the fleet.**
- **~~Still the one that scales, and it is measured now:~~ FIXED** (verified 2026-09-29): one `ps`
  answers the whole fleet and the schedule decays (`internal/daemon/livefleet.go`, `watchdog.go`),
  held flat in fleet size and under one per tick by `psrate_test.go`. Original: the daemon's ~86,400
  `ps` spawns a day at
  30 agents. Phase 2 Task 16 counted **1.02 spawns per quiet agent per tick** against a real daemon
  with a counting `ps` on `PATH`, which is exactly the arithmetic this note predicted
  (`internal/daemon/psrate_test.go`). The TUI beside it idles at 0.80 % of one core with 30 agents
  and a manager. That is where the next power work goes, not the TUI, and the gap is now a
  measured one rather than an argued one.

*"Claude code is already a battery eater, we want wake to be as lightweight as possible,
especially since it's only a TUI."* Now a non-negotiable in `CLAUDE.md`. Nothing below is
measured yet except where it says so — **that is the first job**, because this project's rule is
that an asserted number is worth nothing.

**The daemon's idle cost is the one that scales with the fleet, and it is no longer arithmetic —
it was measured on 2026-08-12 and came out at exactly the figure below.** The paragraph is left as
written because the prediction and the measurement agreeing is the point; `docs/notes/decisions.md`
carries the observation and what was made to move to earn it. `livenessInterval()` is `silenceLimit/4` clamped to `[50 ms, 30 s]`, and the
default `silenceLimit` is 5 minutes — so the tick lands on the 30 s clamp. `probeQuietAgents`
then runs `ps` **per quiet agent**, and every agent is quiet once you stop typing. At 30 agents
that is **30 process spawns every 30 seconds — about 86,400 a day** to learn nothing has changed.
The three-valued liveness answer is right and worth keeping; *asking it on a timer for every
agent* is what needs rethinking. A single `ps` listing all pids at once, or probing only agents
something is actually owed from, are both cheaper and neither weakens the guard.

**The TUI's idle cost.** `textarea.Blink` (`app.go:129`) re-renders forever while nothing happens,
and `View` (`app.go:387`) is unmemoized with a value receiver, so a blink redraws the **whole
transcript** rather than the composer row. The blink is deliberate — a static cursor reads as a
hung app — so the fix is to make the redraw cheap or narrow, not to remove it.

**Mouse tracking costs more than it buys.** `attach.go:85` passes `tea.WithMouseCellMotion()`,
and `app.go:333` uses the mouse for exactly two things: wheel up and wheel down. Cell-motion mode
reports drag as well, so dragging a selection emits a message per cell crossed, each running
`Update` and a full `View`. If a cheaper mode still delivers wheel events, take it.

**Render is the expensive thing and it is process-global.** `internal/render` holds one mutex for
every session, and a width change costs **279 ms at 3,000 events** (measured). The renderer cache
is unbounded and a terminal resize drag caches an entry per intermediate width, permanently.

**Already cheap, checked while writing this:** `releasePoll` (20 ms) and `startPoll` (25 ms) are
both short-lived and bounded to a single operation — they are not idle costs. `client.enqueue`
never blocks and never spins. The daemon does no work per event beyond fan-out.

*What would settle it:* an idle-CPU measurement of both processes — TUI attached, one agent
parked, nothing happening — against the same with 30. Until that exists, everything above is a
hypothesis with arithmetic behind it, not a finding.

---

## From the identity work (2026-08-09)

**A note on how these got here:** the implementer wrote them in its own worktree's
`docs/notes/deferred.md` — and `notes/` is **gitignored, therefore per-worktree**, so they did not
travel with the branch. It flagged that rather than assuming, and reproduced them in its report.
It also could not transcribe four Minors at all, because I had put the review findings in a
*message* instead of a file the worktree could read. **Hand a subagent findings as a file path.**

- **~~§5 says names are "renameable" and no rename verb exists.~~ DONE** (verified 2026-09-29):
  `/name` renames (`internal/ui/slash.go`'s `nameCommand` → `rpc.FrameRename`,
  `internal/daemon/rename.go`). `wake new <name>` chooses one at
  creation; nothing changes it afterwards. This clause of the spec is silently open and was in no
  notes file until now.
- **Bare repositories are unhandled by `taskLabel`.** Measured: a bare repo labels as its
  directory basename (`wake.git`); a bare repo **nested inside a working tree** labels with the
  *enclosing* repo's branch, not its own. Defensible, untested, and one of the five cases the
  review asked about.
- **The name release on `spawn`'s register-failure path has no test** — reachable only in a
  genuine two-client race for one session id. The whole 5-statement block shows 0 coverage.
- **`matchSession`'s prefix property does not extend to the ordinal space.** With an ended `alex`
  and live `alex-2`/`alex-3`, `wake attach alex` resolves to the *ended* row and reports "session
  has ended" while two live agents match. A refusal with a misleading reason, not a wrong attach.
- **`readBounded`'s open-failure path and `findGitDir`'s depth-exhaustion return are uncovered.**
  Correct by inspection; the first is reachable (a `.git` directory with no `HEAD`).
- **`cleanLabel` strips C0 and DEL but not bidi or zero-width.** A branch containing U+202E
  reaches a `wake status` row. Cosmetic — the label never reaches argv.
- **Nothing ties the pool's longest name to `status.go`'s `titleColumn`.** The column derives 28
  from "a six-character pooled name + separator + 18", and the longest pooled name is indeed 6 —
  but they live in different packages and nothing checks it. A nine-character addition shifts
  every row.


---

## From the e2e suite (2026-08-09)

- **`TestABrokenPsDoesNotTurnAQuietAgentIntoAKill` has a ~900 ms window and fails under load.**
  Isolated properly rather than blamed on the new work: an alternating branch-vs-baseline
  experiment reproduced it **on the baseline 3/4 while the branch passed 4/4**. Pre-existing, and
  the third load-sensitive failure this package has produced — the other two were diagnosed as a
  destructive read and a bound that was half the grace it bounded.
- **`FrameAnswer` has no end-to-end loop.** The suite was built before the answer path landed. A
  loop proving `updatedInput.answers` reaches the model is the obvious next one, and it is the
  exact shape of the defect that prompted the suite.
- **Two process notes for whoever briefs the next agent**, both mine:
  - I specified a report path under gitignored `.superpowers/` **twice**, after ruling that notes
    which must survive a branch have to be tracked. The agent caught it both times. **A report
    path handed to a subagent belongs under `docs/`.**
  - An apparent process leak during the run turned out to be **another agent's concurrent
    `make cover`** on the same machine. Parallel agents share a box; a measurement that counts
    processes needs to know that.

---

**~~The hint line truncates mid-word at intermediate widths.~~ RESOLVED** (`feat/status-bar-legend`,
PR #31, 2026-08-31): the always-on hint line was removed — the legend now draws only while an arm is
live (`↵ detach`, `esc clear draft`) and the permission mode moved to the status bar — so there is no
static line left to right-truncate. The measurements below are kept as the record of why the always-on
legend went. Measured through the real render
path after `⌃F fork` took the legend to eleven entries: the whole legend plus the permissions
label is **163 cells**; 147 gives all eleven keys and no mode; 80 gives `↵ ⎋ ⌃C ⇥ ⇧⇥ ⌃D`. But the
cut is a plain right-truncate, so **at 100 columns it reads `… ⌃G wo`** — it stops in the middle
of `workspaces`.

> **Re-measured 2026-08-11, and it got worse rather than going away.** The rebinding took the
> legend to thirteen entries: **194 cells**, 178 for all the keys and no mode, and 80 gives
> `↵ ⎋ ⌃O ⌃C ⇥ ⇧⇥` whole with `⌃D`'s glyph hanging off the end with no label — which is this item
> exactly, at the width the item names as the common one. The legend now fits in **no pane this
> product has** (the room at 200 columns with both sidebars open is 164), so every real pane is
> truncating and the mid-word cut is what an operator sees rather than an edge. The numbers above
> are kept as the measurement they were; the current ones are derived and held by
> `TestCLAUDEmdDescribesTheLegendItDraws` rather than restated here.

*Blocks:* nothing. It is cosmetic, and every key that is shown is real, which is the property
that actually matters and is enforced by the legend bijection.

*Why it is written down anyway:* 100 columns is an ordinary terminal, a legend that stops
mid-word reads as a rendering fault rather than as a deliberate cut, and this project deleted a
legend entry once already on the argument that a lying hint is worse than a missing one. The fix
is to truncate at an entry boundary rather than at a cell — the entries are already a slice
(`legendEntries`), so the cut has something to align to.

*Found by:* measuring for `docs/live-testing.md` rather than by a test. `narrowLegendWidth = 147`
is a clean boundary by luck of arithmetic, so the shipped guard cannot see this — it is the same
shape as the guard that could not catch the `⌃F` overflow because it looked for glyphs while the
word was what got cut. **A width test that only checks its own chosen width is not checking the
truncation.**

**~~Wake — the only proof a woken session came back is that a process started, not that it loaded the
conversation.~~ DONE** (Lane B #1 below): `internal/daemon/continuity_unix_test.go`'s
`TestAWokenSessionAnswersFromTheConversationItParkedWith` and its across-a-daemon twin. Added 2026-08-10 by park/wake Task 3. The suite asserts the argv end to end
(`--resume <id>`, no `--session-id`, no `--fork-session`), the identity that survives, and the
refusals — but the fake `claude` on PATH has no transcript and no notion of resuming one, so
*nothing here shows a woken session answering from the conversation it parked with*. The recordings
do (`resume-park.jsonl` / `resume-wake.jsonl`, two processes over one session id, the second
answering from the first's history), and the argv assertion is what ties Wake's output to them —
which is the same standing this project gives every other claude behaviour it cannot re-run in CI.
*What closes it is a recording harness, not code*: replaying a recorded resume pair through a fake
that serves a transcript would be a second implementation of `claude`, and `docs/live-testing.md` is
where "a human at a real terminal, one real agent" belongs. **Add it there before anyone trusts a
wake in front of a user.**

**Wake — `resumeSafe` costs one `ps -Aww` per keystroke, and the listing is the whole machine.**
Added 2026-08-10 by park/wake Task 3, and recorded because the power section already names the
daemon's ~86,400 `ps` spawns a day as the cost that scales. This one is on an operator's action
rather than on a timer, and `idsInUse` takes a slice so *n* ids are one process rather than *n* — the
restore-on-start path spec §4 describes wakes a whole fleet at once and must use that shape *(that
path is not built — a daemon restores nothing, `CLAUDE.md` — 2026-09-29)*. What is
not bounded is the listing itself: on a busy machine `ps -A` output is large and it is read into
memory whole. Nothing measures it. *What closes it* is a measurement, and the threshold for caring is
restore-on-start, not `⌃C`.

---

## Lane B, 2026-08-11 — working the ranked list

A second session took the outstanding-bug list while another took Phase 2's
manager. Entries here are appended rather than edited into the list above, so
the two lanes cannot conflict in a file they both want.

### #1 — a woken session answering from the conversation it parked with — DONE

### Two test binaries failed each other, and it was never about two people — DONE

### The lesson, one level up from the one already recorded

`decisions.md` says *"check `uptime` before believing a flake"*, after 24
orphaned busy-loop shells held this machine at load 55 for twelve hours. This is
that rule generalised: **check what else is running, not only how loaded the
machine is.** The diagnosis cost an afternoon and two near-misses where I almost
filed a bug against my own new test, because every measurement in between was
noise — including one "restore failed" that was a runaway test binary from my
own mutation run, still spawning fake agents ninety seconds later.

Three things that would each have shortened it: `ps ax | grep <fixture id>`
before believing any wake failure; noticing that *pre-existing* tests were
failing too, which is the tell that the cause is environmental rather than in the
diff; and running the base commit, which passed 3/3 and located the problem in
twenty seconds after an hour of not thinking to.

### #2 — neither soak lane parks or wakes — DONE

### #8 — the legend truncated mid-entry — DONE

### #3 — ⌃C reported success before the write was confirmed — DONE

### #9 — a woken conversation opened with no account of itself — DONE

### #10 — no test read a park book written by an older build — DONE

---

## Lane B — the six assigned items are closed

#1, #2, #3, #8, #9, #10, plus the test-binary collision found on the way. What
each left open is recorded under its own entry above rather than here, and none
of it is a regression from this work:

- **#2** — the wake refusal sentences have unit coverage but none under load.
- **#3** — **Tier-1 CLOSED 2026-08-24 (`fix/park-writedown-visible`):** `warnUnbooked`
  (`internal/daemon/park.go`) now broadcasts a `FrameError`; only ⌃Q's teardown half remains.
  Original: a park the daemon cannot *write down* reaches only its log (Task 5's
  m1), and `⌃Q`'s window genuinely has nowhere to land a refused write.
- **#8** — **SUPERSEDED (`feat/status-bar-legend`, PR #31, 2026-08-31):** the static legend row
  is gone (drawn only while an arm is live), so nothing is cut. Original: with a DM open the last
  six legend entries are invisible on every
  terminal up to ~300 columns. A design call: fewer entries, or a second row.
- **#10** — the first real schema change is the day a second version ships.

Items 4–7 and 11–15 were never in this lane and are untouched.

---

## Create-and-name, 2026-08-12 — `/new`, rename and task labels

`docs/goals.md` §3's largest single gap: *"Wake can manage agents but cannot
create or name them from inside itself."* `/new`, `/name` and `/task` close the
create half and the name half. What is closed, what is refused, and what is
deferred — each with what would reopen it.

### item 14 — `/add-<agent-name>` cannot route as spelled — DONE

### The passthrough list is no longer five words, and it found something

`TestWakeOwnsNoCommandTheRecordedCorpusShowsClaudeAdvertising` reads
`slash_commands` off the recorded `init` frames — the upgrade this file has
carried since the layer shipped. It is still a sample and closes no value space;
what it closes is the **overlap**, in the one direction no static check reaches.

It found a real one before anything rested on it: the obvious verb for *"you can
either rename or assign a task"* is `/rename`, and **`rename` is in the corpus**.
The hand-written five said nothing (mutation: `resumeCommand = "rename"` — old
guard green, new guard failed naming the recording). Hence `/name` and `/task`.

**Still open:** the corpus is a sample of one machine's `claude` on the days
these were recorded, and it does **not** subsume the hand-written five — `help`
is in the list and not in the corpus. Both lists are kept. Reading
`slash_commands` off a *live* `init` frame would make it exact — and **the
decoder half landed on 2026-08-15** with the completion menu, so what is left is
a place to check it and a ruling on what a mismatch reports.

### Deferred: a parked session cannot be renamed or relabelled

Both verbs are refused for `rpc.StateParked`, with the way round in the
sentence (`/resume`, then rename). The reason is a contract rather than effort:
a parked session's two display halves live in `parked.json`, and that record is
written **once**, by `completePark`, in `retire`, after the process is provably
gone. A rename that did not rewrite it comes back under the old name after a
restart — the silently-stale display fact the park book exists to avoid — and
rewriting it would make a rename the first thing other than a park to write that
file.

**What it would take:** a per-id read and an upsert on `parkBook` (`add` already
replaces by id, so the write is one call), plus a ruling on what a record edited
by something other than a park is allowed to assert. That belongs to whoever
owns `parkbook.go`, not to a rename taking it as a drive-by.

### Deferred: a task label cannot be cleared back to the branch

`/task` with no argument is a refusal, and `normalizeLabel("")` is an error. The
alternative meaning — *put it back to what `.git/HEAD` says* — is a third verb
nothing has asked for, and it is indistinguishable from an argument dropped on
the way. If it is wanted it needs its own spelling, not an empty one.

### Deferred: an assigned label survives a park/wake by inheritance, untested

`labelFor` carries `replaces.label` rather than re-deriving, which is what makes
*"a checkout while a session was parked must not relabel it"* true — and it
makes an assigned label survive a wake for free. The existing test drives that
property with a **derived** label and a checkout in the middle; nothing drives
it with an **assigned** one. The code path is identical and the gap is a fixture,
so it is small — but it is the fixture that would notice a future `labelFor`
learning to re-derive "only when the label was not set by hand".

### ~~Deferred: no live cap, and `/new` is now a keystroke~~ — SUPERSEDED (2026-09-29)

**Superseded:** a live cap exists — `daemon.liveCap` (`defaultLiveCap = 30`), refused in `maySpawn`
and again atomically in `admitLive` (`internal/daemon/mayspawn.go`) — and `FrameSpawn` is now
*allowed* to the manager on that cap (`cmd/wake/mcpguard_test.go`'s verdict, dated 2026-08-12). Spec
§6's scheduler (`internal/core/pool.go`) is still not built. Original entry follows.

`/new` is the first way to start an agent without leaving the room, and there is
still no live cap anywhere in this build. It is bounded by a human typing, which
is why it ships — `cmd/wake/mcpguard_test.go` refuses `FrameSpawn` to the
manager for the same absent cap. Worth restating together because the two
entries now sit one layer apart.

### Known, not fixed: `agent.go`'s field comments predate a mutable name

`agent.parent`'s comment reads *"Immutable after newAgent and display only,
exactly like label"*. The clause is about *display only*, which is still true of
both, and `label` and `name` are now written after `newAgent` by `relabel` and
`rename`. `agent.go` belongs to another lane this week, so the sentence was not
edited; the contract that matters is enforced instead — every read of either
field on a live agent goes through the lock (`snapshot`, `rosterRecord`), and
`launch`'s one unlocked read of `replaces.label` is ordered behind `markParked`.

### ~~Owed, and named here so it is not discovered: rung 7 on `cmd/wake`'s verbs~~ — DONE (verified 2026-09-29)

**Done:** the parked-attach refusal no longer forbids a spelled `wake resume`; it holds every `wake
<verb>` it names to the verbs `cmd/wake` dispatches (`requireEveryVerbNamedIsDispatched` in
`TestAttachRefusesAParkedSessionAndNamesAVerbThatWorks`, `cmd/wake/park_test.go`). Original entry
follows.

`internal/ui/rename.go` and `new.go` name `wake new` in prose, and
`cmd/wake/manager_test.go` already holds every `wake <verb>` any sentence names
to the real verb set — so that half is derived. What is *not* is the other
direction recorded under item 7: the parked-attach refusal still forbids a
`wake resume` shell verb while reading none of `cmd/wake`'s dispatch. This task
did not close it and did not make it worse.
## Mention mode, 2026-08-12 — what the toggle shipped without

`⌃T` and the `direct`/`open` readings are built (`internal/ui/mention.go`). Three things §7 or its
neighbours name are deliberately not in that change.

### `routing.mention` in config — the mode does not survive the process

§7 says the default is *"set via `routing.mention` in config"*, and **Wake has no config file**.
Inventing one for a two-valued enum would be the first thing ever written into it, which is the
same ruling `2026-08-09-wake-room.md` already made about persisted layout widths — and the
persisted half of that plan's list is what a profiles task owns. So `⌃T` flips it *for the session*,
which is the other half of §7's own sentence and the half that does not need a file.

**Closing condition:** the task that creates Wake's config file writes `routing.mention` into it in
the same change, defaulting to `direct`, and `App.mention`'s zero value stops being the only source
of the default. Until then the zero value is load-bearing and `TestTheRoomStartsInTheCheapReading`
holds it.

### The room plan's deferral is superseded on the toggle and stands on the persistence

The room's first plan, in its "What this phase deliberately does not build" section, declined
mention mode with a real argument: *"A mode whose current value is not the thing you are
looking at when you press `↵` is how somebody spends 30 turns by accident."* That argument was
answered rather than overruled — the target line names the mode under **both** readings and carries
the turn count under the expensive one, and `TestWhatTheComposerPromisesIsWhatEnterSends` holds the
number on screen equal to the frames ↵ writes. Its closing clause, *"belongs with profiles"*, is
now true of the config half alone and is the entry above.

### ~~Two status documents will be wrong the moment this merges~~ — DONE (verified 2026-09-29)

**Done:** both were flipped — `2026-08-12-phase-4-scope.md` §1 reads `~~mention-mode toggle~~ BUILT
2026-08-12` with the floor at five, and `v1_goals.md`'s routing row reads **Built** with the `⌃T`
toggle. Original entry follows.

Recorded rather than edited, because this branch is not merged and marking something built before
it is would be the same lie pointing the other way:

- `docs/superpowers/specs/2026-08-12-phase-4-scope.md` §1 lists **mention-mode toggle | NOT BUILT**,
  and its "Phase 4's floor is six items" count drops to five.
- `docs/notes/v1_goals.md`'s routing row reads *"Not built"* for the whole clause — already stale on
  three of its four parts before this branch touched anything.

**Whoever merges this flips both in the merge commit.** That is rung 7's audit applied to prose: the
grep this branch ran over `_test.go` for assertions that the capability does not exist came back
clean, and these two are the same claim living in a document instead of a test.

### ~~The legend is now fourteen entries and a DM makes six of them unreachable~~ — RESOLVED (`feat/status-bar-legend`, PR #31, 2026-08-31)

Not new, and made one worse. Lane B's #8 already recorded that *"with a DM open the last six legend
entries are invisible on every terminal up to ~300 columns"*; `⌃T mention mode` is a fourteenth
entry at the tail, so it is the first thing cut at every width and invisible in a two-pane view.
That is the truncation order working — the mode's current value is on the target line and in the
notice row, so the entry advertises the key rather than carrying the state — but the underlying
design call Lane B named (**fewer entries, or a second row**) is now carrying one more entry.

**Resolved (`feat/status-bar-legend`, PR #31, 2026-08-31):** the always-on legend row is gone — it
draws only while an arm is live and the permission mode moved to the status bar — so there is no static
row of entries for a DM to make unreachable. Lane B's "fewer entries, or a second row" call was
answered by removing the row.

---

## 2026-08-12 — open mention mode puts a leading `@name` on an agent's stdin, and nobody has recorded what that does

Found by the review of the mention-mode toggle, in the change that created it.

`open` mode widens a resolved `@john` to the fleet and **keeps the name in the text**, deliberately:
the point of open is that the other agents can see who was addressed, and a message stripped of its
mention arrives at twenty agents saying *"ship it"* with no subject. That decision is right and the
argument in `openRoute` is the strongest in the branch.

**But it makes this the first path in the build that puts a leading `@name` on an agent's stdin.**
`internal/core/router.go`'s header records that Claude Code expands a leading `@` before the model
sees it — which is why `Route.Text` strips a mention that resolved. So in open mode, N agents
receive a draft whose first token their own CLI treats as a **file reference**.

`router.go` already accepted a residual of this shape once — *"a file literally named `alex` at the
repository root — rare"* — but bounded it with *"`Route.Resolved` is what makes it recoverable: the
room shows what it resolved to before the message goes anywhere."* **That mitigation does not reach
this case.** The room shows `→ @john · open · 20 turns`, which is true about the routing and silent
about the expansion, and the expansion now fires N times per send instead of zero.

**What is unrecorded:** what a leading `@name` that names no file actually does. Does the CLI drop
it, error, warn, or pass it through? This project does not design around unrecorded behaviour, and
nothing here does — the behaviour shipped with the contract amended to say so. But the answer
decides whether this is a non-event or a real degradation at fleet scale.

*Blocks:* nothing today. *Closes with:* a short recording spike — send `@nobody ship it` and
`@john ship it` to a real `claude` with a `john` file present and absent, four fixtures. The method
is `2026-08-09-resume-fork-findings.md` §11.

*Do not "fix" this by stripping the mention.* That was considered and rejected for the reason above;
if the recording says the expansion is harmful, the fix is in how the mention is rendered, not in
removing it.

### Fix round 1, 2026-08-12 — the premise the slash fence rests on was stated too strongly

`CLAUDE.md`, `internal/ui/slash.go`, `slashguard_test.go` and `slash_test.go`
all said a user's own `.claude/commands/*.md` are slash commands **"nothing on
this side of the socket can enumerate."** This branch's own corpus disproves it:
claude announces its whole command set on the `init` frame as `slash_commands`,
operator files included — `~/.claude/commands/new-papa.md` exists on this
machine and `new-papa` is in `testdata/stream`. The airlock **dropped** that
key, which was a decision rather than an impossibility — and it decodes it as of
2026-08-15, for the completion menu, which offers it and routes nothing on it. All four sentences are
corrected to *"nothing can enumerate them at the moment the question is asked"*.

**The ruling does not change, and the corrected premise is why.** The list is
per session and arrives after the first frame; the routing decision is per
keystroke, in a room that may hold thirty agents with different command sets and
none at all before its first spawn. A router consulting it would claim a
different set of drafts per agent and per second — which is argument 2 for
refusing `/add-<agent-name>`, arriving one door over. It also makes that refusal
**stronger**: there is now positive evidence that an operator's commands are
visible on the wire and that eight of them collide with a `new-` prefix rule.

### The option this opens, for whoever revisits the layer

**A derived passthrough guard.** Today `claudeCommandsThatMustPassThrough` is
five hand-written words and the corpus test is 133 recorded ones; both are
samples, and the static checks are what actually close the value space. The
`init` frame could make the *overlap* check exact rather than sampled — rung 2,
enumerate the domain from the thing that declares it — because claude declares
it on the wire.

What it would cost, stated so the next person starts from the real shape:

- ~~**A decoder change, not a test change.**~~ **DONE 2026-08-15**, by the completion menu rather
  than by anybody taking this entry: `initFacts` reads `slash_commands` onto
  `core.SessionFacts.SlashCommands`, tagged in Wake's own spelling so the words cross `internal/rpc`
  and the shape does not. The decoder half of this option is paid for; what is left is the ruling
  below and a place to report from.
- **A ruling on what it is for.** It cannot decide routing (per-session, late).
  It can decide a **guard**: "no command Wake owns appears in any session's
  advertised set", checked at the moment a session announces itself, reported
  once, and never used to swallow or release a draft. That is a diagnostic, and
  the difference matters — a fence that changes what it claims when an agent
  starts is the failure the fence exists for.
- **What it does not close.** A command an operator adds after `init`, and a
  machine whose first session has not started. So the hand-written list does not
  go away; it gets an exact companion rather than a replacement.

### Also from fix round 1

- **`isHex` accepts every UUID prefix from 9 to 24 characters** (`names.go`).
  The hyphen is a legal name rune and sits at UUID positions 9/14/19/24, so
  `a4f78b3d-1e2f` passes the hex rule and `matchSession` resolves a whole name
  before it looks at the id space. Pre-existing; `/name` is a second door onto
  it. **Closed in this round** — the predicate now asks "could this be the front
  of a canonical UUID" rather than "is every rune hex".
- **`agent.go`'s struct layout is the contract and it is now wrong.** **Partly stale
  (2026-09-29):** `retire`'s lock sentence is corrected (`spawn.go`: *"a.mu → names.mu is the one
  nesting, in rename"*); the fields are still above `mu` and `agent.go`'s `label`/`parent` comments
  still read as quoted. Original: `name` and
  `label` are declared above `mu` with everything below it lock-guarded, and both
  are written under `a.mu` by `rename`/`relabel`. The one real race
  (`managerAgent`) is fixed and the class is guarded by
  `TestEveryUnlockedReadOfTheDisplayHalvesHasAVerdict`, but **the fields should
  move below `mu`** and three comments should follow — `agent.go`'s `label`
  *"nothing here reads it"* and `parent` *"exactly like label"*, and `retire`'s
  *"nothing in this package holds one lock across another"*, which `agent.rename`
  (a.mu across names.mu) makes false. `agent.go` belongs to another lane this
  week; `spawn.go`'s two are corrected here.
- **A rename is silent in every other window.** Only the client that asked
  reports it; other rooms see the roster row change with no line. With the DM
  header fixed this is a UX gap rather than a hazard, and the fix is a notice
  keyed on a name changing between reports — which needs a rule about *whose*
  renames are worth a line, the same question `noteEnding` answers by reporting
  only this client's own session.

### Fix round 1 — the Minor findings, and the two left with reasons

**Closed.** `isHex` became `couldPrefixASessionID`, positional rather than an
alphabet test (M2); `/task` and `/name` stopped echoing the request as though it
were the outcome (M1); three comments corrected (M3, two of three — see above);
a stale failure message (M4); `/add-dir` demoted from "a claude built-in" to "a
word Wake does not own", since the corpus does not carry it and the argument
does not need it (M5); `absoluteDir`'s `~` arm tested against `os.UserHomeDir`
rather than a spelled path (M6).

**Left, with reasons.**

- **M7 — `handleList` borrows `noneListening`.** *"nobody is listening: every
  agent has ended, or none has started"* was written about a broadcast and is
  reused as the tail of "no live agent answers to that handle". It is accurate
  and it answers a slightly different question. It lives in `send.go`, which is
  the mention-mode lane's this week; splitting it is a two-line change in
  somebody else's file and the cost of getting it wrong is a slightly-off
  sentence on a refusal path.
- **M8 — a rename is silent in every other window**, and (new, from M1) **the
  stored label has no TUI surface for an agent that has not spoken.** Both are
  the same missing thing: a *confirmation derived from the report* rather than
  from the request. The rename half is now cosmetic — `App.renamed` moves the
  header and the roster row, so the other window sees the change, just without a
  line about it. The label half is the real gap: `speaker()` needs the agent to
  speak and `roster.go`'s `headLine` draws the name alone, so `/task` on a silent
  agent shows the operator nothing at all.

  **What it needs is a rule, not a mechanism.** The mechanism is `App.renamed`,
  which already walks every report and already knows what changed. The rule is
  *whose* changes are worth a line — the same question `noteEnding` answers by
  reporting only this client's own session, and answering it wrong at thirty
  agents is thirty notices nobody asked for. It also wants the roster to draw a
  label, which is `roster.go`'s and another lane's.
---

## Session importing, 2026-08-12 — what shipped without, and the one measurement that would change the design

`wake import` is built: discovery over `~/.claude/projects`, a picker at the shell, and an adopt
that is a **fork** rather than a resume. The recording behind all of it is
`docs/superpowers/notes/2026-08-12-session-discovery-findings.md`; its §7 is the unrecorded list and
these are the items that have a consumer.

### The lsof spike — the one that could turn "cannot" into "can"

**This is the highest-value item in this section**, and it is the only one that would reopen a
design decision rather than add a feature.

The whole of why an import is a fork is that Wake cannot tell whether a session is still open.
`resumeSafe` asks `idsInUse`, which matches `core.SessionArgvMarkers` — a flag and its value — and
§5 counted four live `claude` processes on this machine whose entire command line is the word
`claude`. No id, nothing to match. That is the shape the feature exists for.

**Unrecorded: whether a live `claude` holds its own `<uuid>.jsonl` open.** If it does, `lsof` (or
`/proc` on Linux) answers "is this session open" for *every* shape, including the bare one — which
is a real liveness check where today there is none.

*What it would change:* not necessarily the fork. It would make the **refusal** complete, which is
worth having on its own: today an import of a session somebody has open in a terminal succeeds
quietly and produces a second conversation, and the only thing standing between that and confusion
is a sentence on a notice row. With a real check it becomes a refusal, which is what 2026-08-09
findings §5 says this flow owes. Whether it should then also become a resume is a *second* question
and a bigger one — it would mean the import keeps the original session id, which is the thing this
build gave up.

*Blocks:* nothing today. *Closes with:* one recording — open a `claude` in a terminal, `lsof -p
<pid>` and look for the transcript path, then close it and look again. Ten minutes, no spend, no
LLM. `TestAnImportCannotSeeAProcessThatCarriesNoIdAndIsAForkBecauseOfIt` is written to **fail** if
this ever becomes detectable, so the signal to come back here is already wired.

### Forking a **mid-turn** parent — the same recording session, and the sentence that is waiting on it

`importedNotice` tells the operator *"This copy does not write to the original — measured on an idle
session."* The qualifier is there because the evidence is `2026-08-10` findings §5: sha256-identical,
at one moment, on one machine, with an **idle** parent that had finished its turn and flushed. §12 of
that note declines the mid-turn case in its own words — *"whether the parent's flush and the fork's
read can race"* is unknown — and §5 closes with *"the claim recorded here is 'it did not change', not
'it cannot change'."*

**The import's central case is the mid-turn case by construction**: a session somebody is using in a
terminal right now. `wake fork` guards it with `forkRefusal`; the import path **has no analogue and
cannot have one**, because Wake holds no state about a stranger's session — so the qualifier is the
whole of the mitigation.

*Closes with:* fork a live parent **while it is generating**, and sha256 its transcript before and
after — the method is `2026-08-09-resume-fork-findings.md` §11, and it is the same driver and the
same sitting as the `lsof` spike above. If the parent's file is unchanged there too, the qualifier
comes off and `importedNotice` gets the stronger sentence. If it is not, the import needs a warning
this build has no way to raise, which is a much larger finding.

*Do not remove the qualifier without that recording.* It was unqualified for one commit and pinned as
a test, so the assertion had a guard defending it.

### An import has no TUI surface — DONE (`/adopt`, 2026-08-12)

### One at a time — and the founding ask was about **selection**, not about `--all` — PARTLY STALE (2026-09-29)

**Two facts below have moved:** a live cap exists (`daemon.liveCap`, 30, `internal/daemon/mayspawn.go`;
imports pass it via `maySpawn`), and marking rows exists — the room's `/resume` picker is a
multi-select over on-disk sessions too (`⇥` toggles, `↵` resumes the set; PR #102, #112). It resumes
in place rather than forking, so `/adopt`'s fork-shaped selection is still typed ids.

`wake import` adopts one session per invocation, and this entry was first written as if the gap were
a convenience flag. **It is a scope gap, and the founding sentence is the evidence:** *"be able to
open a group chat among them — select which **ones** you would like to add."* Plural, and the plural
is the feature. The whole point is a room containing the three sessions you already had open, which
today is three invocations, three names drawn one at a time, and no moment at which the operator is
choosing a *set*.

What is built is the picker's first half — the listing — and the selection is degenerate: one id per
run. A real multi-select (mark rows, confirm once) is the shape the ask describes, and it is a
different piece of work from a flag.

*Why it was still right to ship one at a time:* each import is a name, a process and somebody's
money, and there is **no live cap anywhere in this build** — so an unbounded `--all` across 428
transcripts is the failure `cmd/wake/mcpguard_test.go` refuses a spawn tool for, arriving at the
shell where nobody would think to refuse it. One at a time is the bounded version of the right
feature, not a substitute for it.

*Closes with:* the live cap (`internal/core/pool.go`, still **NOT BUILT**) for the bound, and a
selection surface for the ask — which is the same work as the `/import` TUI entry above, since a pane
is where marking rows belongs. Read those two entries together.

**Half-closed 2026-08-12 by `/adopt`, and the remaining half is named below.** `/adopt <id> <id>
<id>` is one draft, one write, N frames and N conversations opening in the room — so there *is* now
a moment at which the operator chooses a set, which is what the founding sentence asks for and what
`wake import` cannot do at any number of invocations. What is **not** built is marking rows: the
selection is typed as short ids copied off the listing, not confirmed by moving a cursor down a
picker. That is a pane with its own key handling and its own focus, which is a different piece of
work from a command; `/adopt`'s listing lands in the room's transcript as a preformatted block,
which is a listing rather than a widget.

**And the live cap is still NOT BUILT, so the bound is still the operator's.** *(Stale 2026-09-29:
`daemon.liveCap` now refuses a spawn past 30 on every path, `/adopt`'s imports included.)* `/adopt` will write
as many frames as there are words in the draft. That is bounded by typing in a way `--all` would
not be — every session is named individually, off a listing capped at ten — but it is not a cap, and
a draft naming thirty sources is thirty processes. The live cap remains the thing that closes it.

## `/adopt` — the room's half of session importing, 2026-08-12

What the TUI entry above did not close, and what building it turned up.

### The listing in a pane is a block, not a picker — PARTLY SUPERSEDED (2026-09-29)

**The pane now exists, under `/resume`:** a modal, type-to-search, multi-select picker over parked and
on-disk sessions (`internal/ui/resumepicker.go`, PR #102/#112). `/adopt` with no argument still
prints the block below; whether it should open that picker (as a fork) is the open half.

`/adopt` with no argument puts the shell's own listing into the room's transcript, fenced, capped at
ten rows. It is the right amount of surface for a command and it is not the picker the founding
sentence describes: there is no cursor, no marking, no confirm, and no filter. An operator with 428
transcripts who wants the fifth-newest one from a directory that is not in the top ten has to run
`wake import` at a shell to see it.

*Closes with:* a modal pane. That needs `App.Update` key routing, a focus that is neither of the two
composers, and a place in `layout.go` — `internal/ui/app.go`, `panes.go` and `layout.go`, none of
which is one lane's file. **The cap and the block are the honest intermediate**, not a stub: the row
count is named, the remainder is named, and the verb that lists all of them is named.

### The listing has no filter, and recency is the only order there is — PARTLY SUPERSEDED (2026-09-29)

**The `/resume` picker filters** on name, directory, branch, preview and id (PR #112); `/adopt`'s
block is still recency-only.

`daemon.Discoverable` sorts by mtime and nothing else. In a pane that makes the cap a *recency*
window, which is the right question most of the time — the sessions somebody has open in terminals
right now are the recent ones — and useless for "the one in `delta-agent`". A directory filter is
the obvious next thing and it belongs with the pane rather than with the command, because filtering
without a cursor is a second grammar on the same draft.

### ~~`/adopt` is not in the legend, and that is the legend rule rather than an omission~~ — SUPERSEDED (2026-09-29)

**Superseded:** the room advertises its commands in the `/` completion menu — `commandMenu` lists
`wakeVerbs()`, `/adopt` among them (`internal/ui/completion.go`, `completionmention_test.go`) — and
the legend itself is drawn only while an arm is live (PR #31). `⌃X` and `⌃Y` are both bound now.
Original entry follows.

`ui.legendEntries` names **keys**. `/adopt` is a word typed into a composer, like `/resume`, `/new`,
`/name` and `/task` — none of which is in the legend either. Whether the room advertises its slash
commands anywhere at all is a real gap and it is five commands wide now rather than one.

*Closes with:* a decision about where a room says what it can do. Not a key: nothing may be built on
`⇧⇥`, and the two unshadowed chords left (`⌃X`, `⌃Y`) are worth more than a command that is already
typed in four characters.

### The two sentences an adopted session says are said in two places, not one

**Checked rather than assumed, and the first draft of this entry was wrong.** An adopted session
arriving in a room goes through `ui.startArrived` → `SnapshotNotice`, and it takes the *unnamed*
arm — `forkOpenedUnnamed` — because an import's `ParentID` is a session id no fleet holds. So the
sentence is well formed and true: *"@sydney is a fork. It has its parent's conversation as of now -
nothing the parent does next reaches it."* There is no hole.

What it does **not** say is the half that is specific to a stranger's session: that Wake cannot tell
whether the original is still open in a terminal. `/adopt` now says that itself, on the **ask** —
the card-arm argument, because the moment an operator can still decide otherwise is before the frame
is written. So the two claims `cmd/wake`'s `importedNotice` makes are both made in a room, in two
places rather than one.

*What is still owed:* one spelling behind both surfaces. `importedNotice` lives in `cmd/wake` with a
stated reason — *"there is no keystroke that imports"* — and **that reason expired the moment this
branch shipped**, which is a rung-7 instance in prose rather than in a test. The sentence names no
shell verb, so it could move to `internal/ui` and be read back, which is `ParkedNotice`'s
arrangement. Not done here because the two sentences are not the same sentence today: the shell says
it once, on arrival, with the assigned name; the room says the snapshot half on arrival and the
copy half on the ask. Unifying them is a wording decision as much as a move.

### Two of the daemon's import refusals now reach a room, and both send the reader to a shell

**Found by building `/adopt`, and it is the defect `CLAUDE.md` already records repairing one verb
over, arriving at a third door.** `importSource`'s five refusals were written when the only client
was `wake import`, so naming a shell verb in them was exactly right. Two are now reachable from a
composer:

- **already in this fleet, not parked** (`heldRefusal`) — *"open it with `wake attach <id>`, or
  branch it with `wake fork <id>`"*. In a room both of those already exist as keys: `⌃D` opens the
  conversation and `⌃F` forks it. The operator is told to leave.
- **the source has already been imported** (`explainHeldSource`) — gone since BUG-121: a fork is no
  longer a holder of its source, so a second import is allowed and there is no such refusal to word.

The **parked** arm is already correct and is the proof the pattern is known: it leads with
`/resume <name>` *"in the room"*, because `wake attach` refuses a parked session. That repair was
made when the room grew `/resume`; the room has now grown `/adopt`, and the same two sentences one
door over did not travel.

The other three are fine as they stand: the empty-source and malformed-id arms are unreachable from
`/adopt` (it resolves client-side and sends whole UUIDs or nothing), and the no-directory arm names
no verb at all.

*Why it is not fixed here:* the daemon cannot see which surface asked, and it should not — the frame
is the same one. So the fix is a sentence naming both ways, which is a wording change in another
package's file at the end of a branch, with `TestEveryShellVerbASentenceNamesIsOneThisCommandDispatches`
and the slash-prose guard both over it. It is one edit and it should be made deliberately.

*Closes with:* `heldRefusal` naming the key beside the verb, the way the
parked arm names `/resume`. Note the asymmetry that makes this worth stating rather than obvious:
a refusal read at a shell and a refusal read in a room are the **same string**, and only one of the
two readers can act on `wake attach`.

### `Sessions` is a seam with one implementation and no fake in production

`ui.Sessions` is injected by `cmd/wake` and the only implementation is `machineSessions`. A model
built without one answers `/adopt` with "wake cannot read the claude sessions on this machine from
here", which is a legitimate shape (every unit test in `internal/ui` is one) and is also exactly
what a dropped `.WithSessions` looks like.
`TestEveryRoomThisPackageBuildsCanSeeThisMachine` derives the call sites and is what stands between
those two, because nothing behavioural can tell them apart.

*~~Unrecorded~~ Measured (PR #112, 2026-09-22):* 3.58s read sequentially over ~360 transcripts, 0.85s
fanned across `discoverWorkers`; reads stay whole (deep cwds). Original: how long
`daemon.Discoverable` takes on a 428-transcript machine. It is off the draw
goroutine, so a slow walk is a delay before the block appears rather than a frozen room — but
nobody has measured it, and the number would decide whether the cap should also bound the *walk*.


### 97 of 428 sessions cannot be imported, and 4 of them are a fixable case

`verifiedDir` proves a directory for 331 of 428. Of the 97 it cannot:

- **93 are transcripts whose directory has been deleted.** Nothing to fix; the conversation exists
  and the place it ran does not. Listed with the reason, which is the right answer.
- **4 are the `--worktree` shape** (§3): the transcript sits under the directory the session was
  *started* in while every `cwd` in it names the worktree. Wake refuses because nothing in the file
  says which of the two is the resume directory.

*What would close the second:* a recording of what `--resume` actually does for a `--worktree`
session — whether it must run in the original directory (in which case the containing slug is the
answer and Wake could decode it *for this shape*, where the ambiguity is between two known
candidates rather than unbounded) or in the worktree. Unrecorded, and 4 of 428 is not enough to
guess on.

### The preview is `lastPrompt`, and 4 of 428 have neither source

Measured: 379 of 428 carry a non-empty `lastPrompt`, 390 carry a `customTitle`, 424 carry either.
The four with neither are listed with an empty preview line, which is correct and slightly bare.

*Unrecorded:* whether either key is stable across claude versions. Both are read defensively —
`decodeString` treats any non-string shape as absent — so a format change degrades the preview and
breaks nothing.

### `daemon.oneLine` and `mcp.oneLine` are two functions doing one job — PARTLY STALE (2026-09-29)

**Now three:** `internal/ui/oneline.go`'s `oneLine` flattens an agent's stderr and a model-written
subagent name the same way, and `mcp.oneLine` moved to `internal/mcp/oneline.go`. The leaf package
is still owed.

Both flatten untrusted text to a single line before it reaches a line-oriented surface. They are
genuinely not the same call today — `mcp`'s is unexported, in a package `daemon` does not import,
contains an **agent's model output** for a **model's** context, and has a bound derived from a
30-agent roll-up; `daemon`'s contains an **operator's own earlier prompt** for a **terminal**. But
the containment rule is identical and the reason it exists is identical, and two copies of a
security-relevant flattening is exactly how one of them drifts.

*Closes with:* a leaf package both can import — `internal/notice` is the precedent for that shape —
taking the character classes and leaving the bound at each call site, since the bounds are
legitimately different. Not done here because `internal/mcp` was another lane's file.

### `--fork-session --session-id <an id that already has a transcript>` is still unruled

`maySpawn` checks `s.holds(f.SessionID)` — the **fleet** — not the disk. A client that is not
`wake import` can therefore put an id that already has a transcript in `SessionID`, and
`2026-08-10` findings §12 names that exact row as the one that decides *"whether §10.5's danger is a
silent empty session or a loud exit 1"*. Unrecorded.

**Pre-existing and not this branch's**: `wake fork` has the identical hole and mints client-side too,
and it is unreachable through the shipped CLI, which mints a fresh UUID every time. Recorded here
because session importing is the change that made somebody look.

*Closes with:* one cheap process against an id whose transcript already exists — it is the row
`2026-08-10` §12 already asks for, and it belongs with fork rather than with importing.

### The airlock ruling `discover.go` asks for

`discover.go` reads claude's **on-disk transcript**, which is a second Claude format and therefore a
second leak. It is contained to one file and policed across the tree
(`TestTheTranscriptKeysAreSpelledOnlyInDiscover`), which is `argv.go`'s pattern applied to the
second offender — but `CLAUDE.md`'s non-negotiable says the airlock is *five files in
`internal/core`* (four when this was written; `localreply.go` joined 2026-09-27), and this is
another place in the tree that knows Claude's JSON.

*The question somebody has to rule on:* does the airlock's file set grow, does the rule get restated
to name *formats* rather than files, or does discovery move behind `internal/core`? The third is the
tidiest and the worst: `internal/core` sits **below** the daemon and knows nothing about fleets, and
a filesystem walk over a user's whole project history there would be the same dependency inversion
the spec's `internal/core/mcp.go` was rejected for.

*Blocks:* nothing. *Costs if left:* the next person who reads the non-negotiable will believe it.

---

## 2026-08-12 — undo for destructive actions, re-scoped against the build

§17 pairs *"mouse throughout"* with *"undo for destructive actions"*, and
`docs/superpowers/specs/2026-08-12-phase-4-scope.md` §2d already says Phase 3 changed the item's
shape. This is that re-scoping done against the code, with what was excluded and why.

### The five destructive actions, and the verdict on each

| Action | Reversible today? | Verdict |
|---|---|---|
| `wake stop` | **no, deliberately** | **excluded** — see below |
| `⌃C` park | yes, `/resume` | nothing to build |
| `⌃Q` park-all-and-quit | yes, the park book and `announceParked` | nothing to build |
| `⎋` interrupt | **no** | **no true undo exists**; prevention deferred, see below |
| a **deny** (or allow) on a card | **no** | **no true undo exists**; the two-press settle shipped instead |

**`wake stop` is excluded and no undo may be built for it.** Spec §2 makes it the one ending there
is no way back from, and that is *why park exists*. The park book already carries the argument from
the other side: `quitStop` clears the book precisely so a stop cannot leave twenty sessions for the
next `wake` to offer back — *"a stop that left twenty sessions … would make it reversible by
accident"*. An undo here would be that accident on purpose.

**Park and `⌃Q` are the two §17 was mostly about, and Phase 3 answered them.** `⌃C` also already
*refuses* the one state in which it is destructive — a blocked agent, where closing stdin writes a
denial the operator never made that survives the wake — and names `⎋` instead. So the item as
written is largely already shipped, under a different name.

### Why undo is a category error for the two that are left

Both an interrupt and a deny are **speech acts to a model**. Once the bytes are on the agent's
stdin the model's context contains the fact, and this build's own recordings say there is no
retraction on the wire:

- a well-formed allow written after an ask is gone produces **no frame, no error and no tool run**
  (`2026-08-09-interrupt-permission-findings.md`, quoted in `CLAUDE.md`);
- whether a **denied** ask is ever re-put is **unrecorded** — no fixture denies an
  `AskUserQuestion` or an `ExitPlanMode` at all (`2026-08-09-question-findings.md` §9);
- an interrupted turn is **billed and aborted**, and `modelUsage` does not come back.

So the honest reading of the four candidate shapes:

- **A re-ask** — telling the agent the operator changed their mind — is a **new turn**, not an
  undo, and it needs behaviour nobody has recorded. **Not built, and not designed around.** See the
  spike below.
- **A grace window on a clock** was rejected. It delays the action the operator asked for, and for
  `⎋` that is the wrong direction outright: *"stop what you are doing" is the thing an operator
  needs most urgently* (`send.go`). It also costs a timer per keystroke and makes the UI lie for the
  length of it.
- **A confirmation** is the only shape left — and it is worth building here **only because it is
  also the grace window**: the frame has not been written, so the action is genuinely still
  recallable, with the window bounded by a keystroke instead of a clock.

### What shipped: the two-press settle (`a0e199e`)

The card's own keys, in this task's lane. The argument, the guard list and the mutation battery are
in that commit and in `CLAUDE.md`'s card-keys paragraph. The finding underneath it is worth keeping
separately: **`cardkeys.go`'s own header claimed the empty-composer gate closed the "analyse"
failure, and it closes half of it** — the half that starts a sentence was open, because the first
character of every draft is typed into an empty composer.

**The first cut of the mechanism was defeated by the accident it exists to catch, and the fix is
`2c8f53c`.** The confirm was the arming rune, and the arm ate that rune — so the universal recovery
from a vanished character (type it again) *was* the confirm, and `add` is three card keys in a row.
The confirm is `↵`. The other half was that a card can be blocking an agent with nothing on screen:
`roomPane` clips the key line first, so at pane height ≤ 8 neither press drew anything.
`App.cardFullyDrawn` gates the whole path now. Both were found by review, both were reachable, and
both are named in the mutation battery.

**Allow was armed as well as deny, which is wider than §2d's list**, and deliberately: they are one
`settleCard` writing one irreversible frame, the accident that produces the wrong one is identical,
and an accidental *allow* runs a tool, which is worse than an accidental refusal. Arming only deny
would have left the hole in the direction `cardkeys.go`'s own comment names as unsafe.

### What did NOT ship, and who owns it

1. **~~`⎋` interrupt has no prevention, and the code is in another lane.~~ The targeting half is
   FIXED (`2c8f53c`); the rest stands.** This item was filed *"Blocks: nothing"* and that was
   wrong: it blocked the interrupt half of §2d, which is one of the two things §2d says is left.
   - **~~Its target may not be the agent whose card is up.~~ FIXED.** `interruptTarget` read the
     focused DM else the *roster cursor* and read nothing of `a.cards`. Confirmed by driving
     `App.Update` rather than by reading: with sydney's card on top and the cursor on robin,
     `tea.KeyEsc` wrote `rpc.FrameInterrupt` for **robin**. Two consequences the first filing did
     not draw — `⌃C` shares the target, so `parkWouldDeny` was keyed on the agent that was *not*
     blocked; and `⎋` is the only recorded thing that bounds an accidental allow's *consequence*
     (`interrupt-mid-tool.jsonl` interrupted a running `Bash`), so it mis-fired exactly where it
     was most needed. The card then beat the cursor — **and that middle case is gone as of BUG-2
     (`bugs.md`), with the room's card.** `interruptTarget` is two cases now, the focused
     conversation and the roster pick, so `⌃C` from the room parks whatever is picked and the cost
     recorded here no longer applies. What motivated the ordering is untouched: `parkTarget`
     refuses a blocked agent on the agent's *state*, never on whether a card is drawn.
   - **~~Still open: `⎋` is a single unmodified key that destroys an outstanding ask and a billed
     turn~~ BUILT, `feat/card-offers-interrupt` (2026-08-20), in the shape this entry predicted.**
     The card's unarmed key line carries `esc interrupt` — spelled from the legend's own constants
     so the two surfaces cannot drift — and it is the *first* clause dropped when the line will not
     fit, because the legend carries the same key on every pane where the digits and the refusal
     exist nowhere else. A two-press `⎋` stays rejected for the urgency reason; the key is still
     gated on nothing, and making the destruction visible beside the answer keys is the whole of
     what shipped.
   *Blocks:* the interrupt half of §2d. *Owned by:* whoever designs the card's own interrupt.

2. **A re-ask needs a recording spike and this task did not write one**, because nothing here was
   designed around it. What it would have to establish, none of it recorded:
   - what the CLI does with an ask that was **withdrawn and then reissued** — whether the model
     re-asks at all, and whether the new `request_id` is routable;
   - whether a **stale answer** written after a turn was interrupted errors, is ignored, or lands
     (`2026-08-09-question-findings.md` §9 lists this by name);
   - what a **denied** `AskUserQuestion` / `ExitPlanMode` reads as to the model, and whether the
     agent re-asks (same §9 — *"a denied plan is the more urgent of the two"*).
   Method: `2026-08-09-question-findings.md` §10.

3. ~~**`[d]eny` still cannot carry a typed reason**~~ **BUILT (verified 2026-09-29):** `d` opens a
   `deny reason` box and `↵` sends the typed text (empty keeps `cardDenyReason`) —
   `internal/ui/cardanswer.go`'s `beginDeny`/`commitAnswer`. Original: the existing Phase 2 Task 10
   item stands, and
   the two-press settle does **not** close it. But it changes the shape available: the arm is a
   state in which a card is up, the composer is empty, and the next keystroke is already claimed by
   the card. *"Deny with this text"* could plausibly be *"press `d`, type, press `d`"* — which is
   the one branch that does not re-open the letter-key hazard, because the second `d` is only a
   confirm while an arm is live. **Not built, and it needs the same designing the original item
   asked for**; recorded here so the next person does not re-derive the obstacle.

### Residuals of what shipped, all known and none fixed

- **The arming press eats its rune.** Typing `add the tests` into an empty composer with a card up
  leaves the draft as `dd the tests`. That is the trade taken on purpose — a lost character instead
  of a lost decision — and the card says what happened while it happens. Returning the rune to the
  composer as well would need to write into `Composer` to clear it on the confirm, and it would
  make a one-character draft of `a` or `d` ambiguous with an arm. **Not** the reason it was left the
  first time, which was that `composer.go` was another lane's file; that lane has merged.
- **A digit still eats a rune the same way**, and always did: `1` on a question picks an option. It
  sends nothing, so it is not in this item's scope.
- **~~The card's key line still advertises `[a]llow` / `[d]eny` while the composer is non-empty~~
  FIXED, `feat/card-offers-interrupt` (2026-08-20)**, by exactly the threading this entry priced:
  `Cards.View` takes a `typing` bool from `cardBlock`, and while the composer holds a draft **the
  focused pane's** key line reads `keys return when the draft is sent or cleared` and brackets
  nothing — so the bracket bijection guard sees no rune on a line whose point is that no key is
  live. Scoped to the focused pane because cardKey reads only `a.cardOf(a.focus)`: an unfocused
  pane's card keeps its labels — a pre-existing looseness this entry never covered — since a draft
  in another pane's composer was never what made *its* keys unreadable. The pty harness had
  been asserting the dishonest line by name: `TestACardIsDeniedAndAnArmIsCancelled` awaited `[d]eny`
  with `z` in the draft and then had to backspace before the key worked.
- **A second client can settle the same ask**, and the arm is per-client. Unchanged by this, and
  the same residual `Cards.Reconcile` already carries.
- **`docs/superpowers/specs/2026-08-12-phase-4-scope.md` §1 still reads NOT BUILT** for undo. Left
  deliberately: it is *"a draft for the owner to argue with"* and this item is now partly shipped,
  partly deliberately excluded and partly deferred, which is a status call for the owner rather
  than for the branch. Recorded here because it is rung 7's second-instance shape — a claim about
  the build, in prose, deriving from nothing.

---

## From closing outstanding bug 3 — `⌃Q` waits for the daemon, 2026-08-12

Branch `fix/park-confirm`. `⌃C`'s half closed on 2026-08-11; this is `⌃Q`'s, plus what the work
turned up and did not take.

**What shipped.** `⌃Q` writes `rpc.FrameStatus` behind its `rpc.FrameParkAll` on the same
connection and does not end the program until the daemon has answered. `serveClient` dispatches one
connection's frames synchronously and in order, so that reply cannot come back before the ParkAll
was dispatched — which is `beginQuit(quitPark)`, the point at which the daemon is provably ending
as a park. **No new frame kind and no daemon change**, which is Task 14's precedent taken as-is.
`ui.App.ParkedFleet` gains the reason as a third return so `cmd/wake.leavingLine` cannot read the
count without it, and `parkAllLine` promises a parked fleet only where one was confirmed.

**What did not transfer from `wake mcp`, and it is the whole design difference.** `act` dials a
connection per call and blocks reading it with nothing else on it. A TUI has one long-lived
connection carrying the whole fleet's events, drained by `internal/ui/inbox.go`'s pump, and nothing
that renders *or blocks* may sit between that socket and the ring. So the answer arrives the way
every other frame does and the wait is a state on the model. `ui.parkAllSettled` is the one place
the program may end for `⌃Q`, reached from four — the reply, a write that failed, the deadline, the
hang-up — first one wins.

### Still open, and re-ranked out of item 3

**~~A park the daemon could not *write down* reaches only the daemon log.~~ Tier-1 CLOSED 2026-08-24
(`fix/park-writedown-visible`):** `warnUnbooked` (`internal/daemon/park.go`) broadcasts a `FrameError`
from both `parked.add` failure arms; rendering it through ⌃Q's teardown is what is left. Task 5's m1, carried
through item 3 and **not taken here**. `completePark`'s `s.parked.add` failure is logged and
nothing else; `agent.stateLocked` reports the session parked regardless, so `⌃C`'s confirmation
says *"@alex is parked — /resume alex brings it back"*, which is **true until the daemon exits** and
false afterwards. `bookParked` already counts this (*"N are parked and could not be written down"*)
and also only logs it. It is `internal/daemon/park.go` rather than `internal/ui`, it needs a frame
or a status field to reach a client, and it is a different fix from this one — so it is its own
item now rather than a clause on a closed one. **Severity: Important.** It is the one remaining way
an operator is told a conversation is recoverable when it is not.

**~~The reply loses a race with `closeClients` when there is nothing to stop, and the numbers are
measured.~~ CLOSED 2026-12-29 (BUG-107):** the asker is answered where `FrameParkAll` is read and the writer
sends its queue before the close (`closeAfterDrain`). The measurement and the argument stand as history: `client.close()` closes the connection without draining what is queued on it, and
`shutdown` reaches `closeClients` in microseconds when `takeAgents` returns nothing live. Against a
real daemon on a real socket, 25 runs each:

| fleet | reply arrived | mean | worst |
|---|---|---|---|
| one live agent | **25/25** | 48µs | 185µs |
| nothing live | **15/25** | 57µs | 118µs |

So over a fleet somebody had already parked with `⌃C`, an EOF is the *ordinary* end of a successful
`⌃Q` as much as it is a crash — and nothing on the wire separates them, which is `wake stop`'s own
sentence about its own EOF. It is therefore reported as *"could not confirm"* with the second clause
in the error text rather than as a third branch, because a line that reads as alarm is a line nobody
reads by the third time.

**The close, if it is ever worth it, is a bounded drain in `closeClients`** — write what is queued,
under the write deadline the writer goroutine already uses, before `c.close()`. It only ever
*delays* the EOF, which strengthens rather than weakens the invariant that the park book is complete
before anything can read it. **Deliberately not taken here**: it is a change to the shutdown path,
whose ordering `EnsureRunning`'s discriminator depends on, from a branch whose subject is a client.
Whoever takes it owns `TestTheParkBookIsWrittenEarlyAndForgottenLate`'s neighbourhood.

**The acknowledgement cannot tell its own reply from a spawn's.** `launch` confirms every spawn,
fork, wake and import with the same `rpc.FrameStatusReply` and no correlator, so a `/new`, `⌃F` or
`/resume` still in flight when `⌃Q` is pressed has a reply of its own coming and
`ui.parkAllTaken` takes the first one. The window is one round trip wide on a connection that is
provably alive and the failure needs the daemon to die inside it — but it is a real narrowing gap
and it is stated in `park.go`'s own header. **Closing it needs a correlator on the frame**, which is
a daemon change, and the whole point of this instrument is that it is not one. Worth revisiting
with whatever next gives `rpc.Frame` a request id.

**`⌃Q` did not get materially slower.** The added cost is one round trip on a socket the client is
already connected to: **48µs mean, 185µs worst, over a fleet with a live agent.** The 3s
`parkAckTimeout` is only ever reached when something is already wrong, and the hang-up settles
immediately rather than waiting it out — so the slowest ordinary `⌃Q` is unchanged to the eye.

**What the operator sees between the keypress and the confirmation is unchanged, and that is the
decision.** `parkingFleet` already named the ask rather than the outcome (*"parking N agents and
closing Wake"*), so the pending state existed and was honest; what was dishonest was the **exit
line**, printed unconditionally off a flag the keypress set. At 30 agents an extra pending line
would be a row nobody reads for 48 microseconds, and a failure drawn on the notice row is drawn
inside an alt screen that is torn down a frame later. So the failure lands on the exit line, which
is the surface that outlives the window, and it is the only new sentence.

### Not taken, and named

- **`⌃Q` still exits 0 when it could not confirm.** `wake stop`'s rule is that anything short of
  "nothing alive" is a non-zero exit; this prints an honest line and exits 0, because nobody
  scripts a TUI keypress and the change has its own blast radius. Worth a ruling by whoever cares
  about `wake` in a script.
- **Item 16 (`"parking 1 agents"`) is untouched**, and the exit line's `(%s)` now carries
  `agents(n)` on the failure path too — so the *exit* line pluralises on both branches and the
  notice row still does not.
- **The `frameMsg` arm of `Update` is a production arm with no production producer.** Pre-existing;
  it now also carries `a.closing()`, which is one line of correctness on a path only tests reach.

---

## 2026-08-12 — from the liveness watchdog redesign

The finding itself (`~86,400 ps spawns a day at 30 agents`) is **fixed**, `fix/liveness-watchdog`:
one `ps` for the whole fleet, on a schedule that decays from each agent's last event and is reset
by one. Measured on the same machine and window: 30 agents 250 spawns → 4, and flat in fleet size.
What follows is what the work turned up and did not close.

**Wake — a dead child is an event, and Wake cannot receive it without changing `internal/core`.**
The brief for this work suggested watching the process rather than asking about it, on the grounds
that *"a `Wait` already runs per session in `internal/core`"*. **It does not, in the one case that
matters.** `core.pump` scans stdout to EOF and only then calls `finish`, which calls `cmd.Wait()` —
and the failure the probe exists for is precisely the scan never reaching EOF, because a grandchild
holds stdout. So `Wait` is never entered and the child stays an unreaped zombie, which is what
`ps` state `Z` is detecting. Two consequences worth writing down:

- **The zero-cost fix is real and it lives in `core`.** **DONE in `core` (found by the 2026-09-29
  audit):** `Session.awaitExit` (`internal/core/ending.go`) is now the session's one `cmd.Wait`, on
  its own goroutine beside the scan, and the forced close runs only after Wait returns plus
  `waitDelay` — the ordered teardown described below, which also makes the `wait4` spike moot. The
  daemon's `ps` probe (`livefleet.go`, `reap_unix.go`) was not retired onto it, so the `SIGCHLD`
  bullet stays open. A `cmd.Wait()` running concurrently with the
  scan would return within `WaitDelay` of the process exiting even with the pipes held, and that
  return *is* the event — no `ps`, no schedule, nothing on a timer at all. It is not done here
  because the naive version has a serious regression in it: `Wait` closes the stdout pipe when the
  process exits, so the scanner would get `ErrFileClosed` instead of a clean EOF *depending on
  timing*, and `scanStopError` reports that as a session that failed rather than one that ended.
  Every ordinary ending would become nondeterministic. Doing it properly means ordering the
  teardown so the forced close happens only after a grace once the process is known gone — real
  work in the most load-bearing file in the tree, and it belongs to whoever owns `internal/core`.
- **`SIGCHLD` is the obvious trigger and it is a trap here.** It is free, it is a wait rather than a
  poll, and the kernel guarantees it for exactly this case. But the daemon's own `ps` children raise
  it too, and the probe cannot tell them apart — signal delivery is coalesced and the forwarding to
  the channel is asynchronous, so draining after a pass races the pass's own signal. Every variant
  tried degrades to a permanent loop at the rate limit: probe → `ps` → `SIGCHLD` → probe. It is only
  safe once the probe spawns nothing, which is the item above.

**Wake — `wait4(pid, WNOHANG|WNOWAIT)` reaps the child on darwin, and there is no portable
non-forking substitute.** Recorded as a spike rather than assumed, because it was the pivot of the
redesign: if the parent could ask the kernel "has this child exited?" without reaping, the probe
would spawn nothing and `SIGCHLD` above would be safe. Measured on darwin/arm64, go 1.26.5:

```
wait4(WNOHANG|WNOWAIT)  live child -> 0 (alive)          err=<nil>
                        zombie     -> pid (exited)       err=<nil>
                        cmd.Wait() afterwards -> "wait: no child processes"
```

So it answers **correctly** and then **reaps anyway** — no `EINVAL`, no signal that the flag was
ignored. `WNOWAIT` is documented for `waitid(2)` on macOS and not for `wait4(2)`, and XNU accepts it
silently. Building on it would have broken `core.finish`'s account of how *every* session ended,
which is the accepted-exit-0-and-wrong shape `identityArgs` already exists for. `unix.Waitid` is
**not defined for darwin** in `golang.org/x/sys` (linux only), so the portable route is closed too.
*What would re-open it:* cgo, or a darwin `waitid` wrapper — both a bigger change than the thing
they buy, unless the `core` item above is taken first, at which point neither is needed.

**FIXED (found by the 2026-09-29 audit):** the fixture ids now carry a per-process nonce
(`testRunNonce`/`testSessionID`, `internal/daemon/harness_test.go`), this entry's own prescription.
**Wake — two concurrent runs of `internal/daemon`'s suite on one machine fail each other's wake
tests, and it is not flakiness.** Found while verifying this work, after wrongly concluding twice
that the failures were pre-existing and then that they were mine. Neither: `resumeSafe` →
`idsInUse` runs `ps -Aww` over the **whole machine**, and the fixture session ids (`idAlpha`,
`idBeta`) are package constants — so a second `daemon.test` binary running at the same time has a
fake `claude` whose argv carries the same id, and every wake is refused with *"a process is still
running under session …"*. Observed directly, two binaries from different build dirs:

```
27782 ... claude ... --resume a11a0000-0000-4000-8000-00000000a11a --name alex    (parent 24549)
27820 ... claude ... --session-id a11a0000-…0997076aa11a --name sydney            (parent 26209)
```

It affects `TestAWokenSessionComesBackUnderItsOwnIdAndName` and six others, appears under `-race`
and without it, and is invisible on a machine running one lane. **It is a property of the fixture
ids, not of the code under test** — nothing in the daemon is wrong. *What closes it:* mint the
fixture ids per test binary (a UUID stamped once in `TestMain`) instead of using shared constants,
so two runs cannot collide. That is a change to `main_test.go` which several lanes touch, so it is
recorded here rather than taken as a drive-by. Until then, **a red wake test on a shared machine is
not evidence** — check `pgrep -f daemon\.test` before believing it.

**Wake — three `wake daemon` processes have been running for over two days from scratch sockets.**
Seen while investigating the above: pids under `/private/tmp/claude-501/wk/` and `.../wk4/`, up 2–3
days. They are on scratch sockets rather than `~/.wake/daemon.sock`, so they are leaked test or dev
daemons and not the owner's fleet — but nothing reaps a daemon whose socket directory was deleted,
and they hold whatever agents they started. **Not touched**, because `wake stop` is this project's
one irreversible verb and these are not this lane's to end. *What closes it:* the owner deciding,
or a rule about daemons whose socket file no longer exists.

**Wake — the pane header has no `✕`, so the mouse cannot close a pane.** Spec §8's own diagram draws
one (`│ @sydney ✕ │`) and §17 puts "Mouse throughout" on the In list. Proposed alongside the bounded
grid and deliberately not taken with it. *Why not:* the name is drawn on the **composer's** top
border, near the bottom of a pane rather than at its top — so a `✕` beside it needs a pane-relative
row the frame does not currently expose, and `App.paneAt` would gain arithmetic derived from
`Composer.View`'s internals rather than from `Regions`. That is a number nothing asserts, which is
the failure mode this file's own rule names. *What closes it:* have the composer report the row its
titled edge lands on, assert that against a rendered frame, and hit-test against **that** rather than
against a recomputed offset. Until then the mouse closes a pane in two steps — click it, then `⌃W`,
which is bound and in `legendEntries` (the legend itself is drawn only while an arm is live,
2026-09-29).

**Wake — the composer's target line and legend are not right-padded, so the rightmost pane's short
rows stay short.** Found by `internal/ui/frame_test.go`.
`lipgloss.JoinHorizontal` pads every block but the last, so a row like ` → @name or @all` reaches 16
columns in a 90-column frame. **Reproduced on a room with no grid open at all**, so it predates the
grid and is not its doing. *Why it is not urgent:* short is the harmless direction - the renderer
clears to end of line, and it is a row *wider* than the terminal that wraps and scrolls the alt
screen. `TestTheFrameNeverExceedsTheTerminalForEveryArrangement` holds that direction and
deliberately does not hold this one. *What closes it:* pad the composer's two chrome lines to the
width they were given, and tighten that test from `>` to `!=` in the same commit.

**Wake — `output_style` and `fast_mode_state` have no picker, and both are on the `init` frame.**
This branch shipped `/effort` and `/model`; those two are the next candidates and are the *safe*
kind, because the `init` frame reports both — so a label built on either self-corrects within a turn,
which is what makes the model's picker honest and the effort one's a memory. *Why not now:* every
picker spends fence budget. `slash.go`'s rule is that a word claude advertises may be claimed only in
a form a committed recording shows inert, so each new word needs **its own** recording under
`testdata/stream/`; the two here have theirs. *What closes it:* record the bare form, add the entry to
`bareOnlyCommands` with its fixture, and give `pickerOptions` a case — the guards fail until all
three exist.

**Wake — `--max-budget-usd` is exposed as of 2026-08-16; what stays deferred is the *observation*.**
The flag is on `spawnOpts`, `rpc.Frame`, `parkedRecord` and `core.Config`, exactly as this entry
specified, and the banner names it in effort's voice — the decision it asked for. **The half that
did not close is spend against the cap.** `total_cost_usd` is a level Wake already reads, so a
percentage is arithmetically available and is still refused: the number **resets to zero on
`/clear`**, so a naive delta silently loses everything before the reset, and a progress bar built on
it would under-report at exactly the moment an operator most wants it. Accumulating per session-id
epoch is what would fix that and is a real piece of work, not a display change. The same absence is
why `agent_status` does *not* report the cap to the manager — a ceiling with no progress beside it
tells a model an agent may stop without saying whether that is imminent, and a manager holds
`send_to_agent`. *What closes it:* per-epoch spend accumulation on the agent, at which point the
cap and the spend are a measurement rather than a claim, and the manager's exemption in
`notInTheStatusReport` can be revisited in the same change. **And what happens when the ceiling is
actually reached is unrecorded** — no fixture in `testdata/stream/` covers it, so nothing is
designed around it; a recording of a session hitting its cap is the cheapest next step.

**Wake — a failover is invisible, and `--fallback-model` is passed anyway.** Landed alongside the
cap. The flag is emitted and survives a park, and *nothing* reports that it fired: the frames a
failover produces are an ordinary turn's, and the one observable that would say so — `init.model` —
is per-turn rather than per-failover, so a session that fell back reads as a session that was
started that way. *Why that is acceptable:* the alternative is not passing it, and an overloaded
model with no chain does not stop one agent, it stops every agent running that model at the same
moment, which is the failure the flag exists for. Being unable to *see* the failover is strictly
better than the failover not happening. *What closes it:* comparing `init.model` against the
`Model` the session was started with and saying so once when they differ — cheap, and deliberately
not taken here, because it is a claim about a model rather than about a cap and belongs with
whoever next touches the status bar.

*One thing found while building it and deliberately not acted on:* the 2.1.233 bundle carries
`"Fallback model cannot be the same as the main model"`, which reads like a constraint Wake should
enforce and is **the Agent SDK's own check**, thrown in the statement that pushes `--fallback-model`
onto an argv it is about to spawn. Wake builds its own argv and never takes that path, so nothing
recorded says what the CLI does with `--model opus --fallback-model opus`. A string comparison could
not close it regardless — `opus` and `claude-opus-5` may be one model and nothing in this tree
resolves an alias. *What closes it:* one recorded spawn with the two equal.

**Wake — a session's effort is readable after all, and now it is read. BUILT 2026-08-29.**
`docs/notes/deferred.md` and `internal/daemon/effort.go` both rested on *"effort is on no frame Wake
receives at all"*, which was true of every frame Wake receives **unasked**. The bare `/model` reply
carries it — `Current model: Opus 5 (1M context) (effort: xhigh)` — and §1 of
`docs/superpowers/notes/2026-08-13-bare-command-findings.md` records that costing `num_turns: 0` and
`$0`. The two reasons this was deferred are both answered rather than dodged. Wake claims the bare
`/model` for its own picker, so a probe *is* a turn the operator did not type — so the daemon sends it
without `noteSent` (it counts as no turn and never marks the agent owed) and `absorbProbe` swallows
the reply at `fanOut` before it reaches any client — a **counter**, so two probes in flight suppress
two replies — while `history.go` drops the reply on its own `Current model:` shape on the way back
(the command line only best-effort; the on-disk slash-command form is a fixture still owed, see
`docs/live-testing.md`), so the level appears in no transcript. And the level is
parsed out of **English an assistant wrote**, which stays behind the airlock: `core.IsModelReply` and
`core.EffortFromModelReply` live in `vocabulary.go`, asserted against `testdata/stream/bare-model.jsonl`.
The confirmed level lands on `agent.confirmedEffort`, published as `SessionStatus.Effort` (preferred
over the asked-for one), and the probe fires once on `init` and again after an `/effort` change. Park
still relaunches from the asked-for level, so a probed `auto`/`ultracode` never reaches an argv, and
`parkedRecord` gains nothing — a woken session re-probes.

**Wake — the manager may not set effort or model on other agents, and this is a refusal rather than a
gap.** `cmd/wake/mcpguard_test.go` already refuses `mode` on the argument that a manager which could
set one would be *the fleet deciding it will not be asked*, in every future decision that session
makes rather than one, and that it shows up in no row the tool surface returns. Effort and model are
the same class and cost more per turn. The MCP surface stays at five tools
(nine as of 2026-09-29: `send_to_team`, `set_team`, `set_color` came in PRs #106/#110; none sets
effort or model). *What would reopen it:* a
version of `managerVerbs` where a configuration change is visible in the room as an event, at which
point the argument is about cost rather than about invisibility.

**PARTLY DONE (found by the 2026-09-29 audit):** answer mode (`internal/ui/cardanswer.go`) now gives
an `Other…` row answered in the operator's own words and a `d` refusal whose reason is typed. What
stays open is a note riding *alongside* a chosen option, which is still unrecorded.
**Wake — a question card has no free-text channel, where claude's own question screen has two.** The
native screen offers *"press n to add notes"* and a *"Chat about this"* line beside the options, and
Wake's card offers neither: the options, the digits, `↑↓`/`↵`, and a refusal carrying one fixed
sentence (`cardDenyReason`). *Why not now:* nothing records how either travels. The recorded corpus
covers the answer path exactly once — `updatedInput.answers`, question text to option label
(`question-answer.jsonl:37-38`) — and there is no recording of a note riding alongside it, so a field
invented here would be §9's forbidden shape in a second place. The deny reason *does* reach the model
verbatim, which makes it the one channel that exists, and it cannot be typed because the composer has
to be empty for a card key to be read at all. *What closes it:* a recording of a question answered
with notes, or a decision that the refusal may be composed — which is the same unresolved question
`cardDenyReason`'s own entry above already names, now with a second caller.

**Wake — the per-question header and the per-option preview are resolved as of this branch; only
`multiSelect` is still dropped.** `core.AskDetail`'s doc comment used to rule out all three together,
and the argument for the first two was the room's: a preview is a document, the room is a hub, and
deep reading is DM work. That stopped holding when a question became answerable in a conversation,
which is a 1:1 pane with room to read in. `Question.Header` and `Option.Preview` now carry them,
`header` and `preview` are policed vocabulary, and `internal/ui/preview.go` draws the sample in three
tiers — beside the options, stacked under them, or dropped. **The room's original ruling survives as
the third tier**, which is why dropping is a designed outcome rather than a failure case. The
multi-select entry above was the only field left out, and it closed on 2026-10-18.

---

## ~~2026-08-14 — a column drag jumps where a row drag glides~~ CLOSED 2026-09-30 (`fix/divider-drag-glides`)

**Closed the way the entry below says.** Mid-drag each pane is drawn at the width it is wrapped for
and cut or padded, row by row, to the width the drag gives it (`fitCells`), at `frameRegions` — the
layout at the pending split (`drawnRegions`, shared with the room's settle fix). A pane is never
handed the pending width, so no motion re-wraps. Letting go commits the drag at once (`letGo`): the
settle coalesces motions, and none follow a release. The one mouse event a held button still sends,
the wheel, hits the columns as drawn. A window drag keeps its clip: its column count can change
mid-drag. Taking hold of the divider clears the selection, which also closes a hole the entry did not
name — the divider's settle re-wrapped both panes under a highlight left standing. A release while
a window drag is also in flight leaves both to the shared settle, since the width is still moving.
`Layout.DragDivider` now solves the split against the running total `share` rounds on, so among
three or more columns the divider lands on the pointer's column rather than a cell off it (on
`main` too, once settled).
**Left as they were on `main`, and why:** a hand that rests on the divider past `resizeQuiet` gets
its settle and re-wraps mid-drag — the settle's own rule, which the window drag shares, and what
gives a resting hand reflowed text rather than a cut; and a grid key (`⌃W`, `⌃Y`) pressed while the
mouse holds a divider leaves the drag's weights indexed for the old grid, so the split lands on
whatever column now sits there — `main`'s settle applied the same stale weights. The original
entry is kept below.


**Wake — dragging a vertical divider moves nothing until the drag ends, while dragging a stacked
column's rule tracks the pointer.** Asked for by the owner after a real screen, and it is the cost
model rather than an oversight. `App.mouse` applies a rule drag at once — `Layout.DragRule` then
`resizePanes` — because rows are free: `DM.SetSize` re-renders only when the *width* it is given
differs from the one the transcript is wrapped for, so a taller or shorter pane moves a window over
lines that already exist. A divider drag goes through `changeGeometry` instead, which puts the new
`Weights` on `App.pending` and calls `applyHeightOnly` — and `applyHeightOnly` writes the height and
nothing else. `App.regions` reads `a.layout.Weights`, so **the divider stays where it was until 80ms
after the button comes up**, then jumps to where the drag left it. `clipMidDrag` gives no partial
relief: it fires only when the *terminal* has become narrower than the layout, which a divider drag
never makes true. The debounce is load-bearing — a re-wrap is 248ms at 3,000 events, measured, and
mode 1002 delivers a motion message per cell crossed.

*Why not now:* smoothness here is not the free thing it is for rows, and the honest version of it
changes what the frame means mid-drag. The approach that keeps the cost model is to separate **the
width a pane is wrapped for** from **the width it is drawn in**: render each pane at its current
wrap width, then clip the shrinking side and pad the growing side out to the pending width, per row.
That buys a divider that follows the pointer for one ANSI-aware pass per row — the instrument
`clipMidDrag` already uses and this tree has already priced — with the real re-wrap still happening
once, on settle. What it does not buy is reflow: mid-drag the shrinking pane's lines are cut at the
new edge and the growing pane shows a blank gutter, and the prose snaps into place on release. There
is no version of that without paying the 248ms, so it is a thing to decide rather than a detail to
get right.

*The trap, and it is silent:* `DM.View` re-enters `SetSize` whenever the width it is handed differs
from `d.width`. So a pane drawn at the *pending* width re-wraps on every motion message with nothing
on any wire to say so — the debounce defeated by the change meant to make it look better. Mid-drag
the panes must be drawn at the old width and clipped afterwards, never sized to the new one.

*The second one:* `Layout.Hit`, `Layout.PaneLeft` and the selection's anchor all read `a.layout`.
Draw at the pending weights and the screen is at one geometry while the mouse is answered at
another, for the length of the drag plus the settle. A button is held throughout, so a click cannot
land in the wrong pane — but a selection taken before the drag, and the wheel, both can.

*What closes it:* a draw path that takes wrap width and draw width as two arguments rather than one,
a per-row clip-or-pad that is a strict no-op while `App.dragAt` is `noDrag`, and one source of truth
for the mouse's geometry during a drag. The guards that decide whether it worked already exist:
`TestADividerDragCostsOneReWrapPerPaneAndNotOnePerColumn`,
`TestADragCostsOneReWrapWhenTheLoopRunsEveryCommand` and
`TestTheFrameIsNeverWiderThanTheTerminalMidDrag`, plus `idle_bench_test.go`'s 248–268µs budget for
`App.View`, which is what catches a clip left running on every frame rather than only during a drag.
The two alternatives are worse and are written down so nobody re-derives them: live reflow is the
248ms the settle exists to avoid, and a rubber-band divider drawn at the pending column while the
panes stay put draws a `│` through the middle of a pane's text.

**2026-08-15 — a room message aimed at one agent does not come back.** *FIXED 2026-09-29
(`fix/room-gaps`) for turns sent after the change: the uuid Wake stamps is recorded as the turn's own,
so a room send marks its uuid (`roomprovenance.go`) and a direct `@noah` comes back in noah's thread —
provenance on disk without changing what the model reads (decisions.md, 2026-09-29). Older transcripts
restore exactly as below.* `roomHistoryLines` restores a
turn you typed only when two or more transcripts hold the same text within `broadcastWindow`, because
one transcript cannot distinguish `@noah do this` sent from the room from `do this` typed into noah's
own pane, and a DM is private. So `@all` and `@noah,@robin` come back and a single-target room
message does not. *What it blocks:* nothing. *What closes it* is something on the wire that survives
into claude's transcript and says which surface a turn was typed on — there is nothing today, and
`FromRoom` is explicitly not it (no frame carries it and nothing on the wire could). **Do not close
this by relaxing the rule to one transcript**: that is the private-turn-in-the-group-chat outcome the
rule exists to prevent, and it is silent.

**2026-08-15 — the room's restored prefix holds nothing Wake itself wrote.** `!cmd` output, notice
rows and the `/mcp` panel are drawn into the room and are in nobody's transcript, so a reopened room
has the agents' side of an hour and none of Wake's. *What it blocks:* nothing. *What closes it* is a
room log of Wake's own, which the ruling in `decisions.md` refused for the non-negotiable rather than
for cost — so closing this means re-arguing that, not writing the file.

**2026-08-15 — the room's working line names one agent and counts the rest, so a second long turn is
a number.** `roomWorkingLine` is one row by construction: a row per working agent is thirty rows of
transcript at fleet size, and rows that come and go move the pane's height. With three agents working
the two that are not the oldest are `+2 more working` and nothing else — no name, no age. *What it
blocks:* nothing; the roster draws a spinner per row and `⌃X` reaches a blocked one. *What closes it*
is a decision about what the room may spend on chrome, which is the same question a room last-read
marker asks, so the two are worth taking together.

**2026-08-15 — a fork's own conversation is not restored to the room either.** *FIXED 2026-09-29
(`fix/room-gaps`): the corpus was checked — there is no fork marker, but a fork copies its parent's
records under the same **uuids** (`testdata/transcript/fork-child.jsonl`), so `forkCopies` draws a
copied record once and `isFork` is gone; forks are asked about while their parent runs, and a woken
fork's copy no longer passes for a broadcast (decisions.md, 2026-09-29); the daemon leaves a fork's
inherited records out of its room history against the source transcript read whole (`inheritedBy`).
**Still open:** a fork woken from the park book has no lineage, so its inherited records are told
apart only by what the parent's own tail still shows, and kept by arrival order.* `isFork` refuses a room
history ask for any session carrying a `ParentID`, because a fork's transcript opens with every line
its parent had at the moment it was taken — and the parent is usually in the same report, so asking
draws that prose twice under two names. What it costs is the fork's *own* turns after the fork point,
which nothing brings back. *What it blocks:* nothing. *What closes it* is knowing where the fork point
is in the file: `daemon.launch` knows the parent and the moment, and `parked.json` deliberately holds
neither a ParentID nor anything else about lineage. A `--fork-session` boundary marker in the
transcript would close it outright; nothing recorded says there is one, so **check the corpus before
assuming**.

**2026-08-15 — a session that speaks while its history ask is in flight loses that history entirely.**
`askedAt.lines` drops the whole batch rather than the overlapping turn, following `history.go`'s
shipped trade: a conversation that appears to have happened twice is worse than one that appears not
to have happened at all. On a busy fleet this is the chattiest agents losing their restore most often,
which is the opposite of who you want it for. *What it blocks:* nothing. *What closes it* is folding
per event instead of per batch — the room would need to recognise a live line it has already drawn,
and matching on `(session, kind, text)` is the obvious way and is wrong for an agent that says "done"
twice. **Do not take this without deciding what identity a room line has.**

**2026-08-15 — a restored room holds the broadcasts and nothing else, which on some fleets is almost
nothing.** *Narrowed 2026-09-29 (`fix/room-gaps`): every turn typed in the room after the change
comes back with its replies, by the uuid marker above — not a zero-width prefix or sentinel, so the
model reads nothing new. Still true: a fleet driven from conversation panes restores the room's
share only, which is the privacy rule working.* An agent's prose comes back only inside a turn two transcripts prove was a broadcast, and
prose with no initiator inside the 400-event window is dropped — which is most of a tail, since a tail
usually opens mid-conversation. A fleet driven mostly from conversation panes therefore restores a
nearly empty room. **This is the deliberate cost of the privacy rule** (`decisions.md`), taken by the
owner over the alternative, so it is not a bug to be fixed by relaxing the rule. *What closes it* is
provenance that survives to disk: today nothing records which surface a turn was typed on, `FromRoom`
is explicitly not it, and `parked.json` holds nothing of the kind. A marker Wake wrote into its own
messages — a zero-width prefix, a trailing sentinel — would close it and is a change to what the
*model* reads, so it needs its own argument before anyone tries it.

**2026-08-15 — a synthetic user record closes a public turn in the restored room, and drops the prose
after it — DONE (2026-12-29, BUG-103).** `collapseBroadcasts` and `broadcastIndex` treat every `KindUserText` as an operator turn,
and the corpus has two that are not: the compaction summary and the `<local-command-stdout>` line
(`compaction.jsonl`, the only line in 1004 carrying the envelope). `fold` already drops a subagent
prompt and an interrupt marker — `Subagent`, `Notice` — but neither of these two carries either, and
`stripLocalCommandStdout` unwraps the envelope rather than resolving a notice. So one of them lands
mid-transcript, reads as a new turn, closes the broadcast that was open, and the agent's public answer
after it is dropped.
*Direction:* safe. It drops prose that was public rather than exposing prose that was private, which
is the direction everything else in this feature errs.
*What it does **not** do,* checked rather than assumed: `compact_boundary` is a **system** subtype and
`DecodeTranscriptLine` keeps only `assistant` and `user` records, so the boundary frame itself never
reaches the restore. And since a run containing one session twice is now refused outright, two
identical synthetic records opening a *false* broadcast needs them to be byte-identical across exactly
two sessions inside five seconds, which session-specific prose is not.
*What closes it* is a genuine-operator-turn flag carried out of `DecodeTranscriptLine` — an airlock
change, so it needs the corpus read first for how each record is actually identifiable. **Not
`Echoed`**: `core.Event.Echoed`'s own header forbids keying suppression or de-duplication on it, in
those words, because it conflates replay with synthesis — now confirmed by observation
(`2026-08-31-cross-session-findings.md`, PR #47): a cross-session message replays as `isReplay:true,
isSynthetic:true` and an ordinary replayed send as `isReplay:true` alone, and both fold to `Echoed:true`.
*Closed by* `core.Event.Generated` (BUG-103): the airlock marks the summary by its on-disk `isCompactSummary` and a local
command's output by its whole `<local-command-stdout>` envelope, and `roomHistoryLines` leaves both out of the restore.
*Was not as safe as the direction above:* a turn claude starts itself with no decoded start (a task-notification, a scheduled wakeup, a peer's message)
left a broadcast's turn open, and a summary inside one used to close it by accident and no longer did. *Closed by* BUG-118 (bugs.md): the airlock gives the first
two the started marker a loop's wakeup has, and a peer's message that found the agent idle ends the turn in `collapseBroadcasts`. A
`<local-command-stderr>` record is unobserved (0 of this machine's 89 stdout-shaped ones), so none is marked.

---

## 2026-08-15 — token-level streaming: what shipped, and the five things it did not prove

`--include-partial-messages` is emitted and a conversation shows an answer as it is written. The
granularity ruling and every figure behind it are in `decisions.md`; the headline is that the
per-token render this feature obviously wanted is **65× the shipped design on a 1,024-token block**
and superlinear, and that the shipped design costs **under 1 % of one core** for a second of thirty
streaming agents — with or without every conversation open, which took a second measurement and a
gate (`App.wants`) to make true. **The cost was bounded, so it shipped.** What follows is what the
measurement did not reach.

### 1. The schema has no recording behind it — DONE (2026-08-21)

### 2. The inbox's margin roughly halves, and its drop notice starts lying — DONE (2026-08-16)

---

`inbox.go` sizes `inboxFrames = 2048` against a stated busy fleet of *"30 sessions at ~100 frames/s"*
— 3,000 frames/s, so the 250 ms stall it exists to cover is ~750 frames and the ring is "nearly three
times that". This feature adds a frame per output token: **~1,300 frames/s** at the corpus median
across 30 agents and **~2,800** at its recorded maximum. So the same 250 ms stall becomes ~1,075
frames at the median and ~1,455 at the maximum, and the margin falls from **2.7× to roughly 1.9×–1.4×**.

Still positive, and the ring still covers the stall it was built for. What is worse than the
arithmetic is what happens at the boundary:

- `App.stream` reports a drop as *"this window could not draw fast enough, so the conversation above
  has a gap"* and calls `forgotModes()`. **With partials that sentence is usually false.** A dropped
  partial costs nothing — the completed block follows it — so the notice would announce a hole that
  is not there, and `forgotModes()` would discard a permission-mode belief for no reason. The wire
  says nothing that separates the two.
- The fix has a shape and it is the one `inbox.go`'s own header argues for. That header says the
  buffer *"holds the whole buffer and can choose"*, which is exactly the licence needed: a partial
  arriving for a session that already has an unconsumed partial in the ring can **fold into it**
  rather than take a slot, since deltas are additive. That makes ring occupancy independent of the
  token rate and makes the drop notice mean what it says again. It costs a per-session index under
  `b.mu`, in the one lock on the path between the socket and the draw loop, which is why it was not
  done as a drive-by.

**Whoever takes this owns the notice as well as the buffer.** The cheap half — excluding
`KindPartialText` from the dropped count — is wrong on its own: it makes the number honest and
leaves the ring just as full.

And note what `App.wants` does **not** do for this. Gating the accumulate on a pane being drawn cut
the client's *fold* cost by an order of magnitude at thirty open conversations, and it changes
nothing at all about what arrives: every partial still crosses the socket, still enters the ring,
and is still discarded one layer above it. The rate is the daemon's to reduce, not the App's.

### 3. The daemon's side of the frame rate is unmeasured — **narrowed 2026-08-16**

**The queue half is closed** (see item 2): `client.enqueue` is priced in `cost_bench_test.go` at
8.9ns for a record and 4.4ns for a preview, both allocation-free, and `partialCeiling` keeps a
flood of previews out of the room the record needs. **The encode and write half is still open**, and
it is the larger one — `rpc.WriteFrame` JSON-encodes each event once per attached client, on the
writer goroutine, and nothing has priced that against ~1,300 frames/s with several clients attached.

Every figure in `decisions.md` is **client-side**: `App.Update`, `Fleet.Observe`, `DM.Append`,
`App.View`. Nothing has priced that other end, and the other end is where the multiplication starts.
`internal/daemon`'s own `cost_bench_test.go` is where it belongs, beside `BenchmarkClientEnqueue`.

Two reasons it was left: a partial is ~150 bytes of `rpc.Frame` header around a few characters, so
the bytes are small even where the count is not; and `Event.Raw` does not cross the wire, so the
per-frame payload is genuinely the delta. Neither is a measurement. **Take one before trusting this
at 30 agents with several clients attached** — and note that the soak lanes do not stream either,
which is the same gap as items 1 and 2 of the ranked list one section up.

### 4. `withDM` copies the whole map per write, and streaming is what made that visible

**CLOSED 2026-08-24 — PR #102 (`perf/withdm-pointer-map`).** `App.dms` is now `map[string]*DM`, so `withDM` clones N pointers instead of N `DM` headers; the absent-key/write-through sites (`dm()`, `attachedName()`, `dmFor()`, `clearTaskCursor()`, `echoToRouted()`) are fixed; residual per-fleet-second allocation ~17MB→~47KB. Follow-ups: the `ttft_ms` field and the daemon-side `WriteFrame` benchmark.

**Pre-existing, not caused by this change, and now measured.** `App.withDM` is the one write path
into `App.dms` and it clones the entire `map[string]DM` on every call — deliberately, and its comment
gives the reason: Bubble Tea hands models around by value, so a shared map makes a discarded App's DM
keep growing. The cost is O(conversations ever opened) **per event**, of a value type carrying a
transcript, an event log and a composer.

Nothing noticed because the event rate was low. Streaming multiplies it by the token rate, and
`App.wants` removes the 28 undrawn conversations from the *numerator* without touching the map copy
the two drawn ones still pay: `BenchmarkStreamingFleetSecond` reports **7.4–8.3ms with one
conversation open and 10.3–10.6ms with thirty** — same tokens, same two panes drawn, ~30% apart, and
2MB against 19MB allocated. It grows with how many agents somebody has looked at, which in the
ordinary use of this app only goes up.

Bounded and small today, so it did not block this. **The fix is a real one and it is not this
feature's**: a copy-on-write map is the wrong structure for a value that is written per event and
read per frame, and the cheap version is to key `dms` on a pointer-to-immutable-DM so the clone
copies pointers rather than structs. Whoever takes it owns `withDM`'s comment, which is currently
the correct argument for the wrong data structure.

### 5. Three things decoded to nothing on purpose, each of which somebody will want

All three are one arm in `partialEvent` and none is a gap in the schema:

- **`thinking_delta`.** Claude Code streams thinking as it is generated. Wake folds thinking shut in
  the DM anyway, so streaming it would be per-token work on a block nobody is reading. Reopen it the
  day thinking is expanded by default, and reopen the *cost* question with it: the preview holds one
  tail per conversation, and a second stream needs a second one or a rule about which wins.
- **`input_json_delta`.** A tool call's arguments as they are typed, which is what Claude Code's
  own "⏺ Bash(…" filling in live is made of. It arrives whole on the `tool_use` block a moment
  later, exactly like text — so the same preview shape would work, and the *sidebar* is arguably a
  better home for it than the pane: `Agent.ToolArg` already exists and is drawn per agent.
- **`ttft_ms`, on the frame and not on the event.** Time to first token, handed over for free. The
  working line carries the turn's age and CLAUDE.md's owner-request item 2 records that Claude also
  shows `↓ 59.5k tokens` there; latency-to-first-token is the one number on this frame that says
  something the age does not — a turn that is thinking versus a turn that is queued behind a rate
  limit. It needs a field on `core.Event` and nothing else.
---

## 2026-08-15 — inline completion: what it does not do

The composer now offers what could finish a `/command` or an `@` (`internal/ui/completion.go`,
`completionpath.go`). Four things were deliberately left, and the first is the only one anybody is
likely to notice.

~~**The menu is pinned above the transcript, where Claude Code draws it under the composer.**~~
**DONE 2026-08-16**, reported from real use before anybody hit it here: at 100×30 the menu drew at
rows 0–1 with the composer at row 23, so reading it meant looking away from the word being completed.
It is `Room.menu` and `DM.menu` now, drawn last before the composer, joining the preview, the
heartbeat and the dispatch list below the transcript — which is the rule `DM.View`'s own comment
already stated for those three.

The entry was right that this costs both panes' height accounting, and right about *why* — but the
trap it named turned out to be the easy half. `startSelection` needs no care at all once the menu is
below the transcript: it stops being rows above one, so the offset simply does not move, and
`TestAMenuDoesNotMoveWhereASelectionStarts` pins that. **The expensive half was the bound**, and the
first attempt got it wrong in a way only a sweep could see. `App` clipped the menu against
`paneFloor`, which reads `minHeight` off an **unsized** pane — the status bar is empty and the
composer has no width until `View` sizes it, so the floor came back 4 where the sized pane's is 5,
and the pane drew **one row too tall across a six-height band** and correctly at both ends of it. A
frame one row too tall scrolls the alt screen away on every draw.

So the bound lives in the pane: `Room.menuRows`/`DM.menuRows` clip against `baseChrome` — the chrome
that is not the menu, split out so the menu can be measured without asking for itself — plus the
transcript's floor. **The menu never bounds itself**, which is the composer's rule for the composer's
reason. `TestAMenuNeverMakesAPaneTallerThanItWasGiven` sweeps the whole band against the same pane
with the draft taken back, rather than against the height asked for, because a pane already refuses
to shrink below its own floor and that behaviour predates the menu.

**Nothing narrows the offers except a prefix.** (Still true of commands; a conversation's `@` file
offers are fuzzy since PR #131 — `completionindex.go`'s `pathTier`, 2026-09-29.) `/re` reaches `/resume` and `/rename`; `/rsm` reaches
nothing. Claude Code fuzzy-matches. A prefix is what makes the match explicable — the operator can
see why a row is there — and fuzzy matching over 133 commands on every keystroke is a cost nobody has
priced here. Worth doing only with a measurement in front of it.

**The `@` half offers no description and the `/` half offers none either.** The wire carries command
*names* and nothing else — `slash_commands` is an array of strings — so there is no description to
draw without asking claude for one, which is a turn per session. `internal/ui/picker.go`'s
`detailRow` is right there for the day something carries one.

~~**The directory read happens on the draw goroutine, bounded by entries and not by time.**~~
**DONE 2026-08-16**, and the entry above was wrong about what it was weighing. It read as a cost
question — network mounts are rare, local directories are microseconds — and the cost is not the
latency of the read, it is that Bubble Tea's one Update goroutine *renders and answers keys*: a
stalled `open` takes the frame, every key, and the keys that quit, with the only way out being to
kill the terminal. The "async menu one keystroke behind" it was traded against does not happen
either, because a read is a **listing** rather than an answer: it is held on the menu and narrowed
per keystroke, so typing a path costs one read per directory instead of one per character, and the
paths that are already on screen stay there while the next directory is read. `scanning` dispatches
one `tea.Cmd` at a time and `pathsScanned` folds it, matched on the directory it was of so a read
that outlived its menu is dropped. `TestADirectoryThatNeverAnswersDoesNotStopTheKeys` reproduces the
stall with a FIFO, which is the same syscall parking in the same place.

*One trade is left and is named rather than hidden:* one read at a time is a bound on goroutines,
so a directory that never answers leaves the path half silent **everywhere** — including in another
pane, over a directory that would answer — until it does. The alternative is one parked goroutine
and one held descriptor per character typed into a stalled mount, which is the worse of the two. A
per-directory bound would need a set of outstanding reads and has nobody asking for it.

~~**⌃P is unreachable inside a multi-line draft whose last token is an `@`.**~~ **DONE 2026-08-16.**
Also under-weighed here: `↑↓` are claimed unconditionally by `App.key` for the roster, so ⌃N/⌃P are
not *a* way to move between the lines of a draft, they are the **only** one — and a menu keyed on the
last token of the buffer took them from every cursor position in it, not just from the mention. The
menu is now scoped to the cursor (`Composer.AtEnd`, read by `completing`): it exists only while the
cursor is at the end of the word it describes, which is what "it costs one space" always claimed.
The claim is still on the trailing *token* rather than on any token the cursor happens to be in, and
that is deliberate — an accept replaces the whole draft, and completing mid-draft means preserving a
tail and placing a cursor inside it, which is a feature rather than a fix.

~~**A draft with a leading space gets no menu, and `submit` still routes it.**~~ **FIXED (found by the
2026-09-29 audit):** `commandStem` now reads the word at the cursor, so ` /resume` draws the menu
with the space kept as its `head`. `slash` trims before it
routes, so ` /resume` is Wake's; `commandStem` does not, so it draws nothing. A missing convenience
rather than a lie, and the fix is one `TrimLeft` plus an accept that knows how much it trimmed.

**The directory in `/new <name> in <dir>` gets no menu, and the reader for one is already built.**
The gap is the *trigger*, not the filesystem half. `completing` dispatches on exactly two stems:
`commandStem`, which returns false the moment the draft contains a word break (now: unless the
word at the cursor is a `/command`, which `delta-a` still is not — 2026-09-29) — so `/new john in
delta-a` stops being a command being typed at the first space — and `mentionStem`, which requires the
trailing token to start with `@`. A directory typed after `in` is neither, so it draws nothing, while
the same operator typing `@delta-a` one keystroke earlier gets a bounded, off-the-draw-goroutine
listing. Everything expensive already exists: `completionpath.go`'s `pathMenuFor`, `pathScanMax`, the
`scanning`/`pathsScanned` pair, and the listing-narrowed-per-keystroke design that makes a path cost
one read per directory. What is missing is a third stem — the remainder after `dirKeyword` in a
`/new` draft — and the one decision it forces.

*That decision is what the paths resolve against, and the two roots genuinely differ.* `pathMenuFor`
roots at `a.completionAgent().Cwd` and returns an empty menu when there is none, "because that is
where the agent resolves the reference". A `/new` has no target session at all: `absoluteDir` resolves
its directory against `os.Getwd()`, which is where `wake` was launched. A completion that quietly
borrowed the focused agent's directory would offer paths the spawn then resolves somewhere else —
and the focused agent's directory *moves*, since `EnterWorktree` is on every session's tool list.

**Ruled not worth building yet, 2026-08-16.** Owner's call: nobody has hit it in real use, and the
typed form is short enough to live with — `absoluteDir` joins a relative path against the launch
directory, so `/new john in delta-agent` is the whole command from a workspace holding several repos,
and the directory is joined across fields so a path with spaces needs no quoting. Revisit if it bites.

*Recorded because the first proposal was worse and should not come back.* A `Picker` on bare `/new
in` — the shape `parseNew` currently refuses as "a sentence somebody did not finish" — filled by a
scan of the repos under the launch directory. It is a second menu over the same filesystem, and
`Picker` is session-bound (`Targets`, `Names`, "resolved before the picker opened") where a spawn has
no session yet, so it would have been a parallel implementation of a reader that already exists.
If this comes back, it is a stem in `completing`, not a picker.

### Found while running this: `screen.settle()` can return before the keystroke has landed

**Not new, not caused by the completion menu, and it will keep costing somebody a red run.**
`TestPageKeysScrollTheConversation` failed once in five full `make ci` runs on this branch, on a
machine that happened to be running two of them at the same time. It sends `⇞`, calls `s.settle()`,
and then asserts on what is *absent*.

`settle` sleeps 80ms, samples the frame, and returns as soon as two consecutive samples match. On a
loaded machine the keystroke has not reached the program within 160ms, so **both matching samples are
pre-keystroke frames** and the assertion reads the screen as it was before the key. The failure
message prints `s.dump()`, evaluated microseconds later — by which time the frame has moved — so the
dump in the failure *contradicts the assertion*, which is what makes this expensive to diagnose: the
evidence attached to the failure shows the test passing.

Two `cmd/wake/completionscreen_unix_test.go` tests hit exactly this while being written, and the fix
there is the pattern: **give the keystroke a positive sync point before asserting on an absence.**
Those tests send `\tx` and `await` the whole resulting draft, so the space could only have come from
the accept and the frame is provably past the key. Every `send`-then-`settle`-then-assert-absence in
the screen suite has the same hole; `settle`'s own comment says it exists "for assertions about what
is *not* there", which is the case it is least safe for.

*What closes it:* either `settle` takes a frame counter rather than equality over two samples, or the
absence assertions each get a positive predecessor to await. The second is smaller and is what the
new tests already do.

### And one measurement worth recording: `internal/ui/app.go` is at 794 of 800 (now 778, 2026-09-29)

The completion field took it from 789. `TestNoNonTestFileCrossesTheHardMax` fails at 801 and
`TestCLAUDEmdNamesTheTwoLargestNonTestFiles` prints the count on every run, so this cannot arrive
silently — but the next person to add a field to `App` has six lines, and the file is a struct
definition plus `Update`'s dispatch, which is exactly the shape that splits cleanly. The seam is the
same one `keys.go` was taken at: `apply`, `observe`, `applyStatus` and `noteEnding` are one subject
(what a frame does to the model) and `Update`/`update`/`stream` are another (what a message does).

## 2026-08-16 — `--add-dir` and the debug flags: what shipped, and what was left

### Neither survives a park — the evidence arrived 2026-08-21, and the two halves answer differently

**The recording this entry asked for exists**: `testdata/stream/add-dir-runtime.jsonl` and
`debug-runtime.jsonl` (`test/runtime-probes`,
`docs/superpowers/notes/2026-08-21-runtime-command-findings.md`). What it showed:

- **`/add-dir` does not exist at runtime** — the CLI refuses it in the bare-effort shape
  (`num_turns: 0`, `$0`) and the directory stays unreachable. Nothing can restore an added
  directory after a park, which is the budget's own argument for surviving one: **`AddDir` belongs
  on `parkedRecord`**, or it is silently lost on every wake. Adding the field is a feature
  decision the owner holds; the evidence question is closed.
- **`/debug` works at runtime** — logging came on mid-session, provably on disk. So the debug
  flags may drop at a park; the operator can re-ask. One asymmetry: runtime `/debug` writes to
  claude's own debug directory, not the daemon-owned `debug/<name>.log` the flag feeds.

The original entry, kept as the argument:

### The original entry — neither survives a park, and the decision was not made

`parkedRecord` carries `Effort`, `Model`, `MaxBudgetUSD` and `FallbackModel` and gains nothing here,
so `⌃C` then `/resume` brings an agent back with no added directories and no debug log. That is the
shipped behaviour and it is **scope, not a ruling** — this change's subject is the spawn path.

The budget's argument for surviving a park is that *nothing* can restore a cap afterwards, so ⌃Q
would otherwise be the way to uncap a fleet. Whether that transfers is genuinely open, and the
evidence points both ways rather than one: the recorded corpus in `testdata/stream` advertises
`debug` on 101 `init` frames and does **not** carry `add-dir` — the same finding that already
demoted `/add-dir` from "a claude built-in" to "a word Wake does not own" one round earlier. So
neither "the operator can ask for it again" nor "only the record can carry it" is established for
either flag, and asserting one in a doc would be this repository's most-repeated defect.

*What closes it:* one recorded session that shows whether a running agent can be given a directory,
and whether logging can be turned on, without a respawn. Then `parkedRecord` gains the fields that
cannot be, or the doc says plainly that a park drops them and why.

### `internal/daemon/spawn.go` is at 790 of 800 (now 785, 2026-09-29)

`spawn` grew four lines for the `configFor` failure path, which is now fallible because a debug log
name becomes a path and that can fail. Nothing new was put in the file — both new subjects went to
`spawnconfig.go` and `debuglog.go` — but the next person has ten lines.
`TestCLAUDEmdNamesTheTwoLargestNonTestFiles` prints the count on every run, so this cannot arrive
silently. The seam if it does: `maySpawn`, `liveCount` and `capRefusal` are one subject (may this
spawn happen at all) and `launch`/`admit`/`withdraw`/`register` are another (taking the row).

---

## 2026-08-21 — next step, owner's call: give the manager a brain, not just tools

What is built, as of Phase 2 Task 15: a real `claude` session holding five bounded tools
(nine as of 2026-09-29, with `send_to_team`, `set_team` and `set_color`)
(`internal/mcp/tools.go` — `list_agents`, `agent_status`, `roll_up`, `send_to_agent`,
`spawn_agent`, `interrupt`) under a system prompt (`managerScope`,
`internal/daemon/manager.go`) that says what each does and what it may not do. What that prompt
does not ask it to do is orchestrate. It says outright "you do not read the group chat," and it
frames every tool as something reached for when the operator asks — never as something the
manager's own model decides to reach for on its reading of the fleet's state. `@manager` answers
competently today; it does not yet notice that three agents are blocked on the same question and
batch them, or that an agent has gone quiet nine minutes into a five-agent refactor and that is
worth a status check, without a human asking first.

**"A brain" here is a policy, not a new tool.** The five tools already reach everything an
orchestrator would act through — read the fleet, message an agent, spawn one, interrupt one. The
open question is what decides *when* to use them; today that is the operator, every time, through
a message addressed to `@manager`. Turning it into a true orchestrator means deciding how much of
that judgment the manager's own model gets to exercise unprompted — and that runs straight into
what this file's "Power" section and `managerScope`'s own header already worry about:
`send_to_agent` starts a turn on an agent running in `auto`, so a manager that acts without being
asked is a manager whose consequences fan out without being asked either. Whatever gives it that
judgment owes the same discipline the rest of the manager was held to here — a bounded verb, a
guard that proves the bound, a recorded reason for each thing it may now decide on its own — not
just a longer system prompt.

Not scoped further than that. This is the next thing to design, not a design.

**2026-08-22 — a card costs a frame three times over, and it is not the card's rendering.**
Measured on this branch and on `origin/main`, `internal/ui/askdim_bench_test.go`'s
`BenchmarkFrameBehindAnAsk` at 200x40 with one pane: **~300µs with no ask and ~910µs with one**, on
both. The card renders **once** per frame (counted) and a settled ask-up frame **re-wraps nothing**
(`TestASteadyFrameWithAnAskReWrapsNothing`), so it is neither of the two things
`deferred.md`'s earlier entry on this suspected. What is left is the card *body* being composed per
frame — the preview panel through glamour, the option rows, the strip — for a block whose inputs
change only when a key is pressed. **The fix is the `chunked`/`transcript` treatment the two
conversations already have**, invalidated on the three things that move it (the card set, the
cursor, the width). Not taken here: this branch made the card richer and measured the result rather
than leaving the number unknown, and caching it is a change to how a card is held rather than to
what it draws. The richer card is ~130µs of the 910; the rest predates it. **2026-11-01:**
`askdim_bench_test.go` and `BenchmarkFrameBehindAnAsk` were deleted with the dimming behind an ask
(owner's ruling, `decisions.md`), and the bench had been failing on `main` since `cardOf` stopped
putting the room's card — so the figures above are the last measurement. Whoever takes this adds the
benchmark first, as the Task 10 entry already asks, and opens the conversation in it: the deleted
one never did, which is why it measured no card.

**2026-08-22 — `--add-dir` and the debug flags still do not survive a park**, and neither does a
typed answer in flight. The second is new with answer mode and is the same shape: `Cards.writing`
is client state, so detaching mid-answer drops the draft. That is the right default — an answer
half-written is not an answer — but nothing tells the operator it happened.

**2026-08-28 — owner's ask: a manager tool to *read an agent's whole conversation*, token-aware.**
The five tools (nine as of 2026-09-29, none of which reads a transcript) let the manager see
the fleet's *shape* — `list_agents`, `agent_status`, `roll_up`
(the rollup in `internal/mcp/rollup.go`) — but nothing lets it read one agent's actual transcript,
turn by turn. A true orchestrator (the section above) needs that: to notice three agents are stuck on
the same thing, or that a five-agent refactor has drifted, it has to be able to *read* what an agent
has been saying, not just its state line. So this is a sixth bounded tool — call it
`read_conversation` — that returns an agent's transcript, sourced the way a DM already reads one
(`internal/daemon/history.go`'s `History`, `core.ActiveBranch` for the live branch), scoped to one
session id the manager names.

**The load-bearing half is the token budget, not the read.** A 30-agent fleet's transcripts are far
more than a manager's context can hold, so the tool cannot just dump one — a single
`read_conversation` on a long session would blow the manager's own window and is the opposite of the
`roll_up` discipline that already exists. So it needs to be token-aware: **measure the transcript
first, and if it is over a budget the tool owns, return a compressed form** (a summary, the last N
turns, or a `roll_up`-style digest) **plus an honest count of how much was elided** — never a silent
truncation, which is the same "success is not a verdict" trap the CLI-surface traps section warns
about. The manager should be told "this conversation is ~40k tokens; here is a digest and the last 6
turns" rather than handed a slice it cannot tell is a slice.

Open questions before it is buildable: where the budget lives and what it is (a constant, or derived
from the manager's model context); whether "compress" is a cheap mechanical digest (drop tool bodies,
keep prose and asks) or a model call (which reintroduces the cost the `roll_up` design avoided);
whether it counts real tokens or estimates from bytes; and whether it is a read-only reach that needs
no new guard beyond `managerScope`, or whether reading every agent's words is itself a power worth a
recorded bound. It owes the same discipline the rest of the manager was held to — a bounded verb, a
guard (`cmd/wake/mcpguard_test.go`), a recorded reason — not just a longer prompt. *Blocks:* the
orchestrator above; it cannot judge what it cannot read.

**2026-09-29 — still unruled, and the first question is not the budget.** No ruling exists beyond
the ask. `managerVerbs` refuses `FrameHistory` in writing because a transcript is "the operator's own
words", so a manager reading one reads the operator's DM turns to that agent. Whether user turns are
in it at all is the owner's call, before budget or compression; the tool then owes a written
counter-verdict on that cell.

---

## 2026-08-25 — feature idea, owner's ask: `@john` as a room *view* filter, not only a route

**The ask:** typing `@john` in the room should be able to narrow what the group chat *shows* — down
to the thread with john: the operator's own messages to him, the manager's messages to him, and
john's own replies — rather than only deciding where the next `↵` sends. Today a leading `@name`
governs **routing** and nothing about **display**. `roomRoute`/`slash.go` resolve it into a send
target, and mention mode (`internal/ui/mention.go`, "Mention mode, 2026-08-12" above) decides who
*receives* the turn — `direct` only john, `open` the whole fleet with john addressed. Neither touches
what the room draws. The room's own filter (spec §8: "your messages, the manager, agent→you
messages, blocking events, turn boundaries") is fleet-wide and has no per-agent narrowing; this is
a second, orthogonal filter on top of it.

**Not scoped — open questions before this is buildable:**
- **Is a mention a toggle or a query?** Does the room stay filtered for as long as the composer's
  target is `@john` (cleared the moment the target changes, no separate key), or does narrowing it
  need its own command/keystroke independent of what the next `↵` will do? The first reads naturally
  off the composer's existing target line; the second survives switching targets to glance at
  something else mid-thread.
- **What counts as "the manager sent to john"?** A broadcast the manager made while john was live
  (any `open`-mode turn), or only a turn the manager itself addressed `@john` under `direct`? The
  room already tracks *who sent* and *which surface* a line came from (`FromRoom`, `Echoed`, the
  broadcast-vs-DM rule under "The room comes back with what was said" in `CLAUDE.md`) but nothing
  today tracks *addressed to which agent* per line, which this needs.
- **Does it apply to history or only to the live room?** `roomHistoryLines`/`Room.Before` restore
  the room's transcript on open; a thread filter that only applies going forward would show an empty
  thread for a conversation that has been running for an hour.

**Where this would hook in:** `internal/ui/chat.go`'s `Room.Before` and `internal/ui/roomhistory.go`
own the room's existing filter predicate — this is a second predicate composed with it, not a
replacement. `internal/ui/send.go`'s `roomRoute` already resolves what `@john` means for sending and
is the natural source of "what is the current mention target" if the filter is meant to track the
composer live rather than be set as a separate query.

*Closed* by `feat/room-view-filter` (2026-08-27). The three open questions were ruled on (owner):
**trigger** is a live query off the composer target — a resolved lone direct `@name` narrows, and it
widens the moment the target changes or the draft clears (no key, no mode); **scope** is the focused
agent's own lines + the manager's + every broadcast + the operator's messages addressed to that agent
(open mode is a broadcast and does not narrow); **history** is included, and needs no reconstruction
because room history holds only broadcasts and public prose, which the predicate reads by kind and
session id. Design: `docs/superpowers/specs/2026-08-27-room-view-filter-design.md`; predicate in
`internal/ui/roomfocus.go`, wired through `retarget`. A hidden line stays in `said` at `rows == 0`
(the §5 render refinement over the spec's separate-backing sketch).

## 2026-08-26 — feature idea: a second board view, tiled rather than rows

**The ask:** `/board` should have two presentations of the same fleet data — the current one row per
agent, and a second "board" layout: one tile per agent, so the fleet reads as a grid rather than a
column. Switchable, not a replacement — rows stay the default.

**This sits directly against a ruling already on record.** `internal/ui/board.go`'s own header
comment: *"an OVERVIEW, not panes. No transcripts, ever; a tiled grid of thirty conversations is
unreadable by arithmetic, and chasing it is the multiplexer the non-negotiables refuse."* That
ruling is spec §8 plus the 2026-08-12 phase-4 scope call (§2c). A tile view is not necessarily the
thing being refused there — no transcript, no input, the same fields a row already shows (name,
state, task, last line) laid out as a grid instead of a column — but it is close enough in shape
that it should not be built without someone re-reading §2c and saying explicitly whether "tile"
counts as "pane" here.

**Not scoped — open question before this is buildable:** nobody has hit a case where the row view
actually falls down. Thirty rows is a tall scroll and a name-plus-glyph is thin to scan a column of
thirty for; a grid puts more of the fleet in one glance at the cost of the `lastLineCap`-length last
line not fitting a tile the way it fits a row. That is a plausible trade, not a measured one.

**Where this would hook in:** `internal/ui/board.go` draws through one code path today (`boardTitle`,
row layout, `boardKeyLine`); a second layout would be a second render function switched by a mode
field on the same model, the same relationship `App.key`'s legend already has to multiple modes
elsewhere in this tree, not a new modal.

*Blocks:* nothing today — the row-only board (`feat/board`) is what shipped. *Closes with:* an
owner ruling on whether a tile counts as "panes" under §2c, and if so, whether a board-scoped
exception is worth having ready before a fleet that has actually felt too tall as a list.

**BUILT, 2026-08-27.** The owner ruled: a tile counts as "panes" only in the sense of transcripts
you scroll and stdin you type, not in the sense of a cell's shape — so §2c narrows from "an
overview, not panes" to "an overview, not panes you *operate*", under four guardrails (view-only,
bounded live tail with no scrollback, fixed grid with no per-tile resize or pane tree, act-from-not-in)
that keep it a status wall rather than the multiplexer the non-negotiables refuse. `⇥` toggles rows
⇄ tiles while the board is up; the toggle is not persisted. See
`docs/superpowers/specs/2026-08-27-tiled-board-design.md` for the ruling and the design, and
`docs/superpowers/plans/2026-08-27-tiled-board.md` for the implementation plan. The narrowed ruling
itself is also recorded in `docs/notes/decisions.md` and in `internal/ui/board.go`'s header.

**Extended, 2026-08-28 — the grid fills the window.** The first cut drew a fixed grid of tiny
seven-row tiles, so a big terminal showed many small boxes rather than a few big ones. `tileGridFor`
now picks a near-square grid and stretches each cell to fill both axes, paging a fleet too big to
fit at the minimum cell size; guardrail 2's live-tail cap was relaxed from the DM preview's three
rows to the cell's own body (bounded to `maxTileTailRows`), with the owner's approval. See the
2026-08-28 amendment in `decisions.md` and the guardrail rewrite in the design spec.

**Deferred, 2026-08-30 — inline images in a board tile (and in a transcript).** A tile shows an
agent's live output as text; an image a tool returns (a `Read` of a PNG, a rendered chart) shows as
`[Image]` — the placeholder floor, so it renders as *something* rather than nothing (the
`toolResultText` fix, `fix/tool-result-image-placeholder`). Actually drawing the picture is **not**
against the "not a terminal emulator" non-negotiable the way it first looks: it is an escape sequence
the *host* terminal draws (iTerm2 OSC 1337, kitty graphics, sixel), the same delegation as the OSC 52
clipboard write — Wake asks the terminal to draw, it does not emulate one. The real costs are three:
**"cheap to leave open"** (an image is heavy — emit once per change, never per frame; a wall of thirty
live tiles is the stress case); **terminal variance** (iTerm2 vs kitty vs sixel vs none, plus tmux/
screen passthrough — so `[Image]` stays the fallback for terminals that cannot draw one); and **the
exact-height invariant** (a cell holding a variable-pixel image complicates the alt-screen row math
the tile render is built on). Owner-held: whether the board renders images at all, and whether that
stays a board-only affordance or reaches every transcript. *Blocks:* nothing. *Closes with:* an owner
ruling plus terminal-capability detection with an `[Image]` fallback.

## 2026-08-27 — feature idea, owner's ask: several group chats inside one fleet, not one room per fleet

**The ask:** more than one group chat within a single Wake instance — separate room surfaces the
operator can switch between, rather than the single room a fleet has today.

**Today there is exactly one room per fleet, and that is a non-negotiable, not an omission.** The
room is `Cols[0]` and cannot be closed — "the group chat is the product; the panes are substrate"
(`internal/ui/grid.go`, and the non-negotiables table in `CLAUDE.md`). Several group chats exist
only as several **fleets**: each fleet is its own directory under `~/.wake/fleets/<name>` with its
own socket and its own single room, reached with `wake --fleet <name>` (`wake fleets` lists them).
That is multiple *instances*, not multiple rooms in one instance. **`internal/ui/groups.go` is not a
second chat** — its own header calls it "the v1 stand-in for spec §11's configured groups," and it
is only the left **sidebar** (one row per workspace/directory, derived and unnamed); it groups the
roster, it does not draw a room.

**The spec wanted this, and the vehicle for it was killed.** §11 (`Group = project, agents = repos`)
and §12 (the manager "holds a permanent seat in **every group**") both read for multiple groups per
instance, to be delivered by **profiles**. Profiles were **explicitly ruled out by the owner on
2026-08-20** ("the flag-bundle reading solves a problem this workflow does not have"; see the budget
entry above), so the spec's multi-group-per-instance vision is cancelled in its original form rather
than pending — which is exactly why this wants a fresh ruling before anyone builds it.

**Two things already deferred are adjacent, and neither is a second room:** (both since built —
teams in PR #106, the `@john` filter in PR #7, `roomfocus.go` — 2026-09-29)
- **Teams** (2026-08-16, above): named tags + `@team` fan-out + sidebar grouping. Even its cheap
  first cut groups the roster and routes — **the room stays one**.
- **`@john` as a room view filter** (2026-08-25, above): narrows what the *one* room *shows* to a
  thread. A filtered view of the single room, not a second room surface.

If the ask is satisfied by "a filtered view per team over the one room," it is those two entries
composed (teams supplies the membership; the `@john` filter supplies the narrowing) and needs no new
surface. A genuine *second room* — a second `Cols[0]`-like uncloseable chat the grid switches
between — is **new scope that brushes the bounded-grid rule directly** (spec §8's "columns, each
optionally split once. Not a pane tree", and the §2c phase-4 scope call), the same wall the tiled
board runs into: it should not be built without an owner ruling on whether a second room counts as
the multiplexer the non-negotiables refuse.

**Where it would hook in, if ruled in:** the filtered-view reading lands in
`internal/ui/chat.go`'s `Room.Before` and `internal/ui/roomhistory.go` (a second predicate composed
with the room's existing filter, the same place the `@john` entry names). The genuine-second-room
reading is a `grid.go` change to allow more than one uncloseable column, which is the part §2c has to
approve first.

*Blocks:* nothing today — no code exists for this. *Closes with:* an owner ruling on which of the two
readings is meant (a filtered view over the one room, which reduces to teams + the `@john` filter; or
a second room surface, which needs a §2c scope decision), then a plan.

**Update 2026-10-17: the filtered-view reading is built** — a lone `@team` narrows the room to its members'
thread (`decisions.md`, 2026-10-17). A second room surface is still unbuilt and still needs the §2c ruling.

**Update 2026-12-13: ruled in, as the second reading, and built.** The owner asked for it (`decisions.md`,
2026-12-13): a **team chat** is a pane in the grid locked to one team and opened from the sidebar's team header
(`internal/ui/teamchat.go`). The room stays `Cols[0]` and uncloseable; a team chat is an ordinary closable pane, so the
bounded grid (columns, each split once) is untouched. What it left out: a team chat is not restored when a fleet is
reopened, like no pane (the panes entry below); there is no sidebar marker for a team whose chat is open; `/chat` has no
argument completion; an agent's own conversation and a team's chat still cannot be one pane.

---

## 2026-09-04 — `/reauth` parks then `/resume`s in two steps; one-command park→wake is deferred

**CLOSED 2026-09-27 — `fix/usage-limit-recovery`.** The wake is derived in `settle()`, not threaded
through the report chain: `autoWakeRecovered` (`internal/ui/apirecover.go`) wakes every session parked
for a failing API once proof arrives after its park — any agent's model turn, or `/login` reporting
signed in. The `/login`-inside-`/reauth` nicety below is still open.

`/reauth` (BUG-35, `internal/ui/reauth.go`) recovers the sessions a fleet-wide OAuth expiry knocked
out by **parking** them in place; the operator then types `/resume all` to bring them back on a fresh
login. That is two commands where one would do.

*Why it is two:* an automatic wake would have to fire a `FrameWake` for each session **after** its
park is confirmed on a fleet report — and the report chain is `App.applyStatus`, which returns only
`App`, no `tea.Cmd`. Threading a command back out of `parkArrived`/`applyStatus` (a `reauthing` set
that emits wakes as each park lands) is the right design but a broader change than the fix carried, and
it touches the report fold every other feature reads.

*Also deferred:* `/reauth` does not run the auth check itself — the operator runs `/login` to see
whether a `claude auth login` is even needed. Folding the async `claude auth status --json` panel
(authapp.go) into `/reauth` so it says "you are signed in, just restarting" vs "sign in first" is a
nicety, not load-bearing.

*Blocks:* nothing. *Closes with:* threading a `tea.Cmd` through the report chain (or a small
command-queue on `App` drained after `applyStatus`), then auto-waking each `reauthing` session as its
park is confirmed.

## 2026-09-24 — the API-failure pin infers a resume from report order

**CLOSED 2026-09-29 — `fix/recent-follow-ups`.** The reorder was real at every push site: each built
its snapshot before `broadcast` took `s.mu`. `pushStatus`/`replyStatus` now hold `reportMu` across
the build and the enqueue, so every client's queue carries reports in build order and "parked, then
live" proves a resume (`TestAStatusReportIsNeverQueuedBehindANewerOne`). The incarnation id below
was dropped: three reflective guards, a fence in both reconcilers, and the roster still misdrawn.

`reconciledPins` (`internal/ui/apierror.go`) unpins a failure when its session is reported parked
and then live again. Codex's review of `fix/notice-expiry` noted that the daemon assembles a status
snapshot before taking the broadcast lock, so an older `idle` snapshot could in principle arrive
after a newer `parked` one and clear the pin early. The same reorder would already mis-draw the
roster, since `Fleet.WithStatus` trusts report order too, so the pin adds no new hazard. The worst
case is a hint that goes away too soon, never a wrong action. *Since 2026-09-27 the same reorder can
also cost an auto-wake:* a stale live report after the parked one reads as a wake by someone else
(`reconciledRecovery`), so the session stays parked for `/resume` - still no wrong action, a missed one.

*Closes with:* a daemon-issued process-incarnation id on `rpc.SessionStatus` (it trips the three
reflective field guards), unpinning only on a report that proves a newer process than the one that
failed.

## 2026-09-27 — usage-limit recovery: what `fix/usage-limit-recovery` left out

A usage limit (`error:"rate_limit"` on the failed turn's synthetic frame, `core.NoticeUsageLimit`)
now stays live and pinned, and a session parked for a dead login wakes itself on proof the login
works (`internal/ui/apirecover.go`). Left out, each on purpose:

- ~~**No message is sent for you at the reset.**~~ **REVERSED 2026-10-17 (the owner):** the daemon
  resumes a limited agent itself, at the reset or on a login to another account
  (`internal/daemon/usagelimit.go`, decisions.md). Claude Code does continue at the reset (2.1.234);
  this note's premise was out of date. What that left:
  - **A daemon restart forgets a stop**, as a daemon restores nothing; the agent waits for a message.
    *Closes with:* reading the transcript's last record for a usage limit on wake or reattach.
  - **The Linux watch is not run by `make ci` here** (this machine is darwin): the watch test and the
    daemon's resume tests were run green in a `golang:1.26` container on 2026-10-17.
  - **A resumed turn's reply reaches the room** even when the limited turn was a DM's: the resume is
    no DM send, the same as any turn Wake did not start from a conversation.
  - **The weekly reset's shape** is read off the owner's real limit messages, digits masked, not off a
    recording; an unrecognised one arms no timer and the login watch still resumes.
- **The live stream form of a usage-limit frame is unrecorded** — hitting one on purpose costs a
  quota. The decoder keys on the top-level `error` field, which the recorded auth variant carries on
  the stream (`testdata/stream/api-error-auth.jsonl`) and real on-disk usage-limit lines carry as
  `"rate_limit"` beside `isApiErrorMessage`. Record one when it happens and replace the constructed
  line in `internal/core/usagelimit_test.go`.
  Checked by key names against real on-disk lines only; none was committed, since a line lifted from
  an operator's own transcripts is not a sterile-HOME recording.
- **The recovery state is per window.** Every attached window auto-wakes, as every window already
  auto-parks; the loser's wake is refused as "not parked" and shown in that window (the retry meant for the
  daemon's finalizing-park window tries once more on the next parked report, then gives up). A window opened after the park, or a restarted Wake, knows nothing of it and leaves the
  session for `/resume`. *Closes with:* the daemon owning the auto-park and wake, which needs the
  attempt count on its side of the socket.
- ~~**Any failed turn the auto-park counts is treated as a login failure**~~ **FIXED
  (`fix/recent-follow-ups`, 2026-09-29):** `apiNotice` reads the failed turn's error kind. Only
  `authentication_failed` (or a frame naming no kind, the old reading) marks, counts and pins; any
  other named kind is `core.NoticeTurnFailed`, a timed notice with no mark, park or pin.
- **Proof is counted per output block, not per API request.** One response streams several frames
  (thinking, then a tool call), so a response that began before a park and lands a later block after
  it reads as post-park proof: the wake can land on a login that expired mid-response. It costs one
  wasted wake - the session fails again and then waits for `/login`. *Closes with:* the API response
  id carried out of the airlock, so a response counts once and only if it began after the park.
  *Kept deferred 2026-09-29 (fable wake's ruling):* `wire.go` is at 798 of 800, the gain is one
  wasted wake in a race window, and no recording pins `message.id`'s continuity across a park.
- **Nothing watches the login while every agent is parked.** With no agent live, only `/login`
  (signed in) or `/resume` brings them back — Wake cannot poll `claude auth status` without a timer.
  *(Since 2026-10-17 the daemon does wait on Claude's config file, but only for a live agent a usage
  limit stopped; a session parked for a dead login still wakes on proof alone.)*
- ~~**A usage limit's timed notice outlives the turn that proves the reset**~~ **FIXED
  (`fix/recent-follow-ups`, 2026-09-29):** the pin keeps the text it reported, and `unpinAPIError`
  clears that notice through `notice.ClearIf` if it is still the newest; a later report stays.

## 2026-09-28 — a resumed on-disk session keeps its name, with three gaps

`/resume` of an on-disk row now comes back under the newest `customTitle` its transcript recorded,
hyphenated (`resumedName`, `internal/daemon/resume.go`); before, `FrameResume` carried no name and
every such resume drew a pooled one. Three things were left:

- **A pooled fallback is permanent.** When Wake cannot hold the recorded name (held by a live agent
  in this fleet, over 24 characters, punctuation, `manager`), the session resumes pooled, and
  `launch` passes that name as `--name` — so claude records it and every later resume restores it.
  The fallback is only logged, as `unparkRecord`'s is; the room just says `@silas has been resumed.`
  Decoupling `--name` from the registry name to dodge this was rejected: the `/rename` mirror rests
  on the two moving together.
- ~~**Wake's own `/name` never reaches the transcript.**~~ **FIXED (PR #131, 2026-09-29):**
  `internal/daemon/renamesync.go` follows a Wake rename with a bare `/rename <new>` at idle, which is
  what writes the `customTitle`. Only claude's `/rename` writes a
  `customTitle` (Wake mirrors it); `/name foo` changes Wake's registry alone, so an on-disk resume
  after it restores the pre-`/name` title. *Closes with:* `/name` also sending claude's `/rename`,
  which is also the only repair after the fallback above.
- **Two windows resuming one session at once can land it pooled.** The name is claimed before
  `launch` admits the id, so the loser of admission releases the recorded name after the winner
  fell back. No second process results; closing it means admitting the id before naming it.
- **Import and `/adopt` still mint pooled names.** They fork to a new id, so a hand-run session's
  own `/rename` title is dropped on adopt; the same restore could apply there.

A recorded name that collides with a live **team** is not refused — no name-claim path checks teams
yet (the teams entry above); the router's agent-name-wins rule covers it meanwhile.

**Restored history shows no background task ending** (2026-09-26, `fix/resume-after-clear`). A
task's ending reaches the live stream only as `task_*` frames, which never reach the transcript
(BUG-33), and as a `result` marked `origin: task-notification`. On disk the one trace was the
`<task-notification>` user line claude injects, and that is now dropped from restored history,
because it restored as a turn the operator typed. So a reopened DM has no `● Subagent "…"
finished` line for a dispatch that ended while it was closed. The better end state is decoding
that line as the ending it is, in the airlock, rather than dropping it.

**Residuals of the resume-after-clear re-key** (2026-09-26, `fix/resume-after-clear`). A wake after
`/clear` files the agent under its new conversation id; what still keys on the old one is display
only. Room lines said before the wake stay attributed to the old id, so a lone `@name` narrowing
on the woken agent hides them. ~~A fork whose `ParentID` is the old id loses its `forked from`
line.~~ (Done: BUG-100 for a window that watched the re-key, BUG-119 for every other.) And one behaviour is unrecorded: rewind's `last_seen_user_message_uuid` is the newest
genuine typed prompt, so with task-notification lines dropped it is never the injected
notification line - whether claude counts that line when it checks for a stale target is not
known. Record a rewind after a background task ends to settle it.

## 2026-09-28 — `noteSent` marks a turn owed only after its write

**CLOSED 2026-09-29 — `fix/recent-follow-ups`.** `apply` marks owed before the write, as
`noteRenameSent` does; a failed write clears it only if nothing was owed before, so a type-ahead's
earlier turn stays owed (`TestATurnIsOwedWhileItsWriteIsInFlight`, `TestARefusedSendLeavesNothingOwed`).

`apply` (`internal/daemon/apply.go`) calls `noteSent` once `Send` has returned, so a turn's end can in
principle reach fanOut before the turn is marked owed, and `owed` is then left set for a turn that
has already ended. `noteRenameSent` was moved ahead of the write for exactly this window (at-menu
Task 3 review, M1). `noteSent` keeps the shape it has always had.

*Closes with:* marking owed before the write and un-marking it on a failed write, measured against
the liveness tests that read `owed`.

## 2026-09-28 — Left open by the `@` menu work (at-menu Tasks 3–6)

- ~~**`commandSet.words()` returns the shared slice**~~ **FIXED (`fix/recent-follow-ups`,
  2026-09-29):** it returns an `iter.Seq`, so no caller can write the slice every Agent copy shares.
- **Prompt history recall (`walkPrompts`) replaces the draft without rebuilding the menu**, so a
  recalled `@x` carries the previous menu's peers ask and skips one re-ask; the carried listing still
  shows. Focus away and back has the same shape. *Closes with:* a rebuild there, once a pane whose
  composer is not yet built can take one (the refocus one-liner panicked on exactly that).
- **A path name with a space is offered as-is** by both the listing and the fuzzy index, and its
  `@` insert cannot be read as one mention. Task 5 answered the same question for peers ("never
  offer an insert that cannot resolve"); how Claude Code quotes such a path is unrecorded.
  *Closes with:* a recording of claude's own `@"…"` handling, then quote or skip.
- ~~**`TestARunningDaemonReestablishesASweptLock` flakes**~~ **FIXED (`fix/recent-follow-ups`,
  2026-09-29):** the test's own race. `reopenLock` creates the file before `explainLock` writes it,
  and the test read it the moment the inode changed. It now waits for both (1/30 before, 0/160 after).
- ~~**`internal/rpc/lifecycle_test.go`'s frame-kind distinctness scan skips `workflow.go`**~~ **CLOSED
  on `fix/workflow-view-gaps`:** the scan globs every non-test file, and the seven workflow kinds are
  in `frameKinds`.
- **WON'T DO (2026-09-29, fable wake's ruling): a daemon on an older build answers each conversation's `@` opening with a notice**
  (`unknown frame kind "peers"`, branch review L2), beside the stale-daemon notice the room opened
  with. Not skipped: `internal/ui` keeps no daemon build, and a build mismatch is also every dev
  rebuild against a daemon that does speak `FramePeers`. Not suppressed: the refusal carries no kind,
  so only the daemon's sentence could name it. A typed "unknown kind" on `rpc.FrameError` cannot
  reach the pre-#131 daemons this is about, and every daemon since knows `FramePeers`; the
  stale-daemon notice already says to restart.

## 2026-09-28 — a copy keeps some wraps it cannot prove

**CLOSED 2026-09-29 — `fix/recent-follow-ups`** for markdown and the typed turn. `render.Rejoins`
matches the drawn rows back to the block's source rendered at `unwrappedWidth` (decisions.md
2026-09-29), so a row opening with a styled span and a token `fitToWidth` hard-wrapped rejoin, and
your own turn with a tab rejoins (`ownTabWidth`). Still copying as drawn: a peer's cross-session
message and a subagent's gutter (neither opts in), and a paragraph or token wider than
`maxUnwrappedWidth` (8,192 cells) past that point.

## 2026-09-30 — two daemon tests that fail under machine load, seen merging #135–#139

- **A wake sent on the first `parked` report can be refused.** `markParked` publishes `parked` before
  `completePark` has written the roster and the book; `unpark` refuses until `markWakeable` runs
  (`internal/daemon/park.go`), with *"is not parked, so there is nothing to bring back"*. So a ⌃C then
  an immediate `/resume` can race too. `TestAForksRoomHistoryIsItsOwnTurnsOnly` (#139) waits on the
  report and wakes at once: 1 failure in `make ci` and 1 of 15 alone under load (~6), 0 of 80 at
  rest. #138's in-order status reports deliver the `parked` row sooner, which is plausibly why it
  surfaced at the merge. *Closes with:* a wake that waits out a finalizing park instead of refusing,
  or a report that says `parked` only once the row is wakeable.
- **`TestConcurrentManagerWakesReserveBeforeEitherClaimsAName` fails when `ps` is killed by its own
  probe timeout** (`ps -A: signal: killed`, the `resumeSafe` refusal arriving instead of the
  reservation one). 1 failure in a `make ci` under load, 0 of 20 alone. *Closes with:* the test
  telling a probe failure from the refusal it asserts, or a probe budget the test owns.

## 2026-10-02 — left open by mid-turn delivery (`feat/steer-mid-turn`)

- **`⌃↵` itself.** Send-now is `⌃]` because bubbletea v1 names nothing for `⌃↵` in any encoding
  (`keyprobe_test.go`). `wake setup-terminal` already maps `⇧↵` to a byte Wake reads; mapping `⌃↵` to
  GS would give a configured terminal Claude Code's own key. *Closes with:* a snippet line per
  terminal in `internal/termsetup/knowledge.go`, and the apply path updating a config that already
  carries the older block.
- **`origin:{kind:"human"}` on every operator send.** Written only on a send-now (decisions.md,
  2026-10-02, Ruling 4). The docs recommend it on all typed input; it is what lets checks such as the
  `ultracode` keyword accept Wake's messages. *Closes with:* the owner's ruling, then a `Human` flag
  the UI sets and the manager's sends never do.
- **A send-now that recalls a room broadcast resends it as part of a DM send**, so a later room
  restore draws that line from neither transcript's provenance. Accepted; rare.
- **Rewinding to a message claude took up mid-turn** - its record is an attachment, and what
  `rewind_conversation` does with one is unrecorded. It is offered as no target (`Event.Absorbed`).
- **A take-back across a disconnection keeps only what was already answered**: a reattach forgets the
  queued messages it cannot confirm (`forgetInflight`) and returns to the draft just what claude had
  given back, and a send-now's draft; a message whose answer the outage swallowed is in neither.
- **Taken-back images plus the draft's own may exceed rpc's 16 MiB frame cap** - the aggregate guard
  runs on a drop (`imagedrop.go`), not on a take-back or a send-now's join. The daemon's reader would
  refuse that frame and end the connection, a hangup the client reattaches from.

## 2026-11-11 — ideas from the 2.1.322 audit (not bugs)

- **`system/init` names the session's own `messaging_socket_path`**, and has since the August findings
  (`2026-08-08-stream-json-findings.md`; it can be null, and the scrubber drops it). The daemon names a
  send by address from Claude Code's session registry (`daemon/sendto.go`), a file Claude keeps for
  itself; an agent's own socket could come off its init instead. *Worth it when:* the registry moves or
  its read costs something.
- **`result` carries `credential_expires_at`** (2.1.318: when the stored claude.ai sign-in ends). Wake
  could say a login is about to lapse before the turns fail, beside `/reauth`. *Worth it when:* the owner
  wants a warning ahead of the 401s.
- **`--help` now documents `--permission-prompts <host|none>`** (2.1.322), whose `host` is "the SDK host or
  `--permission-prompt-tool`". Wake still spawns the undocumented `--permission-prompt-tool stdio`, which
  2.1.322 honours (the audit's asks were answered on it). *Worth it when:* the old flag goes away; record
  `host` first.

## ~~2026-10-03 — a bare one-shot's `system/ui_invalidate` frame does not decode~~ CLOSED 2026-11-11 (`fix/ui-invalidate-frame-decodes`)

**Closed:** `wireFrame.StreamEvent` is raw now, read as a stream event by `partialEvent` alone, so a string
`event` is read as nothing. `ui-invalidate.jsonl` is an ordinary 2.1.322 agent's first turn, which prints it
before `init`. The one-shot's own line was never kept, so `list-agents-bare-renamed.jsonl` stays without it
rather than carry a line nobody recorded.

claude 2.1.288's bare `/list-agents` one-shot prints `{"type":"system","subtype":"ui_invalidate",
"event":"ui.render",…}` before `init`. `wireFrame.StreamEvent` takes `event` as a stream event's
object, so `core.DecodeLine` errors on a valid line — against its own contract that only malformed
JSON errors. Harmless today: `runListAgents` skips the line, and neither the take's non-bare
sessions nor the owner's daemon log (which records every line a live agent fails to decode) has
shown one. The line is left out of `list-agents-bare-renamed.jsonl` so the
corpus decodes. Not fixed on `fix/at-quoted-mention` because `protocol.go` and `wire.go` sit at the
800-line cap and PRs #147/#148 rework both. *Closes with:* a non-object `event` read as nothing, then
the line restored to the fixture.

**2026-11-11, 2.1.322: an ordinary agent prints it too.** A headless session on Wake's argv opened with
the same line before `init` (one of two recordings), so a live agent's daemon now logs it and skips it.
It is left out of `subagent-nested-background.jsonl` the same way (`fix/inner-subagent-ending-names-its-parent`).
*Closes with:* as above, and that line restored too.

## 2026-10-03 — left open by the manager relay

- **A restored room does not redraw an agent's sends** (the manager's, and since 2026-10-16 every
  agent's). `↪ <agent> → <to>` is drawn from the live `tool_use` (`withSend`); `roomhistory.go`
  re-derives cross-session lines from transcripts but has no case for a SendMessage call. *Closes with:* the same predicate over a restored
  `tool_use`.
- **The target line says `→ @manager` for a relayed mention.** True of the frame; a line naming the
  peer would need the quoted-mention parse in core (decisions.md, 2026-10-03).

## 2026-10-07 — left open by the following preview (BUG-47, `fix/streamed-preview-scrolls-transcript`)

- **Retention follows the draw cap, so a reader scrolled back holds about five rows of the answer.**
  While scrolled back the stored cap is the floor (`ScrollUp` and `Append` re-measure it), so
  `partial.add` keeps `previewChars(width, 3)` of text. Returning to the newest line mid-answer — wheel
  down, the banner click, ⌃E — gives the cap back, but the preview regrows from those ~5 rows as tokens
  arrive instead of showing the answer so far. The same shortfall follows `inbox.go`'s `foldChars`
  after a stall. *Closes with:* retaining a pane's worth whatever the draw cap, which costs a wrap of the
  larger tail per token while scrolled back. The board tile is the precedent for decoupling retention
  from the draw (`rowCap`/`maxTileTailRows`, built 2026-08-28 and superseded 2026-09-01 by the
  transcript-window tile; `decisions.md`, "Ruling: §2c narrows…", its 2026-08-28 amendment).
  *Eased 2026-10-07:* a pane that reads blocks keeps the open one whole to `render.MaxChunk`; its
  finished blocks are still pruned against the cap at each cut, so the shortfall stays for those.
- **A long answer streams as raw markdown.** *Closed 2026-10-07* by `feat/preview-formats-finished-paragraphs`:
  each finished block is rendered once as it completes and only the open one stays plain text
  (`decisions.md`, 2026-08-15, its 2026-10-07 second amendment). What it leaves is below.
- **A finished block's formatting can differ from the landed block's in two named cases.** A
  reference-style link or footnote definition further down the answer (the renderer resolves those
  document-wide), and a bare file name (`tally.txt`) glamour links, whose styled row it wraps itself.
  Both are transient — the answer lands whole and is drawn right then —
  and the splitter names them (`internal/render/splitter.go`).

## FROM `fix/record-ends-its-fleet`, 2026-10-19

Found checking whether Wake leaks daemons. `record.sh` and the README's bare `vhs` were the demonstrated
leaks (BUG-52); these two are not proven to be Wake's.

- **A test-run daemon that nothing ended.** One `wake.test daemon` survived eight days: parent launchd, a
  real `claude` for the manager and one for a pooled agent, `WAKE_TEST_DIRECT_LAUNCHER=1`, and a scratch
  directory whose socket and log were unlinked within a minute of the start while its lock, roster and
  manager config stayed. The harness already ends a daemon three ways (`stopFleet` in `t.Cleanup`, a process
  group kill, and `internal/daemon/lease_unix.go`, which makes a daemon forked by a test exit when the test
  process does), and seven full `make ci` runs on 2026-10-17 - one cut by a timeout panic in `cmd/wake`, one
  killed outright - left none behind, so the cause of this one is not known: which test, why the lease did
  not end it, and why it had real `claude` agents are all open. The daemon's stack could not be sampled. A
  post-run check in `cmd/wake`'s `TestMain` - no process running this test binary as `daemon` may outlive
  `m.Run` - would turn the next occurrence into a failing test; it is not built because nothing yet says
  which path leaks.
- **A daemon freezes the environment of the terminal that started it.** An agent's `claude` inherits it, and a
  terminal multiplexer that puts a per-launch credential in its variables (cmux's `CMUX_SOCKET_CAPABILITY`,
  new on every launch) leaves every fleet started under an older launch with a value its hooks can no longer
  use, until that fleet is restarted. Not a Wake defect on its own; Wake could hand a newly attaching
  client's terminal variables to the agents it spawns after that, or drop terminal-session variables when it
  forks the daemon. Neither is built: both change what an agent inherits, which is the owner's call.
## 2026-10-16 — left open by the outgoing-send rendering (`feat/dm-shows-outbound-send`)

- **The room draws an agent's send from the call, so a denied or errored one still reads as sent.** The
  `tool_use` frame arrives before `can_use_tool` (`permission.jsonl`), and an ordinary agent can be in a
  mode that asks (⇧⇥) or have a call blocked; the room line is never corrected, though the DM shows the
  error under the send. The manager runs in `auto`, so for it this was theoretical. *Closes with:*
  drawing an ordinary agent's room line on its non-error result, from the stored call (a per-session
  pending map on `App`), keeping the manager's call-based line.
- **A parallel tool batch draws a sibling's result under a send.** Read and SendMessage in one assistant
  message, results arriving after the send block, draw `⎿ Read 3 lines` joined directly under `↪ …`, so
  it reads as the send's outcome now that the send's own receipt is hidden. Edit and TodoWrite already
  behave this way (a fold-exempt call breaks the run; a stray result joins what precedes it). *Closes
  with:* a stray result drawn unjoined or headed by its call's name, in `Append` and `renderAll` alike.
- **A fleet-to-fleet send can show twice in the room** while the sender addresses an agent by a claude
  name that lags Wake's (renamesync holds `/rename` until idle) or one this client's report has not
  named yet: `ByName` misses, so the call's line and the receiver's own both draw. Narrow both ways.
- **Retention can cut between a call and its failed result** (Codex, second pass). `cutFrom`'s clean cut is
  the first event with no tool, so a no-tool event between a call and its result - a permission-denied
  notice - can be the cut, keeping the failed result without its call. True of every tool call, a send
  included (it then draws an error without the words); it needs a reclaim mark to land exactly there.
  *Closes with:* a cut chosen by call/result correlation, not by the next event with no tool.
- **A send restored after a rename carries the conversation's current name.** History drops the on-disk
  rename events (`TestHistoryDropsTheRecordedOnDiskRename`), so a restored send cannot be stamped with the
  name it was sent under; `Before` stamps what the conversation is called when it is read back, and it
  keeps that from then on. A live send keeps its own. *Closes with:* a name timeline from the recorded
  renames, if the owner wants it.

## FROM `feat/team-narrows-the-room`, 2026-10-17

Found in review of the `@team` narrowing; both are true of a lone `@name` on `main` too, so neither is
this branch's to fix, and each is worth its own small PR.

- **Recalling a prompt (`↑`) does not retarget the room.** `walkPrompts` sets the composer and stops, so a
  recalled `@sydney hello` leaves the room unnarrowed and its target line stale until the next keystroke;
  Enter still routes to sydney. One call (`retarget`) after the recall closes it; it wants a test per pane.
- **A queued message to a busy agent can draw twice in a DM opened while it waits.** The room seed holds
  the echo of a `@name` turn the agent has not taken up, and the live echo lands when it starts (Codex, pass
  2). A team turn is left out of the seed for this reason; a lone `@name`'s is not, and since 2026-10-21 nor
  is a turn to the manager (the default addressee) or to a lone agent in the fleet, so the manager's DM can
  show a queued prompt twice (Codex, second pass). *Closes with:* a seed that leaves out what the queue pins.

## FROM `feat/card-page-scroll`, 2026-10-20

Found in review of the card's page scroll; neither blocks it, and each is its own small change.

- **The page drifts as lines arrive while it is scrolled.** The page's `up` is measured from the bottom, so a line
  appended under a scrolled page moves what the top of the window shows (two assistant messages while the page was
  15 rows up moved the oldest visible line from 21 to 23), where a scrolled transcript holds its place. A blocked
  agent sends little, and a subagent's or a workflow's frames are the usual cause. Anchoring the page to a
  transcript line instead of a row count would hold it; it wants its own test and a ruling on a reader who is
  following when the line arrives.
- **`cardKeysCut` is accurate but incomplete for a card taller than any window.** A ⌃E-expanded description can
  make the card taller than the whole pane, where "keys return when the whole card is on screen" is true only after
  ⌃E collapses it or the window grows. The line could name ⌃E in that one case.
- **A clipped pane costs about 0.5 ms more per frame than on `main`.** It is drawn at its taller layout and a window
  of that shown; a fitting card is within noise of `main` and a pane with no card is identical. Cards are rare and a
  clipped pane rarer, so it is left, but the second `SetSize` it takes could be shared with the first.

## FROM `fix/focus-hides-manager-lines`, 2026-10-21

- **A restored member→manager peer message is hidden in the member's narrowed room, while live it shows**
  (Codex and code review; true on `main` before this branch). `roomHistoryLines` heads a restored peer line
  with the sender's name alone (`by.ID` empty), and the line's session is the receiver's, so a message
  john sent the manager matches neither end under `@john`. The reverse direction survives (john is the
  receiver). *Closes with:* resolving the from-name to the live fleet agent when the history folds in
  (`roomHistoryArrived`), keeping `focusAdmits` pure, and a restored manager↔member and team test.
- **The manager's `send_to_agent` leaves no trace in a narrowed thread** (code review, unverified live).
  It goes out as `FrameSend` and probably returns as an `Echoed` user frame the room drops; only the
  built-in `SendMessage` draws as a line to the agent. True of the room unfocused too.

## FROM `fix/network-loss-resume`, 2026-10-23

- **An outage the machine cannot see waits for another turn.** With Wi-Fi up and the router's own line down,
  nothing local changes when the line returns, so an agent the API stopped waits for any other agent's turn to
  go through - the operator's next message to any one of them revives the rest. The owner declined a backoff
  timer for it (2026-10-23).
- **A network change that comes too early costs one try.** A resume on a change that is not yet a working
  connection (a captive portal, DNS not yet up past claude's three minutes of retries) fails again, and the
  agent then waits for the next change; another agent's turn no longer resumes it.
- **The network came back inside claude's last retry window.** A change that lands after claude's last attempt
  but before it gives up is older than the stop, so it resumes nothing; another agent's turn still does.
- **Nothing survives a daemon restart**, as with the usage limit: a fresh daemon knows no stop, and the agent
  waits for the operator.
- **A change in the milliseconds before the watch opens is missed** (Codex). The routing socket or netlink
  subscription opens when the resume goroutine starts, just after the first stop; a daemon-lifetime watch
  would close it at the cost of waking on every routing message all day.
- **`TestEnterCompletesAHalfTypedCommandOnScreen` fails on a branch whose name holds `/resume`.** It counts
  every row that holds `/resume`, and the status bar draws the checkout's branch, so `fix/resume-…` is a
  second row. This branch was renamed around it; the test could count the composer's row alone.
- **The pin can outlive the stop** (code review). A hand park and wake gives the agent a new process with no
  stop, while the pin still says Wake will resume it, until a turn goes through - as a usage limit's does.

## FROM `feat/team-channels`, 2026-10-24

Left out of the channels build on purpose; each is its own small change if somebody wants it.

- **A channel header carries no unread count.** Activity outside the picked channel shows only as the per-agent
  badges the roster already draws. A sum on each header would be the tell for a channel you are not in.
- **`⌃D`/`⌃Y`/`⌃B` with the cursor on a header open the top-ranked agent**, the no-pick fallback (`dmTarget`), not
  the team's first member or nothing.
- **A cursored header whose block cannot fit is not drawn** (Codex). At a short column a team's first block -
  the gap, the header, its first member and that member's subagent rows - can be taller than the room left under
  `all` and the count; the window then draws the count alone, as it does for any agent block that cannot fit
  (decisions.md, 2026-10-21), and `↵` still picks the header the cursor is on, as it opens an undrawn agent.

## FROM `fix/crashed-fleet-reaches-park-book`, 2026-10-21

One call BUG-53's fix left to the owner, true of the rulings it kept rather than a defect it added. (The
other, a busy agent lost when `⌃Q`'s grace ended, closed 2026-11-07: `⌃Q` interrupts as a signal does.)

- **`wake stop` with no daemon leaves a crashed fleet behind.** It reports that no daemon is running and
  clears nothing, so the next `wake` hands the fleet to the park book. *Closes with:* `wake stop` removing
  the roster and park-ready file itself (a `cmd/wake` write to files the daemon owns), or saying so.

## FROM `fix/bang-reaches-the-agent`, 2026-10-25

A bang's output now reaches its agent stamped, so the daemon owes its turn, but outside the window's queue
(decisions.md, 2026-10-25): the pane drew it at once, so a `⧗` pin would be a second copy. Each edge is narrow -
a bang typed while that agent is busy - and none sends anything twice.

- **`↑` cannot take back a bang queued behind a busy turn.** The take-back (`FrameRecall`) reaches what
  `queue.go` holds. *Closes with:* tracking a bang there, pinned with no echo.
- **A `⌃]` behind a queued bang ends the turn instead of backgrounding its work.** A `now` only backgrounds
  running work with nothing queued ahead of it, and the bang is ahead of it unseen. *Closes with:* the same
  tracking, so send-now takes it back first.
- **An `esc` leaves a queued bang for claude to run after the interrupt** - as a turn, so the agent answers it.
  *Closes with:* the same tracking, so the interrupt cancels it with what else is queued.
- **A command holding `</bash-input><bash-stdout>` reads back split at it** on a reopen: Wake's one-line
  record splits command from output at the first such pair, since an output (`!cat` of a transcript) holds it
  far more often than a typed command. The agent was sent exactly what the pane drew; only the reopened block
  differs. *Closes with:* two records, the command's held by `shouldQuery:false`, as Claude Code's own `!`
  writes two - at the cost of a zero-turn result between them that the room and the done line would have to
  learn to ignore.
- ~~**The room's own bang line is still gone after a room restore.**~~ **FIXED** (`fix/room-shows-a-sent-commands-output`,
  2026-11-18): a room-aimed bang is drawn again on a reopen, folded as it was live, from the stamp the room
  provenance already reads (`decisions.md`, 2026-11-18). A bare room `!cmd` is in no transcript and stays gone.
- **A `!cmd` of several rows folds its later rows with the output in the room.** The room's line is
  `@who !cmd` + the output, split at its first row, and the command/output boundary is not kept past
  `core.Unfence`. *Closes with:* carrying the command's row count to the room line (a retained `core.Event`
  may not grow, so it needs a field that fits its padding).
- **The held form, `shouldQuery:false`, was considered and not chosen** (the owner picked a turn, 2026-10-25):
  no turn, $0, read with the next prompt - one field in `EncodeShellRun` and the daemon not marking a turn
  owed. Its live facts are in the findings note and want fixtures before it is ever written.

## FROM `feat/wake-mascot`, 2026-10-27

The friend on the usage bar (decisions.md, 2026-10-27) shipped without three things the owner left for later.

- **The friend's face following the bar** - drowsy near the limit, asleep at it, awake after a reset. Deferred
  by the owner (2026-10-27): it multiplies the art by the moods, each to be reviewed. *Closes with:* a frame set
  per mood, chosen off the reading's `Warned`, `Limited` and `Lapsed`, which `usageRows` already reads.
- **`/friends`' argument does not complete.** The menu is the way to find the cast, and an unknown word names it.
  *Closes with:* an argument stem like `teamArgStem` offering the cast's words and none.
- **No image through tmux or screen.** A friend there is the half-block sprite, since the terminal outside is
  unknown. *Closes with:* tmux's `allow-passthrough` and its DCS wrapping, with the outer terminal named.

## FROM `fix/fork-pane-shows-history`, 2026-10-29

A fork's pane now opens on the conversation it was taken from, read from the source's transcript as
long as it was at the fork, until the fork's first turn writes a transcript of its own (claude writes it
only then; `docs/superpowers/notes/2026-10-29-fork-transcript-findings.md`). The length rides on the
agent beside `forkFrom`, in memory only.

- **Not persisted, and decided so.** The park book holds no lineage (2026-08-10 ruling), and a restart
  would have nothing to use it for: a fork parked before its first turn has no transcript, claude refuses
  `--resume` of an id with none, and `parkedStatuses` already leaves it out of `/resume`. The wake carry
  of `forkBytes` (as of `forkFrom`) is reached only by the test's fake claude, which resumes anything.
- **A fork parked before its first turn cannot come back at all.** ⌃C on a fork that has not spoken yet
  parks a session no wake can resume; the conversation is still the source's, so a fresh fork recovers it.
  *Closes with:* refusing that park with a sentence saying why, or waking it as a fresh fork of its source.
- **`esc esc` before a fork's first turn offers nothing to rewind to**, though the pane shows the
  inherited prompts: `RewindTargets` reads the fork's own transcript, which is not there yet. What claude
  does with a `rewind_conversation` before that file exists is unrecorded. *Closes with:* a recording of
  that request, then targets from the same snapshot if claude honours it.
- **A rewind of the source in the moment between a fork's launch and claude reading the source** leaves
  the pane showing the turns the rewind dropped, until the fork's first turn: the length is measured
  before claude reads, and the rewind's marker lands after it. The source must be idle to be forked,
  so this needs an operator rewinding it within the fork's start-up. *Closes with:* the length measured
  once claude is known to have read the source, if anything on the wire marks that.

## FROM `fix/card-review-fits-its-pane`, 2026-11-02

- **An older daemon refuses a newer window's `!cmd`.** A 0.1.13 window sends a shell run as a
  `FrameSend` carrying `shell` and no text; a 0.1.12 daemon does not know the field and refuses the
  empty send as "encode user message: nothing to send" (sing-dev-2's log, 2026-11-01). `wake fleets`
  already says to ⌃Q⌃Q and reopen the fleet on this build, and upgrading the fleet is the remedy. The
  window could read the daemon's build off the report and say so at the bang instead of a refusal.
- **A three- or four-question ask's review can still outgrow a short pane**: three fixed rows and two
  per question. It opens on its foot with the key line saying the keys wait for the whole card, and
  the window has to grow. A review that scrolls inside the card would close it.

## FROM `fix/send-drawn-twice`, 2026-10-29

A send by address is named from Claude Code's session registry (decisions.md, 2026-10-29); two things it leaves.

- **A reopened conversation draws a send by address as the address.** History is not resolved through today's
  registry, by wake-orch's ruling: a PID can be reused, so an old send to `uds:/tmp/cc-socks/<pid>.sock` could take
  the name of whichever session holds that socket now - a false statement where the raw path is merely unfriendly.
  *Closes with:* resolving a history send only through a record whose session began before the send was made (the
  record's `startedAt` against the event's `At`), which is the one check that says the socket was that session's
  when it was written to; or wake-orch's narrower form, a current fleet agent whose conversation began first.
- **A send to a fleet agent is left to the receiver's replay, which may never come** (Codex, first pass). A
  recipient that ends or parks between the send and the replay, or a send that fails, draws no room line at
  all. A send by name has had the same contract since 2026-10-16. *Closes with:* the 2026-10-16 entry's pending
  map - the call's line held until the receiver's replay or the send's result says what happened.
- **A bare name is still the room's `ByName`, not the registry's.** So the 2026-10-16 entry above - a send by a
  claude name that lags Wake's, drawn twice - stays open. *Closes with:* the daemon resolving a bare name through
  the registry too, which costs a directory read on every send rather than every send by address.

## FROM `feat/tab-title-fleet-name`, 2026-11-01

The tab title (decisions.md, 2026-11-01) restores the shell's title by the xterm title stack, which not every
terminal keeps.

- **WezTerm and Terminal.app keep the fleet's name after exit** until the shell's own integration writes the
  next title at its prompt; neither honours `CSI 23;0t` as far as could be read (WezTerm's #5800; nothing
  found for Terminal.app). *Closes with:* a measured check on each, and where the stack is missing, reading
  the title back with `CSI 21 t` before the first write and setting it again on exit - only on terminals
  that answer the report, since an unanswered query leaves bytes on stdin.
- **No title through a multiplexer's status bar.** Inside tmux the fleet's name is the pane title (`#T`),
  which the window name (`#W`) and the outer terminal show only when the operator's tmux config says so.
  *Closes with:* nothing of Wake's - it is tmux's `set-titles` and `set-titles-string`.

## FROM `fix/show-api-retrying`, 2026-11-02

The retry line (decisions.md, 2026-11-02) shipped with two things left out.

- **A standing retry is not on `rpc.SessionStatus`.** A client attaching mid-storm draws the plain working
  line until the next retry frame, at most about forty seconds; a field would trip the three reflective
  guards for a fact the next frame restores. *Closes with:* the daemon holding the last retry per agent and
  the report carrying it, the way `Goal` does.
- **No `N retrying` segment on the strip** (the owner, 2026-11-02): a network drop marks every roster row
  and the room line at once. *Closes with:* a segment beside `✔ N done`, counted off `App.retrying`.
- **A turn the daemon reads as idle shows no retry line** - a peer's `SendMessage`, a background task's
  note, an auto-compaction, none of which the daemon counts as a turn owed (`stateLocked`). Its retries are
  held and pruned on every report; the three surfaces draw only a working row. *Closes with:* the daemon
  reading a retry frame as a turn in flight, which would also move those turns' working lines.
- **A subagent's own retries are unrecorded** (the reviewer). No `api_retry` in the corpus carries
  `parent_tool_use_id`, so whether claude forwards a background subagent's retries is unknown. If it does,
  they would read as the parent's, and since a subagent's output no longer clears the line, a parent waiting
  on one would keep `retrying…` until its own next request, turn end or idle report. *Closes with:* a
  recording of a network drop under a running subagent (`live-testing.md`), then a ruling on the frames.

## FROM `fix/nested-subagents-in-the-sidebar`, 2026-11-05

The sidebar nests a subagent's own subagents under it (BUG-61). Left out, by the orchestrator's ruling:

- ~~**An inner subagent's ending is drawn in the agent's own conversation as though the agent dispatched
  it.** `taskLine` draws `● Subagent "…" finished` for every `task_notification` on the agent's stream, and a
  nested one's arrives there too; the room draws none for subagents. *Closes with:* attributing it to its
  parent through `Task.Parent` (`↳ under general-purpose`), or dropping it, since the parent's own receipt
  carries what it handed back.~~ **CLOSED on `fix/inner-subagent-ending-names-its-parent` by dropping it**
  (wake-orch's ruling, 2026-11-11): `Tasks.named` carries the row's `Parent` onto the ending and `taskLine`
  draws none for one (nor does the room admit one for a workflow a subagent ran). Parity with Claude Code:
  two live probes of interactive 2.1.322 (haiku, a general-purpose subagent dispatching two Explores) drew
  only the outer's `Agent "…" finished`, collapsed and under ctrl+o, and listed only the outer under the
  prompt. Caveat: haiku backgrounded the agents, the first time though asked for the foreground, so both
  probes are background nests where `subagent-nested.jsonl` is a foreground one. In a
  foreground nest the inner's work stays readable in the outer's own pane (its dispatch call and result);
  attributing would have been cut off at a narrow width, where the line already is.
- **Past `maxSubDepth` (2) a row is drawn at the cap's indent**, so a fourth level reads as a sibling of
  its parent. Never observed: of 1,693 subagents on the recording machine none was deeper than
  `spawnDepth` 2, though a depth-2 subagent is offered the Agent tool. *Closes with:* a recorded deeper
  nest and a ruling on how it is drawn in 23 columns.

## FROM `fix/no-done-on-a-failed-turn`, 2026-11-07

A turn the API failed no longer reads as done (decisions.md, 2026-11-07). Left out:

- **Nothing is drawn in the done line's place** (wake-orch's ruling on the product call). The alternative was
  BUG-35's own "what would settle it": the failed agent's DM row reading the failure where the done line sits
  (`⚠ usage limit · failed 6:48 PM`, or `auth failed — /reauth`), plus a roster or strip mark for an agent whose
  DM is closed. Not taken: it adds a surface and a meaning, and the pin already names the failure for a 401, a
  usage limit and an unreachable API. A rejected request (`NoticeTurnFailed`) says so only in its timed notice,
  so once that lapses its row reads as plain idle. *Closes with:* the owner asking for a failure mark, drawn off
  the same `Agent.failed` bit so the surfaces still agree.
- **A subagent's own API failure is unrecorded.** None of the three failure recordings carries a
  `parent_tool_use_id`, so whether claude forwards a subagent's synthetic failure frame is unknown. If it does,
  the done rule ignores it (a subagent's frames are not its parent's turn), but `apiErrored` still marks, pins and
  counts it against the parent as before. The same goes for a subagent's 401 `api_retry` frames, themselves a
  `KindAPIError`: none in the corpus carries `parent_tool_use_id`, so if claude forwards them without one they
  would set the parent's bit. *Closes with:* a recording of a subagent failing, then a ruling on the pin.
- **After a gap, or a park and a wake, the bit and the pin part.** Both forget the bit, as they forget `doneAt`
  (the 2026-11-07 ruling); a gap keeps every pin, and a wake keeps a usage-limit or unreachable one. So a turn that
  redoes nothing after either (a local command, an interrupt before the first block) reads `✔` beside a standing
  pin. Found by the adversarial review, reproduced for all three pinned kinds. It needs a gap or a park between the
  failure and such a turn. *Closes with:* forgetting the bit only for a session with no pin standing, which would
  mean `App.notedGap` and the report fold reading `notices.stuck` back into the fleet.
- **Only the API's failure counts.** A turn claude ends on its own error that is not the API's (a spend ceiling
  from `--max-budget-usd`, an `error_during_execution` that no interrupt caused) still reads done: nothing in the UI
  decodes those as a failed turn. *Closes with:* a recording of each and a ruling on whether it is one.

## FROM `fix/quit-interrupts-and-parks-busy-agents`, 2026-11-07

`⌃Q` now interrupts every agent on the way out, cancelling what claude has queued behind each turn
(decisions.md, 2026-11-07). A cancelled message is kept only in claude's `queue-operation` records, which
nothing reads back, so the `⌃Q` window prints the words of what it had pinned ⧗ as it closes.

- **Another window's queued messages are dropped without a word.** The list is the pressing window's own
  pins (`App.queued` is per window); a second window on the same fleet sees only the daemon end, and so does
  every window under a signal (the 2026-10-22 ruling dropped them first). *Closes with:* the daemon naming
  what each interrupt's receipt lists in `cancelled`, to every client before it closes them - a frame
  ahead of `closeClients`, and a client that prints it on the way out.
- **A message taken up in the last moment before the interrupt is listed as dropped too.** The list is
  the pins at the press; one claude reads at a tool boundary between the press and the interrupt is in the
  transcript and also printed. Printed twice is the safe side of that race.
- **An agent `⌃C` parked mid-turn is not interrupted by a `⌃Q` that follows.** `⌃C` closes stdin and lets
  the turn run (`apply.go`'s park sets `stopped`), so `inputOpen` is false and there is no stdin left to
  write the interrupt to. **The park is kept since 2026-12-29 (BUG-106):** a turn that outlasts the grace is
  ended by force and booked parked, so the reopen brings back a `▪` row. *Still open:* `⌃Q` waits the whole
  grace on such an agent, since nothing can end its turn sooner. *Closes with:* `⌃C` interrupting a working
  agent first too (it would change what `⌃C` means: `live-testing.md` has it finish the turn), or a kill
  short of SIGKILL that claude ends as an interrupt.

## FROM `fix/test-waits-on-real-conditions`, 2026-11-10

Harness waits now wait on what the test needs (BUG-29, BUG-68's related reads, BUG-71). Left out:

- **Five files `gofmt -l` flags on `main`** (2026-12-18; seven when this was written, `legend_test.go` since formatted and
  `internal/daemon/parkwritedown_test.go` formatted with BUG-82's PR), all whitespace: `internal/mcp/grouping.go`,
  `internal/ui/cards_blocks.go`, `chat_blocks_test.go`, `compactbar_test.go`, `internal/upgrade/upgrade.go`.
  Nothing in `make ci` runs gofmt. Left alone so the open PRs
  that touch those files do not conflict (wake-orch). *Closes with:* one `gofmt -w` chore commit at a quiet moment.
- **A few raw dials right after `startDaemon`** (`build_test.go`'s `Status`, `manager_test.go`'s `Status`,
  `daemon_test.go`'s `Dial`) have `mustDial`'s window and no retry, since they test the product call itself.
  Never seen failing. cmd/wake's `serveOn` waits on the file too; its client goes through `EnsureRunning`.
- **cmd/wake's in-process room banner can still draw the checkout's path.** `internal/ui`'s `wakeDir` is the
  first cwd it is asked under in a test binary, and only internal/ui's own `TestMain` can pin it; in cmd/wake
  the first room drawn decides (the lifecycle test's stands in the workspace; a test that draws a room from
  the checkout first fixes the path for the rest). No await reads the room banner today. *Closes with:* a test
  hook for the banner's directory, which is a product-file change this test-only branch did not make.
- **A test's own scratch HOME is not resolved through symlinks** (`screenWorkspace`): on macOS the child's
  cwd reports `/private/var/…` and the bar draws the whole path, as these tests did before. Resolving it would
  lengthen a bare-wake socket path under it by 8 bytes, near sun_path's 104. No test asserts on that path.

## FROM `fix/draw-loop-idle-under-a-streaming-fleet`, 2026-11-10

A token for a session nothing on screen shows no longer wakes the draw loop (BUG-67): it waits in its one
inbox slot for the next frame that does.

- **Four error notices wait for the next message.** A clipboard write, a title write, a `/friends` save and a
  Kitty send report their failure from a command goroutine that returns no message (`clipboard.go`, `title.go`,
  `friendsmenu.go`, `kittyplace.go`), so the notice row draws it at the next View. A streaming fleet used to
  draw one within a millisecond; now it is the next heartbeat (every 50 ms while any agent works, once a second in a blurred window), the cursor's
  blink or the next frame, as an idle fleet always did. *Closes with:* each failure returning a message, as
  `kittyplace.go`'s success already does.
- **A few clock-read words wait for the next draw too.** With no agent the daemon reports working - a `--brief`
  self-start or a loop's own turn can stream with none - there is no heartbeat, so text View reads off the
  clock refreshes at the cursor's blink (about 530 ms) or the next frame that rings: a loop line's "next at"
  clause dropping once that time passes (`beat.go`'s `loopWaitLine`) and the resume picker's ages
  (`resume.go`). A streaming fleet used to redraw them at its token rate. Found by the adversarial review.
  *Closes with:* a View-time read of the clock on its own message, if one is ever worth its wake.

## FROM `fix/loop-ends-without-rescheduling`, 2026-11-11

A self-paced loop's line now ends when claude ends the loop (2.1.319+): its own wakeup turn, which names
itself `loop_wakeup` on its `command_lifecycle`, completing without scheduling the next. Left out:

- **The countdown runs up to a minute early.** `foldLoop` sets the next fire to now plus `delaySeconds`,
  but claude rounds the wakeup to a whole minute: a `delaySeconds` of 60 was scheduled "in 93s"
  (`loop-self-paced-end.jsonl:41`). The true time is on that tool result as `tool_use_result.scheduledFor`
  (epoch ms, beside `clampedDelaySeconds`), which nothing reads, and again on the wakeup's lifecycle when it
  fires. *Closes with:* the fold reading `scheduledFor` off the ScheduleWakeup's result.
- **A turn the operator sends between wakeups is unrecorded.** Wake leaves the loop as it was; whether
  claude ends it is not known. *Closes with:* a recording of a message sent while a wakeup is pending.
- **An interrupted wakeup turn is unrecorded.** Wake ends the loop on its `cancelled` as on a `completed`
  with nothing rescheduled. *Closes with:* a recording of an interrupt during a wakeup turn.
- **`CLAUDE_CODE_LOOP_KEEPALIVE` is read from the daemon's environment**, which its agents inherit; a
  value set any other way (a settings file's `env`) is not seen, and only `1`, the changelog's spelling, is
  honoured, where claude may read `true` too (it does for another of its switches,
  `2026-10-02-file-rewind-findings.md` §1). *Closes with:* the first report of either.
- **claude 2.1.308 to 2.1.318 is not told apart.** Their init already advertises
  `lifecycle_wakeup_source_v1` (`api-error-unreachable.jsonl`), but they kept a loop alive with a fallback
  wakeup where 2.1.319 ends it; on them the line ends early, and the next `ScheduleWakeup` brings it back
  at `iter 1`. Wake reads no `claude_code_version`. *Closes with:* a fleet still on one of them.
- **Nothing recorded shows claude ending the loop.** The take shows only that no wakeup came for 150 s
  after the turn that rescheduled nothing; the rule itself is 2.1.319's changelog.
- **Two wakeup shapes are unrecorded.** A wakeup that fires while another turn runs is probably `queued`
  first; if its `started` then names no `wakeup_source`, the line never ends, as before this change. A
  wakeup turn that ends waiting on a background task, with the next turn scheduling the wakeup, ends the
  line early; the next `ScheduleWakeup` brings it back at `iter 1`. *Closes with:* a recording of either.

## FROM `fix/inner-subagent-ending-names-its-parent`, 2026-11-11

A subagent's own subagent no longer draws an ending in the agent's conversation (the closed bullet under
`fix/nested-subagents-in-the-sidebar`). Re-checked on 2.1.322: the foreground nest matches
`subagent-nested.jsonl` (2.1.314) frame for frame; the background nest is `subagent-nested-background.jsonl`.
Left out:

- ~~**A double ending for a subagent waiting on its own background subagents.** Interactive 2.1.322 drew
  `Agent "…" is waiting on its own background work · 16s`, then `finished · 1m 16s` for the same task, and
  counts the inner ones in `Waiting for 2 background agents to finish`. The headless background recording
  never waited: the outer's one `task_notification` is a plain `completed`, before its children end
  (`subagent-nested-background.jsonl:66`). If a headless outer can wait, Wake likely draws `ended` for a
  status it does not know, then `finished`. *Closes with:* a stream-json recording of an outer that waits for
  its background children, then a ruling on its first ending.~~ **CLOSED on `fix/subagent-waiting-ending`
  for a wait on a background shell** (wake-orch's ruling, 2026-11-11): a headless outer waiting on its own
  background shell is recorded (`subagent-waits-background.jsonl`). Its first `task_notification` is a plain `completed` whose whole
  summary says it has not reported yet (`:53`), then the same task id starts again and ends with its
  hand-back (`:86`, `:91`); Wake drew `finished` at both. Core reads that summary as progress
  (`subagentWaiting`), so the row stays running and only the real ending draws. Left out: the row says
  nothing of waiting where Claude Code says `is waiting on its own background work`; the `task_updated`
  just before the notice still ends the row for the one frame between them; and the daemon drops the row
  there, so a window attaching mid-wait sees only the shell until the outer starts again, and `trackSub`
  forgets the outer too, so `forkSource` allows a fork while its hand-back is still to come (as before).
  Also left out: a headless outer waiting on its background *subagents* is unrecorded, so whether its
  notice is the same sentence is not known; a subagent whose own final reply is exactly that sentence reads
  as waiting, its row running until a park, end or `/clear`; and a later claude rewording the sentence
  brings the double ending back silently, since task frames are live-only and `make drift` reads
  transcripts.
- **Nothing marks a report an orphaned inner subagent hands the agent itself.** Once the headless outer has
  ended, its children's hand-backs reach the agent as `<agent-message from="<inner id>">` with no parent tool
  use (`subagent-nested-background.jsonl:108`, `:114`). Core drops every hand-back line, the agent's own
  subagents' included, and the inner ending that used to sit there is now dropped too, so only the agent's
  reply says what came back. Interactive Claude Code never reaches this state: it keeps the outer alive
  until its children end. *Closes with:* a ruling on drawing a hand-back in the conversation it reaches,
  which is the hand-back surface for every subagent, not only an orphan. Filed as BUG-74.

## FROM `fix/session-picker-opens-at-once`, 2026-11-11

- **A persisted index of what each transcript held.** The first `/resume` in a window still reads every
  transcript once (~2.4 s here, behind a picker that is already open), and a new window is cold again. A file
  beside the fleet keyed on (path, size, mtime) would make a cold window warm. It is not built: it is a copy
  of Claude's data Wake would own and have to invalidate, against "Wake owns almost no state", and the stream
  already hides the wait. *Closes with:* a first open measured over ~2 s of CPU-bound reading on the owner's
  machine after this change, or a corpus an order of magnitude past 10 GB - and then the argued exception, a
  cache that may be deleted at any time and is never read for anything but speed.
- **An appended transcript is read again whole.** A live session grows between opens and its entry no longer
  matches, so a multi-hundred-megabyte one costs a full scan (~0.6 s per GB). Reading only from the old size
  would make that free, but a transcript is a tree Claude only ever appends to *as far as anyone has
  checked*, and a rewrite in place would be missed silently. *Closes with:* a measured need, and a cheap proof
  the prefix is unchanged (a hash of the last block before the old size, at the least).
- **The line reader allocates a copy of every line**, about half the CPU left after the scanner.
  `readTranscriptLine` is shared with history, rewind targets and the workflow reader, which keep what it
  returns, so discovery cannot borrow its buffer without changing theirs. *Closes with:* a variant that
  hands back a reused slice, used only where the line is read before the next.
- **`/adopt` and `wake import` still wait for the whole walk.** They read through the cache and the scanner, so
  they are as fast as the picker's complete open, but they list nothing until every transcript is read.
  *Closes with:* the same stream for `/adopt`'s block, if its wait is ever felt.
- **The scanner does not validate grammar** (`discoverscan.go`'s header). A line that is structurally closed
  but has a bad escape, control character or number in a key or value it skips, or a wanted value that will not
  decode, is read where a decoder would drop the whole line. *Closes with:* nothing, unless a writer other than Claude starts appending to transcripts; then a
  `json.Valid` on the lines that carry a wanted key.
- **A window's cache is its own.** The daemon holds a cache too, for a confirmed pick, and the two do not
  share. *Closes with:* the picker's walk going through the daemon, which also needs a frame and three
  reflective guards, for a saving the stream already gives.
- **A transcript rewritten in place to the same size with its time put back reads as unchanged.** A restore or
  a copy that keeps dates replaces the file (a new identity, which the cache catches); only a write into the
  same file that changes no byte count and sets the mtime back slips through, which no writer does. *Closes
  with:* the file's change time in the key, which `Stat_t` spells differently on each platform.

- **A process an agent's shell left behind after the shell exited outlives the fleet** (BUG-73's residual, found
  live 2026-11-12). `nohup cmd &` in a foreground Bash call, and a `SessionStart` hook's background command,
  end as an orphan under launchd in the exited shell's group, with no listed parent: the ppid snapshot
  (`world.go`) names only groups led by a *live* child of the agent's. *Closes with:* a Linux subreaper on the
  launcher (it adopts the orphans; macOS has none), or the env-marker walk below. **The env-marker walk is
  refused as it stands:** a marker inherited through an agent's tree follows `wake new` run by an agent into
  another fleet (its daemon and agents carry the first fleet's marker), so one fleet's `wake stop` would end
  another's; it also reads every same-user process's environment at each ending (`KERN_PROCARGS2`, `/proc`)
  and ends what the operator daemonised on purpose. Only with a marker the second fleet overwrites at its own
  daemon would it be safe.
- **A daemon that is SIGKILLed or crashes leaves the groups its agents started.** The roster holds one pid per
  agent and the reaper (`reap.go`) signals that group alone, so a background shell outlives a crashed fleet.
  The world ledger is memory. *Closes with:* the roster (or `parkready.json`) carrying each noted group's
  members as pid and start time, which the reaper would prove by the same rule `sweepable` does.
- **A shell that starts and exits between two looks is never noted.** The snapshot is taken at a stop, at a
  shell's `task_started` (`noteWorldEvent`, coalesced per agent: a burst costs one `ps` and at most one more,
  about 33 ms each on this machine at 1,600 processes) and at the fleet's shutdown. A claude that exits or
  crashes on its own with no Wake-initiated stop has the last look it had; a shell started after the last look
  of a stop that lets the turn run is noted by `endIfHeldOpen`, which lists again before it ends an agent (at
  the turn's end, and at the stop itself since BUG-82), or by the shell's `task_started`. *Closes with:* the launcher reporting its group's members.
- **Ending a parked-held-open claude takes its own group with it.** `endIfHeldOpen` ends claude by cancelling its
  context, which kills the agent's whole group, so a child a foreground command left *in* the group (rare:
  claude gives each shell a group of its own) is gone at a park that claude held open, where a park that
  claude ends itself keeps it. The shell's own group, the held-open reason, is kept.
- **Smaller edges of the same change** (adversarial and code review, 2026-11-12). `FrameKill` ends an agent
  without noting its world first (it has no producer, and its handler must not block on a `ps`); a daemon's
  SIGHUP and SIGQUIT bypass `shutdown`, as before; `lstart` is one-second resolution and busybox's `ps` has none,
  which fails closed (nothing is swept); the ledger keeps one entry per parked session until the daemon exits;
  a stamp-less message Wake sent is not counted against `endIfHeldOpen`; a `ps` per background-shell start per
  agent is not shared across a fleet (about 33 ms, event-driven, coalesced within an agent), so thirty agents
  starting shells at once cost thirty. *Closes with:* one shared listing with a short cache, if it is ever felt.
- **Only a shell is known to hold claude open.** A Monitor's, or any other unrecorded, `task_type` reads as
  `TaskKindUnknown` and neither notes nor ends. *Closes with:* a recording of one.

---

## FOLLOW-UP, 2026-11-14 — what the skill-call echo left alone

- **A built-in's invocation is dropped whole on restore.** `<command-name>/compact</command-name>…` is plumbing
  (`isLocalCommandPlumbing`), so a reopened conversation does not show the `/compact keep the plan` the operator
  typed, though the live one does. A skill's record is read back as typed now; a built-in's would be the same
  unwrap, but its output is a separate frame and the choice to show the invocation is the owner's.
- **A command word followed by a newline is not Wake's.** `/board`⌥↵`show me the tiles` is not claimed (`slash` splits
  on a space), so it is sent to the agent as a message and drawn as an ordinary turn with `/board` tinted.
- **The room tints a `/word` behind any `@handle` by shape.** `@x /foo` with no live `x` goes to the manager as
  typed and is tinted as the handle always was; telling it apart needs the fleet at draw time.
- **A second-line `/word` is not tinted.** `@john`⌥↵`/init-orch args` routes as a real call (the handle and break
  are stripped), but the tint reads the first line only.
- **A self-paced `/loop`'s scheduled wakeup turns restore as a typed call.** Each wakeup is written to disk as the
  loop's own skill-call record, carrying `turnOrigin:"scheduled"` and `wakeupSource:"loop_wakeup"` where a typed one
  carries `turnOrigin:"sdk"`, so a reopened conversation draws `› you /loop …` once per wakeup, as the raw tags
  were drawn under `› you` before (one such record on the machine it was found on). Telling them apart means decoding
  the disk's `turnOrigin`, which wants a recorded transcript of a scheduled wakeup (`testdata/transcript` has none)
  and room in `protocol.go`, which is at the 800-line limit.

## FROM `fix/loop-wakeup-turn-on-disk`, 2026-11-21

A loop wakeup's non-meta record restores as a started turn (`core.claudeOwnMarks`). Left out:

- **An `isMeta` wakeup gives a restored room no turn boundary.** 2.1.311-2.1.325 wrote only the meta record
  (172 of the 173 marked ones on the recording machine), which still decodes to nothing, so after an `@all` the
  reply to such a wakeup restores into the room as public. Unchanged by this fix. *Closes with:* starting a turn
  from a meta record marked `turnOrigin:"scheduled"`, which a non-meta wakeup's own meta companion is not (it
  carries `wakeupSource` alone), so no turn starts twice.
- **A rewind after another turn claude started is unrecorded.** A background task's ending (a dropped
  `task-notification` record) may be a later turn claude counts, as a wakeup is; the tip names only a started
  turn. *Closes with:* a recording of a rewind after one.

## FROM `fix/subagent-early-handback-ends-once`, 2026-11-20

An agent's `completed` ending is held while a task it owns runs, and drawn if no restart comes
(`internal/ui/taskhold.go`). Left out:

- **A held ending has no time bound.** It is released by the session's next turn ending with nothing the agent
  owns running, the agent ended or parked, or a reattach - never a timer. So an owned task that never ends (a dev
  server a subagent handed back over), or an idle session whose owned task ends with no restart, draws no
  ending line until one of those. The sidebar is right meanwhile. *Closes with:* a recording of claude's
  behaviour for an owned task that never ends, and an idle-edge release if the wait is felt.
- **The shape rests on one recording.** The restart is told by the agent's task id and a `task_started`; one under
  another id, or seen only as `task_progress`, draws two lines as before. A turn ending between the shell's
  ending and the restart (a `/context` reply is one) draws the early ending, and the restart a second line.
  *Closes with:* a recording of either.

## FROM `fix/test-awaits-the-row-before-toggling`, 2026-11-24

`cmd/wake`'s two `/manager` screen tests wait for the manager's row (`awaitManagerRow`). Left out:

- **`/manager` while the manager is still starting says "a manager is already running".** `wake new` and bare `wake`
  start the manager behind the first agent (`ensureManager`, written before the model exists), and its launch runs
  the MCP self-test before the daemon registers a row (`launch`'s `managerConfig`, then `admitLive`). Until that row
  is in a report, `App.manager` reads "none" and sends a second spawn, which the daemon refuses
  (`managerRefusal`). The refusal is drawn, so nothing is lost silently, but the keystroke does nothing and the
  words are off: the manager is starting, not running, and the next `/manager` parks it. *Closes with:* the model
  knowing the spawn `ensureManager` wrote, so `/manager` in that window says the manager is starting, or waits.

## FROM the claude 2.1.335 audit, 2026-12-02

Wake was audited against 2.1.335 on a reduced live set (CLAUDE.md, "Verified against"): every recording and transcript
decoded with no error, no `KindUnknown` and no misread operator turn, and `make drift`'s core test over this machine's
transcripts passed (its daemon discovery test was not run). Left out:

- **Six scenarios were not re-run on 2.1.335**; **closed on 2.1.356 (2026-12-22)**, where each ran live with Wake's own argv on
  Sonnet 5.5 and matched CLAUDE.md: a self-paced `/loop` wakeup, then a rewind declaring the tip (#255); a fixed `/loop`, then
  `CronDelete`; a background subagent that hands back before its own shell ends (#256, one "finished" line); a foreground
  fork; a permission deny, then an allow; a skill call and a hook (`PreSkillShellCommand`). They were checked by a key census
  against `testdata/stream`, not decoded through `core`; the 2.1.356 scan below lists what is still open.
- **New keys on 2.1.335's stdout that nothing reads.** `written_at` is 2.1.335's own (a 2.1.332 control sends none;
  CLAUDE.md names the frames). Not attributed to a version, since the control ran one tool turn only:
  `command_lifecycle.idle`, `task_notification.duration_ms`, an interrupted `result`'s
  `model_usage_since_last_result` and `credential_expires_at`, and a conversation rewind's receipt
  `removedUserMessageUuids`, `firstRemovedUuids` and `lastKeptUuids` beside `rewound`, `targetMessageUuid`,
  `prefillText` and `precedingAssistantUuid`. *Closes with:* a 2.1.332 control of an interrupt and a rewind, if any of
  them is ever wanted.

## FROM the claude 2.1.356 scan, 2026-12-22

Wake was scanned against 2.1.336 to 2.1.356 and its argv ran live on 2.1.356 (CLAUDE.md, "Verified against"). Left out:

- **A resume across an account switch** (`--allow-account-switch`, 2.1.341+): `-p --resume` of a session another account or API
  key started stops with a `This session was started with …` message. Wake's wake, `/resume`, fork and import can meet it, and
  what Wake would see (an exit, stderr, no result) is unknown. *Waits on a second login* (the owner has one; signing in is his to
  do). *Closes with:* one probe under it, then a ruling: name the cause, offer a fork, never pass the flag silently.
- **Four scenarios last run on 2.1.335**: `rewind_files` preview and restore, `/clear` with a background shell, `now` mid-turn
  sends and the session registry record. *Closes with:* one run each, decoded through `core` (`make drift` passed on this
  machine's transcripts on 2026-12-22, on its second run: the first read a scratch transcript another session had just deleted).
- **An auto-mode classifier failure** (2.1.337: `claude -p` ends `is_error` with exit 1 when auto mode could not check an action).
  On a subscription login the server reviews and `CLAUDE_CODE_AUTO_MODE_MODEL` is ignored, so it cannot be induced. *Closes with:*
  a run behind a gateway that refuses the review, if Wake's agents ever run on one.
- **`claude --desktop` and the interactive `/voice call`** were not run (one opens an app, the other has no documentation);
  headless refuses every form of both. *Closes with:* the owner trying `claude --desktop --resume <id>` on a scratch session, if
  that ever matters.

## FROM `feat/agents-on-several-teams`, 2026-12-08 — what several teams left out

An agent on several teams shipped (`decisions.md`, 2026-12-08). Left out on purpose:

- **Team order across a reopen.** A fresh daemon discovers teams from the sorted report, so a reopened fleet's
  sections follow first appearance, not the order the teams were made in; nothing persists creation order.
- **A book-parked agent's own sidebar row.** `rpc.Status.Parked` stays disjoint from `Sessions`: the agent is
  reached through `/resume`, and its teams now exist in the report (headers, menus) before it is woken.
- **A transcript no record names** (opened from `/resume`'s picker) has no team to restore.
- **The `Team` field on the wire** stays beside `Teams` for other builds; remove it once no supported daemon or
  tool reads it.
- **A team literally named `leave`** in a park book or `parkready.json` written before this branch is dropped when
  its agent wakes (`leave` is reserved now, `rpc.NormalizeTeams` refuses it). The agent wakes on its other teams.
- **A cap on teams per agent.** The owner's rule is no limit; the manager's `set_team` can add without bound, and the
  fleet note names every team and teammate in `--append-system-prompt`, so a very long list could outgrow an
  argument limit. Nothing a person types gets near it. Cap in the daemon's `setTeam` if it ever matters.

## FROM `feat/fleet-reopens-as-left`, 2026-12-09 — what the reopen left out

A verb that opens the room reopens the fleet as `⌃Q` left it (`decisions.md`, 2026-12-09). Left out on purpose:

- **Panes and layout are not restored** (the owner's scope: the room and the sidebar). A reopened fleet opens as
  the room alone, with every agent in the roster; the columns and splits the operator had drawn are not kept.
  *Closes with:* a layout file beside `parked.json`, if it is ever asked for - `docs/superpowers/specs/2026-08-08-wake-design.md` §8.
  The spec's §4 "Wake owns almost no state" says Wake stores "the roster, group membership, and layout": that line is
  the design this entry would build, not what is written today (nothing writes a layout), and it is why CLAUDE.md,
  the manual and the site no longer say Wake keeps one (v0.1.19; `decisions.md`, 2026-12-09). The spec line stays, the owner's.
  A team's chat (`decisions.md`, 2026-12-13) is a pane and is not restored either.
- **A reopen's `continue` has no expiry**, and nothing re-delivers a message `⌃Q` dropped (the `⌃Q` window printed its
  words). A fleet reopened a week later still tells each mid-turn agent to `continue`.
- **`wake manager` does not reopen**: it opens no room. A parked manager is woken by the next verb that opens the room,
  or by `/manager`; `ensureManager` wakes a hand-parked one the reopen left parked, outside the cap. `wake attach <who>`
  reopens only for a name the fleet holds parked, and reads the book before it dials, so run straight after a `⌃Q` it
  can still see the daemon that is writing it: wait for the prompt. It reopens for a hand-parked or crash-parked name
  as well, and then refuses with the `/resume` message (`decisions.md`, 2026-12-09).
- **No stagger.** Every marked agent is woken in one pass, in the order the cap's slots should go (manager, working,
  idle, oldest park first); there is no wave limit, and the measured pass (about 115 ms an agent, `decisions.md`)
  spaces the starts itself. *Closes with:* a measured load problem on a large fleet with real MCP servers.
- **What a mark cannot say.** `markLeft` reads the state the roster draws, so an agent idle but running a background
  subagent, shell, workflow or `/loop` is marked idle and its work is not picked up; an agent a usage limit or an
  unreachable API had stopped is idle too, so its owed `continue` is dropped at the quit; and a `⌃C` park still in
  flight when `⌃Q` lands is marked as the turn it was ending, so it is continued. *Closes with:* a mark that reads
  the daemon's own beliefs (`agent.limit`, `parking`, what is running), if a reopen of any of them is asked for.
- **Which agents take the slots under a cap is nearly arbitrary within a rank**: one quit books every record within
  milliseconds, so "oldest park first" is decided by the park goroutines' timing. The manager and the working agents
  do come before the idle.
- **The cap check is not atomic with the launch** (a wake is exempt from it, `admitLive`), so a spawn from another
  window during a reopen can overshoot by one; a reopen that fills `--max-agents` makes the same verb's `wake new`
  refuse, as any full fleet does.
- **A `continue` is held for the room's history ask, not a conversation's.** A window that asks for both
  (`wake attach` of a working agent) writes the two asks from concurrent commands, so on the wire the room's can go
  first, release the `continue` and let the resume line reach the pane before the conversation's own history is read;
  the pane then drops that history (`historyArrived`). The claude round trip makes it hundreds of milliseconds wide.
  `wake fork` of a working parent has the same shape: its `continue` follows the fork's spawn by the window's start-up
  time, over the transcript the fork reads. *Closes with:* writing the asks in one ordered command.
- **A reopen blocks the daemon's dispatch for its length** (a resume check, an exec and two status reports per agent);
  the opening verb shows a blank terminal until it ends, and `awaitFleet` has no deadline. Measured: 3.5 s at 30
  agents, 5.6 s at 50 (`decisions.md`, 2026-12-09). *Closes with:* running the pass off the dispatch goroutine and
  letting the room fill as agents arrive, which gives up "the first report lists the fleet".
- **A fleet parked by a daemon from before this build has no marks**, so it reopens empty as before, and `/resume all`
  brings it back. A downgrade drops the marks (the book's `left` key is unknown to the older build and ignored).
- **A daemon older than the verb** answers the `reopen` frame with `unknown frame kind` as a notice in the room, beside
  the stale-daemon line that names the cause (`cmd/wake/staledaemon.go`). Nothing filters it.

## FROM `fix/new-user-setup-gaps`, 2026-12-12 — what the sign-in pin left out

- **The auto-mode fallback is unobserved.** Claude Code's docs say a session that asks for `auto` where it is unavailable
  starts in Manual, with no warning they name and no way to detect it; `init.permissionMode` says `auto` for an unsupported
  model, a cloud provider and a fake key alike. So on such an account the status bar's `permissions: auto` may be wrong
  until a mode receipt corrects it, and each tool use arrives as a question card. *Closes with:* a recording on an account
  without auto mode (none was to hand), and then reading the fallback off whatever frame carries it.
- **A pin is lifted by the watch only for a login that names an account in Claude's config file.** An API key, a token, an
  `apiKeyHelper` or a provider switch set after the room opened lifts it by `/login` or an agent's turn, not by itself; the
  watch does not exist off darwin and linux either (`configwatch_other.go`). *Closes with:* reading settings and the
  environment, which a daemon cannot see change.
- **Whether a claude process that started signed out takes a login written afterwards is unobserved** (it needs a real
  login). If it does not, the first message after signing in fails "Not logged in" once more and the existing path (three
  failures park it, `/login` wakes it) recovers it. `live-testing.md` asks a person to try it.
- **The one-time terminal-setup notice is for Ghostty, Kitty and Alacritty only.** iTerm2, VS Code and WezTerm users have manual
  steps behind `wake setup-terminal` but are never told the verb exists, and Terminal.app has nothing to configure.
  *Closes with:* offering the verb where `Info.ManualSteps` is set.
- **No minimum claude version is stated anywhere**, and Wake's argv is verified against 2.1.356 (2.1.340 answered every probe here).
  A claude too old for a flag fails the spawn with its own stderr. *Closes with:* a floor found by running Wake's argv on older
  versions, then named in the README and refused at the door.
- **A key in cmux is unverified:** the docs never name Ghostty's `text:` action, so the Shift+Enter and Cmd+Left/Right binds
  are held by the bundled Ghostty parsing and listing them, not by a keypress (`live-testing.md`).
- **`install.sh` does not bound `claude auth status`.** A claude that hangs would hang the installer; claude answers in
  about 45 ms, and the shell has no `timeout` it can rely on across macOS and Linux.
- **The check runs in the window's environment and directory, not the daemon's.** Agents run in the environment of the
  terminal that started the fleet; a second window opened from a terminal without `ANTHROPIC_API_KEY`, `CLAUDE_CONFIG_DIR`
  or the cloud-provider variables gets `loggedIn:false` and pins the warning on a fleet that works, until an agent's turn goes
  through (an API-key user has no account in the config file for the watch). *Closes with:* asking the daemon, which would
  take a frame, or reading what the fleet's agents were started with.
- **A same-account login may not lift the pin by the watch.** If claude skips a save that changes nothing, signing in again
  as the account the config already names after the credentials went missing rewrites no byte of the file, and the watch
  never fires; `/login` or an agent's turn lifts it. Unobserved (`live-testing.md` asks a person).
- **The watch is let go when the waiter next looks.** A proof that comes while the waiter is inside `claude auth status`
  releases the watch when that call returns, at most about 32 s. Quitting while the pin stands never stops it; the process
  exits.

## FROM `fix/fresh-fleet-can-spawn`, 2026-12-15 — what the spawn directory note left out

- **With agents running, `list_agents` and `roll_up` still show no full path** (`list_agents` none, `roll_up` a basename). A
  manager learns the accepted directories from an empty fleet's answer, a refusal, or `agent_status` for one live agent.
  *Closes with:* a directories line or a `Dir` column, with `rollUpMaxBytes`' arithmetic redone for 50 sessions of 200-byte paths.
- **Only the first 8 directories are named** (`spawnDirsShown`, the live manager's own first, then sorted); the rest are counted
  and accepted, and no tool lists them. **A path past `dirBytes` (200) is cut in the list**, and a cut or contained form (a control
  character is a space) is not one the tool accepts. A name holding `, ` or a space is ambiguous in the list.
- **Matching a path stats it, and a fleet directory, with no timeout.** `fleetOccupies` does `os.Stat` on the requested path
  and, if that exists, on the fleet's directories until one matches; `mcp.Serve` answers one call at a time and the package keeps
  no clock, so a directory on a hung network mount stalls every manager tool until the kernel returns. Rare, and the daemon
  touches a session's `Dir` too. *Closes with:* a bounded stat (a goroutine and a deadline, which `TestNothingInThisPackageKeepsTime`
  would need told).
- **A path that does not exist is compared as written** (`/repo/api/` is refused for a missing `/repo/api`); an existing one is
  matched by which directory it names, so slashes, dots and symlinks are fine.
- **`directory` is required.** If a manager on a small model still fails "start an agent called test" in a fresh fleet within
  two tool calls with the note in place, default it to the manager's own start directory (same reach, one call fewer).

## FROM `test/daemon-reclaim-waits-on-the-write`, 2026-12-15 — what the held signal left out

- **`writeReportedAgentIsLaterOSReclaimed` (`lifetime_test.go`, behind two tests) still races its own 1 s `silenceLimit`.** The
  write must be applied within that limit of "held", or the watchdog reclaims first. Forced by delaying the test's send 1.5 s
  (a throwaway `time.Sleep` in the harness's `send`): the test fails differently from the flake this branch fixed ("never
  reached state silent", with an `unknown session` error frame, the rows `silent` then `ended` both at quiet 1316 ms). Only the
  test goroutine being late triggers it; a stalled daemon most likely applies the pending send before the probe's `ps` can
  finish, which no test here checks. Widening the limit is capped by core's `waitDelay` (2 s after the leader is reaped, a
  `const` the tests cannot move), past which the wedge self-detect ends the agent instead. *Closes with:* a test-visible
  `waitDelay`, or keeping the probe off until the write was reported.
- **That test is blind to both mutations its header names.** With `quietAndDue` excluding `a.unreachable != nil`, or with
  `lostProcess` returning when the write already reported the agent, it still PASSES (2/2 each, 3.06 s against 2.41 s
  unmutated). A direct-path agent whose leader is reaped while a grandchild holds stdout is ended by core's `awaitExit` one
  `waitDelay` later whatever the watchdog does, inside the test's 4 s `waitForExitWithin`. The mutated run ends with no
  `ended:` log line (a clean wedge ending); the unmutated one logs `stopped reading stdout` (the reclaim's cancel).
  `TestAnAgentThatDiesAfterItsLastTurnIsNotReportedIdleForever` and `TestASupervisedAgentThatGoesSilentIsReclaimed` assert
  that text on the ended row's `Error`, and this test does not. *Closes with:* polling the ended row and requiring `stopped
  reading stdout`, then mutating again. `TestLastDetachedSilentAgentIsReclaimedRetiredAndEndsTheDaemon` waits 3 s, past the
  2 s `waitDelay`, so it is probably blind to its own header's mutation too; it was not mutated here.

## FROM `fix/rewind-restore-redraws`, 2026-12-16 — what the rewind receipt's hold left out

- **The hold is verified on darwin only.** Linux's `WatchConfig` subscribes `IN_CLOSE_WRITE | IN_MOVED_TO | IN_CREATE`, built for a
  config file claude replaces by rename; an append to a transcript fires only if claude's writer closes its fd after each
  flush (open, append, close is what a `lsof` on a running claude showed, which is not proof). If it holds the fd open, every
  rewind's receipt is held the whole 2 s bound and then goes out correctly, with no log line, since the last look finds the
  marker. *Closes with:* a rewind timed on Linux, or `IN_MODIFY` for this watch.
- **The marker's lag is measured, not promised**: about 100 ms on 2.1.288, .310, .335 and .347. A claude that writes it later
  costs each rewind the 2 s bound and one log line (`rewindMarkerWait`, twenty `claudeFlush`es). *Closes with:* the first
  such log line.
- **A marker line over `transcriptScanBytes` (1 MiB) is invisible** to the hold, which waits out the bound, and to the walk
  (`readTranscriptLine`). The marker carries the newest prompt's text whole (`lastPrompt`), so a pasted prompt past 1 MiB
  would do it. *Closes with:* a recording of such a rewind.
- **Two rewinds in flight at once keep one mark** (`agent.rewindMark`): the second receipt goes out unheld. Keying it by
  request id needs `Session.Rewind` to take its id the way `RewindFiles` does. *Closes with:* a report of two windows
  rewinding within a flush.
- **While a receipt is held, that agent's later events wait behind it** in its event buffer (256); a rewound agent with a
  chatty background task could back claude's stdout up for the bound. An agent quit or parked then retires up to the bound
  late (`quitGrace` is 30 s).
- **`startsFrom` takes the newest post-marker child of a hop**, so a non-message sibling written after the replacement
  would win and drop it. No recording shows claude writing one.

## FROM `fix/taken-back-message-still-runs`, 2026-12-16 — what the group chats' take-back left out

- **A broadcast claude read at some agents and gave back at others returns whole.** `@all stop` taken back, with sydney already
  past it, comes back as `@all stop`, so sending it again reaches sydney twice. The notice (`too late: sydney had already read it`)
  names who; the box does not drop her. *Closes with:* returning `@name` for the agents that gave it back, which the routing
  would have to re-derive from the fleet now rather than when it was typed.
- **`⌃]` with an empty box in a group chat takes back the whole queue of each agent holding one of its lines**, a line typed in that
  agent's conversation too (a `now` behind a queued line ends the turn), and resends it as one message under a fresh uuid, so a later
  restore of main chat does not draw it as a room send (the 2026-10-02 entry above says the same of a draft's). Accepted.
- **A chat closed before claude answers puts its words in a notice, not a box** (`takenBackChatClosed`, every line, one per row of the
  notice); main chat cannot be closed, a team chat can.
- **A line typed with an image returns with the chip at the end of its words**, as a conversation's take-back already does.

## FROM `fix/rewind-twice-in-a-row`, 2026-12-16 — what the rewind tip left out

- **The tip is an enumeration of the turns claude counts** (a prompt, a turn it started, a local command, a message it took up
  mid-turn). Claude accepts any tip at or after its newest counted turn (the review: the final assistant, a `system` record,
  the file's last uuid), so the newest user, assistant or system record on the active branch would be a tip that needs no
  list. Not adopted: it changes `RewindLastSeen` for every conversation. *Closes with:* the first refusal of a kind the
  list misses.
- **Unprobed:** a real `SubagentHandback` or cross-session message in the tip's place (both are isMeta, and a trailing isMeta
  record did not count); `/compact`'s summary, after which the review's scripted run offered two picker targets, not inspected.
- **The picker's tip is a snapshot from the moment it opens.** A Wake probe or a `/rename` sync landing before ↵ is refused as
  an "unseen later turn", correctly; reopening the picker works.
- **Main chat keeps a rewound turn's lines until it is reopened**, for a rewind to any prompt, the first included: `noteRewind`
  re-reads the one conversation and a room restore (a reopen) is what drops them (checked with a first-prompt rewind and one to a
  later prompt: both leave the line). *Closes with:* the owner asking for the live room to follow a rewind.

## FROM `fix/linux-wsl-phase-a`, 2026-12-16 — what the Linux clipboard tool left out

- **A stale `DISPLAY` or `WAYLAND_DISPLAY` makes every copy's notice read `copied N chars (system clipboard unavailable: exit status 1)`**:
  a tmux pane that outlived an `ssh -X`, say. OSC 52 and tmux's buffer still worked, so the copy happened, but the notice names no reason
  (`run` discards the tool's stderr). *Closes with:* the reason read back safely (a file, or `cmd.WaitDelay`: a pipe hangs on the forked
  `xclip`/`wl-copy` child) and the next installed tool tried when the first fails; only the first installed tool is tried today.
- **An X server that does not answer holds a copy for up to `copyTimeout` (2 s)**, and its OSC 52 with it, since `nativeOrder` runs
  the tool before the sequence is written. Same fix.
- **WSL2 without WSLg copies by OSC 52 alone**; `clip.exe` needs a UTF-16 hand-off checked on Windows (`decisions.md`, 2026-12-16).
- **The Linux-only tests run only on Linux**: the `linux` row of `kernelMaxSocketPath`, the feed and no-tool clipboard tests' Linux branches,
  and the lease check against Go's cgroup descriptor. `make ci` on a Mac never runs them; a plain-lane run in a Linux container does
  (the audit's recipe). Nothing runs the suite on Linux automatically.

## FROM `perf/daemon-report-costs`, 2026-12-17 — what the daemon report costs left out

- **A live row still carries its whole command list in every report** (36 x 6.7 KB; a parked or ended row no longer does). Send on
  change needs no wire change (`Commands` is `omitempty`, and `withCommands` folds an empty list as no news): the daemon keeps,
  per client, the hash of the list it last sent each session and clears it whenever it drops a frame for that client
  (`client.go`'s gap). *Closes with:* a gap-recovery test and the report rate worth it; a report goes out about twice a turn
  per agent (`TestAuditStatusPushRate`, a floor).
- **A transient I/O error in a `transcriptPath` lookup on a settled tree** can record a false miss in `transcriptIndex` that stands
  until any project directory changes (permissions changing are covered: the directory's mode is in the stamp). `transcriptPath`
  folds every error into "absent". *Closes with:* a lookup that says whether it scanned every directory cleanly.
- **`transcriptIndex`'s clock-step guard has no test** (`!settled ||` in `observe`): `time.Now` is not injectable, and the `>=`
  boundary of the settle window is equivalent in practice.

## FROM `fix/window-memory-bounds`, 2026-12-16 — what the window's memory bound left out

- ~~**A closed conversation is still kept, and still fed** (audit M3).~~ **CLOSED 2026-12-17 (`feat/closed-conversation-reloads`):** the
  owner picked M3b's stronger form, "drop + bookmark + load older" (`decisions.md`, 2026-12-17): `⌃W` and another conversation taking the pane
  let it go, nothing folds into it while it is shut, and `/status` now counts only the conversations a pane holds. M3a is moot.
- **No byte budget, only a count** (audit M4). `dmRetentionEvents` and `subRetentionEvents` count events, so a conversation or a
  dispatch of 16 KB tool results weighs about six times a prose one at the same count. *Closes with:* the counters showing what a
  real window holds.
- **The transcript lines of a dispatch a pane is drawing** are laid out from every frame it has taken since it opened and are
  not trimmed while it is on screen (`retained` trims only the events then, as before); a pane left on a dispatch for days grows by
  its lines until the next re-wrap. Not measured.
- **A pane opened on a dispatch past `cleanupPeriodDays`** (30 by default) that the bound let go of has no file to read and shows
  what the window still holds, not the whole. The same holds for a dispatch no client watched and no daemon tail still covers.
- **A running dispatch under a session over its budget** keeps its own newest `subRetentionEvents` and nothing is let go of for it:
  a session with many dispatches running at once holds that many times the budget. Bounded by what is running; not measured.
- **A dispatch's trim can split a call from its result**: it cuts at a count, with no `cutFrom`'s care for tool runs, so a kept
  result can draw as a stray result at the top of the pane (its call's id stays held with it; cosmetic).
- **A dispatch an operator saw whole can later reopen with the newest 400 events** (Ruling 3's caveat), once the conversation is
  over budget and the dispatch is no longer the one drawn. *Closes with:* the owner wanting a pane's last-viewed dispatch kept.
- **`Tasks` rows are kept for every finished dispatch** (`Tasks.Rows`), a few strings each: unbounded in a session that
  dispatches for months, and no longer holding any frames.

## FROM `feat/closed-conversation-reloads`, 2026-12-17 — what a closed conversation's reload left out

A conversation is let go on `⌃W` and when another takes its pane, read back off disk on reopen, and scrollback pages back to the
transcript's start (`decisions.md`, 2026-12-17). Left out on purpose:

- **There is no forward paging.** A reader who goes down through a deep window gets to its bottom row, which is a labelled jump to the
  newest page (`… newer messages not loaded`), not the next page after the one they were on. *What would reopen it:* a `FrameHistory` that
  asks for the page after a record (the daemon's half is a forward scan with the same bounds; the window's half is the mirror of
  `withOlder`, evicting the oldest end) - and what to do with live events at the join, which the jump avoids by reading the newest
  page from disk.
- **A page costs two passes over the file.** `liveHistory` reads the tree (every line's node) and then the live lines; a page before a
  cursor stops decoding at the cursor, but the first pass is the whole file. A scroll to the top of a 60 MB transcript is two reads of
  it, user-initiated and one at a time per pane, so it was left unmeasured here. *What would reopen it:* a 2 s reading of a very long
  transcript on a slow disk; the fix is byte offsets for the walk's lines (the first pass already visits each).
- **A place further back than the window holds ends the search and lands on the newest line**, with a notice. A seek that read up to
  `dmRetentionEvents` and did not find it asks for nothing more; the reader scrolls up (each page is then an ordinary one).
- **A bookmark is not written.** A window that exits loses where each conversation was; a reopened fleet opens as it left (`decisions.md`,
  2026-12-09) with no conversation held, so there is nothing to put back. `parked.json` holds none and Wake still owns almost no state.
- **A following reader who is away more than a page of events gets neither the rule nor a notice.** The newest record they read is not in the
  first page, so there is nothing to draw the rule above; the reader lands on the newest line. *What would reopen it:* a rule drawn above
  the oldest event of the first page, which says only "more than this arrived".
- **A tool run that merges across a page's seam moves the reader one block down.** The run's first event is no longer a block start, so the
  reader's place resolves to the next block (`lineOf`); cosmetic, and only for a run that straddles the page.
- **A cursor that is on no disk pages to nothing.** A live-only record (an API-error line) as the oldest held with an id ends paging; its node
  matches by uuid in practice, so the exposure is small (`liveHistory`'s "the file never reaches it").
- **The drop is the window's.** A second window on the same fleet holds its own conversations; nothing is shared or told.
- **A live record's uuid is read off the frame and only checked against recorded pairs** (`rewind-conversation.jsonl` to `rewind-tree.jsonl`,
  every uuid matching). The corpus holds no frame with more than one content block, and no live run checked a parallel tool call's results
  (several events under one uuid). The pages are written to tolerate it (a record is never split) but nothing here proves claude writes
  one record per block for those. *What would reopen it:* a live run of a turn with two tool calls in one message, compared with its
  transcript.
- **`DM.calls`, `outcomes` and `opened` are not trimmed for the events a window lets go of at its newest end** (a detached window); a
  detached window is reset by a scroll down, a click or a `/clear`, and PR #296's tool-state rebuild covers the retention's end only.

## FROM `fix/env-api-key-is-visible`, 2026-12-18 — what the environment-key fix left out

- **With `--no-api-key` and no claude.ai login, `/status` says `claude.ai login` when there is no credential at all.** The room asks
  `claude auth status` in the window's environment (`internal/ui/signin.go`), which still holds the key the switch keeps from the
  agents, so claude answers "signed in": nothing is pinned, the `Login` row names a login that is not there, and the failed turn
  offers `/reauth` where `/login` is the step (the agent's own `Not logged in` still shows). A user who is signed in sees none of
  it, and the flag is meant for them. *Proposed fix, a follow-up:* have the sign-in check read the agents' environment rather than
  the window's, that is without `core.EnvCredentials` when the report says `NoAPIKey`, which needs that report before the check.
- **`wake status` and the usage text join the two variables with "or"** (`ignore ANTHROPIC_API_KEY or ANTHROPIC_AUTH_TOKEN`), since
  they use the flag list's helper. *Closes with:* an "and" join.
- **A login the environment does not name is not covered.** A stale `CLAUDE_CODE_OAUTH_TOKEN` takes the 401 path as before, and an
  `apiKeyHelper` is reported as another source, neither told as an environment credential.

## FROM `fix/qa-0121-tooling`, 2026-12-20 — what the QA tooling fixes left out

- **`qa-term.py`'s `send` discards the driver's `{"ok": false}` reply.** A write to the pty that fails answers `ok: false` with the error,
  and `key NAME esc esc enter` would exit 0 having delivered part of it. Nothing here can make that path answer: on macOS a write to the
  master of a pty whose client has exited succeeds, so a test for the fix could not go red. *Closes with:* `send` exiting on `ok: false`,
  once a platform or a failure that returns it can be reproduced.

- **`TestACardKeepsItsWallsOnARealScreen`'s preview-panel subtest is load-sensitive** (`cmd/wake/cardwallscreen_unix_test.go`): its
  20 s `await` of the question's first option timed out once in `make cover`, at a load of 22 to 43 with four packages running together
  (2026-12-24, the gate of #329), with the card half-drawn on the screen dump. It passed in the same run's `-race` lane and 3 of 3
  isolated on that tree; nothing in that branch touches cards. *Closes with:* hardening the wait, as the other pty waits were
  (`decisions.md`, the load-flake rounds).
- **A group an agent starts just before its ending is still missed by every hard ending but the grace's** (BUG-123 freezes the group at the grace's end only): `agent.kill` (`rpc.FrameKill`, which nothing sends today), the watchdog's `lostProcess` and an agent that ended on its own take no listing between the last note and the group's end, so a group started in that gap is nobody's child afterwards. And the freeze cannot stop a child forked a few microseconds before it that has not yet called `setpgid`: still in the agent's group at the listing, it dies with it, but one that leaves in that gap is missed; and a leader that exits in the microseconds between `FreezeGroup`'s check of it and its SIGSTOP leaves a stopped group nothing would thaw if the daemon also died within the listing's 2 s bound. *Closes with:* a task event for every shell claude starts (a Bash `&` and a hook send none today), or the same freeze on the other endings once one of them has a producer.
- **⌥↑ and ⌥↓ still move the cursor of every menu that is not a picker** (BUG-114 handed them back for `pickerKey`'s menus only): the rewind picker, `/prs`, `/usage` and the filter boxes (`/jump`, `/search`, `/resume`, `/model`, `/effort`) read `m.Type` alone, so a hand meaning prompt history moves them. The filter boxes own every key by ruling (a typo's repair must not move the keys), and the read-only views close on any other key, so which of them should give ⌥↑↓ back and close is a pick, not a defect. *Closes with:* the pick, then the same `altArrowHandsBack` call over those menus.
- **A `/model` switch to a model whose reply names no effort leaves the previous model's confirmed level** (`confirmModelLocked` keeps the level
  "as it was" for a reply with no `(effort: …)` clause, `bare-model-no-effort.jsonl`). The `/effort auto` case is fixed (`noteEffort` drops the
  confirmation); a model that supports no effort does the same quiet thing, and the `/model` menu makes switching to one easy. Found by the review of
  the `/model` and `/effort` menus (2026-12-24); no recording shows which models answer without a clause besides the account's default.
  *Closes with:* a recording of a switch to such a model, then clearing the confirmed level on a clause-less reply that follows a `/model <id>` send.

## FROM `fix/pr-repo-kept`, 2026-12-23 — what keeping a PR's repository left out

- **A fork's session owns none of the upstream's PRs.** `own` is the `origin` remote only. A contributor whose origin is their fork and who
  opens a PR to the upstream sees it drawn as `widgets#412`, the upstream's name, not `#412`. *Closes with:* reading the `upstream` remote
  too, if anyone works that way here.
- **A remote git rewrites is not read as rewritten.** `url.<base>.insteadOf` (`gh:acme/widgets`), `include` and `includeIf`, `config.worktree`
  and the global config are not followed: the answer is "no own" and a PR is drawn by its repository, which is the safe side. The ssh
  aliases read are `github.com-<alias>` and `ssh.github.com`; any other alias of the host names none.
- **A GitHub Enterprise host is not read**, in the remote or in an address: `prURL` has only ever matched `github.com`, and that includes the
  data-residency hosts (`*.ghe.com`).
- **The own repository is read when the session's directory changes, not when its remote changes under it.** A `git remote set-url` in a
  session's own repository is seen the next time the session's directory changes.
- **Two other repositories with the same short name and number draw alike**: `a/widgets#7` and `b/widgets#7` are both `widgets#7`. *Closes with:*
  the owner in the label when two on one bar share a name.
- **A hung mount under a session's directory stalls the read.** A regular-file check keeps a FIFO out, but `os.Stat` of a path on an
  unresponsive network mount blocks, and `Origin` runs under the agent's lock. *Closes with:* resolving the origin outside `observe`.
- **A GitHub username can carry more than the characters read** (an Enterprise Managed User's `handle_SHORTCODE` is read; anything else
  outside `[A-Za-z0-9_-]` is not): a PR in such an owner is not scraped at all.
- **Create versus view is still not told.** A PR in the session's own repository that it only read is drawn as `#412`, as one it created.

## FROM `feat/sidebar-ask-lines`, 2026-12-23 — what the sidebar's status rows left out

- **`↗ PR #N` is the turn's own-repository PR, not necessarily one the turn opened.** The scrape cannot tell `gh pr create` from `gh pr view`
  or a file that names a PR (`daemon/prs.go`), so a turn that only read an own-repository PR shows it. *Closes with:* the daemon marking an
  address printed by a `gh pr create` result, which needs the call correlated to its result.
- **A PR printed in a turn this window did not watch start is never named**: one found at attach, or in a turn already running when this
  window attached, has no stamp to match (`prSet.arrived` is zero). A window that opens after the turn ended shows no row for it either.
  A manager-spawned agent's first turn is one: no window watched its start, so a PR it opens there shows no row. *Closes with:* the daemon
  naming a turn's PRs on the report, not the window inferring them.
- **A report that stops listing a PR makes it forget its stamp**: the 50-PR cap, or a woken agent whose daemon-side list starts empty,
  replaces the window's set. A later turn that prints that PR again names it, which is the create-versus-view gap above and no new one.
- **A turn that opens on a blocked report can miss a PR that report names**: `openBlockedTurns` opens the clock after the fold that stamps,
  so the stamp is the turn before's and never matches. The row is missing, never wrong.
- **A multi-question ask stays on its first question in the sidebar** while the pane's wizard is on the second or third; the row reads
  `Card.firstQuestion`. A first-unanswered lookup would read `Card.Choice` and `Typed` on every frame for every blocked row.
- **A blocked agent whose report names no tool draws no `?` row, whatever its card says.** `rowsFor` cannot read a card, so a row that
  only a card could make would be counted wrong. Claude emits the tool call before it asks, so this needs an ask whose tool the fold
  never saw; none has been seen. *Closes with:* the cards in `rosterWindow`'s height count, if one is.

## FROM `feat/workflow-relaunch-key`, 2026-12-22 — what the workflow relaunch key left out

- **A run from before a `/clear` offers no `p`.** Claude resumes a run only in the session that made it, and a `/clear` starts a new session id; the
  record stays under the old conversation's directory, which `WorkflowRuns` does not read for the new one (inferred, not probed). *Closes with:* a probe
  of a relaunch across a `/clear`, then reading the earlier conversations' records or saying why `p` is missing.
- **Closing the view mid-relaunch forgets that the run was asked for.** The memory that withholds `p` while a relaunch runs is the view's own
  (`workflowState.relaunched`), so a view opened again before the relaunch ends offers `p` on the stopped row once more (the record on disk still
  names it); a second ↵ then costs the agent a turn in which claude, which will not resume a run whose agents have not exited, says so. *Closes with:*
  the memory moved to the App, if anyone is seen to do it.
- **A record not yet on disk when the ending lands leaves no `p` until the next ending or a reopen.** Claude wrote it in the same millisecond as the
  ending frames in both recordings, and the ask goes over a socket and a disk read, so none was seen to miss; the ask is one per drain, and a stop sends
  two ending frames. *Closes with:* an ask on `p` pressed with no run id, if a miss is ever seen.
- **`p` can be silently absent.** An older daemon sends no `run`, and a run id outside `wf_` and letters, digits and dashes (a future claude's) is read
  as none; neither says so. *Closes with:* a notice naming the cause on a stopped run with no id, if either is ever met.
- **The message says "the same script" and leans on the agent still holding it.** After a `/compact`, or in a long conversation, claude may no longer
  have the script from its earlier `Workflow` call; the record's `scriptPath` could be named instead, but it is a path off disk that would need its own
  fence, and the recording was made in a fresh context. *Closes with:* a probe of a relaunch after a `/compact`.
- **Only a stopped run was recorded live.** A failed one is relaunched by the same message on claude's documented route (stopped, paused or failed
  runs resume alike) and `p` is offered for it; no recording shows it. *Closes with:* a failed workflow's relaunch in the next live QA.

## FROM `feat/prs-menu`, 2026-12-24 — what `/prs` left out

- **A PR the agent only read is listed until `d` hides it, in each window, every time.** The dismissal is window memory (the owner's
  ruling); nothing remembers it across a restart. *Closes with:* the daemon marking an address printed by a `gh pr create` result.
- **gh is the daemon's `PATH`'s.** A fleet started before `gh` was installed, or from a terminal whose `PATH` lacked it, never finds it;
  the menu says to `⌃Q` and start a new `wake`. *Closes with:* the window sending its own `PATH` with the ask, which hands whoever
  can write a frame to the socket the choice of which `gh` runs, so it is not done.
- **A fork's upstream is not asked about.** A PR in the upstream repository of a fork clone is `Own`-less and listed, but the sidebar
  asks only own-repository PRs at a turn end; `/prs` asks it.
- **The sidebar's word is the last answer, however old.** A PR merged on GitHub reads `review` until a `/prs` or `r`; this is the
  owner's ruling (nothing polls) and the help line says so.
- **A window whose queue overflowed can miss an answer** (`client.enqueue` drops a frame it cannot hold): the row then reads
  "not asked" once the ask ends, and `r` asks again.
- **Two repositories with one short name draw alike in `/prs`** (`a/site#2`, `b/site#2` are both `site#2`), as in the status bar.
- **A hundred and one PRs are listed and a hundred asked**; the rest say "not asked".
- **`o` runs the window's opener, not the daemon's**: a window over ssh opens a browser on the remote machine, if it has one.
- **A `closed` PR that is reopened stays `closed`** until the daemon restarts, `r` included: closed is final by the owner's ruling
  (`decisions.md` 2026-12-24, 3). *Closes with:* asking a closed PR again on `r` alone.
- **A window newer than its daemon's build sends a frame the daemon does not know**, which answers with an error frame, and the menu
  sits at "asking GitHub…" until it is closed. The stale-daemon notice (`staledaemon.go`) says when the builds differ.
- **A PR printed in an interrupted turn is asked about at the next turn end that ends**, not at the interrupt: only a result frame
  ends a turn.

## FROM `feat/catch-up-main-chat`, 2026-12-24 — what the catch-up build left out

- **No automatic offer without focus reports.** A terminal that sends none (DECSET 1004) gets the pointer row, the rule and `/away`, never the picker on its own. A
  fallback keyed on "the first key after three idle minutes" was refused: it would swallow that key.
- **The pointer row is not clickable.** `/since` is the way; a click on the banner at the bottom is.
- **Unread stepping (mockup C)** is dropped, not deferred: see `decisions.md` (2026-12-24).
- **A rule in a conversation after a long idle** is still only the conversation's own (a pane leaving the screen). Main chat's idle/blur rule is not drawn there.
- **`/sent` in a conversation steps only through the events the window holds**; a paged-out first message is not "the first you sent". Loading older pages to find it was left out.
- **The away picker's rows are the first line of each agent's newest message.** A prose "needs your eyes" is not classified, and a PR the agent opened is named only where it says so.

## FROM `chore/bump-version-0.1.23`, 2026-12-25 — what v0.1.23's QA left out

- **`scripts/qa-term.py` has no named `Home` or `End` key.** Its `KEYS` table stops at the arrows, `pgup`/`pgdn` and the `ctrl-` letters, so a run that presses either sends the raw escape sequence. The catch-up keys (`Home` the last message you sent, `End` the newest line) are on the human-only list for it.
- **A pull request `gh` could not read still loses its last answer in `/prs`.** A signed-out or missing `gh` now replays what the daemon held of each pull request, marked stale (BUG-111); a `gh` that is up but fails on one pull request (`could not read it: …`) still draws that failure and not the answer the book holds. The daemon's book is memory, so a restarted fleet has nothing to replay. *Closes with:* the same replay for a per-pull-request failure, if one is wanted.

## FROM `fix/show-every-queued-message`, 2026-12-27 — what listing every queued message left out

- **A menu pick to a working agent is not queued, so it is not pinned or held.** `/model` and `/effort` picked from the menu write
  `sendFrames(p.Targets, text, nil)` straight to the daemon (`confirmPicker`, `picker.go`): no stamped message uuid, no `queuedMsg`, no
  lifecycle to follow. Neither a conversation's pin nor a chat's can list it, and main chat draws its line at once, once, through
  `echoInRooms` (`TestAMenuPickToAWorkingAgentIsDrawnOnceAtOnceWithNoPinRow`), as the typed `@who /model opus` does not (that goes through
  `roomSends`, is queued and is held in the pin until claude reads it). Making a pick queue like the typed form means giving it a stamped
  message and `toBusy` (so `started` moves it), and re-checking the `/model` probe's confirmation that follows a pick - a change of its own,
  not filed as a ticket.
- **A failed send write leaves a chat's line in its pin** with the write's own notice (`send.go`'s `errMsg{Unsent}` is handled only for a
  recall's frames, `unrecalled`), as a conversation's pin always did; a reattach, a lost frame, the agent ending or a take-back lets it go.
- **A line typed in a team chat is taken back only from that chat** (`queuedMsg.pane`, unchanged): once the chat closes its held line is
  drawn in the chats that remain (`withoutChat`) and cannot be pulled back to a box.
- **A pane under 11 rows draws no pin** (`queuedPinMinPane`): a short split pane shows no queue at all, only the agent's working line.

## FROM `feat/ping-when-away`, 2026-12-27 — what `/ping` left out

- **A ping does not ring a window that is only idle.** It is gated on `windowBlurred`, the terminal's own focus report (the 2026-11-18 ruling), so a terminal that never reports focus (Terminal.app, tmux without `focus-events`) is pinged only by `/ping @who`. #328's `presence.left` also counts a window with no key or click for `awayAfter` (3 minutes) as away; reading it in `pinged`'s gate (`App.pinged`, `internal/ui/ping.go`) beside `windowBlurred` would reach those terminals, at the cost of ringing a window someone is reading slowly. Not built when `/ping` shipped (wake-orch, 2026-12-27); `decisions.md` (2026-12-23) says why ping and presence read the same `BlurMsg`/`FocusMsg` and handle nothing twice. *Closes with:* the gate change and a test that an idle window rings and a window with the keyboard does not.

## FROM `fix/main-chat-sender-and-thread`, 2026-12-28 — what BUG-91 left out

- **A manager's team send is N lines in main chat, each with the whole text** (a long one folds at three rows). One line `↪ manager → kit, lee`
  would need the send's bytes shared across the members, which means `mcp.Fleet.Send` taking the targets together. *Closes with:* that
  interface change and a restore that groups by the send bytes, as a room send's does.
- **Sends the manager made before the mark restore as `sender unknown`, not as the manager's**, and nothing can recover which they were.
- **A restored broadcast leaves out an agent whose history read was dropped whole** (it spoke since the ask) from its own thread, since
  the line is addressed to the transcripts that came back. Live lines are unaffected. *Closes with:* a cutoff-aware merge, or stamping the
  recipients in the uuid, which has no room for them.
- **A manager's message does not badge the receiving agent as unread** (`countsAsUnread` reads the turn's own kind, a user turn), where another
  agent's peer message to it does. Left: the line is in main chat, and the receiver has said nothing new.
- **A message claude took up mid-turn opens the turn it joined, for the operator's own room sends.** BUG-91's manager sends start none; the same
  one-line guard (`!l.ev.Absorbed` in `collapseBroadcasts`) would make an absorbed room send keep the private DM turn it landed in private. Left:
  it predates this change and is the operator's own send.
- **A `⌃]` that joins two room sends, or a room send and the conversation's own words, resends them unmarked** (`sameRoomSend`), so a restore of a
  multi-agent one reads `sender unknown`; the room's own words stay out of main chat's "yours" unless one send is all that came back.

## FROM `fix/room-restore-ids`, 2026-12-29 — what BUG-99 to BUG-102 left out

- **A refused send is told live only.** A restore draws no agent's `SendMessage` at all (it is the call that main chat draws, and a transcript's call is not read back
  into it), so a reopened main chat shows neither the send nor its refusal. *Closes with:* restoring a send from the call and its result together.
- **A restored peer line's sender is whoever holds the from-name now.** Claude Code's from-name is a name; one reissued since the message was sent names its new
  holder in that agent's thread, as a live line does. Nothing on disk can say which session held a name then.
- **Untested hypothesis, from BUG-118: claude may count a task notification, an isMeta wakeup, a subagent's hand-back or a peer's message as a turn for the rewind tip.** The restore now ends a
  broadcast's turn at each (`core.Event.Uncounted`), but `promptTarget` reads `CountedStart` and leaves the tip behind the last prompt, as before: no recording shows claude counts
  them, and declaring an uncounted record is untried. BUG-81's probe found claude counts a command's invocation record and a message taken up mid-turn and not the command's isMeta
  caveat, so a non-meta task notification is the likelier to count. If it does, a rewind behind one is refused as `unseen later turn` today. *Would be proved by:* a rewind from a session
  whose newest record is each, declaring the prompt before it and then the record itself, which needs a real claude (a hand-written transcript `--resume`d, no model turn). *Then:* drop
  `Uncounted` from the marker that proves counted (`notificationStart`, `claudesTurn`'s `m.Meta`), and move each pin in `daemon/rewindselfstarted_test.go`.
- **Two other isMeta records start turns and still decode to nothing** (BUG-118). A `[Cross-session idle notice]` (a peer finished a turn you asked to hear about; 2 on this machine in 14 days)
  and an `origin.kind:"auto-continuation"` record (claude resuming after a usage limit, "Your response above was cut off mid-stream"; 1) are isMeta user records `injected-meta.jsonl` holds,
  dropped by the decoder, so a turn they start leaves a broadcast's open. The idle notice starts an unrelated turn and wants a marker like the hand-back's. The continuation resumes the
  broadcast's own work, so leaving it public is arguably right (a guess). *Closes with:* a start for the idle notice once it is common; a ruling on the continuation.
- **A restored turn's silence is read off the room's lines, which hold only non-blank assistant text** (BUG-118's `spoke`). A broadcast answered by tool calls alone, then a peer's message that found the agent idle,
  leaves that peer turn's answer public; and a fork's copied assistant record sets nothing, so a fork's own peer message straight after its copied prefix does not close the turn. Neither was seen (no peer record on this
  machine follows tool-only output), and both are as before BUG-118. *Closes with:* carrying a turn-end mark on the decoded events, the airlock's own word on where a turn ended.
- **The history ring and `Room.raw` count the new markers** (BUG-118). Each self-started turn's marker takes a slot in the daemon's 400-event history ring and the room's 1,600, so a restore reaches back
  less far for an agent with many notifications (one broadcast and 250 notification-and-answer pairs no longer fits the ring). *Closes with:* leaving a marker out of the ring's count, as an event that draws
  nothing; not needed until a fleet shows it.
- **Untested hypothesis: a peer's message may be a turn the rewind tip should count.** Another agent's `SendMessage` reaches a session as a user record on disk, and
  `promptTarget` neither offers it as a target nor returns its uuid as the tip (it decodes to a `KindCrossSession`, no text, not absorbed), where a manager's message
  is now counted (BUG-99). If claude counts a peer's message as its newest turn, a rewind declared behind one would be refused as `unseen later turn`. Not observed.
  *Would be proved by:* a recording of a rewind sent from a session whose newest record is a peer's message, answered `unseen_later_turn` or not.
  The same probe answers BUG-118's bullet above, which names a task notification, an isMeta wakeup and a hand-back too.
- ~~**A window attached after a wake that re-keyed a parent draws no `forked from` for its forks.** The daemon keeps the fork's `ParentID` as the id it was cut from, the
  report no longer lists that id, and `App.movedTo` is filled only by a window that saw the row replaced.~~ **DONE by BUG-119 (2026-12-29):** the daemon reports the parent's
  current conversation as the fork's `ParentID` (`forkparent.go`), and `parentName` no longer reads `App.movedTo`.
- **`forkCopies` reads `by.ParentID` as the line was drawn**, so a fork's line made before its parent's wake re-keyed the parent's room lines to its conversation still carries the old
  id, which no longer names a holder there (a line made after carries the conversation, BUG-119). Not reached: the daemon already leaves a live fork's inherited records out of its room history (`inheritedBy`), which the UI's fallback only backs up.
- **A refusal can be told for a delivered send whose recipient has a `"` or a `\` in its name.** `delivered` (the conversation's rule, shared) finds `→ <to> (` in the result's raw
  JSON, where those characters are escaped, so a delivered receipt is not recognised; the conversation shows one extra receipt, main chat says `not delivered`. Agent names rarely
  hold either. *Closes with:* reading the receipt's `success` and `message` fields, not its text.
- **A manager's message does not badge the receiving agent as unread, and its `/search` hit names the receiver.** `countsAsUnread` reads the turn's kind (a user turn), so the sidebar's
  count disagrees with main chat's peer line; a hit has only the session that holds the message, so its row reads as the receiver's with no mark. *Closes with:* the kind read through
  the mark in `fleet.go`, and the hit carrying the sender.


## FROM `fix/daemon-test-scratch-reaper`, 2026-12-29 — what BUG-120 left out

- **The daemon's sun_path budget test certifies a longer `$TMPDIR` than the suite tolerates.** `TestEverySocketPathThisSuiteBuildsFitsInSunPath` measures the helpers' paths and the default
  fleet's socket (`tempHome` + `/.wake/daemon.sock`, +18), but three tests bind a named fleet's under `tempHome` (`build_test.go`, `fleetrename_test.go`: `FleetSocketPath`,
  `/.wake/fleets/<name>/daemon.sock`, +32 for `canyon`). Measured at a 64-byte `$TMPDIR` the budget test passes and two of them fail on `SocketPath`'s own refusal (`socket path is 107 bytes and
  the limit is 103`); at 58 all pass. The real limit was exactly 60 with the old 10-byte `wk########` name and is now 57 to 61 by the drawn `wk-<pid>-<n>` (9 to 13 bytes), so a `$TMPDIR` of 58
  to 61 passes or fails those tests by the run, while the budget test (67 certified, 74 before) measures at the widest name and does not see it. Older than BUG-120; stock macOS is 48 bytes and
  Linux `/tmp` is short. `cmd/wake`'s pty tests that start a named fleet under a scratch HOME are probably deeper still (read, not measured). *Closes with:* the table holding
  `FleetSocketPath` under `tempHome` at the longest fleet name the tests bind (+50 at the widest name, certifying a `$TMPDIR` of 53), and a budget for `cmd/wake`'s scratch HOMEs
  (`testtmp.Widest(testtmp.Home)` is 20 bytes, so +53 there) once it is measured.

## FROM `fix/quit-grace-late-turn-gate`, 2026-12-31 — what the late-turn gate left out

- **Every fake agent sleeps a second at exit under `-race`.** The fakes are this test binary run again, and the race detector's default `GORACE=atexit_sleep_ms=1000` holds each one's exit for a second, so an agent a test ends reads as ended a second later than without `-race`. That second is what put a 3 s turn on a 4 s grace in `TestAQuitDoesNotKillATurnThatEndsLateInTheGrace` (10 runs in 20 failed on main); the PR gates that turn and leaves the sleep. *Closes with:* `TestMain` adding `atexit_sleep_ms=0` to the `GORACE` of the fakes it starts (keeping any `GORACE` already set), checked against the suite's other timing-sensitive tests; it would probably also shorten every test that ends an agent.

## FROM `fix/resume-continue-in-running-turn`, 2026-12-31 — what the resume-hold test's fix left out

- **`TestAResumeWaitsForATurnClaudeStartedItselfAndGoesOutWhenItEnds` is blind in two places** (`resumeturn_e2e_test.go`; read in the code, the first measured, the second by a mutation under `go test -overlay`). (1) Under `-race` it never exercises the hold: the login's resume first runs `claude auth status`, which is the test binary itself, and a race-built one starts in about 1.4 s (0.1 to 0.4 s plain), after both 300 ms watches. With `&& !a.claudeBusySinceLocked(at)` taken out of `betweenTurnsLocked` it fails 20 of 20 plain and passes 20 of 20 under `-race`, so only the plain lane (`make cover`) catches that guard's regression there; the unit pair (`TestAResumeIsNotWrittenIntoATurnClaudeIsRunning`, `TestAStoppedAgentIsNotReadyToResumeWhileClaudeRunsATurn`) holds it in both. (2) Its second check, "a continue was written after the turn's result but before claude said idle", cannot fail: `fakeLimitSelfTurn` notes `continuedInTurn` only inside the loop that reads stdin, which ends at `end`, so a continue written between the result and the idle word is read after idle and answered. A resume let go at the result passed 20 of 20 plain. *Closes with:* the fake noting a continue that arrives after `end`, and a hold the test can see without waiting a fixed time (nothing marks a hold yet).

## FROM `chore/bump-version-0.1.25`, 2026-12-31 — what the v0.1.25 live run found

- **`TestLiveJourney` fails its `mode` step in a checkout whose `cmd/wake` reads longer than 64 cells.** The conversation's status bar leaves the mode out whole when the path and `permissions: default` (20 cells, the
  separator 2) do not fit its pane, 86 cells at the journey's 200x50, and the step waits for that word after a `⇧⇥` (the first wait is met by main chat's bar, which always says `auto`); at 68 cells neither word was drawn,
  at 65 only `auto`. The bar is as designed (BUG-1, BUG-8); two v0.1.25 runs failed on it before a 64-cell checkout passed. *Closes with:* the journey running from a short scratch cwd.

## FROM `feat/history-before-compact`, 2027-01-01 — what showing the turns before a compaction left out

- **A reopen of a compacted conversation decodes every line before the boundary, on each read and each page back** (`historyAt` reads from byte 0 and `foldLine` decodes each line the branch holds; read in the code). Before this change those lines were off the branch and skipped undecoded, so a long-lived compacted agent's reopen, and main chat's one `FrameRoomHistory` per live agent, cost what an uncompacted file of that size already costs. The reviewer measured a synthetic 99 MB file, 20,000 turns before the boundary, at 5.7-6.4 s and 880 MB allocated against 1.5-1.7 s and 237 MB with no link; those figures are theirs and not reproduced. *Closes with:* a read that decodes only the lines that can land in the tail, and a measurement of it on a real compacted transcript.
