package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// ownRepo is a lookup that names the repository an agent runs in.
func ownRepo(repo string) func() string { return func() string { return repo } }

// recordPRs scrapes a GitHub pull-request address out of the text a tool printed, keeps the repository it
// names beside the number, dedups by the pair, and keeps first-seen order.
func TestRecordPRsKeepsTheRepositoryAndDedupesByRepositoryAndNumber(t *testing.T) {
	own := func(num int) rpc.PR { return rpc.PR{Repo: "acme/widgets", Num: num, Own: true} }
	other := func(repo string, num int) rpc.PR { return rpc.PR{Repo: repo, Num: num} }

	for _, tc := range []struct {
		name string
		text string
		seed []rpc.PR
		own  string
		want []rpc.PR
	}{
		{"one url", "https://github.com/acme/widgets/pull/29\n", nil, "acme/widgets", []rpc.PR{own(29)}},
		{"trailing path", "see https://github.com/acme/widgets/pull/29/files here", nil, "acme/widgets", []rpc.PR{own(29)}},
		{
			"two urls in first-seen order",
			"opened https://github.com/acme/widgets/pull/30 and https://github.com/acme/widgets/pull/29",
			nil, "acme/widgets", []rpc.PR{own(30), own(29)},
		},
		{"another repository's pr is its own repository's", "https://github.com/upstream/widgets/pull/7", nil, "acme/widgets", []rpc.PR{other("upstream/widgets", 7)}},
		{
			"the same number in two repositories is two",
			"https://github.com/acme/widgets/pull/7 https://github.com/upstream/widgets/pull/7",
			nil, "acme/widgets", []rpc.PR{own(7), other("upstream/widgets", 7)},
		},
		{"a repository is its own whatever the case", "https://github.com/Acme/Widgets/pull/5", nil, "acme/widgets", []rpc.PR{{Repo: "Acme/Widgets", Num: 5, Own: true}}},
		{"dedup against the seed", "https://github.com/acme/widgets/pull/29", []rpc.PR{own(29)}, "acme/widgets", []rpc.PR{own(29)}},
		{"dedup ignores the case of the repository", "https://github.com/Acme/Widgets/pull/29", []rpc.PR{own(29)}, "acme/widgets", []rpc.PR{own(29)}},
		{"appended after the seed", "https://github.com/acme/widgets/pull/30", []rpc.PR{own(29)}, "acme/widgets", []rpc.PR{own(29), own(30)}},
		{"no own repository: none is its own", "https://github.com/acme/widgets/pull/3", nil, "", []rpc.PR{other("acme/widgets", 3)}},
		{"a name GitHub allows", "https://github.com/acme/wake.landing_x-2/pull/5", nil, "", []rpc.PR{other("acme/wake.landing_x-2", 5)}},
		{"an owner with an underscore", "https://github.com/handle_corp/widgets/pull/5", nil, "", []rpc.PR{other("handle_corp/widgets", 5)}},
		{"a repository named for the own one's prefix is not the own one", "https://github.com/acme/widgets-extra/pull/5", nil, "acme/widgets", []rpc.PR{other("acme/widgets-extra", 5)}},
		{"nor is it the same pull request", "https://github.com/acme/widgets-extra/pull/5", []rpc.PR{own(5)}, "acme/widgets", []rpc.PR{own(5), other("acme/widgets-extra", 5)}},
		// The two shapes that read like a PR link and are not.
		{"a pulls listing is not a pull", "https://github.com/acme/widgets/pulls", nil, "acme/widgets", nil},
		{"an issue is not a pull", "https://github.com/acme/widgets/issues/29", nil, "acme/widgets", nil},
		{"no url at all", "the build is green", nil, "acme/widgets", nil},
		// What a tool prints is an agent's to choose, and the repository is drawn: a name GitHub cannot hold is no PR.
		{"an escape in the owner", "https://github.com/ac\x1b[2Jme/widgets/pull/9", nil, "", nil},
		{"an escape in the repository", "https://github.com/acme/wid\x1bgets/pull/9", nil, "", nil},
		{"a newline in the repository", "https://github.com/acme/wid\ngets/pull/9", nil, "", nil},
		{"a repository of dots", "https://github.com/acme/../pull/9", nil, "", nil},
		{"an owner past GitHub's 39", "https://github.com/" + strings.Repeat("a", 40) + "/widgets/pull/9", nil, "", nil},
		{"a repository past GitHub's 100", "https://github.com/acme/" + strings.Repeat("w", 101) + "/pull/9", nil, "", nil},
		{"a host that only ends in github.com", "https://notgithub.com/acme/widgets/pull/9", nil, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := recordPRs(tc.seed, tc.text, ownRepo(tc.own))
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordPRs(%v, %q, own %q) = %v, want %v", tc.seed, tc.text, tc.own, got, tc.want)
			}
		})
	}
}

