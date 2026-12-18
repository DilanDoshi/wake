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
	st := rpc.SessionStatus{
		ID:             a.id,
		Name:           a.name,
		Label:          a.label,
		Color:          a.color,
		Dir:            a.dir,
		Cwd:            a.runningIn(),
		ParentID:       a.parent,
		Tool:           a.tool,
		ToolArg:        a.toolArg,
		Effort:         cmp.Or(a.confirmedEffort, a.effort),
		ConfirmedModel: a.confirmedModel,
		Model:          a.observedModel,
		ContextTokens:  a.contextTokens,
		ContextWindow:  a.contextWindow,
		Budget:         a.budget,
		Commands:       a.commands,
		Credential:     core.Credential(a.keySource, a.tokenSource),
		Agents:         a.agents,
		PRs:            slices.Clone(a.prs),
		Goal:           goalStatus(a.goalCondition),
		Loop:           loopStatus(a.loop),
		State:          a.stateLocked(time.Now()),
		RequestIDs:     a.pendingIDsLocked(),
		PID:            a.sess.Pgid(),
		QuietMS:        time.Since(a.lastEvent).Milliseconds(),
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
