package ui

// Reading older pages of a conversation, and coming back from a window that has
// let its newest end go.
//
// The trigger is the reader and nothing else: a scroll that lands on the top row
// of a window with an older page asks for it, once at a time per pane; a scroll
// that lands on the bottom row of a detached window reads the newest page again.
// Never per frame and never on a timer.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// historyAsk is a page of a conversation asked for before a record.
type historyAsk struct {
	id, before string
}

// windowScrolled is what a scroll, or a page landing, owes the conversation it
// moved: the older page the reader has reached the top of, or the newest page a
// detached window's reader has come back down to - down being the way they moved,
// which a page that fits its pane cannot be told by: it sits at its bottom whatever
// the reader does, and a page arriving, or a wheel up, is not a way back. Asked of
// the DM the move was made in, so it costs a map read and two comparisons.
func (a App) windowScrolled(id string, down bool) App {
	if dm := a.dms[id]; dm != nil && down && dm.win.detached && dm.tr.atBottom() {
		return a.reloadNewest(id)
	}
	return a.olderWanted(id)
}

// olderWanted asks for the older page a reader at the top of a window is owed.
// It is also what a landing page owes a pane that is still short of its own top
// (a transcript that does not fill it), and never starts a window over: only a
// reader's own move down to a detached window's bottom does.
func (a App) olderWanted(id string) App {
	if dm := a.dms[id]; dm != nil {
		if cursor, ok := dm.wantsOlder(); ok {
			return a.askOlder(id, cursor)
		}
	}
	return a
}

// olderAbandoned lets a pane go on from an older ask that will not be answered: the
// daemon refused it, the reply was dropped in a gap, or the daemon is too old to
// page. The loading row goes, a place being looked for is let go, and the next
// scroll to the top may ask again.
func (a App) olderAbandoned(id string) App {
	dm := a.dms[id]
	if dm == nil || (dm.win.loading == "" && !dm.win.seek.on) {
		return a
	}
	next := *dm
	next.win.loading, next.win.seek = "", seekState{}
	next.tr.prefix = next.topPrefix()
	return a.withDM(id, next).withoutBookmark(id)
}

// renumbered lets go of what a highlight, or the click a double-click is counting,
// names in a conversation whose lines a landing page has just renumbered.
func (a App) renumbered(id string) App {
	if a.sel.pane == id {
		a = a.cleared()
	}
	if a.clicks.kept.pane == id {
		a.clicks.kept = selection{}
	}
	return a
}

// askOlder reads the page before a record: the row above the first line says so,
// and the reader is on it.
func (a App) askOlder(id, cursor string) App {
	next := *a.dms[id]
	next.win.loading = cursor
	if !next.win.seek.on {
		next.tr.prefix = next.topPrefix()
		next.tr.scroll = next.tr.first()
	}
	return a.withDM(id, next).queuedOlder(id, cursor)
}

// queuedOlder writes the ask at the next Update, as the first read is (history.go).
func (a App) queuedOlder(id, cursor string) App {
	a.pendingOlder = append(slices.Clone(a.pendingOlder), historyAsk{id: id, before: cursor})
	return a
}

// olderArrived folds a page into the conversation that asked for it.
func (a App) olderArrived(f rpc.Frame, dm *DM) App {
	id := f.SessionID
	if f.RequestID != dm.win.loading {
		return a // not the page in flight: a window let go and reopened, or reset
	}
	d := *dm
	if d.pageEdge() != f.RequestID {
		// The oldest events went to the retention while the page was read, so it
		// would land above a gap. The next scroll to the top asks again.
		d.win.loading, d.win.seek = "", seekState{}
		d.tr.prefix = d.topPrefix()
		return a.withDM(id, d).withoutBookmark(id)
	}
	if d.win.seek.on {
		return a.seekPage(id, d, f)
	}
	return a.renumbered(id).withDM(id, d.withOlder(f.Events, f.More)).olderWanted(id)
}

// seekPage takes a page read for a reopened conversation's place: held unrendered
// until the place is in it, or until the window's bound says it is out of reach.
func (a App) seekPage(id string, d DM, f rpc.Frame) App {
	s := d.win.seek
	s.pages = append(slices.Clone(f.Events), s.pages...)
	d.win.loading = ""
	found := slices.ContainsFunc(s.pages, func(ev core.Event) bool { return ev.MessageID == s.mark.anchor })
	switch {
	case found:
		d.win.seek, d.win.more = seekState{}, f.More
		page := s.pages
		for _, ev := range page {
			d = d.observedTool(ev)
		}
		d, _ = d.prepended(d.storable(d.namedSends(page)), &s.mark)
		return a.renumbered(id).withDM(id, d).withoutBookmark(id)
	case f.More && d.events.count()+len(s.pages) < dmRetentionEvents && len(s.pages) > 0 && s.pages[0].MessageID != "":
		d.win.seek, d.win.loading = s, s.pages[0].MessageID
		return a.withDM(id, d).queuedOlder(id, d.win.loading)
	}
	d.win.seek = seekState{}
	d.tr.prefix = d.topPrefix()
	notice.Report("%s", map[bool]string{true: couldNotReturnFar, false: couldNotReturnGone}[f.More])
	return a.withDM(id, d).withoutBookmark(id)
}

// reloadNewest reads the newest page again for a window that let its newest end
// go: the pane re-reads itself as a rewind does (resetDM), the draft kept.
func (a App) reloadNewest(id string) App {
	a.pendingOlder = slices.DeleteFunc(slices.Clone(a.pendingOlder), func(k historyAsk) bool { return k.id == id })
	return a.resetDM(id).forgetHistoryAsk(id).askHistory(id)
}
