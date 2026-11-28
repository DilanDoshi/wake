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
        "Wake is a terminal app for running up to 50 Claude Code sessions at once: one "
        "group chat, @name routing, team channels, a ⌃F agent finder and an "
        "attention-ranked roster.",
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
        "The keys for Wake's group chat and conversations, and what each one does. "
        "Press a key to find it, or search by word.",
    ),
}

# Where in a clip's cut (seconds in) its poster is taken, for a clip whose
# three-fifths mark is not the frame that should stand for it. Names a clip in
# SHOTS and falls inside its dur.
POSTERS: dict[str, float] = {
    # The finder open over the whole fleet, the agents waiting on you ranked first:
    # the share card (og:image is the first clip's poster).
    "33-jump": 3.2,
    # Mid-drag: the agent's tag at the pointer and the drop zone outlined.
    "34-drag": 6.6,
}

SHOTS = [
    Shot(
        "33-jump",
        1.0,
        34,
        "●",
        "you",
        "⌃F · blu",
        "Find any agent in three letters.",
        "<code>⌃F</code> opens a finder over the composer. Type a few letters of an "
        "agent's name — its start, a run inside it, or its letters in order — and the "
        "box narrows to the agents that match. A better match always comes first, and "
        "among equal ones an agent waiting on you comes ahead of an idle one. "
        "<code>↵</code> puts the cursored agent on screen in a new column, as a click "
        "on its sidebar row does; <code>⌃B</code> opens it below the pane you are in "
        "and <code>⌃D</code> in that pane. An agent already on screen is only "
        "focused, never moved. <code>/jump blu</code> opens the box with the filter "
        "typed. Fork has moved to <code>/fork</code> to make room.",
    ),
    Shot(
        "34-drag",
        1.0,
        18,
        "○",
        "gw-timeouts",
        "drag to place",
        "Drag an agent out of the sidebar. Drop it where you want it.",
        "Click an agent in the sidebar and it opens in a new column at the right end. "
        "Press and drag instead and its name follows the pointer as a small tag "
        "while the drop zone is outlined where the pane will land, to the cell: on the "
        "lower half of a pane that can still split it opens <em>below</em> that pane, "
        "anywhere else in a new column. An agent already open is focused, never moved. "
        "<code>esc</code>, any other key, or letting go back on the sidebar cancels — "
        "and <code>esc</code> is nothing else there, so it never interrupts the agent "
        "you are working with. In a window one column wide a click shows the agent "
        "in place of what is on screen instead of piling columns off its edge.",
    ),
    Shot(
        "24-teams",
        1.0,
        34,
        "▪",
        "backend",
        "maya · nora · alex",
        "Name a team. Talk to all of it.",
        "<code>/team</code> files an agent under a name you choose. The roster "
        "draws each team as a box, the board sets them apart under their own "
        "dividers, and "
        "<code>@backend</code> reaches every live member at once — only they "
        "receive it. A lone <code>@backend</code> in the composer narrows the room "
        "to the team's thread while you write to it. A team is a tag, not a "
        "directory: agents in three repos can be one team, and moving one is a "
        "single command. The manager can sort the fleet into teams and address "
        "one with its own tool.",
    ),
    Shot(
        "29-channels",
        1.5,
        34,
        "▪",
        "backend",
        "channel",
        "Pick a team. The room is theirs.",
        "Every team header on the roster is a channel. Put the cursor on "
        "<code>backend</code> and press <code>↵</code>, or click it, and the group "
        "chat shows only that team's messages, titled <code>backend</code> instead "
        "of <code>group chat</code>, until you pick <code>all</code> or "
        "another team. The manager has a seat in every channel, so you can ask it "
        "from whichever one you are in. Inside a channel the room works as it "
        "always does: a lone <code>@name</code> narrows further, <code>⌃A</code> "
        "widens back, and routing is unchanged. A channel belongs to the window, "
        "so two windows can watch two teams.",
    ),
    Shot(
        "03-broadcast",
        9.5,
        18,
        "●",
        "you",
        "the room",
        "One message. Six agents.",
        "<code>@all</code> reaches every agent in the room at once. They pick up "
        "their own piece of the work and answer in one thread — and they stay "
        "quiet unless they have something to say, which is the only reason a room "
        "of fifty is readable at all. An unaddressed message goes to the manager "
        "instead, deliberately: a manager told to report on the fleet by a message "
        "it also received has been given the same job twice.",
    ),
    Shot(
        "09-manager",
        13,
        15,
        "◐",
        "manager",
        "feat/rate-limit",
        "Tell the agents working on the api to…",
        "Every room seats a manager, and a bare <code>wake</code> opens with it "
        "alone — ask it for agents and it starts them. Its verbs are deliberately "
        "few: send, interrupt, spawn, and sort agents into teams. “Tell the agents "
        "working on the api” is the manager listing the fleet, deciding which rows "
        "match by their labels, and sending to each one — real tool calls against "
        "a real server, which is why the roster rows light up underneath them. "
        "When the agents are already a team, it addresses the team in one call. "
        "Other Claude sessions know it as <code>manager-&lt;fleet&gt;</code>, and "
        "the end of that name is yours.",
    ),
    Shot(
        "07-grid",
        1.0,
        38,
        "○",
        "priya",
        "cli · --rate-limit flag",
        "Mention one. Open one, and you're in Claude Code.",
        "<code>@priya</code> reaches one agent, and the reply comes back into the "
        "room. Open that agent and the conversation is the real thing: the same "
        "slash commands (the ones that session advertised, not a guess), the same "
        "rendering, and a status bar naming the branch, the model, the effort and "
        "the context left — each read back off the wire rather than assumed. Panes "
        "are columns, each splittable once — bounded on purpose — and an agent is "
        "placed by a key, a click, or a drag out of the sidebar. Wake is not trying "
        "to become a multiplexer; the group chat is the product and the panes are "
        "substrate.",
    ),
    Shot(
        "05-blocked",
        0,
        23,
        "▲",
        "omar",
        "web · 429 client state",
        "The one that needs you, found for you.",
        "Agents rank themselves by whether they need you. When one blocks on a "
        "permission or a question, it goes to the top of the roster and turns amber "
        "without anyone watching for it. <code>⌃X</code> jumps to the next agent "
        "that needs you, wherever it is — press it again for the one after. The ask "
        "is answered <em>in the pane that raised it</em>, with the turn that led to "
        "it still on screen, never in a modal thrown over everything.",
    ),
    Shot(
        "10-board",
        1.0,
        23,
        "▪",
        "the fleet",
        "live tiles",
        "Fifty agents don't fit in panes.",
        "<code>/board</code> is the overview: one row per agent with its state, its "
        "label and its own last line, sectioned by team. <code>⇥</code> turns it "
        "into a wall of tiles, three across, showing every agent's live transcript "
        "at once, shelved by team. A fleet taller than the screen scrolls instead "
        "of shrinking the tiles, and the selection always stays in view. Both views "
        "are view-only. The board is for triage, so it carries the triage verbs and "
        "nothing else: jump to one, park one, leave.",
    ),
    Shot(
        "08-fork",
        0.5,
        17,
        "○",
        "juno",
        "fork of maya",
        "Branch a conversation. Keep both.",
        "<code>/fork</code> forks the conversation you are in — <code>/fork "
        "@maya</code> forks that agent from anywhere: a new session that carries the "
        "conversation so far and works beside the original — a second approach "
        "without losing the first, and Wake says so as it opens: nothing the "
        "original does next reaches it. A fork is a snapshot made with Claude's own "
        "fork, the one way "
        "to branch that never leaves two processes writing one conversation, and "
        "<code>wake import</code> adopts a session you started by hand the same "
        "way.",
    ),
]

# The friends on the usage bar: minor, so near the bottom of both pages.
FRIENDS_HEADING = "A friend on the usage bar."
FRIENDS_PROSE = (
    "Under the roster sits the account's five-hour session usage — what Claude "
    "Code's <code>/usage</code> calls Current session — and a friend stands on it: "
    "Skip the tug, Ollie the otter, Bo the whale or Puff the pufferfish. "
    "<code>/friends</code> opens a "
    "picker whose cursor previews each one in the corner, and <code>↵</code> keeps "
    "it for this machine, or none. In Kitty, Ghostty and cmux the friend is a picture "
    "that moves while an agent works, on the same heartbeat as the working line, so "
    "an idle fleet schedules nothing."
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
