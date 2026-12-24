package ui

import (
	"testing"
	"time"
)

var presenceAt = time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)

func TestAReaderAtTheKeysIsNotAway(t *testing.T) {
	p := presence{}.typed(presenceAt)
	if _, away := p.left(presenceAt.Add(awayAfter-time.Second), awayAfter); away {
		t.Fatal("away a second short of the threshold")
	}
}

func TestThreeMinutesWithNoInputIsAwayFromTheLastInput(t *testing.T) {
	p := presence{}.typed(presenceAt)
	left, away := p.left(presenceAt.Add(awayAfter), awayAfter)
	if !away || !left.Equal(presenceAt) {
		t.Fatalf("left, away = %v, %v; want the last input %v", left, away, presenceAt)
	}
}

func TestABlurredWindowIsAwayFromTheBlurAtOnce(t *testing.T) {
	p := presence{}.typed(presenceAt).blurred(presenceAt.Add(time.Minute))
	left, away := p.left(presenceAt.Add(time.Minute+time.Second), awayAfter)
	if !away || !left.Equal(presenceAt.Add(time.Minute)) {
		t.Fatalf("left, away = %v, %v; want the blur's own time", left, away)
	}
}

func TestAnInputHealsAMissedFocusReport(t *testing.T) {
	p := presence{}.blurred(presenceAt).typed(presenceAt.Add(time.Second))
	if _, away := p.left(presenceAt.Add(2*time.Second), awayAfter); away {
		t.Fatal("still away after a key")
	}
}

// A window that never heard from the reader has no moment to measure from, so it
// is not away: a test's, a board tile's and a window's first frame.
func TestAWindowThatHasHadNoInputYetIsNotAway(t *testing.T) {
	if _, away := (presence{}).left(presenceAt.Add(time.Hour), awayAfter); away {
		t.Fatal("a zero presence is away")
	}
}

// A refocus restarts the idle count: without it a long blur leaves the last input
// hours old and the very next line would read as another absence.
func TestRefocusingRestartsTheIdleCount(t *testing.T) {
	p := presence{}.typed(presenceAt).blurred(presenceAt.Add(time.Minute)).refocused(presenceAt.Add(10 * time.Minute))
	if _, away := p.left(presenceAt.Add(10*time.Minute+time.Second), awayAfter); away {
		t.Fatal("away a second after refocusing")
	}
}

func TestABlurNeedsOnlyTheFirstReport(t *testing.T) {
	p := presence{}.blurred(presenceAt).blurred(presenceAt.Add(time.Minute))
	if !p.blurredAt.Equal(presenceAt) {
		t.Fatalf("a second blur report moved the moment to %v", p.blurredAt)
	}
}

// Getting the window back is not a key: a rule drawn while the reader was out is
// still unseen when they return, so the pointer row stays until they type.
func TestRefocusingIsNoInput(t *testing.T) {
	p := presence{}.typed(presenceAt).blurred(presenceAt.Add(time.Minute)).refocused(presenceAt.Add(2 * time.Minute))
	if !p.lastInput.Equal(presenceAt) {
		t.Fatalf("lastInput = %v after a refocus, want the last key's %v", p.lastInput, presenceAt)
	}
}
