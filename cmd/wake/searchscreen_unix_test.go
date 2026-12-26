//go:build unix

// /search finds a message in a conversation's transcript and lands on it, on a real screen:
// the real binary, a transcript on disk, the daemon reading it newest message first, a box
// that fills in, and the pane put on a turn thousands back - past what a window holds, so
// the way a closed conversation looks for its place could never have reached it.

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const searchedTurns = 3300 // past the window's 3,000 events

// searchPane is the screen's rows left of the sidebar.
func searchPane(rows []string) string { return ansi.Strip(strings.Join(leftOf(rows, 100), "\n")) }

func TestSearchFindsAMessageThousandsOfTurnsBackAndLandsOnIt(t *testing.T) {
	s, _ := conversationOfTurns(t, searchedTurns)
	s.await(fmt.Sprintf("turn %04d of the long conversation", searchedTurns-1))

	s.send("/search 0100 conversation")
	s.send("\r")
	box := s.awaitFrame("the search box holding the hit", func(r []string) bool {
		pane := searchPane(r)
		return strings.Contains(pane, "search conversations") && strings.Contains(pane, "turn 0100 of the long conversation")
	})
	if pane := searchPane(box); !strings.Contains(pane, "↑↓ move · ↵ new pane") {
		t.Errorf("the box does not show its keys.\n%s", s.dump())
	}

	s.send("\r")
	s.awaitGone("search conversations")
	s.awaitFrame("the pane on turn 100", func(r []string) bool { return topTurnIn(r) == 100 })

	if got := topTurn(s); got != 100 {
		t.Errorf("the pane's top turn is %d, want 100: ↵ should land on the message.\n%s", got, s.dump())
	}
	if pane := searchPane(s.settle()); !strings.Contains(pane, "newer messages not loaded") {
		t.Errorf("the pane does not say it is not following the newest message: the reader needs to see how to get back.\n%s", s.dump())
	}

	s.send(strings.Repeat("\x1b[6~", 40)) // ⇟ to the bottom of what the window holds, and past it
	s.await(fmt.Sprintf("turn %04d of the long conversation", searchedTurns-1))
	if pane := searchPane(s.settle()); strings.Contains(pane, "newer messages not loaded") {
		t.Errorf("the banner is still up after reading the newest page.\n%s", s.dump())
	}
}

func TestSearchEscClosesTheBoxAndSendsNothingToTheAgent(t *testing.T) {
	s, _ := conversationOfTurns(t, 60)
	s.await("turn 0059 of the long conversation")

	s.send("/search conversation")
	s.send("\r")
	s.await("search conversations")
	s.send("\x1b")
	s.awaitGone("search conversations")

	if strings.Contains(searchPane(s.settle()), "/search") {
		t.Errorf("the command was left in the draft or sent as a message.\n%s", s.dump())
	}
}
