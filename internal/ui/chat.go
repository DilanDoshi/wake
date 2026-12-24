package ui

// The room: the group conversation, and the pane you return to.
//
// It is the DM's shape with a different filter and a different attribution.
// The transcript, the chunked backing and the width contract are all shared
// rather than reimplemented - a second scrollback here would be the parallel
// implementation this project forbids, and it would be the *expensive* kind,
// since transcript exists because rebuilding a conversation per event was
// 11.3ms of an 11.5ms append at 4,000 events.
//
// Room and DM are peers. The brief's body called the room the primary surface
// and its amendment supersedes that: thinking *with* an agent is a DM, open
// and persistent; *supervising* agents is the room. So the room is the pane
// you return to rather than the one you stare at, and nothing here assumes it
// owns the screen.

import (
	"cmp"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
)

// roomTitle heads the pane. It names the surface rather than an agent, which
// is the one visible difference from the DM's header.
const (
	roomTitle            = "main chat"
	chatTitle            = "group chat" // a team's own chat, beside the main one
	channelSep           = " / "        // between main chat and the team the roster picked
	chatTitleSep         = " · "        // between the title and the team a team chat is locked to
	roomReclaimedHistory = "… older chat history reclaimed"
)

// Room is the group conversation.
//
// Its methods take value receivers and return a new Room, so a caller holding
// an older copy keeps the transcript and the scroll position it had.
type Room struct {
	// writing titles the composer while it holds an answer rather than a
	// message. Set for the draw; see WithWriting.
	writing string

	// said is what has been drawn, paired with who was speaking at the time.
	// The pairing is stored rather than re-derived on a re-wrap: an agent's
	// label changes when it changes branch, and re-deriving would silently
	// rewrite the attribution on every line of history at the next resize.
	said chunked[roomLine]
	tr   transcript

	// nextLineID gives every event block a stable identity across a Before
	// rebuild. lineMoves is the one-update translation that rebuild produced;
	// App.withRoom consumes and clears it when reconciling a selection.
	nextLineID uint64
	lineMoves  roomLineMoves

	// reclaimed is sticky once the combined history/live sequence has crossed
	// its cap. It keeps one fixed boundary at the oldest retained position.
	reclaimed bool

	// hist is how many of said's leading lines came out of a transcript rather
	// than off the socket. Before merges into exactly that range and leaves the
	// rest alone, which is what makes a session resumed an hour in land among
	// the history instead of under the newest thing anybody said.
	hist int

	// raw is every restored line, in time order and before the broadcast rule
	// has run - so said's leading `hist` lines are collapseBroadcasts(raw).
	//
	// Kept because the rule needs to see **several transcripts** and the daemon
	// answers **one per frame**: a copy of a broadcast arrives in its own reply,
	// so a collapse applied to each batch as it lands can never see a second
	// session and drops every restored turn you typed. Re-derived from raw on
	// each batch instead, which is also what makes the rule independent of the
	// order the replies happen to arrive in.
	raw []roomLine

	// expandAll is ⌃E's global toggle: while it is set, every response the room
	// would collapse into a pointer draws its full render instead. It is the
	// room learning the DM's ⌃E - expand-everything, then a second press
	// hides-everything, which is why toggling it off also drops the per-line
	// opens below (see toggleExpandAll). A bool rather than the DM's key, and it
	// survives a Before rebuild because it is not keyed on a block id.
	expandAll bool

	// expanded is the set of collapsed responses a click has opened one at a
	// time, keyed on roomLine.id. A line draws full while expandAll is set or
	// its id is here; a click flips one entry (toggleLine). Copied on write, so
	// a Room handed around by value cannot mutate a copy's opens. Keyed on the
	// block id rather than a position so it is stable across a re-wrap; a Before
	// that re-derives ids may drop an entry, which re-collapses that one line -
	// rare, and never wrong, the way the DM's per-item opens are transient.
	expanded map[uint64]bool

	// typedIn is the channel the operator typed each of their own lines in, by
	// roomLine.id, for those typed in one; see appendUser (roomchannel.go).
	typedIn map[uint64]string

	// runs is each agent's open run of resume lines, the one a repeated resume
	// folds into, and counts is how many resumes each head line stands for, by
	// roomLine.id. See roomresumefold.go.
	runs   resumeRuns
	counts map[uint64]int

	// notes is how each live resume's head is told, by roomLine.id, kept with counts.
	notes map[uint64]resumeNote

	composer Composer
	width    int
	height   int

	// bar is the info line drawn between the box and the legend, and barFrom is
	// what it was last rendered from. Unlike a DM's, the room has no agent of
	// its own - App.withRoomBar resolves the one the composer is addressing (the
	// manager, or a lone @name) and hands it here, cached so the filesystem read
	// statusBar does stays off the draw loop. Empty draws no bar - an empty room
	// has nobody to draw one for.
	bar     string
	barFrom barKey

	// sel is the selection the room is being drawn with, set for the draw by
	// App.roomPane and not held - App owns the one selection, and a copy kept
	// here would go stale against it.
	sel marked

	// csel is a selection taken inside the query box rather than the transcript,
	// set for the draw the same way. At most one of sel and csel is non-empty.
	csel marked

	// beat is the working line for the fleet, set for the draw by App.roomFor
	// the way sel and the composer's mode are: it is a fact about the *fleet*
	// and the room has no roster of its own. See roomWorkingLine.
	beat string

	// focus narrows the transcript to one thread, an agent's or a team's (the
	// key joinIDs makes of its members); "" is the unfocused room. focusName
	// rides with it - the header needs the focused agent's or team's name.
	// Persistent, not draw-only: every render path (a width re-wrap, a history
	// merge) must apply the same filter, and a hidden line stays in said at
	// rows == 0. See roomfocus.go and WithFocus.
	focus     string
	focusName string

	// narrowed is whether the room is currently narrowing to focus, and
	// narrowDefault is the state a freshly resolved target starts in. The two
	// exist because ⌃A overrides the default per target: effectiveFocus is focus
	// only while narrowed, so the whole filter is off when narrowed is false even
	// with a target resolved. narrowDefault defaults on (NewRoom); /groupchat-filter
	// flips it. See roomfilter.go.
	narrowed      bool
	narrowDefault bool

	// channel is the team picked in the roster, "" for all, and channelKey its
	// thread: the room's base, which a focus narrows within. See roomchannel.go.
	channel, channelKey string

	// chat is the team this room is the locked chat of, "" for the room itself.
	// It titles the pane and drops the logo banner, which the room alone opens
	// with. See teamchat.go.
	chat string

	// menu is everything pinned between the transcript and the composer - the
	// picker and the completion menu (App.menuBlock; a DM's carries its card too,
	// the room's never does) - handed over
	// whole by App.roomPane and clipped here (see menuRows).
	//
	// Held rather than pinned above the pane because all three belong *next to
	// what is being typed*: through App.paneChrome they went above the
	// transcript, most of a pane away from the draft. Below the transcript they
	// also stop being rows mouse.go's startSelection has to know about.
	menu string

	// clearedAt is when /clear last emptied this room, or the time of the newest
	// restored line a trim dropped: restored history no newer than it stays out.
	// earlier is ↑'s prompts from before the clear. See roomclear.go. trimmed is
	// how many messages the room has dropped to stay small and not yet said so.
	// See roomtrim.go.
	clearedAt time.Time
	earlier   []string
	trimmed   int

	// chrome is what chromeHeight returned when the transcript was last sized,
	// which is DM.chrome's rule read for this pane.
	//
	// The room's chrome moves for two reasons the DM's does not, and neither is
	// a resize: the composer grows a row per line of the draft, on a keystroke
	// that sizes no pane, and the working line appears the moment an agent
	// starts a turn. So the transcript stayed laid out for the box's old height
	// and the pane drew past the height it was given, which App.View cuts off
	// the bottom of the frame - the awareness strip and the notice row first,
	// the box's own last rows after them.
	chrome int
	stamps stampStyle // whether a head wears the time, and where its clock is; see stamps.go

	// presence is whether the reader is here, set by the App as lines arrive and at
	// the draw, and awayAfter how long with no input makes them away (0 is the
	// default); rules are the "you left off here" rules, newest last, and ruled the
	// absence the newest was earned for. All in memory, none written. See roomrule.go.
	presence  presence
	awayAfter time.Duration
	rules     []roomRule
	ruled     time.Time

	// cache is the pointer row's and the banner's last measurement, shared by every
	// copy of the room; see roomcatchup.go.
	cache *marksCache

	// sent is where the last jump to a message you sent left the reader (lastsent.go).
	sent sentCursor
}

