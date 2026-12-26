# Release QA — the live pre-release test

The brief a QA session follows on a release candidate. `/release-qa <sha>` points a session here
(`.claude/skills/release-qa/SKILL.md`); `docs/RELEASING.md` blocks the release on its report.

**What it is for.** `make ci` replays recordings and `make live` scripts the bugs already found
(`cmd/wake/livegate_*_unix_test.go`). This is the rest: a session that uses the candidate the way an
operator does, with a real `claude`, and **judges** what it sees. The v0.1.20 run found four bugs the
suite could not see (a rewind that left removed turns drawn, a take-back that still ran the line, a
rewind refused behind a local command, a first-prompt rewind that left the pane drawn). Each is now a
`make live` scenario; the next four are what this finds.

**Your job is to find and report bugs. Do not fix them**: no commits, no PRs, no pushes. A fixer is
spawned for each bug you report.

## Roles and reporting

- **The orchestrator** (the session that spawned you, or the owner) gives you the candidate's SHA and
  the previous tag, takes your reports, and decides who fixes what.
- **Report to it with `SendMessage`.** A **blocker** or **major** the moment you confirm it, so a fixer
  can start in parallel; everything else in the final summary.
- **The owner** waives or accepts. Only the owner waives a blocker or major (see *Pass bar*).
- **Start by replying with a plan in a few lines and the build's SHA.** Then go without waiting.

## Safety — non-negotiable

The owner's real fleet runs on `~/.wake`, and the owner's login and usage allowance are in their real
`HOME`. A QA run touches neither more than it must.

