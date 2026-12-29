package ui

// The memos at the level a person sees: a whole frame, drawn with the tables warm, is the
// frame drawn with them empty, across the ticks and changes of a fleet at work.

import (
	"fmt"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestAFrameIsTheSameWithTheTablesWarmAsWithThemEmptyAcrossTicks(t *testing.T) {
	wasClock := clock
	t.Cleanup(func() { clock = wasClock })
	at := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	clock = func() time.Time { return at }
	forceColour(t)

	const agents = 14
	seed := &rpc.Status{Running: true}
	for i := range agents {
		id := fmt.Sprintf("s%02d", i)
		seed.Sessions = append(seed.Sessions, rpc.SessionStatus{ID: id, Name: fmt.Sprintf("a%02d", i), Dir: "/work", State: rpc.StateIdle})
	}
	a := NewRoomApp(nil, Stream{}, seed).WithOpenDM("s00", "a00")
	a.layout.ShowGroups, a.layout.ShowRoster = true, true
	a = a.withSize(200, 40)
	// Four agents begin a turn now, so their start is watched and their clocks run.
	for i := range 4 {
		seed.Sessions[i].State = rpc.StateWorking
	}
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seed})

	hitsRows, _ := rowLinesMemo.stats()
	hitsBoxes, _ := boxMemo.stats()
	seen := map[string]bool{}
	for step := range 80 {
		at = at.Add(50 * time.Millisecond)
		switch step {
		case 20: // a message arrives
			a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s05", Event: &core.Event{
				Kind: core.KindAssistantText, SessionID: "s05", Text: "the retry path is next"}})
		case 40: // the cursor moves to an agent
			a.roster.Selected = "s03"
		case 60: // a key is typed
			m, _ := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hi")})
			a = m.(App)
		}
		m, _ := a.Update(heartbeatMsg{})
		a = m.(App)

		warm := a.View()
		restore := emptyMemos()
		plain := a.View()
		restore()
		if warm != plain {
			t.Fatalf("step %d: the frame drawn from the tables differs from the plain one.\nwarm:\n%s\nplain:\n%s", step, warm, plain)
		}
		seen[plain] = true
	}
	// The roster glyph steps every 120 ms: 80 ticks of 50 ms (4 s) pass through about 33 of its steps.
	if len(seen) < 20 {
		t.Fatalf("%d distinct frames in 80 ticks: the animation stopped moving", len(seen))
	}
	if hits, _ := rowLinesMemo.stats(); hits == hitsRows {
		t.Error("the roster's table answered nothing over 80 frames")
	}
	if hits, _ := boxMemo.stats(); hits == hitsBoxes {
		t.Error("the composer's table answered nothing over 80 frames")
	}
}
