"""The words on the landing site: one entry per home-page section, with its clip's cut.
The features page's cards are cardcopy.py's and the keys page's rows keycopy.py's.
page.py lays them out; nothing here knows about HTML beyond the inline <code>."""

from collections import namedtuple

# glyph/who/label is the room's own grammar for attributing a line, which is
# what each section is headed in. The front page carries every shot, in this order; the
# features page's cards are cardcopy.py's.
Shot = namedtuple("Shot", "clip start dur glyph who label heading prose")

# One clip cut from a recording: start and dur are seconds into it.
Cut = namedtuple("Cut", "clip start dur")

# The friends on the usage bar: a short loop cut down to the bottom of the window,
# where the picker and the corner are. crop is ffmpeg's w:h:x:y in the
# recording's own pixels.
Friend = namedtuple("Friend", "clip start dur crop caption")

# Each page's <title> and its search-result description, kept short enough for a
# results page to show whole. The keys are the pages, in sitemap order.
META = {
    "index.html": (
        "Wake — run a fleet of Claude Code sessions as a group chat",
        "Run up to 50 Claude Code sessions as one group chat: @name messaging, team "
        "channels, a ⌃F agent finder and a sidebar that ranks agents by who needs you.",
    ),
    "features.html": (
        "Wake features — a group chat for your Claude Code agents",
        "More of what Wake does beyond the home page: questions answered in place, "
        "!cmd output the agent sees, team boxes, sidebar search, workflows, and "
        "parking and resuming.",
    ),
    "releases.html": (
        "Wake releases — release notes for every version",
        "What changed in each Wake release, the terminal for a fleet of Claude Code "
        "sessions, with the one-line installer.",
    ),
    "keys.html": (
        "Wake keyboard shortcuts — find a key by pressing it",
        "The keys for Wake's main chat and conversations, and what each one does. "
        "Press a key to find it, or search by word.",
    ),
}

# The clip whose poster is the share card (og:image), named here so a reorder of the front
# page cannot change it.
SHARE_IMAGE = "33-jump"

# Where in a clip's cut (seconds in) its poster is taken, for a clip whose
# three-fifths mark is not the frame that should stand for it. Names a clip in
# SHOTS and falls inside its dur.
POSTERS: dict[str, float] = {
    # The finder open over the whole fleet, the agents waiting on you ranked first:
    # the share card (og:image, named by SHARE_IMAGE below).
    "33-jump": 3.2,
    # Mid-drag: the agent's tag at the pointer and the drop zone outlined.
    "34-drag": 6.6,
}

