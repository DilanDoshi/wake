//go:build unix

package main

// ⌃Q's exit line says what this park parks and what it found parked already, on
// the real binary: a window reading `○ 2 idle · ▪ 1 parked` is "Parking 2 agents
// (1 already parked)", not "Parking 3 agents". internal/ui and attach_test.go hold
// the wording; this is the line a person is left looking at.

import "testing"

func TestCtrlQsLineSplitsWhatItParksFromWhatWasAlreadyParked(t *testing.T) {
	s := roomOf(t, "maya", "omar")
	s.send("/park @omar\r")
	s.await("@omar is parked")
	s.await("▪ 1 parked")
	s.settle()

	s.send("\x11") // ⌃Q (arm)
	s.await("park all & quit")
	s.send("\x11") // ⌃Q (confirm)
	s.await("Parking 2 agents (1 already parked)")
	s.settle()
	t.Logf("SCREENSHOT the line ⌃Q leaves on the terminal:\n%s", s.dump())
}
