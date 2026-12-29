package ui

// What the kept drawing saves per heartbeat tick. Neither benchmark names the tables, so the
// same file runs on a tree without them, which is how the before is measured.
//
// Run: go test ./internal/ui -run XXX -bench 'Tick' -benchmem -count 5

import (
	"fmt"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// BenchmarkRosterTickAtTheFleetCeiling is the sidebar drawn once per 50 ms tick for a fleet at
// the ceiling, half of it working: the working rows' glyphs step, the rest do not change.
func BenchmarkRosterTickAtTheFleetCeiling(b *testing.B) {
	at := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	was := clock
	clock = func() time.Time { return at }
	b.Cleanup(func() { clock = was })
	agents := make([]Agent, rpc.MaxAgentsCeiling)
	for i := range agents {
		agents[i] = Agent{ID: fmt.Sprintf("s%02d", i), Name: fmt.Sprintf("agent%02d", i), State: rpc.StateIdle}
		if i%2 == 0 {
			agents[i].State, agents[i].startedAt = rpc.StateWorking, at
			agents[i].Tool, agents[i].ToolArg, agents[i].TurnTokens = "Read", "internal/ui/roster.go", 1500
		}
	}
	var r Roster
	b.ReportAllocs()
	for b.Loop() {
		at = at.Add(50 * time.Millisecond)
		_ = r.View(agents, noSubsOf, 23, 2*len(agents)+20)
	}
}

// BenchmarkComposerBoxTick is three panes' one-row boxes drawn once per 50 ms tick, the caret
// blinking every tenth.
func BenchmarkComposerBoxTick(b *testing.B) {
	was := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(2) // a profile with escapes, as a terminal's
	b.Cleanup(func() { lipgloss.SetColorProfile(was) })
	boxes := make([]Composer, 3)
	for i := range boxes {
		boxes[i] = NewComposer()
		boxes[i].ta.SetValue("a draft in the box")
		boxes[i].ta.Focus()
		boxes[i].title = fmt.Sprintf("@pane%d", i)
	}
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		n++
		for i := range boxes {
			boxes[i].ta.Cursor.Blink = n/10%2 == 0
			_ = boxes[i].box(60)
		}
	}
}
