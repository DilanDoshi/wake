//go:build unix

package main

import (
	"strings"
	"testing"
)

// On a real screen: a week's warning says which window, how full and when it
// resets - and never claude's own status word - on the strip's notice row.
func TestAUsageWarningNamesItsWindowOnTheStrip(t *testing.T) {
	withScriptedAgent(t, scriptUsageWarning)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	s.send("ship it\r")
	s.await("usage limit approaching · weekly 78% used · resets Wed 12am")
	if strings.Contains(s.text(), "allowed_warning") {
		t.Errorf("claude's status word reached the screen:\n%s", s.dump())
	}
}
