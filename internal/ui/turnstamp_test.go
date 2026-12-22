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

func TestATurnReportedSilentFirstStillStartsItsClockThere(t *testing.T) {
	start := time.Now()
	atTime(t, start)
	f := NewFleet().WithStatus(stateStatus(rpc.StateWorking)) // turn one
	atTime(t, start.Add(10*time.Second))
	f = f.WithStatus(stateStatus(rpc.StateIdle))
	atTime(t, start.Add(6*time.Minute)) // the second turn is sent
	f = f.WithStatus(stateStatus(rpc.StateSilent))
	atTime(t, start.Add(6*time.Minute+time.Second))
	f = f.WithStatus(stateStatus(rpc.StateWorking))
	atTime(t, start.Add(6*time.Minute+46*time.Second))

	got := f.agents["a"]
	if age := turnAge(got.State, got.startedAt); age != 46*time.Second {
		t.Errorf("idle, silent, working: turn age = %v, want 46s - the first turn's start was kept", age)
	}
}

// An ask with no turn behind it - a background subagent's, on an idle agent - opens no
// turn: the last turn's figures stay what they were and the ask's end draws no done line.
func TestABackgroundAskOnAnIdleAgentOpensNoTurnAndDrawsNoDoneLine(t *testing.T) {
	start := time.Now()
	atTime(t, start)
	f := NewFleet().WithStatus(stateStatus(rpc.StateIdle))
	f = f.WithStatus(stateStatus(rpc.StateWorking))
	atTime(t, start.Add(time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateIdle))
	before := f.agents["a"]
	before.TurnTokens = 500 // what that turn produced, as the event stream folds it
	f.agents["a"] = before
	if before.doneAt.IsZero() {
		t.Fatal("the first turn drew no done line, so the test proves nothing about the second")
	}

	atTime(t, start.Add(10*time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateBlocked))
	atTime(t, start.Add(11*time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateIdle))

	if got := f.agents["a"]; got != before {
		t.Errorf("an ask with no turn changed the agent:\n got %+v\nwant %+v", got, before)
	}
}

// The same ask through the App, where a turn this window sent opens the clock at a blocked
// report: with no send in flight there is none to open, and the agent is left as it was.
func TestAnAppSeesABackgroundAskOnAnIdleAgentAndOpensNoTurn(t *testing.T) {
	start := time.Now()
	atTime(t, start)
	a := newRoomApp(t).withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle})
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateWorking}) // watched: it follows an idle report
	atTime(t, start.Add(time.Minute))
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle})
	before := a.fleet.agents["s1"]
	if before.doneAt.IsZero() {
		t.Fatal("the first turn drew no done line, so the test proves nothing about the ask")
	}

	atTime(t, start.Add(10*time.Minute))
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateBlocked})
	atTime(t, start.Add(11*time.Minute))
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle})

	if got := a.fleet.agents["s1"]; got != before {
		t.Errorf("an ask with no send behind it changed the agent:\n got %+v\nwant %+v", got, before)
	}
}

// A turn that starts while such an ask is still pending opens its clock at the report
// that says it is working, rather than wearing the last turn's start.
func TestATurnThatStartsBehindABackgroundAskOpensAtItsWorkingReport(t *testing.T) {
	start := time.Now()
	atTime(t, start)
	f := NewFleet().WithStatus(stateStatus(rpc.StateWorking))
	atTime(t, start.Add(time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateIdle))
	atTime(t, start.Add(10*time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateBlocked))
	atTime(t, start.Add(12*time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateWorking))
	atTime(t, start.Add(12*time.Minute+30*time.Second))

	got := f.agents["a"]
	if age := turnAge(got.State, got.startedAt); age != 30*time.Second {
		t.Errorf("idle, blocked, working: turn age = %v, want 30s - from the working report", age)
	}
}

// A turn this window sent to an idle agent that is blocked before any report says
// working has its clock open from the blocked report: the send is the turn.
func TestAnAgentBlockedOnATurnThisWindowSentHasItsClockOpenFromThere(t *testing.T) {
	start := time.Now()
	atTime(t, start)
	a := newRoomApp(t).withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateWorking})
	atTime(t, start.Add(time.Minute))
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle})
	atTime(t, start.Add(6*time.Minute))
	m, cmd := a.withDraft("@alex are you there").submit(false) // a real send: the mark openBlockedTurns reads
	a = m.(App)
	if len(a.inflight["s1"]) != 1 {
		t.Fatalf("the send marked %v in flight, want one message: the test would not be about a send", a.inflight)
	}
	_ = sentFrames(t, a, cmd)
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateBlocked})
	atTime(t, start.Add(6*time.Minute+time.Second))
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateWorking})
	atTime(t, start.Add(6*time.Minute+46*time.Second))

	got := a.fleet.agents["s1"]
	if age := turnAge(got.State, got.startedAt); age != 46*time.Second {
		t.Errorf("sent, blocked, working: turn age = %v, want 46s - from the blocked report the send is behind", age)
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

// A turn already in flight when this window attached earns no done line, whichever
// in-flight state the first report names: its start was not seen, so a duration would
// be made up. A blocked first report opens an unwatched clock, so the working report
// after the ask is answered does not open a watched one.
func TestATurnJoinedMidAskGetsNoDoneLine(t *testing.T) {
	f := NewFleet().WithStatus(stateStatus(rpc.StateBlocked)) // first ever report
	f = f.WithStatus(stateStatus(rpc.StateWorking))           // the ask was answered
	f = f.WithStatus(stateStatus(rpc.StateIdle))

	if got := f.agents["a"]; !got.doneAt.IsZero() {
		t.Errorf("a turn joined while blocked drew a done line of %v", got.turnDur)
	}
}

// A frame gap forgets what this window believed of a turn, so one still in flight after
// it is joined mid-flight: no done line, even when the agent was blocked with no clock.
func TestATurnJoinedAfterAGapWhileBlockedGetsNoDoneLine(t *testing.T) {
	start := time.Now()
	atTime(t, start)
	f := NewFleet().WithStatus(stateStatus(rpc.StateIdle))
	f = f.WithStatus(stateStatus(rpc.StateBlocked)) // a background ask: no clock
	f = f.ForgetTurns()
	atTime(t, start.Add(time.Minute))
	f = f.WithStatus(stateStatus(rpc.StateWorking))
	f = f.WithStatus(stateStatus(rpc.StateIdle))

	if got := f.agents["a"]; !got.doneAt.IsZero() {
		t.Errorf("a turn joined after a gap drew a done line of %v", got.turnDur)
	}
}
