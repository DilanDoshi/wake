package ui

// Audit probes for docs/notes/perf-audit-2026-12.md: what a window keeps for a
// conversation after its pane is closed (hideDM keeps it in App.dms for a reopen),
// and what an event costs the fold for one nobody is looking at.
//
// Skipped unless WAKE_AUDIT is set, so they never run in a gate.
//
// Run: WAKE_AUDIT=1 go test ./internal/ui -run TestAudit -v -count=1

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func auditOnly(t *testing.T) {
	t.Helper()
	if os.Getenv("WAKE_AUDIT") == "" {
		t.Skip("audit probe: set WAKE_AUDIT=1")
	}
}

// auditHeap is live heap after two collections.
func auditHeap() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// auditBody is a tool result of about n bytes of grep-like output.
func auditBody(n int) string {
	line := "internal/ui/dm.go:326:func (d DM) Append(ev core.Event) DM {\n"
	return strings.Repeat(line, max(n/len(line), 1))
}

// auditEvents is a turn's worth of events for one agent: prose, then calls whose
// results run to resultBytes each.
func auditEvents(id string, turns, resultBytes int) []core.Event {
	var evs []core.Event
	for i := range turns {
		tid := fmt.Sprintf("%s-t%d", id, i)
		evs = append(evs,
			core.Event{Kind: core.KindAssistantText, SessionID: id, Text: benchParagraph},
			core.Event{Kind: core.KindToolUse, SessionID: id, Tool: &core.ToolCall{
				ID: tid, Name: "Bash", Display: "go test ./...", Title: "Run the tests", Command: "go test ./... -run X"}},
			core.Event{Kind: core.KindToolResult, SessionID: id, Text: auditBody(resultBytes), Tool: &core.ToolCall{ID: tid}},
		)
	}
	return evs
}

// auditApp is a fleet of n idle agents, the room and nothing else open.
func auditApp(t testing.TB, n int) App {
	t.Helper()
	fresh(t)
	seed := &rpc.Status{Running: true}
	for i := range n {
		seed.Sessions = append(seed.Sessions, rpc.SessionStatus{
			ID: benchAgentID(i), Name: benchAgentName(i), Dir: "/work/api-v2", State: rpc.StateIdle,
		})
	}
	a := NewRoomApp(nil, Stream{}, seed)
	a.layout.ShowGroups, a.layout.ShowRoster = true, true
	return a.withSize(2*idleTerminalWidth, idleTerminalHeight)
}

// TestAuditHeldConversations is the bytes a window keeps per conversation it has
// opened and closed, against how many it holds, with prose-only and tool-heavy
// transcripts (turns x 3 events; 1,000 turns is the 3,000-event cap).
func TestAuditHeldConversations(t *testing.T) {
	auditOnly(t)
	for _, c := range []struct {
		name        string
		turns, body int
	}{
		{"prose-only", 3000, 0},
		{"tool-heavy-2KB", 1000, 2 << 10},
		{"tool-heavy-16KB", 1000, 16 << 10},
	} {
		for _, held := range []int{1, 10, 36} {
			a := auditApp(t, 36)
			base := auditHeap()
			for i := range held {
				id := benchAgentID(i)
				a = a.openDMWith(id, benchAgentName(i))
				d := *a.dms[id]
				if c.body == 0 {
					for range c.turns {
						d = d.Append(core.Event{Kind: core.KindAssistantText, SessionID: id, Text: benchParagraph})
					}
				} else {
					for _, ev := range auditEvents(id, c.turns, c.body) {
						d = d.Append(ev)
					}
				}
				a = a.withDM(id, d)
				a = a.hideDM() // ⌃W: the pane goes, the conversation stays in dms
			}
			after := auditHeap()
			t.Logf("%-16s held=%2d  heap +%6.1f MB  (%5.2f MB per conversation)  events held/DM=%d",
				c.name, held, float64(after-base)/(1<<20), float64(after-base)/(1<<20)/float64(held), a.dms[benchAgentID(0)].events.count())
			runtime.KeepAlive(a)
		}
	}
}

