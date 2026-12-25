package ui

import (
	"slices"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// prSet is the GitHub pull requests a session's tools printed the address of, held behind a pointer
// for commandSet's reason: Agent stays comparable because Observe decides whether
// an event moved anything by comparing two Agents with ==, and a slice field
// would make that a compile error. The daemon scrapes them from tool results and carries
// them on the report; nothing on Claude's wire names a PR, so the report is the only source.
// Each keeps its repository and whether that is the session's own. Immutable - withPRs
// replaces the pointer rather than appending, and is the only thing that builds one.
//
// arrived[i] is the start of the turn prs[i] was first seen in, zero when that turn's start was not watched
// (attach, a turn joined mid-flight): the sidebar names a PR only in the turn that printed it.
type prSet struct {
	prs     []rpc.PR
	arrived []time.Time
}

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
// set alone the way withCommands does. A PR the set did not hold is stamped with the turn now in
// flight, or the one that has just ended if no other has begun (startedAt is kept until the
// next turn opens), so the caller folds it after the turn's clock has moved. One held keeps its
// stamp, and one a report stops listing loses it.
func (a Agent) withPRs(prs []rpc.PR) Agent {
	if len(prs) == 0 || a.prs.same(prs) {
		return a
	}
	var fallback time.Time
	if a.watchedStart {
		fallback = a.startedAt
	}
	arrived := make([]time.Time, len(prs))
	for i, pr := range prs {
		arrived[i] = a.prs.arrival(pr, fallback)
	}
	a.prs = &prSet{prs: slices.Clone(prs), arrived: arrived}
	return a
}

// arrival is when pr came into this set, or fallback for one it does not hold.
func (p *prSet) arrival(pr rpc.PR, fallback time.Time) time.Time {
	if p != nil {
		for i, held := range p.prs {
			if held.Repo == pr.Repo && held.Num == pr.Num {
				return p.arrived[i]
			}
		}
	}
	return fallback
}

// newestOwnIn is the last PR of the session's own repository first seen in the turn that began at start, and
// false when there is none, or when start is zero (a stamp of no turn never matches).
func (p *prSet) newestOwnIn(start time.Time) (rpc.PR, bool) {
	if p == nil || start.IsZero() {
		return rpc.PR{}, false
	}
	for i := len(p.prs) - 1; i >= 0; i-- {
		if p.prs[i].Own && p.arrived[i].Equal(start) {
			return p.prs[i], true
		}
	}
	return rpc.PR{}, false
}
