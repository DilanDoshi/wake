//go:build unix

package main

// A reopen says which agent it could not bring back for want of a conversation, on
// the real binary: an agent that was on the roster at ⌃Q but never took a turn has
// no transcript for claude to resume, so it comes back as nothing - and the window
// that reopens the fleet is told, not left to wonder where it went
// (internal/daemon/reopen.go's noConversationToResume). The scripted agent leaves no
// transcript unless a test opts in, which is the whole of what this needs.

import "testing"

func TestAReopenSaysWhichAgentHadNoConversationToBringBack(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv("WAKE_PROJECTS", t.TempDir())

	s := startWakeInAConversation(t, 120, 30)
	s.await("ready")
	name := s.agentName()

	s.send("\x11") // ⌃Q (arm)
	s.await("park all & quit")
	s.send("\x11") // ⌃Q (confirm)
	s.await("Parking")

	again := startWake(t, 120, 30)
	again.await(name + " has no saved conversation to resume, so there was nothing to bring back")
	again.settle()
	t.Logf("SCREENSHOT the reopened window:\n%s", again.dump())
}
