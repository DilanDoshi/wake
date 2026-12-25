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

// besideRows is how far apart two boxes in neighbouring columns may sit and still be side by side:
// their tops differ by a row today, and a chat opened below is a pane's height away.
const besideRows = 1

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

	// A plain draft is the team's line and narrows nothing: the title stays the chat's.
	s.send("hold")
	s.settle()
	if strings.Contains(s.text(), chatTitle+" ›") {
		t.Errorf("a plain draft narrowed the chat to a name.\n%s", s.dump())
	}
	s.send("\x7f\x7f\x7f\x7f")
	s.settle()

	// A lone @name narrows the chat inside its team, and ⌃A widens it back.
	s.send("@w1 ")
	s.await(chatTitle + " › @w1")
	s.send("\x01") // ⌃A
	s.awaitGone("› @w1")
	s.send("\x15") // ⌃U: clear the draft
}

func TestAShiftClickOnATeamHeaderOpensItsChatToTheRightAndCtrlBOpensItBelow(t *testing.T) {
	const cols, rows = 200, 40
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, cols, rows)
	teamedFleet(t, s)

	// Shift-click opens it in a new column, beside the room: its box is level with the room's,
	// give or take the row the room's working line takes, not a pane's height under it.
	y := s.header(cols, "backend")
	s.send(sgr(4, "M", cols-4, y) + sgr(4, "m", cols-4, y))
	frame := s.awaitFrame("the chat beside the room", func(rows []string) bool { return rowIn(rows, chatTitle) >= 0 })
	if room, chat := rowIn(frame, "main chat ─"), rowIn(frame, chatTitle); max(chat-room, room-chat) > besideRows {
		t.Errorf("the chat's box is on row %d, the room's on row %d: it did not open beside the room.\n%s", chat, room, s.dump())
	}
	if !strings.Contains(region(frame, chatLeft, cols-sidebarCols, 0, rows), chatTitle) {
		t.Errorf("the chat is not in the second column.\n%s", s.dump())
	}

	// A team has one chat: asking for it again only focuses it.
	s.send("/chat backend\r")
	s.settle()
	if n := strings.Count(s.text(), chatTitle); n != 1 {
		t.Errorf("%d boxes are titled %q, want one chat per team.\n%s", n, chatTitle, s.dump())
	}

	// ⌃W closes the chat and leaves the room; ⌃B, the cursor still on the header, opens it below.
	s.send("\x17")
	s.awaitGone(chatTitle)
	if !strings.Contains(s.text(), "main chat") {
		t.Errorf("the room went with the chat.\n%s", s.dump())
	}
	s.send("\x02") // ⌃B
	frame = s.awaitFrame("the chat under the room", func(rows []string) bool { return rowIn(rows, chatTitle) >= 0 })
	if room, chat := rowIn(frame, "main chat ─"), rowIn(frame, chatTitle); chat <= room {
		t.Errorf("the chat's box is on row %d, the room's on row %d: ⌃B did not open it below.\n%s", chat, room, s.dump())
	}
}

