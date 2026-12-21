package ui

// A turn's age runs from the report that opens it, whichever in-flight state that
// report names. The daemon can report a turn silent or blocked before it reports it
// working (a send after a long idle gap, a report that coalesced), and a stamp taken
// only on `working` left the second turn wearing the first one's start: `Rowed for
// 5m 58s` on a ping 46 seconds old.

import (
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func stateStatus(state string) *rpc.Status {
	return &rpc.Status{Sessions: []rpc.SessionStatus{{ID: "a", Name: "a", State: state}}}
}

func atTime(t *testing.T, at time.Time) {
	t.Helper()
	clock = func() time.Time { return at }
	t.Cleanup(func() { clock = time.Now })
}

func TestATurnReportedSilentOrBlockedFirstStillStartsItsClockThere(t *testing.T) {
	for _, first := range []string{rpc.StateSilent, rpc.StateBlocked} {
		start := time.Now()
		atTime(t, start)
		f := NewFleet().WithStatus(stateStatus(rpc.StateWorking)) // turn one
		atTime(t, start.Add(10*time.Second))
		f = f.WithStatus(stateStatus(rpc.StateIdle))
		atTime(t, start.Add(6*time.Minute)) // the second turn is sent
		f = f.WithStatus(stateStatus(first))
		atTime(t, start.Add(6*time.Minute+time.Second))
		f = f.WithStatus(stateStatus(rpc.StateWorking))
		atTime(t, start.Add(6*time.Minute+46*time.Second))

		got := f.agents["a"]
		if age := turnAge(got.State, got.startedAt); age != 46*time.Second {
			t.Errorf("idle, %s, working: turn age = %v, want 46s - the first turn's start was kept", first, age)
		}
	}
}

// The other half: the same states inside one turn are no new turn.
func TestAWorkingTurnThatGoesSilentAndBackKeepsItsStart(t *testing.T) {
	start := time.Now()
	atTime(t, start)
	f := NewFleet().WithStatus(stateStatus(rpc.StateWorking))
	atTime(t, start.Add(5*time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateSilent))
	atTime(t, start.Add(6*time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateWorking))

	got := f.agents["a"]
	if age := turnAge(got.State, got.startedAt); age != 6*time.Minute {
		t.Errorf("working, silent, working: turn age = %v, want 6m - the turn is one turn", age)
	}
}
