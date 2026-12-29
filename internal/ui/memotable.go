package ui

// A table of results under the inputs that made them, for a draw that is a pure function of its
// key and costs more than hashing it (rowmemo.go, boxmemo.go). **Bounded by two generations**: a
// result goes into the current one, which becomes the old one when it holds `limit`; a result
// asked for again moves up, so what every frame draws stays and the rest goes within two
// generations, with no clock.

import (
	"sync"
	"sync/atomic"
)

// verifyMemo is set by TestMain: every hit is then drawn again and compared, and a stale one
// panics at the draw that read it.
var verifyMemo bool

type memoTable[K comparable, V any] struct {
	mu           sync.Mutex
	cur, old     map[K]V
	limit        int
	hits, misses atomic.Int64
}

func newMemoTable[K comparable, V any](limit int) *memoTable[K, V] {
	return &memoTable[K, V]{cur: make(map[K]V), limit: limit}
}

// get is the result held under k, moved to the current generation.
func (t *memoTable[K, V]) get(k K) (V, bool) {
	t.mu.Lock()
	v, ok := t.cur[k]
	if !ok {
		if v, ok = t.old[k]; ok {
			t.store(k, v)
		}
	}
	t.mu.Unlock()
	if ok {
		t.hits.Add(1)
	} else {
		t.misses.Add(1)
	}
	return v, ok
}

// put holds v under k.
func (t *memoTable[K, V]) put(k K, v V) {
	t.mu.Lock()
	t.store(k, v)
	t.mu.Unlock()
}

// store writes into the current generation, starting a new one when it is full. The
// caller holds mu.
func (t *memoTable[K, V]) store(k K, v V) {
	if _, held := t.cur[k]; !held && len(t.cur) >= t.limit {
		t.old, t.cur = t.cur, make(map[K]V, t.limit)
	}
	t.cur[k] = v
}
