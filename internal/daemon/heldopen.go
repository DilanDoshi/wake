package daemon

// A headless claude does not exit on stdin EOF while a background shell runs, so
// a stop or a park of an agent with one never completed: the row sat idle and the
// shell outlived /quit (BUG-75, BUG-76). Such an agent is ended once nothing it
// was given is still to run.

import (
	"github.com/DilanDoshi/wake/internal/core"
)

// stopWorld is the stop of an agent whose world is noted first, and which is then
// ended if a shell holds it open.
func (a *agent) stopWorld() error {
	a.noteWorld()
	err := a.stop()
	a.endIfHeldOpen()
	return err
}

// endIfHeldOpen ends a stopped agent claude would otherwise keep, once it is between
// turns: none open (claude opens one itself when a background task finishes), none
// owed, and no message Wake wrote still to run. endProcess, not kill, so a park's
// label survives for completePark. It notes the world once more first, for a shell
// that started after the stop's listing: a turn the stop let run can start one and
// end inside a slow listing, before stopped is set, and ending the agent unnoted
// leaves the shell to outlive the fleet (BUG-82). The check is made again after the
// listing, which can take a while: claude may have opened a turn of its own, or the
// shell ended, and its next turn end looks again.
//
// It is a park's backstop, not a quit's: an agent being quit was interrupted, which
// frees claude from its shell (checked live on 2.1.329), so it exits by itself and
// only the grace's kill is for one that does not.
func (a *agent) endIfHeldOpen() {
	if !a.heldOpen() {
		return
	}
	a.noteWorld()
	if !a.heldOpen() {
		return
	}
	logf("wake: session %s is held open by a background shell after its stop; ending its process", a.id)
	a.endProcess()
}

// heldOpen is whether a stopped agent is between turns with a shell claude would stay for.
func (a *agent) heldOpen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopped && !a.quitting && !a.ended && !a.owed && !a.turnOpen && len(a.unstarted) == 0 && a.runsShellLocked()
}

func (a *agent) runsShellLocked() bool {
	for _, ev := range a.runningTasks {
		if ev.Task != nil && ev.Task.Kind == core.TaskShell {
			return true
		}
	}
	return false
}

// markUnstarted notes a message written to claude that it has not taken up, and
// markTaken forgets it: its lifecycle says it started or will never run.
func (a *agent) markUnstarted(id string) {
	if id == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.unstarted == nil {
		a.unstarted = map[string]struct{}{}
	}
	a.unstarted[id] = struct{}{}
}

func (a *agent) markTaken(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.unstarted, id)
}

// opensTurn is whether an event is the parent's own words: the turn is running
// until its result, whoever asked for it.
func opensTurn(ev core.Event) bool {
	return ev.Subagent == nil && (ev.ModelOutput() || ev.Kind == core.KindMessageStart || ev.Kind == core.KindPartialText)
}
