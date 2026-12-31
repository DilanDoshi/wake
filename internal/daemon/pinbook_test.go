package daemon

import (
	"slices"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// A note an agent already holds changes nothing: no new id, no report to push.
func TestAnIdenticalNoteChangesNothing(t *testing.T) {
	var b pinBook
	if !b.add("a", "x") || b.add("a", "x") {
		t.Fatal("the first add must change the book and the identical second must not")
	}
	if got := b.list(); len(got) != 1 || got[0].ID != 1 {
		t.Errorf("the book holds %+v after an identical add, want the one pin", got)
	}
}

// A dismissal naming a pin that is not there takes nothing else down.
func TestAStaleUnpinTakesNothingElseDown(t *testing.T) {
	var b pinBook
	b.add("a", "one")
	b.add("a", "two")
	if b.remove("a", 99, false) {
		t.Error("a pin that is not there was reported removed")
	}
	if got := pinTexts(b.list()); !slices.Equal(got, []string{"one", "two"}) {
		t.Errorf("a stale id left %q", got)
	}
	if b.remove("b", 1, false) {
		t.Error("another agent's pin id removed this agent's pin")
	}
}

// A wake files an agent's pins under the id it came back as, never past the cap,
// whatever was already there.
func TestAMoveNeverLeavesMoreThanTheCap(t *testing.T) {
	var b pinBook
	for _, text := range []string{"t1", "t2", "t3"} {
		b.add("to", text)
	}
	for _, text := range []string{"f1", "f2", "f3"} {
		b.add("from", text)
	}
	b.move("from", "to")
	got := b.list()
	if len(got) != rpc.MaxPinsPerAgent || got[0].Text != "f1" || got[2].Text != "f3" {
		t.Errorf("after a move onto a full agent the book holds %v, want the newest %d", pinTexts(got), rpc.MaxPinsPerAgent)
	}
	for _, p := range got {
		if p.SessionID != "to" {
			t.Errorf("a pin is still filed under %q", p.SessionID)
		}
	}
}