// WithWriting titles the composer for a draft that is an answer rather than a
// message, for the draw only. "" leaves the pane's own name in place.
//
// A field rather than a title set through WithComposer, because View sets the
// pane's own name unconditionally - and a title that has to win against that
// is a second claim on one string, which is how the two start disagreeing.
func (r Room) WithWriting(t string) Room {
	r.writing = t
	return r
}

// WithWorking is the working line this pane draws, for the draw only; retrying
// is which of agents claude is retrying a request for (apiretry.go).
func (r Room) WithWorking(agents []Agent, retrying map[string]apiRetry) Room {
	r.beat = roomWorkingLine(agents, retrying, r.blockWidth())
	return r
}

// WithSelection is the selection this pane draws, for the draw only.
func (r Room) WithSelection(m marked) Room {
	r.sel = m
	return r
}

// WithComposerSelection is the query-box selection this pane draws.
func (r Room) WithComposerSelection(m marked) Room {
	r.csel = m
	return r
}

// WithMenu is the menu block this pane draws, for the draw only. See Room.menu.
func (r Room) WithMenu(menu string) Room {
	r.menu = menu
	return r
}

// roomLine is one event and the speaker it is attributed to. id identifies its
// rendered block; broadcastID carries a proved cluster's identity on each raw
// physical copy so replies can be reordered without changing the block already
// on screen while that cluster remains retained.
type roomLine struct {
	ev core.Event
	by Agent
	// to is the thread this user line was addressed to - an agent's id, or a
	// team's joinIDs key; "" is a broadcast or a line that is not the operator's
	// own. UI-only, set at creation (never on core.Event) - the view filter reads
	// it to tell "you → @iris" from a broadcast and from "you → @john". See
	// roomfocus.go.
	to string
	// recipient is the receiving session of a peer's cross-session line, drawn
	// after the arrow in its own colour; zero on every other line.
	recipient   Agent
	id          uint64
	broadcastID uint64
	rows        int
}

