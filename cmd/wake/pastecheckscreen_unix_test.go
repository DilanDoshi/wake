//go:build unix

package main

import (
	"strings"
	"testing"
)

// The real binary, in a real pty, sent the bytes a terminal sends for a paste: a
// bracketed paste of a path, the ⌃V byte, an empty bracketed paste. The paste check
// is where Wake shows what a terminal sends for ⌘V, so it is held to those bytes here.

func startPasteCheck(t *testing.T) *screen {
	t.Helper()
	// The verb dials nothing, but this shell's WAKE_SOCKET may name a live fleet.
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWake(t, 100, 30, cmdSetupTerminal, "--check-paste")
	s.await("Wake paste check")
	return s
}

func TestThePasteCheckShowsWhatATerminalSendsAndReportsIt(t *testing.T) {
	s := startPasteCheck(t)

	// A terminal that pastes the image's path and sends the ⌃V byte for the same ⌘V.
	s.send(pasteBegin + "/tmp/Screenshot\\ 1.png" + pasteClose + "\x16")
	s.await("arrived: a paste of the image's path and a ⌃V key")
	s.send("\r")
	s.await("step 2 of 2")
	s.send("\x16")
	s.await("▸ ⌃V")
	s.await("arrived: a ⌃V key")
	s.send("\r")
	s.await("done: ↵ or q for the report")

	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v, want a clean exit", err)
	}
	// Left the alt screen, so the report is on the shell's own screen.
	s.await("paste check - your terminal")
	for _, want := range []string{"✔ ⌘V with an image", "Wake attaches it", "✔ ⌃V", "no clipboard reader"} {
		s.await(want)
	}
	if strings.Contains(s.text(), "✘") {
		t.Errorf("a clean run reported a problem:\n%s", s.dump())
	}
}

func TestAnEmptyPasteAndNothingAtAllAreReportedAsWhatWakeCannotUse(t *testing.T) {
	s := startPasteCheck(t)

	s.send(pasteBegin + pasteClose)
	s.await("arrived: an empty paste")
	s.send("\r")
	s.await("step 2 of 2")
	// A terminal or multiplexer that keeps ⌃V sends nothing: the person moves on.
	s.send("\r")
	s.await("done: ↵ or q for the report")
	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v", err)
	}
	s.await("✘ ⌘V with an image")
	s.await("Wake does not act on an empty paste")
	s.await("✘ ⌃V")
	s.await("nothing arrived")
	s.await("instead: save the image to a file and drag the file onto the window")
}

// Words pasted into the check are what the terminal sent, not keys: a paste of "q"
// must not end it.
func TestAPasteOfQDoesNotEndThePasteCheck(t *testing.T) {
	s := startPasteCheck(t)
	s.send(pasteBegin + "q" + pasteClose)
	s.await("arrived: a paste of text")
	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v", err)
	}
}
