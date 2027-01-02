"""The words of the keys page, one row per shortcut: what it is called and what it does.

keys.py reads which keys exist from Wake's source; the words here are the site's own.
"""

from collections import namedtuple

# show: the chips as drawn; seqs: each way to press it, a tuple of chords (esc esc is one).
KeyRow = namedtuple("KeyRow", "show seqs name desc")

KEYS_TITLE = "Keyboard shortcuts."
KEYS_SUB = (
    "The keys for main chat and for a conversation, and what each one does. "
    "The menus inside Wake have keys of their own; <code>/wake-help</code> lists them."
)

# Keys the page lists that are not a legend glyph: the newline keys and the emergency
# exit (keys.py pins both in the Go source), and esc pressed twice, which the legend's
# one esc entry covers.
KEYS_BEYOND_THE_LEGEND = ("⌥↵", "⌃J", "⌃C⌃C", "esc esc")


def key(show, name, desc, *seqs):
    """One row; each of seqs is one way to press it (a tuple of chords)."""
    return KeyRow(tuple(show), tuple(seqs), name, desc)


KEY_GROUPS = [
    (
        "Sending",
        [
            key(
                ["↵"],
                "Send",
                "Sends your message. If the message box is empty, opens the agent or "
                "channel the sidebar is on.",
                ("↵",),
            ),
            key(
                ["⌃]"],
                "Send now",
                "Takes back the messages you queued while the agent was working and "
                "sends them together with your draft, right away.",
                ("⌃]",),
            ),
            key(
                ["⌥↵", "⌃J"],
                "New line",
                "Starts a new line in your message instead of sending it.",
                ("⌥↵",),
                ("⌃J",),
            ),
            key(
                ["⌃V"],
                "Paste image",
                "Pastes the image on your clipboard into your message as an [Image #N] "
                "chip. With no image on the clipboard, it pastes the clipboard's text.",
                ("⌃V",),
            ),
            key(
                ["esc"],
                "Interrupt",
                "Stops the turn the agent is working on.",
                ("esc",),
            ),
            key(
                ["esc esc"],
                "Clear or rewind",
                "Clears your message. If the agent is idle and the box is already empty, "
                "opens a picker to rewind the conversation to an earlier message.",
                ("esc", "esc"),
            ),
            key(
                ["↑↓"],
                "Earlier messages",
                "Brings back messages you sent before. In a message of several lines the "
                "arrows move the cursor instead, and ↑ takes back messages you have queued.",
                ("↑",),
                ("↓",),
            ),
            key(
                ["⇥"],
                "Complete",
                "Completes the / or @ word you are typing. In main chat or a conversation it "
                "does nothing else; ⇧← and ⇧→ step between panes.",
                ("⇥",),
            ),
            key(
                ["⇧⇥"],
                "Permission mode",
                "Cycles the selected agent's permission mode, in the same order Claude "
                "Code uses.",
                ("⇧⇥",),
            ),
            key(
                ["⌃T"],
                "Mention mode",
                "Switches how an @name works: reaching only that agent, or reaching the "
                "whole fleet with one turn each.",
                ("⌃T",),
            ),
            key(
                ["⌃A"],
                "Show all",
                "After an @name or @team has narrowed main chat, shows every "
                "agent's messages again. Press it again to narrow.",
                ("⌃A",),
            ),
        ],
    ),
    (
        "Finding and moving",
        [
            key(
                ["⌃F"],
                "Find an agent",
                "Opens a search box. Type a few letters of an agent's name, then ↵ opens "
                "it in a new pane, ⌃B below, or ⌃D in this pane.",
                ("⌃F",),
            ),
            key(
                ["⇧↑↓"],
                "Pick an agent",
                "Moves the sidebar's cursor over the agents and team headings.",
                ("⇧↑",),
                ("⇧↓",),
            ),
            key(
                ["⇧←→"],
                "Move between panes",
                "Moves typing to the pane beside this one.",
                ("⇧←",),
                ("⇧→",),
            ),
            key(
                ["⌃X"],
                "Next blocked agent",
                "Jumps to the next agent that is waiting for an answer from you.",
                ("⌃X",),
            ),
            key(
                ["⌃R"],
                "Activity sidebar",
                "Shows or hides the activity sidebar.",
                ("⌃R",),
            ),
            key(["⇞⇟"], "Scroll", "Scrolls the pane by a page.", ("⇞",), ("⇟",)),
            key(
                ["End"],
                "Newest line",
                "Jumps to the newest line of the pane. Only with nothing typed: with a draft it moves the caret.",
                ("End",),
            ),
            key(
                ["Home"],
                "Last message you sent",
                "Jumps to the last message you sent in this pane, and again to the one before. Only with nothing typed.",
                ("Home",),
            ),
            key(
                ["⌃E"],
                "Expand",
                "Opens what the pane has folded away, such as tool results and long "
                "messages. It takes three presses: in main chat, replies first, then "
                "messages between agents too, then everything folds back; in a "
                "conversation, messages between agents first, then tool output too, "
                "then everything folds back.",
                ("⌃E",),
            ),
        ],
    ),
    (
        "Panes",
        [
            key(
                ["⌃D"],
                "Open here",
                "Opens the selected agent's conversation in the focused pane.",
                ("⌃D",),
            ),
            key(
                ["⌃Y"],
                "Open to the right",
                "Opens the selected agent in a new column.",
                ("⌃Y",),
            ),
            key(
                ["⌃B"],
                "Open below",
                "Opens the selected agent below the focused pane.",
                ("⌃B",),
            ),
            key(
                ["⌃W"],
                "Close pane",
                "Closes the open conversation; opening it again in this window puts you back where you were. Main chat stays.",
                ("⌃W",),
            ),
        ],
    ),
    (
        "Leaving",
        [
            key(
                ["⌃C"],
                "Park",
                "Parks the agent in front of you. /resume brings it back.",
                ("⌃C",),
            ),
            key(
                ["⌃O"],
                "Detach",
                "Starts a detach, which closes Wake while every agent keeps working. "
                "Press ↵ to confirm, or ⌃O again to cancel.",
                ("⌃O",),
            ),
            key(
                ["⌃Q"],
                "Quit and park all",
                "Parks every agent and quits. Press ⌃Q a second time to confirm.",
                ("⌃Q",),
            ),
            key(
                ["⌃C⌃C"],
                "Emergency exit",
                "If Wake stops responding, closes it at once. Every agent keeps running.",
                ("⌃C", "⌃C"),
            ),
        ],
    ),
]
