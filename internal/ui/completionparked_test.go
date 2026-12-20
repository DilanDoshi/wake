package ui

import (
	"slices"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// The daemon leaves a parked or ended session's command list out of its report
// (nothing can be sent to one). That is safe only while a window folds a report
// without a list as "no news", never as "none": the window that holds the list
// keeps its menu through the parked and ended reports, and a woken session's
// next report brings it back to a window that never had it.
func TestAParkedOrEndedReportWithoutCommandsKeepsTheListAWindowHolds(t *testing.T) {
	names := []string{"compact", "commit-push"}
	report := func(state string, commands []string) rpc.Frame {
		return rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: "alex", State: state, Commands: commands},
		}}}
	}
	advertised := func(a App) []string {
		agent, ok := a.fleet.Agent("s1")
		if !ok {
			t.Fatal("no agent s1 after the report")
		}
		return slices.Collect(agent.advertised.words())
	}

	a := newRoomApp(t).withSize(200, 40).applyFrame(report(rpc.StateIdle, names))
	for _, state := range []string{rpc.StateParked, rpc.StateEnded} {
		if got := advertised(a.applyFrame(report(state, nil))); !slices.Equal(got, names) {
			t.Errorf("a %s report with no commands left %v, want the window's %v kept", state, got, names)
		}
	}

	late := newRoomApp(t).withSize(200, 40).applyFrame(report(rpc.StateParked, nil))
	if got := advertised(late); len(got) != 0 {
		t.Fatalf("a window attached while s1 is parked holds %v, want none: the report names none", got)
	}
	if got := advertised(late.applyFrame(report(rpc.StateIdle, names))); !slices.Equal(got, names) {
		t.Errorf("the woken session's report left %v, want %v", got, names)
	}
}
