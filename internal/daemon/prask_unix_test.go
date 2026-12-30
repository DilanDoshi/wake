//go:build unix

package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

var (
	widgets1  = rpc.PR{Repo: "acme/widgets", Num: 1, Own: true}
	widgets2  = rpc.PR{Repo: "acme/widgets", Num: 2, Own: true}
	widgets3  = rpc.PR{Repo: "acme/widgets", Num: 3, Own: true}
	elsewhere = rpc.PR{Repo: "other/thing", Num: 9}
)

// ghOpen is gh's answer for an open, approved pull request whose checks have all passed; ghBody varies it.
func ghOpen() string { return ghBody("OPEN", "APPROVED", "CLEAN", false, "SUCCESS") }

func ghBody(state, review, mergeState string, draft bool, conclusions ...string) string {
	var checks []string
	for _, c := range conclusions {
		checks = append(checks, fmt.Sprintf(`{"__typename":"CheckRun","name":"build","status":"COMPLETED","conclusion":%q}`, c))
	}
	return fmt.Sprintf(`{"state":%q,"reviewDecision":%q,"mergeStateStatus":%q,"mergeable":"MERGEABLE","isDraft":%v,"title":"A pull request","statusCheckRollup":[%s]}`,
		state, review, mergeState, draft, strings.Join(checks, ","))
}

// askPR writes one ask and returns what came back under its RequestID: the answers in the order they arrived,
// and the reply that ends it.
func askPRs(c *testClient, req string, prs ...rpc.PR) (answers []rpc.PRAnswer, last rpc.PRAnswer) {
	c.t.Helper()
	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: req, PRAsk: prs})
	return awaitPRs(c, req)
}

func awaitPRs(c *testClient, req string) (answers []rpc.PRAnswer, last rpc.PRAnswer) {
	c.t.Helper()
	return awaitPRsWithin(c, req, testTimeout)
}

// awaitPRsWithin is awaitPRs for an ask of many gh runs, which a loaded machine under -race takes longer to run
// than any one wait should.
func awaitPRsWithin(c *testClient, req string, d time.Duration) (answers []rpc.PRAnswer, last rpc.PRAnswer) {
	c.t.Helper()
	isLast := func(f rpc.Frame) bool {
		return f.Kind == rpc.FramePRStatusReply && f.RequestID == req && f.PRAnswer != nil && f.PRAnswer.Last
	}
	end, ok := c.awaitWithin(d, "the end of the ask "+req, isLast)
	if !ok {
		c.t.Fatalf("waited %v for the end of the ask %s and it never arrived", d, req)
	}
	for _, f := range c.seen {
		if f.Kind == rpc.FramePRStatusReply && f.RequestID == req && f.PRAnswer != nil && !f.PRAnswer.Last {
			answers = append(answers, *f.PRAnswer)
		}
	}
	return answers, *end.PRAnswer
}

func prKeysOf(answers []rpc.PRAnswer) []string {
	var out []string
	for _, a := range answers {
		out = append(out, a.Key())
	}
	return out
}

func waitGone(t *testing.T, pid int, what string) {
	t.Helper()
	if pid == 0 {
		t.Fatalf("no pid for %s", what)
	}
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s (pid %d) is still running", what, pid)
}

func waitPID(t *testing.T, g *ghDir, pr rpc.PR, ext string) int {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		if pid := g.pid(pr, ext); pid != 0 {
			return pid
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("gh never wrote its pid for %v", pr)
	return 0
}

func TestAnAskIsAnsweredPerPRAsEachReturnsAndEndsWithLast(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 400) // slow
	g.answer(widgets2, ghOpen(), 0)   // at once
	g.answer(widgets3, ghBody("OPEN", "REVIEW_REQUIRED", "BLOCKED", false, "SUCCESS", "FAILURE"), 150)
	d := startDaemon(t)
	c := attach(t, d.socket)

	answers, last := askPRs(c, "r1", widgets1, widgets2, widgets3)

	if want := []string{widgets2.Key(), widgets3.Key(), widgets1.Key()}; !slices.Equal(prKeysOf(answers), want) {
		t.Errorf("answers arrived as %v, want %v (each as its gh returned)", prKeysOf(answers), want)
	}
	if last.Problem != "" || last.Repo != "" {
		t.Errorf("the end of the ask is %+v, want a bare Last", last)
	}
	for _, a := range answers {
		if a.Key() == widgets3.Key() && (a.Checks.Failed != 1 || a.Checks.Passed != 1 || a.Review != rpc.PRReviewRequired || a.Merge != rpc.PRMergeBlocked) {
			t.Errorf("the failing PR's answer is %+v", a)
		}
	}
	want := "argv pr view https://github.com/acme/widgets/pull/1 --json " + prViewFields
	if !slices.Contains(g.calls(), want) {
		t.Errorf("gh was run as %v, want a call %q", g.calls(), want)
	}
}

