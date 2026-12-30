package termsetup

import "testing"

func TestAPasteCheckAsksForCmdVFirstThenCtrlV(t *testing.T) {
	var p PasteProbe
	if k, ok := p.Asking(); !ok || k != PasteCmdV {
		t.Fatalf("a new check asks for (%v, %v), want ⌘V first", k, ok)
	}
	p = p.Next()
	if k, ok := p.Asking(); !ok || k != PasteCtrlV {
		t.Fatalf("after ⌘V the check asks for (%v, %v), want ⌃V", k, ok)
	}
	p = p.Next()
	if _, ok := p.Asking(); ok || !p.Done() {
		t.Fatalf("after both the check still asks for something: %+v", p)
	}
}

// What arrives for a step is everything that arrives until the person moves on, so a
// terminal that sends a path paste and the ⌃V byte for one ⌘V shows both.
func TestEverythingThatArrivesForAStepIsKept(t *testing.T) {
	p := PasteProbe{}.Pasted("/tmp/shot.png", true).CtrlV()
	got := p.Seen(PasteCmdV)
	if !got.Has(SawImagePath) || !got.Has(SawCtrlV) || got.Has(SawText) || got.Has(SawEmpty) {
		t.Errorf("⌘V saw %b, want exactly an image path and ⌃V", got)
	}
	if p.Seen(PasteCtrlV) != 0 {
		t.Errorf("⌃V saw %b before it was asked for", p.Seen(PasteCtrlV))
	}
}

func TestEachKindOfPasteIsTold(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    PasteProbe
		want PasteSeen
	}{
		{"an image's path", PasteProbe{}.Pasted("/tmp/a b.png", true), SawImagePath},
		{"other text", PasteProbe{}.Pasted("hello", false), SawText},
		{"an empty paste", PasteProbe{}.Pasted("", false), SawEmpty},
		{"an empty paste is empty even if it is called a path", PasteProbe{}.Pasted("", true), SawEmpty},
		{"the ⌃V byte", PasteProbe{}.CtrlV(), SawCtrlV},
	} {
		if got := tc.p.Seen(PasteCmdV); got != tc.want {
			t.Errorf("%s: saw %b, want %b", tc.name, got, tc.want)
		}
	}
}

func TestEachStepKeepsItsOwnArrivals(t *testing.T) {
	p := PasteProbe{}.Pasted("/tmp/a.png", true).Next().CtrlV()
	if got := p.Seen(PasteCmdV); got != SawImagePath {
		t.Errorf("⌘V saw %b, want its path alone", got)
	}
	if got := p.Seen(PasteCtrlV); got != SawCtrlV {
		t.Errorf("⌃V saw %b, want its byte alone", got)
	}
}

func TestNothingIsKeptOnceTheCheckIsDone(t *testing.T) {
	p := PasteProbe{}.Next().Next()
	after := p.Pasted("late", false).CtrlV().Next()
	if after != p {
		t.Errorf("a finished check changed: %+v, was %+v", after, p)
	}
}

// A person who gives up on a step (nothing arrived) just moves on.
func TestMovingOnWithNothingLeavesTheStepEmpty(t *testing.T) {
	p := PasteProbe{}.Next()
	if got := p.Seen(PasteCmdV); got != 0 {
		t.Errorf("a skipped step saw %b", got)
	}
}

// Typed characters are what an unbracketed paste is: a terminal that does not bracket
// (GNU screen strips the mode) sends the path as keys, which Wake types into the draft.
func TestTypedCharactersAreTheirOwnKind(t *testing.T) {
	if got := (PasteProbe{}).Typed().Seen(PasteCmdV); got != SawTyped {
		t.Errorf("typed characters saw %b, want %b", got, SawTyped)
	}
}

// The person has been through a step when something arrived for it or they moved on
// from it; a step not reached sent nothing because it was never asked.
func TestAStepIsAnsweredOnlyOnceSomethingArrivedOrThePersonMovedOn(t *testing.T) {
	var p PasteProbe
	if p.Answered(PasteCmdV) || p.Answered(PasteCtrlV) {
		t.Fatal("a new check has answered steps")
	}
	p = p.CtrlV()
	if !p.Answered(PasteCmdV) || p.Answered(PasteCtrlV) {
		t.Errorf("after something arrived for ⌘V: ⌘V answered %v, ⌃V answered %v", p.Answered(PasteCmdV), p.Answered(PasteCtrlV))
	}
	p = PasteProbe{}.Next()
	if !p.Answered(PasteCmdV) || p.Answered(PasteCtrlV) {
		t.Errorf("after moving on from ⌘V: ⌘V answered %v, ⌃V answered %v", p.Answered(PasteCmdV), p.Answered(PasteCtrlV))
	}
}

// Every paste the check asks for has a place to keep what arrived.
func TestEveryPasteInTheOrderHasASlot(t *testing.T) {
	var p PasteProbe
	if len(p.seen) != len(PasteOrder) {
		t.Errorf("%d slots for %d pastes", len(p.seen), len(PasteOrder))
	}
}
