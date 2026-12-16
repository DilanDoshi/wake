package ui

// The large-fleet audit's harness (docs/notes/perf-audit-2026-12.md).
//
// BenchmarkIdleCPUAtFleetScale prices a fleet that is idle; BUG-67's benchmark
// prices one that streams. A real window is in neither state: with 16-36 agents
// somebody is always working (a tool runs, a subagent thinks) yet nothing
// streams, and the heartbeat then redraws the whole frame at 20Hz for as long as
// the window is open. This prices that, with the room, three conversations and
// the roster all drawn.
//
// Written against the metered/steadyMeter harness both main and v0.1.17 carry,
// so the same file runs on either tree.
//
// Run: go test ./internal/ui -run XXX -bench AuditQuiet -benchtime 1x -count 3

import (
	"fmt"
	"io"
	"runtime"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// auditWindow is how long a run watches, after auditWarm of the same.
const (
	auditWindow = 10 * time.Second
	auditWarm   = time.Second
)

// auditFleet is n agents, the first `working` of them mid-turn with no token
// arriving, the room and `open` conversations on screen, each carrying `events`.
func auditFleet(tb testing.TB, n, working, open, events int) (App, rpc.Status) {
	tb.Helper()
	fresh(tb)
	seed := &rpc.Status{Running: true}
	for i := range n {
		state := rpc.StateIdle
		if i < working {
			state = rpc.StateWorking
		}
		seed.Sessions = append(seed.Sessions, rpc.SessionStatus{
			ID: benchAgentID(i), Name: benchAgentName(i), Label: "main",
			Dir: "/work/api-v2", State: state,
		})
	}
	a := NewRoomApp(nil, Stream{}, seed).WithOpenDM(benchAgentID(0), benchAgentName(0))
	a.layout.ShowGroups, a.layout.ShowRoster = true, true
	a = a.withSize(2*idleTerminalWidth, idleTerminalHeight)
	for i := 1; i < open; i++ {
		a = a.openInNewPane(benchAgentID(i), benchAgentName(i))
	}
	for i := range events {
		id := benchAgentID(i % n)
		a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: id, Event: &core.Event{
			Kind: core.KindAssistantText, SessionID: id, Text: benchParagraph,
		}})
	}
	for i := range open {
		a = withDMEvents(a, benchAgentID(i), events)
	}
	return a.applyGeometry(), *seed
}

// auditProgram runs a under the real program for auditWindow with nothing
// arriving and reports the process's CPU share, the draw count and heap.
func auditProgram(b *testing.B, a App, st rpc.Status) {
	b.Helper()
	meter := &steadyMeter{}
	p := tea.NewProgram(metered{Model: Margined{Model: a}, m: meter},
		tea.WithInput(blockingReader{make(chan struct{})}), tea.WithOutput(io.Discard), tea.WithoutSignalHandler())
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	p.Send(tea.WindowSizeMsg{Width: 2*idleTerminalWidth + 2*SideMargin, Height: idleTerminalHeight})
	// A status push is what starts the heartbeat, as it does in a window: a fleet
	// seeded as working draws nothing until the daemon says so.
	p.Send(streamMsg{batch: batch{frames: []rpc.Frame{{Kind: rpc.FrameStatusPush, Status: &st}}}})
	time.Sleep(auditWarm)
	p.Send(steadyReset{})
	cpu0, wall0 := cpuSeconds(b), time.Now()
	time.Sleep(auditWindow)
	cpu, wall := cpuSeconds(b)-cpu0, time.Since(wall0).Seconds()
	read := make(chan steadyMeter, 1)
	p.Send(steadyRead{to: read})
	got := <-read
	p.Quit()
	if err := <-done; err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(100*cpu/wall, "proc-cpu-%")
	b.ReportMetric(float64(got.views)/wall, "views/s")
	b.ReportMetric(100*got.busy.Seconds()/wall, "loop-busy-%")
	b.ReportMetric(ms(got.drawing)/float64(max(got.views, 1)), "view-ms")
	if got.views == 0 {
		b.Fatal("no View ran: the window measured nothing")
	}
}

// BenchmarkAuditQuietFleet is the shape somebody leaves open: working-but-quiet
// agents, the room and three conversations drawn. Arms vary one thing at a time.
func BenchmarkAuditQuietFleet(b *testing.B) {
	for _, c := range []struct {
		agents, working, open, events int
	}{
		{16, 0, 3, 3000}, // idle fleet: the baseline BenchmarkIdleCPUAtFleetScale prices
		{16, 4, 3, 3000}, // window C's shape: a few working, nothing streaming
		{36, 0, 3, 3000},
		{36, 6, 3, 3000}, // window A's shape
		{36, 6, 1, 3000}, // the same with one conversation: what the open panes cost
		{36, 6, 3, 100},  // the same with short transcripts: what the history costs
	} {
		name := fmt.Sprintf("agents=%d/working=%d/open=%d/events=%d", c.agents, c.working, c.open, c.events)
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				a, st := auditFleet(b, c.agents, c.working, c.open, c.events)
				runtime.GC()
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				b.ReportMetric(float64(m.HeapInuse)/(1<<20), "heap-MB")
				auditProgram(b, a, st)
			}
		})
	}
}