// NewRoom returns an empty group conversation with a focused composer.
func NewRoom() Room {
	return Room{composer: NewComposer(), narrowDefault: true, cache: &marksCache{key: marksKey{lines: -1}}}
}

// SetSize re-lays the room for a pane of w by h. Only a width change re-wraps;
// height moves a window over lines that are already rendered.
//
// # What returns the reader to the bottom, and what does not
//
// A **width** change does, unconditionally: it re-wraps the text, so the line
// offset a scrolled reader was holding no longer points at what they were
// reading, and restoring a stale offset is a worse lie than the newest line.
//
// A **height** change does not, unless the reader was already following. It
// moves a window over lines that already exist and cannot invalidate an offset -
// and the pane's height moves for reasons that have nothing to do with reading:
// a picker or the completion menu is pinned above the composer while it is up
// (App.menuBlock), and the room is drawn shorter by exactly that many rows. An
// unconditional return threw the offset away on every drawn frame for as long
// as one was up, which is precisely when somebody is reading back to decide
// what to pick. The key moved the model and not the screen.
//
// Sampling atBottom *before* anything is re-laid is what makes it true, the
// same way Append does it.
func (r Room) SetSize(w, h int) Room {
	following := r.tr.atBottom()
	if w != r.width {
		r.width = w
		lines := r.said.slice(r.said.first(), r.said.len())
		blocks := renderRoom(r, lines)
		first := r.said.first()
		r.said = chunked[roomLine]{base: first, n: first}.append(lines...)
		r.tr = r.tr.replace(blocks)
		following = true
	}
	r.height = h
	// The composer wraps the draft as keys arrive, so it is sized here rather
	// than only when it is drawn (see Composer.SetWidth), and aboveComposerExtra
	// is the chrome the draft may not grow into - the working line, its gaps and
	// the bar - or the box outruns the pane and the frame scrolls the alt screen.
	r.composer = r.composer.SetWidth(max(w, minComposerWidth)).
		WithMaxRows(composerRowsIn(h, r.composer.overhead()+r.aboveComposerExtra()))
	r.chrome = r.chromeHeight()
	r.tr = r.tr.sized(max(w, minComposerWidth), max(h-r.chrome, minTranscriptHeight))
	if following {
		r.tr = r.tr.toBottom()
	}
	return r
}

