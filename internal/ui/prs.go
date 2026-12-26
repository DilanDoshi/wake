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

	// hidden is the keys of PRs this window dismissed (/prs's `d`), window memory only, nothing written: every
	// report still names them and none is let back in. See withPRHidden.
	hidden []string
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
func (a Agent) withPRs(reported []rpc.PR) Agent {
	if len(reported) == 0 {
		return a
	}
	prs := a.prs.unhidden(reported)
	if a.prs.same(prs) {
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
	a.prs = &prSet{prs: slices.Clone(prs), arrived: arrived, hidden: a.prs.hiddenKeys()}
	return a
}

// unhidden is reported less what this window dismissed.
func (p *prSet) unhidden(reported []rpc.PR) []rpc.PR {
	if p == nil || len(p.hidden) == 0 {
		return reported
	}
	out := make([]rpc.PR, 0, len(reported))
	for _, pr := range reported {
		if !slices.Contains(p.hidden, pr.Key()) {
			out = append(out, pr)
		}
	}
	return out
}

func (p *prSet) hiddenKeys() []string {
	if p == nil {
		return nil
	}
	return p.hidden
}

// withPRHidden drops pr from the set and keeps it out, for the rest of this window's life. A PR the agent does
// not hold changes nothing.
func (a Agent) withPRHidden(pr rpc.PR) Agent {
	i := slices.IndexFunc(a.prs.list(), func(held rpc.PR) bool { return held.Key() == pr.Key() })
	if i < 0 {
		return a
	}
	kept := slices.Delete(slices.Clone(a.prs.prs), i, i+1)
	arrived := slices.Delete(slices.Clone(a.prs.arrived), i, i+1)
	a.prs = &prSet{prs: kept, arrived: arrived, hidden: append(slices.Clone(a.prs.hidden), pr.Key())}
	return a
}

// WithPRHidden is a PR dismissed for one agent: the others keep theirs, even the same address.
func (f Fleet) WithPRHidden(id string, pr rpc.PR) Fleet {
	a, ok := f.agents[id]
	if !ok {
		return f
	}
	hidden := a.withPRHidden(pr)
	if hidden.prs == a.prs {
		return f
	}
	f = f.copy()
	f.agents[id] = hidden
	return f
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
