# 3. Keyboard shortcuts

Every key Wake binds, and nothing else. Wake keeps a canonical list of its bindings, and a test
parses the key handler against it and requires an exact match both ways, so a key with no entry and
an entry with no key are each a build failure. Wake no longer draws an always-on hint row, though —
the permission mode lives in the status bar, and the only thing under the composer is a safety
**cue** while a key is *armed* (the lifecycle keys below). **This page is not in that enforcement
loop** — it has drifted behind the bindings before — so what it promises is weaker and worth stating
plainly: every key here is one the library names and the terminal sends. Whether your particular
terminal sends it is [chapter 7](07-troubleshooting.md) and `docs/live-testing.md`.

**Wake draws this list for you.** `/wake-help` opens every key, every command and the addressing forms in
the pane that holds the keys, read from the same bindings and command tables the build runs on, and a test
fails when a key or a command has no line in it. It lists the keys that exist only while a menu, a card or a
view is up, which this page mentions only in passing. Type to narrow it (`/wake-help park` starts narrowed), `↑↓` `⇞⇟` or the wheel
scroll, `⎋` closes. This page stays the longer account — the reasons, and the keys that are deliberately
absent — and is not drawn from the bindings.

## Talking

| Key | Does |
|---|---|
| `↵` | Send |
| `⎋` | Interrupt the current turn — safe on a blocked agent, no respawn |
| `↑↓` | Recall your previous prompts into **this** pane (Claude Code's own history keys; a conversation opened again after `⌃W` has the ones it holds again), on an empty or single-line draft; on a multi-line one they move the query cursor between its lines. `⌥` held does the same — it is not a separate binding. With messages queued to a working agent, `↑` takes them back into the draft instead (the list above the box says so: `↑ take back · ⌃] send now`); in main chat or a team's chat it takes back the lines you typed there that no agent has read yet, which wait in that chat's own list until an agent reads them |
| `⌥↵` `⌃J` | A newline in the draft, rather than sending it |
| `⌃]` | **Send now** to a working agent: takes your queued messages back and sends them with the draft as one message, which moves a running Bash command to the background and is read in the same turn. In main chat or a team's chat, with an empty box, it hurries the agents holding a line you typed there |
| `⎋⎋` | Clear a conversation's draft — the first `⎋` interrupts *and* arms, the second clears. On an **idle conversation with no draft**, that second `⎋` opens a rewind picker to an earlier prompt instead — restore the conversation, the code, or both; restoring code previews the files first and takes `↵` twice |
| `⇞` `⇟` | Scroll the pane with the keys |
| `End` | Jump to the pane's newest line and follow it again — on an **empty box**; with a draft it moves the caret to the end of the line |
| `Home` | Jump to the last message **you sent** in this pane (main chat, a team's chat or a conversation); again, to the one before it — on an empty box; with a draft it moves the caret to the start of the line. `/sent` is the same jump as a command |
| `⌃E` | Expand what the pane folded, in steps, and fold it again on the third press — in main chat, agents' replies then the messages between agents; in a conversation, the messages between agents then tool output |
| `⌃V` | **Paste an image** from the system clipboard as an `[Image #N]` chip (a Mac, or Linux with `wl-paste` or `xclip` and a display); with no image on the clipboard it pastes the text. For a terminal that does not turn a copied image into a file path; `wake setup-terminal --check-paste` shows what yours does |

A long tool result is cut to its first ten lines with a `… +N lines` footer, so an agent that read a
300-line file shows you thirty of them. `⌃E` opens what a pane folded in three presses, always in the
same order: what agents said to you, then the messages agents sent each other, then tool output; the
third press folds it all back. A pane walks only the steps for what it can fold, so **in a conversation**
the first press opens the messages between agents and the second shows the whole of every tool result
and run (the pointer under a result says `2nd ⌃E`); **in main chat and team chats**, which draw no tool
output, the first press opens the responses main chat folds under a `⤷ +N lines · ⌃E or click to expand`
pointer and the second opens the messages between agents too. A press can open nothing when the pane
folds nothing of that kind. `⌃E` acts on the **pane with the keys** rather than the roster's
pick, because expanding is about what you are reading. A long response is a
summary in main chat by design — main chat is a hub, not a place for deep reading — so the
default stays folded and `⌃E` is the way to see them all in full without leaving main chat. To open
just one, **click** its folded pointer.

A message one Claude session sends another (`↪ sender → recipient`) folds too, in main chat and in a
conversation, at its first three rows under a `⤷ +N lines · ⌃E or click to expand` pointer; a message of
three rows or fewer is drawn whole. In a conversation the first `⌃E` opens it, in main chat the second
(its pointer says `2nd ⌃E or click to expand`); a click opens one, as for a tool result. A sender's Claude Code appends a paragraph to its messages once it has handled content
others wrote; Wake takes that paragraph off, and a message you have opened carries a muted
`· may relay others' content` after its head where the message is drawn whole: in main chat a fold you
have opened, in a conversation any message short enough not to fold (a folded line is clean).

Expanding returns you to the newest line. That is the same thing a width change does, for the same
reason: the lines a scroll position points at have renumbered underneath it.

`↑↓` are Claude Code's prompt-history keys, and Wake keeps them there: on an empty or single-line
draft they recall your previous prompts, and on a multi-line one they move the query cursor between
its lines. `⌥` held behaves identically. The **roster** moved to `⇧↑↓` to make room for this — the
job plain `↑↓` used to do. A conversation's history is the conversation:
Wake keeps no prompt file, it reads the user turns already in the pane, and a pane filled from
claude's own transcript has a history the first time you open it. Main chat's history is what you
typed into it, mention and all.

## Moving between things

| Key | Does |
|---|---|
| `⇥` | Complete the `/` or `@` word you are typing (see below). In main chat and in a conversation it does nothing else: the keys stay in their pane and the draft is left as typed. (`/board`, the `/resume` picker and the workflow save box read it first and give it their own job.) Stepping between panes is `⇧←` `⇧→` |
| `⇧⇥` | Cycle the permission mode of the agent the roster has selected: `default` → `acceptEdits` → `plan` → `auto`, the same four Claude Code walks. An agent started with `--bypass-permissions` also walks `bypass` (between `plan` and `auto`, as Claude Code does), and both its steps into `plan` and into `bypass` open a confirm whose cursor starts on **Never mind**: plan mode in such a session does not ask before most edits or commands |
| `⌃X` | Jump to the next blocked agent |
| `⌃F` | **Jump to any agent by name** — a box over the composer, a few letters narrow the fleet, `↵` opens the agent in a new column (in a window one column wide, in place of the pane on screen, as a click on its row does), `⌃B` below, `⌃D` in the focused pane, `⎋` closes it. Also `/jump [<filter>]` (see [chapter 6](06-commands.md#jump--find-an-agent-by-name)) |
| `⇧↑` `⇧↓` | Move the roster cursor — which is what the open keys below read. It stops on the channel headers too, `all` and each team's, where `↵` picks that channel for main chat. (Plain `↑↓` are prompt history; the roster took `⇧` when they did) |
| *click the search bar* | Filter the sidebar by a few letters of a name; `↑↓`/`⇧↑↓` walk the matches, `↵` `⌃B` `⌃D` open the one under the cursor, `esc` clears the filter and returns the keys (see [the panes](02-main-chat.md#the-panes)) |
| *click an agent's row* | Open it in a **new column** next to the sidebar (in a window under 120 columns, in place of the pane on screen); an agent already on screen is only focused. **Drag** the row out to place it — the lower half of a pane opens it below, anywhere else a new column; `esc` cancels. **Shift-click** opens it below the focused pane where the terminal delivers one (on a team's header a Shift- or Ctrl-click opens that team's chat in a new column; see [the panes](02-main-chat.md#the-panes)) |
| `⌃D` | Open the selected agent **into the focused pane** (with the cursor on a team's header, that team's own chat) |
| `⌃Y` | Open the selected agent, or a team header's chat, in a **new column** |
| `⌃B` | Open the selected agent, or a team header's chat, **below** the focused pane |
| `⌃W` | Close the open conversation, or a team's chat (main chat stays); a conversation is read back from its transcript when you open it again. A `/mcp`, `/status`, `/usage`, `/prs` or workflows view over it is closed by the same press; a box with a query being typed in it (the jump, search, `/model` and `/effort` boxes, the resume and help search boxes, the workflows save dialog) keeps the key and closes nothing |
| `⌃R` | Toggle the activity sidebar |
| `⌃A` | **Show all** — widen a chat a lone `@name` or `@team` has narrowed back to every agent's lines (inside a channel, back to the channel's), while still addressing them; a second `⌃A` re-narrows |
| `⇧←` `⇧→` | The keys that step between neighbouring panes. They walk the panes already open — a column the window has slid off screen included — and open nothing, so a direction with no pane in it says so instead of wrapping. There is no vertical version: the lower pane of a split column takes a click, or `⌃F` by name. A conversation that lost its pane to another opened over it comes back with `⌃F`, a click on its row, or `⌃D` on the roster cursor |
| `⌃N` `⌃P` | Walk the **dispatch list** — the subagents the focused conversation has spawned. While a completion menu is open they walk that instead |

`⌃N` and `⌃P` are the conversation's own list, not the fleet's. An agent that spawns subagents gets a
row per dispatch inside its pane; these walk them and **`↵` opens the one the cursor is on**. With
nothing selected there, `↵` opens the agent the *roster* cursor is on instead — the dispatch list is
checked first, because its cursor is only ever set by somebody walking it while the roster's is set
by anything that opens the sidebar. Between two cursors, the one you just moved is the one you meant.

**A completion menu takes these keys while it is up**, the way it takes `⇥`. So a draft mid-`@` or
mid-`/` puts the dispatch list out of reach until the menu is gone — one more character, or a key
that is not one of the three. Nobody ruled on that: the completion menu and the dispatch list were
built in parallel and both wanted the pair, and the order they intercept in decided it.

## Lifecycle — read [chapter 4](04-lifecycle.md) first

| Key | Does | Reversible |
|---|---|---|
| `⌃C` | **Park** the agent in front of you | Yes — `/resume` |
| `⌃Q` | **Quit** Wake and park the whole fleet — armed, like the detach: the first `⌃Q` arms (the cue reads `⌃Q park all & quit`), a second confirms. A turn in flight is interrupted and parked with the rest | Yes — next `wake --fleet <name>` brings the fleet back as you left it |
| `⌃O` | **Arm a detach** — closing Wake and leaving everyone working. `↵` finishes it; a second `⌃O` takes it back. While it is armed the cue reads `↵ detach   …   ⌃O cancel` | Nothing stopped |

## While the completion menu is up — see [chapter 6](06-commands.md)

These exist only while the word **your cursor is on** has started a `/command` or an `@`, which
is why they are not in the legend under the composer. The menu names them itself, on the menu.

| Key | Does |
|---|---|
| `⇥` `↵` | Take the highlighted completion. `↵` sends instead when the word is already typed out exactly as offered (`/clear`), so a finished command is still one press |
| `⌃N` `⌃P` `↑` `↓` | Move down and up the list (`↑↓` only on a single-line draft; on a longer one they move the text cursor first) |

**`⇥` does nothing where there is no menu.** Over a `/` or `@` word that nothing completes — a
misspelled skill — and on any other draft (`/clear now`, plain text, nothing) it moves no pane and
inserts nothing. It never moves the keys: that is `⇧←` `⇧→`.

While a completion menu is up `↵` cannot open the agent the roster cursor is on; once it is gone —
one more character, or a space — `↵` goes back to sending, or to opening that agent from an empty
draft. To send a directory name as it stands (`@src/`), type a space first: that closes the menu.

Move the cursor off that word — or type a space — and these go back to the text area, where `⌃N`
and `⌃P` are how you move between the lines of a multi-line draft.

## Other

| Key | Does |
|---|---|
| `⌃T` | Flip the mention mode — whether `@name …` reaches that agent alone or the whole fleet, one turn each. A notice says which reading you are in, and the same key puts it back |
| `PgUp` `PgDn` `Home` `End` | In `/board`: scroll a fleet bigger than the screen by a page, or jump to the first and last stop. The wheel scrolls it freely; the arrows move the selection and scroll the least that keeps it on screen |

## The mouse

Wheel scrolls the pane you are over. Over the right sidebar it scrolls a roster taller than its
column, and the count row says what is out of view (`+5 above · +2 below`); it never moves the
selection, and a selected agent scrolled out of view takes no keys until it is back. Over a query box
whose draft is taller than the box, it scrolls the draft's rows and leaves the cursor where it was;
the next key brings the view back to the cursor. Clicking a pane gives it the keys. The divider between
main chat and a conversation can be grabbed and dragged. Clicking a folded block opens just that one — a
tool result or a run's rollup in a conversation, or a folded response in main chat — where `⌃E`
opens them step by step.

Wake selects text itself, anywhere on screen: drag across it and the release copies it.
Double-click a word to select and copy it, and triple-click to take its whole row. The first click
still does its usual job, such as opening a folded block or a roster row, and a fourth click changes
nothing. A word is any run of characters that are not spaces, so a path or an `@name` comes whole.
Your terminal's own selection is still there with a modifier held (often `⌥` or `⇧`), since Wake
has mouse reporting on.

### Clicks and your terminal

Wake reads five kinds of click. Four have a key that does the same, and the fifth (selecting a word or
a row) falls back to your terminal's own selection, so a terminal that keeps a click for itself takes
nothing you cannot do another way:

| Click | Does | Without it |
|---|---|---|
| click | Opens or focuses an agent or a pane, picks a channel from a team's header, opens a folded block | `⇧↑↓` to the row, then `↵` |
| drag | Drags an agent or a team's header into the grid; drags across text to select and copy it | `⇧↑↓` to the row, then `⌃Y` (a new column) or `⌃B` (below) |
| Shift-click | An agent's row opens below the focused pane; a team's header opens its chat in a new column | `⌃B` on a row, `⌃Y` on a header |
| Ctrl-click | A team's header opens its chat in a new column; on an agent's row it is a plain click | `⌃Y` on the header |
| double- and triple-click | Select a word, and a row — Wake counts them from plain clicks | your terminal's own selection |

A terminal may keep a modified click for its own selection or its context menu, and Wake can only ask
for it: it asks for Shift-clicks with xterm's `XTSHIFTESCAPE`, which Ghostty (and so cmux) honours and
no other terminal here is known to. What each terminal does, from its own documentation and source, and the setting
that changes it:

| Terminal | click, drag | Shift-click | Ctrl-click |
|---|---|---|---|
| Ghostty, cmux | arrive (in cmux a drag with Ctrl held does not arrive as a drag; Wake uses none) | arrives (Wake asks; `mouse-shift-capture = never` refuses it) | arrives |
| Terminal.app | arrive (seen) | arrives (seen) | arrives (seen; it sends the press twice, and the check counts one) |
| iTerm2 | arrive, with "Report mouse clicks & drags" ticked in the profile | not confirmed | needs Preferences → Pointer → General → "^-Click reported to apps, does not open menu" |
| Kitty | arrive | kept by Kitty; two optional `mouse_map` lines give it back, at the price of Shift-drag selection in every program that uses the mouse | arrives |
| Alacritty | arrive | never arrives, and has no setting | arrives |
| WezTerm | arrive | needs `config.bypass_mouse_reporting_modifiers = 'ALT'` in `wezterm.lua` | arrives |
| VS Code | arrive | arrives on macOS, kept for selection on Windows and Linux | not confirmed |

`wake setup-terminal` prints this for your terminal, with the exact steps; it writes none of the click
settings itself. These are what the terminals' documentation and source say, and a terminal's own
version can differ: `wake setup-terminal --check-clicks` is what proves it. It asks for a click, a
Shift-click, a Ctrl-click and a drag in a box and names what arrived — a Shift-click that comes
through as a plain one, a Ctrl-click that comes through as a right-click — then lists each click with
what it is for, and the keys to use for any that did not arrive. `n` skips a click that sends nothing,
`q` finishes, and `⌃C⌃C` leaves at once; it touches no fleet and writes no config. Inside tmux or
screen it reports what they pass on, not what the terminal sends.

## Keys that are deliberately absent

This project removes a shortcut rather than let it lie, so these are worth knowing:

**`⌃⇧A` is bound to nothing.** It was the intended key for next-blocked. The terminal library Wake
uses produces no key event for it at all — under either the Kitty keyboard protocol or xterm's
`modifyOtherKeys` — so enabling a protocol would only make the chord silently vanish. `⌃↵` is the
same.

**No key is a `⌃⇧`+arrow, and that is macOS's doing rather than the library's.** The grid keys
shipped as `⌃⇧→` and `⌃⇧↓`, which every terminal sends and the library names — and which no Mac
ever delivered, because the window server spends all four on spaces and Mission Control before a
terminal sees one. `⌃Y` and `⌃B` are single bytes for that reason. If you would rather have the
arrows back, they are macOS shortcuts 79–82 and 32–35 in `com.apple.symbolichotkeys`, not something
Wake can take.

**There is no key to create an agent.** `⌃D`, `⌃Y` and `⌃B` all open the agent the roster cursor is
on; none of them makes one. Every session starts from the shell.

**Prompt history is not on `⌥`+a letter, and that was measured rather than preferred.** `⌥P` and its
neighbours are delivered by a terminal with no keyboard protocol and by nothing under one — both the
Kitty and `modifyOtherKeys` encodings vanish — so a key on one of them would stop working the day a
terminal got better. `⌥`+arrow survives both.

## Keys you bring from Claude Code

Wake runs Claude Code sessions, so you arrive with its keyboard in your hands. Several chords mean
something else here, and `internal/ui/keymap_test.go` holds the list against Claude Code's keymap, kept by
hand in `claude-keymap.json` — one nobody has ruled on is a build failure rather than a surprise.

| Chord | Claude Code | Wake |
|---|---|---|
| `⌃O` | Expand the tool result it just truncated | **Detach.** The only one that costs anything, so it is armed: `⌃O` then `↵`. Pressing `⌃O` again cancels, which is what makes key repeat harmless. `⌃E` expands here |
| `⌃T` | Raise the todo panel | Flip the mention mode — a notice says which reading is live, and the same key puts it back |
| `⌃R` | Search your prompt history | Toggle the activity sidebar. There is no search here; `↑↓` walks without one |
| `⌃B` | Background the running task | Open the picked agent below the focused pane — `⌃W` closes it |
| `⌃E` | Show the whole transcript / edit a custom theme / expand a confirmation's explanation | Expand what this pane folded, in steps. The first of those is the same meaning on both sides, reached by accident |
| `⇧⇥` | Cycle the permission mode | Cycle the permission mode of the agent the roster has selected. The closest thing here to an alignment |
| `⌃V` | Paste an image from the system clipboard | Paste an image from the system clipboard as an `[Image #N]` chip — **the same job on both sides.** With no image on it, the text pastes |
| `⌃N` `⌃P` | Walk its own footer list | Walk the dispatch list, or the completion menu while one is open — **the same job on both sides.** Claude Code binds `up`/`⌃P` and `down`/`⌃N` for it; Wake can have the second pair and not the first, because `↑↓` are prompt history — recall on an empty draft, the query cursor in a multi-line one — and `⇧↑↓` are the roster's |

## Shadowed keys

`⌃D`, `⌃W`, `⌃F`, `⌃B` and `⌃E` shadow bindings the text input would otherwise have (`⌃F` is "forward
one character" and `⌃B` "back one character", each of which is `→` or `←` by another name; `⌃E` is
"line end", which is `End`). That is a deliberate trade. `⌃Y` shadows nothing — it was the last key
neither the terminal library nor the text input claimed, and the grid spent it.

**`⌃E` is not Claude Code's key for this, and could not be.** Claude Code expands with `⌃O`, which
detaches here — and detach is the whole reason the background daemon exists. Of the bytes the text
input does not already claim, `⌃S` is the terminal's flow control and `⌃Z` its suspend, so the choice
was between shadowing an editing binding and taking a key the terminal eats first. `End` still
reaches line-end, which made `⌃E` the cheapest one to spend.

`⌃C` is worth naming separately: your terminal normally turns it into an interrupt *signal*. Wake
puts the terminal in raw mode, which stops that — so `⌃C` reaches Wake and parks, rather than
killing it. Under tmux or ssh this is the first thing worth checking.

## The armed cue at narrow widths

There is no always-on legend row to truncate any more. What can appear under the composer is the
safety **cue** while a key is armed — `↵ detach   ⌃O cancel`, `esc clear draft`, `esc rewind`, or
`⌃Q park all & quit` — and it is cut to the width of the **pane**, not the terminal. The confirming
key leads it (`↵` for a detach, `esc` for a clear or a rewind), so the part you need survives a
narrow pane even when the rest is dropped.
