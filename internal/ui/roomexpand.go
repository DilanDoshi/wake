package ui

// Expanding a room response: ⌃E on the whole room, a click on one line.
//
// The Room-side half of the ⌃E feature whose App-level key handling lives in
// expand.go. A long agent reply, peer message or bang's output draws as a pointer in the room
// (agentSaid's and peerBody's boundaries); these methods open it - in steps with ⌃E (cycleExpand),
// one line with a click (toggleLine, hit-tested by blockAt) - and keep the
// expand set bounded as lines leave the room (forgotten, keptOn).
// Split from chat.go to keep that file under the hard max; no logic changed.

import (
	"maps"
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
)

// expandStep is how far ⌃E has opened the room (owner's 2027-01-01 ruling): the first press
// opens what agents said to the operator, the second the messages they sent each other too,
// the third folds it all back.
type expandStep uint8

const (
	stepFolded expandStep = iota
	stepReplies
	stepAll

	// expandSteps is the presses in one cycle.
	expandSteps

	// secondKey is how a pointer names the second press of the cycle, whatever step the room
	// is at; read after the first press, it means one more.
	secondKey = "2nd " + expandKey
)

// foldOpensAt is the step that opens an event's fold: the one table ⌃E, a line arriving under
// a step and a pointer's words all read. An agent's reply and a `!cmd`'s output, which is the
// operator's own, open on the first press; a message agents sent each other on the second.
func foldOpensAt(ev core.Event) expandStep {
	if ev.Kind == core.KindAssistantText || ev.Kind == core.KindUserText && ev.Shell {
		return stepReplies
	}
	return stepAll
}

// opens reports whether this step has opened the fold an event draws.
func (s expandStep) opens(ev core.Event) bool { return s >= foldOpensAt(ev) }

// foldKey is how the pointer under an event's fold names the press that opens it.
func foldKey(ev core.Event) string {
	if foldOpensAt(ev) == stepAll {
		return secondKey
	}
	return expandKey
}

// blockAt is the room line whose rendered rows contain an absolute transcript
// line, and whether one does. Built from roomSpans so it reads the same layout
// the click landed on; the banner and any row past the last block match
// nothing.
func (r Room) blockAt(line int) (roomLine, bool) {
	lines := r.said.slice(r.said.first(), r.said.len())
	spans := r.roomSpans(lines)
	for _, l := range lines {
		if s, ok := spans[l.id]; ok && line >= s.first && line < s.first+s.rows {
			return l, true
		}
	}
	return roomLine{}, false
}

// toggleLine flips whether the response drawn on an absolute transcript line is
// expanded in place, and reports whether the line held an expandable one - a
// click's gesture. A short reply, your own turn and a marker are not
// expandable and are left alone.
//
// The reader keeps their place, which is the whole difference from ⌃E:
// expanding renumbers only the lines below the click, so lineMoves carries a
// scrolled offset and any live selection across the re-render the way Before
// does. A click to read one long reply must not also throw the reader to the
// newest line.
func (r Room) toggleLine(line int) (Room, bool) {
	l, ok := r.blockAt(line)
	if !ok || r.foldOff || !roomCollapsible(l.ev, r.blockWidth()) {
		return r, false
	}
	// Copied on write: Room is handed around by value, so flipping in place
	// would mutate the map a discarded copy still draws from.
	expanded := make(map[uint64]bool, len(r.expanded)+1)
	for k, v := range r.expanded {
		expanded[k] = v
	}
	if expanded[l.id] {
		delete(expanded, l.id)
	} else {
		expanded[l.id] = true
	}
	next := r
	next.expanded = expanded
	return next.relaid(r, r.said.slice(r.said.first(), r.said.len()), l.id), true
}