// One process per PR at open, bounded: however long the list, only a few run at once.
func TestAtMostAFewGhRunAtOnce(t *testing.T) {
	g := fakeGh(t)
	var prs []rpc.PR
	for i := 1; i <= 12; i++ {
		pr := rpc.PR{Repo: "acme/widgets", Num: i}
		g.answer(pr, ghOpen(), 120)
		prs = append(prs, pr)
	}
	d := startDaemon(t)
	c := attach(t, d.socket)

	answers, _ := askPRs(c, "r1", prs...)

	if len(answers) != 12 {
		t.Fatalf("%d answers, want 12", len(answers))
	}
	// Four is the contract (the constant is checked against it, not the other way round).
	if got := g.maxConcurrent(); got > 4 || got < 2 || prAsksAtOnce != 4 {
		t.Errorf("%d gh processes ran at once (limit %d), want between 2 and 4", got, prAsksAtOnce)
	}
}

// The bound is the daemon's, not an ask's: two windows asking at once share it.
func TestTheBoundOnGhIsSharedByEveryWindowThatAsks(t *testing.T) {
	g := fakeGh(t)
	var first, second []rpc.PR
	for i := 1; i <= 8; i++ {
		a, b := rpc.PR{Repo: "acme/widgets", Num: i}, rpc.PR{Repo: "acme/site", Num: i}
		g.answer(a, ghOpen(), 150)
		g.answer(b, ghOpen(), 150)
		first, second = append(first, a), append(second, b)
	}
	d := startDaemon(t)
	one, two := attach(t, d.socket), attach(t, d.socket)

	one.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r1", PRAsk: first})
	two.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r2", PRAsk: second})
	awaitPRs(one, "r1")
	awaitPRs(two, "r2")

	if got := g.maxConcurrent(); got > 4 {
		t.Errorf("%d gh processes ran at once for two windows' asks, want at most 4 for the daemon", got)
	}
}

// A gh that prints without end is cut at the cap: its answer is "too large", never held whole.
func TestAnAnswerPastTheCapIsRefusedAndNeverBufferedWhole(t *testing.T) {
	g := fakeGh(t)
	g.write(widgets1, "big", "")
	d := startDaemon(t)
	c := attach(t, d.socket)

	answers, last := askPRs(c, "r1", widgets1)

	if last.Problem != "" || len(answers) != 1 || answers[0].Problem != rpc.PRProblemFailed || !strings.Contains(answers[0].Detail, "too large") {
		t.Errorf("an over-long answer read as %+v, last %+v: want a failure that says it is too large", answers, last)
	}
}

func TestACappedBufferKeepsTheFrontAndSaysMoreCame(t *testing.T) {
	var b cappedBuffer
	chunk := strings.Repeat("x", prOutputMax/2+1)
	for range 3 {
		if n, err := b.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatalf("Write = %d, %v: it must take everything offered or the copy ends in a short write", n, err)
		}
	}
	if len(b.Bytes()) != prOutputMax || !b.over {
		t.Errorf("kept %d bytes, over %v, want %d and true", len(b.Bytes()), b.over, prOutputMax)
	}
	var ok cappedBuffer
	_, _ = ok.Write([]byte("short"))
	if ok.over || ok.String() != "short" {
		t.Errorf("a short write was marked over or changed: %q %v", ok.String(), ok.over)
	}
}

// Merged and closed are final: replayed from the daemon's book, never asked again. An open one is asked every time.
func TestAFinalAnswerIsReplayedAndNeverAskedAgain(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghBody("MERGED", "APPROVED", "UNKNOWN", false, "SUCCESS"), 0)
	g.answer(widgets2, ghBody("OPEN", "REVIEW_REQUIRED", "BLOCKED", false, "SUCCESS"), 0)
	g.answer(widgets3, ghBody("CLOSED", "", "UNKNOWN", false), 0)
	d := startDaemon(t)
	c := attach(t, d.socket)

	askPRs(c, "r1", widgets1, widgets2, widgets3)
	answers, _ := askPRs(c, "r2", widgets1, widgets2, widgets3)

	for pr, want := range map[rpc.PR]int{widgets1: 1, widgets2: 2, widgets3: 1} {
		if got := g.started(pr); got != want {
			t.Errorf("gh ran %d times for %s, want %d", got, pr.Key(), want)
		}
	}
	states := map[string]string{}
	for _, a := range answers {
		states[a.Key()] = a.State
	}
	if states[widgets1.Key()] != rpc.PRMerged || states[widgets3.Key()] != rpc.PRClosed || states[widgets2.Key()] != rpc.PROpen {
		t.Errorf("the second ask answered %v: finals must be replayed from the book", states)
	}
}

