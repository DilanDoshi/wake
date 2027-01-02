package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func loopToolEvent(op core.LoopOp) core.Event {
	return core.Event{Kind: core.KindToolUse, Tool: &core.ToolCall{Name: "sched", Loop: &op}}
}

// A live scheduler tool_use folds onto Agent.Loop: a recurring CronCreate is a
// fixed loop, a ScheduleWakeup is self-paced, and a CronDelete ends it.
func TestLoopFoldsFromTheLiveEvent(t *testing.T) {
	f, _ := NewFleet().Observe(loopToolEvent(core.LoopOp{Kind: core.LoopFixed, Cron: "*/5 * * * *"}), "s1")
	if a, _ := f.Agent("s1"); !a.Loop().Active || a.Loop().SelfPaced || a.Loop().Cron != "*/5 * * * *" {
		a, _ := f.Agent("s1")
		t.Fatalf("after a fixed CronCreate, Loop = %+v, want active fixed with the cron", a.Loop())
	}

	f2, _ := NewFleet().Observe(loopToolEvent(core.LoopOp{Kind: core.LoopSelfPaced}), "s2")
	if a, _ := f2.Agent("s2"); !a.Loop().Active || !a.Loop().SelfPaced {
		t.Errorf("after a ScheduleWakeup, Loop = %+v, want active self-paced", a.Loop())
	}

	f, _ = f.Observe(loopToolEvent(core.LoopOp{Stop: true}), "s1")
	if a, _ := f.Agent("s1"); a.Loop().Active {
		t.Errorf("after a CronDelete, s1 Loop still active: %+v", a.Loop())
	}
}

// A self-paced run accumulates onto the watching client's Agent: each
// ScheduleWakeup is one iteration, a noop tick runs a quiet streak, and the delay
// stamps the next fire off the seam clock.
func TestSelfPacedRunAccumulatesOntoTheAgent(t *testing.T) {
	restore := clock
	now := time.Unix(1_700_000_000, 0)
	clock = func() time.Time { return now }
	defer func() { clock = restore }()

	f, _ := NewFleet().Observe(loopToolEvent(core.LoopOp{Kind: core.LoopSelfPaced, DelaySeconds: 300}), "s1")
	f, _ = f.Observe(loopToolEvent(core.LoopOp{Kind: core.LoopSelfPaced, DelaySeconds: 60, Noop: true}), "s1")
	a, _ := f.Agent("s1")
	if l := a.Loop(); l.Iter != 2 || l.Quiet != 1 || !l.NextFire.Equal(now.Add(60*time.Second)) {
		t.Fatalf("after a work tick then a quiet one, Loop = %+v, want iter 2, quiet 1, nextFire +60s", l)
	}
	f, _ = f.Observe(loopToolEvent(core.LoopOp{Kind: core.LoopSelfPaced, DelaySeconds: 60}), "s1")
	if a, _ := f.Agent("s1"); a.Loop().Quiet != 0 {
		t.Errorf("a working tick did not reset the quiet streak: %+v", a.Loop())
	}

	// A tick with no usable delay clears the stale next fire rather than leaving
	// the previous iteration's, which is already in the past.
	f, _ = f.Observe(loopToolEvent(core.LoopOp{Kind: core.LoopSelfPaced}), "s1")
	if a, _ := f.Agent("s1"); !a.Loop().NextFire.IsZero() {
		t.Errorf("a tick with no delay kept a stale next fire: %+v", a.Loop())
	}
}

// The report is the late-attach route and both sets and clears the loop.
func TestLoopFoldsFromTheReport(t *testing.T) {
	fire := time.Unix(1_700_000_300, 0)
	set := NewFleet().WithStatus(&rpc.Status{Sessions: []rpc.SessionStatus{
		{ID: "s1", State: rpc.StateWorking, Loop: &rpc.LoopStatus{Active: true, Cron: "0 * * * *"}},
		{ID: "s2", State: rpc.StateIdle, Loop: &rpc.LoopStatus{Active: true, SelfPaced: true, Iter: 4, Quiet: 2, NextFire: fire.Unix()}},
	}})
	if a, _ := set.Agent("s1"); !a.Loop().Active || a.Loop().Cron != "0 * * * *" {
		t.Fatalf("report did not set the loop: %+v", a.Loop())
	}
	if a, _ := set.Agent("s2"); a.Loop().Iter != 4 || a.Loop().Quiet != 2 || !a.Loop().NextFire.Equal(fire) {
		t.Fatalf("report did not carry the self-paced run: %+v", a.Loop())
	}
	cleared := set.WithStatus(&rpc.Status{Sessions: []rpc.SessionStatus{{ID: "s1", State: rpc.StateIdle}}})
	if a, _ := cleared.Agent("s1"); a.Loop().Active {
		t.Errorf("a report with no loop did not clear it: %+v", a.Loop())
	}
}

