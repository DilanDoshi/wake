package ui

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// prSet is the GitHub pull requests a session's tools printed the address of, held behind a pointer
// for commandSet's reason: Agent stays comparable because Observe decides whether
// an event moved anything by comparing two Agents with ==, and a slice field
// would make that a compile error. The daemon scrapes them from tool results and carries
// them on the report; nothing on Claude's wire names a PR, so the report is the only source.
// Each keeps its repository and whether that is the session's own. Immutable - withPRs
// replaces the pointer rather than appending.
type prSet struct{ prs []rpc.PR }

// list is what to draw, and nil for a session that has printed none.
func (p *prSet) list() []rpc.PR {
	if p == nil {
		return nil
	}
	return p.prs
}

// same reports whether this set already holds exactly these PRs, which is
// what keeps an unchanged report from replacing the pointer and re-rendering the
// status bar every report (BUG-5's rule, one field over from commandSet.same).
func (p *prSet) same(prs []rpc.PR) bool {
	if p == nil {
		return len(prs) == 0
	}
	return slices.Equal(p.prs, prs)
}

// withPRs replaces the set when a report names new PRs and keeps the pointer
// when they have not changed. Report path only - nothing on the event
// stream carries a PR - and it only ever grows, so an empty report leaves the
// set alone the way withCommands does.
func (a Agent) withPRs(prs []rpc.PR) Agent {
	if len(prs) > 0 && !a.prs.same(prs) {
		a.prs = &prSet{prs: slices.Clone(prs)}
	}
	return a
}