// WithFocus narrows the room to one thread - an agent's, or a team's when focus
// is joinIDs of its members - or widens it when focus is "". A focus change
// re-renders the filtered subset and jumps to bottom - a width change's own
// semantics (SetSize sets following=true), and the natural read when you enter
// a focus. focusName rides on the struct for the header to read.
//
// The target is who the draft names (focusName) over a thread that still shares
// an agent with the last one, not who is on the thread: a team gaining or losing
// a live member under a standing draft is the same target, so the override
// survives and the reader keeps their place (refiltered). An agent and a team of
// one name share none, so moving from one to the other is a new target.
// The caller clears any text selection on a focus change (App.retarget), because
// the re-render renumbers the lines a selection is anchored to - the reason a
// width change clears it too.
func (r Room) WithFocus(focus, focusName string) Room {
	old := r
	r.focusName = focusName
	sameTarget := focusName == old.focusName && sharesAgent(focus, old.focus)
	if r.focus != focus {
		// A new target resets the ⌃A override: narrowing starts at the default
		// again. The same target left untouched, so an override survives more
		// typing into the same draft. See roomfilter.go.
		r.focus = focus
		if !sameTarget {
			r.narrowed = r.narrowDefault
		}
	}
	if sameTarget && r.effectiveFocus() != old.effectiveFocus() {
		return r.refiltered(old)
	}
	return r.rerenderOnFocusChange(old.filter())
}

// Append draws one event, attributed to the agent that produced it.
//
// Nothing here costs what the conversation so far cost, and at 30 agents that
// matters more than it does in a DM: every session's room-worthy events come
// through this one method, in Bubble Tea's single Update goroutine.
//
// The view follows the newest line only for a reader who was already at the
// bottom. Someone who has scrolled back is reading, and at 30 agents a room
// that yanks them to the newest line every time anybody speaks is worse than
// one with no scrollback at all. Sampling that before the content changes is
// what makes it true.
func (r Room) Append(ev core.Event, by Agent) Room { return r.appendLine(roomLine{ev: ev, by: by}) }

// appendPeer draws a peer's cross-session message, from sender to the receiving
// session whose stream carried it.
func (r Room) appendPeer(ev core.Event, sender, recipient Agent) Room {
	return r.appendLine(roomLine{ev: ev, by: sender, recipient: recipient})
}

func (r Room) appendLine(line roomLine) Room {
	// A room-worthy line the current focus hides is kept in said (canonical, so
	// unfocus restores it) at rows == 0 with no rendered block - and its render
	// is skipped, not done and dropped. A shown line renders as before; the
	// empty-block guard stays on that path (fold pre-drops blanks, so it is
	// defensive) and runs before an id is spent.
	line = withFailedStamp(line).arrived()
	runs, step := r.runs.step(line, r.said.len(), r.said.first())
	if step.hides() {
		return r.folded(runs, step, line.ev)
	}
	hidden := !r.admits(line)
	note, told := headNote(line.ev, step)
	var b block
	if !hidden {
		// A new event carries no per-line open of its own, but expandAll is a
		// standing choice: while it is set, a long reply arriving lands expanded
		// too, so ⌃E's "show everything" keeps meaning everything.
		b = r.drawnAs(line, note, told, r.expandAll)
		if b.text == "" {
			return r
		}
	}
	following := r.tr.atBottom()
	r.lineMoves = nil

	if rule, ok := r.earned(line); ok && !hidden {
		r = r.withRule(rule)
	}
	r.nextLineID++
	line.id = r.nextLineID
	if hidden {
		r.said = r.said.append(line)
	} else {
		var rows, n int
		if rule, ok := r.rulePending(); ok {
			r.tr, rows = r.tr.addMeasured(r.ruleBlock(rule))
			b.joined = true
		}
		r.tr, n = r.tr.addMeasured(b)
		line.rows = rows + n
		r.said = r.said.append(line)
	}
	r.runs = runs
	r = r.toldAfter(line, note, told, step)
	if drop := roomTrimCount(r.said.count()); drop > 0 {
		r = r.reclaimOldest(drop)
		r.trimmed += drop
	}
	if following {
		r.tr = r.tr.toBottom()
	}
	return r
}

