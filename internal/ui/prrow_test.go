package ui

// The `↗ PR #N` row is news about the turn that just finished: an own-repository PR first seen while it ran.
// It is not a label the session wears for good, which is what it was while Agent.prs only grew. These drive the
// fold a report takes, with the turn clock held, since the row is told from the turn's own start.

import (
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

var prT0 = time.Unix(1_000, 0)

// reportAt folds one report for s1 at a moment, as the daemon's push does.
func reportAt(t *testing.T, f Fleet, minutes int, state string, prs ...rpc.PR) Fleet {
	t.Helper()
	holdClock(t, prT0.Add(time.Duration(minutes)*time.Minute))
	return f.WithStatus(&rpc.Status{Sessions: []rpc.SessionStatus{{ID: "s1", Name: "sage", State: state, PRs: prs}}})
}

// prRowOf is the second row of the agent's sidebar rows, "" when it has none.
func prRowOf(t *testing.T, f Fleet) string {
	t.Helper()
	a, ok := f.Agent("s1")
	if !ok {
		t.Fatal("no agent")
	}
	rows := Roster{}.rows(a, nil, sidebarRowWidth)
	if len(rows) < 2 {
		return ""
	}
	return strings.TrimSpace(stripANSI(rows[1]))
}

// noPRRow fails unless the agent is finished (the ✔) and still draws no PR row: a row that is missing only
// because the agent is not done proves nothing about the rule under test.
func noPRRow(t *testing.T, f Fleet, why string) {
	t.Helper()
	if !f.done("s1") {
		t.Fatalf("%s: the agent is not done, so the missing row proves nothing", why)
	}
	if got := prRowOf(t, f); strings.Contains(got, "PR") {
		t.Errorf("%s: the row reads %q", why, got)
	}
}

func TestAPullRequestPrintedInTheTurnThatJustFinishedIsNamed(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 3, rpc.StateIdle, ownPR(320))

	if got, want := prRowOf(t, f), "↗ PR #320"; got != want {
		t.Errorf("the finished turn printed #320 and the row reads %q, want %q", got, want)
	}
}

// What the owner's report asked for: the PR is the turn's news and does not return with every later turn.
func TestThePullRequestIsNotNamedAgainAtTheNextTurnsEnd(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 3, rpc.StateIdle, ownPR(320))

	f = reportAt(t, f, 10, rpc.StateWorking, ownPR(320)) // the next turn: the report still carries it
	f = reportAt(t, f, 11, rpc.StateIdle, ownPR(320))
	noPRRow(t, f, "a PR a turn ago is named again")
}

// A PR in the report that opens a turn belongs to that turn, not to the one before it.
func TestAReportThatOpensATurnAndCarriesAPullRequestStampsTheNewTurn(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 5, rpc.StateWorking, ownPR(320)) // idle to working, and the PR, in one report
	f = reportAt(t, f, 6, rpc.StateIdle, ownPR(320))

	if got, want := prRowOf(t, f), "↗ PR #320"; got != want {
		t.Errorf("the PR came with the report that opened the turn and the row reads %q, want %q", got, want)
	}
}

// A client that attaches to a session with PRs already on it has seen none of them printed.
func TestPullRequestsFoundAtAttachAreNoNews(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle, ownPR(320))
	f = reportAt(t, f, 1, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 2, rpc.StateIdle, ownPR(320))
	noPRRow(t, f, "a PR found at attach is named after the first turn this window watched")

	// Nor one in a turn that was already running at attach: its start was not seen, so it ends with no ✔.
	g := reportAt(t, NewFleet(), 0, rpc.StateWorking, ownPR(320))
	g = reportAt(t, g, 1, rpc.StateIdle, ownPR(320))
	if got := prRowOf(t, g); strings.Contains(got, "PR") {
		t.Errorf("a PR in a turn joined mid-flight is named: %q", got)
	}
}

func TestAnotherRepositorysPullRequestPrintedInTheTurnIsNoNews(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, otherPR(17))
	f = reportAt(t, f, 3, rpc.StateIdle, otherPR(17))
	noPRRow(t, f, "another repository's #17 is named")
}

// Several in one turn, across reports: the last own one printed, and a repeat does not restamp.
func TestTheLastOwnPullRequestOfASeveralPrintedInATurnIsNamed(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 3, rpc.StateWorking, ownPR(320), otherPR(17), ownPR(321))
	f = reportAt(t, f, 4, rpc.StateIdle, ownPR(320), otherPR(17), ownPR(321))

	if got, want := prRowOf(t, f), "↗ PR #321"; got != want {
		t.Errorf("the row reads %q, want %q", got, want)
	}
}

