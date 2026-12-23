package ui

// Which part of the conversation on disk a DM holds.
//
// A DM is a window over claude's transcript, not a copy of it: the newest page
// when it opens, an older page each time the reader scrolls to the top, and never
// more than dmRetentionEvents at once. Memory is bounded by that and by nothing
// the reader does with the scroll wheel - going further back lets the newest end
// go, and a reader who comes back down to it is taken to the newest page again,
// which is the read a first open makes.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
)

// dmLoadingOlder is the row above the first event while an older page is read.
const dmLoadingOlder = "… loading older messages"

// dmNewerNotLoaded is the follow banner's words for a window that has let its
// newest end go: the live conversation is not held, and a scroll down or a click
// is the way back to it. The longest form the pane holds is drawn, so the
// instruction is never cut; the shortest fits the narrowest pane (minPaneWidth).
var dmNewerNotLoaded = [...]string{
	"… newer messages not loaded - scroll down or click here to jump to the newest",
	"… newer messages not loaded - click here for the newest",
	"… newer not loaded - click for newest",
	"↓ click for newest",
}

// dmWindow is what a DM knows of the transcript beyond what it holds.
type dmWindow struct {
	// more is whether the transcript holds events older than the oldest held:
	// what the daemon's reply said, and true for good once a reclaim has let the
	// oldest go.
	more bool

	// loading is the record an older page is being read before, "" for none. One
	// ask per pane: the reply is matched to it by RequestID.
	loading string

	// detached is a window whose newest end is not held, so a live event is not
	// folded into it (the roster, main chat and the cards still hear it): the
	// reader is far back, and what they come back to is the newest page, read again.
	detached bool

	// edge is the record older pages are read before when the oldest held says
	// less: a page whose every event drew nothing leaves the window as it was, and
	// asking before the same record again would read the same page for ever.
	edge string

	// landed is a window opened on a search hit, and landedAt the scroll it landed at: the
	// reader has not moved while the scroll is still there, so the bottom being in view is
	// the page's doing and not a way back to the newest page.
	landed   bool
	landedAt int

	// seek is a closed conversation's place being looked for: the pages read for
	// it are held unrendered in seek.pages until it is found or the window's bound
	// says it is further back than this window can hold.
	seek seekState
}

// topPrefix is the fixed row above the first line: an older page being read,
// events the retention let go (which scrolling to it reads back), or a dispatch's
// frames the budget let go of.
func (d DM) topPrefix() string {
	switch {
	case d.viewing != "" && d.subs.frames[d.viewing].first() > 0:
		return HintStyle.Render(subReclaimedHistory)
	case d.viewing != "":
		return ""
	case d.win.loading != "" && !d.win.seek.on:
		return HintStyle.Render(dmLoadingOlder)
	case d.reclaimed():
		return HintStyle.Render(dmReclaimedHistory)
	}
	return ""
}

// oldestRecord is the uuid of the oldest held event that has one: the record an
// older page is read before.
func (d DM) oldestRecord() string {
	for i := d.events.first(); i < d.events.len(); i++ {
		if id := d.events.at(i).MessageID; id != "" {
			return id
		}
	}
	return ""
}

// pageEdge is the record the next older page is read before: the oldest held,
// or - for a place being looked for, whose pages are held unrendered - the
// oldest of those.
func (d DM) pageEdge() string {
	switch {
	case d.win.seek.on && len(d.win.seek.pages) > 0:
		return d.win.seek.pages[0].MessageID
	case d.win.edge != "":
		return d.win.edge
	}
	return d.oldestRecord()
}

// eventsOfRecordBefore is how many events before index at belong to the record
// at's does: which of a several-event record a place was on.
func (d DM) eventsOfRecordBefore(at int) int {
	id, n := d.events.at(at).MessageID, 0
	for i := at - 1; i >= d.events.first() && id != "" && d.events.at(i).MessageID == id; i-- {
		n++
	}
	return n
}

// newestRecord is the uuid of the newest held event that has one.
func (d DM) newestRecord() string {
	for i := d.events.len() - 1; i >= d.events.first(); i-- {
		if id := d.events.at(i).MessageID; id != "" {
			return id
		}
	}
	return ""
}

// indexOfRecord is where a record's first event is held.
func (d DM) indexOfRecord(id string) (int, bool) {
	for i := d.events.first(); i < d.events.len(); i++ {
		if d.events.at(i).MessageID == id {
			return i, true
		}
	}
	return 0, false
}

// recordAt is the uuid of the event at i, or of the nearest event before it that
// has one - a turn end and a notice carry none - and failing that the nearest after.
func (d DM) recordAt(i int) string {
	for j := i; j >= d.events.first(); j-- {
		if id := d.events.at(j).MessageID; id != "" {
			return id
		}
	}
	for j := i + 1; j < d.events.len(); j++ {
		if id := d.events.at(j).MessageID; id != "" {
			return id
		}
	}
	return ""
}

