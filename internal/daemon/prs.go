package daemon

// Scraping the pull requests a session has opened out of what it already
// streams. A session opens a PR by running `gh pr create`, whose tool result
// prints the URL; recognising that URL is how the status bar learns of the PR
// without a subprocess, a `gh` call, a poll or a timer - the "cheap to leave
// open" non-negotiable, which a per-agent process on a ticker violates thirty
// times over.
//
// It reads core.Event.Text - Wake's own decoded text, off a KindToolResult -
// never the raw JSON, so the airlock's files stay the only place that
// knows Claude's wire. **A tool result, never prose**: a PR URL an agent writes
// in a reply is a link, not the output of a command it ran.
//
// **What it cannot tell apart** is a PR the session *opened* from one it merely
// *read*: the command that produced a result (`gh pr create` vs `gh pr view`)
// lived in the preceding tool_use, and the scrape does not correlate back to it -
// that is the accepted cost of the no-subprocess, no-correlation design the owner
// chose. So a `gh pr view`/`gh pr checkout` or a file that names a PR URL also
// lands here. The segment is therefore "PRs this session's tools surfaced",
// dominated in practice by the create it was built for.
//
// **What it does tell apart** is whose repository the PR is in: each keeps the owner/repo its
// address names, and the session's own is the origin remote of the directory it runs in
// (gitref.Origin, no subprocess, read when that directory changes and a result names a PR).

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/DilanDoshi/wake/internal/gitref"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// maxPRs is how many pull requests a session keeps, the newest: the report carries them all to every client
// on every push, and a session that reads a changelog or a CI log names hundreds.
const maxPRs = 50

// prURL matches a GitHub pull-request URL and captures its repository and number. The host is github.com
// itself (not a longer host), and the owner and repository are GitHub's own characters and lengths, not
// "anything but a slash": a name reaches the status bar, and what a tool prints is an agent's to choose, so
// an escape or a newline in one is no pull request. The literal `/pull/` before the digits is what keeps a
// `/pulls` listing or an `/issues/29` link from reading as a PR.
var prURL = regexp.MustCompile(`(?:^|[^A-Za-z0-9.-])github\.com/([A-Za-z0-9][A-Za-z0-9_-]{0,38})/([A-Za-z0-9._-]{1,100})/pull/(\d+)`)

// recordPRs returns prs with every new pull request named in text appended, deduped by repository (whatever
// its case) and number, in first-seen order, and the newest maxPRs of them. own is the repository the
// session runs in, asked for at most once and only when the text names a pull request, so ordinary tool
// output costs no read.
func recordPRs(prs []rpc.PR, text string, own func() string) []rpc.PR {
	matches := prURL.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return prs
	}
	mine := own()
	for _, m := range matches {
		n, err := strconv.Atoi(m[3])
		repo := m[1] + "/" + m[2]
		if err != nil || n < 1 || n > rpc.MaxPRNumber || strings.Trim(m[2], ".") == "" || // `.` and `..` are no repository's name
			slices.ContainsFunc(prs, func(p rpc.PR) bool { return p.Num == n && strings.EqualFold(p.Repo, repo) }) {
			continue
		}
		prs = append(prs, rpc.PR{Repo: repo, Num: n, Own: mine != "" && strings.EqualFold(repo, mine)})
	}
	if len(prs) > maxPRs {
		prs = slices.Delete(prs, 0, len(prs)-maxPRs)
	}
	return prs
}

// ownRepo is the repository this session runs in, "owner/repo", or "" when its directory
// has no GitHub origin. The git config is read when the directory is not the one last read
// for, which is once per directory it runs in. The caller holds a.mu.
func (a *agent) ownRepo() string {
	if dir := a.runningIn(); dir != a.repoDir {
		a.repo, a.repoDir = gitref.Origin(dir), dir
	}
	return a.repo
}

// noteFresh adds to fresh the PRs now holds that was had not, keeping the newest maxPRs: a turn can name more than a
// session keeps.
func noteFresh(fresh, was, now []rpc.PR) []rpc.PR {
	for _, pr := range now {
		if !slices.ContainsFunc(was, func(held rpc.PR) bool { return held.Key() == pr.Key() }) {
			fresh = append(fresh, pr)
		}
	}
	return fresh[max(len(fresh)-maxPRs, 0):]
}
