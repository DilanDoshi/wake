package daemon

// Reopening the fleet a ⌃Q or a signal parked (owner's 2026-12-09 ruling,
// reversing "a daemon restores nothing"). A daemon still starts empty, so a
// `wake status` never relaunches a fleet; a verb that opens the room, and
// `wake attach` for a name the fleet holds parked, sends FrameReopen, and each park record the quit marked comes back as it
// was left (parkedRecord.Left): an idle agent idle, with nothing sent; a working
// one resumed with one "continue"; one parked by hand as a parked row. A crash
// marks nothing, so a crashed fleet reopens empty and /resume all brings it back.

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// noConversationToResume follows the names in the one line a reopen says of the sessions
// it could not bring back for want of a transcript: a fork opened and quit before its
// first turn writes none, and claude ages old ones out, so it claims no more than that.
const noConversationToResume = " no saved conversation to resume, so there was nothing to bring back"

// reopenOrder is the marked records in the order a reopen takes them: the manager,
// then the working, then the idle - so under a cap the fleet's most alive agents
// get the slots - the oldest park first within each, and what stays parked last.
func reopenOrder(recs []parkedRecord) []parkedRecord {
	out := slices.DeleteFunc(slices.Clone(recs), func(r parkedRecord) bool { return r.leftMark() == "" })
	slices.SortStableFunc(out, func(a, b parkedRecord) int {
		return cmp.Or(
			cmp.Compare(reopenRank(a), reopenRank(b)),
			a.Parked.Compare(b.Parked),
			strings.Compare(a.ID, b.ID))
	})
	return out
}

func reopenRank(r parkedRecord) int {
	switch {
	case r.leftMark() == leftParked:
		return 3
	case r.Name == core.ManagerName:
		return 0
	case r.leftMark() == leftWorking:
		return 1
	}
	return 2
}

// reopen brings back what the last quit left, once: a mark is spent the moment
// it is read, so a second window, or the same one asking twice, finds nothing.
// One reopen runs at a time, and a quit that begins in the middle of one leaves
// the marks it had not reached as they were: the launches it refuses are no
// reason to spend them.
func (s *server) reopen(ctx context.Context, c *client) {
	s.reopenMu.Lock()
	defer s.reopenMu.Unlock()
	// Each launch confirms to its caller with a status report, and c asked for one
	// reply, its own FrameStatus after this: a launch answers a client of nobody's,
	// and only what it refused is passed on.
	quiet := newClient(nil)
	var gone []string // sessions with nothing to bring back, said in one line: a window keeps one notice
	for _, rec := range reopenOrder(s.parked.records()) {
		if s.stopping(ctx) {
			return
		}
		// A session that never took a turn has no transcript, and claude refuses to
		// resume one: nothing to bring back, so no process and no row (parkedStatuses
		// offers none either) - but it was on the roster at the quit, so the window is
		// told. A manager nobody spoke to is started afresh by the verb, and not named.
		if _, ran := transcriptPath(rec.ID); !ran {
			s.spendMark(rec)
			if rec.Name != core.ManagerName {
				gone = append(gone, rec.Name)
			}
			continue
		}
		if rec.leftMark() != leftParked && s.reopenOne(c, quiet, rec) {
			continue
		}
		if s.stopping(ctx) {
			return
		}
		s.holdParked(rec)
	}
	if len(gone) > 0 {
		verb := " has"
		if len(gone) > 1 {
			verb = " have"
		}
		c.enqueue(errorFrame("", strings.Join(gone, ", ")+verb+noConversationToResume))
	}
	s.pushStatus()
}

// reopenOne wakes one marked record, reporting whether a process is running. A
// single wake is no new session and the cap does not refuse it (livecap_test.go),
// but a fleet's worth at once is bounded by the cap the operator set for how
// many run at a time: the ones that do not fit stay parked, said once each.
func (s *server) reopenOne(c, quiet *client, rec parkedRecord) bool {
	if n, limit := s.liveCount(), s.agentCap(); n >= limit {
		c.enqueue(errorFrame(rec.ID, "the reopen left "+rec.Name+" parked: "+capRefusal(n, limit)))
		return false
	}
	woken := s.unparkRecord(quiet, rec.ID)
	for refused := range queuedFor(quiet) {
		if refused.Kind == rpc.FrameError {
			c.enqueue(refused)
		}
	}
	if !woken {
		return false
	}
	if rec.leftMark() == leftWorking {
		s.holdReopen(c, rec.ID)
	}
	return true
}

// queuedFor is what has been queued for a client no connection reads.
func queuedFor(c *client) func(yield func(rpc.Frame) bool) {
	return func(yield func(rpc.Frame) bool) {
		for {
			select {
			case f := <-c.out:
				if !yield(f) {
					return
				}
			default:
				return
			}
		}
	}
}

