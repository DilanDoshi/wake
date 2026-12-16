package ui

// The room's name on its pane: always `main chat`, with the team a header click
// picked and a lone @name's narrowing after it. A team's own chat keeps its own
// name, `group chat · <team>`. Every string that names the room goes through the
// one pair, roomName and Room.title.

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

func TestTheRoomIsTitledMainChatAndAFilterIsShownAfterIt(t *testing.T) {
	cases := []struct {
		name  string
		build func() App
		want  string
	}{
		{"nothing filtered", func() App { return channelRoom(t) }, "main chat"},
		{"a team picked by its header", func() App { return channelRoom(t).selectChannel("backend") }, "main chat / backend"},
		{"a lone @name", func() App { return channelRoom(t).withDraft("@sydney ") }, "main chat › @sydney"},
		{"a team picked, then narrowed", func() App { return channelRoom(t).selectChannel("backend").withDraft("@sydney ") }, "main chat / backend › @sydney"},
		{"all picked after a team", func() App { return channelRoom(t).selectChannel("backend").selectChannel(core.BroadcastName) }, "main chat"},
		{"a cleared draft keeps the team", func() App { return channelRoom(t).selectChannel("backend").withDraft("@sydney ").clearDraft() }, "main chat / backend"},
	}
	for _, c := range cases {
		if got := roomTitleOf(c.build()); got != c.want {
			t.Errorf("%s: the room is titled %q, want %q", c.name, got, c.want)
		}
	}
}

// The team chat is a group chat beside the main one, and says so: a header click
// in the room never changes it, and the room's own channel never enters its name.
func TestATeamChatKeepsItsOwnNameBesideMainChat(t *testing.T) {
	id := teamChatID("backend")
	a := backendChat(t)
	if got := titleOf(chatText(t, a, id)); got != "group chat · backend" {
		t.Errorf("the team chat is titled %q, want %q", got, "group chat · backend")
	}
	if got := titleOf(chatText(t, a, "")); got != "main chat" {
		t.Errorf("the room beside it is titled %q, want %q", got, "main chat")
	}

	picked := backendChat(t).selectChannel("frontend")
	if got := titleOf(chatText(t, picked, id)); got != "group chat · backend" {
		t.Errorf("a channel picked in the room retitled the team chat %q", got)
	}
	if got := titleOf(chatText(t, picked, "")); got != "main chat / frontend" {
		t.Errorf("the room with frontend picked is titled %q, want %q", got, "main chat / frontend")
	}
}

func TestANarrowedTeamChatKeepsItsOwnName(t *testing.T) {
	id := teamChatID("backend")
	a := backendChat(t)
	if a.focus != id {
		t.Fatalf("setup: focus %q, want the open chat %q", a.focus, id)
	}
	a = a.withDraft("@sydney ")
	if got := titleOf(chatText(t, a, id)); got != "group chat · backend › @sydney" {
		t.Errorf("the narrowed team chat is titled %q, want %q", got, "group chat · backend › @sydney")
	}
}

// A pane view in the room wears the room's name over its body; a team chat's
// wears the chat's.
func TestAPaneViewHeadingNamesTheChatItIsIn(t *testing.T) {
	a := backendChat(t)
	for _, c := range []struct{ session, suffix, want string }{
		{"", workflowTitleSuffix, "main chat › workflows"},
		{"", helpTitleSuffix, "main chat › wake-help"},
		{teamChatID("backend"), workflowTitleSuffix, "group chat · backend › workflows"},
		{teamChatID("backend"), helpTitleSuffix, "group chat · backend › wake-help"},
	} {
		got := strings.TrimSpace(ansi.Strip(a.viewTitle(c.session, c.suffix, 80)))
		if got != c.want {
			t.Errorf("the view heading in %q is %q, want %q", c.session, got, c.want)
		}
	}
}

// A narrow pane cuts a title at its end: the `› @name` goes first and main chat
// is the last thing to go.
func TestANarrowPaneCutsTheTitleAtItsEndAndKeepsMainChat(t *testing.T) {
	a := channelRoom(t).selectChannel("backend").withDraft("@sydney ")
	for _, c := range []struct {
		width int
		want  string
	}{
		{40, "main chat / backend › @sydney"},
		{36, "main chat / backend › @sydn…"},
		{30, "main chat / backend ›…"},
		{20, "main chat /…"},
	} {
		if got := titleOf(a.roomFor("").View(c.width, 20)); got != c.want {
			t.Errorf("a %d-column room is titled %q, want %q", c.width, got, c.want)
		}
	}
}