// An ordinary tool_use carries no Loop op and leaves the loop untouched.
func TestOrdinaryToolDoesNotTouchTheLoop(t *testing.T) {
	f, _ := NewFleet().Observe(core.Event{Kind: core.KindToolUse, Tool: &core.ToolCall{Name: "Bash"}}, "s1")
	if a, _ := f.Agent("s1"); a.Loop().Active {
		t.Errorf("a plain tool_use activated a loop: %+v", a.Loop())
	}
}

// A subagent's own scheduler call is not the parent agent's loop - the same
// Subagent==nil gate the agent's tool activity takes.
func TestSubagentLoopDoesNotFlagTheParent(t *testing.T) {
	ev := core.Event{Kind: core.KindToolUse, Subagent: &core.Subagent{}, Tool: &core.ToolCall{Name: "CronCreate", Loop: &core.LoopOp{Kind: core.LoopFixed, Cron: "*/5 * * * *"}}}
	f, _ := NewFleet().Observe(ev, "s1")
	if a, _ := f.Agent("s1"); a.Loop().Active {
		t.Errorf("a subagent's CronCreate activated the parent's loop: %+v", a.Loop())
	}
}

// The ↻ shows on every operator surface, and its head-line marker survives while
// the agent is working (the tool call takes the activity line, not the marker).
func TestLoopRendersAcrossSurfaces(t *testing.T) {
	fixed := Agent{ID: "s1", Name: "iris", State: rpc.StateIdle}.withLoop(core.LoopOp{Kind: core.LoopFixed, Cron: "*/5 * * * *"})

	working := fixed
	working.State, working.Tool = rpc.StateWorking, "Bash"
	if !strings.Contains(headLine(working, rowGlyph(working, false), false, false, 40), loopGlyph) {
		t.Errorf("roster head line lost the ↻ marker while working: %q", headLine(working, rowGlyph(working, false), false, false, 40))
	}
	if d := idleDetail(fixed); !strings.Contains(d, "↻ every 5m") {
		t.Errorf("idle detail = %q, want the cadence", d)
	}
	if bar := statusBar(fixed, "default", 100, 1); !strings.Contains(bar, loopGlyph) {
		t.Errorf("status bar missing the loop: %q", bar)
	}
	if d := boardDetail(fixed); !strings.Contains(d, loopGlyph) {
		t.Errorf("board detail missing the loop: %q", d)
	}

	sp := Agent{ID: "s2", State: rpc.StateIdle}.withLoop(core.LoopOp{Kind: core.LoopSelfPaced})
	if d := loopLine(sp.Loop()); d != "↻ iter 1" {
		t.Errorf("self-paced line = %q, want ↻ iter 1 after one tick", d)
	}
	if d := loopLine(LoopState{Active: true, SelfPaced: true}); d != "↻ self-paced" {
		t.Errorf("a self-paced loop with no iterations = %q, want ↻ self-paced", d)
	}
	if d := loopLine(LoopState{Active: true, SelfPaced: true, Iter: 4, Quiet: 2}); d != "↻ iter 4 · quiet ×2" {
		t.Errorf("a quiet self-paced run = %q, want ↻ iter 4 · quiet ×2", d)
	}
	if plain := (Agent{ID: "s3", State: rpc.StateIdle}); idleDetail(plain) != "" {
		t.Errorf("a plain agent has an idle detail: %q", idleDetail(plain))
	}
}

// /loop is Claude's own command (the headless model reproduces it via the
// scheduler tools): Wake does not claim it, and @who /loop routes to that one
// agent via leadingCommand, the path @who /clear takes.
func TestLoopIsPassthroughAndRoutesUnderAMention(t *testing.T) {
	if _, mine := commands["loop"]; mine {
		t.Error("Wake claims /loop; it must pass through to the agent")
	}
	if _, mine := roomTargetCommands["loop"]; mine {
		t.Error("/loop is a roomTargetCommand, but those are Wake-owned; /loop passes through")
	}
	for _, body := range []string{"/loop 5m check the deploy", "/loop check CI"} {
		if !leadingCommand(body) {
			t.Errorf("leadingCommand(%q) = false; @who %s would broadcast, not route to the agent", body, body)
		}
	}
}

func TestLoopCadenceHumanises(t *testing.T) {
	cases := map[string]string{
		"*/5 * * * *":  "every 5m",
		"0 * * * *":    "every hour",
		"0 */2 * * *":  "every 2h",
		"30 14 15 3 *": "", // a specific time, not a simple cadence
		"nonsense":     "",
	}
	for cron, want := range cases {
		if got := loopCadence(cron); got != want {
			t.Errorf("loopCadence(%q) = %q, want %q", cron, got, want)
		}
	}
}
