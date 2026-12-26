package rpc

import (
	"encoding/json"
	"strings"
	"testing"
)

// A PR's repository is drawn and put in an address gh is run on, and the daemon accepts a list of them
// off a socket with no caller check: only GitHub's own characters pass.
func TestAPRIsValidOnlyInGitHubsOwnCharactersAndLengths(t *testing.T) {
	for _, c := range []struct {
		pr   PR
		want bool
	}{
		{PR{Repo: "acme/widgets", Num: 412}, true},
		{PR{Repo: "Acme-Corp/wake.landing_x", Num: 1}, true},
		{PR{Repo: "a/b", Num: 2_000_000}, true},
		{PR{Repo: "acme/widgets", Num: 0}, false},
		{PR{Repo: "acme/widgets", Num: -3}, false},
		{PR{Repo: "acme/widgets", Num: MaxPRNumber + 1}, false},
		{PR{Repo: "", Num: 1}, false},
		{PR{Repo: "acme", Num: 1}, false},
		{PR{Repo: "acme/widgets/extra", Num: 1}, false},
		{PR{Repo: "/widgets", Num: 1}, false},
		{PR{Repo: "acme/", Num: 1}, false},
		{PR{Repo: "-acme/widgets", Num: 1}, false}, // an owner never starts with a dash: it would read as a flag
		{PR{Repo: "acme/..", Num: 1}, false},
		{PR{Repo: "acme/.", Num: 1}, false},
		{PR{Repo: "ac\x1b[2Jme/widgets", Num: 1}, false},
		{PR{Repo: "acme/wid\ngets", Num: 1}, false},
		{PR{Repo: "acme/wid gets", Num: 1}, false},
		{PR{Repo: "acme/widgets?x=1", Num: 1}, false},
		{PR{Repo: "acme/widgets#1", Num: 1}, false},
		{PR{Repo: strings.Repeat("a", 40) + "/widgets", Num: 1}, false},
		{PR{Repo: "acme/" + strings.Repeat("w", 101), Num: 1}, false},
		{PR{Repo: strings.Repeat("a", 39) + "/" + strings.Repeat("w", 100), Num: 1}, true},
	} {
		if got := c.pr.Valid(); got != c.want {
			t.Errorf("%+v.Valid() = %v, want %v", c.pr, got, c.want)
		}
	}
}

func TestAPRsAddressIsGitHubsHostAndItsRepositoryAndNumber(t *testing.T) {
	if got, want := (PR{Repo: "acme/widgets", Num: 412}).URL(), "https://github.com/acme/widgets/pull/412"; got != want {
		t.Errorf("URL = %q, want %q", got, want)
	}
	if got := (PR{Repo: "ac me/widgets", Num: 412}).URL(); got != "" {
		t.Errorf("an invalid PR has the address %q: nothing may build one from a name GitHub cannot hold", got)
	}
}

// A repository is the same one whatever its case, and so is its PR: GitHub's names are case-blind.
func TestTwoPRsAreTheSameOneWhateverTheCaseOfTheirRepository(t *testing.T) {
	a, b := PR{Repo: "Acme/Widgets", Num: 7}, PR{Repo: "acme/widgets", Num: 7, Own: true}
	if a.Key() != b.Key() {
		t.Errorf("Key %q != %q", a.Key(), b.Key())
	}
	if (PR{Repo: "acme/widgets", Num: 8}).Key() == b.Key() {
		t.Error("two numbers share a key")
	}
}

