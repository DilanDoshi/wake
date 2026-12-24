package daemon

import (
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func prOf(repo string, n int) rpc.PR { return rpc.PR{Repo: repo, Num: n} }

func open(review string) rpc.PRAnswer {
	return rpc.PRAnswer{State: rpc.PROpen, Review: review}
}

var t0 = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

func TestTheBookJoinsEachAnswersVerdictOntoThePRsOfAReport(t *testing.T) {
	var b prBook
	b.store(prOf("acme/widgets", 1), open(rpc.PRReviewApproved), t0)
	b.store(prOf("acme/widgets", 2), rpc.PRAnswer{State: rpc.PRMerged}, t0)
	b.touch(prOf("acme/widgets", 3), t0) // asked, no answer yet

	in := []rpc.PR{prOf("Acme/Widgets", 1), prOf("acme/widgets", 2), prOf("acme/widgets", 3), prOf("acme/widgets", 4)}
	prs := b.joined(in)
	if in[0].Verdict != "" {
		t.Error("joined wrote into the slice it was given")
	}
	for i, want := range []string{rpc.PRVerdictApproved, rpc.PRVerdictMerged, "", ""} {
		if prs[i].Verdict != want {
			t.Errorf("PR %d verdict %q, want %q", i+1, prs[i].Verdict, want)
		}
	}
}

func TestStoringReportsWhetherTheVerdictMoved(t *testing.T) {
	var b prBook
	pr := prOf("acme/widgets", 1)
	if !b.store(pr, open(rpc.PRReviewRequired), t0) {
		t.Error("a first answer did not move the verdict from none")
	}
	if b.store(pr, open(""), t0.Add(time.Minute)) {
		t.Error("an answer with the same verdict said it moved (review required and none asked both read review)")
	}
	if !b.store(pr, open(rpc.PRReviewApproved), t0.Add(2*time.Minute)) {
		t.Error("approval did not move the verdict")
	}
}

// Merged and closed are final: asked about never again, and never stale.
func TestAFinalAnswerIsNeverDueAgain(t *testing.T) {
	var b prBook
	merged, openPR := prOf("acme/widgets", 1), prOf("acme/widgets", 2)
	b.store(merged, rpc.PRAnswer{State: rpc.PRMerged}, t0)
	b.store(openPR, open(rpc.PRReviewRequired), t0)

	later := t0.Add(24 * time.Hour)
	if b.claim(merged, later, time.Minute) {
		t.Error("a merged PR is due after a day")
	}
	if ans, ok := b.final(merged); !ok || ans.State != rpc.PRMerged {
		t.Errorf("final = %+v, %v", ans, ok)
	}
	if _, ok := b.final(openPR); ok {
		t.Error("an open PR is final")
	}
	if !b.claim(openPR, later, time.Minute) {
		t.Error("an open PR is not due after a day")
	}
}

// At most once per PR per interval, and the claim is the stamp, so two turn ends cannot both start one.
func TestAPRIsClaimedAtMostOncePerInterval(t *testing.T) {
	var b prBook
	pr := prOf("acme/widgets", 1)
	if !b.claim(pr, t0, 5*time.Minute) {
		t.Fatal("a PR never asked is not due")
	}
	for _, after := range []time.Duration{0, time.Second, 4*time.Minute + 59*time.Second} {
		if b.claim(pr, t0.Add(after), 5*time.Minute) {
			t.Errorf("claimed again %v after the last ask", after)
		}
	}
	if !b.claim(pr, t0.Add(5*time.Minute), 5*time.Minute) {
		t.Error("not due once the interval had passed")
	}
}

// A person's own ask (/prs, r) is not held to the interval; it only stamps.
func TestAnExplicitAskStampsSoABackgroundOneWaits(t *testing.T) {
	var b prBook
	pr := prOf("acme/widgets", 1)
	b.touch(pr, t0)
	if b.claim(pr, t0.Add(time.Minute), 5*time.Minute) {
		t.Error("a turn end re-asked a PR a person had just asked about")
	}
}

// An ask that ended before gh ran takes its stamp back, so a PR nobody asked about is not held off for the interval.
func TestAReleasedStampLeavesThePRAsItWas(t *testing.T) {
	pr := prOf("acme/widgets", 1)

	var fresh prBook
	fresh.touch(pr, t0)()
	if fresh.size() != 0 || !fresh.claim(pr, t0.Add(time.Second), 5*time.Minute) {
		t.Errorf("a PR never answered is held off after its ask was released: %d entries", fresh.size())
	}

	var answered prBook
	answered.store(pr, open(rpc.PRReviewRequired), t0)
	answered.touch(pr, t0.Add(10*time.Minute))()
	if !answered.claim(pr, t0.Add(10*time.Minute+time.Second), 5*time.Minute) {
		t.Error("a released stamp left an answer ten minutes old looking fresh")
	}
	if prs := answered.joined([]rpc.PR{pr}); prs[0].Verdict == "" {
		t.Error("a released stamp took the answer with it")
	}

	var restamped prBook
	release := restamped.touch(pr, t0)
	restamped.touch(pr, t0.Add(time.Minute)) // another ask took it since
	release()
	if restamped.claim(pr, t0.Add(2*time.Minute), 5*time.Minute) {
		t.Error("a stale release took back a newer ask's stamp")
	}
}

// A stamp is no answer: a flood of asks for PRs nobody answered must not push a kept answer out of the book.
func TestStampsAreEvictedBeforeAnswersAre(t *testing.T) {
	var b prBook
	merged := prOf("acme/widgets", 1)
	b.store(merged, rpc.PRAnswer{State: rpc.PRMerged}, t0)
	for i := 1; i <= 2*prBookMax; i++ {
		b.touch(prOf("flood/repo", i), t0.Add(time.Duration(i)*time.Second))
	}
	if _, ok := b.final(merged); !ok {
		t.Errorf("a flood of %d stamps evicted a final answer", 2*prBookMax)
	}
	if n := b.size(); n > prBookMax {
		t.Errorf("the book holds %d entries against a bound of %d", n, prBookMax)
	}
}

func TestTheBookIsBounded(t *testing.T) {
	var b prBook
	for i := 1; i <= prBookMax+50; i++ {
		b.store(prOf("acme/widgets", i), open(rpc.PRReviewRequired), t0.Add(time.Duration(i)*time.Second))
	}
	if n := b.size(); n > 500 || prBookMax != 500 { // 500 is the contract: a session keeps 50, a fleet is at most 50 sessions
		t.Errorf("the book holds %d answers against a bound of %d, want it held to 500", n, prBookMax)
	}
	// The oldest went, the newest stayed.
	prs := b.joined([]rpc.PR{prOf("acme/widgets", 1), prOf("acme/widgets", prBookMax+50)})
	if prs[0].Verdict != "" || prs[1].Verdict == "" {
		t.Errorf("verdicts %q and %q: the oldest should have gone and the newest stayed", prs[0].Verdict, prs[1].Verdict)
	}
}

// A signed-out gh holds the background asks until a person asks again, and an answer clears it.
func TestAProblemHoldsBackgroundAsksUntilAnAnswerClearsIt(t *testing.T) {
	var b prBook
	if b.blocked() {
		t.Fatal("a fresh book is blocked")
	}
	b.setProblem(rpc.PRProblemAuth)
	if !b.blocked() {
		t.Error("a signed-out gh does not hold the background asks")
	}
	b.store(prOf("acme/widgets", 1), open(rpc.PRReviewRequired), t0)
	if b.blocked() {
		t.Error("an answer did not clear the problem")
	}
}