func TestClosingTheMenuKillsTheGhItStarted(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 20_000)
	g.write(widgets1, "child", "") // gh leaves a grandchild in its group, as a credential helper would
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r1", PRAsk: []rpc.PR{widgets1}})
	pid, child := waitPID(t, g, widgets1, "pid"), waitPID(t, g, widgets1, "childpid")

	c.send(rpc.Frame{Kind: rpc.FramePRStatusStop, RequestID: "r1"})

	waitGone(t, pid, "gh")
	waitGone(t, child, "gh's child")
	// Nothing more is said under a stopped ask.
	c.send(rpc.Frame{Kind: rpc.FrameStatus})
	c.await("a status reply", func(f rpc.Frame) bool { return f.Kind == rpc.FrameStatusReply })
	for _, f := range c.seen {
		if f.Kind == rpc.FramePRStatusReply {
			t.Errorf("a reply to a stopped ask: %+v", f.PRAnswer)
		}
	}
}

func TestAClientThatVanishesStopsItsAsks(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 20_000)
	d := startDaemon(t)
	_ = attach(t, d.socket) // another window stays, or an empty daemon quits and takes the gh with it for the wrong reason
	c := attach(t, d.socket)

	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r1", PRAsk: []rpc.PR{widgets1}})
	pid := waitPID(t, g, widgets1, "pid")
	_ = c.conn.Close()

	waitGone(t, pid, "gh")
}

// `r` asks again under a new id, and the first ask's gh is killed rather than left to finish.
func TestANewAskReplacesTheOldOne(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 20_000)
	g.answer(widgets2, ghOpen(), 0)
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r1", PRAsk: []rpc.PR{widgets1}})
	first := waitPID(t, g, widgets1, "pid")

	answers, _ := askPRs(c, "r2", widgets2)

	waitGone(t, first, "the first ask's gh")
	if len(answers) != 1 || answers[0].Key() != widgets2.Key() {
		t.Errorf("the second ask was answered %v", prKeysOf(answers))
	}
	for _, f := range c.seen {
		if f.Kind == rpc.FramePRStatusReply && f.RequestID == "r1" {
			t.Errorf("a reply under the replaced ask: %+v", f.PRAnswer)
		}
	}
}

func TestGhOffThePathIsSaidOnceForTheWholeAsk(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 0)
	d := startDaemon(t)
	c := attach(t, d.socket)
	t.Setenv("PATH", t.TempDir()) // after the daemon is up: it needs its own tools to start, and the ask looks gh up as it is asked

	answers, last := askPRs(c, "r1", widgets1, widgets2)

	if last.Problem != rpc.PRProblemMissing || len(answers) != 0 {
		t.Errorf("answers %v, last %+v: want no answer and gh_missing", prKeysOf(answers), last)
	}
	if got := g.started(widgets1); got != 0 {
		t.Errorf("gh ran %d times with it off the PATH", got)
	}
}

func TestAGhSignedOutIsSaidOnceAndStopsTheAsking(t *testing.T) {
	g := fakeGh(t)
	g.signedOut()
	var prs []rpc.PR
	for i := 1; i <= 20; i++ {
		pr := rpc.PR{Repo: "acme/widgets", Num: i}
		g.answer(pr, ghOpen(), 0)
		prs = append(prs, pr)
	}
	d := startDaemon(t)
	c := attach(t, d.socket)

	answers, last := askPRs(c, "r1", prs...)

	if last.Problem != rpc.PRProblemAuth || len(answers) != 0 {
		t.Errorf("answers %v, last %+v: want no answer and gh_auth", prKeysOf(answers), last)
	}
	// Four may already be running when the first says so; none after. (A signed-out fake logs its argv and no more.)
	n := 0
	for _, pr := range prs {
		n += g.asked(pr)
	}
	if n > 4 || n < 1 {
		t.Errorf("gh was run %d times for 20 PRs once it said it was signed out; only the up to 4 already running may be", n)
	}
}

func TestAPRGhCannotReadIsAProblemOfItsOwn(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 0)
	g.fail(widgets2, 1, "GraphQL: Could not resolve to a PullRequest with the number of 2.\nsecond line\n")
	d := startDaemon(t)
	c := attach(t, d.socket)

	answers, last := askPRs(c, "r1", widgets1, widgets2)

	if last.Problem != "" {
		t.Errorf("one unreadable PR is the whole ask's problem: %+v", last)
	}
	byKey := map[string]rpc.PRAnswer{}
	for _, a := range answers {
		byKey[a.Key()] = a
	}
	if bad := byKey[widgets2.Key()]; bad.Problem != rpc.PRProblemFailed || !strings.HasPrefix(bad.Detail, "GraphQL: Could not resolve") || strings.Contains(bad.Detail, "second line") {
		t.Errorf("the unreadable PR's answer is %+v", bad)
	}
	if good := byKey[widgets1.Key()]; good.State != rpc.PROpen {
		t.Errorf("the readable PR's answer is %+v", good)
	}
}

