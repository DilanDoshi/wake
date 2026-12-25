package ui

// The room's half of stamps.go: when a line happened, which lines wear the time,
// and the re-draw a changed setting makes.

import "github.com/DilanDoshi/wake/internal/core"

// arrived is a line stamped with the moment this window appended it, when it has
// no time of its own: the room's own copy of a live event, never one core or the
// daemon sees. A restored line keeps the time Claude wrote it.
func (l roomLine) arrived() roomLine {
	if l.ev.At.IsZero() {
		l.ev.At = clock()
	}
	return l
}

// headsStamped is whether an event draws a head that wears the time: an agent's
// words and an ask. A notice's own line (a resume, a record of an answer) is not
// a message, and your own lines have no head to put it on.
func headsStamped(ev core.Event) bool {
	return ev.Notice == "" && (ev.Kind == core.KindAssistantText || ev.Kind == core.KindPermissionRequest)
}

// stamped is the block with the time on its head, when its line wears one.
func (r Room) stamped(b block, l roomLine) block {
	if !headsStamped(l.ev) {
		return b
	}
	b.text = withStamp(b.text, r.stamps.text(l.ev.At), r.blockWidth())
	return b
}

// withStamps is the room drawn again under a new setting. A head is one clipped
// row either way, so no row moves and the reader keeps their place (relaid).
func (r Room) withStamps(s stampStyle) Room {
	if r.stamps.same(s) {
		return r
	}
	old := r
	r.stamps = s
	r = r.relaid(old, r.said.slice(r.said.first(), r.said.len()), 0)
	r.lineMoves = nil
	return r
}
