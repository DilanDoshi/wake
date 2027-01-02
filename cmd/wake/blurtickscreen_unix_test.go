//go:build unix

package main

// A window the terminal reports blurred draws its working line once per spinner
// frame instead of twenty times a second, and draws it fast again the moment focus returns.
//
// The unit tests (internal/ui/beatblur_test.go) read the period the App asks its
// timer for. This reads what the real binary writes to a real pty: the shimmer
// moves the working line on every tick, so the bytes a window draws in a span
// follow its tick rate.

import (
	"testing"
	"time"
)

// tickSpan is how long a window's output is counted: long enough that a slow
// tick or two does not decide the ratio, short enough to keep the test brief.
const tickSpan = 3 * time.Second

// drawnIn is how many bytes the window wrote over d.
func (s *screen) drawnIn(d time.Duration) int64 {
	before := s.raw.total.Load()
	time.Sleep(d)
	return s.raw.total.Load() - before
}

// It guards only that a blurred window draws less than a focused one; the period is
// the unit tests' (beatblur_test.go).
//
// Mutation check: a tick that ignores the window's focus (the blurred period
// left at the focused one) fails the blurred ratio (a step under 0.7 of the focused bytes); a refocus that waits out the
// slow tick fails nothing here (a second is inside the span) and is the unit
// test's.
func TestABlurredWindowsWorkingLineIsDrawnAtTheSpinnersStepAndRecoversOnFocus(t *testing.T) {
	withScriptedAgent(t, scriptInterruptible)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	s.send("go\r")
	s.await(workingMarker)
	s.send("draft")
	s.await("draft")
	accent, _ := s.composerTells("draft")

	focused := s.drawnIn(tickSpan)

	s.send("\x1b[O") // the terminal window lost focus
	s.awaitBorder("draft", accent, false)
	time.Sleep(1500 * time.Millisecond) // the fast tick in flight lands and the next one is at the spinner's step
	blurred := s.drawnIn(tickSpan)

	s.send("\x1b[I") // and got it back
	s.awaitBorder("draft", accent, true)
	refocused := s.drawnIn(tickSpan)

	t.Logf("bytes drawn in %v: focused %d, blurred %d, refocused %d", tickSpan, focused, blurred, refocused)
	if focused == 0 {
		t.Fatalf("control: a focused window with an agent working drew nothing.\n%s", s.dump())
	}
	if blurred == 0 || blurred*10 > focused*7 {
		t.Errorf("a blurred window drew %d bytes against a focused one's %d: its heartbeat did not slow to the spinner's step.\n%s", blurred, focused, s.dump())
	}
	if refocused*2 < focused {
		t.Errorf("a refocused window drew %d bytes against %d before it lost focus: the fast tick did not come back.\n%s", refocused, focused, s.dump())
	}
}