// What a window sends is not trusted: the daemon builds an address from it and runs a process on it.
func TestAnAskIsValidatedDedupedAndBounded(t *testing.T) {
	g := fakeGh(t)
	var prs []rpc.PR
	for i := 1; i <= rpc.MaxPRAsk+30; i++ {
		pr := rpc.PR{Repo: "acme/widgets", Num: i}
		g.answer(pr, ghOpen(), 0)
		prs = append(prs, pr)
	}
	prs = append([]rpc.PR{
		{Repo: "-evil/widgets", Num: 1}, {Repo: "acme/wid gets", Num: 1}, {Repo: "acme/widgets", Num: 0},
		{Repo: "ACME/Widgets", Num: 1}, // the same PR as acme/widgets#1, whatever the case
	}, prs...)
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r1", PRAsk: prs})
	answers, _ := awaitPRsWithin(c, "r1", 4*testTimeout) // a hundred gh runs, four at a time

	if len(answers) != rpc.MaxPRAsk {
		t.Errorf("%d answers, want the first %d valid and distinct", len(answers), rpc.MaxPRAsk)
	}
	got := map[string]bool{}
	for _, a := range answers {
		got[a.Key()] = true
		if !(rpc.PR{Repo: a.Repo, Num: a.Num}).Valid() {
			t.Errorf("an invalid PR was answered: %+v", a)
		}
	}
	if !got[rpc.PR{Repo: "acme/widgets", Num: rpc.MaxPRAsk}.Key()] {
		t.Errorf("#%d is missing: an invalid PR took a place in the ask", rpc.MaxPRAsk)
	}
	if got := g.started(rpc.PR{Repo: "acme/widgets", Num: 1}); got != 1 {
		t.Errorf("acme/widgets#1 was asked %d times, want once", got)
	}
	for _, l := range g.calls() {
		if strings.Contains(l, "evil") || strings.Contains(l, "wid gets") || strings.Contains(l, "/0 ") || strings.Contains(l, "view  --json") {
			t.Errorf("gh was run for an invalid PR: %q", l)
		}
	}
}

func TestAGhThatHangsIsKilledAtItsDeadlineWithItsChildren(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 20_000)
	g.write(widgets1, "child", "")
	prev := prAskTimeout
	prAskTimeout = 400 * time.Millisecond
	t.Cleanup(func() { prAskTimeout = prev })
	d := startDaemon(t)
	c := attach(t, d.socket)

	answers, _ := askPRs(c, "r1", widgets1)

	if len(answers) != 1 || answers[0].Problem != rpc.PRProblemFailed || !strings.Contains(answers[0].Detail, "timed out") {
		t.Errorf("a hung gh answered %+v, want a failure that says it timed out", answers)
	}
	waitGone(t, g.pid(widgets1, "pid"), "gh")
	waitGone(t, g.pid(widgets1, "childpid"), "gh's child")
}

func TestAStopForAnAskThatIsNotRunningIsHarmless(t *testing.T) {
	fakeGh(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FramePRStatusStop, RequestID: "nothing"})
	c.send(rpc.Frame{Kind: rpc.FramePRStatusStop})
	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "empty"})
	if _, last := awaitPRs(c, "empty"); last.Problem != "" {
		t.Errorf("an empty ask ended with %+v", last)
	}
}

// --- a turn's end asks about what the turn printed, for the sidebar's word ---

// prSettle is how long a test waits to see something not happen: gh is started on a goroutine behind the event.
const prSettle = 400 * time.Millisecond

// shortenPRRefresh makes a turn end's interval a millisecond for the rest of the test.
func shortenPRRefresh(t *testing.T) {
	t.Helper()
	prRefreshShorter.Store(int64(time.Millisecond))
	t.Cleanup(func() { prRefreshShorter.Store(0) })
}

func prEventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("waited %v for %s", testTimeout, what)
}

// printing is what the next turn of every prs agent prints, one address a line.
func printing(t *testing.T, prs ...rpc.PR) {
	t.Helper()
	var lines []string
	for _, pr := range prs {
		lines = append(lines, pr.URL())
	}
	path := os.Getenv(fakePRURLsEnv)
	if path == "" {
		path = filepath.Join(t.TempDir(), "urls")
		t.Setenv(fakePRURLsEnv, path)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
}

// prAgent spawns an agent in a repository whose origin is acme/widgets, whose tools print what printing says.
func prAgent(t *testing.T, c *testClient, id, name string) {
	t.Helper()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id, Text: name, Dir: repoWithOrigin(t, "git@github.com:acme/widgets.git")})
	c.await("the spawned session", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			if s.ID == id && s.State != rpc.StateEnded {
				return true
			}
		}
		return false
	})
}

