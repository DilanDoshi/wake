package ui

// A turn's clock: when it opened, and what closes it. The heartbeat's age and the
// DM's done line both read it, so it opens once per turn - on the first report that
// has a turn behind it - and never on a report that merely repeats the state.
//
// Working and silent open it: a send after a long idle gap reports silent before the
// working that follows, and only `working` used to open it, so that turn wore the
// last one's start. Blocked opens it only for a turn this window sent
// (openBlockedTurns): an ask with no turn behind it - a background subagent's, on
// an idle agent - is no turn, so it keeps the last turn's figures and draws no done
// line when it ends.

import (
	"github.com/DilanDoshi/wake/internal/rpc"
)

// turnOpened is a with a turn's clock started now.
func (a Agent) turnOpened() Agent {
	a.turnOpen, a.startedAt = true, clock()
	// A Working *first* report (empty prior state) is a turn already in
	// flight at attach, whose start we did not see - so it earns no done line.
	a.watchedStart = a.State != ""
	// A new turn owns the count as well as the clock, and clearing it
	// *here* is what covers the ends fold cannot see. Every `result`
	// frame reaches KindTurnEnd, interrupted ones included - but a turn
	// can end with no result at all: ⌃C closes stdin on a working agent,
	// and the next thing that session does is a new turn under this same
	// record. Clearing only at the end carried the parked turn's figure
	// into it and every turn after.
	a.TurnTokens, a.turnDone, a.turnCur = 0, 0, 0
	return a
}

// turnReported is a, whose last state is still its own, after a report naming state:
// the clock opens or closes, and a witnessed turn's end is captured for the done line.
func (a Agent) turnReported(state string) Agent {
	switch {
	case (state == rpc.StateWorking || state == rpc.StateSilent) && !a.turnOpen:
		a = a.turnOpened()
	case state == rpc.StateIdle && turnInFlight(a.State):
		// The working→idle edge of a witnessed turn. Two facts ride it. The done
		// line's duration, gated on watchedStart (a turn whose start we saw). And
		// inDM: fold clears it on the KindTurnEnd event, but a frame gap can eat
		// that event and leave it stale, wrongly holding this agent's next turn's
		// prose out of the room - so the report is the gap-robust second observable
		// of the same turn-end. Not gated on watchedStart: a turn joined mid-flight
		// still ended here. spoke is left to fold - clearing it before a late
		// KindTurnEnd would draw a spurious finished marker. See docs/notes/bugs.md.
		a.inDM = false
		if a.turnOpen && a.watchedStart {
			a.doneAt, a.turnDur = clock(), clock().Sub(a.startedAt)
		}
	}
	a.turnOpen = a.turnOpen && turnInFlight(state)
	return a
}

// openBlockedTurns opens the clock of an agent that is blocked on a turn this window
// sent it, before any report says working: the send is in flight (inflight) and the
// daemon's report is the ask. One this window did not send is opened by the working
// report that follows it.
func (a App) openBlockedTurns() App {
	for id := range a.inflight {
		if agent, ok := a.fleet.agents[id]; ok && agent.State == rpc.StateBlocked && !agent.turnOpen {
			a.fleet = a.fleet.withAgent(id, agent.turnOpened())
		}
	}
	return a
}

// withAgent is f with one agent's record replaced, copy on write.
func (f Fleet) withAgent(id string, a Agent) Fleet {
	f = f.copy()
	f.agents[id] = a
	return f
}