// spendMark clears a record's mark in the book, returning the record and whether
// the book took it.
func (s *server) spendMark(rec parkedRecord) (parkedRecord, bool) {
	rec.Left = ""
	if err := s.parked.add(rec); err != nil {
		logf("wake: session %s is parked but its mark could not be cleared in the book: %v", rec.ID, err)
		return rec, false
	}
	return rec, true
}

// holdParked puts a record back as a parked row, its mark spent: the agents the
// quit found parked, and any a wake was refused (the refusal has been said).
func (s *server) holdParked(rec parkedRecord) {
	rec, durable := s.spendMark(rec)
	name, err := s.restoredName(rec.Name)
	if err != nil {
		if rec.Name == core.ManagerName {
			// Under a pooled name it would wake as an ordinary agent holding the
			// manager's conversation and none of its scope: it stays in the book.
			logf("wake: the manager's record %s stays in the book, another manager owns the name (%v)", rec.ID, err)
			return
		}
		logf("wake: parked session %s cannot have the name %q back (%v), so it is parked under another", rec.ID, rec.Name, err)
		if name, err = s.names.claim(""); err != nil {
			logf("wake: no name is free for parked session %s, so it stays in the book alone: %v", rec.ID, err)
			return
		}
	}
	if !s.register(parkedAgent(rec, name, durable)) {
		s.names.release(name)
	}
}

// holdReopen holds a working agent's "continue" until c has its history: the
// room drops a session's whole restored past once anything of it has been drawn
// since the ask (roomHistoryArrived), and a resume line is drawn at once.
func (s *server) holdReopen(c *client, id string) {
	if a, ok := s.agent(id); ok {
		a.mu.Lock()
		a.reopenFor = c
		a.mu.Unlock()
	}
}

// releaseReopened lets c's agent id be resumed: c has been sent its history.
func (s *server) releaseReopened(c *client, id string) {
	if a, ok := s.agent(id); ok && a.openReopen(c) {
		s.limitHit()
	}
}

// releaseReopenedBy lets every agent held for c be resumed, for a window that
// went before it asked for their history.
func (s *server) releaseReopenedBy(c *client) {
	s.mu.Lock()
	agents := make([]*agent, 0, len(s.agents))
	for _, a := range s.agents {
		agents = append(agents, a)
	}
	s.mu.Unlock()
	released := false
	for _, a := range agents {
		released = a.openReopen(c) || released
	}
	if released {
		s.limitHit()
	}
}

// openReopen ends a's wait for c and owes it its "continue", reporting whether it
// was waiting for c.
func (a *agent) openReopen(c *client) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.reopenFor == nil || a.reopenFor != c {
		return false
	}
	a.reopenFor = nil
	a.limit = usageStop{at: time.Now(), reopened: true}
	return true
}

// resumeReopened resumes each ready agent a reopen owes its "continue".
func (s *server) resumeReopened() {
	for a, stop := range s.limited() {
		if stop.reopened && stop.ready {
			s.resume(a, stop.at, "the fleet was reopened", loginTry{})
		}
	}
}

// markLeft notes what this agent is doing as a parking quit begins, by the
// state the roster draws: a turn open, a blocked ask included, is working. An
// ended agent has nothing to bring back and is left unmarked. An agent the
// operator parked by hand is parked, whatever its turn is still doing.
func (a *agent) markLeft() {
	a.mu.Lock()
	defer a.mu.Unlock()
	// A ⌃C park already in flight, stdin closed behind a turn still running, cannot be
	// interrupted: the quit waits out the grace and, if the turn outlasts it, ends the
	// agent by force and keeps the park (BUG-106; endForShutdown). It is booked
	// parked, a ▪ row on the reopen, with nothing sent: the operator parked it.
	a.handParked = a.parking && a.stopped && !a.ended
	defer func() {
		if a.handParked {
			a.left = leftParked
		}
	}()
	switch a.stateLocked(time.Now()) {
	case rpc.StateParked:
		a.left = leftParked
	case rpc.StateIdle:
		a.left = leftIdle
		if a.reopenFor != nil || a.limit.stopped() {
			// Its continue is still owed: a reopened one's history is not yet read, and a limit's or an
			// unreachable API's resume lives in this daemon's memory alone, so the next daemon owes it.
			a.left = leftWorking
		}
	case rpc.StateWorking, rpc.StateBlocked, rpc.StateSilent:
		a.left = leftWorking
	}
}

// markHandParked puts leftParked on the row of an agent parked by hand before
// the quit, its timestamp kept: a reopen leaves it parked rather than waking it.
// A row completePark wrote moments ago already carries its own mark.
func (s *server) markHandParked(a *agent) error {
	a.mu.Lock()
	left := a.left
	a.mu.Unlock()
	rec, ok := s.parked.record(a.conversation())
	if left != leftParked || !ok || rec.leftMark() == leftParked {
		return nil
	}
	rec.Left = leftParked
	return s.parked.add(rec)
}
