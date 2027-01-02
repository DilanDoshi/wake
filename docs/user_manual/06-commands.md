# 6. Commands

Three kinds, in three places.

## `wake …` — at the shell

```
wake                    start a new fleet, name it, and open it on main chat
wake --fleet <name>     open a fleet that already exists (a bare `wake` always makes a new one)
wake fleets             every fleet on this machine, and what each is: running, parked, crashed or stopped
wake new [name]         open a conversation with a new agent, with a name you choose
wake attach <who>       open a conversation with one already running, by name or id
wake fork <who> [name]  branch a conversation: a new agent with the same history so far
wake import [<id>]      list the claude sessions on this machine, or adopt one
wake manager            start the manager from a shell (a fleet seats one by default)
wake setup-terminal     configure your terminal: Shift+Enter → a newline, Cmd+←/→ → line start/end; which clicks reach Wake
wake status             what is running, and each agent's teams (`--team <name>`: one team's members)
wake stop               stop every session and the daemon, forget what was parked, and remove the fleet
wake upgrade            install the newest release over this one
wake --version          which build you have
wake help               this list
```

**`wake` starts a fleet and opens main chat; `wake new` opens a conversation.** A bare `wake` makes a
*new* fleet each time and names it from the pool, so the obvious command is no longer the way back —
`wake --fleet <name>` reopens one you already have, and `wake fleets` lists them. A fleet you left with
`⌃Q⌃Q` comes back as you left it (chapter 4); a new one spawns no agent: main chat opens with the
manager alone, and `/new` or `wake new` starts one.

