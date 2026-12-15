package ui

// The ways a team chat is opened from the roster's team header: the drag, a
// Shift-click, the keys the cursor's agent opens by, and /chat.

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// rowOfHeader is the screen row of a team's header in the sidebar.
func rowOfHeader(t testing.TB, a App, team string) int {
	t.Helper()
	for y := range a.paneHeight() {
		if spot, ok := a.clickedRow(y); ok && spot.header == team {
			return y
		}
	}
	t.Fatalf("no roster row is the %s header", team)
	return 0
}

// pullHeader grabs a team's header and moves it to a cell, past the slop first.
func pullHeader(t testing.TB, a App, team string, x, y int) App {
	t.Helper()
	a, _ = a.mouse(pressAt(sidebarX(a), rowOfHeader(t, a, team)))
	a = motionTo(a, sidebarX(a)-dragSlop-1, a.dragged.y0)
	return motionTo(a, x, y)
}

func TestDraggingATeamHeaderOntoThePanesOpensItsChatInANewColumn(t *testing.T) {
	a := channelRoom(t)
	a = pullHeader(t, a, "backend", 60, topHalf())
	if !a.dragged.live || a.dragged.id != teamChatID("backend") {
		t.Fatalf("the press armed %+v, want a live drag of the backend chat", a.dragged)
	}
	a = letGoAt(a, 60, topHalf())
	if want := []string{"", teamChatID("backend")}; !slices.Equal(tops(a), want) {
		t.Fatalf("columns %q after the drop, want %q", tops(a), want)
	}
	if a.focus != teamChatID("backend") {
		t.Errorf("focus %q, want the chat that was dropped", a.focus)
	}
	if a.roster.Header != "backend" || a.roster.Selected != "" {
		t.Errorf("the sidebar's cursor is %+v after the drop, want it on the backend header and on no agent", a.roster)
	}
}

func TestDroppingATeamHeaderOnAPanesLowerHalfOpensItsChatBelow(t *testing.T) {
	a := channelRoom(t)
	a = pullHeader(t, a, "backend", 60, bottomHalf(a))
	a = letGoAt(a, 60, bottomHalf(a))
	if got := a.grid.Cols[0]; got.Top != "" || got.Bottom != teamChatID("backend") {
		t.Errorf("column 0 is %+v, want the room over the backend chat", got)
	}
}

func TestADraggedTeamHeaderIsATagAtThePointerAndItsDropIsOutlined(t *testing.T) {
	a := channelRoom(t)
	a = pullHeader(t, a, "backend", 60, 12)
	if len(a.dragged.outline) == 0 {
		t.Fatal("the drag drew no outline for where the chat will open")
	}
	frame := stripANSI(a.View())
	row := []rune(strings.Split(frame, "\n")[12])
	if got := string(row[61:70]); got != " backend " { // one cell right of the pointer at x=60
		t.Errorf("the tag at the pointer is %q, want the team's name: %q", got, string(row))
	}
}

func TestAClickOnATeamHeaderStillFiltersTheLeftRoomAndOpensNoChat(t *testing.T) {
	a := channelRoom(t)
	a, _ = click(a, sidebarX(a), rowOfHeader(t, a, "backend"))
	if a.room.channel != "backend" {
		t.Errorf("the left room's channel is %q, want the click to pick backend", a.room.channel)
	}
	if want := []string{""}; !slices.Equal(tops(a), want) || len(a.teamChats) != 0 {
		t.Errorf("a plain click opened a chat: columns %q", tops(a))
	}
}

func TestADragOfTheAllHeaderIsNoTeamChatDrag(t *testing.T) {
	a := channelRoom(t)
	allRow := -1
	for y := range a.paneHeight() {
		if spot, ok := a.clickedRow(y); ok && spot.header == "all" {
			allRow = y
		}
	}
	if allRow < 0 {
		t.Fatal("no all header row to press: the test would assert nothing")
	}
	a, _ = a.mouse(pressAt(sidebarX(a), allRow))
	if a.dragged.id != "" {
		t.Errorf("pressing all armed a drag of %q", a.dragged.id)
	}
}

func TestEscCancelsATeamHeaderDragAndOpensNothing(t *testing.T) {
	a := pullHeader(t, channelRoom(t), "backend", 60, topHalf())
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	a = letGoAt(a, 60, topHalf())
	if want := []string{""}; !slices.Equal(tops(a), want) {
		t.Errorf("columns %q after esc, want only the room", tops(a))
	}
}

func TestShiftClickOnATeamHeaderOpensItsChatBelowTheFocusedPane(t *testing.T) {
	a := channelRoom(t)
	y := rowOfHeader(t, a, "backend")
	press := pressAt(sidebarX(a), y)
	press.Shift = true
	a, _ = a.mouse(press)
	a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: sidebarX(a), Y: y})
	if got := a.grid.Cols[0]; got.Top != "" || got.Bottom != teamChatID("backend") {
		t.Errorf("column 0 is %+v, want the room over the backend chat", got)
	}
}