// verdictsOf is each PR's verdict in the report, by key.
func verdictsOf(c *testClient, id string) map[string]string {
	out := map[string]string{}
	for _, s := range c.status().Sessions {
		if s.ID == id {
			for _, pr := range s.PRs {
				out[pr.Key()] = pr.Verdict
			}
		}
	}
	return out
}

func TestATurnEndAsksAboutTheOwnPRsItPrintedAndTheReportCarriesTheVerdicts(t *testing.T) {
	fakeClaudeOnPath(t, "prs")
	g := fakeGh(t)
	g.answer(widgets1, ghBody("OPEN", "CHANGES_REQUESTED", "BLOCKED", false, "SUCCESS"), 0)
	g.answer(widgets2, ghBody("MERGED", "APPROVED", "UNKNOWN", false, "SUCCESS"), 0)
	g.answer(elsewhere, ghOpen(), 0)
	printing(t, widgets1, widgets2, elsewhere)
	d := startDaemon(t)
	c := attach(t, d.socket)
	prAgent(t, c, idAlpha, "alex")

	turn(c, idAlpha, "go")

	prEventually(t, "the report to carry the verdicts", func() bool {
		v := verdictsOf(c, idAlpha)
		return v[widgets1.Key()] == rpc.PRVerdictChanges && v[widgets2.Key()] == rpc.PRVerdictMerged
	})
	time.Sleep(prSettle)
	if got := g.started(elsewhere); got != 0 {
		t.Errorf("gh ran %d times for another repository's PR at a turn end: only a person's /prs asks about those", got)
	}
	if v := verdictsOf(c, idAlpha)[elsewhere.Key()]; v != "" {
		t.Errorf("a PR nobody asked about has the verdict %q", v)
	}
}

// The row names a PR only in the turn that printed it, so only that turn's end asks: a later turn that names nothing
// new has nothing on show for an ask to refresh, and a PR it prints again is no news either.
func TestATurnEndAsksOnlyAboutWhatTheTurnNewlyPrinted(t *testing.T) {
	fakeClaudeOnPath(t, "prs")
	g := fakeGh(t)
	for _, pr := range []rpc.PR{widgets1, widgets3} {
		g.answer(pr, ghBody("OPEN", "REVIEW_REQUIRED", "BLOCKED", false, "SUCCESS"), 0)
	}
	printing(t, widgets1)
	d := startDaemon(t)
	c := attach(t, d.socket)
	prAgent(t, c, idAlpha, "alex")

	turn(c, idAlpha, "one")
	prEventually(t, "the first ask", func() bool { return g.started(widgets1) == 1 })

	shortenPRRefresh(t)
	time.Sleep(5 * time.Millisecond)
	turn(c, idAlpha, "two") // the same address again, long after the interval: not news
	time.Sleep(prSettle)
	if got := g.started(widgets1); got != 1 {
		t.Errorf("a turn that printed an address the session already held asked again (%d runs)", got)
	}

	printing(t, widgets1, widgets3)
	turn(c, idAlpha, "three")
	prEventually(t, "the new PR asked", func() bool { return g.started(widgets3) == 1 })
	time.Sleep(prSettle)
	if got := g.started(widgets1); got != 1 {
		t.Errorf("the old PR was asked again beside the new one (%d runs)", got)
	}
}

// At most once per PR per interval across agents: a second agent that prints a PR the first just asked about waits
// the interval out, and a merged one is never asked twice.
func TestATurnEndAsksAPRAtMostOncePerIntervalWhoeverPrintsItAndAFinalOneNever(t *testing.T) {
	fakeClaudeOnPath(t, "prs")
	g := fakeGh(t)
	g.answer(widgets1, ghBody("OPEN", "REVIEW_REQUIRED", "BLOCKED", false, "SUCCESS"), 0)
	g.answer(widgets2, ghBody("MERGED", "APPROVED", "UNKNOWN", false, "SUCCESS"), 0)
	printing(t, widgets1, widgets2)
	d := startDaemon(t)
	c := attach(t, d.socket)
	prAgent(t, c, idAlpha, "alex")
	prAgent(t, c, idBeta, "robin")

	turn(c, idAlpha, "one")
	prEventually(t, "the first answers kept", func() bool {
		v := verdictsOf(c, idAlpha)
		return v[widgets1.Key()] != "" && v[widgets2.Key()] == rpc.PRVerdictMerged
	})

	turn(c, idBeta, "two") // inside the interval, and the same two addresses
	time.Sleep(prSettle)
	if g.started(widgets1) != 1 || g.started(widgets2) != 1 {
		t.Fatalf("a second agent's turn end inside the interval asked again: %d and %d runs", g.started(widgets1), g.started(widgets2))
	}

	// Past the interval a third agent's news is asked again if it is open, never if it is final.
	shortenPRRefresh(t)
	time.Sleep(5 * time.Millisecond)
	prAgent(t, c, idGamma, "kit")
	turn(c, idGamma, "three")
	prEventually(t, "the open PR asked again", func() bool { return g.started(widgets1) == 2 })
	time.Sleep(prSettle)
	if got := g.started(widgets2); got != 1 {
		t.Errorf("a merged PR was asked about %d times, want once: merged is final", got)
	}
}

