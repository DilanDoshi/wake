package ui

// Landing on a search hit: the conversation opens on the message, wherever in the
// transcript it is. A closed conversation's place is looked for page by page from the
// newest and given up at the window's bound, which is far short of a week-old message in a
// long transcript, so a landing is a bookmark that says its first read is the page around
// the record (history.go's firstRead), and what comes back is held or the conversation does
// not have it: a record on a branch a rewind left is in the file and not in the conversation.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// searchMessageGone is what a landing says when the page around the message does not hold it.
const searchMessageGone = "that message is no longer in this conversation: a rewind left it on a branch the conversation does not follow"

// landingArrived folds what the daemon answered a landing's ask with: the page around the message,
// under the message as its request id. Any other reply is to an ask the window has since replaced -
// the newest page it opened with, say - and is nobody's. The page is not the newest, so what came
// live while it was read is not under it; one that lacks the message is the newest page the daemon
// fell back to, and says so.
func (a App) landingArrived(f rpc.Frame, dm *DM, b bookmark) App {
	id := f.SessionID
	if _, asked := a.askedHistory[id]; !asked || f.RequestID != b.anchor {
		return a
	}
	if len(f.Events) == 0 {
		notice.Report("%s", searchMessageGone)
		return a.withoutBookmark(id)
	}
	base := dm.emptied()
	if f.Behind {
		base = base.detachedHere()
	}
	next, found := base.restoredFrom(f.Events, f.More, &b)
	if !found {
		notice.Report("%s", searchMessageGone)
	}
	return a.renumbered(id).withDM(id, next).withoutBookmark(id)
}

// landingAbandoned lets go of a landing whose answer will not come - the daemon refused the read, or a
// gap dropped it - and reads the newest page in its place, as a first open does: a pane emptied for a
// page must not stay blank.
func (a App) landingAbandoned(id string) App {
	if b, ok := a.bookmarks[id]; !ok || !b.landing {
		return a
	}
	return a.withoutBookmark(id).forgetHistoryAsk(id).askHistory(id)
}

// withLandingBookmark makes id's next first read the page around rec, keeping what a closed
// conversation left in its bookmark that is not its place: the draft and its images.
func (a App) withLandingBookmark(id, rec string) App {
	b := a.bookmarks[id]
	b.anchor, b.nth, b.into, b.readThrough, b.landing = rec, 0, 0, "", true
	return a.withBookmark(id, b)
}

// landedOn puts the reader of id's conversation on the record rec of a hit, after the open.
// A conversation the window already held is scrolled to it if it holds it and read again
// around it if not, its draft kept; one opened just now has its first read queued, which the
// bookmark turns into the page around the record.
func (a App) landedOn(id, rec string, held bool) App {
	dm := a.dms[id]
	if !held || dm == nil {
		return a.withLandingBookmark(id, rec)
	}
	if at, ok := dm.indexOfRecord(rec); ok {
		return a.withDM(id, dm.scrolledToEvent(at, 0))
	}
	a.pendingOlder = slices.DeleteFunc(slices.Clone(a.pendingOlder), func(k historyAsk) bool { return k.id == id })
	return a.withLandingBookmark(id, rec).resetDM(id).forgetHistoryAsk(id).askHistory(id)
}
