package ui

// A team chat: a pane that is the group chat locked to one team, opened from the
// roster's team header. Its content is what the room shows under that team's
// channel; its composer, working line and title are its own.

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
)

// backendChat is the room over channelSessions with the backend team's chat open
// in a new column and holding the keys.
func backendChat(t *testing.T) App {
	t.Helper()
	a := channelRoom(t)
	return a.openInNewPane(teamChatID("backend"), "backend")
}

// chatText is everything drawn inside a pane's rectangle of the frame.
func chatText(t *testing.T, a App, id string) string {
	t.Helper()
	x, y, w, h, ok := a.paneRect(id)
	if !ok {
		t.Fatalf("pane %q is not on screen (columns %q)", id, tops(a))
	}
	return textIn(screen(a), x, x+w, y, y+h)
}

// ctrl is a control key delivered the way Bubble Tea does.
func ctrl(a App, k tea.KeyType) App {
	a, _ = pressKey(a, tea.KeyMsg{Type: k})
	return a
}

func TestATeamChatOpensInANewColumnAndTakesTheKeys(t *testing.T) {
	a := backendChat(t)
	id := teamChatID("backend")
	if want := []string{"", id}; !slices.Equal(tops(a), want) {
		t.Fatalf("columns %q, want %q", tops(a), want)
	}
	if a.focus != id {
		t.Errorf("focus %q, want the team chat %q", a.focus, id)
	}
	if !a.inRoom() {
		t.Error("a team chat holding the keys is a room, as far as composing goes")
	}
	if _, held := a.teamChats[id]; !held {
		t.Errorf("no room is held for %q", id)
	}
	if _, dm := a.dms[id]; dm {
		t.Errorf("a team chat is no conversation, but dms holds one for %q", id)
	}
}

func TestATeamChatShowsTheTeamsChannelAndNothingElse(t *testing.T) {
	a := backendChat(t)
	chat := chatText(t, a, teamChatID("backend"))
	for _, want := range []string{"sydney migrations green", "thea api rebased", "manager coordinating"} {
		if !strings.Contains(chat, want) {
			t.Errorf("the backend chat lacks %q (a member's, or the manager's seat):\n%s", want, chat)
		}
	}
	for _, leaked := range []string{"delta bundle building", "iris reading docs"} {
		if strings.Contains(chat, leaked) {
			t.Errorf("the backend chat shows %q, which is not on the team:\n%s", leaked, chat)
		}
	}
	// The left room is still everything, which is what makes the check above able to fail.
	if room := chatText(t, a, ""); !strings.Contains(room, "delta bundle building") {
		t.Errorf("the left room lost delta's line:\n%s", room)
	}
}

func TestATeamChatIsTitledForItsTeamAndHasNoLogoBanner(t *testing.T) {
	a := backendChat(t)
	chat := chatText(t, a, teamChatID("backend"))
	if !strings.Contains(chat, "group chat · backend") {
		t.Errorf("the team chat's composer is not titled for its team:\n%s", chat)
	}
	if strings.Contains(chat, "Wake") {
		t.Errorf("the team chat draws the room's logo banner:\n%s", chat)
	}
	if !strings.Contains(chatText(t, a, ""), "Wake") {
		t.Error("the left room lost its banner")
	}
}

func TestOpeningATeamChatThatIsOpenOnlyFocusesIt(t *testing.T) {
	a := backendChat(t)
	id := teamChatID("backend")
	a = a.showRoom()
	if a.focus != "" {
		t.Fatalf("setup: focus %q, want the room", a.focus)
	}
	a = a.openInNewPane(id, "backend")
	if want := []string{"", id}; !slices.Equal(tops(a), want) {
		t.Errorf("columns %q after opening it twice, want one team chat %q", tops(a), want)
	}
	if a.focus != id {
		t.Errorf("focus %q, want the open team chat %q", a.focus, id)
	}
}

func TestEachTeamHasItsOwnChat(t *testing.T) {
	a := backendChat(t).openInNewPane(teamChatID("frontend"), "frontend")
	if want := []string{"", teamChatID("backend"), teamChatID("frontend")}; !slices.Equal(tops(a), want) {
		t.Fatalf("columns %q, want %q", tops(a), want)
	}
	front := chatText(t, a, teamChatID("frontend"))
	if !strings.Contains(front, "delta bundle building") || strings.Contains(front, "sydney migrations green") {
		t.Errorf("the frontend chat is not the frontend team's:\n%s", front)
	}
	if !strings.Contains(front, "group chat · frontend") {
		t.Errorf("the frontend chat is not titled for it:\n%s", front)
	}
}

func TestATeamWithNoHeaderOpensNoChat(t *testing.T) {
	a := channelRoom(t).openInNewPane(teamChatID("nosuchteam"), "nosuchteam")
	if want := []string{""}; !slices.Equal(tops(a), want) {
		t.Errorf("columns %q, want only the room: a team nobody is on has no chat to open", tops(a))
	}
	if a.focus != "" {
		t.Errorf("focus %q, want the room", a.focus)
	}
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "nosuchteam") {
		t.Errorf("notice %+v, want one naming the team it could not open", n)
	}
}

func TestCtrlWClosesATeamChatAndLeavesTheRoom(t *testing.T) {
	a := backendChat(t)
	if len(a.teamChats) != 1 {
		t.Fatalf("setup: %d team chats held, want 1", len(a.teamChats))
	}
	a = ctrl(a, tea.KeyCtrlW)
	if want := []string{""}; !slices.Equal(tops(a), want) {
		t.Fatalf("columns %q after ⌃W, want only the room", tops(a))
	}
	if a.focus != "" {
		t.Errorf("focus %q, want the room: the keys go to what takes the space", a.focus)
	}
	if len(a.teamChats) != 0 {
		t.Errorf("a closed team chat still holds %d room(s)", len(a.teamChats))
	}
	if len(a.dms) != 0 {
		t.Errorf("closing a team chat left %d conversation(s) in dms", len(a.dms))
	}
	if a.grid.Has(teamChatID("backend")) {
		t.Error("the closed team chat is still in the grid")
	}
}

func TestCtrlWOnTheRoomStillRefuses(t *testing.T) {
	a := backendChat(t).showRoom()
	a = ctrl(a, tea.KeyCtrlW)
	if want := []string{"", teamChatID("backend")}; !slices.Equal(tops(a), want) {
		t.Errorf("columns %q, ⌃W on the room closed something", tops(a))
	}
}