// Before folds a batch of restored lines into the room's history.
//
// A **merge** rather than a prepend, because the batches do not all arrive at
// once: the seed asks about every live session and a resume asks about one more
// an hour later. The new lines are merged into the leading `hist` lines by
// time; everything after that is live and is never re-ordered: live lines are
// placed by position (held[r.hist:]), and the time a live line carries is only the
// one this window stamped on it (stamps.go).
//
// The reader is returned to the newest line only if they were already there -
// Append's rule, and for Append's reason: somebody who has scrolled back is
// reading, and a room that yanks them to the bottom when a resume lands is
// worse than one with no scrollback.
func (r Room) Before(earlier []roomLine) Room {
	if earlier = r.sinceClear(earlier); len(earlier) == 0 {
		return r
	}
	following := r.tr.atBottom()
	old := r
	held := r.said.slice(r.said.first(), r.said.len())
	oldSpans := r.roomSpans(held)

	// Incoming batches are copied before they are identified: callers may keep
	// their slice, and Room's value contract does not let this write through it.
	earlier = append([]roomLine(nil), earlier...)
	for i := range earlier {
		if earlier[i].id == 0 {
			r.nextLineID++
			earlier[i].id = r.nextLineID
		}
	}

	// A new slice rather than an append onto r.raw: Room is handed around by
	// value, so appending in place would let a discarded copy write into the
	// backing array the live one is drawing from.
	r.raw = mergeByTime(r.raw, earlier)
	r.raw = trimRoomRaw(r.raw)
	// Re-derived from every transcript rather than from this batch. See raw.
	hist := collapseBroadcasts(r.raw, &r.nextLineID)
	hist, histCounts := foldHist(hist)
	hist = r.sinceClear(hist) // what a clear or a trim let go of stays gone

	live := held[min(r.hist, len(held)):]
	liveStart := r.liveLineStart(held)
	combined := append(append(make([]roomLine, 0, len(hist)+len(live)), hist...), live...)
	// Only history goes: the live lines were all seen, and being under the cap
	// they leave the room under it once the history is gone, so a restore never
	// costs one.
	drop := min(roomTrimCount(len(combined)), len(hist))
	combined = append([]roomLine(nil), combined[drop:]...)
	r.hist = len(hist) - drop
	r.runs = openRuns(combined[r.hist:], r.hist)
	r.counts = keptOn(unionCounts(keptOn(r.counts, live), histCounts), combined)
	r.notes = keptOn(r.notes, combined)
	r.reclaimed = r.reclaimed || drop > 0
	// A merge both drops the oldest history and re-derives its ids, so an open
	// kept on a line that left - or whose id changed - would linger. Keep only
	// opens whose block is still in the room, which bounds the set to what is
	// retained. On the rebuild path, not the per-event one, so its cost rides
	// with the render already happening here.
	r.expanded = keptOn(r.expanded, combined) // typedIn's lines are live, which a merge never drops
	blocks := renderRoom(r, combined)

	base := 0
	if len(live) > 0 {
		base = liveStart - roomRenderedLines(combined[:r.hist]) - r.bannerRows()
	}
	r.said = chunked[roomLine]{}.append(combined...)
	prefix := ""
	if r.reclaimed {
		prefix = HintStyle.Render(roomReclaimedHistory)
	}
	r.tr = r.tr.replaceFrom(blocks, base, prefix)
	r.lineMoves = lineMovesBetween(old, oldSpans, r, r.roomSpans(combined))
	if following {
		r.tr = r.tr.toBottom()
	} else if moved, ok := r.lineMoves.translate(old.tr.scroll); ok {
		r.tr.scroll = moved
	} else {
		r.tr.scroll = r.tr.first()
	}
	return r
}