**`wake setup-terminal`** sets your terminal up for Wake and says what it could not. For Ghostty,
Kitty and Alacritty it shows the key bindings it would add to the terminal's own config, asks, backs the
file up and writes them (**`--undo`** removes exactly what it added); for iTerm2, VS Code, WezTerm and
Terminal.app it prints the steps. It then lists which clicks your terminal gives Wake and, on a terminal,
offers to check them. **`--check-clicks`** runs only that check: click, Shift-click, Ctrl-click and drag
in a box, and it reports which arrived and what each is for. It writes nothing and touches no fleet, and
`⌃C⌃C` leaves it. **`--check-paste`** asks you to copy an image and paste it with `⌘V`, then to press
`⌃V`, and reports what your terminal sent for each and what Wake does with it; it reads no clipboard and
writes nothing either. **`--yes`** skips the confirmation and the offer, so it is the unattended form;
`--check-clicks` and `--check-paste` take neither `--yes` nor `--undo`, and neither takes the other. A plain run ends by
saying how to paste an image: with `⌃V` where Wake can read an image off your clipboard (a Mac, or Linux with
`wl-paste` or `xclip` and a display), and with `⌘V` where your terminal turns the image into a file path.
See [the mouse](03-keyboard.md#the-mouse).

**`<who>`** is a name or a session id, and a unique prefix of either works — `wake attach syd`, or
the first few characters of the id `wake status` prints. If a prefix is ambiguous Wake lists the
candidates rather than guessing.

**`--max-agents <n>`** is how many sessions a fleet runs at once, the manager included: 50 unless you
set fewer, and it cannot be set above 50. It goes with `wake`, `new`, `attach` or `manager` — `wake --fleet api
--max-agents 20` — and sets the fleet's running daemon, so it works on a fleet that is already open
and lasts until that fleet stops. Lowering it parks and stops nothing; it only refuses the next spawn
until enough have finished or been parked (`⌃C`). A parked agent can always be woken, cap or not, so
a fleet can briefly read more than its cap. `wake status` says how many of the cap are running. The
setting is sent once, when the command connects; a fleet that stops comes back at 50.

**`--no-api-key`** (or `WAKE_NO_API_KEY=1` in your environment) makes the fleet's agents run without
`ANTHROPIC_API_KEY` and `ANTHROPIC_AUTH_TOKEN`, which Claude Code would otherwise use ahead of your
claude.ai login. It goes with `wake`, `new`, `attach`, `manager`, `fork` and `import` (`--max-agents`
goes with the first four), is sent once when the command connects, and lasts until the fleet stops. It strips nothing that is already running: the next agent a spawn, fork, import,
wake or `/resume` starts is the first to lose them. `CLAUDE_CODE_OAUTH_TOKEN`, a cloud provider's
settings and `ANTHROPIC_BASE_URL` are left alone. `wake status` says when a fleet runs this way.

**`--max-budget-usd <amount>`** stops the agent once it has spent that much, on `new` and on
`manager`. `wake new alex --max-budget-usd 5` is an agent that cannot cost more than five dollars.
The cap survives a park, so an agent you `⌃C` and bring back is still capped — there is no way to
change one afterwards, so the alternative would be that parking quietly removed it. The conversation
banner names it beside the model.

What it does **not** do is tell you how close you are. Wake knows what it asked for and does not
report spend against it, so treat the cap as a stop and not as a gauge.

**`--bypass-permissions`** lets one agent reach `bypassPermissions`, the mode that runs every tool without
asking, on `new` and `/new` only (`wake manager --bypass-permissions` is refused: the manager can never have
it). It does not start the agent in bypass: the agent still starts in `auto`, and `⇧⇥` walks `default` →
`acceptEdits` → `plan` → `bypass` → `auto` for it alone. Stepping into `plan` or into `bypass` first opens
a small confirmation over the composer, with the cursor on **Never mind**; only its second row sends the
change. Plan is confirmed too because, in a session started allowing bypass, Claude Code's plan mode does
not ask before most edits or commands (Claude Code says so itself).

While the agent is in bypass the status bar says `bypass` in the warning colour and its roster row and
board tile wear a `‼` marker; in plan its bar reads `plan (won't ask)` in the warning colour. A window
that opens late, or loses frames, takes the mode from the daemon's own note of it rather than reading
`auto`. The manager is told each agent's permission mode as Wake last saw it, read-only: it can see which
agents are in bypass and can set none (an opted-in agent in plan reads as plain `plan` to it). Deny rules, ask rules, hooks and critical deletes still apply in Claude Code's
bypass. The choice survives a park, but the mode does not: a woken agent comes back in `auto`, still able
to reach `plan` and `bypass` behind the confirm. When Claude Code refuses a request for bypass, the refusal
appears as a notice in its own words and with its own code beside them.

**`--fallback-model <model,model>`** is what the agent runs instead when its first choice is
overloaded, tried in order, with the first re-tried at the start of every turn. This matters at
fleet scale and hardly at all at one agent: an overloaded model does not stop the agent you are
watching, it stops every agent running that model at the same moment. `wake new alex --model opus
--fallback-model sonnet` keeps that agent working through it. Nothing announces that a failover
happened.

**`--worktree <name>`** puts the agent in its own git worktree, on `new` and on `manager`. Wake runs
`git worktree add` itself: the tree lands at `<repo>/.wake/worktrees/<name>` on a branch called
`wake/<name>`, anchored to the repository root however deep in it you were standing. Name a branch
that already exists and it is checked out rather than refused, which is how you put an agent back on
work you had started.

Two things worth knowing before you use it on real work.

**A worktree that cannot be created refuses the agent.** Not a git repository, a name already taken,
a branch checked out somewhere else — all of them stop the spawn and print git's own words. It never
quietly starts the agent in the shared tree, because that is the one outcome asking for a worktree
was meant to rule out.

**Wake never removes one.** A worktree holds uncommitted work, so removing it on park, on `⌃Q` or on
`wake stop` would be a second final verb in a product whose whole lifecycle chapter turns on
there being exactly one. `git worktree remove` when you are done with it.

**An agent can also move itself.** `EnterWorktree` and `ExitWorktree` are ordinary tools every agent
has, so one may enter a worktree mid-conversation without being asked to. Wake follows it: the roster
row, the status bar's branch and — the one that matters — the directory a park writes down all track
where the session actually is, re-read from every turn.

**`--add-dir <dir>`** lets an agent's tools reach a directory outside the one it was started in, on
`new` and on `manager`. Repeat the flag for a second: `wake new alex --add-dir /repos/shared-lib
--add-dir /repos/docs`. Without it every agent is confined to its spawn directory, which is the right
default and the wrong one for an agent that has to read a sibling repository — and it matters more
now that an agent can move itself into a worktree.

The path has to be absolute. A shell has already expanded `~` and `$PWD` for you, so
`--add-dir "$PWD/../lib"` is the usual spelling and works; a bare `lib` is refused rather than
resolved, because the daemon that would resolve it is one process for the whole machine and is
almost never standing where you are. From `/new` in the composer, a relative path *is* resolved for
you — against Wake's own directory, the same way `in <dir>` is, `~` included.

One caveat on `manager`. That session runs with Claude Code's built-in tools removed — no shell, no
file access — so widening the directories it may reach has nothing to reach with. It is accepted
there because it may still affect which `CLAUDE.md` files that session loads, which is not something
this build has measured.

**`--debug-file <name>`** turns on Claude Code's debug logging for **that one agent** and writes it
to a file of that name. `wake new alex --debug-file alex` gives you `~/.wake/debug/alex.log` — in the
fleet's own directory, so a named fleet's logs are under that fleet's.

It is a **name and not a path**, and that is deliberate. The log is a file a `claude` process
creates and truncates, and unlike anything an agent writes there is no transcript line and no
permission ask to see it happen — so the socket carries what to call it and Wake decides where it
goes. Letters, digits, dot, dash and underscore; Wake adds the `.log` unless the name already ends in it
(`--debug-file alex.log` is `alex.log`, and the same file as `alex`). A name belongs to one live agent
at a time, since `--debug-file` truncates: a second agent given it is refused until the first is parked
or ended.

**`--debug <categories>`** asks Claude Code to narrow that log — `--debug api,hooks` to two categories,
`--debug '!1p,!file'` to everything but two. What it then keeps is Claude Code's: its startup lines can
still reach the file. It needs `--debug-file` beside it and says so if it is missing: on its own, in the
headless mode every Wake agent runs in, `--debug` writes no log anywhere that can be read.

**Neither survives a park.** An agent you `⌃C` and bring back comes back with no added directories
and no logging, so start it again with the flags if you still want either. That is the opposite of
`--max-budget-usd`, which does survive — a cap is a thing nothing can put back afterwards, and these
two you can simply ask for again.

**`wake status`** answers three different questions honestly: a daemon with a fleet, no daemon and
nothing alive, or — the interesting one — no daemon but processes it left behind, which it reports
as orphans rather than pretending they are gone. A row carries `team <name>` after the id when the
agent is on a team (`team backend, frontend` when it is on several), and `wake status --team <name>`
lists everyone on that team, an agent on several teams among them (`/team` puts an agent on one). An agent that has `wake` on its `PATH` can run it too, which is how it sees its own
team; each ordinary agent starts with a short note saying so. The report also names what Claude
sessions know the manager as, `manager-<fleet>`.

**`wake stop` is the most final verb:** every agent ends and the park book is forgotten, though the
transcripts stay for `/resume`. See [chapter 4](04-lifecycle.md).

**`wake upgrade`** replaces this binary with the newest release; running fleets keep their build
until you restart them. See [chapter 4](04-lifecycle.md#upgrading).

## `/…` — in the composer

Wake owns a short, closed list of slash commands. A test holds this list to the commands Wake owns, so a
command that ships without a line here fails the build; `/wake-help` draws the same set inside Wake.

```
/resume [<name>|<team>|all]         bring a parked session back, or every parked one of a team; bare opens a picker (⇥ ticks, ⌃A all shown)
/new [<name>] [in <dir>]            start an agent without leaving this chat; takes the spawn flags too; in a team chat it joins that team
/name [@who] <new-name>             rename a session
/task [@who] <what it is on>        set the label beside its name
/color [@who] <colour>|none         an identity hue — seven named colours, or none to clear
/team [@who] <name>                  add a session to a team (it keeps the others)
/team [@who] leave <name>            take it off one team
/team [@who] none                    take it off every team
/park [@who|@team]                  park one session, as ⌃C does, or every live one of a team
/pause [@who|@team]                 stop a turn, as ⎋ does: one session's, or every mid-turn one of a team
/quit [@who|@team]                  end one session and what it started and drop its row (transcript stays for /resume), or a team's after a confirm
/adopt                              adopt a claude session this machine already has, from main chat
/manager                            the switch: start one, wake a parked one, or park a running one
/manager-stop                       end the manager for good (a fresh /manager starts a new one)
/board                              the fleet as one row per agent; ⇥ tiles it into a live wall; a fleet bigger than the screen scrolls
/status [@who]                      an agent's own facts — state, ids, model, context, effort, permission mode, team, builds, what this window holds in memory; read-only
/usage [@who]                       the plan's session and weekly limits, each agent's turns, tokens and context, and tokens by model; @who lists that agent's models; read-only (see below)
/prs [@who]                         the fleet's pull requests, each with what GitHub says of it, asked once when the box opens; @who aims it; read-only (see below)
/workflows [@who]                   a Workflow run's phases and agents: filter them, stop the run, ask its agent to relaunch a stopped or failed one (`p`), or save its script as a command
/wake-name [<name>]                 rename this fleet; bare says its name
/since                              main chat or a team's chat: jump to the "you left off here" rule, and again to come back to the newest line (see below)
/away                               main chat or a team's chat: who said what since you left, blocked agents first (see below)
/sent                               jump to the last message you sent in this pane, and again to the one before; Home does the same
/unpin [all]                        dismiss the newest pin this pane shows, or every one with `all`; the pin goes for every window (see below)
/jump [<filter>]                    find an agent by a few letters of its name and open it in a new pane; ⌃F is the same (see below)
/search [<words>]                   find words in any agent's conversation, newest first, and open the message in a new pane (see below)
/chat <team|none>                   open that team's group chat in a new column (in place of the pane on screen under 120 columns), or `none` for the agents with no team; a plain line in it goes to the whole group (chapter 2)
/fork [@who]                        branch a conversation: a new agent with its history so far; bare is the one with the keys, or in main chat the one the sidebar has picked
/app [@who]                         open a cloud agent in the Claude app, where a question it is waiting on is answered (see below)
/home [@who]                        bring a cloud agent home: copied down and resumed here as a local agent; the cloud session keeps running
/cloud [instructions|save …]        the machine's cloud settings: bare shows them; instructions and save set them (see below)
/wake-help [<filter>]               every key and command Wake has, narrowed as you type; read-only (see below)
/friends [skip|ollie|bo|puff|none]  the friend on the usage bar; bare opens a picker that previews in the corner
/ping [on|off|@who]                 a ping when an agent starts waiting on you while this window is away, or when an agent's turn ends
/groupchat-filter [on|off]          whether a lone @name narrows main chat and team chats by default (bare reports)
/groupchat-fold [on|off]            whether long replies, peer messages and command output fold in main chat and team chats (bare flips it; this window only)
/timestamps [on|off|<zone>]         the time on each message's head; a zone sets the clock and turns it on (see below)
/clear                              in main chat or a team chat only: empty it in this window (agents untouched)
/reauth                             recover a fleet knocked out by an expired shared login
/mcp [@who]                         an agent's MCP servers: their pages, sign in and out, reconnect, on/off, tools (see below)
/login                              the auth panel — sign in or check status
/effort                             pick a reasoning level — bare, no argument
/model                              pick a model — bare, no argument
```

`/new` takes seven of the shell verb's flags — `--worktree`, `--add-dir`, `--debug-file`, `--debug`,
`--max-budget-usd`, `--fallback-model` and the switch `--bypass-permissions` — as in `/new sydney --worktree fix-42 --max-budget-usd 5
in ~/api`, in any order. The spend pair is here because it has no runtime command: an agent spawned
without a budget is uncapped for its whole life, where `/effort` and `/model` fix their spawn gap
one turn later — which is why those two stay shell-only, refused with the usage line rather than
ignored.

**Cloud agents.** `/new nora --cloud` (or `wake new nora --cloud`) starts an agent on Claude's cloud
instead of here, on the repository of the directory it is started in; `--cloud <link>` (a `claude.ai/code`
address or a `session_…` id) takes up one you started in the Claude app. `--env <id>`,
`--instructions <absolute path>`, `--save <absolute dir>` and `--task <words>` (every word after it is the
task) say with what and on what, and each needs `--cloud`. A session you take up is already running, so
`--env` and `--instructions` mean nothing beside a link; its `--task` is sent to it as its next message,
and `--title <word>` names the title it is found by in the cloud listing (only with a link). `--cloud` itself
refuses `--worktree`, `--add-dir`, `--debug`, `--debug-file`, `--max-budget-usd`, `--fallback-model` and
`--bypass-permissions`, which are about a process on this machine, and `manager`. A path given to `/new` is
one word, so one with a space in it goes through `wake new`. A cloud agent is a row like any other (a cloud mark, its state in words, `waiting
in the Claude app` when it asks you something, `state unknown` when claude has not said), it takes messages
and `/quit`, and Wake says so before a key does anything local to one: `⌃C`, `esc`, `⇧⇥`, `/fork`, `/mcp`,
`/workflows`, a `!command` and a team's `/park` and `/pause` leave it alone. `/app` opens it in the Claude app, `/home` brings it home, and
`⌃Q` names the cloud agents it leaves running, since they go on using your plan.

Two differences from the shell. A flag's value is a **single word** here, so a directory with a
space in it can only be given to `in <dir>`, which is the last thing on the line and takes the rest
of it. And a **relative** `--add-dir` is resolved for you, against Wake's own directory, with `~`
expanded — nothing else on the way from a composer would do it.

**Everything else beginning with `/` goes straight to the agent**, exactly as in Claude Code —
`/model opus`, `/clear`, `/compact`, `/context`, and every command you have in `.claude/commands/`.
The one exception is a bare `/clear` typed in main chat or a team's chat: it empties that chat in this window and
reaches no agent. In a conversation, and as `@name /clear` in main chat, `/clear` still clears that
agent's conversation. Main chat keeps itself light: when it holds 3,000 messages it drops the oldest 1,000
and says so, briefly, in the notice row. No agent or conversation is touched.
A window opened later rebuilds main chat from the transcripts, so the clear and the trim are this window's.
Wake claims those words and passes the rest through untouched, and there is a guard whose whole job
is to keep it that way. If Wake ever swallowed one of yours you would lose a Claude Code feature
with no error, which is why the guard is over *what Wake must not claim* rather than over what it does.

`/effort` and `/model` are the two exceptions worth knowing: **bare**, they open a menu, because bare
is the form a headless `claude` does nothing with. **With an argument** — `/effort max`, `/model
opus` — they reach the agent byte for byte like anything else.

The menu is a box over the composer in the jump box's shape: a head naming what is chosen and who it is for
(`choose model · @maya · 8 of 8`), a filter line, fixed-height rows and a key line. `/model` lists the models by
version, each with the full id it sends beside it: Opus 5.6, Opus 5.5, Sonnet 5.6, Sonnet 5.5, Haiku 5.5 and Fable 5.2, then
`default` and `opusplan`. The family aliases (`opus`, `sonnet`) and the `[1m]` forms are not rows but stay
typeable. `/effort` lists claude's seven words, in its order. The agent's own row is ticked and the cursor opens
on it (aimed at several agents, none is ticked); typing narrows the list, and on `/model` what you typed is also the last row, `as typed`, which sends
`/model <what you typed>`, so a model released after your Wake needs no update. Like `/jump`, it owns the keys while
it is up: `esc` closes it, `⌃C` closes it and parks the agent in front of you, and a pane too short to hold it
refuses to open it. `@maya /model` in main chat aims it at one agent.

`/friends` picks who sits on the session-usage bar — Skip the tug (the default), Ollie the otter, Bo
the whale, Puff the pufferfish, or none — for this machine: the choice is kept in `~/.wake/friends.json`,
and a window opened later starts with it. In Kitty, Ghostty and cmux the friend is a picture, moving while an agent works;
in other terminals, and under tmux or an editor's terminal, it is a small block drawing in the same cells.
`WAKE_FRIEND_ART=blocks` asks for the block drawing anywhere.

`/ping` rings your terminal when you are not looking. While this window is in the background (the terminal says so: it has to report focus), an
agent that starts waiting on you rings your terminal: a desktop notification in iTerm2, Ghostty, cmux, WezTerm and Kitty, a bell
in every other terminal and inside tmux, screen, zellij or an editor's terminal, naming the agent and counting everyone waiting. It rings at most once a minute, so three agents asking in
a row are one ping, and an agent still waiting never silences the next. `/ping @who` asks for one ping when that agent's
current turn ends, whether or not the window is in front (refused for an agent that is not in a turn, and while ping is off), and is
forgotten once it rings; `/ping off` switches both off and `/ping on` back, for this window only (nothing is kept).
A terminal that never says when its window loses focus - Terminal.app, tmux without `focus-events` - is never pinged
on its own, and `/ping @who` is how to reach it. Bare `/ping` says where it stands.

`/park`, `/pause`, `/quit` and `/resume` take a **team** as well as one agent - see
[Pausing a turn](04-lifecycle.md#pausing-a-turn) and
[Parking or quitting a team](04-lifecycle.md#parking-or-quitting-a-team). In main chat, `@backend /park`,
`@backend /pause` and `@backend /quit` mean the same; every other `@team /command` of Wake's is refused,
since it is per-agent.

A Wake command typed as `@who /command` is done or refused whoever `who` is, as `/command @who` would be: a parked or ended agent, `@all`,
a team nobody is running on and a name nobody has are never sent to an agent as text. `@manager /command` is still a message to the
manager, except `/pause`, and a path or a quoted session name is not an agent's name, so its words stay yours.

One consequence: if you have your own `.claude/commands/resume.md`, Wake's `/resume` shadows it.

Note `/clear` **changes the session id**, which Wake tracks — the conversation continues under a new
id and the roster follows it.

`/timestamps` puts the time after an agent's name in main chat and a team's chat — `maya <> api · 2:14pm` — and
after `› you` on your own turn in a conversation, muted, and only where the head has width to spare: a head is
never cut for its time. Your own lines in main chat, the turn-ended markers, tool rows, notices, peer-message heads and `!cmd` rows carry none. A
message from another day reads `Tue 9:02pm`, from a week or more back `Dec 16 9:02pm`, and from another year `Dec 16 2025 9:02pm`. It is on by default, in the machine's own zone. Bare `/timestamps`
flips it, `/timestamps on` and `/timestamps off` say which, and a zone — `PT`, `MT`, `CT`, `ET` (or `PST`, `PDT`,
`EST` and the rest of the family, whatever the season), `UTC`, `GMT`, `local` for the machine's own, or an IANA name
such as `Europe/London` — sets the clock and turns it on: `timestamps on · PT`. The zone is the window's one clock,
so the done line, a loop's next run, the usage bar's and `/usage`'s resets, the usage warning, the "you left off here" time and `/away`'s title read in it too, and turning the times off leaves it be.
One setting for every pane in the window; the machine keeps it in `~/.wake/timestamps.json` for the next window.

## Pins and `/unpin`

An agent can pin one short line above your message box, for what you must not miss: a decision it needs from you, a blocker. It does it by
running `wake pin "<text>"` through its own shell (the note every agent starts with says so; `wake pin --clear` takes its own down). The newest pin is a
box in the agent's colour with `⚑` and its name in the top edge; older ones are one-row strips, three at most, and the rest fold into `⚑ +2 more`.
A note over three lines is cut with `… +4 lines`, and a click on it opens it whole, in place; another click folds it back. A `✕` at the right of
a pin, or `/unpin` (the newest pin this pane shows; `/unpin all` every pin it shows), dismisses it — for every window, since the daemon holds it.

A conversation shows its own agent's pins, a team's chat its members', and main chat everyone's; a channel or a lone `@name` narrows them as it narrows
the lines. An agent that has a pin wears `⚑` after its name in the sidebar, and main chat draws one muted line when it is pinned (`⚑ maya pinned: …`).
A pane too short for the box (under 11 rows) draws none and the strip says `⚑ 2 pinned`. An agent holds three pins and a fourth replaces its oldest.
Pins live in the daemon's memory only: parking an agent with `⌃C` keeps them, ending it takes them down, and quitting with `⌃Q` and reopening the fleet starts with none.

## `/since`, `/away` and `/sent` — catching up

`/since` is for main chat and a team's chat, after you have been away: it scrolls to the purple `you left off here · 3:25pm` rule
(main chat draws one above the first line that comes while you are away — the window blurred, or three minutes with no input at all: a key, a
click, the wheel, a drag or a paste) with two rows of what you had read above it, and a second `/since` from near the rule returns to the newest line. While
the rule is above the view and you have pressed nothing since it was drawn, the transcript's first row says so: `↑ 32 new since
3:25pm · /since jumps there`. Nothing new since you left: it says so and moves nothing.

`/away` opens a box over the composer: one row per agent that spoke since the rule, with the first line of its newest message (`asked you` after a question, `turn ended, nothing said` when a turn ended
without a word), an agent waiting on
you first (`⚠ rhea · waiting on you`), and the agents' talk among themselves as one row (`↪ 8 peer messages (luca→nora, …)`).
`↑↓` move, `↵` opens that agent, `l` goes to the rule, `esc` closes. It opens by itself when the window gets focus back after
being blurred three minutes or more, in main chat or a team's chat with nothing typed and nothing else open over it — never over
a draft. A terminal that sends no focus reports never gets that; the pointer row and `/away` still work. `WAKE_AWAY_AFTER` (a Go
duration such as `20s`) changes the three minutes.

`/sent` jumps to the last message you sent in the pane in front of you and, pressed again from where it left you, to the one before:
how you find your own last instruction in a pane the fleet has talked over since. Home is the same on an empty box.

## `/mcp` — an agent's MCP servers

Wake draws Claude Code's own MCP pages for one agent, read from its running session (matched against Claude Code 2.1.354, maintained by hand). `/mcp` opens them for the conversation you are in, or in main chat for the agent the roster has picked; `/mcp @who` and `@who /mcp` name another. A parked or ended agent has no servers running, and Wake says to `/resume` it first.

- **The list** groups the servers by where each is configured: project, local and user ones under a heading that names their config file, then plugin, claude.ai and managed ones, then `Other MCPs`, where a `--mcp-config` server lands. Names are sorted inside a group. Each row has a status mark, and the server's tool count once it is connected with tools, or `needs sign-in`.
- **A server's page** shows its `Status`, an `Issue` when claude reported an error, the `Command` it runs or its `URL`, its `Config location` and, once it is connected, its `Capabilities` (the tool count), then its actions.
- **The actions** follow Claude Code's and fit the server's state, in this order: `View tools` (connected, with tools; it opens the tool list and a tool's own page), `Re-authenticate` and `Clear authentication` (a connected or failed remote server, one reached by a URL, that has no static headers and is neither a claude.ai connector nor a `--mcp-config` server), `Reconnect`, `Disable in this project` and `Back`. A server that needs sign-in offers `Authenticate`, `Disable in this project` and `Back` instead (a `--mcp-config` one too). A claude.ai connector that needs sign-in offers `Reconnect`, `Disable in this project` and `Back`, and says it is signed in on claude.ai. A disabled server offers `Enable` and `Back`.
- **What an action does.** `Reconnect` closes the menu on `Reconnected to X.`, or stays on the page with `✘ Couldn't reconnect to X` and says why under `Issue`. `Enable` and `Disable` go back to the list. `Authenticate` and `Re-authenticate` sign in on Wake's own screen: a page shows the link, Wake opens your browser, and a paste box takes the redirect address if the browser's page shows a connection error (`c` copies the link, `o` opens it again, while the box is empty). Wake asks that one agent for its servers every two seconds while the page is open, for up to five minutes, and when the server reads connected the menu closes on `Signed in and connected to X.` and every other agent stuck on that server is reconnected. A sign-in you deny in the browser does not come back to Wake (the page says so); `esc` or `⌃C` stops waiting, and `⌃C` there parks nobody. `Re-authenticate` on a connected server signs it out first. `Clear authentication` signs the server out and closes the menu on `Authentication cleared for X.`
- **Keys.** `↑↓` move, `↵` selects, `esc` goes back a page and closes the menu from the list, `⌃C` closes it and parks the agent in front of you (in main chat, the one the roster has picked; on the sign-in page it stops waiting instead), and `⌃W` closes it along with the conversation it is over (over main chat, which no key closes, it does nothing; on the sign-in page, whose paste box is typed into, it does nothing either).

A headless session does not report a server's protocol version, whether it is signed in, its log, its resource or prompt counts, or a tool's description and parameters, so Wake draws none of them, and a tool's page says so. A `--mcp-config` server never offers `Re-authenticate` or `Clear authentication`: it is in no config file, as Claude's own pages treat it, and whether a session would sign one in is untested. Signing in needs a claude whose running session answers `mcp_authenticate` (seen on 2.1.358; the Agent SDK does not document it): on one that does not, the server's page shows claude's own `Unsupported control request subtype` line and there is no other route from Wake. `Config location` and the group headings come from the daemon: a fleet started on an older build shows them blank until `⌃Q⌃Q` and a reopen. Nothing is written to the agent, so nothing enters its context.

## `/usage` — the plan's limits and what each agent has used

A read-only box over the composer: the five-hour and weekly windows with when each resets, then every live agent with its
model, turns, tokens and context left, a fleet total, and tokens by model. `↑↓` and `⇞⇟` scroll, `s` sorts by tokens,
context left, turns or name, and any other key closes it (`⌃C` also parks). Opening it asks your own `claude` for its
`/usage` once, which costs nothing and takes a few seconds; nothing is written to any agent.

Tokens are claude's own totals for each agent's conversations (a fork counts from its branch point), as of that agent's
last finished turn, so a long turn in flight is not in its row yet; turns are counted since the fleet's daemon started. An
agent's row shows `—` until it has finished a turn, and the fleet total says how many it leaves out (`13 not counted`).
A row's tokens add input, output, cache read and cache write, as the Stats tab of claude's own `/usage` adds them for its
`Total tokens`, and the table under it splits them by model. Cache reads are usually most of an active agent's figure,
because every request re-reads its cached context, so the split is worth a look before a large figure is read as work
done. The letters are claude's, lowercase: `1.2k`, `44.0m`, `402.5b`.

`/usage @alex`, and a bare `/usage` typed in a conversation, highlights that agent's row and lists its models under it
the way claude's own `/usage` lists a session's, each model's counts apart with no total, e.g. `claude-sonnet-5-5: 2
input, 4 output, 19.3k cache read, 99.2k cache write`. Wake draws no dollar figure, because it does not read claude's.
A parked agent is not in the table, and `/usage @dee` says so while the sidebar still lists it. The
Session row says `no five-hour limit listed` when claude's `/usage` named none; claude leaves a limit out at times, so
that is what that reading listed and not a claim about the account. A login with no plan (an API key, or signed out)
shows the tables and says it has no limits.

## `/prs` — the fleet's pull requests and what GitHub says of them

A read-only box over the composer. In main chat it lists every agent's pull requests, in a conversation that agent's, and
`/prs @who` aims it at one. Wake knows a pull request from what an agent's own tools printed (a `gh pr create` result, for
one), so the list holds a PR an agent only read as well as one it opened; `d` hides a row of that kind.

Opening the box asks the fleet's daemon, once, to run `gh pr view` for each pull request. Rows fill in as the answers arrive:
the title, CI as passed over total (`✔ 5/5`, `✘ 4/5` when one failed, `◌ 2/6` while some run), the review (approved, changes
requested, review required), and whether it merges (`mergeable`, `blocked`, `conflicts`, `draft`, `merged`, `closed`). What
needs you comes first (checks failing, changes requested, a conflict), then approved and mergeable, then the rest waiting,
then drafts, and merged and closed ones last and dim. A pane under about a hundred columns draws each pull request as a
short record instead of a row. Nothing polls: `r` asks again, and a pull request merged or closed is never asked about again.

- **Keys.** `↑↓` move, `↵` opens the agent in a new column as a click on its sidebar row does, `o` opens the pull request
  in your browser (`open`, or `xdg-open` and then `wslview` on Linux), `r` asks again, `d` hides the row from this window
  (the list, the sidebar's row and the status bar; it comes back when the window is reopened, and nothing is written), `⌃C`
  closes it and parks the agent in front of you, and any other key closes it.
- **The cursor** is on the top row until you move it, so it stays on what needs you first while the answers sort the list; once
  you have moved it, it stays on the pull request you chose, wherever the list puts it.
- **`gh`.** The daemon runs it, with your login, from the `PATH` the fleet started with. With it missing or signed out the box
  says so and lists what the agents printed; run `gh auth login` and press `r`. `gh` is looked for on every ask, so `r` finds one installed into a
  directory already on that `PATH`; one in a directory that was not on it needs `⌃Q` and a new `wake`.
- **The sidebar.** A finished agent's `↗ PR #412` row takes one word once GitHub has answered for that pull request:
  `merged` or `closed` (dim), `checks ✘`, `changes`, `approved`, or else `review`. The daemon asks again at the end of the turn
  that printed the address (at most once per pull request in five minutes) and on every `/prs` and `r`; a merge made on
  GitHub afterwards shows at the next of those, never before.

## `/jump` — find an agent by name

```
/jump          the box, every agent in it
/jump blu      the same, with `blu` already typed
```

`⌃F` opens the same box from anywhere there is a composer: a filter line, a rule, and up to eight agents
under it, each with its colour, its team and what it is doing (its tool line, or `waiting for you`).
Type a few letters of a name — `blu` finds `web-blur` and `infra-blue-green` by the run of letters, and
`docs-bulk-upload` by the same letters further apart; a name's own start ranks first, then a run inside it, then its letters in order, and
within each anyone **blocked on you comes first**. With nothing typed the box is the fleet in attention order. `↑↓` move
(no wrap), the border counts what is above and below the window, and `↵` opens the cursored agent **in a new
column** exactly as a click on its sidebar row does. `⌃B` opens it below the focused pane (from a pane that is
already the bottom of its column it says so and the box stays up) and `⌃D` opens it in the focused pane,
never replacing main chat. `⎋` or a second `⌃F` closes it, and `⌃C` closes it and parks the agent in front of
you, as it does from every menu.

The box is a search box, so it owns the keyboard while it is up: a key it has no use for is swallowed rather
than moving the keys to another pane under it. It keeps the height it opened with as you type, and its
filter line edits like the chat box: `←` `→`, `Home` `End`, `⌥←` `⌥→` (or `⌥B` `⌥F`) by word, `⌥⌫`
deletes a word, `⌃U` and `⌃K` delete to either end. `/resume`'s search box does the same. It lists what the sidebar lists, so an agent parked in this run is there too; a session
parked in an earlier run is still `/resume`'s.

## `/search` — find words in any conversation

```
/search          the box, empty
/search staging  the same, with `staging` already typed and asked
```

`/jump` finds an agent by its name; `/search` finds what was said. It opens a box over the composer in the jump
box's shape: a filter line, a rule, and up to eight hits under it, each with the agent in its colour, how long
ago, and a window of the message with the words that matched marked (`›` begins something you said). Type
words and pause: the words are asked about a quarter of a second after the last key, not on every key, and
**every word must be in one message** (the first eight count), in any order and in any case. A query needs at least one word of two letters or more. The box fills
in as the conversations are read (`reading 7/31` in its top edge) and each conversation is read newest message first; it keeps an agent's newest twenty hits and says `newest of each agent` when it left some out.

What it reads is each agent's **current** conversation, as its pane shows it - one from before a `/clear` is
`/resume`'s - for every agent on the sidebar: live, blocked or parked in this run, the manager too. It looks at what
people wrote: your turns, the agents' replies and peers' messages, not tool calls or what they printed.
A fork's copy of what its source said is the source's hit, once. Nothing is indexed and nothing runs while the box is
closed: each ask reads the transcripts, newest message first, and stops at a change of the words, at `⎋` and at a
closed window. Transcripts can run to a gigabyte; the read holds a few megabytes of one at a time.

`↑↓` move (no wrap), and `↵` opens the cursored hit's agent **in a new column** as a click on its sidebar row does,
`⌃B` below the focused pane and `⌃D` in it. `⎋` closes the box and stops the reading, and `⌃C` closes it and parks
nobody. As the jump box does, it owns the keyboard while it is up and keeps its height as you type.

**Landing, and getting back.** The conversation opens on the message, whatever lies between it and now: the
daemon reads the transcript around it, the message and the ones that follow. A conversation opened this way is not
following the newest message, and says so in the line under it: `… newer messages not loaded - scroll down or
click here to jump to the newest`. Scroll down to its bottom, or click that line, and the pane reads the newest
page again - draft kept - and follows as ever; scroll up and older pages read in as ever. A message on a branch a
rewind abandoned is not in its conversation: the pane opens on the newest page, as a plain open does, and says the message is
no longer in it.

`/fork` is what `⌃F` was before it became the finder. It branches the conversation you are in, `/fork @alex` branches
that agent's from anywhere, and `@alex /fork` is the same aimed from main chat; see [chapter 5](05-forking.md).

## `/workflows` — a Workflow run, drawn by Wake

```
/workflows         every agent's runs, from main chat; this agent's, in a conversation
/workflows @maya   one agent's
```

A headless claude cannot draw its own `/workflows` menu, so Wake draws a view in the pane: the runs, then one run's
phases or its agents, then one agent's prompt, what it did (read off its own transcript on disk) and how it ended.
`f` filters, `x` then `↵` stops the run, and `s` saves its script as a command, in this project or for you. `p` then
`↵` asks the run's agent to **relaunch** a run that stopped or failed. Headless has no resume request, so this is one
ordinary message to that agent that has it call `Workflow` again with the run's id: the agents that had finished keep their
results, the rest run, and it costs that agent a model turn, which is why the cue names it
(`↵ ask otto to relaunch tally · any key cancels`). `p` is offered only for a run that ended stopped or failed, whose run id Wake could read and that you have not already
asked about. A busy agent is not refused: the message is written at once and read at its next tool boundary, as a typed one
is; a parked or ended agent is refused, with the usual advice. The relaunch is a new task under the same run id. Wake has
no pause and no per-agent stop or restart of its own, because headless refuses or ignores them; `p` asks the agent for a
new run instead.

## `/wake-help` — the list, inside Wake

```
/wake-help            every key, command and addressing form, then the shell verbs and flags
/wake-help park       the same, narrowed to the rows that mention "park"
```

It opens in the pane that holds the keys and replaces its body until you close it. Type to narrow it: every
word you type has to appear in a row, in either column, and a section with no row left disappears. `↑↓`, `⇞⇟`
and the wheel scroll, `⌫` widens, `⎋` closes, and a drag across it copies as anywhere else. While it is up it
owns the keyboard, as `/workflows` does, so `⌃C` is the one key that goes on to do its own work (it parks the
agent in front of you).

It is read-only and writes nothing, to the daemon or to an agent. What it lists is read from the build: the
keys from the table every binding is checked against, the keys a menu or card reads from the lines those menus
draw, the commands from the same tables the router decides by, and the shell section from what `wake help`
prints. The mouse is not in it, because there is no table to read it from; see
[chapter 3](03-keyboard.md#the-mouse).

Claude Code's own `/help` is not Wake's: a headless `claude` answers it that it is not available, and Wake
leaves the word alone, so `/help` still goes to the agent as typed.

## Completion — Wake finishes the word for you

Start a draft with `/` or `@` and a menu appears above the conversation with what could finish it.

```
/re          →   /resume
@al          →   @alex          a live agent
@src/ma      →   @src/main.go   a file, relative to that session's directory
```

| Key | Does |
|---|---|
| `⇥` `↵` | Take the highlighted one |
| `↓` `↑` (or `⌃N` `⌃P`) | Walk the whole list; it stops at each end |
| anything else | Narrows it — the menu follows what you type |

A flat menu (`@`, `/team`, `/resume`) draws as many rows as the pane has and scrolls under the highlight one row at a
time; a `/` menu scrolls by entry (below). Either way every match can be reached; the line under it says how many lie `+N above` and `+M below`.
Past 512 matches the rest are not kept: it adds `+K more - keep typing`. A directory with more than
512 entries lists the first 512 the filesystem returns and says `listing cut at 512 - keep typing`; as you type a
name it reads again for the names that begin with what you typed, so the one you want is offered wherever it sits.

`↵` takes the highlighted one, so a half-typed skill is completed instead of sent as it stands — unless
the word is already typed out exactly as offered (`/clear`), when `↵` sends it; the exact word is
listed first, so a longer skill that starts with it (`/team-onboarding`) does not take its place. A
word that matches nothing at all has no menu, and `↵` sends it as before. `⇥` over a `/` or `@` word
that nothing matches does nothing, as it does on any draft with no menu. The menu is
about the word **under your cursor**, so moving off that word closes it and hands `⌃N`/`⌃P` back to
the draft as line keys.

**The `/` list is real, not a guess.** Every `claude` session tells Wake its whole command set when it starts, in the handshake Wake opens it with, and again when each
turn starts — its own, every `.md` file in your `.claude/commands/`, and your Claude Code **skills**
(they ride in the same list) — so the menu shows what *that agent* actually answers to, with the
session's own commands and skills **first** and Wake's own commands after. A session that has not answered
yet (the moment after it starts, or a claude that refuses the handshake) has told Wake nothing, so you get Wake's commands and no more until it does.

**The `/` menu says what each one does.** A session's `/` menu is two columns, as Claude Code's is: the
name at the left and, from a third of the pane across (at least 18 columns), a line of words (two rows at most, cut with `…`),
a blank row between entries that have words, and the highlighted entry in purple with a `›`, the others muted. At most six entries with
words are drawn at once; `↓` and `↑` walk the rest and the key line still counts `+N above` and `+M below`.
A pane too short to show three full entries draws one row each, with no blank rows. The menu is drawn as tall
as its tallest window, so walking from long entries to short ones moves nothing above it. The words for
Wake's own commands are Wake's; for everything else they are the description the session gave, asked for
the first time you open a `/` menu on that session in this window, so a menu opened before the answer
shows the session's commands as names alone and they gain their words when it comes (Wake's own have theirs at once; a fleet on
an older daemon keeps names alone until `⌃Q⌃Q` and a reopen). In a conversation the words are that pane's agent's; in main chat
and a team's chat they are those of the agent a leading `@name` addresses, else the one the roster has picked. The `@` menus and the
`/team` and `/resume` menus are unchanged.

**The `@` list is names first, then paths**, which is the same order the router reads them in: a live
agent wins, and anything else is a file. Paths are relative to the session's own directory, one
directory at a time — `⇥` on a directory steps into it. A big directory is read up to 512 entries
and the menu says the listing was cut (typing reads it again for the names that begin with what you
typed, up to 512 of those). The names appear at once and the
paths a moment later, because the directory is read off the goroutine that draws: a file share that
has stopped answering costs you the file list and never the window.

**In main chat the agents you messaged come first, the newest first.** Start a message with `@` and the agents you
have sent something to are at the top, the one you messaged last first with the highlight on it, so `↵` or `⇥`
addresses it again. A team's group chat does the same. It counts when
you named it in main chat (`@cg-orch …`), when you sent anything in its own conversation, and when a `!cmd` was
delivered to it; a message to a team, to `@all`, or one with no `@name` (which goes to the manager) does not
count, and neither does a message that reached the whole fleet in open mention mode. With a few letters typed,
every agent you have messaged that matches them moves up, the newest first, and the others follow in their usual
order (`@cg` puts `cg-merge-agent` above `cg-orch` if you messaged `cg-orch` and then `cg-merge-agent`, and
a message to `alex` in between changes nothing). A name you typed out in full still goes first so `↵` sends it, and an
agent that is parked keeps its usual place and never moves up: the next one you messaged leads. Each window remembers
for itself while it is open; a new window starts in the usual order, and nothing is saved. A conversation's `@` menu and an `@` in the middle of a sentence are unchanged.

## `!…` — a shell line

```
!git status
!ls -la
```

Runs the line and shows you the output in the conversation you are in, then sends the command and its
output to that agent, as Claude Code's own `!` does — it reads them and answers. It is asked before
anything else, so `!ls` works in a conversation with an agent that has ended or is parked; that agent is
sent nothing, and a notice says so.

In main chat, `@name !git status` runs the line in that agent's directory, draws it in its thread, and
sends it there; `@team`, `@none` and `@all` are refused, because a shell line has one directory. A bare `!cmd`
in main chat runs where `wake` started and reaches nobody. Main chat draws the line as your own row and
folds what it printed under it — three rows and a `⤷ +N lines · ⌃E or click to expand` pointer, while
`… exited N` and `… timed out` stay drawn — and a reopened main chat draws it the same way.

Output is capped so a runaway command cannot fill your transcript, and there is a deadline — but the
deadline signals the whole process group rather than one pid, so a command that spawned children
does not leave them behind.

**This is not a terminal.** No interactivity, no TTY, no shell session that persists between
commands. It is one line, run, and its output.

## `@…` — addressing

In main chat, `@name` addresses one agent and `@all` addresses everybody. With no `@`, main chat
sends the message to the manager; only when no manager is running does it refuse the message and say
so — in a group chat with thirty members, "send to whoever" is not something you can mean.

`@` is overloaded exactly as in Claude Code: a live session name wins, and anything else — like
`@src/main.go` — is a file path and passes through as text, to the manager from main chat and to the agent in its
own conversation, which resolves it the way you are used to. A path has a `/` in it or starts with `.` or `~`;
a lone `@README.md` reads as a name and, in main chat, is held in the box. Wake completes both as you type them
(above) and shows you what it resolved to.

`@team` addresses everyone `/team <name>` has grouped under that name — a section heading in the
roster and the board, not a routing word you have to spell out per agent. An agent can be on any number of
teams: `/team backend` adds it to backend and keeps the teams it was already on, `/team leave backend` takes
it off that one, `/team none` off every one (`leave` and `none` are not team names). It is drawn in every
team's box, one row each, and counted once in `all · N`; `@backend` reaches every live agent on backend, an
agent on several teams once, and a park keeps its whole list, so a `/resume` puts it back on every one. A name typed with spaces —
`/team front end`, `/name foo bar` — is saved with hyphens (`front-end`, `foo-bar`), so it stays one
`@`-token.
