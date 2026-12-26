//go:build unix

// A conversation that is let go on ⌃W and read back off disk on reopen, and
// scrollback that reaches the transcript's start, on a real screen.
//
// The chain under test is the whole one: a transcript on disk, the daemon
// reading a page of it, a frame, a window that holds the page and asks for the
// next when the reader reaches the top, and a bookmark that takes a reader back
// to the record they were on. Every layer has its own tests; none can see the
// seams.

package main

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// plantedTurns is n records, "turn 0000 of the long conversation" ..., each the
// child of the one before and carrying the uuid a record has on disk: the
// daemon pages by it.
func plantedTurns(n int) []string {
	lines := make([]string, 0, n)
	parent := "null"
	for i := range n {
		kind := "user"
		if i%2 == 1 {
			kind = "assistant"
		}
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
		lines = append(lines, fmt.Sprintf(
			`{"type":"%s","uuid":"%s","parentUuid":%s,"isSidechain":false,"timestamp":"2026-12-17T10:00:00Z","message":{"role":"%s","content":[{"type":"text","text":"turn %04d of the long conversation"}]}}`,
			kind, id, parent, kind, i))
		parent = `"` + id + `"`
	}
	return lines
}

var turnOnScreen = regexp.MustCompile(`turn (\d{4}) of the long conversation`)

// topTurn is the number of the first turn drawn on the screen, and -1 for none.
func topTurn(s *screen) int { return topTurnIn(s.lines()) }

// topTurnIn is topTurn over the rows of one frame.
func topTurnIn(rows []string) int {
	for _, row := range rows {
		if m := turnOnScreen.FindStringSubmatch(row); m != nil {
			var n int
			_, _ = fmt.Sscanf(m[1], "%d", &n)
			return n
		}
	}
	return -1
}

// conversationOfTurns starts Wake, makes a conversation, plants a transcript of n
// turns under its id and opens it in a fresh window, as a window that was not
// there when the turns were said does.
func conversationOfTurns(t *testing.T, n int) (*screen, string) {
	t.Helper()
	withScriptedAgent(t, "")
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	name := s.agentName()
	plantedTranscript(t, projects, liveSessionID(t, name), plantedTurns(n)...)

	s.send("\x0f\r") // ⌃O arms the detach and ↵ confirms it
	s.await("Detached")

	s = startWake(t, 100, 30)
	s.await("main chat")
	s.openAgent(name)
	return s, name
}

func pageUp(s *screen, presses int) { s.send(strings.Repeat("\x1b[5~", presses)) }

// ⌃W lets the conversation go, and reopening it puts the reader back on the turn
// they were reading.
func TestAClosedConversationReopensOnTheTurnTheReaderWasOn(t *testing.T) {
	s, _ := conversationOfTurns(t, 120)
	s.await("turn 0119 of the long conversation")

	pageUp(s, 3)
	s.settle()
	was := topTurn(s)
	if was < 0 || was > 110 {
		t.Fatalf("scrolling back left the top turn at %d: this test is not reading back.\n%s", was, s.dump())
	}

	s.send("\x17") // ⌃W: the conversation is let go
	s.await("main chat")
	s.send("\x04") // ⌃D opens it again, read off disk
	s.await(fmt.Sprintf("turn %04d of the long conversation", was))
	s.settle()

	if got := topTurn(s); got != was {
		t.Errorf("the reader came back on turn %d, was on %d.\n%s", got, was, s.dump())
	}
}

// A transcript longer than a page: the reader reaches the top and the page
// before it is read.
func TestScrollingToTheTopReadsTheOlderPage(t *testing.T) {
	s, _ := conversationOfTurns(t, 520)
	s.await("turn 0519 of the long conversation")
	if strings.Contains(s.text(), "turn 0000 of the long conversation") {
		t.Fatalf("the first read already holds the transcript's start, so there is no older page to read.\n%s", s.dump())
	}

	// A press is some five turns: the first read's oldest is turn 120, so the top
	// is reached about the seventieth press and the rest read into the page above.
	pageUp(s, 140)
	s.await("turn 0000 of the long conversation")

	// The page above has landed and the reader went through it; going back down
	// shows what was there.
	s.send(strings.Repeat("\x1b[6~", 140)) // ⇟ to the newest again
	s.await("turn 0519 of the long conversation")
}

// A place older than the first page is found by reading older pages, once, and
// the reader lands on it.
func TestAPlaceOlderThanTheFirstPageIsFoundOnReopen(t *testing.T) {
	s, _ := conversationOfTurns(t, 520)
	s.await("turn 0519 of the long conversation")
	pageUp(s, 140)
	s.await("turn 0000 of the long conversation")
	s.send(strings.Repeat("\x1b[6~", 3)) // a few pages back down: the top is some turn past the first page's start
	s.settle()
	was := topTurn(s)
	if was < 0 || was >= 120 {
		t.Fatalf("the top turn is %d: it is not older than the first page (turn 120 on), so this does not exercise the search.\n%s", was, s.dump())
	}

	s.send("\x17")
	s.await("main chat")
	s.send("\x04")
	s.await(fmt.Sprintf("turn %04d of the long conversation", was)) // found by reading older pages
	s.settle()

	if got := topTurn(s); got != was {
		t.Errorf("the reader came back on turn %d, was on %d.\n%s", got, was, s.dump())
	}
}