// What most tool output is: nothing to scrape, and so nothing to read from disk.
func TestTheOwnRepositoryIsAskedOnlyWhenAResultNamesAPullRequest(t *testing.T) {
	asked := 0
	own := func() string { asked++; return "acme/widgets" }

	recordPRs(nil, "the build is green\nhttps://github.com/acme/widgets/issues/4", own)
	if asked != 0 {
		t.Errorf("the own repository was asked for %d times by output with no pull request in it", asked)
	}
	recordPRs(nil, "https://github.com/acme/widgets/pull/1 https://github.com/acme/widgets/pull/2", own)
	if asked != 1 {
		t.Errorf("the own repository was asked for %d times for one result, want once", asked)
	}
}

// repoWithOrigin is a directory in a repository whose origin is url.
func repoWithOrigin(t *testing.T, url string) string {
	t.Helper()
	dir := t.TempDir()
	setOrigin(t, dir, url)
	return dir
}

func setOrigin(t *testing.T, dir, url string) {
	t.Helper()
	git := filepath.Join(dir, ".git")
	if err := os.MkdirAll(git, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(git, "config"), []byte("[remote \"origin\"]\n\turl = "+url+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func agentRunningIn(dir string) *agent {
	return newAgent(idAlpha, "alex", "dev", dir, "", core.NewSession(core.Config{SessionID: idAlpha}), func() {})
}

// The scrape is a tool result and not prose: a PR URL an agent writes in a reply
// is a link, not the output of a command it ran.
func TestObserveRecordsAPRFromAToolResultAndNotFromProse(t *testing.T) {
	a := agentRunningIn(repoWithOrigin(t, "git@github.com:acme/widgets.git"))

	a.observe(core.Event{Kind: core.KindAssistantText, Text: "I will open https://github.com/acme/widgets/pull/41"})
	if a.prs != nil {
		t.Fatalf("a PR URL in prose was scraped: %v", a.prs)
	}

	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/acme/widgets/pull/41\n"})
	if got, want := a.prs, []rpc.PR{{Repo: "acme/widgets", Num: 41, Own: true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("after a tool result the session's PRs = %v, want %v", got, want)
	}
}

// The owner's report: a Wake session showed `PR #16, #17`, which were another repository's. The row now
// says whose, and which one this session's repository holds.
func TestAPRFromAnotherRepositoryIsNotTheSessionsOwn(t *testing.T) {
	a := agentRunningIn(repoWithOrigin(t, "https://github.com/DilanDoshi/wake.git"))

	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/DilanDoshi/wake-landing/pull/16\nhttps://github.com/DilanDoshi/wake/pull/412"})

	want := []rpc.PR{{Repo: "DilanDoshi/wake-landing", Num: 16}, {Repo: "DilanDoshi/wake", Num: 412, Own: true}}
	if !reflect.DeepEqual(a.prs, want) {
		t.Errorf("PRs = %v, want %v", a.prs, want)
	}
}

// A session in no repository, or one with no origin, has no own: nothing is claimed for it.
func TestASessionWithNoOriginOwnsNone(t *testing.T) {
	a := agentRunningIn(t.TempDir())
	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/acme/widgets/pull/2"})
	if want := []rpc.PR{{Repo: "acme/widgets", Num: 2}}; !reflect.DeepEqual(a.prs, want) {
		t.Errorf("PRs = %v, want %v", a.prs, want)
	}
}

// The origin is read off disk once per directory the session runs in, not once per tool result: it is the
// config file of a repository an agent can write to, and a fleet of thirty reads it.
func TestTheOwnRepositoryIsReadOncePerDirectory(t *testing.T) {
	first := repoWithOrigin(t, "git@github.com:acme/widgets.git")
	a := agentRunningIn(first)

	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/acme/widgets/pull/1"})
	setOrigin(t, first, "git@github.com:other/repo.git") // changed under it, unread
	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/acme/widgets/pull/2"})
	if want := []rpc.PR{{Repo: "acme/widgets", Num: 1, Own: true}, {Repo: "acme/widgets", Num: 2, Own: true}}; !reflect.DeepEqual(a.prs, want) {
		t.Errorf("the directory was read again: PRs = %v, want %v", a.prs, want)
	}

	// Another directory is another repository.
	a.cwd = repoWithOrigin(t, "git@github.com:elsewhere/else.git")
	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/elsewhere/else/pull/3"})
	if got := a.prs[len(a.prs)-1]; !got.Own || got.Repo != "elsewhere/else" {
		t.Errorf("the session moved to another repository and its PR is %v, want it its own", got)
	}
}

// A subagent's tool result is not the parent's own: a subagent that runs
// `gh pr create` opened its own PR, and the parent's status bar must not claim it.
// The gate is the tree's standing rule for tool activity - fold, rollup and the
// checklist all exclude a subagent-attributed event.
func TestObserveIgnoresASubagentsToolResult(t *testing.T) {
	a := agentRunningIn(spawnedIn)

	a.observe(core.Event{
		Kind:     core.KindToolResult,
		Text:     "https://github.com/acme/widgets/pull/77",
		Subagent: &core.Subagent{Dispatch: "call-1"},
	})
	if a.prs != nil {
		t.Errorf("a subagent's PR was attributed to the parent: %v", a.prs)
	}
}

// The report is the only route a client that attached after the PR was opened
// has to it, so the snapshot has to carry it - the same reason Effort and
// Commands ride the report.
func TestASnapshotCarriesTheScrapedPRs(t *testing.T) {
	a := agentRunningIn(repoWithOrigin(t, "git@github.com:acme/widgets.git"))
	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/acme/widgets/pull/12"})

	if got, want := a.snapshot().PRs, []rpc.PR{{Repo: "acme/widgets", Num: 12, Own: true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("snapshot().PRs = %v, want %v", got, want)
	}
}

// A session that reads a long log names hundreds of pull requests, and the report carries all of them to every
// client on every push: it keeps the newest few.
func TestASessionKeepsTheNewestPullRequestsAndNoMore(t *testing.T) {
	var text strings.Builder
	for n := 1; n <= maxPRs+10; n++ {
		fmt.Fprintf(&text, "https://github.com/acme/widgets/pull/%d\n", n)
	}
	got, _ := recordPRs(nil, text.String(), ownRepo("acme/widgets"))
	if len(got) != maxPRs || got[0].Num != 11 || got[len(got)-1].Num != maxPRs+10 {
		t.Errorf("kept %d PRs, first #%d, last #%d; want the newest %d, #11 to #%d", len(got), got[0].Num, got[len(got)-1].Num, maxPRs, maxPRs+10)
	}
}

// An answer of "none" is an answer: a session in a directory with no GitHub origin does not read the config
// again for every tool result that names a pull request.
func TestAnAbsentOriginIsNotReadAgainForEveryResult(t *testing.T) {
	dir := t.TempDir()
	a := agentRunningIn(dir)

	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/acme/widgets/pull/1"})
	setOrigin(t, dir, "git@github.com:acme/widgets.git") // appears after the first read
	a.observe(core.Event{Kind: core.KindToolResult, Text: "https://github.com/acme/widgets/pull/2"})

	if a.prs[1].Own {
		t.Errorf("the config was read again for the second result: %v", a.prs)
	}
}

// What the scrape keeps is what /prs may ask GitHub about, and the reverse: the two read the same characters,
// lengths and numbers, so a PR on the status bar is one the menu can answer for.
func TestTheScrapeKeepsExactlyWhatARequestMayName(t *testing.T) {
	for _, repo := range []string{
		"acme/widgets", "Acme-Corp/wake.landing_x", "a/b", "a/.hidden", "a/..", "a/.", "a/...", "-acme/widgets", "acme/wid gets",
		strings.Repeat("a", 39) + "/" + strings.Repeat("w", 100), strings.Repeat("a", 40) + "/widgets", "acme/" + strings.Repeat("w", 101),
		"acme/wid\x1bgets", "ac_me/widgets", "9/9", "acme/wid.gets-2",
	} {
		for _, num := range []string{"1", "412", "9999999", "10000000", "0", "00", "007", "99999999999999999999"} {
			got, _ := recordPRs(nil, "https://github.com/"+repo+"/pull/"+num, ownRepo(""))
			n, _ := strconv.Atoi(num)
			want := rpc.PR{Repo: repo, Num: n}.Valid()
			if kept := len(got) == 1; kept != want {
				t.Errorf("repo %q number %s: the scrape kept %v, a request may name it: %v", repo, num, got, want)
			}
		}
	}
}

// What a call added is what it appended, and it stays what it appended however the session's own list is then
// trimmed: at the 50-PR cap the list shifts in place, and a view of it taken before the call would read the same.
func TestRecordPRsSaysWhatItAddedEvenAtTheCap(t *testing.T) {
	var held []rpc.PR
	for i := 1; i <= maxPRs; i++ {
		held = append(held, rpc.PR{Repo: "acme/widgets", Num: i, Own: true})
	}
	held = slices.Grow(held, 14) // room to append in place, as a session that has grown past its cap has

	kept, added := recordPRs(held, "https://github.com/acme/widgets/pull/900\nhttps://github.com/acme/widgets/pull/1", ownRepo("acme/widgets"))

	if len(added) != 1 || added[0].Num != 900 {
		t.Errorf("added %v, want only #900: #1 was held already", added)
	}
	if len(kept) != maxPRs || kept[len(kept)-1].Num != 900 || kept[0].Num != 2 {
		t.Errorf("kept %d PRs from #%d to #%d, want the newest %d, #2 to #900", len(kept), kept[0].Num, kept[len(kept)-1].Num, maxPRs)
	}
	if _, none := recordPRs(kept, "nothing to see", ownRepo("")); none != nil {
		t.Errorf("a result that names no PR added %v", none)
	}
}
