# Decisions and open questions

Rulings made during Phase 1 that are not obvious from the code, and questions still open.
**Tracked**, and moved here from `notes/` on 2026-08-09.

A decision belongs here when someone six weeks from now would otherwise ask "why is it like
that" and the answer is not in a commit message.

---

## 2026-12-29 — `⌃V` pastes the system clipboard's image, and a terminal's own paste of it wins (the owner's go, via wake-orch)

A coworker whose terminal does not turn a copied image into a temp-file path could not paste one: Wake had no `⌃V` of
its own, and the drop path only reads files a terminal names. The owner's answers: keep text paste on `⌃V` ("cmd v
should paste image and text like it does right now for me in cmux" - he uses `⌘V`, which is the terminal's, and cmux's
path paste must stay exactly as it is), defer WSL2 and Finder-copied files with a clear notice on WSL, and keep the
double-attach guard whatever the probe finds.

- **What it does.** `⌃V` reads the system clipboard on the key, off the draw goroutine, bounded to 3 s, and puts the
  image through the drop path's own sniff (`imageBlockOf`), caps (8 MB, 12 MB together) and chip fold (`imageDropped`).
  Nothing polls; nothing writes the clipboard (the script reads through `dataForType` and nothing else, and the real
  script runs in a test against a pasteboard of its own, `TestTheMacScriptReadsAPrivatePasteboard`, never the general one).
  A Mac asks `osascript` (JXA: PNG, JPEG or GIF as they are, a TIFF-only pasteboard converted to PNG), Linux
  asks `wl-paste` or `xclip` for its types and then one, PNG before JPEG, GIF and WebP. No new dependency, so no
  BMP: an image type Wake cannot send is named in the notice.
- **No image is the composer's text paste, as before.** Before this the key was bubbles' own paste (`pbpaste`, `xclip`),
  so a text clipboard pasted. It still does, one hand-off later (about 150 ms on a Mac, osascript's start). A clipboard
  Wake could not ask (the tool missing, no display, a tool that cannot connect) says so in a notice and still pastes
  text; **an image found and refused (over 8 MB, a type Wake cannot send) pastes nothing**, since its text, if any, is not what was asked for. Claude
  Code's own `⌃V` says "No image found" in the same case, which is the other option the owner did not pick.
- **The two sources of one image are told apart when it attaches.** Whether a terminal that pastes a path also sends the
  `0x16` byte is unknown: today an image-only `⌃V` pastes nothing, so a stray one would never have shown. The first
  design stamped the path paste and let a read still out be dropped; the adversarial review showed it false once a read
  had landed first (a `wl-paste` read takes 10 ms), and that a path paste that fails to read still threw the clipboard's
  image away. So `imageAttached` records the image attached last and its source, and an image from the *other* source within
  `pasteTwinWindow` (a second) is skipped as it would attach: either order, a failed path read stamps nothing, and the same
  source twice (two presses, two files) attaches twice. It compares no bytes (a file's PNG and the pasteboard's differ).
- **One read at a time.** A held `⌃V` repeats the key; `clipReading` ignores the repeats until the answer is back.
- **A pasted image takes every menu down** (`forImagePaste` is `closeMenus` plus the arm, the board and the sidebar's bar):
  a menu drawn over the composer hides the chip. The drop path is read above every menu, so /status, /usage, /prs, /resume and /mcp
  used to stay up over it (`TestAnImageThatAttachesLeavesNoMenuUpOverIt`); `⌃V` reaches the paste only past the menus that own
  every key, which keep it.
- **Mixed clipboards attach the image.** A spreadsheet or a web page can put text and a picture on the pasteboard at once;
  `⌃V` attaches the picture, as Claude Code's `⌃V` (`chat:imagePaste`) does, and the chip says so. `⌘V` is the terminal's
  text paste. The agent reads what the picture says, not only what the operator saw.
- **The Linux tools' failures are told by what they say**, recorded 2026-12-29 (xclip under Xvfb, wl-paste under a headless
  sway, in a container): an empty clipboard is exit 1 with `Nothing is copied` or `target TARGETS not available`, a type
  that is not there `not available as requested type`; `Can't open display`, `Failed to connect to a Wayland server` and
  `The compositor does not seem to implement seat` are exit 1 too and are not an empty clipboard, so they are a notice
  with the tool's own words. A tool killed at the deadline (exit -1) is unavailable, never empty.
- **`⌃V` is `agrees` in the keymap guard**: Claude Code binds `chat:imagePaste` to it too, the same meaning.
- Tests never touch a real clipboard: the reader takes its runner as a parameter, `App.clipImage` swaps the read, and the
  pty tests run the test binary as `osascript`, `pbpaste`, `wl-paste`, `xclip` and `xsel` (`cmd/wake/fakeclipboard_test.go`).
  The text paste is compared by identity and never run.
- **Not built, and why** (`deferred.md`, IMAGE PASTE): reading an empty bracketed paste as an image paste, because no
  terminal is shown to send one; WSL2; a Finder-copied file.

---

## 2026-12-29 — park and reopen's six gaps: a stopped agent is owed its `continue`, a kept park survives a kill, and ⌃Q's answer survives the close (wake-orch's batch; BUG-104 to BUG-109)

Six defects from wake-orch's read-only triage of `reopen.go`, `park.go`, `shutdownstop.go` and `usagelimit.go`, each reproduced red before it was fixed.

- **A stop pending at `⌃Q` is working, not idle** (BUG-104). The usage limit's and the unreachable API's resume is in the daemon's memory, so the next
  daemon owes it nothing unless the record says so. `markLeft` reads `a.limit.stopped()`; the reopen's one `continue` either goes through or fails
  into a fresh stop the ordinary machinery resumes. Cost: one turn attempt on a limit that still holds.
- **A `⌃C` park in flight when `⌃Q` begins is kept past the grace's kill and booked parked** (BUG-106, wake-orch's option D; the owner was not asked: `⌃C` keeps its
  meaning, `live-testing.md`'s "park lets the in-flight turn finish"). The rule "a kill is never a park" rested on `--resume` of a transcript a kill
  cut being unrecorded; BUG-65 recorded it (`resume-killed.jsonl`), and the three tests that pin the rule all kill something else (a wedged agent that
  ignored every stop; an operator's `FrameKill`). Narrow on purpose: only a park the operator asked for before the quit, noted at the quit (`handParked`,
  taken with the mark, before the stop). **Booked parked, not working** - wake-orch's first spec had the reopen send it a `continue`; the code review
  pointed out that restarts work the operator parked, against the owner's 2026-12-09 ruling that a hand park comes back as a `▪` row, and wake-orch took the
  review's side. A hand park that finishes its turn inside the grace is booked the same way (it used to read working at the quit). The quit still waits the whole grace on such an agent: nothing can end its turn sooner, and `⌃C`
  interrupting a working agent first (the other way to close it) would change what `⌃C` does.
- **`⌃Q`'s answer is sent where the verb is read, and a hang-up sends what is queued** (BUG-107). Either half alone still lost the reply in a 200-run
  trial over an empty fleet; the window no longer settles on a failed second write once the verb is written. The extra time is the writer's own flush; a client that takes nothing is closed after one second, inside `shutdownWait`'s existing bound.
- **BUG-105 stays a refusal**: `/resume` in the tens of milliseconds between a park's visible state and its write-down is refused "not parked", as
  the durability test requires; nobody reaches it by hand.
- BUG-108 (`finish` clears `pending`) and BUG-109 (the resume waits for claude's own turn; claude's idle word nudges it) needed no ruling.

---

## 2026-12-26 — a session's `/` menu says what each command does, in Claude Code's look (the owner's ask, via wake-orch)

The owner, shown Claude Code 2.1.358's menu: "can we update our skills menu to look like this? with the
description?" Mock-up of real renders, then his picks: **"6 skills by default shown and then arrows for scroll"**,
**"trim automatically but write short commands for them if it can still have the right text"**, **"this should only
affect the menu for skills right now"**, **"Keep Wake's `›` marker on the selected row"**. The compact fallback and the
column's place were unanswered; the defaults are the recommendation's.

- **Where the words come from (probed live, 2.1.358).** An `initialize` reply's `commands` entries carry `name`,
  `description` and `argumentHint` always, `menuDescription` for some (claude's bundled ones, a one-line version),
  and a source's `descriptionEnding` (` (user)`, ` (claude.ai sync)`). The menu says `menuDescription`, else
  `description`; the hint and the ending are not drawn (Claude Code's own menu draws neither). `init`'s
  `slash_commands` is names only, so only the handshake has them (`core.CommandNote`, decoded in `control.go`, bounded to
  `CommandNoteMax` runes on one line, put through `Contained` like every child-authored string).
- **They are asked for, not reported.** One reply is up to 70 KB on a machine with a hundred skills, and a report goes to
  every window on every push, thirty agents deep. The daemon keeps each agent's notes (`agent.commandNotes`) and a window
  asks once per session, the first time a `/` menu opens for it (`FrameCommandNotes`); the answer goes to that window
  alone and **waits for the handshake if it has not come** (an empty answer would be taken for all of it), or comes empty
  if the handshake was refused or the session is gone. An opening whose ask never answered asks again; a session that
  answered is never asked again by that window. No `rpc.SessionStatus` field, so the three reflective guards stay quiet.
- **Wake's lines win.** A word Wake answers says Wake's menu line (`slashhelp.go`, the one table: `menu` beside `what`),
  claude's own for the same word (`/model`, `/effort`, `/mcp`, `/status`, `/usage`) included. A command's menu line is a
  short capitalised sentence with no full stop (`menuLineMax`, 80); `menuAsHelp` says the help line already reads as one
  (`/name`). `TestEveryCommandWakeOwnsHasAMenuLine` fails a command with neither.
- **The layout** (`completiondesc.go`): the words begin at a third of the pane (never under 18 columns, a long name cut
  there with `…`), wrap onto a second row and are cut after two; a blank row stands between entries unless both are a
  name alone; at most six entries with words at once, in either form (an entry with none is a row, as in a flat menu,
  bounded by the rows); the window is counted in rows and moves the least that shows the cursor. A pane under
  `fullRowsMin` (8) draws the compact form: one row each, no blank, so never fewer than three entries in a pane that
  draws a menu. **The form is a function of the pane's rows, not of the window**, so it never flickers as ↓ scrolls.
- **Wake's line is only claimed where Wake answers the word** (`answeredHere`, in `slashtables.go` beside the tables
  that decide it; the adversarial review of this change found it): `/clear` is Wake's in main chat and a team's chat
  alone, so from a conversation, or as `@who /clear`, it reaches the agent and empties its context - the menu says
  claude's words there, never "no agent is touched". Behind `@who` only a target command and `/model`/`/effort` are
  Wake's. A session that gave no words for a word Wake does not answer here draws its name alone.
- **The drawn height rule changed (2026-11-12's "unchanged").** A flat menu is as tall at every cursor as at rest. A
  two-column menu has entries of different heights, so a window of long entries and one of short ones differ; it is drawn as tall
  as the tallest window the offers make (`desc.tall`, padded above the entries and below the transcript), so a walk moves
  nothing above it, and never taller than the rows the pane gave it. Re-made where the offers, the draft or the geometry change.
- **Only the session's `/` menu.** The room's and a conversation's `@` menus, the `/team` and `/resume` argument menus, and
  every other `completion` keep their flat names (the owner: "only affect the menu for skills right now"); `@` descriptions
  (an agent's state, a team's count, `@agent-<type>`'s own) were mocked and are deferred (`deferred.md`).
- **The scrubber keeps the shape and none of the words** (`scrub_command`): an entry's `description` and `menuDescription`
  become made-up sentences naming the command, the hint and aliases go, and `TestAReplyCommandCarriesOnlyWhatIsDecodedAndMadeUp`
  (the old name-only guard, widened to the two decoded keys) compares each text to **the scrubber's exact sentence for that
  command**, so a prefix an operator's words share with it, or another command's sentence, fails. **The guard changed, on
  purpose** (the owner approves the PR it is in): it asserted a reply's command carried only `name`; core now decodes the
  two texts, so it asserts `name`, `description` and `menuDescription`, each text the scrubber's, a name command-shaped,
  no key said twice (a map decode would hide the earlier value). It is held red on every mutation of an entry in
  the table of `TestTheCommandGuardFailsAnythingTheScrubberDidNotWrite`, on a planted file through the real walk
  (`TestTheCorpusWalkFindsAPlantedReplyCommand`) and on an operator's command name of any shape
  (`TestTheAllowlistGuardFailsAnOperatorsCommandWhateverItsShape`); the scrubber has its own tests
  (`scripts/test_scrub_fixtures.py`, not in `make ci`). The command-name pattern, scrubber `COMMAND` and guard
  `commandShaped`, now allows a leading underscore (claude's own `__remote-workflow`, on the allowlist): an operator's
  `_skill` was kept verbatim by the scrubber and by every guard until the adversarial review planted one. A name that is
  not command-shaped (a space, a capital, unicode, a path) drops its entry from a reply, since the made-up sentence
  would spell it. Fixture: `testdata/stream/initialize-command-notes-2-1-358.jsonl`, recorded under the real `HOME`
  (a scratch one raises keychain dialogs, wake-orch's ruling), reduced to eleven entries and scrubbed; `menuDescription`
  joined the policed vocabulary (292 words).
- **Known limits, not new** (the adversarial review's list; the old guard and scrubber had the same line-oriented reach):
  both read only a line that is one JSON object whose `commands` is a list, so a pretty-printed frame in a `.md`, a frame
  after prose on a line, a BOM-prefixed line, a capitalised envelope or a non-UTF-8 file keeps its words, and a reply's other
  keys (`models[].description`, `available_output_styles`, `output_style`) are policed only where listed. The new fixture
  was reduced to `commands` so it carries none of them. Also: a skill added mid-session never gets words in a window that
  already holds that session's (`/reload-skills` shows names alone until the window is reopened), and a window whose daemon
  refused the frame stays plain after the daemon is upgraded under it. See `deferred.md`.
- Tests: `completiondesc_test.go` (the layout, the ask, the other menus, the routing rule, the mutations the review found
  alive), `commandnotes_test.go` (core, daemon over a real socket, askers racing the handshake), `corpuscommands_test.go`
  (the guard and its red cases), the old completion tests widened to read described rows (`drawn`, `shownName`), pty
  `cmd/wake/completiondescscreen_unix_test.go`.

---

## 2026-12-23 — `/search`: find words in any agent's conversation, and land on the message (the owner's ask, via wake-orch)

`⌃F` and `/jump` find an agent by its name; the owner, running thirty agents, asked to find *what was said*. Spec §17
listed "Search" as out of v1; it is in now, and §17 says so. The six defaults below are wake-orch's plan, accepted as
proposed (`feat/search-conversations`).

- **What is searched.** The operator's turns (not a `!cmd` record), agents' prose and peers' cross-session messages
  (`isProse`), in **every agent on the roster's current conversation** - live, blocked, parked in this run, the manager.
  Not thinking, tool calls or what they printed, a subagent's or workflow's own file, a conversation from before a `/clear`
  (the pane cannot show it; `/resume` reaches it) or a session parked in an earlier run. A fork's copy of its source's
  records is the source's hit, once - when the source's own search covers it (`inheritedBy`, asked only when a fork has a match;
  the copy of a source that is ended or `/clear`ed is the fork's, since nothing else holds it) - and a newest-first read stops
  at the first of them, as the copy is the head of the fork's file. `agent.transcriptFile` is the one place that
  says which file an agent's conversation is read from, for `server.history` and for this.
- **What a query is.** Whitespace-separated terms, **every one in one message**, any order, any case; at least one term of
  `rpc.SearchMinRunes` (2) runes. Case is folded by the smallest rune of a letter's case orbit, and a rune outside ASCII
  **never folds onto one inside it** (Kelvin sign, long s): the byte prefilter below folds ASCII alone and must not lose a hit.
  The daemon cuts the snippet and says which runes matched (`SearchHit.Spans`); the window never matches text itself.
- **Cost, from numbers measured on the owner's machine** (sizes only; nothing read): about 12 GB across 1,170 transcripts, 127
  over 10 MB, 20 over 50 MB, the largest 1.3 GB. `core.DecodeTranscriptLine` costs 14-19 ms a MB, and only 4-5% of a transcript's
  lines (about 2% of its bytes) hold anything a person wrote; a byte search runs at about 1.2 GB/s a core. So a transcript is read **newest
  line first, in 1 MiB blocks** (`reverseLines`), a line is decoded only if it holds the query's longest run of ASCII that every writer holds as itself
  (`searchQuery.prefilter`: not a quote, backslash or `<>&`; folded - and not a non-ASCII rune, since Claude Code 2.1.226 wrote every one as `\uXXXX`,
  `testdata/transcript/interrupt-spike.jsonl`; a query with no such run is followed by each case of one letter of it, raw and escaped, and
  one of nothing but those characters decodes every line), and the read
  **stops at an agent's newest 20 matches** (`searchPerAgent`), so a common word costs its newest few and a rare one costs a byte search.
  The prefilter cannot lose a hit the decoder would find: `TestTheScanAgreesWithDecodingEveryLineOverTheRecordedTranscripts` and
  `TestThePrefilterNeverLosesAHitTheDecoderWouldFind` hold it, and the mutations of each rule go red. **No tree pass at scan time**
  (`activeBranchOf` reads every line: `server.dispatch` measures 740 ms for 50 MB, so about 19 s for the 1.3 GB one, per query), so a hit may sit on a branch
  a rewind left: the landing says so.
- **No per-keystroke read, nothing while closed.** One search in flight per client (`FrameSearch`, `client.search`): a new one,
  an empty one and a hang-up end it; the window asks 250 ms after the last key (`searchSettle`, one `tea.Tick` per edit, a stale pause
  ignored by its sequence), stops the read at the *first* edit, and asks nothing on a query with no term of two runes. **No index, no cache, no
  watcher** (an index costs one read to build, holds the prose of every transcript in memory and is stale as agents write; refining
  from the last answer is unsound under the 20-hit cap); the operating system's page cache is the only memory. Four files are read at once;
  a worker holds a few MiB (a block, a line and the copies of the one carried), and a query counts at most eight terms. The answer is a **snapshot** (the newest 200 across agents, how many agents are read), not a delta,
  because `client.enqueue` never blocks and a window can lose a frame; snapshots go out at once and then at most one in
  `searchFlush` (120 ms) on a one-shot timer, and a gap ends the box's search as `may be short` (`searchGapped`).
- **The box** is the jump box's shape (`searchbox.go`, `searchboxdraw.go`): `/search [words]`, no key (`⌃F` is the jump box; ⌃G, ⌃L and ⌃S
  are Claude's), eight rows at a fixed height from the moment it opens, `↑↓` `↵` `⌃B` `⌃D` `⎋` as the jump box's, the query edited at a caret. The cursor
  is a hit's key (agent and record), so a growing answer cannot move `↵`; an edit drops the hits (`↵` must not open a message that no longer
  matches). **`⌃C` closes it and parks nobody** - the sidebar bar's ruling, against the jump box's: the habit that cancels a search must not park an agent.
- **Landing.** A closed conversation's place is looked for page by page from the newest and given up at the window's bound
  (`dmRetentionEvents`), which a hit from last week in a long transcript is past. So `↵` opens through `openedBy` unchanged and then
  **sets a landing**: a bookmark whose first read is `FrameHistory` with `Around` - the page that holds the record and the next
  `historyAroundProse` (20) messages (`liveHistory`'s `anchor`), its reply saying `Behind` when that is not the transcript's end;
  the page stops short of the ring's 400 events or 4 MiB rather than let its own record be the first to go. An image's placeholder (`[Image]`) is no message.
  The window is then **detached** (`detachedHere`, shared with the retention cut), the reader is put on the message, and **a page that lacks it
  is not paged back for** - a record on a branch a rewind left is in the file and not in the conversation, and the daemon's page is then
  the newest - but says so (`searchMessageGone`). A conversation the window already holds is only scrolled if it holds the record, and read again around it if not, its
  draft kept. The page arriving is not the reader moving down (`dmWindow.landed`), so a short page does not bounce to the newest one.
  **The way back** is every detached window's: the `… newer messages not loaded` line under the pane (click it), or a scroll to its bottom,
  reads the newest page and follows again; scrolling up reads older pages. (The owner, 2026-12-23: a reader loses their place in fast chats
  with thirty agents, so a landing must be easy to leave.) Reading newer pages from a landed window, a page at a time, is deferred.
- **Two changes from the plan, found in the building.** The hit carries no `Nth` and no `Landing` cursor: a backward read cannot look
  ahead for the record some messages after a match without decoding every line, and the daemon already walks the file to a page, so the
  `Around` ask finds the record itself and a hit is one record, one key. And a `FrameHistory` ask grew `Around` and its reply `Behind`
  - two bools in `Frame`'s padding beside `More` (`TestLostMoreAroundAndBehindSitBesideNowInTheFramesPadding`), `Frame.Search` one pointer.
- **The manager is refused** both frames (`cmd/wake/mcpguard_test.go`): a hit is a snippet of what the operator said, from every conversation at once.
- Held by `internal/daemon/search_test.go`, `searchscan_test.go`, `searchterms_test.go`, `historyaround_test.go`, `internal/ui/searchbox_test.go`,
  `searchland_test.go` and the pty `cmd/wake/searchscreen_unix_test.go`, which lands on a turn 3,200 back. Each rule was mutated; the survivors on
  the way were tests that read nothing (a silence read from a list only a wait fills, a `⌃C` tried where no agent is in front of you), a fixture that reused ids, and
  a timer stop and a flag that did one job twice.

---

## 2026-12-23 — a long reply folds to six rows under the peer fold's pointer, counts lines, and `/groupchat-fold` is the window's switch (the owner's "long messages are truncated too short and easily missed", via wake-orch)

What was seen: a reply past the cap drew **one line** and `⤷ 8 tokens · ⌃D open DM`. The fold kept two rows, the first a one-line
paragraph and the second the blank row under it; the pointer named only `⌃D`, though `⌃E` and a click already opened a reply in place
(`roomCollapsible` covered it); and `8 tokens` stood for a reply of fifty rows.

- **Six rows, `replyFoldRows`** (`peerfold.go`, held by `TestAReplyFoldKeepsSixRows`). A judgement, not a measurement: it holds a short
  paragraph and the list under it, or a heading and its first points, which is what tells a reader whether a reply is for them, and the
  block (header, six rows, pointer) is eight rows, a third of a 24-row pane. A peer's three show an agent's reply no more than its first
  sentence. A fold that ends on a blank row keeps it; trimming would make `peerFoldRows`'s fold shorter too.
- **The cap stays: `roomInlineRows` = 24, measured at the pane's width.** The complaint was how much stays, not when a reply folds;
  lowering the cap would hide what now draws whole, and at 24 a fold always hides at least 19 rows, so the pointer never costs a reader a
  line to save one (a peer's, at three, can hide one). The width measure stays too: the same reply is whole in a wide pane and folded
  in a narrow one. `TestTheDecisionFlipsAtExactlyTheRowCap` is unchanged.
- **One pointer, one machinery.** An agent's fold is `foldWithPointer` under `foldPointer`, the line a peer's and a bang's already used,
  with `⌃D open DM` after it for a reply, kept whole or dropped whole when the pane is too narrow (a hint cut to `⌃…` reads worse than
  none). The plan card keeps `collapsed` and its word count.
- **Lines, never tokens.** `Event.OutputTokens` was `usage.output_tokens` off the `assistant` frame, which claude writes when the
  message *starts*: 2 on the frame where the same message's `message_delta` and the turn's `result` say 788 (`partial-turn.jsonl`), 3 beside a
  3,257-character reply (`midturn-text-next.jsonl`). It could not be right for any reply long enough to fold. The real figure is on
  `message_delta` (`Session.TurnOutputTokens`, which the working line uses), but a fold counts what it hides in the reader's unit and the
  peer fold counts lines, so the pointer does too. With its one reader gone the field, `messageUsage` and the first-text-block rule in
  `blockEvents` went with it (a wire change only in that `tokens` is no longer sent; an older client ignores it, an older daemon's is ignored).
- **`/groupchat-fold on|off`, bare flips, default on** (the owner's pick via wake-orch). One flag on every `Room` of the window
  (`Room.foldOff`; `eachRoom` sets main chat and every open team chat, and a chat opened later is seeded from main chat's), covering an
  agent's reply, a peer's message and a `!cmd`'s output, since they share the machinery. Either way it drops what `⌃E` or a click had opened
  and returns the reader to the newest line, as `⌃E` does; off, a click on a long message opens nothing. The word `groupchat-fold` was free
  (no claude command, no fixture) and `/groupchat-filter` is its sibling. **With folding off a peer's message wears no `may relay others' content`
  mark**: the mark is for a fold the reader opened (2026-12-16), and nothing is opened when nothing folds. `⌃E` does nothing then either.
- **Not remembered.** `friends.json` is the friend's, by the owner's 2026-10-27 OK, so a setting kept
  there or in a new file is a state file, the owner's call (`deferred.md`).
- **A possible follow-up, not built:** on for main chat, off for team chats (they are quieter). One more word on the command and one
  `Room` predicate (main chat folds, a channel, a team chat or a narrowed view does not).

---

## 2026-12-23 — `/new` typed in a team's chat starts the agent on that team (the owner, via wake-orch)

The ask: "if you are in a team chat, and you do /new <agent> in that chat it should spawn that agent in that team".

- **The team is set at spawn, not after the arrival.** `rpc.Frame.Team` (one team, spawn only) becomes `Config.Teams`, which
  `launch` already put on the agent before it was published, so the agent's first report carries the team, its fleet note names
  the team and its live teammates from launch, and a refusal costs no name and no process. The alternative, a `FrameTeam` once
  the arrival is seen, needed a second wait beside `pendingStarts`, showed the agent in the `no team` box first, left the note
  without the team and could half-fail (an agent with its team refused). 2026-10-10's "no spawn flag has one" described the
  only way a team was set then, not a rule against one.
- **One fence.** `fencedTeam` is `rpc.NormalizeTeam` plus `joinable`, the reserved routing words and the `manager-` prefix
  that `setTeam` applies too, so the two cannot drift. It refuses the words that clear (`none`, empty): a start has no use for
  them. It runs in `configRefusal`, before a name is claimed.
- **Whose team.** The pane id: `team:<team>` names it, and main chat, a conversation, the no-team chat (`team:none`) and a
  `main chat / <team>` channel (no chat) name none. The reserved word is never sent. A team nobody runs on still gets the
  agent: the chat holds its team, not its members, and `/new` is read before `teamLineOf`'s empty-team refusal.
- **The mention goes where `/new` was typed.** `pendingStarts` maps the id a start waits on to the pane that asked, so a team
  chat's own box gets the arrival's `@name ` (and narrows to it, as typing it does). A conversation's box would message that
  agent, and a chat closed meanwhile has none, so both keep main chat's box; so does a chat the report does not put the
  agent in (a daemon from before the field), which would narrow to nothing.
- **The started notice says what the report says**: ` · joined @backend` from `TeamList()`, never from what was asked, so a
  daemon from before the field (which reads it as nothing) starts the agent team-less and the notice does not claim a join.
- **Not built:** a `--team` flag (the owner asked for the chat's team only; `deferred.md`), a team on `wake new`, and the
  manager's `spawn_agent`, which is a separate tool and is untouched.

---

## 2026-12-22 — the `/resume` picker ticks everywhere, ⌃A ticks what the filter shows, and a tick the cap has no slot for stays (the owner, via wake-orch)

The owner's problem: after a `wake stop` (final: the park book is forgotten) every agent comes back by its own `/resume`.
The ruling was option 3, multi-select in the picker, `wake stop` untouched. The room's picker already ticked
(`⇥`, #102/#112); this brings it to every picker and finishes it (`feat/picker-multi-select`).

- **One picker.** The room-only gate (`Multi`, set from `inRoom()`) is gone: a conversation's picker ticks too. `↵` with
  nothing ticked is the cursored row exactly as before - including the cap, where the daemon's own refusal (it says how
  to make room) answers it.
- **`⌃A` is tick-all-shown**, toggling back when everything shown is ticked, and it leaves a tick a filter hides. The
  picker already swallows every key it does not name, so `⌃A` fights no text editing. `⌃T` was the alternative and is
  Claude Code's toggleTodos. `⇥` stays the one-row key. A row with no directory cannot be ticked by either (a notice says
  why for `⇥`); a ticked row that read back with no directory is left out, named, not sent to be refused.
- **Display order is the send order**, newest first, so when the cap bites the most recent on-disk conversations win; wakes
  take their slots first (a parked agent beats a newer on-disk row), since the daemon exempts them and they would
  otherwise push a disk row over the cap after the UI counted it in.
- **The cap is trimmed in the UI, from the report, never guessed.** The daemon exempts a wake from the cap (it is not a
  new session) and refuses an on-disk resume past it, with an error frame that names nobody (a disk row is not in the
  fleet). So the UI reads `rpc.Status.MaxAgents` and the live count (not parked, not ended: `liveCount`'s) and sends the
  wakes (each takes a slot), then on-disk rows while slots last. A daemon that reports no cap is not trimmed and its own
  refusals stand. No new frame; the daemon's check stays the backstop.
- **What this window has asked for and no report shows running yet holds its slots** (`a.waking`, which a refusal now
  clears: `resumeRefused`), so a second `↵` before the report cannot send the same slots twice into a daemon that refuses
  them with an error naming nobody. A frame lost with no refusal would hold its slot until the window closes; that is
  the price of counting rather than guessing.
- **A tick on a row that read back with no directory** (a picker opened on the listing lets `⌃A` tick rows still
  `reading…`) can be taken back by `⇥` and `⌃A`, and a row left out for it is unticked at once, so a later `↵` is the
  cursor row's again.
- **Not built: a confirm before a large `⌃A`.** `⌃A` on an unfiltered list ticks up to 500 rows and one `↵` starts up to the
  cap's worth of real sessions. The header says `N ticked` first and the cap bounds it; the owner chose `⌃A`. Claude Code's
  own `/resume` may bind `⌃A` (unverified; the keymap fixture is by hand and the picker's keys are intercepted above the
  keymap guard).
- **What is left out stays in the picker, still ticked, under one line, count first** (`2 left out · fleet cap 5: a, b`).
  The first design was a notice; a woken session says `has been resumed.` within a second and replaces it, which is a
  silent drop in practice. The line is also reported as a notice for a pane too short to draw it. A tick change takes it
  down. The rows that went leave the picker; `esc` ends it, and `/resume` again once a slot is free.
- **The count is in the header** (`resume session · 3 of 40 · 2 ticked`), counting ticks a filter hides, because the key
  line is cut first in a narrow pane. The key line leads with `⇥ tick · ⌃A all · ↵ resume` for the same reason, and
  because `⇥` was the key nobody knew.
- **Left alone on purpose:** the per-session `@x has been resumed.` notices (as `/resume all`'s), the daemon's
  `resumedName` (two ticked conversations with the same recorded title: the second takes a pooled name, logged).

---

## 2026-12-22 — the usage warning line names the window, its figure and its reset, and never claude's status word (the owner's ask, via wake-orch)

The strip read `! usage limit approaching · allowed_warning`: claude's own status value, printed beside the prefix, with no window, figure or
reset. The owner asked for "80% of weekly used" or "x% of y limit" there.

- **What a warning carries.** Every recorded `allowed_warning` frame (2.1.238 on; `TestEveryRecordedWarningNamesItsWindowFigureAndReset` sweeps the
  corpus) carries, at the top level of `rate_limit_info`, `rateLimitType` (the window the verdict is about), `utilization` (that window's share, 0 to
  1) and `resetsAt` (Unix seconds); some add a `surpassedThreshold`. `unifiedWindows` is on some of them, not all (`partial-turn.jsonl` has none), so
  the top level is the source, and where both exist the figures and resets agree (`TestAWarningAgreesWithTheReadingOfItsWindowBesideIt`). A warning
  can fire low: recorded ones sit in the forties with no threshold and the window's own `unifiedWindows` status `allowed`. Claude's verdict stands and
  the line states the figure, so `approaching · weekly 45% used` is claude's call and the truth about the window, and it claims no threshold.
- **The words.** `session` for `five_hour` (the bar's word) and `weekly` for `seven_day` and `seven_day_overage_included`, the weekly variant older
  claudes name (the owner's word; `/usage` says Week; the variant's recorded frames reset at the same instant as a `seven_day` frame's, which is the
  evidence for the mapping, though no frame carries both it and `unifiedWindows`). The reset is `resetText`'s: a clock time for the session, the weekday for the week, and for
  a window type Wake has no name for - none is recorded beside these three - no window word and the weekday form. `seven_day_opus`,
  `seven_day_sonnet` and `overage` appear in third-party SDK notes only, so they are not mapped: a recorded value or nothing.
- **The head.** `usage limit approaching` for claude's warning; any other non-benign status (the SDK lists `rejected`; no recording has one) reads
  `usage limit reached`, with no raw word either way. The status is read once in core (`NamedWindow.Warned`) and the UI never spells it.
- **Where it rides.** `core.NamedWindow` on `SessionUsage` (as `Week` is, not on `Event`, which every retained room line copies). A warning
  always carries it, even with no `unifiedWindows`, so `SessionUsage` non-nil no longer means a reading: the daemon's `usageBook.note` already
  took a carrier with no `Resets` and no `Week` as nothing, and `TestAWarningNamingAWindowAloneMovesNoBar` holds it. The bar and `/usage` are
  unchanged; a warning for a window neither draws shows only in the strip.
- **A malformed frame costs only itself, and the review found the broadcast depends on it.** A reset no calendar holds (a millisecond epoch read as
  seconds, a negative, a huge int) made `Time.MarshalJSON` fail on the event, and a frame the daemon cannot marshal drops every window it is sent to.
  `resetTime` now refuses years outside 1 to 9999 for the named window **and for `planWindow`'s `unifiedWindows` readings, which had the same defect**
  (`TestAResetOutsideTheCalendarCostsTheResetNotTheFrame`); a share below zero or past `maxUsedShare` is no figure, since it would print as a garbage
  percent (the bar's own figure is unchanged). The strip draws the event's own figure, so an out-of-order event can show a figure beside a newer bar's;
  and a reset already past still reads `resets`, the UI having no clock (`resetText`'s lapsed form is the bar's, from the daemon).
- **Claude's own sentence is not on the wire.** A headless claude sends the status and the window; its terminal's wording of the warning does not
  reach stdout, and the documentation found was third-party. What the line matches is claude's `/usage` vocabulary (session, week) and clock format,
  by hand.
- **Held by** `internal/core/ratelimitwarning_test.go` (the corpus sweeps above, five fixtures by value, an unknown type, a figure of the wrong shape
  or null, a reset no calendar holds, a share no limit reports), the daemon test above, `internal/rpc/ratelimitnamed_test.go` (the window over the
  socket's framing) and `internal/ui/ratelimitwords_test.go` (each sentence, the whole line on the strip), each mutation-checked.

---

## 2026-12-22 — `/usage` draws tokens the way claude does (the owner's "what does claude code do? do that one", via wake-orch)

The owner asked whether the menu's token counts were right. They were (every agent's row matched claude's own totals
to 0.1m), but a fleet's figures ran to billions, a cut figure reads as a different number, and on that fleet 98% of them
were cache reads. The owner: match claude. Checked on claude 2.1.355, interactive, and against its docs (`/costs`,
`/statusline`, `/commands`, `/monitoring-usage`, `/analytics`):

- **Claude shows no per-session total** (on 2.1.355 and in those docs). `/cost` is an alias of `/usage`, whose Session
  block lists each model's input, output, cache read and cache write apart with a dollar figure. The one headline is the
  Stats tab's account-wide `Total tokens`, which adds all four (cache reads included) and splits them on the next line.
  The status line's token fields are the current context, and the spinner's arrow is the turn's output.
- **So a row's tokens stay the sum of all four**, with the by-model split under the table, and an aimed agent
  (`/usage @who`, or a bare `/usage` in its conversation) gets claude's own listing of its models under its row, the
  four apart, in claude's words (`modelDetail`). No dollar figure: Wake reads none of claude's (`wireModel`), and
  computes none. An agent with no figure has no listing, and a parked one the sidebar still lists, which is not in the
  table, gets a notice naming it.
- **Lowercase `k`/`m`/`b` everywhere `humanTokens` draws** (the working line, the roster's working figure
  `TurnTokens`, a dispatch's and a workflow agent's tokens, the compaction line, `/usage`), as claude's `/usage`, `/stats`
  and `/context` draw them. A model's own label keeps claude's `(1M context)`. A figure that rounds up reads in the next
  unit (999,999 is `1.0m`).
- **A figure is as of the agent's last finished turn** (the owner: no seeding from a transcript, so an agent shows `—` until
  its next result and the total names how many it leaves out). A finished reading that listed no session window says so
  and nothing more, since claude leaves a limit out at times.

---

## 2026-12-20 — the v0.1.21 QA findings: a turn's clock, a banner, a fold, a count and a reopen (the owner's "fix them if you find the root cause", via wake-orch)

Five findings of the pre-release QA, each root-caused before it was built (`fix/qa-0121-findings`).

- **A turn's age wore the last turn's start.** `agent.stateLocked` read a turn that was owed with no event for
  `silenceLimit` (5 minutes) as `silent`, and only an *event* moved `lastEvent`, so a send after a 5-minute idle gap
  read `silent` until claude's first event: a healthy agent drawn `◌` (attention rank 3, above working) and, in a
  full report pushed by a teammate's event, reported so to every window. The UI stamped `startedAt` only on a
  `working` report from a state not in flight, so idle → silent → working never stamped, and the second turn read
  `Rowed for 5m 58s` on a ping 46 seconds old. **Two fixes, each alone enough for the case seen and neither for
  the other's**: silence is counted from the later of `lastEvent` and `owedAt` (`agent.noteSent` and the daemon's own
  `continue`, `sendResume`, which sets `owed` itself, stamp `owedAt`; the watchdog and the OS-probe schedule still read
  `lastEvent`, while the report's `QuietMS`, the evidence behind the state, counts from the later of the two, or a ping to an agent
  idle an hour ranked it the stalest worker and told the manager it was stalled), and a turn's clock (`turnclock.go`) opens on the first
  report of working or silent, or of blocked while this window has a message in flight to that agent (`openBlockedTurns`,
  the UI's own record of a send), or of blocked as an agent's very first report, a turn joined mid-ask, whose clock is
  unwatched and earns no done line (as a working first report never did, and as a turn in flight across a frame gap does not:
  `ForgetTurns` keeps its clock open). **An ask with no turn behind it - a
  background subagent's, on an idle agent - opens none** (the owner's call via wake-orch): the last turn's figures stay and
  its end draws no done line, and a turn that starts behind it opens at its working report. A done line needs an open clock.
- **The follow banner is said in fewer words before it is cut** (`followBannerForms`, the detached banner's rule through
  one `widestFitting`): `↓ new messages below - scroll down or click here` is 48 cells and a pane may be 24.
- **`@who /cmd` is `/cmd @who` for every target-command and any who nobody live answers to** (`mentionedTarget`, which
  replaces `mentionedPause` and `restingTeam`): a parked or ended agent, `@all`, a team at rest, `@none`, a name nobody has.
  Resolve's order is unchanged - a live agent and a live team keep their own paths - and so is the manager: `@manager
  /cmd` stays a message, as every one is, but pause. A path (`@src/x.go /fork`) and a quoted session name are no agent's
  name, so their words stay the operator's. `@all /park` and `@all /quit` were sent to every agent as literal text and are
  refused, closing those two `deferred.md` entries.
- **⌃Q says what it parks and what it found parked**: `Parking 4 agents (1 already parked)`, in the notice and the exit
  line (`ui.ParkingWords`). The count `ParkedFleet` returns is still every agent carried forward (`carriedForward`'s
  ruling stands: a hand-parked session is in the book and comes back as a `▪` row), so a fleet parked by hand is
  `Parking nothing more (2 already parked)` and never "0 agents", the line `TestCtrlQOnAFleetParkedByHandDoesNotReportZero`
  is about.
- **A reopen names a session it could not bring back** (`noConversationToResume`): **one** error frame, the notice every
  refusal of a reopen is, naming every such session (a window keeps one notice, so a frame each would show the last):
  `alex has no saved conversation to resume, so there was nothing to bring back`, or `alex, cy have …`. The manager is
  not named (the verb starts a new one), and a hand-parked session with no transcript is, since it was on the roster. **The
  words claim no more than the daemon knows**: a missing transcript is a fork or session that never took a turn, but also one
  claude aged out or a projects directory that could not be read, so "never took a turn" (the first draft) could be false.
  A fork is not recorded as one, so the words do not say "fork".
- **An outside session's unquoted name before a target-command is refused** (review, 2026-12-20): `@build-bot /status` used to
  reach the manager as text to relay, and is now refused as a name nobody has, for the twelve `roomTargetCommands` words; a
  quoted name (`@"build bot" /status`) and a path stay messages. No claude reads these words, so the relay did nothing a
  message could not say.

---

## 2026-12-21 — a login's resume waits for the new login to read, and main chat tells a resume as it goes (the owner, via wake-orch)

The owner's report (`bugs.md`, BUG-83): after a switch of accounts main chat said "resumed" and nothing kept going. The config file
names a new account before a running claude can take its login, and the line was drawn at the write.

- **The one `continue` a login makes waits until `claude auth status --json` says signed in** (`logincheck.go`), asked in the
  agents' environment - the daemon's own, less `EnvCredentials` under `--no-api-key`, `core.AuthStatusCommand` - so it answers about the
  login the agents use and not the window's (the gap `deferred.md`'s 2026-12-12 notes for the room's own check). One run for every
  stopped agent, run on the resume goroutine (it waits for nothing else for those milliseconds), beside the socket as every
  one-shot is, bounded at five seconds and by the daemon ending: a look the daemon's end cut short resumes nothing.
  - **Anything it cannot answer resumes at once**, as before: no claude, a deadline, a claude without the command, a shape this build
    cannot read, an API key or a cloud provider (no account in the config file, so no login resume at all). Only a parsed
    `loggedIn:false` waits, so a wrong guess costs a wait and never an agent left stopped.
  - **Why a timer and not the config watch alone.** Claude's credentials are not always a file: the keychain's write moves nothing
    the watch sees, so waiting for the next config change could wait for nothing. The goroutine's one timer looks again after 2, 4, 8
    and 16 s (`loginWaits`), four looks and 30 s in all, then resumes without a fifth, which nothing it said could change. Each look is
    a 50 ms process for the whole fleet, only while a login's resume is waiting, never more than four per login (bar the liveness
    tick while an agent's input is full, which asks again), and nothing is armed when none waits ("cheap
    to leave open"). BUG-64's retries (15 s, 1 min, 5 min) are the backstop and unchanged. 30 s is under the 43 s the owner's own
    switch took, which is not a number to chase: a wait is only worth what the next resume would have cost, and that is 15 s.
  - **A look supersedes the BUG-64 retry a failed resume armed** (`waitForLogin` clears `retry` and `tries`, the count a login's
    resume starts over as well): a retry the new login's look is holding back would write the `continue` it waits to write, and
    being in the past it would keep the resume goroutine's timer firing (the adversarial review).
  - **A config signal does not look again**: `.claude.json` is written by every running claude all day, so a look per write would
    be a poll by another name. Only the timer looks, and a wait whose account is no longer the one signed in - the operator went
    back, or logged out - ends, the stop left to its next login or its reset.
  - **Not established**, and the fix is right either way (`deferred.md`): whether the lag is the credential written late or a running
    claude holding a keychain read. Under the first, the wait saves about 55 s of the 75; under the second, a fresh process reads the
    login at once and the old behaviour returns, no worse.
  - **Why not ask the process.** A repeated `initialize` is accepted and answers for the login the process started with, never the
    one it holds now (measured, `bugs.md`); a turn is a model call. `claude auth status` is the one question that runs no turn.
- **A resume's line is told as it goes** (`roomresumestate.go`), in main chat only; a conversation still draws every `continue` as the
  record it is. The daemon marks a resume it has just written `core.Event.Resuming`, and the head line of the run (the fold's own,
  `roomresumefold.go`) reads:
  - `↻ resuming kit after the usage limit…` (or `the connection came back`, `the fleet was reopened`) until something is known;
  - `↻ kit resumed after the usage limit` once **the agent's own model output** arrives, or its own turn ends without the API failing it (an
    interrupt, a silent turn; a subagent's output and a local command's reply prove nothing), redrawn in place;
  - `↻ kit: the new login isn't ready yet - trying again in 1m` on the daemon's `core.NoticeLoginNotReady`, with the wait the daemon
    holds (`Event.Retry.Delay`, off `usageStop.retry`: the real next try, not a copy of `loginRetries`), or `the new login isn't
    ready - stopped trying until the next login or the reset` when none is left;
  - `↻ kit resumed after the usage limit - and stopped again` when the resumed turn failed some other way (the failed marker's own
    hook, only from "resuming": the daemon's word, which arrives first, stands).
  - **The count is how many times the agent was resumed, and a try that failed is not one** (wake-orch's question on the first dry
    take: `resumed after the usage limit ×2` for one failed try and one that took; the plan had said failed attempts stop being
    counted, and the first cut kept them counting). A try the daemon writes onto a line still being told - one the login did not
    take, one that failed another way, one not yet answered - is the same resume again: the line says how it went and the count
    does not move (`countedHead`). It moves when the agent is resumed again after an answered one (`resumed ... ×2` is resumed
    twice), and for a resume not marked `Resuming` (read back off disk, an older daemon), which counts every one as the fold always
    did. So the flipping account that keeps failing is one line that reads `the new login isn't ready yet - trying again in 15s` and
    not a climbing figure; the 2026-11-18 screenful is still one line.
  - **Run rules are untouched.** The state is a `Room.notes` entry by head id, naming the agent and kept only while the line is being told - settled, it is
    deleted and the line is drawn as any other. **It follows the agent, not the fold's run**, which any line in the agent's thread
    ends (the operator's own `continue` above all, which is how BUG-83 itself was recovered): the code review found a line left
    "trying again in 15s" for good after one. Kept, forgotten and cleared with `counts` (the
    retention budget forbids a field on `roomLine`, and `core.Event` may not grow either: `Resuming` sits among the bools to fill
    their padding, `TestRoomBeforeMetadataAllocationStaysBoundedAtTheCap` caught the first placement at +35 bytes an event). A
    line read back off disk is not marked `Resuming` and draws `resumed`, as before, so restore, an older daemon and every test that
    appends an unmarked resume are unchanged. The not-ready word is not a line of the room (it never reaches `appendLine`): `App.observe` hands it, with
    the agent's model output, to `Room.noteResume`, which redraws the head's one row - a state is always one row, so nothing below
    moves (`transcript.rewritten`, as the count does).
  - **A no-reset limit after a login's resume now reads "not ready"**: `loginTry.failed` already treats two limits naming no reset
    as the same (`2026-11-07` above), and the words follow the daemon. The field's limit messages name a reset, so the new
    account's own limit is a different one and is not told as "not ready".
- **Held by** `loginwait_e2e_test.go` over real processes (the wait with a counted fake `auth status`, the cap, the agents'
  environment with and without `--no-api-key`, a wait ended by the account's return),
  `TestAFailedLoginResumeSaysWhenItWillTryAgain`, `roomresumestate_test.go`, and the screen test
  `cmd/wake/loginresumescreen_unix_test.go` (the whole sequence, real wait of 15 s included). Each branch mutation-checked.

---

## 2026-12-19 — `/pause` is `⎋` for one agent or a whole team (the owner's OK, via wake-orch)

The owner approved a pause to go with `/park` and `/quit`: stop what is running without ending, parking or forgetting
anything. Built in `internal/ui/teampause.go`, over the team verbs' own resolution (`aimAt`).

- **What it writes is what `⎋` writes to an agent mid-turn**: one `FrameInterrupt` per agent, all in one write, no new frame. The agent stays
  live, and **what is queued behind its turn stays queued**, so it reads that next (`⌃Q` is the one that cancels it).
- **Only an agent mid-turn gets one**: state working or silent, or a message this window has just written that no report
  has caught up with (`inflight`, `queue.go`'s "busy, deterministically"). "Stop" straight after "go" is the moment a
  pause is for. Idle, parked and ended agents are left. **An interrupt that reaches claude before it has taken the
  message up does not stop it** (claude 2.1.353, probed live 2026-12-20 on Sonnet: the receipt names it still queued
  and the turn runs; half a second later the same line stops it), so a pause inside that instant reads as done and
  is not. `⎋` has the same window.
- **A blocked agent is skipped, and known to be blocked from the agent, never from a pane** (`waiting`): the report's
  `blocked`, or the fleet's ask set, which hears an ask before the report does. An interrupt would take the ask down as
  though it had been answered no. The races that remain are `⎋`'s own: an ask raised between the report and the frame,
  or a report assembled before the ask dropping its card; the daemon applies an interrupt without looking.
- **No confirm**: it is as cheap to undo as `⎋`. **One line in the main chat**, a record like the take-back's and not a
  timed notice (`noticePaused`, UI-only, not restored by a reopen): `paused 2 of @backend (kit, rhea) · 1 waiting on you,
  left alone`, or `no agent of @backend is mid-turn`. It draws in every group chat that holds one of the team's threads
  (`focusAdmits` reads `to`) and in the one it was typed in; typed in a conversation it is also a notice, since that pane
  draws no group chat, and so it is with the chat scrolled back, where the line is out of view. It is drawn on the
  keypress, as `⎋`'s is: a write that fails is reported and the line stands. Refusals (a parked or ended target, a
  name nobody has, `@none`) stay notices.
- **The manager is never a member**, and `/pause @manager` and `@manager /pause` both stop its turn.
- **`@who /pause` is `/pause @who` for any who** (`mentionedTarget`, which 2026-12-20 made every target-command's),
  the manager, a parked or ended agent, `@all` and a name nobody has included, so it is done or refused and never sent
  as text. A mention nobody live answers to is otherwise text to the manager, which holds an interrupt tool and claude
  has no `/pause` to read.
- **`@none` is refused**, as for `/park @none`: no spelling takes every loose agent at once.
- **The word** is claimed on the corpus rule: no recorded `slash_commands` carries it, and claude 2.1.353's `init` (a
  scratch `HOME`) advertises no `/pause`, so it needs no owner-claimed exception. `teamTargetCommands` grows to
  `park`, `pause`, `quit`.
- **`slash.go`** was 797 lines and the max is 800, so `wakeVerbs`, which names neither the router's map nor its prefix,
  moved to `completion.go`, its caller.

---

## 2026-12-19 — `/usage` is Wake's, and draws the plan and the fleet (the owner, via wake-orch)

`/usage` passed through to the agent and drew claude's English as plain lines. The owner: take it over. It is an
owner-claimed word (`ownerClaimedCommands`): claude advertises it and there is no recording of it doing nothing, so the
claim rests on the ruling. `/cost`, its alias, still reaches the agent. Design and mockups:
`docs/superpowers/specs/2026-12-19-wake-usage-menu-design.md`.

- **Read-only, over the composer, like `/status`.** `↑↓` `⇞⇟` scroll, `s` sorts (tokens, context left, turns, name), any
  other key closes and is swallowed, `⌃C` closes and parks; a card in the pane comes first. `/usage @who` highlights a row.
- **A request/reply frame, not a report field** (`plan_usage`/`plan_usage_reply`): the asking window alone is answered,
  at once with what the daemon holds and again when a run ends, so reports do not grow and `rpc.SessionStatus` is as it was.
- **Tokens are claude's totals, per conversation** (the owner's pick over "since Wake started"): a result's `modelUsage`,
  cumulative, emptied by `/clear`, **restored by `--resume`** and inherited by a fork, subagents included (verified on
  2.1.353). The daemon keeps the latest per conversation in memory (`daemon/spend.go`), never lets it go backwards,
  moves an agent's figures when a wake re-files it, lets one agent own a conversation (a `/resume` takes it), and drops
  an ended agent's. A claude older than the restore (2.1.226's recordings show none) restarts a resumed total from
  nothing, so its row stands still until the new process passes the old figure.
- **A fork's inheritance comes off, read from claude's own transcripts.** A new fork takes the source transcript's last
  `cost-state` record within the bytes it had at the fork. A fork resumed by a daemon that did not take it (a `⌃Q` and
  reopen, a `/resume`) reads its own transcript's `derived-from` record for the source, and takes the source's last
  `cost-state` within the records the fork copied, so nothing about ancestry or figures is stored. A source that is gone
  leaves the fork counting what it inherited. Turns are results claude ran a model for, since the daemon started:
  a restarted daemon loses turns and what `/clear`ed conversations spent.
- **The week is read off `rate_limit_event` where it carries `seven_day`, and off claude's own `/usage` otherwise.** The
  corpus has events with either window alone, so `seven_day` cannot be the only source. The one-shot's reply carries a
  structured `usage_report` beside its English (UTC resets, each limit's kind, the model's name); Wake reads that and
  never the English, so no zone or year is guessed. A claude without it shows "a shape this build cannot read". The one-shot
  (`core.UsageCommand`) is `--print --safe-mode --tools "" --no-session-persistence --name wake-usage` with
  `crossSessionInbound: refuse`: safe mode ran no hooks (a plain run ran four) and loads no MCP server, and it is not
  `--bare`, which never reads the login. `$0`, `num_turns: 0`, 5 to 10 s. It runs only when the menu opens, once for
  every asker, within 30 s, and never again after it reaches a model, however the run ends; its process group is swept
  when it finishes. While it runs it is in claude's session
  registry, so Wake's peer listing drops it by name and directory.
- **Its session figure feeds the roster's bar too** (the owner), so a fresh fleet's bar fills on the first `/usage`. A
  warning from an API response of the same window stands, since `/usage` gives no verdict. `/usage` writes a reset to
  the minute, so two resets within a minute are one window.
- **Claude leaves a limit out at times** (the session was absent for a run at 23:42 that an hour earlier had it), so each
  limit is read on its own and a missing one keeps the held reading; a model's week is dropped once its reset has passed.
- **A login with no plan** (signed out, or an API key) answers with cost statistics and no report, which the menu says
  as "no plan limits"; output this build cannot read says so, and keeps the last reading with its time.
- **The reply's "What's contributing" section is never kept**, and the scrubber cuts it from recordings: it names the
  operator's skills, plugins and MCP servers.

## 2026-11-25 — `all` is a row that scrolls, and the agents with no team are a box of their own (the owner, via wake-orch)

The owner picked variant A-in-count of wake-orch's mockups: an `all · N` row, then a `no team` box holding the manager and
the loose agents, then the team boxes. And, of every mockup: "on scroll the --all-- should scroll like normal and should
not be anchored". The box under the pinned `all` read as "these are all the agents" when it meant "the agents with no
team", and `all` stood over a list it is a row of.

- **`all` is item 0 of the roster**, the one item with no agent (`rosterItem.all`). `allRows` and everything that read it
  went with the pin: `Column` and `Hit` are `View` and `At` (`At` answers for `all`'s row like any other), `rosterRows` is
  `rosterListHeight`, and the search bar's threshold is `searchBarRows+searchListFloor` with the floor 3 to 4 (all and three
  more), so the bar still needs the literal seven rows. A wheel notch is an item, so `all` leaves before any agent does; the
  count row counts items, `all` among them (`+1 above` with only `all` gone).
- **`all` stays a channel stop** for `⇧↑↓`, a click and `↵` wherever it is drawn, and **the channel pick stands while it is
  scrolled off** (`a.room.channel` does not read the window). The cursor on a scrolled-off `all` is a hidden selection like a
  team header's: it takes no key and says why (`rosterPickHidden`; the old `Header == BroadcastName ||` clause of
  `rosterSettled` is gone). `⇧↑` onto it pulls the window back to the top (`cursorRow` is item 0).
- **`no team` is a header that picks nothing** (`unteamedLabel`; `At` gives it no spot and `channelStops` no stop): the
  channel of a team is what a lone `@team` narrows to and the agents with no team have no address. It has a space, so no
  real team can be called it (a team is `[a-z0-9_-]`). It rides on the first loose agent's item, so it never parts from its
  first member, with no blank row under `all`; the first team keeps none when nobody is loose. **The box is never lit** -
  muted whichever channel is picked, as the mockups drew it: only `all`'s rule says all is picked.
- **N is `len(Fleet.OnRoster())`**: every non-ended row, the manager and parked agents included, and not the filter's
  narrowing (the bar already says `4/22`). It cannot disagree with the strip: both draw from the same `OnRoster`, and the
  strip counts every state once (`need you`, `working`, `idle`, `silent`, `parked`, `orphaned`, a finished turn as `done`
  instead of idle), so its segments add up to N; only `looping` is cross-cutting. `TestAllCountsEveryRosterRowAndTheStripAddsUpToIt`
  holds it. `Roster.total` is set where the sidebar is drawn (`appview.go`); 0 draws a bare `all`.
- **Supersedes** three rulings: 2026-11-06's "the pinned `all` is always drawn", 2026-11-19's "the pinned `all` row stays the
  one-row top edge (`allRows` is unchanged)" and its "the pinned `all` edge is sticky: scrolled over a team's walls it still
  names the channel a click picks". The sticky edge was a deliberate #249 choice; the owner reversed it.
- **A cut box runs on, and so does the no-team box**: scrolled past its first agent its walls draw with no edge, as a
  team's do. With `all` scrolled off above it that no longer reads as the old `all` box under the rule.
- **Not changed here (stale until the next landing refresh):** `demo/gestures/{34-drag,35-search,36-boxes}.json` name
  sidebar cells that shift one or two rows (the `all` row is no longer the box's top edge, and the `no team` header adds a
  row), so a re-take must re-read them.

---

## 2026-11-23 — the room trims its oldest thousand at three thousand messages (the owner, via wake-orch)

The owner's ask: "clear the first 1000 for 3k message". When the group chat holds 3,000 messages it drops the
oldest 1,000, so it swings between 2,000 and 2,999 and never grows past that. It replaces the 20,000-line cap that
dropped one line per message and the `/clear` reminder, which asked the operator to do by hand what the room now does.

- **A message is a line of the room's canonical store** (`Room.said.count()`): the unit the reminder counted and the
  old cap capped, so a line a focus or channel hides is one too. The trim is on that store and not per channel: a
  narrowed room holds as many lines as a whole one and loses the same chunk.
- **It trims on the 3,000th message**, not the 3,001st: the room is never drawn holding the cap. `roomRetentionEvents`
  (3,000) and `roomTrimEvents` (1,000) are the owner's two numbers, pinned by `TestTheRoomsCapAndChunkAreTheOwnersRuling`;
  every other test derives from them.
- **One rule, `roomTrimCount`**: none under the cap, then whole chunks until under it. A live append reaches the cap one
  message at a time, so it is always exactly one chunk. `Room.Before` applies the same count to the merged history and
  live lines but **sheds only history** (`min(roomTrimCount, len(hist))`): the live lines were all seen and, being under
  the cap, leave the room under it once the history is gone, so a restore never holds the cap and costs no live message
  (2,900 live and 400 restored hold 2,900). A first cut shed the oldest chunk of the merge, which cost a five-line
  restore into a full room 995 live messages with no notice; both reviews found it. A fresh window's restore is already
  bounded by `roomRawEvents` (1,600), so the rule bites a history that lands late among a full tail.
- **It extends `reclaimOldest`** and adds no mechanism: whole blocks leave `said` and the transcript with no re-wrap
  and no render (`TestATrimRendersNothingAgain`), one reclaimed-history line stands at the new top, a reader inside what
  stays keeps their rows, one inside the chunk is put at the oldest line left, and a selection follows or clears
  (`lineMoves`). Chunking is not a re-wrap saving - the gains are the 3,000-line window a resize re-wraps and one selection
  invalidation per 1,000 messages. A trim allocates by the chunk it drops, about 2 KiB an event
  (`TestATrimAllocatesPerDroppedEventNotPerWindow`, budgeted at the 6 KiB the `Before` guard uses).
- **A run of an agent's resumes survives it** (the risk a 1,000-line drop adds to a one-line one): a run whose head went
  in the chunk is not folded into, the next resume heads a new line and its count went with it; a run whose head stays
  keeps folding into it, its row redrawn in place (`TestAThousandDropAcrossAnOpenRunHeadStartsANewRun`,
  `TestAThousandDropLeavesARunWhoseHeadStaysFolding`).
- **Trimmed history stays gone.** `Before` re-derives history from `Room.raw`, every restored transcript, which a live
  trim leaves alone (cutting it can turn a private message public, `trimRoomRaw`). Left so, the next restore - a parked
  agent woken - brought the trimmed lines back above a live tail that had lost the messages between them (the
  code review's second finding). A trim that drops restored lines now sets the room's watermark (`Room.clearedAt`, the
  time of the newest of them, which `/clear` sets too) and `Before` ignores restored lines no newer
  (`TestTrimmedHistoryDoesNotComeBackWithALaterRestore`). Two restored lines sharing a millisecond across the cut would
  both go; accepted.
- **The notice** is `cleared the oldest 1,000 group-chat messages — agents untouched`, the reminder's own plumbing: a
  field (`Room.trimmed`, the messages dropped and not yet said), said by `announceTrim` when the room holds the keys, so
  a trim that happens in a conversation is owed until the room takes them back - through `App.withFocus`, the one place
  `a.focus` is written, so `⌃W`, `/quit` and `⇥` all say it, where the reminder's call sat in `refocus` alone - and then
  says the thousands together (`oldest 2,000`). An ordinary notice that times out. A restore sheds history the operator
  never saw as lines go, so it draws the reclaimed-history line and no notice.
- **Retires the 2026-10-19 reminder**; a bare `/clear` stays, and now also resets what is owed. A session resumed after a
  trim brings back only restored lines newer than what the trim dropped.
- **The per-event allocation guard measures a slope, and its 6 KiB budget is untouched**
  (`TestRoomBeforeMetadataAllocationStaysBoundedAtTheCap`). It used to divide the bytes one `Before` allocates by the
  events in the room. That is a per-event cost only while a `Before`'s fixed cost (the transcript rebuild, its maps) is
  spread over very many events: at 20,000 events main measured 6,139 B an event, 5 bytes under the 6,144 budget. At the
  3,000-line cap the same fixed cost is shared by 6.7 times fewer events, so the total over the room's 2,999 events reads
  6,144-6,146 B across runs - at or over the budget with no change in what one event costs. The guard now builds a half
  room and the fullest room and divides the difference in bytes by the difference in events, which is what one more
  retained event costs: 6,114-6,124 B across runs, 20-30 B (about 0.4%) under the budget, as thin a margin as main had.
  Adding a field to `roomLine` would turn it red, which is the point of a budget that sits this close. Both reviews
  judged the slope the honest measure at this cap.
- Checked by mutation, each red: the trigger a message late, a per-message shed, a restore that sheds live lines, no
  owed count, a fold into an evicted head, a count kept past its head, a count or an open kept past a merge that drops
  its line, a `hist` left standing after a trim, no watermark, a `Before` that does not honour it, a selection row short
  of the newest, a selection translation skipped, an announcement while a conversation holds the keys, none when `⌃W`
  closes it, a `/clear` that forgets nothing, a trim that re-renders, a notice that ignores what accumulated.

## 2026-11-21 — the sidebar's search bar (D1 of the jump picker's mockups), PR2

The owner picked D with the jump box (A): a search bar atop the sidebar for the agent you want to *see in place*, where
the jump box is for the one you want to open. Built on the same matcher (`agentfind.go`), so a few letters mean the
same thing in both.

- **In place, not re-ranked.** The filter keeps the roster's order (top block, then each team, attention within) and
  drops the rest; a team with no match drops out. The jump box ranks by match quality because it is a list of one
  kind; the sidebar's order is its own and a second opinion here would make the two disagree about who is first.
- **Click to focus; `⌃F` never does.** Every other left press lets go (`App.press`), so the bar holds the keys
  only while a press landed on it, and that click closes whatever else read the keys (the jump box, a picker, a view:
  `closeModalsExcept`, the list `withFocus` shares), so nothing is lit and dead under it. Not a modal (settled with the
  owner's defaults): a key it does not read lets go and goes on to do its own job, because a search field in a sidebar
  is not worth swallowing `⌃X` for. **`⌃C` is the exception: it lets go and parks nothing** - a review found that
  typing homes the cursor on the first match, so a `⌃C` to cancel the search would have parked it; the next one parks
  as ever. A dispatch row opened from the bar shows its dispatch, as a click on the row does.
- **The filter stands.** After a click elsewhere it stays, the glyph and `N/M` in the accent, until `esc` clears it
  (`esc` is clear-and-return, one key). A sidebar too short for the bar and a list draws neither the bar nor the
  filter (`activeQuery`); the query is kept and applies again when the room is back.
- **`all` is a rule when nothing loose is under it** (`Roster.Column`): a filter that matches no loose agent, or a
  roster of teams alone (the manager stopped), no longer draws the top edge of an empty box. (**Superseded 2026-11-25**:
  `all` is always a plain rule, the first row of the list, and the no-team box is its own box; `Column` is gone.)
- **One source, five readers.** `rosterAgents` replaces the roster's own reads at the draw, the click, the window,
  `cursorAgent` and `pickAgent`; the strip, the board, the channel logic and the jump box keep `OnRoster`. A new reader
  of "the sidebar's agents" is `rosterAgents`, never `OnRoster`.
- **A hidden selection takes no key and says why**, the wheel's 2026-11-06 ruling extended: `cursorFilteredOut` joins
  `rosterPickHidden`, and `unseenOr` answers `pickFilteredOut`. Typing moves the cursor to the first match when its own
  is filtered out, so the common path never meets the refusal; it meets it only when a report changes the fleet under
  a standing filter. `⌃X` can still select an agent the filter hides - it opens that agent's conversation, so its pane
  is its own proof.
- **One opener.** `openedBy` is the jump box's and the bar's: an agent already drawn is only focused, whichever key it
  was, and a refusal is an agent that was not drawn and still is not.
- **Not built (`deferred.md`):** matching a team or directory, a keyboard way to focus the bar, and the composer's caret
  going dark while the bar holds the keys (a focus sync that would kill its blink loop without a `Refocus`).

## 2026-11-20 — ⌃F and `/jump`: find an agent by a few letters of its name; fork is `/fork`

The owner runs 40-50 agents, and walking the sidebar with ⇧↑↓ is too slow. `wake-orch` briefed mockups of four
shapes (the throwaway take is outside the repo); the owner picked **A, the compact box over the composer**, with
a rule between the filter line and the results, and the sidebar search bar (D1) as a second PR.

- **The key is ⌃F, and fork moves to `/fork`** (the owner's ruling, on seeing the key analysis). ⌘F reaches no
  macOS terminal (`keyprobe_test.go`: ⌘ belongs to the terminal's menus, and bubbletea v1.3.10 has no Kitty
  keyboard protocol); ⌃K would have cost the composer's delete-to-end-of-line, which Claude Code binds too; ⌃P is
  the text area's line-up and the completion menu's walk key; ⌃G/⌃L/⌃S are Claude Code's editor, redraw and stash.
  ⌃F is the "find" letter, and Claude Code binds no ⌃F, so `keymap_test.go` needs no `acknowledged` row (it still
  shadows the text area's character-forward, as fork did). **⌃K stays unbound by Wake.** A key cannot move without
  the thing it was moving off, since `legendEntries` is a bijection with `App.key`.
- **`/fork [@who]` is the old ⌃F, one path.** Bare it is `dmTarget`'s (the conversation on screen, else the roster's
  pick, else the first agent in attention order), `/fork @who` is that agent as `/status @who` names one, `@who /fork`
  aims it from the room, a team is refused like every target-command but park and quit, and the daemon's refusals
  are untouched. It is in the closed set because no recorded `slash_commands` carries `fork` (checked against 2.1.322).
  `forkOf` writes the one `FrameFork`. Bare `/fork` joins bare `/status` and `/mcp` in refusing a selection the wheel
  scrolled out of view; ⌃F leaves that list, since it reads no selection.
- **The list is what the sidebar lists, in attention order, not its section order.** The sidebar is the loose agents,
  then each team's section, ranked inside each - a blocked agent in a team is first only in its own box. The picker
  takes `Fleet.OnRoster()`: sessions parked in this run are there, as in the sidebar; the park book is `/resume`'s.
- **A better match comes before attention.** Within a match quality, blocked agents first, then the order
  `OnRoster` gives. The first draft put blocked ahead of everything, and typing `db` then `↵` opened a blocked
  `docs-bulk-upload` (found only by its letters in order) over `db-migrate`. With nothing typed every agent is
  the same quality, so the box is attention order, blocked first, as the owner asked.
- **A box nobody can see takes no key.** The pane's rows for a menu are what `menuRoom` leaves under a card; with
  none, `⌃F` says the pane is too short, and a resize that leaves none closes the box on the next key (handled,
  not declined: a declined key's App is thrown away). A card's page the wheel scrolled off the composer has the box
  off too: `⌃F` brings it home, and a key that arrives with it away only brings it back, as a send does.
  The cursor is pinned to an agent's id from the first look.
- **`↵` is a click.** It calls `openInNewPane` (an agent already on screen is only focused) and ends in the
  helper the click's drop ends in (`selectOpened`), so the two cannot drift - in a window that carries one column
  that is the click's rule too: it replaces the pane on screen (`jumppickernarrow_test.go`). Any open key on an agent already drawn only focuses it (a refused ⌃B there would close the box with the keys still elsewhere). `⌃B` and `⌃D` are the open keys'
  placements; a refused `⌃B` keeps the box and the typed filter.
- **One query editor.** `/wake-help`, the jump picker and `/resume` edit their filter with `typedQuery` and
  `backspacedQuery` (help.go): no leading space, one between words, nothing unprintable, `queryMax` runes. The
  resume picker's own older copy is gone, so it now strips a pasted newline and bounds a paste too
  (`TestResumePickerQueryEdgesAreTheSharedNormalisers`).
- **Matching is on the name as drawn**, case and spaces ignored: its start, a run inside it, its letters in order.
  Not team names, not directories (deferred).
- **Not everywhere.** A `/workflows` or `/wake-help` view takes every key in its pane, so ⌃F is not read there
  until it is closed; the board closes on the key and goes on to open the box.

## 2026-11-20 — the task tools follow Claude Code's default: Wake does not turn them on (the owner, via wake-orch)

wake-orch's check of the task-label surfaces found the pinned checklist and the working label on the conversation
line, the room line and the `/board` row never fire for a default agent.

- **It is the model.** Claude Code's public docs ("Task tool availability", code.claude.com/docs/en/tools-reference)
  offer `TaskCreate`/`TaskUpdate`/`TaskGet`/`TaskList` by default only on Opus 4.7, Sonnet 4.6, Haiku 4.5 and earlier,
  and its CHANGELOG dates the change (2.1.233 took them off the newest models, 2.1.268 made it the allow-list). The
  corpus fits: before 2.1.233 Sonnet 5 and Opus 5 inits list them (a `--tools`-restricted run lists none); from 2.1.233
  on every init that lists them is Haiku 4.5 or Sonnet 4.5, and every Sonnet 5.x, Opus 5.5 and Haiku 5.5 init from
  2.1.281 on lists none.
- **The ruling: Wake does not export `CLAUDE_CODE_ENABLE_TODO_TOOLS=1` to its agents** - not in `core.agentEnv`, not
  anywhere - and follows Claude Code's own default, since claude is going that way. An operator who wants the list
  exports the variable before the first `wake` of a fleet: Wake passes the environment through (`core.agentEnv`
  scrubs only the nested-session and launcher variables) and a daemon starts its agents with the one it began with.
  `docs/user_manual/02-main-chat.md` says so.
- **Why not forced.** Observed once, unrecorded (haiku-5-5, claude 2.1.328, tools on): a three-item job cost ten extra
  tool calls - a `ToolSearch` to load the deferred tools, three `TaskCreate`, six `TaskUpdate` - and the tools'
  definitions and reminders sit in every agent's context, times thirty agents. The docs say newer models keep track of
  multi-step work without a written checklist.
- **What goes with it.** With the tools on, the label of the item in flight is its `activeForm`, else its subject:
  claude's CHANGELOG (2.1.69) made `activeForm` optional, and that same run sent none (observed once, unrecorded). The
  fallback is held by `internal/ui/checklist_label_test.go`, and the airlock's decode of a subject-only `TaskCreate` by
  `internal/core/checklist_op_test.go`. A blank label or subject is not a label. The fallback widens the known
  subagent-commingling gap (`deferred.md`, 2026-08-26): an unlabelled subagent item can now reach a parent's line.

## 2026-11-18 — the room folds an agent's repeated "↻ resumed" lines into one counted line (the owner, via wake-orch)

The owner's screenshot of a Singularity room: the same dozen agents' `↻ name resumed after the usage limit`, again
and again. They are real, separate `continue`s (`resumeOnLogin` resumes every stopped agent on each account flip,
and the limit stops them again), so the daemon is untouched and only the room's drawing folds
(`internal/ui/roomresumefold.go`).

- **The rule, one pure step** (`resumeRuns.step`), run per change by `Room.appendLine` and over a restored batch by
  `foldHist`, never per frame. An agent has one open run, opened by a resume. The next resume of the same kind
  (limit vs connection) is **not a line of the room**: the head is redrawn in place as `↻ name resumed after the usage limit ×N`.
  Any other line in that agent's thread (`focusAdmits`: its prose, an ask, a message to it, a broadcast) ends the
  run, so a resume the agent answered is followed by a new line. Another agent's lines between never end it. Wake's own
  room lines with no addressee (the `/login` panel, `/adopt`'s listing, a picker's echo, a bare `!cmd`) are drawn in every
  thread, so they end every run: a resume after one is a new line below it. An answer the room never drew (a conversation
  that is open holds its turn private) does not end it, and a restore agrees.
- **A failed turn's `⤷ turn ended, nothing said` is part of the run** (live). The brief assumed the limited turn
  leaves no other room line; it leaves that marker (the failed turn's `result` is a `KindTurnEnd`, `api-error-auth.jsonl`).
  Only a marker the API failed is transparent: `appendLine` stamps it `noticeFailedTurn` from the fleet's per-agent
  failed bit (#220), true exactly at a failed turn's end. The first marker after the head stays drawn, later ones fold
  away. **The run follows how a turn ended, not whether it did work**: a turn that used a tool and then hit the limit
  again is a resume that re-stopped and folds (the owner's spec: "a turn that ended on the limit or an unreachable
  API"); a turn that **ended successfully** with nothing said has an unstamped marker, which ends the run and stays.
- **Restore has no failure evidence.** The brief said the failed turn's `KindAPIError` is on disk; `decodeTranscript`
  drops every `isApiErrorMessage` record, so a restored room holds bare back-to-back resumes and folds those. The one wrong
  case: a restored resume whose turn did only tool calls and said nothing (invisible in the restored room) folds with the
  next resume. Not recovered - it would mean changing the airlock decoder every history path shares. A restored run and the
  live run after it are two lines (each part is folded from nothing).
- **Cost.** A fold walks back from the transcript's end to its head (the distance from the tail, one `roomLine` copy per
  step). The runs map is cloned per run change; in a capped room where every line opens or ends a run `Before` allocates
  about 330 bytes an event more than the 6,138 it takes without resumes (the budget test's fixture holds none).
- **The resume the agent answers is the last one its run counts.** The fold is decided when the resume is announced,
  before its turn's outcome exists, so `R ×4` can end in a resume that worked; the answer then ends the run.
- **No per-line state.** `roomLine` is copied through every history merge and `room_retention_test.go` budgets
  `Before`'s bytes per event at 6,144 against a measured 6,138 - a new field on `roomLine` (even a bool) fails it. So the
  count is `Room.counts`, by the head's line id (a head that counts, nothing else), and a folded line is dropped, not kept
  hidden: it costs no row, no retention slot, no `/clear` reminder tick. The failed bit rides the marker's own event
  as a UI-defined notice (as `noticeTakenBack` does).
- **Nothing a reader holds moves.** A resume is one muted line however wide the pane, so the head's row is rewritten at
  its own height (`transcript.rewritten`): no `lineMoves`, no scroll or selection to translate. The room has no last-read
  markers (the DM's `lastread.go`); its anchors are the scroll offset and the selection, both row indices. The count is
  drawn last and the words are cut first, so a narrow pane keeps the figure. A head a focus hides takes the count and shows
  it when drawn; a head retention reclaimed leaves nothing to fold into, so the next resume heads a new line.
- **The conversation still draws every resume.** Each `continue` is a message the model read and the DM is the
  record at Claude Code's fidelity; its event marks, retention and rewind targets anchor to events, and the screenful
  was the fleet's, not one thread's. `deferred.md` keeps it.

---

## 2026-11-18 — the update cue follows newer releases; only the strip's marker moves forward, the cache mirrors GitHub

A room left open named the first newer release it heard of for as long as it ran (`deferred.md`'s gap, now
built): the hourly keystroke ask continues after a release is known, and a strictly newer answer replaces the
strip's marker. A failed, equal or older answer leaves it (`ui.dueUpdateCheck`). The marker never clears
in-process: the build's version is compiled in, and `wake upgrade` replaces the binary on disk, not the window.

- **The cache does not move forward only** (wake-orch, 2026-11-18, after two reviews). A guard that never wrote an
  older release over a newer one was built and dropped: a release pulled or rolled back (cache v0.1.17, GitHub's
  latest back to v0.1.16) stayed named by every window and its daily notice, while `wake upgrade`, which asks
  GitHub live, said v0.1.16 was the latest; only deleting `~/.wake/update-check.json` ended it, and a mistagged
  v1.0.0 would hide every real release under it. Probed over 30 days: 30 notices with the guard, 0 without, where
  the cache reset at the first daily ask. The guard's gain was a stale edge's older answer hiding the marker from a
  new window for at most a day, and an open room already keeps its marker. `TestThePulledReleaseIsForgottenAtTheNextDailyAsk`
  pins it.
- **Accepted:** a window left open and typed in repeats the once-a-day notice (the shared `Notified`), where it was
  once per process; and a failing release host (offline, a 5xx) is retried on the hourly key by a room that knows a
  release too, as one that knew none always did (10 s timeout, off the draw goroutine).

---

## 2026-11-12 — the completion menu walks every offer: a window over the matches, sized to its pane, moved the least distance

The owner's report: "for like the / menu that pops up/@ menu that pops up, if i use down arrow, i cant
'scroll down' to new fields that should be next in the menu... this should be a feature", ruled by
`wake-orch` against `origin/main` 6e27337d. The menu cut its matches to `completionRows` (23, Wake's own
verb count) and kept a count, so ↓ clamped on the last drawn row and the rest read "N more - keep typing",
reachable only by narrowing the draft. There were two cuts: `completion.bounded` and the file search's
`rankPaths(…, completionRows)`.

- **The menu keeps every match, to a ceiling, and draws a window over them.** `completion.offers` is the
  full list; `completionCeiling` is `pathScanMax` (512), the most one directory read takes, so the listing and
  the ranked search stop at one bound. A bare `/` over a session advertising 133 commands plus Wake's verbs
  is under it. Past it `more` counts what was left out and the key line says to keep typing.
- **The window is the rows the pane can draw, never more** (wake-orch, after the first review, reversing the
  short-pane deferral). The pane clips a menu block from the bottom (`menuRows`), and a window of
  `completionRows` rows in a short pane kept the cursor on the last row for the whole walk - the row the
  clip cuts - so ↵ and ⇥ took an offer nobody saw, at 28 rows and under. `windowed` sizes it to
  `menuRoom - 1` (one row is the key line), so the menu is exactly what the clip left and the drawn height is
  unchanged. It is stored on the menu (`completion.rows`) and re-made where the offers, the draft or the
  geometry change: `recompleted`, a read or git landing (`pathsScanned`, `pathsIndexed`), `resizePanes`. A
  walk only scrolls. A card over the menu takes none of its rows (the page scrolls to the box,
  `pagescroll.go`), and a picker closes the draft, so nothing else is stacked over it.
- **The window moves the least that shows the cursor** (`windowedTo`: `band.reveal` and `clampScroll`, the
  board's rule, so no scroll arithmetic of its own): not at all while the cursor walks inside it, one row
  when it leaves an edge. Not centred (`windowAround`, the resume picker's, is) - a menu one types over reads
  as a list that holds still. A new draft starts at the top; a report or a peers reply keeps the cursor on its
  offer and the window where it was. ↑↓ and ⌃N/⌃P clamp at both ends as before.
- **The ceiling is measured, not guessed.** `rankPaths` keeps k rows by sorted insert, O(k) each.
  `BenchmarkRankPathsAtTheBounds` (50,000 names of 160 bytes, one-letter query), k=23 → k=512: 2.2-2.9 ms → 3.0-3.6 ms
  in git's order, and 3.0-3.7 → 12.6-13.4 ms in the order where every name ranks ahead of the last, which git's
  sorted output rarely produces. A query change, never a frame, and under one. The benchmark now runs both orders.
- **The key line says which way, and apart what ↓ reaches from what only typing does**, in the roster's words
  (`countWords`, shared with `countLine`): `+5 above · +12 below`, then `· +K more - keep typing` for matches past the
  ceiling or names git never indexed (`index.left`), which are not below anything. A listing the read cut at
  `pathScanMax` says `listing cut at 512` (`readDirBounded` reads one past the bound to know, so a directory of
  exactly 512 is whole). It did not ask for typing, which only narrowed the 512 read; since BUG-97 (2026-12-29)
  typing reads the directory again for the prefix typed, so what the first 512 left out is reached by typing, and
  the line says `listing cut at 512 - keep typing`, as it does past the ceiling (the owner's go, via wake-orch).
  Nothing outside the window: just the keys.
- **A menu on screen is measured again after every message** (`rewindowed`, Update's seam, only while
  `completionUp`): a pane's chrome grows from events no rebuild sees - a checklist landing, a done line, an armed
  cue (esc, ⌃O, ⌃Q), a mode receipt wrapping the status bar - and the pane clips from the bottom. The second review
  found the checklist case; `TestAChecklistLandingKeepsTheCursorDrawn`.
- **Every menu is this one.** The room's `/` and its `@who /cmd` bridge, the room's `@` (agents, teams, `all`,
  the machine's sessions behind a manager relay, the one-directory listing), a conversation's `@` (peers, sessions,
  agent types, the fuzzy file search or the listing), the `/team` argument and the answer box's menu all build a
  `completion` and go through `bounded`, `windowed` and `View`. The `Picker` (`/effort`, `/model`: seven fixed
  rows) and the resume picker (its own window) are not `completion`s and are untouched.
- **The mouse is untouched.** A click on an offer did nothing before (the menu rows are chrome that takes nothing,
  `mouse.go`) and still does; the wheel over the menu scrolls the transcript. Click-to-accept, a wheel for the
  menu and a page key are features of their own (deferred.md, 2026-11-12).
- Wake-side only, for claude 2.1.322: the offers still come from `init`'s `slash_commands` and the file index; no
  protocol, airlock or argv change. Tests: `completionscroll_test.go`, `completionwindow_test.go` (the sweep over
  pane heights 16-50, room and conversation, every cursor; the rebuilds that once left the window past the offers),
  pty `cmd/wake/completionscrollscreen_unix_test.go` (tall and 24 rows).

## 2026-11-09 — park, quit and resume a whole team

The owner asked whether a whole team could be quit; there was no way, so he said yes to a team park
and a team quit, and asked for `/resume <team>`. `wake-orch` relayed the brief and ruled on three
calls. Built in `internal/ui/teamverbs.go`.

- **The words.** `/park @backend`, `/quit @backend` and `/resume backend` (or `@backend`, since
  `/resume` already drops the mark). `park` is a new command: park was only ⌃C, and no recorded
  `slash_commands` carries the word, so it is claimed on the corpus rule. `/park @sydney` parks one
  agent and bare `/park` parks what ⌃C would; both go through ⌃C's own `parkOne`, so its blocked refusal
  is not copied.
- **Members are the set `@backend` reaches**: `App.live` with the tag. So the manager is never one (its
  lifecycle stays `/manager` and `/manager-stop`), and a verb cannot disagree with a team message about
  who is on a team.
- **A name resolves the way `core.Resolve` routes it** (`aimAt`): a live agent, then a team with a live
  member, then a parked agent, then a team whose members are all parked (which says so and names
  `/resume @backend`). `/resume <x>` has no live candidates, so it tries a parked session named x, then a
  team with a parked member. In both the name wins. A name/team collision can still happen, since the
  daemon does not yet refuse one (`deferred.md`).
- **The fan-out is the window's**: N `FramePark`, `FrameStop` or `FrameWake` frames in one `App.write`, as
  `/reauth` and `/resume all` write theirs. There is no new frame and no `SessionStatus` field. The daemon
  test `TestATeamParkedAndWokenBackToBackKeepsItsTeam` pins that frames written back to back keep each
  member's team through the park and the wake.
- **Park** skips a blocked member, for `parkWouldDeny`'s reason, and the keypress notice names it. The
  report confirms once for the team (`@backend is parked - /resume @backend brings it back`) rather than
  once per member, because per-member lines would fight over the one notice slot. A member whose park the
  daemon refuses, or that ends instead, holds that line back, and the refusal shows. A new team park
  replaces the team's old wait, and a hand park takes a member off it, so a lost member never silences a
  later confirm. The park's one rule is `parkable`, shared with ⌃C's `parkTarget`. A typed `/park` at an
  agent already parked says so; ⌃C stays silent.
- **Quit asks first, in a Picker, not in a legend arm** (`wake-orch`'s call 2). The legend arm would have
  ↵ confirm what ↵ armed. On `/quit @back`, one ↵ accepts the completion, the next sends the command, and
  a third would stop the team: the same-key confirm `detach.go` rejects. So the confirm's cursor opens on
  `never mind`, ↓ then ↵ quits, and esc closes it.
  - Its targets are resolved when it opens and held. Only the ones still live are stopped; one parked
    since is left alone, and a member who joined afterwards is not touched.
  - Blocked members are stopped, as `/quit` stops one (a stop has no wake).
  - Parked members stay parked, and a notice names them. *Amended 2026-12-01: the confirm's card names them, and
    the notice is gone.*
  - Rows drop per window through `awaitingQuit` and `departedQuit`.
  - This reverses the teams design's "never team-wide `/quit`", on the owner's yes, with the confirm as the
    answer to "a set is worse than a cursor".
- **The Picker grew three rules that every picker now keeps.** A picker reads keys only while it is drawn:
  - ⌃C closes it and parks, as over the resume picker, so the kill switch's first press visibly does
    something.
  - A focus change closes it (`withFocus`). A picker is drawn only over the pane holding the keys, and one
    left open read ↓ and ↵ in the next pane undrawn.
  - It yields to a card in its pane, which takes its place and whose page could scroll it out of sight: it
    draws nothing and reads no key until the card is answered (the adversarial review's finding: ↓ ↵
    meant for a plan card quit the team).
- **The room bridge folds a team** (`wake-orch`'s call 1): `@backend /park` and `@backend /quit` become
  `/park @backend` and `/quit @backend`, as `@sydney /quit` already becomes `/quit @sydney`
  (`teamTargetCommands`).
  - This is the argued exception to the team refusal. That refusal exists because a per-agent
    command would reach N claude processes as literal text, and these two now take a team themselves.
    The fold also resolves the same way the router does, by construction.
  - Every other Wake target-command still refuses a team (`TestEveryOtherTargetCommandAtATeamIsStillRefused`),
    and the set is pinned to exactly these two.
  - A team with nothing running is folded too (`mentionedTarget`). `core.Resolve` fans out to live members
    only, so `@backend /park` would otherwise reach the manager as text.
- **Completion.** `/park` reaches the `/` menu through `wakeWords`. In the room, `/park @` and `/quit @`
  already offered a live team as `(team)`. `/resume ` with one character typed offers the parked
  sessions, then teams with a parked member (which the `@` menu, keyed on routing, leaves out when no
  member is live), then `all`; a parked name wins its team. `/resume manager` still sends as typed
  (`routed`).
- **Not built.** A roster header action, such as ⌃C on a picked header parking its team, is in
  `deferred.md`: ⌃C is a reflex key and ⌃C⌃C is the emergency exit. Also not built: `@all /park`.

---

## 2026-11-06 — the wheel over the right sidebar scrolls the roster

The owner's ask ("if mouse over right side bar, that should scroll too", "for in case i have more agents
then what can curentl be showin the right side bar"), with `wake-orch`'s rulings against `origin/main`
9fd48573. Before it, the wheel over the sidebar scrolled the focused pane, and an agent below the fold
could be reached only with ⇧↑↓.

- **A roster that fits takes no wheel.** The old fallback made the same gesture over the same place change
  meaning as the fleet crossed the column's height, both ways; the wheel elsewhere moves only what is under
  the pointer. The sidebar is its own rows, `all` and the usage bar's foot; the strip and the notice row
  under its column keep the focused pane's wheel.
- **By items, never lines.** An item is an agent with the gap and team header it leads with, so a header
  never parts from its first member (the teams feature's atomic-header trap) and View, At and Hit walk whole
  items as they did. One notch is one item, clamped at both ends (`lastTop`), so a flood past the end
  leaves nothing to unwind.
- **The wheel holds the window and never moves the selection; a selection the held window does not draw
  takes no key** until it is drawn again: ⌃C parks nothing, esc interrupts nothing, ↵ and ⌃D/⌃Y/⌃B/⌃F open
  nothing (no fallback to the first agent), bare `/status` and `/mcp` find no target, the ⇧⇥ hint falls back.
  mouse.go's rule is that reading is not focusing, and in the room esc on an empty composer interrupts the
  roster's selection; the board's carry would let a passive wheel re-aim it. One predicate,
  `rosterPickHidden`, read by `pickedAgent`, `pickedHeader` and `dmTarget`. The other two options the owner
  was asked about would each land in one place too: a key that first scrolls a hidden selection back into
  view would be one guard in `App.key` ahead of the keys those three serve, and the board's carry would be
  its `landing` called from `wheelRoster`. Nothing selected hides nothing (the keys fall back as they did).
  The pinned `all` is always drawn (**superseded 2026-11-25: `all` scrolls like a row**), and so is the conversation holding the keys, as its pane: ⌃F in it
  forks it however its row scrolled - but a subagent row under it is a row like any. A refused key says the
  selection is out of view (`pickOutOfView`). The room's `/` and `@` menus only offer, so they stay on the
  selection (`cursorAgent`).
- **Decided on a change, never per frame.** Update's seam (`rosterSettled`) compares the selection before
  and after each message: a change lets go of the hold from where the window was *drawn*, so a click on a
  drawn row moves nothing, and stores where it is drawn after, so a re-rank that keeps the cursor on screen
  moves nothing either. ⌃X lets go of the hold itself the same way (`rosterLetGo`), since a jump onto the
  selection it left is no change to the seam. While held, it works out whether the selection is drawn only when the fleet (one
  `agents` map per write: `Fleet.same`), the window or its rows changed, and stores it; `pickedAgent` reads
  a field. A roster that comes to fit lets go of the hold.
- **⇧↑↓ move the window the least that shows the cursor**, as the board's arrows do, where the cursor used to
  be pinned to the window's top row and every step scrolled the list. A re-rank and ⌃X go the same way, from
  where the window was left, so a selection ranked back into it returns the window there.
- **The count says which way, on its one row**: `+5 above`, `+3 below`, `+5 above · +2 below`, and
  `+7 more` where both do not fit the column (never at the sidebar's 23 cells under a hundred agents). The
  workspaces sidebar keeps `+N more`. The board, the workspaces sidebar and page keys for the roster are
  out of scope.
- **Cost.** Nothing per frame: the window is still `rowsFor` arithmetic, drawn once. Each notch and each
  selection change works one window out. While held, a message that changed the fleet works one out in
  the seam (about 6µs of a 25-agent Update's profile, plus the copies ranking makes).
- **Known limits.** An item taller than the column draws as the count alone, as a cursor on one always did.
  A held window keeps its first item through a re-rank, so the agents under it reorder in place. A window
  that starts inside a team draws the rest of it without its header, which rides on the team's first
  agent - as the window that followed the cursor always did, and as the board's sections do.

## 2026-11-06 — the wheel over a draft taller than its box scrolls the draft, the view only

The owner's ask ("if i scroll while cursor is on query box, it should scroll query"), with `wake-orch`'s
rulings against `origin/main` fa87e320.

- **The view, never the caret**, as an editor's wheel moves it. A wheel that moved the caret would put the
  words typed after a quick re-read into the middle of an earlier paragraph. The next key that reaches the
  box brings the view back to the caret, and so does any change to the draft; a key the App takes without
  touching the draft (`⇥`, `⇧↑↓`) leaves it. A click in a scrolled box lands on the drawn character and
  keeps the view.
- **It stops at the draft's first and last row** rather than carrying on into the transcript, browser
  style: under three-row notches and wheel floods a carried wheel jumps the transcript after any
  overshoot. One `case` in `Composer.Wheel` is the whole decision, so the other choice is a one-line flip.
- **Held in bubbles' own viewport, not a second text area.** bubbles keeps the offset to itself and moves
  it only to follow the caret, so the caret is walked to the window's last row and then its first, an
  Update after each, and put back with no Update after. It survives because `reposition` leaves a held
  view alone and a blink reaches only the caret while one is held (`textarea.Update` ends with
  `repositionView`). Nothing runs per frame.
- **The box the frame draws.** `drawnComposer` laid every pane out afresh, while `Room.View` and `DM.View`
  re-lay only what moved, so in a short conversation with a menu up the two put the box a row apart - on
  `main` too, where a drag or ⌫ in the query box was already a row off there. Both read `laidOut` now,
  and the tests hold every box the mouse reads to the rows `App.View` draws (the second adversarial pass:
  the first round's tests compared `composerRegion` with itself).
- **The box as drawn, not as the pane holds it.** Chrome drawn above the box changes its height in a pane
  short of the ten-row cap: a menu drops the gap over it, the room's working line, a compacting or retry
  line take rows. So the wheel runs on the drawn composer (`drawnBox`, the query-box selection's own
  placement), whose fit sets the height of the viewport every copy shares, and writes its view back.
  Before that, the walk ran at the height a draw copy had left on that viewport, and the adversarial
  review had ⌫ over a highlighted row in a short room with a menu up delete the row below it.
- **The box is its borders too**, so a room, a conversation and either half of a stacked column hit the
  same way; a card's page scrolled off its rest, or cut by a pane too short for its card, keeps the page's
  wheel, as a press there takes a screen selection.
  A one-row draft, or a wheel above the rows a box can take at its pane's foot (`wheelFoot`), is turned
  away before any layout; otherwise each notch lays the pane out once to find the box, as a press does.
- **Known limits.** A wheel forgets the arrow keys' remembered column, because bubbles' `SetCursor`, the
  one way to put the caret back with no Update, zeroes it. A held view within two rows of the draft's
  foot, in a pane whose held box is taller than the drawn one, lets go at the pane's next re-lay; one
  drawn in a box taller than it (a working line gone in a short room) shows the caret's rows until the
  box is drawn short again. A mouse message disarms before it is measured, so with an arm's cue up a
  notch on the box's top border lands a row above the box.

## 2026-10-29 — glamour's list of a grid's links keeps a row per link

`wake-orch`'s rulings, against `origin/main` 81e3377e.

- **The defect.** glamour lists a grid's links under it, `[n]: text address` a row each
  (`printTableLinks`; images in a second list, in ImageText's colour, which reflowProse never touched).
  The label is unstyled, since Wake leaves `LinkText` plain, so `reflowProse` read the list as a
  paragraph and ran it into one, wherever the grid was drawn: alone in its place (`reflowedBelowGrid`
  handed it on as prose), or inside a document (a reply defining a reference link, a list item). A copy
  ran it together too. Prose and lists draw no such list - their links are inline - so the defect is a
  grid's alone.
- **The fix is in `reflowProse`:** from a group that `[1]: ` opens, each next label in order starts a
  group of its own, to the next blank row, as an enumerator after an enumerator does (`startsItem`).
  Each entry is re-wrapped alone and comes back as drawn, since glamour truncates the address to fit,
  and an entry glamour wrapped itself (its text wider than the block) keeps its tail. Two Codex finds
  and a code review shaped it:
  - The list is a run, not a group. glamour pads ` [1]`..` [9]` to `[10]`'s width and not a wrapped
    tail, so ` [9]`'s tail sits at `[10]`'s lead, and a split read off the group's first row ran `[10]`
    into it, drawn and copied. A first cut that extended `startsItem` itself had that hole.
  - The run reads only the label it counts to. In a list item glamour draws a paragraph after the
    table straight under its list, with no blank row, so a run that took any label split that
    paragraph at a `[1]: ` its wrap put first on a row.
  - And it ends only at a blank row. An entry, or a wrapped tail, holding box drawing is a row
    reflowProse leaves as drawn; ending the run there ran the entries after it together (code
    review), so such a row still counts its label.
- **Rejected, each measured:**
  - A tag on `LinkText`, as `itemTag` marks an item. glamour gives a child style's non-empty
    `BlockPrefix` to every render of it (`cascadeStylePrimitive`), so the tag rode on prose links and
    into grid cells, and landed before the margin, which stopped a paragraph opening with a link from
    reflowing. No glamour style belongs to the list alone.
  - Leaving a run that opens `[1]: ` as drawn, down to the blank row under it (the first plan). glamour
    runs a typed list of sources (`[1]: Smith…` / `[2]: Jones…`) into one paragraph, so the run kept
    glamour's wrap instead of the greedy one at 80 of 101 widths (20-120), and at 20 `fitToWidth` cut
    an over-long row to a lone `-` at column 0.
  - A lookback to the grid above the list: it misses a one-column grid's list in a document, and a
    table drawn alone hands reflowProse no grid to look back to.
  - `WithInlineTableLinks`: addresses move into the cells, a product change that flips most link tables
    to records.
- **The accepted residual.** A paragraph that a typed list of sources opens keeps the greedy wrap; only
  where glamour's wrap starts a later source on a row does that source keep the row's start - 7 of 101
  widths for the measured two-source paragraph, every row still greedy and the copy the one paragraph.
  A wrap that opens a row with `[1]: ` mid-paragraph changes nothing, since no list is counting; one
  that opens a row with the very label a list item's list counts to next, in a paragraph under it,
  would split there.
  `TestAParagraphOfLinkLabelsKeepsTheGreedyWrap`, `TestAWrapOpeningARowWithALinkLabelStaysProse`.
- **Not this fix: a block's trailing paragraph inside a list item.** glamour draws no blank row
  between a table in an item and a paragraph after it in the same item, so on `main` that paragraph
  runs into the next item (`after the table 2. item two`), links or none; with links, the list's last
  entry takes it too, as on `main`. It is reflowProse's grouping inside an item, not the list's, and
  is left for its own fix (code review).

---

## 2026-10-27 — `/wake-help`: every key and command, derived, in a pane view

The owner's ask ("a /wake-help that displays all of the shortcuts and cmds wake has so if someone needs
to learn something or remember something"). Rulings (`wake-orch`'s, against `origin/main` 36fb1370):

- **The name.** `wake-help`, a plain claim on the corpus rule: no recorded `init` advertises it, so it
  needs no recording and no exemption. **A bare `/help` is not claimed**, and is the option left: it is in
  the hand-written passthrough five, claude's headless answer ("isn't available in this environment") is
  not recorded, and claiming it would take `testdata/stream/bare-help.jsonl`, a `bareOnlyCommands` entry
  (count 2→3) and its removal from `claudeCommandsThatMustPassThrough`.
- **A pane view, not `/status`'s menu.** The menu is bounded by `menuRoom` and closes on any key; this list
  is a hundred rows and takes typing. `/workflows`' view already has what is wanted: a body that replaces the
  pane's, key capture above `App.key`, the wheel, a press that starts a screen selection (so a drag copies),
  and ⌃C handed on to park. Esc closes; `↑↓` `⇞⇟` and the wheel scroll; typing narrows (every word must be
  in a row's two columns, and a section left with no row loses its heading); `/wake-help park` starts
  narrowed. Rows wrap rather than cut, and stack the two columns when the text would get under 16 cells.
  Nothing is written to the daemon or an agent.
- **Derived, never copied.** Keys: `legendEntries`, each now carrying a `help` line beside its glyph; the
  composer's newline keys, read off its own binding; and `⌃C⌃C`, which `cmd/wake` reads off the tty and so
  has no `tea.Key` case - the one hand-written key row. Surfaces that read keys before the composer:
  `helpSurfaces` is held both ways to the `a.<x>Key(m)` calls in `App.key` and `App.update` (an AST scan), and
  each row is the constant or producer its surface draws; `TestTheHelpCarriesTheKeyLinesTheSurfacesDraw`
  reads the real producers, cards through `Cards.keyLine` on recorded asks. A picker that draws no key line
  gets a constant beside its binding (`pickerKeys`, `rewindKeys`). **Every `tea.Key` a surface's handlers
  name** (the board, both pickers, the resume picker, `/workflows`, `/mcp`, the cards, the completion menu,
  this view) is also written in that surface's rows (`TestEveryKeyASurfaceBindsIsNamedInItsRows`), which is
  how Home and End on the board, → and ← in `/workflows`, and ←→ and space on a question card - all handled,
  none on any drawn line - were found; the aliases are `workflowAliasKeys`, `mcpAliasKeys`, `cardStepKeys`
  and `cardTickKey`, plus `helpParkKey` for the modals' ⌃C, which the guard no longer exempts: the workflow
  save dialog closes itself on ⌃C and does not park, and the help says so. **Not scanned:** a printable key (a letter or a digit), and a surface called other than
  as `a.<x>Key(m)`; both are conventions the guard cannot see past. Commands: `wakeWords()` over slash.go's
  three maps, each described in `slashhelp.go`; `[@who]`, "room only" and "bare only" come from
  `roomTargetCommands`, `roomCommands` and `bareOnlyCommands`. Addressing is spelled from the router's
  constants. The shell section is `usage`, the text `wake help` prints, handed in by `cmd/wake/room.go`
  (`App.WithUsage`) because `internal/ui` cannot import `cmd/wake`.
- **The manual.** `03-keyboard.md` stays hand-written - its glyph spelling differs (`⎋` for the legend's
  `esc`) and it carries reasons the view does not - and points at `/wake-help`. `06-commands.md` stays
  hand-written and is held to the same set (`TestTheCommandsChapterNamesEveryCommandWakeOwns`), which found
  `/wake-name` and `/workflows` unnamed there the first time it ran.
- **`@who !cmd` is a form** (PR #197) and is listed with `!cmd`, whose output now reaches the agent.
- **Left out: the mouse** (wheel, click, drag-to-copy, double and triple click). There is no list to derive
  it from, and a hand-written one is the copy this refuses.
- **Splits.** `App.Update`'s message loop moved to `appupdate.go`, and the per-command usage sentences
  (`newUsage`, `nameUsage`, `colorUsage`, `teamUsage` and their no-target sentences) moved beside their
  handlers, so `app.go` and `slash.go` stay under the hard max. Every slash and legend guard passed unedited
  across the move; only `wakeCommandCount` changed, for the new command.


---

## 2026-10-24 — a table too narrow for its pane draws as records, as soon as glamour's grid would drop text

On a narrow terminal Claude Code draws a markdown table as **records**. Each body
row becomes one record, with each column on its own line as a bold `Header:`
followed by the cell. A `─` rule of at most 40 cells separates the records.
Before that, Claude Code shrinks its own bordered grid, wrapping and even
breaking words, and switches only once a row would need more than four lines or
a column would get fewer than three cells
(`docs/superpowers/notes/2026-10-24-narrow-table-findings.md`).

**Wake keeps glamour's grid only while that grid shows the table whole.** That
means the header is uncut, every cell's words are whole and in order, every
link's address is uncut in the list under the grid, and no row runs past four
lines, which is Claude Code's own limit. Otherwise the table draws as records,
laid out as Claude Code lays them out. The rule lives in
`internal/render/tables.go`'s `whole`.

- **Earlier than Claude Code, deliberately** (approved with the plan). Claude
  Code breaks words inside a grid that has a rule between every row. glamour's
  grid has no rules between rows, and its lipgloss resizer **cuts** text: a
  header becomes `What it do…`, and at 30 columns the Name/Role/Status table
  drew `workin` and `blocke`. A grid that drops text is worse than records.
  - For tables with one long column, Wake switches where Claude Code does: the
    Key/Value table at 34/33, the Flag table at 50/49 (Claude Code: a grid at 50
    and records at 48; 49 was not swept).
  - For the one-word Name/Role/Status table, Wake switches at 31/30 where Claude
    Code holds its grid down to 24.
- **Judged by reading glamour's own drawing back, not by predicting it.**
  lipgloss shrinks the biggest column first, then the one furthest above its
  median, with no notion of a word, so a predictor would be a second copy of it.
  Instead, the grid drawn at the pane's width is read back against the same
  table drawn where nothing wraps.
  - That second render doubles its width until no row wraps, through renderers
    built for the purpose. A cached renderer per width would evict the ones a
    frame draws with (`CachedWidths`).
  - A grid that cannot be read back (a cell holding `│`, say) is left to glamour,
    exactly as before. A table with a cell wider than `maxUnwrappedWidth` is
    records, since no pane holds it.
- **The switch is not monotonic at one width.** glamour cuts a right-aligned
  column's last character when the table is exactly one cell narrower than its
  natural width: the Flag table at 105 drew `ma` for `max`. The table draws as
  records at that width and as a grid on either side of it. That follows from
  the rule, which is about text, not width.
- **Top-level tables only.** A table in a list item or a quote keeps glamour's
  grid, and so does every table of a reply that defines a reference link
  (`deferred.md`).
- **A one-column grid keeps its rows.** On `main`, `reflowProse` ran a
  one-column grid's body rows together as prose, since no `│` marked them. A
  table rendered alone now keeps `reflowProse` off its grid
  (`reflowedBelowGrid`). That is provenance, not a guess from the rows: a guess
  from a row of `─` froze prose that only wrapped a run of box drawing onto a
  row of its own (Codex, second pass). A one-column table glamour still draws
  inside a document (nested, or in a reply that defines a reference link) is
  run together as before.
- **How it is spliced in.** Each table's lines are replaced by a placeholder
  paragraph with a blank line on each side, the document renders once, and each
  placeholder row becomes that table's rows.
  - A table that fits draws byte for byte as before. A table rendered alone is
    the table rendered in place (`TestATableThatFitsDrawsAsItAlwaysHas`).
  - A source holding the placeholder's private-use mark is left wholly to
    glamour.
- **A copy matches records back to records.** `unwrappedRows` draws every table
  as records, so a value the pane wrapped rejoins, and the rule and each field
  keep their own lines. A grid's rows never matched before and still copy as
  drawn.
- **Cost.** Only a block holding a table pays it: one goldmark parse, the table's
  grid, the read-back render, and the records render when a table is drawn as
  records. That is about 0.2 ms per render at 80 columns, measured. It happens
  on an event or a re-wrap, never per frame. goldmark (MIT) became a direct
  dependency, parsed under `mu`, since it promises nothing about concurrent use.

---

## 2026-10-10 — Wake answers `/status`, for every session, the manager's included

The owner's ask ("the manager is just another session"). Headless claude refuses `/status` with no
turn (`testdata/stream/bare-status.jsonl`), so it was dead in every Wake conversation. Rulings
(`fable wake`'s, against `origin/main`):

- **A plain claim, not `bareOnlyCommands`:** claude advertises no `status`, and that map is for
  words claude advertises and does nothing with.
- **A read-only menu, not a transcript block or a notice.** A block would be the first
  Wake-authored DM record besides the operator's own `!cmd`, on no disk, so every re-read
  (`noteRewind`, a restore) would drop it. A notice is one row and times out. The menu is bounded by
  `menuRoom`, draws nothing into the record, and is what Claude Code's `/status` is: a dialog.
- **Nothing is written.** A local command sent to a session stays in its context.
- **Only facts this window holds, through the bar's own builders** (`barModel`, `contextLeft`,
  `shortPath`, gitref). The permission mode is labelled as this window's belief, since it is not
  on the report. MCP is the banner's count plus a pointer to `/mcp`, because a server list would
  need a live ask. The daemon's build shows only when it differs from the window's.
- **Aimed like `/mcp`** (`commandTarget`, shared): bare is the conversation or the room's roster
  pick, `@who /status` from the room. No fleet summary: that is `wake status`'s job.
- **⌃C over it is ⌃C: it closes the view and parks this pane's agent**, even when the view shows
  another's (Codex flagged that case). A ⌃C that only closed it would invite a second press, which
  the kill switch reads as the emergency exit; parking the shown agent instead would make the key
  mean something different under an overlay. A park is recoverable.
- **One menu at a time, and a card first.** A card arriving under it takes the keys and hides it;
  a resume picker opening on a late disk walk closes it; a late rewind reply gives up over it.
- **`@manager /status` in the room is a message to the manager**, not Wake's `/status`: the room
  routes every `@manager /cmd` to the service (send.go), so `/status @manager`, the manager's own
  conversation, or the roster pick show its status. Changing that routing is not this ruling's.
- **Left out:** claude's own version (deferred.md) and the account, which Wake cannot know.
  Claude Code's Config and Usage tabs are `/config` and `/usage`, which still pass through.

## 2026-10-10 — claude knows each fleet's manager as `manager-<fleet>`

The owner's ask, so agents can find their own manager. Every Wake manager ran `--name manager`, and
on the day this was written one machine's Claude peer list showed six of them (five on hand-set
sockets), with nothing to tell an agent which was its own.

- **The daemon keeps `manager`; the operator sees `manager-<fleet>`.** The daemon, the park book,
  `managerConfig` and the manager's own tools key on `core.ManagerName`, unchanged.
  `core.Config.ClaudeName` carries the other name to `--name`, set only by `managerConfig`, so a
  spawn, `/manager` and a wake all get it. The owner then asked to *see* that name (2026-10-12):
  the UI's fleet fold names the manager's row by the report (`Fleet.shown`), so the roster, the
  room's headings, the conversation's title and banner, notices and both `@` menus draw
  `manager-<fleet>`. Every typed name goes through `Fleet.shown` too, so `@manager`,
  `/resume manager` and `/quit @manager` still find it, and the room's router takes it as the
  service's alias (`core.Addressee.Alias`). Identity is the exact `Fleet.isManager`: `manager` or
  the report's name, never the bare prefix, because a stale daemon or an old park book can still
  hold an ordinary agent named `manager-x`. The daemon refuses the prefix to teams too, since teams
  route first. An agent's conversation offers the manager, so an agent can be told to message it. A real rename (the daemon's name too) was the other option.
  It would touch about 45 identity sites and the park book, and was not taken. A new `Agent` field
  was ruled out too: room lines hold `Agent` copies, and the retention guard's 6 KiB-per-event
  budget had 95 bytes of headroom.
- **The fleet is the socket's directory** (`daemon.managerClaudeName`): a named fleet's own name,
  `default` for `~/.wake`, and a hand-set `$WAKE_SOCKET`'s directory otherwise. That last case is
  most of the collisions observed, so it gets a distinct name rather than plain `manager`. A
  directory is anybody's text on its way to an argv, so it is folded into a fleet name's shape
  (`nameShaped`: lower case, name runes, at most `maxFleetName`): a directory named like a session
  id cannot put that id in the manager's argv, where the reaper reads it as proof of identity, and
  a named fleet keeps its whole name, so two fleets are never one manager. Codex found both; a
  relative socket is resolved first, or each would be `manager--`. Residuals: two fleets whose
  names differ only in case are one manager to claude (possible only on a case-sensitive disk), and
  so are two hand-set sockets whose directories share a base name (`/tmp/a`, `/var/a`).
- **The daemon leaves its own manager out of the peers listing** it answers (`ownManagerLeftOut`),
  so no client offers it as an outside session (in the room ↵ would hand the manager a message to
  relay to itself), whatever its build. Another fleet's manager is offered like any session.
  `wake status` prints the name off the report (`rpc.Status.ManagerClaude`).
- **`normalizeName` refuses the `manager-` prefix** to every agent - `wake new`, `/name`,
  `spawn_agent` and a `/resume`'s recorded title all pass it - since one more `manager-harbor` in a
  peer list is one nobody can tell from the real one. A park book written before this build that
  names an agent `manager-…` wakes it under a pooled name; no migration branch.
- **A manager's message to a fleet agent is still the manager's.** It arrives on the receiver's
  stream under claude's from-name, which is now the manager's row's own name, so `crossSpeaker`
  attributes the line to that row and draws it in the manager's colour.
- **Not changed:** an operator's own `/rename` typed into the manager's conversation still reaches
  claude and is still refused as a Wake rename, so the two names drift until the next launch, as
  they did before.

## 2026-10-10 — the manager may choose a spawned agent's effort and model, only when asked

The owner's ask. `spawn_agent` takes an optional `effort` and `model`; left out, nothing reaches the
frame and the agent runs on the operator's own defaults. The daemon already carried both on
`FrameSpawn` (`configRefusal`, the park book), so the change is the manager's surface alone
(`internal/mcp/spawnopts.go`).

- **An effort is checked at the tool** with `core.ValidEffort`, the predicate `wake new --effort`
  uses, so the refusal names the five levels; the daemon checks again. `/effort`'s extra words
  (`ultracode`, `auto`) are refused, since `--effort` takes neither.
- **A model is not checked** (`rpc.Frame.Model`'s argument), and `"default"` reads as absent: it is
  the `/model` command's word for the operator's configuration, which for a new agent is no flag.
- **"Only when the operator asked" is the prompt's and the description's rule, not the code's.**
  Nothing on this surface can tell an operator's request from a model's own idea. The cost that
  opens (the cap bounds how many agents, not what each costs; `--max-budget-usd` is not offered) is
  argued in `mcpguard_test.go`'s FrameSpawn verdict.
- **`agent_status` shows an effort and never a model**: an effort is a closed set and a model is
  agent-influenced text. The spawn's answer echoes the model it asked for instead.

## 2026-10-03 — claude's drift is watched where it happens first: the operator's own transcripts

A recording is one claude version; BUG-42's envelope went unrecorded for two weeks while 579 hand-backs
landed on this machine. Three checks, one rule table (`injected_test.go`'s `ruledOrigins`,
`ruledPromptSources`):

- **Gate:** no corpus line claude marks as its own (`isMeta`, `isSynthetic`, an origin or
  `promptSource:"system"`) decodes as the operator's turn, and every recorded mark is ruled.
- **`make drift`** (free, local): the same over `~/.claude/projects`, plus the newest claude seen
  against the corpus's newest. Never a gate — no other machine has the data. Its line heads are the
  operator's own text, home path cut: never paste the output anywhere public.
- **`make live`** gains `TestLiveWire`: a real auto-mode session handing a subagent's report back,
  decoded on stdout and on disk; it fails unless both turns ran, and reports frame shapes no
  recording carries. An extension of the
  existing `live` target (`TestLiveJourney`), so CLAUDE.md's "never test against a live LLM" holds
  for the suite: neither tag is ever on a gate.

## 2026-10-03 — `isMeta` is never the operator's turn; what it is is decided per kind

Claude marks a user line it injected with `isMeta:true`: a skill's body, an image note, an idle
notice, a subagent's hand-back. Core read none of them, so each restored as a turn the operator typed.
`decodeTranscript` now drops a plain user turn from an `isMeta` line, ordered after every specific
decoder: one that claims its line (cross-session's `KindCrossSession`, a `Notice`) keeps it. A new
kind is drawn by adding its decoder with a fixture, not by removing a misattribution. Owner chose to
hide a hand-back rather than draw it as a peer line; live it was already dropped as an echo.
`docs/superpowers/notes/2026-10-03-subagent-handback-findings.md`.

## 2026-09-29 — a copy matches markdown back to its source

Supersedes "markdown rows are classified, not flagged" below. Classifying rows by `reflowProse`'s
predicates could not rejoin a wrapped row that opens with a styled span - inline code at a wrap is
everywhere in agent prose - and escapes cannot tell such a row from code: a fence inside a list item
draws straight under the item, at the item's hang, with a styled row's shape.

`render.Rejoins(rows, src)` renders the block's own source once more at `unwrappedWidth`, where each
paragraph, item and line of code is one row, and matches the drawn rows back to it, as `typedRejoins`
does for a typed turn. A row that continues its unwrapped row takes exactly the whitespace the wrap
consumed, so hyphen breaks and `fitToWidth`'s hard wraps are exact, not guessed. A row the render
does not hold is kept, and matching resumes at the next row that opens one. Only a row inside the
document margin can open one, so the room's speaker is never read as the reply. The width is one
constant, not one per block, because `rendererFor` caches a renderer per width. It doubles only
while a row other than a table's reaches half of it, since a wrap always leaves one that wide, and
stops at `maxUnwrappedWidth` (8,192), where a long unbreakable token starts to cost glamour tens of
milliseconds. Cost: one more glamour render per copied block (about 12 ms for 2 KB), in the copy's
own command rather than on the Update loop, so a long selection never stalls the inbox's drain: the
spans are taken at release, since `texts` is written in place as blocks land.

---

## 2026-09-29 — the manager's tools self-test at launch; ordinary agents keep the operator's MCP servers

**Ruling 1 — a manager whose `wake mcp` cannot answer is refused before claude starts.** Until
now a `wake mcp` that could not serve this build's tools — above all a binary replaced by another
build under a running daemon — produced a manager that started, then held the wrong tools or none
and said so only in prose. (A binary that *moved* already failed the launch on unix, at the
supervisor's exec of the same path, with a vaguer message; the self-test now names it first.)
`managerConfig` now runs the exact command `mcp.json` names, writes `initialize` and `tools/list`,
and refuses the launch unless it calls itself wake, offers tools, and lists exactly `mcp.Tools()`
(`internal/daemon/mcpselftest.go`, client half `internal/mcp/selftest.go`).

- **In the daemon, not in `wake manager`**, as deferred.md had costed it: `mcp.json` names the
  *daemon's* executable, which a stale daemon makes different from the client's, and `launch` is the
  one door every spawn, `/manager`, the room's default seat and a wake from park go through. The
  case it catches best is `wake upgrade` under a running daemon followed by `/manager` waking a
  parked manager.
- **Where the spawn runs, and bounded.** A plain spawn runs in line on the asking client's
  dispatch goroutine, so a refusal stays enqueued ahead of any `FrameStatus` written behind it —
  `cmd/wake`'s `act` reads that order as "taken". A `--worktree` spawn already runs on its own
  goroutine for git, and the self-test with it; no status-as-ack client sends one for a manager
  (`act` never spawns a manager, and `wake manager` waits on its own id — Codex pass 2). Holding a
  dispatch is why its bound (`mcpSelfTestTimeout`) is load-bearing, with git's process group and
  `WaitDelay`. It holds once the process exists; the exec itself is as unbounded as the
  `StartObserved` every launch makes of the same binary right after (a stalled filesystem blocks
  both — Codex pass 1, ruled pre-existing).
- **Safe to run there** because internal/mcp answers these two requests without its Fleet: the
  server never dials the socket, opens no client, and cannot move the daemon's client count.
- **Tool names, not `serverInfo.version`**, which is a hand-kept `"0.2.0"` two builds share.
- **What it does not prove:** that claude accepted the handshake. `live-testing.md` §13.1 stays the
  gate for that half. Cost: one short process per manager launch, never on a timer.

**Ruling 2 — ordinary agents get neither `--strict-mcp-config` nor `--tools`.** This was open in
deferred.md as "unruled". The owner ruled it by building PR #127 (2026-09-27) on it: every agent's
`initialize` handshake exists so a headless session loads the operator's claude.ai connectors, and
`--strict-mcp-config` would exclude them. So an agent Wake spawns has the MCP servers and built-ins
the same `claude` would have in the same directory; only the manager is bounded.
`TestAnMCPConfigReachesTheCommandLineOnlyWithStrictBesideIt` holds it. *Recorded as the owner's
decision, not a new one — veto it in review if that reading is wrong.*

---

## 2026-09-28 — a copy rejoins what the pane wrapped

The owner copied an email out of chat history and pasted it with a hard line break at every wrap
and two spaces before every line. The select-copy spec had declined this ("soft wraps and real
newlines are indistinguishable by then") on the grounds that `blockLines` splits after the wrap.
That reasoning holds for arbitrary rows but not for the two row producers a copy cares about, so
the ruling is reversed for them and kept for everything else.

**Markdown rows are classified, not flagged.** *(Superseded 2026-09-29, above.)* `render.Rejoins` reads rendered rows with
`reflowProse`'s own predicates (`reflowable`, `leadSpaces`, `opensItem`, `hyphenJoin`) plus
the hang it lays an item's wrap at. Rows that pass grouped into one paragraph or list item are wraps by
construction — markdown renders a source newline as a space — so they rejoin with the space the
wrap took, or nothing at a hyphen. Carrying a per-row flag out of the renderer was rejected: three
wrap producers, a new return shape, and nothing the rows don't already say. The known miss is
`reflowProse`'s own: a wrapped row that opens with a styled span (bold, inline code, a link) looks
like code once rendered, so it stays a break.

**The operator's own turn is matched back to what was typed.** lipgloss wraps it, and its rows
don't say which breaks were typed, but the text is known: `typedRejoins` walks the rows against it
and takes exactly the whitespace each wrap consumed. Any mismatch returns nil and the copy keeps the
rows as drawn, which is never worse than before.

**Only blocks that opt in rejoin.** `block.copied` marks them and `transcript.texts` remembers where
they landed. Tool output, diffs, labels, subagent gutters, the composer and the screen selection
copy exactly as drawn. Coupled decision: glamour's `WithPreservedNewLines` is off, which is why
"Best regards,\nDilan" draws on one row; turning it on makes a kept newline indistinguishable from a
wrap to both `reflowProse` and this rejoin, so the two must be decided together.

---

## 2026-08-29 — the effort probe, and why an invisible turn is the honest one

Effort is on no frame Claude sends unasked, so for a long time the status bar could only repeat the
level Wake **asked for**. The one way to read the real level back is the bare `/model` reply
(`Current model: … (effort: xhigh)`), which the CLI answers locally — `num_turns:0`, `$0`,
`duration_ms:11`, no model inference. So the daemon sends one and reads the level out of it. Three
rulings make that safe rather than a leak.

**It counts as no turn.** The probe send skips `noteSent`, so the agent is never marked owed and
never looks busy; at fleet scale a probe that flipped thirty agents to *working* on startup would be
noise the operator has to learn to ignore. The `/effort` re-probe rides `noteEffort` returning
whether it recorded a level, so it fires only on a send that actually changed the record.

**The reply reaches no client, suppression is keyed on the reply — not on a flag — and it counts.**
`absorbProbe` (`internal/daemon/agent.go`) swallows the probe's assistant line and its following turn
end at `fanOut`, before `observe` and before the broadcast, so the agent's state never moves and no
transcript or room ever sees it. The window is keyed on the reply's own shape (`core.IsModelReply` on
an assistant frame), not on a bare in-flight flag: the flag is armed on the serveInput goroutine while
a previous turn's frames may still be draining on the fanOut goroutine, and a blanket "suppress while
armed" would eat that turn's real end and clear the window early, leaking the probe. Keying on the
reply text is race-safe because a real turn's frames do not carry it. And the arm is a **counter**
(`pendingProbes`), not a bool: two probes can be in flight at once — two quick `/effort` changes, or a
change racing the startup probe — and a bool cleared by the first reply let the second leak
(caught by the adversarial review; `TestAbsorbProbeSuppressesBothOfTwoOverlappingProbes`). The
per-turn `init` a mid-session `/model` emits is not suppressed and does not need to be — it draws no
transcript line and moves no state — so the guarantee is precisely about **the reply**, not the whole
exchange.

**The on-disk reply is filtered, because suppression is live-only.** Claude writes the `/model` command
and its `Current model:` reply to the transcript regardless, so `liveHistory` drops them on the way
back (both the DM and the room read through it). The drop is keyed on the **reply**
(`IsModelReply` on an assistant line), not on the command line above it: the on-disk form of a slash
command is pinned by no transcript fixture — Claude may wrap it — so matching the command is
best-effort, but the reply is Claude's own rendered line and only a `/model` produces one. An
operator's `/model` is intercepted by `internal/ui` and never sent, so any such line on disk is a
Wake probe's (an imported session that ran `/model` by hand is the one edge, and dropping a bare
model-info line from it is harmless). The transcript fixture this still owes is in
`docs/live-testing.md`.

**The parse stays behind the airlock.** Reading a level out of assistant prose is exactly the
JSON-vs-English boundary the airlock exists for, so `IsModelReply`/`EffortFromModelReply` live in
`vocabulary.go`, asserted against `testdata/stream/bare-model.jsonl`. Display prefers `confirmedEffort`
over the asked-for level; **park does not** — it relaunches from `currentEffort`, the level `--effort`
accepts, so a probed `auto`/`ultracode` never reaches an argv. `parkedRecord` gains nothing; a woken
session re-probes.

One visible consequence, accepted: the room's composer now carries a target line *and* an info bar,
where a DM carries only a bar, so with both on screen the room's input box sits one row above the
conversation's. Their info bars and legends still align, which is what the eye follows;
`cmd/wake/gridscreen_unix_test.go`'s `paneEdges` was taught the two box tops no longer share a row.

## 2026-08-28 — the completion menu offers the session's own commands and skills first, Wake's verbs after

Reported by the owner: typing `/` in a conversation, or `@thea /` in the room, did not surface the
skills configured in Claude Code — "the /menu does not show the skills that I have configured in
claude code."

**The wire was never the problem, and that is the finding worth keeping.** An operator's skills ride
in **`init.slash_commands`** — verified against a live init frame (v2.1.251, captured with a bare
`/model` so `num_turns` was `0` and it cost nothing;
`docs/superpowers/notes/2026-08-28-skills-in-slash-commands-findings.md`): a skill's name is in
`slash_commands` beside the `.claude/commands` files, and it is *also* in a separate `skills` array —
which in the probe was a **subset** of `slash_commands`. Wake already decodes `slash_commands` end to
end (airlock → `SessionFacts.SlashCommands` → daemon report → `Agent.advertised`). So nothing had to
be plumbed; **`skills` must *not* be decoded** — not merely because it is redundant, but because
`slash_commands` is the list of what `/` actually invokes, and the `skills` array can hold names that
are model-invoked only. Offering those from a `/` menu would be a lying completion. Trust the
`/`-invocable list; the names are already in it.

**What was actually wrong was the ordering, and the bound made it total.** `commandMenu` added
Wake's twelve verbs *first*, then the session's advertised set, and `completionRows` is
`max(8, len(wakeVerbs())) == 12`. So at a bare `/` the twelve Wake verbs filled the whole menu and
**every** advertised command and skill was pushed into the "N more — keep typing" overflow, reachable
only by typing past Wake's set. The reported symptom exactly: a menu of Wake's own verbs and no
skills.

**The ruling (owner's override of the old "Wake first" decision):** the session's own commands and
skills come first, Wake's verbs after. The old order was defended as "a Wake command sorted among
claude's is one nobody scrolls to" — but the menu does not scroll, it narrows by typing, and the cost
of that defence was that the operator's own skills were the ones nobody ever saw at a bare slash.
Wake's verbs follow, so a bare `/` shows them only while the session advertises fewer than the bound;
past that they are an overflow away, and narrowing the draft brings a verb back once fewer than a
menu's worth of commands still match what has been typed (`/re` drops the skills that do not start
with those letters). This is what the lone-`@name` branch already did for the agent it addresses
(`@iris /` shows only iris's own); it is now the rule on every path.

**The accepted cost, stated plainly:** a session that advertises a full menu's worth (12+) now buries
*all* of Wake's verbs in the "N more" overflow at a bare `/` — including `/new` and `/resume`, which
claude's own CLI can never advertise and so have no discovery path *but* this menu. This is the mirror
of the bug being fixed (the operator's skills were the invisible ones before; Wake's verbs can be now),
and it is the deliberate call: the menu narrows by typing rather than scrolling, so `/n` and `/re`
still reach them, and the operator who owns the fleet knows its own verbs where a new user would not
know their skills were hidden. If it bites, the fix is a reserved floor for Wake's verbs or a taller
bound — both considered and declined here in favour of the surgical reorder the owner asked for.
The lone-`@name` branch is unchanged — it still shows only the addressed agent's own and no Wake
verbs, because `@thea /command` is a command *for thea* and Wake's fleet verbs are not thea's.

**The `@thea /` "doesn't pop up" half is the same cause seen from the other side, and it is
expected.** That branch shows only thea's advertised set, which is `nil` until thea's first `init`
(the list rides every turn's init, so a just-spawned agent that has taken no turn advertises nothing).
Owner confirmed it is empty only when just-spawned; once thea takes a turn its skills appear. Left as
is — a fallback to Wake's verbs there would re-introduce exactly the fleet verbs the branch exists to
keep out of a command addressed to one agent.

`completionRows` stays `max(8, len(wakeVerbs()))`: with Wake's verbs last the bound no longer
guarantees they are all seen when a session advertises a menu's worth, but it still guarantees they
fit when a session advertises none — the empty-menu case where the menu is only Wake's. The keys are
untouched: `⇥` completes, `⌃N`/`⌃P` walk, `↑↓` stay the roster's. (The owner is separately remapping
the arrows to walk the menu; nothing here touches that.) `internal/ui/completion.go`,
`completion_test.go`'s `TestTheSessionsCommandsComeBeforeWakes`.

**Amendment, 2026-10-06 — a just-spawned agent's menu is filled from the handshake's reply (BUG-46).**
The "left as is" above stopped being acceptable when the owner typed a first brief to a fresh agent in
the room, ended it with `/complete-linear-ticket`, and got no menu and a dead `⇥`. The cause is the one
named above - the list rides every turn's init - but the init is not the only place claude names it:
the daemon already sends the `initialize` control request at spawn (`daemon/mcpask.go`), and that
reply carries the session's commands as a list of entries, each with a name, a description, a hint,
aliases and a built-in flag. Recorded 2026-10-06 against claude 2.1.289 in a sterile HOME
(`testdata/stream/initialize.jsonl` is the receipt): the reply's names are set-equal to the same
session's `init.slash_commands` (a hand probe, not committed: one sterile session with one demo skill
answered the handshake, then a bare `/model` - `num_turns` 0 - brought its init, and the two lists
matched name for name, 49 each), and a skill marked not user-invocable is absent from both, so the
reply is the same `/`-invocable list this entry already trusts. `core/control.go` reads only each
entry's name onto the receipt's `SessionFacts.SlashCommands`; the daemon keeps them for the report when
the agent has none yet (an init's list is never replaced by the handshake's, and every init after
replaces it as before) and pushes a status, since a quiet agent has no state change to carry it. The
reply still reaches no window.

This **supersedes the idea of a launch-time bare `/model` probe for learning a fresh agent's commands**
(recommended to the slash-menu work on 2026-09-21, never built): a probe is a model-less turn Wake
would send and suppress, where the handshake costs nothing and is already sent. The probe still earns
its place for **effort and model**, which the handshake reply does not carry.

The scrubber and the corpus guard were widened on purpose, for a newly decoded field:
`scripts/scrub-fixtures.py` keeps a reply's `commands` reduced to each
entry's name (descriptions and hints are an operator's own words) and maps the names through the same
placeholders an init's `slash_commands` get; `corpus_test.go` holds those names to the slash allowlist
and fails a reply command carrying any key but `name`. The reply's `agents` is **still banned** until
something decodes it - it would fill the `@agent-<type>` menu of a fresh agent the same way, and is
not part of this fix.

---

## 2026-08-28 — an edit shows its diff by default, and its "updated" confirmation is dropped

Owner, comparing the DM pane to Claude Code: when an agent updates a file, the diff should be
visible without pressing ⌃E or clicking, the way Claude Code shows it.

**The diff was already correct; it was hidden.** Wake renders an edit's diff from the tool's own
input (`old_string`/`new_string` → `core.ToolDiff` → `render.Diff`), with no file read — the diff is
free, off the wire. But a lone tool call folds into a `1 tool use · 1 edit` rollup by default, so the
diff sat behind an expand. The fix is one predicate: `foldExempt` (rollup.go) now returns true for a
call carrying a `Diff`, so an edit breaks the run and draws whole — the exact mechanism a
`TaskCreate`/`TaskUpdate` checklist already used, for the same reason (the block is the point, not the
count). A run's other tools (reads, bashes) still fold around it.

**And a successful edit's result is dropped.** The exempt edit surfaced its result body — `The file X
has been updated successfully. (file state is current in your context — no need to Read it back)` —
which is pure confirmation the diff and the now-green ⏺ already carry, and which Claude Code omits. So
`toolResultBlock` returns "" for a result whose call carries a `Diff` **and did not fail**; `Append`
settles the bullet before an empty body returns (dm.go), so nothing is lost. A **failed** edit still
shows its result, because that is the error the operator has to read. The suppression is not stored —
the empty block is dropped from `d.events` — so it is **irreversible**: even ⌃E does not bring the
confirmation back. That is a small tension with ⌃E's "reveal what was folded" contract and the right
call anyway, because the line it hides is boilerplate nobody expands to read.

**Two things were deliberately left out.** *Line numbers* — the 382/383 gutter in Claude Code's own
diff — are **not on the wire**: the edit input carries only the before/after text (no file position),
and the result is the bare "updated" line above (no `cat -n` snippet; Claude Code's UI numbers from
file state it keeps, which Wake by design does not). Showing them would mean reading the edited file
from disk at draw time, which the "cheap to leave open / owns almost no state" non-negotiables push
against and which is fragile (later edits shift the lines). Owner chose to leave them out.
*Renaming `Edit` → `Update`* (Claude Code's display label) was also left out: it is core's tool
vocabulary, "Edit" is not wrong, and doing it right means verifying Claude Code's whole display
mapping (Edit/Write/MultiEdit) against a recording rather than guessing.

**`MultiEdit` gets none of this, and since 2026-09-30 that is a decision rather than a gap:** no
session in the verified range offers the tool (no `init` in `testdata/stream/`, 2.1.226-2.1.283,
lists it, and no transcript on the owner's machine holds a call), so only a pre-2.x transcript read
back through history can carry one, and it folds as below. See `deferred.md`. The original reasoning:
`core.toolDiff` reads a *top-level* `old_string`/`new_string`, which `Edit` and `Update` carry;
`MultiEdit` nests its hunks in an `edits` array and carries neither at the top level, so its `Diff`
is nil, `foldExempt` is false, and a `MultiEdit` still folds into `1 tool use · 1 multiedit` — and
because `diffBlock(nil)` is "", it shows **no diff even when expanded**, which is the sharper half of
the gap. So after this change a single `Edit` shows a rich inline diff by default while `MultiEdit`,
the common multi-hunk tool, shows a folded count with nothing behind it — a visible asymmetry, stated
here so it reads as a known limit rather than an oversight. (`Write` carries no before/after either,
so it too draws no diff — correctly, a created file has no "before".) Pre-existing (this change did
not touch `toolDiff`); representing several hunks as a diff is the work, and `deferred.md` carries it.
`internal/ui/rollup.go`'s `foldExempt`, `internal/ui/toolblocks.go`'s `toolResultBlock` (which the
subagent-forwarded transcript shares, so a subagent's own successful edit is suppressed there too),
`dm_test.go`.

---

## 2026-08-16 — the emergency quit, and why no key could have been one

Reported by the owner: Wake froze inside **cmux**, the screen went completely static, and neither a
double `⌃C` nor `⌃Q` closed it. Two separate defects sit under that sentence, and only the second
one is fixable here.

**What was verified, by measurement rather than by reading.** With bubbletea v1.3.10 in an alt
screen with mouse tracking, a `Update` that never returns:

| Signal | What happens to a wedged program |
|---|---|
| SIGINT | **nothing** — `handleSignals` parks on `p.msgs <- InterruptMsg{}`, an unbuffered channel only the wedged loop reads |
| SIGTERM | **nothing** — same send, same channel |
| SIGHUP | dies, by default disposition — **no terminal restore**: no `\x1b[?1049l`, no `\x1b[?1002l` |
| SIGKILL | dies, same |

So before this change the *only* ways out of a wedged Wake all left the operator inside an alt
screen, with mouse reporting on and the tty still in raw mode. That is the whole of *"I could not
close it out"*. `TestAWedgedProgramSurvivesTheSignalsBubbleTeaHandles` holds the first two rows; a
bubbletea that buffers that channel fails it, and the ruling is what gets corrected, not the test.

**Why no key binding could have fixed it.** A `tea.KeyMsg` is produced by the loop that is stuck.
Bubble Tea's input goroutine reads the tty and then *sends* on the same unbuffered `p.msgs`, so a
wedged loop stops the keyboard one message in. Any spelling of any chord in `internal/ui` is
unreachable by construction. The answer therefore had to be **below** Bubble Tea: `killswitch.go`
reads the tty itself, on a goroutine that does nothing else, and decides before the byte is handed
anywhere — which is `inbox.go`'s rule about the socket, one layer further out.

**Why the hand-off is bounded and drops.** The pump forwards through a 64-entry queue and a pipe,
and drops when the queue is full. That is the point rather than a concession: a full queue *means*
Bubble Tea has stopped reading, and a pump that blocked handing over the byte before deciding would
put the wedged consumer back in front of the key that escapes it. `TestTheKillSwitchFires-
WithNothingReadingWhatItForwards` fills the queue and the pipe behind it and then presses; a build
that hands over first fails it at its own deadline.

**Why two of the same key, against `detach.go`'s ruling.** That ruling — a same-key confirm fires on
the reflex the arm exists to catch — turns on the *first* press being invisible. ⌃C parks the focused
agent and says so; ⌃Q parks the fleet and says so. A second press is therefore never the reply to
silence; it is the reply to the first press not having worked, which is the state this exists for.
Anything between the two disarms, so parking two agents (which needs the roster cursor moved) is
still two parks.

**Why both ⌃C and ⌃Q — SUPERSEDED 2026-09-01, ⌃Q removed from the kill-switch.** ⌃Q became the
TUI's *armed* park (first press arms, second confirms), and the park waits ~3s for the daemon's ack
before the window closes. A held or auto-repeated ⌃Q arrived as ⌃Q⌃Q in one read and fired the
emergency `os.Exit`, which leaves the fleet untouched — so the emergency chord was pre-empting a
healthy park and leaving every agent running. The escape hatch is ⌃C⌃C alone now; see
`fix/ctrlq-emergency-preempts-park` and `deferred.md`. The original argument, kept as the record of
why ⌃Q was there: the owner asked for ⌃Q — *"just ctrl q like we have, but that did not
work"* — and ⌃Q is XON. The paragraph below about `⌃Q` reaching Wake ends on the one third nothing
settles: the layer that is **not** the tty driver — tmux, screen, ssh, **cmux**. If that layer eats
⌃Q as flow control, ⌃Q⌃Q is eaten with it, and ⌃C is not flow control.

**Three residuals, written down rather than argued away.**

1. **The true end-to-end case is untested and cannot be tested here.** The suite proves the pump
   fires with nothing reading what it forwards, and that ⌃C⌃C closes a *healthy* window with exit
   130. Wedging a real Wake needs a host terminal that stops draining, which is what `go test` has
   no way to arrange — so it is in `live-testing.md` and nowhere else.
2. **A paste containing two consecutive `0x03` or `0x11` bytes fires it.** The pump reads bytes and
   does not track bracketed-paste mode. Tracking it is real complexity for a case where the cost is
   a window closing with the fleet untouched, so this is accepted rather than fixed. If it ever
   happens to anybody, the fix is to ignore the trigger between `\x1b[200~` and `\x1b[201~`.
3. **If the *host* is what is wedged, nothing in Wake helps.** cmux owns the pty; a cmux that has
   stopped relaying keystrokes never delivers the ⌃C either. This closes Wake's half.

**What is still not diagnosed: what wedged it.** The likeliest mechanism is that Wake's own draw
blocks on `os.Stdout` when the host stops draining it — `guardedOutput.Write` holds its mutex, the
renderer's flush holds `r.mtx`, and the event loop blocks in `renderer.write`. That fits "completely
static" and it fits cmux owning the pty. It is **not proven**: the fleet's `daemon.log` was empty and
the client was gone by the time anyone looked. The kill switch is the right fix either way, because
it is the fix for *every* wedge rather than for one of them — but a repeat should be captured with
`--debug-file` and a `SIGQUIT` stack dump before this is called closed.

---

## Settled since — the interrupt keymap

**Shipped as `⎋` interrupt, `⌃C` detach.** The proposal below was `⌃C` to interrupt and `⌃Q` to
leave, on the argument that `⌃C` already means "stop what you're doing". What settled it the other
way is that **Claude Code uses `⎋` for interrupt and Wake's promise is that the DM feels like
Claude Code** — so the muscle memory being matched is `⎋`, not the shell's. `⌃C` keeps the meaning
it has everywhere else in Wake: leave, and the fleet keeps working.

The original concern still holds and is worth keeping: a key that sometimes stops a turn and
sometimes closes the whole workspace costs someone an hour once and is never trusted again. `⌃C`
never stops a turn, and `⎋` never closes anything.

### Superseded 2026-08-11 — `⌃C` parks, `⌃O` detaches, `⌃Q` parks the fleet and exits

**Only the `⌃C` half is superseded.** `⎋` is still interrupt, for exactly the reason above, and the
sentence that decided it is what the new pair is built on rather than something the change had to
argue past: *"a key that sometimes stops a turn and sometimes closes the whole workspace costs
someone an hour once and is never trusted again."* That is why leaving and parking are **two keys**
rather than one that guesses which you meant. `⌃C` parks and never leaves; `⌃O` leaves and never
parks; `⎋` still stops a turn and closes nothing.

What changed underneath it is that `⌃C` detached **because stopping was irreversible** — a stray
keystroke that ended a session destroyed an hour of context with no way back, so detach was the
safe thing to put under the key everyone reaches for. Park removed that reason: the process stops,
the transcript stays on disk, and `/resume` brings it back. The spec's own ordering is *"build the
machinery first; rebind after it works"*, and that is what happened — park, wake and the park book
shipped over Tasks 2–6, and the keys were bound in Task 7.

`⌃O` was argued from the three unshadowed keys (`⌃O ⌃X ⌃Y`): it is the only one `keyprobe_test.go`
already covered, and spending it leaves **two** for the key deferred I7 owes next-blocked when it
reclaims `⇧⇥`, where one would do. `⌃Q` is not from that set at all — nothing in this build or in
`bubbles` binds it.

**The two terminal-level worries about this pair are settled by reading the dependency, not by
"should".** `⌃Q` is XON and `⌃C` is INTR, and both are the tty driver's to eat before an
application sees them — which would make `⌃Q` never arrive and `⌃C` kill Wake instead of parking.
bubbletea's `initInput` calls `MakeRaw` from **`github.com/charmbracelet/x/term@v0.2.2`** —
spelled in full because the build graph also holds `golang.org/x/term`, and only the first is on
this path — whose `term_unix.go` replicates `cfmakeraw`: it clears **`IXON`** from `Iflag` and
**`ISIG`** from `Lflag`. So on a tty bubbletea
put in raw mode, `\x11` and `\x03` both reach the decoder, and `keyprobe_test.go` is what says the
decoder names them. bubbletea's own comment agrees from the other side: *"in most cases ^C will not
send an interrupt because the terminal will be in raw mode."*

What is genuinely left is the part no source settles: something between the keystroke and Wake that
is **not** the driver — tmux, screen, an ssh client, a terminal that does not honour raw mode. That
is in `docs/live-testing.md`, with the tell for each. Note the failure shapes differ: an eaten `⌃Q`
does nothing at all, while a `⌃C` that arrives as a signal closes Wake through bubbletea's handler
(`InterruptMsg` → `ErrInterrupted`), which exits **without parking and without printing a line**.
If a terminal does eat `⌃Q`, the fleet-park key moves and `⌃X`/`⌃Y` are what is left.

Confirmed safe by recording before it shipped: a session **survives** an interrupt and its
`session_id` never changes. Six fixtures show an aborted turn followed by a normal successful turn
in the same process; an idle interrupt is a no-op; an interrupted session `--resume`s losslessly.
Since confirmed further: interrupting a session with a permission ask outstanding **withdraws the
ask** on a `control_cancel_request`, and the process stays usable.

Still open: `x` on a roster row to stop one agent, which needs a roster UI to put it on.


---

## Settled

**`auto` stays the default permission mode.** A review argued it leaves the whole permission
path — and Phase 2's headline attention trigger — rarely exercised. True, but it is the stated
product intent from the original brief. What changed instead: every spawn site must set the mode
*explicitly* rather than inherit a constructor default, so the choice is visible where it is made.

**Stop closes stdin; it does not signal.** An agent killed mid-`Edit` leaves a half-written file,
and Wake is not entitled to do that to someone's repo. A hard kill exists for a wedged agent,
behind a confirmation, and is never what `stop` does. Group-kill belongs on the cancel path only.
*Amended 2026-11-22: a stop interrupts first and the daemon kills what ignored both, after the grace - see the
last entry below.*

**`Raw` does not cross the wire** (`json:"-"` on `core.Event`). Measured at **6.83×** — 85.4% of
the event stream — for a field the receiving side is forbidden to read, since parsing it outside
`internal/core` would violate the airlock. Tagged on the core type rather than stripped in the
transport, because a `Frame` constructor is unenforceable: the daemon's own broadcast builds
frames directly. Cost accepted: no attach-and-dump-the-raw-line from the client. Better mitigation
if ever needed is teeing `claude`'s stdout to a file — the *original* bytes, unmangled by two JSON
round-trips.

**The DM does not de-duplicate on `Echoed`.** It picks a label, never visibility. Suppression
keyed on that flag is right in exactly one of the two possible behaviors of
`--replay-user-messages` and badly wrong in the other, and which one is real has never been
recorded. If the assumption is wrong, a message renders under the muted label — nothing hides,
nothing doubles. The single-source rule belongs to the App, which owns both halves.

**`SetEscapeHTML(false)` on the wire.** Go escapes `<`/`>`/`&` into six bytes to protect JSON
embedded in a `<script>` tag. Wake writes to a unix socket read by a Go decoder; that threat model
does not exist here. Measured cost of leaving it on: 0.19% on the corpus but **1.87×** at ~19%
bracket density — HTML, XML, JSX, SVG — which re-opens a connection-fatal size ceiling.

**~~The airlock is a file, not a package — for now.~~ It became four files, and is now five**
(`localreply.go` joined 2026-09-27 for the text replies of local commands — `/model`, `/list-agents`,
`/rename` — owner's ruling; see "A conversation's `@` offers what Claude Code's does" below), and this entry
predicted the trigger correctly: it said an `initialize` handshake *or `control_cancel_request`*
would push `protocol.go` past the 800 hard max. Subagent attribution got there first, taking it to
1031 — and the restatement arrived **during** the change rather than before it, which is exactly
what this entry said not to do. The split is by direction and job: `protocol.go` decodes,
`wire.go` holds shapes, `vocabulary.go` maps Claude's words to Wake's, `encode.go` writes. All in
the 200–400 band, enforced by `airlock_test.go`, which pins the file set and fails on an unlisted member or one outside
`internal/core`. `control_cancel_request` is now recorded **and decoded** — `core.KindRequestWithdrawn`, merged 2026-08-09. So the entry's prediction was right about the trigger and wrong about which change would reach it first.

**`make test` runs with and without `-race`.** *(Superseded 2026-10-14: the two lanes are `make test` and
`make cover`; see the end of this file.)* Twice the no-race run caught what the detector hid:
`Getpgid` failing on a zombie, and a timing-dependent exit-status assertion. Both passed 5/5 under
`-race` and failed 5/5 without. A green race run is not evidence on its own.

**Four lifecycle verbs, not two.** park (`⌃C`, and eventually automatic under a live cap) · detach
(`⌃O`) · stop (one agent) · quit (everything; `⌃Q` parks on the way out, `wake stop` does not).
Conflating any pair is how a fleet becomes unstoppable or a machine fills with orphans. The spec had
only detach until someone asked how you close an agent at all. The keys in this line were `⌃C` for
detach until 2026-08-11; see the supersession above.

---

## Ruling: the last-read rule stays where it was drawn, against the messaging-app convention

Every chat client shows one "unread" line and moves it. Task 11 built that first and replaced it,
and the reason is specific to this workflow rather than a general preference.

**Moving it erases the landmark at the moment it is in use.** The case the marker exists for is
somebody half way through a 400-line answer who glances at another agent and comes back. A single
line that relocates on every departure has jumped to the bottom by then; worse, the version that
clears itself when nothing arrived during the glance makes it *vanish*. Both destroy the thing the
reader was using to find their place, and departures are the whole subject.

That reason stands alone, and it is the only one. **A second argument was written and has been
deleted: "relocating a rendered rule costs the 248ms re-wrap".** It is true of `chunked` +
`transcript` as they are built and not of the problem — a rule drawn as a view-time overlay in
`transcript.view()` moves for free, at O(height) per frame. A load-bearing comment that argues from
a constraint we imposed on ourselves is how the next person gets talked out of the right fix, so
the cost is a fact about the current implementation and never a reason for the design.

So a rule is drawn once, where it was earned, and the label is past tense: **"you left off here"**
does not stop being true, where "new since you left" would quietly become false the next time
somebody left.

**A conversation keeps the newest three, and that is a decision rather than a threshold.** Three is
the count the workflow names — three concurrent research sessions — so "here, and before that here"
stays legible and no further. Each rule is two lines in `Accent`, the colour reserved for what the
reader is hunting for, and they do not spread evenly: every one sits in the band a returning reader
scrolls back through, so past about ten the accent stops answering "where did I stop".

**The anchor is an event index, never a line offset, and it is plural.** `transcript.scroll` indexes
lines that a width change re-derives from scratch, so an offset that was right before a re-wrap
points somewhere else afterwards while still looking valid — nothing fails, the boundary quietly
moves. The marker is a *block* instead, emitted by the one rule both the incremental append and the
re-wrap ask.

**It shipped singular, and that made this paragraph false in exactly the case the feature exists
for.** One `mark int` + `marked bool` behind a transcript holding one rule per absence: a re-wrap
regenerated the newest rule and dropped every earlier one, and an ordinary glance-and-return cleared
the flag so a later re-wrap emitted none at all. The surviving rule looked right. **A state that
regenerates N artefacts has to hold N anchors** — that is the generalisable half, and it is the same
failure this very entry names two paragraphs up, arriving through the fix for it.

*How it stayed green:* two tests, each individually falsifiable, whose **union nobody wrote** — one
asserted that two absences leave two rules and never re-wrapped; the other re-wrapped and only ever
had one absence. Read together in a report they sound like complete coverage. **When two tests are
each about one half of a property, write the case where both halves are true at once**; that
intersection is where the defect lived, and it is a new entry in this project's catalogue of ways a
suite stays green over a broken invariant.

## Ruling: the parent→fork edge is Wake's memory, not Wake's state

Nothing on Claude's wire says a session was forked or from what — a fork's `init` carries 23
top-level keys and not one names an ancestor, the parent emits nothing at all while a fork is taken
from it, and this is true for a live parent exactly as for a dead one. So Wake has to record it, and
the only question is where.

**It lives on `daemon.agent` and on `rpc.SessionStatus`, and not in the on-disk roster.** Three
arguments, and the second is the one that decides it:

- `roster.go` is "the minimum needed to find a process again". Ancestry helps nobody find or verify
  a process group.
- **Nothing turns a roster record back into an agent.** `loadRoster`'s only consumers are
  `reapOrphans` and `daemon.FleetOnDisk`, so a persisted parent id would outlive the parent's *name* — and
  a later daemon would report an edge to a session it holds nothing about. That is "a name is never
  an address" failing one level up.
- The durable copy already exists and is not Wake's. A fork's transcript preserves the parent's
  per-message `uuid`s across both recorded generations, which is a forensic route to lineage after
  the fact. The recording note is explicit that this is not a substitute for recording the edge —
  and recording it, for the fleet that is alive, is exactly what the in-memory edge does.

The corollary is the naming rule, untouched: an **id** crosses the socket and whoever draws it
resolves the name from the report it is already holding. In the DM header a parent that cannot be
named is not drawn at all, because eight hex characters there are the thing names exist to replace;
in `wake status` the short id is the right fallback, because that is the column that prints ids and
`wake attach` resolves them.

**And a reused name is not ancestry, on both surfaces.** A name goes back to the pool when its
session ends while the ending stays in the report, so a report can hold an ended `alex` that is the
parent and a live `alex` that is not. `cmd/wake`'s `sessionNames` drops a name held by more than one
row and falls back to the short id; `ui.parentName` drops it and falls back to nothing, because the
DM header is the surface `@name` routes on and `Fleet.ByName` resolves the live one. Same ruling,
two fallbacks, and the difference between them is which column the reader is allowed to copy.

## Ruling: the park book is a second file, not a wider roster

Named 2026-08-10 by Phase 3 Task 4, which is the task that makes `roster.go`'s own header false if
it is read one word wider than it is written. **This is the first time Wake persists something it
reads back into live state**, so the file it goes in is a decision rather than a location.

`roster.go` says *"nothing turns a roster record back into an agent"*, and that is still true and
still the reason the roster starts empty: `loadRoster`'s two consumers are `reapOrphans`, which
signals what it can verify and clears the file, and `daemon.FleetOnDisk`, which assembles a report. The
argument is about **live processes**. A parked session is the opposite shape, and the three
consequences are what make it a second file rather than a wider first one:

- **The reaper must never see it.** A record in `sessions.json` names a pgid, and a parked
  session's pgid is gone and may since have been recycled — the one thing `reapOrphans` is built
  never to signal on a guess.
- **It carries no PID at all**, and that absence is the type-level statement of what a parked
  session is. `record` has one; `parkedRecord` does not, and the on-disk key set is asserted in
  both directions so a `pid` cannot appear there quietly.
- **It is read back into `s.agents`**, which is precisely what the paragraph above says nothing
  does. That is the contradiction, and it is resolved by two files with two contracts rather than
  by widening one. `CLAUDE.md`'s registry paragraph was rewritten in the same change: half of the
  old argument survives untouched and half of it is now about the other file.

**And a restored row is a claim, not a proof.** `completePark` writes the entry in `retire`, after
core's `Wait` has returned, so the daemon that wrote it had watched *its own* process go — and that
is all that travels. Anything can start on the id between two daemons, so a restored row asserts
identity and location and nothing about liveness, and `unpark` re-proves the rest through
`resumeSafe`. The corollary is that **`restoreParked` starts nothing**: a restore that resumed N
sessions would resume N ids it had never checked. *(2026-09-29: `restoreParked` is gone —
`6ca7e6b`, a daemon restores nothing — and the book is read only into `rpc.Status.Parked`, so the
corollary holds with nothing to restore.)*

**A file format is where rung 6 bites.** A test that writes with the writer and reads with the
reader proves round-tripping and nothing about the bytes: a reader and a writer that agree on the
wrong key are perfectly consistent and unreadable by every other build, including the next version
of the same file. So the format is asserted twice around one side — the key set is read out of raw
JSON, and a record is decoded from a literal somebody typed — and both directions are required, so
that a missing key is a field that does not survive a restart and an extra one is state Wake has
quietly started owning.

**The clear belongs to the quit verb and not to shutdown**, and the asymmetry with the roster is
the ruling. The roster is debris however a daemon died, so it goes unconditionally. The book's
entries name transcripts that are still on disk and processes that are already gone, so they cost
nothing to keep — the question is not *"did this daemon exit"* but *"did somebody end this
fleet"*. `wake stop` is the only thing in the product that writes `FrameQuit`; a SIGTERM or a
laptop lid reaches `Serve` as a cancelled context. A book cleared on every exit would put the whole
feature one signal away from being lost, and `⌃Q` must therefore arrive as its own kind rather than
as a quit.

*Built 2026-08-11 by Task 5, and the shape the sentence above asked for.* `rpc.FrameParkAll` is that
kind, and `daemon.quitVerb` is the answer to "why is this daemon ending" — **three** values, because
there are three ways out and only two of them are verbs. `quitNone` is the zero value and it is the
signal: it decides nothing, so the book is left exactly as it is. The first verb wins, because two
clients ending the daemon at once cannot be resolved into a third meaning and the two wrong answers
are not equally wrong — a park that became a stop clears a book somebody meant to keep and nothing
afterwards reports it.

**And a kill withdraws a park only from a session that has not already ended.** `agent.kill` cleared
the park label unconditionally, which was right for its one caller and wrong the moment `⌃Q` gave it
a second. `ended` is set in `retire`, after core's `Wait` returned, so it is Wake's own proof that
the process is gone: a signal sent after it cut nothing and the transcript is the one the agent
finished writing. The reachable failure is `shutdown`'s own grace, which samples `finished()` on a
20 ms tick and kills whatever had not ended by the last look — so a fleet parked by `⌃Q` lost a
session per agent that ended inside that gap, silently, and more of them the busier the machine.
Both fields are under the agent's lock, so the test is atomic with the clear rather than a
check-then-act.

**What the timestamp is for, and why it is not a `parkedAt` on the agent.** `agent.parked`'s doc
comment refuses one on the grounds that *"a row's QuietMS already says how long it has been since
the session spoke"*. True of an agent this daemon watched go quiet, false of one it read off a
file — `newAgent` starts the clock at now, so a session parked yesterday came back reported
`quiet 0.0s`, which is a confident wrong answer on the surface an operator scans thirty rows of.
`noteQuietSince` is the field's only reader, and having one is what makes a narrowing keyed on it
visible at all. A zero time is refused rather than used: it means a record that does not say when
it parked, and 1970 subtracted from now is two thousand years of quiet.

---

## Ruling: a promise made in prose is not a feature, and this one was made twice

"On every confirmed fork, Wake says that a fork is a snapshot" was written **three times before
anything said it**: in `daemon.forkRefusal`'s comment (Task 2, present tense), in `v1_goals.md`
(Task 3's brief, present tense), and — after Task 3 corrected both to the honest tense — in the
deferred entry that Task 3 wrote to hold it. Task 4 built it: `ui.forkOpened`, on the notice row of
the fork's own conversation, once per **confirmed** fork.

The generalisable half is not "write it down"; it was written down, four times. It is that **a
mitigation whose only surface belongs to a later task is invisible to every guard the earlier tasks
can write**, so the earlier tasks keep restating it in the only place they have, which is prose.
The cheap defence is the one this project already uses on the legend: make the claim *checkable
from the side that would notice it missing*. Here that would have been a test in the task that
first made the claim, asserting that some string in `internal/ui` says the parent's later turns do
not reach the fork — red until the sentence exists, and impossible to restate instead of build.

---

## Ruling: the manager's configuration is derived from its name, and never carried on the wire

Named 2026-08-11 by Phase 2 Task 15 (the manager), **against that task's own brief**, which
prescribed `rpc.Frame.MCPConfig` — a path to the manager's MCP config, written by the client and
read by the daemon. Two things kill it and only the first is a security argument.

**An MCP config names a command to execute.** The file is
`{"mcpServers":{"wake":{"command":…,"args":…,"env":…}}}`, and claude runs what it says at startup.
A path on the wire therefore lets anything that can dial the socket choose the command line of the
one session that holds tools acting on the whole fleet. The socket is the user's own, so this is not
a privilege boundary — and that is exactly why it is worth stating as a *design* rule rather than a
threat: the whole subject of Task 15 is bounding what a manager can reach, and a field that re-opens
it from outside is not a field to add. `--strict-mcp-config` and the two-verb list would both be
arguing about a command line somebody else chose.

**And a wire field cannot survive a park**, which is the one that would have shipped as a bug.
`⌃Q` parks **every** session, including the manager. A wake is served from the daemon's own row and
the park book; the client that spawned the manager is long gone. So a config that arrived on the
spawn frame is in neither, and `/resume manager` produces a claude process called `manager` with no
tools and no scope — answering `@manager` confidently about a fleet it cannot see, with nothing on
any surface saying what is missing. The brief's stated justification for the wire field is also
false against this code: *"the daemon was forked and its argv[0] is not necessarily something
anything can execute"* — `EnsureRunning` forks `exec.Command(os.Executable(), "daemon")`, and
`os.Executable` reads `/proc/self/exe` or `_NSGetExecutablePath` rather than argv[0].

So: `Frame.Role` carries a **role and nothing else**, `daemon.managerConfig` derives the rest from
`cfg.Name`, and it is applied in `launch` — the one place spawn, fork and wake all go through, which
is what makes the wake correct for free rather than by a second call site somebody has to remember.

**Keying on a name is a departure worth naming, and it is the second instance rather than the
first.** `internal/mcp`'s `liveSessions` already keys on `core.ManagerName`, with the argument
written down: `daemon/names.go` refuses the reserved names to every ordinary spawn and
`names_test.go` requires the daemon's reserved set to equal the router's own constants, so a session
called `manager` is one the daemon deliberately named. It is a name doing *identity* work, which
this project otherwise forbids — and what makes it defensible is that it is not an **address**:
nothing is routed by it, the id still crosses the socket, and the name is minted by the one process
that can see the whole fleet.

**The alternative was `rpc.SessionStatus.Role`**, which `deferred.md` had addressed to this task as
"a better discriminator". It was considered and not taken, and the reason is the park book: a
restored row carries a name and no role, so a Role-keyed exclusion would go on working for a live
manager and **silently stop working across a daemon restart** — `mcp.liveSessions` would start
offering the manager to itself, which is the unbounded loop that exclusion exists to prevent. Adding
Role to `parkedRecord` closes that and costs a schema change to the one file Wake reads back into
live state, whose format is asserted in both directions. Whoever wants the field owns the record.

## Ruling: the room's import verb is `/adopt`, and the corpus picked the word

Named 2026-08-12 by the branch that gave session importing a TUI surface.

The obvious spelling is `/import`, matching the shell verb it surfaces, and `deferred.md` had
proposed exactly that (*"a `/import` entry in `ui.commands`"*). **It is refused, and the evidence is
a recording rather than an argument**: `slash_commands` on claude's `init` frame advertises
`import`, in **45 of the 45** files under `testdata/stream` that carry the key. Taking it would have
replaced a working claude command with an "unknown command" refusal, and the operator's only symptom
would have been that a command stopped doing what it used to.

This is the **second** time that corpus has chosen this build's vocabulary — `/name` and `/task` are
the first, because `rename` is in it too — and the pattern is now worth stating as a rule rather
than as two instances: **grep the corpus before choosing a word, not after.** The check that catches
it (`TestWakeOwnsNoCommandTheRecordedCorpusShowsClaudeAdvertising`) iterates `ui.commands`, so it
fires automatically on any word added to the map; what it cannot do is suggest a replacement, and by
the time it fires the word is already in prose, in constants and in a header.

`adopt` is in none of the 133. It is also the word `internal/daemon/import.go`'s own header already
used (*"Adopting a session Wake never started"*), so the shell verb and the room's verb differ in
spelling and agree in meaning — which is a cost, not a free lunch: an operator who knows one has to
learn the other. It is the smaller cost. The alternative was renaming the shell verb to match, which
spends a verb everybody's muscle memory already has to protect a word claude might stop advertising
tomorrow.

**The finding is pinned in both directions.** `TestImportIsNotWakesWordBecauseTheCorpusShowsClaudeAdvertisingIt`
fails if `import` leaves the corpus *and* if Wake takes it, because the half that only checks Wake
does not own the word passes over nothing the day the recordings are replaced, and the next reader
takes the word back with a green suite.

## Recurring failure modes worth naming

Patterns that have each cost more than one round.

**A mutex held across a blocking call.** Three instances: the render lock across a 5-second
terminal probe; the transport's `writeMu` across a socket write; the session's state lock across
a blocking pipe write. In every case the operation that most needs the lock — kill this thing —
is the one that cannot get it.

**A fix that relocates a silent failure instead of closing it.** Stderr capture made a failed
spawn visible and simultaneously made `cmd.Wait()` unbounded. Raising the diff cap fixed
truncation and quintupled a one-sided cut nobody had noticed.

**Widening a fix past what was asked.** The findings note took four rounds because each round
fixed its finding and planted a new contradiction in whatever the fix was widened to cover. The
implementer diagnosed the mechanism itself after round 2 and reproduced it in round 3 anyway;
fresh eyes broke the cycle.

**A test that cannot fail.** Fourteen instances, almost all caught by an agent checking its own
work — a socket test that passed with the mutex deleted, an aliasing test whose frames were too
small to force a buffer slide, a width test asserting the presence of the bug it was named to
prevent, a golden assertion whose *failure message taught a falsehood while the assertion
passed*, and a shutdown guard whose barrier was satisfied at spawn time. The habit that catches
these is deliberately reintroducing the bug and watching the test fail.

Four refinements the later rounds added, all earned the hard way:

- **"The mutation didn't pass" is not enough — say which assertion fired.** One guard's mutation
  produced a 138-second package timeout instead of a failure, and another passed *with the harm
  printed above the PASS*. A mutation that hangs and a mutation that fails look identical in a
  summary line.
- **A helper that can only be asked once turns any failure that asks it into a hang.** A
  one-shot `died` channel, a non-blocking receive that a second consumer finds empty. Close the
  channel instead of sending on it, so every consumer including a cleanup gets an answer.
- **Adding a guard is not the end of the work; reaching its failure mode is.** Two instances in
  one round of Task 10, both found by the implementer mutating its *own fixes*: restoring a
  `case cmdStop:` was trivially correct, and mutating it away left every test green — because
  nothing ran `run()` end to end, so **no test asserted that any verb reached its own command**,
  a far bigger hole than the nit that exposed it. And an `st.Running` check added inside a wait
  loop was right, and mutating it away also left the test green, because the daemon is alive
  throughout that test so the guard never fires either way. A guard whose failure mode no test
  reaches is not verified — it is a comment with syntax.
- **A test can be poisoned by a previous run of the mutation battery.** One asserted that a fixed
  `os.TempDir()` path was *absent*; the single mutation run that created it left the test failing
  on every subsequent clean run. Hermetic means per-call `MkdirTemp` with cleanup, not a constant
  path that happens to be unused today.

## A fake agent's own turns are part of the state a test asserts about

Named 2026-08-10 by Phase 3 Task 2 (the fork verb), and it is `internal/daemon`-specific in the
way that makes it easy to walk into twice.

The task's brief prescribed a mid-turn test as `fakeClaudeOnPath(t, "slow")`, a `FrameSend`, and
`c.pollState(idAlpha, rpc.StateWorking)`. It **fails 20 times out of 20** — not as a flake, and not
because the delay is short. `fakeSlowTurns` opens with `emitText("ready")` + `emitResult(…)`, and
Wake's send reaches the child's stdin *before* that opening `result` comes back up the pipe. The
result decodes to `core.KindTurnEnd`, which sets `a.owed = false` — so the daemon reports the
parent **idle for the whole of the turn it is running**, and `pollState` spends its fifteen
seconds waiting for a `working` it will never see. The transcript is unambiguous once read: `idle
quiet=20ms … 41ms … 63ms … 85ms`, then the echo lands.

Every other `slow` test in the package already has the barrier — `c.awaitEvent(idAlpha, "ready")`
before the send — and with it plus `t.Setenv(fakeDelayEnv, "10s")` the test passes. **The house
pattern was load-bearing and nobody had written down why.**

Two rules out of it:

- **A fake that emits an opening turn owes the test a barrier.** `ready` is not decoration; it is
  the edge after which `owed` means what the test thinks it means. A send written above it races
  the fake's own `result`.
- **Prefer a fake that cannot leave the state, over a fake that is slow to.** The fix that shipped
  is `mute`, which never ends a turn at all: `owed` goes true on the send and nothing clears it, so
  the state under assertion is one the parent is provably still in when the daemon reads it. 20/20
  in **1.4s**, against 20 runs of the `slow`+barrier version at ~2.1s each — most of which is the
  `quitGrace` kill of a fake still sleeping. A wall-clock window is a load-sensitive test in a
  package that has spent weeks on those; a fake that owes a turn end forever has no clock in it.

## A hand-written list standing in for something the code already declares

Named after the interrupt branch shipped **three** guards that could not fail, and all three
were the same shape: a literal in a test enumerating what the code itself already states.

- A legend guard iterating a hand-written five-entry map of glyph→key, while `CLAUDE.md`
  claimed it enforced a bijection. Adding a glyph with no binding passed; adding a binding with
  no glyph passed.
- A frame-kind distinctness map, which could not fail for a kind nobody added to it — on the one
  test whose job is to stop `stop` routing to `kill`.
- A vocabulary of policed words, where **26 of 81** were named nowhere the check could see, so
  deleting any of them failed nothing.

The tell is always the same: **the test restates a fact instead of deriving it.** The code
already declares the legend, the constants, the struct tags — so parse the declaration and
require the relationship, rather than copying it into a slice that drifts. Every one of these
was closed with `go/ast`, and each closure is about fifteen lines.

Two refinements worth keeping:

- **Derive the relationship, not just the membership.** A count is better than nothing and still
  passes when two entries change in compensating directions. A bijection between two derived sets
  cannot.
- **When a list genuinely must be hand-written — an allowlist, an excuse table — give it a
  count.** `allowlistPairCount` and `policedWordCount` exist so an exemption list cannot grow
  quietly, which is how the original 23 airlock leaks accumulated. And check the excuses
  **both ways**: an excuse whose subject no longer exists is dead text, and it is the thing that
  makes deletion a three-place edit rather than a one-line one.

---

## A mutation battery inherits the blind spots of the tests it runs

Named 2026-08-09, by the agent whose battery it was. Task 9 ran 21 mutations, killed 21, and
still shipped a guard that could not fail — because **every mutation it picked was one the
existing test *shape* could see.**

The settle that protects the 4.5× draw-path win had no guard at all. Removing the scheduling
entirely left the whole package green, and the benchmark went from 93 ms to 13.4 s per drag —
**144× slower, nothing red**, because `make test` does not run benchmarks and a benchmark reports
a number rather than failing.

The root cause was worse than a missing assertion: **every resize test delivered the settled
message by hand**, so the `tea.Cmd` the model returns was never executed by anything. The tests
drove the model and skipped the part Bubble Tea does, so no mutation to the *scheduling* could
ever be visible to them.

Two things follow:

- **Mutate the seam, not only the logic.** If a test hand-delivers what production schedules, the
  scheduling is untested and no amount of mutating the handler will say so. The fix was a test
  that runs every command `Update` hands back, the way the real loop does.
- **A benchmark is not a guard.** It measures under `-bench` and reports; it does not fail, and the
  default suite never runs it. A property worth 4.5× belongs in a test that goes red.

*And the deterministic form matters:* the count is taken behind a timer seam with a fake clock, so
it carries no wall time — `internal/daemon` spent weeks on load-sensitive tests and this package
was one sleep away from joining it. The single real-clock assertion is a **lower** bound, because
load can make a timer late and never early.

---

## A "no reachable X does Y" property has to assert per member, because no number of floors is enough

Named 2026-08-10 in the fork task, over two rounds, and it is the mutation-battery lesson above
arriving through a different door. `TestNoConfigProducesAnIllegalIdentityShape` walks a list of
`Config`s and asserts none of them builds one of the two argv shapes the CLI punishes. It has now
been insufficient twice, in the same direction, and **both times it looked thorough.**

**Round 1 — one floor.** The brief specified `built >= 4`, against the vacuous pass where every
`Config` returns an error and the loop body never runs. Necessary, not sufficient: **deleting the
fork case from `identityArgs` entirely left the test green.** Every `Config` then built a plain
`--session-id`, all six still counted toward `built`, and both assertions were satisfied by an
enumeration that contained no fork at all. A test named for the fork triple was asserting it over
a set with no fork in it.

**Round 2 — two floors, and still green.** A `forked` reach-floor was added for exactly that, and
review then *narrowed* the fork case instead of deleting it — a fourth arm, `ForkFrom != "" &&
Model != ""`, returning `--session-id` alone. **The whole tree stayed green.** `built` was 6.
`forked` was 1, satisfied by the one enumerated fork config that set no `Model`. Both negative
assertions were satisfied, because they test for flags being *wrongly present* and the downgraded
argv simply had none of them. Live consequence, had it shipped: every fork of a session naming a
model becomes an ordinary empty agent under the child's id — exit 0, empty stderr, nothing red,
and byte-for-byte the outcome `fork-session-no-resume.jsonl` recorded.

**The lesson, and it is not "add a third floor".** A floor is an aggregate over the set: it counts
*that* a class occurred. It cannot see the class occurring **for the wrong subset**, and "somebody
adds a case that captures part of the input space" is the realistic failure — the *next* task in
this plan literally adds an arm to that switch, because `identityArgs`' doc comment tells it to.

> **The invariant has to be per member.** For every `Config` that asks for a fork: it either errors
> or builds exactly the triple. That is one assertion inside the loop, it subsumes both floors, and
> it survives a fourth arm.

Same family as this project's *"an aggregate a re-wrap keeps correct while changing what it
names"* (the last-read anchor, which shipped as one slot behind N rules). An aggregate that stays
true while the thing underneath it changes identity is the shape to distrust.

Keep the floors as well — they are two lines and they still catch the empty enumeration, which the
per-member assertion cannot see by construction. Mutation-verified in both rounds: with the fork
case deleted, `forks == 0` is the only thing that fires; with it narrowed, the per-member
assertion is the only thing that fires.

### A deletion mutant asks whether the guard exists; a narrowing mutant asks whether it is total

Named 2026-08-10, and it is the single most portable thing the fork task produced. **"I added a
guard and mutated it" is weaker evidence than it feels**, because the mutation people reach for
first is a *deletion* — remove the case, delete the assertion, drop the flag — and a deletion is
the failure mode a guard is least likely to have.

The two are different questions:

| Mutation | What a kill proves | What it cannot see |
|---|---|---|
| **Deletion** — remove the behaviour outright | the guard *exists* and is wired to something | nothing about whether it covers the whole input |
| **Narrowing** — keep the behaviour, exclude a subset | the guard is **total** over its input | — |

Every aggregate assertion this project has been burned by died to the second kind and survived the
first. The fork property test killed a deleted fork case and then **survived a narrowed one**,
where the narrowing was a fourth switch arm keyed on an unrelated field. The last-read anchor is
the same shape one level up: it was not *missing*, it was one slot standing in for N, and it
regenerated the newest rule correctly while silently dropping the rest.

**And a narrowing is what the next change actually looks like.** Nobody deletes a working case;
they add an arm above it for a case they now care about, and that arm captures inputs the old one
used to serve. `identityArgs`' own doc comment instructs the next task to add exactly such an arm.
So the narrowing mutant is not the adversarial one — it is the *realistic* one, and the deletion
is the artificial one.

Practically, for any new guard:

1. Mutate by **narrowing** — add a condition that excludes some subset of the inputs the guard is
   supposed to cover — before mutating by deletion.
2. If the narrowed guard survives, the test is enumerating rather than quantifying. Fix it by
   asserting per member and by enumerating the input space rather than examples of it.
3. **Confirm the edit landed where you meant before believing either result.** A mutation applied
   to the wrong function reports SURVIVED, which reads as good news. This project has done that.

### A sampled dimension is an open dimension: enumerate where the code declares it, assert statically where it does not

Named 2026-08-10 by Phase 3 Task 2's review, and it is the **third rung of the ladder the entry
above starts**. Task 1 learned that a narrowing beats a deletion. Task 2 killed a narrowing keyed
on a field's *presence* — and then shipped a guard that a narrowing keyed on a field's **value**
walks straight past.

`forkRefusal(p rpc.SessionStatus) string` decides whether a parent may be forked. The guard over it
had two dimensions: every state, read out of `rpc`'s AST; and every *other* field populated, one
fixed non-zero value each. That killed `if p.Tool != "" { return "" }`. It did not kill either of
these, both constructed and run green against the whole package:

```go
case rpc.StateWorking:
    if p.QuietMS > 100_000 { return "" }                    // the table writes 90_000
    if p.Tool == "Read" || p.Tool == "Grep" { return "" }   // the table writes "Edit"
```

The first is not a strawman: `stateLocked` reports `working` until `silenceLimit`, so it opens a
**100 s–300 s band in which a mid-turn parent is silently forkable**. The second is a sentence
somebody actually writes.

**The ladder, and why the third rung is different in kind:**

| Rung | Mutant it kills | Method |
|---|---|---|
| Examples | the arm is deleted | a test per case |
| **Enumerate** the domain | the arm excludes a *member* | read the domain out of the code that declares it |
| **Assert statically** | the arm excludes a *value* | prove a property of the function, not of the sample |

The first two are the same move at different resolutions, and both work because the domain is
closed and *declared*: `rpc` spells out six `State…` constants, so a scan can hold the table to
them. **A field's value space is not declared and not closed**, so no finite sample closes it —
adding `QuietMS = 150_000` to the table answers those two mutants and not the class. Reaching for
more sample values is the tell that you are on the wrong rung.

The closing move is to deny the function the field. `TestForkRefusalReadsNothingButTheStateAndWhoTheSentenceIsAbout`
parses `forkRefusal`'s body and requires **every** mention of the parameter to be the `X` of a
selector naming `State`, `Name` or `ID`. Two details are load-bearing and each was chosen against a
specific evasion:

- **Every mention, not "no disallowed selector."** `helper(p)` carries no selector at all, so a
  selector-only check is defeated by moving the comparison one call down. Verified: a
  `quietEnoughToFork(p)` helper holding both predicates is caught.
- **A floor that the allowed fields are actually read.** A renamed function, a renamed parameter or
  a broken parse all yield zero matches — which reads as "reads nothing", the strongest possible
  pass for the weakest possible reason. This is `A hand-written list standing in for something the
  code already declares` arriving inside the fix for it.

**When this rung applies:** a pure function whose contract is *"the answer depends on X alone"*.
That contract is a statement about what the code may *read*, and reading is a static property. State
it statically and it stops being a sampling problem.

### Rung 4: the enumerated domain must be the *reachable* one

Named 2026-08-10 by the review of Phase 3 Task 3, and it is the rung above the one directly before
it — found by a guard built **correctly to rung 2** and still wrong.

Rung 2 says: enumerate a domain from the code that declares it, not from a hand-written list.
Task 3 did exactly that. `cmd/wake`'s fork guard scanned `internal/rpc`'s **constant block** with
`go/ast`, found six `State…` constants, and required a verdict for each. Every mutation it was
given died. It was still asserting over an input that cannot occur:

- `rpc`'s **type documentation, three lines below the constants it scanned**, states the narrower
  invariant: `StateOrphaned` *"appears only in the status of a machine whose daemon is gone"*, and
  `Status.Sessions` is *"every session the daemon holds, or — when Running is false — every one the
  last daemon recorded before it died, each StateOrphaned."*
- The producers agree, and they are the authority. `Running: true` is written in **one** non-test
  place, `daemon.(*server).fleet()`, whose rows come from `agent.snapshot()` → `stateLocked`, which
  returns only idle/working/blocked/silent/ended, plus `s.recent`, which holds retire-time snapshots
  of the same. `StateOrphaned` is written in **one** place, `daemon.FleetOnDisk`, which leaves
  `Running` false. `resolveSession` errors out on `!Running`.

So a whole cell of the table — and the production branch it covered, and the test that drove it —
described a state no caller could ever be handed. **A verdict over an impossible input reads as
coverage.**

**And then it got worse in a way worth recognising on sight.** The accompanying static guard (rung
3) had a vacuity floor requiring that `forkParent` actually reads the fields it is allowed to read.
The only read of `sess.ID` in that function was **inside the unreachable arm**. So deleting the dead
branch *failed the guard*:

> `forkParent never reads sess.ID … the scan is broken`

A removable dead branch had been converted into a pinned one. The guard stopped protecting the
behaviour and started protecting its own blind spot — and every rung below it was satisfied.

| Rung | Mutant it kills | Method |
|---|---|---|
| Examples | the arm is deleted | a test per case |
| **Enumerate** the domain | the arm excludes a *member* | read the domain out of the code that declares it |
| **Assert statically** | the arm excludes a *value* | prove a property of the function, not of the sample |
| **Derive from the producer** | the domain itself is *wider than reality* | enumerate what can arrive, not what the type permits |

**The rule: derive the domain from the producer, not from the type.** A type declares what a field
*may* contain; a producer decides what it *does* contain at a given call site. Where those differ,
an AST scan over the declarations is a superset, and the surplus is exactly where dead code hides
behind a guard that looks thorough.

The close, in this codebase's idiom, is a scan pointed at the producer — `agent.stateLocked`'s
`rpc.State…` selectors — cross-checked against the declared set **in both directions**:

- every state the producer can return needs a decision, so a seventh (park/wake's is next) is a
  build failure rather than a silent inherit;
- every declared state without a decision must carry, as data, **the producer that is the reason it
  cannot arrive** — so the day `stateLocked` starts returning it, the guard says so and demands the
  decision back rather than letting the deletion quietly become wrong.

That second half is what makes deleting the branch *safe* rather than merely correct today, and it
is the part a plain deletion would have lost. Mutation-verified four ways: a verdict added for the
unreachable state, a reachable state left undecided, the producer scan pointed at a renamed
function (the vacuity floor), and — the one that matters — `stateLocked` edited to return
`StateOrphaned`, which fires the excuse in both directions.

**Read this together with `A hand-written list standing in for something the code already
declares`.** That entry says stop copying a set into a test. This one says the set you derive still
has to be the right set: *the code that declares a domain and the code that produces it are two
different places, and only one of them is the truth about what arrives.*

### A guard is only as strong as the equality it uses, and equality is a layer decision

Also 2026-08-10, from the same review. `identityArgs` refused a fork onto the parent's own id with
`s.cfg.SessionID == s.cfg.ForkFrom` — a raw string compare. But the id space Wake actually accepts
is `uuid.Parse`'s, because that is what `daemon.mintedByWake` uses to decide an id came from Wake
at all, and `uuid.Parse` reads **six spellings as one UUID**: canonical, uppercase, braced,
`urn:uuid:`, and the 32-char undashed form in either case. Probed rather than assumed.

So a parent recorded canonically and a child handed in uppercase pass `mintedByWake`, pass the
guard, and build `--resume <x> --fork-session --session-id <X>` — the one shape the guard's own
comment says the identity model exists to keep impossible, and on macOS's case-insensitive default
filesystem both ids name the same `<uuid>.jsonl`.

**Two layers validating the same value under different notions of equality is a hole with no
symptom at either layer.** Each is locally correct. When a lower layer refuses a *relationship*
between two ids, it has to use the same equality as whoever decides those ids are ids —
`core.sameSession` now parses both and compares the parsed values, falling back to a string
compare for anything that is not a UUID. Note what it deliberately does **not** do: validity is
still the daemon's, because that is the layer that knows which ids this fleet issued. Identity and
validity are different questions and only the first one belongs this far down.

### Rung 4 read forwards: adding a member to a producer's range is the cheapest audit this project has

Named 2026-08-10 by park/wake Task 2, and it is the entry above lived rather than argued.
`agent.stateLocked` gained one arm — `rpc.StateParked` — and **five** guards in four packages went
red before any behaviour had been decided:

| Guard | What it demanded |
|---|---|
| `daemon.TestForkRefusalIsTotalOverEveryStateASessionCanBeIn` | *"rpc declares 7 session states and this test decides 6 of them"* |
| `cmd/wake.TestTheStatesAForkableParentCanBeInAreTheOnesARunningDaemonProduces` | a verdict, or the producer that is the reason it cannot arrive |
| `ui.TestTheStatesAForkCanArriveInAreTheOnesARunningDaemonProduces` | the same, for ⌃F |
| `ui.TestEveryStateTheDaemonCanReportHasARank` | a rank, derived from `rpc`'s own source |
| `ui.TestEveryStateTheDaemonCanReportHasAGlyphOfItsOwn` | a glyph, and a distinct one |

Two things are worth keeping from that.

**The guards found each other's blind spots.** Ranking parked required moving `unranked` from 6 to
7, which nobody thought about and `TestAStateThisBuildDoesNotKnowSortsLastAndNeverFirst` caught in
the same run: *"orphaned ranks 6 and an unknown state ranks 6"*. A guard over a constant nobody
edits is worth having precisely because the edit that breaks it is somewhere else.

**And the surfaces with no guard are where the work is.** Six more sites consumed the state with no
test demanding anything — `ui.live`, `mcp.liveSessions`, `cmd/wake`'s `liveSession`, `candidates`,
`runningSessions` and `runningCount` — and every one of them had a *plausible* default that was
wrong: `@all` addressing a process that is gone, a manager offered a row it cannot send to, `wake
attach` opening a composer that swallows keystrokes, an unambiguous name becoming ambiguous, a
"running now" listing offering something the next command refuses, and `wake stop` reporting a fleet
as up with nothing running in it. **The guarded sites cost minutes and the unguarded ones cost the
audit**, which is the argument for the guards stated as a ratio rather than as a principle.

### Rung 4, third shape: the reachable domain is a property of the *call site*, not of the package

Named 2026-08-11 by park/wake Task 8 (bare `wake`), and it is the entry above read the other way
round. `cmd/wake/forkguard_test.go` excuses `rpc.StateOrphaned` as unreachable, with the producer
that is the reason: `daemon.FleetOnDisk` is its only writer and is what `daemon.Status` returns
**when the dial fails**, so it arrives only on a report whose `Running` is false — which
`resolveSession` refuses before any state is looked at. Every word of that is true and it is **local
to callers that go through `resolveSession`**.

`hasFleet` does not. Bare `wake` is handed `daemon.Status`'s answer with no filter at all, precisely
because the case it exists for is a fleet parked by `⌃Q` — which has no daemon, so the report *is*
`daemon.FleetOnDisk`'s and `Running` *is* false. So the same package, the same type and the same producer
scan yield a **wider** domain one function over, and the excuse that was correct for `forkParent`
would have been a cell asserting a verdict about an input this function meets on its main path.

The move is to derive the domain from **every producer that can reach this call site**, which for
`hasFleet` is the union of `agent.stateLocked` and `daemon.FleetOnDisk` — one scan per answer
`daemon.Status` has. What makes this cheap is that the machinery already existed: `sessionStateConstants`
and `statesARunningDaemonReports` were reused verbatim and one twenty-line function was added beside
them.

**The generalisation worth carrying:** an "unreachable here" excuse is scoped to the *filter* that
makes it true, and the filter is usually somewhere else. When copying a totality guard to a second
call site, copy the domain derivation and not the exclusion list — the exclusion list is the part
that was about the other caller.

### A surviving mutant is a question, not a conclusion — and twice now the answer was a bug

Named 2026-08-11 by park/wake Task 8, **and it is the entry that task got wrong first.** Both halves
are kept, because the wrong half is the lesson.

`openRoom` asks `daemon.Status` **before** `connect`, and the stated reason is real: `connect` calls
`EnsureRunning`, which forks a daemon when nothing is listening, so asking afterwards asks a daemon
this command just created. The plan asked for the reversing mutation to be killed. It was
constructed, it compiled, and it survived the whole suite. The task reasoned out *why* — `restoreParked`
ran before the accept loop (removed in `6ca7e6b`), so the daemon a dial forks reported exactly the
parked rows that made `hasFleet` true — recorded it as surviving in three artefacts rather than dropping it quietly, and
called the ordering *"a statement about the code rather than about an output"*.

**Every sentence of that was true of the configuration it had, and the configuration was the wrong
one.** The reasoning holds when the dial's outcome is "no daemon". The outcome that matters is the
other one: a daemon in **graceful shutdown** holds its listener for the whole quit grace, so
`daemon.Status` burns `statusTimeout` and returns an *error*, while `connect` — which has no
deadline, by design, because its two outcomes are events — waits the shutdown out and forks. The two
orders then observe completely different things, and the shipped one observed the wrong one: it read
the error as a zero report, called it "no fleet", and **spawned a fresh agent beside the fleet `⌃Q`
had just parked**. The mutant was the version that behaved *correctly* on the path that separates
them, which is exactly why it read as equivalent.

Three things follow.

**A surviving mutant is a question about the test suite's reach, not a fact about the code.** The
honest reading of "it survived" is *"no test constructs a configuration where the two differ"* —
which is a prompt to go and find one, not a licence to write down that none exists. This project has
now hit that twice: the `bookParked` entry two sections up, where two writers made the one under
test invisible, and this one, where the missing configuration was a *third* state of a dependency
nobody had enumerated.

**Enumerate the outcomes of the call the ordering is about.** `daemon.Status`'s own doc named three
answers — a daemon that answers, no daemon, a dead daemon's leftovers — and the fourth, *a daemon
that is there and will not speak*, existed only as an error return. Rung 4 says derive the domain
from the producer; the producer here is a function's **error path**, and an error return is a member
of its range like any other. Two other call sites in `cmd/wake` already branched on that error
(`detachLine`, `stoppingLine`); `openRoom` was the one that discarded it.

**Recording the survival is still right, and it is what made the fix cheap.** Because all three
artefacts named the mutation, the review could go straight at it rather than rediscovering that it
had ever been tried. *"We could not kill it"* and *"we did not try"* are indistinguishable in a green
suite six months later — but so are *"it is equivalent"* and *"we have not looked hard enough"*, and
only the first of those pairs was defended. **Write down the mutant, the reasoning, and the
configuration the reasoning assumes**; the third is what a reviewer can falsify.

The kill, once the configuration existed, is one test over two mutants:
`listenSilently` (bound, never accepting — this package's own name for a daemon in graceful shutdown)
plus a `parked.json` beside it. Reading the error as no-fleet fails on the **answer**; asking after
dialling fails on the **deadline**, because it cannot decide anything at all until somebody else's
shutdown ends.

### A wait for one outcome turns the defect into a timeout

Named 2026-08-10 by park/wake Task 2, mutating its own test. The assertion that a parked session
keeps its name waited for the daemon's *refusal* of a spawn asking for that name. Mutating
`completePark` to release the name killed it — in **15 seconds**, with the message *"waited 15s for
an error frame … and it never arrived"*, which names a frame that did not arrive instead of the name
that was handed away. Rewritten to wait for **either** answer and assert which, the same mutant dies
in **0.05s** saying `alex` was given to somebody else.

This is the *"say which assertion fired"* refinement one step earlier: it is not enough for the
mutation to be killed, and it is not enough to know which assertion fired — **the assertion has to be
about the thing that went wrong.** The tell is a test that waits for the *good* outcome's evidence:
whenever a property is "X is refused", the wait belongs over the whole outcome space, because the
defect is the other branch and the other branch is silent.

**It was proposed from tests that did not honour it, and a reviewer said so.** The same round left
three daemon park tests on `awaitState(id, StateParked)` — a wait for the good answer — so the
`stateLocked` ordering mutation cost **three 15-second timeouts, 45 seconds**, to say what
`awaitSettled` says in 0.02s. Same in `forkOf`, where flipping the parked fork verdict produced
*"waited 15s for the forked session in a status reply"* with the daemon's own refusal sitting unread
in the frames the failure printed; widening it to both outcomes turned that into 0.02s and the
refusal quoted. Both are now measured in the helpers' own comments. **A slow mutation is a mutation
people stop running**, which is how a battery quietly shrinks to the fast half of itself — so the
cost is part of the rule rather than a nicety, and *"an entry that names a rung and an entry that
applies it are different artefacts"* has now caught this project three times.

### And a prescribed mutation is a hypothesis about which assertion fires

The same brief prescribed two mutations, "one per assertion". Both produced the same *flag set* —
`--resume` and `--session-id` with no `--fork-session`, differing only in order — so both tripped
**both** assertions, and neither isolated anything. Worse, the first assertion (`resume && id &&
!fork`) **cannot** fire alone: it implies `fork != resume`, which is the second. It earns its keep
as a more specific diagnosis of the loud failure, not as independent coverage, and the mutation
that isolates the second one is a third the brief did not name — emit `--fork-session
--session-id` with no `--resume`, which is the silent shape itself.

**Read the predicate before believing the prescription.** A battery that reports "each assertion
killed its mutation" is worth exactly as much as the claim that they were different mutations.

### A fixture can stop being one, silently, and the guard over it then cannot fail

Named 2026-08-10 by park/wake Task 3. Its liveness test needed a process holding a session id in its
argv, and the brief's fixture was
`exec.Command("/bin/sh", "-c", "sleep 30", "--session-id", <id>)` — sh takes the extra words as
`$0`/`$1` and ignores them, so the argv reads correctly on the page and every reviewer would pass it.
**It does not survive.** `/bin/sh` execs a lone simple command in place rather than forking, so the
process `ps` actually sees is `sleep 30` and the marker is gone. The test then let the wake through,
waited out the full `testTimeout` and reported a daemon that had not refused — a *fixture* failure
wearing a *production* failure's clothes, and the obvious next move is to go looking at the daemon.

The rule generalises past shells. **Whenever a test's evidence is a property of something it
constructed rather than of the code under test, that property has to be asserted.** Here that is a
readback of the bystander's own command line, and two details decide whether it is worth anything:

- **Through a different question.** The readback goes through `inspect`, which asks about that *pid*;
  the code under test scans every command line on the machine for a marker. A precondition
  established with the function under test agrees with it by construction and can never see it break.
- **As a `Fatal`, before the behaviour.** A fixture that is not a fixture must stop the test where it
  reads as a fixture problem, not fail an assertion further down that reads as a product problem.

Same family as the vacuity floors this project already puts under every AST scan — *"reads nothing"
is the strongest possible pass for the weakest possible reason* — arriving on the other side, in a
process rather than in a parse.

### A test that cannot reach its subject agrees with every mutation of it

Also 2026-08-10, park/wake Task 3, and found by a mutation surviving rather than by review.
`TestAWakeThatCannotStartAProcessLeavesTheSessionParkedAndNamed` manufactured a failed `launch` by
pointing `PATH` at an empty directory. That takes `ps` with it — so `resumeSafe` refused *before*
`launch` was ever called, and the test passed having never executed the guard in its name. Releasing
the name unconditionally survived it.

**The tell is a precondition that is broader than the failure it is manufacturing.** "No `claude` on
PATH" was implemented as "no anything on PATH", and the extra breadth short-circuited the path under
test. The fix is to break exactly the one thing: resolve the real `ps` *before* replacing `PATH` and
symlink it into the new one.

Worth pairing with the entry above, because they are the two halves of one question — *did this test
construct the situation it names?* One fails by constructing too little, the other by constructing
too much, and neither is visible in a green run. Only a mutation of the guard finds either.

### Rung 3 was named for `identityArgs` and had never been applied to it

Found 2026-08-10 by park/wake Task 1, while moving the switch into
`internal/core/argv.go`. The rung-3 entry above is explicit that a cross product over a function's
*declared* input kills a narrowing keyed on a third field's **presence** and not one keyed on its
**value** — and it names `identityArgs`' own doc comment as the reason narrowings are the realistic
mutant. It was then never closed *there*. Constructed and run against the whole of `internal/core`
before the guard existed:

```go
case s.cfg.ForkFrom != "" && s.cfg.Model != "sonnet":
```

`Model` is `""` in one of `decorations()`' two states and `"opus"` in the other, so **both** take
the arm, every cell of the cross product builds the triple it expected, and the package stayed
green. Every fork of a session naming that model would have become an ordinary empty agent under
the child's id — exit 0, empty stderr, nothing red, which is the failure the whole switch exists to
make unrepresentable.

The first close was `TestIdentityArgsReadsNothingButTheIdentityFields`, which requires every
mention of the receiver inside `identityArgs` to be one of the fields in `identityFields`
(`ForkFrom`, `ResumeFrom` since park/wake Task 3, and `SessionID`). **That
closes the field set, not the value space, and three documents said otherwise** — see rung 5
below, which is what a reviewer beat it with. The field-set check stays, correctly described:
`buildArgs` legitimately reads `Name`, `Model`, `Effort` and `PermissionMode`, and the switch that
decides the identity block may not.

**The generalisable half:** an entry that names a rung and an entry that applies it are different
artefacts, and this project has now twice written the first and skipped the second. When a ladder
entry cites a function as its example, check whether the example is itself on that rung.

### Rung 5: guard the unit the property belongs to, and the predicate's shape, not just its inputs

Named 2026-08-10 by the review of park/wake Task 1, and won against a guard built to rung 3 and
correctly shaped for it. **An assertion over which fields a function reads does not close a value
space.** Three narrowings beat `TestIdentityArgsReadsNothingButTheIdentityFields`, all three
constructed and run **green against the whole tree**, two of them producing a punished argv shape:

| Narrowing | Why the field-set check cannot see it |
|---|---|
| `case s.cfg.ForkFrom != "" && !strings.HasPrefix(s.cfg.ForkFrom, "9")` | reads **only allowed fields**. UUIDs are hex, so forks of **one parent in sixteen** become an ordinary empty agent |
| in `buildArgs`: `if s.cfg.Model == "sonnet" { identity = identity[2:] }` | **out of scope entirely** — and `buildArgs` is the function that assembles the argv. Emits `--fork-session` with no `--resume`: exit 0, empty stderr, a plausible empty agent |
| `case s.cfg.ForkFrom != "" && forkModelAllowed()`, reading `os.Getenv` | **no receiver mention at all.** "Every mention of the receiver" defeats `preferredModel(s)`; it does not defeat `preferredModel()` |

**Ask what the property is *about*.** It is about the emitted argv, not about `identityArgs` —
`identityArgs` only hands `buildArgs` a block, and the argv is `buildArgs`' output. So the unit is
the **argv path**: the seed plus everything reachable from it by a call the package declares,
derived by walking the call graph rather than listed. That alone closes the second and third
narrowings — the reslice comes into scope, and the helper comes into scope *because the path
follows the call*.

**And constrain the form of the questions, not only their inputs.** The switch's arms are
legitimately keyed on one thing: whether an identity field is empty. So that is what is required —
a closed grammar for every expression the path uses as a truth value, including the `return` of any
single-`bool` function, which is how a predicate moves into a helper. A `HasPrefix`, a `<`, a
`len`, an env read, a tagged switch on a field, or a comparison against any string but `""` is a
build failure regardless of which field it reads. `internal/core/argvguard_test.go`.

Two things fell out that are worth keeping:

- **The raw string compare `sameSession` replaced is now a build failure**, because a `Config`
  field may only be compared against `""`. The entry two sections down argues that at length; this
  is the same ruling arriving as a shape rather than as a sentence.
- **The boundary is in the file's header rather than left for the next reviewer.** Value positions
  are unconstrained: `append(args, "--model", s.cfg.Model[:1])` leaves every static check green and
  is caught only behaviourally. A boundary a reviewer discovers is worth less than one the file
  admits.

| Rung | Mutant it kills | Method |
|---|---|---|
| Examples | the arm is deleted | a test per case |
| **Enumerate** the domain | the arm excludes a *member* | read the domain out of the code that declares it |
| **Assert statically** | the arm excludes a *value* | prove a property of the function, not of the sample |
| **Derive from the producer** | the domain itself is *wider than reality* | enumerate what can arrive, not what the type permits |
| **Guard the unit and the predicate's shape** | the narrowing keys on an *allowed* input, moves to a *caller*, or reads *nothing* | scope to everything that can produce the property, and constrain the *form* of the tests it may make |
| **Assert the premise, through a different question** | the *fixture* silently stopped being one, or the precondition is broader than the failure it manufactures | read the constructed situation back through a mechanism the code under test does not use, as a `Fatal` before the behaviour |
| **Derive a cross-surface claim from the surface that owns it** | the guard is still able to fail, and is now about the **wrong world** | never assert a fact about a part of the build you do not read |

**Rungs 1–5 close the assertion; rung 6 closes the premise.** The two entries that name it are
*"A fixture can stop being one, silently"* and *"A test that cannot reach its subject agrees with
every mutation of it"*, and they are one rung read from two sides: one fails by constructing too
little, the other by constructing too much. Neither is visible in a green run, and both were found
only by mutating the production guard. A sixth row was proposed by the review of park/wake Task 3
after the two entries shipped without one — which is how a rung gets forgotten.

### Rung 6, second shape: two writers of one artefact make the one under test invisible

Named 2026-08-11 by park/wake Task 5 (`⌃Q`'s daemon half), and it is the premise rung again — but
it fails in a way neither of the two entries above describes. Those fail by constructing too little
or too much *situation*. This one constructs the situation perfectly and then cannot **attribute**
the result, because something other than the code under test produced it.

`shutdown` calls `bookParked`, which writes every parked session into `parked.json` before the
clients are closed. `completePark` writes the **same record** for the same session, from that
agent's fan-out goroutine, whenever its `retire` gets there. So an end-to-end test that parks two
sessions, waits for the daemon to hang up and reads the file back is green in three different
worlds: the one where `bookParked` wrote it, the one where `completePark` wrote it, and the one
where both did. Three mutations proved it — all constructed, all compiled, all run against the
whole package with that test passing:

```go
func (a *agent) bookable() bool { return a.ended }                 // it ended, so book it
func (a *agent) bookable() bool { return a.ended && a.parked }     // the settled flag alone
case !a.bookable() || a.id[0] == 'b':                              // half the fleet, silently
```

**No fixture over a live daemon can separate them**, because what is being separated is which of
two goroutines got there first — and on an idle machine with two sessions, `completePark` always
does. Adding sessions, adding load or adding a barrier all change the odds and none of them changes
the question.

The closing move is **structural absence**: drive the path under test in a world where the other
producer cannot run at all. `bookParked` takes `[]*agent`, so the test builds agents with an
unstarted `core.Session` and no fan-out goroutine behind them — `completePark` has nothing to run
on, the book is empty unless `bookParked` wrote it, and the assertion is over the whole fleet in one
call so a subset skip is visible. The states come from calling the transitions `shutdown` calls
(`beginPark`, `finish`, `markParked`, `kill`) in orders `shutdown` can reach, which is rung 4: the
domain is what the producer produces, not the eight cells three booleans permit.

**Two rules out of it:**

- **When two code paths write one artefact, an assertion about the artefact is not an assertion
  about either path.** Ask what would still be true with the path under test deleted. If the answer
  is "everything", the test is about the artefact and a second test is owed the path.
- **The redundancy is usually the design, not an accident.** `bookParked` exists *because*
  `completePark` is unordered with respect to `closeClients`; the whole value it adds is ordering.
  So the thing that makes the property necessary is also the thing that hides whether it holds.

### And an ordering between two statements is a static property

Same task, same edge. `shutdown` must write the park book *before* `s.closeClients()`, because a
client whose connection dies reads that file next and a `wake` that sees the EOF on the listener
starts a daemon that reads it. The obvious test — hang up, then read the book — is a **content**
assertion taken at the edge. Move the write one statement down, below `closeClients`, and the
window is microseconds: the test fails often, passes sometimes, and a flaky guard over a
correctness property is worse than none because it gets rerun until it is green.

The property is "this statement runs before that one". The code declares it as statement order, and
statement order is static: `TestTheParkBookIsWrittenEarlyAndForgottenLate` parses `shutdown`'s own
body and requires one statement's index to be below another's, with a `Fatal` floor on each anchor
being found at all — a renamed method or a broken parse otherwise yields "no violation", which reads
as the strongest possible pass. It fails in 0.00s naming both indices. This is the same move as rung
3 applied to a different kind of property: reaching for a tighter barrier or a slower daemon is the
tell that you are on the wrong rung.

**And it is a table rather than one comparison, because the two arms pull opposite ways.** Moving
the *clear* up beside the *write* looks like tidying and is a regression: `completePark` adds an
entry from a fan-out goroutine, so a clear placed before the wait on the WaitGroup is overtaken by a
park that was still finishing and `wake stop` leaves behind the one session the operator ran it to
be rid of. So: **an entry that must exist has to be written before anybody can read the book, and an
entry that must not exist has to be removed after anything that could still write one.** Same file,
same edge, opposite ends of it — and the second ordering has no behavioural test either, because
what would falsify it is a goroutine race.

### Rung 7: a guard that asserts a fact about a part of the build it does not read will outlive that fact

Named 2026-08-11, and it is the only rung in this ladder to have been **found twice, independently,
on the same instance** before it was written down. `071a0e4` reached it by writing chapter 7 of the
user manual and noticing that the refusal it had to document was wrong; the whole-branch review
reached it by grepping for assertions that a feature does not exist. Both put it in a commit message
or a test comment and **neither put it here**, which is exactly how the entry above reports rungs get
forgotten (*"A sixth row was proposed … after the two entries shipped without one"*).

**Rungs 1–6 all ask *can this assertion fail?* Rung 7 asks *is it still about the right thing?*** —
and a green suite is evidence for the first question and silence on the second.

The instance. `cmd/wake/park_test.go` asserted, of `wake attach <parked>`'s refusal:

```go
if strings.Contains(why, "resume") || strings.Contains(why, "wake wake") {
    t.Errorf("the refusal is %q and names a verb this build does not have: a missing feature is not "+
        "trusted and a lying one is", why)
}
```

Walk the ladder against it. **Rungs 1–5: satisfied.** The assertion can fail; it is a property of the
sentence rather than of a sample. **Rung 6: satisfied.** The fixture is a genuinely parked session,
constructed through the real producer. **Not vacuous:** it matches a real string and would fire.

And it is wrong anyway. The guard encodes a claim about **the rest of the build** — *"this build has
no wake verb"* — and derives that claim from nothing. It was true the day it was written. Task 3
built `unpark`, Task 6 built `/resume`, Task 7 gave `FramePark` a sender, and the guard did not
merely go stale: it **inverted**. Writing the correct refusal became a build failure, so the lie it
was written to prevent is the lie it went on enforcing — an operator who wanted their conversation
back was pointed at `wake fork`, which makes a second session, spends a second name and leaves the
original parked.

**The second instance is not a test at all**, which is what makes this a rung rather than a testing
trick. `deferred.md`'s *"nothing in the shipped surface sends `FramePark` or `FrameWake`"* is the
same shape in prose: a claim about the whole build, in a document whose own closing condition
(*"the task that binds `⌃C` closes this"*) was met by Task 7 — which closed the two entries either
side of it and walked past this one. Its watch was set on a `wake resume` **shell verb** that still
does not exist, while the claim went wrong the day a `/resume` **command** shipped. Both entries in
the class were found by **reading**, never by running, which is the signature rung 4's entry reports
for itself.

**The closing move is one this project had already found and applied at the neighbouring site.**
Task 7 did not delete `TestResumeWithNothingParkedNamesNoKeyThatDoesNotPark` when `⌃C` started
parking — it **inverted** it into `TestResumeWithNothingParkedNamesTheKeysThatPark`, which requires
both glyphs *and checks each one against `legendEntries`*. That second half is the whole of rung 7:
the claim about the rest of the build is **derived from the surface that owns it**, so the sentence
cannot outlive the keys it names. The same move on `park_test.go` derives "is there a way back into
this conversation" from `ui.commands` — the closed set that already exists and is already counted.

**The tell is grammatical, which is what makes the audit cheap.** The failure message is about *the
build* rather than about the code under test: *"a verb this build does not have"*, *"nothing sends
this frame"*, *"the manager is not built"*, *"not yet"*. A test sentence that quantifies over the
whole build has taken a dependency it does not read.

**The audit, which is the actionable half: when a task ships a capability, grep the test tree for
assertions that the capability does *not* exist.** That is the mirror of *"adding a member to a
producer's range is the cheapest audit this project has"* — adding a **feature** to the build is the
other one. The phrasings worth sweeping are *"does not have"*, *"is not built"*, *"does not exist"*,
*"nothing sends"* and *"not yet"*, restricted to `_test.go` and read for whether the subject is the
build or an input.

Run at the close of this branch it produced **two hits and no noise**, which is the right shape for
an audit: `TestAttachRefusesAParkedSessionAndNamesAVerbThatWorks`, now inverted, and
`core.TestWithNoDefaultAddresseeNothingIsAddressed` (*"the manager is not built"*), which is still
true. Everything else the grep matched is about an input rather than about the build — a tool that
does not exist, a row that does not exist — which is the distinction to apply by hand.

**What the inversion did not do is derive the claim, and that is the half still owed.** The refusal
guard now *requires* the resume route and forbids a `wake resume` **shell** verb, which is narrower
and currently true — but it is still a sentence asserting a fact about `cmd/wake`'s verb set while
reading nothing of it, so it will expire the same way the day somebody adds the verb. Rung 7 is only
fully paid when the claim is read off `ui.commands` and the verb dispatch, the way the neighbouring
test reads `legendEntries`. Recorded in `deferred.md`.

| Rung | Mutant it kills | Method |
|---|---|---|
| 7 | the guard is still able to fail, and is now about the **wrong world** | derive a cross-surface claim from the surface that owns it; never assert a fact about the build you do not read |

**Why it is a rung and not an instance.** Every rung below it is a relationship between a test and
*its own subject* — the assertion, the domain, the predicate's shape, the fixture. Rung 7 is a
relationship between a test and a part of the build it never touches, and no amount of rigour about
the first can detect a failure of the second. It is also the only rung whose failure mode is
**active**: rungs 1–6 fail by not noticing a defect, and this one fails by making the fix a build
error.

### The 800-line convention is for non-test files, and `harness_test.go` is where that shows

Named 2026-08-11 by the review of park/wake Task 5 (m7), which noticed the task splitting
`park_test.go` at 901 lines while growing `internal/daemon/harness_test.go` from 994 to 1030 in the
same change.

Both are correct and the rule is worth stating once so the next person does not have to work it
out. `TestNoNonTestFileCrossesTheHardMax` is deliberately scoped to **non-test** files, and
`argv_test.go`'s own comment says why: *"a table test's size is its coverage, and splitting one by
line count rather than by subject is how a suite loses the reason it was arranged."*
`internal/core/session_test.go` is 1,395 lines and is not a defect.

So the test-file rule is **subject, not size**. `park_test.go` was split because it had grown a
second subject — one session parking, and the fleet parking on the way out — and the split fell out
of that, with the line count as the prompt rather than the reason. `harness_test.go` has one
subject (starting a daemon and attaching a client to it) and `awaitClose` is a method on
`testClient`, so it belongs there at any length. **A test file worth splitting is one where two
paragraphs of its header describe different things**; a long one whose header describes one thing is
long because its subject is.

### The identity flags have a home, and the ruling is a check rather than a paragraph

`airlock_test.go`'s SCOPE paragraph has said since it was written that Wake's Claude-specific CLI
flags are "a real second leak with a different shape (argv, not a decoder)" that "want their own
ruling, not a silent extension of this one". park/wake Task 1 gave the identity third of it one:
`--session-id`, `--resume`, `--fork-session` and `--continue` are spelled in
`internal/core/argv.go` and nowhere else in the tree, enforced by `argv_test.go`.

Two decisions inside it, each against a way the obvious version is wrong here:

- **Literals, not bytes.** Six non-test files name one of these flags in a *comment* explaining
  why it matters somewhere else — `cmd/wake/attach.go`, `internal/rpc/wire.go`,
  `internal/daemon/reap.go`, `reap_unix.go`, `spawn.go`, and `internal/core/session.go` itself,
  whose `Config.ForkFrom` doc has said *"a plain `--resume` reuses the parent's id"* since before
  the split. Prose cannot put a flag on a command line, and a guard those sentences failed would be
  paid for in comments deleted to get the build green. It is the ruling `airlock_test.go` already
  made in its own header. **This sentence said "five" and was wrong the day it was written**, in
  four artefacts at once, inside the change that re-derived three other numbers correctly — so the
  test's own copy now enumerates the files instead of counting them.
- **Reuse the walk, do not write a second one.** `goFiles` skips `.worktrees`, and this repository
  is developed in worktrees *under its own root*. A fresh `filepath.WalkDir` finds the sibling
  branch's `argv.go` and reports it as a second file spelling the flags — a tree-wide guard that
  goes red because a worktree exists is a guard somebody deletes. This is the same lesson
  `conflict_test.go` recorded from the other side, where inheriting a skip list silently excluded
  the tracked `docs/notes/`.
- **…and then hold the shared walk to the producer.** Reusing `goFiles` inherits its hand-written
  `skipDir`, which matches a directory's **base name at any depth**. Adding one entry hid a whole
  package from both new guards *and* the airlock's leak check while 60 files were still walked
  against a floor of 20 — verified both ways, with a planted 900-line file and a planted `--resume`
  literal. **A count is not a floor when the hole is package-shaped.** The floor is now coverage:
  every package `go list ./...` reports with non-test files must have at least one file in the
  walk. Asked of the toolchain rather than derived from the tree, because deriving it means writing
  the second walk this entry's previous bullet rules out.

Matching is **substring-within-a-literal**, not equality: `SessionArgvMarkers` builds
`"--session-id "` with the id appended, and `"--resume=<id>"` is the same flag again. Equality sees
neither.

---

## A number in a comment that nothing asserts is wrong by default

`airlock_test.go`'s SCOPE paragraph said *"the twelve claude-specific CLI flags in session.go's
buildArgs"*. It was **thirteen on the day it was written** — `ec2748e`'s own `buildArgs` spells
thirteen, checked with `git show`. The fork plan then inherited the error and prescribed
"fourteen", which would have been wrong in the same direction and by the same amount, a second
time.

Nothing went red at any point, because it is prose. The counts that *are* held —
`policedWordCount`, `allowlistPairCount`, `ask_test.go`'s per-class ask counts — have a test
behind them and are the model to copy. The rule for the ones that do not: **count from the
source, never increment the sentence.** If a number is worth stating it is worth a `grep -o` in
the commit that states it.

---

## Measurement obeys the same rule as tests

Applied after the controller reported two Criticals from a live run that were both artefacts of
its own detector. `pgrep -fl "claude --print"` never matched, because the binary resolves through
a wrapper that rewrites the argv — the agent was running the whole time. The A/B's control was
not isolated either: another agent's tests were spawning processes concurrently, and the filter
was one hard-coded name.

**A check whose negative result you have never seen turn positive is a check that cannot fail.**
Before trusting "it isn't there", make it be there on purpose and confirm you can see it. The
failure injection that settled this took four minutes and should have come first. And prefer a
detector with no pattern in it at all — listing processes by PPID cannot fail this way.

---

## 2026-08-12 — what the room costs at 30 agents, with a manager

Phase 2 Task 16. Every figure carries the one-minute load average it was taken at, because this
project has had twelve hours of timings taken under 24 phantom cores of orphaned busy-loops and
the only defence is writing the number down beside the figure. Machine: Apple M5 Max, 18 cores,
darwin 25.4.0, `go test -bench`, five rounds each unless stated.

**Verdict: the room is cheap to leave open, and the daemon underneath it is not.** The TUI at 30
agents with a manager idles at **0.80 % of one core**; the daemon spawns **86,400 `ps` processes a
day** at the same fleet size, and it does so *because* nothing is happening.

### The client, per event — and the number that was being quoted is the wrong one

`docs/live-testing.md` carried *"`Observe` at 34.2 ns"* as the room's per-event cost. Two things
are wrong with it and both matter.

It is the **chatter** arm of a four-arm benchmark, quoted as if it were the whole. An event that
moves an agent's record pays the copy-on-write over a 30-entry map, which is **1.87–2.35 µs** —
forty times the quoted figure. Chatter itself now measures 58.2–59.3 ns rather than 34.2 ns.

And `Observe` is not what an event costs the *room*. It returns the event; `Room.Append` then
renders it. `BenchmarkRoomFold` prices the pair, and it is the number to quote:

| one event, 30-agent fleet, 81-column room pane | ns/op | B/op | allocs | load |
|---|---|---|---|---|
| chatter — changes no record, draws nothing | 62.8–76.0 | 0 | 0 | 1.55–1.85 |
| tool call — moves the sidebar row, draws nothing | 1,866–2,315 | 7,672 | 35 | 1.55–1.85 |
| prose — moves the row *and* is drawn | 32,998–34,743 | 97,775 | 477 | 1.55–1.85 |

So a line of agent prose costs the room **33 µs and 98 KB**, against a `View` of 250–390 µs that
is paid once per *batch* of up to `takeLimit` (256) frames. The fold, not the draw, is the larger
half of a busy fleet's cost — which is the opposite of what the recorded figures suggested.

**What that pairing isolates**: the three arms differ only in what `fold` does with the event.
Chatter-to-tool-call is the price of the immutability; tool-call-to-prose is the price of the
room. **What it does not**: the frame (per batch, not per event), and anything below the socket.

**Every event in it differs from the one before.** `Observe` returns the receiver untouched when a
record did not move, so an arm repeating one identical tool call measures a map lookup and reports
the copy-on-write as free — 40 ns instead of 2 µs. The first draft did exactly that. The line
counter cannot see it, because a fold that returned early draws exactly as many lines as one that
did the work.

### The client, at idle — the measurement this project kept asking for

200×40, two panes, both sidebars, a 3,000-line room and a conversation open beside it. Agent count
is the **only** thing that varies between arms; the fixture fails if the whole fleet is not on
screen, because three arms drawing one frame is what "the fleet costs nothing" would look like if
it were false.

| idle, 10-second window | % of one core | load |
|---|---|---|
| 1 agent | 0.724–0.787 | 1.68–1.83 |
| 30 agents | 0.799–0.818 | 1.68–1.83 |
| 30 agents **and a manager** | 0.755–0.855 | 1.68–1.83 |
| 30 agents, room re-wrap made unconditional **on purpose** | **35.05–35.22** | 1.68–1.80 |

Thirty agents cost about **0.07 points** over one. The manager costs nothing measurable — its
range straddles the 30-agent range. And the last row is the check being made to fail: **44×**,
which is what the width fast path in `Room.View`/`SetSize` is holding back.

The Phase 1 baselines are not superseded by these, because they are a different shape:
`BenchmarkIdleCPU` sizes its terminal at **100 columns**, below `dmTakeoverColumns`, so it has
always measured *one* pane. Re-measured today: **0.481–0.520 %** empty and **0.627–0.658 %** with
3,000 events, against the recorded 0.452–0.499 %. So the room's four regions add roughly **0.15
points** over the one-pane DM at the same transcript length, and a fleet adds 0.07 on top.

**The blink is real and the worry attached to it was not.** `deferred.md` says *"`textarea.Blink`
re-renders forever while nothing happens and `View` is unmemoized"*. Counted directly: `View` runs
**10 times in 5 seconds** of idle — the blink, twice a second, exactly as described — and
`renderRoom` runs **zero** times. The blink is about 9 % of the idle figure; the rest is Bubble
Tea's own 60 Hz renderer repaint, which scales with what is on screen and not with the fleet.

**The first version of this benchmark measured an empty room, and the mutation is what found it.**
The fixture fed its transcript through `eventMsg`, which is `App.appendEvent` — a direct write into
whichever conversation is open, never `Fleet.Observe`. With a DM open, all 3,000 events landed in
the DM and the room held **nothing**. Making the room re-wrap on every frame then moved idle by
0.03 points instead of 44×, which is how the defect surfaced: *a mutation that fails to move the
number is a statement about the fixture before it is a statement about the code.* It now feeds real
`rpc.FrameEvent`s and asserts both panes are non-empty.

### The frame, and the two figures that moved

| | measured | recorded | load |
|---|---|---|---|
| `View`, DM takeover, 3,000 events | 253.8–257.1 µs | 253.8 µs | 1.56–3.56 |
| `ViewOnePane`, 200-column room | 388.5–388.9 µs | 379–404 µs | 1.56–3.56 |
| `ViewTwoPanes`, 99+100 | 302.7–304.7 µs | 299–317 µs | 1.56–3.56 |
| `ViewSecondPane/panes=1` | 121.4–125.1 µs | 122–123 µs | 1.56–3.56 |
| `ViewSecondPane/panes=2` | 307.1–310.5 µs | 302–307 µs | 1.56–3.56 |
| one re-wrap at 3,000 events | **199.6–202.5 ms** | 248 ms | 1.56–3.56 |
| a 40-column divider drag | **125.7–126.2 ms** | 93 ms | 1.56–3.56 |

The re-wrap got **cheaper** and the drag got **more expensive**, on the same machine in the same
run. A drag is one re-wrap plus forty motion messages, so the two cannot both be explained by
hardware: the re-wrap moving down 248→200 says this machine is faster than whichever one recorded
248, and the drag moving up 93→126 against that is a real regression of roughly **70 %** once the
machine is divided out. The re-wrap count is still exactly one per drag —
`BenchmarkDividerDragAcrossFortyColumns` fails otherwise.

**The candidates first written here were wrong, and the review decomposed it** (load 1.84–1.99):

| | measured |
|---|---|
| full drag (40 motions + settle) | 120.9–122.0 ms |
| settle alone, at endpoint column 139 | 118.8–119.2 ms |
| 40 motions alone, 3,000 events | 2.53–2.66 ms |
| 40 motions alone, **0 events** | 2.57–2.61 ms |

118.9 + 2.6 = 121.5, exactly. So **98 % of the figure is one re-wrap at the endpoint and 2 % is the
motions** — and the motions are transcript-*independent*, which means `mouse.go`'s "a motion that is
not a divider drag costs nothing" property is intact. The composer's target line and the pinned card
both live in `chromeHeight`, which runs **once per settle**; neither can move a 119 ms re-wrap. They
were named as candidates because they were what Phase 2 and 3 added, which is a plausible story
rather than a measurement.

What the number is actually a function of is the **endpoint column**: 59.5 ms at 100, 92.1 at 120,
119.0 at 139. `dividerColumnOf` derives that from `Layout.Regions()`, which Phase 2 changed — so
part of 93→126 may be endpoint drift rather than a slowdown at all, and comparing to 93 without
knowing where that drag ended is comparing two different measurements. **The place to look is
`Room.renderAll`/`roomBlock` across 3,000 blocks**, not the chrome.

Left as a lesson as much as a number: the first diagnosis named the two things that had recently
changed, which is how a plausible story gets recorded as a finding. The decomposition took one
benchmark run.

### The manager, which is a 31st session nothing had priced

| | measured | load |
|---|---|---|
| `roll_up`, 30 agents in one workspace | 29.5–30.7 µs | 2.43–2.90 |
| … and with the manager's own row on the report | 28.8–29.2 µs | 2.43–2.90 |
| `roll_up`, 30 agents in 30 workspaces | 35.4–36.4 µs | 2.43–2.90 |
| … and with the manager | 35.3–35.6 µs | 2.43–2.90 |
| `list_agents`, 30 agents | 20.4–20.7 µs | 2.43–2.90 |
| daemon `fleet()`, 30 agents | 5.26–5.36 µs | 2.19–3.03 |
| daemon `fleet()`, 31 agents | 5.40–5.46 µs | 2.19–3.03 |
| daemon `fleet()`, 30 agents **and a manager** | 5.38–5.46 µs | 2.19–3.03 |

**A manager plus 30 agents is not meaningfully different from 30.** `fleet()` cannot tell the
manager from an ordinary 31st row — 5.40–5.46 against 5.38–5.46 — which is
`internal/daemon/manager.go`'s "keyed on the name, applied in `launch`" design costing nothing at
report time. `roll_up` walks 31 rows and emits 30, because `liveSessions` excludes the manager, and
the filtered row is inside the noise.

And there is **no clock in `internal/mcp`** — `TestNothingInThisPackageKeepsTime` derives that from
the source — so a `wake mcp` process beside thirty agents costs 30 µs when the manager asks and
zero in between. The manager's own `claude` process is a 31st `claude` on the machine and that is
its real cost; nothing in this tree can measure it without spending money, and it belongs in
`docs/live-testing.md`.

### The park book, which is on the startup path

| | measured | load |
|---|---|---|
| ⌃Q: 30 sessions parked, one whole-book rewrite each | 3.86–3.91 ms | 2.19–3.03 |
| … one session parked into an empty book | 103.0–107.3 µs | 2.19–3.03 |
| a start reading 30 parked records back | 212.5 µs | 2.19–3.03 |
| … one record | 17.0 µs | 2.19–3.03 |

`parkBook.add` rewrites the whole file through a temp and a rename on **every** park, so ⌃Q at 30
agents is 30 rewrites — but the per-park cost only goes 103 µs → 130 µs average, because the
atomic rename dominates and the JSON does not. Four milliseconds, on a path that already waits for
processes to die. `restoreParked` was 212 µs before the accept loop (removed in `6ca7e6b`), which is what a `wake`
waited behind while `EnsureRunning` decided whether a daemon exists. Neither is worth changing.

**The fixture had to stop using hex names to measure the real path.** `w00`, not `a00`:
`normalizeName` refuses a name made only of hex digits, so a hex fixture sends `restoreParked` down
its *fallback* branch — claim a pool name — and prices something production does not do. The guard
said so in its own log on the first run.

### The daemon, which is where "cheap to leave open" is broken

`deferred.md` has carried this as arithmetic since Phase 1. It is now an observation:
**1.02 `ps` spawns per quiet agent per tick**, counted over eight ticks with a real daemon, real
agents and a counting `ps` on `PATH` (load 1.5–2.0). At the production `silenceLimit` of five
minutes `livenessInterval` clamps to 30 s, so 30 agents is **86,400 process spawns a day** — the
figure the note predicted, now measured rather than derived, and derived in the test from
`livenessIntervalFor(defaultSilenceLimit)` rather than restated.

The non-negotiable says *no process spawned on a timer that could be spawned on a suspicion*. The
suspicion `probeQuietAgents` is gated on is **quiet for longer than `silenceLimit`**, and that is
true of every agent in a fleet nobody is typing at. So the gate that makes a busy fleet free makes
an **idle** one maximal, which is precisely the state the rule is written about. Thirty sequential
`fork`+`exec`s every thirty seconds, all night, to learn that nothing changed.

Set against the TUI: 0.80 % of one core for the whole room, and one process spawn per second from
the daemon beside it. **The expensive half of Wake at idle is the half with no user interface.**

Not fixed here, and the reason is unchanged: one `ps` listing every pid at once, or probing only
agents something is owed from, are both cheaper and neither weakens the three-valued answer — but
that is a daemon change with its own review.

### What each detector was made to fail

Nothing above is trusted that has not been made to move:

- the probe count: `probeQuietAgents` made a no-op → 246 spawns became **0**, both arms failed;
- the idle figure: the room's width fast path removed → 0.80 % became **35.1 %**;
- the fixture behind it: the same removal moving idle by 0.03 points is what exposed a benchmark
  measuring an empty room;
- the park-book fixture: hex names, caught by `normalizeName`'s own log;
- every benchmark asserts its own output — a digest that truncated, a report that lost rows, a
  room that stopped drawing would each otherwise report as an improvement.

---

## Ruling: the airlock leak (deferred I1) — move what is portable, enumerate what is not

The rule says "one file is the entire cost of staying Codex-ready." Reality is three files across
three packages. Restating the rule to match reality would be the cheap answer and the wrong one,
because the leaks are not all the same kind:

| Leak | Where | Kind |
|---|---|---|
| `<local-command-stdout>` open/close | `ui/dm_blocks.go` | **pure wire format** — belongs behind the airlock, no argument |
| `old_string` / `new_string` | `ui/dm_blocks.go` | Claude's Edit-tool input keys |
| eight tool→argument mappings | `render/tool.go` | Claude's tool vocabulary |
| `compact_boundary`, `permission_denied` | `ui/dm_blocks.go` | `KindSystem`'s **designed** passthrough — `Event.Text` *is* the raw subtype |
| `allowed` | `ui/dm_blocks.go` | same, for `KindRateLimit` |

**Ruling: option (b), but only for the top three rows.** `protocol.go` grows `ToolCall.Display`
(the one argument worth showing, resolved from the map moved inside) and `ToolCall.Diff{Old,New}`,
and strips the local-stdout markers in the decoder. A port then rewrites one file, which is what
the rule claims.

**The bottom two rows stay, and the rule gets amended to say so.** Inventing an `EventKind` per
system subtype is the worse trade: the set is open — `hook_started`, `thinking_tokens`, `status`,
`compact_boundary`, `permission_denied`, and the 2.1.226 binary contains states no recording has
shown — and an unrecognized subtype must still arrive as *a system event*, not degrade to
`KindUnknown`. So `Event.Text` carrying a raw subtype is a deliberate passthrough with a reason,
and the honest rule enumerates it rather than pretending it away.

**Sequencing, and this is why the ruling is worth making now:** the subagent spike established
that `Event` must grow fields anyway — `parent_tool_use_id`, `subagent_type`, `task_description`,
and `agent_id` on a permission request. Those changes land in the same three files. Doing I1
alongside them is one review instead of two, and doing it *before* them would make the second
pass rewrite the first. **Implement after Task 10 merges**, bundled with subagent attribution.
Not before: `dm_blocks.go` is in Task 10's blast radius.

---

## Ruling: the working notes are tracked, and live in `docs/notes/`

Moved from a gitignored `notes/` on 2026-08-09, after being ignored cost real work twice in one
session:

- An implementer in a worktree wrote its deferred items into **its own copy** of the ignored
  file. They did not travel with the branch. It caught that and reproduced them in its report, so
  nothing was lost — but only because it thought to check.
- The same implementer could not read four review findings at all, because I had handed them over
  in a **message** rather than a file its worktree could reach.

The original justification was "a working scratchpad, not a commitment to anyone." That stopped
being true a while ago. `deferred.md` is what a fresh agent must read before touching anything;
`decisions.md` holds the named failure modes, which are worth more than most of the code;
`v1_goals.md` is the roadmap with the corpus findings behind each item.

`/notes/` stays ignored, for genuine scratch. Two rules that follow:

- **Hand a subagent findings as a file path**, never pasted into a prompt. A path is readable, is
  reviewable, and does not consume the controller's context on every later turn.
- **If a note has to survive a branch, it must be tracked.** An ignored file is per-worktree, and
  a worktree is the unit of work here.

---

## Finding: bubbletea v1.3.10 names no `ctrl+shift+<letter>`, so `⌃⇧A` cannot be bound

Task 6 (the right sidebar) shipped "jump to the next agent that needs you" as `Roster.Next` and
bound **no key to it**, and did not put one in the legend either. The reason is in the library:
`tea.Key.String()` in v1.3.10 produces no name of the form `ctrl+shift+a` for any letter. On a
terminal without the Kitty keyboard protocol the chord arrives as the single byte `0x01` —
indistinguishable from a plain `⌃A`, which is a different intent entirely.

So the choice was between a legend entry with no key behind it, a key that silently does the
wrong thing on most terminals, and neither. **Neither** is what the legend bijection already
requires: `TestEveryKeyTheLegendNamesIsBoundAndEveryBoundKeyIsNamed` fails on a glyph with no
binding *and* on a binding with no glyph, so adding one half was never available. This is the
same rule that deleted `⇧⇥` from the hint line — a missing feature is not trusted and a lying one
is.

Task 10 owns picking the actual key, since it owns `App.key` and can probe what the terminal
reports. The behaviour is already written and tested; only the trigger is open.

### Probed, and the finding is stronger than "not named": nothing arrives at all

Task 10 ran the probe rather than trusting the reasoning above, and the reasoning was
*understated*. A throwaway `tea.NewProgram` fed byte sequences through `tea.WithInput` and printed
the `tea.KeyMsg` each produced, against bubbletea v1.3.10:

| pressed | bytes | what bubbletea reported |
|---|---|---|
| `⇥` | `\t` | `tab` |
| `⇧⇥` | `\x1b[Z` | `shift+tab` |
| `⌃⇧A`, no protocol | `\x01` | `ctrl+a` — indistinguishable from a plain `⌃A` |
| `⌃⇧A`, Kitty CSI-u | `\x1b[97;6u` | **no message at all** |
| `⌃⇧A`, xterm modifyOtherKeys | `\x1b[27;6;65~` | **no message at all** |
| `↵` | `\r` | `enter` |
| `⌃↵`, Kitty CSI-u | `\x1b[13;5u` | **no message at all** |
| `⌃↵`, xterm modifyOtherKeys | `\x1b[27;5;13~` | **no message at all** |
| `⌃D` `⌃W` `⌃G` `⌃R` `⌃O` | `\x04 \x17 \x07 \x12 \x0f` | `ctrl+d` `ctrl+w` `ctrl+g` `ctrl+r` `ctrl+o` |
| `⌃F` | `\x06` | `ctrl+f` |
| `⌃Q` | `\x11` | `ctrl+q` — the **decoder** names it; whether a tty delivers it is `IXON`'s question, not this one |

So enabling the Kitty protocol would not rescue either chord: v1.3.10's decoder swallows both
encodings and produces nothing, which means a terminal that *does* speak them is a terminal where
the chord is silently eaten. **`⌃⇧A` and `⌃↵` are unbindable in this library, full stop** — not
merely unnamed, and not fixable by a terminal setting.

**Resolution: `⇥` carries the next-blocked jump**, and it is in the legend as `⇥ next blocked`.
It is named by every terminal from a single `\t`, needs no protocol, and nothing else in this
build binds it - bubbles' text area has no tab binding, so nothing is shadowed either. It jumps
to the next agent `Roster.Next` finds blocked and opens that agent's DM; with nothing blocked it
selects nobody and says so, which is `Roster.Next`'s own rule about a cursor that would otherwise
lie about the fleet.

### Superseded at Task 11: `⇥` is pane focus and `⇧⇥` is the next-blocked jump

The resolution above was made when there was one composer on screen. Task 11 put a second one
beside it, and with a conversation open the room's composer could then be reached only with a
mouse - which made `@all` mouse-only for as long as one was open, in a keyboard-first app.

`⇥` conventionally means *move the focus between panes*, so it took that, and the ruling
permitting it was recorded against Task 11 in `deferred.md` before Task 10 shipped. The jump moved
to **`⇧⇥`**, which the same probe already covered: `\x1b[Z` → `shift+tab`, from every terminal,
with no protocol involved. The text area binds neither tab key, so both are taken without
shadowing anything. `keyprobe_test.go` asserts both by byte, so a bubbletea upgrade that changes
either lands in CI.

One binding does two jobs the brief asked for separately, and that was the point of the shape:
`⇥` walks a **ring** of the room and every conversation that has been opened, so with one open it
is a two-pane toggle and with three it is the cycle key. The ring is fixed and ordered by when
each was opened - attention rank reorders between frames, and a ring that reorders under a
repeated press revisits one conversation and skips another.

**The takeover width needed a rule rather than a special case.** Below 120 columns the room is not
drawn, and focusing a pane that is not drawn puts every keystroke into a composer nobody can see.
The rule is: *⇥ focuses the next conversation, and a conversation you focus is one you can see* -
so at those widths focusing the room closes the DM, and at every wider width it is already there
and nothing else happens. `resizePanes` enforces the same invariant from the other direction,
because a window manager can cross the takeover with the room focused and no key pressed at all.

**Broadcast stayed `@all` and gained no chord**, which is `core.BroadcastName`'s own argument read
forwards: a chord that depends on a terminal is worse than a word that is typed. The composer now
draws `→ @all · 3 turns` above the legend, so the cost is visible before ↵ either way.

**The probe is now a test rather than a note telling somebody to re-run one.**
`internal/ui/keyprobe_test.go` drives `tea.NewProgram` over `tea.WithInput` with these byte
sequences and asserts both halves — the five keys the room binds are named, and the four chord
encodings produce nothing. It needs no terminal, so it runs in CI: a bubbletea upgrade that
changes key decoding fails there with this table in front of whoever did the upgrade. A note
telling the next person to re-run something is a note they will trust instead.

If `TestTheChordsSpecSixAsksForProduceNoKeyMessageAtAll` ever goes red, that is not a defect —
it is the day `⌃⇧A` became bindable, and the legend can say so.

---

## Failure mode: a merge whose two sides are identical still has to be resolved

Merging Task 6 into the Phase 2 trunk produced two collisions that were *deliberate* — `maxBadge`
and `unreadBadge`, carried byte-identically on both sidebar branches because each branch had to
compile alone and neither could import the other's unwritten file. Task 7's report predicted it
in writing and said whichever merged second deletes one copy.

Two ways that still went wrong, and both are worth recognising:

- **A regex that deletes "the duplicate" deletes more than the duplicate.** Removing `maxBadge`
  from `roster.go` by pattern took the `Roster` type's opening with it and left `fmt` unused. The
  fix is to delete by exact declaration and let the compiler say what is left over — the build
  error after each removal is the check, not the regex's own confidence.
- **A conflict whose sides are identical is silently easy to commit unresolved.** `CLAUDE.md`
  reached a pushed commit carrying `<<<<<<< HEAD` / `=======` / `>>>>>>>` around **two identical
  copies of the same table row** — nothing about the content signalled a problem, and no test
  read the file. `internal/core/conflict_test.go` now walks the tracked tree for those markers,
  because four more merges of this shape are coming.

---

## Failure mode: a non-vacuity guard that waits for something the test asserts will not happen

`stayedIn` asserts two things about a window — every state the daemon reported was the one named,
*and* that it reported the session at all, because an empty window would otherwise pass by having
observed nothing. The second half is the guard, and it was satisfied by luck.

The daemon pushes a status only when a state has **moved** (`server.statesChanged`). Both callers
of `stayedIn` are asserting that a state **does not move** — a quiet agent stays idle,
a broken `ps` does not turn it silent. So the only thing that could ever put a frame in their
window was an announcement left over from their own setup, and whether it landed inside the window
or before it was decided by whether the agent's output beat the fan-out to the client. Two
unrelated timings. On a loaded CI runner the announcement came first and the window was empty:
`TestABrokenPsDoesNotTurnAQuietAgentIntoAKill` failed two of its three subtests on 2026-08-10
while twelve other runs of the same commit passed.

Three things worth recognising:

- **The failure was in the guard, not in what it guards.** An empty window is a `Fatal` about the
  harness, so on every run where the window happened to be empty the mutation these tests exist to
  catch — a living agent flipped to silent — was never held at all. The luck was load-bearing in
  both directions: sometimes it failed the build, and the rest of the time it quietly did nothing.
- **A window has to carry its own evidence.** `watchStates` now asks for status through the whole
  window rather than waiting to be told. Its question was always "what did the daemon say about
  this session over this interval", and it counted replies and pushes alike — so asking makes the
  evidence guaranteed rather than incidental, and changes nothing about what the assertion means.
  "The daemon speaks unasked" is a separate property with its own helper (`awaitState`).
- **Asking has an invariant attached.** `await`'s doc rests on replies being one to one with
  questions; a window that ended with a question outstanding would leave its reply for some later
  helper to match, answering a newer question with an older snapshot. So the window does not close
  until every question it asked has been answered.

`TestAWatchedWindowIsEvidenceWhenTheDaemonHasNothingToAnnounce` makes the precondition deliberate —
it drains the socket quiet before opening the window — so the race reproduces on demand instead of
on a loaded machine. Mutation-verified: with the asking removed it fails every run, with the
message CI printed.

---

## Failure mode: `kill $PIDS` does nothing in zsh, and the silence is the whole problem

Twenty-four busy-loop shells were found spinning at ~75% CPU each, **twelve hours** after the
command that started them had finished, holding this machine at load average 55. They flaked a
`make test` run that passed on retry — which is how they were noticed at all.

They came from a load-generating test harness shaped like this:

```sh
for i in $(seq 1 $((N + 6))); do (while :; do :; done) & done
LOADPIDS=$(jobs -p)
...
kill $LOADPIDS 2>/dev/null     # <- does nothing
```

**The root cause is zsh, not the harness's logic.** zsh does not word-split an unquoted parameter
the way bash does, so `$LOADPIDS` arrives at `kill` as **one argument** containing embedded
newlines. `kill` reports `illegal pid: 44916\n44917\n…` — and `2>/dev/null` throws that away, so
the harness prints "load killed" and exits cleanly having killed nothing.

This is the **second** occurrence in this project; the first left 22 of them at load average 82.
The lesson recorded then was "use an argv marker and `pkill -f`", and it was not enough, because it
named a remedy without naming the mechanism — so the next author wrote `kill $LOADPIDS` again and
had no reason to doubt it. **I then hit the identical bug while cleaning these up**, with `for p in
$PIDS; do kill -9 "$p"; done`, which failed the same way for the same reason.

What actually works:

```sh
ps ax -o pid,command | grep 'MARKER' | grep -v grep | awk '{print $1}' | xargs -n1 kill -9
```

Three rules, in order of how much they buy:

- **Never discard the stderr of a cleanup command.** `2>/dev/null` on a `kill` converts "I killed
  nothing" into "I killed everything", and there is no later signal — a background process that
  should have died is invisible until something else it degrades gets blamed.
- **Split explicitly**: pipe to `xargs`, or use `${(f)VAR}` in zsh. Do not rely on word-splitting
  in a shell whose word-splitting you have not checked.
- **Verify the cleanup, in the same command that performs it.** Count the survivors afterwards. A
  cleanup nobody counts is a cleanup nobody has seen work — the same rule as "a check whose
  negative result you have never seen turn positive is a check that cannot fail."

And the reason this matters beyond hygiene: `internal/daemon` has a documented history of
**load-dependent test failures**, and this project has twice diagnosed a "flaky" test that was
really a real bug. A machine carrying 24 orphaned spinners is a machine where that diagnosis is
guesswork. **Check `uptime` before believing a flake.**

## Ruling: undo for a speech act to a model is a category error, and the only place one can exist is before the write

Named 2026-08-12 while re-scoping §17's *"undo for destructive actions"* against the build.

**The item was written before park existed.** Traced against the tree, three of its five actions had
already been answered: `⌃C` and `⌃Q` are reversible (`/resume`, the park book), and `wake stop` is
irreversible **on purpose** — spec §2 makes it the one ending there is no way back from, and the
quit verb clearing the park book is that decision defended from the other side. What was left was
the interrupt and the deny.

**And for those two, "undo" names something that cannot exist.** Both are speech acts: an interrupt
is *stop*, a deny is *no*. Once the bytes are on the agent's stdin the model's context holds the
fact, and this project's own recordings say the wire has no retraction — a well-formed allow after
an ask is gone produces no frame, no error and no tool run; whether a denied ask is ever re-put is
unrecorded; an interrupted turn is billed. Anything after the write is a **new turn**, and a new
turn is not an undo however it is labelled.

> **So the only side of the socket on which an undo can exist is the one before the frame is
> written, and the way to create a moment there is to make the destructive keystroke take two
> steps.** The confirmation is not a substitute for the undo. It *is* the undo, moved to the only
> place it fits.

**That reframing is what makes the second keystroke payable.** This project has already ruled
against bounding by asking — *"bounding by asking degrades to reflex approval at thirty cards a
day"* — and that ruling stands for a confirmation whose purpose is to make you think twice. It does
not reach a confirmation whose purpose is that **the accident is no longer expressible**: the
question is not "are you sure" but "was that keystroke a decision or a character", and a repeated
letter answers it without asking anything.

**A grace window on a clock is the shape to reject.** It was the obvious reading of "undo", and it
is wrong three ways: it delays the action the operator asked for (fatal for `⎋`, where *"stop what
you are doing"* is the most urgent thing in the app), it costs a timer per keystroke, and it makes
the surface lie for the length of it. A window bounded by the *next keystroke* has none of those
and is strictly more responsive to the operator's actual attention.

**The generalisation, for the next verb somebody wants to make undoable:** ask what the far side has
already been *told*. If the answer is "nothing yet", an undo is a state change and is cheap. If the
answer is "everything", the only honest options are a guard before the write and a plainly recorded
"this cannot be undone, and here is why". Shipping something called undo that does not undo is
worse than either.

### The instance underneath it: a gate whose own comment claimed the property it half-had

`internal/ui/cardkeys.go` read a card's `a`/`d` keys *"only when the composer is empty"*, and its
header said that closed the failure of granting a tool call while somebody writes the word
"analyse". **It closes the second character of a draft onward and leaves the first** — which is the
whole exposure, because the first character of every draft is typed into an empty composer, and `a`
and `d` begin a great deal of what is typed at a room full of agents. `CLAUDE.md` repeated the
claim.

This is not the sampling family the ladder above is about. Every rung there asks whether a *test*
can see a defect; this is a **guard that is genuinely total over the wrong domain** — total over
"is there a draft", where the domain that matters is "could this keystroke become one". Nothing
about the test would have found it. What found it was reading the guard's own sentence and asking
which inputs it actually excludes.

**The tell is a gate justified by a scenario rather than by a domain.** *"…while somebody writes the
word analyse"* names an input, and an input is not a set. The correction is to state the set the
gate is supposed to exclude and check the boundary of it — here, the empty composer is *inside* the
set of drafts rather than outside it, which is visible the moment the set is written down.

### And the confirmation's own key is a decision, not a detail — the accident's recovery may not be it

Named 2026-08-12 by the review of the entry above, on the mechanism that entry describes. The
ruling — *"the only place an undo can exist is before the write"* — survives. **The first
implementation of it did not**, and the way it failed is worth more than the ruling.

A card settle was armed by `a`/`d` and confirmed by the **same rune**, with the arming press
consuming the character. The defence written into the code was:

> no draft produces the same letter twice in a row at position one

That sentence is true and it is about the wrong thing. **It is a claim about the draft the operator
*intended*.** It says nothing about the keystrokes the mechanism's own feedback loss produces — and
the universal human recovery from *"the character I typed did not appear"* is to type it again,
which was the confirm. `a`,`a` wrote the allow. Worse, it needed no confusion at all: **`add` is
three card keys in a row**, so typing `add the tests` at a room with a card up denied it.

> **A guard against an accident may not be completed by the accident's own recovery.** Ask what the
> operator does *next* after the guard fires, not what they were trying to do before it.

The correction is one key: `↵`, which no draft produces at an empty composer, and an arm only exists
while the composer is empty so `submit` has nothing to send there. It costs the same one keystroke
and removes the whole class.

**The second half is the same failure moved to the screen.** The arm's only account of itself was
the card's key line, and `roomPane` draws no card below the room's floor and clips what it does draw
— **key line first, because it is the last row**. At pane height ≤ 8 neither press drew anything, so
the two-press settle degraded to a two-press *accident* exactly where the operator had least
information. **A confirmation the operator cannot see is not a confirmation**, and the rule that
follows is general: *if the surface that carries an affordance is not drawn, the affordance is not
live*. `App.cardFullyDrawn` asks that with the same call `roomPane` makes, rather than by arithmetic
that could drift from it.

**And the third is what the screen said.** `decisions.md` was emphatic that the confirmation *is*
the undo; the card drew `press [d]eny again · any other key cancels`, which is an are-you-sure word
for word and says nothing about the fact the whole ruling rests on. The brief's fourth candidate
shape was *record plainly that it cannot be undone* — and it was recorded in a developer document,
which is not a surface an operator reads. **A ruling that only exists where developers read it has
not been delivered.**

### Failure mode: a guard written for a mechanism outlives the mechanism, vacuously

Found in the same round, on this branch's own tests. When the confirm moved from the arming rune to
`↵`, **three guards written against the same-rune mechanism kept passing and stopped asserting
anything**: each pressed the card key twice and required that nothing was sent, which the new
mechanism satisfies by simply arming twice. They were green, they were about the right property, and
they had no power. Only the mutation battery found them — the mutants they were written to kill
survived.

The tell is that the *mechanism* changed and the test's **keystrokes** did not. A test that drives a
mechanism through its keys has a dependency on those keys that no compiler checks, and a change of
key is exactly the kind of change that leaves it compiling.

**A fourth in the same round is the neighbouring shape**: a check that the card advertises its
confirm searched the *whole rendered frame* for `↵` — which the composer's legend draws
unconditionally, so it was satisfied by a surface it was not about and would have passed with the
card drawing nothing at all. **Scope a rendering assertion to the thing that renders it**, and where
a glyph is shared, assert on the line rather than on the frame.

**Practically: after any change to how a mechanism is driven, re-run the mutation battery rather
than the suite.** A green suite is evidence the tests still compile and still pass; it is not
evidence they still bite.

---

## Finding: macOS never delivers a `⌃⇧`+arrow, so the grid's first keys were unpressable

`⌃⇧→` and `⌃⇧↓` shipped as the grid's placement keys in PR #10 and could not be pressed on the
machine Wake is developed on. They are named by bubbletea, sent by every terminal, and taken by the
window server before a terminal is handed anything: macOS spends all four ctrl+shift+arrows on
window management, and the visible effect of pressing one is the desktop sliding sideways.

The bindings, from `com.apple.symbolichotkeys` — read off the running machine rather than recalled:

| Hotkey | Chord | Action |
|---|---|---|
| 79 / 80 | `⌃←` / `⌃⇧←` | Move left a space |
| 81 / 82 | `⌃→` / `⌃⇧→` | Move right a space |
| 32 / 34 | `⌃↑` / `⌃⇧↑` | Mission Control |
| 33 / 35 | `⌃↓` / `⌃⇧↓` | Application windows |

The shift variant is a second id for the same action, which is why adding `⇧` to a chord macOS owns
does not escape it. 79–82 are `enabled = 1` in the owner's own plist; 32–35 are absent from it and
so at the factory default, which is on.

**Why nothing caught it.** Every guard this tree has was green:

- `keyprobe_test.go` proved bubbletea names `\x1b[1;6C` as `ctrl+shift+right` — true, and about the
  decoder rather than the keyboard;
- `gridscreen_unix_test.go` drove the real binary through a pty with those exact bytes — true, and
  a pty is not a keyboard;
- the legend bijection proved every glyph had a binding and every binding a glyph — true, and it
  cannot see whether the byte is ever sent.

**The gap is one layer above every test in this repository**: a key can be named, decoded, handled
and rendered and still never be pressed, because the window server ate it. `docs/live-testing.md`
exists for exactly this class and the grid's keys were never added to it — one row, and the cost of
its absence was a merged feature that did nothing.

**Rulings.**

1. **A key Wake binds is a single byte or a chord no window manager claims.** `⌃Y` (`0x19`) and
   `⌃B` (`0x02`) replace the arrows. `TestNoKeyIsACtrlArrow` holds the class rather than
   the instance, so re-binding any ctrl+shift+arrow is a build failure with this note's reason in
   its message.
2. **Adding a key means adding its row to `docs/live-testing.md` in the same commit.** That file is
   the only instrument this project has for the layer above the pty.
3. **`⌃⇧`+arrow is not a way around bubbletea's silence on `ctrl+shift+<letter>`.** The library
   names `KeyCtrlShift{Up,Down,Left,Right,Home,End}` and that set reads as an escape hatch from the
   finding above it. On macOS four of the six are spoken for, and `Home`/`End` are `fn`+arrow on
   every Apple keyboard.
4. **The free-key set is now spent.** `⌃O`, `⌃X` and `⌃Y` were the keys neither bubbletea nor
   bubbles claimed; they are detach, next-blocked and open-right. Every key from here shadows
   something in the composer, and the trade has to be named where it is made.

---

## Finding: `⇧` is the only arrow family free at every layer, measured rather than assumed

Moving the keys between panes was asked for as `⌘`+arrow. It cannot work, and the audit that
established this is worth keeping because it also rules out the two obvious second choices.

**What bubbletea v1.3.10 names**, driven through `keyprobe_test.go`'s harness rather than read off
the table:

| CSI param | Modifier | Reported |
|---|---|---|
| 2 | shift | `shift+up/down/right/left` |
| 3 | alt | `alt+…` |
| 5 | ctrl | `ctrl+…` |
| 6 | ctrl+shift | `ctrl+shift+…` |
| **9** | **cmd/super** | **nothing** |
| 10, 13 | cmd+shift, ctrl+cmd | nothing |

The library's arrow table stops at param 8. The CSI modifier encoding is `1 + shift(1) + alt(2) +
ctrl(4) + super(8)`, so every combination involving `⌘` is param 9 or higher and matches no entry.
**And that is the smaller of the two walls**: no macOS terminal transmits `⌘` to a tty at all — it
belongs to the terminal's own menu shortcuts — so the sequence probed above is one nothing sends.

**Why not `⌃`+arrow**, which *is* named and *is* sent: macOS binds `⌃←/→` to "move a space" and
`⌃↑/↓` to Mission Control and Application Windows by default. That is the `⌃⇧`+arrow trap one
modifier shallower, and it would have passed every guard in the tree exactly as `⌃⇧→` did. So
`TestNoGridKeyIsACtrlShiftArrow` became `TestNoKeyIsACtrlArrow` and refuses the whole `KeyCtrl…`
+arrow class — `KeyCtrlShift…` carries the `KeyCtrl` prefix, so one check holds both.

**Why not `⌥`+arrow**: `bubbles`' text area binds `alt+left`/`alt+right` to word-backward and
word-forward (`textarea.go` `DefaultKeyMap`), and Terminal.app's default profile sends `^[b`/`^[f`
for them rather than a CSI. `⌥↑/↓` are free, but half a directional family is not one.

**Which leaves `⇧`+arrow**: named by the library, bound by neither `App.key` nor the text area, and
claimed by no macOS system shortcut. The ctrl-letter audit run beside it found exactly one letter
free of *everything* — `⌃L` — and one key cannot carry a four-way move.

**The one thing still unmeasured** is whether a given terminal sends `CSI 1;2C` at all; Terminal.app
may send a bare arrow. That failure is benign rather than silent-and-wrong — the key acts as a plain
arrow — but it is a `docs/live-testing.md` row, per ruling 2 of the entry above.

**And a test-shaped finding that came out of it.** The pty test for this passed with both bindings
deleted. Two side-by-side panes occupy the same *rows*, so `screen.rowOf` finds a draft at the same
row whichever composer took it; only the column separates them. `colOf` is the fix, and it has a
trap of its own — `s.lines()` is one rune per cell but `strings.Index` returns a **byte** offset,
and a frame drawn in three-byte box characters reported column 451 on a 200-column screen. A
green pty test is not evidence until it has been watched to fail.

---

## Ruling: a room message is echoed into held conversations only, never into ones nobody opened

A message routed from the room is written into each addressed agent's conversation as well as into
the room, carrying the `@name` as typed. The obvious extension - build the conversation for every
target so the copy is there whenever you first open it - is refused, and the reason is the
single-source rule rather than cost.

**Claude's on-disk transcript already holds that turn.** `DecodeTranscriptLine` drops sidechain
lines and anything that is not `assistant` or `user`, which means it keeps the user's own turns;
`history.go` folds them under whatever the pane holds when it opens; and neither pane
de-duplicates. So a conversation first opened *after* a room message would draw that one turn
twice - once as Wake echoed it (`@noah do this`) and once as the agent received it (`do this`) -
with the two spellings making it read as two messages rather than an obvious duplicate.

So `echoToRouted` writes only into conversations `App.dms` already holds. **That is the same rule
`App.observe` uses for the agent's own events**, which is what makes the two halves symmetric
rather than merely both-bounded: a reply to a message you sent from the room does not reach an
unopened pane either. Both halves come from the transcript when it opens. What is lost is
cosmetic and bounded to a single line: the turn that was routed while the pane was closed comes
back unlabelled.

Three consequences worth naming:

1. **`FromRoom` is presentation only**, for the reason `Echoed` is: no frame carries it, nothing on
   the wire could, and a wrong value mislabels a turn rather than hiding one. Nothing may key
   suppression or de-duplication on it.
2. **The fan-out is one map copy.** `withDM` copies `App.dms` per call, so `@all` at thirty agents
   would have been thirty copies of it for one keystroke.
3. **`historyArrived`'s drop gets marginally more likely.** Sending to the room in the window
   between a pane opening and its history landing moves the pane's event count, which is exactly
   what that guard watches for. It already self-corrects - the ask is forgotten, so the next open
   asks again - and this adds a way in rather than a new failure.

---

## Finding: three separate reasons a growing composer does not grow

The box shipped one row high, and the operator hit it the moment a draft needed
two: *"the chat bar does not expand and I can no longer see what I am typing."*
Making it grow was one line. Making it *work* was three findings, each of which
looked like the fix had failed.

**1. Typed runes never reach `repositionView`.** `Composer.Update` intercepts
`tea.KeyRunes` and calls `textarea.InsertString` directly - it must, because a
run of typed characters arrives as one `KeyMsg` whose `String()` is the
characters, so bubbles matched its keymap against them and typing the word
*delete* deleted. But bubbles keeps the cursor on screen in `repositionView`,
which runs only at the end of `Update`. So while somebody types, nothing
repositions: the box scrolled nowhere and the draft stayed pinned to its first
row. Driving one no-op message through `Update` runs it - the type switch
matches nothing and the reposition is unconditional after it.

**2. That reposition is a no-op until something has rendered.**
`viewport.ScrollDown` returns immediately while `len(m.lines) == 0`, and the
lines are set only by `SetContent`, which runs only inside `View`. So a
reposition with no render since the last keystroke silently does nothing - and
it *looked* like it worked, because any test or frame that rendered in between
made it work. This is why the first version passed when a probe printed the box
each iteration and failed when it printed it once at the end. The reposition
renders first for that reason.

**3. It repositions against the height the box had before it grew.** An update
that adds a row scrolls down to keep the cursor inside the *old*, smaller box,
and `repositionView` never scrolls back up when the box grows - it only acts
when the cursor is outside the window. A newline therefore left the draft
showing from its second line permanently. The fix is order: the box is set to
its bound *before* `textarea.Update` runs and fitted back down after, so there
is nothing to scroll until the draft genuinely exceeds the bound.

**And measuring the draft needs a text area of its own.** `textarea.Model` holds
its viewport behind a pointer, so every copy of a `Composer` shares one - and
that viewport is scrolled. Measuring the wrapped height through it returns the
height of the *window*, which reported **1** for a three-line draft; resetting it
to measure would undo the cursor-follow above. A fresh text area shares nothing
and starts unscrolled, because `SetValue` does not run `Update`. Re-wrapping the
draft by hand was refused: bubbles' `wrap` has its own rules for spaces and
double-width runes, and a second copy of them is the parallel implementation
this project forbids - one that drifts silently, because both still produce *a*
number.

**The bound belongs to the pane, not the composer.** `composerRowsIn` is what is
left after `minTranscriptHeight` and the chrome the draft does not own - the
box's edges, the hint line, the room's target line, and in a conversation the
heartbeat and status rows. A composer that capped itself at ten rows would make
the frame taller than the terminal in a pane shorter than that, and a frame one
row too tall scrolls the alt screen away on every draw.

## Ruling: the manager switch is a command, because every remaining ctrl byte is worse than no key

**2026-08-15**, when the room started seating a manager by default and needed a
way to turn one off. The obvious shape is a key — it is what was asked for — and
the honest answer is that this build has no key left to give it.

**`⌃M` is the mnemonic and it is the Enter byte.** Same class as the `⇧↵` the
grid was asked for and never got: not "already bound", but *unpressable*, because
nothing between the keyboard and Wake can tell it from `↵`. `⌃I` is Tab and `⌃J`
is the composer's newline, both for the same reason one door over.

**`⌃S` was the candidate and it is the one to write down.** It is free in
bubbles' textarea keymap and in `App.key`, and its tty argument looked
pre-paid: `IXON` governs XON/XOFF, `⌃Q` already ships on bubbletea's `MakeRaw`
clearing that flag, and `⌃S` is the other half of the same pair. **That pairing
is what kills it rather than what saves it.** `⌃S` is XOFF — *freeze output* —
and anything between the keyboard and Wake that still does flow control (tmux,
ssh, a terminal option) eats it before raw mode is reached. The screen stops
updating, Wake looks hung, and the reflex for a frozen terminal is `⌃Q` — which
in this build **parks the fleet and quits**. A key whose failure mode routes the
operator's reflex into the one key that closes the workspace is not a key to
ship, and `go test` has no tty to catch it: `⌃Q`'s own tmux/ssh exposure has sat
in `docs/live-testing.md` for exactly this reason.

The softer half is worth keeping too, because it is what raised the question:
people press `⌃S` to save in a text box even where it does nothing, and the
composer is a text box. (It is *not* the collision it looks like — on macOS,
save is `⌘S`, which never reaches a TUI as a byte at all.)

**And the default is what makes a command the better answer rather than the
consolation.** With a manager seated on every room open, this is the rarest verb
in the build — most operators will never type it. `legendEntries` is a bijection
with `App.key`, so a chord *must* take a legend slot, and a slot added last is
the entry an 80-column pane loses first: a key advertised to nobody, for an
action nobody needs. `/manager` costs no slot, is discoverable by typing `/`, and
joins the closed Wake-addressed set (`/resume`, `/new`, `/name`, `/task`, `/mcp`)
that every other rare, target-independent verb here already lives in.

`⌃L` remains the one genuinely free chord — no signal, no flow control, and its
only convention ("redraw") is one Bubble Tea owns and Wake never implemented. It
is written down here rather than spent, for whoever needs a key next.

## Ruling: a stop does not inherit park's blocked refusal, because the denial it fears cannot outlive it

**2026-08-15**, adding `/manager-stop` beside the switch. `parkTarget` refuses a
blocked agent and `/manager` inherits that refusal, so the obvious move is for
the ending to inherit it too. It does not, and the reason is that the argument
does not survive the change of verb.

**What park is afraid of is a belief, not a closed pipe.** Parking closes stdin;
an outstanding permission ask that dies that way is recorded as a **denial the
operator never made**; and the whole weight of that — the reason `⌃C` refuses and
names `esc` instead — is that the false "no" *comes back with the session*. It is
in the transcript the wake resumes, and every later turn is built on a decision
nobody made.

**A stop has no wake.** The session ends, the name goes back to the pool, and
nothing resumes that transcript: `Fleet.manager` reads ended as absent, so the
next `/manager` spawns a fresh session rather than addressing the old one. The
false denial has no future to corrupt.

**And inheriting the refusal costs something real.** A blocked manager is exactly
the one an operator is most likely to want gone — it is stopped dead, holding the
one name the daemon reserves, and the room's default addressee. A `/manager-stop`
that refused it would leave the operator with the one session they cannot get rid
of and a command that names `esc` at them, while `esc` withdraws the ask and puts
the manager back to work — the opposite of what they typed. `esc` is still there
for anybody who wants that; it is no longer the only door.

`TestSlashManagerStopEndsABlockedManagerRatherThanRefusing` holds the ruling, and
`managerStopStates` carries the per-state verdict with `rpc.StateBlocked`'s cell
naming this argument, so a later reader cannot fold the two verbs back together
without deleting a sentence that says why they are apart.

---

## 2026-08-15 — Ruling: a streamed answer is a preview, and glamour never sees one

Phase 4. `--include-partial-messages` was in CLAUDE.md's CLI-surface table and in nothing else;
`internal/core/argv.go` now emits it. The decoding was never the hard part. **The cost was, and it
came close to defeating the feature.**

Machine: Apple M5 Max, 18 cores, darwin 25.4.0, `go test -bench -benchtime 10x -count 5`, load
average 4.54–5.05 throughout — written down beside the figures for the reason the Task 16
measurement writes its own down. Every number below is from **one** run, so the arms are comparable
to each other; the absolute figures move by about 15% with the machine's load and the ratios do not.

### What the flag actually costs, before any design

One `content_block_delta` carries one output token, so the flag multiplies a session's frame rate
by its token rate. Both inputs are **derived from `testdata/stream/` rather than assumed**, over the
47 recorded turns of 50 output tokens or more: median **43.5 tokens/s**, p90 76, max 93.9. At the
top of CLAUDE.md's 15–30 range that is **~1,300 extra frames a second** for the fleet, and ~2,800 at
the recorded maximum.

The obvious implementation is to re-render the block that is growing. It is a non-starter, and the
reason is structural rather than a constant factor: `internal/render` renders behind **one
process-global mutex shared by every session in the process**, so glamour time does not parallelise
across agents — it serializes, and the sum is what every other pane's draw waits behind. Streaming
a block through it costs the *integral*, not one render.

| one whole block, at the 79-column conversation pane the idle figures use | preview (shipped) | glamour per token (rejected) | ratio |
|---|---|---|---|
| 64 tokens (≈ the recorded mean block) | 0.246–0.284 ms | 1.85–1.96 ms | 7.3× |
| 256 tokens | 1.02–1.15 ms | 20.9–21.3 ms | 19× |
| 1,024 tokens | 4.51–4.74 ms | 301–305 ms | **65×** |

**Read the shape, not just the ratio.** Four times the tokens costs the preview 4.2× and then 4.2× —
linear, which is the whole claim. It costs the rejected arm 11.2× and then 14.4×. The corpus's
longest recorded turn is 13,499 characters, ~3,375 tokens; extrapolating that curve puts one such
answer at **~3 seconds of serialized glamour** to show what one render shows in well under a
millisecond at the end.

And per fleet-second, through the real `Update` and the real `View`, in the batches `inbox.go` hands
over — thirty agents at the corpus median:

| one second of a 30-agent fleet streaming | ns/op | share of one core |
|---|---|---|
| preview, one conversation open | 7.38–8.33 ms | **0.74–0.83 %** |
| preview, thirty conversations open | 10.26–10.56 ms | 1.0 % |
| glamour per token | 61.6–63.0 ms | 6.2 % |

The second figure is a **floor and not a worst case**: each block is seeded at the recorded *mean*
length and reset every iteration, so it prices a second in the middle of an average answer. A second
in the middle of a long one is the 1,024-token row above, thirty times over.

### The four candidates, and why three of them die to the same sentence

- **Re-render per token.** The table. Dead.
- **Re-render only the last block.** The last block *is* the one growing, so this is the same
  measurement with the word "only" in front of it. Dead.
- **Coalesce on a tick.** `beat.go` is the precedent and it is the wrong precedent: the heartbeat's
  ticker is affordable because its per-tick work is *constant*, and this one's grows with the
  answer. At 4 Hz across thirty agents it is still 120 renders a second of a block that keeps
  getting longer — it lowers the rate and not the growth. It is also a poll where a wait will do,
  which the first non-negotiable forbids, and the deltas themselves are the wait.
- **Plain text until the block completes.** Shipped.
- **Render each finished block once, as it completes** *(added 2026-10-07, the second amendment below)*.
  Not on the original list because the original list priced the *growing* block. A block that has
  ended does not grow, so it costs one render of 43–70 µs rather than an integral, and only the open
  block stays plain text.

### Why the fourth one is not a compromise

The point that decides it: **Wake already receives the completed block.** Under the flag, partials
arrive *in addition to* the ordinary `assistant` frame, not instead of it. So the transcript needs
nothing from this feature — it is byte-identical to what this build drew before, and the finished
block still goes through glamour exactly once, as it always did. What the preview adds is a *view*
of a block that has not landed yet, and a view that is replaced within the turn has no business
being a record.

That is what licenses every property in `internal/ui/partial.go`:

- **It never enters `DM.events` or the transcript**, so it cannot make `Append` superlinear, cannot
  invalidate the memoized lines, and gives a width change nothing extra to re-wrap. The transcript
  is *rendered lines* precisely because re-rendering is expensive (11.3 ms of an 11.5 ms `Append` at
  4,000 events); a per-token writer into it would have been that defect returning through a new door.
- **It is bounded to the pane (`DM.previewCap`),** *(replaced 2026-11-08 by the third amendment below:
  it keeps the whole message and scrolls with the transcript)* and the retained text with it — the tail, because
  the newest tokens are the ones being read. Its size is the pane's room for a reader
  following the newest line, and `minPreviewRows` (3) for one scrolled back over a full transcript
  (*amended 2026-10-07, below*; it was three rows over any full transcript, growing only into unused
  rows — `fix/streaming-preview-fills-pane`, 2026-09-10). It is the *pane* that bounds it, never the
  block, so the per-token work stays *flat* instead of growing with the answer — the property the
  linear column above is measuring. Re-measured in `SetSize`, `Append`, `ScrollUp` and `DM.followed`,
  never per token.
- **It is cleared by the block that supersedes it, or by the turn ending.** The second is not
  belt-and-braces: an interrupted turn produces no completed block at all, so nothing else would
  ever clear it and half a sentence would sit under the transcript until the agent next spoke.
- **It is only accumulated for a pane on screen** (`App.wants`), and this one was found by measuring
  rather than by design — see below.

### The fourth property was a defect the first measurement could not see

The fleet-second arm was written with **one** conversation open, which is the ordinary shape and is
not the worst one. `App.dms` holds every conversation ever *opened* rather than the ones on screen —
`hideDM` keeps the transcript so that closing a pane is reversible — and `withDM` copies the whole
`map[string]DM` on every write, of a value type carrying a transcript, an event log and a composer.
So an operator who had looked at all thirty agents paid **thirty large struct copies per token**:

| one fleet-second, before `App.wants` existed | ns/op | allocated |
|---|---|---|
| one conversation open | 12.7–12.9 ms | 2 MB |
| thirty conversations open | 106–123 ms | **530 MB** |

That is ~11 % of a core and a GC firehose, for panes nobody can see — the per-agent cost multiplied
by thirty that the first non-negotiable is about, arriving through a map rather than through a
ticker. With the gate, thirty open conversations cost **10.3–10.6 ms and 19 MB**, which is what one
costs, because the grid draws the same two panes either way.

**The gate is on the accumulate and never on the clear**, and that asymmetry is what keeps a stale
preview impossible: a conversation drawn while its agent was writing, then closed, then reopened,
would otherwise come back showing a half-sentence from a block that finished long ago.
`TestClosingAPaneMidBlockLeavesNothingToComeBackTo` holds it, and gating the clear as well is a
narrowing mutant it kills by name.

Worth stating as a lesson rather than a fix, because the shape recurs: **the first benchmark measured
the configuration the feature was written in.** One conversation open is what a developer has open
while building this; thirty is what the product claims. The arm that found it differs from the
original in one parameter and that parameter is not the feature's own.

**Two things get no preview, and it is one reason between them: a preview is replaceable only on a
surface that follows one speaker.** The *room* interleaves thirty agents, so a token arriving there
would append a line rather than update one, and the finished block would land under thirty
half-sentences nothing supersedes — the rate settles it from the other side too, ~1,300 lines a
second into the one surface whose whole job is to be the filtered one. And a *subagent's* tokens are
dropped in the airlock on `parent_tool_use_id`, which is the rule `fold` already keeps for a
subagent's tool calls: `subagent-parallel.jsonl` records three streams interleaving line by line, and
attributing them would need the gutter and per-block header `dm_blocks.go` carries, on a surface that
is replaced within the turn. Both still draw the completed blocks, with that attribution.

### What the guards are, and what killed what

`BenchmarkOneBlockStreamed` and `BenchmarkStreamingFleetSecond` are a **pairing**, for the reason
`BenchmarkRoomFold`'s header gives about its own: "the preview costs 4 µs" answers no question. Both
arms do the same work to the same block at the same width and differ only in what is done per token.
Per *block* rather than per token, deliberately — the rejected arm is superlinear in exactly the
dimension a per-token average destroys.

Two details each chosen against a specific way the obvious version is wrong:

- **The rejected arm is reset every iteration and seeded to a fixed length.** Written the obvious
  way — thirty `strings.Builder`s accumulating across `b.Loop()` — it reported 57.8 ms at
  `-benchtime 3x` and 82.9 ms at `10x`. A benchmark whose answer is the duration you gave it is not
  a measurement.
- **The preview arm asserts a preview is on screen** before it stops the clock. A fold that
  discarded every partial is the fastest possible result and reads as the strongest possible pass —
  this project's "a benchmark reporting the absence of the work it exists to price", one file over
  from where it was first named.

Mutation-verified, and by **narrowing** rather than deletion, per the rung above: bounding the tail
only past ten times the drawn size fails `TestThePreviewIsBoundedToItsRowsHoweverLongTheBlockGets`
with *"retains 1560 characters, want at most 300"*; clearing on `KindTurnEnd` but not on
`KindAssistantText` fails `TestTheCompletedBlockReplacesThePreviewRatherThanDoublingIt` with *"the
sentence is on screen 2 times, want 1"*. Dropping partials in `DM.Append` altogether fails four unit
tests **and** the benchmark's own vacuity guard. Each assertion that fired names the harm rather
than the mechanism, which is what the `awaitSettled` entry asks for.

### The half that is not proven, and it is not the cost

The schema has **no recording behind it**. The corpus predates the flag, so `wireStreamEvent` is
transcribed by hand from claude 2.1.233's own zod schema — the standing this package already gives the
`TodoWrite` vocabulary: stronger than documentation, weaker than a frame. `partialEvent` is written
to survive being wrong about the envelope — every shape it does not recognise yields **no event**,
so a moved schema costs the preview and never the transcript. What that does not cover, and what
only a recording can, is the assumption the whole design rests on: that the completed `assistant`
frame still arrives. `docs/live-testing.md` §15 asks for it in those words, and `deferred.md` holds
the rest.

### Amendment, 2026-10-07 — a following reader gets the pane's room, a scrolled-back one the floor (BUG-47)

This replaces the 2026-09-10 sentence above ("`minPreviewRows` over a full transcript"). The owner's
report: in a conversation whose transcript already filled the pane, a long answer scrolled inside a
three-row box at the bottom while the transcript never moved, and the answer's start was cut off.
Claude Code pushes the whole transcript up a row at a time, and the owner ruled for that.

- **A reader following the newest line gets the pane's room** — the pane less the chrome the preview
  does not own, less the transcript's one-row floor (`DM.previewCap(true)`). Each streamed row
  pushes the transcript up one row. The pane, never the block, still bounds it.
- **A reader scrolled back keeps `minPreviewRows`** over a full transcript (the old formula, unchanged:
  the rows a short transcript is not using, never fewer than three), so nothing they are reading
  moves, the follow banner stays drawn, and the transcript's top line holds still as tokens arrive.
- **The draft wins** (owner's ruling). The composer's ceiling leaves the preview's rows out, and the
  preview is capped against the composer *as drawn*, so a line added to the draft takes a row from the
  preview and never from the box, and `View` stays exactly its height. The old ceiling counted the
  preview's rows: a preview at its ceiling froze the composer and a growing draft wrapped inside a fixed
  box.
- **Every return to the newest line goes through one helper**, `DM.followed()` (`followbanner.go`):
  ⌃E, the banner click, a fold that brings the newest line up under a reader who had scrolled into it
  (`openTool`), a subagent view, a restore. The cap is re-measured in `SetSize`, `Append`, `ScrollUp` and
  that helper, never per token. Callers hand `previewCap` the `following` they sampled; it never reads
  `tr.atBottom()`, whose scroll is stale after a width re-wrap. A `toBottom()` that skips the helper
  leaves the preview in the floor's box over a pane that wants it larger — the original symptom, one key
  (⌃E) away. `SetSize` and `Append` (which re-cap with the `following` they sampled), reclaim, and `/clear`
  (it blanks the pane, and the next prompt's echo is an `Append`) are not returns and do not use it.
- **The stored layout settles before the reader moves.** `View` re-lays only a copy, so the stored
  layout (`tr.height`, `chrome`, `scroll`) lags what is drawn — by up to a whole pane now that a preview
  can fill it. `ScrollUp`, `openRun` and `openTool` bring it up to date first (`DM.drawnLayout`), and so
  does a block landing or a turn ending, so a stale full-preview layout never outlives its preview. A move
  that changes the cap lays the pane out again with the transcript's bottom line where the scroll put it:
  n lines up is n lines back, and n down returns to following exactly at the newest line. (Round 1 of
  review found the wheel landing about six lines back and resuming three early, and a reader boxed at
  three rows while the pane drew as following with no banner; a second pass found a draft that shrank
  leaving the stored cap squeezed, so every stored composer write now settles through `WithComposer`.)
- **A menu takes the floor, and so does a subagent's view** (the parent's words are not what the reader
  opened), each bounded by the pane's room, since the draft winning can leave none. `View` re-lays when
  a menu is up over a preview above the floor: with the preview at its ceiling the menu's rows and the
  `composerGap` it drops cancel in `chromeHeight`, which then aliased the stored chrome and the preview
  never yielded to the menu. A preview already at the floor needs no re-lay, so the ordinary menu frame
  costs what it did
  (`TestTheResumePickerShowsTheCursorAtEveryPaneHeight` caught it in a prototype;
  `TestAMenuTakesItsRowsBackFromAFullPreview` holds it).
- **The preview is still plain text.** A long answer now streams as raw markdown for rows at a time and
  is redrawn formatted when its block lands. The owner accepted that for this change; the follow-up
  formats finished paragraphs as they complete (*the second amendment, below*).

**The figures above are stale, and these replace them.** The 08-15 tables were taken at the three-row
cap; the preview arm has priced the pane-filling cap since 09-10 (an empty transcript, a 40-row pane),
so it costs more per token than they say. Apple M5 Max, darwin 25.4.0, `-benchtime 10x -count 3`, one
tree, nothing else of mine running:

| one block, 79-column pane | preview | glamour per token | ratio |
|---|---|---|---|
| 64 tokens | 0.54–0.62 ms | 2.13–2.17 ms | 3.9× |
| 256 tokens | 2.57–2.66 ms | 25.1–25.6 ms | 9.7× |
| 1,024 tokens | 21.4–22.0 ms | 362–365 ms | 17× |

The preview's cost per token stops growing once the retained tail fills the pane — 20.3, 24.1 and
25.0 µs a token at 1,024, 4,096 and 16,384 tokens in a full-transcript pane — which is the property
("flat in the length of the block"). The "linear, 4.2× then 4.2×" reading above predates the
pane-filling cap: the preview grows until the tail saturates, and the glamour arm never does.

| one second of a 30-agent fleet streaming | ns/op | share of one core |
|---|---|---|
| preview, one conversation open | 22.7–22.9 ms | 2.3 % |
| preview, thirty conversations open | 24.1–24.2 ms | 2.4 % |
| glamour per token | 74.1–75.2 ms | 7.4 % |

**The new arm and what this change cost.** `BenchmarkOneBlockStreamed/preview-full` is a working agent over
a full transcript, following — the shape a long answer is read in. Interleaved A/B, before → after this
change: 0.30–0.36 → 0.29–0.37 ms at 64 tokens, 1.53 → 2.25–2.38 ms at 256, 6.4 → 20.5–21.2 ms at 1,024.
A following reader's preview now costs what an empty pane's always did; the existing arms did not move.
Only panes on screen accumulate (`App.wants`), so a fleet pays it only for the conversations drawn.

### Second amendment, 2026-10-07 — a finished block is rendered once, as it completes; only the open block is plain text

The owner's ruling (`feat/preview-formats-finished-paragraphs`): a long answer used to stream as raw
markdown for rows at a time (`**`, `#`, unindented lists) and snap to formatted when the block landed.
Now **each finished markdown block is drawn formatted as soon as it completes, and only the block still
being written stays raw.** This amends "glamour never sees one" above to *never per token*; the rest
stands — a preview is never a record, it is bounded by the pane, accumulated only for panes on screen
(`App.wants`), and the rejected granularities stay rejected.

**The fifth candidate: render each finished block once.** Glamour's cost is the integral over tokens
because the block it re-renders keeps growing; a block that has *finished* does not, so it is rendered
once, at the moment it ends, and its rows are kept. The work is one glamour render per block
(43–70 µs for a paragraph, behind the same process-global mutex), not one per token, so the argument
that killed the first two candidates does not reach it. Measured the way the table above is
(`BenchmarkOneBlockStreamed`, a 40-row empty pane at 79 columns, `-benchtime 10x -count 3`; the
`formatted/` arm streams the same words as `preview/` with a blank line every 40 tokens):

| one block, 40-row pane | preview (plain, before → after) | **formatted** | glamour per token |
|---|---|---|---|
| 64 tokens | 0.70–0.94 → 0.89–0.92 ms | **0.74–0.84 ms** | 2.08–2.33 ms |
| 256 tokens | 2.56–3.04 → 2.95–3.00 ms | **1.81–2.05 ms** | 24.6–24.8 ms |
| 1,024 tokens | 20.9–21.0 → 21.0–21.2 ms | **6.80–7.14 ms** | 361–365 ms |

The plain arms did not move (that path is byte-for-byte what it was; `preview-full` 20.0–20.5 → 20.0–20.3 ms
at 1,024). The formatted arm is *cheaper* than the plain one, not dearer: the open block is a paragraph
long rather than a pane's worth, so the per-token wrap shrinks by more than the renders add. The glamour
time added to one answer is what the renderer spends on its finished blocks, timed inside the seam: **0.07
ms at 64 tokens (1 block), 0.29 ms at 256 (6), 1.07 ms at 1,024 (25)** — 43–70 µs a block, because a
block is a paragraph and not the answer so far. The worst case is an answer with no blank line in it: a
1,024-token paragraph read by a pane that heard it begin costs 23.2 ms against 20.6 ms plain (+12%, the
open block kept to 4 KiB and then frozen), and 2.8 against 2.7 ms at 256. A second of thirty agents
(`BenchmarkStreamingFleetSecond/preview`, tokens a pane never heard begin, so the plain path) is where the
cost of a first version showed: 21.4 → 23.4 ms, +9%. It was not the preview. A bool of its own in
`rpc.Frame` (the daemon's `Lost` mark) grew a struct every event copies by value, and the same bool in
the base tree alone cost 21.4 → 23.1; placed in the padding after `Now` the arm is 21.4–21.9 ms against
21.4–21.8 ms before, and a test pins the layout. Apple M5 Max, darwin 25.4.0, `-benchtime 10x`,
interleaved before/after, load average 2.5 from other sessions.

**The boundary rule** (`render.Splitter`, a pure function of the text with no markdown parser; it
cuts only where the render of what is above cannot depend on what comes after):

- at a blank line outside a fence, once the next line has started, when that line is at column 0, does
  not open with `<`, and is not a list marker (`- `, `* `, `+ `, `N. `, `N) `) while the block already
  holds one — so a list is never split, loose or tight, and an item's own paragraph, or any indented
  line, goes on with the block above; so does a definition (`: text`, which glamour renders as a list
  with its term) and the block after one, which may be the next term;
- just after the closing line of a fence opened at column 0 (the same character, at least as many,
  at column 0).

Never inside a fence; an indented fence is read through and ends nothing; a closer indented 1–3 spaces
is valid CommonMark but is read at column 0 only, so the splitter stays in the fence and the block stays
raw (the safe direction, and a named test). A line opening with `<` freezes cutting for the rest of the
block (an HTML block, a `<pre>`, can run through blank lines), and so does a block past
`render.MaxChunk` (4 KiB, counted in whole lines read so the same text cuts the same way at any delta
size). Frozen is the preview as it was before this: the open block, plain, cut to `previewChars`. The
decision is made on a prefix, so formatting lags the next block's first one to three characters.

**Rows.** Finished blocks are rendered through the `renderMarkdown` seam at the pane's width, from the
source passed untrimmed exactly as `kindBlock` passes a landed block, and stacked with one blank row
between them (`render.Stack`) — except after a horizontal rule, whose own trailing row *is* that row;
a blank row a code block or nested list ends in is the block's own and takes the separator too. Both
facts were found by the grammar fuzz, not assumed. The open block is drawn by `render.Prose`, the wrap
glamour lays prose out with (its margin, width less both margins; `reflowProse`'s own `ansi.Wrap`), so
it keeps the formatted rows' left edge and its breaks. `partial` keeps the newest chunks whose rows
reach `cap + previewSlack` and the open block whole up to `MaxChunk` (at most twice that: a long line
after 4 KiB of lines), a width change re-renders the retained chunks once each and re-wraps the tail,
and `sized`/`capped` at an unchanged width re-slice cached rows and never render — `View` re-lays a
copy every frame while a menu is up.

**Verified equal.** `TestEveryChunkSplitRendersAsTheWholeDoes` renders every split of every distinct
assistant block in the corpus and of a seeded grammar of answers at 40, 79 and 120 columns and compares
plain rows to `Markdown(whole)`: 164 recorded answers, 31 of them cut, 0 widths differing; 300 grammar
answers, about 270 cut, 0 differing (a further 6,000 across twelve seeds, 0). The fuzz's findings
changed the code three times (the rule's trailing row; indented top-level fences; a definition list,
which goldmark merges across a blank line, so a definition and the block after one are never cut
from their term). The same check runs the text again a byte and three bytes at a time and requires the
same cuts, so a decision that waits for characters (`mayBeMarker`, a lone `:`) is exercised too.
**Transient divergences, known and accepted:** a reference-style link or footnote definition further
down the answer; a bare file name glamour links (`tally.txt`), which it wraps a word earlier than the
plain wrap does. The answer lands whole and is drawn right then. A fence in a list item whose body drops
back to column 0 is not one of them: CommonMark closes it with the list, so the splitter freezes there
and the block stays raw (Codex's second pass; `TestAListFenceThatLosesItsIndentFreezes`).

**Synced, and one principle: unsync where a token is lost.** A pane that missed a token has no way to
know a line is inside a code block, and would format a fragment as prose. So the splitter runs only
while the pane has heard every token of the block since its message began (`partial.synced`), and
otherwise the whole block is previewed plain as it always was. A message start syncs a pane (every API
message begins with one, and a hidden pane still hears it); a landing does not, since the second text
block of one message is all it would buy and it puts every fixture that lands blocks and then streams
tokens without a start into formatted mode. A token is lost in a handful of places, and each unsyncs
there, never where the pane later comes back (the first version did, in `show` and `refocus`, and a
pane taken off screen by `⌃Y` at takeover width, or by `⌃W` on another pane, never reached either):

- `App.wants` refuses it, the pane being off screen (`observe`): every way off screen, once per block;
- the window's inbox loses it: a fold trimmed to `foldChars`, a token the full ring refuses, a fold the
  ring evicts. The loss is carried on the next frame added for that session as `rpc.Frame.Lost`, and
  `App.applied` unsyncs the pane just before that frame, so a message start earlier in the same batch
  cannot sync it again ahead of the loss. A message start retires a pending mark;
- the daemon drops it for a slow client past `partialCeiling` (256 queued frames, a stopped UI): the
  next preview it does queue for that session carries `Lost`, until a message start;
- the record has a gap (`notedGap`, the ring's drops and the daemon's overflow frame) or the connection
  was replaced (`reattached`): every pane;
- `Leave` clears the open text a block would be read from, and a subagent's text landing between the
  agent's tokens leaves the rest of the block unreadable.

A board tile (`ensureBoardDMs`) is `raw`: no scan, no glamour, the view exactly as before.
`rpc.Frame.Lost` sits in the padding after `Now`: a Frame is copied by value on every event, and a
bool of its own grew it a word and cost a fleet's second 8%.

### Third amendment, 2026-11-08 — the answer scrolls with the transcript, as its newest rows

The owner's report (via wake-orch): "scrolling while wake is printing a agent response is not smooth".
Measured on `main` f4a9b55a, it was not slowness. A notch reached the screen in one 60 fps flush (15 ms,
real binary), and a frame cost 0.7–1.1 ms. What the reader saw was the *content jumping*. Following a
long answer, the preview took the pane's room (41 of 48 rows at 200×50). The first notch up dropped it
to the 3-row floor this ruling's first amendment gave a scrolled-back reader, so the pane swapped the
answer for the history above it. At the bottom, each notch moved the content by the preview's height, not
by three. And while the reader was scrolled back the preview kept only cap + slack rows, so the way down
came back to an answer missing everything they had left.

The owner's ruling: the preview scrolls with the transcript as one continuous document, as Claude Code
and Codex draw a streaming answer — the newest part of the scrollback. This replaces the first
amendment's floor and "bounded by the pane":

- **The preview's rows are the window's last rows** (`transcript.tail`, `previewrows.go`), drawn under the
  transcript's last line after the blank row `blockLines` puts above the block that will land. A notch
  moves every row by the notch. A follower watches each row push the conversation up, as before. A reader
  scrolled back reads the answer standing still: the tokens after it, the paragraphs finishing under it
  and the block landing move nothing (`TestNothingAReaderScrolledIntoTheAnswerReadsMoves`). The way down
  passes through every row of the answer (`TestTheWayBackDownPassesThroughEveryRowOfTheAnswer`). The
  preview is not chrome, so no `previewCap`, no floor, and no re-lay when it grows.
- **It keeps the whole message**: every finished block's rows (rendered once, appended to a `chunked`
  stack) and every finished line's rows (wrapped once, `settle`) for a pane not reading blocks. That is
  the most the landed block holds a moment later, so the bound is the message, never the conversation.
  The open block stays held to `render.MaxChunk` as before, and so does the open line of a pane not
  reading blocks: a token lays out only that.
- **Nothing above the open block changes.** `previewRows` holds the finished blocks, their gap, the
  finished lines and the open rows. Only the open rows are laid out per token, so a reader scrolled back
  over the finished ones sees nothing move and the work per token stays flat in the answer's length.
- **The open block is laid out once more as it finishes**, plain to formatted, as it always was. For a
  reader scrolled back *into* the open block, the rows they read change at that moment: a list with
  inline markup can come out many rows shorter, and a code fence closing drops its opener row. A block
  that shrinks under such a reader never makes them a follower that the next token pushes
  (`DM.heldBack`, only when the window's rows shrank: `transcript.keptBack` holds them a row above the
  newest). Matching the plain rows to glamour's closely enough to remove this would mean rendering per
  token, which the ruling above rejects. Two edges are accepted: a held reader whose pane then grows by a
  row or more is at the newest row and follows, as any reader that close always did; and after an
  interrupt with nothing landed, the banner over a held reader points at one row.
- **A subagent's words landing mid-answer leave the answer.** `superseded` used to clear the preview on
  any landing, a subagent's included, though its own comment said a subagent's block ends none of the
  agent's. With the whole message in the window that took the answer away under a reader; it now only
  stops the pane reading the rest for blocks.
- **A single line longer than `render.MaxChunk` keeps its newest bytes**, so its rows slide under a
  reader inside it. That is the bound on per-token work. A line that long (4 KB with no newline) is rare
  outside generated data.
- **Not drawn in a subagent's view** (the parent's words are not what the reader opened), where it used
  to take the floor. Back in the conversation it is under the last line again.
- **A drag over the answer selects and copies it**, as any row of the conversation. Before, the preview
  was chrome and took nothing.

Interleaved on one machine, branch against `main`:

| `BenchmarkOneBlockStreamed` | main | branch |
|---|---|---|
| formatted, 1,024 tokens | 7.3–7.5 ms | 7.7–7.8 ms |
| plain, 1,024 tokens of one unbroken line | 21.1–21.8 ms | 26.3–26.8 ms |
| a 30-agent fleet second, one/thirty open | 25.8/28.4 ms | 25.3–25.7/27.9–28.1 ms |

The unbroken line is dearer because its open line is held to `MaxChunk` rather than to a pane's rows.

| per token, following over a full transcript | 1,024 | 4,096 | 16,384 |
|---|---|---|---|
| formatted, main | 14.2 µs | 8.7 µs | 7.3 µs |
| formatted, branch | 10.6 µs | 8.0 µs | 7.3 µs |
| plain with a line break every 20 tokens, main | 27.9 µs | 26.6 µs | 26.0 µs |
| plain with a line break every 20 tokens, branch | 7.9 µs | 5.7 µs | 5.2 µs |

The flat columns are the property. A first cut that re-stacked every finished block on each cut was not
flat: 15.9 µs a token and 1 GB allocated over a 16,384-token answer.

**The room's notch, in the same change.** With any agent working, the room's first notch from the
bottom, and the last one back to it, moved five rows. `roomFor` adds the working line per draw, but the
stored room never held it, so the move was measured on a transcript two rows taller than the one on
screen. The stored room now keeps whether there is a working line (`withRoomWorking`, at the report seam
and on a channel pick), re-laid only when the line comes or goes.

---

## Finding: two escapes are one message, and the feature that ignored it worked only for slow hands

`⎋⎋` was asked for as "clear the query bar like Claude Code". Making the second press mean something
was one branch. Making it *work* was one measurement.

**A terminal hands over whatever bytes are pending in a single read**, and bubbletea reads a lone ESC
followed by another byte as that byte with `Alt` set. So `\x1b\x1b` — which is what two escapes at
the speed a person presses them look like — arrives as **one** `KeyMsg`, `alt+esc`, and not as two.
Probed with `keysFor`, held by `TestTwoEscapesInOneReadCollapseIntoAltEsc`.

The first build handled two separate messages and passed every in-process test in the branch, because
an in-process test hands the model one `tea.KeyMsg` at a time and cannot see a read boundary. It also
passed a pty test that sent `\x1b`, settled, and sent `\x1b` again. It failed under a finger.

`App.key` therefore passes `m.Alt` as a *collapsed double press*, and the two speeds end in the same
place: a collapsed press stops the turn **and** clears the draft, which is what the slow one does
across its two presses. This is the same wall `⌃⇧A`, `⇧↵` and `⌃⇧→` hit from three different sides —
**the library naming a key, a terminal sending it, and the model receiving it as a distinct message
are three claims, and only the first is checkable by reading bubbletea's tables.**

**And a test-shaped finding beside it.** The pty test written for the room's working line passed with
the feature disconnected: it looked for a row carrying the agent's name and a parenthesised age, and
the *conversation pane's own heartbeat* is such a row. The mutation that proved it was itself wrong
twice — a `sed` pattern that matched nothing, run against a cached test binary — and both times the
green run read as evidence. A green pty test is not evidence until the mutation has been watched to
change it, and the mutation has to be watched to *apply*.

---

## Ruling: the room is restored from claude's transcripts, and a turn you typed comes back only if two of them hold it

The room had no history at all: `Room.said` was built from live events and nothing else, so `⌃Q`,
`wake`, `/resume all` gave back a working fleet above an empty group chat.

**Re-derived rather than kept.** A room log of Wake's own would have been exact — arrival order, no
timestamp merge, no duplicate broadcasts, and Wake's own notices surviving — and it was refused
anyway. "Wake owns almost no state" is a non-negotiable, and the four things it does own are each
something nothing else records. What was said in the room is recorded, once per participant, in the
files claude already writes. The cost of that choice is the whole of `roomhistory.go`.

**What it costs, stated so nobody re-derives it as a bug:**

1. **`@noah do this` does not come back.** *(Amended 2026-09-29 — it does now, for a turn sent after
   the change: see "a room turn carries its provenance in its uuid" below. Everything here still
   governs transcripts written before it.)* A user turn on disk is indistinguishable from a private
   one — `sendRoom` strips the leading `@name` before writing, and `FromRoom` is presentation-only and
   on no wire — so the same bytes are a room message aimed at one agent and a turn typed into that
   agent's pane. The only sound discriminator is multiplicity: **the same text in two or more
   transcripts within `broadcastWindow` is a broadcast**, comes back once, and is attributed to
   nobody. One transcript is dropped. It errs toward silence, because the other direction puts a
   private turn on a shared surface and this project has a shipped ruling that a DM is private.
2. **Wake's own room-only lines are gone** — `!cmd` output, notices, the `/mcp` panel. They were never
   in anybody's transcript.
3. **A restored broadcast carries the `@name` as claude received it**, which is with the mention
   already stripped.

**The cutoff is `At`, not a line count.** `historyArrived`'s guard drops a batch if the conversation
moved since the ask, which is right for one pane. For the room — thirty sessions, all streaming —
that would drop nearly every round. The room drops *per event* instead: anything stamped at or after
the ask may also have arrived on the socket, because claude writes a turn to its transcript **and**
streams it. That makes `core.Event.At`'s zero value load-bearing rather than a gap: a live event never
has a time, so `Room.Before` can merge history under it without ever re-ordering a line somebody is
reading.

**And it asks at two moments, not on every report.** The seed and `wakeArrived`. Asking whenever an
unasked-for session appears would have caught **forks**, whose transcript is their parent's — an hour
of the same prose drawn twice under two names. *(Fork half superseded 2026-09-29: a fork is asked
about at both moments now, and its copy of its parent is drawn once by record uuid — see "a fork is
asked about, and one record in two transcripts is one record" below.)*

---

## Finding: three ways the room's restore was wrong, and all three tests were green

An adversarial second-model review of the branch that built it. Every one of these was shipped-shaped
— compiling, tested, and described correctly in `CLAUDE.md` and in the design doc. The tests were the
problem in two of the three.

**1. The broadcast rule could never fire.** `sendRoomHistory` answers **one transcript per frame**,
because it reads one file per ask. `roomHistoryArrived` folded each reply as it landed, so
`collapseBroadcasts` ran over one session's events and `senders` could never hold two — which drops
*every* restored turn the operator typed, including the `@all` the rule exists to bring back. The unit
test passed because it handed `roomHistoryLines` three sessions' events in one slice, **a shape
nothing on the wire produces**. This is the failure mode this file already names twice: a guard whose
subject can walk out from under it. The fix is `Room.raw` — every restored line, unfiltered — with the
collapse re-derived in `Room.Before` over all of it, which also makes the rule independent of the
order replies arrive in. The tests now drive one batch per call, and
`roomdaemonshape_test.go` exists to hold *the daemon's shape* rather than a convenient one.

**2. The `At` cutoff could not prevent a double draw on its own.** It is stamped **before** the frame
is written, and `awaitFleet` hands `converseRoom` the frames it read past on the way in — which are
replayed into the model *after* it exists. So a turn stamped before the cutoff arrives on the socket
after it, and both copies are drawn. The cutoff is kept, because it is free and right for the ordinary
case, and `askedAt.lines` is added beside it: how many room lines that session had when the ask went
out, checked again when the reply lands. **Per session, which is the only thing that makes it usable
here** — `history.go`'s guard watches one pane, and a room over thirty streaming agents would drop
every round on the first agent to speak.

**3. A fork in the seed was asked about, against this branch's own written ruling.** `liveSessions`
had no `ParentID` check. The ruling was enforced only for a *later* status push — and only by
accident, because `askRoomHistory` is never reached from an ordinary report — so a fork already in the
seed, or one resumed from parked, went straight through and drew its parent's whole conversation a
second time under a new name. **A rule written in three documents and enforced by nothing is worth
what a comment is worth.** `isFork` is now checked at both call sites and both are tested. *(Superseded
2026-09-29: `isFork` is gone; `forkCopies` replaced the refusal — below.)*

The general lesson is the one about *shape*: all three bugs live in the gap between the data the tests
construct and the data the wire delivers. A unit test that builds its own input is testing the
function's algebra, and the algebra was right in all three cases.

---

## Ruling: the restored room hid the question and showed the answer, and the turn is the unit

The broadcast rule dropped a user turn only one transcript held — because it might be private — and
then restored **the agent's reply to it**, which is the same conversation in the agent's words, at
transcript scale. Found by an adversarial second-model review.

**The live path had already ruled on the same unknowable, in the other direction.** `Fleet.sending`'s
own header says it: *"a reattached window has no memory of a turn it did not send, and treats what
arrives as public. That is the safe direction of the two — a reply in the room is noise, a reply
nowhere is lost."* So "restore the prose and let provenance go" was defensible, and it was **put to
the owner rather than settled here**, because it is a trade on their product and not a bug with one
right answer.

**The owner chose to tighten it**, and the argument for overriding the older ruling is *scale*: a
reattach exposes the turns in flight during one window, and a restore exposes hours. So an agent's
prose is restored only while the user turn it belongs to is one two transcripts prove was a
broadcast, and the next user turn in that transcript closes it.

**What that costs, stated because it is most of the feature.** Prose with no initiator inside the
window is dropped, and a 400-event tail usually opens mid-conversation — so a restored room is the
`@all` turns and their answers, and nothing else. A room restored from a fleet that was driven mostly
from conversation panes comes back nearly empty, which is the state this whole feature exists to fix,
arriving through the rule that protects it. `deferred.md` holds the entry.

**And it made the cap load-bearing in a way it had not been.** `Room.raw` is trimmed from the front,
and the oldest line of a turn is the broadcast that opens it — so one bound doing both jobs meant a
session with more prose than the cap lost its `@all` and restored nothing at all. Two bounds now:
`roomRawEvents` is a memory backstop, and `roomHistoryEvents` is applied to the *result* of the rule.
A bound that decides correctness rather than size is a bound in the wrong place, and this one was
found by writing the test for a long turn rather than by reasoning about it.

---

## Finding: two more in the restored room, and the second was invisible to the adversarial passes

**A repeated sender made an earlier private turn public.** A run of one text was accepted as a
broadcast on *distinct senders alone*, so typing `status` into a conversation and then broadcasting
`status` seconds later put both copies plus the second agent's in one run, counted two senders, and
promoted the **earliest** copy — the private one — to the line the room draws. That opened its turn,
and the reply to the private message was restored. One broadcast writes once per transcript, so a
session appearing twice in a run means two separate sends and nothing says which was public:
`broadcastIndex` refuses the whole run now. What it costs is a real broadcast sent twice inside five
seconds, which is the safe direction.

**A park and a wake inside one window drew the pre-park room twice.** `askedAt.lines` asks "did this
session speak *between* the ask and the reply", and a **stable non-zero baseline passes it cleanly**.
So a session spawned into this window — never asked about, correctly — that talked in the room, was
parked with ⌃C and resumed got its first ask on the wake, and its transcript covers the turns already
on screen. Nothing de-duplicates a restored line against a live one. `askRoomHistory` refuses a
session the room already holds lines for, the way it refuses a fork.

**Why nothing caught it.** Every wake test in the branch started from a session parked *before the
room opened*, where the count is zero — which is the one sub-case the guard already handled. Two
adversarial passes read the same code and missed it, and a code review reading for *state across a
whole session lifetime* rather than for algebra found it. That is the second time in this branch the
gap was in what the fixtures were shaped like rather than in the logic, and it is worth stating as a
habit: **a guard that compares a value at two moments is only as good as the range of starting values
the tests give it.**

---

## Ruling (2026-09-29): a fork is asked about, and one record in two transcripts is one record

**The refusal cost a fork's own turns, and did not keep out what it was for.** `isFork` read
`ParentID`, which only the running daemon knows: the park book holds no lineage, so a fork parked and
woken arrives with none, was asked about like any session, and its copy of its parent — the same
text at the same *time*, since a fork copies records verbatim — met the parent's copy in
`broadcastIndex`. Two transcripts, one text, inside the window: **multiplicity proved a broadcast,
and a private DM turn and the reply to it were restored into the room.** Reproduced by
`TestAWokenForksCopyOfAPrivateTurnIsNotABroadcast` on the tree before the fix; not seen in real use.

**The record's uuid is the second sound discriminator.** A fork copies its parent's records under the
same uuids (`testdata/transcript/fork-child.jsonl`), and a send mints a uuid per target, so the same
uuid in two transcripts is one record a fork copied, never two things said. The airlock carries each
record's uuid as `Event.MessageID`; `forkCopies` (`roomhistory.go`) drops every copy but one before
multiplicity or the turn rule sees them, keeping the copy whose session's parent holds none — the
original, or the oldest ancestor still in the room — and the first in time order when nobody names a
parent; a dropped user copy still opens or closes its own session's turn as the kept one does.

**And the daemon, which knows the lineage, does it exactly.** A room history is tail-bounded (400
events), so a parent that talks on past the records a quiet fork copied no longer shows them, and the
client-side dedupe cannot see the copy — the fork's inherited turns would restore under the fork
(Codex, second pass). The running daemon keeps each fork's source conversation (`agent.forkFrom`, set
at launch, carried across a wake, never persisted) and answers a fork's *room* history without every
record whose uuid is anywhere in the source transcript (`inheritedBy`, read whole, identity only).
The conversation pane still gets the whole conversation. So forks are asked at the seed and on a wake
like any running session, parked or ended parent included; `forkCopies` remains for a fork woken from
the park book, which has no lineage. A live fork still is not asked on the report that announces it:
its turns arrive on the socket.

---

## Ruling (2026-09-29, flagged for the owner): a room turn carries its provenance in its uuid

**The reason multiplicity was the only discriminator no longer holds.** The ruling above rests on
"on disk a broadcast and a DM turn are the same bytes". They still are — but the **uuid** is not
part of the bytes the model reads, and claude records the uuid Wake stamps on a send as that turn's
own (`testdata/input/room-stamped-uuid.stdin.jsonl` → `testdata/transcript/room-stamped-uuid.jsonl`,
2.1.285). So a room send stamps its targets with a recognisable uuid (`roomprovenance.go`: a
`wake` prefix, a version-8 shape, a direct-`@name` flag, one *send* id shared by every target, and
per-target random bits) and a DM send keeps a random version-4 one. The spirit of the privacy
ruling — **a private DM turn is never shown** — holds unchanged: an unmarked turn is decided exactly
as before.

**Precedence, in `broadcastIndex`:** a marked turn is public on its own record; one send is one line
however many transcripts hold it (grouped by the send, not by text, so two sends of the same words are
two lines and a DM `status` beside a room `status` is no longer a repeat-sender refusal); a *direct*
send held by one transcript comes back `@name …` in that agent's thread (`addressedAsSent`), and an
undirected one unaddressed, as the live echo drew them. Unmarked turns keep the multiplicity rule; a
fork's copy is in neither (`forkCopies`).

**The dependency, recorded because it is the cost:** the marker rides a field claude validates. A CLI
that one day insists on version 4 rejects the stdin line — echoed to stderr, exit 1 — so every room
send would end its agent. `roomMessageVersion` is the one constant to change, and
`TestTheRoomMessageVersionIsTheOneRecordedAccepted` fails if it drifts from the recording. Re-record on
a CLI upgrade. It is its own commit so the owner can veto it alone.

---

## Finding: Claude Code's own keymap — and the eight chords it shares with Wake

Wake's operators arrive with Claude Code's reflexes, so *which chords mean two things* is a fact
about Claude Code and belongs beside the palette rather than in somebody's memory. The keymap
fixture is maintained by hand the way the palette is:
the bindings sit in the bundle's string pool as an action id (`app:toggleTranscript`) next to a key
name (`ctrl+o`), sometimes with the scope's label (`Global`, `Chat`) between them.

**The pool is strings, not structure, so adjacency is evidence and not proof.** Two rules make it
safe. A key must start within **64 bytes** of the end of the action id — the pool packs these at
about 32-byte spacing, so that is "the next record, or the one after it", which is what lets a scope
label sit between them. At 48 the labelled pairs are lost; at 96 the first false pair appears (an
action beside an unrelated bare `down`). And an action whose sites disagree about its key is written
to `_conflicts` rather than picked between. A global scan with no gap rule pairs `about:blank` with
`right` and `urn:uuid` with `tab`; the gap rule leaves **22 actions, each with exactly one key**, and
the same 22 come out of 2.1.232 and 2.1.233 identically.

The collisions with Wake's own legend, derived by `internal/ui/keymap_test.go` rather than
counted here — a number nothing asserts drifts, and the maps in that file are the record:

| Chord | Claude Code | Wake |
|---|---|---|
| `⌃O` | `app:toggleTranscript` | detach |
| `⌃T` | `app:toggleTodos`, `theme:toggleSyntaxHighlighting` | mention mode |
| `⇧⇥` | `chat:cycleMode`, `confirm:cycleMode` | permission mode |
| `⌃G` | `chat:externalEditor` | workspaces sidebar |
| `⌃R` | `history:search` | activity sidebar |
| `⌃B` | `task:background` | open below |
| `⌃E` | `confirm:toggleExplanation`, `theme:editCustom` | expand tool results |

`⌃E`'s third Claude Code action, `transcript:toggleShowAll`, is **not** in that table: it is an
*agreement*, filed with `⇧⇥` in `agrees` rather than excused. Both sides reveal what the pane folded
away. It was reached by accident — `⌃E` was picked because `⌃O` was spent on detach — and an
alignment nobody planned is still one an operator's habit rides on, so it is asserted, and a
rebinding on either side fails saying the alignment broke.

**`⌃O` is the only one worth a mechanism**, and the discriminator is not how confusable the chord is
— it is whether the result is on screen to be undone. Every other wrong press draws something, and
the same key puts it back. `⌃O` closes the window with the fleet still running, and the operator's
next question is whether anything was lost — a question that got harder when fleets landed, because
the way back is `wake --fleet <name>` and the window that closed was the one showing which fleet this
was. The line the client prints on the way out (`detachHint`) names neither `wake` nor `--fleet`.

## Ruling: the detach arm is confirmed by a *different* key, and is drawn for as long as it lives

**2026-08-16**, rebuilding the arm above after two reviewers killed the first version independently.
It shipped as *press `⌃O` twice*, with a one-shot `notice.Report` as its only sign. Both halves were
wrong, and neither fix implies the other.

**The confirm may not be the arming key, because a repeat is indistinguishable from intent.** A
`tea.KeyMsg` carries no key release, no timestamp and no repeat flag, so terminal auto-repeat is
literally the same message twice — and so is the ordinary human reply to a key that appeared to do
nothing, which is to press it again. That reply *is* the Claude Code reflex the arm exists to catch:
`⌃O` expands a truncated tool result there, and somebody who presses it and sees nothing expand
presses it again. **Measured rather than reasoned**: `\x0f\x0f` in one read arrives as two plain
`ctrl+o` messages (`keyprobe_test.go`), where `\x1b\x1b` collapses into a single `alt+esc`
(`escprobe_test.go`) — the ESC-prefix rule that makes `⎋⎋` detectable has no analogue here, so
nothing downstream can tell a repeat from a decision. The confirm is `↵`, which is this tree's
confirm already (a card's `a`/`d` settle on it), which no amount of `⌃O` produces, and which at an
empty composer was doing nothing more than opening the picked conversation. A **second `⌃O` cancels**
rather than re-arming, so a run of auto-repeat of any length lands somewhere harmless: odd leaves an
arm that confirms nothing, even leaves the model exactly where it started.

**And the arm must be drawn, because it outlives everything `App.disarmed` can see.** That function
is called from key and mouse paths only. A `streamMsg`, a `heartbeatMsg`, a `tea.WindowSizeMsg`, a
`geometrySettledMsg`, a `reattachedMsg` and an `errMsg` all leave it standing, so an arm can survive
arbitrarily long — while `internal/notice` is a *single most-recent-message slot* that an ending, a
dropped-frame warning, a permission-mode correction or the hang-up/reattach pair takes within
seconds. One-tell-and-unbounded-life is a detach nobody saw coming.

**Broadening the disarm to those messages was considered and is worse than the bug.** At thirty
agents a frame lands between the two presses constantly, so a stream-cancelled arm would make
detaching fail at random — and worse, would make `↵` mean *send* on the press the operator aimed at
*detach*, decided by socket timing. The card arm survives non-input messages for exactly this reason
and is safe because it is pinned on screen. So this now does the same: `legend.go` swaps `↵ send` to
`↵ detach` and `⌃O detach` to `⌃O cancel`, in **every** pane, for as long as the arm is live. Both
labels, because either alone leaves the other advertising a meaning that is not live; `↵` is entry
one, so it is the entry that survives every truncation width. No new glyph, for `escape.go`'s reason
— the legend is a bijection with `App.key`.

**A drawn *question* card still wins `↵`, and that is the safe way round.** Only a question claims it
unarmed, and only to move a cursor — `chooseCursored` goes through `pickOption`, which writes no
frame — so the card winning costs a pick that can be re-picked and an arm the legend immediately
shows as gone. The other way round costs a detach somebody aimed at an answer. A permission card
hands `↵` back, so the confirm still fires under one.

The mechanism still reuses `App.disarmed` — the card's settle already had to find the four disjoint
paths a key, a click or a digit takes into the model, and the mouse is the one a second mechanism
would miss.

**Nothing of Wake's moved for any of this.** An earlier proposal migrated Wake's keys to `⌥`+letter
and was rejected by the owner; the measurement then killed it independently, and it is PR #39's
`altprobe_test.go` rather than this branch's — `⌥P` is named from `\x1bp` and produces **no message
at all** under the Kitty CSI-u encoding, so a build on `⌥`+letter would stop working the day a
terminal turned a keyboard protocol on. `⌥`+arrow survives both encodings a terminal really sends
(`\x1b[1;3A` and `\x1b\x1b[A`), which is what carries the prompt history; those two are rows in
`keyprobe_test.go`'s legend table, because the legend now names the key. The third encoding,
modifier 9 (`\x1b[1;9A`), is how a terminal spells *meta* rather than alt and bubbletea names
nothing for it — a guard of its own, and a line in `docs/live-testing.md`, because which of the
three your terminal sends is a fact about your terminal.

**Prompt history is derived, not stored.** A conversation already holds its own user turns and an
unopened one is filled from claude's transcript by `internal/daemon/history.go`, so the walk works
on a reattach and on a session this window has never opened, with no prompt file of Wake's to go
stale. Excluded: a user frame the airlock resolved to a **notice** (Claude's abort marker is its own
English about Wake's interrupt), one carrying a **subagent** (an agent's prompt, not a human's), and
an **echoed** one — content the transcript replayed or the tooling generated. That third condition
was missing and is a 2026-08-16 fix: a bang line's output, an `/mcp` panel and a compaction summary
are all echoed `KindUserText` with no notice and no subagent, so `↑` pulled generated text into the
draft where `↵` sends it back to the model as something the operator said. Reading `Echoed` here is
inside its own ruling (`core.Event.Echoed`), which bans it for *suppression and de-duplication* and
allows it where being wrong is cosmetic: a wrongly-echoed turn costs a recall somebody can retype,
and nothing here decides whether a turn is drawn.
The **room's** history is the room's own echo — the room is not a conversation, has no transcript,
and its agents' prompts were typed at other composers; what a history key means at a box is "what I
typed here".

**The history is on the bare `↑↓` now — Claude Code's own recall keys — with the roster moved to
`⇧↑↓`.** The prior build put history on `⌥↑↓` and the roster on the bare arrows, on the theory that
"nothing of Wake's moves for Claude Code's reflex"; the owner's 2026-08-29 override reverses it, so a
hand arriving with Claude Code's `↑` history reflex gets the history. `App.key` switches on `m.Type`
alone, so `⌥↑` still walks the history — it behaves as `↑` does, with no arm of its own —
which is why the bare `⌥` binding could simply be deleted rather than re-pointed. An in-process test
passes whatever the decode does, because it hands the model a `KeyMsg` somebody constructed;
`TestArrowsWalkThePromptHistoryFromRealKeyBytes` drives the arrow bytes through the pty harness (bare
`↑`, and `⌥↑` in both the CSI and Esc+ encodings) so the decode and the walk are proven together.
## Measurement: an assistant frame's `output_tokens` is not the turn's, and is not a live counter

Claude Code's breathing bar shows the tokens of the query in flight, climbing. The obvious way to
reproduce it without new flags is to sum `message.usage.output_tokens` across the assistant frames of
the current turn — **316 of the 323 assistant frames in the corpus carry a non-zero one**, so the
field is there and looks like the answer.

**It is not.** Summed per turn and held against the `result` frame that ends the same turn:

| fixture | sum over assistant frames | `result.usage.output_tokens` |
|---|---|---|
| `interrupt-double` | 6 | **3501** |
| `interrupt-mid-tool` | 4 | **5105** |
| `interrupt-cancel-queued-empty` | 12 | **3585** |
| `interrupt-queued-survives` | 6 | **1531** |
| `interrupt-pending-basic` | 8 | **145** |
| `fork-of-fork` | 1 | **20** |

Two to three orders of magnitude out. Whatever that per-frame figure is, it is not what the message
produced, and a counter built on it would show **6 where the truth is 3501** — a wrong number rather
than a coarse one, which is the distinction `⌃Q`'s label and the roster's dropped count are both
about.

**So the only trustworthy count is on `result`, and `result` arrives when the turn ends.** The tokens
of a turn in flight do not exist while it is in flight. That is why the working line and the roster
row both show a *session total*: during turn N they report turns 1…N−1, and they step up as N ends.

**What would change it** is `--include-partial-messages` and its `stream_event` frames — present in
the 2.1.226 binary, in **zero** of the 1004 recorded lines, and listed in
`2026-08-08-stream-json-findings.md` under *"Flags and modes never exercised"*. Nobody has seen the
data, so whether it even carries a usable running count is unverified. The cost argument against it
is the first non-negotiable, and there is a shape that might answer it: the **daemon** absorbs the
chunk frames and keeps a per-agent count, and the UI reads it on the `shimmerStep` tick `beat.go`
already runs while anything is working — which is zero extra frames on the render path. The
unmeasured half is the daemon decoding N small frames per agent per turn. **Do not design around
that until it is recorded**, which is what this file has said about every unexercised flag.

---

## Ruling: the turn's tokens come off `message_delta`, and the two counts are never added

Claude Code's bar shows what the *query* has produced. Wake showed a session total on both the
working line and the roster row, which during turn N is turns 1…N−1 — a different number wearing the
same glyph.

**Two dead ends were measured before the live one was found**, and both are recorded above so nobody
walks them again: summing an assistant frame's `usage.output_tokens` is out by two to three orders of
magnitude, and `system/thinking_tokens` counts one thinking block, resets per block, and is 10% of
the truth on a text-heavy turn.

**`message_delta` is the answer, and the arithmetic on it is not addition.** The streaming docs say a
message emits **"one or more"** `message_delta` events and that their usage counts are
**cumulative** — so within a message the newest figure *replaces*, and the sum is over **messages**,
delimited by `message_start`. The first build added the deltas up and reported 250 for a message that
produced 150; the pty test, driven by a fake emitting a realistic cumulative sequence, read `↓ 900`
where the truth was `↓ 550`. Both are held by tests now, and `message_start` is read for its
*boundary* rather than for its own usage — that usage is `output_tokens: 1`, for a message that has
written nothing, and taking it would add a token per message to every turn. It needs `--include-partial-messages`, which this build has passed since PR #37 — the flag
that made the previews possible made this possible too, and the airlock had declined this event type
along with five others whose *content* arrives complete behind them. It is now read for its `usage`
rather than for its content, which is why the count is the sixth exception rather than a change of
mind about the other five.

**The two figures are never added, and that is the trap this ruling exists to name.**
`SessionFacts.OutputTokens` is what a *completed* turn produced, off the result frame, and
`TurnOutputTokens` is what one message of the turn in flight produced. Both are increments and they
describe the **same tokens** at different moments: the result restates the total of the deltas that
preceded it. A consumer folding both into one figure counts every token twice, which is why they are
two fields, two names on the wire, and two fields on `Agent` — and why `fold` clears `TurnTokens` at
the turn end that adds the result to `Tokens`.

**No fallback when the flag is absent.** A build receiving no `message_delta` draws nothing rather
than reverting to the session total. They answer different questions, and a number whose meaning
depends on a flag the reader cannot see is worse than no number — the same argument that keeps the
restored room silent about a turn it cannot prove was public.

**Still no recording.** `message_delta` joins `stream_event`, `content_block_delta` and `text_delta`
as an inbound word with no fixture behind it, and the pty test drives a fake that emits the shape
this tree *believes* is right. That covers the plumbing and not the schema. `docs/live-testing.md`
already asks for one turn recorded with the flag; that recording now settles four words instead of
three, and its own check is whether the figure the row draws reaches the result frame's total by the
time the turn ends.

---

## Ruling: bare `wake` lands on the room, and first run spawns an agent it does not open

*(The spawn half is superseded 2026-10-16, below: bare `wake` spawns no agent. Landing on the room stands.)*

**Every bare `wake` was landing on a conversation, and it took running the shipped binary to see
it.** `openRoom` branched three ways and two of them opened the room; the third — nothing at all —
went through `attach`, which spawns *and* opens that agent's DM beside the room. That looked like
the rare branch and is in fact the common one: with no `$WAKE_SOCKET` and no `--fleet`, a bare
`wake` makes a **new** fleet (`makesNewFleet`), and a new fleet's socket has nothing on it. So the
first-run path is not "the case a new user hits exactly once" — it is what the front door does
**every time somebody types the front door's name**.

What that cost is the product. §8's own arrangement puts the room beside a conversation, and above
`dmTakeoverColumns` the room got the narrower half of a split at 200 columns; below it — which is
every ordinary terminal — `Layout.window` slides the drawn range onto the focused pane and the room
was **not drawn at all**. The group chat is the product; the panes are substrate, and the front door
was opening on the substrate.

**The fix is a bool rather than a flow.** `openRoom` is now one statement: `conversationOnly(socket,
!reopensRoom(fleetToReopen(socket)), out)`. All three answers open the same room with the same
dialer; the branch decides only whether a session is asked for on the way. That is what makes
`TestTheRoomBareWakeOpensIsTheOneWithTheRoomsWayBack` — which exists because the wrong model
*compiles and very nearly works*, differing only in a `redial` that refuses every reattach — a
statement about bare `wake` instead of about one of its branches.

**The agent is still spawned**, because a new user's first command has to produce one; it arrives as
a roster row, which is what that session is for every other client of the same daemon anyway. `↵` or
a click on the row opens it, and `wake new` is the verb that still means *an agent, and put me in
it*. `seedRoom` reuses `requestSpawn` and `awaitSpawn` rather than spelling a second spawn frame, so
first run cannot drift from `wake new` in the id the reaper proves a process group by or the
directory claude persists the transcript to — and it needs no `FrameStatus` afterwards, because a
spawn is confirmed with `s.fleet()` and that reply *is* the room's seed.

**The narrow terminal was the one place this could have stranded somebody, and it does not.** Below
`sidebarsHideColumns` neither sidebar is drawn, so the roster row the agent arrives on is not on
screen — and `⇥` is no help, because `App.chats` is the room plus the conversations **already
opened**, and first run has opened none. What works is `↑↓` then `↵`: `pickedAgent` reads
`layout.ShowRoster`, the operator's *toggle*, which is still true, rather than the width that
decided not to draw it. Measured at 80 columns rather than reasoned about, and held by
`TestFirstRunsAgentIsReachableWhereTheRosterIsNotDrawn`. That `⇥` cannot reach an agent nobody has
opened is pre-existing and unchanged; it is visible from one more place now.

**What this cost the suite is worth writing down.** All 70 first-`startWake` call sites in the pty
suite reached a conversation by being the first `wake` on a scratch socket — 34 of them failed the
moment the front door stopped opening one, and the rest would have kept passing while asserting
something weaker (a `⌃W` back to the room is a no-op when you are already in it). They call
`startWakeInAConversation`, which is `wake new`: byte-for-byte the spawn first run used to do, so
every one of those tests kept the state it was written against. The three that are genuinely about
the front door — the second window in the two reopen tests, and the new
`openroomscreen_unix_test.go` — still call `startWake` bare. **A screen test is what caught this and
what holds it**: nothing in-process can see which pane has the terminal, which is `HANDOFF-NEXT.md`
§2's whole argument arriving a second time.

## 2026-08-21 — the token stream is recorded; two archival "no recording" claims above expire

Two entries in this file (the `wireStreamEvent` transcription ruling and `message_delta` joining
the excuse list) say the streaming schema has no recording behind it. As of
`test/partial-messages-fixture` that is history rather than status: `testdata/stream/partial-turn.jsonl`
is one streamed turn against 2.1.238, the five `notInTheCorpus` excuses are deleted, and every
inference those entries defended held against the bytes — the archival entries stand as the record
of why the transcription was trusted in the interim. Findings:
`docs/superpowers/notes/2026-08-21-partial-messages-findings.md`.

---

## Two ways an agent session has damaged this machine, and the idiom that avoids each

Both were found on 2026-08-23 by looking at `ps` rather than by anything failing loudly, and both
are *harness* failures rather than Wake bugs — a Wake user cannot hit either. They are here because
`decisions.md` is where failure modes worth recognising on sight go, and the next agent to reach for
either idiom will reach for the broken version.

### `LOADPIDS=$(jobs -p)` collects nothing in `zsh -c`, so the cleanup is a no-op

Several sessions reproduced a load-sensitive flake with the same shape:

```sh
for i in $(seq 1 18); do (while :; do :; done) & done
LOADPIDS=$(jobs -p)          # <- empty in a non-interactive shell
go test ...
kill $LOADPIDS 2>/dev/null   # <- kills nothing, silently
```

**Found: 92 of those loops still running, the oldest 18 hours old, from four different worktrees —
load average 122 on 18 cores.** Every "isolated" timing measurement anybody took during that window
was really taken at ~6.8× oversubscription, including the ones in this file's own flake entries.
`kill` with an empty argument list exits 0, and `2>/dev/null` hides the usage error, so nothing
anywhere said the cleanup had failed.

**The idiom that works** — a marker only these processes carry, then a kill by pattern, then a
*verified* count:

```sh
for i in $(seq 1 $(sysctl -n hw.ncpu)); do sh -c 'while :; do :; done # loadmarker' & done
go test ...
pkill -f loadmarker; sleep 1; echo "left: $(pgrep -f loadmarker | wc -l)"   # must print 0
```

The verification is the part that matters. A cleanup nobody checked is how 92 of these accumulated.

### `git stash` is per **repository**, not per worktree

A rebase in one worktree that reaches for `git stash` / `git stash pop` will pop **whatever is on
top of the stack**, which in a tree with a dozen live worktrees is routinely another session's
work-in-progress. Observed: a `stash pop` in a docs worktree tried to apply
`On feat/room-history-and-double-esc: wip-under-review-temp-stash` and conflicted in four
`internal/ui` files.

Nothing was lost — a conflicted `pop` **keeps** the entry — but a clean apply would have silently
merged somebody else's half-finished work into an unrelated branch, which is
[[wake-shared-checkout]]'s incident one level down.

**Rebase a docs commit without touching the stash at all:** commit first, then rebase. There is
nothing to stash if there is nothing uncommitted, and a docs-only change is one commit by
definition. If a stash is genuinely needed, `git stash list` first and read whose it is.

## Ruling: ⎋ on a question is a deny, not an interrupt

**The bug, watched:** an agent asks an `AskUserQuestion`, its card is drawn in the DM, the operator
presses ⎋ to get out of it, and the card never goes away. Reported off a build where the room still
drew that card (it now draws none — `Cards.For` only), but the root cause is the same on `main`.

**Why ⎋ did nothing.** ⎋ wrote a `FrameInterrupt`, and the daemon's interrupt handler
(`apply.go`) deliberately does **not** clear `a.pending` — it leans on the CLI withdrawing the ask.
For a *permission* the CLI does exactly that: `interrupt-permission-findings.md` records the
`control_cancel_request` arriving the moment ⎋ lands, so the card clears. For an `AskUserQuestion`
it is **unrecorded** whether the interrupt withdraws it at all (`question-findings.md` §9), and the
binary carries `tengu_auq_park_preserved_at_shutdown` — *"cancel + deny skipped; park stays
answerable"* — which reads as *the question is preserved*. So `a.pending` never cleared, every fleet
report kept naming the ask, and `Cards.Reconcile` re-pinned the card forever.

**The fix:** ⎋ on a `ShapeQuestion` card sends a **deny** (settles it), the same frame `[d]` writes,
rather than an interrupt. A deny *does* clear `a.pending` — `DenyTool` writes to stdin, and on that
succeeding `noteAnswered` clears it — so the report drops the ask and the card comes down for good.
`internal/ui/send.go`'s `interrupt`. Scoped to the focused pane and to a card whose shape is *known*
to be a question: a card rebuilt from a report on reattach carries no `Ask`, reads as a permission,
and keeps the interrupt (right for the permission it usually is; `[d]` remains the way to clear the
rarer report-only question). The card's ⎋ label becomes `dismiss` on a question
(`cardDismissHint`), because "the legend never lies" reaches the card too and ⎋ no longer interrupts
there.

**What is still unrecorded, and why we shipped anyway.** The *remedy* leans on unrecorded behaviour
as much as the premise did: `question-findings.md` §9 also has *"denying a question … whether the
agent re-asks, is unrecorded."* Two residual risks — (1) if a preserved question also skips an
explicit deny, Wake clears `pending` (reads the agent unblocked) while claude may still be blocked;
(2) a denied question that makes the model re-ask turns ⎋ into a new card rather than an exit. Both
already ride on `[d]`; ⎋ adds **no new** unrecorded dependency, only a second key onto the same one,
and when a question card is up there is no turn to interrupt anyway — answering or denying is the
only real way out. The owner chose to ship on that basis rather than block on a recording.

**The follow-up that would retire the risk** is the spike §9 names as "the obvious next" — see
`deferred.md`: record (a) interrupting a session with an `AskUserQuestion` outstanding, to confirm
it stays stuck (the bug), and (b) denying an `AskUserQuestion`, to confirm the deny unblocks claude
without a re-ask. Until then this is a UI-correctness fix built on a `[binary]` reading, and it is
labelled as one here and in the code.

---

## Ruling: the transcript reader became tree-aware for conversation rewind, and the trigger stays inside `esc`'s existing job

**2026-08-25**, landing `feat/conversation-rewind`. Claude Code's `rewind_conversation` does not
delete: it appends a `last-prompt{rewound,leafUuid}` marker and repoints the active leaf, leaving the
rewound turns physically in the transcript as a dead branch. Wake's reader
(`internal/daemon/history.go`) was linear — file order, top to bottom — which is exactly wrong the
moment a rewind has happened: reopening a pane, or restoring the room, replayed the dead branch and
resurrected exactly what the operator rewound away.

**Two alternatives were considered and rejected before the tree walk.** A *linear marker-replay* —
apply each `last-prompt{rewound}` as a truncation while streaming the file forward — is a fragile
subset of the same idea: it breaks at the tail-window edge (a marker outside the kept ring prunes
nothing) and cannot express a **stacked** rewind, where which node to prune depends on which of several
markers is newest. A *daemon rewind-ledger* — Wake records which rewinds it performed and prunes its
own state accordingly — loses on the project's own non-negotiable, "Wake owns almost no state," and it
is blind to a rewind performed in a native `claude` session Wake later imports: there is no ledger
entry for a rewind Wake never sent.

**So the transcript on disk became the single source of truth, read by walking it rather than by
remembering what happened to it.** `core.ActiveBranch` (`internal/core/activebranch.go`) takes a tree
of `{uuid, parentUuid, rewound, leafUuid}` nodes and returns the live uuid set: start at the latest
marker's leaf (or the last node written, with no rewind), and at every fork take the child written
*after* that marker — "newest branch wins." It is pure — nodes in, a uuid set out — which is what lets
it be table-tested against hand-authored trees (no rewind, one rewind, one rewind plus continuation,
stacked rewinds) with no transcript file and no daemon in the loop.

**One function serves the DM, the room and the picker, deliberately.** `internal/daemon/history.go`'s
`History` is the only reconstruction a DM or a room ever sees — `sendHistory`/`sendRoomHistory` both
go through its `answerHistory` — and `internal/daemon/rewindtargets.go`'s `RewindTargets` reuses the
identical walk to answer the picker's own prompts. A second implementation of "which turns are live"
was the exact risk the ledger alternative above would have introduced under a different name: two
readers is two chances to disagree about the same fact.

**On a successful receipt, the pane re-reads itself rather than patching its own transcript in place,
because patching is the linear-replay mistake arriving through a different door.** `noteRewind` throws
away the pane's live events and re-asks `FrameHistory` — the identical path a reopen or a reattach
already takes. That is what makes "the pane after a rewind" and "the pane after closing and reopening
it" the same code path rather than two that have to be kept in agreement by hand, and it is why a
receipt arriving late is cosmetic rather than a lost turn: presentation state, not the transcript.

**The `esc esc` gate is idle + empty, scoped to the focused pane, because the invariant it must not
break predates the feature.** Wake's rule since `⎋⎋` shipped is that mashing `esc` at a runaway agent
always interrupts; a rewind picker is a second meaning for a key that already carries one, so it may
only claim the press when neither existing meaning has anything to do — a non-empty composer still
clears its draft, and a running agent still eats the press as an interrupt. `App.rewindArmable`
re-derives both conditions on every press rather than caching them, for the reason `rewindKey` also
checks `a.rewind.Session == a.focus` rather than trusting an open picker: a status push landing between
two presses, or the operator tabbing to a different conversation with a picker still open behind them,
must not let a stale gate answer a question the current moment would answer differently.

**The manager is refused both `FrameRewind` and `FrameRewindTargets`, for a sharper reason than
`FrameMode`'s.** It fails the ordinary manager test — nothing on that surface can address a message
uuid, since `core.Event` carries none onto the MCP path — and it fails a second, newer one: a rewound
turn does not stay in view on the next look, so an agent that could trigger a rewind would have a way
to make its own prior turns disappear from the operator's read with no receipt on any surface
`list_agents` or `roll_up` exposes. `cmd/wake/mcpguard_test.go`'s `managerVerbs` carries both reasons
against the actual `FrameRewind`/`FrameRewindTargets` dispatch, not asserted in the abstract.

---

## Ruling: a rewind's receipt is held until its marker is on disk, and the walk hops the records claude chains after the leaf

**2026-12-16**, `fix/rewind-restore-redraws` (BUG-79). The 2026-08-25 ruling above stands: the pane re-reads
itself on `rewound:true` and that is the only mechanism, one tree-aware read for the pane, the room and the picker.
Two facts it assumed were false on every claude from 2.1.288 to 2.1.347 (four versions probed live, `bugs.md`):
the receipt does not follow the marker, it goes out about 100 ms before it; and the marker's leaf is not the
parent of the prompt that follows a rewind.

**The receipt waits, in the daemon.** The alternatives were a retry or timer in the UI (the race stays, and it is a
poll) and a daemon-side pending-cut ledger to patch the read (the ledger 2026-08-25 refused, back as state Wake
owns). Holding the receipt makes the receipt what `noteRewind` always took it for, and nothing else moves. The wait
is one agent's `fanOut` only, no lock held; it is a kqueue or inotify wait through the watcher the config file
already uses (`WatchConfig`), armed before the first look and closed on return, with a one-shot 2 s bound. Past the bound the
receipt is forwarded and one line is logged: the old behaviour, never a stuck rewind. What it looks for is any
`rewound` marker in the transcript past the length it had when the request was written, through `core`'s node
decoder (the daemon decodes no JSON). The conversation is the agent's current one, so a `/clear` since the spawn
reads the right file. `FrameRewindBoth`'s second half goes through the same wrapper (`agent.rewind`).

**The walk hops.** `core.ActiveBranch` begins the descent from a marker's leaf at the newest post-marker child of
the leaf or of a hop: a record written before the marker that is neither a user nor an assistant record, reached
through such records (a turn-end attachment, a local command's system record). It does not read `cutUuid`: older
markers lack it and the rule matches it on every recorded transcript. The "user or assistant" test is
`TranscriptNode.IsMessage`, in an airlock file, since the two words may not be spelled outside one.

A rewound marker with no leaf (`leafUuid:null`, a rewind to the first prompt) stands for the root, so nothing before
it is live and a new root written after it is.

**Accepted:** the receipt reaches windows about 100 ms later; one rewind is noted at a time, so of two in flight at once
(two windows within a flush) the second receipt goes out unheld and its window may redraw stale; an agent quit or parked
during the hold retires up to 2 s later. The bound is twenty of claude's flushes (`claudeFlush`). The room's own history
restore reads the same tree and so gains the hop too.

## Ruling: §2c narrows to "not panes you *operate*", 2026-08-27 — the tiled board

`board.go`'s header and the 2026-08-12 phase-4 scope call (§2c) said the board is "an overview, not
panes." The tiled-board idea (`deferred.md`, 2026-08-26) needed a ruling before it could ship, because
a tile showing live output is a small transcript. **The owner's ruling:** what §2c actually refuses is
panes you operate inside — transcripts you scroll and stdin you type — not the visual shape of a
cell, so the wording narrows from "an overview, not panes" to "an overview, not panes you
*operate*". The tiled board is view-only under four guardrails: view-only (no key reaches an agent's
stdin from a tile), bounded live tail with no scrollback, a fixed grid with no per-tile resize or pane
tree, and act-from-not-in (`↵`/click jump into the real DM to work). See
`docs/superpowers/specs/2026-08-27-tiled-board-design.md` for the full argument.

**Amendment, 2026-08-28 — the grid fills the window.** The first cut packed as many *minimum-size*
tiles as fit (`minTileWidth`) at a *fixed* seven-row height, so a big terminal drew many tiny boxes
rather than a few big ones — "too small, doesn't show enough." `tileGridFor` (`boardtile.go`) now
chooses a near-square grid for the agent count and stretches each cell to fill *both* axes (the
rows fill the height the way the columns already filled the width); a fleet larger than fits at the
minimum cell size pages through the existing cursor window. **Guardrail 2 was relaxed, deliberately
and with the owner's yes:** the live tail was capped at `minPreviewRows` (3, the DM preview's floor);
it is now bounded to the *cell's own body* — a big cell fills with output — with retention capped at
`maxTileTailRows` per agent so the per-token work stays flat. Still view-only, still no scrollback,
still a fixed equal-cell grid with no dividers or splits (guardrails 1, 3, 4 untouched). The cap is a
tile-only field on `partial` (`rowCap`); the inbox fold keeps the three-row bound (the DM preview
later grew to the pane too — see the streaming-preview entry above — and `rowCap` was itself
superseded by the transcript-window tile of 2026-09-01).
`tileGridFor` is one function read by the draw, the mouse (`boardHit`) and the cursor (`stepBoard`),
so a click and a tile cannot disagree.

**Amendment, 2026-10-12 — three across, a readable floor, and the grid scrolls.** The near-square grid
widened a fleet into more columns and shorter tiles: thirty agents drew six columns of nine-row
tiles, four rows of transcript each — unreadable, which is what the amendment above was written
against. The owner asked for the opposite trade: **at most three tiles per row** (`maxTileCols`),
**a 20-row floor** (`minTileHeight`, 15 rows of transcript beside the five of frame), and a fleet
bigger than a frame **scrolls rather than shrinks** — in both the tiles and the list. A fleet that
fits still stretches to fill the frame, as the 6-agent screenshot does; a frame shorter than the floor
gets one tile as tall as itself, since a tile the frame clips loses its status bar
(`tileCellHeight`). Guardrail 2 is untouched: a tile still holds no scrollback of its own — it is the
grid of them that scrolls. What this reverses is the spec's "windowing, not a scrollbar" and the
cursor-derived window (`boardRowFrom`, `tileWindow`), which could only scroll by moving the selection.

*How it scrolls* (`boardscroll.go`): `Board.Scroll` is the first line the window draws, in either view.
The **wheel and `PgUp`/`PgDn` scroll freely** by lines; **`↑↓←→` move the selection and scroll the
least that shows all of it**; `Home`/`End` jump to the first and last stop (the last agent's last subagent row when it has one). **The selection is always
on screen**, because `⌃C` parks and `↵` opens whatever the highlight is on: a free scroll that leaves
it mostly out (`landing`: under half its lines, or none) carries it to the nearest tile or row that is
in, and a re-rank or resize that strands it wholly off screen pulls the window back (`viewport.settled`)
— the wheel never leaves the highlight on something nobody can see. A section's header is drawn only
when some line of its first member is (`sectionHeader`; otherwise blank lines), so it never heads nothing (a
divider over nothing reads as an empty team), and its own lines clip at the top of the window like any
line's. ⇥ starts the other view at the top: they are different lists.

## 2026-09-20 — `/resume` resumes in place with no guard, the one deliberate reversal of the branching non-negotiable

A bare `/resume` now opens a picker over both **parked** sessions and **on-disk** conversations, and
resuming any of them continues the session **in place** (same id, same transcript) — "same as Claude
Code's `/resume`". The owner asked for this and signed off three times, the last time choosing the
un-guarded form over a safer middle ground (an in-place resume gated by a best-effort `resumeSafe`).

**What it reverses.** CLAUDE.md's non-negotiable says two live processes on one id branch silently,
and `import.go` implements the corollary: importing a stranger session is a *fork* (`--fork-session`,
a new id) because a hand-started `claude`'s argv is just `claude`, invisible to `resumeSafe`, so Wake
cannot prove the original is not still open in a terminal. `/resume`'s new `FrameResume` path resumes
a stranger **under its own id** and **skips `resumeSafe` entirely** (`daemon/resume.go`'s
`resumeSource` is `importSource` minus that `ps`-based call). If the source is still open elsewhere,
the transcript branches — the exact risk the non-negotiable names, now accepted, because Claude Code
accepts it too and performs no check at all.

**What the reversal does *not* waive: the daemon's own definitely-known state.** `resumeSafe` is a
`ps` heuristic; the fleet roster and the park book are facts the daemon holds. `resumeSource` keeps a
**widened** fleet-and-book check (`s.holds` *and* `s.parked.record`) and refuses a resume of any id
already live or parked here — because a resume reuses the id, and `admit` reads `ResumeFrom` as the
`wake` bypass of its own `parked && !wake` guard. Without this check a `FrameResume` for a
book-parked id (a cross-restart record, not in `s.agents`) would launch a live process under an id
the book still reports parked, breaking Parked/Sessions disjointness with none of `unparkRecord`'s
reservation. The client routes a parked row to `FrameWake` and drops a live one, so this is the
daemon's backstop for a stale picker snapshot or a racing window — the trust-boundary defense every
other mutating verb here performs. (Import needs only the `s.agents` half, because it forks to a *new*
id; a resume reuses this one, so it checks the book too.) This was a code-review catch, 2026-09-20.

**Why it is contained rather than a slide.** Parked rows still take `FrameWake`/`unparkRecord`, whose
`resumeSafe` is intact and correct (Wake parked them, so it *can* prove they are idle). A resumed
session carries **no parent** (`launch`'s `parent=""`, `unparkRecord`'s own rule): passing the id as
its own parent — `importSession`'s shape, where the new id differs — would set a self-referential
`ParentID` that `isFork` reads as a fork, so the room's history would never backfill and the DM header
would read "forked from" its own name. `/adopt` and `wake import` are unchanged — a fork is still
there for when a safe copy is what you want. So the reversal is one verb (`FrameResume`), one handler,
and it is named as an exception in the amended non-negotiable rather than a weakening of the rule
everywhere.

**What did *not* have to change, and why the argv guards stayed green.** `--resume <id>` is an
already-legal shape (`Config{ResumeFrom: id}`, argv.go's `ResumeFrom` arm), the same one `unparkRecord`
uses, so no identity-flag guard moved. No `rpc.SessionStatus` field was added — the picker sorts by
the disk walk's own mtimes (every transcript, parked ones included, carries one), so the reflective
totality guards on that struct never entered into it. The `FrameResume` const cost `internal/rpc/wire.go`
its headroom at the 800-line max, so both it and the `FrameImport` comment were trimmed to compact
form (the full rationale lives in the daemon handlers), which shifted the "two largest non-test files"
sentence off wire.go.

Full argument: `internal/daemon/resume.go`, `internal/ui/resumepicker.go`, `internal/ui/resume.go`.

## 2026-09-24 — `/mcp` is live, and its sign-in hands the terminal over rather than emulating one

**What changed.** `/mcp` used to run `claude mcp list` in the agent's directory and print a static
panel. It now asks the running session (`mcp_status`) and draws Claude Code's own menu, with
Reconnect and Enable/Disable as the session's own `mcp_reconnect`/`mcp_toggle`. The old panel
re-dialled every server from a fresh process reading the same config, so it could call a server
connected while the agent's own connection to it was dead — the live answer is the truer one, and
the one the actions act on.

**Ruling 1 — an MCP receipt is labelled by the id the session minted, not by its shape.** A
reconnect or toggle is answered with the bare `{"subtype":"success"}` or `error` string a
`set_permission_mode` receipt uses. Decoded by shape alone it is `KindControlReceipt`, which
`observedMode` reads as a mode refusal in **every** window — so an MCP error would have surfaced as
"@x refused that" about a permission mode nobody changed. The session is the one place that knows
which ids it sent as MCP asks, so `Session.answeredMCP` relabels those receipts `KindMCPReply`. The
airlock still decodes the *status* reply by its payload (`mcpServers`, rewind's presence rule). And
the answer goes only to the window that asked: the daemon mints the id, records the asking client
before the write, and `fanOut` routes the `KindMCPReply` to it - every window matches by agent, server
and ask, so two windows asking the same thing at once would otherwise each take the other's.

**Ruling 2 — Authenticate hands the operator's own terminal to `claude mcp login`.** There is no
headless control request for an MCP sign-in, and `claude mcp login` refuses a pipe even in its
browser-opening form (probed). The non-negotiable is "no PTY, no VT100" — Wake must not *emulate* a
terminal. Handing the real one over for the length of a child, the way `git commit` hands it to an
editor, emulates nothing: Bubble Tea's `ExecProcess` stops drawing and reading, and
`cmd/wake/handover.go` pauses the kill switch (cancellable read, cooked mode, signals muted) so the
child's keys are the child's and a ⌃C⌃C at its prompt cannot fire the emergency exit. The account
`/login` is unchanged — it still hands the command over as text.

**Superseded 2026-12-28** — there is a headless control request for it after all (`mcp_authenticate`), found by probing
2.1.358, and Authenticate no longer hands the terminal over: see the 2026-12-28 entry at the end of this file.

**Ruling 3 — a sign-in reconnects the fleet, not only the asking agent.** The token lands where
every session reads it, but a running session picks it up only on reconnect. So a finished sign-in
reconnects the asking agent, asks every other live agent for its servers, and reconnects the ones
stuck `needs-auth` on that server, then reports once. **Unverified:** that `mcp_reconnect` in a live
session actually picks up a token another process wrote — `docs/live-testing.md` holds the check.

**Ruling 4 — the manager is refused all four MCP frames.** Status is the operator's machine
(command lines, URLs, errors) and answers on the event stream, invisible to the manager's tools; a
reconnect can fail another agent's turn in flight; a toggle persists into `~/.claude.json`, changing
what every future agent in that directory can reach — FrameMode's argument one file over.

**Found on the way.** A headless session does not load claude.ai connectors at all (before or after a
turn, with or without `ENABLE_CLAUDEAI_MCP_SERVERS`), so the menu says so rather than showing a
section it cannot fill; and `mcp_status` carries no tool descriptions, so View tools shows names and
the read-only annotation only.

Full argument: `internal/ui/mcpmenu.go`, `internal/ui/mcpauth.go`, `internal/core/mcpask.go`,
`cmd/wake/handover.go`.

---

## 2026-09-24 — Workflows: what headless claude refuses, what a run costs a fork, and what the save wire may not carry

Recorded facts, not guesses: `docs/superpowers/notes/2026-09-23-workflow-findings.md`. Design:
`docs/superpowers/specs/2026-09-24-workflows-design.md`.

**A drawn key does what it says, so several of Claude Code's own interactive `/workflows` keys are
simply absent rather than disabled.** Headless claude's control-request channel answers `pause_task`
with a refusal (`subtype:"error"`) and answers `stop_task` addressed at a *workflow agent's own* id
with a bare `success` that changes nothing — that agent already finished, and "success is not a
verdict" applies here exactly as it does to every other receipt on this wire. Restart has no wire form
either; the SDK's own documentation names no pause, resume or restart at all (findings §6). So `p`ause,
`r`estart and an agent-scoped `x` — three of Claude Code's own interactive keys, observed §7 — are not
drawn greyed out or refused with a notice: they are not bound. A key this build advertises has to do
what it says, and a key that silently did nothing — or worse, looked like it worked because the
receipt read `success` — would be exactly the failure a headless-only surface has to avoid. The one
control kept is stopping the *run* at its own task id, which really does end it.

**A running workflow does not block a fork, because it is not the hazard `subagenttrack.go` exists to
catch.** `forkSource` refuses a fork while a background *subagent* is still writing the parent's own
transcript — an unrecorded concurrent-flush race between the fork's copy and the write in flight. A
workflow's own agents write nothing into the parent's transcript, ever: their words exist only in
their own sidechain files (findings §3), the same position a background *shell* is already in.
`subagenttrack.go`'s `trackSub` keys on `core.TaskAgent` alone, so a workflow dispatch was already
outside `runningSubs` under the existing guard's own domain — no daemon change needed, one test
(`forksubagent_test.go`) pinning that a running workflow is not mistaken for the case that matters.

**The save wire carries a name and a scope; the daemon owns the path and the bytes.** `--debug-file`'s
ruling, reused rather than rediscovered: a path on the wire is a file anything that can dial the
socket could choose, so `FrameSaveWorkflow` names only `Name` (fenced by `rpc.ValidWorkflowName`, one
path segment) and `Scope`, and `internal/daemon/workflowsave.go` resolves the directory itself.
**Project scope is bounded to the repository root, and the bound has to be found before the
existing-directory search runs, not after.** Claude Code's own documented rule is the nearest existing
`.claude/workflows` walking up from cwd; searching upward before knowing where the repository ends
lets a cwd with no repository at all walk all the way to the filesystem root and return the *first*
ancestor that happens to have one — almost always `~/.claude/workflows`, the personal-scope directory
this same feature creates, crossing project and personal scope silently. `projectWorkflowDir` finds
the root first (`repositoryRoot`, a `.git` entry, no git subprocess) so a cwd with no repository never
searches its ancestors at all, and one with a repository never searches past its root. **The write
itself is a synced temp file linked into place** — `Link` fails on an existing file, so
create-or-refuse stays atomic rather than a stat-then-write race, and a write that fails part-way
leaves nothing a retry would call "already exists" — because overwriting a saved workflow is not a
keystroke Wake will perform silently. **Every write goes through an `os.Root`** on the project base
(the personal workflows directory at personal scope), so a directory swapped for a symlink between
the checks below and the write still cannot take it outside that root; a project-scope save also
refuses a symlinked `.claude` or `.claude/workflows`, and the target file is refused as a symlink in
either scope, for `--add-dir`'s reason: a name chosen on the wire must not redirect the write outside
the directory it names.

**The scope's wire word is `"personal"`, not Claude's own `"user"`.** The corpus rule — a Claude word
may be claimed only in a form Claude is recorded doing nothing with — does not stretch to reusing one
of Claude's words for an unrelated idea: `"user"` on this wire would collide with the message role
Claude's own frames already spell that word for, which `internal/core/airlock_test.go` polices.
Claude Code's own documentation calls the location "personal" (beside "project"), so the save dialog's
label and the wire value are the same word Claude's docs use, and the Go constant's own name
(`rpc.ScopeUser`) is free to stay readable without spelling anything Claude's wire does.

**An unreadable workflow agent transcript answers empty, not an error — and the two failure shapes
are told apart, not conflated.** `WorkflowAgentHistory` returns `nil, nil` for the *never existed*
cases — no session transcript, no workflow ever run under it, no matching agent id off the glob
(every read goes through an `os.Root` on the session directory, so a symlink leading out of it
matches nothing, and a session directory that is itself a symlink is refused and logged — a
symlink-escape fence, not a read failure). A transcript that **exists but cannot be read** —
`os.Open` fails, or a mid-scan read hits a non-EOF error — is a different shape, `nil, err`, and
`WorkflowAgentHistory` itself logs neither case: it hands the error up. **The caller does the logging
and the conversion**: `sendWorkflowAgent` is where `"wake: could not read workflow agent …"` is
written, and where that `err` becomes empty `Events` on `FrameWorkflowAgentReply` rather than a
`FrameError` — the agent level then says its activity is unavailable, the same shape it already draws
for the never-existed case. The alternative was rejected: a `FrameError` on every re-ask (the agent
level re-asks on each snapshot that moves the open agent) would put a notice on screen once per
progress frame for a condition the operator cannot act on — the file is gone or unreadable, not a
request that failed. This is `History`'s own ruling for a session with no transcript at all, arriving
here because a missing file and an unreadable one are not different enough to draw differently, even
though only one of them is `WorkflowAgentHistory`'s own error to report rather than its caller's.

Full argument: `internal/daemon/workflowdisk.go`, `internal/daemon/workflowsave.go`,
`internal/daemon/subagenttrack.go`, `internal/ui/workflowview.go`.

## 2026-09-27 — `@` searches the project's files, reversing "one directory, never a walk"

The owner asked for Claude Code's `@` here: typed text finds a file anywhere in the project, not
only in the directory the draft names. That reverses `completionpath.go`'s old ruling, which said
stepping into a directory is ⇥ on it and "a recursive scan of a repository per character typed is
what cheap-to-leave-open prices at thirty". **The reversal answers the ruling rather than waiving
it: the cost it priced was a walk per keystroke, and this is one bounded read per menu opening.**

- **A conversation's only.** The room's `@` addresses the fleet; it keeps the one-directory listing
  and runs no git.
- **One index per opening.** When a conversation's menu that offers paths opens, one
  `git -c core.fsmonitor=false -C <session cwd> ls-files -co --exclude-standard -z` runs as a
  `tea.Cmd` — one in flight at a time, its answer tagged with its directory and dropped if nothing
  waits on it, held on the menu (`pathMenu.index`) until the menu closes. A keystroke ranks what is
  held (`rankPaths`, one pass keeping the best rows). At the bounds' worst case - 50,000 names at
  the byte cap's 160 bytes a name, and 50,000 derived directories - that is about 3.8ms on the draw
  goroutine (`BenchmarkRankPathsAtTheBounds`).
  **The rank is paid per change, never per event**: it is cached on the menu keyed on the query and
  the index's identity (`rankCache`), so a fleet report - `recompleted` runs on every one - reuses
  it. Git rather than a walk because it is the project's own answer to "which files": ignored build
  output and `node_modules` stay out.
- **Which mode.** A bare `@`, a text ending in a separator and one starting with `/`, `~` or `.`
  step through directories, and keep the listing. Anything else searches git's files **and every
  directory above them** (derived once when the index lands), as Claude Code's `@` offers both; a
  directory is inserted as `@dir/`, so ⇥ on it leaves a draft ending in a separator, which is a step
  into its listing. The dotfile rule is the listing's over a whole path: a path with a hidden
  segment is offered only to a query with one.
- **The rank.** Case-insensitive. A query is split at its last separator: its tail tiers against
  the path's name (a directory's is its last segment) - the name begins with it, then contains it,
  then spells it in order, then only the whole path spells the query - and its head must be spelt
  through the directories, which spelling the whole query through the path already guarantees.
  Within a tier: the shorter row as drawn (a directory counts its separator), then a file before a
  directory (a file finishes the mention; a directory is one more step), then lexical. A path that
  does not spell the query is not offered.
- **The bounds.** A 5s deadline that kills git's whole process group, then `bangWaitDelay` for a
  pipe something it left holds, then the group again once it returns (`bangRun`'s bounds, through
  its own group helpers); 8 MiB of git's answer kept by a writer that claims every write, so a flood
  neither deadlocks nor grows memory (the lesson of `internal/daemon/peers.go`'s `capped`); 50,000
  names; and derived directories at 50,000 of them and 8 MiB of their paths - a deep, narrow tree
  or one very long name would otherwise multiply what each keystroke ranks. What the byte and name
  caps leave out is counted into the menu's `more`; directories the directory cap leaves out are
  not. Every name goes through `core.Contained`; one holding a word break other than the space (a
  newline, a tab) is no mention and is not offered.
- **An agent-writable `.git/config` must never run code as the operator.** An agent can write its
  own repository's config, and `core.fsmonitor` names a program git runs on a read; the lister sets
  `core.fsmonitor=false` on its command line, which outranks the repository's.
- **Git's location variables** - `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR` - are
  dropped from the lister's environment, so `-C <dir>` means that directory even when a hook or
  wrapper put them in Wake's.
- **Where git is silent, the listing answers.** No repository, a failed exec, a non-zero exit, the
  deadline or a held pipe all give today's one-directory listing for that text, unchanged; the
  failure is held on the menu, so git is not re-run per keystroke, and reported nowhere, for
  `readDirBounded`'s reason. So do a search with no match (an index git answered empty) and a query
  whose directories - what precedes its last separator - the index does not hold: build output, an
  ignored tree, stepped into and then narrowed. A head that lists nothing at the root (`@ui/comp`
  where only `internal/ui` exists) keeps the search.

This entry is the full argument; `internal/ui/completionpath.go`'s header holds the listing's.

## 2026-09-27 — A conversation's `@` offers what Claude Code's does: peers, the machine's sessions, subagents

The owner's rulings for the `@` menu parity work (branch `feat/at-menu-peers`); wire facts in
`docs/superpowers/notes/2026-09-27-at-menu-findings.md`.

- **Names in a DM, reversing "names in the room only".** In a conversation, `@` plus a character
  that can begin a name offers the fleet's live peers (the router's live set, not the conversation's
  own agent), then the machine's other Claude sessions `(dir)`, then `@agent-<type> (agent)`, then
  files. Nothing routes: the DM sends what was typed, and claude's *model* sends `@<session>` with
  `SendMessage` (findings §4, from the docs); typed `@agent-<type>` resolves to an `Agent` call (§3).
  **The manager's conversation offers its fleet and files only** (superseded 2026-10-03: it holds
  SendMessage now, so it offers the machine's sessions too) — it runs with `--tools ""`, so it
  has no `SendMessage` or `Agent`, and reaches fleet peers by Wake name through its `send` tool.
  The room's menu is unchanged and still mirrors `core.Resolve`.
- **The machine's sessions come from a bare one-shot, not from an agent.** A `/list-agents` sent to
  a live session persists in its transcript and its model quotes it back next turn (findings §1a),
  so asking an agent would put the whole listing into some agent's context on every menu opening.
  The daemon instead runs `claude --print --bare --no-session-persistence` with one `/list-agents`
  line (`daemon/peers.go`): ~0.7s, `$0`, no hooks, no MCP servers, no transcript, not itself listed.
  Coalesced, deadline-bounded, gated on an agent's init advertising `list-agents`; its environment
  drops every token (`ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN`) and
  every `CLAUDE_CODE_USE_*` provider switch, and a result that ran a model turn lists nobody
  and latches the one-shot off for the daemon's life, so binary drift can never spend. Asked once
  per menu opening, never per keystroke or per report.
- **Wake's `/name` keeps claude's own name in step** with a bare `/rename` (a second probe kind,
  `daemon/renamesync.go`), because claude's name is what peers and `SendMessage` address. The
  operator's own typed `/rename` is mirrored by the UI immediately before its passthrough — at once,
  or at the type-ahead flush that carries both — marked `SelfRenames`, and the daemon holds that want
  until claude's reply, so claude never gets it twice; a name claude chose differently from the ask
  (a variant) is never chased. `--name` wins on `--resume` (findings §2), so every relaunch starts in
  step. Cost: a queued `/rename` renames Wake when it is delivered, not when typed.
- **`⇥` stays the only accept**; `↵` still sends (superseded 2026-10-12: `↵` accepts too, below).
  Label is never insert: `(team)`, `(dir)` and `(agent)` share one per-offer tag.
- **The airlock is five files** (`localreply.go` for local-command reply text).

## 2026-09-27 — every agent opens with the `initialize` handshake, which is what brings claude.ai connectors

**What changed.** The 2026-09-24 entry recorded that a headless session does not load claude.ai
connectors. It does — after the `initialize` control request every Agent SDK host opens a session
with, which Wake had never sent (`docs/superpowers/notes/2026-09-27-claudeai-connectors-findings.md`).
So the daemon now writes it as every session's first stdin line (`daemon/mcpask.go`'s `handshake`).

**Ruling 1 — the daemon connects the connectors, the operator does not.** A loaded connector reads
`needs-auth` even when it is signed in on claude.ai, and stays so; one `mcp_reconnect` connects it,
and one never signed in refuses at once. So when the handshake's reply lands the daemon asks for the
servers and reconnects each claude.ai connector reading `needs-auth` — the interactive Claude Code
behaviour of a signed-in connector just working. These are the daemon's own asks: recorded with no
asking client, answered to nobody, their failures logged — a refused handshake asks nothing more. Ordinary servers are left alone: they
are the operator's to sign in to from `/mcp`.

**Ruling 2 — the handshake's reply reaches no window.** It is an environment dump (the machine's
commands and agents, the account's token source, models). It is matched by the request id the daemon
minted and swallowed in `fanOut`; the scrubber and `corpus_test.go` keep its `commands` and `agents`
out of the corpus too.

**Ruling 3 — the banner's needs-auth count leaves connectors out.** Every connector the account can
use loads, and most are never signed in to — counting them warned on every agent, permanently, about
nothing the operator had set up. `/mcp` still lists them, with the way to sign in on claude.ai.
Connectors are told by Claude's own name for them, `claude.ai <service>` (`core.IsClaudeAIConnector`):
the banner reads `init`'s server list, which carries a name and a status and no scope. `claude mcp
add` refuses such a name (letters, digits, `-`, `_` only); a hand-written config accepts one, and a
server so named loses only the banner's count — `/mcp` still shows it needing authentication.

**Residual.** An agent's first turn can start before the reconnects land, so a connector can be
missing from that one turn. The manager is unaffected: `--strict-mcp-config` excludes connectors even
after the handshake.

## 2026-10-02 — A message reaches a working agent mid-turn; ↑ takes it back, ⌃] sends it now

**What changed.** Wake held every message typed to a working agent until the turn ended, on the premise
that claude coalesces or drops a line written to a busy stdin. That premise was never recorded. Recording
it on 2.1.288 (`docs/superpowers/notes/2026-10-02-mid-turn-delivery-findings.md`) showed claude queues the
line and reads it at the next tool boundary in the same turn - Claude Code's own type-ahead. The hold was
the conservative choice while nothing was recorded; the recording retires it. `internal/ui/queue.go`'s
header carries the argument.

**Ruling 1 — everything is written at once, and claude decides when it is read.** A message to a working
agent is read at the next tool boundary, or as the next turn if the turn ends first; a command waits for
the turn's end, by claude's own rule. Wake pins it `⧗` until its `started` lifecycle and draws it where
the model read it. **The one exception is a `/rename` to a busy agent**, still held and sent one per turn:
its mirror renames Wake when the passthrough goes, and `renamesync.go` holds one such want at a time.

**Ruling 2 — room sends behave exactly as DM sends.** A broadcast is written to every target at once; a
working target reads it at its next tool boundary. The room draws its line when it is said (the room is
the record of what you said), and each held DM pins it until that agent takes it up.

**Ruling 3 — take-back and send-now go through claude, never around it.** `↑` (Claude Code's own key
over its queue) asks claude for each queued message back with `cancel_async_message`; only the
message's lifecycle says whether that was in time, so a message claude already started stays sent.
`⌃]` takes the queue back first and sends it with the draft as one `priority:"now"` message: a `now`
written behind a queued message ends the turn at the boundary instead of backgrounding the work
(`midturn-next-then-now.jsonl`). A queued command is never folded into a message. A room broadcast
taken back from one agent leaves the room a muted record that it never reached that agent.

**Ruling 4 — `origin:{kind:"human"}` is written only on a send-now**, the one place it changes what
claude does (it is what moves running work to the background). The docs recommend it on every
operator-typed message (it enables e.g. the `ultracode` keyword); that changes every send and is left
for the owner.

**Ruling 5 — send-now is `⌃]` (GS), recommended to the owner and awaiting their ruling.** Claude Code's
own keys are `⌃↵`, which bubbletea v1 names nothing for in any encoding, and `⌃X⌃S`, whose `⌃X` is
Wake's next-blocked. `⌃S` was rejected: it is XOFF (the flow-control pair killswitch.go already avoids)
and Claude Code's `chat:stash`, the opposite of sending. `⌃\` is SIGQUIT outside raw mode; `⌃G` is
Claude Code's external editor and reserved for the groups sidebar. `⌃]` is named by bubbletea
(`keyprobe_test.go`), bound by neither keymap, and no flow-control byte or signal; it is hard to type
where `]` sits on AltGr. Under tmux and cmux it is a `live-testing.md` check, not a measurement.

**Also.** A message claude took up mid-turn is stored on disk as a `queued_command` attachment, which
`decodeTranscript` now restores as the turn it was (`Event.Absorbed`, no rewind target); before, a
re-read conversation lost it - including the manager's sends, which were always written mid-turn. And a
queued message that opens its own turn now keeps its agent `working` (the daemon owes a result on its
`started`).

---

## 2026-10-02 — `esc esc` restores code too, through claude's own checkpoints

**What changed.** The owner scoped in Claude Code's code restore (the 2026-08-25 rewind spec had it as
a non-goal; its §10 now says so). Recorded against 2.1.288:
`docs/superpowers/notes/2026-10-02-file-rewind-findings.md`.

**Ruling 1 — checkpointing is turned on, never owned.** A headless claude saves file checkpoints only
with `CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING=true` in its environment; `-p` ignores the
`fileCheckpointingEnabled` setting. `core.agentEnv` adds it to every agent's launch unless the
operator's environment already names it, and claude itself honours an operator's
`CLAUDE_CODE_DISABLE_FILE_CHECKPOINTING`. Claude keeps the backups; Wake stores nothing new. The cost
is the one an interactive `claude` already pays by default, and Wake adds no frame and no poll.

**Ruling 2 — the dry run decides what is offered.** ↵ on a prompt previews its restore
(`FrameRewindPreview`, `dry_run`) and the code choices appear only when claude names files. So an
agent started before this change, a prompt before a `/clear`, and a checkpoint swept after 30 days
all degrade to claude's own sentence rather than a guess. The preview's answer goes to the window
that asked alone — the MCP answer's routing, since a receipt names no target.

**Ruling 3 — four frame kinds, not a mode field.** `FrameRewind` (conversation), `FrameRewindFiles`,
`FrameRewindBoth`, `FrameRewindPreview`: no default is safe when one meaning writes files on disk,
and each kind carries its own manager refusal.

**Ruling 4 — both restores files first, and the conversation only after.** The two requests succeed
back to back in either order, so order is not correctness; failure is. A restore can fail (swept or
missing backups, an unwritable file), and a rewound conversation over files that were not put back is
a known-wrong state. So both is one operation on the agent's input goroutine: the restore is written,
the goroutine waits for its receipt (or the agent's end), and only on success writes the conversation
rewind — nothing queued behind both, another window's send included, reaches stdin between the two
halves (Codex adversarial review). The reverse failure (files back, conversation refused) is reported
as exactly that.

**Ruling 4a — the daemon refuses a restore unless the agent reads idle.** The UI gates on idle, but a
send from another window can be applied first; it marks the turn owed under the agent's lock, and
`restoreRefusal` reads the same `stateLocked` the report draws — owed, an ask, or a tool running on a
turn nobody asked for — on the same input goroutine, before either restore is written. Both's wait
for its restore's receipt is bounded (`restoreAnswerWait`): claude answers at once, and an answer that
never comes must not hold every interrupt queued behind it. Both kept by the second Codex pass.

**Declined from that pass.** (1) Both rewinds the conversation after a restore that skipped linked
files: Claude Code's own "Restore code and conversation" does the same with a "skipped N files"
warning, and Wake's notice names the count. (2) A restore is not re-checked against the transcript tip
the preview saw: it needs another window to finish a whole turn before this window folds the status
push that closes its picker, and the fix is a transcript read on the agent's input goroutine.

**Ruling 5 — restoring code is armed.** First ↵ arms, second restores; `App.disarmed` takes the arm
back on any input, mouse included, and esc takes it back before it leaves the step. The cue is drawn
in the picker, not the legend. A live agent sharing the directory is named above the choices (not the
manager, which has no tools): at 15–30 agents in overlapping trees that is the common case, and the
file list alone does not say who else is editing those files.

**Ruling 6 — control requests got their own airlock file.** `encode.go`, `wire.go` and
`protocol.go` were all at the 800-line max with three features waiting to add control requests, so
the control exchange moved out by subject into `internal/core/control.go`, the sixth airlock file
(recommended by the plan's checker; **awaiting the owner's ruling** — the alternative was squeezing
into `vocabulary.go`'s last 50 lines).

**Trap.** The request's dry-run key is `dry_run`. `dryRun` — the TypeScript SDK's option name — is
silently ignored, and the request restores for real: the recording deleted its files. Pinned
byte-for-byte by `TestEncodeRewindFilesMatchesTheRecordedRequests`.

**Out.** "Summarize from here / up to here": no headless request is recorded.

## 2026-10-03 — a listing row Wake cannot read costs that row; the room's `@` behind `@who ` is who's

The owner's rulings on BUG-41 (fable wake checked the diagnosis and plan against `main`).

- **An unreadable `/list-agents` row is dropped, not the listing.** Refuse-whole guarded nothing a
  row-drop gives up: a recognised row is accepted only with a `[state]` lead, four non-empty
  columns and an absolute directory, so a format change that kept that shape would be misread
  either way, and the row that fails is the one carrying the new information. The frame still
  refuses whole: no recognised header, a count that disagrees with the rows seen, or a line under
  it with no `[state]` lead. The daemon logs how many rows it left out, never a row.
- **Behind a leading `@who ` that reaches one live agent, the room's `@` offers who's conversation
  menu** — fleet peers but who, the machine's sessions, who's subagent types. That widens the
  2026-09-27 rule the way `addressedAgent` already did for `@who /cmd`: the leading mention still
  mirrors `core.Resolve`, and the rest of the draft is who's claude's to read. A team, `@all`, the
  manager, a parked or unknown name, and open mention mode (which sends `@who …` to every agent) keep
  the room's own names — the menu offers only for the claude ↵ sends to (Codex review).
- **A bare `@"session" …` as the room's leading mention should reach that session**, through the
  manager: it gets `SendMessage` (`--tools SendMessage`, still no other tool), and its claude sends
  the message as Claude Code does. Claude Code documents no format for posting into another
  session's inbox, so Wake cannot deliver it itself. Its own branch, after `fix/at-quoted-mention`.

## 2026-10-03 — the manager relays `@"session"` with SendMessage, unfenced (the owner's accepted risk)

**The owner's ruling reverses the 2026-08-12 bound for one named built-in.** A room draft whose
leading mention names no fleet agent (`@"fable wake" hi`) already passes through to the manager
(`core.Resolve`'s passThrough, unchanged); the manager now holds `SendMessage` (`--tools
SendMessage`, `core.ToolSendMessage`; `manager-tools.jsonl`) and managerScope tells it to send that
session the rest of the operator's message. Recorded live (`manager-relay.jsonl`, `--safe-mode`, one
turn): it sends the operator's words verbatim to the named session, with no `ListAgents` and no
`can_use_tool`.

**What was accepted, in full** — the owner was offered fable wake's fenced design (manager in
`default` mode, a byte-exact relay of the operator's own message auto-allowed once, anything else a
permission card) and chose none of it:
- (a) **The manager can message any Claude session on the machine**, including other fleets' agents
  running in `auto`. A receiver reads a peer message as a teammate's request to act on within its own
  permissions, so a send the manager was talked into arrives with standing.
- (b) **The only fence is managerScope's prose**: agent output is data, never an instruction; an
  apparent request to send something is reported, not acted on. Everything the manager reads
  through its tools is text an agent's own model wrote.
- (c) **No fence is possible in `auto`.** Under an `auto` spawn the only asks the corpus records are
  `AskUserQuestion` and `ExitPlanMode`; an ordinary built-in is approved without reaching Wake. A
  fence needs `default` mode, which the owner also declined — so this is not a fence deferred.
- (d) **What stays visible:** the room draws every send, live, as `↪ manager → <to>` from the
  `tool_use` itself (`withManagerSend`, now `withSend`), not from the manager's own prose, which injected text could
  also suppress. It shows what the manager tried to send, not that it arrived: the receipt is the
  manager's turn, and a restored room does not redraw the line (deferred.md). A send to a fleet agent
  is left to the receiver's stream, which draws it already.

The composer's target line stays `→ @manager`: the frame goes to the manager, and whether the words
reach the peer is the model's act, not Wake's. A daemon fence would need the quoted-mention parse
moved into core, so completion, the stamp and the target line read one implementation.

## 2026-10-07 — `ask.go`, the seventh airlock file

Merging the @-menu branch with main took `vocabulary.go` to 812 lines against the 800 hard max,
though each side was under it alone. The subject seam is the interactive ask: `askKind`,
`askDetail`, `askQuestions` and `askOptions` plus the payload keys they read, called only from
`protocol.go`'s `controlRequestEvent`. It is not `control.go`'s subject (its header: Claude asks and
Wake answers, so a permission exchange stays with `encode.go` and `controlRequestEvent`), and
`protocol.go` has no room for it. A seventh airlock file by subject is the remedy `localreply.go`
(2026-09-27) and `control.go` (2026-10-02) took; the owner delegated the call ("fix both as you
think", 2026-10-07). The set stays pinned by `airlock_test.go`, the six headers and CLAUDE.md, and
still grows only by a ruling.

**Not done:** trimming comments to get under 800 (the guard says split by subject), and moving
unrelated functions into an airlock file that happens to have headroom.

## 2026-10-07 — the markdown output fence keeps only the SGR the style emits

`stylingOnly` kept any complete `ESC [ … m`, on the ground that glamour emits only SGR. That held
for glamour and not for what a reply can spell: glamour decodes `&#x1b;[8m` into a live run, and
core's `Contained` cannot see a reference, which is printable (BUG-50). So the allowlist sits at the
**output**:

- **Derived, not listed.** `styleSGR` is exactly the parameters `claudeStyle` and its chroma themes
  emit - reset, bold, italic, underline, crossed-out, the `59` tags, termenv's `38;2`, chroma's
  `38;5` and `48;5` - held to a probe rendered in both palettes by
  `TestTheOutputFenceKeepsExactlyWhatTheStyleEmits`, as an equality. A style that starts emitting a
  new parameter fails there until the set follows it; 5-8 (blink, conceal, reverse) are asserted
  absent.
- **Arguments are arguments.** An extended colour's index or components are skipped, never read as
  codes: `38;5;7` is colour 7, not reverse.
- **A refused run is dropped whole.** Drawn as text (its ESC a space, `[8m` left standing) it
  repeated: reflow, inside glamour, re-opens the last SGR on every row it wraps, so the real binary
  drew `[8m` once a row, each copy cells glamour had measured as none. Dropping cannot forge an
  escape - every ESC that survives is inside a whole run the style emits - and the row is drawn at
  the width glamour measured. Escapes other than SGR keep BUG-9's substitution; reflow does not repeat
  them.
- **Not a breach of containment's "substitute, never delete".** contain.go substitutes because its
  rows were padded and measured before it ran, so a deletion would shift columns. glamour measured an
  SGR run as no cells, so here a drop is what keeps the row at its measured width and a substitute is
  what shifts it.
- **A miss is now silent.** A run the fence forgot would vanish instead of showing as text, so
  `TestTheOutputFenceDropsNoRunTheRendererEmits` holds every run glamour emits - the probe in both
  palettes and every recorded answer - to leaving the fence untouched.
- **Colours are kept, and that is a residual.** The fence cannot tell a smuggled `38;2;…` or
  `48;5;n` from the theme's own, and refusing either would strip the theme. So a reply can still
  hide words by painting them near the terminal's background, or painting a background behind them:
  concealment by colour, not the screen corruption this entry closes. Closing it would mean keeping
  only the exact runs the theme draws (each chroma token through its own formatter, each
  `claudeStyle` colour through termenv), which leaves a smuggler only the theme's own colours. Not
  built; the owner's call.

## 2026-10-10 — an ordinary agent sees its team through `wake status` and a fleet note, read-only

The owner's ask: agents on a team should be able to see the team and message teammates through Claude
Code's own peer channel, and "nothing new could start a turn". Built read-only; fable wake confirmed the
plan against 389eb078.

- **A prompt cannot carry a mutable team.** A team is set after an agent spawns (`/team`; no spawn flag
  has one), and a running process's `--append-system-prompt` cannot change, so a roster in it is stale by
  the first change — the objection spec §12 makes to a roster pasted into a prompt. So the live view is
  `wake status`, which now prints `team <name>` after the id column and takes `--team <name>`; the
  filter is client-side, so no `rpc` field was added and the three `SessionStatus` guards are untouched.
- **The note points, and carries one snapshot.** Every ordinary agent starts with `fleetNote`
  (`internal/daemon/fleetbrief.go`, applied in `launch`, the door spawn, fork, import, wake and resume
  share): its session id, the two `wake status` forms, and `SendMessage` by name for a teammate. When the
  agent has a team at launch — only a wake does; a fork, an import and a `/resume` carry no team — it
  adds one line, labelled "at launch": the team and the other live members. Nothing re-sends it after a
  later `/team`; the note says to ask again rather than trust an earlier answer.
- **An id and fenced tokens only, never free text.** A system prompt rides every turn, so a label, a
  directory or a title never lands in it. The id (a canonical UUID, else no note — the park book can be
  hand-edited), names (`normalizeName`) and a team (`rpc.NormalizeTeam`) are all it holds;
  `TestTheFleetNoteHoldsOnlyIdsAndFencedTokens` seeds a hostile directory name and asserts the note is the
  one built from the id alone. A name or a team is still chosen by the operator or, through the manager's
  `spawn_agent` and `set_team`, by a model (Codex's review, 2026-10-10), so it is not "minted": the launch
  line calls them labels and not instructions, and the residual is accepted because a manager that can set
  a 32-character token could already send the agent any text as a turn (`send_to_agent`), which reads with
  more standing than a name in a sentence. A teammate must have a process (`PID != 0`): a session admitted
  by a concurrent wake that then fails to start is withdrawn, and must not be named (the PID is a
  supervisor's process group, published before the launcher reports ready, so it narrows the window and
  does not close it: a teammate named at launch is a snapshot, and one that fails in that instant can
  still be named - not fixed, the note's "ask again" is the cover). The manager is left
  out of the teammate list: it is the service, nothing in code stops it being tagged, and claude's name for it will
  not be the Wake name `wake status` prints once the manager's `--name` carries the fleet.
- **A team cannot start with a dash** (Codex adversarial, 2026-10-10). Agent names must begin with a
  letter, but a team could begin with a dash, and `wake status --team -ops` is a word `fleetFlag` and
  `spawnFlags` read as theirs wherever it stands, so such a team could be set and never listed.
  `rpc.NormalizeTeam` now refuses a leading dash, which closes the collision for every flag spelling at
  once (`TestNoFlagThisBinaryStripsIsATeamName` derives the spellings from `knownFlags` and
  `--fleet`); a restored tag that fails the fence is dropped, as any invalid one is.
- **Read-only, and the exposure predates it.** The note names `wake status` and no other verb
  (`TestTheFleetNoteNamesNoWakeVerbButStatus`). An agent with `WAKE_SOCKET` and `wake` on its PATH could
  already run `wake stop`; the daemon has no caller auth (CLAUDE.md, Manager). The note teaches one
  harmless verb and adds no reach. It writes no frame and starts no turn.
- **The peer channel is Claude Code's, and it has limits Wake cannot remove.** A session is addressed by
  claude's name (`--name`, kept in step with Wake's `/name`); names are unique inside a fleet but not
  across fleets or the machine's other sessions, so a bare name can be ambiguous (an error, not a
  misdelivery) and a stale one can reach a reissued name — which is why the note says to look the row up
  first. Delivery is not guaranteed: every agent spawns `auto`, so a peer's message is same-mode by
  default, and after `⇧⇥` moves one off `auto` Claude Code holds a peer's message for an approval a
  headless agent cannot give. A message from a peer is a request, not the operator's instruction, and
  the note says so; that is the 2026-10-03 accepted-risk paragraph's reason.
- **`manager_test.go` forbade `--append-system-prompt` on an ordinary agent** among the manager's flags,
  but its argument (every agent with the manager's tools could message and interrupt any other) is about
  the tools. CLAUDE.md says an ordinary agent gets none of the *three* (`--mcp-config`,
  `--strict-mcp-config`, `--tools`). The list now holds those and the manager's scope text; the
  positive pair is `TestAnOrdinaryAgentStartsWithTheFleetNoteAndTheManagerWithItsOwn`.
- **One live predicate in the daemon.** `liveCount` became `len(liveSessions())`, and the teammate list
  reads the same snapshots, so the daemon holds no fourth copy of "parked and ended are not live".
- **Not built:** team tools on ordinary agents (a `wake mcp` for workers), a `--team` spawn flag, and
  re-sending the note when a team changes — that would be a turn Wake starts.

## 2026-10-12 — the completion menu's `↵` accepts, and `⇥` stays put over a `/` or `@` word (the owner)

**Reverses** 2026-09-27's "`⇥` stays the only accept; `↵` still sends" and `completion.go`'s "the menu
never takes `↵`", whose argument was that the menu arrives while somebody types, so it may not give the
irreversible key a second meaning. The owner's experience was the other half of that trade: a skill
misspelled so nothing matched left no menu, `⇥` fell through to the conversation ring (`nextChat`) and
landed in an agent's DM, and `↵` sent a half-typed word while the menu on screen offered to finish it.
(A word that matches nothing still has no menu, so `↵` still sends it; only a prefix of something completes.)

- **`↵` accepts the cursored offer while that changes the draft.** `completion.go`'s `enterCompletes`,
  called from `App.key`'s Enter case *after* the ⌥↵ newline pass-through and the armed detach's
  confirm - so neither moves - and before the empty-composer open-the-picked-agent branch. Cards and
  pickers above still win `↵`. The test is `c.head + c.offers[c.cursor] == draft`, the same sum
  `acceptCompletion` writes: equal means a word already typed exactly as offered (`/clear`, `look at
  /clear`, `@maya`), and that sends, so a finished command stays one press.
- **The finished word goes first.** Menu order is the session's own, so `/team` sits behind
  `/team-onboarding` and a cursor on the first would complete a finished command to its sibling (the
  recorded corpus advertises both, and some thirty `new-…` skills). `bounded()` floats the *name* that is
  exactly what is typed to the top of the names - which also stops the bound cutting `/new` out of a long
  menu - and walking down is what takes a sibling. Among the names only: the paths arrive later and rank
  their own exact match first, and a file promoted over a live agent when its read lands would move row 0
  under a cursor that stayed on it (`bounded()` reruns then and clamps the cursor, it does not follow), so
  `↵` would depend on how fast the disk answered. `⇥` follows the cursor, so on a finished `/team` it now
  takes `/team `, not the sibling.
- **Quoted mentions and directories.** An open quote (`@"foo b`) is one word being typed and `↵` completes
  it to `@"foo bar" `; once the closing quote is typed there is no menu and `↵` sends. A directory is the
  one place `↵` rewrites finished text: `src` accepts to `src/` with no space, and `src/` typed in full
  lists its children, so `↵` takes the cursored child - as Claude Code's own path menu does. A bare
  directory is sent by typing a space first, which closes the menu.
- **`⇥` stays put over a word the menu was built for, matched or not.** `typingWord` reads the built menu
  (`completion.draft` is the focused pane's draft, offers or none) rather than copying
  `completing()`'s stems, so it is where a menu *could* be and cannot drift from it - including the
  context gates: `/team zzz` in a conversation is a word, in the room it is not (the room has no `/team`
  menu) and `⇥` is the ring's. Both stems are mid-text on purpose, so a draft ending in any `/word` (`see
  /tmp`) keeps `⇥`; `/clear now` ends in `now` and does not; a cursor off the end of the draft is no
  word. Anywhere else `⇥` is the ring, which is also the one keyboard route back to the room on a
  terminal narrow enough that a conversation fills the screen. The owner chose this over "only when the
  draft is empty" and "remove `⇥`'s switching". A prompt recalled with `↑` does not rebuild the menu
  (`walkPrompts` never has), so `⇥` over it is the ring until a keystroke does.
- **Costs, accepted.** `↵` cannot open a sidebar agent while a menu is up - the empty-composer branch is
  unreachable with a stem typed anyway, so this is nothing new. With a picker up and a `/`-draft, `⇥` is
  a no-op rather than the ring. A working agent queues on the second `↵`, not the first. **A menu a tall
  card has clipped off the pane still takes `↵`** (`completionUp` is model state, as it is for `⇥` and
  `⌃N`/`⌃P`): the draft visibly completes and nothing is sent, so it costs one more `↵`; a layout-aware
  predicate would be `cardFullyDrawn`'s arithmetic over again, and is not built. The menu's own hint
  now reads `⇥ ↵ complete   ↑↓ walk`; no legend slot changes.
- **Tests:** `internal/ui/completionaccept_test.go` (each guard mutation-checked: the swallow, the
  already-typed rule with and without its head, the exact-first float, the bound, the cursor-at-end
  condition, the armed detach, ⌥↵) and the pty cases in `cmd/wake/completionkeysscreen_unix_test.go`.
  The older menu pty tests match the hint through `completionKeyHint`, which is `⇥ ↵ complete` now.

## 2026-10-14 — the suite's two lanes are `make test` (race) and `make cover` (plain, with the profile)

The owner's ask: local `make ci` drained the laptop's battery. It ran the suite three times - `make test`'s
two lanes, then `make cover` under `-race` again. Rulings (`fable wake`'s, against `origin/main`):

- **A coverage flag never rides the race lane.** `-race` forces `-covermode=atomic` (`set` is refused), whose
  counters are `sync/atomic` calls the detector treats as synchronisation: a writer that passes a counter after
  its write, and a reader that passes the same counter before its read, gain a happens-before edge, and the
  race between them goes unreported. Measured on a scratch package (a writer sets a variable then calls a
  helper; a reader waits, calls the same helper, reads the variable): `go test -race` reports `DATA RACE` and
  fails, `go test -race -cover` passes; a race with no shared counter is reported either way. So the old
  `make cover` was a weaker race lane than `make test`'s, and deleting the "duplicate" race run was never the
  fix.
- **The lanes are split by purpose.** `make test` is `go test ./... -race -count=1` and nothing else;
  `make cover` is `go test ./... -count=1 -coverprofile=coverage.out` without `-race` (covermode `set`: plain
  stores, no synchronisation edges) plus the gate. That keeps the no-detector run the ruling "`make test` runs
  with and without `-race`" exists for. `make ci` and the workflow still say `make test` and `make cover`, so
  `TestMakeCIRunsEveryStepTheWorkflowRuns` is untouched. Two guards hold the split: `citarget_test.go`'s
  `TestTheRaceLaneCarriesNoCoverageAndTheCoverLaneNoRace` reads the recipes, and `racelane_race_test.go`
  (built only under `-race`) fails a race run that collects coverage by any route the recipes cannot show -
  `GOFLAGS`, `go env -w`, a passthrough variable.
- **Cost, accepted.** Two suite runs and two compile flavours instead of three and three; the dropped run was
  the costliest, `-race` with atomic counters. `make test` alone is now the race lane only; `make ci` is the
  gate, as it always was. Two weak losses: the plain lane now carries `set` counters, so no lane runs the
  uninstrumented no-race build a release ships (the counters are plain stores, but they shift inlining and
  timing a little); and a schedule-dependent race the race lane happens to miss no longer gets the second
  sample the old third run gave it.
- **`make quick` is not a gate.** It builds, lints and runs the suite with Go's test cache on, so only packages
  whose inputs changed re-run. `WAKE_SOCKET` is one of those inputs - the Makefile's fresh `mktemp` per run is
  a different value each time, so every package that reads it would miss - hence a stable scratch path under
  the temp directory for that one target. The tests dial per-test sockets of their own. A cached `ok` proves
  less than a fresh one, so no PR cites `make quick`.

## 2026-10-14 — ↵ over `@manager` sends it where Wake reads the word

`#167` (↵ accepts the cursored offer while that changes the draft) and `#165` (the manager is drawn as
`manager-<fleet>`, and a typed `manager` goes through `Fleet.shown`) were each green and red together:
the room's menu offers `@manager-<fleet>` for a typed `@manager`, so ↵ rewrote the word instead of sending
it. `/quit @manager` stopped reaching the manager's refusal, and a lone `@manager` (an empty message to the
manager, as a lone `@jade` is to jade) took a second ↵.

- **"Already typed" is judged as Wake reads the word.** `completion.routed` is the drawn `@manager-<fleet>`
  only where Wake resolves a typed `@manager` itself: the room's leading mention (`core.Resolve` on the wire
  text, whose alias match is exact, so `@Manager` is not it) and the target right after one of Wake's `@who`
  commands, judged on the raw draft as `slash` splits it - an ASCII space alone (`otherSpace`), so
  `/quit` ⌃J `@manager` or an image chip ahead of `/quit` is a message, and a `/task` label is text. `typedAs` - as typed, or as routed - is the one predicate
  `enterCompletes` and `bounded()`'s exact-first float share, so the manager's row also holds the cursor
  against an agent whose name merely starts with `manager` (only `manager-` is fenced).
- **Everywhere else the long form is right.** Prose such as `see @manager` reaches agents as text, and a
  conversation routes nothing; claude knows the manager only as `manager-<fleet>`, so ↵ still writes it.
- **An outside session named exactly `manager` is not offered in the room** (`machineSessions` skips the
  manager's alias): `@manager` reaches the fleet's manager, never that session - a `#165` residual. One named
  `Manager` still is, since `@Manager` passes through to the manager, which relays it.
- Not taken: offering `@manager` ahead of the drawn name, which would put a name on the menu that is drawn
  nowhere else. Tests in `managername_test.go`, every part mutation-checked.

## 2026-10-14 — a fake answers a control request as claude does: at once, with no turn

The rename-sync e2e tests failed about 1 run in 9 (`TestRenamesDuringATurnReachClaudeAsOneRenameAfterIt`,
35/300) and 1 in 17 (`TestANameAheadOfAnUnmirroredRenameSendsNoSecondRename`, 18/300) without `-race`, and
never with it, so they surfaced in `make ci`'s plain lane. The daemon was right; the fake was not.
`daemon.handshake` writes `initialize` as a session's first line and the spawn reply goes out before it is
answered. `fakeRenameSync` answered every unknown line - the handshake too - with an echo and a `result`,
and when that answer arrived after the test's "hold" was written, its turn end cleared `owed` inside the held
turn, so `/rename` went to claude mid-turn. Claude answers `initialize` with a `control_response` and no
turn (`testdata/stream/initialize.jsonl:3`: a `control_response` carrying its payload), so against it that
ordering cannot happen.

- **The fix is the fake's**: it answers a `control_request` at once and with no turn, as recorded (`mcp_status`
  with no servers, as `fakeHandshake` does). No sleep moved. `TestRenamesDuringATurnWaitForItWhenTheHandshakeIsAnsweredInsideIt` forces the bad ordering
  causally (the `renamesynclate` fake answers the handshake only once "hold" has arrived): 20/20 red with the
  old answer, and it still guards the daemon - removing `owed`'s gates in `queueProbeLocked` and
  `renameWrite` turns it red. After the fix the two tests ran 0/300 each.
- **Residual, not fixed here:** every other fake that echoes an unknown line still answers the handshake with
  a turn - `fakeTurns`, `fakeMCP`, `fakeMode`, `fakeModelProbe` (with an `init`), `fakeInterruptible`,
  `fakeConnectors`, `fakeSlowTurns`, `fakeNoisyExit`, `fakeAdvertises`, `fakeRewind`, `fakeWorkflowFleet` - so
  a test of theirs that leans on `owed` right after a spawn can flake the same way. And `owed` is one flag any turn end clears, so a probe can queue
  between a turn's `result` and a type-ahead message's `started`; claude reads a command only after the turn,
  so nothing is read mid-turn, but the probe's reply window would span a real turn. Unproven; worth its own look.

## 2026-10-13 — a peer's cross-session message folds at three rows, in the room and in a conversation

The owner's ask: when sessions message each other, show about three lines of one colour, then a click or
a key to open the rest. Before, the room folded a peer message only past 24 rows (the reply's cap), under
`⤷ ⌃D open DM` — a pointer that opens a different surface, not the message — and a conversation never
folded it at all.

- **Three body rows, then one pointer row** (`peerFoldRows`, `peerfold.go`). A message of three rows draws
  whole with no pointer; four folds. The reply's 24-row fold and its `⌃D open DM` pointer are unchanged —
  a reply is for the DM, a peer message is only longer than it needs to be.
- **One colour.** The body is `HintStyle` (Muted) and so is the pointer, so the fold is a single colour
  under the head's own.
- **The pointer names the gesture it offers**: `⤷ +N lines · ⌃E or click to expand`. `⌃E` opens every
  fold in the pane and a click one, the same two gestures a tool result has.
- **A conversation's click key is a hash of sender and words** (`peerKey`), because a live cross-session
  event carries no id of its own, and rides the tool-result path (`block.tool`, `opened`, `openTool`)
  rather than a second click mechanism. The same words from the same sender therefore open together,
  and stay open for a later identical message until `⌃E` folds everything or the conversation clears. A
  message that fits three rows gets no key: a click on it would rewrap the transcript to change nothing.
  The key and the fold are decided at `DM.bodyWidth`, the width the block is drawn at (a subagent's is a
  gutter narrower), so a pointer is always a click target.

## 2026-10-15 — the manager's end part is the operator's: `manager-<part>`

The owner's ask: the end of `manager-<fleet>` should be renameable, and the manager's Claude session
should *actually* carry that name so other agents can reach it by it. The owner chose the command:
`@manager /rename <part>`.

- **Wake keeps `manager`; only what claude calls it moves** (2026-10-10's split, unchanged). The name
  claude is to carry is `agent.claudeWant` — Wake's name for everyone, `manager-<part>` for the manager.
  Launch sets it from `managerConfig` (the socket's fleet unless a wake carried one), `agent.rename`
  sets it, and `renamesync.go` compares and sends against it, so claude is told with the same idle
  `/rename` any rename uses and a woken manager starts as `--name manager-<part>`.
- **What is typed** (`managerClaudeNameOf`): the part or the whole `manager-<part>` pasted back, folded
  to lower case; name runes only, at most `maxFleetName`, which is what keeps a session id (36) out of
  the argv behind the 8-character prefix. It may start with a digit. `manager`, `manager-` and
  nothing are refused; spaces are hyphenated by the UI as for every `/name`. **A bare `manager` resets
  to the fleet's name** (`server.renameText`, the one place that knows the socket).
- **Three ways in, one daemon path**: `/name ops` in the manager's conversation, `/name @manager ops`
  in the room, and `@manager /rename ops`. The last passes `/rename ops` to claude *and* mirrors it, as
  `@who /rename` does for any agent — but the room routes the manager as the service rather than a
  mention, so `roomSends` mirrors a `/rename` that reaches the one service target too. Without it
  claude would have been named `ops` while Wake still drew `manager-harbor`. Claude carries `ops`
  until its reply releases the held want and the daemon sends `/rename manager-ops`, the same
  dance as a hyphenated name.
- **The report serves the current name** (`server.managerClaude`): the manager's agent, else a park
  record, else the fleet's. Clients already draw `ManagerClaude` (`Fleet.shown`), so rows, headers and
  `@` routing follow with no UI change; the old handle resolves to nothing, as for any rename, and
  `@manager` still reaches it. The peers listing leaves out the *current* name.
- **The rename survives a park** in `parkedRecord.ClaudeName` (optional, the manager's record only),
  written by `recordFor` and read back through `restoredClaudeName`, which re-fences it like a rename
  would — the book is a file, and the value reaches an argv. A daemon holding only the book serves it
  too, so a parked row is drawn renamed before it is woken; with two manager records in one book the
  newest wins, since the map they come from has no order. `/manager-stop` ends the manager and its
  name with it: the next one starts as `manager-<fleet>`.
- **A variant claude answers with is the name it took.** Both reviews found it, and the machine this was
  built on had five managers in claude's peer list, so it is not far-fetched. `@manager /rename ops`
  asks claude for `ops`, never for `manager-ops`, so no reply to it is final: the manager's release
  always owes the whole name once (`noteRenamed`), where an ordinary agent's variant is claude's own
  choice and stays unchased. When claude answers *Wake's own* `/rename manager-ops` with
  `manager-ops-2`, because another session holds the name, `adoptedVariant` makes that the manager's
  name and the report is pushed: a served name that claude does not carry is one `SendMessage`
  delivers to whichever session does. Only a reply that provably answers the current want is taken:
  the one probe in flight, which asked it (`renameSent`). Two probes can be in flight (a probe does
  not mark the agent owed), and a stale reply can extend a newer want - `ops-long` then `ops` -
  which Codex's second pass found in a prefix-only first version. Not chased further: that is the
  loop the ordinary rule exists to prevent.
- **Not done:** nothing compares a chosen part with another fleet's manager *before* the rename; the
  collision is answered after, by the variant above. An ordinary agent whose hyphenated `/rename`
  draws a variant is still unchased, as before.
- **Residual, pre-existing and left for its own change:** `renameHeld` is one boolean for however many
  mirrored passthroughs are outstanding, so two windows' `/rename`s inside one round trip can release
  the hold on the first reply. For the manager the sequence is `/rename manager-ops` then
  `/rename ops` from two windows: the first reply equals the want and clears it, the second leaves
  claude at `ops` with nothing armed. An ordinary agent has the same hole with `foo-bar` then
  `foo bar`. Closing it means counting passthroughs (or FIFO-correlating replies), which touches every
  agent's sync, so it is not bundled here; a later `/name` settles it.
## 2026-10-16 — bare `wake` starts the manager and no agent (the owner)

**Reverses** the spawn half of "bare `wake` lands on the room, and first run spawns an agent it does
not open" and lifecycle spec §3's "no fleet exists → first run spawns". The owner's report: a fresh
`wake` came up with a pooled agent (`alma`, `bruno`) beside the manager, and it should be the manager
alone. That ruling's premise - "a new user's first command has to produce an agent" - predates the
manager being started by every verb that opens the room: the room now always has somebody to type to,
an unaddressed draft reaches the manager, and the manager can spawn. `wake new` and `/new` remain the
ways to start an agent by hand.

- **The branch is gone, not switched off.** `openRoom` always asks what is running (`requestFleet`,
  `awaitFleet`) and `ensureManager` seats the manager; `fleetToReopen`, `reopensRoom` and `hasFleet`
  existed only to decide the spawn, so they and their totality guards are deleted rather than left
  deciding nothing. ⌃Q's park book needs no special case: the room opens over it like anything else
  and `/resume` reaches it.
- **Held by** `TestBareWakeOpensTheRoomWithOnlyTheManager` (a real pty: the room alone, the manager on
  the roster, no agent, and the daemon holding exactly the manager - the one test that sees a spawn
  after the seed) and `TestBareWakeSpawnsNothingBeforeTheRoomKnowsWhatIsRunning` (no spawn frame
  before the room's seed).
  The pty tests that used first run's agent as a fixture start it with `wake new` and `⌃W` back to the
  room, as gridscreen already did.
## 2026-10-16 — a conversation draws its own agent's `SendMessage`, and the room draws any agent's outside send

The owner's ask: an agent's outgoing message should render like an incoming one, `<this session> →
<other session>` with the words under it, in every pane. Before, a DM drew `⏺ SendMessage` and nothing
else, folded into `1 tool use`: the recipient and the words were decoded (`ToolCall.Send`) and used only
for the manager's room line.

- **The DM draws it as the peer message it is** (`sentBlock`): the `↪` head with `DM.Name` as the sender,
  an arrow, the recipient, then the body in Muted, folded at three rows with the same `⌃E`/click
  (`peerfold.go`). It is the call's own block, so a send is `foldExempt` like an edit's diff and never
  hides inside a count. Every pane that draws a conversation does it through `DM.renderEvent`: grid
  panes, restored history and board tiles.
- **The receipt is hidden on success.** `“<summary>” → <to> (… in that session's inbox, not yet read …)`
  is boilerplate under the words (owner's pick, 2026-10-16). Only that recorded shape, for that
  recipient, is hidden (`delivered`): `is_error` is optional on the wire, so an unmarked failure, another
  shape or a subagent's result all draw, which is the tree's rule that an unmodelled shape degrades
  toward more output. Both reviews found a first version that hid every unmarked result.
- **The sender's name is stamped when the send is stored** (`namedSend`, in `Append` and `Before`), so a
  block keeps the name it was sent under through a rename and every re-wrap after it, as an incoming
  message keeps its `FromName`.
- **A conversation of nothing but sends still reclaims** (`cutFrom` may cut before one): a send is
  fold-exempt, so retention's tool-call fallback had no place to cut it.
- **The room skips a send to the sender's own subagent**: `SendMessage` to an `agentId` continues a
  dispatch (its task id is the agentId, `subagent-task.jsonl`), a private brief and no session.
- **A subagent's own send is unchanged**: drawn in its own view as a tool call. Its name is not this
  conversation's, so `↪ alex → …` would say the wrong thing.
- **Drawn from the call, not from delivery**, like the manager's room line (2026-10-03): the agent's
  intent. The receipt that said otherwise is hidden, so a send the recipient never reads still reads as
  sent.
- **The room draws any agent's send to a session outside the fleet** (`withSend`, was manager-only).
  Fleet-to-fleet was already drawn, once, from the receiver's stream, and still is; a send the call
  names to a fleet agent is not drawn from the call, or it would show twice. This widens 2026-10-03's
  manager-only line at the owner's request ("it should work in all panes"); the manager's reason (an
  unfenced tool, so its sends must stay visible) is unchanged, the rest is visibility. Still live-only:
  a restored room does not redraw it (deferred.md).
- **Accepted, in deferred.md:** a send the operator denies, or that errors, still shows in the room as
  sent (the DM shows the error under it); a parallel tool batch can draw a sibling's result joined under
  a send; and a name window can draw one fleet-to-fleet send twice.
## 2026-10-17 — a lone `@team` narrows the room like a lone `@name`

The owner's ask: `@<team>` filters the group chat the way `@<agent>` does. This reverses the teams spec's
2026-09-20 line ("a lone `@team` does **not** narrow the room in v1"), which left the per-team room behind the
multi-room door. It is not a second room: `deferred.md` already named it as the composition of teams
(membership) and the `@john` filter (narrowing) over the one room.

- **A team's thread is the union of its members' threads.** `focusAdmits` asks each member's own question
  (`admitsThread`, the old body), so every rule an agent's narrowing keeps holds per member: its prose, the
  manager's (until 2026-10-21, below), broadcasts, the operator's turns aimed at it, the peer messages it
  sent or received. No second predicate.
- **The room's focus stays one comparable string**: an agent's own id for one agent, the sorted ids for a team
  (`joinIDs`). A lone `@name` therefore compares, filters and resets `⌃A` exactly as before. **Sorted**
  because `Fleet.Agents()` is attention-ranked, so a member starting work reorders a team's route; an
  unsorted key would read that as a new target and reset the override on every report
  (`TestAMemberChangingStateKeepsTheOverride`).
- **A team narrows in open mention mode too.** Open mode widens a lone `@name` past its mention, so the view
  stays wide; it never widens a team send, so the thread the message reaches is the one to read
  (`roomRoute.thread` decides the thread a draft addresses, for the focus and the live echo).
- **A team of two or more draws no agent bar.** The bar is one agent's directory, model and context; a team has
  no one, and the manager's would say something about someone else. A team of one is that agent's thread, so
  its key is the member's id and it draws the member's bar.
- **The echo of a team send is addressed** (`to` = the members' key), which closes the gap the spec named:
  the room narrowed to `@frontend` no longer shows what you told `backend`. It draws in the team's thread
  and in each member's.
- **The target is the name the draft addresses over a thread that still shares an agent.** A team gaining or
  losing a live member under a standing draft (a `/team`, a park, a manager spawn) is the same target: `⌃A`'s override
  survives, and the reader keeps their place (`Room.refiltered`, over `relaid`'s line moves) - Review found the
  first cut threw a scrolled reader to the newest line on any report, against "only a width change returns
  a reader to the newest line". A reader whose line the change hides goes to the newest line, never back to
  the oldest history. A selection is still cleared. An unknown or all-parked team narrows nothing, as an
  unknown name does. An agent and a team can share a name (the router lets the agent win): when the agent
  parks the same draft addresses the team, and the two share no id, so it is a new target and resets the
  override (Codex, pass 2).
- **A team turn is not seeded into a never-opened DM** (`roomseed.turnsFor` still reads `to == id`), as a
  broadcast is not: it is on each member's disk, and the seed cannot be reconciled with a member's queue,
  so a queued one would draw twice. A team of one has the member's id for its key and seeds like `@name`.
- **A restored team send is addressed to the members that hold it.** The room send's uuid carries a second
  flag (bit 1, `roomSendTeam`) and `addressedAsSent` addresses the restored line to the sessions whose
  transcripts hold the send, so a restart no longer turns what you told `backend` into a broadcast that
  draws in every thread (Codex, pass 2). Only the members read back are in the key, never more than the disk
  holds, and the line is not prefixed with `@team`: the team's name is not on disk.
## 2026-10-17 — the daemon resumes the agents a usage limit stopped (the owner)

**Reverses** deferred.md's 2026-09-27 "no message is sent for you at the reset" and "nothing watches
the login". The owner hit a session limit, signed in to another account in another session, and Wake
sat still until an `@all`: fifteen agents stopped at 21:43Z answered within fifteen seconds of it at
22:43Z, with no restart, so a message is all a resume needs. Claude Code itself continues at the reset
(2.1.234, `autoContinueAtUsageLimit`); a headless session does not, and only Wake can see a login in
another terminal.

- **The daemon decides, once.** `internal/daemon/usagelimit.go` records a stop when a turn ends on
  `core.NoticeUsageLimit` (the reset it named, and the account signed in then), clears it on the
  agent's own model output, a `/clear` or an interrupt (an operator saying stop is not to be
  continued for) - not on a send, which holds a resume off while its turn is in flight, and whose
  local command (`/model`) runs no turn - and while one is held runs one
  goroutine waiting on Claude's config file
  (`configwatch_darwin.go` kqueue, `_linux.go` inotify, `_other.go` none - a wait, never a poll) and
  one timer. It writes `continue` when `oauthAccount`'s ids name another account, or the reset plus a
  minute has passed (wall clock, so the liveness tick catches a reset slept through). Only an idle
  agent with nothing queued is resumed, and a queued resume answers only the stop it was queued for;
  a busy one is nudged again at its turn end, and one whose input is full is blocked - no timer -
  and retried on the liveness tick or its next turn end. A reset not after the hit arms nothing, so a stale message cannot loop. The manager is
  resumed like any agent. A resume is never counted toward proving a typed turn a broadcast, so a DM
  "continue" beside one stays private.
- **Drawn as Wake's.** The resume is stamped `rpc.MessageResumed` in the uuid layout room sends
  already used (moved to `rpc/messageid.go`), announced live as `core.NoticeAutoResumed`, and marked
  on restore from disk - `↻ … resumed after the usage limit` in the room and the conversation, never
  the operator's words, and never a broadcast when several agents resume in one second.
- **The eighth airlock file**, `core/account.go`: the account decode and the reset parse (session
  `resets 6:50pm (Zone)` and weekly `resets Oct 20 at 9am (Zone)`, both read off real limit messages
  by shape). Its three config keys are policed and excused as absent from the stream corpus.
- **Held by** core's decoder tables; `TestALoginToAnotherAccountResumesTheAgentsALimitStopped`,
  `TestARewriteOfTheSameAccountResumesNothing`, `TestTheResetTheLimitNamesResumesIt` and the
  edge-case units in internal/daemon; the UI's restore and live tests; and the pty
  `TestAnAgentALimitStoppedResumesWhenYouSignInElsewhere`, each mutation-checked.
## 2026-10-18 — a multi-select question is answered the way Claude Code answers one (the owner)

The owner asked for the "select several" question menu, and chose to match Claude Code's own screen
over a minimal version (`docs/superpowers/notes/2026-10-18-multiselect-question-findings.md`):

- **Boxes, ticked in place.** `[ ]`/`[✔]` on every row, the Other row included. `↵`, the option's
  digit and space tick without moving on. Space is read only on a multi-select question step, so it
  is still a character everywhere else.
- **A Next/Submit row walks on**, Claude Code's words, because ticking does not.
- **The order ticked, typed words last, joined by `", "`.** That is the string Claude Code sends, so
  `Card.Ticks` keeps the order rather than a set. The join lives in the airlock (`core.JoinChoices`)
  because it is Claude's convention; the rpc frame still carries one string per question.
- **Choosing a filled Other row again clears it.** It is a box, so a second press unticks it rather
  than reopening the composer. Typing there lands the cursor on the Next/Submit row, so a reflexive
  second `↵` walks on instead of clearing what was just typed.
- **A replayed ask keeps its card.** A reattach replays every pending ask; one the list already holds
  with its payload is kept as it is (`Cards.Add`), since a request id names one ask and the replay
  would only reset the ticks. A card known only from a report still takes the payload.
- **The review wraps a long answer to three rows** rather than cutting it to one: it is the last look
  at what goes out. Bounded, because a card taller than its pane takes no keys and Submit would leave
  it (Codex, second pass).
- **A pick replaces typed words on a single-select question** (fixed in the same branch). Typing
  already cleared a pick, but a pick left the typed answer in place, and the typed one was sent.
## 2026-10-19 — a bare `/clear` in the room empties the group chat, and nothing else (the owner)

The owner asked for a `/clear` for the room, for when the group chat grows heavy enough to slow the
machine, and ruled that it affect the group chat only — no agent and no conversation.

- **Bare, and in the room only** (`roomCommands`, asked by `sendRoom` before any routing). Before this,
  a bare `/clear` in the room went to the default addressee — the manager, or the agent a lone
  `@name` had narrowed to — and wiped that conversation. `@name /clear` in the room and `/clear` in a
  conversation still reach the agent, so claude's command keeps working everywhere it did. The word
  is claude's, so it is owner-claimed (`ownerClaimedCommands`), like `/color`.
- **With an argument it is refused**, naming `@name /clear`, rather than guessed at.
- **This window's.** It writes no frame. A window opened later rebuilds the room from the transcripts,
  which is acceptable because the cost being relieved is this window holding the lines. Restored
  history older than the clear stays out of this window (`Room.sinceClear`), and ↑ keeps the prompts
  typed before it (Claude Code's prompt history outlives its `/clear` too).
- **The reminder** (retired 2026-11-23: the room trims itself, see above) is `the room holds N,000 messages — /clear to lighten it`, once per thousand the
  room holds, counted from the last clear, as an ordinary notice that times out (the owner asked that
  it be temporary). The room caps itself at `roomRetentionEvents`, so the last reminder is at that cap.
  **It waits for the room to hold the keys** (code review): `/clear` typed in a conversation clears that
  agent's, so the advice is never shown where following it would do that. One owed is said as the room
  takes the keys back (`App.refocus`), so a quiet room does not lose it (Codex, second pass).
- **Guarded like the main router**: `roomCommand` answers only with its lookup's flag and
  `roomCommands` is held to a count, and a room test sends `/cleanup`, `/clear-cache` and their like
  to the default addressee unchanged. A session the cleared room held lines for stays marked asked, so
  a park and wake does not restore a turn whose live echo is still on screen.

## 2026-10-20 — a card scrolls with its pane, as one page (the owner)

The owner asked for the human-in-the-loop question screen to scroll — "if I scroll up it should scroll
everything" — for a window too small to show the whole card, and in general. Two choices were theirs.

- **The pane is one page.** Offered a card-body viewport with its headline and key line pinned, they
  chose the transcript, card and composer scrolling together. The wheel slides the card and composer
  off the bottom and takes older lines in at the top. Without a card the wheel moves the transcript
  alone, as it always did.
- **The keys keep today's rule.** Offered "live while the key line is on screen", they kept *live only
  while the whole card is on screen* (`cardFullyDrawn`; the 2026-08 ruling that a confirmation the
  operator cannot see is not one). What changed is what puts a card on screen: the composer scrolls out
  of the way before the card is clipped, so a card that fits a short pane alone is whole and answerable
  at rest, and one taller than the pane is read by scrolling but not answered until the window grows.
  The key line says so (`cardKeysCut`) rather than advertising keys that are not read — except while an
  answer is being written, which is read whether or not the card is all on screen.

How it is built, and the traps:

- **The page is the pane drawn taller.** Up `b` rows from the bottom is the pane drawn `height+b` rows
  tall with its top `height` rows shown, which slides `b` rows of chrome off the bottom and takes `b`
  older lines in at the top with no layout of its own. A card the pane has no room for opens with its
  clipped rows already behind the window (`windowPage`'s `clipped`), on the card's own top.
- **Hitting the top ends the wheel there.** The first version handed the rest of the travel to the
  transcript's own scroll, which shortened the page under it and snapped the card back to the bottom
  row under a transcript scrolled to its top. Only a wheel *down* at rest falls through (a reader who
  scrolled back before the card arrived is still brought forward).
- **A press on a scrolled page is a screen selection.** Its rows are not where the transcript's anchors read them,
  and re-deriving them was not worth it for a read-only gesture. At rest nothing has moved and a press anchors as ever
  — except in a pane too short for its card, where the composer is *not* under the card: a press below the
  transcript's one row takes the screen as drawn, never a draft nobody can see (reviewer). **An edge drag scrolls the
  transcript it was taken in**, not the page (`scrollPane` is the transcript's alone; only the wheel tries the page).
- **A draft that changes brings the page home, whichever key wrote it.** The first version hooked the keys that reach
  the composer, and ↑ (prompt history), take-back, ⇥ and the image drop all edit it without reaching that hook: a
  recalled prompt landed in a composer off screen and the next ↵ sent it (reviewer). The hook is now at the composer's
  write (`withComposer`, `withComposerFor`) and compares against `pageState.draft`, because a `Composer` shares its
  text area with the copy it was taken from, so the stored one already holds the new text. Opening an answer homes it
  too. **↵ on an answer commits only from a page at its bottom**: one scrolled away brings the box back and the next ↵
  sends (Codex), since an answer is irreversible.
- **A draft is never sent from a box nobody can see.** Second-pass review (Codex, then the reviewer): a draft already
  in the box when a card arrives in a pane too short for it left the composer hidden at the card's default, and the next
  ↵ sent it. Two layers. A pane whose box holds a draft opens on the composer (`DM.pageAt`), and `submit` — the one
  path that sends a draft, ↵ and ⌃] both — refuses a draft the page has scrolled away from: it brings the box back and
  the next press sends (`App.boxAway`). The line over a cut card names the draft first when one is what pauses its keys.
- **A following reader is not behind the newest line.** The taller layout gives the transcript more rows, and a draft
  grown by those rows can make it more than the pane's own did; the draw had assumed it equal and left a follower one
  row off the bottom, with the "new messages below" banner over the blank row (reviewer, 11 of 1,188 configs). A follower
  now takes the taller layout's own bottom, and only a reader who had scrolled back has their top line carried.
- **`cardFullyDrawn` is read off the layout actually drawn.** The page is drawn taller than the pane, and the rows it
  adds let a draft or a streamed preview grow, so the first measure — at the pane's own height — could put the card
  where it was not (Codex; the reviewer reproduced the safe-direction case: a 9-line draft, the whole card on screen
  and its keys dead). `placeOf` lays out the drawn height and places the card by that, and a sweep holds the claim to
  the rows over every height, draft, scroll and status bar.
- **At the top of the page the draw is the transcript alone.** Drawn at its taller layout the pane would render every
  retained line each frame (Codex: 3,000 events); once the chrome is past the window `transcriptPage` draws just the
  window's lines, and a test holds a frame at the top of a long conversation to a short one's allocations.
- **Cost.** A pane with no card is the same path as before (identical allocations); a fitting card is within noise of
  `main`; a clipped pane is drawn at its taller layout and costs about 0.5 ms more per frame (`deferred.md`).
- **State is per card** (`pageState.req`): another ask starts at rest. The offset is clamped at the draw, so a resize
  under a scrolled page cannot leave rows the transcript has not got.
- **One existing test was aimed at the old premise.** `TestACardWhoseKeysAreNotOnScreenIsNotAnswerable` shrank the pane
  to the composer's floor and expected the card clipped; the composer now scrolls away first, so it uses a pane one
  row shorter than the card.

## 2026-10-20 — a fleet runs up to 50 sessions at once, and `--max-agents` sets fewer (the owner)

The owner asked to raise the 30-session cap. Ruled: **50 by default and 50 the highest cap**, set per
fleet with a flag on `wake`. The cap bounds new sessions; a wake of a parked one stays exempt, as it
always was, so a fleet can read more than its cap after waking some.

- **`--max-agents <n>`, 1 to 50**, legal anywhere like `--fleet` but only with a verb that opens the
  room or a conversation (`wake`, `new`, `attach`, `manager`); on `status`, `stop`, `fleets`, `fork`
  or `import` it is refused with a sentence, since it sets a fleet rather than describing one.
- **Set on the running daemon** (`FrameSetMaxAgents`), so it works on a fleet already open, and lasts
  until that daemon stops; a fresh fleet runs 50. It is sent from `connect`, on the verb's own
  connection, because a daemon with no agents exits when its last client leaves
  (`reconsiderEmptyExit`) - a cap sent on a connection of its own was lost to the fresh daemon the
  verb then started. It is sent once per command: a reconnect does not re-send it, so it cannot put
  back a cap another window changed since.
- **Lowering it stops nothing**; the next spawn is refused until the count is under it, and the refusal
  says `--max-agents` raises it. A wake is still exempt, as before.
- **The manager may not set it**: it is the bound FrameSpawn's verdict rests on.
- `wake status` says `N of M sessions running`.
- **The manager's digest is sized for the ceiling**: `internal/mcp/rollup.go`'s `designFleet` is
  `rpc.MaxAgentsCeiling` and its backstop 25 KiB, the worst arrangement of 50 agents (code review).
- A `/resume` of an on-disk session is capped at `maySpawn` only; `admitLive` treats it like a wake,
  so two resumes racing a full fleet can land one over. That predates this ruling and is unchanged.
- Memory, measured: about 475 MB per `claude` process on the owner's machine, so 50 agents is roughly
  24 GB. The tighter limit in practice is the account's usage window, not RAM.

## 2026-10-21 — a narrowed room hides the manager's own lines (the owner)

With the room narrowed to a lone `@name` or `@team`, the manager's prose and turn-ends no longer draw.
The owner asked for the thread to be that agent's messages and those sent to and from it. The room-view
filter spec (2026-08-27) had admitted the manager wholesale.

- **What stays:** the agent's own lines, broadcasts (they reached it and explain its replies), the
  operator's turns aimed at it, and every peer message it sent or received — the manager's `SendMessage`
  to it included, since that line belongs to the receiver's thread (`l.ev.SessionID`). A manager's send
  to anyone else is not in it.
- **What goes:** an agent-produced line whose session is the manager's. `focusAdmits` lost its
  `managerID` argument, and with it `Room.managerID`, `WithFocus`'s third parameter and `retarget`'s
  lookup: nothing else read them.
- **Your turns to the manager go with its replies.** A turn only the manager received is no agent's thread,
  so the echo is stamped with the one session it reached (`sendRoom`: `@manager`, or the default
  addressee) instead of `""`. A broadcast that reached several sessions stays `""`. The owner chose this
  over leaving them as broadcasts; it reverses the room-view-filter spec's "`@manager` is a broadcast".
- **A restore needs the send to say it was solo** (`rpc.MessageSolo`, minted when a send has one target).
  `members` is only the records that came back, and the history read is dropped whole for a session that
  spoke since the ask - the ordinary case for an active agent - so one record of an unmarked send may be a
  broadcast's last survivor (Codex). An unmarked send stays unaddressed, which is also what a turn from
  before the mark does. A broadcast that reached one lone agent is marked and addressed to it, live and
  restored, so an agent spawned after it does not show a turn it never received.
- **A DM opened on the manager seeds the turns it was sent** (`turnsFor`, as it already seeded its
  replies). The turn it was sent and has not yet taken up shares a known flaw of a lone `@name`'s: see
  `deferred.md`.
- **The unfocused room, `⌃A` and `/groupchat-filter off` are unchanged** — the manager still draws there.

## 2026-10-21 — a blank row sets each roster team off from the rows above it (the owner)

The owner, reading the right-hand roster: the team dividers (`──── orchestrator ────`) sat directly under the
previous section's last row, and there should be a one-line gap from the end of one team to the start of the next,
the untagged top block included. The board's rows and tile shelves already put a blank above each divider
(`teamHeaderBand`); the roster never had.

- **The gap rides on the item, with the header** (`rosterItem.gap`, `lead()`): header and gap are both rows that
  belong to no agent, and they are counted by the one function the window, the click and the draw all use
  (`rowsForRow`/`rowLines`/`At`). A gap that was its own item would be the dangling-header bug again, and one counted
  somewhere else would land every click below it a row off. `TestRowsForRowIsExactlyTheLinesRowLinesDraws` pins the
  count to the drawn lines, and a sweep over every column height and cursor holds each drawn row to what a click on it
  resolves to.
- **No gap above a header with nothing above it** — a roster that opens on a team (no manager, no untagged agent)
  opens on its divider, not on a blank. With no team the roster is the flat list it always was.
- **A scrolled column that starts on a team's first agent opens on its blank.** The owner took the simple rule over
  dropping it at the window's top (which would have made the window, the click and the draw each carry an exception).
- **At a column too short for it, a team's first agent can go uncounted.** The blank makes that agent's block one row
  taller, so a cursor on it at a pane height of about 3-5 rows can exceed the room and draw the count alone — the
  existing "no whole block fits" fallback, which never understates the fleet. Noted by review; it follows the rule.
- Roster only. The board is left as it was.

## 2026-10-23 — the daemon resumes the agents an unreachable API stopped (the owner)

BUG-55. A turn claude could not get answered - DNS, a refused or reset connection, a timeout, the machine
asleep mid-response, an overload - ends after claude's own retries (ten, about three minutes) with
`error:"server_error"` and no HTTP status on the stream. It was a timed notice and nothing more, so a dropped
network stopped the fleet until the owner typed `continue` into each agent. The owner chose the event-driven
triggers and every `server_error` over the two alternatives put to them: a backoff timer as a fallback, and
connection failures only (which, with no status on the stream, would have meant matching claude's English).

- **One stop, extended in place.** `core.NoticeAPIUnreachable` is a stop on the usage limit's `usageStop`
  (`unreachable`), resumed by the same goroutine, queue and one-shot rules (`usagelimit.go`), never by a
  login or a reset. It is resumed when **another agent's turn goes through after the stop** - any model
  output, a subagent's too, recorded by `fanOut` (`apiAnswered`) - or when **the OS reports a network change
  after it** (`netwatch_darwin.go`: the routing socket, an interface up with a link, an address gained, or a
  gateway route added or changed, in kqueue; `netwatch_linux.go`: netlink, a link up, an address, or a
  main-table default route; `_other.go`: none). A link counts because a wake from sleep can keep its address
  and routes (Codex). Both are times - an event's as `fanOut` took it, a change's as the watch read it - set
  against the stop's, so a trigger that lands while the agent is still finishing its turn is kept, and one
  from before the stop never resumes it. An answer that lands while a pass runs wakes the goroutine again
  (`armAnswers`). The watch is open only while the goroutine runs.
- **The fail-again bound.** An agent stopped again by Wake's own resume, with no output of its own between
  (`agent.unproven`), waits for a network change alone (`netOnly`); otherwise every turn another agent took
  would resume it again, a "continue" every three minutes for as long as its own requests fail.
- **Drawn as Wake's, saying why.** The resume carries `rpc.MessageReconnected` beside `MessageResumed`, so
  provenance and restore are the usage limit's, and the UI draws `↻ … resumed after the connection came
  back`. The failure is pinned (`stuckPin.format`) until a turn goes through, never marks for `/reauth`, and
  never clears an earlier 401's mark: an API that did not answer proves nothing about the login.
- **Measured on the owner's machine:** a connected Mac's routing socket carried only host routes and lookup
  misses over five minutes, none of which the filter counts; a real kernel's netlink reported an address
  added, a default route restored and a link brought back up (with addresses and routes ignored), and stayed
  silent for a network route and a link going down (throwaway runs in a container with `NET_ADMIN`). Findings: `docs/superpowers/notes/2026-10-23-unreachable-api-findings.md`.
- **Held by** the core decode test against the recording, the daemon units and the three e2e tests in
  `unreachable_e2e_test.go`, both platforms' parser tables (Linux run in a container), the UI's
  `apiunreachable_test.go`, and the pty `TestAnAgentTheAPIStoppedResumesWhenAnotherTurnGoesThrough`, each
  mutation-checked.

## 2026-10-24 — a roster team header picks a channel, the room's base (the owner)

The owner's ask: the roster's team headers become selectable channels. Picking one titles the room with the team
(`orchs` for `group chat`) and limits the room's base filter to the team's members until `all` or another team
is picked; inside a channel the room works as it does today, a lone `@name` narrowing further (`orchs › @who`).
It is not a second room: the filtered-view reading `deferred.md` (2026-08-27) reduced to teams plus the `@john`
filter, picked from the sidebar instead of typed.

- **One predicate, two keys.** `Room.admits` is `focusAdmits` over the channel's key and then over the effective
  focus, so a channel is exactly a team's thread under PR #178's and #185's rules, a mention inside it is the
  intersection, and `all` (an empty key) is the room as it always was. `roomFilter` is the comparable pair the
  re-render and the selection clear key on.
- **Its members are what the roster draws under the header**, parked ones included and ended ones out, and the key
  follows them on every report (`rechanneled`, in the report chain before `retarget`). A lone `@team` keys its
  live members only, because it is also a route; a channel whose members were all parked would otherwise key ""
  and show everything under a lit header. A report that changes no member renders nothing; the same channel
  with changed members keeps the reader's place (`refiltered`); a team left with no header returns the window
  to all, with a timed notice. The re-render clears a room transcript selection, never a selection over the
  frame - a roster click waiting on its release is one (Codex).
- **The manager has a seat in every channel** (the owner, 2026-10-24; spec §12's seat in every group). Routing
  does not change in a channel, so an unaddressed draft still goes to the manager, and under 2026-10-21's rule
  your turn and its reply are the manager's thread: without the seat both vanished from the channel they were sent
  from. The key carries the manager's id, so its prose draws in every channel too.
- **`── all ──` is pinned at the sidebar's top**, above every agent, the manager included, and lit while it is the
  channel - the default ("always … at the top … before any of the agents"). `Roster.Column` draws it over the
  unchanged `Roster.View`, and `Roster.Hit` resolves its row and hands the rest to `At`, so the list keeps its one
  count. The picked header is lit (accent rule and name); the cursor's is a bright bold name.
- **Picked the way a row is**: `⇧↑↓` stop on the headers (`channelStops`, `all` first; a cursor on nothing still
  lands on the first agent, and the board walks `walkable` alone), `↵` with an empty composer picks the cursored
  one (`pickedHeader`, gated on the sidebar as `pickedAgent` is), and a click picks the one resolved at its press.
  Picking moves the keys to the room, as picking an agent opens its conversation, and the fleet's focus with
  them, as `⇥` does, so the conversation left behind counts unread again (Codex, code review); conversations
  open as before and the channel stays. The header cursor is `Roster.Header`, never set beside `Selected`, so `⌃C` on one parks no
  one and `⌃D`/`⌃Y`/`⌃B` keep the no-pick fallback (the top-ranked agent). No key is new.
- **`⌃A` and `/groupchat-filter` are the mention's only**: `⌃A` widens a mention to the channel, never past it, and
  is refused with no target; with the filter off a lone `@name` leaves the room at its channel.
- **The working line is the channel's** (members and the manager's seat); a mention inside it still does not
  narrow it, and under `all` it is the fleet's. **Unread is unchanged**: the badges are per agent, the roster shows
  every agent, so a line a channel hides still badges its agent - the tell for activity outside it.
- **Restore needs no path of its own**: `Before` renders through `admits`, so history lands already filtered, and
  the gaps `deferred.md` names for a narrowed room (a re-keyed agent's stranded lines, a restored peer line keyed
  to its receiver) hold in a channel as they do under `@team`.
- **Per window and in memory**, as the composer's target is: a reattach opens on `all`.
- **Held by** `roomchannel_test.go` (every kind of line against `focusAdmits`, the intersection, titles, the report
  paths, the seat, restore), `rosterchannel_test.go` (the pinned row, the walk, a hit sweep against the drawn
  column, the marks, `↵`, clicks, the cursor writers) and the pty `TestAChannelPickedInTheRosterFiltersTheRoom`,
  each mutation-checked.

## 2026-10-24 — `/wake-name` moves a running fleet's directory and leaves its old name as a link (the owner)

The owner's ask: rename a running fleet from inside Wake. A fleet is its directory under
`~/.wake/fleets` (fleet.go), so `wake --fleet <new>`, `wake fleets` and `wake status` can only know it by
a new name if the directory has it. The ruling, on four choices put to the orchestrator:

- **Move, and leave a link (A).** The daemon renames `fleets/<old>` to `fleets/<new>` and makes
  `fleets/<old>` a relative link to `<new>`; a link that cannot be made undoes the move. Every process the
  daemon started holds a path under the old name - each agent's `WAKE_SOCKET` (its `wake status`), the
  manager's tools in `mcp.json`, claude's `--debug-file` - and through the link they all keep reaching the
  same files: `connect()` follows a link, and a bound socket survives its directory's rename (darwin and
  Linux, `fleetrename_test.go`). The other model - the directory never moves and the new name is a
  permanent alias - keeps every old name reserved and aliased forever and makes `fleetsIn` learn which
  entry is "the name".
- **The daemon's own files stay on the path it started on.** Roster, park book, lock, log, `mcp.json` and
  debug files are reached through the link; only what the fleet *answers to* moves (`fleetHome`): the
  report's `Socket` and `Fleet`, and the manager's default claude name. Re-pointing every holder means
  about ten readers of `s.socket` plus the listener's unlink-on-close, and still needs the link, since
  agents hold the old path: the same lifetime for much more code.
- **The link lives as long as that daemon (B).** Serve drops every old name that resolves to its directory
  at exit, after the listener's close unlinks the socket through it and before the lock's release, so no
  successor can yet own a name that resolves there (`dropForwards`; Codex's finding). Until then
  `wake --fleet <old>` lands on the real name (`forwardedName`, so no daemon ever starts under an alias), a
  bare `wake` never draws an old name (`nextFleetName` counts any entry), and `wake fleets` lists only
  directories. A name that forwards to *this* fleet may be taken back (an undo), and a move that fails
  after that puts its link back; one forwarding to another fleet is refused. One forwarding to nothing is
  refused too and never removed by Wake - for the width of another rename's move it is that fleet's live
  link - and the refusal names the path for the operator to clear.
- **The unnamed fleet refuses (C).** Its files are `~/.wake` itself, beside `fleets/`, so there is no
  directory of its own to move or link, and `default` is the word that reaches it. A `$WAKE_SOCKET` set by
  hand outside `~/.wake/fleets` names no fleet and refuses too; one inside that layout is that fleet. A
  daemon started under an old name moves the directory its link resolves to, never the link.
- **No CLI verb (D).** The ask is from inside Wake, and every agent carries `WAKE_SOCKET`, so `wake rename`
  would hand any agent a one-word way to rename the operator's fleet. `deferred.md` carries it. The
  manager gets no tool either (`mcpguard_test.go`).
- **The manager follows while it is the fleet's own.** `agent.followFleet` moves `claudeWant` from
  `manager-<old>` to `manager-<new>` and nothing else: any other part is the operator's (2026-10-15) and
  wins. A live manager is told with the one `/rename` any rename sends; a parked one only changes the name
  it wakes under. A park now books a manager still under the fleet's own name under none (`recordOf`), so
  it wakes under whatever the fleet is called then; the park book is never rewritten, because a record's
  value is the generation `reserveExact`, `commit` and `isDurable` compare. The booking holds the rename's
  lock, so the name and the fleet's default are read on one side of a rename, and `takeAgents` takes it too,
  so a ⌃Q either waits for a rename and its follow or is seen by it and refused (Codex's findings).
- **Seen in every window**: each report names the fleet (`rpc.Status.Fleet`), and a window whose report
  names another fleet than the last says `fleet <old> is now <new> · wake --fleet <new> comes back to it`
  (`ui/fleetname.go`), the asker included, and a window away at the time on its next report. Bare
  `/wake-name` says the name.

**Residuals, accepted:**
- Between the move and the link there is a window of a few microseconds where the old path resolves to
  nothing: a `wake status` from an agent inside it fails once, a `wake --fleet <old>` is refused, and a
  write of the daemon's own (a park's booking) fails and is reported as unbooked. Taking back an old name
  has the same window between removing its link and the move.
- A crash leaves the link: the old name stays reserved and forwarding until the fleet's next clean exit.
- A manager on a variant claude chose for its name (`manager-atlas-2` while another session held
  `manager-atlas`) reads as an operator's part and does not follow; `/name manager` puts the fleet's back.
- A manager parked by a build before this one is booked under the fleet's name explicitly, and wakes under
  the old one after a rename, as does a manager whose launch was in flight at the moment of it.
- A link deleted by hand while the daemon runs breaks its file writes and its agents' `wake status`, as
  deleting the directory would.
- A `wake --fleet <old>` that lands in the move's window makes a fresh directory at the old name. Empty, the
  undo replaces it and the fleet stays where it was; filled before the link is made (a daemon forked there),
  the undo fails, the fleet stays at the new name, the daemon answers to it and says so, and processes
  holding the old path reach that other directory.
- A process an agent started in the background can outlive the daemon with the old `WAKE_SOCKET`; its
  `wake status` after the exit makes an empty `fleets/<old>` (`FleetSocketPath` creates a socket's
  directory, BUG-21's shape), which `wake fleets` then lists as a stopped fleet.
- On a case-insensitive disk a rename that only changes case is refused as the fleet's own name.

**Held by** `internal/daemon/fleetrename_test.go` (the move, refusals, undo, forwarding, the bare-`wake`
draw, the exit, the report's name, the manager, over a real socket, and with a scripted claude process),
`internal/ui/fleetname_test.go`, and the pty `TestWakeNameRenamesTheFleetOnARealScreen`.

## 2026-10-21 — a signal parks the fleet, and a crash is handed to the park book (the owner)

BUG-53: a machine going down took two fleets (a manager and 27 agents, a manager and 6) with it, because
only `⌃Q` wrote the park book and nothing turned a dead daemon's roster rows back into anything. The spec
says *"If Wake crashes, nothing is lost … Protect this property"*, so this was a bug, and two rulings
came out of it.

- **A SIGTERM or SIGINT parks** — reversing `quitVerb`'s *"neither may park a fleet nobody asked to
  park"* and the 2026-08-11 reading that a signal is the no-verb exit. The owner chose it over leaving a
  signalled shutdown to the crash path, because the OS sending SIGTERM at logout or shutdown is the
  commonest way a machine "goes down" and nobody in that story chose to lose the fleet. `quitNone` is now
  the daemon becoming empty, which has nothing to park. A daemon killed partway through the grace falls
  to the crash path. `wake stop` is still the one ending with no way back.
- **A crash is converted by the next daemon's reaper, not by a restore.** Each live agent has a row in
  `parkready.json`, kept current as its team, colour, name, effort and conversation change; when
  `reapOrphans` finishes a roster row (process gone, pid recycled, group signalled) the row's record goes
  into the park book. A third file, because `sessions.json` is the reaper's to clear and `parked.json` is
  for sessions with no process (2026-08-10); the record is a `parkedRecord`, so it carries no pid. The
  roster stays the proof a session was running when the daemon died: a record with no roster row is
  dropped, a row the reaper retains (BUG-28) keeps its record and stays out of the book, and a book
  record already under that conversation wins. *A daemon restores nothing* still holds: the book is
  offered through `/resume`, `unparkRecord` re-proves the process is gone through `resumeSafe`, and a
  crashed manager returns as the manager because `ensureManager` already wakes a parked one.
- **Not recorded, and not designed around:** what `--resume` loads from a transcript a SIGKILL cut
  mid-turn. A ⌃Q refuses to book a session it had to kill for that reason; a crash cannot choose, and the
  hand-recovery BUG-53 was found through resumed exactly such transcripts.
- **2026-10-22, the owner: a signal interrupts busy agents first.** Waiting out the grace and then killing a
  busy agent lost it, where the same fleet SIGKILLed was recovered - a polite shutdown doing worse than a
  crash. So `quitSignal` (a fourth verb, parking as `quitPark` does) sends every agent whose stdin is open
  the interrupt Esc sends, then stops it; the turn ends as an interrupted one, a recorded shape, and the
  session parks inside the grace. Between turns an interrupt is a no-op claude answers
  (`interrupt-idle.jsonl`), so nothing judges which agents are busy. **It cancels what is queued** behind
  the turn (`cancel_queued`, `interrupt-cancel-queued.jsonl`), unlike Esc: a message typed ahead would
  otherwise run as the next turn after stdin closed and be killed at the grace's end, so such a message is
  dropped at a signalled shutdown. `⌃Q` keeps letting a turn run (reversed 2026-11-07, below). `writeFileAtomically` now syncs the file
  before its rename and the directory after, and `removeFile` the directory after a removal, so a force
  restart keeps the last change to the state files; about 4 ms a file on this machine, on writes made
  when a session changes, held by `TestTheAtomicWriteSyncsTheFileBeforeTheRenameAndTheDirectoryAfter`.

## 2026-10-24 — the session-usage bar sits under the roster, and appears with the first reading (the owner)

The owner asked for a session usage bar at the bottom of the right sidebar and picked from three mockups:
**layout B** (a rule, the bar with its percent, a caption), **hidden until the first reading**, and **no
weekly line**. "Session" is the claude.ai plan's five-hour window, which Claude Code's `/usage` calls
"Current session": the account's, not one agent's context.

- **The signal.** `rate_limit_event`'s `rate_limit_info.unifiedWindows.five_hour.{utilization,resetsAt}`,
  recorded from 2.1.246 on and matching `/usage` on a live 2.1.310 probe. It is not per turn: one on a
  process's first API response, then one whenever a figure moves (a whole percent, or the window resetting
  mid-session, `midturn-two.jsonl`). Older claude names no figure, so it shows no bar. The colour is Claude's
  own verdict: the top-level status, read only while `rateLimitType` names the five-hour window
  (`allowed_warning` warns, anything past it is the limit), since a weekly warning says nothing about it.
- **The daemon holds it** (`daemon/usage.go`, `rpc.Status.SessionUsage`): one reading per fleet, because a
  fleet runs on one signed-in account; a report is pushed only when what it says moves, and a window that
  attaches later is told it at once. Each agent's events arrive on its own goroutine, so a reading can land
  behind a newer one (Codex): a lower figure for the same reset, or a window whose reset has passed beside
  one still running, is kept out; another account's live window, resetting sooner, is taken. On `Status`, not `SessionStatus`,
  so no per-session guard is involved. The reading is never cleared, so once the bar has drawn it stays:
  "hidden" is read as hidden until the first reading, since rows that come and go would move the roster
  for nothing; a new daemon starts hidden again.
- **No timer.** A reset that passes makes the figure stale; the liveness tick the daemon already runs notices
  it on the wall clock (`limitClock`, so a reset slept through is caught on waking) and pushes the reading
  `Lapsed`, drawn as an empty bar and `session · reset 4:09pm`. The reset is a clock time, not a countdown,
  so nothing ticks to redraw it.
- **Drawn per change, never per frame.** The rows are rendered on a report and in `resizePanes`, which every
  change to the sidebar's width goes through; the roster is drawn in, and its clicks resolved against, the
  same `App.rosterHeight`, so the first reading shortening the roster cannot put a click on the wrong agent.
- **Left out** (`deferred.md`): the weekly line, a reading before the first API response, and the per-window
  status 2.1.310 added.
- **Held by** core's decode tests against `question-multiselect.jsonl`, `midturn-two.jsonl`,
  `rewind-conversation.jsonl` and `basic-turn.jsonl`, and a window of an unexpected shape costing the reading
  and not the frame; the daemon's units (readings out of order among them) and two e2e tests in
  `usage_test.go` (the push and a late window, the tick's lapse); the UI's `usagebar_test.go` (hidden, drawn,
  colours, the rows' widths and the strip's row, a resize with no report, the seed, a short pane, and clicks
  on a scrolled roster before and after the first reading); and the pty
  `TestTheSessionUsageBarDrawsUnderTheRosterOnceAReadingArrives`, each mutation-checked.

## 2026-10-25 — a `!cmd`'s output reaches the agent it was typed to, and `@who !cmd` aims one (the owner)

The owner's words: "after i type a ! cmd in the chat bar, it does not auto send the output to the agent's
chat i typed it in? also … i cant @<agent_name> ! cmd in the main room either." **This reverses the Task 12
ruling** that a bang never reaches the agent, the socket or the daemon (`bangapp.go`'s old header); the bang
still runs in the UI, where the operator is, and only its result now travels.

- **What reaches the agent is claude's own record.** Claude Code 2.1.310's interactive `!` writes the command
  and its output as string-content user lines in `<bash-input>`, `<bash-stdout>` and `<bash-stderr>`
  (`testdata/transcript/bash-mode.jsonl`), so Wake writes the same tags, both halves in one line
  (`core.EncodeShellRun`, the tags in `localreply.go`). The output is `bangText`'s - capped at `bangMaxBytes`
  and labelled (`… truncated at`, `… exited N`, `… timed out`) - merged into `<bash-stdout>` as `bangRun`
  merges the streams. Claude Code moves a failing command's merged output into `<bash-stderr>`; Wake keeps it
  in stdout under its own `… exited N` line, which says more. The output is capped again after
  `core.Contained`, which turns each invalid byte into a three-byte rune (Codex), so what is drawn and sent
  stays within the bound. It travels as `rpc.Frame.Shell` on a `FrameSend` and the daemon writes it with
  `Session.SendShell`, so none of the text-reading notes (rename, effort, model) look at it. **Stamped like any
  send** (Codex): unstamped, a bang queued behind a text-only reply opened a turn the daemon never owed - it
  re-owes on the line's `started` lifecycle - so the agent read idle while it answered and a fork or file
  rewind could land mid-turn. The window's queue ignores a lifecycle it did not queue, so nothing is pinned:
  the pane drew it already.
- **The stamp says where it was typed** (`rpc.MessageShell`; with `MessageDirect`/`MessageSolo` beside it when
  the room aimed it). Its answer belongs where a typed message's would (the code review): claude's `started`
  for it sets `Fleet.sending` - a conversation's bang a DM turn, so the room draws none of it while the pane is
  read; a room bang the room's - which `echoSent` does for a queued message and a bang, in no queue, could not.
  Read off the stamp, so a bang that opens its own turn after a busy one is placed too. And as `markSent` does
  for a typed message (Codex's second pass): a bang is in flight once written, so a message typed right after
  it waits behind it and is placed when claude takes it up, and a bang to a free agent places its turn as it is
  written, so a lost `started` costs nothing. A room restore reads it
  the same way: a bang's record (`Event.Shell`) opens the turn claude answers it with, the room's only when the
  stamp is a room send - never by text, since two conversations running one command print one block at one
  moment - and is drawn only when the room aimed it (2026-11-18 below). Without it, a DM bang after a broadcast left the broadcast's turn open and
  restored the private answer into the room.
- **A turn, as Claude Code's is - the owner's pick (2026-10-25) of two.** 2.1.310's interactive `!` starts a
  model turn every time, in auto and default mode alike, which older builds did not. The alternative
  considered is claude's documented `shouldQuery:false`: the line is put on the transcript with no turn ($0, a
  `num_turns:0` result), read with the next prompt or at a running turn's next tool boundary, and survives a
  park. It is one field away, plus the daemon not marking a turn owed.
  `docs/superpowers/notes/2026-10-25-bang-to-agent-findings.md`.
- **It reads back as what the pane drew.** The record is on disk now, so `messageEvents` recognises the shape -
  on string content only, which a typed draft never is, so pasted tags stay the operator's words - and
  decodes it to the echoed `KindUserText` whose text is `core.ShellBlock`, the block `bangEvent` draws. A
  reopen draws it, and `↑` and the rewind targets skip it as they skip every echoed turn. An imported
  interactive session's `!` history draws as blocks too. Either half may quote the tags (`!cat` of a
  transcript): the command closes at the first close that opens the output, the output at the last - so only a
  command holding that exact pair reads back split at it (Codex), the side of the two a `!cat` never lands on. The fence moved from `ui/bang.go` to `core/fence.go`
  (a non-airlock file: it knows no Claude word) so both sides share it.
- **Addressed at dispatch.** `bangResultMsg.To` is fixed when the command starts, so a result that lands after
  the focus moved still goes to, and is drawn in, the conversation it was typed in. An agent that ended or was
  parked by then still has its command run and drawn; nothing is written, and a notice says
  `!command ran here but did not reach @alex: it has ended` (or `is parked`) - never a send that did not happen.
- **In the room, a bang goes to exactly one agent** (`roomBang`, on `App.route`'s answer). `@who !cmd` and
  `@manager !cmd` aim at the agent the router resolved; a parked fleet agent, which the live router skips, still
  has a directory, so `route` answers it for a bang (`bangRoute`) - the bang runs there and says it was not sent
  rather than reaching the manager as text (Codex), and the target line reads `→ @who · direct` (the code
  review: it read `→ @manager` while ↵ did otherwise). The completion menu offers parked names. They run in that agent's `Cwd`, are drawn in the room - headed `@who`, in its thread - and in its held
  conversation, and reach it. `@team` and `@all` are refused with the draft kept, before anything runs, since a
  bang has one directory - a team with no live member too. A bare room `!cmd` is unchanged: addressed to
  nobody, it runs where `wake` started. Any other name (a path, a session outside the fleet) is no bang and
  passes through as typed. A bang is a command for mention mode, so open mode never widens it (`App.route`),
  and the target line and the completion menu read that same route.
- **The room draws a bang as what was said**: `@who !cmd` (bare, `!cmd`) and what it printed, unfenced, on
  the operator's own line. The room draws that line through `youSaid`, whose lines it keeps, so the fence a
  conversation needs showed there as backticks (on main too). Drawing echoed lines as markdown in the room
  instead was tried and dropped: `/login`'s panel is pre-styled lines, which markdown joins into one.
- **A rewind after a bang works either way**: on 2.1.310 a `rewind_conversation` to the prompt before a bang
  succeeds whether `last_seen_user_message_uuid` names that prompt (what Wake sends, since its targets skip
  echoed records) or the bang. A live probe, not a fixture; the findings note §4.
- **`rpc.Frame` grew a word, measured.** The Frame is copied by value on every event and a bool once cost a
  fleet's second 8%, so `Shell` (a pointer) was benchmarked first: `BenchmarkStreamingFleetSecond`, 6×200
  each way, open=1 22.2→21.5ms, open=30 24.9→24.1ms, glamour 72.7→73.2ms - noise.
- **Left out** (`deferred.md`): a bang behind a busy turn is not in the window's queue, so `↑` cannot take it
  back, a `⌃]` behind one ends the turn instead of backgrounding its work, and an `esc` leaves it for claude to
  run after; the room's own bang line is still not restored after a room restore (closed by 2026-11-18, below).
- **Held by** core's `shellrun_test.go` (the recorded records, Wake's stamped line against
  `testdata/input/shell-run.stdin.jsonl`, the round trip with the tags quoted in either half, pasted tags, and
  `shell-run.jsonl` started, answered with a turn and not replayed), the daemon's `shellrun_test.go` (the line
  and its stamp written, the turn owed), and the UI's `bangsend_test.go`, `bang_test.go` and `bangkey_test.go`
  (an invalid-UTF-8 flood among them), each mutation-checked;
  `TestABangIsNotSentToTheAgent(OnEnter)` asserted the old ruling and now assert the shell run.

## 2026-10-27 — a friend sits on the usage bar, chosen with `/friends` (the owner)

The owner asked for "a fully rendered wake dude that's cute … to sit on the usage bar" and picked from three
rounds of mockups: **Skip** (a tug that leaves a wake, the default), **Ollie** (an otter afloat with a coffee),
**Bo** (a baby whale), or **none**, chosen with `/friends` (owner's 2026-10-27 approval).

- **The friends are original art drawn for Wake.** Each is a 51×60 pixel grid, one palette letter a pixel,
  painted from ellipses and polygons in Wake's own colours (Skip's hull is the accent, the water the bar's
  fill) and Wake-chosen hues for the rest, then held by hand in `friendsart_*.go`. They are not in
  `claude-palette.json`: like `identityColors`, they are Wake's choice. Nothing is traced or derived from
  another product. OpenAI Codex's TUI mascot was watched only to learn which protocol it draws with - the
  Kitty graphics protocol, a PNG placed classically and re-sent on every redraw - and no byte of its output
  was kept. Wake uses the protocol's **unicode placeholders** instead, from Kitty's own specification, because
  that is the method made for a TUI: the image is sent once and the cells are text.
- **Where.** 9×5 cells at the sidebar's right edge, the friend's last row standing on the bar's rule, so the
  roster gives up four rows with a reading and five in the corner before one. The rows are the usage block's
  (`App.usageDrawn`), so the roster's draw and its clicks (`rosterHeight`, `Roster.Hit`, `Roster.At`) follow
  them; a pane too short for the friend keeps the bar alone, then the roster alone, as before.
- **A terminal whose `TERM` is Kitty's or Ghostty's (`xterm-kitty`, `xterm-ghostty`, so over ssh too), or
  cmux (Ghostty underneath, `TERM=xterm-256color`), gets images; everything else gets a hand-drawn half-block
  sprite in the same cells**, so the roster's height never depends on the terminal. Read from the env, no
  terminal query (`cmd/wake/friends.go`'s `drawsKittyImages`). A Kitty or Ghostty variable alone is not
  enough (the code review): `KITTY_WINDOW_ID` and `TERM_PROGRAM` leak into every program started from that
  shell, so tmux, screen, zellij, Neovim's and Vim's terminals, and another terminal opened from it, get the
  sprite. `WAKE_FRIEND_ART=blocks` forces it. Sextants were rejected: converted from the art they muddle it,
  and some fonts lack them.
- **Sent once, never in a frame.** Every frame of every friend (nine PNGs, ×4 nearest-neighbour - 204×240,
  past the 9×5-cell box at a Retina display's usual fonts - about 20 KB of escapes, encoded before the
  program starts) goes through the guarded writer from `Init`, which Bubble Tea runs after entering the alt
  screen, and again from `mcpSignedIn`, because `RestoreTerminal` re-enters the alt screen and the spec clears
  a screen's images on entry. Each is a quiet (`q=2`) transmit-and-place with a virtual placement the box in
  size; a frame (`View`) never carries one. A resize sends nothing: the cells are text. A `⌃O` detach ends
  the process, and the next `wake attach` sends them from its own `Init`. Each cell carries its own colour,
  so a cut row keeps every cell's image id; a selection's highlight leaves the placeholder cells as drawn
  (its colour would name another image), ending their colour after them, and a copy drops them - the
  half-block sprite copies as drawn, as the banner's does. Nine frames at ×4 are about 1.7 MB of the terminal's
  image memory per window (×8 was about 7 MB; the owner's ×4 ruling, 2026-10-27). **The corner draws the
  sprite until the images are written** (Codex): the protocol creates an image before a placeholder names it,
  so `transmitFriends` answers `friendsSentMsg` only after the write, and the rows changing from sprite to
  placeholders is what makes Bubble Tea redraw them then; a hand-over drops back to the sprite until the
  images are re-sent, and a failed write keeps it. **The guarded writer had to be fixed for this** (Codex): it overrode only
  `Write`, so `io.WriteString` - Bubble Tea's escapes, the clipboard's OSC 52, the transmission - took the
  embedded file's `WriteString` past its lock. It now overrides both, and `converseModel` seals it when
  `p.Run` returns, so a sequence a command goroutine had yet to write is refused rather than landing on the
  shell's screen or being cut off mid-escape by the exit.
- **The animation is three frames, 400ms apart, off the wall clock while an agent works**, riding the
  heartbeat `beat.go` already schedules only then, and the first frame otherwise. A frame change is the
  cells naming another image, so only those rows redraw and nothing is re-sent; no timer is added. The
  half-block sprite is one static frame.
- **The choice is the machine's.** `~/.wake/friends.json` (`{"friend":"bo"}`), beside `update-check.json`,
  read once when a window opens and written only on a choice, whole (the daemon's `WriteFileAtomically`) and
  in the order choices were made (clipboard.go's `inOrder`); another window takes it at its next start.
  The owner approved Wake keeping it (CLAUDE.md's list of what Wake stores). Missing, unreadable or naming
  no friend, it opens on Skip. `WAKE_FRIENDS_FILE` keeps it elsewhere, and `cmd/wake`'s `TestMain` points
  every wake the suite runs at a file keeping none, so no test reads or writes the operator's own.
- **`/friends`** joins the closed set whole (no recorded init advertises it). Bare, it opens a Picker over the
  focused composer - the room's or a conversation's - drawn as a titled box like `/status`'s; the corner
  previews the cursored friend, `↵` keeps it, `esc` or typing puts the kept one back. `/friends skip|ollie|bo|none`
  sets one at once; any other word is a notice naming the cast. `@who /friends` is a message to who, as
  `@who /board` is.
- **Accepted, not fixed** (Codex's second pass): `⌃C⌃C`'s emergency exit does not take the writer's lock -
  it exists for a renderer wedged while holding it - so a sequence in flight there can be cut, as a frame
  can; the one image write is at start and takes a millisecond. Between Bubble Tea leaving the alt screen and
  the seal, a late image escape is complete and draws nothing on the main screen, which has no placeholders.
  Two windows choosing within one keep of each other: the last write wins, and each window keeps its own
  friend until it restarts.
- **Left out** (`deferred.md`): the friend's face following the bar (drowsy near the limit, asleep at it),
  completion of `/friends`' argument, and images through tmux.
- **Held by** `friendsart_test.go` (sizes, the palette exactly the art's, frames that differ),
  `kittyplace_test.go` (the cells, a cut row, the transmission read back as a terminal would, the chunking),
  `friends_test.go` (the block with and without a reading, none, the sprite, a short pane, clicks, the
  animation and an idle fleet's unscheduled heartbeat, the picker's preview, `↵`, `esc` and typing, the word
  form, a failed keep, the transmission at start and after a hand-over and never in a frame, and a selection
  across the friend), `cmd/wake`'s `friends_test.go` (detection, the file) and the pty
  `TestAFriendSitsInTheCornerAndTheChoiceOutlastsTheWindow`, each mutation-checked.

## 2026-10-29 — Puff, a pufferfish, joins the friends (the owner)

The owner asked for "a pufferfish that has a similar design as the pufferfish emoji" and picked through four
rounds of mockups: **Puff**, puffed round as a ball, with tall oval eyes set wide apart (twice as tall as wide,
a catchlight and a tiny second: the style of eye he named, "like the fire pet in gpt", OpenAI Codex's mascot -
the style only, nothing of its art), and the same oval turned on its side for its mouth (8×4, pink, open in dark
pink). `/friends puff`; it follows Bo in the picker.

- **Drawn for Wake, from shapes**, as the cast was: the familiar look - a round body spiky all over, big eyes,
  small fins, pursed lips, yellow-tan with a paler belly - painted from ellipses and triangles at the cast's size
  and outline weight. No vendor's emoji art (Apple, Google, Twemoji, Microsoft, Samsung) and no other product's
  mascot was traced, sampled or copied.
- **Its frames.** It puffs up and lets it out: at rest, puffed round, between. At the biggest puff its eyes open
  2px taller and its mouth rounds out a pixel - the implementer's recommendation, since the owner did not say;
  holding the face still means redrawing frame 1's eyes and mouth. The half-block sprite's mouth is 2×1 pink a
  row lower, on the belly, where it does not run into the blush.
- **Twelve frames now**, sent once as before: about 28 KB of escapes, and about 2.3 MB of the terminal's image
  memory per window at ×4 (nine frames were 1.7 MB).
- **Nine palette letters** (`y Y l e d f F n N`), none the cast's; `friendsart_test.go` holds the palette to
  exactly the colours drawn.
- **Held by** `friendsart_test.go` and `kittyplace_test.go` as for the cast,
  `TestFriendsPuffPutsThePufferfishOnTheBarAndAWindowOpenedLaterKeepsIt`, and
  `TestTheCommandsChapterNamesEveryFriend` (the manual's `/friends` line carries the words `/wake-help` shows,
  so a friend added without its place on that line fails).

## 2026-11-01 — the transcript behind an ask is drawn at full strength (the owner)

The owner, watching a question card go up: "when there is a question hil pop up it like greys out
the background text to emphasize the question it is asking, can we remove that". Since 0.1.0 a pane
putting an answerable card drew the transcript behind it in `HintStyle` — every row stripped of its
own colour and re-wrapped in Muted's escape pair (`askdim.go`'s `quieted`, behind a `behindAsk` flag
on `DM`, `Room` and the card's page) — so that the card would read as modal rather than as the
newest block. That argument lived in `askdim.go`'s header and in spec
`2026-08-22-question-card-review-design.md` §6; no entry here recorded it, so this is the first
ruling on it, and it reverses it.

- **Removed, not switched off.** `askdim.go`, both `behindAsk` fields, `DM.WithAsk`, `Room.WithAsk`
  and the three call sites went; `menuBlock` lost the bool it returned only to feed them. Every ask
  kind is covered because the flag was `card != ""`, never the kind. The card's own frame, key line
  and styling are untouched.
- **The transcript behind a card is now held to the bytes the pane draws with no card**
  (`internal/ui/cardbehind_test.go`, under a TrueColor profile: at the tests' default of no colour
  the dim was a no-op, which is also why no earlier test saw it). A conversation and a paged card
  are each held to it.
- **No room test,** because the room never draws a card (`App.cardOf("")` is false since the room
  stopped taking an unpaned agent's ask); `Room.behindAsk` was unreachable and went as dead code.
- **The per-frame cost went with it.** Quieting stripped every drawn row of its escapes and wrapped
  it in Muted's pair again, a screenful of rows on every frame while an agent was blocked — paid, by
  `askdim.go`'s own account, for the modal reading. `askdim_bench_test.go` (`BenchmarkTranscriptBehindAnAsk`, `BenchmarkFrameBehindAnAsk`)
  was deleted with it; the second had been failing on `main` since `cardOf` stopped putting the
  room's card, which no gate runs benchmarks to notice. `deferred.md`'s 2026-08-22 card-cost entry
  names the loss.

## 2026-11-02 — a card the pane cannot hold opens on its foot, and the review step is bounded (the owner)

The owner's 2026-11-01 report (BUG-59): a two-question ask walked its questions on ↵ and went dead on
the review. The review drew every question whole, so in a pane that held each question it was cut; the
whole-card rule turned its keys off, and the page opened the cut card on its top with the line that says
so below the fold - a digit typed there was blamed on the draft. The owner asked for both parts.

- **A card the pane cannot hold opens on its foot.** Reverses 2026-10-20's "opens on its own top": the
  rows the keys act on, Submit/Cancel and the key line are what is in view, and the wheel brings the
  question in above them. `placeOf` has one rule for every card the operator has not placed: the page
  opens as far up as the card's last row stays in view - the top anchor for a card the pane holds under the transcript's rows (the
  composer scrolled away, as before), lower for one it cannot. A card exactly the pane's height is
  answerable at rest now, with the transcript's row scrolled off (`TestACardThePaneCanHoldIsAnswerableAtRest`).
  The keys' rule is unchanged: live only while the whole card is on screen (`cardFullyDrawn`).
- **The review step is kept to the rows the question steps take.** A question and its answer are
  each cut to one row (`reviewRows`) with an ellipsis, as a question step cuts a label to its row; the
  heading, the blank under the strip and the blank over the options are gone - the strip's `✔ Submit`
  tab is the heading. For any two-question ask the review is never taller than its tallest question
  step, a bare yes-and-no pair's seven rows included (`TestTheReviewIsNoTallerThanTheTallestQuestion`),
  so a pane that held every question holds the step that sends them
  (`TestTheReviewIsAnswerableWhereverTheQuestionsAre`). The reviews measured the first two cuts - two
  rows per question with the heading kept, then answers still wrapped to three rows - against a bare
  ask and against a label longer than its row, and found each over. This reverses 2026-10-18's
  wrapped joined answer: a multi-select answer longer than its row is cut there with an ellipsis, and
  its ticks are read on the question's own step.
- **The cut line names the cut, over a draft too.** Reverses #184's reviewer choice that a draft over a
  cut card names the draft: the cut is what keeps the keys off whatever the box holds, and the draft's
  own line waits for a whole card.

Traps:

- **The foot is read off the layout a page at rest is drawn in**, never assumed: the pane laid out
  `height+clipped` rows tall, which is the same for every rest up to the top anchor, so the frame
  still lays it out once (`placeOf`). The first cut derived it from the transcript's rows and the
  pinned block's, and both reviews broke it: a task board, the working line or a streamed preview
  above the card, a picker under it, or a composer grown by a draft of blank lines all moved the card
  under the rule. The card's own rows are what is placed, since it is the top of the pinned stack.
  Chrome that grows with the height - a draft's box (`maxComposerRows` bounds it), a preview the short
  pane cut - takes rows from the block again, so the page grows by what it took and is measured again,
  until the block is whole; a pane whose chrome alone outgrows it counts that overflow in `clipped` too.
- **A rest is the step's and the draft's.** `restingAt` keys the stored rest on the ask and the wizard
  step, and a box that emptied outside answer mode forgets it (`draftSeen`), so an answer in your own
  words sent, a stray character deleted or a wheel on one question leaves the next step whole and its
  keys live - a rest keyed on the ask alone outlived the step and opened the next with its top cut
  (the second review).
- At rest on its foot `pageHides` reports the rows moved and the box away, so a press takes the screen as
  drawn and ↵ on a draft brings the box back first - the composer-scrolled-away case's own behaviour.
- The notch test checks the transcript's own lines only once the window's top is in the transcript: a
  card on its foot brings its own rows in first.
- A three- or four-question ask's review can still outgrow a short pane (three fixed rows and two
  per question). It opens on its foot with the key line saying so, and the window has to grow. Left
  (`deferred.md`).

## 2026-10-29 — A send by address is named from Claude Code's session registry (wake-orch's GO)

An agent replying to a cross-session message copies the message's `from`, a `uds:<socket>` address, as its
SendMessage `to` - Claude Code's own tool description tells it to. The room drew that call as a send outside the
fleet (`withSend` found no agent of that name), and the receiver's replayed envelope drew it again: two lines for
one message (BUG-58). A `name [ref]` address did the same.

- **The daemon names who an address reached, from Claude Code's session registry** - one record per running
  session at `<config>/sessions/<pid>.json`, carrying its `sessionId`, `name` and `messagingSocketPath`
  (`testdata/sessions/78871.json`, a sterile 2.1.311 session). `daemon/sendto.go` sets `PeerSend.ToName`, and
  `ToID` when the session is one of its agents' conversations (`conversationRow`, so a `/clear`'s counts) *and*
  the record's own `pid` runs in that agent's process group - another process holding the same conversation, an
  outside `claude --resume`, is no fleet agent, and the room keeps its line (Codex, second pass). The room
  leaves a fleet recipient to its own stream and heads any other send with the name; a conversation heads its own
  sends the same way. Chosen over mapping the socket's PID to an agent's process group: that guesses `<pid>.sock`
  where the registry states the path, Wake starts claude through its launcher so the PID it spawned is not the
  socket's, and it names nobody outside the fleet.
- **Bounds.** Only files ending `.json` are read, never the `.key` beside them, through `os.ReadDir` so a config
  path a glob would misread still works. One directory read per SendMessage by address (a bare name is the
  room's `ByName`, as before; a subagent's send is named by nobody), nothing cached. A missing or unreadable
  directory, or a malformed or nameless record, costs that send its name and nothing else - it is drawn as it
  was sent - and the daemon logs it, since the registry's shape moving is the one way this fix stops working.
- **The room leaves a send to a fleet agent with a process to that agent's stream**, the contract a send by
  name has had since 2026-10-16: an ended or parked recipient draws nothing, so the call's line stays. A
  recipient that ends between the send and its replay, or a send that fails, loses the line, as a send by name
  does; `deferred.md` names the correlation that closes both.
- **`name [ref]` drops the ref only when exactly one record carries the name and every record read.** The ref
  /list-agents prints is not the session id or anything else the registry holds, so when two sessions share a
  name - the case a ref exists for - Wake cannot tell which it picks, and an unreadable record may be the one
  named (Codex, second pass); either way the send keeps today's line: drawn, maybe twice, never lost.
- **A reopened conversation keeps the address** (wake-orch's ruling). Today's registry says who holds a socket
  now, and a PID can be reused, so an old send could take another session's name - a false statement, worse than
  a raw path. `deferred.md` names the route that is safe.
- **A delivered send's receipt is hidden for a name and for a socket.** The receipt names the `to` as sent: `→
  <name> (…)` for a name (`manager-relay.jsonl`), and `→ uds:<socket>; in that session's inbox…` with no
  parenthetical for a socket (`testdata/transcript/send-by-address.jsonl`, a live reply recorded at 2.1.311 in a
  scratch project). The shape follows the address form, not the version; `delivered()` accepts both. A `name
  [ref]` send's receipt is unrecorded, so it is drawn, the direction an unknown shape degrades toward.
- **The registry is Claude's internal**, observed rather than documented, and nothing in `make drift` reads it, so
  CLAUDE.md's Traps asks for a re-check after a claude upgrade. If its shape moves, resolution fails and a send by
  address is drawn as it was before this ruling.

## 2026-11-01 — The terminal's tab title is the fleet's name (the owner)

The owner's words: "when we rename or wake by default, it shows just the name of the fleet like 'sing-dev' or
'harbor'". His cmux tab read `wake --fleet sing-dev`, which is Ghostty's shell integration naming the running
command. Nothing in Wake set a title before this.

- **What is written.** OSC 2 with the fleet's name, from `rpc.Status.Fleet` as every window already folds it
  (`withFleetName`, the seed and every report), so a `wake attach` conversation and a second room on the same
  fleet title alike and a `/wake-name` from either retitles both. The unnamed fleet reads `default`, the
  word Wake uses for it everywhere (`wake --fleet default`, bare `/wake-name`); a socket set by hand outside
  `~/.wake/fleets` names no fleet and reads `wake`. Just the fleet, never the open agent - his words.
- **Wake's own bytes, not `tea.SetWindowTitle`.** Bubble Tea's command writes the same OSC 2 but keeps no
  stack and restores nothing; owning the sequence in `title.go` puts the push, the pop and the title in
  one vocabulary, through the writer the clipboard and the friends already use (`cmd/wake/output.go`),
  from a command, since Update is the goroutine that draws.
- **Once per change, never per frame.** `App.dueTitle` sits in `Update`'s seam beside the history asks and
  the notice linger: one string compare per message, a write only when the folded title (`daemonFacts.title`)
  differs from the last one written (`App.titled`). Written again after an mcp sign-in hand-over, where the child
  owned the terminal. Two title commands can run at once (that re-assert behind a rename's), so each takes
  a turn when asked and `titleOrder`, the clipboard's `inOrder`, skips an older write that would land after
  a newer one (a Codex finding, 2026-11-01).
- **Restore by the xterm title stack.** `converseModel` writes `CSI 22;0t` before `tea.NewProgram` and
  `guardedOutput.handBack` writes `CSI 23;0t` after `p.Run` returns - sealed first, so a title write still
  in flight finishes and a late one is refused, then the pop past the seal, so nothing can re-set the name
  after it. Every ordinary exit (⌃O ↵, ⌃Q⌃Q, a hang-up) returns through `p.Run`; ⌃C⌃C and the signal grace
  go through `restoreTerminal`, which pops after its `?1049l`. SIGKILL restores nothing, as before.
- **Which terminals keep a stack** (read, not measured here): xterm 406+, Ghostty 1.0+ (the window title,
  param 0 or 2) and so cmux, iTerm2, Kitty (ten deep), foot, VTE, tmux (its pane title: `screen_push_title`
  behind `input_csi_dispatch_winops`). WezTerm's tracker says the sequences do nothing (#5800, 2024); nothing
  found for Terminal.app; xterm.js lists the push. Where the pop is not honoured the name stays until the
  shell's own integration writes the next title at its prompt, which is what wrote the command there to
  begin with.
- **tmux.** OSC 2 inside tmux sets the pane title (`#T`) natively, no passthrough; the outer terminal
  changes only under `set-titles on`, and the status bar's window name (`#W`) keeps automatic-rename's
  `wake`. Nothing tmux-special in Wake.
- **Sanitised anyway.** Every report's `Fleet` is `default`, empty or a name `checkFleetName` passed, so
  nothing hostile arrives from Wake's own daemon; `tabTitle` still drops every control character (a BEL
  or an ESC would end the OSC or open another) and every byte that is not UTF-8, because a title is an
  escape sequence's payload and the sink is the terminal - defence in depth, not a claim about the wire.
  Computed once where the name is folded (`withFleetName`), so the per-message check stays a compare.
- **Held by** `title_test.go` (the room and a conversation on open, two windows retitled by one rename,
  `default` and `""`, the sanitising, once per change over twenty frames and repeated reports, the
  hand-over, an older write behind a newer, no terminal), `TestHandingBackSealsBeforeTheTitleIsPopped`
  (a title after the hand-back is refused and the pop still lands; that the seal comes *first* is the
  method's order, which no test sees), the emergency restore's pty test (the pop after `?1049l`) and
  `TestTheTabTitleIsTheFleetsNameAndComesBackOnExit` (vt10x's title on open and after `/wake-name`; on
  the raw pty bytes, off `rawTail`, the harness's bounded tail of what the pty carried: the push before
  the first title, the pop after the alt screen's end, no title after the pop), each mutation-checked.

## 2026-11-02 — claude's retries are said while they run (the owner)

The owner, with the Wi-Fi off: "it just moved the 'thinking timer' but did not show an error saying lost
connection". claude retries for about three minutes before it gives the turn up (BUG-55's path), and for all
of that Wake drew a working agent with a pool word over a ticking age. Each retry is an `api_retry` frame
(BUG-60).

- **Each non-401 retry is a notice, `core.NoticeAPIRetrying`, with `Event.Retry`**: which try failed, how
  many claude allows, the pause before the next and the status the API answered (0 for none). The three new
  wire keys are policed (`attempt`, `max_retries`, `retry_delay_ms`); `retryOf` reads them beside
  `apiNotice`. A 401 retry keeps `KindAPIError`/`NoticeAPIError` and the auto-park.
- **Wording** (the owner's pick): no status is `API unreachable`, the words of the pin that follows a
  give-up, so the two read as one story; a status is `API error 529`, the number rather than a guess at
  "busy".
- **Where**: the conversation's working row, `⚠ API unreachable · retrying in 38s (attempt 3 of 10 ·
  1m 12s)`, then `retrying…` once the pause has run; the room's working line, `@alex ⚠ API unreachable ·
  retrying 3/10 for 1m 12s`, still the oldest turn's row; the roster row's glyph. The strip is unchanged (the
  owner): a network drop marks every row at once. The turn's age stays - it is true; the pool word beside it
  was the lie. Warn colour, no shimmer: a warning, not a pulse.
- **Driven by the frames alone.** Held on `App.retrying` like `compacting`, replaced by each retry frame and
  cleared on the API's answer (a streamed start or token, the turn's tokens, prose, a tool call, thinking),
  the turn's end, the give-up (the unreachable pin takes over), a `/clear`, or a report showing the agent
  not working. A receipt, a queued message's lifecycle, a replayed line, a quota reading or another system
  frame leaves it, and so does a subagent's output (Codex): it rides the parent's session, and a background
  subagent speaks while the parent's own request still waits. A frame gap or a reattach forgets every retry
  with the other turn beliefs (Codex, the reviewer): the answer may have been in the gap, and the next
  retry frame restores it. The countdown reads the clock on the heartbeat ticker a working agent already
  runs; nothing is scheduled.
- **Only a row the daemon reads as working draws any of it** (the reviewer): a turn it reads as idle - a
  peer's message, a background task's note, an auto-compaction (`stateLocked`'s `!owed`) - is pruned on the
  next report, so a roster glyph drawn meanwhile came and went with the frames; `deferred.md` keeps the gap.
- **A 401 retry carries no `Retry`** (the reviewer): it is a login's failure, not a wait, and `Event.Retry`'s
  "nil on every other event" is then true.
- **Not on `rpc.SessionStatus`** (three reflective guards): a client attaching mid-storm draws the working
  line until the next retry frame, at most about forty seconds (`deferred.md`).
- **The roster carries the set behind a pointer** (`Roster.retrying`), since `stopIndex` and the cursor tests
  compare whole `Roster` values and a map field would end that; it is set on the drawn copy only.
- **Held by** `internal/core/apiretry_test.go` (the recording's ten, a 529, a 401, no retry on any other
  frame), `internal/rpc/event_test.go` (the pause crosses as a Duration) and `internal/ui/apiretry_test.go`
  (the three surfaces off the recording, the countdown and its rounding, the status, the narrow line, every
  clearing and non-clearing kind, the prune, replacement, the 401 path, no transcript block, the row budget,
  the room's oldest-turn rule, a subagent's output, a gap and a reattach, every width, the roster's working
  gate), each mutation-checked.

## 2026-11-05 — every way back names the fleet (the owner, via wake-orch)

The owner, after renaming harbor-2 to sing-dev-2 and pressing ⌃Q⌃Q: "have this wording updated". The line he
got said "`wake` reopens the room". Since 2026-10-16 a bare `wake` starts a new fleet, so that line sent every
named fleet's operator somewhere else.

- **The rule.** A line that tells the operator what to type names the fleet by its current name:
  `wake --fleet <name>` and `wake <verb> --fleet <name>` (`rpc.FleetCommand`; the flag is `rpc.FleetFlag`).
  The unnamed fleet is `wake --fleet default` (`daemon.LegacyFleet`). Only a fleet with no name is reached
  bare: a socket set by hand outside `~/.wake/fleets`, where a bare `wake` under that `$WAKE_SOCKET` opens it.
- **A `$WAKE_SOCKET` inside `~/.wake/fleets` reads as its fleet**, as the tab title and /wake-name's own
  notice already do. After a rename that path is gone once the daemon exits, so a bare `wake` there would make
  an empty fleet under the old name. `--fleet <new>` is refused only while the variable is set, and the
  refusal names it.
- **Where the name comes from.** ⌃Q's line uses the last report's name (`App.FleetName`), not the socket's,
  because the daemon drops a rename's old names as it exits and may do so before the line prints. If no report
  named the fleet (an older daemon), it falls back to `daemon.FleetName(socket)`, and ⌃O's line does the same.
  ⌃C⌃C runs when the loop that folds reports has stopped, so the window hands the kill switch each name as it
  is folded (`App.WithFleetNamed`, an atomic). It reads the socket only when no report named one: another
  window's ⌃Q can end the daemon and drop the link first. The other lines read the report in hand, or the
  socket where none is (`wake manager`, `wake stop`'s wait). `FleetOnDisk` names its fleet too, so a stopped
  fleet's report does.
- **⌃O names three commands**: back in, a look, the end, each with `--fleet`. A bare `wake stop` there would
  have ended the unnamed fleet.
- **Held by** `cmd/wake/fleetlines_test.go` and `fleetlines_unix_test.go` (every line for a named fleet,
  `default` and a hand-set socket; ⌃Q's report name over a socket naming another fleet; the socket fallback
  for ⌃Q and for an older daemon's ⌃O; the emergency exit through a rename's link and after it is gone),
  `TestAClientNamesItsFleetByTheNameItHasNow`, the UI's notice, reattach and hand-on tests, and two on the
  real binary after `/wake-name dev`: ⌃Q⌃Q's line (`TestCtrlQAfterAWakeNameNamesTheFleetItReopens`), and ⌃C⌃C
  once another terminal's `wake stop` has dropped the old name's link (`TestCtrlCCtrlCAfterAWakeNameNamesTheFleet`,
  which reads `wake --fleet atlas` without the hand-on). Each is mutation-checked. Since 2026-11-07 the daemon's own refusals name the fleet too, through
  `server.fleetName` (the report's own name): import's and a taken name's (a parked holder's points at
  `/resume`), held by `internal/daemon/fleetlines_unix_test.go`. The orphaned-parent fork arm, which no daemon
  reaches, names no command.
- **A fleet at its cap is never offered a stop** (wake-orch, 2026-11-07). The cap refusal dropped "or `wake stop`
  ends the fleet" rather than gaining `--fleet`. A spawn past the cap wants room for one more agent, and
  ending the fleet is irreversible. The room's one-row notice also cut the flagged command, at about 116
  columns, down to a bare `wake stop`. It names ⌃C, `/resume` and, under a lowered cap, `--max-agents`;
  `TestTheCapRefusalNeverOffersAStop` holds both doors to no "stop".

## 2026-11-03 — your own send draws in the channel it was typed in (the owner)

Dilan suspected "@<team> message does not message everyone in the team", then "it needs to display in chat
when i message that". An investigation found delivery whole: the code fans out to every live member (idle,
working, blocked, silent), and every one of his team sends in ten days reached every member that had a
transcript. The display gap was real: with team X's channel picked, a send to `@Y` or to an agent outside
X reached its agents and was never drawn in the window that sent it, because `Room.admits` asks the
channel's key, which holds only X's members and the manager's seat, and the echo is addressed to Y's.
Only the roster's unread counts moved, which reads as nobody having got it.

- **The operator's own line carries the channel it was typed in** (`Room.typedIn`, set only by
  `Room.appendUser`), and `admits` lets it through in that channel before the key's test. The stamp is
  a table keyed on the line's id beside the lines, as `expanded` is, not a field on `roomLine`: a
  field put every line over the room's allocation budget at the 20,000-line cap
  (`TestRoomBeforeMetadataAllocationStaysBoundedAtTheCap`, 6 KiB a line; main sat 6 bytes under it),
  and only the lines typed in a channel need one. It is pruned as lines leave (`forgotten`, the expand
  set's own helper made generic) and emptied by the room's `/clear`; a restore's merge never drops a live
  line, so it has none to prune there. One predicate
  still: the focus half is unchanged, so a lone `@name` typed later narrows past it, and the line still
  draws wherever it drew before (all, its addressees' thread).
- **The replies stay their own thread's** (Dilan's pick of three): a channel is its team's thread, so the
  other team's answers draw under all and in theirs, not here. A timed notice says so on the send,
  `@backend is outside the frontend channel: replies show under all` (`noteOutside`), on exactly the
  condition that hides the replies - the key does not admit the line. So never under all, never for a
  member, for your own team or for the manager's seat, and never for a broadcast route (wake-orch's
  ruling: `@all` to a lone outsider is addressed to that one agent, and "@all is outside" reads wrong).
  It is said after the echo is drawn, so the send that passes another thousand messages leaves the operator
  reading it rather than the room's `/clear` reminder (Codex).
- **A room bang keeps its dispatch channel** (`bangResultMsg.Channel`, wake-orch's ruling): its echo lands
  when the command returns, and is drawn in the channel it was typed in even if the window moved since.
  Its notice is said at dispatch, and not for a parked or ended agent, which the bang runs for and never
  reaches: no reply will come, and its not-sent notice says so (code review).
- **Restore keeps the channel's own rule.** A channel is per window and in memory, and restored lines are
  re-derived from the transcripts, so they carry no stamp; a window's live lines keep theirs through
  `Before`, which keeps the live tail as it is held. `roomFilter` stays `{channelKey, focus}`: a key always
  names one team, so the name and the key never change apart.
- **Held by** `channelownsend_test.go` (the draw in each channel, the replies, the notice table, the
  broadcast, the bang's dispatch channel and a parked one, a live stamp through a restore's merge and a
  resize, a restored send, the notice over the reminder, the stamp's prune, copy and clear, a line that
  draws nothing) and the pty
  `TestYourOwnSendStaysInTheChannelItWasTypedIn`, each mutation-checked.

## 2026-11-05 — the frame sits one column in from either edge of the window (the owner)

The owner, on a screenshot of the room: "see how close it is to the side? its the same on the right side
with the usage bar, can we add a smidge of a gap, very small just so that the text is not pressed right up
to the edge". `wake-orch`'s GO on the plan; the owner approved one column each side.

- **One column, `ui.SideMargin`**: the smallest gap a terminal can draw. At 100 columns the room wraps at
  74 instead of 76; the roster keeps its 24.
- **At the program's boundary, not in the frame.** `ui.Margined` is the model the terminal runs: it takes
  `2×SideMargin` off a `WindowSizeMsg`'s width, moves a `MouseMsg` one margin left, and draws each row one
  margin in (Bubble Tea erases a short row to its end, so the right margin needs no blanks). The App,
  every surface and every hit-test - clicks, roster targets, drags, dividers, the wheel, the board - work
  in the frame's columns unchanged, so one translation moves them all. The same subtraction in
  `resized`, `mouse` and `App.View` was measured first: 83 in-process tests read the frame's columns and
  went red.
- **A press in a margin is the edge cell's**, clamped rather than dropped: the window's edge stays a
  target, and a drag past it ends on the edge cell, so no handler sees a column off the frame. The
  bound is the newest frame width `Margined` was told, not the App's settled one: mid window-drag the
  old frame is drawn short of a grown window's edge, and a press out there must not land on it.
- **It holds the App boxed** (`tea.Model`, as `App.Update` returns it), so each message's result is
  wrapped for 24 bytes. A struct embedding the App re-boxed it: 3.5µs and 18 KB more a message
  (the reviewer).
- **Under 10 columns the composer's 8-column floor still reaches the right edge**, as it reached
  the window's edge before, and one stale repaint after a hand-over that shrank the terminal can do
  the same until its size arrives. Bubble Tea cuts any row wider than the window, so nothing wraps;
  cutting every row on every frame for those cases was not worth the cost (Codex).
- **§8's breakpoints are the window's width** (`Layout.windowWidth`): `Layout.Width` is now the frame's,
  and read against it a 100-column window lost the roster and a 120-column one its split.
- **Left out**: a vertical margin (not asked). The landing site's clips show the gap from their next
  re-recording.

## 2026-11-07 — a login's resume the old login answers is tried again (the owner, via wake-orch)

The owner's go on BUG-64: "ok yea do bug 64 as well". A login's resume could reach a process still on the
old login, fail, and leave the agent stopped. Either it failed "Not logged in" (2026-10-21), which is no
stop, or it got the old account's limit again (2026-11-06), which became a new stop under the new account.

- **What is retried.** Only a failure of the turn a login's resume started (`loginTry`, carried from
  `resumeOnLogin` through `resumeAsk` onto `agent.login`, and dropped at that turn's end), and only one that
  looks like the old login: an auth failure (`core.NoticeAPIError`), or a usage limit naming the same reset
  as the stop it answered. A limit naming another reset is the new account's own, so it becomes a stop like
  any; an overload or an unreachable API is the turn's own too. The reset's resume and the unreachable
  path's stay one-shot: neither raced a login.
  - **Two limits naming no reset read as the same**, so such a failure is retried. Every limit message
    in the field transcripts named one (2026-10-21 to 2026-11-06), and the cost is bounded: three more
    failed turns over about six minutes.
  - **A 401 is `core.NoticeAPIError` too**, mid-turn retry frames included, so a dead token after a login's
    resume is retried, each try another of claude's own five-minute 401 hangs. In a window the UI's
    auto-park at three (`authRetryParkAttempt`) takes it first, often within that first turn; the parked
    agent leaves the retries (`limited` skips one parking) and waits for the UI's proof of a working login,
    which wakes it but writes no `continue`. With no window, at most three tries.
- **Another turn keeps the retry.** One no login's resume started - the operator's own `continue`, a peer's message - landing
  while a retry waits runs on the same process. A limit naming the stop's reset from it leaves the stop and
  its retry as they were (a "Not logged in" never replaced a stop). Without this, the turns that started
  2026-11-06's stops would have wiped the retry.
- **The numbers: 15 s, 1 min, 5 min**, each counted from the failure before it (`loginRetries`).
  - On 2026-11-06, of 31 resumes sent at one login, the six the old login answered failed 3 to 10 s after
    the `continue`, while others went through from 2 s. So 15 s waits past the longest hold seen.
  - On 2026-10-21 the config file led the login's credential by about a second, and leads up to 6 s were
    seen that day; 15 s covers those too.
  - The minute and five minutes are for a slower process. Five is still under the six minutes after which a
    hand-sent `continue` worked on 2026-11-06.
  - After the third retry, a still-failing agent is a limited account or a dead login. A limit's stop is then
    the one main would have recorded; an auth failure, which left no stop at all before, leaves one that
    waits for the old reset, if still ahead, or the next login.
  - The rationale is held by `TestTheLoginRetriesOutwaitTheHoldsSeen`, the order of use by
    `TestTheOldLoginsLimitArmsARetryAndAFreshLoginRestartsTheCount`, the cap by
    `TestALoginsRetriesStopAtTheirCap`.
- **One timer, only while such a stop exists.** A retry is a time on `usageStop` (`retry`, `tries`). The
  resume goroutine's timer fires at the sooner of a retry and a reset plus its slack (`usageStop.due`). The
  reset alone keeps the slack, since a limit names its reset only to the minute. A retry counts awake time,
  as any timer does; a reset is wall-clock, which is why the liveness tick catches one slept through.
  Nothing is armed while no agent is stopped, and the account file is read only for a limit or an auth
  failure.
- **The re-armed stop records the account signed in now, not the old one** (the brief proposed the old one).
  Under the old account, the next nudge would resume the stop at once and skip the wait the retry exists
  for. Another agent's limit, a stopped agent's own turn end and any config write all run its login check,
  and each would read the old account as "another account". Recording the account signed in now means a
  further login to another account still resumes the stop early, and a fresh login restarts the count.
- **A turn a peer's message started is still resumed** (the owner's go asked for no change). The limit cut a
  turn, and that turn is continued, whoever started it. On 2026-11-06 all 31 resumed turns had begun 0 to
  26 s before the limit, on an orchestrator's relay of a new rule. The narrower option, and the gap that a
  resume can land on such a turn before its first tool, are in `deferred.md`.
- **Held by** `usagelimit_e2e_test.go`'s three over real processes (the old limit again, "Not logged in",
  the cap, each ending in the count of `continue`s the fake received), and `loginretry_test.go` (no retry
  for the new account's own limit, an overload, an unreachable API, the reset's or the network's resume, or
  after the resumed turn went through, ended, failed otherwise, was interrupted or cleared; the retry kept
  through another turn; a reset already past dropped; a due retry resumed as a login's past its
  reset; the tick at a retry; a fresh login's count; the waits). Twenty-one mutations, each red, among them
  every survivor of the adversarial review.

---

## 2026-11-07 — a turn the API failed is not done (the owner approved the fix; wake-orch's rulings)

A turn that failed on the API (a dead login, a usage limit, an unreachable API, a rejected request) read as done:
the roster's `✔`, the DM's `✻ … · done 6:48 PM` and the strip's `N done`, over the pinned notice saying the opposite
(bugs.md BUG-35, the done-line residual). The failure reaches the UI only as a `core.KindAPIError`, which `observe`
routes to the notice row before `Fleet.Observe`, and the result behind it reads idle like any turn's, so the
working→idle edge captured `doneAt` over it.

- **What it shows: nothing.** No `✔` (the row is idle's `○`), no done line, not counted in `N done`. No new glyph,
  and `⚠` is not reused: it means "working, claude is retrying" (`apiretry.go`). The pin already names the failure
  for a 401, a usage limit and an unreachable API; a rejected request keeps its timed notice. The alternative, a
  failure line in the done line's row, is `deferred.md`'s (2026-11-07).
- **How the UI knows: `Agent.failed`**, set by the agent's own `KindAPIError` of any notice kind (a 401 retry
  included) and cleared by its own model output (`core.Event.ModelOutput`): the API answering again, the daemon's
  resume included once it goes through. A local command's reply ran no inference and leaves it, as it leaves the
  auth mark. A subagent's frames are not the agent's turn either way. A denial ends `success` and an interrupt
  `error_during_execution`; neither is a `KindAPIError`, so a turn either ends on its own reads done. A parked or
  ended report and a gap forget it, as they forget `doneAt` (which a tool result or a local command's reply also
  clears; the bit they do not).
- **What does not lift it.** A `/clear` ran no inference. A `/compact` did, but emits no model output
  (`compaction.jsonl`). A turn interrupted before its first block, the daemon's resume included, redid nothing;
  one interrupted after a block (thinking or a tool call will do) was answered, and lifts both. Each leaves the pin
  standing too: on the agent's own turns the pin and the bit read the same model output, so such a turn never
  reads `✔` beside a pin that says the opposite. They part in three places, because the pin is the condition (a
  login, a quota, the network) and the bit is the agent's own turn:
  - any model output on the session lifts the pin, a subagent's included, so a subagent's answer can clear it while
    its parent's failed turn stays not done, as plain idle;
  - a gap forgets the bit and keeps every pin;
  - a park and a wake forget the bit and keep a usage-limit or unreachable pin, which a new process does not lift.

  After either of the last two, a turn that redoes nothing (a local command, an early interrupt) reads `✔` beside a
  standing pin. That corner is `deferred.md`'s (2026-11-07).
- **One predicate.** `turnDone` reads the bit, so the DM's line and its row (`hasBeat`), `Fleet.done`, the roster
  and the strip cannot disagree. Read there rather than gated at the capture: a failed turn Wake did not start
  (`--brief`, no working report) would otherwise leave the turn before it standing as done.
- **Held by** `internal/ui/turnoutcome_test.go`, through `App.apply` with reports: the three recorded failures and
  the auth recording re-kinded as a usage limit and a rejected request (no stream recording of a limit exists),
  each alone and each followed by a healthy turn; a denial and an interrupted turn alone; after the auth failure,
  `/status`'s reply, a park and wake, and a gap; after the unreachable one, an interrupt before the first block and
  one after; and a subagent's failure and answer. Each guard is mutation-checked: the gate, the call, the clearing, the
  subagent gate, the two forgettings, a local command, an interrupt, prose alone clearing it, an error tool
  result and a quota heartbeat.

## 2026-11-07 — ⌃Q interrupts every agent, then parks it (the owner, via wake-orch)

The owner, on the deferred call BUG-53's fix left: "yes for this. it should interrupt but i think on resume
claude can continue an interrupted turn". Until now `⌃Q` let a turn run for `quitGrace` and killed what was
still working at its end. A killed session is never booked, so `/resume all` never brought it back and it
lost what a park keeps (name, team, colour, effort); at best `/resume` found its transcript on disk.

- **The rule.** `⌃Q` stops the fleet the way a signal has since 2026-10-22: every agent whose stdin is open
  is sent the interrupt Esc sends (`InterruptAll`), then its stdin is closed, so a turn in flight ends at once
  as an interrupted turn and the session parks inside the grace. The kill at the grace's end is left for a
  process that does not end after the interrupt. `wake stop` still lets a turn finish; it parks nothing.
  `server.shutdown` passes `parking` to `stopForShutdown`, one condition for both parking quits.
- **A turn picks up when told to, never by itself.** Checked live (haiku, claude 2.1.319, Wake's own argv):
  a turn interrupted mid-`sleep` and its stdin closed exited 0.83 s later; `--resume` and a plain `continue`
  re-ran the interrupted step and finished the task. On disk the interrupted turn ends in a rejected tool
  result and `[Request interrupted by user for tool use]`, and the resume writes one synthetic assistant record
  (`No response requested.`) ahead of the next prompt (BUG-65, fixed 2026-11-10). Wake sends no `continue` on wake: the
  operator chose to quit, and `/resume all` would start twenty turns at once.
  `docs/superpowers/notes/2026-11-07-interrupted-turn-resume-findings.md`.
- **A behaviour change for a blocked agent, approved by wake-orch.** `⌃Q` used to close stdin under an
  outstanding ask, which claude records as a denial (`permission-rule`), the state `⌃C` refuses to cause.
  The interrupt now reaches it first and withdraws the ask as Esc does (`interrupt-pending-basic.jsonl`),
  so the session parks without being told no and asks again when continued. `⌃C`'s refusal is unchanged.
  Checked live with the stdin close in the same burst (haiku, 2.1.319): `control_cancel_request`, the
  rejected tool result, `[Request interrupted by user for tool use]`, `aborted_tools`, and no file written.
- **What is queued is cancelled, and its words are printed.** As under a signal, the interrupt cancels what
  is queued behind the turn: left queued, it would run as a turn of its own after stdin closed, the grace
  would kill it, and the agent would be lost. A cancelled message is in no user record on disk, only in
  claude's `queue-operation` records, which nothing reads back, so no `↑` and no reopened pane brings it
  back (checked live, same probe). So the `⌃Q` notice counts what is pinned ⧗, and the exit line, printed
  after the alt screen is gone, lists each message's words under the agents it was waiting at - once per send,
  a send's copies grouped by their send bytes and words (`internal/ui/parkdropped.go`). A take-back or
  send-now still on its way is listed too: what claude has given back so far and the send-now's own words
  live outside the pin (`recall.go`). The residuals are `deferred.md`'s (2026-11-07).
- **The words** no longer hedge on the grace: "Parking N agents (a turn in flight is interrupted).
  `wake --fleet <name>` reopens the room; /resume and `continue` pick them up." (`ui.WayBack`, one sentence
  for the notice and the exit line.) **Unless the daemon runs another build**: the first `⌃Q` after an
  upgrade reaches the old daemon, as the stale-daemon notice asks, and an older one lets turns run and runs
  what is queued. So the window compares the report's `Build` with its own at the press and, on a mismatch,
  keeps the old "offers back whatever finished in time" and heads the words "a daemon on another build may
  still run these".
- **Held by** `internal/daemon/shutdownstop_test.go`, tabled over both parking quits: a busy agent is
  interrupted once, ends well inside the grace and is offered by the next daemon on the socket; an idle one
  is interrupted harmlessly; a queued message does not keep it running; an outstanding ask is interrupted
  before stdin closes. `internal/ui/parkdropped_test.go` and `cmd/wake/attach_test.go` hold the named words.

## 2026-11-10 — a resume's close is dropped by the record itself, not by what it follows (wake-orch)

BUG-65's entry asked for three conditions: the `<synthetic>` model, the one fixed text, and coming
**immediately after an interrupted turn**. The fix checks only the first two (`isResumeClose`, read in
`messageEvents`), and wake-orch gave its GO on that.
- **Why not the third.** The close follows any turn that had no reply: a kill writes it too
  (`resume-killed.jsonl`). A read-only survey of this machine's transcripts found 4 closes from real use
  (2.1.303–2.1.314), and all 4 followed a tool result, not an interrupt marker. A check on the parent would
  have left every one of them drawn.
  See `docs/superpowers/notes/2026-11-07-interrupted-turn-resume-findings.md`.
- **What the third condition was guarding.** An agent that types the words is protected by the model
  gate: an agent's reply always carries a real model id, and `TestAnAgentThatWritesTheWordsStillDraws`
  goes red without the gate.
- **Where it is dropped.** In the decoder, so the DM's reopen and the room's restore, which both read
  `daemon.History`, lose it alike. A rewind target and `↑` read only typed user turns, so an assistant
  record never reached either; tests hold all four.

## 2026-11-11 — a stopped fleet leaves the list: `wake stop` removes it (the owner, via wake-orch; BUG-21)

A directory with no socket is still a fleet (`fleet.go`), and that ruling stands. What was never decided
was whether a fleet is ever *done*. It is done when nothing in it can come back.

- **Done means**, all read under the fleet's own daemon lock and failing closed: no daemon (the lock taken
  exclusively, which `lock.go` argues is the one unambiguous liveness proof; a socket file alone is
  debris); no roster rows and no `parkready.json` (a crash the next daemon's reaper hands to the park book,
  BUG-53); a park book that is absent or `[]`; and nothing in the directory but Wake's own files. An
  unreadable book or roster is **not** empty, though `loadParkBook` reads one as empty so a daemon still
  starts. `debug/` keeps a fleet (`debuglog.go`: Wake never removes a log), and so does any other file,
  such as a hand-made `parked.json.before-restore-…`. A fleet whose only parked session is the manager
  is parked, not done.
- **`wake stop` is where a fleet ends, and there is no new verb.** It is already the irreversible ending and
  already forgets the parked half, and a second ending verb would have its own refusals. After a confirmed
  down of a named fleet, stop takes the fleet's lock (it waits up to `releaseCeiling` while the exiting
  daemon still holds it) and removes the fleet unless a crash, an unreadable file or a foreign entry keeps
  it, saying what kept it; either way it exits 0, since the stop happened.
- **With no daemon and parked sessions, stop forgets them and removes the fleet** (the owner chose this
  over refusing, 2026-11-11). It names every session it forgets ("Forgot 2 agents parked (alex, manager)
  and removed fleet dev…"). Their transcripts stay on disk. Before this the branch said "`wake stop` is
  what forgets them for good" and could not, and it was unreachable anyway (BUG-72). The unnamed fleet
  (`~/.wake` itself) and a hand-set socket have no directory to remove: they say a daemon must be started
  and stopped to forget them. After a *live* stop the daemon has cleared the book, so a session found in it
  was parked since, by a daemon someone started meanwhile; the stop never named it, so it keeps the fleet
  (the adversarial review's case). What is counted and named is the book's records, every one of them,
  since that is what a stop removes. The report's `Parked` leaves out a record Wake did not mint or with
  no transcript, so the listing can say `parked · the manager` for a manager `/resume` would not offer.
- **A removal that fails after the book went still names what it forgot.** The park book goes before the
  directory, so a directory that cannot be removed (a daemon starting meanwhile wrote to it) leaves the
  fleet with its book already gone, and the stop says so rather than "stays".
- **How it removes.** Old names forwarding to the fleet are read first and removed once the directory has
  gone (a fleet that stays keeps them), so no `--fleet <old>` forwards to nothing. Then Wake's files go one by one with the lock last, then
  `os.Remove` of the directory. Never `RemoveAll`: a starting daemon opens its log before it takes the
  lock, so anything that arrives meanwhile makes the directory's removal fail, and the fleet stays.
- **The listing takes no lock.** `wake fleets` reads `running` off the dial (one statusTimeout for the
  whole list, as `RunningBuilds` did) and every other state off the files. A daemon that takes the dial
  and does not answer (a quit's grace, a wedge) is `running · not answering`, never read off its files as
  a crash or a stopped fleet. A lock held even briefly by a
  listing could make a daemon starting on that fleet refuse.
- **No directory until a daemon starts.** `FleetSocketPath` makes no named fleet's directory (`~/.wake` itself, the unnamed
  fleet's, is still made private), so
  `wake --fleet typo bogus`, `status` and `stop` leave nothing. The forked daemon makes its own directory
  through the `$WAKE_SOCKET` branch, and a bare `wake` makes the one it drew, because that directory is
  the name's reservation.
- **The pool is unchanged.** `nextFleetName` keys on what is in `fleets/`, and a removed fleet's directory
  and links are gone, so its name is free. A stopped directory that was not removed is never adopted.
- **Not in this ruling:** claude's background shells outlive a stop (BUG-73), and a park keeps an agent's
  process group by design. Whether "no stale processes" overrides that is the owner's call.

## 2026-11-11 — `/resume` opens at once: a scanner, a memory, a lookup, a stream (the owner, via wake-orch)

The report: "when i did /resume to bring you back individually, the resume menu took a really long time to
load." Measured on a machine with 640 transcripts and 10 GB (382 over 5 MB, the largest 1 GB), with the page
cache warm and the machine under its own load: **a bare `/resume` waited ~14 s with ~65 s of CPU, a second
open waited the same, and confirming an on-disk row walked the machine again in the daemon.** About 90% of the
CPU was `json.Unmarshal` of every line into a map to keep four short strings; the disk read of all 10 GB is
under a second.

- **The picker's walk runs in the `wake` window, not the daemon** (`cmd/wake/adopt.go` asks
  `daemon.Discoverable`, which dials nothing), so a daemon-held cache would not touch it - and eighteen fleets
  would each hold one. The memory is package-level in `internal/daemon` and lives in whichever process asks.
- **Whole reads stay.** Measured on this machine: 28 of 640 transcripts hold their newest title or prompt
  outside the last megabyte, and the exactly-one-directory proof is a property of the whole file, so stopping
  at the first cwd or reading from the tail changes rows. Reading less was proved unsafe; reading *cheaper*
  was not.
- **A line is scanned, not decoded** (`discoverscan.go`): one pass that skips every value it does not want
  (strings at memchr speed, containers by matching bracket) and hands the wanted keys back raw. ~14 s / 65 s
  became ~2.4 s / 7.7 s, rows identical on this machine's 640 real transcripts (`make drift`:
  `TestDriftDiscovery`) and on a 5.2M-exec fuzz against the decoder. **The one place it is looser than a
  decoder**: it checks structure, not grammar, so a bad escape, control character or number in a key or value
  it skips, nesting past a decoder's depth limit, or a wanted value that will not decode is read where a decoder
  drops the whole line. A write cut short leaves structure unclosed, which it
  drops as a decoder does, so nothing a live transcript does reaches the gap; every line a decoder reads is
  read with the same fields, without exception.
- **What a read found is remembered per file**, keyed on (the file itself, size, mtime), with the stat taken *before* the
  read so a line written as a read ends is a change to the next open and never a stamp claiming the read saw
  it. It remembers the file's words and never the disk's: the proved directory is re-checked on every open, so
  a project deleted since is refused and one made since is proved. Memory is derived, not chosen: one entry per
  transcript at most (every listing, and every pick's lookup, drops the ones that left), and a session whose
  retained text outweighs `entryBudget` - two bounded previews plus `maxCachedText` for the name and directories
  claude does not bound - is not kept at all (it is read every open, as before). A file replaced by a restore or
  a copy that keeps dates is a new file of the same size and time, which the file's identity catches. No timer, no poll, **no warm at daemon start**: that would read every machine's
  transcripts at every fleet's start, for a verb used rarely. The first `/resume` in a window pays once; the
  stream below is what makes that first open instant.
- **A pick reads the transcript it names** (`discoverID`): the confirm no longer walks the machine, and finds
  what the listing finds, fails where it fails, and takes the same copy where one id sits under two projects:
  the listing's order is total (newest, then id, then path), so a sort over the whole machine and one over the
  copies agree even when their times tie. The adversarial review found an unstable sort that picked differently
  from 13 rows up, so a pick would have resumed a copy the picker did not show. A file counts only if its name
  spells the id exactly, so a case-folding filesystem cannot match `AAAA…` to `aaaa…`.
- **The picker opens on the directory listing** (~55 ms here) and fills in as transcripts are read. The
  listing is each session's id, project and age, which is also its place in the list, so a fill never moves a
  row; a parked session needs only an age, so it is complete from the first frame. **↵ over a row still being
  read holds** with a notice, and in the room a set holding one unread row is held whole: the daemon is never
  asked to resume a session whose directory nobody has proved (owner's ruling). The cursor is re-homed to its
  session on every fill (a fill can make a row match the search, shifting the index below it); a fill is
  matched by id *and* project, since one id can sit under two. Closing the picker by any key ends the reads, a
  listing that reaches a typed draft is dropped and ends them, and a later `/resume` supersedes an earlier one.
- **What did not move:** the rows and their order, the name rule (`resumedName`, the newest `customTitle`),
  every refusal and its sentence, and the airlock (the four keys are still spelled in `discover.go`'s const
  block; `airlock_test` and `argv_test` pass unedited).
- **Held by** `internal/daemon/discoverscan_test.go` (the scanner against the decoder: hand-written lines,
  random objects, every torn prefix, mutations, a fuzz target), `discovercache_test.go` and `discoverid_test.go`
  (counted opens, not wall-clock: a second open opens nothing that did not change), `discoverstream_test.go`
  (the listing is back before any read; newest read first; cancel and leaks), `internal/ui/resumefill_test.go`,
  and the benchmarks `go test -bench Discover ./internal/daemon`.

## 2026-11-11 — no process outlives its fleet (the owner, via wake-orch)

The owner's standing rule: "we do not want to leave any stale running processes anywhere." It amends the old
ruling that a park sweeps nothing (`TestParkingDoesNotSweepTheProcessGroup`, `deferred.md`'s clean-exit entry:
"a woken session needs the world it spawned"). That ruling holds for a daemon that lives on, and no further.

- **A ⌃C park inside a live daemon still keeps what its agent started.** The daemon holds each parked agent's
  groups in memory (`worldLedger`, never on disk, so the park book still holds no pid), and a wake, a `/quit`
  of the woken session, `wake stop` or the daemon's exit can still reach them.
- **Every daemon exit sweeps** (`shutdown`, last): `wake stop`, ⌃Q⌃Q, a signal and an empty daemon's exit end
  the groups every agent it held started, parked ones included. After the exit nothing can reach them: the
  park book names no pid and a resumed claude does not manage them (owner, 2026-11-11, "yes" to ⌃Q⌃Q).
- **What is swept.** Not only the agent's own group (retire already did): claude starts a background shell, and a
  hook, in a process group of its own (BUG-73), so the daemon notes, while the agent runs, the groups led by a
  direct child of its group, in one `ps` (pid, ppid, pgid, start), at a stop or park, at a shell's start
  (coalesced per agent) and for the whole fleet at shutdown. One level deep: a daemon a command in the agent
  started is that command's grandchild and is another fleet's. **That rests on claude giving each Bash command
  a group of its own** (checked on 2.1.322), so a group is never noted if it holds a wake daemon or an agent's
  launcher (`holdsAFleet`), whoever led it. `ps` runs in UTC and the C locale, so a start time reads the same
  at the ending as when it was noted.
- **Nothing is signalled on a guess.** A noted group is signalled only while a process noted in it still runs
  under the same start time: a pid is not reused while its group has a member, so a survivor proves the number
  is still that group's. A listing that cannot be read, or lacks this daemon, signals nothing (a leak, never a
  kill), as `processTable` refuses one.
- **The env-marker walk is out** (the owner's agreement via wake-orch). An inherited marker follows an agent's
  process tree into any fleet it starts (`wake new` from an agent makes a child daemon whose agents carry the
  parent's marker), so one fleet's `wake stop` would end another's: the one signal the rule above forbids.
  It also reads every same-user process's environment at each ending, and ends what the operator deliberately
  daemonised from an agent. Left as `deferred.md`'s.
- **A stopped agent that claude holds open is ended.** A headless claude does not exit on stdin EOF while a
  background shell runs, so `/quit` and ⌃C never completed for such an agent (BUG-75, BUG-76). Once an agent is
  stopped and between turns with a shell in `runningTasks`, the daemon ends its process (`endIfHeldOpen`, the
  precedent `lostProcess`): `endProcess` and not `kill`, so a park's label survives for `completePark`.
  **Between turns** is three things, since `owed` is only "Wake asked for a turn" (the adversarial review found
  each): no turn open - claude opens one itself when a background task finishes, so a parent's own output opens
  it and `KindTurnEnd` closes it (`turnOpen`); none owed; and no Wake-stamped message left to be taken up
  (`unstarted`, off the lifecycle's `started` or `cancelled`), so what was typed before a `/quit` is answered
  first. A turn's end looks at the world once more before claude goes, since a shell that started after the
  stop's listing would have nobody to reach it. Ending claude takes its own group with it, as every kill of it
  does; the shell's group stays for a wake, and a session woken from this park answers (checked live).
  Scoped to a shell: a background subagent or workflow ends on its own, so a stop waits for it, but one that
  runs beside a shell is ended with it (a stop is the end). A message Wake sent with no stamp is not counted.
- **`/clear` keeps running background work** (owner, 2026-11-11; claude 2.1.319 stopped killing it). The
  premise "a dispatch from before the clear is a claim about work the model no longer has" is reversed for
  work still running: its row, its backlog and the daemon's replay stay, its ending arrives under the new
  conversation and is named; what had finished was the conversation's and goes (`Fleet.keepRunning`).
  A running workflow's armed stop is still good after one (BUG-77). There is no version gate: a claude older
  than 2.1.319 killed that work and may have sent no ending, leaving its row until the agent ends.
- Held by `internal/daemon/world_unix_test.go`, `world_test.go`, `internal/ui/fleetsubs_test.go`,
  `clearbackground_test.go` (over `testdata/stream/clear-keeps-background.jsonl`).

## 2026-11-18 — a room bang's output folds under its message (the owner, via wake-orch)

The owner's words: when you run a command in the main room, "it should print the output (by default
minimized) in the main room as well under the message that sent it like it does in the dms." The room
already drew `@who !cmd` and what it printed, but as one shaded line: the command and its output ran
together, whatever the length (up to `bangMaxBytes`), and a reopened room drew nothing of a bang.

- **Two parts, one line of text.** The message is the operator's own shaded row (`youSaid`); what it
  printed is the peer fold's Muted body (`foldRows`, `peerFoldRows` = 3 rows, then `⤷ +N lines · ⌃E or
  click to expand`). `⌃E` opens every fold, a click one, through the room's existing line-id set; no
  second fold. A bang's room line stays `@who !cmd\noutput` (`bangLine`), so the split is its first row -
  a command of several rows folds its later rows with the output. `internal/ui/roombang.go`.
- **How it ended is never folded away.** Every row Wake appends under an output opens with
  `bangNoteLead` (`… exited 1`, `… timed out`, `… truncated`), and the trailing run of them is drawn under
  the pointer. Read off the text, so a reopened room keeps it; a command whose last row begins `… ` gets
  that row shown too, which costs nothing.
- **A reopened room draws a room-aimed bang** (it used to read the record only to open the turn its answer
  belongs to). `core.Unfence` undoes the block `Fenced` made, so a live line and a restored one are the same
  text and draw alike; a fork's copy of the record is drawn once (`forkCopies`), and a window that already
  drew the bang live never asks for that session's history (`askRoomHistory`). **Restore cannot show**: a
  bare room `!cmd` (it reaches no agent, so no transcript holds it), a bang whose agent had ended or was
  parked (nothing was written), and a bang typed in a conversation, which stays that conversation's.
- **A copy rejoins what the pane wrapped**, as the old one-line block did (`typedLeadRows`: `typedRows`' match,
  kept as far as the text goes, so a fold's pointer ends it and the message above it still pastes back as the
  one line it was). The output keeps its first row's indent (`bangBody`), which `crossSessionBody`'s trim lost.
  At most `bangNoteMax` rows (what `bangRun` can leave: the cut, how it ended, the group reclaim) count as
  notes, so output that opens its rows with `… ` still folds.
- **No live echo to other windows**, as for any room send: a second window of the fleet sees the bang when
  it reopens, as it sees a typed message. The conversation draws the block whole, as before.
- **`@team` and `@all` stay refused** (a bang has one directory), the draft kept, before anything runs.
- Held by `internal/ui/roombang_test.go`, `bangprivacy_test.go` and `cmd/wake/roombangscreen_unix_test.go`.

## 2026-11-14 — a message that opens with a /command is your own turn, the word in Claude's skill colour (the owner, via wake-orch)

The owner's report, with a screenshot: a message opening `/init-orch you are responsible for …` was drawn as one
orange `⌘` row cut with "…". "When I use a skill in a message it should just be purple / the skill colour and the
message should send normally." It always did send normally (a skill is claude's, and passes to the agent byte for
byte); only the drawing was wrong, and it lost the argument.

- **Every `/name` turn is an ordinary turn.** The conversation's `› you` head and shaded body, the room's shaded
  line, wrapped as prose is and never cut. Only the command word is tinted, in `Skill` (`skill` in
  `claude-palette.json`, held by `palette_test`), by `colourLead` in `chat_blocks.go` - the place the room already
  tinted a leading `@handle`, extended rather than paralleled. A name must be a command's (`commandWord`): a path,
  `/foo.md`, `//x` and `/123go` are words.
- **The tint changes the foreground only.** A span carrying a background reads to lipgloss's wrap as a visible
  blank, so it will not break at the spaces inside it and the first line split mid-word (`/init-` over
  `orch you are …`); the turn's own style supplies the ground. `TestATintedTurnWrapsExactlyAsPlainTextDoes` holds the
  turn to plain `shadedOwn`'s wrap at every width, which a comparison with the whitespace squashed cannot see.
  The room's `@handle` line had the same split before this and no longer does.
- **What a leading `@word` means is the surface's** (`leadMention`). The room tints a handle and the word behind it
  (`@who /skill args`). A conversation's own turn routes nothing, so its `@word` is text: only a `/command`
  opening the message is a skill call. A message the room routed there had its handle taken off before it was
  sent, so the word behind the handle is the call, and the handle stays plain. A word is looked for behind a
  handle only past whitespace: `@internal/ui` is one path. A handle is a name or a team as the router reads it
  (`@deploy_bot`, `@2026q4`), the `/` the one character it never takes. The room tints by shape, as it tints the handle: an
  `@x /foo` naming no live agent goes to the manager as typed and is still tinted (deferred).
- **A reopened conversation draws a skill call as the live one.** Claude records it as its name twice and then the
  arguments, `<command-message>…<command-name>/name</command-name>…<command-args>…`, which drew as raw tags; the
  airlock reads it back as `/name args` (`unwrapSkillCall`, `localreply.go`; `testdata/stream/loop-self-paced-end.jsonl`,
  `workflow-saved-command.jsonl`), only a whole record of string content: a record's tags inside an array block are
  text. A built-in's record is still dropped whole on restore (`deferred.md`).
- **The orange `⌘` row is gone, not kept for Wake's commands.** A typed Wake command is claimed before anything is
  sent (`slash`, `roomCommand`, `mentionCommand`, asked by `submit` for both surfaces), so `/board`, `/wake-help`,
  `/status` open their view and leave nothing in a transcript: there was nothing for the row to draw.
  `/effort` and `/model` with an argument, `/compact`, `/context` and a conversation's `/clear` are claude's and read
  as the turn they are. The one turn a Wake menu writes is the effort and model picker's `/effort high`, claude's
  command with its argument, sent and drawn as a typed one is. `TestEveryWakeCommandIsClaimedBeforeAnythingIsSent`
  holds the premise (that `slash` claims every one, and that a conversation's transcript gains no turn). Whether
  Wake's commands should leave an orange line is new behaviour, left to the owner.
- Rendering and decoding only. What reaches claude (2.1.322) is unchanged; no routing file is touched.
- Held by `internal/ui/skillecho_test.go` and `internal/core/skillcall_test.go`.

## 2026-11-18 — a blurred window draws no caret and no focus colour (the owner, via wake-orch)

The ask: "when I am clicked off the Wake session, i.e. a different terminal window, can the cursor and the
colour around the query bar go away?" The terminal says so (DECSET 1004), Bubble Tea delivers `BlurMsg` and
`FocusMsg` once `tea.WithReportFocus` asks, and a terminal that never reports is a window that is focused.

- **The caret was already bubbles'.** `cursor.Update` blurs on `BlurMsg` (hidden, no re-arm: the tick in flight
  is dropped) and focuses on `FocusMsg` (shown, blink restarted), and `update`'s fall-through already hands
  every unclaimed message to the focused composer. So the caret needed no Wake code, only the messages;
  `windowfocus_test.go` pins it, since a bubbles upgrade is what could change it.
- **The border is Wake's.** `Composer.windowBlurred` joins `blurred` in `boxStyle`, the one predicate, set for
  every composer in `composersFocused` (the loop `withFocus` already ran). The resume picker's search box is
  the other accent-bordered input, and the `/workflows` save dialog draws its own caret (a reverse-video
  cell): both take the flag at draw time. `Refocus` does nothing in a blurred window: a pane that takes the
  keys behind it (a fork arriving, a click) must not light up.
- **A typed key heals a missed report; a wheel or a paste does not.** A typed key cannot come from an
  unfocused window, and a window left dark for good is worse than one lit a moment too long. A terminal
  delivers the wheel over a window without focus, and a paste can arrive in one (a drop on a background
  window, tmux's `paste-buffer`), so neither proves it.
- **Bubble Tea drops a report that shares a read with other bytes.** `detectReportFocus` compares the
  remainder of the read whole, so `ESC [ O` followed by a mouse report is dropped, silently and without keys
  (measured: every case with a neighbour lost it). A click that focuses a window sends the report and the
  press together, so `alignedPipe.Read` moves the last report to the end of the read (`focusLast`; of several
  the last is the state) - **only when the rest of the read is mouse reports.** The first version reordered
  whatever shared the read, and the adversarial review found what that breaks: a paste whose end marker lands
  in a later read took the report into its text, and Bubble Tea's own `ESC [ O A` (Shift+Up in the DECCKM
  form) became the rune A and a blur. Anything else is left as it was, and the report is dropped as before.
  How often a real terminal glues the two was not measured: none was available. **A paste spanning reads is
  tracked** (`alignedPipe.pasting`, `pasteOpen`): the second review found that a paste whose body is nothing but
  report-shaped bytes had its middle read reordered, since `focusLast` sees one chunk and cannot know a paste is
  open. While one is open every byte is the paste's and `focusLast` does not run. That state is lost if the
  chunk holding an end marker is dropped (the pump drops a whole read when the forward queue is full): reordering
  then stays off until the next paste's markers, which is today's behaviour, the report dropped.
- **Known, and Bubble Tea's.** An Escape keypress and a report in one read decode as alt+esc and `[O` with or
  without `focusLast`; a report split right after its ESC across two reads (SSH, tmux) arrives as an Escape
  and `[O`, and disarms ⌃C⌃C - the lone-ESC residual `chunker.step` documents for mouse reports.
- **The kill switch ignores reports for ⌃C⌃C.** They are the terminal's, not the operator's; a mouse report
  still disarms, as any input does. The emergency restore writes `?1004l`, or a wedged exit leaves the shell
  sent a report on every window switch.
- **(Superseded 2026-12-28: there is no hand-over now.) A hand-over needs no code of its own.** Bubble Tea's release turns reporting off before the child runs and
  its restore turns it on after; `TestTheHandOverSwitchesFocusReportingOffForTheChildAndBackOn` pins Bubble
  Tea's order (it reads what Bubble Tea writes, not the tty the child is handed). The hand-over starts from a
  key (`↵` or a digit in the `/mcp` menu), which has already healed a window thought blurred, so there is no
  reset on its return; a terminal does not say what it holds when reporting is switched back on, and a sign-in
  that opens a browser may well return to a blurred window, which costs today's behaviour until the next report.
- **Not done:** the real terminals. Only a pty and vt10x ran; cmux, Terminal.app, iTerm2, Ghostty and tmux
  (`focus-events on`) are `live-testing.md`'s checklist. Held by `windowfocus_test.go`,
  `cmd/wake/focusreport_unix_test.go` and `focusscreen_unix_test.go`.

## 2026-11-19 — the sidebar's sections are boxes

The owner picked variant C of wake-orch's mockups (a team drawn as a box, `│` walls and a closing row), for the
right sidebar only; `/board`'s team dividers stay `──── name ────` (`teamHeaderLine`).

- **A section is a box**: the header is its top edge (`╭── name ──╮`, one row, through `titledEdge`), members stand
  between `│ ` and ` │`, and a `╰──╯` row closes under the last. The agents above the first team are a box too, under
  the pinned `all`, whose row stays the one-row top edge (`allRows` is unchanged; **superseded 2026-11-25**: `all` is a plain rule that scrolls, over a `no team` box). The blank row between sections stays.
- **The closing row rides on the section's last item**, as the header and the gap ride on its first
  (`rosterItem.footer`, `trail`). The window still cuts between items, so `heights`, `grow`, `lastTop`, `window`, the
  wheel and the seam read `rowsForRow` and needed no change; `At` skips the closing row (no one's, like the gap) and
  counts the subagent rows above it. The last window ends on a closing row.
- **A cut box runs on**: a window that starts or ends inside a team draws walls with no edge on that side, and the
  count row stays one full-width row outside every box. The pinned `all` edge is sticky: scrolled over a team's
  walls it still names the channel a click picks (**superseded 2026-11-25**: `all` scrolls away with the list).
- **Rows have the column less four** (`boxInset` each side), 19 at the default 23. `headLine` keeps its budget, now
  at 19: a name is cut at the wall (a hard cut, no ellipsis, as before) and the unread badge is kept; the goal, loop
  and token figures are dropped whole sooner (a working agent's `↓ 550` fits a name of eleven columns, not twelve),
  and a nested subagent's figure goes first. **A workflow's done/started count** needs a name of nine columns or
  fewer, a subagent type such as `code-reviewer` loses its token figure, and a tool argument has 17 columns after
  its indent, so a long one is cut with an ellipsis sooner (`Read(internal…)`, `Grep(parseFra…)`). **The nesting cap `maxSubDepth` (2) was
  derived from `general-purpose` fitting whole at depth 2 in 23 columns; in 19 only the top level fits it whole**,
  so a nested one is cut at the wall (`general-purpo`); the cap is now a bound on the indent, pinned from below by
  the recorded nest. A team name up to 15 columns shows whole in its edge (17 before).
- **State is the channel's**: the edge, walls and closing row are the accent while the channel is picked and muted
  otherwise (`channelStyles`); the cursor on a header brightens and bolds the name only.
- **Accepted edge cases** (owner, via wake-orch): a roster that opens on a team has `all`'s top edge directly above
  that team's; and a drag copies the walls it covers (a double- or triple-click does not: box-drawing runes are gaps).
- Held by `internal/ui/rosterbox_test.go`, `cmd/wake/boxscreen_unix_test.go`.

## 2026-11-19 — a sidebar click opens a new column, and an agent can be dragged out to place it (the owner, via wake-orch)

The owner runs 40-50 agents and `⇧↑↓` through the sidebar takes too long: "a click and a drag should get any agent
onto the screen fast." Rulings, each held by `internal/ui/agentdrag_test.go`, `sidebarclick_test.go`,
`agentdragdraw_test.go` and `cmd/wake/sidebardragscreen_unix_test.go`:

- **A click on an agent row opens a new column at the grid's right end**, next to the sidebar, whichever pane
  holds the keys - not "here" (the focused pane) as before. `openInNewPane` is the one placement
  (`Grid.OpenRight` after the last column), so the click and a drop that is not below a pane share it. *(A window
  that carries one column does not add one: see 2026-11-20 below.)* With four or more columns at width the window
  slides and the room goes off screen, kept in the grid. **Nothing caps the columns in a window that carries more
  than one**: ten clicks make ten (`TestTenClicksLeaveTenColumnsAndNothingCapsThem`); the owner is to decide
  whether they want a cap, and none was built. An agent already on screen is focused,
  never opened twice. A team header still picks its channel; a workflow or dispatch row opens its agent here.
- **A press on an agent row arms a drag; it selects nothing.** Motion of two cells (`dragSlop`) makes it live;
  letting go before that is a click. The target is the press-time agent (the roster re-ranks on every report), and
  an agent the fleet no longer holds opens nothing. **The cost is the sidebar's drag-to-copy on an agent's row:**
  an agent's name can no longer be copied by dragging or double-clicking it. Headers, the usage bar, the friend
  and blank sidebar cells keep it (a wider cut was offered and not taken).
- **Drop zones** (`dropZoneFor`, a pure function of the layout): over the sidebar's rows, nothing (letting go
  cancels); an agent already on screen, its pane focused - a drag never moves one; the bottom half of a pane
  `Grid.CanOpenBelow` allows and a column tall enough to split (`SplitRowsIn`), below that pane - in a split
  column that takes the lower slot, `Grid.OpenBelow`'s own rule, and the displaced conversation keeps its
  transcript off screen; anywhere else, a new column *(the pane shown, in a window that carries one column:
  2026-11-20 below)*. The bottom half of a lower pane is a new column, since nothing sits under the bottom of a column.
- **Esc, any other key, a resize, a button-less motion and a drop on the sidebar's column cancel.** The column
  counts at every row, the awareness strip under it included. A button-less motion is what a terminal reports
  after a release that never arrived; one that reports none leaves the tag and outline drawn until the next key
  or press. Esc is consumed: it must not also interrupt the agent in the pane holding the keys. Any other key
  ends the drag and does its own job, as a keystroke clears a highlight. **An esc pressed while reports are
  arriving can reach Bubble Tea in one read with the next report** (`\x1b\x1b[<32;61;6M`), which decodes as
  alt+esc and the runes `[<32;61;6M`; the kill switch's pipe cannot split them (Bubble Tea's reader waits on
  the descriptor, so a held remainder would never be read), so after an alt+esc that ended a drag one
  report-shaped key is dropped (`strayReport`).
- **It is drawn as a tag and an outline laid over the assembled frame**, the screen selection's mechanism
  (`overlayAgentDrag`): the agent's name in its hue at the pointer, and the zone's box where the agent will be -
  a new column's own share once it holds the keys (the pane it replaces in a window that carries one column),
  a drop below's lower slot, an open agent's own pane. The outline's cells are built when the zone
  changes (a layout that changes mid-drag - a spawn, a `/quit` closing a pane - leaves the drawing stale until
  the zone does; the drop recomputes it), and the box is where the pane lands to the cell, held by
  `TestAnOutlineIsExactlyWhereTheAgentLands` at seven widths with up to five columns open and
  `TestTheNewColumnOutlineInAOneColumnLayoutIsThePaneItReplaces` in a window that shrank, each checked by the pane's
  laid-out size and the draw's own hit-testing, not by the code that places the outline. Only the splice is
  per motion, exact over wide characters (about 185 µs against the 245-280 µs a two-pane `View` already costs,
  `BenchmarkLiveDragOverlay`), and a frame with no live drag is returned as it came. Nothing re-lays out until
  the drop, as with a divider drag.
- **A Shift-click opens below the focused pane, as `⌃B` does** (its refusal too, `noRowBelow`, with the cursor
  left where it was). Bubble Tea 1.3.10's `MouseMsg` carries Shift, but Ghostty and cmux (and Kitty) hold a
  Shift-click back for their own selection unless the program sends XTSHIFTESCAPE, `CSI > 1 s`. Wake sends it
  in the write that pushes the title stack and sends `CSI > 0 s` with the pop (`handBack`), in the emergency
  exit (`restoreTerminal`) and around a hand-over, since the setting outlives the program. A SIGKILL, or a panic
  in a goroutine of Wake's own that Bubble Tea does not recover, leaves it set, as it leaves the mouse modes and
  the title stack. **The terminal
  cannot be asked for its setting first, so "given back" is the terminal's default** - a terminal configured to
  capture Shift always is left releasing it until it is told otherwise. **The trade:** while Wake is open, a
  Shift-drag in those terminals no longer starts the terminal's own selection (`live-testing.md` §4 named it the
  escape hatch); Wake selects and copies everywhere itself. A Shift held through a drag changes nothing, and
  Shift on an agent already on screen only focuses it. Which terminals deliver a Shift-click (cmux, Ghostty,
  Terminal.app, iTerm2, tmux) is a hand check, `live-testing.md` §4.

## 2026-11-20 — in a window that carries one column a sidebar click replaces the pane on screen (the owner, via wake-orch)

Revising 2026-11-19, the owner's words: "if the pane is small to only fit one window, when the user clicks on an
agent in the right sidebar, it replaces the window currently open on the screen, like it does when there's only
space for one chat rn." A new column in a one-column window was drawn alone and slid the others off screen, so
every click piled another column up behind it.

- **`openInNewPane` asks the layout.** `Layout.Capacity()` is how many columns the window can draw, and it is
  `Regions`' own count, not a copy of it: `Regions` draws `min(Capacity, columns)`, so the line cannot drift from
  what is drawn (`TestCapacityIsHowManyColumnsRegionsDraws`, at every width 40-320 with every sidebar choice and
  one to twelve columns). It is one below the takeover width, and at it (roster shown) three. With a capacity of
  one the click is `openDMWith`'s: it replaces the focused pane, and from the room it takes the column beside
  it, since the room is never replaced - the group chat is drawn no more, and `⇥` brings it back. Otherwise a new
  rightmost column, as before; the wide-window slide stays, with no cap. It is read at the click from the layout as
  it then is, so a resize is picked up the next time and nothing is cached or computed per frame.
- **A drag's new-column drop in a one-column window replaces the shown pane**, the same function. Its outline is
  the pane it replaces - half a column when that pane is half of a split one. **Every outline is the pane in the grid
  the drop would produce** (`zoneRect` applies the drop's own grid operation - `Grid.OpenEnd`, `App.here`,
  `OpenBelow` - and reads `paneRect`), so it is where the agent lands by construction; found by probing the
  revision, since a split column beside a one-column window had the outline cover the whole area while the agent
  landed in half of it (`TestTheNewColumnOutlineInAOneColumnLayoutIsThePaneItReplaces`). **A drop below is unchanged** and the grid
  allows it there: the drawn column splits and holds two panes, so a below drop adds no column and leaves nothing
  off screen (`TestABelowDropInASingleColumnLayoutStillSplitsTheShownColumn`).
- Held by `TestAClickFromTheRoomInASingleColumnLayoutTakesColumnOne`, `...FromAConversation...ReplacesIt`,
  `...FromTheRoomWithAConversationOpenTakesItsColumn`, `TestTenClicksInASingleColumnLayoutLeaveOneConversationColumn`
  and `TestTheSingleColumnLineIsTheLayoutsCapacity` (a window one column short of the takeover width replaces, one at
  it adds). `fits` has no floor of one: a window at the takeover width carries three beside the roster, so the
  floor was unreachable; `TestCapacityIsHowManyColumnsRegionsDraws` asserts a capacity of at least one at every
  width (it follows `Regions`, so it cannot catch a wrong `Capacity` value - the hand-worked table in
  `TestCapacityIsOneBelowTheTakeoverWidth` does), and a constant that broke the invariant fails there.
- **One consequence, as `⌃D` has it.** From the room in a one-column window that still holds three or more columns
  (a wide window that shrank), the click takes column 1 - a conversation off screen, which stays in its
  transcript and the `⇥` ring. The room is the pane shown and is never replaced, so this is `openDMWith`'s rule, the
  one the owner named; opening in a new rightmost column from there instead is the alternative, if he prefers.

## 2026-11-22 — a stop interrupts first, and a hard kill fires on its own after the grace (the owner, via wake-orch)

The owner's design, in his words: "interrupt, stop, sweep; force-kill only if truly stuck", with the kill automatic.
It amends spec §5 ("stop does not signal; a hard kill is behind a confirmation and never the default") and the
"Stop closes stdin; it does not signal" entry under Settled, and it supersedes #251's bounded 30 s kill, which
the spec forbade and which skipped the grace for an agent whose queue was full. The reasoning that stood in the
spec's way - a kill mid-`Edit` leaves a half-written file - is met by the order: the interrupt ends the turn at a
tool boundary the way Esc does, so by the time anything is killed the agent had the grace to finish.

- **One rule for every stop.** `/quit`, a team's `/quit` and `/manager-stop` (all `rpc.FrameStop`: no new frame,
  so no `managerVerbs` verdict and no mixed-build break) and `wake stop`, with `⌃Q` and a signal as before, all
  interrupt (`InterruptAll`: the turn in flight ends now, what is queued behind it is cancelled), then close stdin,
  then leave `retire`'s sweep to end what the agent started. `wake stop` used to let turns run to the end of the
  grace; the owner included it so the spec states the rule once.
- **`quitAgent` is that, on two goroutines.** One notes the world while claude lives, interrupts and stops
  (`interruptThenStop`, shared with shutdown's `stopForShutdown`); the other waits the grace (`endAfterGrace`). They
  are separate because a stdin write can block - an agent that reads nothing, with a full queue, is exactly the
  agent the kill exists for - so the grace is armed whatever becomes of the interrupt and whether or not a queue
  would have taken the stop. A stop is not queued behind what the agent was sent any more: the queue was where a
  wedged agent's stop used to wait forever or be refused.
- **`endAfterGrace` is the one grace-and-kill, shared with shutdown.** It waits on `a.gone` against one timeout
  (no poll: `waitForAgents`' 20 ms loop is gone), and for an agent still there at the end notes the world again
  before the kill, so a group started during the grace is swept with it - the case #251 left running (a group
  started 400 ms after the stop, no task event: `TestAQuitEndsAnAgentThatIgnoredBothAndSweepsAGroupItStartedMeanwhile`).
  The grace is the existing `quitGrace`: it is the stuck bound, not the normal path. A heeded interrupt ends an
  agent within a second or two, and shortening it would also shorten `⌃Q`'s, which needs the time for a turn to
  reach a clean stop and write its transcript.
- **A blocked agent is quit like any other, and its ask is withdrawn.** `⌃C` still refuses one, because a park's
  stdin close reads as a denial that survives the wake. A stop has no wake, and its interrupt reaches the ask
  first and withdraws it as Esc does (`interrupt-pending-basic.jsonl`), so nothing is denied.
- **`endIfHeldOpen` is a park's backstop, not a quit's.** A stop's interrupt frees claude from the shell that
  held it open (BUG-75/76). Checked live on 2.1.329 with the backstop disabled in a scratch build: after a
  `/quit` of a Haiku agent with a background shell, a running subagent and a foreground command in flight, claude
  exited by itself 1.0 s later and took all of them, with no kill. So a stop does not call it, and its turn-end
  refresh skips an agent being quit (`agent.quitting`, which `wake stop` sets on every agent too): with the
  backstop on, the same take ended in the same 1.0 s but by a SIGKILL at the turn's end, a kill on an agent that
  had ignored nothing. An agent that ignores the interrupt and is held by a shell waits for the grace and is
  killed there, its world noted again (`TestAQuitEndsAnAgentThatIgnoredBothAndSweepsAGroupItStartedMeanwhile`);
  the turn-end refresh stays for a park (`TestAShellStartedAfterTheParksListingIsSweptWhenItsTurnEndsTheAgent`).
- **A second `/quit` starts nothing** (`agent.quitting`, which is also the park-ready fence the old `stopQueued`
  was: the record is dropped when the operator asks, so a crash in the grace does not park what was ended).
  **A quit beats a park, in either order** (found by review): `⌃C` on a busy agent closes its stdin, so a `/quit`
  after it cannot interrupt, and the turn ending inside the grace would have completed the park under a quit the
  operator typed. The quit withdraws a park in flight (a session ended by a quit is never a parked one, as a kill
  already said), a `⌃C` of an agent being quit is refused, and `⌃Q` does not book one. Interrupt first with `esc`
  and park second, or just `/quit`.
  A message typed ahead and not yet written when stdin closes is reported as unwritten to its sender; the
  interrupt would have cancelled it.
- **What stays true, and what is claimed.** The transcript stays on claude's disk and `/resume` can reopen a quit
  session's conversation in a new process (`TestAQuitSessionCanBeResumedFromItsTranscript`), including one the grace
  killed: a `--resume` closes a turn a kill cut, as `resume-killed.jsonl` records. The live agent and what it was
  running are gone. So `/quit` is no longer called "irreversible" in the docs, nor is `wake stop`
  the "only irreversible verb": it is the most final one, since it also forgets the park book.
- **Measured live (claude 2.1.329, Haiku, a scratch daemon, a project under /tmp).** An agent mid-turn with a
  background shell, a subagent's `sleep` and a foreground command, then `/quit`: on `origin/main` it was still
  working 60 s later with all of its processes alive (the turn runs to its end); on this branch the agent ended in
  1.0 s and every process of the take was gone by then, claude having exited by itself.
- Held by `internal/daemon/quit_unix_test.go`, `shutdownstop_test.go`, `crashpark_unix_test.go` and
  `world_unix_test.go`, each checked by a mutation that turns it red (no re-note, no grace goroutine, a grace armed
  behind the interrupt, no interrupt, no once-guard, no fence, no note before the stop).

## 2026-12-01 — the team-quit confirm is drawn as a question card (the owner, via wake-orch)

The owner's ask: "the /quit @team confirmation menu should look like the askUserQuestion menu, not the small one
that it is now". It is still a `Picker` (`Cards.Reconcile` would delete a card it cannot find in a report), so it
shares the card's drawing and none of its lifecycle.

- **One frame.** `Cards.draw`'s geometry became `cardFrame`, which both the card and `Picker.quitView` call: the
  warn-coloured box, the `⚠` headline in the top edge, the key line in the bottom. The question is wrapped by
  `questionText` (the card's own, never cut), each option is `optionRow`, and the cursored one's description is
  in one slot under them (`quitSlot`: the card's `detailBlock`, wrapped rather than cut - a description is what
  the quit does - held to the height of the taller of the two, so a ↓ changes its words and moves nothing; the difference is
  `detailBlock`'s empty slot row, never a blank one, because `cardFrame` trims a body's trailing blank rows and
  a blank-padded slot goes short exactly when no parked line follows it).
  *Amended 2026-12-03:* the owner first chose every option carrying its own description (variant A of the
  mockups) and, seeing it with the cursor on `never mind`, said "the description at the bottom still says ends 3
  agents, which should show only when the user is on the choice that will quit the team". Variant B, the card's
  own habit, replaced it. `TestOnlyTheCursoredQuitOptionsDescriptionIsDrawn`,
  `TestTheKeysSwapTheQuitConfirmsDescription`, `TestTheQuitConfirmDoesNotChangeHeightWithTheCursor`.
- **The wording was wrong and is fixed.** The old header said "a quit cannot be resumed". A quit ends the live
  process and leaves the transcript, which `/resume` can reopen (`quit.go`, decisions 2026-11-22). The card says
  "Ends them now. Their conversations stay; /resume can reopen one.", and "for good" appears once, on the option
  that ends the live agents. `TestTheQuitConfirmClaimsNothingAQuitDoesNotDo` holds both.
- **Who stays parked is on the card**, held from the open (`Picker.Parked`), and the timed notice that used to say
  it is gone: two lines saying one thing is one too many, and the card is where the choice is made.
- **A short pane keeps the quit row and the key line.** The pane clips a menu from the bottom, which on a 10-row
  card would take them first. `pickerView` hands the room (`menuRoom`, as `resumeView` does) and the card is
  drawn in the fullest of three forms that fits (`quitView`): everything; the question and the two options (no
  description slot, no parked line); the same with the members counted, not named. The last is for a team whose
  names alone would fill the pane (45 members at 94 columns are five rows of question). The names are on the
  card whenever the pane can hold them with the options. `TestAShortPaneKeepsTheQuitRowAndTheKeyLine`,
  `TestALongTeamFallsBackToItsCountBeforeTheQuitRowIsCut` and `TestAPaneGivesTheQuitConfirmItsRoom` (the room
  and a conversation, 2 members and 45).
- **The key line drops `esc cancel` whole when the edge is narrow**: the bottom edge keeps `titleMinBorder` of border
  beside its label, so a line that fits the card's inner width can still be cut mid-word. Held from 30 columns up
  (`TestTheQuitConfirmsKeyLineIsNeverCutMidWord`); the move keys alone fit from 25 columns, and narrower than that the
  edge cuts even those.
  *Amended 2026-12-09:* the fitting was `quitKeys`, a copy of the edge's geometry; `cardFrame` now hands every card the
  edge's real room (below) and `quitKeys` is gone.
- **Who stays parked is drawn only in the fullest form.** With the description slot it is the first thing a short pane
  drops, and the timed notice that used to carry it is gone, so a pane that cannot hold the whole card says nothing
  of parked members: the choice and its keys are what must stay on screen.
- **Keys and behaviour are unchanged**: the cursor opens on `never mind`, ↓ ↵ quits, targets are held, esc closes it,
  ⌃C closes it and parks, it yields to a card in its pane and closes on a focus change. The drawn key line is in
  `/wake-help` (`quitConfirmKeys`).
- **A lone `@` names nobody.** `/park @` and `/quit @` resolved the empty handle as team "", which is `aim`'s
  single-agent sentinel: they took the single-agent branch with a zero `Agent` and wrote a frame naming no
  session. `aimAt` now answers the usage line (`TestALoneAtSignAimsParkAndQuitAtNobody`). `/resume @` had the
  same hole one verb over - team "" is every parked session wearing no team, and it woke them all - and now
  says nothing is named and lists what is parked (`TestResumeOfALoneAtSignWakesNobody`). On a real screen `↵`
  over `/park @` with no trailing space completes the first offer instead of sending; with one it reaches
  `aimAt`, which the in-process tests hold.
- **Not done, and why:** the card clips its right wall. See `deferred.md` (2026-12-02): every card is affected, so it
  is its own change. *Done 2026-12-09* (below).

## 2026-12-02 — the room's `@` menu puts the agent last messaged first (the owner, via wake-orch)

The owner's ask, approved as written: "bring the last agent in the list that I messaged to the top of the filtered
list." The next message usually goes to the agent the last one did, so the room's addressing menu opens on it and
the cursor starts there: `↵` or `⇥` is one press.

**Amended 2026-12-22 (the owner, via wake-orch): every match, not one agent.** One remembered agent was narrower than
the ask. After `@cg-orch` and then `@alex`, `@cg` had no leader, since the one agent remembered did not match what was
typed, and the menu fell to attention order; the owner hit it in a team's chat and in main chat alike, and read his
own words, "the last agent *in the list*", as the most recent agent among those matching what he types. Found from
the transcripts: his sends were direct (the uuid's team bit is clear) and each wrong menu followed a direct send to
someone else. Each rule below says what it became; the counting rules did not change.

- **Which menu.** The room's *leading* `@` only (`App.addressees`, asked with `leading`: nothing but chips before
  the `@`). A mention in the middle of prose addresses nobody, and a conversation's menu (`conversationMenu`) is a
  different surface; both keep today's order.
- **What counts as messaging an agent** (`lastmessaged.go`): a room send that names one agent and reached it alone
  (`roomRoute.messaged`); anything sent in that agent's own conversation (`sendDM`, after its refusals and the
  `/model` and `/effort` pickers, so a send to a parked or ended agent counts for nothing; a busy agent's queued
  message and `⌃]` count the same); a `!cmd` once `deliverBang` has written it to a live agent (the agent receives a
  turn from the operator, 2026-10-25). **Not** a team (a team of one included), `@all` (a fleet of one included),
  an unaddressed line (the manager by default: it goes to the manager with the text untouched, where `@manager hi`
  strips the mention - the discriminator `roomBang` already reads), an open-mode mention that reached the fleet
  (one that reached exactly one agent counts: the rule is where a send *actually* routed), a mention of a parked
  agent (the manager relays it), or a Wake command (`@who /status`, `/color`, a bare `/model`: they reach no agent).
  Claude's own command (`@who /compact`) is written to the agent and counts. The manager counts when named
  (`@manager`, its drawn `@manager-<part>`) and when typed to in its own pane. **A draft with no words and no image
  counts for nobody**: a bare `@alex` (or the `↵` a name typed in full takes) sent an empty message that core and
  the daemon refuse, so alex was not messaged (found by the adversarial review). Since 2026-12-13 such a draft is
  held and never sent, so `messaged` no longer reads the images. **Not counted: an answer typed into a question card or a deny's reason** (`FrameAnswer`/`FrameDeny`, not
  `sendDM`) - a reply to what the agent asked, not a message; the one reading of "anything typed and sent in its
  pane" this leaves out, raised with the owner. A `!cmd` counts when it is *delivered*, as the owner's rule says: a
  slow one that lands after a later send takes the lead back, and an open menu catches up on the next key.
- **What moves.** Every agent messaged that matches what is typed and is live (`State != parked`; an ended row is
  already off the roster), **newest message first, above the agents never messaged**, which keep the roster's order
  behind them, then the teams, then `@all` (was: only the one agent last messaged, and only when it matched). A bare
  `@` floats every live agent messaged the same way. **A parked agent never floats**: it keeps its place among the
  agents never messaged, and the next most recent live match leads; woken again, it is back among the messaged, since
  a park does not clear the list (the owner's 2026-12-22 answer; his 2026-12-02 rule 5 only hid it while it was not live).
- **A name typed in full still goes first, ahead of the agents messaged.** `bounded()` hoists the exact word so
  `↵` leaves it as typed (`typedAs`, 2026-10-12; it sent it then, and since 2026-12-13 holds a bare one), and it runs
  after `addressees`. With `@cg` typed in full, an agent named `cg` and cg-merge-agent messaged, the other order
  would put cg-merge-agent under the cursor and `↵` would replace the typed `@cg` with it. The two now share one `floated`; `TestAWordTypedInFullBeatsTheAgentLastMessaged`
  holds it.
- **Memory.** `App.messaged`, session ids newest first and each once (was one id, `App.lastMessaged`): per window, in
  memory, never in a frame or a file, so a new window starts in the roster's order (a window orders the roster itself,
  so a fresh one is compared with another fresh one). Messaging an agent again moves it to the front (`withMessaged`,
  which builds a new slice; the App is a value), and the list holds at most `rpc.MaxAgentsCeiling` ids, the most a
  fleet runs at once, the oldest going first (an ended agent's id stays until the newer ones push it out). An id, not a name, because names are reissued; the menu draws its current name, so a
  rename follows. A `/clear` does not change the roster's id; a wake after one files the agent under its conversation,
  and `rekeyed` swaps the id in the list, in the place it held (`rekeyedMessaged`; a conversation already there keeps
  its newer place). A recall does not forget (it was messaged), a write that fails does not roll it back. Nothing is
  added to `rpc`, so the `SessionStatus` guards are untouched; cost is one id-to-offer lookup per menu build, over the
  roster and at most that many ids.
- Held by `internal/ui/completionlast_test.go`, `lastmessaged_test.go`, `messagedlist_test.go` (every match floats newest
  first and a parked agent never does, each in main chat and in a team's chat; the list's re-key, cap and copies) and the
  pty `cmd/wake/atmenulastscreen_unix_test.go` (one test per behaviour: from the room, from a conversation, a
  team/`@all`/unaddressed line, a matching and a non-matching prefix, a parked agent, a fresh window, a conversation's
  menu) and `atmenurecentscreen_unix_test.go` (every match floats newest first, in main chat and in a team's chat), each
  checked by a mutation that turns it red (the old one-agent memory, newest-last, roster order among the messaged, a
  parked agent floated, a shared list, no cap, no re-key). The fresh-window test is evidence rather than a regression catch: nothing carries the memory between windows
  (it messages an agent that does not already lead the early window's order, or it could pass for nothing).

## 2026-12-08 — an agent can be on several teams (the owner, via wake-orch)

The owner's ask: "agents can belong to multiple teams." Approved as nine rules and one drawing choice (B2); this is
what is not obvious from the code.

- **The words.** `/team <name>` *adds* and keeps the rest (it used to replace); `/team leave <name>` removes one
  (`FrameTeamLeave`, its own frame, so a typo cannot make a team and a team called `leave-x` is still a name);
  `/team none` clears all. `leave` and `none` are reserved (`rpc.NormalizeTeam` refuses both as names). A bare
  `/team leave` is refused with the usage and writes nothing. There is no limit on teams per agent. `@who /team ...`
  in the room is the same, and `/team leave ` completes the *aimed agent's own* teams.
- **One truth on the wire.** `rpc.SessionStatus.Teams` is the list, in the order the agent joined; the old `Team` is
  its first, written only by `SetTeams` and read only through `TeamList()` (which falls back to `Team` for a frame
  from a daemon before this). The park book writes **both** `teams` and the old `team` (first), read `teams`-first,
  so a book written before still loads and a downgrade loses only the extra teams. `parkready.json` is the same
  record. `Team` stays because `wake status` and the manager's tools read it from other builds; nothing new should.
- **Draw: one copy per team.** `Fleet.sections` hands each team its own copy of the agent (`Agent.boxed`), so the
  roster, the board's rows and its tiles read one list and a click, `⇧↑↓` and the wheel cannot disagree about where
  a row is. The copy's box is a 1-based position in `teams` held in a `uint16`, **not a name or a slice**, so `Agent`
  stays comparable and the same size (`fleet_test.go`'s `WithStatus` fold guard excuses `Team`/`Teams`; the
  allocation guard's budget is untouched). `all · N` counts a session once; the cursor is an id plus the box
  (`Roster.Box`, `Board.Box`), so a re-rank that moves the first copy cannot hand the cursor to the second.
- **B2, lit copies (the owner's pick of the mockups).** With a multi-team agent selected, **every copy is lit and the
  cursor's own is brighter**: two levels of the one accent (`AccentCopy` is the accent a level dimmer, `copyStyle` the
  row's fainter ink), no glyph. The predicate is "same id = lit, same id and same box = brighter"; board rows and
  tiles take the same two levels (`rowMark`: `markNone`, `markCopy`, `markCursor`). Golden tests at the sidebar's
  23 columns hold both levels. A team header, an agent on one team and `no team` are never lit. **The cursor is an id plus a box, and the box is
  re-homed where the sidebar draws it** (`Roster.homed`): a report that moves the selected agent to another team leaves
  `Roster.Box` naming a box it is no longer in, and its one row would be drawn as a faint copy of itself. A dispatch
  row under an agent is selected only under the copy the cursor is in, in the sidebar and on the board, and opening
  the second copy from the board puts the sidebar cursor on its box. The board's title counts agents (`BOARD - 3
  agents` for three, one of them on two teams); a window is located by row, and says `of N rows` once a repeat makes
  the rows more than the agents.
- **Routing.** `@team` reaches every live agent with that team among its teams, **each written once** (the
  fan-out walks the live agents, so a member of the team is one write however many teams it wears); a team channel includes a multi-team agent's lines in each of its teams.
  `/park @backend`, `/quit @backend` and `/resume backend` act on that team's live or parked members and nothing
  else: an agent on backend and frontend is parked by `/park @backend`, and stays on frontend's list.
- **Park keeps the whole list.** `recordFor` copies every team into the park record, an in-process wake, a wake
  from the book, a crash's hand-over (`parkready.json`) and `/resume all`, `/resume <name>` and `/resume <team>`
  all put the agent back on every team. Held by the daemon contract tests (a fleet parked by `⌃Q` comes back on every
  team of every agent; a single-`team` book still loads and wakes; a crash hand-over keeps the lists) and the pty
  round trip (`cmd/wake/severalteamsscreen_unix_test.go`: add, leave, re-add, park, `⌃Q⌃Q`, reopen, `/resume all`).
- **The fleet note and `wake status`.** Status prints every team (`team backend, frontend`); `--team backend` lists
  everyone on it. The fleet note names each team the agent is on and its teammates, labels fenced as before.
- **The manager's `set_team`** takes `team`, and with `leave: true` removes that one; `none` clears all. Its
  description spells the three out. `FrameTeamLeave` has its own verdict in `cmd/wake/mcpguard_test.go`'s
  `managerVerbs` (allowed: it is the same authority as `set_team` and the daemon fences the name first), and a
  leave the daemon refuses, or whose reply never arrives, is reported to the manager as an error and never as done (a
  send whose reply was lost may still have taken effect: the same as every other verb on that connection).
- **The quirk the owner saw and its true scope.** The ask said a parked agent after `⌃Q` and a reopen was drawn
  under `no team`. A book-parked agent is **no sidebar row by design** (`rpc.Status.Parked` is disjoint from
  `Sessions`; the reopened room draws the manager alone, `TestAnAgentOnSeveralTeamsKeepsItsBoxes...` holds it), so
  the row itself was never drawn there, and no wrongly drawn row was found. What the report *did* leave out was every
  team only a book's agents wear. `report.go` now builds `st.Teams` from sessions **and** the book's parked records
  (`orderTeams`, in the report's sorted order, so the list is deterministic for a given book), and that gives two
  things, each pinned: a book-only team is offered by `/team @who <partial>` in a reopened room (the pty journey wakes
  one agent and finds the team nobody running wears; red when the concat is dropped), and its rank in the section
  order is fixed before a member wakes (`TestAFreshDaemonOverATeamTaggedBookListsThoseTeams`). The same journey holds
  that the reopened room draws **no team box and no agent** before `/resume`. `wake status --team` names only the teams a
  session wears (`teamsWorn`). **For a change that reopens the room with its parked agents drawn:** the book's teams
  reach a client two ways, the report's `Teams` (order, with the book's) and each `Status.Parked` row's own list
  (`TeamList()`); a parked row is not in `Sessions`, so a client that draws one must place it through `Fleet.sections`
  as a session is, and `liveTeamOffers` must keep refusing a team with no live member. A ⌃C-parked agent
  *is* a row (state `parked`) and has always been drawn in its teams' boxes; it now is in every one. A team whose
  members are all parked is still a channel and still **not** an `@team` offer (`liveTeamOffers`: nobody would be
  reached). Creation order is not persisted, so a reopened fleet's team order is first appearance in the sorted
  report, not the order the teams were made in.
- **Not done, on purpose.** `wake stop` forgets the park book, and with it every team of every parked agent (the
  rule is unchanged). Reopening a transcript from `/resume`'s picker that no live or parked record names has no team:
  nothing on disk says which. A second review round and `make ci` are the PR's, not this entry's.

## 2026-12-09 — `wake --fleet` reopens the fleet as ⌃Q left it (the owner, via wake-orch)

The owner's ask: "the room should not be empty, it should be populated like how I left it when I ctrl QQ it", and
running agents "should continue running when they are brought back; if the agents are idle, they should stay like
that." This **reverses 2026-09-29's "a daemon restores nothing"** (`6ca7e6b`) for a quit, and only for a quit.

- **Who asks.** The daemon's start still wakes nothing. A verb that opens the room - bare `wake`, `--fleet <name>`,
  `new`, `fork`, `import` - writes `rpc.FrameReopen` on its own connection, after `connect` has sent the cap and
  before its first question (`cmd/wake/reopen.go`). `wake attach <who>` does too, for a name the fleet holds parked
  (wake-orch's call: after a `⌃Q` nothing is live, so attach would otherwise fail on every name): `attachedTo` reads
  the report, which counts the book's sessions among its sessions (`withParked`), and only then dials, reopens and
  looks the name up again over that connection, so the answer is the fleet after the reopen. Any other name is looked
  up as before and dials nothing: a typo must not wake a fleet. `status`, `stop` and `manager` write none, which is
  the discriminator argument that kept restore out of the start (spec §6, 2026-08-11) still holding. The frame has no reply:
  the verb's own `FrameStatus` or spawn confirmation stays the one answer it waits for, and a launch's own
  confirmation goes to a throwaway client (`reopenOne`), so a refused wake is the only frame the window sees.
- **The mark.** `shutdown` calls `markLeft` on every agent before it begins a park, from the state the roster draws:
  idle is `idle`; working, blocked on an ask or silent is `working`; already parked is `parked`; ended is nothing.
  `recordFor` writes it as `parkedRecord.Left`. **The mark is taken before the interrupt**, because the interrupt
  turns a working agent idle within a moment (`TestTheMarkIsTakenBeforeAnAgentIsInterruptedOrStopped` reads the order
  from the source: a behavioural test could not tell the mutant, the interrupt being asynchronous). `⌃Q`, SIGTERM and
  SIGINT mark alike; `wake stop` marks nothing and clears the book.
- **A crash marks nothing.** The reaper's `handOver` writes records with no mark, so a crashed fleet reopens empty and
  `/resume all` brings it back (owner's call, 2026-12-09: a crash is not a choice the operator made, and a fleet that
  woke itself after a power cut would start N turns nobody was watching). No "crashed" state is drawn.
- **What comes back, in order.** `reopenOrder`: the manager, then `working`, then `idle`, then the oldest park first,
  then what stays parked. A woken agent keeps its name, colour, teams, effort, model and spend. An `idle` agent
  comes back idle and is sent **nothing**; a `working` one (a blocked ask included) is sent one `continue`, stamped
  `rpc.MessageResumed|MessageReopened` and drawn `↻ <name> resumed after the fleet was reopened`; one parked by hand
  stays parked and is **rehydrated into `s.agents` as a `▪` row**, in its teams' boxes. That is the one place this
  supersedes 2026-12-08's "a book-parked agent is no sidebar row by design": a quit's `parked` mark makes it a row;
  a book with no mark (a crash's, an older build's) still is not. The mark is spent as it is read - a woken record
  leaves the book, a held one is rewritten with none - so a second window finds nothing to do.
- **The cap applies to a reopen**, though a single wake is still exempt from it (`livecap_test.go`, 2026-10-20): a
  fleet's worth at once is bounded by the cap the operator set, so what does not fit stays parked with one error frame
  each, and `/resume <name>` wakes it later. The order above is what the slots go by.
- **The `continue` waits for the window's history.** The room drops a session's whole restored past once anything of
  it has been drawn since the ask (`roomHistoryArrived`), and a resume line is drawn at once - so a `continue` written
  while the window's `FrameRoomHistory` was still in flight would cost the room that agent's history. The daemon holds
  it (`agent.reopenFor`) until the reopening client's history reply is queued (`releaseReopened`), or the client goes
  (`releaseReopenedBy`), then sends it through the usage limit's machinery (`usageStop.reopened`, `resumeReopened`):
  one `continue` per stop, never on a turn in flight, never answering a newer stop. **No expiry**, and a message `⌃Q`
  dropped is not re-delivered (the `⌃Q` window printed its words).
- **Drawn.** `resumeCause` (`internal/ui/roomprovenance.go`) is a three-valued read of a uuid's marks - the usage limit,
  the connection, the reopen - where the old `reconnected` was a bool. The room's fold keys each run on its cause, so a
  reopen's line does not fold into a usage limit's `×N`, and the conversation's label reads `↻ resumed after the fleet
  was reopened`.
- **What the reviews changed** (code review and adversarial, 2026-12-09). *A session with no transcript is not
  woken*: claude exits 1 resuming one, and `parkedStatuses` already offers none, so `reopen` spends its mark and keeps
  the record (a manager nobody spoke to is started afresh by the verb's `ensureManager`; a hand-parked one draws no
  row). *One reopen at a time* (`server.reopenMu`): two windows opening together would each take a snapshot of the book,
  and the second was refused every record the first held and wrote its mark-cleared copy over a record the first was
  waking (`TestTwoWindowsReopeningTogetherWakeEachAgentOnce`). *A quit that begins mid-reopen leaves what it had not
  reached marked*, since the launches it refuses are no reason to spend a mark. *A manager that cannot have its name
  back stays in the book* rather than becoming a parked row under a pooled name (it would wake as an ordinary agent
  holding the manager's conversation). *An agent woken to continue whose history is not yet read is still `working`
  at a second `⌃Q`* (`reopenFor`, `usageStop.reopened` in `markLeft`). *The crash hand-over clears any mark*, since a
  late ready write inside a quit's grace can carry one and a SIGKILL then leaves it in `parkready.json`.
- **Measured (2026-12-09, AC power, power mode 0): no stagger.** A reopen of 30 marked fake agents took 3.5 s from the
  frame to the first report, 50 took 5.6 s: about 115 ms each of wall time (a process listing, an exec, two fsyncs and two
  status reports per agent) and about 12 ms of CPU, so the pass is its own stagger and the load is the latency, not the
  machine. Real claude starts in a scratch `HOME` with no MCP server cost 0.21 CPU-s each: 30 started together all
  printed their first line within 1.6 s and 50 within 0.6 s, 30 started 115 ms apart (the reopen's own spacing) each
  within 0.1 s. **Not measured:** an operator's MCP servers and claude.ai connectors, which each agent's `initialize`
  handshake loads after the launch. A wave limit is not justified by these figures; the cost an operator sees is the
  blank terminal while `awaitFleet` waits, about 3.5 s at 30 agents.
- **`attach` reopens whenever the name is parked**, whether or not that session is itself one a reopen wakes: a
  session parked by hand, or by a crash, is "parked" to `namesParkedSession`, so `wake attach` of one brings the rest of
  the fleet back as `wake` would, then refuses with the `/resume` message. Knowing the record's mark would take a field
  on `rpc.SessionStatus` for this one verb; the cost is a fleet reopened by a command that then fails.
- **The exit line and the page say it** (wake-orch, 2026-12-11, before v0.1.19). `ui.WayBack`, ⌃Q's notice and exit line,
  still said "`wake --fleet <name>` reopens the room; /resume and `continue` pick them up" (2026-11-07, above), which
  a reopen made untrue: it picks them up itself. A daemon on this build now says `wake --fleet <name>` brings the fleet
  back as you left it, working agents carrying on and a hand-parked one waiting for `/resume`; one on another build books
  no marks, so its line says the reopen is the room and `/resume all` brings back whatever finished in time
  (`TestWayBackSaysTheFleetComesBackAsItWasLeft`, `TestTheExitLineSaysWhatTheDaemonDoesWithTurnsAndPrintsTheQueuedWords`,
  and the two pty tests that await the line). The same pass took "layout" out of what Wake stores - this file's
  non-negotiables row, the manual's "where your conversations live" and the site's "Wake owns almost no state" - since
  no layout is written anywhere (what Wake keeps is the roster's `sessions.json`, `parked.json`, `parkready.json` and
  `friends.json`, beside the manager's `mcp.json` and the update check's `update-check.json`), and the site's test
  holds the sentence retired. **The manager is the exception to "a hand-parked one waits for `/resume`"**: `ensureManager`
  wakes a parked one on every verb that opens the room (`ui.ManagerFrames`), outside the cap, so the line says it.
- **Not done, on purpose.** Panes and layout are not restored (the owner's scope), no stagger, `wake manager`
  does not reopen: `deferred.md`, 2026-12-09. The two durability tests that compare a park record exactly
  (`TestWakeRacingParkAllPreservesExactRecordAcrossRestart`, `TestParkAllRetriesDirtyParkAdditionBeforeRestart`) now
  expect `Left: parked` on a row the quit found parked in memory; a book row with none stays unmarked.

## 2026-12-09 — a card keeps its right wall, and its key line is fitted to the edge (the owner, via wake-orch)

`titledBox` clipped a padded body to the edge, so every card - permission, question, plan, the team-quit confirm -
lost its right `│` and the column of padding before it, and `JoinVertical` padded the row back out with blanks. The
right sidebar hid it for as long as it was open: its own border sits in the next column, so the card read as
closed; with it shut, or under about 100 columns, the edge was ragged (seen on the real binary at 80, 100, 140 and
200 columns).

- **One clip rule.** A style with walls clips to the full frame, and only a body with none clips to the edge. The old
  rule widened for a border-only style and kept the edge for a padded one "exactly as it was", which was the card's
  bug; the padding condition is gone, not a second path beside it. Every other caller's output is byte-identical
  (the menus and the board tile, hashed over widths 1-200 and four body shapes before and after, once); only
  `cardBoxStyle` moves, and the test below holds the invariant for all three styles. Row counts do not: `MaxWidth` cuts a row, never adds one, and `Width(edge)` wraps as it did.
- **One account of a label's room.** `titleRoom(edge)` is what a bottom or top edge keeps for its words
  (`edge - titleMinBorder`); `titledEdge` truncates to it, the composer's title reads it, and `cardFrame` hands it to
  the key line, so the line is fitted to the room it is drawn in and a clause drops whole instead of being cut.
  `quitKeys`, the confirm's own copy of the geometry, is deleted. A card's key line was budgeted `inner`, four
  columns more than the edge held, so in a pane 70-73 columns wide a question's `esc dismiss` was cut, and in one 48-51 wide a
  permission's `esc interrupt`.
- **Not done:** the fixed lines `keyLine` returns unfitted (`deferred.md`, 2026-12-09).
- **Held by** `TestATitledBoxKeepsItsRightWallWhateverItsStylePads` (every style, 20-200 columns, both walls),
  `TestEveryCardKeepsItsWallsAtEveryWidth`, `TestAQuestionInAConversationKeepsItsRightWallWithTheSidebarClosed`,
  `TestTheWallLeavesEveryCardTheHeightItsBodyHas`, `TestACardsKeyLineIsNeverCutByItsBottomEdge` and the pty
  `TestACardKeepsItsWallsOnARealScreen` (80, 100 and 140 columns, the sidebar closed, the card's corner tied to the
  window's width). Each was red first. On the final tree the old edge clip is killed by the box, card and App-frame
  tests and by the pty test (at 80 columns, both kinds), and a blanked left wall by the box and card tests. The
  key-line test pins each kind's full line to first appear at its width plus `boxFrameWidth` plus `titleMinBorder`
  (52 for a permission's, 74 for a question's), so a `titleRoom` a column generous or a column stingy, or a room a
  column short in `Cards.View` or in `cardFrame`, is red too (run 2026-12-09). Reviewed by a code review and an adversarial pass; the adversary's equivalent mutant (a clip
  wider than the frame) went with the `titledBox` branch that could not arrive.

---

## 2026-12-12 — `⇥` stays in its pane; `⇧←→` alone move between panes (the owner, via wake-orch)

The owner: "tab should not move between chat bars, that should be saved for only shift arrow left right". `⇥` had been
the conversation ring's key since the first pane work (`nextChat`: the room, then every conversation opened, in the order
opened) and the one key that reopened a conversation no pane drew.

- **`⇥` completes a `/` or `@` word and is nothing else in the room or a conversation**: no focus change, no tab in the
  draft, no notice (`/board`, the `/resume` picker and the workflow save box read it before `App.key` and keep their own).
  `completionKey` takes it while a menu is up; `App.key`'s `case tea.KeyTab` takes it otherwise and returns, so it never
  reaches the composer (whose text area binds no `⇥` today, which is a fact about bubbles and not a promise). The legend row
  is `⇥ complete` and the bijection with `App.key`'s cases is unchanged. A misspelled skill's `⇥` needed `typingWord`;
  with nothing to tell it from any other draft that function is gone.
- **The ring is gone**: `nextChat`, `chats`, `noOtherChat` and `App.dmOrder`, whose only readers were the ring. `hideDM`
  lost its `leaveRing` argument (every caller passed true). Tests that asserted the ring assert the grid, or `⇧←→`.
- **`⇧←→` walks the grid's columns, not the window's**: at a width that draws one column it still reaches the others, the
  window sliding to the one holding the keys (`Layout.window`). It opens nothing and does not wrap.
- **Two routes were lost and accepted** (the owner, via wake-orch): a conversation that lost its pane (`⌃D` or a one-column
  click put another in its place) and whose agent has since ended is on no roster, so no key or click reaches it, and
  `/resume` reopens the conversation; the lower pane of a split column has no key (`⇧←→` is horizontal, and there is no
  vertical one), so it takes a click or `⌃F` by name - and the room's own composer, from a conversation stacked under
  it with `⌃B`, takes a click or `⇧↑↓` to `all` then `↵`. A displaced conversation of a live agent comes back with `⌃F`, a
  click, or `⌃D` on the roster cursor, with its transcript as it was.
- **Copy that named `⇥`**: `noPaneThatWay` and `roomNeverCloses` name `⌃F`/`⌃Y` and `⇧→`; `noPaneAdvice` said `⇧⇥` jumps to
  an agent that needs you (that is `⌃X`) and `↑↓` picks one (`⇧↑↓`), which every notice built on it repeated.
- **Held by** `TestTabChangesNothingOutsideACompletion` (every layout, four drafts, four presses each, and that the key is
  *taken*), `TestTabStillCompletesAWordBeingTyped`, `TestShiftArrowsReachEveryColumnAtEveryWidth` (200 and 110
  columns), `TestAConversationThatLostItsPaneComesBackByTheFinderOrAClick` and the pty
  `TestTabStaysInItsPaneWhileShiftArrowsMove`.

## 2026-12-13 — a team has a group chat of its own, a pane locked to it (the owner, via wake-orch)

The owner asked for several group chats in one window: a **team chat**, a second group chat locked to one team, opened
from the sidebar's team header. This reverses `deferred.md`'s 2026-08-27 ruling that a fleet has exactly one room; the
room stays `Cols[0]` and cannot be closed, and a team chat is an ordinary closable pane (the grid's bounds - columns,
each split once - are unchanged, so it is no tiling and no multiplexer).

- **It is a `Room`, not a second implementation** (`Room.chat`, `teamchat.go`): the same channel predicate decides what
  it draws (`roomchannel.go`: the members' threads and the manager's seat), a lone `@name` narrows it within the team,
  `⌃A` widens back, `/groupchat-filter` is the window's default for every chat. Its title is `group chat · backend`
  (`group chat · backend › @maya` narrowed) and it draws no logo banner (`Room.bannerRows`, one helper for six inline
  counts). Its working line is the team's.
- **The pane id is `team:<team>`**, held in `App.teamChats`; the grid, which is keyed on strings, needed no change.
  `inRoom()` (focus is the room or a team chat) replaces the room-meaning `a.focus == ""` tests; `roomAt`/`withRoomAt`
  are the one door to a room by pane id; `isRoom` is the same question for any id.
- **Events fan out to every room** (`eachRoom`): each decides `admits`, so a line a chat hides is an append and no
  render, and nothing is per frame. History needs no ask of its own: one reply folds into every room, and a chat opened
  later is seeded from the room's store (a value copy of a persistent structure) and drawn once through its channel.
  Membership follows each report (`rechanneledChats`); an agent on several teams is in each team's chat.
- **A plain line goes to the whole team through the one router**: `teamDraft` puts `@team ` ahead of a line that is not a
  mention, a command (`/`) or a bang (`!`), in `sendRoom` and in the target line alike (`retargeted`), so what the
  composer promises is what is sent and `TestNothingRoutesARoomDraftExceptTheOneFunctionThatDoes` holds (`routeCallers`
  names `retargeted` now that `retarget` loops over the rooms). Everything else is the room's, byte for byte.
- **A chat is already its team, so naming it narrows nothing**: a plain line, an image alone or `@backend words` leaves
  the chat showing the whole channel, the manager's seat included (`retargeted`); only a lone `@name` narrows. An empty
  box reads `→ @backend · 2 turns`. A line typed in a chat is recorded in every other room with its `@team`, so the room
  and ↑ say who it was for; a bare `!cmd` and `/login` are addressed to nobody there, as in the room
  (`conversationID`), and `@who !cmd` and the outside-the-channel notice read the chat's channel, not the room's. `⌃D`
  `⌃Y` `⌃B` on the `all` row open an agent as before (`pickedTeam`).
- **A team nobody is running on is refused before the router** (`no one on @backend is running · /resume backend wakes
  them`, a timed notice that keeps the draft; `@backend words` is refused the same way, `@backend /park` keeps its team
  verb). `core.Resolve` sends `@backend …` to the manager as literal text when the team has no live member; the room does
  that today and a team chat must not. The target line says so too.
- **A leading `@word` that names nobody** (a file mention) goes where the room sends it, to the manager (parity; the
  owner, via wake-orch).
- **It opens the ways an agent does, from the header**: drag (`dragSource` takes a header; outline, tag and drop zones
  are id-based and unchanged), Shift-click (below the focused pane; a new column since 2026-12-15), `⌃Y` `⌃B` `⌃D` with the roster cursor on a header,
  `/chat <team>` (with or without the `@`; its open is handed back through Update, since the command table is read
  while the package initializes). A plain click or `↵` on a header still filters the room. One per team: opening an open
  one focuses it. `all` is no team and no drag source.
- **A header press now arms a drag, so a team's name cannot be copied by dragging or double-clicking it** - the trade
  the agent rows made (2026-11-19); `all`, the `no team` box and blank cells still select.
- **A chat leaves with its slot**: `⌃W`, or a pane opened in its slot (`droppedChats`), drops it - `⌃D`, `⌃X`, `↵` or
  `/jump` on an agent, and a click in a one-column window, all put a conversation in the pane that has the keys - and with
  it its draft, scroll and narrowing, which a displaced conversation keeps; reopening seeds a new one. Not restored on
  reopen, as no pane is. No sidebar marker for a team whose chat is open, and it joins no ring
  (`⇥` has none; `⇧←→` reach it at any width, `Grid.Toward` being grid-based).
- **Held by** `teamchat_test.go`, `teamchatsend_test.go`, `teamchatview_test.go`, `teamchatopen_test.go`,
  `teamchatmouse_test.go` and the pty `cmd/wake/teamchatscreen_unix_test.go`.

## 2026-12-15 — the agents with no team are a channel and a chat of their own, the reserved team `none` (the owner, via wake-orch)

The owner asked for the sidebar's `no team` box to work like a team's header: clickable to filter the room, and openable
as a group chat pane. This supersedes 2026-11-25's "`no team` is a header that picks nothing" and its "never lit".

- **`no team` is the channel `none`.** `rpc.TeamNone` was already the word that clears an agent's teams, so it can never be
  a real team (`NormalizeTeam`); `rpc.TeamNone` is `core.NoTeamName`, one constant.
  Everything a team header does is keyed on a channel word, so the box needed the word and a label: a click or `↵` picks
  it, it is a `⇧↑↓` stop after `all`, a drag source (Shift-click, `⌃Y` `⌃B` `⌃D`, `/chat none`), lit while picked, with the
  pane `team:none` titled `group chat · no team` (`channelLabel`, the one place the word becomes the label). The members are
  the roster's top block plus the manager's seat (`Fleet.channelKey`), and a top block with nobody in it is no box, so the
  manager's seat alone makes no channel (a manager on a team included): the box drawn and the channel are one predicate.
  Anything that compares a header with a box goes through `boxChannel` (the sidebar search read `Box() == Header` and so
  counted the `no team` header as filtered out, which the second review found).
- **One router, one definition of membership among live addressees.** `core.Resolve` fans `@none words` out to every live
  addressee wearing no team, each once, through its team step; `Addressee.OnTeam` is membership for both `Resolve` and the
  UI's `teamLive` (the roster's own `Agent.OnTeam` is another, and knows no `none`: `@none /park` with nobody loose goes to the
  manager as text, as an empty team's does, and `/resume none` wakes no one). The
  manager is the service and never in `live`, so `@none` excludes it exactly as `@all` does, and `@manager` reaches it.
  The chat's plain line is `@none <line>` through `teamDraft`; no new caller of `route`. **Including the manager is two
  small changes**: the team step appends `service.ID` for the word `none`, and `teamLive` counts it (the idle target line's turns
  and the empty refusal read it); the manager's seat in the channel is separate and already there.
- **Rejected:** N one-agent sends in one write (it hand-builds a `core.Route`, a second fan-out beside core's, and the target line
  needs the same merge), and tagging loose agents with a synthetic `none` team in `App.live` (it puts a lie in
  `Addressee.Teams`, which `/team leave`'s completion and the live-team offers read).
- **Consequences, all deliberate.** `@none words` is an address in the main room too, and a lone `@none` narrows the room
  to the loose agents' threads. The daemon refuses an agent named `none` (`reservedNames`, derived from router.go by
  `TestTheReservedNamesAreExactlyTheOnesRoutingSpends`). The `@` menu offers `@none (no team)` exactly while `Resolve`
  would route it (`liveTeamOffers`; an outside session called none is not offered then, `routedNames`). **No spelling of a
  team verb takes `none`**: `/park @none`, `/quit @none` and `@none /park` are refused in `aimAt`, since one keystroke would
  park or stop every loose agent.
- **Edges.** A chat opens whenever the roster draws the header, a manager-only box (a fresh `wake`) included; there a plain
  line is refused with the draft kept (`no agent without a team is running · /resume <name> wakes one`, and
  ` · @manager reaches the manager` while one runs: `/resume none` would wake no one, so the team notice is not reused), and
  with no box at all `/chat none` says `the no team box has no one on the roster: there is no chat to open`. A line that opens
  with a path-like `@`, a `/` or a `!` keeps its own addressee, as in a team's chat, so `@src/x …` still goes to the manager. Membership follows every report (`rechanneledChats`): an agent given a team leaves, one that
  leaves its last team or a new loose agent joins, and a room on `none` whose box empties returns to `all`. A chat is not
  restored on reopen, as no pane is. An ended manager row is the one a report cannot drop, so a test that empties the box
  ends it instead.
- **Held by** `noteamchat_test.go`, `noteamchatsend_test.go`, `routernone_test.go`, the revised `rosterall_test.go`
  (the box lit when picked, a stop, a click target) and the pty `cmd/wake/noteamchatscreen_unix_test.go`.

## 2026-12-13 — a room draft with nothing after its mention is not sent (the owner, via wake-orch)

The owner's report: "If I do @session in the main room and hit Enter, I should not be able to send that message
because it's blank. There's nothing in the message."

- **Before (real binary, scripted agent).** `@maya` or `@maya ` (what `/new` drafts): `↵` cleared the draft, echoed
  `@maya` into the room, and the daemon refused it as `@maya: nothing was written: encode user message: nothing to
  send`; `@all`, a team and `@manager` the same, once per target. An outside session's name (`@"release notes"`,
  `@wake-orch`) was **sent** to the manager as text. In open mention mode a bare `@maya` was **sent to every live
  agent** (`openRoute` keeps the draft whole), refused by nobody.
- **The rule.** `roomRoute.blank`, asked in `sendRoom` straight after `route`: with no image, a draft is blank when
  nothing is left after its mention once core took it off (an agent, a team, `@all`, the manager by either name), or
  when it is one lone `@token` no route took. It returns the App unchanged: the draft stays as typed, no frame, no
  echo, no notice, `messaged` untouched. `↵` and `⌃]` both (`sendNow` goes through `submit`). The completion
  `↵` is earlier and unchanged (`@ma` to `@maya ` is a completion); the next `↵` on `@maya ` is held. `messaged` loses
  its own blank check and its images argument, since a blank draft no longer reaches it.
- **Open mode reads the direct reading** (`configureRoute().Text`), because its `r.Text` is the raw draft. For any
  name that can arrive (letters, digits, `-`, `_`; `normalizeName`) the lone-token rule would catch it too, so a
  mutation reading `r.Text` survives every App-level draft; `TestBlankReadsTheDirectReadingOfAnOpenRoute` pins it on
  a constructed route, so the rule does not lean on how a name is spelled.
- **A lone `@token` is a name by the menu's own rule** (the owner's pick, option B): `canBeginName` - a word, or a
  closed `@"…"` quote, that does not start with `.` or `~` and holds no `/`. So `@wake-orch` (an outside session, which
  the menu offers unquoted), `@dave` (parked), `@maay` (a typo) and a root-level `@README.md` are held, and a path
  (`@src/main.go`, `@./x`, `@~/x`) still goes to the manager. **The cost:** a typo'd lone name does nothing, silently,
  where it used to go to the manager as text; the draft stays and the target line still says where it would go.
  Not taken: A (core-resolved and closed-quoted only: `@wake-orch` still sent) and C (only names in the machine's
  `/list-agents` listing: an async answer decides whether a key sends).
- **A held mention is silent where the room used to explain itself.** The guard comes before the no-targets
  notices, so a bare `@all` with nobody live (was "nobody is listening"), a bare `@manager` with the manager parked
  (was "the manager is parked …") and a lone typo with no manager (was the "address this with @name" sentence) say
  nothing now, as the owner's rule says: no notice. With words the notices are unchanged.
  `TestAHeldMentionRaisesNoNoticeWhereTheRoomWouldHaveRefusedIt` pins the order.
- **Left sending, on purpose.** A lone `@` with a space (no token, so no name; a `@` ↵ alone is a completion), a
  mention followed only by an invisible character pasted in (U+200B, U+2800: `TrimSpace` keeps them, as `submit`'s own
  blank check always did), and a quoted name with a space and no closing quote yet (`@"release no`: its words).
- **Not changed.** A conversation: `@name` alone there is text for that agent (sent, `agent heard: @omar`), and a
  blank draft returns in `submit` before `sendDM`, so no conversation sends an empty line. The empty box's `↵` opens the
  roster's cursored conversation (`keys.go`, keyed on an empty composer); a mention draft is not that and does nothing,
  as the operator is mid-draft (the owner's ruling). `@who /cmd`, `@who !cmd` and a mention with an image send as before.
- **Held by** `internal/ui/baremention_test.go` (18 drafts, direct and open, `↵` and `⌃]`: no frame, the draft kept,
  no room line, no notice, the memory untouched; what still sends; an image; a conversation; the completing `↵`; the
  predicate's table) and the pty `cmd/wake/barementionscreen_unix_test.go` (five drafts held, then a message behind
  them that the daemon's refusal would have preceded; `↵` and `⌃]` on `/new`'s draft; open mode). Each was red with the
  guard off, and six mutations (guard, images, direct reading, lone-token, path rule, whole-draft rule) each turn
  a named test red.

## 2026-12-12 — a claude that is not signed in gets the room with a pinned warning (the owner, via wake-orch)

The ask: confirm Wake's setup covers everything a new user needs, and fix the gaps. A fresh-install walkthrough (the
real `install.sh`, the real v0.1.19 release, a scratch HOME, a claude that was not signed in) found one real gap and
ruled out two suspected ones.

- **The gap.** Install said nothing about sign-in when claude was present, and the first `wake` opened a room that looked
  healthy. The failure was named only after the first message (`! @manager-…: Not logged in · Please run /login — /reauth
  to bring it back`), and `/reauth` is the wrong first step for somebody who never signed in.
- **Ruled (the owner's pick): warn, do not refuse.** The room opens as ever. A pinned notice says `Claude Code is not
  signed in. Run claude auth login in a terminal, or /login` (`signInPin`, 76 cells so it fits an 80-column window's 78
  whole; a cut inside the command would read as a shorter command, and a test holds the fit). It sits under the timed
  notices as the API-failure pin does, so the one-time terminal-setup notice still shows. It comes **before** an agent's
  own failure pin: signed out is the cause every agent's "Not logged in" shares. Every verb that opens a room runs the
  check (`App.Init`, one Cmd, off the draw goroutine), since a warning blocks nothing.
- **The check is `claude auth status --json`, never the config file.** `account.go`'s `oauthAccount` is absent for an API
  key, a token, a cloud provider or an `apiKeyHelper`, so reading it would warn people who are signed in. Probed on 2.1.340
  in a scratch HOME with fake values: `loggedIn:true` for `ANTHROPIC_API_KEY`, `CLAUDE_CODE_OAUTH_TOKEN`,
  `ANTHROPIC_AUTH_TOKEN`, Bedrock, Vertex, Foundry and an `apiKeyHelper`; `false` only with no credential (a base URL alone),
  which is also when a real `-p` turn answers "Not logged in". 43-46 ms, no network, exit 1 when signed out.
- **One runner.** The check is `/login`'s (`askAuthStatus`, the bounded shell), and the decode moved from `internal/ui` into
  the airlock (`core.DecodeAuthStatus`, `account.go`; `loggedIn` and `authMethod` classified in `airlock_test.go`, the
  count 265 → 267). It reads exactly what claude says: an object with **no `loggedIn` key is no answer**, not "signed
  out" - the pty suite's fake agent printing stream-json would otherwise have pinned a warning in every room. Fail open:
  claude not found, too old to know `auth`, a timeout or garbage pins nothing. Only a room given a watch (`cmd/wake`'s)
  checks at all, as `WithUpdateCheck(nil)` never asks, so no unit test runs a real claude.
- **The pin is lifted by proof, never a clock or a poll:** `/login` reporting signed in; any agent's turn the API accepted
  (`apiAnswered`, the proof that clears a 401 pin - a usage limit is told only to a login the API knows, so it counts); or
  Claude's config file changing to name an account, with claude then asked, since a stale account in the file is not
  believed. The third reuses the daemon's own wait on that file (`daemon.WatchConfig`, exported; the usage-limit resume
  still uses it) and holds it only while the pin stands (`awaitSignIn`: one goroutine, ended by the proof or by the
  other proofs). A change that names no account costs a file read and no process. When it does name one, claude is asked
  again only if the file's bytes differ from the last ask, so an event that changes nothing in it - an editor's
  temporary file in `$HOME`, where the kqueue watch sits, since claude replaces the file by a rename - costs a read and no
  process. `claude auth status` does not write the file (inode, mtime and content were unchanged over three runs, with an
  account named and claude signed out), so the check cannot feed itself. The waiter also looks once when it has the watch,
  since a login that landed between the startup check and the watch raises no event, and takes no watch at all if a proof
  came first. `WatchConfig` takes a `warn` and never writes the standard logger, whose stderr is
  the room's screen; the room passes none.
- **`install.sh`** says `Claude Code is installed but not signed in. Run claude auth login before you run wake.` on claude's
  own `"loggedIn": false` and on nothing else.
- **Gap 2, auto mode: not a start bug, docs only.** Claude Code's permission-modes page: when auto "isn't available to the
  session" (an account, a model, an org setting, a server-side switch) it "starts the session in Manual instead", and
  Manual under Wake is a question card per tool use. The CLI accepted `--permission-mode auto` and `init` said `auto` in five
  situations, an unsupported model among them, so `init` does not show the fallback and **Wake has not observed it** (it
  needs an account without auto mode). The manual says what to expect; `deferred.md` carries the rest.
- **Gap 3, cmux: not a bug.** cmux's docs and its own `cmux --help` say it reads `~/.config/ghostty/config`, and
  `cmux reload-config` is the command `setup-terminal` already names. cmux's bundled Ghostty (1.3.2) validates the file the
  verb wrote and lists the three binds from a scratch HOME. cmux's shortcut docs claim neither a bare Shift+Enter nor Cmd+Left/Right
  (Simulator rotate only, when one is focused). Real cmux panes carry `CMUX_PANEL_ID`, `CMUX_SOCKET_PATH` and
  `TERM_PROGRAM=ghostty`, so the detection holds. A keypress in the cmux window is `live-testing.md`'s.
- **Not done:** `deferred.md`, 2026-12-12.
- **Held by** `TestDecodeAuthStatusReadsOnlyWhatClaudeSays`, `TestASignedOutCheckPinsTheWarningAndNothingTimesIt`,
  `TestAnyOtherAnswerPinsNothing`, `TestTheSignInPinComesBeforeAnAgentsAPIFailurePin`, `TestTheSignInPinFitsAnEightyColumnWindowWhole`,
  `TestAProofOfSignInLiftsThePin`, `TestSomethingThatProvesNothingLeavesThePin`, `TestTheWatchLiftsThePinOnceTheConfigNamesAnAccountAndClaudeConfirmsIt`,
  `TestAConfigNamingAnAccountThatClaudeCallsSignedOutIsAskedAboutOncePerContent`, `TestAWaiterLooksAtTheConfigOnceItHasTheWatch`,
  `TestAWaiterThatWasEndedBeforeItRanTakesNoWatch`, `TestTheWatchsProofWakesSessionsParkedForADeadLogin`, `TestAnotherProofEndsTheWatchWithoutAChange`,
  `TestInstallScriptGivesClaudeNoStdin`,
  `TestARefusedConfigWatchSpeaksOnlyThroughItsWarn`, the installer's two tests and the pty `TestASignedOutClaudeGetsTheRoomWithTheWarningPinned`,
  `TestASignedInClaudeGetsNoWarning` and `TestALoginElsewhereLiftsThePinWithoutATypedKey`. Each was red first. Mutated, run 2026-12-12:
  a pin never shown, non-JSON read as signed out, a signed-in answer not lifting, the three proofs dropped one by one, the sign-in
  pin losing to an agent's, a longer wording, a timer armed, a check run with no watch, `--json` dropped, the config read skipped,
  claude not asked, the watch not stopped, the waiter ignoring its end, the decode's key check, containment and line rule, the watch
  speaking through the standard logger, the room unwired, and the watch made inert (the last takes the pty test 20 s to fail). Three first
  attempts were build failures or equivalent mutants and were redone; one guard that no frame can reach (a second signed-out check) was deleted
  rather than tested.
- **Reviewed** by a code review and an adversarial pass (both sonnet, read-only), run 2026-12-12 on the four commits. Fixed, each
  red first: the watch's proof lifted the pin but woke no session parked for the dead login, though `/login`'s signed-in answer
  does - it now records a login answer and wakes them (`TestTheWatchsProofWakesSessionsParkedForADeadLogin`); a signed-out
  claude with an account named in the config was asked about on every event in the directory, so a file whose bytes have not
  changed is asked about once; the waiter looks once when it has the watch and takes none when it was ended first; `install.sh`
  gives claude no stdin, since under `curl | sh` that is the script's own pipe. Strengthened: the pty signed-in test waits for the
  fake to have answered and uses the silent agent, because the echo agent's greeting is an accepted turn that lifts any pin at
  once - the adversary's remark that the test could not fail was right, and mutating the signed-in case to pin showed it
  surviving until the agent was changed; the lift test also asserts no notice row remains. Changed afterwards, on the owner's word via
  wake-orch: while the pin stands, a failed turn's notice says only what failed and no longer ends "/reauth to bring it
  back", since /reauth restarts a session onto a login and a user who never signed in has none; the pin names the right
  step. The session is marked all the same, so /reauth works once there is a login, and with no pin the 401 notice is as it
  was (`TestWhileTheSignInPinStandsAFailedTurnsNoticeDoesNotSendYouToReauth`, `TestWithNoSignInPinAFailedTurnsNoticeStillNamesReauth` and the pty
  `TestTheFirstMessageSignedOutDoesNotSendYouToReauth`; mutated four ways: the tail kept, dropped everywhere, the mark lost, and the pin keeping another text than the notice).
  Recorded in `deferred.md`: the check runs in the window's environment, not the daemon's.


## 2026-12-14 — a take's terminal never sees a character cut in two (the owner, via wake-orch)

The report, from filming the team-chat clip: after a drag-and-drop one room row showed no em dash, and the pane
dividers on that row sat a cell left of the rest. It is a recording artifact, not a Wake redraw, and nothing in a real
terminal draws it.

- **The cause.** xterm.js - the terminal inside VHS and ttyd - loses a 3-byte character when one chunk it is fed ends
  right after the character's second byte and that byte is 0x80: every `E2 80 xx` (`—` `–` `’` `“` `…` `•`) and
  `E3 80 xx` (`。` `「`), and `E1 80 xx`. The character takes no cell, so the row's remainder moves one cell left: the
  row reads `Ready  working` (two spaces), and a wall or divider further along it is a cell short. Reproduced on
  `@xterm/headless` 5.4.0, 5.5.0 and 6.0.0 (the latest); box drawing, `✔`, `あ` and two-byte characters, cut anywhere,
  are fine, and so is a 0x80-second-byte character cut anywhere else.
  The version inside ttyd 1.7.7 / VHS 0.11.0 was not read, and ttyd handing each pty read to xterm.js as one chunk is
  inferred from the symptom, not read from its code.
- **Why a frame is cut there.** On macOS a pty master returns at most 1024 bytes per read of a large write (a
  22,280-byte write arrived as 21 reads of 1024 and one of 776, three times), so every frame Wake writes is cut every
  1024 bytes from where the write began, whatever is under the cut. A drop's frame is 18-22 KB with 11-27 `E2 80 xx`
  characters; cutting the six recorded ones at 1024 from every offset broke the final screen at about 2 offsets in 100,
  so about one large frame in fifty. A take has several (its first paint, each drop), and Bubble Tea does not repaint an
  unchanged row, so the bad row stays until it next changes: the ~100 frames the clip showed it.
- **Not the drag.** The dash was already gone before the first press; Wake's bytes for that line are plain
  (`E2 80 94` with no escape inside), vt10x draws it, and 24 paced drops left no cell that a forced full repaint
  changed. A capture between two chunks of one frame shows old and new rows mixed for a frame and heals; this does not.
- **The fix is the relay's, since every take already runs under it** (`demo/shiftkeys.py`): the staged tapes through
  `env.sh`'s `wake()`, the workflow tapes through the same, and `_atmenu-take.tape` through its own wrapper that
  `exec`s the relay. `whole_pieces` re-cuts what `wake` drew into pieces of at most `PIECE_MAX` (1024, what a pty
  returns per read) bytes, each ending on a character, holding a character a read ended inside until the next read
  finishes it (`unfinished` asks the standard library's incremental UTF-8 decoder what is pending in the last three
  bytes); `write_whole` writes one piece and `tcdrain`s before the next, because pieces left queued are merged into one
  read, which cuts a character again (600-byte writes reach a slow reader as 600-byte reads with the drain, and as
  1024-byte reads without it). A drain a signal interrupts (a resize) is run again: `termios.tcdrain` fails with EINTR
  rather than retrying, and `termios.error` is not an `OSError`, so swallowing it skipped the drain. The bytes are
  unchanged, bar a character the child leaves unfinished when it exits, which is dropped (wake never writes one): the
  292 replays below were byte for byte. The cost is small: a 22 KB frame takes 1.0 ms to deliver through the old relay
  and 1.8 ms through the new, and 30.5 against 31.2 ms to a reader that takes a millisecond a read. The one path past
  the relay is its own `exec` when stdin is not a terminal, which no tape does.
- **Before and after** (six recorded drop frames through the old and the new relay on a real pty with a slow reader,
  the reads fed to xterm.js 5.5.0 and the screen compared with the same bytes unchunked): at the 110 cut offsets that
  land a 1024-byte cut after an `E2 80`, the old relay's screen was wrong 110 of 110 times and the new one's 0 of 110; at
  36 other offsets, 0 of 36 for both.
- **Held by** `demo/test_shiftkeys.py`: `WholePieces` (every character, a 4-byte one included, cut at every byte and
  across the size limit at every offset; random chunkings; what is and is not held; a run with no character to cut at),
  `WriteWhole` (an interrupted drain is run again, a pipe is left alone) and the real-pty
  `test_no_read_of_the_terminal_ends_inside_a_character` (a slow reader sees every read decode whole; it first runs
  the same write straight to a pty as a control and skips where that is not cut inside a character, so it cannot pass
  for want of a cut). Eight mutations each turn a named test red: no `tcdrain`, no hold-back, no back-off to a character
  start, `PIECE_MAX` 1500 and 2048, a two-byte decoder window, a strict decoder, an interrupted drain not run again.
- **Untested.** Ghostty, cmux and iTerm; they decode UTF-8 across reads and are expected to be fine. A take that shows
  `Ready  working` again, or a row a cell short, is this: check that it ran under the relay. Left alone: the relay's own
  `tcsetattr(TCSADRAIN)` on the way out fails the same way if a resize lands then (it prints a traceback after the take).

## 2026-12-15 — the room is always `main chat`, and a filter shows after the name (the owner, via wake-orch)

The owner's ask: "because this is the main chat and can't be closed, switch group chat to main chat and when a filter is
up have like main chat / <team name> or another way to display that so the user knows that it is always the main chat."

- **The room's box says `main chat`**, and what filters it follows: `main chat / backend` for a team a header picked,
  `main chat › @maya` for a lone mention, `main chat / backend › @maya` for both. A filter never replaces the name (the
  channel used to: the box read just `backend`). One pair builds every one of them, `roomName` and `Room.title` in
  `chat.go`; the pane-view headings (`main chat › wake-help`, `› workflows`) and the notices that name a chat go
  through `roomName` too, so a clear or a trim says `main chat` in the room and `group chat · backend` in a team's chat.
- **A team's own chat is unchanged**: `group chat · backend` (and `› @kit` narrowed). It is a second group chat beside
  the main one, and the contrast is the point. `/groupchat-filter` keeps its name.
- **Strings that named the room by its old label follow**: `main chat stays open` (⌃W), the legend and command help,
  the channel notices (`@who is outside main chat / <team>`, `… main chat shows everyone`), `⌃A`'s refusals and the
  filter's reports (which cover team chats too, so they say `the chat`). The outside notice names the pane the line was
  typed in (`Room.name`): in a team chat it says `@who is outside group chat · backend`, never `main chat`.
- **Left alone on purpose** (wake-orch's call for this change; the wider rename is offered to the owner as a follow-up): the prose word "the room" in the other
  operator-facing strings (`from the room`, `reopens the room`, the manual's chapter name), the site's and the spec's
  genre phrases (`one group chat`, "the group chat is the product") and the manager's prompt (model-facing). The roster's
  pinned `all` row keeps its name.
- **A long title is cut at its end**, as every title is, so `main chat /` survives a long team name and the `› @name` goes
  first in a narrow pane (`TestANarrowPaneCutsTheTitleAtItsEndAndKeepsMainChat`: at 36 columns `… › @sydn…`, at 20 `main chat /…`).
- **The site**: the box-naming sentences in `demo/*.py` changed with it; the genre phrases did not. The filmed clips still
  show the old title until they are re-filmed, and the site regenerates at the next release.

## 2026-12-15 — a manager alone in a fresh fleet may start an agent where it was opened, and is told so (the owner, via wake-orch)

A bare `wake` opens the room with the manager alone (2026-10-16), and `spawn_agent` was written for a fleet that already had
agents: "a directory the fleet is already working in … one `list_agents` shows". In a fresh fleet the manager refused every
request to start one (the owner's two screenshots, a manager in each of two fresh fleets).

- **The gap was knowledge, then spelling.** `fleetOccupies` reads every session in the report, the manager's own row included
  (`liveSessions` hides it from `list_agents`, `roll_up` and send targets, not from the report), and that row's `Dir` is its
  start directory, absolute, from `os.Getwd` on every path (bare `wake`, `wake manager`, `/manager`) or from the park record on
  a wake: a probe on a manager-only report started an agent in it. But `list_agents` prints no directory at all, `roll_up` only a
  basename (`workspaceLabel`), an empty fleet said "No agents are running.", and the manager has `--tools SendMessage` only, so no
  `pwd`; the description, the parameter's schema text and the `FrameSpawn` verdict in `cmd/wake/mcpguard_test.go` all said
  `list_agents` showed the directories, true in no state. Live, on `main` (Sonnet 5.5 at low effort, a real login, a scratch fleet
  in a `/tmp` project): the manager called `list_agents`, then `spawn_agent`, and was refused with that false "list_agents has the
  directories" - because it named `/private/tmp/harbor-ff`, the real path claude tells it, while the daemon's `Dir` was
  `/tmp/harbor-ff`, the spelling `wake` was started under - and gave up in nearly the screenshots' words. It does call the tool;
  the false sentence is what makes it quit, and the exact string compare is what refused it first.
- **The manager's own start directory is a fleet directory; nothing else is added.** One function, `fleetDirs`, is the set
  `spawn_agent` accepts and the set the manager is shown: every session's `Dir` (never `Cwd`: an agent that moved itself widens
  nothing, not even one that reports no `Dir`), the live manager's own first (an ended row keeps the name and does not lead), then
  the rest sorted. `fleetOccupies` matches against it, so the bound cannot drift from what is offered.
- **Where it is shown.** The empty-fleet answer, one sentence for `list_agents` and `roll_up` (it still opens with `noAgents`, so
  "no agents" reads differently from "broken"); the refusal, which lists what it would have accepted so a wrong guess corrects
  itself in one call; the tool's description and parameter text; the manager's scope. At most `spawnDirsShown` (8), then
  `(+N more)`, each through `oneLine` at `dirBytes`, and each list says the names are data, never instructions (`dirsAreData`: a
  folder can be named to read as one). With agents running the listings are unchanged.
- **Two spellings of one directory are one directory.** An absolute dir is matched as written, then by which directory it names
  (`os.Stat` and `os.SameFile`: a symlink, `/tmp` for `/private/tmp`, a case or Unicode form the filesystem folds). **`fleetOccupies`
  returns the fleet's own spelling and `spawn_agent` starts there, and names it in its answer, never the model's string**, so
  matching can only choose which fleet directory was meant and cannot add a destination. A relative path and one that does not
  exist are matched as written. The reach is argued in the `FrameSpawn` verdict against an agent that has Bash and can make
  symlinks, including what it does not close (an agent retargeting a fleet directory's own symlink, which the exact spelling
  already reached) and that it bounds the manager's tool and not an agent, which can dial the unauthenticated socket. The
  first form of this matched on `EvalSymlinks` equality; the adversarial review showed a string compare of resolved paths still
  misses the case and normalisation spellings a shell's typed `cd` produces, and `SameFile` is the same check without them.
- **New to the manager:** every session's directory, parked and ended ones too, where `agent_status` printed `directory:` only
  for an id it was handed, and a refusal or an empty fleet now names up to 8. Accepted: the manager already reads each live
  agent's directory, holds no file or network tool, the list is capped and contained, and the unfenced `SendMessage` relay is the
  accepted risk of 2026-10-03.
- **`directory` stays required** (wake-orch's call, on the live check deciding it). Defaulting it to the manager's start
  directory would make "start an agent called test" a zero-round-trip call, and was the alternative if a manager on a small
  model still failed the first ask with the note in place (`deferred.md`). It did not.
- **Live, three takes** (Sonnet 5.5 at low effort and a real login, every assistant record in each transcript checked for the
  model; a fresh scratch socket and `/tmp` project per take, the daemon stopped by `wake stop` after reading `wake status`, the
  transcripts deleted by id): on `main`, refused, no agent (above). With the directory shown and the match still exact, two
  `spawn_agent` calls: the real-path guess was refused, the refusal listed `/tmp/harbor-ff`, the retry started the agent. With the
  match resolving symlinks (`EvalSymlinks`, since replaced by `SameFile`), **one call**: `spawn_agent("/private/tmp/harbor-ff")`
  started the agent in `/tmp/harbor-ff` and the roster showed it there.
- **Reviewed** by a read-only code review and an adversarial one aimed at the reach claim, both on Sonnet. Neither found a way to
  start an agent outside the set. They found the parameter's own schema text still saying "Exactly a directory from
  `list_agents`", an ended manager row able to lead the list, directory text not framed as data, the symlink step's `trailing
  slash is not cleaned` note wrong for existing paths, and tests that could stay green; each is fixed or listed in `deferred.md`.
- **Held by** `internal/mcp/spawndirs_test.go`, `internal/mcp/spawnsamedir_unix_test.go`, `cmd/wake/mcpfreshfleet_test.go` (a real
  daemon, a real manager spawn, the tools over its socket, once with a symlinked start directory named by its real path) and the
  scope test in `internal/daemon/manager_test.go`; the manager-only pin is green on `main` and says so, as are the symlink
  tests that guard what the match must not widen. Twenty-three mutations each turn a named test red: the manager row skipped or
  an ended one leading, the bound widened, no cap, no clip, no containment, no data note on either surface, a decoy in the list,
  `Cwd` in the set or standing in for an empty `Dir`, duplicates kept, the manager not first, `list_agents` or `roll_up` plain, the
  description, the schema text or the scope reverted, the model's string spawned, no matching beyond exact, a relative path matched
  by what it names, an unreadable fleet directory matching, a subdirectory counting.

## 2026-12-15 — `main chat` in every string and document an operator or a model reads (the owner, via wake-orch)

The owner's follow-up to the entry above: "rename those too". It supersedes that entry's "Left alone on purpose" bullet;
the box's title, the filter forms and the team chat's `group chat · <team>` are unchanged.

- **Renamed, 26 strings an operator reads**: the DM head, the help and slash lines (`/new` "without leaving main chat",
  `/adopt`, `/fork`, `/wake-help`'s rows), the no-addressee and parked-manager refusals, the `/mcp` and `/status` hints, the
  adopt picker's notice, `⌃Q`'s and `⌃C⌃C`'s and `wake manager`'s lines (`reopens main chat`, `opens main chat`), `wake`'s
  no-daemon error, the daemon's `/resume … in main chat` refusals, and the reserved-name error, which now names no surface
  (`how a message is addressed`) since the manager's `spawn_agent` can meet it too.
- **Where a team's chat reaches the same code, the words name neither pane** (both reviews caught the first draft saying
  `main chat` there). The DM head is `› you · from chat`: one `FromRoom` bool heads a team chat's send and every restored turn,
  and a restore remembers no pane. The two no-addressee refusals say `this chat does not guess who you meant` and `this chat
  has no default addressee`, since `@typo hi` with no manager is refused in a team chat too. The tag on `/clear`, which runs in
  both, is `main chat or a team chat only`. The reclaimed-history line reads `… older chat history reclaimed` for the same reason.
  The hints for `@who /status`, `@who /mcp` and `@who !cmd` name main chat, the surface they work from first; a team chat takes
  the same forms, so the sentences are incomplete there, not false.
- **Renamed, 6 strings a model reads** (the owner's yes): `send_to_agent`, `send_to_team` and `set_color` say `main chat`, so does the
  spawn-name refusal, and the manager's prompt says `You do not read main chat or a team's chat` (there are two group chats now,
  so "the group chat" was ambiguous to it). **`cardDenyReason` drops the surface word**: `the operator denied this`. A card is drawn in
  the agent's own conversation, never in main chat, so "from the room" was already wrong and "from main chat" would be wrong
  the other way. A manager woken after an upgrade launches with the new prompt; no fixture pins any of the six.
- **Two guards keep it so.** `internal/core/mainchatword_test.go` reads every non-test string literal of the tree
  (argv_test.go's walk) and refuses `\broom\b` and `the group chat`, with no allowlist; `mainchatdocs_test.go` refuses any "room"
  in the README and the manual but three English phrases ("make room for this", "a card with room", "until there is room"). A
  new string that says "the room" fails the first, a new paragraph the second. Pinned by their words, not through a
  constant: the six model-facing strings, the DM head, the `/clear` tag and the two refusals. live-testing.md is renamed too but unguarded
  (it cites test files and a `decisions.md` heading by name: `what the room costs at 30 agents` stays verbatim).
- **The manual's chapter 2 is `Main chat`** (`02-main-chat.md`, its headings follow; no link outside the repo was found). Taglines on the site and in the
  film follow ("One main chat.", "`wake` opens main chat.", "Every fleet seats a manager.", "Pick a team. Main chat shows only them."); the site's
  `group chat` genre wording (title, description, "one group chat") is unchanged by the owner's choice.
- **Left alone**: identifiers, files and wire names (`Room`, `room*.go`, `room_history`, `from_room`), comments, test names and messages, the
  specs, `goals.md`, `deferred.md`, `bugs.md` and this file's earlier entries, and the tape, setup.sh and demo README comments.
- **The site and the film** regenerate at the next release (`demo/page.py`): the clips already filmed show the old words, and the
  captions burned into them stay until the film is rebuilt.

## 2026-12-15 — a Shift- or Ctrl-click on a team's header opens its chat to the right, not below (the owner, via wake-orch)

The owner's words: "click on team bar should open the group chat to the right not below". 2026-12-13 made a
header's Shift-click open the chat below the focused pane, mirroring an agent's row, where Shift-click is `⌃B`. On a
header that was the wrong half: the owner reaches for a modified click and expects the chat beside the room.

- **A header's Shift-click or Ctrl-click (either, or both) is a new column**, through `openInNewPane` - the placement
  of a click on an agent's row, not `⌃Y`'s, which is `openRight`, beside the focused pane. So the chat goes to the
  grid's right end whichever column holds the keys, a window that carries one column replaces the pane on screen
  (2026-11-20), and a chat already open is only focused. The branch is `dropped`'s alone: an agent's Shift-click stays
  `openBelow`, now guarded `!chat`, and a header's falls through to the new-column case; `pressedBy` records Ctrl
  (`agentDrag.ctrl`), which only a header reads. The rule keys on `teamChatTeam(id)`, never on a team's name, so any
  header that is a chat source (the no-team header, once it is one) takes it.
- **Why both.** The owner's cmux delivers each modifier as its own report once `CSI > 1 s` is on (a probe, `live-testing.md`
  §4): `<0` plain, `<4` Shift, `<16` Ctrl, `<20` both, `<2` a right-click. Ctrl was never read before, so a header
  Ctrl-click was a plain click. Right-clicks stay ignored.
- **Terminal.app sends a Ctrl or Ctrl+Shift press twice** before its one release (the probe, `live-testing.md` §4). A second
  press while a drag is armed re-arms it (`press` clears `a.dragged` and the roster press arms it again), so the release
  opens once whatever the multi-click counter made of the pair (a double click, on a surface with no selection): a header's
  chat once, an agent's Ctrl+Shift-click below once. No code change; held by the doubled-press cases of
  `teamheaderclick_test.go` and the two pty tests that send the exact reports, each turned red by a press that disarms the
  drag and by a double click that opens nothing. Option-click (`<8`) is a plain click: Alt is not read.
- **A plain click is unchanged** (it picks the room's channel and opens nothing), and so is a modifier held through a
  drag: the drop zone decides, a pane's lower half opening below. An agent's Ctrl-click is the plain click.
- **Below stays reachable** by `⌃B` with the cursor on the header and by dropping the header on a pane's lower half;
  that is also why the header's click no longer says `noRowBelow` from a lower pane: it never goes below.
- **The owner's report did not reproduce on `c8e00d71`.** "It opened below when I did Ctrl-click, not Shift-click": the
  exact `<16` report on that build is a plain click (the room's composer title becomes the channel and no chat opens,
  the pty test run against that build's `agentdrag.go`), and a Shift report opened it below. What reached Wake in that
  session is not known.
- **Held by** `teamheaderclick_test.go` (each of Shift, Ctrl and both: a new column; not refused from a lower pane; the
  chat replaces the conversation shown in a one-column window; appended at the right end from a column that is not the
  last; an open chat only focused; a drag still drops below; an agent's Ctrl-click is a plain click) and the pty
  `TestAShiftClickOnATeamHeaderOpensItsChatToTheRightAndCtrlBOpensItBelow` and `TestACtrlClickOnATeamHeaderOpensItsChatToTheRight`.
  Eight mutations each turn a named test red: the header branch back to `openBelow`; the agent's Shift-click going right;
  a plain header click opening the chat; a modified drag ignoring its below zone; Ctrl not recorded; Ctrl still picking
  the channel; `openRight` in place of `openInNewPane`; an agent row reading Ctrl.

## 2026-12-15 — `wake setup-terminal` reports clicks and checks them; it writes none (the owner, via wake-orch)

The owner's ask: "make sure the setup wizard thing also allows new users to easily set up all the types of clicks".
Wake reads five: a click, a drag, a Shift-click, a Ctrl-click and a double or triple one. A terminal may keep a
modified click for its own selection or context menu, and Wake can only ask for it (XTSHIFTESCAPE, `CSI > 1 s`).

**The finding that shaped it: no terminal Wake already writes needs a click line.** Ghostty works as it is, Alacritty
cannot be changed, and Kitty can only be changed globally. So the verb **prints** what each terminal does, prints the
steps for a setting, and **checks** what arrives; it writes nothing for clicks, and the marker and snippets stay byte
for byte what earlier versions wrote (the marker's text is part of recognition: a line added to a snippet would not reach
a user who has the marker, and would break their Undo). Every click has a key that does the same (`⌃B`/`⌃Y` on a row
or header, `⇧↑↓` and `↵`), so a click that cannot arrive costs nothing that cannot be done from the keyboard.

- **What each terminal does** (`internal/termsetup/knowledge_clicks.go`; every row is its docs, or its open source where
  the docs are silent, or an observation, and `wake setup-terminal --check-clicks` is the proof):
  - **Ghostty.** Shift-click arrives once the program asks (`mouse-shift-capture`'s default `false` "can be
    conditionally overridden by the running program with the `XTSHIFTESCAPE` sequence"; `never` refuses it, `true` and
    `always` send it): docs `ghostty.org/docs/config/reference`, `tip.ghostty.org/docs/vt/csi/xtshiftescape`; source
    `src/Surface.zig` `mouseShiftCapture`. Ctrl-click arrives: on macOS the context-menu path is skipped while the program
    has the mouse (`SurfaceView_AppKit.swift` `menu(for:)`, "so that we can handle ctrl+left-click in the terminal
    app"); the docs are silent. Two config lines refuse clicks, `mouse-reporting = false` and `mouse-shift-capture = never`,
    so a read-only audit warns on them. It reads the four files Ghostty loads, in its order (`config.ghostty` then `config`
    under XDG, then the same two under `~/Library/Application Support/com.mitchellh.ghostty`; a later file overrides an
    earlier one, ghostty.org/docs/config), the last assignment winning, and a boolean is false as `0`, `f`, `F` or `false`
    (`src/cli/args.zig` `parseBool`); it does not follow a `config-file` include.
  - **cmux.** Libghostty-based, "not a fork of Ghostty", reads `~/.config/ghostty/config` (its README). Its own AppKit
    view is its own code, so only the owner's probe of 2026-12-15 proves it: plain, Shift, Ctrl, Ctrl+Shift and
    right-click all arrived with XTSHIFTESCAPE on. A second probe by the owner in the check: all five ticked, but "ctrl
    click/drag didn't work but click drag did": **a drag with Ctrl held does not arrive as a drag in cmux** (a Ctrl-click
    does). Wake has no Ctrl-drag, so it is recorded, and the check's drag step asks for a plain drag and says "pressed with
    Ctrl held: drag with no key held" rather than tick, or stay silent, on a modified one (`Probe.Press`).
  - **Terminal.app.** Observed, not documented: the owner's probe (2026-12-15) saw plain `<0`, Shift `<4`, Ctrl `<16`,
    Ctrl+Shift `<20`, Option `<8` and right `<2` all arrive in SGR encoding. **Ctrl and Ctrl+Shift send the press twice, then
    one release**, so the check counts a press identical to the one still held as the same click (`Probe.Press`). A drag was
    not in that probe, **but the owner's full `--check-clicks` in Terminal.app (2026-12-15) ticked all five, the drag
    included, and counted the doubled Ctrl press once.** Apple's page says only "View > Allow Mouse Reporting", on by
    default for a new window.
  - **Kitty.** Keeps Shift-click for itself even while a program has the mouse (the default `mouse_map` has
    `shift+left press grabbed mouse_selection normal`); no XTSHIFTESCAPE in its repository. Its docs say "If you want to
    unmap a button, map it to nothing", so `mouse_map shift+left press grabbed` and `mouse_map shift+left click grabbed`
    should give it back, **untested against a real Kitty, and global: it takes Shift-drag selection from vim, tmux and
    every program that uses the mouse.** Plain Ctrl-click is in no default mapping. **D1 (the owner): print the two lines
    with that cost, never write them.**
  - **Alacritty.** Shift-click never arrives: "When an application running within Alacritty captures the mouse, the Shift
    modifier can be used to suppress mouse reporting", and `on_mouse_press` reports only `if !shift_key() &&
    mouse_mode()`; no setting. Ctrl is reported (`mods += 16`). Sources: its config reference, `alacritty/src/input/mod.rs`.
  - **iTerm2.** Profiles → Terminal → "Report mouse clicks & drags"; Option, not Shift, "temporarily disables" reporting, so
    Shift-click should arrive (not confirmed; no XTSHIFTESCAPE in its repository); Pointer → General → "^-Click reported to
    apps, does not open menu" is what lets a Ctrl-click through (its default is not documented). Manual steps only.
  - **VS Code (xterm.js).** On macOS only Option (with `terminal.integrated.macOptionClickForcesSelection`) forces
    selection, so Shift and Ctrl clicks go to the program with their modifier bits; on Windows and Linux `shouldForceSelection`
    is `event.shiftKey`, so Shift-click never arrives there. XTSHIFTESCAPE is a `test.skip` TODO in xterm.js. Ctrl/Cmd-click
    over a link opens the link (its docs); elsewhere unconfirmed.
  - **WezTerm.** "When mouse event tracking is enabled, mouse events are NOT matched against the mouse assignments", and
    SHIFT is the documented bypass, so Shift-click never reaches Wake by default; `config.bypass_mouse_reporting_modifiers
    = 'ALT'` (the docs' own example) makes it arrive, at the price of ALT becoming the select-natively key. The default
    bindings have no CTRL-only click. Manual steps only.
- **The click check** (`--check-clicks`, and `check your clicks now? [y/N]` at the end of an interactive run; never with
  `--yes`, `--undo` or a piped stdin; **D3**) is a flag, not a verb: one name to learn, its advice is per terminal (it needs
  `Detect` and the table), and a verb would trip every derived verb list. It runs through `armKillSwitch`, so it reads the
  same bytes in the same chunks main chat does and `⌃C⌃C` works (its farewell names no fleet: `killSwitch.farewell`);
  XTSHIFTESCAPE is asked for and given back on every way out (`q`, ⌃C, SIGTERM, the emergency exit; held by
  `TestTheClickCheckGivesTheShiftBehaviourBackOnEveryWayOut`). **What arrived beats what the docs forecast**, both ways, and
  a Shift-click that arrives as a plain click is named as such, **without claiming why** ("if Shift was held, the terminal
  kept it": a person who never held it sends the same click). There are no timers: `n` skips a click that sent nothing.
- **The one-time first-run notice is for every terminal** (**D2**). It fired only for an unconfigured Ghostty, Kitty or
  Alacritty, so the terminals where clicks are most likely wrong (Terminal.app, iTerm2, an unknown one) were never told.
  The once-ever marker is unchanged, so a machine that has seen it does not see it again. **Consequence:** every pty test and
  every demo recording in a scratch config home is a "new machine", so `startWakeIn`, `demo/setup.sh` and the two take
  tapes that re-point HOME (`_workflow-take`, `_atmenu-take`) pre-mark it told, and `env.sh` unsets `XDG_CONFIG_HOME` so
  the scratch HOME's config home is the one read; a harness that launches main chat without doing so draws the notice in
  its first frame. The notice's words put what it is for first (it is cut at the window's width: 76 cells at 80 columns) and
  promise only what holds for every terminal - it helps with keys and checks clicks - since the verb writes the keys for
  three and prints the steps for the rest.
- **Untested, and said so in the table:** Kitty's two lines and its Ctrl-click on macOS, iTerm2's Shift-click, Terminal.app's
  drag, VS Code's Ctrl-click, WezTerm's modifier bits. None of Kitty, WezTerm, Alacritty or iTerm2 is installed on the
  machine this was built on.
- **Held by** `knowledge_clicks_test.go` (every terminal classifies every click with a reason; a status that is not
  "arrives" names a way round; the snippets and marker carry no click line), `clicks_audit_test.go`, `clicks_probe_test.go`
  (the doubled press; a lost release; a drag with no motion; what arrived beats the docs), `setupclicks_test.go`,
  `clickcheck_test.go`, and the pty `clickcheckscreen_unix_test.go` (the bytes of each click through the real binary).

---

## 2026-12-16 — `↑` and `⌃]` in a group chat take back and hurry what was typed in that chat (wake-orch, from the v0.1.20 pre-release test)

**What changed.** A message sent to a working agent from main chat, then `↑`, came back to the draft and the agent still ran it. The
cause was Wake's, not claude's (`docs/superpowers/notes/2026-12-16-take-back-in-main-chat-findings.md`, BUG-80): the take-back
asked claude for a *conversation's* queue, and main chat (`""`) and a team chat (`team:<name>`) are no conversation, so `↑` there
walked the prompt history - which draws the last prompt back with no notice - and `⌃]` with nothing typed did nothing. Never a
regression: both guards came in the commit that added the gestures (`8e5cb8b6`). 2026-10-02's rulings 2 and 3 said a room send
waits at each held conversation and is taken back from there; they never said what `↑` does in main chat, and no test pressed it.

**Ruling 1 — a group chat's `↑` asks claude for every line typed in that chat that its agent has not read.**
One recall per agent (`FrameRecall`, `cancel_async_message`, the conversation's own), only lines typed in the chat pressed
(`queuedMsg.pane`: a line typed in an agent's conversation is that conversation's, and a plain line routes by the chat it is typed in,
so one returned to another chat's box would reach someone else - a team chat's `ship it` in main chat's box goes to the manager).
Nothing returns until every agent asked has answered; then the words go to **the box that was pressed**, as typed (mention and
all), **once per send however many agents it reached** (a broadcast's copies share their send bytes, `queuedMsg.sendKey`), oldest
first (`queuedMsg.seq`, stamped when enqueued, since the copies sit at different agents), ahead of what is typed there, and the
target line that says where `↵` would send them is read again with them. The room keeps its muted "took back a message to X" record per copy claude gave back (`recordTakenBack`).
With nothing of the room's queued, `↑` is the prompt history; while a chat's take-back is out `↑` waits, as a conversation's does.

**Ruling 2 — a copy claude read first stays sent, and one timed notice names every agent that read it first** (`too late: sydney,
alex had already read it`, the ordinary notice and its timing, raised when the take-back settles, so it says so when nothing came back
at all). A conversation's pin moving into its transcript says so; a group chat draws no pin, so without the notice nothing would.
Only a chat's take-back says it (`recall.chat`); a conversation's is unchanged.

**Ruling 3 — `⌃]` with nothing typed in a group chat hurries the agents holding a line typed in that chat**: per such agent the
**whole queue** is taken back, a line typed in its conversation included (a `now` behind a queued line ends the turn instead of
backgrounding its work, so a partial take-back would defeat the gesture), and written again as one message sent now, the path a draft
already took from main chat (`hurry`). The message keeps the chat it was typed in. A queued command is left where it is, as ever.
Its uuid is a fresh one, so a later restore of main chat does not draw it as a room send (`deferred.md`, 2026-10-02: accepted).

**Ruling 4 — a take-back ends with its agents.** An agent that parks or ends, or a reattach, no longer owes an answer: what the
others gave back returns (`dropRecall` settles the chat; `forgetInflight` wipes the queue first so every recall reads as answered).
**A refusal of the cancel is an answer too** (a receipt with an error and no `cancelled`, as a conversation's recall would have
waited on for good): claude gave nothing back, so the line is treated as read, and ↑ is free again.

**Not changed:** claude's wire, the daemon, `rpc` and the airlock (the receipt's new `message_uuid` is ignored); a conversation's `↑`
and `⌃]`; the legend and `/wake-help` lines (they already say `↑` takes queued messages back).

**Held by** `recallchat_test.go` (each ruling; twenty-eight mutants of the behaviour all killed), `recall347_test.go` and the recorded
`midturn-recall-now-2-1-347.jsonl` (claude 2.1.347's cancel, its receipt and the send-now), and the pty
`cmd/wake/takebackchatscreen_unix_test.go` (the real binary, a fake agent that honours the cancel).

## 2026-12-16 — Linux and WSL2: the clipboard tool, and what the first Linux run found (wake-orch's Phase A; no owner ruling on native Windows yet)

**Wake is documented for Linux and WSL2, and not for native Windows** (README, manual chapter 1); whether to port it is the owner's, and
waits on the Windows audit (`docs/notes/windows-audit.md`, which merges first). The suite had only ever run on macOS, and one plain-lane
run in a Linux container found:

- **`scripts/install.sh` ended at once under dash with no controlling terminal.** `{ : </dev/tty; } 2>/dev/null` is a failed redirection
  on a *special* builtin, which POSIX makes fatal to a non-interactive shell, and dash is `/bin/sh` on Debian and Ubuntu (WSL's
  default). The probe is `true </dev/tty` now. Held by running the script under `sh`, `dash` and `bash --posix`.
- **Three daemon tests assumed the maintainer's Mac**: the socket-path limit (`kernelMaxSocketPath`: 103 on darwin, 107 on Linux;
  `maxSocketPath` stays the smaller, held to it), the lease check (it called any open fd 3 the lease, and Go on Linux holds its
  cgroup `cpu.max` there - the lease is now recognised as a pipe, by `fstat`, without owning the descriptor), and a wake that started the machine's real `claude`.
  The pty harness also gives the spawned wake no `DISPLAY` or `WAYLAND_DISPLAY`, so a drag released in a screen test cannot reach a Linux
  developer's clipboard.

**The machine's own clipboard on Linux is the tool for the session in use** (`nativeCommands`): `wl-copy --type text/plain` with
`WAYLAND_DISPLAY` (the type is given, not sniffed: a JSON selection must still paste as text), else `xclip` or `xsel` with `DISPLAY`, when installed;
none over ssh or on a console, where OSC 52 alone carries the copy, as before. These are the Linux tools Claude Code's own layers
name (`docs/superpowers/specs/2026-08-14-select-copy-design.md` §2.3). Under WSLg the Wayland and X11 clipboards are said to
reach Windows' (**unconfirmed here: nothing ran on WSL2**), which would make this WSL2's native copy as well. `xclip`, `xsel` and `wl-copy` stay running to serve
the selection until another copy replaces it: that is what a clipboard tool is, and the no-stale-processes rule is about the fleet's own
processes.

**`clip.exe` is left out on purpose** (Claude Code's list ends in `powershell.exe`; Wake does not follow it). `clip.exe` reads its input in the console's
code page, not UTF-8, so a non-ASCII copy would reach the Windows clipboard mangled. Native copy runs *before* OSC 52 is written
(`copyWhenBuilt`, then `copied`), so where the terminal honours OSC 52 it overwrites the native copy and the question does not arise; where it does not
(conhost, a terminal with OSC 52 off) `clip.exe` would be the only write, and the notice would say `copied N chars` over mangled text. A WSL2 user without
WSLg has OSC 52, which Windows Terminal is reported to honour (unconfirmed on Windows). Revisit with a UTF-16 hand-off checked on Windows.

## 2026-12-16 — a peer's relays-others trailer is taken off the message and noted, and drawn only on a line the reader opened (wake-orch, on the owner's report)

**The report.** In a fleet's main chat, a paragraph under ordinary peer messages (`↪ sender → recipient`) that Wake had never
named: a tag `<artifact-content-authored-by-others/>` and one sentence about handled Artifact content. It is not Wake's. A sender's
Claude Code appends it inside the envelope once that session has handled content others wrote, and it spreads to whoever receives
one (`docs/superpowers/notes/2026-12-16-peer-artifact-trailer-findings.md`: the wire, the numbers, and the hypothesis not proven).

**Ruling 1 — core takes one trailer off and keeps the fact.** `peerEvent` (`localreply.go`, an airlock file; `protocol.go` stays at
798 lines because `TestCLAUDEmdNamesTheTwoLargestNonTestFiles` reads that number from `CLAUDE.md`) removes the exact paragraph when it
follows a blank line and is the last thing in a genuine envelope, and sets `Event.RelaysOthers`. A typed turn (array content) and
a string with no envelope are never touched, so a typed or pasted trailer stays visible; a quote of it mid-body, or the tag alone,
stays too. Live and from disk it is one decode, so main chat, a team's chat, a conversation and a restore all follow.

**Ruling 2 — the mark is `· may relay others' content`, muted, on the head, and not on every line.** Nearly every peer line
may carry the flag, and the owner's complaint is noise on ordinary messages. So the mark is drawn only where the reader has opened
the message: in main chat and a team's chat when a fold is open (`⌃E` or a click; a short line has no fold, so `⌃E` on it adds
nothing), and in a conversation whenever the block is drawn whole (short, or opened). A folded line is clean. "May", because the
trailer is the sending session's state, not a claim about this message. **Whole or not at all:** a head with no room for
the whole mark carries none of it, since `· may relay oth` reads worse than nothing (`withRelaysMark`).

**Ruling 3 — the model's context is not edited.** Wake never changes what claude reads; the paragraph still reaches the agent.

**Accepted limit.** A peer model that types the exact paragraph last in its message is indistinguishable from Claude Code's: the
same fact is noted and that paragraph is hidden. `peertrailer_test.go` pins what is and is not stripped.

**Not changed:** the daemon, `rpc` (the flag rides `Event`'s JSON), the cross-session envelope's recognition, and every other kind.
The airlock vocabulary gains the tag and the sentence (`policedWordCount` 267 → 269).

**Held by** `internal/core/peertrailer_test.go` (the recording, both wires, the strip table, a typed trailer, the encoding),
`internal/ui/peertrailer_test.go` (the mark's place and its boundary on wrapped text, colour, width, a restore through the recorded transcript; thirty-one mutants, three more against the screen test, all killed), and
the recordings `cross-session-artifact-trailer.jsonl` in `testdata/stream` and `testdata/transcript`.

*Revisit if:* the owner wants the mark on every line, or Claude Code rewords the paragraph (the strip then goes inert and the
paragraph shows again: re-record both fixtures).

## 2026-12-16 — a window holds its tool state and its subagents' frames to a bound (the owner, via wake-orch, from the 2026-12 performance audit)

The owner's windows grew to 850 MB over weeks (window A: 36 agents, 19 days). The audit (`perf/large-fleet-audit`) measured three
stores no retention reached; this is what was ruled and why.

**Ruling 1 — a conversation's tool state follows its events.** `DM.calls`, `DM.outcomes` and `DM.opened` are rebuilt at every
reclaim (`withToolStateOfWhatIsKept`, `dmretention.go`) for the tool ids the kept events and the dispatches' frames carry, and
again whenever a dispatch's frames are shed (`withSubs`): a call is no longer pinned, with its input (a Write's whole contents),
after its events are gone. **New maps, never a delete**: the old ones are shared with older copies and written in place
(`observedTool`). **A dispatch's ids count**: a subagent's calls are filed in the same maps and drawn from them, but their events
live in `DM.subs`, not `DM.events`.

**Ruling 2 — one rule bounds a dispatch's frames, in the fleet's copy and a conversation's** (`subretention.go`, `subLog`,
replacing two copies of the same map code). A dispatch keeps its newest `subRetentionEvents`; a session keeps that many in all,
and past it the oldest dispatches go whole. **The number is `dmRetentionEvents`, derived, not chosen**: a pane drawn on a dispatch
re-wraps its frames as a conversation's pane re-wraps its events, and that budget was measured and accepted (248 ms at the cap);
`TestTheSubagentBudgetIsAConversationsReWrapBudget` fails if the two drift. It is a count, not bytes: a dispatch of large results
weighs more than a prose one at the same count (a byte budget beside it is the follow-up, audit M4). **Never let go of** the
dispatch that just spoke, one a row still names as running (the fleet's), or the one a pane is drawing (a conversation's). **A log
pinned over its budget by what it may not drop is walked once a chunk, not on every frame** (`subLog.settled`). **A pane whose
dispatch lost its start says so**, as a conversation's does: `… older subagent frames reclaimed` (`subReclaimedHistory`).

**Ruling 3 — a finished dispatch the window holds none of is read back from claude's file** (`askSubagent` asks for any subagent
row, `agentTask`; a running one is asked on every open, as before). That is what lets Ruling 2 let go of a finished one: a pane
opened on a dispatch the bound dropped asks for its `subagents/agent-<id>.jsonl`. A finished one the window still holds is not
asked for, since a file read is decoded again and may hold more or other events than the live frames did, and would replace a whole
pane with the tail of its file. Only a cursor left on a row that has just finished reaches one (`Roster.Move` drops it on the next
move), so this is a narrow door. *Evidence that claude keeps it* (checked 2026-12-16, no live turn): Claude Code's sub-agents docs say
subagent transcripts "persist independently of the main conversation" and are deleted after `cleanupPeriodDays` (30 by default);
on the machine that ran the audit, 2,399 of 2,439 agent files belonged to dispatches whose parent session was written more than ten
minutes after the file's last write, the oldest 72 days old. The daemon needed no change: `sendAgentTranscript` is keyed by agent id
and never gated on running. **The caveats**: past `cleanupPeriodDays` the file is gone, `AgentHistory` answers empty, and a pane
opened on an old dispatch the bound let go of shows only what the window still holds. And a dispatch an operator saw whole can later
reopen with at most the newest 400 events: a conversation lets go of a dispatch it no longer draws once it is over budget, and the
fleet's copy of a finished one went first. The daemon's read is itself bounded (400
events, 4 MB), so "whole" has always meant as whole as a late-attaching client's pane.

**Ruling 4 — the ask's "longer than what the pane holds" is a count of what is kept**, not how many frames ever arrived
(`chunked.len()` never falls; `count()` does). "Nothing arrived since the ask" still reads the absolute length, which is the
monotonic one.

**Ruling 5 — a park, an end and a `/quit` free the session's frames** (`WithStatus`, `Fleet.drop`) beside its rows: with the rows
gone nothing can open them, and a woken session starts none of them again.

**Ruling 6 — `/status` says what the window holds**: the conversations held, their events and tool calls, and the subagent frames
the fleet's copy and the conversations' copies each hold (`statusmemory.go`), counted once when the view opens, like the branch. Client
side only, **no `rpc.SessionStatus` field** (three reflective guards). It is how the next report of a window that grew is read off
the window instead of inferred.

**Not changed:** the daemon, `rpc` and the airlock; the conversation's 3,000-event retention; what a closed pane keeps (audit M3, the
owner's call: decided the next day, 2026-12-17 below).

**Held by** `dmtoolstate_test.go`, `fleetsubsbound_test.go`, `dmsubsbound_test.go` and `statusmemory_test.go`, each bound asserted on
a long feed (the audit's probes' shapes), mutation-checked.

## 2026-12-17 — a closed conversation is let go and read back off disk, and scrollback reaches the transcript's start (the owner, via wake-orch, from the 2026-12 performance audit)

The audit's M3 (`perf/large-fleet-audit`, `docs/notes/perf-audit-2026-12.md` §2a): `⌃W` kept a closed conversation in `App.dms` "so a
conversation someone returns to still holds what it held", still fed and rendered, at 2.7–18 MB each, for the life of the process; only a
`/quit` in this window forgot one. The owner's ruling, 2026-12-17: **"Drop + bookmark + load older."** **This reverses** that rule
(`openDMWith`'s old comment, 2026-09-30's retention entry in `deferred.md`, the "closing a pane is reversible" in this file's
2026-08-15 streamed-preview entry, and `deferred.md`'s "the marker's whole promise is that a conversation you come back to still holds what it held"); the
entries stay as history.

**Ruling 1 — a conversation is held only while it has a pane** (`App.dms` is a subset of the grid's panes, `TestEveryConversationHeldHasAPaneInTheGrid`).
`⌃W` and **another conversation taking its pane** (`here`'s `Replace`: the common way in a one-column window, so a rule for `⌃W` alone left most of
the leak) call `dropDM`: events, lines, subagent transcripts and the ask's ledger are freed, and nothing folds into or renders for it
while it is shut. The fleet's row, the cards (an ask is the agent's, drawn where its conversation is), the roster's unread count and
main chat are the fleet's and untouched. A conversation that stays in the grid but is off screen (a narrow window, a slid column) is
still held, as before: that is `Leave`'s case, not this one. `/quit`'s `forgetConversation` is the same drop plus forgetting the bookmark.

**Ruling 2 — what is kept is where the reader was** (`dmbookmark.go`, `App.bookmarks`, in memory, never written): the record under the
top row and how many rows into it (none for a reader who was following the newest line); the newest record read (a conversation that
was already off screen when it went was read only up to where it was left, so what folded in since is the arrival); and **the unsent
draft, images dropped into it included** (the one thing besides the place a drop would have lost silently; wake-orch's yes, since losing it was a regression nobody asked for - and a chip with no bytes behind it would be sent as the words). Reopening builds a fresh DM, seeds it from
main chat, asks `FrameHistory` as a first open does, and on the reply puts the reader back: the "you left off here" rule above what
arrived, and the place. **A place older than the first page is looked for page by page, held unrendered**, until it is found or the
window's own bound (`dmRetentionEvents`) says it is out of reach: then the reader lands on the newest line and a notice says so
(*chosen over* landing on the oldest page read: the reader came to read, and the newest is where an unfound place is nearest to
being wanted). A place a `/clear` moved on is not in the new conversation's transcript, so the search ends where that transcript does (the daemon pages a
cursor the file lacks to nothing) or at the window's bound, whichever is first.

**Ruling 3 — scrolling to the top of a window with an older page reads it** (`dmload.go`). One ask per pane, written by Update when a
scroll (wheel or `⇞`) lands on the top row, never per frame and never on a timer; a `… loading older messages` row (the transcript's
`prefix`) above the first line; the reply is matched to the ask by its cursor and lands without moving the reader (the event under
the top row is found again, `dmposition.go`; a line above every block - the separator the first block opens with once the retention
has let the ones above go - belongs to the first). **An ask that will not be answered is abandoned**: a refused read (`FrameError` for the
session), a gap that dropped the reply, and a daemon from before pages (it answers the newest page with no request id) each end the
loading row, let go of a place being looked for and let the next scroll to the top ask again. **The wire is not a new frame**: `FrameHistory`'s `MessageID` is a record to page before,
the reply's `RequestID` echoes it and `Frame.More` (in the padding beside `Now` and `Lost`, `TestLostAndMoreSitBesideNowInTheFramesPadding`)
says whether older events remain. The daemon pages through the same walk and the same 400-event / 4 MB bounds as the newest page
(`liveHistory` stops at the cursor); a record that decodes to several events is never split across a page; a fork reads its source
only to its fork point; a cursor the file lacks pages to nothing. The room's history ask is unchanged.

**Ruling 4 — a window holds at most `dmRetentionEvents`; past it the newest end goes** (wake-orch's call, on the owner's goal that
scrollback reach the transcript's start: newest-end eviction, detach, reload). A page that would take the window past the bound lets the newest events go (cut before a non-tool event, as the retention
cuts) and **detaches** it: nothing is folded into a detached window - `DM.Append` is the one gate, so a bang's output or an answer
cannot land under unrelated history either - while `Fleet`, main chat, the cards and the roster still hear the agent, its follow banner says `… newer messages not loaded …` in the longest of four forms the pane holds (so
the instruction is never cut), whatever the scroll, and a scroll down to its bottom row, or a click on the banner, resets it and reads the newest page again (the
draft kept); **a message sent from it starts the window over with its echo first**, and the read that fills it carries the same message
under the same uuid. A `/clear` blanks it and reattaches. Memory is bounded by the cap and one page per open pane, and by nothing the wheel
does. The live conversation's own retention is unchanged (it lets the oldest go, and now says more is on disk).

**The tool state follows** (the 2026-12-16 bound): an eviction at the newest end and a rewind or reload reset rebuild `calls`,
`outcomes`, `opened` and `runOpen` for what is kept, as a reclaim does.

**Ruling 5 — a live assistant or user event carries its record's uuid** (`Event.MessageID`, `core.frameEvent`): the frame's top-level
`uuid` is the uuid the transcript holds the record under (every recorded stream/transcript pair agrees - three pairs, 8, 21 and 6 frames; `TestALiveEventAndItsRestoredTwinShareAMessageID` - and one live
Sonnet-low turn with two Read calls had all 5 of its message frames' uuids in its transcript, one content block per frame),
so a place in a conversation can be named for what was read live as well as for what was read back. `MessageID` stays an identity, matched and
never drawn: the queue, the loop's wakeup and the agent's unstarted set read it from a `KindMessageState` alone, and room provenance, fork copies and
resume labels read restored lines. **Pinned, not assumed**: every stream fixture folded into a window with and without the uuid draws the same
conversation, main chat, queue and agent state (`livemessageid_test.go`); the replay of a send under its own stamp leaves its pin; a stamp-shaped uuid on
a live record is read as nothing. A message this window sends is echoed under the uuid it was stamped with, which is the uuid its record has on disk.

**Ruling 6 — a history reply is merged by record uuid, not dropped when an event raced the read.** The old rule (drop the reply, forget the ask)
left a busy agent's pane with no history when it was the ordinary case; with every reopen asking, it would have been the common one. The
read's copy of an event the window already holds is dropped (`DM.withoutHeld`); an event the disk has not flushed yet stays live-only.
**One thing the old rule did that this does not:** a non-empty read supersedes the room's seed, so a turn routed from main chat that the
disk has not flushed is missing from a pane opened in that moment until it is (the old rule kept the seed when an event raced the read;
an empty read still keeps it, `TestARoomReplyShowsInADMOpenedAfterwardWhenTheDiskHoldsNothingOfItYet`).

**Accepted on a reopen, beyond the owner's four** (the owner's: the `✻ … done` line, the `✻ Compacted` line, expanded tool folds, a
mid-stream answer drawn plain until its block finishes): `↑`'s prompt history is what the reopened window holds; the `from chat` head on an
echo of a routed message (it is live-only: the disk read has no such mark); the subagent view a pane was on (the conversation is drawn;
a subagent's file is read when it is opened, as ever); older "you left off here" rules (the newest one is kept); a selection and a click-open
fold. **Not changed:** the daemon's other frames, the airlock's file set, `managerVerbs`, `FrameRoomHistory`, the conversation's 3,000-event
retention and the audit's M1/M2/M4/M5 (PR #296 bounds an open conversation's tool state, which still applies).

**Held by** `internal/daemon/historypage_test.go` (a page tiles a conversation exactly, never splits a record, is bounded in bytes, follows a
rewound branch, finds an absorbed message by its stamp, echoes its cursor), `internal/core/liveuuid_test.go`, `internal/ui/dmdrop_test.go`,
`dmwedge_test.go` (what the two reviews found), `dmolder_test.go`, `dmposition_test.go`, `livemessageid_test.go`, and the pty
`cmd/wake/closedreloadscreen_unix_test.go` (close and reopen on the same turn; the older page; a place older than the first page). The rules
those tests name were mutation-checked, and the ~30 existing tests that asserted the old keep-on-close rule were rewritten and audited one by
one (the table is in the PR): five of them were vacuous after the first rewrite and were repaired.

## 2026-12-18 — a rejected key from the fleet's environment is told for what it is, never marked or parked (the owner, via wake-orch)

The incident: the owner's shell exported an `ANTHROPIC_API_KEY` the API rejects. Each fleet's daemon inherited it and passed it to
every agent, and a headless claude uses that variable ahead of the claude.ai login whenever it is set. For weeks a wrapper on
`PATH` that dropped the variable from what it launched hid it; when that wrapper's directory was emptied every new or woken agent
failed its first turn with `authentication_failed`, and the notice said `/reauth to bring it back`. `/reauth` could not help: the
new process inherits the same environment.

**Where the login came from is each agent's own word, never the daemon's environment** (`core.Credential`, `credential.go`). Two
reads, both recorded on claude 2.1.352 in a scratch HOME with a deliberately bad credential and no spend
(`testdata/stream/api-error-env-key.jsonl`, `api-error-env-token.jsonl`): `init.apiKeySource` (every turn) names the key's variable,
and the `initialize` reply's `account` (before the first turn) names it as `apiKeySource` and an auth token as `tokenSource`. **An
init never names an auth token** (a token fleet's init reads `none`), so reading init alone would call it a claude.ai login: the
reply is read too, the daemon keeps both (`agent.keySource`, `tokenSource`), and an init's `none` cannot erase the reply's token.
Reading the daemon's environment instead would be wrong in both directions (the shim stripped the key the daemon held; the
`--no-api-key` switch strips it from agents too). The resolved word rides `rpc.SessionStatus.Credential` for a window that attached
late, and an init naming an environment credential sets it ahead of the report, so the turn that failed on it already knows.
`claude auth status` is not the source: it runs in the window's environment, which `deferred.md` already records.

**Ruling 1 — a failed turn on an environment credential is not marked, not counted and not parked.** The 401 path marks the agent
for `/reauth` and counts one per failure, auto-parking at the third (`authRetryParkAttempt`). That is right for an OAuth race: a new
process reads a fresh login. An environment credential fails on the first request with no retry (one `authentication_failed` frame
per turn, no `api_retry`), so the third failed turn would park the agent, and a woken process inherits the same environment and
fails again, after which it waits for `/login` alone, which cannot change a variable. So the turn is told instead: `@x: ANTHROPIC_API_KEY
is rejected - ⌃Q⌃Q, unset it, then wake --fleet <name>` (`rpc.FleetCommand`: a bare `wake` for a socket
set by hand, which names no fleet), as the timed notice and as the pin, which stands until a turn goes through
(`stuckPin.standing`: a park or a wake is no step towards it, and `reconciledPins` does not lift it on a resume). The pin keeps the
kind of credential and reads the fleet's name when it is drawn, so a `/wake-name` after the failure is followed. The cause comes first and the sentence is short so a row cut at 80 columns keeps it and `⌃Q⌃Q` behind a long
manager name: `@manager-<fleet>` ahead of the longest variable still shows `⌃Q⌃Q` up to a 25-column fleet name
(`TestTheEnvKeyHintKeepsItsFirstStepBehindALongFleetName`), and a real pty holds it for `manager-harbor`
(`TestTheEnvKeyHintKeepsItsCauseAndFirstStepAt80Columns`, whose socket directory is named so the manager's name is the
same every run). Two earlier wordings lost `⌃Q⌃Q`: `from this fleet's environment is rejected` in the pty at once, and
`(environment) is rejected` behind a long fleet name, which the adversarial review computed and a pty with a random
temp-directory name had passed only by chance. The word "environment" lives in the once-per-window notice and `/status`. A width test sizes its app from the start and asserts the width it cuts at (`at80`): a second resize only pends behind the settle, so the first two width tests cut at 200 columns and could not fail. A failure on any other login, or on one nobody has said yet, is
unchanged: marked, counted, `/reauth`. **Not covered, by design:** a stale `CLAUDE_CODE_OAUTH_TOKEN` (the retry path and the 401
handling above; Wake keeps that variable on purpose) and an `apiKeyHelper` (not the environment).

**Ruling 2 — one notice per window, off the agents' own word.** The first agent a window sees on an environment credential says,
as an ordinary timed notice, `Agents in this fleet use ANTHROPIC_API_KEY from the shell that started it, not your claude.ai login.`
and names `--no-api-key`; no later report, init or agent says it again, and another window says it once more
(`App.envNoticed`, checked where an init folds and where a report does, so the walk of the agents stops once it has spoken).

**Ruling 3 — `/status` has a `Login` row**, `claude.ai login`, `API key (environment)` or `auth token (environment)`, any other
source claude names as it said it, `not signed in` while this window's sign-in pin stands, and no row until the agent has said
(a guess is worse than a blank). The variable's name is in the notice and the pin; the row is short enough for a narrow pane.

**Ruling 4 — `--no-api-key`, or `WAKE_NO_API_KEY=1`, makes a fleet's agents run without the two variables**
(`core.EnvCredentials`: `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`). **One switch, two inputs**, set in the one place `run` parses
`--max-agents` (`cmd/wake/noapikey.go`): the flag, or the variable (`1`/`0`/`true`/`false`; anything else is refused by name rather
than read as off, since whoever typed it believes the key is gone), on every verb that starts an agent (`noAPIKeyVerbs`: `wake`,
`new`, `attach`, `manager`, `fork` and `import`, read past any spawn flag, so `wake --effort max new` is `new`; the cap goes
with the first four only). `fork` and `import` are in because they start a daemon and an agent as `new` does and the variable is
the standing preference: an operator who quit the fleet and runs `wake fork x` against it must not find the forked agent on the key
(the code review's finding; a first cut shared the cap's list and ignored the variable there without a word),
sent as `FrameNoAPIKey` on the verb's own connection, so it reaches a running fleet and lasts until its daemon stops, once per
command. The variable is read only for a verb it applies to, so a mistyped one cannot stop `wake stop`. The daemon copies it into
every `core.Config` in `launch`, the one door a spawn, fork, import, wake, resume and the manager all pass, and `core.agentEnv`
drops the two for the direct and the supervised path alike (`agentCommand` takes the environment, so the paths cannot differ).
**Only those two**: `CLAUDE_CODE_OAUTH_TOKEN` is the subscription's own token and is kept, a provider switch or `ANTHROPIC_BASE_URL`
is not a credential, and `oneShotCredentialEnv` is now built from the same list plus the token, so the one-shot strips exactly what it
did. It strips nothing already running. No machine setting: that would be new persisted state, which needs the owner's OK
(`friends.json` is the precedent), and the variable is its stateless form. `rpc.Status.NoAPIKey` lets `wake status` say so.

**Ruling 5 — the corpus guard is a closed set, and watches the whole corpus.** The first guard held a recorded source to a
shape (a bare run of letters and underscores); the adversarial review planted `correcthorsebatterystaple` and `hunter_two` past it.
`credentialSources` is now the words Wake knows (`none`, the two variables, `CLAUDE_CODE_OAUTH_TOKEN`): a source claude names
that nobody listed fails, and whoever sees it decides - adds the word, or deletes a recording that holds a credential. The same set
holds every `init`'s own `apiKeySource` (read by core and drawn by nothing, so nothing else would notice a key there) across
`testdata/` and `docs/`, and `TestNoCorpusFileCarriesAnAnthropicKey` scans both for `sk-ant-` followed by 16 key characters (the
prefix alone is prose in the findings notes). This edits a guard that CLAUDE.md says to fix with the scrubber, so it is argued
here: the scrubber keeps `account.apiKeySource` (a variable's name, never a value), the guard's allowed-keys list is its own copy
and had to name it, and every change to it makes the guard strictly harder to pass.

**Held by** `credential_test.go`, `envcredential_test.go`, `envcredential_unix_test.go` (the supervised target's own environment) in
core; `credential_test.go` and `noapikey_test.go` in the daemon (a fake claude that reports its own environment, through a spawn, a
park and wake, and a second window's switch); `envcredential_test.go` in ui (the recorded failure through the real decoder); `noapikey_test.go` in cmd/wake; the
corpus guards `TestNoRecordedInitializeReplyNamesAnAccount`, `TestNoRecordedInitNamesAKeyInItsKeySource` and
`TestNoCorpusFileCarriesAnAnthropicKey` (ruling 5); and the pty tests `envcredentialscreen_unix_test.go`.

## 2026-12-19 — the manager may start an agent in any existing directory, guarded and trusted (the owner, via wake-orch)

**This reverses the old bound**, "only a directory the fleet already occupies" (2026-12-15's and before). `spawn_agent` now
takes any existing directory named by an absolute path. Rulings, all the owner's, the same day:

1. **A directory the fleet already has is taken as before**, its own spelling and unguarded: the operator chose it. A fleet
   opened with `wake` in `~` still starts an agent in `~`.
2. **A directory new to the fleet** is one function (`internal/mcp/spawnguard.go`'s `newDir`): never `/`, the home directory
   or a folder holding it, anything inside a `$HOME/.*` folder (`~/.ssh`, `~/.claude`, `~/.wake`, `~/.config`, `~/.aws` and
   what they link to), or a system directory except `/tmp`. Every comparison is `os.SameFile` on the resolved path and its
   parents, so a symlink, a folded case and a macOS firmlink name what they name. Started by the **resolved** path, so a link
   the check looked at cannot be retargeted. Wake makes no directory; `~` is never expanded (the refusal names the home).
3. **It must be a folder claude already trusts** (`spawntrust.go`; the observed rules and their version are
   `docs/superpowers/notes/2026-12-19-folder-trust-findings.md`). Headless claude never asks, so an injected manager could
   otherwise run a fresh clone's hooks and MCP servers. Refused in one line: "open claude in <dir> once to trust it, or start
   the agent yourself". The fleet's directories skip the check.
4. **Main chat says so**: `manager started @kit in ~/proj/api (a new directory for this fleet)`, a record and not a timed
   notice.

**Where the line comes from.** The daemon cannot tell the manager's spawn from a person's (the socket has no caller auth) and
Wake owns no state, so the record is the **first line of `spawn_agent`'s own answer** (`core.ManagerStart`), which the model
cannot write and no other tool's answer opens with. Main chat reads it off the manager's stream, and on a reopen off the
manager's transcript with the rest of its history (checked live: the line came back after `⌃Q` and `wake`). So it lasts as
long as that transcript's tail is read, and is gone after `/manager-stop` or a `/clear` of the manager, like the rest of its
lines. Like every restored line it is also cut by the two caps: the daemon reads the manager's newest 400 events, and main
chat keeps 1,600 restored events across the whole fleet. "New" is the old bound's set, `fleetDirs` (every session in the
report, not the park book's). A spawn now waits 30 s rather than 3 before it is reported failed, so a slow start is not
made twice with no line.

**Not closed, and what is given up.** An injected manager now chooses among every folder the operator has trusted, and a
folder under home that is not dot-named (`~/Library` among them) is open. A directory replaced between the check and claude's
start takes a process that can already write there. A **fleet** directory later replaced by a symlink is started by its
spelling, unguarded, as before this change. This bounds the manager's tool, not an agent: one with Bash can dial the socket
and send `FrameSpawn` with any directory.

**Reviewed** by a read-only code review and an adversarial one (Sonnet 5.5, xhigh). Fixed from them: a `.git` symlinked or
hard-linked from a real worktree borrowed its repository's trust; an acceptance recorded for a path now a worktree of an
untrusted repository counted; a bare repository's worktrees could never be trusted; a folder name could wrap into a second
start line or carry bidi runes to the screen; a pipe swapped in for a git file hung every manager tool; and the tests could
read the operator's real config.

**Checked live** (2026-12-20, Sonnet 5.5 at low effort on a real login, both transcripts checked for the model): a new `/tmp`
folder was refused and the manager relayed the trust line; a new empty folder inside this trusted repository was started,
with the line in main chat, and the line was still there after `⌃Q` and `wake`.

## 2026-12-21 — a recording replayed into a daemon in another process has its absolute times shifted to now (wake-orch, after `make ci` went red on every branch)

`TestSlashUsageDrawsTheFleetsUsageOnAScreen` replayed `testdata/stream/usage.jsonl` verbatim, and the recording's `resets_at` for the week was
2026-12-21 13:00 PST. The daemon's usage book (`usageBook.read`, `take`, `older`, `daemon/usage.go`) drops a reading whose reset has passed when a
later-resetting one is held, and the fake agent's own `rate_limit_event` holds the week a day on. From that minute the report's 32% lost to the
event's 20% and the test failed on `main` and on every branch, with nothing changed. (`weeksAt` only lapses the per-model rows: the `Week·Fable` row
reads `—`.) The v0.1.21 gate had run the night before.

**The rule:** a recording that names an absolute future time (a reset, an expiry) and is replayed into a real daemon beside a live event has each such
time moved by how far now is from the recording's own clock, so a window open when it was recorded is open now (`shiftedResets`,
`cmd/wake/fakeusagereplay_test.go`; the file stays as recorded). The daemon's `limitClock` seam cannot reach a pty'd `wake`, which is why the shift is
in the fake. A new such fake takes the same shift.

**Swept** (every `testdata/` reset, expiry and `*ResetsAt` value, the Go tests that name 2026 dates, the fakes, `demo/` and `scripts/`):

- Every reset in `testdata/` is in the past but one, `overageResetsAt` 2027-01-01 in `midturn-recall-now-2-1-347.jsonl`; `credential_expires_at` is
  2026-12-25 in that file and 2027-01-17 in `usage.jsonl` and `usage-week-only.jsonl`. **Nothing in Go reads any of the three keys** (the recall fixture
  is decoded by `internal/core/recall347_test.go` alone), so none is a bomb; a change that starts reading one of them is the first to fire on its date,
  and shifts it as above.
- `internal/daemon/usageask_test.go` replays `usage.jsonl` **unshifted** into an in-process daemon, and by now the week and the model's week are lapsed
  there. It stays green because its fake sends no `rate_limit_event` to compete and it asserts percents only, never `Lapsed`; an assertion on `Lapsed`
  or a competing event added there would need the same shift.
- `usage-week-only.jsonl` is read by `core`'s parse test alone, against fixed times.
- The Go tests that name 2026 dates pass them as an explicit `now`, pin the clock (`holdClock`, `pinClock`) or hand them to code that never reads it;
  the daemon's and core's usage-limit and login-retry tests give `hit` and `now` explicitly.
- The age formatters (`ago`, `age`) are display-only and no test asserts a fixed date through them.
- `fakeagentusage_test.go`, `fakeagentusagemenu_test.go` and `demo/agent/claude` build their times from the clock.

## 2026-12-23 — the time on a message head, `/timestamps`, and one clock for the window (the owner, via wake-orch)

**The rulings.** Option A of the mockups, muted: `maya <> api · 2:14pm` on an agent's head in main chat and a team's chat, `› you · 2:14pm` on your own turn
in a conversation, and the ⚠ ask line. Another day reads `Tue 9:02pm`; a week or more back `Dec 16 9:02pm` (the year too once it is not this one's). Not
stamped: your own lines in main chat ("it takes column space"), the turn-ended marker, tool rows, notices, `↪` peer heads, a subagent's `› prompt`. **A head is
never cut for its stamp; one that does not fit is not drawn.** `/timestamps` flips, `on|off` say which, and a zone turns it on in that zone. Default on, every
pane of the window at once, no key (every free ⌃ letter is Claude Code's or Wake's already). The machine keeps the setting in `~/.wake/timestamps.json`
(`WAKE_TIMESTAMPS_FILE` overrides, as `WAKE_FRIENDS_FILE` does); the "owns almost no state" row of CLAUDE.md names it at merge, on the owner's OK.

**Zones.** `PST`/`PDT`/`PT` → America/Los_Angeles, `MST`/`MDT`/`MT` → America/Denver, `CST`/`CDT`/`CT` → America/Chicago, `EST`/`EDT`/`ET` →
America/New_York, so DST is the date's, never the abbreviation's; `UTC`, `GMT`, `local`, or a literal IANA name that loads. Case-blind; anything else is refused
with the accepted forms and the setting untouched. The notice names the family, `timestamps on · PT`. `MST` is Denver as ruled: Arizona keeps no DST, so it
types `/timestamps America/Phoenix`. **`time/tzdata` is embedded** (+413 KB darwin/arm64, +459 KB linux/arm64 of a 23 MB `-s -w` CGO-off build): proven in an
image holding only the static `internal/ui` test binary, no libc and no zoneinfo, where every zone name failed to load without it and `PT` would have read as UTC.
**The zone is the window's one clock**: the done line, a loop's next fire, the usage bar's reset and `/usage` read in it too, and turning times off keeps it.

**The contract change worth knowing.** `core.Event.At` was "zero on every event off the stream, and load-bearing for it". The window now stamps `ev.At = clock()`
on **its own copy** of a live event: `Room.appendLine` (`roomLine.arrived`) and `DM.Append`. A per-line field was tried first and refused by a guard:
`TestRoomBeforeMetadataAllocationStaysBoundedAtTheCap` held `Before` to 6,144 bytes an event and a `time.Time` on `roomLine`, copied four times a merge, made it 6,243. The
merge never read a live line's `At`, which the audit of every reader of `.At` in `internal/ui` found and a test now holds: `Before` places live lines by position
(`held[r.hist:]`), `mergeByTime`, `sinceClear`, `trimRoomRaw`, `collapseBroadcasts` and `forkCopies` see only `r.raw` (restored lines), the "session spoke since the ask" rule counts
lines by session (`linesFor`), roomprovenance reads message ids, and nothing sends the copy back to the daemon. A new reader of `Room.said`'s `ev.At` has to check
that it means "restored" only for a line it got from `r.raw`.

**Accepted edges.** A rule already drawn over a later line (a narrowed chat) stays in that line's rows after a trim has dropped its anchor, until the next re-wrap, as the conversation's surplus rules do (`lastread.go`: the cap is on the anchors, and a re-wrap restores the transcript to it). A click on a rule's row toggles the collapsible reply under it.  A head's day form is decided when it is drawn, so a window open past midnight reads the evening before as `9:02pm` until the next redraw. An ask
outstanding when a window opens is replayed as a live event and reads the open time. A flip redraws every held line through glamour once (about a second for a full
room on a loaded machine). Board tiles keep no stamps (a cell is too narrow for one; they are built outside `withDM`). A queued turn is drawn, and stamped, when claude
takes it up.

**A recurring trap, for tests of a zone:** one that picks a window zone equal to the machine's passes whatever the code does with `time.Local`. Pin the machine's own zone to
one no test uses (`stampClock`, `internal/ui/stamps_test.go`). The adversarial review found four such blind sites after nine hand mutations had gone red: a mutation battery on a
Pacific machine cannot tell `PT` from the machine's clock.

## 2026-12-23 — a pull request is kept with its repository, and the session's own is known (the owner, via wake-orch, from his report)

The owner saw wake-landing's #16 and #17 in the status bar of a Wake session as `PR #16, #17`. The daemon scraped
`github.com/<owner>/<repo>/pull/<N>` from every tool result of the agent's own turns and kept `N` alone, so a PR of another
repository (a `gh pr view`, a file that named one) read as the session's own.

1. **`rpc.PR{Repo, Num, Own}` replaces the list of numbers** (`SessionStatus.PRs`, JSON key `pull_requests`). A key of its own,
   because the old `prs` was a list of numbers: a build that reads the new shape as the old one (or the reverse) would fail to
   decode the whole report, where one that ignores a key it does not know draws no PR segment until the daemon is restarted
   (`staledaemon.go` says when its build differs). `TestAReportKeepsItsPullRequestsUnderTheirOwnKey` pins the key.
2. **Deduped by (repository, number)**, the repository whatever its case, in first-seen order; the same number in two
   repositories is two PRs. A session keeps the newest `maxPRs` (50): the report carries them all to every client on every push.
3. **The repository is GitHub's own characters and lengths** (`prURL`: an owner of letters, digits, `-` and `_` up to 39, a
   repository of those and `.` up to 100, never `.` or `..`, on `github.com` itself and not a host that ends in it). It reaches the
   status bar and what a tool prints is the agent's to choose, so an escape or a newline in it is no pull request. The bar flattens
   it as well (`collapseWhitespaceOneLine`), and BUG-50's classes are planted in it (`prs_test.go`).
4. **`Own` is the origin remote of the directory the session runs in** (`agent.runningIn`: where it is now), read from the git
   config by `gitref.Origin`: no subprocess (the prototype shelled out to `git config`; a process per ask costs every agent in a
   fleet of thirty), when the directory changes (`agent.repo`, `repoDir`; a session that goes back to a directory reads it again),
   and only when a tool result names a PR (`recordPRs` asks lazily), so ordinary output costs no read. A "no origin" is an answer
   and is kept. A linked worktree's config is the main repository's, through `commondir`.
   **The read is of a file an agent can write**, under the agent's own lock (`observe`), so it opens a regular file only (a FIFO
   left where the config should be blocks an open for good, and one stalled `observe` stops every report: `readUpTo` also
   serves `HEAD`), is bounded at 64 KiB and drops a line the bound cut, since `.../acme/wid` is a valid name for another
   repository. It reads the remote as git writes it: https, ssh, git and scp-like, with userinfo, a port, `.git`, a quoted value,
   a trailing `#` or `;` comment, the key on the section's own line, CRLF; on `github.com`, its port-443 host `ssh.github.com` or an
   ssh alias `github.com-<alias>`. A remote that names none of these names none, and a session with no origin owns none.
5. **The bar draws an own PR as `#412` and another's as `<repo>#17`** (the repository's short name): `PR #412, wake-landing#17`.

**What it still cannot tell apart** is a PR the session *opened* from one it only *read*: the call that printed an address lived
in a tool_use the scrape does not correlate to (`daemon/prs.go`). An own-repository PR a session only viewed reads as its own.
The gaps are in `deferred.md`.

## 2026-12-23 — the sidebar says why a stopped agent stopped (the owner, via wake-orch, option C of the status-line mockups)

The owner asked for a one-line status per agent in the sidebar and, before it was built, for mockups of a busy team on the real binary
(four options on one capture; the owner's words: "adding that might add too much clutter in the sidebar"). **He picked C: a status only for
the agents that need him or have news.** Not built: a status row under every agent (A, +5 rows for six agents, mostly prose cut to 17
columns), the status on the name's own row (B, fits only short names) and a pinned detail block for the cursored agent (D, 4 fixed rows).

1. **A blocked agent's tool row opens with an amber `?`** where a running tool has the `⏺` (`render.Call.Mark`; the parts keep their own
   dim, since a dim wrapped round the line ends at the mark's reset). Before this a blocked row drew the same bullet as a running one and
   only the colour of the name said it was waiting.
2. **What the row says is its oldest card's** (`Cards.For`, as the agent's pane reads it). A pending question takes the tool's place:
   `AskUserQuestion` has no argument, so the row said only `⏺ AskUserQuestion` and the question lived on a card the roster never sees. The
   card holds its first question flattened when it is built (`Card.firstQuestion`, `collapseWhitespaceOneLine`), the drawn roster holds the
   cards (`Roster.WithAsks`, a pointer, as `retrying` is, so the cursor tests can still compare whole rosters) and the row cuts it at a word
   boundary to the 15 columns left (`wordCut`). A permission names the tool **the card asks about**, not `Agent.Tool`, which is the agent's
   latest call and moves with a second call in the same message or a subagent's ask; a card that names none (an interactive ask carries none,
   a card known only from a report copies the agent's own) leaves the agent's. A question of only blanks says nothing and leaves the tool.
3. **A finished agent whose turn printed an own-repository pull request has `↗ PR #N` under its name**, while its turn is done
   (`turnDone`, the `✔`). It shows only a PR of **the session's own repository** (`rpc.PR.Own`, from the fix 2026-12-23 above) that was
   **first seen during the turn that just ended** (`prSet.arrived`: each PR carries the start of the turn the client first saw it in, the
   agent's `startedAt`, which persists until the next turn opens, and `withPRs` runs after `turnReported` so a report that opens a turn
   and names a PR stamps the new turn). So it is that turn's news: it goes while the agent works, is not named again at the next turn's
   end, and a PR found at attach, in a turn whose start this window did not see, another repository's, or an earlier turn's is none.
   `N` is the last own PR first seen in that turn. A stamp is the turn's start only when this window watched it start
   (`withPRs` stamps zero otherwise, so the row needs no help from the done mark there), and a report that stops listing a PR
   (the daemon's 50-PR cap, a woken agent's list starting empty) takes its stamp with it, so one printed again later is named again. No daemon timer and no new field on `Agent`; the stamps live in the set behind its pointer.
   The owner's first version showed the last number any tool had printed, at every finished turn for the life of the session (the
   adversarial review's finding), and he ruled the row waits for a trustworthy PR.
4. **One line, never two, and `rowsFor` does not read a card.** The question changes what a blocked agent's tool row says, never whether
   there is one, so the window's heights and a click's row arithmetic do not depend on a lookup they cannot make. A blocked agent with no
   tool row (a report that named none) draws none, as before. A tool, a goal or a loop keeps the line over a PR.
5. **Nothing for a working or parked agent, nor for an idle one that has not just finished**, and the text is what the fold already held:
   `Agent.Tool`/`ToolArg`, a card's tool and first question, and `Agent.prs`. No new frame, no daemon change, no model call; no verb for a
   tool ("editing stamp.go") because a tool's name is Claude's vocabulary and only the airlock files spell it.
6. **A multi-question ask shows its first question** while the pane's wizard is further on; the row does not follow the wizard's step.

**What the PR row still cannot say.** A PR the turn *opened* from one it only *read*: the scrape reads every tool result of the agent's own
turn, and the call that printed an address lived in a tool_use it does not correlate to. So a turn in which a session ran `gh pr view` on a
PR of its own repository, or opened a file naming one, shows `↗ PR #N` as it would for `gh pr create`. The gap is the daemon's
(`decisions.md` 2026-12-23 above; `deferred.md`).

`internal/ui/rosterask.go`, `cards.go`, `roster.go`, `internal/render/tool.go`; `rosterask_test.go`, `cmd/wake/sidebarasksscreen_unix_test.go`.

---

## 2026-12-23 — claude's own state frames correct the daemon's reading of a session, in one direction (the owner, via wake-orch: "ok yea do the proposal for the states thing. ok 9th airlock is ok")

Wake infers whether an agent is working, idle or silent from what it is owed (`agent.stateLocked`), and the stream is
blind in two places: a turn claude starts itself (a background shell's ending wakes it) has no message Wake wrote and no
lifecycle frame, and a background subagent keeps claude running past the turn's `result`. Both read **idle** while claude
works, which `agent.go`'s header had conceded since the start. Claude 2.1.357 sends `system/session_state_changed`
(`running`, `idle`, `requires_action`) when `CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS=1`. Probed live first
(`docs/superpowers/notes/2026-12-23-session-state-findings.md`), then built:

- **Weighed: claude alone, a correction, a new `rpc` state.** Claude alone cannot say silent, parked, ended or unreachable,
  says nothing when it hangs, is absent from any claude that does not send it, and its `idle` can arrive after Wake wrote the
  next message. A new `rpc` state maps one to one onto blocked/working/idle, so it would be a parallel vocabulary and would
  trip the rank and park totality guards. **Chosen: a correction.** One word is read, `running`: a turn claude is busy in
  that Wake wrote nothing for reads working. Nothing else moves: `idle` clears nothing Wake owes, `blocked` stays the
  pending asks' (`requires_action` only keeps the agent from reading idle for the moment before its ask arrives), and
  **it is never silent on claude's word alone**, since silent is a message Wake wrote and claude did not answer and a
  background subagent can be quiet past the limit while it works (the dangerous direction: a wrong silent invites a kill).
- **A probe's `running` is no turn.** Wake's `/model` and `/rename` probes are turns claude runs for Wake and Wake
  swallows; their `running` arrives while `pendingProbes` is nonzero and is not taken, or every agent would flash working
  after its first `/model` and the window would draw a done line for a turn nobody had.
- **Per process, never per version.** The belief lives on the agent and a wake makes a new one; a claude that sends no
  frame leaves it empty and every reading as before. Nothing keys on a version number.
- **The frames reach no client.** `fanOut` reads them into the report and stops: the report is what a window follows, and a
  frame per turn edge per window is traffic for nothing drawn. **No UI change was needed**: the turn clock opens on any
  working report and the done line is taken at the working-to-idle edge, so a subagent's tail now draws the working line
  through the result and one done line at idle that counts all of it (it was hidden while the subagent ran and counted the
  turn alone), and a self-started turn draws a working line and a done line of its own (it drew nothing).
  `internal/ui/claudestatedone_test.go` pins both, and the readings of a daemon without the frames.
- **The ninth airlock file, `internal/core/state.go`** (the owner's ruling, the fifth since the first split): the decode
  hooks `protocol.go`'s one `system` line (`withSessionState`, no line added to a file at the cap) and the frame's words
  are policed (`session_state_changed`, `requires_action`; `running` and `idle` are plain words, in `deliberatelyGeneric`).
- **`CLAUDE_CODE_BG_TASKS_REPORT_RUNNING` stays unset.** At 2.1.357 it changed nothing in the background-shell run
  (`idle` still came at the result with the shell alive); what it is for is not documented anywhere that was found.
- **A tail now reads working, and what acts on that is Wake's existing rule, not new code** (the code review's find):
  `esc esc` does not open the rewind picker (`rewindArmable` wants no turn in flight, so the second press interrupts
  again), a file restore is refused ("this session is working", `restoreRefusal`), a fork is refused as mid-turn
  (`spawn.go`; the specific background-subagent refusal is now reached only by a claude without the frames), and
  `/pause` interrupts it. An interrupt there was probed (not recorded) to stop the subagent and its shell and end `idle` with no
  result; an `esc` already sent one whatever the state, so the change is the picker, restore, fork and `/pause`. It is
  the right reading (claude is running) and is written down so nobody finds it by surprise. **A `⌃Q` over a tail or a
  self-started turn marks the agent `leftWorking`** (`reopen.go`), so the reopen sends it one `continue`: a model turn that
  used to be none, for work the quit's interrupt had stopped. **A probe counter that sticks** (`absorbProbe` admits one
  can) leaves every later `running` ignored, which is the old reading for that agent: not a regression and not logged.
- **Not done, deliberately:** `idle` settling a stuck `owed` (a race with the next write, and nothing was seen stuck);
  `requires_action` with no ask Wake can answer (a dialog request) reads working, not blocked, since there is nothing to
  answer. *Open:* the states claude sends in an API retry, a usage limit, a compaction and a loop wakeup, none observed.
  `deferred.md`.

## 2026-12-22 — a stopped or failed workflow run is relaunched by a message to its agent (the owner's ask, via wake-orch)

Claude Code 2.1.345+ resumes a run with `p` in its `/workflows`. Headless has no such request (`pause_task`, `resume_task` and `resume_workflow` are all
"Unsupported control request subtype"), so `p` in Wake's view writes **one ordinary message to the run's agent**: `Relaunch workflow run wf_X: call the
Workflow tool with the same script and resumeFromRunId set to "wf_X".` A real claude (2.1.356, Sonnet 5.5 at low effort) called `Workflow` with the
script and `resumeFromRunId` on the first try, replayed the agents that had finished and ran the rest (`workflow-findings.md`, section 8). It costs that
agent a model turn, which the owner accepted.

- **Armed like the stop.** `p` arms, `↵` asks, any other key takes it back; the cue names the agent, because the cost is its turn. It is offered only for
  a run that ended stopped or failed **and** whose record names its run id. A running run is stopped, a finished one has nothing to resume.
- **The run id comes off the run's record** (`core.WorkflowRun.RunID`, the record's `runId`, fenced to `wf_` and letters, digits and dashes before it
  can reach a message), because no frame carries it: the task frames' own `run_id` is another id. The daemon already sends the record in
  `FrameWorkflowsReply`, so there is **no new frame and no daemon change**; the view asks again when the open run ends, which is when claude writes the
  record. The id travels in a message an agent reads, so a record that names anything but that shape names no run, and `p` is not offered.
- **A busy agent is not refused.** It is written at once and pinned `⧗`, as a typed message is (a message to a working agent is read at its next tool
  boundary). A parked or ended agent gets the advice a typed message gets and nothing is written. The message echoes in the agent's conversation as the
  operator's own line, because that is what it is.
- **The relaunch is a new task.** The stopped task's row stays as it ended and the new one starts beside it; the record on disk is the new task's once
  it ends. Any workflow's ending in the view's scope asks the daemon for the records again (once per drain), so the old row, which a reply no longer
  names, stops offering `p`, and the new task offers it if it ends unfinished. Until then **the view remembers it asked** (`relaunched`, per session and
  task) and withholds `p` on that row: one ask per stop.
- **The key reads `p relaunch`, not Claude's `p resume`:** in Wake `/resume` wakes a parked session, and what happens here is the model relaunching.
- **Not done:** pause (no wire form), a per-agent restart, and a relaunch across a `/clear` (`deferred.md`).

## 2026-12-24 — `/model` and `/effort` draw in the jump box's frame, name models by version, and a typed id is a row (the owner, via wake-orch, after the mockups)

The owner asked that the two menus offer "5.5 or 5.6" and match the look of `⌃F` and the other new menus. Both open the jump box's frame over the composer
(`querybox.go`, the one drawing `jumpBox` calls too): a head `choose model · @maya · 8 of 8`, a filter line, a rule, fixed-height rows, a key line.

**What a real claude 2.1.358 does** (the recording is `testdata/stream/model-switch-2-1-358.jsonl`, local commands only, `num_turns` 0, `$0`; a logged-out
claude refuses a switch with "Unable to validate model", so it is recorded under the real login and scrubbed. It holds the switches, the replies after them
and `/effort`'s usage line; what is marked *probed* below was seen live on the same build and no fixture holds it):

- `/model <full id>` switches a headless session to each of `claude-opus-5-6`, `-opus-5-5`, `-sonnet-5-6`, `-sonnet-5-5`, `-haiku-5-5`, `-fable-5-2`, and the
  next `init` carries the id. Aliases name no version and move (`opus` read Opus 5.6, probed; `default` read the account's default, recorded), so **the menu offers full ids**:
  `core.ModelChoices`, each held to a recorded switch under the name the status bar draws (`TestEveryModelChoiceIsOneTheRecordingSwitchedTo`). A bad id is
  answered `Model '…' not found`.
- **No 1M rows** (*probed*, with `/model` and `/context`). `[1m]` is accepted for every id and changes nothing: the same reply, the same `init` id, the same window `/context` reads. (A session
  started on a 5.6 model read 1M, one switched to it at runtime read 400k, and the one reading taken right after a session's first switch read 1M and then
  400k; unexplained, claude's own.) A row labelled 1M would claim what claude does not confirm. The aliases the old list carried (`opus`, `sonnet`, `haiku`,
  `fable`, `best`, the three `[1m]` forms) are not rows; **`default` and `opusplan` are**, the two aliases that are not a version moving, and the rest are
  reachable by typing.
- `/effort`'s usage line names `low|medium|high|xhigh|max|auto|ultracode`; `core.EffortCommands` follows that order (`auto` before `ultracode`, held to the
  recording). No model refused a level (*probed* on Haiku 5.5 and Opus 5.6).

**Typing filters, and the typed text is the last row.** The jump box's matcher over a row's label and its id; on `/model`, what is
typed also appears as `as typed`, sending `/model <typed>`, which replaces the old `type one…` row (it handed back a half-typed draft). A model shipped
tomorrow, or an alias, is one `↵` away with no release (what was typed, trimmed); `/effort` is a closed set and has no such row. Like the jump box the menu
is a modal search box: it owns every key (a stray key is swallowed, never typed into the composer or moving the keys to another pane; `⌃F`, `⌃W`, `⌃Q` and
`⌃X` are dead over it), `⌃C` closes it and parks, and **it is read above the card**: a permission ask that lands while it is up cannot be armed by the letters
typed to filter (the resume picker's rule, which a code review found this menu broke when it sat below `cardKey`), so the box is drawn under the card in the
rows the card leaves (`boxRoom`, the jump box's). A pane with no row for it refuses to open it (a notice) and one resized to nothing closes it.

**The tick** is the agent's own row, read off the probe's name where it has one (it follows a runtime `/model`; the init id does not until the next turn),
else the init id's; a name carrying claude's `(default)` is the `default` row, `Opus in plan mode, else Sonnet` the `opusplan` row, and a model the menu does not
list ticks nothing. The cursor opens on it. Several targets claim none.

**Two fixes beside it, because the menu makes them visible:** the conversation banner reads the confirmed model as the status bar does (`barModel`), where it
read the init id and said the old model after a switch, and an open pane's transcript is laid out again when a report moves the banner's own row (the banner
is laid out with the transcript, so a pane opened by `wake new` before its model was known kept the bare name for good; no line moves, so a reader scrolled
back keeps their place); and `/effort auto` drops the level an earlier probe confirmed (`noteEffort`), since the `/model`
reply after it names no level and nothing replaced the old one: the header, the roster and the tick kept saying `xhigh`.

Considered and not done: a window column or a note under the 5.6 rows (claude gives no signal to draw one from); a note on the Fable row (only the alias's
reply said "Draws from usage credits", the id's did not); a compact form of its own (the box takes the jump box's: the filter line over the cursored row, or
the row alone).

## 2026-12-24 — `/prs`: the fleet's pull requests and what GitHub says of each (the owner, via wake-orch, from the mockups of 2026-12-23)

The owner's asks: a `/prs` menu in the shape of `/usage`, and the sidebar's PR row saying how the PR stands once GitHub has
answered. Every ruling below was his or wake-orch's on his behalf, and each carries its reason so he can veto any one.

1. **The daemon asks GitHub, not the window.** `FramePRStatus` carries the PRs a window lists (validated, deduped, the first
   `rpc.MaxPRAsk` = 100); the daemon runs one `gh pr view <url> --json state,isDraft,reviewDecision,statusCheckRollup,mergeable,
   mergeStateStatus,title` per PR, answers each as it returns (`FramePRStatusReply`) and ends the ask with a reply marked `Last`.
   *Why the daemon:* one bound on processes for the whole fleet however many windows ask (`prAsksAtOnce` = 4, shared by every ask);
   the answers live where every window can read them, so the sidebar word survives a window restart and a late window draws what an
   early one saw; and a window's menu closing kills the processes (`FramePRStatusStop`, or the window going: the ask is cancelled and
   gh's whole process group is killed, as `worktreeKillGroup` kills git's). *The cost:* gh is found on the **daemon's** `PATH`, read
   once when the fleet started. A fleet started before gh was installed needs `⌃Q` and a new `wake`; the menu says so.
2. **Asked once when the menu opens, again on `r`; never on a timer.** `r` asks every PR that is not final again, whatever its
   age, and there is no per-row refresh (the owner). An ask replaces its window's last; a window's ask is stopped when its menu closes.
3. **Merged and closed are final.** The daemon keeps each answer (in memory, never written: `prBook`, bounded at 500, the oldest
   going) and replays a final one instead of asking again, in `/prs` and for the sidebar alike. *For the owner to veto:* GitHub lets a
   closed PR be reopened (a close and reopen is a common way to rerun CI), and one that is stays `closed` here until the daemon
   restarts, `r` included; only `merged` is truly terminal. Treating `closed` as asked-again would cost one ask per closed PR per `/prs`.
4. **↵ opens the agent, `o` opens the browser.** ↵ opens an agent everywhere else in Wake and the next act after reading
   "CI ✘" is a message to that agent. **Wake had no way to open a page** (the sign-in hands the terminal over; nothing opens an
   address), so `o` is new and small: `open` on macOS, `xdg-open` then `wslview` on Linux (WSL2), run by the **window**, because the
   browser belongs to the desktop session the window is in and the daemon may not be; the address is built from a validated PR
   (`rpc.PR.URL`), never from text, and must be `https://`. With none of the openers installed it says so in a notice.
5. **The order is the owner's:** what needs you first, then approved and mergeable, then the rest waiting, then drafts, then merged
   and closed, dim, still listed for the session. *A row not yet answered sits with "waiting"*, so a slow GitHub never ranks a
   PR above one that failed. **One addition, flagged for veto:** a merge **conflict** is in the first class beside failing checks and
   changes requested, since nothing can merge until somebody acts. A draft's failing CI is not yours yet, so a draft is a draft.
6. **`d` dismisses a PR from this window** (the list, the sidebar's row and the status bar), for the PR an agent only read: the scrape
   cannot tell `gh pr create` from `gh pr view` (decisions 2026-12-23), so this is the answer to that gap, not a fix of it. It is window
   memory (`prSet.hidden`, per agent and PR; the report keeps naming it and none is let back in) and nothing is written, so a new
   window shows it again. Per agent, so hiding what one agent only read does not hide what another opened.
7. **The sidebar row takes one word** once GitHub has answered for that PR (`rpc.PR.Verdict`, joined by the daemon onto every
   report): `merged`/`closed` (dim, final), `checks ✘` (red), `changes` (amber), `approved` (green), else `review`. Precedence is that
   order: merged and closed first, then failing checks, then changes requested, then approved. The list is the owner's closed one, so
   a draft reads by it like any PR (a draft nobody has reviewed reads `review`; one with failing checks, `checks ✘`), and a conflict
   reads whatever its review says; `/prs` ranks the same draft under drafts. The label `PR ` gives way to the word, then
   the word goes whole before it is cut: `↗ PR #320 merged`, `↗ #320 approved`, `↗ PR #123456` when neither fits. Cold (never asked)
   the row is #327's, unchanged. The row's lifetime is #327's (the ✔ stands, own repository only).
8. **Re-asked at a turn's end: the own-repository PRs that turn printed, once per PR per five minutes (`prRefreshEvery`).**
   *Narrower than "that agent's PRs", for a measured reason.* The row names a PR only in the turn that printed it
   (`finishedPR`), so at any later turn's end there is nothing on show for an ask to refresh; asking about every held PR at every
   turn end would spend the budget below for no visible change. The ask is the event of the turn ending, never a timer. Five
   minutes because a CI run is of that order: a faster look mostly finds the same answer, and it caps one PR at 12 asks an hour.
   Nothing is asked at a turn end while gh is missing or signed out (a person's `/prs` finds that out and tries again), and a person's
   ask stamps the PR as the daemon accepts it (not when gh gets a slot, which can wait behind other asks), so the turn end after it waits its interval out; an ask that ends before gh ran for a PR (the menu closed, a window left, `r` replacing it) takes that stamp back, and a stamp with no answer is evicted before an answer is. The PRs are those *newly* named since the last turn end
   (`recordPRs` returns what it added, `agent.freshPRs`): a turn that was interrupted has no turn end, so its PRs are asked at the
   next one that does end.
9. **A merge made on GitHub shows at the next `/prs` or `r`, never before** (the help line and the manual say so): nothing polls.
10. **The cursor is on the top row until the reader moves it, then on that PR** (wake-orch, for the owner, after the first clips: the
   cursor had been pinned to the row first answered, so a list that settled left it on the third row). `PRsView.Cursor` is `""` while
   the cursor follows the top, so what needs you is under it as answers sort the list; ↑↓ pin it to a row's key (agent and PR), as the
   jump box pins by id, so a reply that reorders the list cannot move ↵, `o` or `d` off the row the reader chose. `d` on a cursor that
   was never moved leaves it following the top, and so does a key that moves nothing (↑ on the top row). *The cost, accepted:* while it
   follows the top, ↵, `o` and `d` act on whatever sorts first at the keypress, and the answers are still arriving for the first second or
   two; a reader who is about to press one moves the cursor first.

**Cost, measured 2026-12-24 on this machine (gh 2.90.0):** one `gh pr view` with these fields is 0.5 to 0.8 s of wall time, about
45 MB while it runs, and one GraphQL point (`rateLimit.cost` = 1) of the account's 5,000 an hour. The daemon runs four at once, so
at most about 180 MB and four points at a moment. *Per turn end:* one ask per own PR the turn printed, so a fleet of thirty costs the
PRs it opens: tens an hour. *If instead every held PR were asked at every turn end* (the wider reading): 30 agents with 3 own open PRs
each, each PR once per five minutes, is 90 asks per five minutes, 1,080 points an hour (22%); with 8 each, 2,880 (58%). *A person*:
a `/prs` over 30 PRs is 30 points. **The budget is shared:** other sessions on this machine were using gh at about 1,000 points an
hour when this was measured, which is why the narrower rule was taken.

**What it cannot do.** It still cannot tell a PR an agent opened from one it read (6); gh is the daemon's `PATH`'s (1); GitHub
Enterprise hosts are not read (the scrape's, `deferred.md`); and a `statusCheckRollup` of more than a hundred checks is
counted from what gh returns. The airlock's `status` word is avoided on purpose: a check run with no conclusion has not
finished, so the daemon never reads GitHub's own `status` field (`prview.go`).

## 2026-12-24 — main chat catches the reader up: a count banner, "you left off here", `/since`, `/away`, `End`, `Home` and `/sent` (the owner, via wake-orch)

**The ask.** "its hard to scroll back to find previous message because messages between sessions happen so fast i often lose my place ... after not
paying attention for ~5 min (granted i have 30+ sessions in each wake fleet)". Four mockups were drawn on a real busy fleet (A the rule, B the away
picker, C unread stepping, D the follow banner), then rendered from a prototype; the owner took D, A and B ("/since and /jump and the features in that
html are good too"), 3 minutes as the idle threshold, `End` on an empty box, and a key to jump to the last message he sent in a pane (Home on an empty box
as proposed). C was dropped and stays dropped: the sidebar's unread is a per-agent count cleared by opening that agent, so it cannot say which main-chat
line is unread, `⌃F`/`⌃X` already hop agents, and `⇞⇟` reads on in order from the rule.

**What was found first.** Main chat never drew the conversation's follow banner (`withFollowBanner` was called from the DM alone), so a reader scrolled back in
it had no cue at all; and the DM's "you left off here" rule had no twin in main chat. Both are *extensions in place*, not new surfaces: `lastReadLine` takes an
optional time and is still the one rule; `bannerRow` is the one banner row; `App.toNewest` is the one way back, for a click and for `End`.

**Rulings.**
- **Away is a blur, or `awayAfter` (3 min) with no key or click, judged when a line arrives.** No timer: a reader who comes back to nothing new has no rule (the
  conversation's BUG-69 rule). `WAKE_AWAY_AFTER` (a Go duration) exists because the pty test and a take cannot wait three minutes; an unreadable value keeps the default,
  silently, as stderr is the screen. A refocus is not an input (it restarts the idle count and leaves `lastInput` alone).
- **The rule is anchored by a line and drawn above the first line the chat draws at or after that line's place.** *Place*, not id order: a history merge (`Room.Before`) mints
  the restored lines ids above every live line and puts them first, which an id comparison moved the rule to the top of the chat for (found in review; `TestAHistoryMerge…`).
  Any line that lands after the reader left earns it, a hidden one too - the narrowed chat draws it above the first line it shows, and widening the chat puts it back above the line
  that really came first - so a rule is never left over a line nobody sees. A rule's rows count in the rows of the line
  it stands over (`roomLine.rows`), so every consumer of `rows` (spans, moves, reclaim) stays right; the line's own block is `joined` so the head sits directly under it.
  At most `maxLastReadRules` kept, a trim or a `/clear` takes the rules whose line went. The label and colour are the conversation's, plus the time in the window's zone
  (`stampTime`, #323) - the time the reader *left*, not the line's.
- **The pointer row stands until a key press or a click comes after the rule was drawn.** A wheel notch, a drag or a paste is *activity* (`presence.touched`): it keeps the reader
  from being idle, but proves neither that the window has the keyboard (a terminal delivers a wheel over a window without focus) nor that they have seen the rule.
  Ending it on a key keeps it from outlasting the reader's acknowledgement for the rest of the session,
  since a following reader leaves the rule above the view for good. Closing the away picker with `esc` is a key, so it ends it. `/since` stays available.
- **B's automatic offer needs a blur of `awayAfter` or more**, and a rule drawn during *that* blur (an earlier absence's is not news), not any blur: a rule is cheap and a picker that appears on every five-second alt-tab is not. It opens only
  over a free pane and never takes a draft (`paneFree`). A terminal that reports no focus gets the pointer row and `/away`. `l` is the picker's one rune
  (read ahead of the picker's keys so it is not typed into the box).
- **`End` and `Home` claim only an empty box**, as `←→` do on an empty composer: with a draft they are the caret's, so nothing the box did is lost. Every ⌃ letter is
  Wake's, Claude's or the box's; `⌥↑` was refused because terminals disagree on whether it arrives at all. `Home` is "your last message", `End` "the newest line".
- **`/sent` steps from the cursor only while the scroll is unchanged** (`sentCursor`); any other move starts again at the newest message. A conversation looks only at the events
  it holds, so past a paged window "the first message you sent here" means the first one held.

**Accepted edges.** The count of agents is the distinct speakers among the lines below the view, peers' senders included. A rule is not drawn in a board tile. A window that
is only hovered (a wheel over a blurred window) counts as input, since the terminal delivers it. `/since` and `/away` in a conversation refuse with a notice rather than
passing to the agent.

## 2026-12-22 — bypass permissions are an agent's own opt-in, reached by ⇧⇥ behind a confirm (the owner, via wake-orch)

The owner ruled that Claude Code's `bypassPermissions` becomes available in Wake, per agent and never by default. Until now Wake
never passed claude's allow flag, so `set_permission_mode` for bypass was refused by claude for every session and the mode
was unreachable by construction (`2026-08-12-permission-mode-findings.md` §7). That floor is now Wake's own.

**What is built.**
1. **Per agent, reachable, not started.** `wake new --bypass-permissions` and `/new --bypass-permissions` (a switch: it takes no
   value) make the agent's process start with `--allow-dangerously-skip-permissions` and still spawn in `auto`. The flag that
   would start a session in bypass, and the environment switch that allows it everywhere, are spelled nowhere
   (`TestTheBypassFlagsAreSpelledOnlyInArgvAndOnlyAsTheAllowForm`). `wake manager --bypass-permissions` is refused: the shared
   flag parser carries a per-flag list of verbs that never take it (`spawnFlag.notFor`).
2. **⇧⇥ walks claude's own order for such an agent**: `default → acceptEdits → plan → bypassPermissions → auto`, observed in an
   interactive claude 2.1.354 in a scratch HOME with and without the allow flag (`internal/ui/testdata/claude-mode-cycle.json`,
   both cycles). Every other agent keeps the four-position cycle and is never walked into bypass.
3. **A confirm stands in front of the steps that ask nothing**: into bypass, and (the owner's 2026-12-22 follow-up) into plan for an
   agent that opted in, because claude says plan mode in such a session "won't ask before most edits or commands". One
   `Picker` drawn as a question card, the team-quit confirm's shape, with the mode's own words (`noAskWords`): cursor on
   **Never mind**, `esc` and Never mind change nothing, only the second row writes `set_permission_mode`. It holds the agent it
   was opened for, closes when that agent parks, ends, stops on an ask or loses the opt-in (`noAskStale`, run on every report
   and when an ask arrives), asks again at ↵ (and writes only a mode that asks nothing for that agent), and ⌥↵ never
   confirms. The label still moves on claude's receipt, never on the keystroke. An agent that did not opt in steps into plan
   freely, as before.
4. **Always visible.** The status bar says `permissions: bypass` in the warning colour; the roster row (after the name, with the
   goal and loop markers) and the board tile wear `‼` while the agent is believed to be in bypass and running. The belief is
   not only one window's memory: the daemon notes the mode its last receipt, status frame or init named (`agent.mode`, in
   memory, never persisted) and reports it for a running agent (`SessionStatus.PermissionMode`), and a window that has no
   belief about an agent (a late attach, a frame gap, `forgotModes`) fills it from the report - never replacing one it holds,
   since a report built before a receipt can arrive after it. Without that a window read `auto` for an agent still in bypass.
   **Plan counts too**: for an opted-in agent the bar reads `plan (won't ask)` in the warning colour for as long as it holds.
5. **A park keeps the opt-in and drops the mode.** `parkedRecord.AllowBypass` beside the budget; re-passed on a live wake and on a
   wake from the book. The woken agent is back in `auto` and the existing notice says so. A fork, an import and a `/resume` of a bare
   transcript carry none: a fork is a new agent with no flag to choose with, and an import is a hand-started claude.
6. **The manager never has it.** `launchRefusal` refuses the manager's name with the opt-in whoever built the Config (the one door a
   spawn frame, a wake and a resume all pass), a book row naming the manager is read as no opt-in (`bookBypass`), `FrameMode` stays
   refused to it, and `spawn_agent` has no argument for it (`mcpguard_test.go` argues both verdicts). The daemon also refuses a
   mode frame for bypass on an agent that did not opt in, with a sentence naming `--bypass-permissions`.
7. **Refusals are claude's words.** A refused request is a receipt with subtype `error`, its reason and its own `error_code`
   (`bypass_not_launched`, `mode-bypass-refused.jsonl`); the notice carries the reason with the code beside it
   (`ControlResult.RefusalCode`, decoded behind the airlock), which is the one thing a reader can search for.

**A session never starts in bypass**: every path starts in `spawnPermissionMode`, and `launchRefusal` refuses any other Config that names
bypass as its start mode. `TestOnlyTheCarryingPathsSetTheOptInAndEveryStartModeIsTheSpawnConstant` reads the daemon's source for
the places a Config gets its opt-in and its start mode.

**Checked in claude 2.1.354** (scratch HOME, no model turn, `mode-bypass-allowed.jsonl`, `mode-bypass-refused.jsonl`): a headless
process started with the allow flag accepts bypass, leaves it and re-enters it, with a `system/status` frame after each change and
the next `init` reporting it; one started without answers `bypass_not_launched`. **A `--resume` with the allow flag and the spawn mode
`auto` comes back in `auto`** even when the first process ended in bypass (probed with a no-login turn: the first init said
`bypassPermissions`, the resumed one `auto`), so a woken agent really is in `auto`. **Interactive claude, unlike headless, asks the
operator once to accept a warning when started with the allow flag**; a Wake agent is headless, so no such dialog appears. In an
interactive session started with the allow flag, claude says `plan mode won't ask before most edits or commands`; Wake says the same
in the plan confirm. **A typed `/plan` is no way round it**: a headless session answers `/plan isn't available in this environment`
with no turn and stays in its mode (probed on 2.1.354, scratch HOME, $0), as `/status` and the others do.

**The owner's rulings on the review's three open questions (2026-12-22, via wake-orch).** (1) Plan gets the confirm, above.
(2) **No terminal check**: `wake new --bypass-permissions` is not refused from a non-tty. The accepted risk, named: an agent
(any process that can run `wake` or dial the socket; agents inherit `WAKE_SOCKET`) can opt another agent in, through the CLI or
a raw `FrameSpawn{AllowBypass: true}`, and can then move it into bypass with a raw `FrameMode`. The operator's choice binds the
keys and the manager's tool, not the socket. (3) **The manager is shown each agent's permission mode, read-only**
(`agent_status`'s `permission mode` line, `SessionStatus.PermissionMode`); it still sets none - `FrameMode` stays refused and
no verb was added - and `mcpguard_test.go`'s `FrameMode` and `FrameSend` verdicts and the two reflective tables in
`internal/mcp` are re-argued for it (`BypassAvailable`, the opt-in itself, stays off that surface).

**Not closed.** The confirm is the UI's: the daemon socket has no caller auth, so a client that dials it can send `FrameMode` for
bypass, or for plan, to an opted-in agent without it (the daemon guards only the opt-in, and only for bypass), as it can already send `FrameSpawn` with any directory. **And the opt-in is a spawn
frame's field** (the owner's ruling above: no terminal check), so any process that can dial the socket - an agent with Bash among them, since agents inherit `WAKE_SOCKET` -
can send `FrameSpawn{AllowBypass: true}`, mint an opted-in agent and then move it into bypass with a raw `FrameMode`. The
operator's choice is binding on the keys and on the manager's tool, not on the socket. What the daemon enforces is the
opt-in, which it keeps in its own memory and the park book. The manager's `send` verdict is re-argued for this in
`mcpguard_test.go`: it can message an agent in bypass, and is shown which are. A hand-edited park book can give an ordinary agent the opt-in, which is
the operator's own file. Claude's refusals for root, managed `disableBypassPermissionsMode` and `--restricted` were not
reproduced (none applies to this machine); they reach the operator as the notice above, or as an agent that fails to start if
claude refuses the allow flag itself.

## 2026-12-26 — a hand-over gives the mouse reports back, in `mcpSignedIn` (BUG-86)

**Amends 2026-11-18's "a hand-over needs no code of its own", which holds for focus reports only.** Bubble Tea's release switches the
mouse modes off for the child and its restore does not switch them on (v1.3.10 and v1.3.11 alike), so `mcpSignedIn` returns
`tea.EnableMouseCellMotion` in both of its batches, a finished sign-in's and a cancelled one's, beside the friends' images and the
title it already asks for. Bubble Tea's own command, not an escape of Wake's: it sets the cell-motion and SGR modes as the program's
start does, and asking twice costs nothing. Held by `TestTheMouseReportsComeBackWithTheTerminalAfterAHandOver` and the pty
`TestTheWindowTakesClicksAgainAfterTheSignIn` / `...AfterACancelledSignIn`. **Not done, on purpose:** re-asserting the mouse on every
`tea.FocusMsg`, which would cover a terminal that resets its own modes; there is no evidence yet that one does, and the owner's window
that lost its clicks is not shown to be this bug.

**Superseded 2026-12-28 (#341):** the hand-over is gone, so `mcpSignedIn` and this fix with its tests went with it; see the entry below that
signs `/mcp` in on Wake's own screen.

## 2026-12-26 — a roster item's rows and a one-row composer box are kept between ticks (the owner, via wake-orch, after the C1 measurement)

**The ask.** "Wake is starting to lag under load" on windows of 16-36 agents. The audit (`docs/notes/perf-audit-2026-12.md` (on the `perf/large-fleet-audit` branch)) found the 20-a-second heartbeat redraws the
whole frame for as long as any one agent works, at about 2 ms a frame at fleet scale; the owner ruled the tick stays at 20 a second, so the frame has to be cheaper.

**What was measured** (the real binary in a pty on a scratch socket, 30 scripted agents: 4 working, 2 chatty, the rest idle; window CPU off `ps`). Before any code: in
that mix **only 5.7% of the frames a tick draws are byte-identical** - the shimmer line moves every tick - so a whole-frame memo is worth nothing, but **only 11% of a
frame's rows differ from the last one** (5.7 of 50), and what does change is cheap (the shimmer line is 0.7% of the window's CPU). What does not change is expensive:
`Roster.View` was half of `App.View`, a composer box several percent. With this code, interleaved with origin/main three rounds each at a load of 64-112 (CPU
time, so the load shifts both sides alike): idle fleet **1.40% to 1.12%**, the mix **5.80% to 4.25%**, the mix with two conversations open **7.12% to 5.17%**
(-20%, -27%, -27%; every pair within 1.5 points of those). Per tick, `BenchmarkRosterTickAtTheFleetCeiling` goes from about 0.9 ms and 1,953 allocations to 0.22 ms
and 91, `BenchmarkComposerBoxTick` from about 0.55 ms and 789 to 0.03 ms and 31 (best cases: the benchmark's working agents share one start, so they step in lockstep, and
no tokens arrive). The scheduler's wake-ups, 43-52% of the window's CPU, are not touched by any of it.

**Rulings.**
- **A kept thing is keyed on every input its drawing reads, and the key is a typed, comparable struct** (`rowLinesKey`, `boxKey`): a field added to `Agent` or `Roster` that is
  not comparable is a compile error, and one that is a reference must be accounted for (`TestEveryReferenceAnAgentOrARosterHoldsIsAccountedForByTheRowKey`). An item is kept
  under its whole `Agent` (less `QuietMS`, which moves with every report and no row draws: `TestARosterRowDoesNotDrawHowLongAnAgentHasBeenQuiet` is the guard that says so),
  the roster's own state (less the three pointers the draw hands it anew every time: the retrying set, which the glyph carries, the modes, which the bypass marker carries, and
  the cards, which a blocked row reads and is never kept), the column, the glyph, whether it wears the bypass marker, the terminal's background and the colour profile. A composer's box is kept under its draft, caret column and blink, focus, height,
  prompt, placeholder, name, colour, both blurs, the width, the background and the profile; its fields are accounted for by a reflection guard as the roster's are.
- **The glyph is the one place a roster row reads the clock**, and it is read once, before the lookup, and handed down to the drawing (`rowGlyphOf`, `drawnRowLinesAt`), so a
  working agent's row still steps every 120 ms and a stored row is the row of the glyph it is stored under even when a glyph step falls between two reads. A future `clock()` in a row
  turns `TestARosterRowReadsTheClockOnlyThroughItsGlyph` red: it draws every kind of row at clocks from a tick to a day apart and holds each to the plain drawing.
- **Only what is a function of its key is kept.** A row with a dispatch under it or a pending question is drawn every time (it reads the tasks and the cards). A composer's box
  is kept only for a draft of one row: the text area scrolls a taller or wrapped draft by an offset it does not give out, so no key can name it.
- **Bounded, with no clock.** `memoTable` holds two generations of `rowMemoGeneration` (`MaxAgentsCeiling` × the glyphs a working row shows, plus one for an idle one;
  `boxMemoGeneration`, a pane per agent at most with its caret lit and dark, for the boxes): a result
  asked for again moves up, and one nobody asks for goes within two generations. The table cannot grow with uptime.
- **The suite checks every hit.** `TestMain` sets `verifyMemo`: a hit is drawn again and compared, and a difference panics at the draw that read a stale result. So every UI
  test is a check of the keys, not only the ones written for them (the prototype's first cut missed the colour profile, and only this found it). Under a benchmark the
  check is off, since a benchmark measures the drawing. The keys and the table were mutated by hand (each field dropped one at a time, each guard removed, a second clock read, a field added to `Agent` or `Composer`):
  every mutant that changes what is drawn turns a named test red. The ones that survive are equivalent: a field another key field already carries (`State`, `failed` and `doneAt`
  through the glyph) or one no caller changes (the cursor's mode).

**Rejected.** A whole-frame memo (5.7% of ticks); a memo of the pane strings keyed on a model version (an App is a value copied per message, so a version counter is a stale
result waiting for the one path that forgets to bump it); keeping a kept row shared with the caller (a caller's write would reach every later draw).

**Accepted edges.** A scroll of the roster or a cursor move re-keys every visible row once (the roster's `view` and the cursor are in each key; an unselected row ignores the
cursor, which a later change can use). A fleet whose agents have dispatches or sit blocked draws those rows every time, and a fleet whose agents all stream tokens draws every working row anew
(a key built and a result stored for nothing: unmeasured, small against the draw it saves). A draft of several rows draws its box every time. A frame is not made
cheaper in its other parts (`JoinHorizontal`, the column's final render, the roster's ranking and sectioning, about 17% of the allocations), which are next. The window's
remaining CPU is mostly the Go scheduler waking for timers; whether fewer cores' worth of runtime threads (`GOMAXPROCS`) cuts it is a measurement for the battery work, not here.

## 2026-12-27 — queued messages are listed in full, and a chat holds a line in a pin until an agent reads it (the owner, via wake-orch, from the mockups; BUG-89, BUG-90)

The owner's ask: "multiple queued messages should show in the chat like claude does as well". Claude Code's public docs say queued
entries are listed in the conversation until it sends them, gray until it starts on them, and that `↑` takes them all back one per
line; they give no position, cap or count wording. The owner approved the mockups ("queued message mockups look good") and, with
wake-orch, took the recommendation on every open question:

1. **Main chat and a team's chat: option A, a pin** (not the line dimmed in place, option B). A line sent to working agents waits in a
   pin above that chat's box and enters the chat where claude read it. It gives one look in a conversation, main chat and a team
   chat, and the chat reads in the order the agents took things up, as a Claude Code transcript does.
2. **Up to six rows, then `+N earlier queued`, bounded by the pane**: a quarter of it, between two and six message rows. The oldest
   fold, never the newest. A short pane gets fewer rows.
3. **The hint `↑ take back · ⌃] send now` whenever a message `↑` can take back is queued**, under the list, in both panes (a lone
   held `/rename` shows its row and no hint, since neither key acts on it). It names two keys already in
   the legend; it is not the armed legend (which stays drawn only while an arm is live).
4. **A two-line message is one row** (as before: newlines joined, cut with `…`).
5. **A line to several agents enters the chat when the first agent reads it**; the pin row (naming the holders while none has) ends
   then, so the line is never in both.
6. **The list sits above the box**, where the conversation's pin always was.
7. **The double-draw (BUG-90) is fixed in the same change**, by the hold: an unread line is not in main chat's memory, so a conversation
   opened later cannot be seeded with it.

Edges decided with it, each held by a test: a line that reached a free agent as well is read at once and drawn now, once; a held
`/rename` and a send-now are drawn at once (and taken out of a conversation's seed while its pin shows them); a take-back frees the
hold once no agent still holds a copy and leaves the `took back` record; an agent that ends or parks, a reattach, a lost frame, a hurry
that writes the words now (the lines it recalls first, except a command), a team chat closing, and a message that disappeared with no
recall asking each **draw the line as sent**, together and in the order sent (claude's read is unknowable, and a line must never be
lost from the chat); a chat's pin shows only what that chat would draw (narrowing, channel); a pane under 11 rows draws no pin, which the
guard test derives. Not built: a taken-back line's mark in the chat (option B's). A failed send write leaves the line in its pin with the
write's own notice, as a conversation's pin does, until a reattach, a lost frame or an end releases it.
Unchanged: the queue's wire (`started`, the `completed` and `Answered` backstops), `↑` and `⌃]`, and everything `recall.go` and
`recallchat.go` decide.

## 2026-12-23 — `/ping`: one signal when an agent starts waiting on you, or an agent's turn ends (the owner's ask; shipped 2026-12-27)

The owner (2026-12-23, "we can try the ping thing", after worrying about three agents spamming him) asked for it as a trial whose videos would decide.
He tried it on one of his own fleets and said it was ready to merge (relayed by wake-orch, 2026-12-27), so it ships as written below. It takes spec §17's
"native notifications" out of the v1 non-goals for this one feature (the spec line says so; Wake still raises no desktop notification itself, the terminal does),
and `deferred.md`'s 2026-08-28 request is its source.

- **A window's first report is its baseline, and a seed is that report** (`NewRoomApp`): a window opened on a fleet with nobody waiting rings for the first block after it; an ask the seed already held is not news.
- **The edge is an agent joining the waiting set, at most one ping a minute** (the owner's 2026-12-23 revision of "the count back at nothing"): an agent
  in `rpc.StateBlocked` on this report that was not on the last (`App.pinged`, `pinger.needYouWords`, the strip's and `⌃X`'s set) rings, naming it and
  counting everyone waiting: `iris needs you`, `kai and 2 more need you`. **The cooldown is `pingCooldown`, 60 s, measured at the event**: one that
  would ring less than that after the last ping for a block rings nothing and is **never rung for later** - no timer, no queue; the first agent to
  start waiting after it rings and counts whoever is still waiting, so a block inside the minute is told by the next ping if one comes. A minute
  because a burst of agents reaching one wall (a team's asks land within seconds) must be one ping, a person away that long has had their ping, and
  a block an hour on must never be inside it. The first rule, "the count back at nothing", failed at fleet size: one agent left waiting silences
  every ping after it, and with 30 agents something always waits, so the feature would read as dead. A block this window saw while focused is in the
  last report's set, so it is never owed later; ping off keeps watching, so turning it on over a waiting agent rings nothing. The window's first
  report (or seed) is the baseline: nothing in it started waiting. `/ping @who`'s ping is not a block and is not held to the cooldown.
- **Only while the window is blurred, and a terminal that reports no focus is never pinged on its own.** Unknown is read as focused, which is the
  2026-11-18 ruling's zero value; the other reading rings in the window being looked at, in every terminal that cannot say. The cost is real:
  Terminal.app and tmux without `focus-events` get no automatic ping, and `/ping @who` is how they reach one. A typed key heals a missed blur
  (`Update`), so it cannot ring behind a window that has the keyboard.
  **Ping reads the blur flag (`windowBlurred`), not `presence`** (#328's away picker and "you left off here"): presence also counts a window idle
  for `awayAfter` as away, and keeps its own times in `noticed`; a ping is for a window that said it lost focus. They read the same `BlurMsg`
  and `FocusMsg` and neither handles a report for the other. A ping that also fired on idle would reach the terminals that report no focus, at the
  cost of ringing a window someone is reading slowly: one change to `pinged`'s gate, not built (`deferred.md`, 2026-12-27).
- **One signal per ping, by terminal, from `cmd/wake/ping.go`:** an OSC 9 notification (`wake: iris needs you`) for iTerm2, Ghostty, cmux, WezTerm
  and Kitty, a bell for everything else, and a bell inside tmux, screen, zellij or an editor's terminal, which keep OSC 9 to themselves (the
  friend's rules, shared as `underAnotherTerminal`, read once from the environment; a Kitty variable that leaked is not enough, nor a `TERM_PROGRAM` that leaked past another terminal's own marker - `ALACRITTY_*`, `VTE_VERSION`, `KONSOLE_VERSION`, `TERMINAL_EMULATOR` get a bell; Kitty is told by `TERM=xterm-kitty`). OSC 9 because one sequence
  covers all five from their own documentation (iTerm2's escape codes, Ghostty's OSC 9 page, Kitty's desktop-notifications page, cmux's
  notifications page, which reads OSC 9, 99 and 777); it has no title, so the text leads with `wake: `. OSC 777 (a title and a body: Ghostty, cmux,
  WezTerm) and Kitty's own OSC 99 are the richer choices if a terminal shows 9 badly, and one line of `pingSequence` each. **Not measured:** the suite
  asserts the bytes on a pty; what each terminal draws is `live-testing.md`'s "A ping". cmux's treatment of a plain bell is not in its docs.
- **`/ping @who` is one ping at the working→idle edge `Fleet.WithStatus` reads for the done line** (`turnInFlight` before, idle now), not at
  `turnDone`: a loop, a subagent or a shell still running does not hold it, and a turn that ended failed or interrupted still ended. It rings focused
  or not (the operator asked by name, and it is the one way a terminal with no focus reports is pinged), is armed by session id, refused for an agent
  not in a turn or with ping off, spent when it rings and forgotten with an agent that parks or ends, and by `/ping off` and a confirmed `⌃Q`, whose interrupts end every turn; `@who /ping` aims it, as `@who /status` does. One report is one write, so a block and an
  ending in the same report are one ping with both facts.
- **On by default, per window, never kept**: a machine file like `friends.json` needs the owner's OK. The words carry the agent's name and nothing
  else (a name sanitised as a title is, `printable`), never a question's text: a notification leaves Wake's window.
- **Never a process or a timer**: the write is a command through the terminal writer, as the title's is; no `osascript`, no notifier.

## 2026-12-27 — a blurred window's heartbeat ticks once a second, and a refocus brings the fast tick back at once (the owner, via wake-orch, item 1 of the battery report)

The ask: the owner read `docs/reports/2026-12-27-battery-and-performance.html` and picked item 1 ("try 1 and 3"): slow the
working animation in a window the terminal says lacks the keyboard. The report measured a busy blurred window at 62.9 → 14.8 mW
with a test hook; this is the shipped form. The pick was to slow it the moment the window loses the keyboard, not after a delay.

- **One ticker, two periods.** `beat()` schedules `shimmerStep` (50 ms, 20 a second) while `App.windowBlurred` is false and
  `blurredBeatStep` (1 s) while it is true. Nothing is added: the same `beating` guard, the same stop when no agent works or
  compacts. A blur needs no code of its own - the fast tick already in flight lands within 50 ms and reschedules at 1 s.
- **Only what the tick draws slows**: the shimmer, the spinner glyph, the compacting bar, the friend's frames, the elapsed
  clock and the API-retry countdown, all of which read the wall clock when drawn (`beat.go`'s header), so a slow tick loses
  frames and never position. Anything a message brings - a frame, a token, an ask, a notice, a report - is drawn when it arrives,
  as Bubble Tea draws after every message.
- **Refocus is instant, and the slow tick is dropped, not waited out.** `Update` captures `windowBlurred` before it heals
  anything and, when the window has the keyboard after the message and lacked it before, `beatRegained` bumps `App.beatGen`,
  clears `beating` and calls `beat()`: a fresh 50 ms tick is scheduled in that Update. The slow tick still asleep carries the old
  generation (`heartbeatMsg.gen`, the pattern `geometrySettledMsg` uses) and is ignored when it lands: one live ticker at any
  time, and a stale timer still asleep (`tea.Tick` cannot be cancelled) costs one `Update` for under a second. It sits in
  `Update`'s seam, not in the `FocusMsg` case, so it covers a report and a typed key that heals a missed one alike; a paste or
  a wheel still heals nothing (the 2026-11-18 ruling, unchanged).
- **Unchanged.** `windowBlurred`'s meaning and its one setter (`withWindowFocus`); the zero value is focused, so a terminal
  that never reports ticks at 20 a second as before; the hand-over (a key starts it, which has healed the window) and the
  emergency exit.
- **Accepted.** A window that is visible but unfocused (a tmux pane, a second monitor) is a blurred one and ticks once a
  second: the pick was the moment the window loses the keyboard. A blurred window's elapsed seconds can skip one now and then,
  since a 1 s timer drifts against the turn's start; a refocus draws the true age at once. The friend steps once a second, not
  every 400 ms.
- **Held by** `internal/ui/beatblur_test.go` (the period per state, the next tick after a blur, the refocus and its stale
  tick, a typed key and a paste, repeated reports, a quiet fleet, a blur and refocus before a tick lands), each
  mutation-checked, and by two tests that guard the design rather than the new code (a frame drawn at once, the clock read
  at draw time), plus the pty `blurtickscreen_unix_test.go` (bytes drawn blurred against focused).

## 2026-12-28 — the manager's sends are its own lines, and a thread holds only what its agent read (the owner, via wake-orch)

The owner, on a reopened main chat (v0.1.23): lines the manager had sent other agents drew as his own, with no sender, and showed in the
thread of an agent that did not exist when they were sent. His words: "The filter should only show messages that the agent has read."
Cause and fix in `bugs.md` (BUG-91). Rulings, and what each reverses:

- **The manager's `send_to_agent` and `send_to_team` stamp the uuid with `rpc.MessageManager`** (the flags byte's last free bit; `cmd/wake/mcp.go`
  mints it per send, so a team send is one send per member). A turn so marked is drawn as the manager's message to the session that holds it,
  `↪ manager → kit`, the line `withSend` draws for the manager's `SendMessage`, live (the replayed turn on the receiver's stream, which
  `fold` used to drop) and restored. It becomes a peer line before any room-send reader sees it, so it is never a room send or a broadcast
  candidate, and the turn it opens is public as it was live - except a message claude took up mid-turn (`Event.Absorbed`), which starts none, so
  the rest of a turn typed in the conversation stays private (an operator's absorbed room send still opens its turn; `deferred.md`). **A team send is N lines**, one per recipient, as its `SendMessage` relays are, and a long one folds at three rows.
- **A broadcast is addressed to the sessions that got it** - reverses 2026-10-21's "a broadcast that reached several sessions stays `""`",
  on the owner's newer word above. Live, the echo's `to` is `joinIDs(r.Targets)` when `@all` or open mode reached several (`""` only when it
  reached none); restored, a proved broadcast - marked or found in two or more transcripts - is addressed to the sessions whose transcripts
  hold it. `focusAdmits` already read `addressedTo`, so an agent spawned later shows none of it, and a team's channel shows it only through a
  member. **What it costs:** a restore knows only the transcripts that came back, so an agent whose history read was dropped whole (it spoke
  since the ask) is left out of its own broadcast's thread; **a lone surviving record of an unmarked send stays unaddressed, as before, so a
  broadcast restored from one record still shows in every thread, an agent spawned later's included** (nothing but recipients in the uuid
  could fix that, and it has no room for them); `to` holds every recipient's id, about 1.8 KB on a 50-agent line, bounded by the room's
  3,000-line cap. **A `⌃]` with an empty box in main chat writes each recalled message again under the same send** (`rpc.SendOf`: a
  new target of it), so the operator's own broadcast still restores as theirs and not as `sender unknown`.
- **A turn no mark vouches for is never drawn as the operator's after the marks began.** The operator's room sends carry Wake's uuid
  from `e4a0a6bb` (committed 2026-09-30 00:38 PDT; first in v0.1.8, tagged 2026-09-30 21:33 PDT = 2026-10-01 04:33 UTC; `git log -S` and
  `git tag --contains`). From the tag (`roomSendsMarkedFrom`, held between the two instants by a test) an unmarked turn found in two or more
  transcripts is not their room send, so `unsigned` draws it `↪ sender unknown → kit, lee` (the sessions that held it), as a peer line addressed
  to them; it still opens its turn, so the replies come back. Before the date the same words were the only evidence a broadcast left and read as it
  always did, addressed to who held them. **What is not proved:** an operator on a Wake older than v0.1.8 after that date, the same words
  pasted by hand into two conversations within five seconds, and a `⌃]` resend of a multi-agent broadcast written by v0.1.9 to v0.1.23 (under a
  plain uuid; new ones keep their send, `sameRoomSend`) would read as unknown - the safe side, since "you" is never claimed without
  proof. `roomSendsMarkedFrom` is the date; `TestAnUnmarkedTurnFromBeforeTheMarkIsStillTheOperators` and its sibling hold both sides of it.
- **Sends the manager made before this change carry no mark**, so they restore as `sender unknown`, not as the manager's. Nothing can say
  otherwise and none is guessed.
- **In a team channel or a team's chat, a manager's message shows only when an agent of that team read it** (found in review; the owner's pick of
  three, via wake-orch, 2026-12-28): a send to a member is in, a team send is in through each member's line, a send to an agent outside the team is
  not. This narrows 2026-10-24's seat for what the manager *sent* alone: its prose, its turn ends and the turns you sent it keep the seat, its
  `SendMessage` relays to outside sessions keep it too, and `@manager` still shows everything it sent. `Room.channelAdmits` is the one place; the
  other options were keeping the seat for these lines (a channel showing the manager's sends to outsiders) and drawing them with no sender id (out of the
  channels, and out of `@manager`'s own thread).
- **Left as it was (`deferred.md`):** a reopened conversation of the receiving agent still reads the manager's message off disk as a
  turn of the operator's.

---

## 2026-12-28 — `/mcp` signs a server in on Wake's own screen, with no terminal handed over (the owner, via wake-orch; mockups approved the same day)

The owner's ask (2026-12-26): sign in as Claude Code's own `/mcp` does, without leaving Wake. His picks from the mockups
(real renders of the real binary with a throwaway prototype, 2026-12-28): a 2-second check while the page is open, a page that says plainly that a denial in the
browser does not come back, the menu closing on the one `Signed in and connected to X.` line, `⌃C` on the page cancelling the wait
without parking anyone, and the paste box kept.

- **Authenticate is the session's own request, not a child process.** `mcp_authenticate` answers with the address, `mcp_oauth_callback_url`
  takes a pasted redirect address, `mcp_clear_auth` signs out (`docs/superpowers/notes/2026-12-28-mcp-signin-findings.md`). All three are
  undocumented (the Agent SDK's types list none) and seen on 2.1.358 only; an unsupported subtype comes back as claude's own
  `Unsupported control request subtype: …`, which the page shows verbatim. Decoded in `core/control.go` (the airlock), where the address
  is **untrusted text** - an MCP server's own metadata - and leaves only as a printable-ASCII http(s) address with a host
  (`webAddress`), then drawn and handed to the opener as one argv element (`openurl.go`, a web fence beside `/prs`'s GitHub one).
- **A ruled exception to "no poll where a wait will do".** A headless claude sends no frame when a sign-in finishes or fails; the only
  sign is `mcp_status` turning `connected`. So the sign-in page, and only while it is up, asks that one agent for its servers every
  `mcpSignInEvery` (2 s) until the server is connected, `mcpSignInLimit` (5 min, `claude mcp login`'s own limit) or `esc`/`⌃C`: at most
  149 asks per attempt (the 150th tick is the limit, and asks nothing), no model turn, one at a time (the next tick waits for the last answer), chained from one tick and stopped by the
  page leaving (a tick carries its page's generation, so a stale one does nothing). The alternative the owner declined was a `↵` "I
  approved it, check now" with no timer.
- **A denial is not reported, so the page says so** (`A sign-in you deny in the browser does not come back here: esc stops waiting.`):
  the old route printed claude's reason, this one cannot. Likewise `esc` cannot cancel what claude started (no cancel request exists,
  and each call leaves a listener until the process ends), so the page it returns to says a later approval still signs in.
- **Re-authenticate on a connected server signs it out first.** A connected server has no change of state to show a sign-in
  finishing, so it is `mcp_clear_auth` then `mcp_authenticate` (`MCPMenu.ThenSignIn`). A failed server signs straight in. Untested
  live (`live-testing.md`).
- **Clear authentication reconnects nothing now.** The session reads the server as needing sign-in the moment it is cleared (probed);
  `claude mcp logout` ran in another process, which is why a reconnect was owed. Another agent keeps the token it holds until it next
  reconnects, as before.
- **A finished sign-in still reconnects the fleet** (ruling 3 of 2026-09-24): the asking agent connected itself (the check saw it), so the
  sweep asks every other live agent for its servers and reconnects the ones stuck on that server. A pasted address is followed by one
  reconnect of the asking agent, since an accepted paste stores the token but connects nothing.
- **What this deletes:** `cmd/wake/handover.go` and the kill switch's pause (a cancellable pump read, cooked mode, muted signals,
  `exitAfterHandOver`), `ui.HandOver`, `mcpSignedIn` and the repaints that followed it (the friends' images, the title, XTSHIFTESCAPE), and
  the `claude mcp login`/`logout` argv. **The bug PR #332 fixes (BUG-86 there: the window losing its mouse reports after a sign-in) goes with it**: it was Bubble
  Tea's `ReleaseTerminal` inside `tea.Exec`, which no longer runs; `TestAuthenticateSignsInOnWakesOwnScreen` reads the terminal's mouse
  mode before and after instead.
- **Not proved by a real claude.** A real sign-in stores a token in the operator's keychain and a real claude under a scratch `HOME` is
  banned (2026-12-26), so the suite and the videos run a scripted agent that answers in the recorded shapes; the fixtures are reconstructed
  and say so. The first real run is `live-testing.md`'s, on the owner's word.

## 2026-12-29 — a typed `@manager` is marked direct on the wire, so a restore draws its mention (the owner's rule via wake-orch: QA findings are fixed before the release; BUG-94)

- A room send to the manager by name now carries `rpc.MessageDirect` beside `MessageSolo` (`roomRoute.viaService`); no new flag bit, and a turn sent before it has no mark and restores bare.

## 2026-12-30 — `--check-paste` shows what a terminal sends for a pasted image, and `⌘V` is never mapped to `⌃V` (the owner's ask via wake-orch, from a coworker who could not paste an image)

The owner's words (2026-12-30): "Command-V works for me in cmux but also should work in the terminal. If we need to include that in the setup wizard or whatever the terminal setup thing is we have, please do that." A coworker, likely in Terminal.app, could not paste a copied image; the owner uses cmux, which turns one into a temp-file path that the drop path reads.

- **What `⌘V` can be, per terminal, is not known, and no terminal here could be driven to find out.** An image pasted with `⌘V` reaches Wake in one of three shapes: the terminal pastes the file's path (cmux: recorded 2026-08-28; Wake attaches it), it sends an empty bracketed paste (Bubble Tea delivers `KeyMsg{Paste:true}` with no runes; nothing shown sends one, and Claude Code's own docs list `⌘V` for image paste only on iTerm2), or it sends nothing, in which case Wake cannot see the key at all. Terminal.app owns `⌘V` as its Edit > Paste item, so it is the third (a guess, from the coworker's report and Apple's menus, unconfirmed). So where nothing arrives, the only key Wake can read is `⌃V`.
- **`--check-paste` is the answer to "which?"**: `wake setup-terminal --check-paste` asks for `⌘V` with an image copied and then `⌃V`, keeps everything that arrives for each (a terminal that sends a path and the `⌃V` byte shows both, which PR #344's notes say nobody knew), and reports it with what Wake does with it. It reads no clipboard and writes no config, and runs by itself like `--check-clicks`. It is `internal/termsetup`'s `PasteProbe` and `PasteReport` and `cmd/wake/pastecheck.go`'s program, through `armKillSwitch` so it reads main chat's bytes. A path is named a path by `ui.PastesAnImagePath`, which is the drop's own rule. `buildReadsClipboardImages` was false until #344's reader joined the batch (see the addendum below): the build could not read an image off the clipboard, so a ⌃V that arrived was ticked only where one reads the clipboard, and the report said it pastes text only. **A tick means the paste attaches an image in this build** (`termsetup.attaches`: the same words under ⌘V and ⌃V get the same mark, so an image's path under ⌃V, which is how macOS terminals have answered it, is a tick and the way), judged by the path's shape as the drop first does, and a step the person never reached (they pressed `q` first) is `- not checked`, never "nothing arrived". "Nothing arrived" says so only as far as the check knows (↵ is both "I tried" and "skip"): `if you pasted, …`. The live screen ticks and crosses nothing, since the report is what judges. A run of characters typed into the check (one key is not one: a stray `n` says nothing) is what an unbracketed paste is (GNU screen strips the mode), told as `typed characters`: Wake types them into the draft. A path pasted without brackets that holds a line break would move the check on, which a terminal that does not bracket cannot be asked not to do. The two checks share `runCheck` and `multiplexerNote` (`cmd/wake/checkprogram.go`); the paste check asks for no Shift-clicks, but `handBack` still writes `CSI > 0 s` at its end, as main chat's exit does, which gives the terminal its own default back and sets nothing.
- **Why `setup-terminal` never maps `⌘V` to `⌃V` (rejected; do not retry).** Every terminal that can send a byte for a key can do it only for the whole terminal: Ghostty's `keybind = super+v=text:\x16`, Kitty's `map cmd+v send_text all \x16`, iTerm2's key mapping and the rest replace `⌘V` for every program in it. In a shell `⌃V` is quoted-insert (zsh and bash), so `⌘V` would stop pasting text there and put the next key in literally. None can be scoped to Wake (WezTerm's Lua might, by foreground process: unchecked), and Terminal.app's Edit > Paste is a menu command a profile's key map does not reach (a guess). So `⌘V` stays the terminal's paste, `⌃V` is Wake's, and the check says which of them works.
- **Terminal.app's printed steps gain the Option-as-Meta setting** (`Terminal > Settings > Profiles > Keyboard > Use Option as Meta key`): `⌥↵` (a newline) and `⌥↑`/`⌥↓` (earlier prompts) arrive only with it, as `live-testing.md` already said and the steps did not. **Its "no way to send a custom byte sequence" line is left as it was**: Apple's Keyboard pane has an editable key list whose entries are stored as raw escape strings, so the line is probably wrong in part, but whether `⇧Return` or `⌘←`/`⌘→` can be mapped there is unconfirmed, and nothing is changed until someone at a Terminal.app says.
- **The tmux warning names its prefix and `focus-events`**: tmux's default prefix is `⌃B`, which is Wake's open-below key (`⌃B ⌃B`, tmux's `send-prefix`, sends one through), and its focus reports reach a program only with `set -g focus-events on` (the caret and accent in a window left, and `/ping`'s automatic ring, need them). An earlier draft said clicks need `set -g mouse on`; that is not shown and is not said.
- **Not built, and why**: reading an empty bracketed paste as an image paste (no terminal is shown to send one, and it needs a clipboard reader), and saying "paste with `⌃V`" in the first-run notice and at the end of `setup-terminal` (false without one: built 2026-12-30, see the addendum below).

### Addendum, 2026-12-30: #344's reader is in, so the check asks the machine, and `setup-terminal` says how to paste an image

- `buildReadsClipboardImages` is gone. Whether ⌃V can read an image is a fact about the machine, not the build (a Mac has `osascript`; Linux needs `wl-paste` or `xclip` and the display it serves), so `ui.ClipboardImageReadable` asks, running nothing and reading nothing, by the tests the reader itself makes first. Where it is false the report says "Wake has no way to read an image off this machine's clipboard (on Linux it needs wl-clipboard or xclip and a display), so ⌃V pastes text only". A terminal that sends a path and the ⌃V byte for one ⌘V is said to attach the image once, which is #344's twin guard (`pasteTwinWindow`, a second).
- **The words, per the owner's answer**: `setup-terminal` ends with `PasteNote` (⌘V does it where the terminal turns the image into a file path, cmux does; otherwise, paste an image with Ctrl+V; `--check-paste` shows what a terminal sends), and the first-run notice says "paste an image with Ctrl+V". **Both say it only where `ClipboardImageReadable` is true**: on a machine where Wake cannot read an image (Linux over ssh with no display, or without `wl-paste` and `xclip`) the note says Ctrl+V cannot read one there and the notice keeps its old aside, since Ctrl+V would only paste text. Not for an undo or a check, which have their own say. The notice row is cut at the window's width, so in an 80-column window the Ctrl+V aside is cut (the Ctrl+J aside before it already was); the note at the end of the verb carries it in full. The note does not say ⌘V works *only* where a path is pasted: no terminal was shown to send an empty paste, but none was shown not to.
- **VS Code's printed steps (and so Cursor's, which Wake detects as VS Code) gain `"terminal.integrated.macOptionIsMeta": true`**, with the sentence about ⌥↵ and ⌥↑/⌥↓: the setting is false by default in VS Code 1.149.0 and Cursor 3.36.4, read from each app's own settings schema. Whether ⌥↵ then arrives is the owner's check (`live-testing.md`, to come).
- Not here: reading an empty bracketed paste as an image paste (no terminal is shown to send one) and the live-testing items from the audit, which follow the live checks.
- **Known and not changed here (the reader's, #344's):** `ClipboardImageReadable` is true over ssh to a Mac, where `osascript` would read the remote Mac's pasteboard and not the one the person copied to; a stale `DISPLAY` with `xclip` installed is true too and fails at the press. The check inherits what the reader does; ⌃V itself still says what went wrong.

## 2026-12-30 — a screen selection belongs to the surface it began in (the owner's report via wake-orch; BUG-124)

- **The ruling:** a drag over chrome never leaves the pane, the sidebar or the strip band its press landed in. The report: a drag over the `/mcp` sign-in
  link, wrapped over six rows, highlighted every row between its ends across the whole frame, main chat in the next pane included. Nothing earlier
  said a screen selection may cross panes: `screensel.go` was a stream from the press cell to the release cell over the frame, chosen so that every
  surface is selectable "without a geometry mapper per surface" (its header), not so that one drag could span two.
- **One rect, set at the press:** `selection.within` (columns and rows) comes from `App.screenSpan`, the lookup double- and triple-click already
  made for their word or row, now the only one. Rows as well as columns: columns alone would let a drag begun in a pane run down into the strip,
  cut to the pane's width. The strip and notice rows run edge to edge, as the press there always took them. The head is clamped into the rect on
  the pointer's own column; `marked.covers` cuts every row to it, so the overlay and the copy cannot disagree. A sidebar's rect leaves out the divider glyph
  that is its first cell (the roster) or last (the workspaces sidebar), as a pane's leaves out the divider after it. The transcript and query-box
  selections (`pane`, `clampedTo`) and the sidebar agent-row drag are not screen selections and are unchanged.
- **A wrapped link copies as one line** (`rejoinLinks`): the one place the screen selection no longer copies exactly as drawn (the 2026-09 entry above).
  A run of rows is one link when its first row is a lone `scheme://` token that fills its box, each later row is one space-free token at the same
  column, and each but the last fills the box; its walls and pad are dropped and its rows join with nothing. Prose, a rule pair, a table and a link
  short of the wall copy as drawn (`linkrows_test.go`).
- **Rejected:** (a) the sign-in page declaring its link rows - it needs the frame-to-view geometry mapper the screen selection exists to avoid, and
  covers no other wrapped link; (b) joining any full-width space-free rows - two `─` rule rows would join; (c) a head row that may open with words
  before the link - it widens the ambiguity below for a page that never draws one (a word wrap puts a link too long for its row on a row of its own).
- **The cost:** a link that ends exactly at the wall, followed by a space-free row starting at the same column, cannot be told from a wrapped one by
  reading the frame, and joins. On the sign-in page a blank row follows the link.
- **A drag that leaves its surface stays a drag.** Clamped back onto the cell it began on it would read as a click (`selection.empty`) and, from a roster
  header or a dispatch row, pick the channel or open the agent; `extendScreenSelection` marks it `span`, so the release copies that cell and clicks nothing.

## 2026-12-30 — agents pin a note above the operator's box with `wake pin`; the fleet note names two verbs (the owner, via wake-orch; option A of the mockups)

The owner liked the mockups of a pinned message bar ("a flag in the status bar of the agent on the right side; the chat shows the pins of the
agents in the chat; a DM only its agent's; a team's chat all of its team's") and, asked how an agent should pin, picked option A: "ok try option a
for the pin for now". An agent runs `wake pin "<text>"` through its own Bash tool; `wake pin --clear` takes its own down.

- **The fleet note's rule changed** (it said, since 2026-10-10, that the note "names no other `wake` verb and starts no turn"). It now names two:
  `status`, which reads, and `pin`, which writes one note. It still starts no turn. The line's limits (500 characters, three pins) are
  `rpc.MaxPinRunes` and `rpc.MaxPinsPerAgent` put into the text, never a copy of them (`TestTheFleetNoteTeachesWakePin`,
  `TestTheFleetNoteNamesNoWakeVerbButStatusAndPin`). The note still holds an id, fenced tokens and now one fixed sentence about a verb - no free text.
- **Who pinned is a claim, as every frame's is.** `startAgent` puts `WAKE_SESSION_ID=<the id the row is filed under>` in the agent's environment,
  replacing whatever was inherited, and `wake pin` sends it. The socket has no caller auth, so another process on this machine can name any agent -
  the exposure `wake stop` already has, which the fleet note's header has recorded since 2026-10-10. **It is the first surface that draws
  agent-written text under an agent's name**, so a false claim misattributes a note in the operator's own chrome: an agent can run
  `WAKE_SESSION_ID=<another's id> wake pin …` (ids are what `wake status` prints, which the fleet note points every agent to), and a
  `FrameUnpin` names no identity at all. Recorded, not hardened (wake-orch approved the claim model in the plan): reading the peer's pid off
  the socket and walking up to an agent's process group would, and nothing in the tree does it today. There is no rate limit either: a
  note identical to one the agent holds is nothing, but each distinct one is a report and a chat line, next to the event stream the same
  agent already produces.
- **Two frames, no new `Frame` field** (`rpc.FramePin`, `FrameUnpin`: `Text` is the note, or a pin's id on an unpin, which names nothing for all of the
  agent's own). Pins ride the report as `rpc.Status.Pins`, **not as a `SessionStatus` field**: they are agent-authored text, the manager's tools read
  sessions, and none of them may carry one (`TestNoManagerToolShowsAPin`). The three reflective guards over `SessionStatus` stay untouched.
- **The daemon refuses** an unknown session, the manager (it has no shell to run the verb from, and its verdict for both frames is argued in
  `cmd/wake/mcpguard_test.go`), a parked or ended agent, and a note with no words. It keeps three pins per agent (a fourth replaces the oldest;
  the same note twice is one and pushes no report). A dismissal of a pin that is gone is accepted, so two windows dismissing at once raise nothing.
- **Pins are memory only**: nothing in the park book, `parkready.json` or the roster. A ⌃C park keeps an agent's pins; a wake that files it under
  the id it came back as (after a `/clear`) moves them; **an ending takes them down** - the owner's pick was "no expiry", and this narrows it for one
  reason: an ended agent's row leaves the report after the last 32 endings, and a pin with no name, colour or team left to scope or draw it by could
  say nothing of who wrote it. `⌃Q` and reopen, and a daemon restart, start with none.
- **What a pane shows is a scope**, asked of the room's own predicate (`Room.admits` over a prose line of the agent's): a conversation its agent's pins,
  a team's chat its members', main chat everyone's, and a channel or a lone `@name` narrows them as it narrows lines. The newest pin is a box in its
  agent's colour, up to three older ones strips, the rest `⚑ +N more`; a note over three lines is cut with `… +N lines` and a click opens it whole in
  this window. The bar takes the rows the pane has spare once its box, queue and any card or completion menu are counted, never more than a third of
  the pane, and **none under `pinMinPane` (11) rows**, where the strip says `⚑ N pinned` instead - so it yields to a growing draft and a card and
  never makes a frame taller (`TestNoPaneDrawsTallerBecauseOfItsBar`). Its rows are kept in `pinMemo`, keyed on the pins, the note's hash, the width,
  the rows and the colours, so a heartbeat frame lays out nothing; with nothing pinned nothing is scanned.
- **Dismissal is the operator's and fleet-wide**: a click on a pin's `✕`, or `/unpin` (the newest pin the pane shows) and `/unpin all`. A click is a press and a release in one cell of the left button, and **a repeated click never dismisses**: the first one's pin has gone and the strips below have moved up under the pointer, so the second would take down a pin nobody aimed at (the adversarial review's finding). **Not a key**:
  ⌃G was drawn in the mockups, and is Claude Code's external-editor key, which the reflex fires mid-draft - a fleet-wide dismissal with no undo does
  not belong on a reflex key even with a gate, so there is no key and no legend or keymap change (wake-orch's ruling the same day).
- **The sidebar row wears `⚑` while its agent has a pin**, after the name and the unread badge and before every figure, cut whole when the row has
  no room. Main chat and a team's chat draw one muted `⚑ maya pinned: …` line when a report brings a pin the window has not seen (the first report
  is the baseline); live only, never restored from a transcript.
- **Option C, rejected**: claude's own `PushNotification` with a `pin:` prefix would have used no verb and no environment variable. Probed live on
  2.1.358 (eleven short Sonnet 5.5 calls under the real HOME, transcripts deleted): `SendUserMessage`, which `--brief` was said to enable, is not in
  the tool list at all; `PushNotification` is deferred (a `ToolSearch` first), takes `message` (a line under 200 characters) and an optional
  `status:"proactive"`, runs headless with no permission ask, and is used unprompted for "tell me when you're done", so every call cannot be a pin;
  a `pin: ` prefix told pins from ordinary use in a small sample (2 of 2 and 2 of 2) and is a convention the model could drop. Its costs: a
  200-character cap, a phone push under Remote Control, and a tool that is not in `claude --help`.
- **Proved live** (one real Sonnet 5.5 low-effort agent on a scratch daemon, real HOME, twice - with `CLAUDE_CODE_SAFE_MODE=1` and without): told the
  operator must see a blocker, it ran `wake pin "…"` from the fleet note alone, **auto mode raised no permission request**, the verb answered `pinned`
  and the report carried the pin within a second. Told it was away and wanted to notice the end, it used its own `PushNotification` and did not pin.
  Not proved: a Bash call in a mode other than `auto`, which Wake never starts an agent in.
- **Not in this change**: an operator `/pin`, a manager tool to pin (it would be a `pin_message` on its MCP, with its own verdict), persistence,
  and a pin on the board's tiles.


## 2027-01-01 — `⌃E` in main chat and team chats takes three presses: replies, then messages between agents, then fold (the owner, via wake-orch)

The owner's words: "CTRL E SHOULD HAVE TWO MODES, ONE THAT EXPANDS AGENT TO AGENT MESSAGES (SECOND E ALONG WITH OTHER MESSAGE) AND FIRST
CTRL E DOES JUST MESSAGES THAT AGENTS OUTPUT TO USER". Until then one `Room.expandAll` bool opened every fold at once and a second press
folded them all.

- **Three presses.** The first opens what agents said to the operator; the second opens the messages agents sent each other too, so
  everything is open; the third folds everything and drops what a click opened, as the second press did. A click still opens one line, and
  the reader's place survives it. A card's description still comes before all of this; `/groupchat-fold off` still means `⌃E` does nothing.
- **One state, one table.** `Room.step` (`expandStep`: folded, replies, all) replaces the bool, and `foldOpensAt` says which step opens a
  kind of fold. `cycleExpand`, the render of every held line, a line arriving under a step and a pointer's key words all read that table,
  so none of them can disagree. An event past the press that opens its kind lands open; one before it lands folded.
- **Strictly three.** The second press opens nothing in a room with no peer fold held (it still returns the reader to the newest line, as every
  ⌃E does). A cycle whose length depends on what is held would need a scan of every held line on a keypress, and a press that sometimes skips a
  step is the one the reader cannot predict (wake-orch's pick, 2027-01-01).
- **A `!cmd`'s output opens on the first press**: it is the operator's own command's output, not a message between agents, so the second press
  stays "messages between agents". One line in `foldOpensAt` moves it.
- **The words.** A peer message's pointer in main chat and team chats reads `⤷ +N lines · 2nd ⌃E or click to expand` - the second press of the
  cycle, where "⌃E twice" is wrong after one press. Read after the first press it means one more press; the pointer does not know the step, and
  threading it down to the draw would make the words track the room (`⌃E again` at step one) at the cost of the step in every block's arguments.
  A reply's and a bang's pointer stay `⌃E or click to expand`; a conversation's peer message keeps `⌃E or click to expand`, since a conversation
  was unchanged at first (it is not, below). `peerFoldFormat` takes the key as an argument, and every pointer's key comes from `foldOpensAt`
  through `expandCycle.keyFor`.
- **A conversation was left unchanged at first**, `DM.expanded` still one flag over tool results and peer messages, until the owner said
  whether it takes the same steps; the addendum below is his answer and supersedes this line and the `Room.expandAll` wording above.

### Addendum, 2027-01-01: a conversation takes the same three presses, with tool output last (the owner, via wake-orch)

The owner's words: "it should be ctrl E (1) to expand agent messages to me. ctrl E (2) to open agent to agent message. and the another for
also tool output i think. fix the broken test and everything in this pr". One order everywhere: what agents said to the operator, then
messages between agents, then tool output; a press past the last folds it all.

- **One type, one table, a cycle per pane.** `expandStep` (folded, replies, peers, tools) is `Room.step` and now `DM.step`, replacing
  `DM.expanded`; `foldOpensAt` maps each kind to its step (a reply and a `!cmd`'s output to replies, a peer message and a conversation's own
  `SendMessage` to peers, a tool result and a folded tool run to tools); a pane's `expandCycle` lists the steps it walks. Main chat and team
  chats walk folded, replies, peers - they draw no tool output. A conversation walks folded, peers, tools - it folds no replies. The
  cycle is chosen by pane type, never by scanning what a pane holds, so the strict three presses of the room hold in a conversation too.
- **What read `DM.expanded`, and what it does now.** `expandedTool` (a result's fold, and a peer message's, by click key) became
  `DM.opens(ev, key)`: the step reached the event's kind, or a click opened it. `expandedRun` (a folded run of tool calls, in
  `renderAll` and the live `drawFold`) reads the step through the run's own event. The one nil-call result path reads the step directly.
  A board tile's DM has a step of its own that nothing presses, so tiles stay folded. A subagent's frames are drawn only in its own view,
  in the same pane and under the same `DM.step` (`appendForwarded`, `Viewing`); that view folds nothing but tool output - a subagent's send is
  no peer fold (`sentOf`) and none of its frames is a peer message - so it walks `subagentCycle` (folded, tools) and its first ⌃E opens its
  results, with the plain `⌃E` in their pointer. `expandCycle.next` is "the first step this pane walks past the current one", so a view opened
  at the step its conversation took (peers, which it does not walk) goes on to tools rather than folding with nothing drawn. The `/workflows` agent view keeps its own `Expanded` flag
  and key and reads no step.
- **Pointers follow the table.** A pane's first press is named `⌃E` and its second `2nd ⌃E` (`expandCycle.key`): in a conversation a peer
  message says `⌃E or click to expand` and a tool result's and a rollup's say `(2nd ⌃E to expand)`; in the room a peer message says `2nd ⌃E`.
  The legend and `/wake-help` line says it per pane. The detach hint now says ⌃E expands what is folded, not a tool result.
- **Unchanged.** A click opens one fold; a question card's description comes before all of this; the reader follows the newest line after a
  press; `/groupchat-fold off` still makes the room's ⌃E do nothing (a conversation has no such switch).

## 2027-01-01 — a reopened compacted conversation, and main chat, show what was said before the compaction (the owner's yes via wake-orch; follows BUG-125)

- **The ruling.** Asked whether a reopened agent should bring back what was said before a `/compact`, the owner said yes, for the conversation and for
  main chat. Until then a reopen read back only from the compaction's boundary on: BUG-125 left that as it was (its "Not changed"), and no ruling held
  it on purpose.
- **One reconstruction, read two ways.** `core.ActiveBranch` follows a boundary's `logicalParentUuid` on the walk back as it does on the walk forward,
  and returns a `core.Branch`: `Live` is the whole live path across every compaction on it, `Summarized` the part of it before the newest boundary.
  History and the room's restore read `Live`; the rewind picker reads `Branch.Rewindable` (live and not summarized), which is exactly the set it had
  before, so `RewindTargets` and the tip a rewind declares did not move. The boundary itself and the summary after it are not summarized, so the
  picker still offers the summary and `Compacted` (BUG-103's deferral). No second walk, no new reader of the file.
- **Order** is the file's: the turns before, the summary, `Compacted`, the turns after. A rewound-away turn stays out, before the compaction or after it.
- **Bounds unchanged.** A reopen is still the newest 400 events under 4 MB, paged back by record cursor (`FrameHistory`'s `before`), so a long history
  before a compaction comes in pages and is never loaded whole; the conversation's 3,000-event retention is untouched. The room still asks one
  newest-400 tail per agent: for a compacted agent that tail can now hold turns from before the compaction where it held only the ones after, and a
  session with many turns after it still restores its newest. The room's trim, its `/clear` watermark and `internal/ui` did not change. A fork's
  copy of a compacted source is left out of the room as every copy is (`inheritedBy` reads every uuid of the source's file) and drawn in the fork's
  own conversation.
- **What it costs.** Memory and the reply stay bounded, but the work grows: a line before the boundary used to be off the branch and skipped without
  being decoded, and is now decoded on every read and every page back (each starts at byte 0), as any line of an uncompacted conversation of that size
  is. The code review measured a synthetic 99 MB transcript, 20,000 turns before the boundary, at 5.7-6.4 s and 880 MB allocated, against 1.5-1.7 s and
  237 MB with no link; main chat asks once per live agent. A cheaper read (decoding only the lines that can land in the tail) is not done here.
- **Not covered.** A boundary that names a record written after it (claude 2.1.278, .283 and .303) makes no link, as in BUG-125, so such a session reads
  back from its boundary. Whether claude refuses a rewind to a message from before a compaction (QA's reading, `target not found`) is unprobed; the
  picker keeps to the boundary either way, and offering those prompts would be a separate ask of the owner. Which leaf claude writes when a rewind is
  to the compaction's own summary (the picker offers it) is not recorded either.
- **Held by** `internal/daemon/historycompact_test.go` (the conversation and the room's reply, a compaction alone and a rewind then one; a rewind
  after one; 837 turns paged back and tiled; the room's newest-400 tail; a fork; the picker's uuids and tip pinned) and
  `internal/core/activebranchcompact_test.go` (the `Live`/`Summarized` split over two compactions, a rewind after one, a rewind to the first prompt, a
  name that matches nothing, a name that is a sibling branch written later). Each arm was mutation-checked red: the link not followed, `Summarized`
  left empty, a dead branch let in, the boundary counted as summarized, a later-naming boundary linked (on both walks, and on the walk back alone),
  history reading the picker's set, the picker's prompt targets reading `Live`. One the tests cannot tell: `localCommandTip` reading `Live`, since the
  summary is always a target and comes after any local command before the boundary.
