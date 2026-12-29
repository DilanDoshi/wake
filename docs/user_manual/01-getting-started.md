# 1. Getting started

## Install

Wake runs on your own Claude Code, so install that first and sign in
([Claude Code setup](https://code.claude.com/docs/en/setup)). Then:

```sh
curl -fsSL https://raw.githubusercontent.com/DilanDoshi/wake/main/scripts/install.sh | sh
```

That installs the latest release for your machine to `~/.local/bin`, checked against the release's
checksums, and offers to put that directory on your `PATH` if it is not there already. It tells you
if `claude` is missing or not signed in. `wake --version` says which build you have;
[chapter 4](04-lifecycle.md#upgrading) covers upgrading.

**Signed in, by any means.** A Claude account (`claude auth login`), an API key, a token or a cloud
provider all count; `claude auth status` says which one you have. If claude is not signed in, `wake`
still opens main chat, with `Claude Code is not signed in. Run claude auth login in a terminal, or
/login` pinned on the notice row at the foot. It goes by itself once you are signed in (a login in
another terminal, `/login` reporting you signed in, or any agent's turn going through), and a
notice that appears meanwhile shows over it for its moment.

## Windows (WSL2)

Wake does not run natively on Windows; it runs inside **WSL2**, as the Linux program it is there.
WSL1 is not supported.

- Install Wake **and Claude Code inside the distro** (Ubuntu, for instance), with the install line
  above and Claude Code's Linux install, so Wake starts the `claude` that lives there and shares its
  `~/.claude`.
- Keep Wake's own `~/.wake` (the default) and your projects on the **Linux filesystem** (`~/code`),
  not under `/mnt/c`: a Windows drive is slow, and does not reliably offer file locks, sockets or
  change notifications, which the daemon uses.
- **Windows Terminal** is the terminal to use. It keeps **Alt+Enter** for full screen, so type a
  newline with `⌃J`. It may keep Shift-click and Ctrl-click for itself;
  `wake setup-terminal --check-clicks` shows what arrives.
- A copy goes to the terminal as OSC 52. If nothing reaches the Windows clipboard, install
  `wl-clipboard` (`sudo apt install wl-clipboard`); Wake then copies through it as well. That needs
  a Wayland session, which WSLg provides.

## Set up your terminal

```sh
wake setup-terminal
```

Once. It does two things. It makes **Shift+Enter** a newline and **Cmd+←/→** jump to the start and end
of a line in the composer, which a terminal only does if it is told to send them: for Ghostty, Kitty
and Alacritty it shows you the lines, asks, backs the config file up and writes them (`--undo` takes
exactly those back), and for iTerm2, VS Code, WezTerm and Terminal.app it prints the steps. And it says
which **clicks** your terminal gives Wake — a click, a drag, Shift-click, Ctrl-click — what each is for,
and what to do for one it keeps for itself. At the end it offers to check them: you click, Shift-click,
Ctrl-click and drag inside a box, and it reports which arrived. `wake setup-terminal --check-clicks`
runs only that check and changes nothing. Wake mentions the verb once, the first time it opens on a
machine; [chapter 3](03-keyboard.md#the-mouse) has every click and every terminal.

## Your first agent

```sh
cd ~/your-project
wake
```

One command starts a background daemon and opens **main chat**, the group chat over your whole
fleet, with one session in it: **the manager**, on the roster as `manager-<fleet>`. Anything you
type in main chat without an `@name` goes to it, and it can start agents for you. Or start one
yourself, in main chat:

```
/new
```

That spawns a `claude` process and gives it a name from a 64-name pool. You will see it on the
roster, on the right, as a row like `sydney <> dev-5748`. The first half is the agent's handle —
what you type after `@`. The second half is its **task label**, read from the git branch checked
out where the session started, falling back to the directory name. Set your own with
`/task <what it is on>`.

Press `↵` on that row and the conversation opens. Type and press `↵` again. You are in Claude
Code: the same rendering, the same `/commands`, the same `@file` completion. `⌃W` closes the pane
and leaves you in main chat. Wake lets a closed conversation go, and opening it again reads it back from
Claude's own transcript: you land on the message you were on, under the rule that marks what arrived
while you were away, with the draft you had not sent still in the box. Scrolling to the top reads an
older page. What only a live conversation draws (the `✻ Compacted` line and expanded tool results) is not
redrawn, the `✻ … done` line comes back only if this window watched the turn end, and a streamed answer is
plain until its block finishes. This window remembers where you were for as long as it stays open.

`wake` starts no agent of its own because main chat is what it is a request about — you will be
running fifteen of these, not one. `wake new` is the verb that means *an agent, and put me in it*.

## The four things to know before your second agent

**1. Wake is not a terminal.** No PTY, no shell panes, no VT100. Wake talks to `claude` processes
over structured JSON; it does not pretend to be a multiplexer. `!cmd` runs a shell line, shows
you the output and hands both to the agent you typed it to, and that is the whole of it.

**2. The daemon outlives your terminal.** Agents are children of a background daemon, not of your
shell. `⌃O` closes Wake and leaves everything running. Close the terminal, shut the laptop lid,
come back tomorrow, run `wake --fleet <name>` — the work is done and waiting.

**3. Every agent starts in `auto` permission mode.** It will act without asking for most things, and
ask you when it genuinely needs a decision. `⇧⇥` cycles it — `default` → `acceptEdits` → `plan` →
`auto` — for the agent the roster has selected (an agent started with `--bypass-permissions` also walks `bypass`; see [chapter 6](06-commands.md)). Auto mode is Claude Code's, and it is not offered on
every account or model. Claude Code's own documentation says that where it is not, the session starts
in `default` instead, in which case each tool use arrives as a question card you answer (its page on
permission modes has the rules; Wake has not yet seen this happen on an account without auto mode).

**4. A name is not an address.** Names are for you. Wake routes on session ids internally, and a
name is released when its session ends and may be reissued to somebody else.

## A second agent

```sh
wake new                 # a name from the pool
wake new backend         # a name you choose
```

Both open a conversation with the new agent and put it in main chat with the others.

You can also start one without leaving Wake: `/new [name]` in the composer spawns an agent from
inside main chat, and takes the spawn flags too — `/new backend --worktree fix-42 in ~/api`.

## Finding your way back

```sh
wake --fleet <name>      # reopen a fleet you already have, as you left it
wake fleets              # list every fleet on this machine, and what each is
wake attach sydney       # open one conversation by name
wake attach 6c246eb1     # or by the first few characters of its id
wake status              # what is alive, without opening anything
```

The thing to know: a bare `wake` starts a *new* fleet each time and names it, so it is no longer the
way back. `wake --fleet <name>` reopens one you already have (after a `⌃Q⌃Q`, as you left it; see [chapter 4](04-lifecycle.md)), and `wake fleets` lists them with what each
is: running (and on which build), parked, crashed (`wake --fleet <name>` recovers its sessions) or stopped
(`wake stop --fleet <name>` removes it). On a
fresh machine with nothing running, a bare `wake` is still the right first command — it makes your
first fleet and starts its manager.

Each Wake window titles your terminal's tab with the fleet's name, so a tab says which fleet it is.
When you leave, the shell gets its own title back, in terminals that keep a title stack (most do;
WezTerm and Terminal.app are not known to).

## Stopping

Read [chapter 4](04-lifecycle.md) before you stop anything, because the four ways to stop are
genuinely different, and two of them end an agent for good. The short version:

- **`⌃O`** — you leave, they keep working.
- **`⌃C`** — park the agent in front of you. Recoverable with `/resume`.
- **`⌃Q⌃Q`** — park everything and quit (the first `⌃Q` arms, the second confirms). Next `wake --fleet <name>` brings the fleet back as you left it.
- **`/quit`** — end the conversation you are in and what it started. The live agent is gone; its transcript stays, and `/resume` can reopen it.
- **`wake stop --fleet <name>`** — end the fleet, forget what it had parked, and remove its directory. **Not recoverable** as a fleet; the transcripts stay for `/resume`.

## Where your conversations actually live

Claude writes every session to `~/.claude/projects/<directory>/<session-id>.jsonl`. Wake stores
almost nothing of its own — a roster and a park book. That is deliberate: Wake can
crash and lose nothing that matters.

It also means a session is located **by the directory it started in**. That is why a forked or
woken agent always runs where its parent ran, and why moving directories is not something you can
do to a running session.
