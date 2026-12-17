//go:build unix

package main

// ↑ and ⌃] in main chat, on the real binary: a line the room sent to a working
// agent is queued at claude, and the take-back reaches it from main chat as it
// does from the agent's own conversation (internal/ui/recallchat.go). Before, ↑
// there walked the prompt history - the line came back as a draft while claude
// still ran it - and ⌃] with an empty box did nothing.

import (
	"strings"
	"testing"
)

// mainChatOverAWorkingAgent is main chat over maya, whose first turn is open and
// who queues every line behind it (scriptSteers), with a line already queued.
func mainChatOverAWorkingAgent(t *testing.T) *screen {
	t.Helper()
	withScriptedAgent(t, scriptSteers)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	s := startWake(t, 160, 44, cmdNew, "maya")
	s.await("ready")
	s.send("\x17") // ⌃W to main chat
	s.await("main chat")
	s.send("@maya start\r")
	s.await(workingMarker + ": start")
	s.send("@maya steer me\r")
	s.settle()
	return s
}

// ↑ asks claude for the line, gets it back, and the box holds it as typed; the
// room says it never reached maya. The prompt history would have drawn the box
// without that record, and claude would have run the line.
func TestUpInMainChatTakesBackTheLineTheRoomSentOnScreen(t *testing.T) {
	s := mainChatOverAWorkingAgent(t)
	s.send("\x1b[A")
	// The room's record and the box's words are one update, but a frame is
	// painted top to bottom: a read that sees the record alone can come before the
	// box is drawn. Wait for one whole frame that has both.
	s.awaitFrame("the room's record and the taken-back line in main chat's box", func(rows []string) bool {
		return strings.Contains(strings.Join(rows, "\n"), "took back a message to maya") &&
			boxHolds(rows, "@maya steer me")
	})
}

// ⌃] with nothing typed takes the queued line back and writes it again as one
// message sent now: the agent reads it in the turn it is still running.
func TestCtrlCloseBracketInMainChatSendsWhatTheRoomQueuedNowOnScreen(t *testing.T) {
	s := mainChatOverAWorkingAgent(t)
	s.send("\x1d")
	s.await(heardPrefix + "steer me")
}
