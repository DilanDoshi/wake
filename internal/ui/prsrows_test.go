package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func prAt(repo string, n int) rpc.PR { return rpc.PR{Repo: repo, Num: n, Own: repo == "acme/widgets"} }

// prsApp is an app whose fleet holds the given agents' PRs and whose /prs view holds the given answers.
func prsApp(t *testing.T, held map[string][]rpc.PR, answers ...rpc.PRAnswer) App {
	t.Helper()
	fresh(t)
	var sessions []rpc.SessionStatus
	for _, id := range []string{"s1", "s2", "s3"} { // roster order is attention order: idle ones by name
		sessions = append(sessions, rpc.SessionStatus{ID: id, Name: map[string]string{"s1": "alex", "s2": "bea", "s3": "cy"}[id], State: rpc.StateIdle, PRs: held[id]})
	}
	a := App{fleet: NewFleet().WithStatus(&rpc.Status{Running: true, Sessions: sessions})}
	a.prsUI = PRsView{Up: true, Req: "r1"}
	for _, ans := range answers {
		a.prsUI = a.prsUI.withAnswer(ans)
	}
	return a
}

func answerFor(pr rpc.PR, mutate func(*rpc.PRAnswer)) rpc.PRAnswer {
	a := rpc.PRAnswer{Repo: pr.Repo, Num: pr.Num, State: rpc.PROpen, Review: rpc.PRReviewRequired, Merge: rpc.PRMergeBlocked, Checks: rpc.PRChecks{Passed: 1, Total: 1}}
	if mutate != nil {
		mutate(&a)
	}
	return a
}

func rowKeys(rows []prRow) []string {
	var out []string
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%s:%d", r.agent.Name, r.pr.Num))
	}
	return out
}

// needs-you (checks failing, changes requested), then approved and ready, then pending review, then drafts,
// then merged and closed, dimmed, at the bottom; roster order inside each.
func TestTheRowsAreSortedByWhatNeedsYouFirst(t *testing.T) {
	failing, changes, conflicts := prAt("acme/widgets", 1), prAt("acme/widgets", 2), prAt("acme/widgets", 3)
	approved, pending, asking := prAt("acme/widgets", 4), prAt("acme/widgets", 5), prAt("acme/widgets", 6)
	draft, merged, closed := prAt("acme/widgets", 7), prAt("acme/widgets", 8), prAt("acme/widgets", 9)
	approvedWaiting := prAt("acme/widgets", 10) // approved, but CI has not finished: nothing to do yet

	a := prsApp(t, map[string][]rpc.PR{
		"s1": {merged, draft, approved, failing},
		"s2": {closed, pending, changes, asking},
		"s3": {conflicts, approvedWaiting},
	},
		answerFor(failing, func(a *rpc.PRAnswer) { a.Checks = rpc.PRChecks{Passed: 1, Failed: 1, Total: 2} }),
		answerFor(changes, func(a *rpc.PRAnswer) { a.Review = rpc.PRReviewChanges }),
		answerFor(conflicts, func(a *rpc.PRAnswer) { a.Merge = rpc.PRMergeConflicts }),
		answerFor(approved, func(a *rpc.PRAnswer) { a.Review, a.Merge = rpc.PRReviewApproved, rpc.PRMergeClean }),
		answerFor(approvedWaiting, func(a *rpc.PRAnswer) { a.Review, a.Merge = rpc.PRReviewApproved, rpc.PRMergeBlocked }),
		answerFor(pending, nil),
		answerFor(draft, func(a *rpc.PRAnswer) { a.Draft = true; a.Checks.Failed = 1 }), // a draft's failing CI is not yours yet
		answerFor(merged, func(a *rpc.PRAnswer) { a.State = rpc.PRMerged }),
		answerFor(closed, func(a *rpc.PRAnswer) { a.State = rpc.PRClosed }),
	)

	got := rowKeys(a.prRows())
	want := []string{
		"alex:1", "bea:2", "cy:3", // needs you, in roster order
		"alex:4",                  // approved and ready
		"bea:5", "bea:6", "cy:10", // pending review: an answered one, one still being asked, one approved but waiting
		"alex:7",          // drafts
		"alex:8", "bea:9", // merged and closed
	}
	// bea's #5 and #6 and cy's #10 are one class, in roster order and then the order the agent printed them.
	if !slices.Equal(got, want) {
		t.Errorf("rows in order\n got %v\nwant %v", got, want)
	}
}

