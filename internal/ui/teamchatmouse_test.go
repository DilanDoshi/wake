package ui

// A team chat is a pane like any other under the pointer: it takes the keys on a
// click, scrolls on the wheel, selects its own lines and takes typing in its own box.

import (
	"fmt"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
)

// chatWithHistory is the backend chat over a room that has said far more than a pane holds.
func chatWithHistory(t *testing.T) App {
	t.Helper()
	a := channelRoom(t)
	for i := range 80 {
		a = a.applyFrame(frameText("s1", fmt.Sprintf("sydney step %d of the migration", i)))
	}
	return a.openInNewPane(teamChatID("backend"), "backend")
}

func chatWheel(a App, x, y int, up bool) App {
	button := tea.MouseButtonWheelDown
	if up {
		button = tea.MouseButtonWheelUp
	}
	a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionPress, Button: button, X: x, Y: y})
	return a
}

func TestTheWheelOverATeamChatScrollsThatChatAndNotTheRoom(t *testing.T) {
	a := chatWithHistory(t)
	id := teamChatID("backend")
	x, y, _, _, _ := a.paneRect(id)
	chatAt, roomAt := a.roomAt(id).tr.scroll, a.room.tr.scroll
	a = chatWheel(a, x+3, y+3, true)
	if a.roomAt(id).tr.scroll >= chatAt {
		t.Errorf("the chat's scroll is %d after a wheel up, was %d", a.roomAt(id).tr.scroll, chatAt)
	}
	if a.room.tr.scroll != roomAt {
		t.Errorf("the wheel over the chat moved the left room (%d, was %d)", a.room.tr.scroll, roomAt)
	}
}

func TestAClickInATeamChatGivesItTheKeysAndTypingGoesToItsOwnBox(t *testing.T) {
	a := chatWithHistory(t).showRoom()
	id := teamChatID("backend")
	x, y, _, _, _ := a.paneRect(id)
	a, _ = click(a, x+3, y+3)
	if a.focus != id {
		t.Fatalf("a click in the team chat left the keys on %q", a.focus)
	}
	a = a.withDraft("hello team")
	if got := a.roomAt(id).Composer().Value(); got != "hello team" {
		t.Errorf("the chat's box holds %q, want what was typed", got)
	}
	if got := a.room.Composer().Value(); got != "" {
		t.Errorf("the room's box took the typing: %q", got)
	}
}

func TestADragInATeamChatSelectsItsOwnLinesAndCopies(t *testing.T) {
	a := chatWithHistory(t)
	id := teamChatID("backend")
	x, y, _, _, _ := a.paneRect(id)
	a, cmd := drag(a, x+1, x+12, y+2)
	if a.sel.empty() || a.sel.pane != id {
		t.Fatalf("selection %+v, want one in the team chat %q", a.sel, id)
	}
	if cmd == nil {
		t.Error("a drag across the chat produced no copy")
	}
}

func TestAFleetReportKeepsAChatsSelectionUnlessItsMembersChanged(t *testing.T) {
	a := chatWithHistory(t)
	id := teamChatID("backend")
	x, y, _, _, _ := a.paneRect(id)
	a, _ = drag(a, x+1, x+12, y+2)
	if a.sel.pane != id {
		t.Fatalf("setup: selection %+v, want one in the chat", a.sel)
	}
	if same := a.applyStatus(channelReport(channelSessions()...)); same.sel.empty() || same.sel.pane != id {
		t.Errorf("a report that changed nobody cleared the chat's selection: %+v", same.sel)
	}
	joined := channelSessions()
	joined[3].Team = "backend" // iris joins: the chat is drawn again and its lines move
	if changed := a.applyStatus(channelReport(joined...)); !changed.sel.empty() {
		t.Errorf("a member joined and re-drew the chat, but a selection is left on its old lines: %+v", changed.sel)
	}
}

// Restored history sits above the live lines, and a later batch of it lands above
// that: the lines under it move, and a selection on them has to move with them.
func TestAHistoryMergeMovesATeamChatsSelectionWithItsLines(t *testing.T) {
	// A turn is restored as public only when two transcripts prove it was a broadcast,
	// so each batch is a pair: the same opener in two members' files.
	restore := func(a App, at time.Time, text string) App {
		for _, batch := range [][]core.Event{
			{opener("s1", at), heard("s1", text, at.Add(time.Second))},
			{opener("s2", at.Add(80*time.Millisecond))},
		} {
			a = a.eachRoom(func(r Room) Room { return r.Before(roomHistoryLines(batch, base.Add(100*time.Hour), named)) })
		}
		return a
	}
	a := chatWithHistory(t)
	id := teamChatID("backend")
	a = restore(a, base, "restored sydney")
	a = a.withRoomAt(id, a.roomAt(id).ScrollUp(100000)) // to the oldest line
	x, y, _, _, _ := a.paneRect(id)
	a, _ = drag(a, x+1, x+12, y+2)
	if a.sel.empty() || a.sel.pane != id {
		t.Fatalf("setup: selection %+v, want one in the chat", a.sel)
	}
	before := a.sel.anchor.line
	a = restore(a, base.Add(time.Hour), "restored sydney later")
	if a.sel.empty() {
		t.Fatalf("a history merge cleared the chat's selection although its lines only moved")
	}
	// History is numbered up from the live tail, which a merge leaves where it is: a
	// line restored between the selection and the tail moves the selection up in number.
	if a.sel.anchor.line >= before {
		t.Errorf("the selection stayed on line %d while a line was restored below it: it now marks other words", before)
	}
}

func TestClosingATeamChatDropsASelectionAnchoredInIt(t *testing.T) {
	a := chatWithHistory(t)
	id := teamChatID("backend")
	x, y, _, _, _ := a.paneRect(id)
	a, _ = drag(a, x+1, x+12, y+2)
	if a.sel.pane != id {
		t.Fatalf("setup: selection %+v, want one in the chat", a.sel)
	}
	a = ctrl(a, tea.KeyCtrlW)
	if a.sel.pane == id || !a.sel.empty() {
		t.Errorf("the closed chat still holds a selection: %+v", a.sel)
	}
	// And the pointer moving afterwards must not read a pane that is gone.
	a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x + 5, Y: y + 3})
}

func TestAClickInATeamChatReadsNoConversation(t *testing.T) {
	a := chatWithHistory(t).showRoom()
	id := teamChatID("backend")
	x, y, _, _, _ := a.paneRect(id)
	a, _ = click(a, x+3, y+3)
	if a.focus != id || a.fleet.Focused() != "" {
		t.Errorf("focus %q and the fleet reads %q, want the chat and no conversation", a.focus, a.fleet.Focused())
	}
}