// reclaimOldest removes whole event blocks from both representations. The
// first reclamation replaces the opening banner with the fixed boundary; later
// ones advance the two chunked fronts without rebuilding retained content.
func (r Room) reclaimOldest(drop int) Room {
	drop = min(max(drop, 0), r.said.count())
	if drop == 0 {
		return r
	}
	oldFirst := r.tr.first()
	evicted := r.said.slice(r.said.first(), r.said.first()+drop)
	r.expanded, r.typedIn, r.counts, r.notes = forgotten(r.expanded, evicted), forgotten(r.typedIn, evicted), forgotten(r.counts, evicted), forgotten(r.notes, evicted)
	cut := r.tr.lines.first() + roomRenderedLines(evicted) + r.bannerRows()
	// App.withRoom must distinguish the marker newly placed at cut-1 from the
	// evicted content row that previously occupied that absolute index. Retained
	// content keeps its indices; only an already-existing marker moves to the new
	// boundary.
	moves := roomLineMoves{{from: cut, to: cut, rows: r.tr.lines.len() - cut}}
	if r.reclaimed {
		moves = append(moves, roomLineMove{from: oldFirst, to: cut - 1, rows: 1})
	}
	r.said = r.said.trimBefore(r.said.first() + drop)
	r.rules = r.keptRules()
	// Before re-derives history from raw, which a trim leaves alone: what went stays
	// out, as after a clear, or the next restore would bring it back above the tail.
	if gone := min(drop, r.hist); gone > 0 {
		if at := evicted[gone-1].ev.At; at.After(r.clearedAt) {
			r.clearedAt = at
		}
	}
	r.hist = max(r.hist-drop, 0)
	if !r.reclaimed {
		r.reclaimed = true
		r.tr.prefix = HintStyle.Render(roomReclaimedHistory)
	}
	r.tr = r.tr.trimBefore(cut)
	r.tr.scroll = max(r.tr.scroll, r.tr.first())
	r.lineMoves = moves
	return r
}

// liveLineStart is the absolute line where the live tail begins in the current
// transcript. It is the anchor a late history merge must not move.
func (r Room) liveLineStart(held []roomLine) int {
	return r.tr.lines.first() + r.bannerRows() + roomRenderedLines(held[:min(r.hist, len(held))])
}

// showsBanner is whether the transcript opens with the logo banner: the room's
// until the first reclamation replaces it, never a team chat's.
func (r Room) showsBanner() bool { return !r.reclaimed && r.chat == "" }

// bannerRows is the rows the banner takes at this width, none when it is not shown.
func (r Room) bannerRows() int {
	if !r.showsBanner() {
		return 0
	}
	return len(blockLines(roomBanner(r.blockWidth()), true))
}

// mergeByTime interleaves two time-ordered runs of restored lines. Stable on a
// tie, with the run already on screen first, so a batch that re-reads a
// transcript cannot shuffle what is drawn.
func mergeByTime(held, arriving []roomLine) []roomLine {
	out := make([]roomLine, 0, len(held)+len(arriving)+1)
	i, j := 0, 0
	for i < len(held) && j < len(arriving) {
		if arriving[j].ev.At.Before(held[i].ev.At) {
			out = append(out, arriving[j])
			j++
			continue
		}
		out = append(out, held[i])
		i++
	}
	return append(append(out, held[i:]...), arriving[j:]...)
}

// laidOut is the room as View draws it at width by height: re-laid only for a size
// it was not given or chrome that moved. The mouse reads the box through it too
// (drawnComposer), so a press, the wheel and the draw cannot disagree.
func (r Room) laidOut(width, height int) Room {
	if width != r.width || height != r.height || r.chromeHeight() != r.chrome {
		return r.SetSize(width, height)
	}
	return r
}