// The wire names are pinned: a build that reads the other keys draws nothing rather than failing the frame.
func TestThePRStatusFramesCarryTheirWireKeys(t *testing.T) {
	ask := Frame{Kind: FramePRStatus, RequestID: "r1", PRAsk: []PR{{Repo: "acme/widgets", Num: 412, Own: true}}}
	raw, err := json.Marshal(ask)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"kind":"pr_status"`, `"request_id":"r1"`, `"pr_ask":[{"repo":"acme/widgets","num":412,"own":true}]`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the ask is %s, want %s in it", raw, want)
		}
	}

	reply := Frame{Kind: FramePRStatusReply, RequestID: "r1", PRAnswer: &PRAnswer{
		Repo: "acme/widgets", Num: 412, Title: "Rate limits", State: PROpen, Draft: true,
		Review: PRReviewApproved, Merge: PRMergeConflicts, Checks: PRChecks{Passed: 3, Failed: 1, Pending: 2, Total: 6},
	}}
	raw, err = json.Marshal(reply)
	if err != nil {
		t.Fatal(err)
	}
	var back Frame
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.PRAnswer == nil || *back.PRAnswer != *reply.PRAnswer {
		t.Errorf("round trip gave %+v, want %+v", back.PRAnswer, reply.PRAnswer)
	}
	for _, want := range []string{`"kind":"pr_status_reply"`, `"pr_answer":{`, `"checks":{"passed":3,"failed":1,"pending":2,"total":6}`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the reply is %s, want %s in it", raw, want)
		}
	}
	// Frames that carry no answer name none: an empty object on every other kind is not free at this rate.
	raw, _ = json.Marshal(Frame{Kind: FrameStatus})
	if strings.Contains(string(raw), "pr_ask") || strings.Contains(string(raw), "pr_answer") {
		t.Errorf("a status ask names a PR field: %s", raw)
	}
}

// The verdict is the one word the sidebar draws once GitHub has answered, and the daemon, the report and the
// menu must agree on it: merged and closed first (final), then failing checks, changes requested, approved, else review.
func TestAnAnswersVerdictIsTheFirstThingGitHubSaidThatNeedsYou(t *testing.T) {
	failing := PRChecks{Passed: 2, Failed: 1, Total: 3}
	for _, c := range []struct {
		name string
		a    PRAnswer
		want string
	}{
		{"never answered", PRAnswer{}, ""},
		{"gh missing", PRAnswer{Problem: PRProblemMissing}, ""},
		{"a PR gh could not read", PRAnswer{Problem: PRProblemFailed, Detail: "no such PR"}, ""},
		{"merged", PRAnswer{State: PRMerged, Review: PRReviewApproved}, PRVerdictMerged},
		{"merged beats failing checks", PRAnswer{State: PRMerged, Checks: failing}, PRVerdictMerged},
		{"closed", PRAnswer{State: PRClosed, Review: PRReviewChanges}, PRVerdictClosed},
		{"failing checks", PRAnswer{State: PROpen, Checks: failing, Review: PRReviewApproved}, PRVerdictChecks},
		{"failing checks beat changes requested", PRAnswer{State: PROpen, Checks: failing, Review: PRReviewChanges}, PRVerdictChecks},
		{"changes requested", PRAnswer{State: PROpen, Review: PRReviewChanges}, PRVerdictChanges},
		{"approved", PRAnswer{State: PROpen, Review: PRReviewApproved}, PRVerdictApproved},
		{"review required", PRAnswer{State: PROpen, Review: PRReviewRequired}, PRVerdictReview},
		{"no review asked of the repository", PRAnswer{State: PROpen}, PRVerdictReview},
		{"a draft is only waiting", PRAnswer{State: PROpen, Draft: true}, PRVerdictReview},
		{"pending checks are not failing", PRAnswer{State: PROpen, Checks: PRChecks{Passed: 1, Pending: 2, Total: 3}}, PRVerdictReview},
	} {
		if got := c.a.Verdict(); got != c.want {
			t.Errorf("%s: Verdict = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestOnlyMergedAndClosedAreFinal(t *testing.T) {
	for state, want := range map[string]bool{PRMerged: true, PRClosed: true, PROpen: false, "": false} {
		if got := (PRAnswer{State: state}).Final(); got != want {
			t.Errorf("Final with state %q = %v, want %v", state, got, want)
		}
	}
	// A problem is no answer: it is never final, so a later ask tries again.
	if (PRAnswer{State: PRMerged, Problem: PRProblemFailed}).Final() {
		t.Error("an answer that carries a problem is final")
	}
}
