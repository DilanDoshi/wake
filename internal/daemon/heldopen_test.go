package daemon

import (
	"sync/atomic"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// A stopped agent a shell holds open is ended only if it still is once the
// listing before the end has run (BUG-82): the listing can take a while, and in
// it claude may open a turn of its own, as it does when a background task
// finishes, or the shell may end. Ending it then would kill a turn in flight; the
// turn's own end looks again.
func TestAHeldOpenAgentIsEndedOnlyIfItStillIsAfterTheListing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		during func(a *agent) // what happens while the listing is out, under the agent's lock
		ended  bool
	}{
		{"nothing changes", func(*agent) {}, true},
		{"a turn opens", func(a *agent) { a.turnOpen = true }, false},
		{"the shell ends", func(a *agent) { clear(a.runningTasks) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ended, listed atomic.Bool
			a := &agent{
				id:           "held-open",
				sess:         &core.Session{},
				cancel:       func() { ended.Store(true) },
				stopped:      true,
				runningTasks: map[string]core.Event{"s1": {Task: &core.TaskUpdate{ID: "s1", Kind: core.TaskShell}}},
			}
			hold := func() func() {
				return func() {
					if listed.Swap(true) {
						return
					}
					a.mu.Lock()
					tc.during(a)
					a.mu.Unlock()
				}
			}
			listingHold.Store(&hold)
			t.Cleanup(func() { listingHold.Store(nil) })

			a.endIfHeldOpen()

			if !listed.Load() {
				t.Fatal("the agent was ended without a listing first, so the change in it was never made")
			}
			if ended.Load() != tc.ended {
				t.Errorf("ended = %v, want %v", ended.Load(), tc.ended)
			}
		})
	}
}