func TestARepeatedReportDoesNotMakeAnOldPullRequestNew(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 3, rpc.StateIdle, ownPR(320))
	f = reportAt(t, f, 4, rpc.StateIdle, ownPR(320)) // the same set again, a minute on, still idle

	if got, want := prRowOf(t, f), "↗ PR #320"; got != want {
		t.Errorf("a repeated report took the row away: %q, want %q", got, want)
	}
	// A new turn that prints a second PR names that one alone, and the first stays old.
	f = reportAt(t, f, 20, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 21, rpc.StateWorking, ownPR(320), ownPR(330))
	f = reportAt(t, f, 22, rpc.StateIdle, ownPR(320), ownPR(330))
	if got, want := prRowOf(t, f), "↗ PR #330"; got != want {
		t.Errorf("the second turn's PR: the row reads %q, want %q", got, want)
	}
}

// A turn whose start was never seen has no stamp to match: a set filled at attach (stamps zero) answers none
// for a zero start, rather than matching zero against zero.
func TestNoPullRequestIsNewInATurnWhoseStartWasNeverSeen(t *testing.T) {
	found := Agent{}.withPRs([]rpc.PR{ownPR(1)}) // no turn begun: its stamp is zero
	if pr, ok := found.prs.newestOwnIn(time.Time{}); ok {
		t.Errorf("a zero start matched the zero stamp of %v", pr)
	}
	if _, ok := (*prSet)(nil).newestOwnIn(prT0); ok {
		t.Error("an agent with no PRs named one")
	}
}

// A PR is the same PR whether or not the daemon's word on whose it is has changed since: it keeps the turn it came
// in, so a later turn's report of it with the word changed does not make it news again.
func TestAPullRequestKeepsItsTurnWhenItsOwnershipIsReportedAgain(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, rpc.PR{Repo: "acme/widgets", Num: 320}) // not said to be its own
	f = reportAt(t, f, 3, rpc.StateIdle, rpc.PR{Repo: "acme/widgets", Num: 320})
	f = reportAt(t, f, 10, rpc.StateWorking, rpc.PR{Repo: "acme/widgets", Num: 320, Own: true}) // said to be, a turn on
	f = reportAt(t, f, 11, rpc.StateIdle, rpc.PR{Repo: "acme/widgets", Num: 320, Own: true})

	noPRRow(t, f, "a PR from the turn before was made new by a change in whose it is")
}

// A later turn that changes the set (here, another repository's PR joins it) must not make the PRs already in it new:
// each keeps the turn it came in.
func TestAPullRequestAlreadyHeldKeepsItsTurnWhenALaterTurnChangesTheSet(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 3, rpc.StateIdle, ownPR(320))
	if got, want := prRowOf(t, f), "↗ PR #320"; got != want {
		t.Fatalf("the turn that printed #320 reads %q, want %q", got, want)
	}

	f = reportAt(t, f, 10, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 11, rpc.StateWorking, ownPR(320), otherPR(17)) // the set changes: #320 is held, #17 is new
	f = reportAt(t, f, 12, rpc.StateIdle, ownPR(320), otherPR(17))
	noPRRow(t, f, "a later turn printed only another repository's PR and the row names #320 again")
}

// A turn already running at attach was not watched from its start: what it prints is found, not news. The stamp
// says so, so the row does not rest on the done mark alone.
func TestAPullRequestInATurnJoinedMidFlightIsStampedWithNoTurn(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateWorking, ownPR(320))
	a, _ := f.Agent("s1")
	if pr, ok := a.prs.newestOwnIn(a.startedAt); ok {
		t.Errorf("a PR printed in a turn whose start was never seen is that turn's news: %v", pr)
	}
}

// One number, two repositories: they are two PRs. Another repository's #17 held must not hide the own #17 that
// a later turn prints.
func TestTheSameNumberInTheSessionsOwnRepositoryIsNewWhenAnotherRepositoryHeldIt(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, otherPR(17))
	f = reportAt(t, f, 3, rpc.StateIdle, otherPR(17))
	f = reportAt(t, f, 10, rpc.StateWorking, otherPR(17))
	f = reportAt(t, f, 11, rpc.StateWorking, otherPR(17), ownPR(17))
	f = reportAt(t, f, 12, rpc.StateIdle, otherPR(17), ownPR(17))

	if got, want := prRowOf(t, f), "↗ PR #17"; got != want {
		t.Errorf("the turn printed the own #17 and the row reads %q, want %q", got, want)
	}
}

// A PR found at attach has no turn, and a watched turn that changes the set around it must not give it one.
func TestAPullRequestFoundAtAttachStaysNoNewsWhenAWatchedTurnChangesTheSet(t *testing.T) {
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle, ownPR(320))
	f = reportAt(t, f, 1, rpc.StateWorking, ownPR(320))
	f = reportAt(t, f, 2, rpc.StateWorking, ownPR(320), otherPR(17))
	f = reportAt(t, f, 3, rpc.StateIdle, ownPR(320), otherPR(17))

	noPRRow(t, f, "#320 was found at attach and a watched turn named it")
}