// A Ctrl-click, which cmux and Terminal.app report as SGR button 0 plus bit 16 (live-testing.md §4),
// opens the chat the way a Shift-click does, and so does both held (bit 20). Terminal.app sends the press
// of either twice before the one release, and that opens it once.
func TestACtrlClickOnATeamHeaderOpensItsChatToTheRight(t *testing.T) {
	const cols, rows = 200, 40
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, cols, rows)
	teamedFleet(t, s)

	for _, held := range []struct {
		name          string
		bits, presses int
	}{{"Ctrl", 16, 1}, {"Ctrl, press doubled", 16, 2}, {"Ctrl+Shift, press doubled", 20, 2}} {
		y := s.header(cols, "backend")
		s.send(strings.Repeat(sgr(held.bits, "M", cols-4, y), held.presses) + sgr(held.bits, "m", cols-4, y))
		frame := s.awaitFrame("the chat beside the room after a "+held.name+" click", func(rows []string) bool { return rowIn(rows, chatTitle) >= 0 })
		if room, chat := rowIn(frame, "main chat ─"), rowIn(frame, chatTitle); max(chat-room, room-chat) > besideRows {
			t.Errorf("%s: the chat's box is on row %d, the room's on row %d: it did not open beside the room.\n%s", held.name, chat, room, s.dump())
		}
		if n := strings.Count(strings.Join(s.settle(), "\n"), chatTitle); n != 1 {
			t.Errorf("%s: %d boxes are titled %q, want the one chat.\n%s", held.name, n, chatTitle, s.dump())
		}
		s.send("\x17") // ⌃W
		s.awaitGone(chatTitle)
		if !strings.Contains(s.text(), "main chat ─") {
			t.Errorf("%s: the room is no longer titled for all: a click filtered it.\n%s", held.name, s.dump())
		}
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

// heard is how many replies of a scripted agent that heard text are on screen inside the chat.
func (s *screen) heardInChat(text string, cols, rows int) int {
	return strings.Count(region(s.settle(), chatLeft, cols-sidebarCols, 0, rows-2), heardPrefix+text)
}

func TestAHeaderClickNeverChangesAChatAndATeamMemberAddedIsInIt(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)

	// A click on the other team's header filters the room - and gives it the keys, so
	// they go back to the chat with ⇧→ - and leaves the chat alone.
	s.click(cols-4, s.header(cols, "frontend"))
	s.await("frontend ─") // the room's title is the channel's now
	s.send("\x1b[1;2C")   // ⇧→
	s.send("everyone check in\r")
	s.awaitCount(heardPrefix+"everyone check in", 2) // the chat only: the room shows frontend's thread
	if n := s.heardInChat("everyone check in", cols, rows); n != 2 || !strings.Contains(s.text(), chatTitle) {
		t.Errorf("the chat shows %d replies (and its title %v) after a click on frontend, want its two members' and its title.\n%s",
			n, strings.Contains(s.text(), chatTitle), s.dump())
	}

	// A new agent put on the team is in the chat and is written to by it. It is started from
	// main chat, so it starts with no team (newinchatscreen_unix_test.go has the chat's own
	// /new), and /team puts it on backend from the chat.
	s.send("\x1b[1;2D") // ⇧←: the keys to main chat
	s.send("/new w4\r")
	s.await("@w4 started")
	s.send("\x1b[1;2C") // ⇧→: back to the chat
	s.send("@w4 /team backend\r")
	s.await("assigning")
	s.settle()
	s.send("second round\r")
	s.awaitCount(heardPrefix+"second round", 3) // w1, w2 and w4, in the chat alone
	if n := s.heardInChat("second round", cols, rows); n != 3 {
		t.Errorf("the chat shows %d replies to the second round, want w1's, w2's and w4's.\n%s", n, s.dump())
	}
}

func TestAnAtNameLineInATeamChatReachesThatAgentAlone(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)
	s.send("@w2 only you\r")
	s.awaitCount(heardPrefix+"only you", 2) // one reply, in the chat and in the room
	if n := s.heardInChat("only you", cols, rows); n != 1 {
		t.Errorf("%d replies to an @w2 line in the chat, want w2's alone.\n%s", n, s.dump())
	}
}

func TestATeamNobodyIsRunningOnRefusesAPlainLineAndKeepsTheDraft(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)
	s.send("/park @backend\r")
	s.awaitFrame("both members parked", func(rows []string) bool {
		return strings.Count(strings.Join(rows, "\n"), "▪ w") >= 2
	})
	s.send("anyone there?")
	s.send("\r")
	s.await("no one on @backend is running")
	if !strings.Contains(region(s.settle(), chatLeft, cols-sidebarCols, 0, rows), "> anyone there?") {
		t.Errorf("the draft was not kept after the refusal.\n%s", s.dump())
	}
	if strings.Contains(s.text(), heardPrefix+"anyone there?") {
		t.Errorf("the line reached an agent - the manager - although the team is empty.\n%s", s.dump())
	}
}

func TestATeamChatInAOneColumnWindowReplacesThePaneShownAndShiftArrowsReachIt(t *testing.T) {
	const cols, rows = 100, 30
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, cols, rows)
	teamedFleet(t, s)
	s.send("/chat backend\r")
	s.await(chatTitle)
	if strings.Contains(s.text(), "main chat ─") {
		t.Errorf("the room is drawn beside the chat in a window that carries one column.\n%s", s.dump())
	}
	s.send("\x1b[1;2D") // ⇧←
	s.awaitGone(chatTitle)
	s.await("main chat")
	s.send("\x1b[1;2C") // ⇧→
	s.await(chatTitle)
}

func TestATeamChatIsNotRestoredWhenTheFleetReopens(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)
	s.send("hold on\r")
	s.awaitCount(heardPrefix+"hold on", 4)
	s.send("\x11")
	s.await("park all & quit")
	s.send("\x11")
	s.await("Parking")

	again := startWake(t, cols, rows)
	again.await("main chat")
	again.settle()
	if strings.Contains(again.text(), chatTitle) {
		t.Errorf("a reopened fleet drew the team chat that was open when it was left.\n%s", again.dump())
	}
}
