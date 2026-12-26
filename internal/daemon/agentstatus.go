package daemon

import (
	"cmp"
	"slices"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// snapshot is this agent's line in a status report.
func (a *agent) snapshot() rpc.SessionStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Quiet since the last event or, for a turn just sent to an agent idle a while, the send:
	// the evidence behind State counts from the same moment stateLocked does.
	quietSince := a.lastEvent
	if a.owedAt.After(quietSince) {
		quietSince = a.owedAt
	}
	st := rpc.SessionStatus{
		ID:              a.id,
		Name:            a.name,
		Label:           a.label,
		Color:           a.color,
		Dir:             a.dir,
		Cwd:             a.runningIn(),
		ParentID:        a.parent,
		Tool:            a.tool,
		ToolArg:         a.toolArg,
		Effort:          cmp.Or(a.confirmedEffort, a.effort),
		ConfirmedModel:  a.confirmedModel,
		Model:           a.observedModel,
		ContextTokens:   a.contextTokens,
		ContextWindow:   a.contextWindow,
		Budget:          a.budget,
		BypassAvailable: a.allowBypass,
		Credential:      core.Credential(a.keySource, a.tokenSource),
		Agents:          a.agents,
		PRs:             slices.Clone(a.prs),
		Goal:            goalStatus(a.goalCondition),
		Loop:            loopStatus(a.loop),
		State:           a.stateLocked(time.Now()),
		RequestIDs:      a.pendingIDsLocked(),
		PID:             a.sess.Pgid(),
		QuietMS:         time.Since(quietSince).Milliseconds(),
	}
	// Nothing can be sent to a parked or ended session, so its list serves no menu
	// a client can use, yet it is most of a report's bytes. The agent keeps it.
	if st.State != rpc.StateParked && st.State != rpc.StateEnded {
		st.Commands = a.commands
		st.PermissionMode = a.mode
	}
	st.SetTeams(a.teams)
	if conv := a.conversationLocked(); conv != a.id {
		st.Conversation = conv
	}
	switch {
	case a.err != nil:
		st.Error = a.err.Error()
	case a.unreachable != nil:
		st.Error = a.unreachable.Error()
	}
	return st
}
