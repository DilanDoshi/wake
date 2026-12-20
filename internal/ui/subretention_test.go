package ui

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// A log held over budget by what it may not drop is not walked on every frame:
// the walk costs the log's size and runs on the goroutine every frame passes.
func TestALogPinnedOverBudgetIsWalkedOncePerChunk(t *testing.T) {
	walks := 0
	pinned := func(string) bool { walks++; return true }
	var l subLog
	for _, dispatch := range []string{"a", "b"} {
		for i := range subRetentionEvents {
			l, _ = l.with(dispatch, pinned, spoke(dispatch, fmt.Sprint(i)))
		}
	}
	if l.total != 2*subRetentionEvents {
		t.Fatalf("the log holds %d frames, want %d: the test asserts nothing", l.total, 2*subRetentionEvents)
	}
	if limit := 2 * subRetentionEvents / chunkSize; walks > limit {
		t.Errorf("a log pinned over its budget was walked %d times for %d frames, want at most %d", walks, l.total, limit)
	}
}

// Whatever is done to a log, its tally is its frames' sum, every dispatch it
// holds is in its order exactly once, and its order names nothing it lost.
func TestALogsTallyAndOrderFollowItsFrames(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	keepEvery4th := func(id string) bool { return id[len(id)-1]%4 == 0 }
	var l subLog
	check := func(step int, op string) {
		t.Helper()
		sum, seen := 0, map[string]bool{}
		for id, c := range l.frames {
			sum += c.count()
			if c.count() == 0 {
				t.Fatalf("step %d (%s): dispatch %q is held with no frames", step, op, id)
			}
		}
		for _, id := range l.order {
			if seen[id] {
				t.Fatalf("step %d (%s): dispatch %q is in the order twice", step, op, id)
			}
			seen[id] = true
			if _, ok := l.frames[id]; !ok {
				t.Fatalf("step %d (%s): the order names %q, which the log lost", step, op, id)
			}
		}
		if len(seen) != len(l.frames) || sum != l.total {
			t.Fatalf("step %d (%s): %d dispatches in the order for %d held, tally %d for %d frames", step, op, len(seen), len(l.frames), l.total, sum)
		}
	}
	for step := range 800 {
		id := fmt.Sprintf("d%d", rng.Intn(30))
		switch op := rng.Intn(40); {
		case op == 0:
			l = l.only(func(id string) bool { return id[len(id)-1]%2 == 0 })
			check(step, "only")
		case op < 4:
			evs := make([]core.Event, 1+rng.Intn(400))
			l, _ = l.set(id, chunked[core.Event]{}.append(evs...), keepEvery4th)
			check(step, "set")
		default:
			evs := make([]core.Event, 1+rng.Intn(150))
			l, _ = l.with(id, keepEvery4th, evs...)
			check(step, "with")
		}
	}
}
