package ui

// What a closed conversation leaves behind.
//
// ⌃W, or another conversation taking the pane, lets the DM go: no events, no
// lines, nothing folded or drawn for it while it is closed (owner's 2026-12-17
// ruling; decisions.md). What stays is where the reader was - the record they
// were reading and how far into it, the newest record they had read, and what
// they had typed - and reopening reads the transcript off disk as a first open
// does and puts them back there.

import (
	"maps"
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// couldNotReturn is said when a closed conversation's place is further back than
// the window holds, or is not in the transcript any more (a /clear moved it on).
const couldNotReturn = "could not return to where you left off in this conversation: it is further back than the window holds, scroll up to read what came before"

// bookmark is a closed conversation's reader, by record uuid.
type bookmark struct {
	// anchor is the record under the top row and into how many rows of it the top
	// was, or "" for a reader who was following the newest line.
	anchor string
	into   int

	// readThrough is the newest record the reader had when they left: what came
	// after it is drawn under the "you left off here" rule.
	readThrough string

	// draft is what was typed in the box and not sent.
	draft string
}

// empty is a bookmark that would restore nothing.
func (b bookmark) empty() bool { return b == bookmark{} }

// seekState is a bookmark being looked for in older pages: the pages read so far,
// oldest first, held unrendered so a place a few pages back costs one layout.
type seekState struct {
	on    bool
	mark  bookmark
	pages []core.Event
}

// bookmark is where the reader of this conversation is now. A conversation that
// was already off screen (away) was read only up to where it was left - what
// folded in since is the arrival the rule is for - so that is where it is read
// through, not its newest record.
func (d DM) bookmark(away bool) bookmark {
	b := bookmark{draft: d.composer.Value(), readThrough: d.newestRecord()}
	if n := len(d.marks); away && n > 0 && d.marks[n-1] > d.events.first() && d.marks[n-1] <= d.events.len() {
		b.readThrough = d.recordAt(d.marks[n-1] - 1)
	}
	if !d.tr.atBottom() {
		if at, into, ok := d.readerAt(); ok {
			b.anchor, b.into = d.recordAt(at), into
		}
	}
	return b
}

// withRule adds the last-read rule a returning reader is owed to marks: above the
// first event after the record they had read, when anything is.
func (b bookmark) withRule(marks []int, events []core.Event) []int {
	if b.readThrough == "" {
		return marks
	}
	at := slices.IndexFunc(events, func(ev core.Event) bool { return ev.MessageID == b.readThrough })
	if at < 0 || at+1 >= len(events) {
		return marks
	}
	marks = append(marks, at+1)
	slices.Sort(marks)
	marks = slices.Compact(marks)
	return marks[max(0, len(marks)-maxLastReadRules-1):]
}

// withBookmark remembers a closed conversation's reader. Copied on write, as
// every App map is: a discarded App's decisions must not stick to the live one.
func (a App) withBookmark(id string, b bookmark) App {
	next := maps.Clone(a.bookmarks)
	if next == nil {
		next = map[string]bookmark{}
	}
	if b.empty() {
		delete(next, id)
	} else {
		next[id] = b
	}
	a.bookmarks = next
	return a
}

// withoutBookmark forgets one.
func (a App) withoutBookmark(id string) App {
	if _, held := a.bookmarks[id]; !held {
		return a
	}
	next := maps.Clone(a.bookmarks)
	delete(next, id)
	a.bookmarks = next
	return a
}

// dropDM lets a conversation go: its events, lines and subagent transcripts are
// freed, its reader is kept as a bookmark, and nothing folds into it until it is
// opened again, which reads it off disk. What the agent is doing - its row, its
// asks, its place in main chat - is the fleet's and stays.
func (a App) dropDM(id string, away bool) App {
	dm, held := a.dms[id]
	if !held {
		return a
	}
	if a.sel.pane == id {
		a = a.cleared() // a drag held in it would reach for a DM that is gone
	}
	a = a.withBookmark(id, dm.bookmark(away))
	next := maps.Clone(a.dms)
	delete(next, id)
	a.dms = next
	a.pendingHistory = slices.DeleteFunc(slices.Clone(a.pendingHistory), func(k string) bool { return k == id })
	a.pendingOlder = slices.DeleteFunc(slices.Clone(a.pendingOlder), func(k historyAsk) bool { return k.id == id })
	return a.forgetHistoryAsk(id).forgetSubagentAsks(id)
}

// droppedConversations lets go of every conversation the grid held in before and
// holds no longer: to a reader, one that has left the screen is closed. drawn is
// what was on screen before the change, so a conversation that was being read when
// its pane went is read through to its newest record, and one that was already off
// screen only to where it was left.
func (a App) droppedConversations(before Grid, drawn []string) App {
	for _, id := range before.Panes() {
		if id != "" && !a.grid.Has(id) {
			a = a.dropDM(id, !slices.Contains(drawn, id))
		}
	}
	return a
}

// restoredDM is a conversation opening: empty, seeded from main chat, with what
// was typed in it when it was last closed.
func (a App) restoredDM(id, name string) DM {
	d := NewDM(id, name).withRoomSeed(a.room.turnsFor(id))
	if b, ok := a.bookmarks[id]; ok && b.draft != "" {
		d.composer = d.composer.WithDraft(b.draft)
	}
	return d
}

// restored finishes a reopened conversation's first read: it puts the reader
// back, and, when their place is older than the first page, starts looking for it.
func (a App) restored(id string, found bool) App {
	b, ok := a.bookmarks[id]
	if !ok {
		return a
	}
	dm := a.dms[id]
	if b.anchor == "" || found || !dm.win.more {
		if b.anchor != "" && !found {
			notice.Report("%s", couldNotReturn)
		}
		return a.withoutBookmark(id)
	}
	cursor := dm.oldestRecord()
	if cursor == "" {
		return a.withoutBookmark(id)
	}
	next := *dm
	next.win.seek = seekState{on: true, mark: b}
	return a.withDM(id, next).askOlder(id, cursor)
}