// A person's ask stamps the PR when the daemon accepts it, not when gh gets a slot: with every slot busy it waits,
// and the turn ends of an agent started behind it on the same connection - its opening ones print the PR too - must
// not ask beside it.
func TestATurnEndWaitsOutAPersonsAskStillWaitingForASlot(t *testing.T) {
	fakeClaudeOnPath(t, "prs")
	g := fakeGh(t)
	g.answer(widgets1, ghBody("OPEN", "REVIEW_REQUIRED", "BLOCKED", false, "SUCCESS"), 0)
	busy := make([]rpc.PR, prAsksAtOnce)
	for i := range busy {
		busy[i] = rpc.PR{Repo: "acme/gadgets", Num: i + 1}
		g.answer(busy[i], ghOpen(), 2000)
	}
	printing(t, widgets1)
	d := startDaemon(t)
	c := attach(t, d.socket)
	attach(t, d.socket).send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "busy", PRAsk: busy})
	prEventually(t, "every slot taken", func() bool {
		for _, pr := range busy {
			if g.started(pr) != 1 {
				return false
			}
		}
		return true
	})

	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r1", PRAsk: []rpc.PR{widgets1}}) // waits for a slot
	prAgent(t, c, idAlpha, "alex")                                                         // dispatched after it
	turn(c, idAlpha, "go")
	awaitPRs(c, "r1")
	time.Sleep(prSettle)

	if got := g.started(widgets1); got != 1 {
		t.Errorf("gh ran %d times: a turn end re-asked a PR a person had just asked about", got)
	}
}

// An ask the menu's closing cut off before gh got a slot leaves no stamp: the turn end that then prints the PR asks.
func TestATurnEndAsksAPRWhoseAskWasCancelledBeforeGhRan(t *testing.T) {
	fakeClaudeOnPath(t, "prs")
	g := fakeGh(t)
	g.answer(widgets1, ghBody("OPEN", "CHANGES_REQUESTED", "BLOCKED", false, "SUCCESS"), 0)
	busy := make([]rpc.PR, prAsksAtOnce)
	for i := range busy {
		busy[i] = rpc.PR{Repo: "acme/gadgets", Num: i + 1}
		g.answer(busy[i], ghOpen(), 1500)
	}
	printing(t, widgets1)
	d := startDaemon(t)
	c := attach(t, d.socket)
	attach(t, d.socket).send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "busy", PRAsk: busy})
	prEventually(t, "every slot taken", func() bool {
		for _, pr := range busy {
			if g.started(pr) != 1 {
				return false
			}
		}
		return true
	})
	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r1", PRAsk: []rpc.PR{widgets1}}) // waits for a slot
	c.send(rpc.Frame{Kind: rpc.FramePRStatusStop, RequestID: "r1"})                        // the menu closed
	prAgent(t, c, idAlpha, "alex")                                                          // its turns print widgets1

	prEventually(t, "the verdict a turn end's ask brings", func() bool {
		return verdictsOf(c, idAlpha)[widgets1.Key()] == rpc.PRVerdictChanges
	})
	if got := g.started(widgets1); got != 1 {
		t.Errorf("gh ran %d times for widgets1, want the one turn end's", got)
	}
}

func TestATurnEndAsksNothingWithGhMissingOrSignedOut(t *testing.T) {
	fakeClaudeOnPath(t, "prs")
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 0)
	g.answer(widgets2, ghOpen(), 0)
	g.answer(widgets3, ghOpen(), 0)
	printing(t, widgets1)
	d := startDaemon(t)
	c := attach(t, d.socket)
	prAgent(t, c, idAlpha, "alex")

	// Signed out: a person's ask finds out, and a turn end then asks nothing until a person asks again.
	g.signedOut()
	askPRs(c, "r1", widgets1)
	before := g.started(widgets1)
	printing(t, widgets2)
	turn(c, idAlpha, "go")
	time.Sleep(prSettle)
	if got := g.asked(widgets2); got != 0 {
		t.Errorf("a turn end asked a signed-out gh about a new PR (%d runs; the signed-out ask itself ran %d)", got, before)
	}

	// Missing: nothing to run, nothing said, nothing broken.
	t.Setenv("PATH", t.TempDir())
	printing(t, widgets3)
	turn(c, idAlpha, "again")
	time.Sleep(prSettle)
	if got := g.asked(widgets3); got != 0 {
		t.Errorf("gh ran %d times with it off the PATH", got)
	}
}

