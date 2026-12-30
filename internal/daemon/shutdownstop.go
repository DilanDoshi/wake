package daemon

// How the daemon stops one agent: shutdown's stop of each, and /quit.
//
// A stop interrupts first, as Esc does, so a turn in flight ends at once and an
// ask outstanding is withdrawn where a bare stdin close would deny it; a queued
// message is cancelled, since run after the interrupt it would start a turn the
// stop then kills. An interrupt between turns is a no-op claude answers
// (interrupt-idle.jsonl), so nothing judges which agents are busy. Closing stdin
// follows, and what the agent started is swept as it ends. Only an agent that
// ignored both is ended by force, once the grace has run (owner's 2026-11-22
// ruling; ⌃Q's interrupt is 2026-11-07's).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// interruptThenStop is that order for one agent. It is run on its own goroutine
// because a write can block where a stop cannot: stdin closes behind the
// interrupt, and a write that never returns leaves the agent to the grace's kill.
func interruptThenStop(a *agent) {
	if _, err := a.sess.InterruptAll(); err != nil {
		logf("wake: could not interrupt session %s on the way out: %v", a.id, err)
	}
	stopLogged(a)
}

// stopForShutdown is shutdown's stop of one agent: `wake stop`, ⌃Q and a signal
// all interrupt first.
func (s *server) stopForShutdown(a *agent) {
	if !a.inputOpen() {
		stopLogged(a)
		return
	}
	s.start(func() { interruptThenStop(a) })
}

// quitAgent is /quit: the agent is interrupted, stopped and swept, and ended by
// force if it has not exited by the end of the grace. The world is noted while
// claude lives, since once it exits its shells are nobody's child. The grace is
// armed on a goroutine of its own and whatever becomes of the interrupt: an
// agent that reads nothing is the one it exists for. A second /quit starts
// nothing more, and an agent that has ended is refused.
func (s *server) quitAgent(a *agent) error {
	select {
	case <-a.gone:
		return fmt.Errorf("session %s has ended", a.id)
	default:
	}
	if !a.markQuitting() {
		return nil
	}
	s.forgetReady(a.id) // an operator's quit is not a crash for the next daemon to undo
	grace := quitGrace
	logf("wake: session %s is being quit: interrupted, then stopped, and ended by force if it outlasts %v", a.id, grace)
	s.start(func() {
		a.noteWorld()
		interruptThenStop(a)
	})
	s.start(func() { s.endAfterGrace([]*agent{a}, grace, false) })
	return nil
}

// keptEndWait is how long a shutdown waits, past its kill, for the agents it killed to end: the
// ones whose park it kept have their records in the book before the clients close, and a frozen
// group is thawed only once its kill has landed.
const keptEndWait = 500 * time.Millisecond

// endAfterGrace waits up to grace for each agent to end on its own, then freezes
// the ones that have not, notes their world, so a group started during the grace
// is caught, and ends them by force. The wait is on the agent's real end, never a
// poll.
//
// The freeze is what makes the listing the last word (BUG-123): a running agent
// can start a group of its own at any moment, and one started between the listing
// and the kill is nobody's child once the agent is dead. **Every way out of here
// thaws what it froze** (the deferred thaw is registered before the freeze, held by `TestEveryFreezeIsPrecededByADeferredThaw`):
// the listing failing, an agent that ended on its own in the gap, a kill that did
// not land, a panic. It waits for each ending first, since the kill is core's, on
// its own goroutine, and a thaw ahead of it would hand the agent back the window
// the freeze closed; an ended agent's group is dead (the kill is the group's), or
// is what a park keeps, which a thaw leaves as it was.
func (s *server) endAfterGrace(agents []*agent, grace time.Duration, parking bool) {
	ctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	for _, a := range agents {
		select {
		case <-a.gone:
		case <-ctx.Done():
		}
	}
	var late []*agent
	for _, a := range agents {
		if !a.finished() {
			late = append(late, a)
		}
	}
	if len(late) == 0 {
		return
	}
	var held frozenGroups
	defer held.thaw() // registered before the first signal, so no way out of the freeze below skips it
	held.freeze(late)
	s.noteFleet(late)
	for _, a := range late {
		logf("wake: session %s did not end within %v of being stopped; ending its process group", a.id, grace)
		a.endForShutdown(parking)
	}
	// A park kept past the kill is booked once the process is gone, and the book is
	// read the moment the clients close: wait for those endings. A killed group ends
	// in milliseconds, so this is short; one that does not is shutdownWait's to bound.
	gone, cancelGone := context.WithTimeout(context.Background(), keptEndWait)
	defer cancelGone()
	for _, a := range late {
		select {
		case <-a.gone:
		case <-gone.Done():
		}
	}
}

// frozenGroups are the process groups a grace's end has stopped, so it can thaw
// them. See endAfterGrace.
type frozenGroups struct{ pgids []int }

// freeze stops each agent's process group where it stands.
func (f *frozenGroups) freeze(agents []*agent) {
	for _, a := range agents {
		pgid := a.sess.Pgid()
		switch err := core.FreezeGroup(pgid); {
		case err == nil:
			f.pgids = append(f.pgids, pgid)
		case !errors.Is(err, os.ErrProcessDone): // an empty group has nothing to freeze
			logf("wake: session %s could not be frozen for its ending: %v", a.id, err)
		}
	}
}

// thaw lets every group go that freeze stopped, and forgets them.
func (f *frozenGroups) thaw() {
	for _, pgid := range f.pgids {
		if err := core.ThawGroup(pgid); err != nil && !errors.Is(err, os.ErrProcessDone) {
			logf("wake: process group %d could not be thawed: %v", pgid, err)
		}
	}
	f.pgids = nil
}

func stopLogged(a *agent) {
	if err := a.stop(); err != nil {
		logf("wake: stopping session %s: %v", a.id, err)
	}
}

// inputOpen reports whether this agent's stdin still takes a line: not stopped,
// ended or parked. An interrupt to one that is would only fail and be logged.
func (a *agent) inputOpen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.stopped && !a.ended && !a.parked
}
