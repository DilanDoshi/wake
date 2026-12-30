package ui

// The line a DM draws above its composer: the working spinner while a turn is in
// flight, and the done summary once it has finished. Split from dm.go, which was
// a handful of lines under the hard maximum when the done line arrived - the same
// subject-split panedraw.go took. The line itself is beat.go's workingLine and
// doneLine; this is only which of them a DM shows, and the one row that costs.

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// composerGap is the blank row kept above the composer, so the input box sits
	// clear of the last line of output rather than crammed against it - Claude
	// Code's own spacing. Both panes keep it while nothing (a card, picker or
	// completion menu) is pinned there. Budgeted in baseChrome, or the pane draws
	// a row past what it was given and the alt screen scrolls.
	composerGap = 1

	// beatGap is the blank row above the working/done line, so it too sits clear
	// of the output. Its breathing room below is composerGap - one blank each side.
	beatGap = 1
)

// heartbeat is the line above the composer: the working line while a turn is in
// flight, the done line once it has finished, or "" for an agent that has done
// nothing this client saw. Drawn at the transcript's width so it lines up with
// the prose above it.
func (d DM) heartbeat() string {
	// Compaction runs between turns - each of its several result frames clears
	// the turn, so the agent is idle - which is exactly when the done line would
	// show. So it wins over both: a session plainly still working is not "done".
	if !d.compactingSince.IsZero() {
		return compactingLine(d.compactingSince, d.blockWidth())
	}
	if d.Agent.State == rpc.StateWorking {
		// A request claude is retrying takes the row: the turn is as old as the
		// working line would say, and this says why it has nothing to show.
		if d.retry.active() {
			return retryLine(d.retry, turnAge(d.Agent.State, d.Agent.startedAt), d.blockWidth())
		}
		line := workingLine(d.SessionID, d.Agent.State, d.Agent.Doing, d.Agent.startedAt, d.Agent.TurnTokens, d.blockWidth())
		// The loop clause is appended and the whole line re-truncated, so it never
		// runs past the row it is budgeted for; a tight width drops the clause first.
		if c := loopWorkingClause(d.Agent.loop); c != "" {
			line = ansi.Truncate(line+HintStyle.Render(c), d.blockWidth(), ellipsis)
		}
		return line
	}
	// A loop between iterations reads "still looping", not "done": the agent is
	// idle only because it is waiting for its next wakeup. Wins over the done line.
	if d.showsLoopWait() {
		loop := d.Agent.loop
		loop.NextFire = loop.NextFire.In(d.stamps.zone.location()) // the window's clock (stamps.go)
		return loopWaitLine(loop, d.blockWidth())
	}
	if d.showsDone() {
		return doneLine(d.SessionID, d.Agent.startedAt, d.Agent.doneAt.In(d.stamps.zone.location()), d.Agent.turnDur, d.blockWidth())
	}
	return ""
}

// showsLoopWait is whether the idle agent has an active /loop to say it is waiting
// on. The same gates as showsDone - idle, a quiet pane, no running subagent - so
// the waiting line and the done line are told apart only by whether a loop is
// live, never drawn at once.
func (d DM) showsLoopWait() bool {
	return d.Agent.State == rpc.StateIdle && d.Agent.loop.Active && !d.partial.shown() && !d.subRunning
}

// showsDone is whether the idle agent has a finished turn to summarise. Gated to
// idle: a parked or ended agent's standing is in the title, and a blocked one is
// still owed a turn. And gated to a quiet pane: a live streaming preview is a new
// turn in flight (one a daemon without claude's state frames reports idle, so
// State never returns to working - see notDone), and the summary must not draw
// over the sentence being written.
// And gated to no running subagent: fold keeps a subagent's frames from clearing
// the parent's doneAt (they are not the parent's turn), so a background subagent
// left the parent showing `✻ … done` while it worked on - subRunning, set by
// dmFor off Fleet.RunningTasks, closes that. The trade: a task row that never
// gets its terminal frame (dropped in a gap, or a subagent-failure path nothing
// records) keeps the line hidden until the agent's next turn or a park - a stuck
// row was only a phantom sidebar entry before and now costs the done line too.
func (d DM) showsDone() bool {
	return turnDone(d.Agent, d.subRunning) && !d.partial.shown()
}

// turnDone is whether an agent has finished a turn this client watched, with
// nothing of it still running - the DM's done line, and the roster's ✔ (see
// Fleet.done). One predicate so the two surfaces cannot disagree. A live loop
// is not done: it is waiting for its next wakeup (showsLoopWait). Nor is a turn
// the API failed: it ended, but nothing was done (withTurnOutcome).
func turnDone(a Agent, subRunning bool) bool {
	return a.State == rpc.StateIdle && !a.doneAt.IsZero() && !a.failed && !a.loop.Active && !subRunning && !a.cloudUnknown()
}

// hasBeat is whether the pane draws the line above the composer at all - the one
// row baseChrome and SetSize must both account for, or the pane is sized a row
// out and the alt screen scrolls on every draw.
func (d DM) hasBeat() bool {
	return !d.compactingSince.IsZero() || d.Agent.State == rpc.StateWorking || d.showsLoopWait() || d.showsDone()
}

// beatBarRows is the rows above the composer that are neither transcript nor the
// board: the working/done line with its gap, the composer's gap, and the status
// bar. Counts, not renders, because this runs on every View: the beat as a
// predicate, the bar from its cache. The composerGap is keyed on the raw menu
// field so this and View never disagree - a row out scrolls the alt screen.
func (d DM) beatBarRows() int {
	n := 0
	if d.hasBeat() {
		n += 1 + beatGap
	}
	if d.menu == "" { // composerGap, dropped when a menu hugs the box instead
		n += composerGap
	}
	return n + barRows(d.bar)
}
