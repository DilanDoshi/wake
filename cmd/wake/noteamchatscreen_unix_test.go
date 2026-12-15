//go:build unix

package main

// The no-team chat on a real screen: the real binary, a real daemon and the scripted
// agents, from the sidebar's `no team` header to the words the loose agents answer.
// internal/ui holds each rule in process; this is the journey a person takes.

import (
	"strings"
	"testing"
)

const noTeamTitle = "group chat · no team"

// noTeamFleet is a fleet of two loose agents (the one `wake new` opened and n1), t1 on
// backend, and the manager, with the room holding the keys. The header is on screen.
func noTeamFleet(t *testing.T, cols, rows int) *screen {
	t.Helper()
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, cols, rows)
	s.await("ready")
	s.send("\x17") // ⌃W: close the opened pane, room focused
	s.await("group chat")
	for _, n := range []string{"n1", "t1"} {
		s.send("/new " + n + "\r")
		s.await("@" + n + " started")
		s.await("> @" + n)
		s.send("\x1b")
		s.settle()
	}
	s.send("@t1 /team backend\r")
	s.await("backend")
	s.settle()
	if s.header(cols, "no team") < 0 {
		t.Fatalf("no `no team` header on the sidebar.\n%s", s.dump())
	}
	return s
}

func TestDraggingTheNoTeamHeaderOpensItsChatAndAPlainLineReachesTheLooseAgentsAlone(t *testing.T) {
	const cols, rows = 200, 40
	s := noTeamFleet(t, cols, rows)
	s.dragAgent(cols, s.header(cols, "no team"), cols/3, 10)
	s.awaitFrame("the outline of the chat's column", func(rows []string) bool { return strings.Contains(strings.Join(rows, "\n"), "┌") })
	s.send(sgr(0, "m", cols/3, 10)) // let go
	s.await(noTeamTitle)

	// The two loose agents hear it, once each, and neither backend's t1 nor the manager does.
	s.send("hold the deploy\r")
	s.awaitCount(heardPrefix+"hold the deploy", 4) // two agents, each in the chat and in the room
	chat := region(s.settle(), chatLeft, cols-sidebarCols, 0, rows-2)
	if n := strings.Count(chat, heardPrefix+"hold the deploy"); n != 2 {
		t.Errorf("the no team chat shows %d replies, want the two loose agents' (not t1's, not the manager's).\n%s", n, s.dump())
	}
	// A leak to t1 or the manager would answer in the room, where every thread draws: two loose
	// agents are four replies on screen, the chat's two and the room's two, and no more.
	if n := strings.Count(s.text(), heardPrefix+"hold the deploy"); n != 4 {
		t.Errorf("%d replies on screen, want the two loose agents' in the chat and in the room.\n%s", n, s.dump())
	}
}

func TestAnAgentGivenATeamLeavesTheNoTeamChat(t *testing.T) {
	const cols, rows = 200, 40
	s := noTeamFleet(t, cols, rows)
	s.send("/chat none\r")
	s.await(noTeamTitle)
	s.send("@n1 /team backend\r")
	s.await("assigning")
	s.settle()
	s.send("second round\r")
	s.awaitCount(heardPrefix+"second round", 2) // the one loose agent left, in the chat and in the room
	if n := s.heardInChat("second round", cols, rows); n != 1 {
		t.Errorf("the no team chat shows %d replies after n1 was given a team, want the one loose agent's.\n%s", n, s.dump())
	}
}

func TestAHeaderClickFiltersTheRoomAndShiftClickOpensTheChatBelowUntilCtrlWClosesIt(t *testing.T) {
	const cols, rows = 200, 40
	s := noTeamFleet(t, cols, rows)

	// A plain click picks the channel for the room and opens no pane.
	s.click(cols-4, s.header(cols, "no team"))
	s.await("no team ─╮") // the room's title is the channel's now
	if strings.Contains(s.text(), noTeamTitle) {
		t.Errorf("a plain click opened the chat.\n%s", s.dump())
	}

	// Shift-click opens it below the focused pane.
	y := s.header(cols, "no team")
	s.send(sgr(4, "M", cols-4, y) + sgr(4, "m", cols-4, y))
	frame := s.awaitFrame("the chat under the room", func(rows []string) bool { return rowIn(rows, noTeamTitle) >= 0 })
	if room, chat := rowIn(frame, "no team ─╮"), rowIn(frame, noTeamTitle); chat <= room {
		t.Errorf("the chat's box is on row %d, the room's on row %d: it did not open below.\n%s", chat, room, s.dump())
	}

	// One chat per window: asking again only focuses it.
	s.send("/chat none\r")
	s.settle()
	if n := strings.Count(s.text(), noTeamTitle); n != 1 {
		t.Errorf("%d boxes are titled %q, want one.\n%s", n, noTeamTitle, s.dump())
	}
	s.send("\x17") // ⌃W
	s.awaitGone(noTeamTitle)
}

func TestAtManagerInTheNoTeamChatReachesTheManagerAlone(t *testing.T) {
	const cols, rows = 200, 40
	s := noTeamFleet(t, cols, rows)
	s.send("/chat none\r")
	s.await(noTeamTitle)
	s.send("@manager status please\r")
	s.awaitCount(heardPrefix+"status please", 2) // the manager's one reply, in the chat and in the room
	if n := s.heardInChat("status please", cols, rows); n != 1 {
		t.Errorf("the no team chat shows %d replies to @manager, want the manager's alone.\n%s", n, s.dump())
	}
}

func TestTheCursorKeysOnTheNoTeamHeaderOpenItsChat(t *testing.T) {
	const cols, rows = 200, 40
	s := noTeamFleet(t, cols, rows)
	// A plain click leaves the cursor on the header, which is what ⌃Y and ⌃B then open.
	s.click(cols-4, s.header(cols, "no team"))
	s.await("no team ─╮")
	s.send("\x19") // ⌃Y
	s.await(noTeamTitle)
	s.send("\x17")
	s.awaitGone(noTeamTitle)
	s.click(cols-4, s.header(cols, "no team"))
	s.send("\x02") // ⌃B
	s.await(noTeamTitle)
}

func TestNoneIsAnAddressInTheRoomAndReachesTheLooseAgentsAlone(t *testing.T) {
	const cols, rows = 200, 40
	s := noTeamFleet(t, cols, rows)
	s.send("@none roll call\r")
	s.awaitCount(heardPrefix+"roll call", 2) // the two loose agents, in the room; not t1, not the manager
	s.settle()
	if n := strings.Count(s.text(), heardPrefix+"roll call"); n != 2 {
		t.Errorf("%d replies to @none in the room, want the two loose agents' alone.\n%s", n, s.dump())
	}
}

func TestAPlainLineInTheNoTeamChatOfAManagerAloneIsRefusedAndKept(t *testing.T) {
	const cols, rows = 200, 40
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWake(t, cols, rows) // a bare wake: the manager alone
	s.await("no team")
	s.send("/chat none\r")
	s.await(noTeamTitle)
	s.send("anyone there?\r")
	s.await("no agent without a team is running")
	if !strings.Contains(region(s.settle(), chatLeft, cols-sidebarCols, 0, rows), "> anyone there?") {
		t.Errorf("the draft was not kept after the refusal.\n%s", s.dump())
	}
	if strings.Contains(s.text(), heardPrefix+"anyone there?") {
		t.Errorf("the line reached the manager, which the no team chat never writes to.\n%s", s.dump())
	}
	s.send("\x15@manager hello\r") // ⌃U clears the draft; @manager reaches it
	s.awaitCount(heardPrefix+"hello", 2)
}
