package ui

// Moving the roster's cursor: one step through the list as it is ordered, the stops a
// step can land on, and the next agent that wants attention. Split from roster.go, which
// draws the roster, when that file reached the 800-line cap.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// Move steps the cursor through the list as it is currently ordered.
//
// The arithmetic normalises twice on purpose. Go's % keeps the sign of its left
// operand, so a single `(at+delta+len)%len` still yields a negative index for
// any delta below -len - and this is an exported method taking an int, where a
// negative index is a panic in the draw loop rather than a wrong row.
func (r Roster) Move(agents []Agent, subs subsOf, delta int) Roster {
	if len(agents) == 0 {
		return Roster{}
	}
	stops := channelStops(agents, subs)
	at := stopIndex(stops, r)
	if at < 0 && r.SelectedTask != "" {
		// The dispatch the cursor named has finished, so its row is simply gone
		// - walkable is rebuilt from what is running. The cursor falls back to
		// the agent it was under rather than to the top of the sidebar, which
		// at thirty agents is somewhere nobody was looking.
		at = stopIndex(stops, Roster{Selected: r.Selected, Box: r.Box})
	}
	if at < 0 && r.Selected != "" {
		// Its box is gone (the agent left that team), so the agent's first row.
		at = slices.IndexFunc(stops, func(s Roster) bool { return s.Selected == r.Selected && s.SelectedTask == "" })
	}
	if at < 0 {
		// The cursor is on nobody, or on an agent or header that has left the
		// roster. The first move lands on the first agent rather than counting
		// from a position that no longer exists.
		at = slices.IndexFunc(stops, func(s Roster) bool { return s.Selected != "" })
		delta = 0
	}
	n := len(stops)
	return stops[((at+delta)%n+n)%n]
}

// walkable is every agent row the cursor can land on, in the order they are
// drawn: each agent, then the dispatches running under it. The sidebar adds its
// channel headers (channelStops); the board walks these alone.
//
// Built rather than indexed into, because the two are different shapes - an
// agent is a row and a dispatch is a row under one - and the arithmetic for
// "which agent does index 7 belong to" is the kind that goes wrong once and
// silently thereafter. A slice of the answers cannot.
func walkable(agents []Agent, subs subsOf) []Roster {
	out := make([]Roster, 0, len(agents))
	for _, a := range agents {
		out = append(out, Roster{Selected: a.ID, Box: a.Box()})
		for _, t := range subsFor(subs, a.ID) {
			if t.Selectable() {
				out = append(out, Roster{Selected: a.ID, Box: a.Box(), SelectedTask: t.Dispatch})
			}
		}
	}
	return out
}

// stopIndex is where the cursor sits among the walkable rows, or -1.
//
// An empty Selected off a header is nobody rather than the first row, for
// indexOf's reason: "" is how "no selection" is spelled, and an agent seen
// through an event before any report described it has an empty id too.
func stopIndex(stops []Roster, at Roster) int {
	if at.Selected == "" && at.Header == "" {
		return -1
	}
	for i, s := range stops {
		if s == at {
			return i
		}
	}
	return -1
}

// Next jumps to the next agent that needs you, in the order it was given them,
// and selects nothing when nothing does.
//
// # The key this is the behaviour of, and why it is still not bound
//
// Spec §6 gives this to ⌃⇧A, and Phase 1 shipped that key bound to nothing at
// all - which is why it was taken out of the legend. This is the half that can
// exist now; the binding is not, and that is a fact about the terminal rather
// than a choice deferred for tidiness. bubbletea v1.3.10 names no
// ctrl+shift+<letter> at all - KeyCtrlShift{Up,Down,Left,Right,Home,End} is the
// whole set - and a terminal without the Kitty keyboard protocol sends ⌃⇧A as
// the byte it sends for ⌃A, so nothing in this build can tell the two apart.
// The four arrows in that set are no way out: macOS takes every one of them for
// spaces and Mission Control before a terminal sees it, which is what cost the
// grid its first pair of keys.
//
// So the legend gains nothing here, in either direction: no glyph without a
// binding, and no binding without a glyph. Task 10 probes the chord under the
// target terminal before either is added, and this is reachable meanwhile by
// putting the cursor on a row.
func (r Roster) Next(agents []Agent) Roster {
	blocked := make([]Agent, 0, len(agents))
	for _, a := range agents {
		// An agent on several teams is a row in each box: one stop, its first.
		if a.State == rpc.StateBlocked && indexOf(blocked, a.ID) < 0 {
			blocked = append(blocked, a)
		}
	}
	if len(blocked) == 0 {
		// Nothing needs you, so the cursor goes nowhere and says so. A key that
		// moves a cursor when there is nothing to move it to is a key that lies
		// about the fleet.
		return Roster{}
	}
	// A cursor that is not among them - answered since, or never set - reads as
	// -1 and lands on the first, rather than counting from a row that is no
	// longer in the list.
	at := indexOf(blocked, r.Selected)
	next := blocked[(at+1)%len(blocked)]
	return Roster{Selected: next.ID, Box: next.Box()}
}

// indexOf is where an id sits in a list, or -1.
//
// An empty id is nobody rather than the first agent whose id has not arrived
// yet: "" is how "no selection" is spelled on Roster.Selected, and Agent.ID is
// empty for an agent seen through an event before any report described it.
func indexOf(agents []Agent, id string) int {
	if id == "" {
		return -1
	}
	for i, a := range agents {
		if a.ID == id {
			return i
		}
	}
	return -1
}
