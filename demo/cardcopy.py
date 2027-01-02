"""The words of the features page: thirty-five cards in six groups, each a title and a few
plain sentences, seven with a small clip under them. page.py lays them out.

The prose is HTML only as far as the inline <code> and <a>. It describes what a reader sees
and does; the tapes and CLAUDE.md say what is true, but their phrasing stays out of here.
"""

from collections import namedtuple

from pagecopy import Cut

# cut: the clip shown small under the card, or None.
Card = namedtuple("Card", "title prose cut")

FEATURES_EYEBROW = 'features <span class="lbl">&lt;&gt; everything else</span>'
FEATURES_TITLE = "More of what Wake does."
FEATURES_SUB = (
    'The headline features are on the <a href="index.html">home page</a>. Here is the rest, '
    "with a short clip under the ones that are easier to see than to read. The "
    '<a href="keys.html">keyboard shortcuts</a> have a page of their own.'
)


def card(title: str, prose: str, clip: str = "", start: float = 0, dur: float = 0):
    return Card(title, prose, Cut(clip, start, dur) if clip else None)


# (slug, title, cards): a group is a section of the page, in this order.
CARD_GROUPS = [
    (
        "talking",
        "Talking to agents",
        [
            card(
                "A question gets answered where it was asked",
                "When an agent asks you a question, main chat shows one line saying so, "
                "and <code>⌃X</code> takes you to the question in that agent's own "
                "conversation. You answer there, step by step, with a last screen to review "
                "before anything is sent. A question that allows several answers shows boxes "
                "to tick. Once you answer, the line in main chat updates in place "
                "instead of leaving a stale warning behind.",
                "26-question",
                1.0,
                30,
            ),
            card(
                "Run it, and the agent sees it",
                "Type <code>!command</code> in a conversation and Wake runs it, shows the "
                "output, and passes both to that agent, which answers as it would to any "
                "message. From main chat, <code>@omar !sh statuses.sh</code> runs the "
                "command in omar's directory and sends the result to omar. A shell line has "
                "one directory, so it cannot go to a team or to everyone: Wake refuses and "
                "keeps your draft.",
                "30-bang",
                0.5,
                18.5,
            ),
            card(
                "Narrowing, tuned",
                "Main chat narrows to one agent while your draft starts with that "
                "agent's name, and to a team's live members when it starts with a team name. "
                "<code>⌃A</code> shows everything again while keeping that agent or team as "
                "the one you are writing to, and <code>/groupchat-filter off</code> switches "
                "the narrowing off as the default for this window.",
            ),
            card(
                "/fork",
                "<code>/fork</code> branches a conversation: a new agent starts with "
                "everything said so far, and the original is left as it was. Type it in a "
                "conversation, use <code>/fork @name</code> to aim it at one agent, or "
                "<code>@name /fork</code> from main chat.",
            ),
            card(
                "Rewind with esc esc",
                "With the agent idle and your message box empty, pressing <code>esc</code> "
                "twice opens a list of your earlier messages. Choose one to rewind the "
                "conversation to that point and, if you want, restore the files the agent "
                "edited with Claude Code's file tools since (changes made by shell commands "
                "are not tracked).",
            ),
            card(
                "Earlier messages with ↑ and ↓",
                "<code>↑</code> and <code>↓</code> bring back the messages you sent before, "
                "as in Claude Code. The history is read from the conversation itself, so it "
                "works after you reopen Wake and in conversations you never opened in this "
                "window.",
            ),
            card(
                "@ in a conversation",
                "Typing <code>@</code> in a conversation offers, in this order: the other "
                "agents in your fleet, your other Claude sessions on this machine, the "
                "subagent types you can ask the agent to use, and then files in the "
                "project, matched on a few letters.",
            ),
            card(
                "/clear in main chat",
                "<code>/clear</code> in main chat empties that window's view of it and "
                "is sent to no agent. When a chat reaches 3,000 messages, Wake also drops "
                "the oldest 1,000 from the window by itself, so a long-running main chat stays "
                "quick.",
            ),
            card(
                "Messages between agents",
                "When one Claude session sends a message to another, it appears in main "
                "chat as <code>↪ sender → recipient</code>, folded to three lines if it is "
                "long; click it, or press <code>⌃E</code> twice, to open it. A conversation shows "
                "the messages its own agent sends the same way, and a pasted look-alike is "
                "not mistaken for a real one.",
            ),
            card(
                "Tables that fit narrow panes",
                "When a table is too wide for its pane, Wake draws each row as a short list "
                "with one line per column (<code>Header: value</code>), as Claude Code does "
                "on a narrow terminal, instead of cutting words in half.",
            ),
        ],
    ),
    (
        "seeing",
        "Seeing the fleet",
        [
            card(
                "Every team is a box",
                "The sidebar draws each team as a box, with the team's name as its top edge "
                "and its agents inside. Agents with no team sit in a box of their own headed "
                "<code>no team</code>. A box is highlighted while its team's channel is the "
                "one showing, so you can tell which team main chat is on at a glance. "
                "<code>/team</code> adds an agent to a team and keeps the others it is on, "
                "so an agent on two teams stands in both boxes; <code>/team leave</code> "
                "takes it out of one. Clicking a team's name shows that team's channel. A team "
                "can also have a chat of its own, a pane that shows that team and nothing else: "
                "drag its name out of the sidebar, Shift-click it, or type <code>/chat backend</code>.",
                "36-boxes",
                1.0,
                25.5,
            ),
            card(
                "Search the sidebar in place",
                "Click the bar at the top of the sidebar and type a few letters of a name. "
                "The sidebar narrows to the matching agents, still grouped in their team "
                "boxes, and the bar counts what is left. <code>↑</code> and <code>↓</code> "
                "walk the matches; <code>↵</code> opens the selected agent in a new column, "
                "<code>⌃B</code> below the current pane and <code>⌃D</code> in it. After you "
                "open one the bar lets go but the filter stays, until you click the bar "
                "again and press <code>esc</code>. It matches names the same way "
                "<code>⌃F</code> does.",
                "35-search",
                1.0,
                19,
            ),
            card(
                "A workflow, drawn",
                "When an agent runs a workflow, it appears as one row under that agent, "
                "showing agents finished out of agents started. Press <code>↵</code> on it "
                "to open Wake's own view, since headless Claude Code cannot draw its "
                "workflows menu: the run's phases and agents, each agent's prompt, and what "
                "it did. From there you can stop the run or save its script as a slash "
                "command.",
                "14-workflow-view",
                0.5,
                27.5,
            ),
            card(
                "The task board",
                "If an agent uses Claude Code's to-do list, its checklist stays pinned above "
                "the message box and updates as the agent works. Older models have the list "
                "by default; for newer ones, set <code>CLAUDE_CODE_ENABLE_TODO_TOOLS=1</code> "
                "in your environment, which Wake passes through.",
            ),
            card(
                "/status",
                "<code>/status</code> shows one agent's details in a panel over the message "
                "box: its state, ids, model, effort, context use, permission mode, team and "
                "the Wake build. Nothing is sent to the agent.",
            ),
            card(
                "/usage",
                "<code>/usage</code> opens Wake's own usage panel over the message box: the "
                "account's five-hour and weekly limits and when each resets, every live "
                "agent's model, turns, tokens and context left with a fleet total (press "
                "<code>s</code> to sort), and tokens by model. <code>/usage @omar</code> "
                "opens it with omar's row highlighted and its models listed under it, the way "
                "Claude's own usage page lists them, without a dollar figure. It is read-only, and nothing is sent "
                "to any agent.",
            ),
            card(
                "/compact, drawn",
                "While an agent compacts its conversation, Wake shows a moving bar, then the "
                "token counts from before and after.",
            ),
            card(
                "Select and copy with the mouse",
                "Wake handles the mouse itself, so you can drag to select text, double-click "
                "a word or triple-click a line in main chat, in conversations and in "
                "most other views, and the selection is copied when you let go. Two places "
                "do not select: an agent's own row in the sidebar, where a drag moves the "
                "agent, and the search bar, where a press focuses it.",
            ),
        ],
    ),
    (
        "running",
        "Running a big fleet",
        [
            card(
                "Close the terminal, they keep working",
                "Press <code>⌃O</code> to start a detach and <code>↵</code> to confirm. Wake "
                "closes but every agent keeps running, and the line it prints gives the "
                "commands for that fleet: <code>wake --fleet &lt;name&gt;</code> brings the "
                "main chat back, rebuilt from Claude's own transcripts, and "
                "<code>wake --fleet &lt;name&gt; status</code> lists the agents from any "
                "shell. To stop on purpose, "
                "<code>⌃Q</code> twice parks every agent and quits. The next "
                "<code>wake --fleet &lt;name&gt;</code> brings the fleet back as you left it: "
                "idle agents stay idle, agents that were busy are told to carry on, the manager "
                "is always there, and <code>/resume</code> wakes any other agent you had "
                "parked by hand.",
                "11-leaving",
                1.5,
                19.5,
            ),
            card(
                "/quit and /login",
                "<code>/quit</code> ends one agent: it is interrupted, stopped, and "
                "everything it started is cleaned up, normally within a second or two. Its "
                "conversation stays on disk and <code>/resume</code> can reopen it. "
                "<code>/login</code> shows whether you are signed in and, if you are not, "
                "the command to run in a terminal.",
            ),
            card(
                "/pause",
                "<code>/pause</code> is <code>esc</code> for one agent or a whole team: "
                "<code>/pause @backend</code> stops every agent on the team that is mid-turn, "
                "and nothing is parked, ended or forgotten. Messages queued behind a turn "
                "stay queued, so each agent reads them next. An agent that is idle, parked "
                "or waiting on you for a question or a permission is left alone, and main "
                "chat says how many it paused and how many were waiting on you.",
            ),
            card(
                "Close a conversation, come back to your place",
                "<code>⌃W</code> closes a conversation and lets it go, so a window left open "
                "for days does not keep every conversation it ever showed. Open it again and "
                "Wake reads the transcript back: you land on the message you were on, with "
                "the rule marking what arrived while you were away, and the draft you had "
                "not sent, images included. Scroll to the top and it reads an older page, so "
                "scrollback reaches the start of the transcript. What only a live "
                "conversation shows, such as expanded tool results, is not redrawn. The window "
                "remembers your place for as long as it stays open.",
            ),
            card(
                "Find any session with /resume",
                "<code>/resume</code> opens a picker of your parked and past sessions that "
                "you can search by typing. A session you resume comes back under the name it "
                "had. Tick several with <code>⇥</code>, or every row the search shows with "
                "<code>⌃A</code>, and <code>↵</code> brings them all back at once; a fleet at "
                "its cap wakes every parked one and gives the slots that are left to saved "
                "conversations, and what is left stays in the picker, named.",
            ),
            card(
                "Named fleets",
                "<code>wake --fleet &lt;name&gt;</code> lets you run several separate "
                "fleets, and <code>wake fleets</code> lists them with their state: running, "
                "parked, crashed or stopped.",
            ),
            card(
                "/wake-name",
                "<code>/wake-name</code> renames the fleet you are in. Agents started before "
                "the rename can still reach it, and every open window shows the new name, "
                "including in its terminal tab title.",
            ),
            card(
                "Up to fifty",
                "<code>--max-agents &lt;n&gt;</code> limits a fleet to between 1 and 50 "
                "sessions at once, 50 unless you set it. It also applies to a fleet that is "
                "already running, and lowering it never stops an agent that is already "
                "running.",
            ),
            card(
                "The manager's name",
                "Claude sessions know each fleet's manager as <code>manager-</code> followed "
                "by the fleet's name. <code>@manager /rename ops</code> changes it to "
                "<code>manager-ops</code>, and <code>@manager</code> still reaches it.",
            ),
            card(
                "/color",
                "<code>/color</code> gives an agent one of seven named colours. Its messages "
                "in main chat, its message box and its sidebar row all use it, so you "
                "can tell agents apart at a glance.",
            ),
        ],
    ),
    (
        "trouble",
        "Keeping going through trouble",
        [
            card(
                "Usage limits, resumed",
                "When a usage limit stops agents, Wake resumes each of them once: when you "
                "sign in to a different account anywhere, or when the limit resets. The "
                "resume is labelled as Wake's own message, not as something you typed.",
            ),
            card(
                "A dropped connection, resumed",
                "If the Claude API becomes unreachable and a turn fails, Wake resumes the "
                "stopped agents once another agent's turn goes through or the network "
                "changes. It never retries on a timer.",
            ),
            card(
                "Budget and failover",
                "Start an agent with <code>--max-budget-usd</code> to cap what it can spend, "
                "or <code>--fallback-model</code> to name a model it switches to when the "
                "first is overloaded. Both matter more with thirty agents running at once "
                "than with one.",
            ),
        ],
    ),
    (
        "beyond",
        "Reaching beyond the fleet",
        [
            card(
                "--worktree and --add-dir",
                "<code>--worktree &lt;name&gt;</code> starts an agent in a new git worktree, "
                "which Wake creates and never removes. <code>--add-dir</code> lets an "
                "agent's tools reach an extra directory beyond its own; repeat it for more.",
            ),
            card(
                "/mcp, live",
                "<code>/mcp</code> opens Claude Code's own MCP menu for one agent, read from "
                "the running session: each server's status, with options to sign in, "
                "reconnect or enable it where they apply.",
            ),
            card(
                "Your claude.ai connectors",
                "Agents start with Claude's own handshake, so the connectors you have signed "
                "in to on claude.ai are available to the agents Wake starts, apart from the "
                "manager, and not only to sessions you run by hand.",
            ),
        ],
    ),
    (
        "keys",
        "Keys",
        [
            card(
                "Every key, one keystroke away",
                "<code>/wake-help</code> lists the keys Wake uses, every command it "
                "provides, the ways to address agents and the shell commands, in the pane "
                "where you typed it. Typing narrows the list, and "
                "<code>/wake-help park</code> opens it already narrowed. The list is read "
                "from the bindings Wake itself runs on, so it follows each release, and "
                'nothing is sent, so it costs no turn. The <a href="keys.html">keyboard '
                "shortcuts page</a> lists the main keys, with a search.",
                "31-wake-help",
                0.5,
                17.5,
            ),
        ],
    ),
]
