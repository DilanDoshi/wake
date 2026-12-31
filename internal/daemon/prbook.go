package daemon

// What GitHub last said of each pull request the fleet has named, in memory and never written (Wake keeps almost
// no state). A merged or closed answer is final and is never asked about again; the report joins each PR's verdict
// from here, so every window, a late one too, draws the word the daemon holds.

import (
	"slices"
	"sync"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// prBookMax bounds the book: a session keeps its newest fifty pull requests (maxPRs), the fleet is at most fifty
// sessions, and past this the oldest answers go.
const prBookMax = 500

type prEntry struct {
	ans rpc.PRAnswer
	at  time.Time // when it was last asked about or answered, the throttle's and the eviction's clock
}

// prBook is safe for concurrent use. Its lock is a leaf: nothing is called with it held.
type prBook struct {
	mu      sync.Mutex
	m       map[string]prEntry
	problem string // gh_auth: set by an ask that met a signed-out gh, cleared by the next answer
}

// store keeps an answer and reports whether the PR's verdict is not what it was.
func (b *prBook) store(pr rpc.PR, ans rpc.PRAnswer, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := pr.Key()
	if b.m == nil {
		b.m = map[string]prEntry{}
	}
	moved := b.m[k].ans.Verdict() != ans.Verdict()
	b.m[k] = prEntry{ans: ans, at: now}
	b.problem = ""
	b.evictLocked()
	return moved
}

// touch stamps a PR as asked about now, without an answer, so a background ask waits its interval out behind a
// person's. It returns what takes the stamp back: an ask that ends before gh ran for the PR calls it, so a PR nobody
// asked about is not held off. A final answer is never stamped (nothing will ask it again), and a stamp another ask
// has since replaced is left alone.
func (b *prBook) touch(pr rpc.PR, now time.Time) (release func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil {
		b.m = map[string]prEntry{}
	}
	k := pr.Key()
	prev, had := b.m[k]
	if had && prev.ans.Final() {
		return func() {}
	}
	stamped := prev
	stamped.at = now
	b.m[k] = stamped
	b.evictLocked()
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if cur, ok := b.m[k]; ok && cur.at.Equal(now) {
			if had {
				cur.at = prev.at
				b.m[k] = cur
			} else {
				delete(b.m, k)
			}
		}
	}
}

// claim is whether a background ask may start for pr now: not final, and not asked within every. It stamps the
// ask when it says yes, so two turn ends in one instant start one process, not two.
func (b *prBook) claim(pr rpc.PR, now time.Time, every time.Duration) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.m[pr.Key()]
	if ok && (e.ans.Final() || now.Sub(e.at) < every) {
		return false
	}
	if b.m == nil {
		b.m = map[string]prEntry{}
	}
	e.at = now
	b.m[pr.Key()] = e
	b.evictLocked()
	return true
}

// final is the stored answer when the pull request can no longer change.
func (b *prBook) final(pr rpc.PR) (rpc.PRAnswer, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.m[pr.Key()]
	if !ok || !e.ans.Final() {
		return rpc.PRAnswer{}, false
	}
	return e.ans, true
}

// last is the answer the book holds of a pull request, final or not: a stamp that never had one is no answer.
func (b *prBook) last(pr rpc.PR) (rpc.PRAnswer, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.m[pr.Key()]
	return e.ans, ok && e.ans.State != ""
}

// joined is prs with each Verdict taken from its stored answer: a copy, since a report's slices are shared (the
// remembered endings are served to every window that asks).
func (b *prBook) joined(prs []rpc.PR) []rpc.PR {
	if len(prs) == 0 {
		return prs
	}
	out := slices.Clone(prs)
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range out {
		out[i].Verdict = b.m[out[i].Key()].ans.Verdict()
	}
	return out
}

func (b *prBook) setProblem(p string) {
	b.mu.Lock()
	b.problem = p
	b.mu.Unlock()
}

// blocked is whether gh last failed in a way another ask would only repeat.
func (b *prBook) blocked() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.problem != ""
}

func (b *prBook) size() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.m)
}

// evictLocked drops entries past prBookMax: the oldest stamp with no answer first, so a burst of asks cannot push a
// kept answer out, and only then the oldest answer. One pass finds each, and the book is a few hundred at most.
func (b *prBook) evictLocked() {
	for len(b.m) > prBookMax {
		var oldest string
		var at time.Time
		var answered bool
		for k, e := range b.m {
			has := e.ans.State != ""
			if oldest == "" || (answered && !has) || (answered == has && e.at.Before(at)) {
				oldest, at, answered = k, e.at, has
			}
		}
		delete(b.m, oldest)
	}
}