SHOTS = [
    Shot(
        "37-mention",
        1.0,
        28.5,
        "●",
        "you",
        "main chat › @omar",
        "Mention one agent, and the chat shows only that agent. Open it, and it looks and works like Claude Code.",
        (
            "Start a message with <code>@omar</code> and main chat shows only omar's "
            "conversation: what omar has said, every broadcast that reached omar, what you have said to omar, and "
            "anything sent to or from omar. Use a team name instead and the chat shows that "
            "team's live members. Delete the name, or send the message, and the full chat "
            "returns. Select an agent in the sidebar with <code>⇧↓</code> and press "
            "<code>↵</code> to open it as a full one-to-one conversation, drawn the way Claude Code "
            "draws it, with the agent's own slash commands, the same rendering, and a status bar "
            "showing the branch, model, effort and remaining context."
        ),
    ),
    Shot(
        "24-teams",
        1.0,
        34,
        "▪",
        "backend",
        "maya · nora · alex",
        "Name a team. Talk to all of it.",
        (
            "<code>/team backend</code> adds an agent to a team you name. The sidebar draws each "
            "team as a box, and <code>@backend</code> reaches every live member at once, and only "
            "them. While your draft starts with <code>@backend</code>, main chat shows just "
            "that team's conversation. A team is a label, not a directory: agents in three "
            "repositories can be one team. An agent can be on several teams, and shows in each "
            "team's box; <code>/team leave backend</code> takes it off one. The manager can "
            "sort the fleet into teams and message a team too."
        ),
    ),
    Shot(
        "29-channels",
        1.5,
        34,
        "▪",
        "backend",
        "channel",
        "Pick a team. Main chat shows only them.",
        (
            "Every team heading in the sidebar is a channel. Put the cursor on "
            "<code>backend</code> and press <code>↵</code>, or click it, and main chat shows "
            "only that team's messages. Its box reads <code>main chat / backend</code>, still the "
            "main chat with the team after it, until you pick <code>all</code> or another "
            "team. The manager has a seat "
            "in every channel, so you can ask it from whichever one you are in. Inside a channel "
            "everything else works as usual: starting a draft with an <code>@name</code> narrows "
            "it further, <code>⌃A</code> shows the whole channel again, and messages are routed "
            "as before. A channel belongs to one window, so two windows can watch two teams."
        ),
    ),
    Shot(
        "03-broadcast",
        9.5,
        18,
        "●",
        "you",
        "main chat",
        "One message. Six agents.",
        (
            "<code>@all</code> sends your message to every live agent at once, one turn each, "
            "and the line under the message box says what that costs. They all answer in the "
            "same conversation, so a message that gives each agent its own piece of the work, "
            "as in this clip, keeps a fleet of fifty useful. A message with no address goes to "
            "the manager, not to everyone."
        ),
    ),
    Shot(
        "09-manager",
        13,
        15,
        "◐",
        "manager",
        "feat/rate-limit",
        "Tell the agents working on the api to…",
        (
            "Every fleet seats a manager, and a bare <code>wake</code> opens with the manager "
            "alone: ask it for agents and it starts them. It has only a few abilities on purpose: "
            "send messages, interrupt, start agents, and sort agents into teams. “Tell the agents "
            "working on the api” makes the manager list the fleet, decide which agents match from "
            "their labels, and message each one, using real tool calls against a real server, "
            "which is why the sidebar rows light up underneath it. When the agents already form a "
            "team, it messages the team in one call. Other Claude sessions know it as "
            "<code>manager-&lt;fleet&gt;</code>, and the end of that name is yours to choose."
        ),
    ),
    Shot(
        "38-sidebar",
        2.0,
        36.5,
        "✔",
        "pay-refunds",
        "api · refund gate",
        "The sidebar shows who is busy, who is waiting, and what each one started.",
        (
            "Every agent is a row in the sidebar, with its state beside its name: working, idle, "
            "waiting on you, or done. Whatever an agent starts shows up underneath it: a "
            "background shell, a subagent or a workflow. Here three idle agents are each sent a "
            "message and each starts a different kind of work. The rows leave as the work ends, "
            "and each agent is marked done once its work is over. The line under the chat counts "
            "how many agents need you, are working, are idle and are done."
        ),
    ),
    Shot(
        "10-board",
        1.0,
        23,
        "▪",
        "the fleet",
        "live tiles",
        "Fifty agents don't fit in panes.",
        (
            "<code>/board</code> is the overview: one row per agent with its state, its label and "
            "its latest line, grouped by team. <code>⇥</code> turns it into a wall of tiles, "
            "three across, showing every agent's live conversation at once. A fleet taller than "
            "the screen scrolls instead of shrinking the tiles, and the selection always stays in "
            "view. Both views are for looking only. The board is for triage, so it has only the "
            "keys for that: jump to an agent, park one, or leave."
        ),
    ),
    Shot(
        "05-blocked",
        0,
        23,
        "▲",
        "omar",
        "web · 429 client state",
        "The one that needs you, found for you.",
        (
            "Agents rank themselves by whether they need you. When one is blocked on a permission "
            "or a question, it moves to the top of the sidebar and turns amber without anyone "
            "watching for it. <code>⌃X</code> jumps to the next agent that needs you, wherever it "
            "is, and pressing it again goes to the one after. You answer in the pane that raised "
            "the question, with the turn that led to it still on screen, not in a pop-up covering "
            "everything."
        ),
    ),
    Shot(
        "34-drag",
        1.0,
        18,
        "○",
        "gw-timeouts",
        "drag to place",
        "Drag an agent out of the sidebar. Drop it where you want it.",
        (
            "Click an agent in the sidebar and it opens in a new column at the right-hand end. "
            "Press and drag instead and the agent's name follows the pointer as a small tag, with "
            "the spot where the pane will land outlined: dropped on the lower half of a pane that "
            "can still be split, it opens <em>below</em> that pane; anywhere else, in a new "
            "column. An agent that is already open is focused, never moved. <code>esc</code>, any "
            "other key, or letting go back over the sidebar cancels the drag, and "
            "<code>esc</code> does nothing else there, so it never interrupts the agent you are "
            "working with. In a window only one column wide, a click shows the agent in place of "
            "what is on screen instead of piling columns up off the edge."
        ),
    ),
    Shot(
        "33-jump",
        1.0,
        34,
        "●",
        "you",
        "⌃F · blu",
        "Find any agent in three letters.",
        (
            "<code>⌃F</code> opens a finder above the message box. Type a few letters of an "
            "agent's name, whether its start, a run inside it, or its letters in order, and the "
            "list narrows to the agents that match. A better match comes first, and among equal "
            "matches an agent waiting on you comes ahead of an idle one. <code>↵</code> opens the "
            "selected agent in a new column, as clicking its row does; <code>⌃B</code> opens it "
            "below the current pane and <code>⌃D</code> in it. An agent already on screen is only "
            "focused, never moved. <code>/jump blu</code> opens the finder with the letters "
            "already typed. To fork a conversation, use <code>/fork</code>."
        ),
    ),
]

# The friends on the usage bar: minor, so near the bottom of both pages.
FRIENDS_HEADING = "A friend on the usage bar."
FRIENDS_PROSE = (
    "Under the sidebar is the account's five-hour session usage, which Claude Code's "
    "<code>/usage</code> calls Current session, and a friend stands on it: Skip the tug, "
    "Ollie the otter, Bo the whale or Puff the pufferfish. <code>/friends</code> opens a "
    "picker that previews each one in the corner, and <code>↵</code> keeps your choice for "
    "this machine, or none. In Kitty, Ghostty and cmux the friend is a picture that moves "
    "while an agent works, and an idle fleet does no work to animate it."
)
FRIENDS = [
    Friend(
        "32-friends",
        1.0,
        16.5,
        "3200:440:0:1300",
        "<code>/friends</code>, its cursor previewing each friend in the corner. Filmed "
        "in a terminal without Kitty graphics, so these are the hand-drawn block sprites "
        "every other terminal draws, which keep still; the usage figure is the stand-in "
        "agent's, not a real account's.",
    ),
]
