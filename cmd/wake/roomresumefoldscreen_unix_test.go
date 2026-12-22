//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// On a real screen: an agent a limit keeps stopping as the account flips is
// resumed each time, and the room draws one line for it, told as it goes - a try
// that failed is told by the line and not counted. The resume the agent answers
// reads resumed, and the next resume after its words is a line of its own.
func TestTheRoomFoldsAnAgentsRepeatedResumesIntoOneLine(t *testing.T) {
	withScriptedAgent(t, scriptUsageLimitsHold)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	handled := filepath.Join(dir, "handled")
	t.Setenv(fakeHandledEnv, handled)
	signInAs(t, dir, "acct-1")

	s := startWakeInAConversation(t, 160, 40)
	s.await("ready")
	name := s.agentName()
	s.send("ship it\r")
	s.await("Wake resumes it")
	s.send("\x17") // ⌃W: main chat
	s.await("main chat")

	// Each flip is written until the agent has taken up the resume it brings: one
	// written before the last failure was read finds no stop to resume, and the
	// account it names is then still another's than the stop's when it is written again.
	flip := func(account string, turns int) {
		t.Helper()
		deadline := time.Now().Add(screenTimeout)
		for handledTurns(handled) < turns {
			if time.Now().After(deadline) {
				t.Fatalf("the agent took up %d turns, want %d, after the flip to %s:\n%s", handledTurns(handled), turns, account, s.dump())
			}
			signInAs(t, dir, account)
			time.Sleep(300 * time.Millisecond)
		}
	}
	notReady := "↻ " + name + ": the new login isn't ready yet"
	flip("acct-2", 2)
	s.await(notReady)
	flip("acct-3", 3)
	flip("acct-4", 4)
	s.await(notReady)
	if rows := resumeRows(s.text()); len(rows) != 1 || strings.Contains(rows[0], "×") {
		t.Errorf("the room should draw one uncounted line for three tries that failed, drew %q:\n%s", rows, s.dump())
	}

	flip(freeAccount, 5) // the limit lifts: the agent answers this continue
	s.await(heardPrefix + "continue")
	s.await("↻ " + name + " resumed after the usage limit")
	if rows := resumeRows(s.text()); len(rows) != 1 || strings.Contains(rows[0], "×") {
		t.Errorf("one resume took, and the line counts more: %q\n%s", rows, s.dump())
	}
	s.awaitGone("Wake resumes it")

	signInAs(t, dir, "acct-5") // spent again: the next resume is a line of its own
	s.send("@" + name + " again\r")
	s.await("Wake resumes it")
	flip("acct-6", 7)
	s.awaitCount("↻", 2)
}

// resumeRows are the rows of the screen that tell a resume. The limit's own notice
// counts too, with a (×4) of its own, which is not the line's.
func resumeRows(text string) []string {
	var rows []string
	for _, row := range strings.Split(text, "\n") {
		if strings.Contains(row, "↻") {
			rows = append(rows, row)
		}
	}
	return rows
}

// handledTurns is how many turns the limit agent has taken up.
func handledTurns(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return strings.Count(string(raw), "\n")
}
