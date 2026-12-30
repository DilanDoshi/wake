package ui

// Cloud agents on the roster: a session that runs on Claude's cloud, which the
// report marks with SessionStatus.Cloud (rpc/cloud.go). It is an ordinary row -
// teams, colour, @name routing and the strip all read it as any agent's - and
// this file is what the rest of the UI asks about it: whether a row is one, and
// what the report said of it.

import (
	"github.com/DilanDoshi/wake/internal/rpc"
)

// cloudSet is what a cloud agent's report carries beyond a local one's, behind a
// pointer for commandSet's reason: Agent stays comparable and an Agent copied
// into every retained room line costs one word. Immutable - withCloud replaces
// it, and only when a field moved, so an unchanged report compares equal and the
// row memo's key (a pointer) holds.
type cloudSet struct {
	id, url, repo, home string
	// readAt is when the conversation was last copied down, in unix milliseconds.
	readAt int64
	// known is whether claude said what state the session is in at all.
	known bool
	// waiting is a session asking its operator something, which only the Claude
	// app can answer.
	waiting bool
}

// IsCloud reports whether this agent runs on Claude's cloud.
func (a Agent) IsCloud() bool { return a.cloud != nil }

// withCloud folds the report's cloud half. A report without one leaves a row
// local; a row once cloud does not turn local (a session brought home is a new
// agent, and the cloud row stays, marked by home).
func (a Agent) withCloud(c *rpc.CloudStatus) Agent {
	if c == nil {
		return a
	}
	next := cloudSet{id: c.ID, url: c.URL, repo: c.Repo, home: c.Home, readAt: c.ReadAt, known: c.StateKnown, waiting: c.Waiting}
	if a.cloud == nil || *a.cloud != next {
		a.cloud = &next
	}
	return a
}
