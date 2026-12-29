//go:build unix

package main

// Queued messages on the real binary: a conversation lists every one with its
// newest in view and a hint, and main chat and a team's chat hold a line they sent
// to a working agent in a pin until the agent reads it, then draw it in the chat
// (owner's 2026-12-27 picks; internal/ui/queue.go, roomqueue.go). Before, a
// conversation hid every row past its second behind `+N more queued` (BUG-89) and
// a chat drew the line at once, as if delivered (BUG-90).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pinRows are the screen rows that carry a queue marker.
func pinRows(rows []string) []string {
	var out []string
	for _, r := range rows {
		if strings.Contains(r, "⧗") {
			out = append(out, strings.TrimSpace(r))
		}
	}
	return out
}

// chatRowsWith are the rows saying text that are not a pin row or the agent's
// answer to it.
func chatRowsWith(rows []string, text string) int {
	n := 0
	for _, r := range rows {
		if strings.Contains(r, text) && !strings.Contains(r, "⧗") && !strings.Contains(r, takenPrefix) {
			n++
		}
	}
	return n
}

// Five messages queued to a working agent are all listed, the newest included,
// with the hint under them; ↑ takes every one back into the box.
func TestAConversationListsAllFiveQueuedMessagesAndUpTakesThemBackOnScreen(t *testing.T) {
	withScriptedAgent(t, scriptSteers)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 100, 40)
	s.await("ready")
	s.settle()
	s.send("start\r")
	s.await(workingMarker + ": start")
	for _, n := range []string{"one", "two", "three", "four", "five"} {
		s.send("queued " + n + "\r")
		s.await("⧗ queued " + n)
	}
	rows := s.awaitFrame("five rows and the hint", func(rows []string) bool {
		return len(pinRows(rows)) == 5 && strings.Contains(strings.Join(rows, "\n"), "↑ take back")
	})
	if text := strings.Join(rows, "\n"); strings.Contains(text, "more queued") || strings.Contains(text, "earlier queued") {
		t.Errorf("a queue of five is folded:\n%s", s.dump())
	}

	s.send("\x1b[A")
	s.awaitGone("⧗")
	text := s.text()
	for _, want := range []string{"queued one", "queued three", "queued five"} {
		if !strings.Contains(text, want) {
			t.Errorf("↑ did not put %q back in the box.\n%s", want, s.dump())
		}
	}
}

// mainChatWithTakes is main chat over a working maya that reads a queued line
// when the test says so (scriptTakes). The dir is where it looks.
func mainChatWithTakes(t *testing.T) (*screen, string) {
	t.Helper()
	withScriptedAgent(t, scriptTakes)
	dir := t.TempDir()
	t.Setenv("WAKE_FAKE_TAKE_DIR", dir)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	s := startWake(t, 160, 44, cmdNew, "maya")
	s.await("ready")
	s.send("\x17") // ⌃W to main chat
	s.await("main chat")
	s.send("@maya start\r")
	s.await(workingMarker + ": start")
	return s, dir
}

func takeUp(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "take"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Lines main chat sent to a working agent wait in a pin, not in the chat; when
// the agent reads the oldest it enters the chat, where the agent answered it, and
// the other stays pinned.
func TestMainChatHoldsALineInAPinUntilTheAgentReadsItOnScreen(t *testing.T) {
	s, dir := mainChatWithTakes(t)
	s.send("@maya one\r")
	s.send("@maya two\r")
	rows := s.awaitFrame("both lines in the pin with the hint", func(rows []string) bool {
		return len(pinRows(rows)) == 2 && strings.Contains(strings.Join(rows, "\n"), "↑ take back")
	})
	if chatRowsWith(rows, "@maya one")+chatRowsWith(rows, "@maya two") != 0 {
		t.Errorf("a queued line is already in main chat.\n%s", s.dump())
	}

	takeUp(t, dir)
	s.awaitFrame("line one in the chat, two still pinned", func(rows []string) bool {
		text := strings.Join(rows, "\n")
		return chatRowsWith(rows, "@maya one") == 1 && strings.Contains(text, takenPrefix+"one") &&
			len(pinRows(rows)) == 1 && strings.Contains(text, "⧗ @maya two")
	})
}

// ↑ takes a pinned line back: it never entered the chat, the box holds it, and the
// chat says it did not arrive.
func TestUpInMainChatFreesAPinnedLineOnScreen(t *testing.T) {
	s, _ := mainChatWithTakes(t)
	s.send("@maya steer me\r")
	s.awaitFrame("the line in the pin", func(rows []string) bool { return len(pinRows(rows)) == 1 })
	s.send("\x1b[A")
	rows := s.awaitFrame("the pin gone, the box holding the line, the record in the chat", func(rows []string) bool {
		return len(pinRows(rows)) == 0 && strings.Contains(strings.Join(rows, "\n"), "took back a message to maya") &&
			boxHolds(rows, "@maya steer me")
	})
	if n := chatRowsWith(rows, "@maya steer me"); n != 1 { // the box alone
		t.Errorf("the line is on screen %d times, want once (the box).\n%s", n, s.dump())
	}
}

// A plain line in a team's chat waits in that chat's pin naming the members that
// hold it, and enters the chat when one of them reads it.
func TestATeamChatsPinNamesTheMembersThatHoldTheLineOnScreen(t *testing.T) {
	withScriptedAgent(t, scriptTakes)
	dir := t.TempDir()
	t.Setenv("WAKE_FAKE_TAKE_DIR", dir)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 200, 44)
	teamedFleet(t, s)
	s.send("/chat backend\r")
	s.await(chatTitle)
	s.send("start\r")
	s.awaitCount(workingMarker+": start", 4) // two members, each in the chat and in main chat
	s.send("stand down\r")
	rows := s.awaitFrame("the pin naming both members", func(rows []string) bool {
		return strings.Contains(strings.Join(rows, "\n"), "⧗ stand down · w1, w2")
	})
	if chatRowsWith(rows, "stand down") != 0 {
		t.Errorf("the line is in a chat before an agent read it.\n%s", s.dump())
	}

	takeUp(t, dir)
	s.awaitFrame("the line in main chat and the team chat, the pin gone", func(rows []string) bool {
		return chatRowsWith(rows, "stand down") == 2 && len(pinRows(rows)) == 0
	})
}
