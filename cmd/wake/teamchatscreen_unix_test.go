//go:build unix

package main

// A team's own chat on a real screen: the real binary, a real daemon and the
// scripted agents, from the roster's team header to the words the team answers.
// internal/ui holds each rule in process; this is the journey a person takes.

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const chatTitle = "group chat · backend"

// chatLeft is where the second column starts in a 200 column window: right of the room's
// column and its divider, left of the sidebar.
const chatLeft = 90

// header is the sidebar row drawing a team's header, or -1.
func (s *screen) header(cols int, team string) int {
	return sidebarRowOf(s.lines(), cols, "─ "+team+" ─")
}

// region is the text of a rectangle of the screen, one row per line.
func region(rows []string, x0, x1, y0, y1 int) string {
	var out []string
	for y := y0; y < y1 && y < len(rows); y++ {
		out = append(out, strings.TrimRight(ansi.Strip(ansi.Cut(rows[y], x0, x1)), " "))
	}
	return strings.Join(out, "\n")
}

// teamChatFleet is the room beside the backend team's chat, opened by dragging its
// header out onto the panes. w1 and w2 are on backend and w3 on frontend.
func teamChatFleet(t *testing.T, cols, rows int) *screen {
	t.Helper()
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, cols, rows)
	teamedFleet(t, s)
	row := s.header(cols, "backend")
	if row < 0 {
		t.Fatalf("no backend header on the sidebar.\n%s", s.dump())
	}
	s.dragAgent(cols, row, cols/3, 10)
	s.awaitFrame("the outline of the chat's column", func(rows []string) bool { return strings.Contains(strings.Join(rows, "\n"), "┌") })
	s.send(sgr(0, "m", cols/3, 10)) // let go
	s.await(chatTitle)
	return s
}

func TestDraggingATeamHeaderOpensItsChatAndAPlainLineReachesTheWholeTeam(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)
	frame := s.settle()
	if strings.Contains(region(frame, chatLeft, cols-sidebarCols, 0, rows-2), "Wake  v") {
		t.Errorf("the team chat draws the room's logo banner.\n%s", s.dump())
	}

	// A plain line goes to each member of the team once, and to nobody else.
	s.send("hold the deploy\r")
	s.awaitCount("agent heard: hold the deploy", 4) // two members, each in the chat and in the room
	frame = s.settle()
	chat := region(frame, chatLeft, cols-sidebarCols, 0, rows-2)
	if n := strings.Count(chat, "agent heard: hold the deploy"); n != 2 {
		t.Errorf("the backend chat shows %d replies, want w1's and w2's.\n%s", n, s.dump())
	}
	if strings.Contains(chat, "w3") {
		t.Errorf("frontend's w3 is in the backend chat.\n%s", s.dump())
	}

	// A lone @name narrows the chat inside its team, and ⌃A widens it back.
	s.send("@w1 ")
	s.await(chatTitle + " › @w1")
	s.send("\x01") // ⌃A
	s.awaitGone("› @w1")
	s.send("\x15") // ⌃U: clear the draft
}

func TestAChatOpenedBelowOnceAndClosedByCtrlW(t *testing.T) {
	const cols, rows = 200, 40
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, cols, rows)
	teamedFleet(t, s)

	// Shift-click opens it below the focused pane, which is the room's.
	y := s.header(cols, "backend")
	s.send(sgr(4, "M", cols-4, y) + sgr(4, "m", cols-4, y))
	frame := s.awaitFrame("the chat under the room", func(rows []string) bool { return rowIn(rows, chatTitle) >= 0 })
	if room, chat := rowIn(frame, "group chat ─"), rowIn(frame, chatTitle); chat <= room {
		t.Errorf("the chat's box is on row %d, the room's on row %d: it did not open below.\n%s", chat, room, s.dump())
	}

	// A team has one chat: asking for it again only focuses it.
	s.send("/chat backend\r")
	s.settle()
	if n := strings.Count(s.text(), chatTitle); n != 1 {
		t.Errorf("%d boxes are titled %q, want one chat per team.\n%s", n, chatTitle, s.dump())
	}

	// ⌃W closes the chat and leaves the room.
	s.send("\x17")
	s.awaitGone(chatTitle)
	if !strings.Contains(s.text(), "group chat") {
		t.Errorf("the room went with the chat.\n%s", s.dump())
	}
}

func TestSlashChatAndTheCursorKeysOpenATeamChat(t *testing.T) {
	const cols, rows = 200, 40
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, cols, rows)
	teamedFleet(t, s)

	s.send("/chat @frontend\r")
	s.await("group chat · frontend")
	s.send("\x17")
	s.awaitGone("group chat · frontend")

	// A plain click picks the channel for the room and leaves the cursor on the header,
	// which is what ⌃Y and ⌃B then open.
	s.click(cols-4, s.header(cols, "backend"))
	s.await("backend")
	s.send("\x19") // ⌃Y
	s.await(chatTitle)
	s.send("\x17")
	s.awaitGone(chatTitle)
	s.click(cols-4, s.header(cols, "backend"))
	s.send("\x02") // ⌃B
	s.await(chatTitle)
}
