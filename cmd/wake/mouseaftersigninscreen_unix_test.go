//go:build unix

package main

import (
	"testing"
	"time"

	"github.com/hinshun/vt10x"
)

// mode is the terminal's mode, read under the lock the parser writes it under.
func (s *screen) mode() vt10x.ModeFlag {
	s.term.Lock()
	defer s.term.Unlock()
	return s.term.Mode()
}

// mouseOn reports whether the terminal, as the real binary has left it, is asked
// for button-and-motion reports in SGR form: what a window needs to take a click.
func (s *screen) mouseOn() bool {
	m := s.mode()
	return m&vt10x.ModeMouseMotion != 0 && m&vt10x.ModeMouseSgr != 0
}

// awaitMouseOn waits for the window to ask the terminal for mouse reports, or fails.
func (s *screen) awaitMouseOn(what string) {
	s.t.Helper()
	deadline := time.Now().Add(testTimeout)
	for !s.mouseOn() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !s.mouseOn() {
		s.t.Fatalf("the window takes no clicks %s: mouse mode %#x\n%s", what, uint32(s.mode()), s.dump())
	}
}

// /mcp's Authenticate hands the terminal to `claude mcp login`: Bubble Tea
// switches the mouse reporting off for the child, and nothing used to switch it
// back on, so the window took no click or wheel notch afterwards (the pointer
// turned to an I-beam) until it was reopened (BUG-86).
func TestTheWindowTakesClicksAgainAfterTheSignIn(t *testing.T) {
	s := openHiggsfield(t)
	if !s.mouseOn() {
		t.Fatalf("the window asked for no mouse reports before the sign-in:\n%s", s.dump())
	}
	s.send("\r")
	s.await("Paste the redirect URL here")
	s.send("hello\r")
	s.await("Signed in and connected to higgsfield.")
	s.awaitMouseOn("after the sign-in")
}

// The same when the sign-in is cancelled at its prompt: the terminal comes back
// either way.
func TestTheWindowTakesClicksAgainAfterACancelledSignIn(t *testing.T) {
	s := openHiggsfield(t)
	s.send("\r")
	s.await("Paste the redirect URL here")
	s.send("\x03\x03")
	s.await("did not finish")
	s.awaitMouseOn("after a sign-in that did not finish")
}