// View draws the header, the conversation and the composer, measuring exactly
// width by height.
//
// Pass the size SetSize was given. View re-lays for a size it was not given so
// an early frame is never wrong, but it has a value receiver and cannot
// memoize - a caller passing a width SetSize never saw re-runs the whole room
// through glamour on every frame, behind the render package's process-global
// mutex, and resets the scroll position on every frame as well.
func (r Room) View(width, height int) string {
	// The chrome is the third thing the transcript's height depends on and the
	// only one that is not an argument here: the composer grows with the draft
	// on a keystroke, and the working line appears when an agent starts a turn.
	// Neither is a resize. See Room.chrome.
	r = r.laidOut(width, height)
	w := max(width, minComposerWidth)
	rows := []string{r.withCatchupRows(r.tr.view(r.sel), w)}
	// The working line, with a blank row above it so it sits clear of the output
	// rather than crammed against it - Claude Code's own spacing. Its breathing
	// room below is the composer gap the idle room already keeps.
	if r.beat != "" {
		rows = append(rows, "", r.beat)
	}
	// One blank row above the composer, dropped only when a picker or completion
	// menu is pinned there. It is the idle room's breathing room and the working
	// line's lower gap in one; baseChrome budgets it identically.
	if r.menu == "" {
		rows = append(rows, "")
	}
	// Last before the composer: the card, picker or completion menu is answered
	// by typing, so it belongs at the query bar. Clipped to the same count
	// chromeHeight took out of the transcript, so the two cannot disagree.
	if menu := firstRows(r.menu, r.menuRows()); menu != "" {
		rows = append(rows, menu)
	}
	// The pane names its channel and the focused agent so the narrowing is
	// discoverable; the composer's own target line is the secondary tell.
	comp := r.composer.WithBar(r.bar).WithTitle(cmp.Or(r.writing, r.title())).View(w)
	comp = highlightComposerBlock(comp, r.csel, composerTextLeft, w-composerRightInset)
	return strings.Join(append(rows, comp), "\n")
}

// roomName is what a pane calls the chat it draws: main chat, or a team's own
// group chat. Every title and pane view heading goes through it.
func roomName(chat string) string {
	if chat == "" {
		return roomTitle
	}
	return chatTitle + chatTitleSep + channelLabel(chat)
}

// name is the chat with the channel it shows: main chat, main chat / <team> for
// a channel, or a team chat's own name. The one place those forms are composed.
func (r Room) name() string {
	name := roomName(r.chat)
	if r.chat == "" && r.channel != "" {
		name += channelSep + channelLabel(r.channel)
	}
	return name
}

// title is the chat's name on its pane's edge: name, then a lone @name's
// narrowing.
func (r Room) title() string {
	title := r.name()
	if r.effectiveFocus() != "" && r.focusName != "" {
		title += " › @" + r.focusName
	}
	return title
}

// ScrollUp moves the reader lines back, or forward for a negative count.
func (r Room) ScrollUp(lines int) Room {
	r.tr = r.tr.scrolledUp(lines)
	return r
}

// withBar re-renders the room's info bar if the agent it draws, its mode, or
// the width has moved, and returns the receiver untouched otherwise. The agent
// is whoever the composer is addressing - App.withRoomBar resolves it - so a
// zero Agent draws no bar, which is how an empty room is spelled.
func (r Room) withBar(agent Agent, mode string, width int) Room {
	key := barKey{
		width: width, dir: agent.Cwd, model: agent.Model, mode: mode, state: agent.State,
		used: agent.ContextTokens, window: agent.ContextWindow, prs: agent.prs,
		goal: agent.goal, loop: agent.loop,
	}
	if key == r.barFrom {
		return r
	}
	r.bar, r.barFrom = drawStatusBar(agent, mode, width), key
	return r
}

// Composer is the input box. Hold the one the Room hands back rather than
// stashing copies: two Composers share one text area internally, so a snapshot
// is not independently renderable.
func (r Room) Composer() Composer { return r.composer }

// WithComposer returns a Room carrying c.
func (r Room) WithComposer(c Composer) Room { r.composer = c; return r }

// blockWidth is the width block renderers are asked for.
func (r Room) blockWidth() int { return max(r.width, minBlockWidth) }

// linesFor is how many of the room's lines belong to one session.
//
// Read at both ends of a history ask, and the pair is what says whether that
// session's turn could already be on screen. A scan rather than an index: it
// runs once per ask rather than per event, which is what the non-negotiable
// about work-per-change asks for, and the room is capped.
func (r Room) linesFor(id string) int {
	n := 0
	for _, l := range r.said.slice(0, r.said.len()) {
		if l.ev.SessionID == id {
			n++
		}
	}
	return n
}

// chromeHeight is the rows View spends on everything that is not conversation.
// The composer is measured rather than assumed so this cannot drift out of step
// with it; the working line costs its own row and the beatGap above it, and none
// when there is no turn - which is what makes it safe to give and take back.
func (r Room) chromeHeight() int { return r.baseChrome() + r.menuRows() }