// At the cap a session still notes what a turn newly printed: its list shifts in place as it is trimmed.
func TestATurnAtTheCapStillAsksAboutThePRItNewlyPrints(t *testing.T) {
	a := agentRunningIn(repoWithOrigin(t, "git@github.com:acme/widgets.git"))
	named := func(n int) core.Event {
		return core.Event{Kind: core.KindToolResult, Text: rpc.PR{Repo: "acme/widgets", Num: n}.URL()}
	}
	for i := 1; i <= maxPRs+14; i++ {
		a.observe(named(i))
	}
	if got := a.takeFreshOwnPRs(1000); len(got) != maxPRs {
		t.Fatalf("a long turn left %d fresh PRs, want the newest %d", len(got), maxPRs)
	}

	a.observe(named(900))

	if got := a.takeFreshOwnPRs(8); len(got) != 1 || got[0].Num != 900 {
		t.Errorf("a session at its cap printed #900 and has fresh %v: a turn end would ask about nothing", got)
	}
	if got := a.takeFreshOwnPRs(8); len(got) != 0 {
		t.Errorf("taking the fresh PRs left %v", got)
	}
}

// Every window draws the daemon's word, a late one included.
func TestAWindowThatAttachesLaterSeesTheVerdictsAndOneThatWatchedIsToldWhenTheyMove(t *testing.T) {
	fakeClaudeOnPath(t, "prs")
	g := fakeGh(t)
	g.answer(widgets1, ghBody("OPEN", "APPROVED", "CLEAN", false, "SUCCESS"), 0)
	printing(t, widgets1)
	d := startDaemon(t)
	watcher := attach(t, d.socket)
	prAgent(t, watcher, idAlpha, "alex")

	turn(watcher, idAlpha, "go")
	prEventually(t, "the verdict", func() bool { return verdictsOf(watcher, idAlpha)[widgets1.Key()] == rpc.PRVerdictApproved })

	late := attach(t, d.socket)
	if got := verdictsOf(late, idAlpha)[widgets1.Key()]; got != rpc.PRVerdictApproved {
		t.Errorf("a window that attached after the answer sees %q, want approved", got)
	}

	// GitHub's answer moves (a reviewer asks for changes); the next ask pushes a report to the window that watched.
	g.answer(widgets1, ghBody("OPEN", "CHANGES_REQUESTED", "BLOCKED", false, "SUCCESS"), 0)
	askPRs(late, "r2", widgets1)
	watcher.await("a report saying changes", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			for _, pr := range s.PRs {
				if s.ID == idAlpha && pr.Verdict == rpc.PRVerdictChanges {
					return true
				}
			}
		}
		return false
	})
}

// The daemon going down takes every gh it has running with it.
func TestShuttingTheDaemonDownKillsTheGhItAsked(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 20_000)
	g.write(widgets1, "child", "")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.send(rpc.Frame{Kind: rpc.FramePRStatus, RequestID: "r1", PRAsk: []rpc.PR{widgets1}})
	pid, child := waitPID(t, g, widgets1, "pid"), waitPID(t, g, widgets1, "childpid")
	stoppedWithin(t, d, "an ask's gh")

	waitGone(t, pid, "gh")
	waitGone(t, child, "gh's child")
}

// stoppedWithin stops the daemon and fails if that took as long as shutdown waits for what it started: a gh left
// running makes the stop wait out its deadline, and then the process is gone for the wrong reason.
func stoppedWithin(t *testing.T, d *testDaemon, what string) {
	t.Helper()
	began := time.Now()
	d.stop(t)
	if took := time.Since(began); took >= shutdownWait {
		t.Errorf("stopping the daemon took %v with %s running: it waited for it instead of ending it", took, what)
	}
}

// A turn end's ask belongs to no window, so nothing but the daemon's own shutdown can end it.
func TestShuttingTheDaemonDownKillsATurnEndsGh(t *testing.T) {
	fakeClaudeOnPath(t, "prs")
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 20_000)
	g.write(widgets1, "child", "")
	printing(t, widgets1)
	d := startDaemon(t)
	c := attach(t, d.socket)
	prAgent(t, c, idAlpha, "alex")

	turn(c, idAlpha, "go")
	pid, child := waitPID(t, g, widgets1, "pid"), waitPID(t, g, widgets1, "childpid")
	stoppedWithin(t, d, "a turn end's gh")

	waitGone(t, pid, "the turn end's gh")
	waitGone(t, child, "its child")
}

