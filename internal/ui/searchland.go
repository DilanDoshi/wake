package ui

// Landing on a search hit: the conversation opens on the message, wherever in the
// transcript it is. A closed conversation's place is looked for page by page from the
// newest and given up at the window's bound, which is far short of a week-old message in a
// long transcript, so a landing is a bookmark that says its first read is the page around
// the record (history.go's firstRead), and what comes back is held or the conversation does
// not have it: a record on a branch a rewind left is in the file and not in the conversation.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// searchMessageGone is what a landing says when the page around the message does not hold it.
const searchMessageGone = "that message is no longer in this conversation: a rewind left it on a branch the conversation does not follow"

// isLanding says a history reply is the page around a hit's message, which the window asked for.
func (a App) isLanding(f rpc.Frame) bool {
	b, ok := a.bookmarks[f.SessionID]
	return ok && b.landing && f.RequestID != "" && f.RequestID == b.anchor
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
		return a.withDM(id, dm.landedAtEvent(at))
	}
	a.pendingOlder = slices.DeleteFunc(slices.Clone(a.pendingOlder), func(k historyAsk) bool { return k.id == id })
	return a.withLandingBookmark(id, rec).resetDM(id).forgetHistoryAsk(id).askHistory(id)
}
