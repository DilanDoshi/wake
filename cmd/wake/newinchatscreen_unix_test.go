//go:build unix

package main

// `/new` typed in a team's chat, on a real screen: the agent starts on that team and
// takes its place in that team's box, the notice says so, and the `@name` mention is
// drafted in the chat that asked, not in main chat.

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// inBox is whether a sidebar row sits between a team's header and the row that
// closes its box.
func inBox(rows []string, cols int, header, row int) bool {
	if header < 0 || row <= header {
		return false
	}
	for y := header + 1; y < len(rows); y++ {
		if strings.Contains(ansi.Strip(ansi.Cut(rows[y], cols-sidebarCols, cols)), "╰") {
			return row < y
		}
	}
	return false
}

func TestNewInATeamChatStartsTheAgentInThatTeamsBoxAndDraftsTheMentionInThatChat(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)

	s.send("/new pip\r")
	s.await("joined @backend")
	frame := s.awaitFrame("the chat narrowed to the new agent", func(rows []string) bool {
		return rowIn(rows, chatTitle+" › @pip") >= 0
	})

	if y := sidebarRowOf(frame, cols, "pip"); !inBox(frame, cols, s.header(cols, "backend"), y) {
		t.Errorf("pip (row %d) is not in the backend box (header row %d).\n%s", y, s.header(cols, "backend"), s.dump())
	}
	if rowIn(frame, "main chat › @pip") >= 0 {
		t.Errorf("the mention was drafted in main chat.\n%s", s.dump())
	}
	if !strings.Contains(region(frame, chatLeft, cols-sidebarCols, 0, rows), "> @pip") {
		t.Errorf("the chat's composer does not hold the mention.\n%s", s.dump())
	}
}

// The same command from main chat starts an agent on no team, as before.
func TestNewInMainChatStillStartsTheAgentOnNoTeam(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)
	s.send("\x1b[1;2D") // ⇧←: the keys back to main chat; the outcome below says whether they went

	s.send("/new pip\r")
	s.await("pip started")
	frame := s.settle()
	if strings.Contains(s.text(), "joined @") {
		t.Errorf("a notice says the agent joined a team.\n%s", s.dump())
	}
	for _, team := range []string{"backend", "frontend"} {
		if y := sidebarRowOf(frame, cols, "pip"); inBox(frame, cols, s.header(cols, team), y) {
			t.Errorf("pip is in the %s box.\n%s", team, s.dump())
		}
	}
}
