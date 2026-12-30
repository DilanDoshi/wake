//go:build unix

package main

// An Esc that shares a read with the mouse report behind it, from real bytes
// through a real terminal (BUG-98).
//
// Bubble Tea reads `\x1b\x1b[<32;61;6M` as alt+esc and the runes `[<32;61;6M`:
// the runes land in the draft, and the alt+esc is taken for two fast escapes,
// which clears a conversation's draft though ⎋ was pressed once. A drag's motion
// reports arrive every few milliseconds, so an Esc pressed in one is read with
// the next whenever Bubble Tea reads late.

import (
	"strings"
	"testing"
)

func TestAnEscSharingAReadWithAMotionReportIsOneEscAndTheReport(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")

	s.send("keep this draft")
	s.await("keep this draft")

	// One write, so the Esc and the report share a read exactly as they do when
	// Bubble Tea reads late: a left-button drag over the pane at column 61, row 6.
	s.send("\x1b\x1b[<32;61;6M")
	s.settle()

	text := s.text()
	if strings.Contains(text, "[<32") || strings.Contains(text, "61;6M") {
		t.Errorf("the mouse report's bytes were typed into the draft.\n%s", s.dump())
	}
	if !strings.Contains(text, "keep this draft") {
		t.Errorf("one ⎋ and a mouse report cleared the draft: the pair was taken for ⎋⎋.\n%s", s.dump())
	}
}

// Two escapes pressed fast and a report behind them are still ⎋⎋: the draft goes,
// and the report is read as the mouse's.
func TestAFastDoubleEscSharingAReadWithAMotionReportStillClearsTheDraft(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")

	s.send("scrap this draft")
	s.await("scrap this draft")

	s.send("\x1b\x1b\x1b[<32;61;6M")
	s.settle()

	text := s.text()
	if strings.Contains(text, "scrap this draft") {
		t.Errorf("⎋⎋ and a mouse report left the draft in the composer.\n%s", s.dump())
	}
	if strings.Contains(text, "[<32") || strings.Contains(text, "61;6M") {
		t.Errorf("the mouse report's bytes were typed into the draft.\n%s", s.dump())
	}
}