// TestAuditEventIntoHeldConversation is what one finished event costs the fold
// when its conversation is held but not drawn, against one the window never
// opened: the same frame through App.applyFrame.
func TestAuditEventIntoHeldConversation(t *testing.T) {
	auditOnly(t)
	const frames = 2000
	for _, held := range []int{0, 10, 36} {
		a := auditApp(t, 36)
		for i := range held {
			a = a.openDMWith(benchAgentID(i), benchAgentName(i)).hideDM()
		}
		start, cpu0 := time.Now(), cpuSeconds(t)
		for i := range frames {
			id := benchAgentID(i % 36)
			a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: id, Event: &core.Event{
				Kind: core.KindAssistantText, SessionID: id, Text: benchParagraph,
			}})
		}
		cpu := cpuSeconds(t) - cpu0
		t.Logf("held=%2d: %5.1f µs CPU per frame (wall %5.1f µs), %d held conversations", held,
			1e6*cpu/frames, 1e6*time.Since(start).Seconds()/frames, len(a.dms))
	}
}

// auditInput is a tool input about n bytes, as a Write or Edit carries.
func auditInput(n int) map[string]any {
	return map[string]any{"file_path": "/repo/internal/ui/dm.go", "content": strings.Repeat("x", n)}
}

// TestAuditGrowthPastTheCap is a held conversation fed far past its 3,000-event cap:
// the events go, so any heap that keeps growing is held by something else (DM.calls
// and DM.outcomes, which retained() does not prune).
func TestAuditGrowthPastTheCap(t *testing.T) {
	auditOnly(t)
	a := auditApp(t, 4)
	id := benchAgentID(0)
	a = a.openDMWith(id, benchAgentName(0))
	d := *a.dms[id]
	base := auditHeap()
	turns := 0
	for _, upTo := range []int{1000, 2000, 4000, 8000, 16000} {
		for ; turns < upTo; turns++ {
			tid := fmt.Sprintf("t%d", turns)
			d = d.Append(core.Event{Kind: core.KindAssistantText, SessionID: id, Text: benchParagraph})
			d = d.Append(core.Event{Kind: core.KindToolUse, SessionID: id, Tool: &core.ToolCall{
				ID: tid, Name: "Write", Display: "dm.go", Input: auditInput(2 << 10)}})
			d = d.Append(core.Event{Kind: core.KindToolResult, SessionID: id, Text: auditBody(2 << 10), Tool: &core.ToolCall{ID: tid}})
		}
		t.Logf("turns=%5d  events appended=%d held=%d  calls=%d outcomes=%d  heap +%6.1f MB", turns, d.events.len(), d.events.count(), len(d.calls), len(d.outcomes),
			float64(auditHeap()-base)/(1<<20))
	}
	runtime.KeepAlive(d)
}

// TestAuditFleetSubs is an agent that dispatches subagents for a long time, with no
// conversation open: Fleet.subs keeps every forwarded frame of every dispatch.
func TestAuditFleetSubs(t *testing.T) {
	auditOnly(t)
	a := auditApp(t, 4)
	id := benchAgentID(0)
	base := auditHeap()
	dispatches := 0
	for _, upTo := range []int{100, 400, 1600} {
		for ; dispatches < upTo; dispatches++ {
			disp := fmt.Sprintf("toolu_%d", dispatches)
			for j := range 30 { // a dispatch's forwarded frames: calls, results, prose
				tid := fmt.Sprintf("%s-%d", disp, j)
				for _, ev := range []core.Event{
					{Kind: core.KindToolUse, SessionID: id, Subagent: &core.Subagent{Dispatch: disp},
						Tool: &core.ToolCall{ID: tid, Name: "Read", Display: "dm.go", Input: auditInput(200)}},
					{Kind: core.KindToolResult, SessionID: id, Subagent: &core.Subagent{Dispatch: disp},
						Text: auditBody(1 << 10), Tool: &core.ToolCall{ID: tid}},
				} {
					a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: id, Event: &ev})
				}
			}
		}
		n := 0
		for _, per := range a.fleet.subs {
			for _, ch := range per {
				n += ch.len()
			}
		}
		t.Logf("dispatches=%5d  subagent events held in Fleet.subs=%d  heap +%6.1f MB", dispatches, n, float64(auditHeap()-base)/(1<<20))
	}
	runtime.KeepAlive(a)
}