- **A fresh scratch `WAKE_SOCKET` per scenario, under `$QA_ROOT`.** Never `~/.wake`, never an inherited
  `WAKE_SOCKET` (a Wake session exports its own fleet's), never a path that climbs out of the root by a `..`
  or a symlink. `scripts/qa-start.sh` (every window) and `scripts/qa-wake.sh` (every `wake` call outside a
  window: `status`, `fleets`, `stop`) refuse all of these. **Never type a bare `wake`**: an exported
  `WAKE_SOCKET` does not survive from one tool call to the next, and the one you inherit is the owner's
  fleet. Put the socket on the same line: `WAKE_SOCKET=$QA_ROOT/s1/wake.sock scripts/qa-wake.sh status`.
- **`QA_ROOT` is under `/tmp`** (default `/tmp/wake-qa`; yours, not a symlink). Project directories,
  sockets, scratch HOMEs, the driver's files and the build all live there; put nothing outside it and the
  repo's worktree.
- **Use only the candidate's binary**: `$QA_ROOT/bin/wake`, a symlink to the build under test, first on the
  `PATH` both scripts give (so an agent's own `wake status` reaches it too), and required by them. Never
  `wake` on the owner's `PATH`, `~/go/bin/wake`, or any binary you did not build; never replace one.
- **Scrub the environment.** The scripts drop `ANTHROPIC*`, `CLAUDE*`, `CMUX*`, `WAKE_*` and the
  terminal-detection variables: an API key would bill, and a child-session variable stops transcripts being
  saved. They give back only `WAKE_SOCKET` (and `WAKE_NO_UPDATE_CHECK=1`), so a `WAKE_*` variable a scenario
  needs (`WAKE_TIMESTAMPS_FILE`, `WAKE_FRIENDS_FILE`, `WAKE_PROJECTS`) goes through the command itself, after the
  `--`: `scripts/qa-start.sh w1 200 50 "$QA_ROOT/proj/s1" -- env WAKE_TIMESTAMPS_FILE="$QA_ROOT/ts.json" wake new maya`.
  `qa-start.sh` checks that the candidate exists only when the command is `wake` itself, so with `env` in front,
  build `$QA_ROOT/bin/wake` first or the owner's installed `wake` is the one that runs.
- **Live turns need the real `HOME`**, because the login lives there. **Named-fleet verbs** (`wake fleets`,
  `--fleet`, `/wake-name`, `--max-agents`, a stop removing the fleet's directory) run in a **scratch
  `HOME`** (`QA_HOME=$QA_ROOT/home-x QA_NOSOCK=1`, which is refused without the `QA_HOME`): there is no
  login there, so no real turns, which costs nothing and is enough for them.
- **Models: Haiku 5.5, low effort**, `--model claude-haiku-5-5 --effort low`, and tiny turns (a word reversed
  by `rev`). *Standing choice pending the owner's confirmation; until then it is what the v0.1.20 run was
  approved for, and every other live test is Sonnet-only.* **Verify it from the transcripts** at the end:
  every assistant record names the model, bar claude's own `<synthetic>` resume-close.
- **The manager is started without `CLAUDE_CODE_SAFE_MODE`** (safe mode starts no MCP server, so it would
  have no tools): `wake manager --model claude-haiku-5-5 --effort low`. A bare `wake` takes no model flag.
  Ordinary agents may run with `QA_SAFE_MODE=1` (the scripts drop the caller's `CLAUDE_CODE_SAFE_MODE`, so it is
  asked for by name), except where you test `/mcp`.
- **A usage cap.** The five-hour bar under the roster is shared with every other session. Read it before each
  batch (it only moves when a turn's `rate_limit_event` lands). **At about 70% stop and tell the
  orchestrator; at 95% never continue.** Tiny turns cost almost nothing, so it is the other sessions that
  move it.
- **Do not touch the operator's login or MCP state**: no `/login`, `/reauth`, `claude mcp login`, Authenticate
  or `mcp toggle`. Viewing `/mcp` is fine.
- **No `make ci`, no `go test ./...`.** A targeted `go test -run` is fine. No `ScheduleWakeup` fallback timers.
- **Kill only PIDs you started, by literal PID**, then confirm with `ps -p`. No `pkill`, no `killall`: `ps`
  also lists the owner's own `claude` and `wake` processes.
- **Before any `wake stop`, run `scripts/qa-wake.sh status` on that socket as its own step and read it.**
  `stop` ends every agent and forgets the park book.
- **Never paste a raw claude frame** (an `init` is an environment dump: skills, plugins, paths) into a report.
  Cite a fixture and a line, or quote the screen.

### Set-up

```sh
export QA_ROOT=/tmp/wake-qa
python3 -m venv "$QA_ROOT/venv" && "$QA_ROOT/venv/bin/pip" install -r scripts/qa-requirements.txt
# From the main checkout, never from inside another worktree (it would nest):
git worktree add .worktrees/qa-<version> -b qa/<version>-live <sha>
(cd .worktrees/qa-<version> && go build -o "$QA_ROOT/bin/wake-<sha8>" ./cmd/wake)
ln -sfn "wake-<sha8>" "$QA_ROOT/bin/wake"        # the previous tag's build goes beside it as wake-<tag>
```

`wake --version` of a build made in a nested worktree can carry the main checkout's commit; the SHA under
test is the one you checked out (`git rev-parse HEAD` there).

### Driving a window

`scripts/qa-term.py` keeps a real terminal alive between your tool calls and reads the screen back as text;
`scripts/qa-start.sh` starts a window with the guards above.

```sh
# Shell state does not outlive a tool call: define t and S in each one.
t() { "$QA_ROOT/venv/bin/python" scripts/qa-term.py "$@"; }
S=$QA_ROOT/s1/wake.sock                        # a fresh directory per scenario
WAKE_SOCKET=$S scripts/qa-start.sh w1 200 50 "$QA_ROOT/proj/s1" -- wake manager --model claude-haiku-5-5 --effort low
WAKE_SOCKET=$S scripts/qa-start.sh w2 200 50 "$QA_ROOT/proj/s1" -- wake new maya --model claude-haiku-5-5 --effort low
t type w2 'run `echo ready | rev` in bash and reply with only its output'; t key w2 enter   # key: named keys only; text and letters are type
t wait w2 'ydaer' 60            # a string the prompt never typed; exit 0 on a match, 1 on timeout
t screen w2                     # the numbered screen;  t rect w2 X0 X1 Y0 Y1;  t grep w2 REGEX
t click w2 120 4 shift          # 0-based cells; shift|ctrl|both; drag, wheel, status, quit
WAKE_SOCKET=$S scripts/qa-wake.sh status
```

Read a pane with `rect`: `cut -c` on box-drawing text is bytes and lies. A pane's width is the window less the
sidebar, so count columns from the screen text. The caret is not in the screen buffer (Wake draws its own),
so probe which pane has the keys by typing a marker character and seeing whose composer receives it.
`t quit NAME` ends the client only: the driver goes with it, but the daemon and its agents stay until
`scripts/qa-wake.sh stop`.

## Coverage

Run `make live` on the candidate first (the release step does): its scenarios are scripted (they still depend on what
the model does, and say so when it does not) and are not repeated here. Then, in this order:

### A. Everything new since the last tag

```sh
git log --first-parent --oneline <last-tag>..<sha>          # every merge, so every PR
gh pr view <n> --json title,body                            # the intended behaviour
git diff <last-tag>..<sha> -- docs/notes/decisions.md       # each ruling, with its date
git diff <last-tag>..<sha> -- docs/notes/bugs.md            # each fixed bug: try it again
```

For each user-facing change run **the behaviour the PR describes and its nearest neighbour** (the thing it
most likely broke), on a live agent where a model is involved. Docs-only, test-only and CI-only merges need
nothing; say which you skipped. A change you cannot run in a pty goes on the human-only list below, never
silently dropped. Keep a table: PR, behaviour tried, result.

### B. The core journey (a regression check of everything before the tag)

1. **The manager first** (`wake manager --model claude-haiku-5-5 --effort low`, which opens no window), then a
   bare `wake` window on the same scratch socket, and ask the manager for a team of three on
   `claude-haiku-5-5` at low effort. `@name` routing, `@team`, open mention mode, `↵` sends, `⌃]` sends now.
2. **A conversation at full fidelity**: a permission ask card and a question card (ask the agent to use
   `AskUserQuestion`), `esc` interrupts, `esc esc` opens the rewind picker (restoring *code* on a git
   repository, too: it is automatable and has never been run), `↑` takes back a queued message.
3. **`!cmd`** in a conversation and `@who !cmd` in main chat.
4. **`/status`, `/mcp` (view only), `/wake-help`, `/friends`, `/workflows`, `/clear` in main chat**, and the
   `@` and `/` completion menus.
5. **`⌃C` parks, then `/resume`; `/park @team`, `/resume <team>`, `/quit @team`** (the question-card confirm).
   An agent on several teams.
6. **`⌃Q⌃Q`, then a bare `wake` on the same scratch socket reopens as left** (a hand-set socket names no
   fleet, so not `--fleet`): a working agent continues, an idle one stays idle, one parked by hand stays
   parked, with teams in the fleet (the `make live` scenario has a manager but no teams).
7. **`wake fleets`, `wake status --team <name>`, `/wake-name`, `--max-agents`**, and `wake stop` on your own
   scratch fleet (`scripts/qa-wake.sh status` first, as its own step). `fleets`, `--fleet` and `/wake-name`
   run in a scratch `HOME` (above): no login, so no turns.
8. **A new user's first launch**, in a scratch `HOME` with no login: the not-signed-in warning, and
   `wake setup-terminal` and `--check-clicks` in a pty (they print, and must write nothing unasked).

### C. `docs/live-testing.md`

Every check in it that a non-human can run. **Report any step that is stale as a doc finding.** List the
human-only ones for the owner (below) rather than skipping them silently.

## The human-only list

Hand the owner this list, trimmed to what the release touched. It cannot be run in a pty:

- Every key on real hardware: Terminal.app's `⇧`-arrows, `⌥`, `⌃Q` under `IXON`, a held `⌃O`, `⌃C⌃C` on a
  wedged terminal, the terminal restoring after a `kill`.
- Colour and legibility, glyph widths and friend art in each terminal, real window sizes, the last-read
  marker's feel.
- A real mouse and physical Shift- and Ctrl-clicks in cmux, Ghostty, Terminal.app, VS Code, iTerm2, Kitty,
  WezTerm, Alacritty (`wake setup-terminal --check-clicks` in each).
- A 15–30 agent hour for CPU, fan and battery.
- `/mcp` Authenticate (browser OAuth) and the claude.ai connectors.
- A real usage limit and `/login` elsewhere; Wi-Fi off and a closed lid.
- Real tab bars and tmux restoring the title on exit; blurred-window focus reports per terminal.
- The not-signed-in pin lifting after a real `claude auth login`; a real cmux window after `setup-terminal`.

## Report format

One entry per finding, sent as you confirm it:

- **Severity**: blocker, major, minor, cosmetic or doc.
- **Area** and the PR or ruling it belongs to, if any.
- **Repro**: exact steps, including the window size, which verb started it and the keys.
- **Expected vs actual.**
- **Screen evidence**: the rows, copied from `t screen` or `t rect`.
- **Suspected file or symbol**, if you looked.
- **Reproduces on the last tag?** Build it beside the candidate (`wake-<tag>`) and run the same steps. A
  regression and a long-standing bug are different decisions.

| Severity | Means |
|---|---|
| blocker | a crash or hang, data or a conversation lost, a fleet that cannot start, quit or stop, a process left behind, anything touching the real `~/.wake` or login |
| major | a documented feature wrong or unusable in the core journey, with no workaround |
| minor | wrong with a workaround, or an edge a user rarely meets |
| cosmetic | drawing, spacing or wording only |
| doc | a document says what is no longer true |

**The final summary**: pass or fail per area (A's table, B's eight items, C), every finding, the human-only
list for the owner, the usage the run consumed, **and confirmation of cleanup**:

- every fleet stopped (`scripts/qa-wake.sh status` first), every window ended (`t quit NAME`, which ends its
  driver), no `wake` daemon, driver or `claude` process of yours left (`ps -p` on each literal PID you
  started; the PIDs are in `$QA_ROOT/drv/NAME.pid`);
- `$QA_ROOT` removed, with its project directories, **after** the windows are ended: a driver outlives the
  directory that holds its files;
- the matching transcript directories under `~/.claude/projects` (the slug of `/private/tmp/wake-qa/…`) and
  `~/.claude/session-env/<id>` removed by literal path, `~/.claude.json` checked for a key naming `$QA_ROOT`,
  and `~/.wake/friends.json` and `~/.wake/timestamps.json` byte-identical to before (`/friends` previews without writing and `esc` cancels; `/timestamps` writes, so a run that tries it names `WAKE_TIMESTAMPS_FILE` under `$QA_ROOT`, as it would `WAKE_FRIENDS_FILE`);
- the worktree kept until the orchestrator says.

## The pass bar

**No blocker and no major, unless the owner waives it in writing.** Minor, cosmetic and doc findings do not
block a release; they are listed. The release's bump PR body carries the report's summary: findings by
severity, each waiver and who gave it, and the areas not run with the reason.

## Traps this run has met

- **Main chat and a conversation echo what you typed.** Wait for a string you never typed, one a command
  prints: ``run `echo KIWI | rev` in bash and reply with only its output``, then wait for `IWIK`. A wait on a
  word the prompt contains passes at once, and a model asked to reverse the word itself can get it wrong
  (Sonnet at low effort answered `WIKI` for `KIWI`).
- **`esc esc` with a prefilled draft clears the draft**; the rewind picker needs a second `esc esc`. The
  picker lists the newest prompt first and starts on it, so one `↓` is the *older* of two. A first `esc` in
  main chat with no agent selected raises a notice.
- **The take-back window is tiny** once claude has read a message (under 100 ms at a tool boundary). Hold the
  agent in a long foreground command (`ping -c 30 127.0.0.1`; a standalone `sleep` is refused) and type the
  line while it runs. If nothing is queued, `↑` is only prompt history: no marker, no notice. The proof of a
  real take-back is the `↩ took back a message to <agent>` line and a transcript with no record of the line.
- **`/new` pre-fills `@name `** in the box; `esc` clears it. Agent names must not be hex-only (`dee`, `a1`).
- **A notice hides another within a second** (last wins), and the `usage limit approaching` one is re-sent
  every turn: poll densely to catch the others.
- **`env -i` drops `USER`**, which makes `claude auth status` say signed out; scrub by name instead.
- **A killed daemon leaves its agents** as orphans until the next bare `wake` reaps them (status says
  `orphaned`). End a fleet with `scripts/qa-wake.sh stop`, never a signal.
- **zsh does not split an unquoted `$VAR` into words** (wrap a command in a script); BSD `sed -i` needs a
  suffix argument (use `perl -pi` or Python).
- **Wake draws what claude records**: after `esc` mid-answer the partial paragraph stays, because claude
  writes it before the interrupt marker.