// wantsOlder is whether the reader is at the top of a window that has an older
// page to read, and the record to read it before.
func (d DM) wantsOlder() (string, bool) {
	if d.viewing != "" || !d.win.more || d.win.loading != "" || d.tr.scroll > d.tr.first() {
		return "", false
	}
	id := d.pageEdge()
	return id, id != ""
}

// withoutHeld is earlier less the events a live frame already put here: an event
// that landed while the disk was read is in both, and is drawn once.
func (d DM) withoutHeld(earlier []core.Event) []core.Event {
	held := make(map[string]struct{})
	for i := d.events.first(); i < d.events.len(); i++ {
		if id := d.events.at(i).MessageID; id != "" {
			held[id] = struct{}{}
		}
	}
	if len(held) == 0 {
		return earlier
	}
	return slices.DeleteFunc(slices.Clone(earlier), func(ev core.Event) bool {
		_, in := held[ev.MessageID]
		return ev.MessageID != "" && in
	})
}

// tipCut is how many of events to keep so the window holds dmRetentionEvents: cut
// before an event of no tool call, so no run is split and no call is kept without
// its result - the rule retained's cutFrom keeps at the other end.
func (d DM) tipCut(events []core.Event) int {
	for cut := dmRetentionEvents; cut < min(len(events), dmRetentionEvents+chunkSize); cut++ {
		if events[cut].Tool == nil {
			return cut
		}
	}
	for cut := dmRetentionEvents; cut > 0; cut-- {
		if events[cut].Tool == nil {
			return cut
		}
	}
	return dmRetentionEvents
}

// detachedHere marks a window whose newest end is not held: nothing live folds into it and
// no preview of the answer being written draws under it.
func (d DM) detachedHere() DM {
	d.win.detached = true
	d.partial = d.partial.cleared().unsynced()
	d.tr.tail = d.tailRows()
	return d
}

// landedAtEvent puts the reader on an event of a window that already holds it, as a search
// hit does: the top row, and the reader's own next move is what asks for anything.
func (d DM) landedAtEvent(event int) DM {
	d = d.scrolledToEvent(event, 0)
	d.win.landed, d.win.landedAt = true, d.tr.scroll
	return d
}

// prepended puts events, already filed and filtered, above everything held and
// lays the conversation out again. It holds at most dmRetentionEvents: the newest
// go past that, and the window is detached. A bookmark puts back what a closed
// conversation left: the rule above what arrived since, and - if its record is
// held - the reader's place, reported as anchored.
func (d DM) prepended(earlier []core.Event, bm *bookmark) (DM, bool) {
	held := d.events.slice(d.events.first(), d.events.len())
	shift := len(earlier) - d.events.first()
	events := append(append(make([]core.Event, 0, len(earlier)+len(held)), earlier...), held...)
	cut := len(events) > dmRetentionEvents
	if cut {
		events = events[:d.tipCut(events)]
		d = d.detachedHere()
	}
	// Re-derive the checklist over the whole sequence, in order, so a list built
	// before this client attached comes back and the live half continues from it.
	d.checklist = checklist{}
	d.events = chunked[core.Event]{}
	for i := range events {
		d, events[i] = d.foldChecklist(events[i])
		d.events = d.events.append(events[i])
	}
	// The marks index events and every index has moved by the same count, so they
	// are shifted rather than dropped - the pending one, which sits just past the
	// last event, included - and one the cut took off the end goes with it.
	marks := make([]int, 0, len(d.marks)+1)
	for _, m := range d.marks {
		if m+shift < len(events) || (m+shift == len(events) && !cut) {
			marks = append(marks, m+shift)
		}
	}
	if bm != nil {
		marks = bm.withRule(marks, events)
	}
	d.marks = marks
	if cut {
		d = d.withToolStateOfWhatIsKept() // the calls of what the cut let go of go with it
	}
	d = d.redrawn()
	if bm == nil || bm.anchor == "" {
		return d, true
	}
	at, found := d.indexOfRecord(bm.anchor)
	if found {
		d = d.scrolledToEvent(at+bm.nth, bm.into)
	}
	return d, found
}

// withOlder lands an older page above what is held, keeping the reader on the
// event they were reading however far the lines and the event numbers moved.
func (d DM) withOlder(page []core.Event, more bool) DM {
	at, into, placed := d.readerAt()
	first, oldest, edge := d.events.first(), d.oldestRecord(), firstRecord(page)
	for _, ev := range page {
		d = d.observedTool(ev)
	}
	page = d.storable(d.namedSends(page))
	d.win.loading, d.win.more, d.win.edge = "", more, ""
	if len(page) == 0 {
		d.win.edge = edge // nothing in it drew: the next page is read before its start
	}
	d, _ = d.prepended(page, nil)
	if placed {
		return d.scrolledToEvent(at-first+len(page), into)
	}
	if held, ok := d.indexOfRecord(oldest); ok { // no event under the top row: stay on the oldest held
		d = d.scrolledToEvent(held, 0)
	}
	return d
}

// firstRecord is the uuid of the first event in events that has one.
func firstRecord(events []core.Event) string {
	for _, ev := range events {
		if ev.MessageID != "" {
			return ev.MessageID
		}
	}
	return ""
}
