package daemon

// What keeps cloud agents' states and conversations current, and what it costs.
//
// One loop, one goroutine, alive only while the fleet holds a cloud agent and a
// window is attached. Each turn it asks the helper for the account's cloud
// sessions (0.2 s, no model turn), folds the states into the rows, and copies down
// the conversations that need it, one at a time:
//
//   - a row nobody has copied yet, once;
//   - a row whose state changed, once (its answer, or its question, has arrived);
//   - a row a window has on screen and that is working, every cloudReadEvery.
//
// A copy measured 2 s and about 1 CPU second, so it is never per frame and never
// per agent at once. This is the ruled exception to "no poll" (decisions.md,
// 2026-12-29), the /mcp sign-in's 2 s check's kind: it runs only while there is a
// cloud row to watch and someone to show it to, and ends with either.

import (
	"context"
	"sync"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// The loop's periods, vars only so tests can compress them: cloudPollEvery is the
// state check's, cloudPollSlow the one after a listing that failed, and
// cloudReadEvery how stale a watched, working conversation may get.
var (
	cloudPollEvery = 5 * time.Second
	cloudPollSlow  = 30 * time.Second
	cloudReadEvery = 10 * time.Second
	// cloudRetryAfter is how long a copy that failed waits: a teleport is a process, and a
	// session claude cannot copy would otherwise cost one every poll.
	cloudRetryAfter = time.Minute
	// cloudFirstReadWithin is how long after it is made a row is copied once whether or not a
	// window is looking, and cloudSendReadAfter how long after a message the answer is read once.
	cloudFirstReadWithin = 2 * time.Minute
	cloudSendReadAfter   = 8 * time.Second
)

// cloudWatch is whether the loop is running, and how to nudge it.
type cloudWatch struct {
	mu      sync.Mutex
	running bool
	nudge   chan struct{}
}

// cloudKick starts the loop if it has work and nobody running it, and nudges it
// otherwise. Called when a row is added, a window attaches or a watch arrives.
func (s *server) cloudKick() {
	c := s.cloud()
	w := &c.watch
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.nudge == nil {
		w.nudge = make(chan struct{}, 1)
	}
	select {
	case w.nudge <- struct{}{}:
	default:
	}
	if w.running || !s.cloudHasWork() {
		return
	}
	w.running = true
	s.start(s.cloudLoop)
}

// cloudHasWork is whether there is a cloud row to watch and a window to show it to.
func (s *server) cloudHasWork() bool {
	if len(s.cloud().ids()) == 0 || s.life.Err() != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.clients) > 0
}

func (s *server) cloudLoop() {
	c := s.cloud()
	w := &c.watch
	for {
		wait := cloudPollEvery
		if err := s.cloudPoll(s.life); err != nil {
			wait = cloudPollSlow
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-w.nudge:
		case <-s.life.Done():
		}
		timer.Stop()
		w.mu.Lock()
		if !s.cloudHasWork() {
			w.running = false
			w.mu.Unlock()
			c.runner.Close() // no row to list, or nobody to show it to
			return
		}
		w.mu.Unlock()
	}
}

// cloudPoll is one turn: the listing folded into the rows, then the copies owed.
// A listing that failed leaves every row's state unknown rather than as it was.
func (s *server) cloudPoll(ctx context.Context) error {
	c := s.cloud()
	rows, err := c.runner.Rows(ctx)
	if err != nil {
		logf("wake: could not list the cloud sessions: %v", err)
		rows = nil
	}
	if c.applyRows(rows, err == nil) {
		s.pushStatus()
	}
	for _, id := range c.dueReads(time.Now()) {
		if ctx.Err() != nil {
			break
		}
		s.cloudRead(ctx, id)
	}
	return err
}

// applyRows folds a listing into the rows by title and reports whether anything a
// report carries changed. A title two sessions share, or none the listing carries,
// is no state: it is unknown, never a guess. ok is false for a failed listing.
func (c *cloudSet) applyRows(rows []core.CloudRow, ok bool) (changed bool) {
	count := make(map[string]int, len(rows))
	by := make(map[string]core.CloudRow, len(rows))
	for _, r := range rows {
		count[r.Name]++
		by[r.Name] = r
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, a := range c.rows {
		state, known := core.CloudStateUnknown, false
		if row, listed := by[a.Title]; ok && listed && count[a.Title] == 1 && row.State != core.CloudStateUnknown {
			state, known = row.State, true
		}
		if state != a.state || known != a.known {
			if known {
				a.edge, a.edgeAt = true, time.Time{}
			}
			a.state, a.known = state, known
			changed = true
		}
	}
	return changed
}

// dueReads is the rows to copy down now, and clears the reason they were due.
func (c *cloudSet) dueReads(now time.Time) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var due []string
	for id, a := range c.rows {
		watched := now.Sub(a.watchedAt) < rpc.CloudWatchFor
		switch {
		case a.reading || now.Before(a.retryAt):
		case a.copy == "":
			// Never copied: when somebody is looking, or it has only just been made. A row a
			// restart brought back is read when a window opens it, never all at once.
			if watched || now.Sub(a.Started) < cloudFirstReadWithin {
				due = append(due, id)
			}
		case a.edge && !now.Before(a.edgeAt):
			due = append(due, id)
		case watched && (a.state == core.CloudRunning || !a.known) && now.Sub(a.readAt) >= cloudReadEvery:
			due = append(due, id)
		}
	}
	return due
}

// noteWatched records that a window has this conversation on screen.
func (c *cloudSet) noteWatched(id string, at time.Time) {
	c.update(id, func(a *cloudAgent) bool { a.watchedAt = at; return false })
}
