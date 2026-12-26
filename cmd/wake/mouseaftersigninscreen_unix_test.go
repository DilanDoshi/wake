//go:build unix

package main

import (
	"testing"
	"time"

	"github.com/hinshun/vt10x"
)

// mouseOn reports whether the terminal, as the real binary has left it, is asked
// for button-and-motion reports in SGR form: what a window needs to take a click.
func (s *screen) mouseOn() bool {
	m := s.term.Mode()
	return m&vt10x.ModeMouseMotion != 0 && m&vt10x.ModeMouseSgr != 0
}

// /mcp's Authenticate hands the terminal to `claude mcp login`: Bubble Tea
// switches the mouse reporting off for the child, and nothing used to switch it
// back on, so the window took no click or wheel notch afterwards (the pointer
// turned to an I-beam) until it was reopened.
func TestTheWindowTakesClicksAgainAfterTheSignIn(t *testing.T) {
	s := openHiggsfield(t)
	if !s.mouseOn() {
		t.Fatalf("the window asked for no mouse reports before the sign-in:\n%s", s.dump())
	}
	s.send("\r")
	s.await("Paste the redirect URL here")
	s.send("hello\r")
	s.await("Signed in and connected to higgsfield.")

	deadline := time.Now().Add(testTimeout)
	for !s.mouseOn() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !s.mouseOn() {
		t.Fatalf("the window takes no clicks after the sign-in: mouse mode %#x\n%s", uint32(s.term.Mode()), s.dump())
	}
}
