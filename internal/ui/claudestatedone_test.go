package ui

// What the window draws once the daemon reports what claude says it is doing: a
// turn claude starts itself, and a background subagent's tail, both of which a
// daemon without claude's state frames reports as idle. The reports here are the
// ones those two daemons send for the same turn, so the difference is the change.

import (
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func paneOfAlex(f Fleet) DM {
	ag, _ := f.Agent("s1")
	d := NewDM("s1", "alex")
	d.Agent = ag
	return d.WithRunningSub(len(f.RunningTasks("s1")) > 0)
}

// A turn claude starts on its own draws its working line, then a done line that
// counts the turn itself - where the daemon without the frames drew nothing for it.
func TestATurnClaudeStartedItselfDrawsWorkingThenItsOwnDoneLine(t *testing.T) {
	start := time.Date(2026, 12, 23, 18, 0, 0, 0, time.Local)
	clock = func() time.Time { return start }
	defer func() { clock = time.Now }()

	f := NewFleet().WithStatus(report("s1", "alex", rpc.StateIdle))
	f = f.WithStatus(report("s1", "alex", rpc.StateWorking)) // a turn this window sent
	clock = func() time.Time { return start.Add(3 * time.Second) }
	f = f.WithStatus(report("s1", "alex", rpc.StateIdle))
	if !paneOfAlex(f).showsDone() {
		t.Fatal("baseline: a finished turn draws its done line")
	}

	clock = func() time.Time { return start.Add(time.Hour) }
	f = f.WithStatus(report("s1", "alex", rpc.StateWorking)) // claude's own: a shell ended
	d := paneOfAlex(f)
	if d.showsDone() || !d.hasBeat() || d.Agent.State != rpc.StateWorking {
		t.Errorf("a turn claude started itself: showsDone %v, hasBeat %v, state %q, want its working line and no done line", d.showsDone(), d.hasBeat(), d.Agent.State)
	}

	clock = func() time.Time { return start.Add(time.Hour + 7*time.Second) }
	f = f.WithStatus(report("s1", "alex", rpc.StateIdle))
	d = paneOfAlex(f)
	if !d.showsDone() || d.Agent.turnDur != 7*time.Second {
		t.Errorf("its end: showsDone %v, turnDur %v, want a done line of 7s, the turn's own", d.showsDone(), d.Agent.turnDur)
	}
}

// The same turn reported by a daemon that has no state frames: idle throughout,
// so the done line of the turn before is all there is, until the turn's own words
// take it down (notDone). What every older claude still gets.
func TestWithoutStateFramesASelfStartedTurnDrawsNoWorkingLine(t *testing.T) {
	f := NewFleet().WithStatus(report("s1", "alex", rpc.StateIdle))
	f = f.WithStatus(report("s1", "alex", rpc.StateWorking))
	f = f.WithStatus(report("s1", "alex", rpc.StateIdle))
	f = f.WithStatus(report("s1", "alex", rpc.StateIdle)) // claude's turn: the report says nothing new
	if d := paneOfAlex(f); d.Agent.State != rpc.StateIdle || !d.showsDone() {
		t.Errorf("state %q showsDone %v: the stale done line is what an older claude's self-started turn draws", d.Agent.State, d.showsDone())
	}
}

// A background subagent's tail is working to the end: the pane draws the working
// line through the turn's result and the subagent's run, and its done line comes
// once, when claude is idle, counting the whole of it. Without the frames the line
// came at the result, hidden while the subagent ran, and counted the turn alone.
func TestABackgroundSubagentsTailIsDrawnWorkingAndItsDoneLineCountsIt(t *testing.T) {
	start := time.Date(2026, 12, 23, 18, 0, 0, 0, time.Local)
	clock = func() time.Time { return start }
	defer func() { clock = time.Now }()

	f := NewFleet().WithStatus(report("s1", "alex", rpc.StateIdle))
	f = f.WithStatus(report("s1", "alex", rpc.StateWorking))
	f, _ = f.Observe(started("a1", "toolu_1", "Run ping test", "general-purpose", core.TaskAgent), "s1")
	clock = func() time.Time { return start.Add(2 * time.Second) }
	f, _ = f.Observe(core.Event{Kind: core.KindTurnEnd}, "s1") // the turn's result; claude is not idle

	d := paneOfAlex(f)
	if d.showsDone() || !d.hasBeat() || d.Agent.State != rpc.StateWorking {
		t.Errorf("after the result, with the subagent running: showsDone %v, hasBeat %v, state %q, want the working line", d.showsDone(), d.hasBeat(), d.Agent.State)
	}

	clock = func() time.Time { return start.Add(15 * time.Second) }
	f, _ = f.Observe(ended("a1", core.TaskDone), "s1")
	f = f.WithStatus(report("s1", "alex", rpc.StateWorking)) // its follow-up turn, still working
	clock = func() time.Time { return start.Add(16 * time.Second) }
	f = f.WithStatus(report("s1", "alex", rpc.StateIdle))
	d = paneOfAlex(f)
	if !d.showsDone() || d.Agent.turnDur != 16*time.Second {
		t.Errorf("at idle: showsDone %v, turnDur %v, want one done line of 16s", d.showsDone(), d.Agent.turnDur)
	}
}

func TestWithoutStateFramesASubagentsTailHidesADoneLineOfTheTurnAlone(t *testing.T) {
	start := time.Date(2026, 12, 23, 18, 0, 0, 0, time.Local)
	clock = func() time.Time { return start }
	defer func() { clock = time.Now }()

	f := NewFleet().WithStatus(report("s1", "alex", rpc.StateIdle))
	f = f.WithStatus(report("s1", "alex", rpc.StateWorking))
	f, _ = f.Observe(started("a1", "toolu_1", "Run ping test", "general-purpose", core.TaskAgent), "s1")
	clock = func() time.Time { return start.Add(2 * time.Second) }
	f = f.WithStatus(report("s1", "alex", rpc.StateIdle)) // the result, as the daemon read it

	if d := paneOfAlex(f); d.showsDone() || d.hasBeat() {
		t.Errorf("during the tail: showsDone %v, hasBeat %v, want nothing drawn but the subagent's own row", d.showsDone(), d.hasBeat())
	}
	f, _ = f.Observe(ended("a1", core.TaskDone), "s1")
	if d := paneOfAlex(f); !d.showsDone() || d.Agent.turnDur != 2*time.Second {
		t.Errorf("after the subagent: showsDone %v, turnDur %v, want a done line of 2s, the turn alone", d.showsDone(), d.Agent.turnDur)
	}
}
