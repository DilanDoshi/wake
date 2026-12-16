package ui

// A modified click on a team's header - Shift, Ctrl, or both - opens that team's
// chat in a new column, as a click on an agent's row opens one: below stays
// reachable by ⌃B and by dragging the header onto a pane's lower half. An agent's
// row is unchanged (its Shift-click opens below, Ctrl is not read).

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
)

// modifiers are the held keys a terminal that delivers them reports on a left press.
var modifiers = []struct {
	name string
	set  func(*tea.MouseMsg)
}{
	{"Shift", func(m *tea.MouseMsg) { m.Shift = true }},
	{"Ctrl", func(m *tea.MouseMsg) { m.Ctrl = true }},
	{"Ctrl+Shift", func(m *tea.MouseMsg) { m.Ctrl, m.Shift = true, true }},
}

// clickHeaderWith presses and releases the left button on a team's header with
// the modifiers given.
func clickHeaderWith(t testing.TB, a App, team string, mod func(*tea.MouseMsg)) App {
	t.Helper()
	x, y := sidebarX(a), rowOfHeader(t, a, team)
	press := pressAt(x, y)
	mod(&press)
	a, _ = a.mouse(press)
	a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x, Y: y})
	return a
}

func TestAModifiedClickOnATeamHeaderOpensItsChatInANewColumn(t *testing.T) {
	for _, m := range modifiers {
		t.Run(m.name, func(t *testing.T) {
			a := channelRoom(t)
			chat := teamChatID("backend")
			a = clickHeaderWith(t, a, "backend", m.set)
			if want := []string{"", chat}; !slices.Equal(tops(a), want) || a.grid.Cols[0].Bottom != "" {
				t.Fatalf("columns %+v, want the room and a new column holding the chat, nothing below the room", a.grid.Cols)
			}
			if a.focus != chat {
				t.Errorf("focus %q, want the chat that was opened", a.focus)
			}
			if a.room.channel == "backend" {
				t.Error("a modified click also picked the channel: only a plain click filters the room")
			}
		})
	}
}

// A new column never has a "below" to be refused, so a click from a lower pane
// opens where it does from the top.
func TestAModifiedClickOnATeamHeaderFromALowerPaneIsNotRefused(t *testing.T) {
	for _, m := range modifiers {
		t.Run(m.name, func(t *testing.T) {
			a := channelRoom(t).openBelow("s3", "delta") // s3 is the lower pane and holds the keys
			a = clickHeaderWith(t, a, "backend", m.set)
			if !a.grid.Has(teamChatID("backend")) {
				t.Fatalf("columns %+v, want the chat opened", a.grid.Cols)
			}
			if n, ok := notice.Latest(); ok && strings.Contains(n.String(), noRowBelow) {
				t.Errorf("a modified click on a header was refused as an open below: %q", n.String())
			}
		})
	}
}

// openInNewPane is the placement, not ⌃Y's: in a window that carries one column the
// chat takes the place of the conversation on screen, as a click on a row does.
func TestAModifiedClickOnATeamHeaderInAOneColumnWindowReplacesTheConversationShown(t *testing.T) {
	for _, m := range modifiers {
		t.Run(m.name, func(t *testing.T) {
			a := settle(channelRoom(t).withSize(110, 30)).openDMWith("s3", "delta")
			if a.layout.Capacity() != 1 || !slices.Equal(a.drawn(), []string{"s3"}) {
				t.Fatalf("setup: capacity %d, drawn %q, want one column showing delta", a.layout.Capacity(), a.drawn())
			}
			a = clickHeaderWith(t, a, "backend", m.set)
			if got := a.drawn(); !slices.Equal(got, []string{teamChatID("backend")}) || a.grid.Has("s3") {
				t.Errorf("drawn %q columns %+v, want the chat where delta was, and delta gone", got, a.grid.Cols)
			}
		})
	}
}

// ...and in a wide window it goes to the grid's right end, next to the sidebar,
// whichever column holds the keys.
func TestAModifiedClickOnATeamHeaderAppendsAtTheRightEndWhateverColumnHoldsTheKeys(t *testing.T) {
	for _, m := range modifiers {
		t.Run(m.name, func(t *testing.T) {
			a := channelRoom(t).openInNewPane("s1", "sydney").openInNewPane("s3", "delta").refocus("s1")
			a = clickHeaderWith(t, a, "backend", m.set)
			if want := []string{"", "s1", "s3", teamChatID("backend")}; !slices.Equal(tops(a), want) {
				t.Errorf("columns %q, want the chat after the last column and not beside the focused s1", tops(a))
			}
		})
	}
}

func TestAModifiedClickOnATeamHeaderWhoseChatIsOpenOnlyFocusesIt(t *testing.T) {
	for _, m := range modifiers {
		t.Run(m.name, func(t *testing.T) {
			id := teamChatID("backend")
			a := channelRoom(t).openInNewPane(id, "backend").refocus("")
			was := tops(a)
			a = clickHeaderWith(t, a, "backend", m.set)
			if a.focus != id || !slices.Equal(tops(a), was) || len(a.teamChats) != 1 {
				t.Errorf("focus %q columns %q chats %d, want the open chat focused and nothing added", a.focus, tops(a), len(a.teamChats))
			}
		})
	}
}