// relaid re-renders lines - the held lines, one block changed - over what old
// drew. lineMoves carries a scrolled offset and any live selection across the
// re-render the way Before does, so changing one block in place (an expand, a
// resolved question) does not throw the reader to the newest line.
func (r Room) relaid(old Room, lines []roomLine, changed uint64) Room {
	following := old.tr.atBottom()
	oldSpans := old.roomSpans(old.said.slice(old.said.first(), old.said.len()))

	first := r.said.first()
	base := r.tr.lines.first()
	combined := append([]roomLine(nil), lines...)
	blocks := renderRoom(r, combined)
	r.said = chunked[roomLine]{base: first, n: first}.append(combined...)
	r.tr = r.tr.replaceFrom(blocks, base, r.tr.prefix)
	newSpans := r.roomSpans(combined)
	r.lineMoves = lineMovesBetween(old, oldSpans, r, newSpans)
	switch {
	case following:
		r.tr = r.tr.toBottom()
	default:
		if moved, ok := r.lineMoves.translate(old.tr.scroll); ok {
			r.tr.scroll = moved
			break
		}
		// The offset lands nowhere only when the reader had scrolled into rows
		// this change removed - a collapse from deep inside an expanded reply.
		// Anchor to the block's own new top rather than the transcript start, so
		// folding what you are reading keeps it in view instead of throwing the
		// reader thousands of lines back to the oldest history.
		if s, ok := newSpans[changed]; ok {
			r.tr.scroll = min(max(s.first, r.tr.first()), r.tr.bottom())
		} else {
			r.tr.scroll = r.tr.first()
		}
	}
	return r
}

// cycleExpand is ⌃E: the next step, and a re-render. It returns the reader to the newest
// line the way the DM's ⌃E does, and for the same reason: the offset a scroll held points at
// lines that have renumbered, so following the conversation is a truer answer than restoring
// it. The step that folds the room also drops the per-line opens a click made, so the cycle
// ends with everything hidden, as DM.toggleExpanded does with its own per-item opens. No
// lineMoves: the keystroke that reaches this already cleared the selection (App.cleared), so
// there is nothing to carry across the re-render.
func (r Room) cycleExpand() Room {
	if r.foldOff {
		return r // nothing is folded, so there is nothing to open or fold back
	}
	r.step = (r.step + 1) % expandSteps
	if r.step == stepFolded {
		r.expanded = nil
	}
	return r.rerendered()
}

// rerendered draws every held line again and returns the reader to the newest
// line: what ⌃E and /groupchat-fold both do to the whole room. No lineMoves, for
// cycleExpand's reason: the key that reaches either already cleared the selection.
func (r Room) rerendered() Room {
	r.lineMoves = nil
	lines := r.said.slice(r.said.first(), r.said.len())
	first := r.said.first()
	base := r.tr.lines.first()
	blocks := renderRoom(r, lines)
	r.said = chunked[roomLine]{base: first, n: first}.append(lines...)
	r.tr = r.tr.replaceFrom(blocks, base, r.tr.prefix).toBottom()
	return r
}

// forgotten drops a per-line set's entries (the opens, the channels typed in) for
// blocks that are leaving the room, so it stays bounded by what is retained
// rather than by every line ever marked. Copied on write for Room's value
// contract, and only when an evicted block was actually marked - reclamation runs
// once per chunk past the cap, so its common path (nothing marked, or nothing
// marked among the evicted) must allocate nothing.
func forgotten[V any](m map[uint64]V, evicted []roomLine) map[uint64]V {
	if len(m) == 0 || !slices.ContainsFunc(evicted, func(l roomLine) bool { _, ok := m[l.id]; return ok }) {
		return m
	}
	kept := maps.Clone(m)
	for _, l := range evicted {
		delete(kept, l.id)
	}
	return kept
}

// keptOn rebuilds a per-line set (the opens, the channels typed in) to only the
// ids still present in lines, for the merge path where ids both leave and are
// re-minted. Returns the same map when there is nothing to keep track of and nil
// once the last entry is gone, so an empty set never carries an allocation. A live
// entry survives, because a held live line keeps its id across a merge; a restored
// one may not, which is the documented, harmless re-collapse.
func keptOn[V any](m map[uint64]V, lines []roomLine) map[uint64]V {
	if len(m) == 0 {
		return m
	}
	kept := make(map[uint64]V, len(m))
	for _, l := range lines {
		if v, ok := m[l.id]; ok {
			kept[l.id] = v
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}
