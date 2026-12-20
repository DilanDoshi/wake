package ui

import "fmt"

// What this window holds in memory, for /status. Window-local and counted by the
// client: the daemon's report carries none of it, so it adds no field to it.

// windowCounts is the counts a held conversation and the fleet keep: the
// conversations this window has opened (a closed pane's included, hideDM keeps
// it), the events and tool calls they hold, and the subagent frames the fleet's
// copy and the conversations' copies each hold (subretention.go).
type windowCounts struct {
	Conversations, Events, ToolCalls, FleetFrames, ConversationFrames int
}

// windowMemory reads the counts off the window as it is now.
func (a App) windowMemory() windowCounts {
	m := windowCounts{Conversations: len(a.dms)}
	for _, d := range a.dms {
		m.Events += d.events.count()
		m.ToolCalls += len(d.calls)
		m.ConversationFrames += d.subs.total
	}
	for _, log := range a.fleet.subs {
		m.FleetFrames += log.total
	}
	return m
}

// rows are /status's lines about them, short enough for a pane half a window wide.
func (m windowCounts) rows() [][2]string {
	return [][2]string{
		{"Conversations", fmt.Sprintf("%d held", m.Conversations)},
		{"Events", fmt.Sprintf("%d kept", m.Events)},
		{"Tool calls", fmt.Sprintf("%d kept", m.ToolCalls)},
		{"Subagent frames", fmt.Sprintf("%d fleet · %d conversations", m.FleetFrames, m.ConversationFrames)},
	}
}
