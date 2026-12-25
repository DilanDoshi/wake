//go:build unix

// The /model menu on a real terminal: the jump box's frame, the filter line taking
// keys, a typed id sent as typed.

package main

import (
	"strings"
	"testing"
)

// Typing narrows the rows and the box says so; the rows the filter drops are not drawn.
func TestTypingNarrowsTheModelMenuOnScreen(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 36)
	s.await("ready")

	s.send("/model\r")
	s.await("choose model")
	s.await("Haiku 5.5")

	s.send("son")
	s.await("as typed")
	s.settle()
	got := s.text()
	for _, want := range []string{"Sonnet 5.6", "Sonnet 5.5", "claude-sonnet-5-6", "2 of 8"} {
		if !strings.Contains(got, want) {
			t.Errorf("after typing son the screen lacks %q:\n%s", want, s.dump())
		}
	}
	for _, gone := range []string{"Haiku 5.5", "Fable 5.2", "opusplan"} {
		if strings.Contains(got, gone) {
			t.Errorf("after typing son the screen still draws %q:\n%s", gone, s.dump())
		}
	}
}

// An id nobody listed is sent as typed, and the conversation shows what was sent.
func TestATypedModelIdIsSentAsTyped(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 36)
	s.await("ready")

	s.send("/model\r")
	s.await("choose model")
	s.send("claude-opus-5-7")
	s.await("as typed")
	s.send("\r")
	s.settle()
	got := s.text()
	if strings.Contains(got, "choose model") {
		t.Errorf("the menu is still up after ↵:\n%s", s.dump())
	}
	// With the menu gone, these words are the conversation's echo of what was sent.
	if !strings.Contains(got, "/model claude-opus-5-7") {
		t.Errorf("the conversation does not show what was sent:\n%s", s.dump())
	}
}

// At the narrowest the layout allows, the box and every row in it still fit the terminal.
func TestTheModelMenuFitsANarrowTerminal(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	const cols = 60
	s := startWakeInAConversation(t, cols, 36)
	s.await("ready")

	s.send("/model\r")
	s.await("choose model")
	s.await("↵ choose")
	for i, row := range s.lines() {
		if n := len([]rune(strings.TrimRight(row, " "))); n > cols {
			t.Errorf("row %d is %d cells wide in a %d-column terminal: %q", i, n, cols, row)
		}
	}
	if !strings.Contains(s.text(), ">") {
		t.Errorf("the composer is not on screen under the box:\n%s", s.dump())
	}
}