// baseChrome is the chrome that is not the menu, which is what the menu's own
// allowance is measured against. Split from chromeHeight so menuRows can ask
// for it without asking for itself.
func (r Room) baseChrome() int {
	return lipgloss.Height(r.composer.View(max(r.width, minComposerWidth))) + r.aboveComposerExtra()
}

// aboveComposerExtra is the rows above the composer that are not transcript: the
// working line with its beatGap, the composerGap, and the info bar. Shared by
// baseChrome and SetSize's composer bound so the draft may not grow into them -
// or the composer plus its chrome outruns the pane and the frame scrolls. The
// bar is added here because the composer measured for baseChrome carries none:
// WithBar is a draw-time overlay, so the stored composer's height is bar-less.
// DM's namesake adds a preview and a board the room has neither of.
func (r Room) aboveComposerExtra() int {
	n := 0
	if r.beat != "" {
		n += 1 + beatGap
	}
	if r.menu == "" {
		n += composerGap
	}
	n += barRows(r.bar)
	return n
}

// menuRows is how many rows of the menu block this pane draws: all of it, or
// what is left after the rest of the chrome and one row of transcript.
//
// **The block never bounds itself**, which is the composer's rule for the
// composer's reason: a completion menu runs to completionRows+1 and a plan card
// to eight lines, more than a short pane or one of four grid panes has spare,
// and a frame one row taller than it was given scrolls the alt screen away on
// every draw. Bounded here rather than by App because only the pane knows what
// is left - the caller would have to measure this pane's chrome to find out,
// which is this arithmetic twice.
func (r Room) menuRows() int {
	if r.menu == "" {
		return 0
	}
	return max(min(lipgloss.Height(r.menu), r.menuRoom()), 0)
}

// minHeight is the shortest pane this room draws: its chrome, plus one row of
// conversation. Below it the room stops shrinking rather than drawing a broken
// box, which is the discipline the DM applies at minDMHeight.
//
// Measured rather than stated as a constant, because the room's composer is a
// row taller than a DM's whenever it is carrying a target line - and a floor
// that was one row out is a card drawn one row too tall, which scrolls the alt
// screen on every draw.
func (r Room) minHeight() int { return r.chromeHeight() + minTranscriptHeight }

// renderRoom is the seam renderAll is reached through, so a test can count how
// often the whole room goes back through glamour. Reach renderAll through
// this, never directly: a direct call is invisible to the counter and the
// fast-path tests keep passing while no longer discriminating.
// TestNothingReachesRenderAllExceptThroughItsCountingSeam holds that for both
// panes, which is what makes this comment checkable.
var renderRoom = Room.renderAll

// renderAll re-derives every line at the current width, each attributed to
// whoever said it, and writes the resulting row count into the caller-owned
// line copy. Before already owns its combined slice; SetSize passes said.slice.
// Call it through renderRoom, never directly.
func (r Room) renderAll(lines []roomLine) []block {
	blocks := make([]block, 0, len(lines)+1)
	// First, so it scrolls away as the room fills - see banner.go. Re-derived
	// here rather than stored, which is what makes a width change re-wrap it
	// with everything else.
	if r.showsBanner() {
		banner := roomBanner(r.blockWidth())
		banner.laidOut = blockLines(banner, true)
		blocks = append(blocks, banner)
	}
	nextRule := 0 // the first rule not yet placed above a line; see ruleAbove
	for i := range lines {
		lines[i].rows = 0
		// A line the current focus hides keeps rows == 0 and contributes no
		// block, so the geometry (which sums rows) needs no notion of "shown vs
		// exists" - and its glamour render is skipped, not rendered then dropped.
		if !r.admits(lines[i]) {
			continue
		}
		b := r.drawn(lines[i], r.expandAll || r.expanded[lines[i].id])
		if b.text != "" {
			if rule, ok := r.ruleAbove(lines[i].id, &nextRule); ok {
				mark := r.ruleBlock(rule)
				mark.laidOut = blockLines(mark, false)
				lines[i].rows += len(mark.laidOut)
				blocks = append(blocks, mark)
				b.joined = true
			}
			b.laidOut = blockLines(b, false)
			lines[i].rows += len(b.laidOut)
			blocks = append(blocks, b)
		}
	}
	return blocks
}