// The notice for a line aimed outside the channel it was typed in names the pane
// it was typed in: main chat with its channel, or the team's own chat.
func TestTheOutsideNoticeNamesThePaneItWasTypedIn(t *testing.T) {
	notice.Reset()
	typeAndSubmit(channelRoom(t).selectChannel("backend"), "@delta ship it")
	if got, want := noticeNow(), "@delta is outside main chat / backend: replies show under all"; got != want {
		t.Errorf("a line typed in main chat / backend said %q, want %q", got, want)
	}

	notice.Reset()
	typeAndSubmit(backendChat(t), "@delta ship it")
	if got, want := noticeNow(), "@delta is outside group chat · backend: replies show under all"; got != want {
		t.Errorf("a line typed in the backend team chat said %q, want %q", got, want)
	}
}

func TestClearNamesTheChatItEmptied(t *testing.T) {
	notice.Reset()
	typeAndSubmit(roomSaying(t, "alpha"), "/clear")
	if got, want := noticeNow(), "cleared main chat — agents and their conversations are untouched"; got != want {
		t.Errorf("the room's /clear said %q, want %q", got, want)
	}

	notice.Reset()
	typeAndSubmit(backendChat(t), "/clear")
	if got, want := noticeNow(), "cleared group chat · backend — agents and their conversations are untouched"; got != want {
		t.Errorf("the team chat's /clear said %q, want %q", got, want)
	}
}

func TestClearWithAnArgumentDoesNotSayGroupChat(t *testing.T) {
	notice.Reset()
	typeAndSubmit(roomSaying(t, "alpha"), "/clear sydney")
	if got, want := noticeNow(), "/clear on its own clears the chat; @name /clear clears one agent's conversation"; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}

// A trim is said by the chat that trimmed: its own name, not a stock one.
func TestATrimNamesTheChatThatTrimmed(t *testing.T) {
	notice.Reset()
	a := roomWithHistoryAsked(t)
	for range roomRetentionEvents {
		a = a.withRoom(a.room.appendUser(core.Event{Kind: core.KindUserText, Text: "@sydney hi"}, "s1", ""))
	}
	if got, want := noticeNow(), "cleared the oldest 1,000 messages from main chat — agents untouched"; got != want {
		t.Errorf("the room's trim said %q, want %q", got, want)
	}

	notice.Reset()
	id := teamChatID("backend")
	b := backendChat(t)
	for range roomRetentionEvents {
		b = b.withRoomIn(id, b.roomAt(id).appendUser(core.Event{Kind: core.KindUserText, Text: "@sydney hi"}, "s1", ""))
	}
	if got, want := noticeNow(), "cleared the oldest 1,000 messages from group chat · backend — agents untouched"; got != want {
		t.Errorf("the team chat's trim said %q, want %q", got, want)
	}
}

// The strings that told the operator what the room is called now say main chat.
func TestTheRoomsOwnNoticesSayMainChatNotGroupChat(t *testing.T) {
	for name, got := range map[string]string{
		"roomNeverCloses":    roomNeverCloses,
		"channelGone":        channelGone,
		"outsideChannel":     outsideChannel,
		"roomFilterDMOnly":   roomFilterDMOnly,
		"roomFilterNoTarget": roomFilterNoTarget,
		"roomFilterOn":       roomFilterOn,
		"roomFilterOff":      roomFilterOff,
		"roomClearUsage":     roomClearUsage,
	} {
		if strings.Contains(got, "group chat") {
			t.Errorf("%s still says group chat: %q", name, got)
		}
	}
	for name, c := range map[string]struct{ got, want string }{
		"roomNeverCloses":  {roomNeverCloses, "main chat stays open. ⌃W closes a conversation, and ⌃F finds one"},
		"channelGone":      {channelGone, "%s has no one on the roster now - main chat shows everyone"},
		"outsideChannel":   {outsideChannel, "%s is outside %s: replies show under all"},
		"roomFilterDMOnly": {roomFilterDMOnly, "⌃A widens a chat, not a conversation - press ⇧← to reach main chat"},
	} {
		if c.got != c.want {
			t.Errorf("%s reads %q, want %q", name, c.got, c.want)
		}
	}
}

// The legend and command help the /wake-help view derives from name the room by
// its name where they name a room at all.
func TestHelpLinesNameMainChat(t *testing.T) {
	for _, c := range []struct{ key, want string }{
		{"⌃W", "close the focused conversation or team chat; main chat stays"},
		{"⌃A", "widen a chat a lone @name or @team narrowed back to every agent's lines; again to narrow"},
		{"⇥", "complete the slash or @ word being typed; in a chat or a conversation it does nothing else - ⇧←→ steps between panes"},
	} {
		if got := legendHelpFor(t, c.key); got != c.want {
			t.Errorf("%s reads %q, want %q", c.key, got, c.want)
		}
	}
	if got := commandHelp[clearCommand].what; got != "empty main chat in this window (a team chat empties itself); no agent is touched" {
		t.Errorf("/clear's help reads %q", got)
	}
	if got := commandHelp[groupchatFilterCommand].what; got != "whether a lone "+agentPrefix+"name narrows main chat and team chats by default; bare reports" {
		t.Errorf("/groupchat-filter's help reads %q", got)
	}
}
