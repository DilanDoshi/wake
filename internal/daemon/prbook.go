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

// touch stamps a PR as asked about now, without an answer. A person's ask does this, so a background one
// waits its interval out behind it.
func (b *prBook) touch(pr rpc.PR, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil {
		b.m = map[string]prEntry{}
	}
	e := b.m[pr.Key()]
	e.at = now
	b.m[pr.Key()] = e
	b.evictLocked()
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

// evictLocked drops the oldest entries past prBookMax. One pass finds each, and the book is a few hundred at most.
func (b *prBook) evictLocked() {
	for len(b.m) > prBookMax {
		var oldest string
		var at time.Time
		for k, e := range b.m {
			if oldest == "" || e.at.Before(at) {
				oldest, at = k, e.at
			}
		}
		delete(b.m, oldest)
	}
}
