package daemon

// Claude's own word on what a session is doing (core.KindSessionState), read into
// the state an agent reports. One direction only (agent.stateLocked reads it); a
// claude that sends none leaves claudeSaid empty and every reading as it was.

import (
	"slices"
	"time"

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
	if state == core.SessionRunning || state == core.SessionRequiresAction {
		a.claudeBusyAt = time.Now()
	}
	a.claudeSaid = state
}

// claudeBusyLocked reports whether claude says it is in a turn Wake wrote nothing
// for: one it started itself, a background subagent's tail, or the moment before an
// ask. requires_action counts, since it arrives just before the ask it announces.
// The caller holds a.mu.
func (a *agent) claudeBusyLocked() bool {
	return a.claudeSaid == core.SessionRunning || a.claudeSaid == core.SessionRequiresAction
}

// claudeBusySinceLocked is claudeBusyLocked for a stop that hit at at: only a turn
// claude began after the stop is one a resume must wait out. The failed turn's own
// running word came before it, and no recording says claude follows a limit's or an
// unreachable API's failure with idle, so it must never hold the resume it caused.
func (a *agent) claudeBusySinceLocked(at time.Time) bool {
	return a.claudeBusyLocked() && a.claudeBusyAt.After(at)
}
