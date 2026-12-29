package ui

import "testing"

// held is how many results the table holds, one in both generations counted twice.
func (t *memoTable[K, V]) held() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.cur) + len(t.old)
}

// stats is how many lookups found a result and how many did not.
func (t *memoTable[K, V]) stats() (hits, misses int64) { return t.hits.Load(), t.misses.Load() }

func TestAMemoTableGivesBackWhatWasPut(t *testing.T) {
	tab := newMemoTable[string, int](4)
	tab.put("a", 1)
	if got, ok := tab.get("a"); !ok || got != 1 {
		t.Fatalf("get(a) = %d, %v, want 1, true", got, ok)
	}
	if _, ok := tab.get("b"); ok {
		t.Fatal("get(b) found a key nobody put")
	}
}

func TestAMemoTableCountsWhatItAnsweredAndWhatItDidNot(t *testing.T) {
	tab := newMemoTable[string, int](4)
	tab.put("a", 1)
	tab.get("a")
	tab.get("a")
	tab.get("b")
	if hits, misses := tab.stats(); hits != 2 || misses != 1 {
		t.Fatalf("stats = %d hits, %d misses, want 2 and 1", hits, misses)
	}
}

// The bound is the point of a table nothing empties but its own size: two generations
// of limit entries, however many distinct keys come through.
func TestAMemoTableNeverHoldsMoreThanTwoGenerations(t *testing.T) {
	const limit = 4
	tab := newMemoTable[int, int](limit)
	for i := range 100 * limit {
		tab.put(i, i)
		if held := tab.held(); held > 2*limit {
			t.Fatalf("after %d puts the table holds %d entries, want at most %d", i+1, held, 2*limit)
		}
	}
}

// What a frame asks for again and again must outlive the rotations the new keys cause,
// or an idle row would be redrawn every few frames, and what nobody asks for must go.
func TestAMemoTableKeepsWhatIsAskedForAndLetsGoOfWhatIsNot(t *testing.T) {
	const limit = 4
	tab := newMemoTable[int, int](limit)
	tab.put(-1, -1) // asked for below
	tab.put(-2, -2) // never asked for again
	for i := range 50 * limit {
		tab.put(i, i)
		if _, ok := tab.get(-1); !ok {
			t.Fatalf("the key asked for at every step was let go after %d puts", i+1)
		}
	}
	if _, ok := tab.get(-2); ok {
		t.Fatal("a key nobody asked for survived fifty generations")
	}
}

// A result written again under a key the full generation holds is a rewrite, not a new key:
// nothing is let go for it.
func TestAMemoTableDoesNotRotateToRewriteAKeyItHolds(t *testing.T) {
	tab := newMemoTable[string, int](2)
	tab.put("a", 1)
	tab.put("b", 2)
	tab.put("a", 3)
	if held := tab.held(); held != 2 {
		t.Fatalf("the table holds %d entries after a rewrite, want 2", held)
	}
	if got, _ := tab.get("a"); got != 3 {
		t.Fatalf("get(a) = %d, want the rewrite, 3", got)
	}
}
