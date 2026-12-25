package ui

// /prs's rows: one per (agent, pull request), what GitHub said of each as the daemon's replies arrive, and the
// order they are listed in. The order is Dilan's (2026-12-24): what needs you first, merged and closed last.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// prRowState is what a row knows of GitHub.
type prRowState int

const (
	rowAsking      prRowState = iota // asked, the daemon has not answered it yet
	rowAnswered                      // GitHub's answer is in
	rowFailed                        // gh could not read this one PR
	rowUnavailable                   // gh is missing or signed out: no row can be answered
	rowNotAsked                      // not in the ask (past rpc.MaxPRAsk), or the ask ended without it
)

type prRow struct {
	agent Agent
	pr    rpc.PR
	ans   rpc.PRAnswer
	state prRowState
}

// key pins the cursor to one agent's one PR, so a reply that reorders the list cannot move it.
func (r prRow) key() string { return r.agent.ID + "|" + r.pr.Key() }

// The listing's classes, most pressing first.
const (
	classNeedsYou = iota // checks failing, changes requested, or a conflict: nobody can merge it until somebody acts
	classReady           // approved and mergeable now
	classPending         // anything else open, and any row not yet answered
	classDraft
	classFinal // merged or closed
)

func (r prRow) class() int {
	if r.state != rowAnswered {
		return classPending
	}
	a := r.ans
	switch {
	case a.State == rpc.PRMerged || a.State == rpc.PRClosed:
		return classFinal
	case a.Draft:
		return classDraft
	case a.Checks.Failed > 0 || a.Review == rpc.PRReviewChanges || a.Merge == rpc.PRMergeConflicts:
		return classNeedsYou
	case a.Review == rpc.PRReviewApproved && a.Merge == rpc.PRMergeClean:
		return classReady
	}
	return classPending
}

// prsHeld is every (agent, PR) pair the view covers, in roster order and then the order an agent printed them.
func (a App) prsHeld() []prRow {
	var out []prRow
	for _, ag := range a.fleet.OnRoster() {
		if a.prsUI.Agent != "" && ag.ID != a.prsUI.Agent {
			continue
		}
		for _, pr := range ag.prs.list() {
			out = append(out, prRow{agent: ag, pr: pr})
		}
	}
	return out
}

// prsAsked is what an ask names: the view's PRs once each, the first rpc.MaxPRAsk. The daemon enforces the same
// bound, and the rows past it say they were not asked.
func (a App) prsAsked() []rpc.PR {
	var out []rpc.PR
	seen := map[string]struct{}{}
	for _, r := range a.prsHeld() {
		if _, dup := seen[r.pr.Key()]; dup {
			continue
		}
		seen[r.pr.Key()] = struct{}{}
		if out = append(out, r.pr); len(out) == rpc.MaxPRAsk {
			break
		}
	}
	return out
}

// prRows are the listing: each row with what is known of it, in order.
func (a App) prRows() []prRow {
	rows := a.prsHeld()
	asked := map[string]struct{}{}
	for _, pr := range a.prsAsked() {
		asked[pr.Key()] = struct{}{}
	}
	v := a.prsUI
	for i, r := range rows {
		_, inAsk := asked[r.pr.Key()]
		ans, answered := v.answers[r.pr.Key()]
		switch {
		case answered && ans.Problem != "":
			rows[i].ans, rows[i].state = ans, rowFailed
		case answered:
			rows[i].ans, rows[i].state = ans, rowAnswered
		case !inAsk:
			rows[i].state = rowNotAsked
		case v.Problem != "":
			rows[i].state = rowUnavailable
		case v.Asking:
			rows[i].state = rowAsking
		default:
			rows[i].state = rowNotAsked
		}
	}
	slices.SortStableFunc(rows, func(x, y prRow) int { return x.class() - y.class() })
	return rows
}
