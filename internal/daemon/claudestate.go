package daemon

// Claude's own word on what a session is doing (core.KindSessionState), read into
// the state an agent reports. One direction only (agent.stateLocked reads it); a
// claude that sends none leaves claudeSaid empty and every reading as it was.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
)

// noteClaudeStateLocked takes one state event. A running that arrives while a
// probe is in flight is the probe's turn - a local command Wake asked claude to
// run and swallows - and is no turn of the agent's, so it is not taken; the idle
// after it is. The caller holds a.mu.
func (a *agent) noteClaudeStateLocked(ev core.Event) {
	state := ev.ClaudeState()
	if state == core.SessionRunning && slices.Max(a.pendingProbes[:]) > 0 {
		return
	}
	a.claudeSaid = state
}
