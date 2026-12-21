//go:build unix

package main

import (
	"slices"
	"strings"
	"testing"
)

// On a real screen: an agent a limit keeps stopping as the account flips is
// resumed each time, and the room draws one line for it with a count that
// climbs - not a line per resume. The resume the agent answers is the last one
// the count takes, and the next resume after it is a line of its own.
func TestTheRoomFoldsAnAgentsRepeatedResumesIntoOneCountedLine(t *testing.T) {
	withScriptedAgent(t, scriptUsageLimitsHold)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	signInAs(t, dir, "acct-1")

	s := startWakeInAConversation(t, 160, 40)
	s.await("ready")
	name := s.agentName()
	s.send("ship it\r")
	s.await("Wake resumes it")
	s.send("\x17") // ⌃W: main chat
	s.await("main chat")

	// The line is told as it goes (roomresumestate.go): each resume the spent account
	// answers reads as the login not ready (no reset named, so it reads as the old
	// login's limit again), and the count is what climbs.
	// Each flip waits for the line to say the last resume was answered, so the next
	// finds the agent stopped again rather than still holding the one before.
	answered := func(count string) {
		s.awaitFrame("the resume line told as the login not ready"+count, func(rows []string) bool {
			return slices.ContainsFunc(rows, func(row string) bool {
				return strings.Contains(row, "↻ "+name+": the new login isn't ready yet") && strings.HasSuffix(strings.TrimRight(strings.Split(row, "│")[0], " "), strings.TrimSpace(count))
			})
		})
	}
	signInAs(t, dir, "acct-2")
	answered("")
	signInAs(t, dir, "acct-3")
	answered(" ×2")
	signInAs(t, dir, "acct-4")
	answered(" ×3")
	if n := strings.Count(s.text(), "↻"); n != 1 {
		t.Errorf("the room should draw one resume line for three resumes, drew %d:\n%s", n, s.dump())
	}

	signInAs(t, dir, freeAccount) // the limit lifts: the agent answers this continue
	s.await(heardPrefix + "continue")
	s.await("↻ " + name + " resumed after the usage limit ×4")
	s.awaitGone("Wake resumes it")

	signInAs(t, dir, "acct-5") // spent again: the next resume is a line of its own
	s.send("@" + name + " again\r")
	s.await("Wake resumes it")
	signInAs(t, dir, "acct-6")
	s.awaitCount("↻", 2)
}