func TestCtrlYAndCtrlBOnATeamHeaderOpenItsChat(t *testing.T) {
	onHeader := func() App {
		a := channelRoom(t)
		a.roster = Roster{Header: "backend"}
		return a
	}
	right := ctrl(onHeader(), tea.KeyCtrlY)
	if want := []string{"", teamChatID("backend")}; !slices.Equal(tops(right), want) || right.focus != teamChatID("backend") {
		t.Errorf("⌃Y: columns %q focus %q, want a new column holding the chat", tops(right), right.focus)
	}
	below := ctrl(onHeader(), tea.KeyCtrlB)
	if got := below.grid.Cols[0]; got.Bottom != teamChatID("backend") {
		t.Errorf("⌃B: column 0 is %+v, want the chat under the room", got)
	}
}

func TestCtrlDOnATeamHeaderOpensItsChatInTheFocusedPane(t *testing.T) {
	a := channelRoom(t).openInNewPane("s3", "delta")
	a.roster = Roster{Header: "backend"}
	a = ctrl(a, tea.KeyCtrlD)
	if want := []string{"", teamChatID("backend")}; !slices.Equal(tops(a), want) {
		t.Errorf("columns %q after ⌃D, want the chat in delta's slot", tops(a))
	}
	if _, held := a.dms["s3"]; !held {
		t.Error("delta's conversation was thrown away rather than left off screen")
	}
}

func TestReturnOnAnOpenTeamChatsHeaderDoesNotSendTheKeysBackToTheRoom(t *testing.T) {
	a := backendChat(t)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if a.focus != teamChatID("backend") {
		t.Errorf("↵ in an empty team chat moved the keys to %q", a.focus)
	}
	if a.room.channel != "" {
		t.Errorf("↵ filtered the left room to %q", a.room.channel)
	}
}

// chatted submits a draft and delivers the message its command returns, as the loop does.
func chatted(t *testing.T, a App, draft string) App {
	t.Helper()
	a, cmd := keyed(a.withDraft(draft), tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		return a
	}
	if msg, ok := cmd().(openChatMsg); ok {
		m, _ := a.Update(msg)
		return m.(App)
	}
	return a
}

func TestSlashChatOpensATeamChatWithOrWithoutTheAt(t *testing.T) {
	for _, draft := range []string{"/chat backend", "/chat @backend"} {
		a := chatted(t, channelRoom(t), draft)
		if want := []string{"", teamChatID("backend")}; !slices.Equal(tops(a), want) || a.focus != teamChatID("backend") {
			t.Errorf("%q: columns %q focus %q, want a new column holding the chat", draft, tops(a), a.focus)
		}
		if a.room.composer.Value() != "" {
			t.Errorf("%q left %q in the room's draft", draft, a.room.composer.Value())
		}
	}
}

func TestSlashChatOnAnOpenChatFocusesItAndAskedWrongSaysSo(t *testing.T) {
	a := backendChat(t).showRoom()
	if got := chatted(t, a, "/chat backend"); got.focus != teamChatID("backend") || len(tops(got)) != 2 {
		t.Errorf("/chat on an open chat: focus %q columns %q, want it focused and not opened twice", got.focus, tops(got))
	}
	for draft, want := range map[string]string{
		"/chat nosuchteam": "nosuchteam",
		"/chat":            "/chat <team|none>",
	} {
		if got := chatted(t, channelRoom(t), draft); len(tops(got)) != 1 {
			t.Errorf("%q opened a column", draft)
		}
		if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, want) {
			t.Errorf("%q: notice %q, want one naming %q", draft, n.Text, want)
		}
	}
}

func TestADragOfAHeaderWhoseTeamLeftBeforeTheDropOpensNothing(t *testing.T) {
	a := pullHeader(t, channelRoom(t), "backend", 60, topHalf())
	// Nobody is on backend now, and the daemon no longer lists the team.
	a = a.applyStatus(&rpc.Status{Running: true, Teams: []string{"frontend"}, Sessions: channelSessions()[2:]})
	a = letGoAt(a, 60, topHalf())
	if want := []string{""}; !slices.Equal(tops(a), want) || len(a.teamChats) != 0 {
		t.Errorf("columns %q and %d chats after the team left, want only the room", tops(a), len(a.teamChats))
	}
}

func TestCtrlDOnTheAllHeaderStillOpensTheFirstAgent(t *testing.T) {
	a := channelRoom(t)
	a.roster = Roster{Header: core.BroadcastName}
	a = ctrl(a, tea.KeyCtrlD)
	if _, chat := teamChatTeam(a.focus); chat || a.focus == "" || len(a.teamChats) != 0 {
		t.Errorf("⌃D on all left focus %q with %d chats, want the first agent's conversation as before", a.focus, len(a.teamChats))
	}
}
