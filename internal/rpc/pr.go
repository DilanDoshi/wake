package rpc

import (
	"regexp"
	"strconv"
	"strings"
)

// PR is one pull request a session's tools printed the address of: the repository it is in, its number, and
// whether that repository is the one the session runs in. A number alone names no repository, and a session
// that read another one's pull request showed it as its own.
type PR struct {
	// Repo is "owner/repo" as the address wrote it, drawn by the status bar: the daemon keeps only GitHub's own
	// characters in it, so it carries no control character.
	Repo string `json:"repo"`

	// Num is the pull request's number in Repo.
	Num int `json:"num"`

	// Own is whether Repo is the repository the session was running in when its tool printed the address:
	// the origin remote of its directory, read once per directory.
	Own bool `json:"own,omitempty"`

	// Verdict is the one word GitHub's last answer for this PR comes to (PRVerdict...), "" while none has
	// been asked for. The daemon holds the answers and joins this onto each report, so a window that opens
	// later draws the same word as one that watched it arrive.
	Verdict string `json:"verdict,omitempty"`
}

// MaxPRNumber is the largest number taken for a pull request's: GitHub's are small, and the daemon builds an
// address from it.
const MaxPRNumber = 9_999_999

// MaxPRAsk is the most pull requests one FramePRStatus may ask about: the daemon runs one gh process for each
// that is not final, a few at a time.
const MaxPRAsk = 100

// prRepoName is GitHub's own owner and repository characters and lengths: a name reaches the screen and an address,
// and an escape, a newline, a space or a leading dash is none. The daemon's scrape reads the same classes
// (internal/daemon/prs.go, held to this by its test).
var prRepoName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// Valid reports whether this is a pull request the daemon may ask GitHub about.
func (p PR) Valid() bool {
	if p.Num < 1 || p.Num > MaxPRNumber || !prRepoName.MatchString(p.Repo) {
		return false
	}
	return strings.Trim(p.Repo[strings.IndexByte(p.Repo, '/')+1:], ".") != "" // `.` and `..` name no repository
}

// URL is the pull request's address on github.com, or "" for one that is not Valid.
func (p PR) URL() string {
	if !p.Valid() {
		return ""
	}
	return "https://github.com/" + p.Repo + "/pull/" + strconv.Itoa(p.Num)
}

// Key names a pull request whatever the case of its repository, GitHub's names being case-blind.
func (p PR) Key() string { return strings.ToLower(p.Repo) + "#" + strconv.Itoa(p.Num) }

// /prs asks the daemon, once when the menu opens and again on `r`, to ask GitHub about a list of pull
// requests. The daemon runs one `gh pr view` per PR that is not final, a few at a time, answers each as it
// returns, and ends the ask with a reply marked Last. It holds the answers (in memory, never written):
// a merged or closed one is never asked again, and the report carries each PR's verdict.
const (
	FramePRStatus      = "pr_status"       // client → daemon: ask about Frame.PRAsk, under RequestID
	FramePRStatusStop  = "pr_status_stop"  // client → daemon: the menu closed; stop asking for RequestID
	FramePRStatusReply = "pr_status_reply" // daemon → client: one PRAnswer, or the end of the ask
)

// What a PRAnswer says of the pull request's state, its review and whether it merges.
const (
	PROpen   = "open"
	PRMerged = "merged"
	PRClosed = "closed"

	PRReviewApproved = "approved"
	PRReviewChanges  = "changes"
	PRReviewRequired = "required"

	PRMergeClean     = "clean"
	PRMergeConflicts = "conflicts"
	PRMergeBlocked   = "blocked"
)

// Why gh gave no answer: it is not on the daemon's PATH, it is not signed in, or it could not read this PR.
const (
	PRProblemMissing = "gh_missing"
	PRProblemAuth    = "gh_auth"
	PRProblemFailed  = "failed"
)

// The one word a PR comes to (PR.Verdict), most pressing first after the two that end it.
const (
	PRVerdictMerged   = "merged"
	PRVerdictClosed   = "closed"
	PRVerdictChecks   = "checks"
	PRVerdictChanges  = "changes"
	PRVerdictApproved = "approved"
	PRVerdictReview   = "review"
)

// PRChecks counts a pull request's checks the way the menu draws them: passed over total.
type PRChecks struct {
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Pending int `json:"pending"`
	Total   int `json:"total"`
}

// PRAnswer is FramePRStatusReply's payload, on Frame.PRAnswer: what GitHub said of one pull request, or why it
// said nothing, or (Last) that the ask is over. Everything a person can write (Title, Detail) is flattened and
// bounded by the daemon, and the window draws it through its own one-row filter all the same.
type PRAnswer struct {
	Repo string `json:"repo,omitempty"`
	Num  int    `json:"num,omitempty"`

	Title  string   `json:"title,omitempty"`
	State  string   `json:"state,omitempty"`
	Draft  bool     `json:"draft,omitempty"`
	Review string   `json:"review,omitempty"`
	Merge  string   `json:"merge,omitempty"`
	Checks PRChecks `json:"checks,omitzero"`

	// Problem is why there is no answer (PRProblem...), Detail gh's own first line when it was PRProblemFailed.
	// On the reply marked Last, gh_missing and gh_auth speak for every PR of the ask.
	Problem string `json:"problem,omitempty"`
	Detail  string `json:"detail,omitempty"`

	// Last marks the end of the ask: no answer follows under this RequestID.
	Last bool `json:"last,omitempty"`

	// Stale marks an answer the daemon replayed from its book because gh could not be asked (PRProblemMissing or
	// PRProblemAuth): what GitHub said when it was last asked, not now.
	Stale bool `json:"stale,omitempty"`
}

// Key is the pull request this answers.
func (a PRAnswer) Key() string { return PR{Repo: a.Repo, Num: a.Num}.Key() }

// Final is whether the pull request can no longer change: merged or closed is never asked about again.
func (a PRAnswer) Final() bool {
	return a.Problem == "" && (a.State == PRMerged || a.State == PRClosed)
}

// Verdict is the word the sidebar draws for this answer, "" when there is none to draw from.
func (a PRAnswer) Verdict() string {
	switch {
	case a.Problem != "" || a.State == "":
		return ""
	case a.State == PRMerged:
		return PRVerdictMerged
	case a.State == PRClosed:
		return PRVerdictClosed
	case a.Checks.Failed > 0:
		return PRVerdictChecks
	case a.Review == PRReviewChanges:
		return PRVerdictChanges
	case a.Review == PRReviewApproved:
		return PRVerdictApproved
	}
	return PRVerdictReview
}
