# 2. Main chat

Main chat is a group chat over your whole fleet, and its box is always titled **`main chat`**, whatever is
filtered: it is the one pane that cannot be closed. It is the product's reason to
exist, and the thing that makes 30 agents possible rather than merely permitted.

## Why it is quiet

**You should only see a session's output if it needs something from you or is talking to you.**

That single rule is the difference between a chat and a log. Thirty agents all narrating their
work is thirty agents you stop reading. So main chat shows you:

- messages addressed to you,
- agents that are **blocked** and waiting on a decision,
- an agent's own closing words when it finishes,

and nothing else. Everything an agent does that is *not* addressed to you shows up in the right
sidebar as activity, not in main chat as prose.

## Talking

| You type | Who hears it |
|---|---|
| `@sydney look at the retry logic` | just sydney |
| `@all pause what you are doing` | everybody, with a count of the turns it starts |
| `@none update the notes` | every running agent that is on no team (not the manager) |
| anything with no `@` | the **manager** — a fleet seats one by default |

In main chat and in a team's chat, a draft that is only a mention (`@sydney`, `@backend`, `@all`, `@none`, `@manager`, or the name
of a session outside the fleet, an ended agent or a typo) with nothing after it is not sent: `↵` and `⌃]` leave it in the box until
words, an image, a `/command` or a `!cmd` follow. A path (`@src/main.go`, or one starting `./` or `~/`) is not a mention and sends
as before, but a bare file name such as `@README.md` is held like a name. A conversation sends such a draft as text.

An unaddressed message goes to the **manager**, the session Wake seats in every fleet to field exactly
this (`@manager` reaches it by name too). Only when there is no manager at all does an unaddressed
message resolve to nobody — in a group chat with thirty members, "send to whoever" is not otherwise
a thing you can mean.

The manager starts agents when you ask. It may use a directory the fleet already has, or any other
existing directory you name in full that Claude Code already trusts (it refuses `/`, your home folder
and any folder holding it, anything inside a hidden folder in your home, and a system directory other
than `/tmp`; a directory Claude Code does not trust yet is refused with `open claude in <dir> once to trust
it, or start the agent yourself`, and the other refusals say why). When it starts one somewhere new to the fleet, main chat says so in one line that stays:
`manager started @kit in ~/proj/api (a new directory for this fleet)`.

**`@` is overloaded, exactly as in Claude Code.** `@sydney` is a session if a live session is
called that; otherwise `@src/main.go` is a file path and passes straight through to the agent.
Live names win, and Wake shows you what it resolved to.

### Narrowing main chat to one agent

Type a lone `@name` and main chat **narrows to that agent's thread** — their lines, the broadcasts that reached them,
your own messages to them, and the messages sent to or from them — for as long as it is what the
composer is addressing. The manager's own words, and what you said to the manager, are not in it; what the manager sent that agent is (below). It is a view filter, not a mode: `@sydney hi` still routes to sydney, and main chat widens
again when you change or clear the target. `⌃A` **shows all** — it widens a narrowed main chat back to
every agent while still addressing `@sydney`, and a second `⌃A` re-narrows. `/groupchat-filter off`
flips the default so a lone `@name` no longer narrows (`⌃A` then narrows on demand); `on` restores
it, and a bare `/groupchat-filter` reports which is set.