// An open pull request answered once is in the book, and a later ask that finds gh signed out or off the PATH says
// what the book holds of it, marked stale, rather than nothing (BUG-111). One never answered gets nothing.
func TestAnAskWithGhUnavailableReplaysWhatTheBookHoldsOfAnOpenPR(t *testing.T) {
	for name, unavailable := range map[string]struct {
		problem string
		make    func(*testing.T, *ghDir)
	}{
		"signed out":   {rpc.PRProblemAuth, func(_ *testing.T, g *ghDir) { g.signedOut() }},
		"off the PATH": {rpc.PRProblemMissing, func(t *testing.T, _ *ghDir) { t.Setenv("PATH", t.TempDir()) }},
	} {
		t.Run(name, func(t *testing.T) {
			g := fakeGh(t)
			g.answer(widgets1, ghBody("OPEN", "CHANGES_REQUESTED", "BLOCKED", false, "FAILURE"), 0)
			d := startDaemon(t)
			c := attach(t, d.socket)
			if answers, _ := askPRs(c, "r1", widgets1); len(answers) != 1 || answers[0].Stale {
				t.Fatalf("setup: the first ask answered %+v", answers)
			}

			unavailable.make(t, g)
			answers, last := askPRs(c, "r2", widgets1, widgets2)

			if last.Problem != unavailable.problem {
				t.Fatalf("the second ask ended %+v, want %s", last, unavailable.problem)
			}
			if len(answers) != 1 || answers[0].Key() != widgets1.Key() || !answers[0].Stale ||
				answers[0].State != rpc.PROpen || answers[0].Review != rpc.PRReviewChanges || answers[0].Checks.Failed != 1 {
				t.Errorf("the second ask answered %+v, want #1's last answer marked stale and nothing for #2", answers)
			}
		})
	}
}

// A merged pull request needs no gh: it is replayed as itself, once and not stale, whether gh is signed out or off
// the PATH, and the open one beside it is the stale replay.
func TestAFinalAnswerIsReplayedAsItselfWhateverIsWrongWithGh(t *testing.T) {
	for name, unavailable := range map[string]func(*testing.T, *ghDir){
		"signed out":   func(_ *testing.T, g *ghDir) { g.signedOut() },
		"off the PATH": func(t *testing.T, _ *ghDir) { t.Setenv("PATH", t.TempDir()) },
	} {
		t.Run(name, func(t *testing.T) {
			g := fakeGh(t)
			g.answer(widgets1, ghBody("MERGED", "APPROVED", "UNKNOWN", false, "SUCCESS"), 0)
			g.answer(widgets2, ghOpen(), 0)
			d := startDaemon(t)
			c := attach(t, d.socket)
			askPRs(c, "r1", widgets1, widgets2)

			unavailable(t, g)
			answers, _ := askPRs(c, "r2", widgets1, widgets2)

			got := map[string][]bool{}
			for _, a := range answers {
				got[a.Key()] = append(got[a.Key()], a.Stale)
			}
			if len(answers) != 2 || len(got[widgets1.Key()]) != 1 || got[widgets1.Key()][0] || len(got[widgets2.Key()]) != 1 || !got[widgets2.Key()][0] {
				t.Errorf("answers %+v: want #1 once as itself (not stale) and #2 once, stale", answers)
			}
		})
	}
}

// An ask that answers one PR fresh and meets gh's sign-in failure on another says the first once, fresh: the replay is
// for what got no answer, and a row GitHub just answered must not be overwritten by its stale copy.
func TestAFreshAnswerBesideASignInFailureIsNotReplayedStale(t *testing.T) {
	g := fakeGh(t)
	g.answer(widgets1, ghOpen(), 0)
	g.answer(widgets2, ghOpen(), 0)
	d := startDaemon(t)
	c := attach(t, d.socket)
	askPRs(c, "r1", widgets1, widgets2)

	g.fail(widgets2, 4, "To get started with GitHub CLI, please run:  gh auth login")
	g.write(widgets2, "delay", "300") // after #1 has answered
	answers, last := askPRs(c, "r2", widgets1, widgets2)

	got := map[string][]bool{}
	for _, a := range answers {
		got[a.Key()] = append(got[a.Key()], a.Stale)
	}
	if last.Problem != rpc.PRProblemAuth || len(got[widgets1.Key()]) != 1 || got[widgets1.Key()][0] ||
		len(got[widgets2.Key()]) != 1 || !got[widgets2.Key()][0] {
		t.Errorf("ended %+v with answers %+v: want #1 once, fresh, and #2 once, stale", last, answers)
	}
}
