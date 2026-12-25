package daemon

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// gh's JSON for a pull request, field for field as `gh pr view --json` prints the ones asked for.
const viewApproved = `{"isDraft":false,"mergeStateStatus":"CLEAN","mergeable":"MERGEABLE","reviewDecision":"APPROVED","state":"OPEN",
"statusCheckRollup":[
 {"__typename":"CheckRun","name":"build","status":"COMPLETED","conclusion":"SUCCESS"},
 {"__typename":"CheckRun","name":"lint","status":"COMPLETED","conclusion":"NEUTRAL"},
 {"__typename":"CheckRun","name":"docs","status":"COMPLETED","conclusion":"SKIPPED"},
 {"__typename":"StatusContext","context":"ci/legacy","state":"SUCCESS"}],
"title":"Token-bucket rate limits"}`

func TestParsePRViewReadsWhatGitHubSaid(t *testing.T) {
	got, err := parsePRView([]byte(viewApproved))
	if err != nil {
		t.Fatal(err)
	}
	want := rpc.PRAnswer{
		Title: "Token-bucket rate limits", State: rpc.PROpen, Review: rpc.PRReviewApproved, Merge: rpc.PRMergeClean,
		Checks: rpc.PRChecks{Passed: 4, Total: 4},
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParsePRViewCountsEachKindOfCheck(t *testing.T) {
	run := func(status, conclusion string) string {
		return `{"__typename":"CheckRun","name":"x","status":"` + status + `","conclusion":"` + conclusion + `"}`
	}
	ctx := func(state string) string {
		return `{"__typename":"StatusContext","context":"x","state":"` + state + `"}`
	}
	for _, c := range []struct {
		name  string
		check string
		want  rpc.PRChecks
	}{
		{"a passed run", run("COMPLETED", "SUCCESS"), rpc.PRChecks{Passed: 1, Total: 1}},
		{"a neutral run", run("COMPLETED", "NEUTRAL"), rpc.PRChecks{Passed: 1, Total: 1}},
		{"a skipped run", run("COMPLETED", "SKIPPED"), rpc.PRChecks{Passed: 1, Total: 1}},
		{"a failed run", run("COMPLETED", "FAILURE"), rpc.PRChecks{Failed: 1, Total: 1}},
		{"a timed out run", run("COMPLETED", "TIMED_OUT"), rpc.PRChecks{Failed: 1, Total: 1}},
		{"a cancelled run", run("COMPLETED", "CANCELLED"), rpc.PRChecks{Failed: 1, Total: 1}},
		{"a run needing action", run("COMPLETED", "ACTION_REQUIRED"), rpc.PRChecks{Failed: 1, Total: 1}},
		{"a run in progress", run("IN_PROGRESS", ""), rpc.PRChecks{Pending: 1, Total: 1}},
		{"a queued run", run("QUEUED", ""), rpc.PRChecks{Pending: 1, Total: 1}},
		{"a waiting run", run("WAITING", ""), rpc.PRChecks{Pending: 1, Total: 1}},
		{"a successful status", ctx("SUCCESS"), rpc.PRChecks{Passed: 1, Total: 1}},
		{"a failed status", ctx("FAILURE"), rpc.PRChecks{Failed: 1, Total: 1}},
		{"an errored status", ctx("ERROR"), rpc.PRChecks{Failed: 1, Total: 1}},
		{"a pending status", ctx("PENDING"), rpc.PRChecks{Pending: 1, Total: 1}},
		{"an expected status", ctx("EXPECTED"), rpc.PRChecks{Pending: 1, Total: 1}},
		// A shape this build has never seen is a check that has not passed: it is counted, and not as a pass.
		{"a state nobody named", run("COMPLETED", "SOMETHING_NEW"), rpc.PRChecks{Failed: 1, Total: 1}},
	} {
		got, err := parsePRView([]byte(`{"state":"OPEN","statusCheckRollup":[` + c.check + `]}`))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got.Checks != c.want {
			t.Errorf("%s: checks %+v, want %+v", c.name, got.Checks, c.want)
		}
	}
}

func TestParsePRViewMapsStateReviewAndMerge(t *testing.T) {
	for _, c := range []struct {
		name, json string
		check      func(rpc.PRAnswer) string
	}{
		{"merged", `{"state":"MERGED"}`, func(a rpc.PRAnswer) string { return a.State + "/" + a.Merge }},
		{"closed", `{"state":"CLOSED"}`, func(a rpc.PRAnswer) string { return a.State + "/" + a.Merge }},
		{"changes requested", `{"state":"OPEN","reviewDecision":"CHANGES_REQUESTED"}`, func(a rpc.PRAnswer) string { return a.Review }},
		{"review required", `{"state":"OPEN","reviewDecision":"REVIEW_REQUIRED"}`, func(a rpc.PRAnswer) string { return a.Review }},
		{"no review asked of the repository", `{"state":"OPEN","reviewDecision":""}`, func(a rpc.PRAnswer) string { return "[" + a.Review + "]" }},
		{"a draft", `{"state":"OPEN","isDraft":true}`, func(a rpc.PRAnswer) string { return map[bool]string{true: "draft"}[a.Draft] }},
		{"conflicts", `{"state":"OPEN","mergeable":"CONFLICTING","mergeStateStatus":"DIRTY"}`, func(a rpc.PRAnswer) string { return a.Merge }},
		{"dirty alone", `{"state":"OPEN","mergeable":"UNKNOWN","mergeStateStatus":"DIRTY"}`, func(a rpc.PRAnswer) string { return a.Merge }},
		{"clean", `{"state":"OPEN","mergeable":"MERGEABLE","mergeStateStatus":"CLEAN"}`, func(a rpc.PRAnswer) string { return a.Merge }},
		{"clean with hooks", `{"state":"OPEN","mergeable":"MERGEABLE","mergeStateStatus":"HAS_HOOKS"}`, func(a rpc.PRAnswer) string { return a.Merge }},
		{"blocked", `{"state":"OPEN","mergeable":"MERGEABLE","mergeStateStatus":"BLOCKED"}`, func(a rpc.PRAnswer) string { return a.Merge }},
		{"behind", `{"state":"OPEN","mergeable":"MERGEABLE","mergeStateStatus":"BEHIND"}`, func(a rpc.PRAnswer) string { return a.Merge }},
		{"unstable", `{"state":"OPEN","mergeable":"MERGEABLE","mergeStateStatus":"UNSTABLE"}`, func(a rpc.PRAnswer) string { return a.Merge }},
		{"not yet computed", `{"state":"OPEN","mergeable":"UNKNOWN","mergeStateStatus":"UNKNOWN"}`, func(a rpc.PRAnswer) string { return "[" + a.Merge + "]" }},
	} {
		want := map[string]string{
			"merged": "merged/", "closed": "closed/", "changes requested": rpc.PRReviewChanges, "review required": rpc.PRReviewRequired,
			"no review asked of the repository": "[]", "a draft": "draft", "conflicts": rpc.PRMergeConflicts, "dirty alone": rpc.PRMergeConflicts,
			"clean": rpc.PRMergeClean, "clean with hooks": rpc.PRMergeClean, "blocked": rpc.PRMergeBlocked, "behind": rpc.PRMergeBlocked,
			"unstable": rpc.PRMergeBlocked, "not yet computed": "[]",
		}[c.name]
		a, err := parsePRView([]byte(c.json))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := c.check(a); got != want {
			t.Errorf("%s: got %q, want %q", c.name, got, want)
		}
	}
}

// What gh prints is read as data: a title is flattened to one row and bounded, an unreadable answer is an error,
// and a state this build does not know is no answer at all.
func TestParsePRViewDistrustsWhatItReads(t *testing.T) {
	a, err := parsePRView([]byte(`{"state":"OPEN","title":"line one\nline\u001b[2J two\u202e` + strings.Repeat("x", 500) + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(a.Title, "\n\x1b") || len([]rune(a.Title)) > prTitleMax {
		t.Errorf("title %q is not one bounded row (%d runes, max %d)", a.Title, len([]rune(a.Title)), prTitleMax)
	}
	for _, bad := range []string{``, `not json`, `[]`, `{"state":"SOMETHING_NEW"}`, `{"title":"no state"}`, `{"state":"OPEN","statusCheckRollup":"x"}`} {
		if _, err := parsePRView([]byte(bad)); err == nil {
			t.Errorf("parsePRView(%q) read it", bad)
		}
	}
}

func TestGhsFailuresAreToldApart(t *testing.T) {
	for _, c := range []struct {
		name    string
		exit    int
		stderr  string
		problem string
	}{
		{"signed out, by its exit code", 4, "", rpc.PRProblemAuth},
		{"signed out, by its words", 1, "To get started with GitHub CLI, please run:  gh auth login\n", rpc.PRProblemAuth},
		{"a token gone bad", 1, "HTTP 401: Bad credentials (https://api.github.com/graphql)\nTry authenticating with:  gh auth login\n", rpc.PRProblemAuth},
		{"a PR it cannot find", 1, "GraphQL: Could not resolve to a PullRequest with the number of 9. (repository.pullRequest)\n", rpc.PRProblemFailed},
		{"the network", 1, "error connecting to api.github.com\n", rpc.PRProblemFailed},
	} {
		problem, detail := classifyGhFailure(c.exit, c.stderr)
		if problem != c.problem {
			t.Errorf("%s: problem %q, want %q", c.name, problem, c.problem)
		}
		if c.problem == rpc.PRProblemFailed && (detail == "" || strings.Contains(detail, "\n")) {
			t.Errorf("%s: detail %q is not gh's first line", c.name, detail)
		}
	}
}
