package daemon

// What `gh pr view` says of one pull request, read into rpc.PRAnswer. GitHub's JSON is not Claude's, so it is
// read here and not at core's airlock; it is still an outside source, and everything a person can write in it
// (a title) is flattened and bounded before it leaves this file.

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// prViewFields is the --json list the ask names: exactly what parsePRView reads.
const prViewFields = "state,isDraft,reviewDecision,statusCheckRollup,mergeable,mergeStateStatus,title"

// prTitleMax bounds a title, and prDetailMax gh's own first line of a failure.
const (
	prTitleMax  = 200
	prDetailMax = 160
)

// ghAuthExit is the code gh exits with when it has no credentials to use.
const ghAuthExit = 4

// ghCheck is one entry of the rollup: a check run (a conclusion once it has completed, "" until then) or a status
// context (a state). A check run's own `status` word is not read: a run with no conclusion is not done.
type ghCheck struct {
	Type       string `json:"__typename"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
}

type ghPRView struct {
	State          string    `json:"state"`
	IsDraft        bool      `json:"isDraft"`
	ReviewDecision string    `json:"reviewDecision"`
	Mergeable      string    `json:"mergeable"`
	MergeState     string    `json:"mergeStateStatus"`
	Title          string    `json:"title"`
	Checks         []ghCheck `json:"statusCheckRollup"`
}

// parsePRView reads gh's answer. It errors on anything it cannot place: an unknown state is no answer, rather
// than an open pull request.
func parsePRView(out []byte) (rpc.PRAnswer, error) {
	var v ghPRView
	if err := json.Unmarshal(out, &v); err != nil {
		return rpc.PRAnswer{}, fmt.Errorf("unreadable answer: %w", err)
	}
	state, ok := map[string]string{"OPEN": rpc.PROpen, "MERGED": rpc.PRMerged, "CLOSED": rpc.PRClosed}[v.State]
	if !ok {
		return rpc.PRAnswer{}, fmt.Errorf("a state this build does not know: %q", v.State)
	}
	return rpc.PRAnswer{
		Title:  oneLine(v.Title, prTitleMax),
		State:  state,
		Draft:  v.IsDraft,
		Review: map[string]string{"APPROVED": rpc.PRReviewApproved, "CHANGES_REQUESTED": rpc.PRReviewChanges, "REVIEW_REQUIRED": rpc.PRReviewRequired}[v.ReviewDecision],
		Merge:  mergeOf(v),
		Checks: countChecks(v.Checks),
	}, nil
}

// mergeOf is whether the pull request merges as it stands, from the two words GitHub gives.
func mergeOf(v ghPRView) string {
	switch {
	case v.Mergeable == "CONFLICTING" || v.MergeState == "DIRTY":
		return rpc.PRMergeConflicts
	case v.MergeState == "CLEAN" || v.MergeState == "HAS_HOOKS":
		return rpc.PRMergeClean
	case v.MergeState == "BLOCKED" || v.MergeState == "BEHIND" || v.MergeState == "UNSTABLE":
		return rpc.PRMergeBlocked
	}
	return ""
}

// countChecks tallies the rollup. A check run is pending until it has a conclusion and then passes unless it
// says otherwise; a status context speaks in one word. What this build has not met counts as
// failing: a check that is neither done nor known to have passed must not read as green.
func countChecks(checks []ghCheck) rpc.PRChecks {
	var n rpc.PRChecks
	for _, c := range checks {
		n.Total++
		switch {
		case c.Type == "StatusContext":
			switch c.State {
			case "SUCCESS":
				n.Passed++
			case "PENDING", "EXPECTED":
				n.Pending++
			default:
				n.Failed++
			}
		case c.Conclusion == "":
			n.Pending++
		case c.Conclusion == "SUCCESS" || c.Conclusion == "NEUTRAL" || c.Conclusion == "SKIPPED":
			n.Passed++
		default:
			n.Failed++
		}
	}
	return n
}

// classifyGhFailure says why gh gave nothing: not signed in (its own exit code, or the command it tells the
// operator to run), or a failure of this one ask, with gh's first line as the reason.
func classifyGhFailure(exit int, stderr string) (problem, detail string) {
	if exit == ghAuthExit || strings.Contains(stderr, "gh auth login") {
		return rpc.PRProblemAuth, ""
	}
	first, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	return rpc.PRProblemFailed, oneLine(first, prDetailMax)
}
