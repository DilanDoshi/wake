//go:build unix

package main

// /status through the real binary says what the window holds in memory: the
// lines are counted from the window's own conversations, so a pty is the only
// place the whole path (the verb, the view, the pane) meets a real terminal.

import "testing"

func TestStatusSaysWhatTheWindowHoldsOnARealScreen(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 160, 44)
	s.await("ready")

	s.send("/status\r")
	s.await("Conversations")
	s.await("held")
	s.await("Tool calls")
	s.await("Subagent frames")
	s.await("0 fleet · 0 conversations") // nothing has dispatched

	// Any key closes it, as it does for every row /status draws.
	s.send("x")
	s.awaitGone("Subagent frames")
}