A thread holds what its agent read. A message you sent to several agents (`@all`, a team) is
addressed to the agents that received it, so an agent started afterwards shows none of it when you
narrow to it (a broadcast restored from a single surviving record cannot say who got it and still shows in every thread). What the manager sends is its own line, `↪ manager → kit`, headed like any message one
session sends another, in main chat and in the thread of the agent that got it; a team send is one line per
agent. After a reopen the same words are read back from the agents' transcripts: a manager's send is
drawn the same way, and a turn from 1 October 2026 or later that is found in two or more conversations and that nothing vouches for (a manager's
message to several agents from before 0.1.24, a script's, a multi-agent message of yours that `⌃]` resent on an older Wake) is drawn
`↪ sender unknown → kit, lee`, never as one of yours.

### Channels: one team's view

The roster's team headers are **channels**. Put the cursor on one with `⇧↑↓` and press `↵`, or click
it, and main chat shows only that team's thread — its members' lines, the turns you sent them, the
messages sent to or from them, the broadcasts that reached a member, and the manager's own words, which have a seat in every channel (what the manager sent an agent shows only when a member of the team read it; its relays to sessions outside the fleet keep the seat) —
titled `main chat / backend` — still the main chat, with the team it shows after it (an agent on several teams is in every one of its teams' channels). It lasts until you pick another team or
`all`, the first row of the sidebar's list, which is where every window starts. `all` scrolls away with the list like any
row; the channel you picked stands while it is out of view.

Inside a channel main chat works as it always does. A lone `@name` narrows further (`main chat / backend › @kit`),
`⌃A` widens back to the channel, and where a message goes does not change: a draft with no `@` still
goes to the manager. Conversations open as usual and the channel stays. A team that leaves the roster
takes its channel with it, and main chat goes back to everyone.

### What the box says

The top edge of main chat's box always says which chat it is: **`main chat`**, and whatever
filters it follows.

| You see | It means |
|---|---|
| `main chat` | nothing is filtered: every agent |
| `main chat / backend` | the team `backend` is picked in the sidebar |
| `main chat / no team` | the `no team` box is picked: the agents with no team and the manager (below) |
| `main chat › @kit` | a lone `@kit` has narrowed it |
| `main chat / backend › @kit` | both |
| `group chat · backend` | not main chat: the team's own chat pane (next section) |
| `group chat · no team` | not main chat: the chat pane of the agents with no team (below) |

### A team's own chat

A channel filters main chat. A team can also have a **chat of its own**: a second group chat pane
beside main chat that shows that team and nothing else, whatever you pick in the sidebar. It holds the
team's members' lines, the turns you sent them and the manager's seat, and its box is titled
`group chat · backend`. It is a pane like any other, so it opens the ways an agent does, from the team's
header in the sidebar: **drag the header** out onto the panes (let go on the lower half of a pane to open
it below, anywhere else for a new column), **Shift-click or Ctrl-click** it (a new column, as a click on an agent's row opens one; in a window under 120 columns, in place of the pane on screen), or put the cursor
on it with `⇧↑↓` and press `⌃Y` (a new column), `⌃B` (below) or `⌃D` (in the focused pane). Or type
`/chat backend`, with the `@` or without it, which opens it in a new column (as above, in place of the pane on screen in a window under 120 columns). A team with nobody on the roster has no chat to open: Wake says so. A plain click or `↵` on the
header still picks the channel in main chat. There is one chat per team: opening one that is open only
focuses it. `⌃W` closes it, and main chat stays. A chat is not kept when you leave (no pane is), so a
window starts with main chat alone.

A line with no `@` typed in it goes to every running member of the team, once each, exactly as
`@backend …` does in main chat. `@kit …` goes to one agent and `@manager …` to the manager, and `/park @backend`,
`@kit /status` and `!cmd` work as they do in main chat. A lone `@name` narrows the chat to that thread
(`group chat · backend › @kit`), `⌃A` widens it back to the team, and `/groupchat-filter` sets the default for
every chat. When nobody on the team is running, a line without an `@` is refused (`no one on @backend is
running · /resume backend wakes them`) and your draft is kept; the history stays. An agent you add with
`/team` shows up in the chat at once, and one on several teams is in each team's chat. `/new kit` typed in a team's chat
starts the agent on that team, and the `@kit ` it drafts when it arrives lands in that chat's box; typed in main chat, a
conversation or the `no team` chat, it starts one with no team (`/team` adds it to one after).

### The agents with no team

The `no team` box is a group like a team: **click it** (or put the cursor on it with `⇧↑↓` and press `↵`) and main chat
shows the agents with no team and the manager's seat, its box lit and its title reading `main chat / no team`. **Drag its
header** out, Shift- or Ctrl-click it (a new column, as on a team's header), or press `⌃Y`, `⌃B` or `⌃D` on it, or type `/chat none`, and it opens a pane of its own,
`group chat · no team`, that works as a team's chat does: one per window, `⌃W` closes it, a lone `@name` narrows it.

A line with no `@` typed there goes to every running agent with no team, once each, and not to the manager, which is
drawn in the box but reached by `@manager …`. `@none …` is the same address anywhere, in main chat too, and the `@`
menu offers it (`@none (no team)`) while such an agent is running. When no agent with no team is running (only the
manager, say), a plain line is refused (`no agent without a team is running · /resume <name> wakes one`, with
`@manager reaches the manager` after it while one runs) and your draft is kept. A line that begins with `@`, `/` or `!`
keeps its own addressee, as in a team's chat: `@src/main.go …` goes to the manager. The group follows the fleet: an
agent you give a team leaves it, and one that leaves its last team, or a new one, joins. `none` is not a team name, and
`/park @none` and `/quit @none` are refused: they would take every loose agent at once.

### What you said in a chat shows up in their conversation

A message you route from main chat, or from a team's chat, lands there *and* in the conversation of everyone it
reached, headed `› you · from chat` and still carrying the `@name` you typed:

```
› you · from chat
@sydney look at the retry logic
```

The mention is kept on purpose. What sydney actually receives is `look at the retry logic` — a
leading `@name` is stripped before sending, because Claude Code expands one before the model sees
it — so without it, reading that conversation back a day later, your line would be
indistinguishable from one you had typed into sydney's own composer. Those are different acts, and
in a conversation what you type is sent *verbatim*, so `@sydney …` typed there really does reach
her with the `@sydney` on it.

An `@all` lands in every conversation it reached, for the same reason: a pane that is missing it
shows an agent answering something that pane never mentions. Main chat still draws it once — one
broadcast is one thing you said.

**One limit worth knowing.** This applies to conversations Wake is holding — ones you have open.
A conversation you have *never* opened, or closed with `⌃W`, is filled from Claude's own transcript
when you open it, and that file records what the agent received, so that one line comes back without
the `@name` and without the label. Everything after you open the pane is labelled.

## The panes

```
┌───────────────────────────────────────────┬──────────┐
│                 main chat                  │ activity │
│                                            │   (⌃R)   │
├───────────────────────────────────────────┤          │
│               composer                     │          │
└───────────────────────────────────────────┴──────────┘
```

**Left — workspaces (hidden for now).** There was a left sidebar with one row per directory you
have agents in, and its unread counts; it is hidden for now and returns with a future
multi-group-chat version. Until then the awareness strip's `#workspace` segment names the directory
of the conversation you are in.

**Right — activity.** One row per agent, ordered by whether it needs you: blocked agents first
with the tool they are waiting on, then working agents stalest-first, then idle. At 30 agents in a
short terminal the list gets cut — and it is cut from the *idle* end, so what needs you is never
what disappears. The wheel over the sidebar scrolls the rest into view.

A blocked agent's tool row opens with an amber `?` where a working agent's has `⏺`, and one waiting on a
question shows the question itself, cut to the row at a word boundary (`? Bind the dev…`). An agent that
has finished its turn, and whose turn printed the address of a pull request in its own repository that it
had not printed before, has `↗ PR #320` under its name until it starts working again. It does not say
whether the agent opened the PR or only looked at it. The row gives way to a goal or loop line the agent has, and a window
that did not see the turn begin shows none. A pull request of another repository, or one an
earlier turn printed, is not shown there; the status bar names every one the session's tools printed,
`#320` for the session's own repository and `wake-landing#17` for another's.

An agent that claude says it is busy with reads **working**, even when Wake wrote it nothing: a turn a finished background shell started, or a background subagent still going after the agent's reply. It draws the working line and a working row, and one done line once claude says it is idle, counting all of it. Because it reads working, `esc esc` interrupts it instead of opening the rewind picker, a code restore and a fork are refused as mid-turn, `/pause` interrupts it (which ended the subagent and its shell in a probe on claude 2.1.357), and a `⌃Q` over it makes the reopen send it one `continue`. Wake asks claude for that word with `CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS=1` unless the environment the fleet started in already names it (to any value); a claude that sends none reads as it always did.

At the top of the sidebar is a **search bar** (three rows). Click it and type a few letters of a name:
the sidebar narrows to the agents that match, in the order it already had, and a team with no match drops
out. The count beside what you typed says how many matched (`5/41`). `↑↓` or `⇧↑↓` move the cursor over
the matches, `↵` opens the one it is on exactly as clicking its row does (`⌃B` below, `⌃D` in the focused
pane), and `esc` clears the filter and gives the keys back to the composer, and `⌃C` only lets go of it without
parking anything. A click anywhere else or any
key the bar does not read lets go of it and leaves the filter standing, lit, until you clear it. `⌃F` is the
same search as a box over the composer; it never focuses the bar.

Each section of the roster is drawn as a **box**: a team's name is the top edge, its agents stand between
walls, and a closing row ends it; the agents with no team sit in a box of their own, headed `no team` (a channel like a team's, below),
under `all`, which reads `all · 22` for the 22 agents the fleet holds, the manager included. An agent on
several teams is drawn in each of its teams' boxes, with the same state in every row, and counted once in `all`;
with the cursor on it every copy is lit and the one the cursor is on is brighter, `⇧↑↓` stops on each row, and a
click or a drag on either row opens or moves the same agent. A
row is four columns narrower inside its box, so a long name is cut at the right wall and the figures at its
end drop sooner. **Click an agent's row** and it opens in a new column at the right end of the grid, next to
the sidebar (in a window under 120 columns it takes the place of the pane on screen, as `⌃D` does); an agent
already on screen is only focused, and a click on a team's header still picks that channel. **Drag a row out
of the sidebar** to place it (a team's header drags out the same way, and opens that team's own chat, above): the agent's name follows the pointer and the pane it will become is outlined.
Let go on the lower half of a pane and it opens below that pane (one split to a column, main chat included);
let go anywhere else and it opens in a new column. `esc`, any other key, a resize or letting go back on the
sidebar cancels the drag, and `esc` is nothing else — it does not interrupt the agent in the pane with the
keys. A **Shift-click** on an agent's row opens it below the focused pane, as `⌃B` does, in a terminal that delivers
one; on a team's header a Shift-click or a Ctrl-click opens that team's chat in a new column instead, and `⌃B` or a drop
on a pane's lower half opens the chat below. A drag over a row's own name, or over a team's header, moves it instead of selecting its text; `all` and the blank
sidebar cells still select.

**Middle — main chat**, and below it the composer, outlined in orange so you can find where you type.

The box **grows as you type**. An empty one is a single row; it gains a row for every line the draft
wraps onto or every newline you put in with `⌥↵`, up to ten — and less than ten in a pane too short
to spare them, because the conversation above keeps its floor. Past that the draft scrolls under the
cursor, so what you are typing now is always the part you can see; the wheel over the box scrolls
the rest into view without moving the cursor. It shrinks back as you delete.

Open a conversation with `⌃D` and it appears **beside** main chat, with a divider you can drag. The
right sidebar stays open — picking a row is a request to read that conversation, not to put the
fleet away, and `⌃R` is what closes it when you want the columns. Below 120 columns the
conversation takes the whole pane instead of splitting, because a split there leaves each side too
narrow to read.

## What a working agent says it is doing

While an agent works, its conversation, main chat and a `/board` row each name what it is on:

- **The working line** (`✻ Sailed for 49s` in main chat, `✻ Sailing… (49s · ↓ 11k tokens)` in a conversation) carries
  the item the agent has marked in progress on its own task list, in its words, or by its subject when it gave none; an
  agent with no list gets a word from Wake's own pool (`✻ Sailing…`). **`/board`** shows that item, or else the tool
  running (`Bash`), then the agent's last line of prose.
- **In a conversation the list itself** is pinned above the composer: `☑` done, `■` in progress, `☐` to do.
- **Most agents keep no list.** Claude Code offers its task tools by default only on older models (the list is in
  "Task tool availability" in its tools reference, `code.claude.com/docs/en/tools-reference`), so an agent on a newer
  model shows a pool word and the running tool, and no list. Wake follows that default and does not turn the tools on.
- **To have every ordinary agent keep one**, export `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` before the first `wake` of a
  fleet. Wake passes your environment to the agents it starts (they take the one their fleet's daemon began with, so an
  already-running fleet keeps what it has). It can cost: the model may spend several extra calls building and ticking
  the list, and the tools' definitions sit in each agent's context. Claude Code's tools reference lists its other
  opt-ins; this variable is the one Wake passes through.

## Answering a blocked agent

When an agent needs a decision it becomes a card at the top of main chat rather than a line in it.
Three kinds arrive through one mechanism:

- **A permission request** — it wants to run a tool.
- **A plan** — it wants approval to proceed.
- **A question** — it is asking you to choose between options. Its `Other…` row takes your own
  words: type them and press `↵` (over an open `@` or `/` menu it completes the word first), or press
  `↑` or `esc` to go back to the options with the words kept in that row, and choose it again to edit them. A question that takes several draws a box on each: `↵`, the
  option's digit or space ticks one without moving on (a filled `Other…` row unticks the same way), and
  the Next or Submit row under them walks on.

The third is why these are not one thing: a bare "allow" answers the first two, but a question
needs your *answer* carried with the approval. Approving a question without answering it tells the
model nobody answered, on a turn that otherwise looks successful.

`⎋` interrupts a blocked agent safely — the session survives, the ask is withdrawn, and the next
message works. No respawn.

## Catching up

At thirty agents, main chat moves faster than you read it. Three things keep your place.

**A count over the last row when you are scrolled back.** `↓ 12 new below · 9 agents · scroll down, End or click here` — the same
banner a conversation draws, with how much is below and from how many agents. A click on it, or `End` on an empty box, returns you
to the newest line and following; a team's chat draws it too. While the "you left off here" rule is on screen the same row
reads `↓ 12 more below · /since returns to the newest`.

**Where you left off.** Come back after a few minutes — the window blurred (in a terminal that reports focus), or three minutes with no input at all (a key, a click, the wheel, a drag or a paste) — and the first
line to arrive is drawn under a purple `you left off here · 3:25pm` rule, the conversation's own marker with the time you left, in
the window's clock (`/timestamps`). It stays where it was drawn; the newest three are kept. While it is above the view and you have not
pressed anything since, the first row of the chat says `↑ 32 new since 3:25pm · /since jumps there`. A narrowed chat (`@name`, a channel)
draws the rule above the first line it still shows. It is all this window's, in memory: nothing is written.

**What happened.** `/away` — and, when the window returns after three minutes out, on its own — lists one row per agent that spoke since
the rule, with the first line of its newest message, blocked agents first. See chapter 6.

`Home` on an empty box is for your own place: the last message you sent in this pane, and again the one before.

## Reading long replies

Main chat is for what is addressed to you. A long answer belongs in the conversation, so a reply
that would fill more than about two dozen rows of main chat **folds**: its first six rows stay, and
a line under them says what is hidden and how to open it, `⤷ +34 lines · ⌃E or click to expand ·
⌃D open DM`. The measure is how tall the reply renders *at main chat's current width*, so the same
message shows in full when main chat has the whole terminal and folds when it is a narrow column
beside a conversation — main chat shows more when it has the space and defers to the DM when it
does not.

`⌃E` opens what the pane folded in steps — the first press a long reply and a `!cmd`'s output, the second
the peer messages too, the third folds them all again; a click on a fold opens that
one where it stands, and a click on it once open folds it back. A peer's message and what a `!cmd`
printed fold the same way (three rows, rather than six), and so do team chats. `/groupchat-fold off`
turns folding off in this window, main chat and every team chat, so a long message always draws
whole; `/groupchat-fold on` brings it back and a bare `/groupchat-fold` flips it. Either one drops
whatever `⌃E` or a click had opened, and neither is remembered after the window closes.

Inside a conversation, **the last-read marker** remembers where you stopped. Leave mid-way through
a 400-line answer, deal with another agent, come back — a rule sits where you left off, labelled
in the past tense.

Two things about it are deliberate and unlike every chat app:

- **The rules do not move.** A marker that relocates every time you leave erases the landmark
  exactly when you are using it.
- **You see the newest three.** Older boundaries are dropped, because each one is two lines in the
  loudest colour on screen and they all land in the band you scroll back through. A conversation
  you closed with `⌃W` and opened again keeps only the newest.

A window resize can remove surplus rules from the screen. That is expected: it only ever removes
ones the cap had already excluded, and it never moves one that survives.
