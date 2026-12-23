package ui

// A conversation that comes back with what it already said.
//
// `/resume` brought the process back and the pane opened with no account of
// itself: the model still had the whole conversation - claude keeps the
// transcript, which is why Wake can own almost no state - and the operator had
// none of it. The same emptiness greets a reattach, and a room reopened over a
// fleet that was running before this window existed.
//
// Wake does not read that file. The daemon does, through core's airlock, and
// answers with events - so this asks a question and folds an answer, which is
// the whole of the feature on this side.

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// historyFailed names the write that could not happen, so the notice row says
// what was being asked for rather than only what the socket said about it.
const historyFailed = "asking what this conversation already said"

// askHistory requests the conversation on disk for a session, once.
//
// Only for a DM this client has just built: a conversation already holding
// events has either been read once or is live, and asking again would prepend a
// second copy of everything under it. `asked` is per client and per session,
// which is the same scope App.dms has - a reattach builds new DMs and asks
// again, which is right, because it is a new window with nothing in it.
func (a App) askHistory(id string) App {
	if _, asked := a.askedHistory[id]; id == "" || asked {
		return a
	}
	a = a.withHistoryAsked(id)
	a.pendingHistory = append(append([]string(nil), a.pendingHistory...), id)
	return a
}

// takeHistoryAsks drains what openDMWith queued into one command.
//
// Queued rather than written where the conversation opens, because opening one
// is reached from six places - a key, a click, the finder, next-blocked, a fork
// arriving, a spawn arriving - and only two of them are in a position to return
// a tea.Cmd. One drain at the top of Update is one seam instead of six
// signatures, and it is the same shape App.write already has: one command,
// however many frames.
func (a App) takeHistoryAsks() (App, tea.Cmd) {
	// A workflow view opened from the sidebar owes a read off disk the same way
	// and for the same reason: its open keys and its click return no command.
	a, runs := a.takeWorkflowAsks()
	a, subs := a.takeSubagentAsks()
	runs = tea.Batch(runs, subs)
	if len(a.pendingHistory)+len(a.pendingOlder) == 0 {
		return a, runs
	}
	frames := make([]rpc.Frame, 0, len(a.pendingHistory)+len(a.pendingOlder))
	for _, id := range a.pendingHistory {
		frames = append(frames, a.firstRead(id))
	}
	for _, ask := range a.pendingOlder {
		// The cursor is also the request's id: the daemon echoes it, and the reply
		// is the page in flight only if it names the record asked before.
		frames = append(frames, rpc.Frame{Kind: rpc.FrameHistory, SessionID: ask.id, MessageID: ask.before, RequestID: ask.before})
	}
	a.pendingHistory, a.pendingOlder = nil, nil
	return a, tea.Batch(a.write(historyFailed, frames...), runs)
}

// firstRead is the ask a conversation opens with: the newest page, or - for one opened on a
// search hit - the page around the hit's message, under the message as its request id.
func (a App) firstRead(id string) rpc.Frame {
	if b, ok := a.bookmarks[id]; ok && b.landing {
		return rpc.Frame{Kind: rpc.FrameHistory, SessionID: id, MessageID: b.anchor, RequestID: b.anchor, Around: true}
	}
	return rpc.Frame{Kind: rpc.FrameHistory, SessionID: id}
}

// historyArrived folds the answer into the conversation it names.
//
// **An event that landed while the disk was read is in both**, claude writing a
// turn to its transcript and streaming it, and it is drawn once: every event
// carries its record's uuid, live and restored, so the fold drops the read's copy
// of what the conversation already holds (DM.withoutHeld). This used to drop the
// whole reply instead, and forget the ask so the next open tried again - a rule
// that left a busy agent's pane with no history at all when it was the ordinary
// case, and that closing a conversation for good would have made the common one.
//
// Dropped if the conversation has gone: this is a DM that was never opened, or
// one whose client reattached mid-flight, or one let go since (⌃W frees it).
//
// And dropped if the ask was invalidated - a /clear blanks the pane and drops
// its ask (observe), so a pre-clear reply still in flight must not prepend the
// pre-clear transcript, resurrecting history the model no longer has.
// Membership of the ask is what tells the two apart. See clear.go.
func (a App) historyArrived(f rpc.Frame) App {
	// A reply for a conversation the pane world does not hold is the board's - see
	// boardHistoryArrived (boardtranscript.go). The two asks are mutually exclusive
	// per id (the board is drawn instead of panes, so no pane opens while it is up),
	// so this never steals a pane's reply. One wire and one DM.Before fold serve
	// both; only the map the reply lands in differs.
	dm, ok := a.dms[f.SessionID]
	if !ok && f.RequestID != "" {
		return a // an older page for a conversation let go: nobody asked for it, and it is no tile's tail
	}
	if !ok {
		return a.boardHistoryArrived(f)
	}
	if f.RequestID != "" && !a.isLanding(f) {
		return a.olderArrived(f, dm)
	}
	if dm.win.loading != "" {
		// An older page was asked for and the newest was answered: a daemon from
		// before pages cannot be asked for one, so this window has no older to read.
		next := *dm
		next.win.more = false
		a = a.withDM(f.SessionID, next).olderAbandoned(f.SessionID)
		dm = a.dms[f.SessionID]
	}
	if _, asked := a.askedHistory[f.SessionID]; !asked {
		return a
	}
	if len(f.Events) == 0 {
		if a.isLanding(f) {
			notice.Report("%s", searchMessageGone)
		}
		return a.withoutBookmark(f.SessionID)
	}
	// The disk read is authoritative, so the seed is dropped as it folds - in the
	// ordinary case the read carries the same turns and keeping the seed would
	// draw them twice. A room turn older than the read's bounded tail is not in
	// the fold and is lost with the seed, but that is the disk read's own tail
	// bound rather than a regression. See roomseed.go.
	var mark *bookmark
	if b, held := a.bookmarks[f.SessionID]; held {
		mark = &b
	}
	base := dm.withoutSeed()
	landing := mark != nil && a.isLanding(f)
	if landing && f.Behind {
		base = base.detachedHere()
	}
	next, found := base.restoredFrom(f.Events, f.More, mark)
	if landing && found {
		next.win.landed, next.win.landedAt = true, next.tr.scroll
	}
	a = a.withDM(f.SessionID, next)
	return a.restored(f.SessionID, found).windowScrolled(f.SessionID)
}

// withHistoryAsked records that this session's transcript has been asked for.
//
// Copied on write for the reason App.dms is: Bubble Tea hands models around by
// value, and a shared map makes a discarded App's decisions stick to the live
// one.
func (a App) withHistoryAsked(id string) App {
	next := make(map[string]struct{}, len(a.askedHistory)+1)
	for k := range a.askedHistory {
		next[k] = struct{}{}
	}
	next[id] = struct{}{}
	a.askedHistory = next
	return a
}

// forgetHistoryAsk lets a conversation be asked about again.
func (a App) forgetHistoryAsk(id string) App {
	next := make(map[string]struct{}, len(a.askedHistory))
	for k := range a.askedHistory {
		if k != id {
			next[k] = struct{}{}
		}
	}
	a.askedHistory = next
	return a
}
