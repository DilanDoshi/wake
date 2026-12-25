package ui

// Once GitHub has answered for a PR, #327's `↗ PR #320` row carries one word, the daemon's verdict for it. Cold,
// the row is as it was. The word is dropped whole before it is cut.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func ownPRVerdict(num int, verdict string) rpc.PR {
	return rpc.PR{Repo: "acme/widgets", Num: num, Own: true, Verdict: verdict}
}

// afterATurnPrinting is a fleet whose agent printed these PRs in a turn that has ended.
func afterATurnPrinting(t *testing.T, prs ...rpc.PR) Fleet {
	t.Helper()
	f := reportAt(t, NewFleet(), 0, rpc.StateIdle)
	f = reportAt(t, f, 1, rpc.StateWorking)
	f = reportAt(t, f, 2, rpc.StateWorking, prs...)
	return reportAt(t, f, 3, rpc.StateIdle, prs...)
}

func TestTheRowCarriesTheWordGitHubsAnswerCameTo(t *testing.T) {
	for _, c := range []struct{ verdict, want string }{
		{"", "↗ PR #320"},
		{rpc.PRVerdictMerged, "↗ PR #320 merged"},
		{rpc.PRVerdictClosed, "↗ PR #320 closed"},
		{rpc.PRVerdictChecks, "↗ #320 checks ✘"},
		{rpc.PRVerdictChanges, "↗ PR #320 changes"},
		{rpc.PRVerdictApproved, "↗ #320 approved"},
		{rpc.PRVerdictReview, "↗ PR #320 review"},
	} {
		if got := prRowOf(t, afterATurnPrinting(t, ownPRVerdict(320, c.verdict))); got != c.want {
			t.Errorf("verdict %q: the row reads %q, want %q", c.verdict, got, c.want)
		}
	}
}

// The row is the sidebar's, 19 columns inside its walls: the word is dropped whole when it does not fit, never cut, and
// the label "PR " goes before it does.
func TestTheWordIsDroppedWholeBeforeItIsCut(t *testing.T) {
	for _, c := range []struct {
		num     int
		verdict string
		want    string
	}{
		{12345, rpc.PRVerdictApproved, "↗ #12345 approved"}, // the label goes, the word stays: 17 of 17 columns
		{123456, rpc.PRVerdictApproved, "↗ PR #123456"},     // neither fits: the plain row
		{1234, rpc.PRVerdictChecks, "↗ #1234 checks ✘"},
		{1234567, rpc.PRVerdictApproved, "↗ PR #1234567"},
		{1234567, rpc.PRVerdictReview, "↗ #1234567 review"},
	} {
		row := prRowOf(t, afterATurnPrinting(t, ownPRVerdict(c.num, c.verdict)))
		if row != c.want {
			t.Errorf("#%d %s: the row reads %q, want %q", c.num, c.verdict, row, c.want)
		}
		if len([]rune(row)) > sidebarRowWidth-toolIndent {
			t.Errorf("#%d %s: %q is wider than the %d columns it has", c.num, c.verdict, row, sidebarRowWidth-toolIndent)
		}
	}
}

// Merged and closed are final and dim; the ones that need you are coloured, and the colour is the style the
// word is drawn in, so a test that reads the row can tell them apart.
func TestTheWordsColourSaysWhatItMeans(t *testing.T) {
	forceTrueColour(t)
	words := map[string]string{
		rpc.PRVerdictMerged: "merged", rpc.PRVerdictClosed: "closed", rpc.PRVerdictChecks: "checks ✘",
		rpc.PRVerdictChanges: "changes", rpc.PRVerdictApproved: "approved", rpc.PRVerdictReview: "review",
	}
	for verdict, word := range words {
		a, _ := afterATurnPrinting(t, ownPRVerdict(320, verdict)).Agent("s1")
		row := Roster{}.rows(a, nil, sidebarRowWidth)[1]
		if !strings.Contains(row, prWordStyle(verdict).Render(word)) {
			t.Errorf("the %s row does not draw %q in its style: %q", verdict, word, row)
		}
	}
	look := func(verdict string) string { return prWordStyle(verdict).Render("x") }
	if look(rpc.PRVerdictMerged) != look(rpc.PRVerdictClosed) {
		t.Error("merged and closed, both final, are not drawn alike")
	}
	for _, other := range []string{rpc.PRVerdictReview, rpc.PRVerdictChecks, rpc.PRVerdictChanges, rpc.PRVerdictApproved} {
		if look(rpc.PRVerdictMerged) == look(other) {
			t.Errorf("a final PR is drawn as %s is", other)
		}
	}
	if look(rpc.PRVerdictChecks) == look(rpc.PRVerdictApproved) || look(rpc.PRVerdictChecks) == look(rpc.PRVerdictChanges) || look(rpc.PRVerdictApproved) == look(rpc.PRVerdictChanges) {
		t.Error("failing checks, changes requested and approved share a colour")
	}
}

// An old daemon's report carries no verdict, and neither does one that has not been asked: the plain row.
func TestAReportWithNoVerdictLeavesTheRowAsItWas(t *testing.T) {
	row := prRowOf(t, afterATurnPrinting(t, ownPR(320)))
	if strings.Contains(row, "review") || row != "↗ PR #320" {
		t.Errorf("the row reads %q", row)
	}
}

// The verdict moving is a change of the report the window folds, and the row follows it with no other event.
func TestTheRowFollowsTheVerdictWhenTheReportMoves(t *testing.T) {
	f := afterATurnPrinting(t, ownPRVerdict(320, rpc.PRVerdictReview))
	f = reportAt(t, f, 4, rpc.StateIdle, ownPRVerdict(320, rpc.PRVerdictMerged))
	if got, want := prRowOf(t, f), "↗ PR #320 merged"; got != want {
		t.Errorf("the row reads %q after the PR merged, want %q", got, want)
	}
}

// A dismissed PR has no row.
func TestADismissedPRHasNoRow(t *testing.T) {
	f := afterATurnPrinting(t, ownPRVerdict(320, rpc.PRVerdictReview))
	f = f.WithPRHidden("s1", ownPR(320))
	if got := prRowOf(t, f); strings.Contains(got, "PR") {
		t.Errorf("a dismissed PR still has the row %q", got)
	}
}
