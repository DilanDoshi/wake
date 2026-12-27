//go:build unix

package main

// The `/` menu's second column through the real binary (internal/ui's
// completiondesc_test.go decides the layout): the agent's handshake carries what each
// command does, the window asks the daemon for it the first time the menu opens, and
// the menu draws it beside the name - claude's short menu line where it wrote one,
// Wake's own line for Wake's commands - with a blank row between entries.

import (
	"strings"
	"testing"
)

func TestAMenuDrawsWhatTheHandshakeSaidEachCommandDoes(t *testing.T) {
	withScriptedAgent(t, scriptHandshakes)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 120, 40)
	s.await(handshakeKnown)
	s.settle()

	s.send("/")
	s.await(completionKeyHint)
	// The pane is narrow, so a sentence wraps: its first words are what is awaited.
	s.await(handshakeCompactLine[:18])
	s.await(handshakeSkillWords[:20])
	s.await(handshakeWakeOwnLine[:22])
	s.settle()

	lines := s.lines()
	if row := rowIn(lines, "Made-up long description"); row >= 0 {
		t.Errorf("a command with a menu line drew its long description too:\n%s", s.dump())
	}
	compact := rowIn(lines, "/compact")
	if compact < 0 || !strings.Contains(lines[compact], "› /compact") {
		t.Fatalf("the menu does not open on /compact with Wake's marker:\n%s", s.dump())
	}
	// The conversation's pane is the one between the first two walls; the skill's name
	// is cut at the column where its words begin, so it is found by its start.
	skill := rowIn(lines, "/complete-")
	if skill < 0 || !strings.Contains(lines[skill], handshakeSkillWords[:20]) {
		t.Fatalf("/%s is not drawn with its words beside it:\n%s", handshakeSkill, s.dump())
	}
	if between := paneOf(lines[skill-1]); strings.TrimSpace(between) != "" {
		t.Errorf("a blank row does not stand above the second entry, %q does:\n%s", between, s.dump())
	}
}

// paneOf is the middle of three panes on a screen row: what is between its first two walls.
func paneOf(line string) string {
	parts := strings.Split(line, "│")
	if len(parts) < 3 {
		return line
	}
	return parts[1]
}
