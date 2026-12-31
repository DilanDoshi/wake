//go:build unix

package main

// Catching up in main chat, on a real screen: the real binary, a real daemon and a
// scripted agent that talks while the window is blurred. The window loses focus and
// gets it back by the bytes a terminal sends (DECSET 1004's `ESC [ O` and `ESC [ I`),
// and the reader goes on by Home, End and the commands. internal/ui holds each rule
// in process; this is the journey a person takes.

import (
	"strings"
	"testing"
	"time"
)

const (
	keyHome = "\x1b[H"
	keyEnd  = "\x1b[F"

	// awayForTheTest is the wait WAKE_AWAY_AFTER gives the window, and blurFor the
	// time it stays blurred: past it, so the refocus offers what happened.
	awayForTheTest = "1s"
	blurFor        = 1300 * time.Millisecond
)

// catchUpFleet is main chat holding the keys, the window blurred by the byte a
// terminal sends, and the agent's burst landed while it was. The refocus has not
// been sent.
func catchUpFleet(t *testing.T) (s *screen, name string) {
	t.Helper()
	withScriptedAgent(t, scriptCatchUp)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv(awayAfterEnv, awayForTheTest)
	s = startWakeInAConversation(t, 160, 30)
	s.await("ready")
	name = s.agentName()
	s.send("\x17") // ⌃W: main chat
	s.await("main chat")
	s.send("@" + name + " go\r")
	s.await("go")
	s.send("\x1b[O") // the window loses focus before the agent speaks
	s.await(catchUpText(catchUpCount))
	time.Sleep(blurFor)
	return s, name
}

func TestARefocusOffersWhatHappenedAndLTakesYouToWhereYouLeftOff(t *testing.T) {
	s, name := catchUpFleet(t)
	s.send("\x1b[I") // the window is back
	s.await("while you were away")
	if screen := strings.Join(s.settle(), "\n"); !strings.Contains(screen, name) || !strings.Contains(screen, catchUpText(catchUpCount)) {
		t.Fatalf("the picker names no agent or its last words.\n%s", s.dump())
	}

	// One whole frame: the rule shows as the view reaches it, while the picker's rows may
	// not be repainted yet.
	s.send("l")
	frame := s.awaitFrame("the picker closed on the rule", func(rows []string) bool {
		text := strings.Join(rows, "\n")
		return strings.Contains(text, lastReadMark) && !strings.Contains(text, "while you were away")
	})
	if row := rowIn(frame, "main chat"); row >= 0 {
		if box := frame[row+1]; strings.Contains(box, "│ > l") {
			t.Errorf("the l was typed into the draft.\n%s", s.dump())
		}
	}
}

func TestMainChatSaysHowFarBackYouAreAndEndAndHomeMoveYou(t *testing.T) {
	s, _ := catchUpFleet(t)
	s.send("\x1b[I")
	s.await("while you were away")
	// The pointer row stands until a key is pressed - closing the picker is one.
	if !strings.Contains(s.text(), "new since") || !strings.Contains(s.text(), "/since jumps there") {
		t.Fatalf("no pointer row to the rule, which is above the view.\n%s", s.dump())
	}
	s.send("\x1b") // close the picker
	s.settle()
	if strings.Contains(s.text(), "/since jumps there") {
		t.Errorf("the pointer outlived the key that closed the picker.\n%s", s.dump())
	}

	s.send(keyHome) // the last message you sent: "go", with the rule right under it
	s.await("more below")
	if strings.Contains(s.text(), catchUpText(catchUpCount)) {
		t.Errorf("Home stayed at the newest line.\n%s", s.dump())
	}
	s.send(keyEnd)
	s.await(catchUpText(catchUpCount))
	if strings.Contains(s.text(), "below ·") {
		t.Errorf("End left the banner up.\n%s", s.dump())
	}
}

func TestSinceGoesToTheRuleAndBackToTheNewestLine(t *testing.T) {
	s, _ := catchUpFleet(t)
	s.send("\x1b[I")
	s.await("while you were away")
	s.send("\x1b")
	s.settle()
	s.send("/since\r")
	s.await(lastReadMark)
	s.await("/since returns to the newest")
	s.send("/since\r")
	s.await(catchUpText(catchUpCount))
	if strings.Contains(s.text(), "returns to the newest") {
		t.Errorf("a second /since left the reader off the newest line.\n%s", s.dump())
	}
}

// lastReadMark is the rule's label as the reader sees it.
const lastReadMark = "you left off here"
