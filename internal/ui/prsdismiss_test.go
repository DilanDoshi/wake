package ui

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// `d` in /prs hides a PR from this window for good: the report names it every time and it stays hidden,
// from the menu, the sidebar's row and the status bar alike. Nothing is written; a new window starts clean.
func TestADismissedPRStaysHiddenWhateverTheReportsSayAfter(t *testing.T) {
	a := Agent{}.withPRs([]rpc.PR{ownPR(29), ownPR(30)})

	a = a.withPRHidden(ownPR(29))
	if got := a.prs.list(); len(got) != 1 || got[0].Num != 30 {
		t.Fatalf("after hiding #29 the set is %v", got)
	}
	// The daemon keeps naming it in every report.
	a = a.withPRs([]rpc.PR{ownPR(29), ownPR(30)})
	if got := a.prs.list(); len(got) != 1 || got[0].Num != 30 {
		t.Errorf("a report brought #29 back: %v", got)
	}
	// A PR that is new is not hidden by it.
	a = a.withPRs([]rpc.PR{ownPR(29), ownPR(30), ownPR(31)})
	if got := a.prs.list(); len(got) != 2 || got[1].Num != 31 {
		t.Errorf("a new PR was not taken beside the hidden one: %v", got)
	}
	// Whatever the case the daemon spells the repository in: GitHub's names are case-blind.
	a = a.withPRs([]rpc.PR{{Repo: "ACME/Widgets", Num: 29, Own: true}, ownPR(30), ownPR(31)})
	if got := a.prs.list(); len(got) != 2 {
		t.Errorf("a report that spelled the repository in capitals brought #29 back: %v", got)
	}
}

func TestHidingTheLastPRLeavesNoneAndItStaysGone(t *testing.T) {
	a := Agent{}.withPRs([]rpc.PR{ownPR(29)})
	a = a.withPRHidden(ownPR(29))
	if len(a.prs.list()) != 0 {
		t.Fatalf("the set after hiding its only PR is %v", a.prs.list())
	}
	if again := a.withPRs([]rpc.PR{ownPR(29)}); len(again.prs.list()) != 0 || again.prs != a.prs {
		t.Errorf("a report naming only the hidden PR changed the set: %v", again.prs.list())
	}
}

func TestOneAgentsDismissalIsNotAnothers(t *testing.T) {
	st := &rpc.Status{Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "sage", State: rpc.StateIdle, PRs: []rpc.PR{ownPR(29)}},
		{ID: "s2", Name: "rowan", State: rpc.StateIdle, PRs: []rpc.PR{ownPR(29)}},
	}}
	f := NewFleet().WithStatus(st)

	f = f.WithPRHidden("s1", ownPR(29))
	f = f.WithStatus(st)

	one, _ := f.Agent("s1")
	two, _ := f.Agent("s2")
	if len(one.prs.list()) != 0 || len(two.prs.list()) != 1 {
		t.Errorf("sage holds %v, rowan %v: a PR hidden for one agent is hidden for the other", one.prs.list(), two.prs.list())
	}
}

func TestHidingWhatIsNotThereChangesNothing(t *testing.T) {
	f := NewFleet().WithStatus(&rpc.Status{Sessions: []rpc.SessionStatus{{ID: "s1", Name: "sage", PRs: []rpc.PR{ownPR(29)}}}})
	if same := f.WithPRHidden("nobody", ownPR(29)); same.agents["s1"].prs != f.agents["s1"].prs {
		t.Error("hiding for an unknown agent changed the fleet")
	}
	before := f.agents["s1"].prs
	if same := f.WithPRHidden("s1", ownPR(99)); same.agents["s1"].prs != before {
		t.Error("hiding a PR the agent does not hold replaced its set")
	}
}