func TestARowKnowsWhetherItIsBeingAskedOrHasAnAnswerOrFailedOrHasNone(t *testing.T) {
	asked, failed, waiting := prAt("acme/widgets", 1), prAt("acme/widgets", 2), prAt("acme/widgets", 3)
	a := prsApp(t, map[string][]rpc.PR{"s1": {asked, failed, waiting}},
		answerFor(asked, nil),
		rpc.PRAnswer{Repo: failed.Repo, Num: failed.Num, Problem: rpc.PRProblemFailed, Detail: "no such PR"})
	a.prsUI.Asking = true

	states := map[int]prRowState{}
	for _, r := range a.prRows() {
		states[r.pr.Num] = r.state
	}
	if states[1] != rowAnswered || states[2] != rowFailed || states[3] != rowAsking {
		t.Errorf("states %v", states)
	}

	// The ask is over and nothing was said of #3: it is no longer being asked.
	a.prsUI.Asking = false
	for _, r := range a.prRows() {
		if r.pr.Num == 3 && r.state != rowNotAsked {
			t.Errorf("a PR with no answer after the ask ended is %v, want not asked", r.state)
		}
	}
	// gh itself is the trouble: a row nothing answered says so, and none is being asked.
	a.prsUI.Asking, a.prsUI.Problem = true, rpc.PRProblemMissing
	for _, r := range a.prRows() {
		if r.pr.Num == 3 && r.state != rowUnavailable {
			t.Errorf("with gh missing #3 is %v, want unavailable", r.state)
		}
	}
}

// An ask names the first rpc.MaxPRAsk distinct PRs in roster order; the rest are listed and say they were not asked.
func TestAnAskIsBoundedAndThePastItRowsSayTheyWereNotAsked(t *testing.T) {
	var many []rpc.PR
	for i := 1; i <= rpc.MaxPRAsk+5; i++ {
		many = append(many, prAt("acme/widgets", i))
	}
	a := prsApp(t, map[string][]rpc.PR{"s1": many})

	asked := a.prsAsked()
	if len(asked) != rpc.MaxPRAsk || asked[0].Num != 1 || asked[len(asked)-1].Num != rpc.MaxPRAsk {
		t.Fatalf("asked %d, first %d last %d", len(asked), asked[0].Num, asked[len(asked)-1].Num)
	}
	a.prsUI.Asking = true
	notAsked := 0
	for _, r := range a.prRows() {
		if r.state == rowNotAsked {
			notAsked++
			if r.pr.Num <= rpc.MaxPRAsk {
				t.Errorf("#%d is inside the ask and says it was not asked", r.pr.Num)
			}
		}
	}
	if notAsked != 5 {
		t.Errorf("%d rows past the ask, want 5", notAsked)
	}
}

// Two agents that name one PR are two rows and one question to GitHub.
func TestOnePRTwoAgentsNameIsTwoRowsAndOneQuestion(t *testing.T) {
	shared := prAt("acme/widgets", 7)
	a := prsApp(t, map[string][]rpc.PR{"s1": {shared}, "s2": {{Repo: "ACME/Widgets", Num: 7}}})

	if got := len(a.prRows()); got != 2 {
		t.Errorf("%d rows, want one per agent", got)
	}
	if got := len(a.prsAsked()); got != 1 {
		t.Errorf("%d asked, want the PR once whatever the case of its repository", got)
	}
}

func TestTheViewAimedAtOneAgentListsOnlyItsPRs(t *testing.T) {
	a := prsApp(t, map[string][]rpc.PR{"s1": {prAt("acme/widgets", 1)}, "s2": {prAt("acme/widgets", 2)}})
	a.prsUI.Agent = "s2"
	if got := rowKeys(a.prRows()); !slices.Equal(got, []string{"bea:2"}) {
		t.Errorf("rows %v", got)
	}
	if got := a.prsAsked(); len(got) != 1 || got[0].Num != 2 {
		t.Errorf("asked %v: the ask follows the view", got)
	}
}

func TestADismissedPRIsNotAskedAboutOrListed(t *testing.T) {
	a := prsApp(t, map[string][]rpc.PR{"s1": {prAt("acme/widgets", 1), prAt("acme/widgets", 2)}})
	a.fleet = a.fleet.WithPRHidden("s1", prAt("acme/widgets", 1))
	if got := rowKeys(a.prRows()); !slices.Equal(got, []string{"alex:2"}) {
		t.Errorf("rows %v", got)
	}
	if got := a.prsAsked(); len(got) != 1 || got[0].Num != 2 {
		t.Errorf("asked %v", got)
	}
}
