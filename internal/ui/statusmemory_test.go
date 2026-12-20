package ui

// /status says what this window holds in memory - held conversations, their
// events and tool calls, and the subagent frames both copies keep - so the next
// report of a window that grew is read off the window, not inferred. Counted once
// when the view opens, and never a field of the daemon's report.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// holding is the status App with the window's memory in a known state: alex's
// conversation with 3 messages and 2 tool turns, and 5 frames from one dispatch
// held by the fleet and by that conversation.
func holding(t *testing.T) App {
	t.Helper()
	a, _ := statusIn(t, statusID, "alex", statusReport())
	a.statusUI = StatusView{} // statusIn leaves the view open; each test opens its own
	var evs []core.Event
	for i := range 3 {
		evs = append(evs, prose("a message "+string(rune('a'+i))))
	}
	evs = append(evs, toolTurn("t1", 8)[1:]...)
	evs = append(evs, toolTurn("t2", 8)[1:]...)
	for _, ev := range evs {
		a = a.applyFrame(taskFrame(statusID, ev))
	}
	for range 5 {
		a = a.applyFrame(taskFrame(statusID, spoke(subDispatch, subSaid)))
	}
	return a
}

func TestWindowMemoryCountsWhatEveryHeldConversationKeeps(t *testing.T) {
	a := holding(t)
	other := NewDM("s2", "kit")
	for _, ev := range toolTurn("o1", 8) {
		other = other.Append(ev)
	}
	other = other.Append(spoke(subDispatch, subSaid))
	a = a.withDM("s2", other)

	got := a.windowMemory()

	want := windowCounts{Conversations: 2, Events: 7 + 3, ToolCalls: 3, FleetFrames: 5, ConversationFrames: 6}
	if got != want {
		t.Errorf("windowMemory = %+v, want %+v", got, want)
	}
}

func TestStatusShowsWhatTheWindowHolds(t *testing.T) {
	a := holding(t)
	m, cmd := typeAndSubmit(a, statusVerb)
	drainBatch(cmd)
	out := shown(m.(App))
	for _, want := range []string{"1 held", "7 kept", "2 kept", "5 fleet · 5 conversations"} {
		if !strings.Contains(out, want) {
			t.Errorf("/status does not show %q:\n%s", want, out)
		}
	}
}

// The counts are read when the view opens: it redraws at the shimmer's rate.
func TestStatusCountsTheWindowOnceWhenItOpens(t *testing.T) {
	a := holding(t)
	m, cmd := typeAndSubmit(a, statusVerb)
	drainBatch(cmd)
	a = m.(App)
	for range 4 {
		a = a.applyFrame(taskFrame(statusID, prose("arrived after it opened")))
	}
	if out := shown(a); !strings.Contains(out, "7 kept") || strings.Contains(out, "11 kept") {
		t.Errorf("a redraw counted the window again:\n%s", out)
	}
}

// Each count is on its own line: five counts with distinct values, so a pair
// swapped between lines is seen.
func TestEachMemoryCountIsOnItsOwnLine(t *testing.T) {
	got := windowCounts{Conversations: 1, Events: 2, ToolCalls: 3, FleetFrames: 4, ConversationFrames: 5}.rows()

	want := [][2]string{{"Conversations", "1 held"}, {"Events", "2 kept"}, {"Tool calls", "3 kept"}, {"Subagent frames", "4 fleet · 5 conversations"}}
	if len(got) != len(want) {
		t.Fatalf("%d rows, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d is %v, want %v", i, got[i], want[i])
		}
	}
}

// A conversation that reclaimed its oldest events holds what it kept, not what
// it ever took.
func TestWindowMemoryCountsTheEventsAReclaimedConversationKept(t *testing.T) {
	a := holding(t)
	reclaimed := pastTheCap(t)
	a = a.withDM("s2", reclaimed)

	if got, want := a.windowMemory().Events, 7+reclaimed.events.count(); got != want {
		t.Errorf("the window counts %d events, want %d (%d kept of %d taken)", got, want, reclaimed.events.count(), reclaimed.events.len())
	}
}
