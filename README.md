# Wake

A terminal app for developers running many Claude Code sessions at once. 

**Current version:** 0.1.25 · **[Download the latest release →](https://github.com/DilanDoshi/wake/releases/latest)**

**Website:** [wake-landing-rouge.vercel.app](https://wake-landing-rouge.vercel.app/)

Wake puts your fleet in one chat. Main chat is the primary surface: `@name` an individual,
or broadcast to everyone. Agents stay quiet unless they're blocked or have something to report.
A roster ranks every agent by whether it needs you. Any agent opens as a full 1:1 conversation
at Claude Code fidelity.

**Wake is a Claude Code tool:** You get multi group chats, dm panes, status boards, and much more. The same `/commands`, the same `@file`, the same rendering as Claude Code to stay familiar to power users.


Wake never screen-scrapes. Every agent is a headless `claude` process in stream-json mode with a
Wake-assigned session id, and all state comes from structured JSON on stdout.

## Install

Wake runs on your own Claude Code, so `claude` has to be installed, signed in and on your `PATH`
first. Then paste this into a terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/DilanDoshi/wake/main/scripts/install.sh | sh
```

It downloads the latest build for your Mac or Linux machine from the
**[releases page](https://github.com/DilanDoshi/wake/releases/latest)**, checks it against the
release's checksums, and installs it to `~/.local/bin`. If that directory is not on your `PATH` it
offers to add it (Claude Code's own installer uses it, so it usually is already). It also tells you
if `claude` is missing, or installed but not signed in (`claude auth login`). Wake opens main chat
either way, and while claude is not signed in it pins `Claude Code is not signed in. Run claude auth
login in a terminal, or /login` on the notice row until you are.

**Upgrading:** `wake upgrade` installs the newest release over the one you have (a build older than
the verb upgrades by re-running the install line). Wake checks when main chat opens and again as you
use it, even in a window left open for days: a newer release is announced once a day and named at the
end of the strip (`↑ wake 0.1.9`), moving to a still newer one as it comes out, until you upgrade and
reopen. `WAKE_NO_UPDATE_CHECK=1` turns that off.
Fleets that are already running keep the old build until you `⌃Q⌃Q` and reopen them — see
[the lifecycle chapter](docs/user_manual/04-lifecycle.md#upgrading).

With Go 1.26+ you can instead run `go install github.com/DilanDoshi/wake/cmd/wake@latest`, which
puts `wake` in `$(go env GOPATH)/bin`. The binaries are not signed: one downloaded in a browser is
blocked by macOS until you run `xattr -d com.apple.quarantine <path-to-wake>`.

**Windows.** Wake does not run natively on Windows. It runs under **WSL2**: install Wake and Claude Code
inside the distro (Ubuntu, say), keep your projects in the distro's home rather than under `/mnt/c`, and use
Windows Terminal. [Getting started](docs/user_manual/01-getting-started.md#windows-wsl2) has the details.

**Your terminal.** Run `wake setup-terminal` once. It makes Shift+Enter a newline and Cmd+←/→ jump to
the start and end of a line (it writes the config for Ghostty, Kitty and Alacritty, and prints the steps
for iTerm2, VS Code, WezTerm and Terminal.app), and it says which **clicks** your terminal gives Wake: a
click, a drag, Shift-click and Ctrl-click. `wake setup-terminal --check-clicks` shows what really
arrives, by asking you to click, Shift-click, Ctrl-click and drag in a box. A terminal that keeps a click
for itself costs you nothing you cannot do another way: each click has a key that does the same, or, for
selecting text, your terminal's own selection ([the mouse](docs/user_manual/03-keyboard.md#the-mouse)).

## Getting started

```sh
cd ~/your-project
wake
```

That starts a daemon and opens **main chat** with one session in it: the manager, which anything you
type there without an `@name` reaches. Ask it for agents, or start one with `/new` in main chat or
`wake new` at a shell, which also opens its conversation for you. `⌃O` detaches and
leaves the fleet working — close the terminal entirely and they keep going. Run `wake` again to
come back.

**→ [The user manual](docs/user_manual/) — start at [Getting started](docs/user_manual/01-getting-started.md).**

## The keys

| | | | |
|---|---|---|---|
| `↵` send | `⎋` interrupt | `⎋⎋` clear draft | `⌃O` detach |
| `⌃C` park | `⌃Q⌃Q` quit & park all | `⇥` complete | `⇧⇥` permissions |
| `↑↓` prompt history | `⇧↑↓` pick agent or channel | `⇧←→` move focus | `⌃X` next blocked |
| `⌃D` open DM | `⌃Y` open right | `⌃B` open below | `⌃W` close pane |
| `⌃R` activity | `⇞⇟` scroll | `⌃E` expand | `⌃F` jump to an agent |
| `⌃T` mention mode | `⌃A` show all | `⌥↵`/`⌃J` newline | `⌃]` send now |
| `End` newest line | `Home` last message you sent | `⌃V` paste image | |

`↑↓` recall your previous prompts into the query bar (Claude Code's own history keys); `⇧↑↓` walk the
roster instead — including a conversation's running subagents in the right sidebar, a subagent's own nested under it — and `↵` or `⌃D`
opens the one the cursor is on. The roster's team headers are channels: `↵` or a click on one shows
only that team's thread in main chat, and `all`, the list's first row, shows everyone again. `⌃O` arms the detach and `↵` finishes it; a second `⌃O` cancels.
`⌃V` pastes the system clipboard's image as an `[Image #N]` chip, for a terminal that does not turn a copied image into a file path (a Mac, or Linux with `wl-paste` or `xclip` and a display); a clipboard with no image pastes its text, and `wake setup-terminal --check-paste` shows what your terminal does with each. While a completion menu is up, `⌃N`/`⌃P` walk it and `⇥` or `↵` completes. `⇥` does nothing else in main chat or a conversation; `⇧←→` alone move between panes.

Come back to main chat after being away (the window blurred, or three minutes with no input) and it says where you left off: a purple `you left off here · 3:25pm` rule above the first
line that came while you were away, and a row at the top while that rule is above the view, `↑ 32 new since 3:25pm · /since jumps there`.
`/since` takes you to the rule and, from there, back to the newest line; `/away` lists who said what since, blocked agents first, and
opens by itself when the window comes back after three minutes out. Scrolled back, a banner on the last row counts what is below:
`↓ 12 new below · 9 agents · scroll down, End or click here`. `End` on an empty box is the newest line; `Home` is the last message you sent
in the pane and, again, the one before (`/sent` is the same). All of it is this window's, kept in memory.

To get an agent on screen without walking the roster: `⌃F` (or `/jump [filter]`) opens a box where a few
letters of a name narrow the fleet, blocked agents first, and `↵` opens the agent in a new column (`⌃B`
below, `⌃D` in the focused pane). The box keeps its height as you type, and its filter edits like the chat
box (`←→`, `⌥←→` by word, `⌥⌫`, `⌃U`/`⌃K`), as `/resume`'s search does. A click on an agent's row in the right sidebar opens it the same way
(in a window under 120 columns it takes the place of the pane on screen), and you can drag a row out of
the sidebar and drop it where you want it: on the lower half of a pane it opens below that pane, anywhere
else in a new column, with `esc` to cancel; a Shift-click opens below the focused pane where your terminal
delivers one. The search bar at the top of the sidebar filters the roster in place as you type, and each
sidebar section is drawn as a box with its team as the top edge; the agents with no team have a `no team`
box under `all · N`, which counts the fleet and scrolls with the list; it is a group like a team, with a channel and a chat of its own (`/chat none`). `⌃F` used to fork a conversation; that is
`/fork` now.

A blocked agent's tool row opens with an amber `?` (a question shows the question itself, cut to the row), and a finished agent whose
turn printed the address of a pull request in its own repository, one it had not printed before, has `↗ PR #N` under its name until
it starts working again (it does not say whether the agent opened the PR or only looked at it; a goal or loop line takes its place, and a window that did not see the turn begin shows none).

A team's header can also be opened as a **chat of its own**, a pane that shows that team and nothing else (`group chat · backend`): drag the header out,
Shift-click or Ctrl-click it for a new column, or type `/chat backend`. A plain click on the header still picks the channel in main chat. `/new` typed in a team's chat starts the agent on that team.

A message to a working agent is read at its next tool boundary and listed above the box, one `⧗` row each (up to six, the oldest folding into `⧗ +N earlier queued`), until then; `↑` takes
queued messages back, and `⌃]` takes them back and sends them now, with your draft. In main chat or a team's chat the line you typed waits in the same kind of list (naming the agents that hold it when it reached several) and enters the chat when an agent reads it; `↑` and `⌃]` work on the lines there that no agent has read yet. On an idle
conversation with no draft, `⎋⎋` opens the rewind picker: restore the conversation, the code, or both.

Full reference: [Keyboard shortcuts](docs/user_manual/03-keyboard.md). Or type `/wake-help` in Wake: every key and
command it has, read from the build itself and narrowed as you type.

## Commands

```
wake                    start a new fleet, name it, and open it
wake --fleet <name>     open one that already exists, as `⌃Q` left it (a bare `wake` always makes a new one)
wake --max-agents <n>   run at most n sessions at once, 1 to 50 (50 unless set); also with new, attach, manager
wake --no-api-key       agents use your claude.ai login, never ANTHROPIC_API_KEY or ANTHROPIC_AUTH_TOKEN; also WAKE_NO_API_KEY=1; with new, attach, manager, fork, import
wake fleets             every fleet on this machine, and what each is: running, parked, crashed or stopped
wake new [name]         open a conversation with a new agent, with a name you choose
wake attach <who>       open a conversation with one already running, by name or id
wake fork <who> [name]  branch a conversation: a new agent with the same history so far
wake import [<id>]      list the claude sessions on this machine, or adopt one
wake setup-terminal     configure your terminal: Shift+Enter → a newline, Cmd+←/→ → line start/end; which clicks reach Wake (`--check-clicks` tests them); what ⌘V and ⌃V send with an image copied (`--check-paste`)
wake upgrade            install the newest release over this one
wake --version          which build you have
wake manager            start the manager from a shell (a fleet seats one by default)
wake status             what is running, and each agent's teams (`--team <name>`: one team's members)
wake pin "<text>"       for an agent: pin one line above your message box; --clear takes its own down
wake stop               stop every session and the daemon, forget what was parked, and remove the fleet — the most final verb
```

Flags on the verbs that start a session (`new`, `manager`):

```
--effort <level>          low | medium | high | xhigh | max
--model <model>           what it thinks with
--max-budget-usd <amt>    what it may spend
--fallback-model <m,m>    what it fails over to when a model is overloaded
--worktree <name>         run it in a fresh git worktree of that name
--add-dir <dir>           a directory outside its own its tools may reach (repeatable)
--debug-file <name>       per-session debug log, placed beside the socket
--debug <categories>      narrow those categories (refused without --debug-file)
--bypass-permissions      let ⇧⇥ reach bypass for this agent, with a confirm before plan and bypass (`new` and `/new`, refused on `manager`; it still starts in auto)
--cloud [<link>]          run it on Claude's cloud, or take up the session an address or id names (`new` and `/new`); with --env <id>, --instructions <path>, --save <dir> and --task <words> (--env and --instructions not with a link), and --title <word> with a link
```

### Inside main chat

**Slash commands**

- `/new` takes `--worktree`, `--add-dir`, `--debug-file`, `--debug`, `--max-budget-usd`, `--fallback-model` and `--bypass-permissions` too (`--effort` and `--model` are `/effort` and `/model`), and `--cloud` with its words.
- The other slash commands are `/resume`, `/park`, `/pause`, `/name`, `/task`, `/color`, `/team`, `/quit`, `/adopt`, `/mcp`, `/login`, `/reauth`, `/manager`, `/manager-stop`, `/board`, `/workflows`, `/status`, `/usage`, `/prs`, `/groupchat-filter`, `/groupchat-fold`, `/timestamps`, `/since`, `/away`, `/sent`, `/unpin`, `/wake-name`, `/wake-help`, `/jump`, `/search`, `/fork`, `/chat`, `/friends`, `/ping`, `/app`, `/home` and `/cloud`.
- `/effort` and `/model` configure the session they are addressed to. Bare, each opens a box over the message box in the jump box's shape: `/model` lists the models by version, each with the full id it sends beside it (Opus 5.6, Opus 5.5, Sonnet 5.6, Sonnet 5.5, Haiku 5.5, Fable 5.2), then `default` and `opusplan`; `/effort` lists claude's seven levels. The agent's current one is ticked and the cursor starts on it, typing narrows the list, and on `/model` what you typed is a last row, `as typed`, so a model released after your Wake needs no update. With an argument (`/model opus`, `/effort max`) the command reaches the agent as typed.
- `/jump [filter]` is `⌃F`.
- `/search [words]` finds words in any agent's current conversation, newest message first, in a box like the jump box: every word must be in one message, `↵` opens the agent in a new column on the message (`⌃B` below, `⌃D` here), and `⎋` stops the reading. The pane it opens is not following the newest message and says so in a `… newer messages not loaded` line; scrolling to its bottom or clicking that line goes back to the newest page.
- `/chat <team|none>` opens that team's chat, or the one for the agents with no team, in a new column (in a window under 120 columns, in place of the pane on screen); `⌃W` closes it, and a team with nobody on the roster has no chat to open.
- `/fork [@who]` branches the conversation you are in (`@who /fork` from main chat; a team is refused).
- `/quit` interrupts the agent as `esc` does, stops it and ends everything it started, within seconds, on a blocked agent too (its question is withdrawn, not answered no). The transcript stays for `/resume`, and `wake stop` interrupts first as well.
- `/park`, `/pause`, `/quit` and `/resume` take a team as well as one agent:
  - `/park @backend` parks every live agent on the team (one waiting on a question is left, and named).
  - `/pause @backend` stops the turn of every one that is mid-turn, as `esc` would (one waiting on you is left).
  - `/quit @backend` ends them after a confirm.
  - `/resume backend` wakes the parked ones.
  - Bare `/resume` opens a picker over the parked sessions and the conversations saved on disk: type to search, `⇥` ticks a row, `⌃A` ticks every row the search shows (again, takes them back) and `↵` brings the ticked ones back, or the cursored one with none ticked. A fleet at its cap wakes every ticked parked session (a wake is not a new one) and gives the slots that are left to the conversations saved on disk; the rest stay in the picker, named. A row with no directory cannot be ticked.
- `/wake-name <name>` renames the fleet you are in, so `wake --fleet <name>` and `wake fleets` know it by the new name. The agents already running keep reaching it, and every open window says so. A bare `/wake-name` says what the fleet is called. The unnamed fleet keeps its name.
- Every window titles its terminal tab with the fleet's name, retitles it on a `/wake-name`, and gives the shell its own title back when you leave.
- `/status [@who]` shows an agent's own facts — state, ids, model, context, effort, permission mode, team, builds, and what this window holds in memory — without sending it anything, the manager's included.
- `/prs [@who]` lists every agent's pull requests (a conversation's agent's, or `@who`'s), each with what GitHub says of it: CI as passed over total, the review, whether it merges. Your fleet's daemon asks once when the box opens (and again at the end of a turn that printed one of the agent's own repository's pull requests, at most every five minutes per pull request), by running `gh pr view` for each (so `gh` must be on the `PATH` the fleet started with and signed in), and `r` asks again; nothing polls. What needs you is first, merged and closed last. `↵` opens the agent, `o` the pull request in your browser, `d` hides one from this window. The sidebar's `↗ PR #412` row takes one word once GitHub has answered (`merged`, `closed`, `checks ✘`, `changes`, `approved`, or `review`); a merge made on GitHub shows at the next `/prs` or `r`.
- `/usage [@who]` is Wake's own read-only menu over the message box: the account's five-hour and weekly limits and when each resets, every live agent's model, turns, tokens and context left with a fleet total (`s` sorts), and tokens by model, in claude's own letters (`k`, `m`, `b`). `@who`, or a bare `/usage` in a conversation, highlights that agent's row and lists its models under it the way claude's own `/usage` does (input, output, cache read and cache write apart, without a dollar figure). Nothing is sent to any agent, and `/cost` still reaches one.
- `/mcp [@who]` draws Claude Code's own pages for one agent's MCP servers, read from its running session: a list grouped by where each server is configured, a server's page (its status, any error, the command it runs or its URL, its config location, how many tools it has), its tools, and each tool. A page offers what fits the server's state, in Claude Code's order: `View tools` (connected, with tools), `Re-authenticate` and `Clear authentication` (a connected or failed remote server, one reached by a URL, with no static headers, that is neither a claude.ai connector nor a `--mcp-config` server), `Reconnect`, `Disable in this project` and `Back`. A server that needs sign-in offers `Authenticate` (it signs in on Wake's own screen - the link, your browser opened, a paste box - and the menu closes once the server reads connected; it needs a claude that answers `mcp_authenticate`, seen on 2.1.358), `Disable in this project` and `Back` instead; a claude.ai connector, signed in on claude.ai, offers `Reconnect` instead of `Authenticate`; a disabled server offers `Enable` and `Back`. `Reconnect` closes the menu on `Reconnected to X.`, and a failure stays on the page and says why. `⌃C` closes the menu and parks the agent in front of you (in main chat, the roster's pick; on the sign-in page it only stops waiting). A fleet started on an older daemon shows no config location until `⌃Q⌃Q` and a reopen.
- `/ping [on|off|@who]` rings your terminal when you are not looking: when an agent starts waiting on you while this window is in the background (a desktop notification in iTerm2, Ghostty, cmux, WezTerm and Kitty, a bell in every other terminal and inside tmux, screen, zellij or an editor's terminal, naming the agent and counting everyone waiting), at most once a minute. `/ping @who` asks for one ping when that agent's current turn ends, whether or not the window is in front (refused for an agent that is not in a turn, and while ping is off). It is on by default, for this window only and never kept; `/ping off` switches both off and bare `/ping` says where it stands. A terminal that never says when its window loses focus is never pinged on its own.
- A `/` menu says what each command does, in two columns as Claude Code's does: the name, and from a third of the pane across (at least 18 columns) a line of words, cut with `…`, with a blank row between entries that have words. Wake's own commands say a line Wake wrote; claude's commands and your skills say the description their session gave, which the window asks for the first time a `/` menu opens (until it arrives they show as names alone). At most six entries with words are drawn at a time and `↑↓` walk the rest, and a pane too short for three full entries draws one row each. The `@` menus and the `/team` and `/resume` menus stay plain names.
- `@who /park`, `@who /quit` and every other command that takes an `@who` is done or refused whoever `who` is (a parked or ended agent, `@all`, a team at rest, a name nobody has), never sent to an agent as text; `@manager /cmd` is still a message to the manager, except `/pause`.
- A bare `/clear` typed in main chat or a team's chat is Wake's own: it empties that chat in this window and reaches no agent (conversations and `↑` history are kept). `@name /clear`, and `/clear` in a conversation, still clear that agent.
- Main chat also drops its oldest 1,000 messages itself whenever it holds 3,000, in this window only.
- Everything else you type is passed to the agent byte for byte.

**Addressing and teams**

- A plain line typed in a team's chat goes to every running member of the team once, as `@team …` does in main chat; `@none …` is the same address for the agents with no team (not the manager), and `/chat none` is their chat.
- In main chat and a team's chat, a draft that is only a mention (`@name`, `@team`, `@all`, `@manager`, an outside session's name) is held in the box, not sent, until words, an image, a `/command` or a `!cmd` follow it.
- A lone `@name` narrows main chat to that agent's thread, and a lone `@team` to its members'. `⌃A` widens it back to everyone while still addressing them, and `/groupchat-filter off` flips that default.
- What the manager sends an agent or a team is drawn in main chat as the manager's own line, `↪ manager → kit`, live and after a reopen, and never as a line of yours; a team send is one line per agent that got it. A narrowed thread holds what its agent read: a message you sent to several agents shows in the threads of the agents that received it, so an agent started afterwards shows none of it, and in a team's channel or a team's chat what the manager sent an agent shows when a member of the team read it. A turn from 1 October 2026 or later that is found in two or more conversations and that nothing vouches for (a manager's message to several agents from before this release, a script's, a multi-agent message of yours that `⌃]` resent on an older Wake) is drawn `↪ sender unknown → kit, lee`, never as yours.
- A leading `@"session name"` that names no agent in your fleet is relayed by the manager to that Claude session.
- When a message in main chat or a team's chat starts with `@`, the menu opens on the agents you have messaged, the newest first with the highlight on it, so `↵` or `⇥` addresses it again; the letters you type keep every one that matches above the rest.
- `/team <name>` adds an agent to an operator-named team — heading a roster/board section, addressed as `@team` — and keeps its other teams; `/team leave <name>` takes it off one and `/team none` off all. An agent on several teams is drawn in each team's box, and the manager can fan a message out to one with its own tool.
- An agent can see its team too: `wake status` prints each agent's `team <name>` (`--team <name>` lists everyone on one team), and every ordinary agent starts with a short note on how to ask.
- Claude sessions know each fleet's manager as `manager-<fleet>`, so managers of several fleets are told apart in Claude's own peer list (`@manager /rename ops` makes it `manager-ops`).
- The manager starts agents for you in any existing directory you have trusted in Claude Code (never your home folder itself, a hidden folder in it or a system directory; a directory the fleet already works in needs no check), says so in main chat when it starts one somewhere new, and can pick a spawned agent's model and effort when you ask it to.

**Shell commands**

- A `!cmd` typed in a conversation runs, and its output then reaches that agent as Claude Code's own `!` does.
- In main chat, `@name !cmd` runs it in that agent's directory and sends it there, and main chat folds what it printed under the line (three rows, `⌃E` or a click opens it).

**What you see**

- `/board` scrolls a fleet bigger than the screen (wheel, `PgUp`/`PgDn`, `Home`/`End`), three tiles across.
- An agent's name in main chat and in a team's chat, and `› you` on your own turn in a conversation, carries the time, muted: `maya <> api · 2:14pm`. `/timestamps` flips it, and `/timestamps PT` (or `ET`, `UTC`, `local`, an IANA name) sets the zone, which the done line, a loop's next run, the usage resets and the catch-up times read too. It is on by default, in the machine's own zone, and the machine keeps the setting.
- `/workflows` draws Wake's own view of a `Workflow` run, since a headless claude cannot draw its own: the run's phases and agents, each agent's prompt and what it did. `f` filters, `x` then `↵` stops the run, `s` saves its script as a command, and `p` then `↵` asks the run's agent to relaunch a stopped or failed run, which costs that agent a turn.
- When claude says it is busy with a turn Wake wrote nothing for (one a finished background shell started, or a background subagent still working after the agent's reply), the agent reads working: a working line, a working row, and one done line when claude says it is idle. Because it reads working, `esc esc` interrupts it instead of opening the rewind picker, a code restore and a fork are refused until it ends, and `/pause` interrupts it, which ended the subagent and its shell in a probe on claude 2.1.357. Wake asks claude for that word (`CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS=1`, unless the environment the fleet started in already names it, to any value); a claude that sends none reads as before.
- A long reply from an agent (more than about two dozen rows) folds to six rows in main chat and in team chats, under `⤷ +34 lines · ⌃E or click to expand · ⌃D open DM`; `⌃E` or a click opens it where it stands, and `/groupchat-fold off` turns every fold in main chat and team chats off in that window, so a long reply, peer message or command output draws whole (bare flips it).
- A long message one Claude session sends another (`↪ sender → recipient`) folds at three rows in main chat and in a conversation; `⌃E` or a click opens it. A conversation draws its own agent's sends the same way. The paragraph a sender's Claude Code appends once it has handled content others wrote is taken off the message; a muted `· may relay others' content` follows the line's head where the message is drawn whole (in main chat, a fold you have opened; in a conversation, any message short enough not to fold).
- `⌃W` closes a conversation and lets it go, and closes a `/mcp`, `/status`, `/usage`, `/prs` or workflows view that is over it in the same press (a box with a query being typed in it, such as the jump and search boxes or the resume and help search, keeps the key and closes nothing). Opening it again reads its transcript back and puts you on the record you were on, with the draft you had not sent; scrolling to the top reads an older page. A window holds about 3,000 events of one conversation (the oldest go 256 at a time), and a `… newer messages not loaded` banner offers a jump to the newest. A closed conversation is remembered by the window that closed it, for as long as that window stays open.
- A question that takes several answers draws `[ ]` boxes you tick with `↵`, the option's digit or space, and Next or Submit walks on.
- A table too narrow for its pane is drawn as records, `Header: value` a line, as Claude Code draws one.
- A conversation showing a question card scrolls as one page under the wheel. The wheel over the right sidebar scrolls a roster taller than its column, and over a query box a draft taller than the box.
- Once an agent reports it (or `/usage` is opened), the account's five-hour session usage is a bar under the roster (`session · ↻ 4:09pm`), and a friend sits on it — Skip the tug, Ollie the otter, Bo the whale or Puff the pufferfish. `/friends` picks one, or none, for this machine. `/usage` opens the whole picture.
- A message that opens with a skill (`/init-orch you are …`) is drawn as your own turn, whole, with the skill's name in the skill colour.
- A window the terminal reports as unfocused draws no caret and no focus colour, so it no longer claims "type here", and its animations (the working line's shimmer and spinner, the friend, the counting seconds) step about eight times a second (the spinner at its own speed) instead of twenty, which is most of what a window with agents working, left in the background, costs. Messages draw as they arrive; a refocus, or a key typed in that window, brings the fast steps back at once.
- A `/loop`'s wakeup is no longer drawn as your turn when a conversation is reopened.
- A subagent that hands its report back early says "finished" once.
- An agent can pin one short line above your message box by running `wake pin "<text>"` in its shell (the note every agent starts with says how; `wake pin --clear` takes its own down), for what you must not miss: a decision it needs from you. The newest pin is a box showing up to three lines of its note, up to three older ones are one-row strips, and the rest fold into `⚑ +N more`. Main chat shows everyone's pins, a team's chat its members', a conversation its own agent's, and an agent with a pin wears `⚑` after its name in the sidebar. A click on a pin's `✕`, `/unpin` (the newest pin this pane shows) or `/unpin all` (every pin it shows) dismisses it for every window. Pins live in the daemon's memory: a `⌃C` park keeps them, `⌃Q` and a reopen start with none.

**Usage limits and lost connections**

- A usage warning names its window, how full it is and when it resets: `! usage limit approaching · weekly 78% used · resets Wed 12am`, or `session 90% used · resets 3:40pm` for the five-hour window. Claude's own status word is not drawn.
- When a usage limit stops agents, Wake resumes each once — when you sign in to another account anywhere, or at the reset the limit named — and draws it as `↻ resumed after the usage limit`, never as your words.
- A resume on a login waits until `claude auth status` says the new login reads, since Claude's config file can name the new account before it can be used: while it says signed out Wake looks up to four times (at once, then after 2, 4 and 8 seconds) and resumes anyway 16 seconds after the fourth. Main chat tells every resume as it goes, whether a usage limit's, a lost connection's or a reopen's: `↻ resuming kit after the usage limit…`, then `↻ kit resumed after the usage limit` once the agent's own words arrive. A login's resume also says `↻ kit: the new login isn't ready yet - trying again in 1m` when it was not (or `… stopped trying until the next login or the reset`), and any resume says `… - and stopped again` when its turn failed another way.
- Main chat folds an agent's repeated resumes into one line (`×3`, how many times it was resumed; a try that failed is not counted), and main chat narrowed to one agent or team shows only that agent's own.
- A turn an unreachable API stopped (a lost connection, a machine asleep mid-reply) is resumed the same way once another agent's turn goes through or the network changes, drawn `↻ resumed after the connection came back` (first `↻ resuming … after the connection came back…`).
- While claude is still retrying one, the agent's working line says so (`⚠ API unreachable · retrying in 38s (attempt 3 of 10)`) and its roster row reads `⚠`.

**Leaving, signals and crashes**

- `⌃Q⌃Q` interrupts a turn in flight and parks it, and prints the words of any message an agent had not read yet as Wake exits. Its count says how many were already parked by hand: `Parking 4 agents (1 already parked)`.
- The next `wake --fleet <name>` (or `new`, `import` or `attach <who>` on that fleet) brings the fleet back as `⌃Q⌃Q` left it: main chat and the manager, and every agent that had taken a turn, under its name, colour and teams. A session that never took a turn has no transcript to resume, so it is not brought back and the window that reopens the fleet says so (`alex has no saved conversation to resume, so there was nothing to bring back`). An agent that was idle comes back idle and is sent nothing. One that was mid-turn is told `continue` and picks the turn up, drawn `↻ resumed after the fleet was reopened`. One you parked by hand that had taken a turn stays parked, a `▪` row, until you `/resume` it, except the manager, which every one of those verbs starts again. Panes and layout are not restored, and under `--max-agents` what does not fit stays parked.
- A SIGTERM or SIGINT to the daemon parks the fleet as `⌃Q⌃Q` does, and it comes back the same way.
- A fleet whose daemon crashed is parked by the next one but reopens empty, since a crash was not your choice, and so does one a build before 0.1.19 parked: `/resume` brings its agents back. `wake stop` is final, and nothing is reopened afterwards.

## Development

```sh
make build   # from source: ./bin/wake
make test    # the suite under -race
make lint    # golangci-lint
make quick   # build, lint and a cached plain suite, for iterating — not the gate
make cover   # the suite without -race, and the coverage gate: 80% per package
make live    # SPENDS MONEY: the real-claude release-gate scenarios on a scratch fleet; not a merge gate
make soak    # 20 fake sessions through a real daemon
```

`CLAUDE.md` is the source of truth for how this is built and why. Read it before changing
anything — most of the surprising decisions have an argument written next to them.

**Never run `wake` from this working tree without `WAKE_SOCKET` set.** The default socket is a
real fleet's. `make` targets are safe; a bare `go run ./cmd/wake …` is not.

## Notice

Wake is not affiliated with, endorsed by, or sponsored by Anthropic. Claude and Claude Code are trademarks of Anthropic.
