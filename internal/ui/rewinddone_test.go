package ui

// A rewind removes the turn the done line summarised, so the line, the roster's
// ✔ and the strip's `N done` go with it: they were drawn under the conversation
// the rewind cut back to (qa-020, 2.1.347: `✻ … done 2:06 PM` under `one`).

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

func rewindReceipt(rewound bool) core.Event {
	return core.Event{Kind: core.KindRewindReceipt, Rewind: &core.RewindResult{Rewound: rewound, PrefillText: "again", Error: "refused"}}
}

func TestARewindForgetsTheDoneLineOfTheTurnItRemoved(t *testing.T) {
	fresh(t)
	a := turnOf(t, twoAgents(t), fixtureLines(t, "basic-turn.jsonl"))
	wantDone(t, "before the rewind", a, true)

	a = a.observe("s1", rewindReceipt(true))
	if ag, _ := a.fleet.Agent("s1"); !ag.doneAt.IsZero() {
		t.Fatal("the agent still holds the finished turn's time after a rewind removed that turn")
	}
	for i, said := range doneSaid(a) {
		if said {
			t.Errorf("%s still says done after a rewind removed the turn", doneSurfaces[i])
		}
	}
}

// A refused rewind removed nothing, so the turn it did not remove is still done.
func TestARefusedRewindKeepsTheDoneLine(t *testing.T) {
	fresh(t)
	a := turnOf(t, twoAgents(t), fixtureLines(t, "basic-turn.jsonl"))
	a = a.observe("s1", rewindReceipt(false))
	wantDone(t, "after a refused rewind", a, true)
}

// The next turn is done again: only the rewound one was forgotten.
func TestATurnAfterARewindIsDoneAgain(t *testing.T) {
	fresh(t)
	a := turnOf(t, twoAgents(t), fixtureLines(t, "basic-turn.jsonl"))
	a = a.observe("s1", rewindReceipt(true))
	wantDone(t, "a turn after a rewind", turnOf(t, a, fixtureLines(t, "basic-turn.jsonl")), true)
}
