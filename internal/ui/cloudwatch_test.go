package ui

// A window tells the daemon which cloud conversation it has on screen, once when
// it opens and then every rpc.CloudWatchEvery from the heartbeat that already
// ticks: no timer of its own, nothing while the window is blurred, nothing for a
// conversation no pane draws.

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/rpc"
)

var watchEpoch = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

// atBeat holds the heartbeat's clock, and puts it back.
func atBeat(t *testing.T, now time.Time) {
	t.Helper()
	was := clock
	clock = func() time.Time { return now }
	t.Cleanup(func() { clock = was })
}

// watchesOf runs one message through Update and returns the app and the watch frames it wrote.
func watchesOf(t *testing.T, a App, msg tea.Msg) (App, []string) {
	t.Helper()
	m, cmd := a.Update(msg)
	runEveryCmd(cmd)
	var ids []string
	for _, f := range recorderOf(t, a).taken(t) {
		if f.Kind == rpc.FrameCloudWatch {
			ids = append(ids, f.SessionID)
		}
	}
	return m.(App), ids
}

func watchedRoom(t *testing.T) App {
	t.Helper()
	atBeat(t, watchEpoch)
	return newRoomApp(t).withSize(160, 40).withRoster(
		rpc.SessionStatus{ID: "c1", Name: "nora", State: rpc.StateWorking, Dir: "/tmp/harbor", Cloud: &rpc.CloudStatus{StateKnown: true}},
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateWorking, Dir: "/tmp/harbor"},
	)
}

func TestOpeningACloudConversationTellsTheDaemonOnce(t *testing.T) {
	a := watchedRoom(t).openDMWith("c1", "nora")
	a, got := watchesOf(t, a, tea.WindowSizeMsg{Width: 160, Height: 40})
	if len(got) != 1 || got[0] != "c1" {
		t.Fatalf("opening nora's conversation wrote watches %v, want one for c1", got)
	}
	if _, again := watchesOf(t, a, tea.WindowSizeMsg{Width: 160, Height: 40}); len(again) != 0 {
		t.Errorf("the next message asked again: %v", again)
	}
	local := watchedRoom(t).openDMWith("s1", "alex")
	if _, got := watchesOf(t, local, tea.WindowSizeMsg{Width: 160, Height: 40}); len(got) != 0 {
		t.Errorf("a local conversation wrote watches %v", got)
	}
}

// The heartbeat repeats it at the daemon's period, and not sooner.
func TestTheHeartbeatRepeatsTheWatchEveryPeriodAndNotSooner(t *testing.T) {
	a := watchedRoom(t).openDMWith("c1", "nora")
	a, _ = watchesOf(t, a, tea.WindowSizeMsg{Width: 160, Height: 40})
	beat := heartbeatMsg{gen: a.beatGen}

	atBeat(t, watchEpoch.Add(rpc.CloudWatchEvery-time.Second))
	a, got := watchesOf(t, a, beat)
	if len(got) != 0 {
		t.Fatalf("a beat inside the period wrote %v", got)
	}
	atBeat(t, watchEpoch.Add(rpc.CloudWatchEvery))
	a, got = watchesOf(t, a, beat)
	if len(got) != 1 || got[0] != "c1" {
		t.Fatalf("a beat at the period wrote %v, want c1", got)
	}
	if _, got = watchesOf(t, a, beat); len(got) != 0 {
		t.Errorf("a second beat at the same instant wrote %v", got)
	}
}

// Only the heartbeat repeats it: another message after the period starts no timer and asks nothing.
func TestOnlyTheHeartbeatRepeatsTheWatch(t *testing.T) {
	a := watchedRoom(t).openDMWith("c1", "nora")
	a, _ = watchesOf(t, a, tea.WindowSizeMsg{Width: 160, Height: 40})
	atBeat(t, watchEpoch.Add(time.Minute))
	if _, got := watchesOf(t, a, tea.WindowSizeMsg{Width: 160, Height: 40}); len(got) != 0 {
		t.Errorf("a resize wrote %v", got)
	}
}

func TestABlurredWindowWatchesNothing(t *testing.T) {
	a := watchedRoom(t).openDMWith("c1", "nora")
	a, _ = watchesOf(t, a, tea.BlurMsg{})
	a, got := watchesOf(t, a, tea.WindowSizeMsg{Width: 160, Height: 40})
	if len(got) != 0 {
		t.Fatalf("a blurred window wrote %v on open", got)
	}
	atBeat(t, watchEpoch.Add(time.Minute))
	if _, got = watchesOf(t, a, heartbeatMsg{gen: a.beatGen}); len(got) != 0 {
		t.Errorf("a blurred beat wrote %v", got)
	}
	// Focus again and the conversation is told at once, and then not again until the period.
	a, got = watchesOf(t, a, tea.FocusMsg{})
	if len(got) != 1 {
		t.Fatalf("a window that has the keyboard again wrote %v, want one", got)
	}
	if _, got = watchesOf(t, a, heartbeatMsg{gen: a.beatGen}); len(got) != 0 {
		t.Errorf("the beat after it wrote %v", got)
	}
}

// A conversation no pane draws is not asked for, and one let go and opened again is asked for again.
func TestAClosedCloudConversationIsWatchedNoMoreAndAgainWhenReopened(t *testing.T) {
	a := watchedRoom(t)
	if _, got := watchesOf(t, a, heartbeatMsg{gen: a.beatGen}); len(got) != 0 {
		t.Fatalf("a roster row nobody has open wrote %v", got)
	}
	a = a.openDMWith("c1", "nora")
	a, got := watchesOf(t, a, tea.WindowSizeMsg{Width: 160, Height: 40})
	if len(got) != 1 {
		t.Fatalf("open wrote %v", got)
	}
	a, _ = watchesOf(t, a, tea.KeyMsg{Type: tea.KeyCtrlW})
	a = a.openDMWith("c1", "nora")
	if _, got = watchesOf(t, a, tea.WindowSizeMsg{Width: 160, Height: 40}); len(got) != 1 {
		t.Errorf("reopening wrote %v, want one", got)
	}
}

// A message costs nothing when no pane on screen is a cloud conversation, whatever the roster holds.
func TestAMessageAllocatesNothingWhenNoDrawnPaneIsACloudConversation(t *testing.T) {
	a := watchedRoom(t) // a cloud row on the roster, and only main chat drawn
	drawn := a.drawnIDs()
	if allocs := testing.AllocsPerRun(100, func() { a.dueCloudWatch(heartbeatMsg{}, drawn) }); allocs != 0 {
		t.Errorf("a heartbeat with no cloud pane drawn allocated %v times", allocs)
	}
	told := a.openDMWith("c1", "nora")
	told, _ = watchesOf(t, told, tea.WindowSizeMsg{Width: 160, Height: 40})
	drawn = told.drawnIDs()
	if allocs := testing.AllocsPerRun(100, func() { told.dueCloudWatch(tea.WindowSizeMsg{}, drawn) }); allocs != 0 {
		t.Errorf("a message with the cloud pane already told of allocated %v times", allocs)
	}
}