// A modifier held through a drag changes nothing: the drag is the gesture, and its
// lower half still opens below.
func TestAModifiedDragOfATeamHeaderIsAnOrdinaryDrag(t *testing.T) {
	for _, m := range modifiers {
		t.Run(m.name, func(t *testing.T) {
			a := channelRoom(t)
			x, y := sidebarX(a), rowOfHeader(t, a, "backend")
			press := pressAt(x, y)
			m.set(&press)
			a, _ = a.mouse(press)
			a = motionTo(a, x-dragSlop-1, y)
			a = motionTo(a, 60, bottomHalf(a))
			a = letGoAt(a, 60, bottomHalf(a))
			if got := a.grid.Cols[0]; got.Top != "" || got.Bottom != teamChatID("backend") {
				t.Errorf("column 0 is %+v, want the room over the backend chat", got)
			}
		})
	}
}

// An agent's row does not read Ctrl: its click is the plain click, whatever the
// terminal reports beside it.
func TestACtrlClickOnAnAgentRowIsAPlainClick(t *testing.T) {
	plain, ctrl := dragFleet(t), dragFleet(t)
	x, y := sidebarX(plain), rowOfAgent(t, plain, "s3")
	plain, _ = click(plain, x, y)
	press := pressAt(x, y)
	press.Ctrl = true
	ctrl, _ = ctrl.mouse(press)
	ctrl, _ = ctrl.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x, Y: y})
	if !slices.Equal(tops(ctrl), tops(plain)) || ctrl.focus != plain.focus || ctrl.grid.Cols[len(ctrl.grid.Cols)-1].Bottom != "" {
		t.Errorf("a Ctrl-click left columns %+v focus %q, the plain click %+v focus %q", ctrl.grid.Cols, ctrl.focus, plain.grid.Cols, plain.focus)
	}
}

// Terminal.app reports a Ctrl-click, and a Ctrl+Shift-click, as the press twice and one
// release (`<16;x;y M`, `<16;x;y M`, `<16;x;y m`): to the multi-click counter a double
// click, to the drag one gesture. It must do what the click does once.
func doubledClickAt(t testing.TB, a App, x, y int, mod func(*tea.MouseMsg)) App {
	t.Helper()
	press := pressAt(x, y)
	mod(&press)
	a, _ = a.mouse(press)
	a, _ = a.mouse(press)
	if a.clicks.n != 2 {
		t.Fatalf("setup: two presses on one cell counted %d, want a double click for the test to mean anything", a.clicks.n)
	}
	a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x, Y: y})
	return a
}

func TestADoubledPressOnATeamHeaderOpensItsChatOnce(t *testing.T) {
	for _, m := range modifiers {
		t.Run(m.name, func(t *testing.T) {
			a := channelRoom(t)
			chat := teamChatID("backend")
			a = doubledClickAt(t, a, sidebarX(a), rowOfHeader(t, a, "backend"), m.set)
			if want := []string{"", chat}; !slices.Equal(tops(a), want) || a.grid.Cols[0].Bottom != "" || len(a.teamChats) != 1 {
				t.Errorf("columns %+v with %d chats, want the one chat in one new column", a.grid.Cols, len(a.teamChats))
			}
			if a.focus != chat || a.room.channel == "backend" {
				t.Errorf("focus %q, room channel %q: want the chat focused and the room unfiltered", a.focus, a.room.channel)
			}
			if a.dragged.id != "" || a.selecting || !a.sel.empty() {
				t.Errorf("a drag %q, selecting %v, selection %+v are left after the release", a.dragged.id, a.selecting, a.sel)
			}
		})
	}
}

// An agent's row on the same report: Ctrl is the plain click and Ctrl+Shift opens below,
// each once, and exactly what the click reported once does.
func TestADoubledPressOnAnAgentRowDoesWhatTheSingleClickDoes(t *testing.T) {
	for _, m := range modifiers[1:] { // Ctrl and Ctrl+Shift: the two Terminal.app doubles
		t.Run(m.name, func(t *testing.T) {
			once, twice := dragFleet(t), dragFleet(t)
			x, y := sidebarX(once), rowOfAgent(t, once, "s3")
			press := pressAt(x, y)
			m.set(&press)
			once, _ = once.mouse(press)
			once, _ = once.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x, Y: y})
			twice = doubledClickAt(t, twice, x, y, m.set)
			if !slices.Equal(tops(twice), tops(once)) || twice.focus != once.focus || len(twice.grid.Cols) != len(once.grid.Cols) {
				t.Errorf("a doubled press left columns %+v focus %q, the single click %+v focus %q", twice.grid.Cols, twice.focus, once.grid.Cols, once.focus)
			}
			if twice.dragged.id != "" || twice.selecting || !twice.sel.empty() {
				t.Errorf("a drag %q, selecting %v, selection %+v are left after the release", twice.dragged.id, twice.selecting, twice.sel)
			}
		})
	}
}
