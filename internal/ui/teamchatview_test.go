package ui

// A team chat's view: what it narrows to, what a header click cannot change, how
// it follows the team's members, and where it goes in a window of any width.

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestALoneAtNameInATeamChatNarrowsItToThatMemberAndNotTheRoom(t *testing.T) {
	a := backendChat(t).withDraft("@sydney ")
	id := teamChatID("backend")
	if got := a.roomAt(id).focus; got != "s1" {
		t.Fatalf("the chat's focus is %q, want sydney's id", got)
	}
	chat := chatText(t, a, id)
	if !strings.Contains(chat, "sydney migrations green") || strings.Contains(chat, "thea api rebased") {
		t.Errorf("the chat is not narrowed to sydney:\n%s", chat)
	}
	if !strings.Contains(chat, "group chat · backend › @sydney") {
		t.Errorf("the title does not say the narrowing:\n%s", chat)
	}
	if a.room.focus != "" {
		t.Errorf("typing in the chat narrowed the left room to %q", a.room.focus)
	}
	if room := chatText(t, a, ""); !strings.Contains(room, "delta bundle building") {
		t.Errorf("the left room narrowed with the chat:\n%s", room)
	}
}

func TestCtrlAWidensATeamChatBackToItsTeam(t *testing.T) {
	a := ctrl(backendChat(t).withDraft("@sydney "), tea.KeyCtrlA)
	chat := chatText(t, a, teamChatID("backend"))
	if !strings.Contains(chat, "thea api rebased") {
		t.Errorf("⌃A left the chat narrowed:\n%s", chat)
	}
	if strings.Contains(chat, "delta bundle building") || strings.Contains(chat, "iris reading docs") {
		t.Errorf("⌃A widened the chat past its team:\n%s", chat)
	}
	if strings.Contains(chat, "›") {
		t.Errorf("the title still names a narrowing:\n%s", chat)
	}
}

func TestANameOutsideTheTeamNarrowsAChatToNothingOfIt(t *testing.T) {
	a := backendChat(t).withDraft("@delta ")
	chat := chatText(t, a, teamChatID("backend"))
	if strings.Contains(chat, "delta bundle building") {
		t.Errorf("a name outside the team drew its thread in the team's chat:\n%s", chat)
	}
}

func TestAHeaderClickNeverChangesATeamChat(t *testing.T) {
	a := backendChat(t)
	id := teamChatID("backend")
	for _, header := range []string{"frontend", "all", "backend"} {
		next := a.selectChannel(header)
		if got := next.roomAt(id); got.channel != "backend" || got.chat != "backend" {
			t.Errorf("picking %q made the team chat %q/%q", header, got.channel, got.chat)
		}
		chat := chatText(t, next, id)
		if !strings.Contains(chat, "sydney migrations green") || strings.Contains(chat, "delta bundle building") {
			t.Errorf("picking %q changed what the team chat shows:\n%s", header, chat)
		}
	}
	if got := a.selectChannel("frontend").room.channel; got != "frontend" {
		t.Errorf("the pick did not filter the left room: channel %q", got)
	}
}

func TestGroupchatFilterOffIsTheDefaultOfEveryChat(t *testing.T) {
	a := backendChat(t)
	next, _ := a.groupchatFilter("off")
	next = next.withDraft("@sydney ")
	chat := chatText(t, next, teamChatID("backend"))
	if !strings.Contains(chat, "thea api rebased") {
		t.Errorf("a lone @name narrowed the team chat although /groupchat-filter is off:\n%s", chat)
	}
}

func TestAMemberAddedToTheTeamAppearsInItsChatAndIsWrittenTo(t *testing.T) {
	a := backendChat(t)
	id := teamChatID("backend")
	if strings.Contains(chatText(t, a, id), "iris reading docs") {
		t.Fatal("setup: iris is not on the team yet")
	}
	sessions := channelSessions()
	sessions[3].Team = "backend" // iris joins
	a = a.applyStatus(channelReport(sessions...))
	if !strings.Contains(chatText(t, a, id), "iris reading docs") {
		t.Errorf("iris joined backend and her thread is not in the chat:\n%s", chatText(t, a, id))
	}
	_, ids, _ := sentIDs(t, a, "all hands")
	if want := []string{"s1", "s2", "s4"}; !slices.Equal(ids, want) {
		t.Errorf("a plain line wrote to %v, want the three members %v", ids, want)
	}
}

func TestAnAgentOnSeveralTeamsIsInEachTeamsChat(t *testing.T) {
	a := twoTeamRoom(t).openInNewPane(teamChatID("backend"), "backend").openInNewPane(teamChatID("frontend"), "frontend")
	for _, team := range []string{"backend", "frontend"} {
		if chat := chatText(t, a, teamChatID(team)); !strings.Contains(chat, "alex shared work") {
			t.Errorf("alex is on %s and is not in its chat:\n%s", team, chat)
		}
	}
}

func TestALineArrivingAfterTheChatOpenedDrawsThereOnlyForTheTeam(t *testing.T) {
	a := backendChat(t)
	a = a.applyFrame(frameText("s2", "thea shipped the fix")).applyFrame(frameText("s3", "delta pushed the bundle"))
	chat := chatText(t, a, teamChatID("backend"))
	if !strings.Contains(chat, "thea shipped the fix") {
		t.Errorf("a member's new line is not in the chat:\n%s", chat)
	}
	if strings.Contains(chat, "delta pushed the bundle") {
		t.Errorf("an outsider's new line is in the chat:\n%s", chat)
	}
}

func TestBareClearInATeamChatClearsThatPaneOnly(t *testing.T) {
	m, _ := typeAndSubmit(backendChat(t), "/clear")
	a := m.(App)
	if chat := chatText(t, a, teamChatID("backend")); strings.Contains(chat, "sydney migrations green") {
		t.Errorf("/clear left the chat's lines:\n%s", chat)
	}
	if room := chatText(t, a, ""); !strings.Contains(room, "sydney migrations green") {
		t.Errorf("/clear in the team chat emptied the left room:\n%s", room)
	}
}

func TestATeamChatReplacesThePaneShownInAOneColumnWindowAndShiftArrowsReachIt(t *testing.T) {
	a := settle(channelRoom(t).withSize(90, 32))
	if a.layout.Capacity() != 1 {
		t.Fatalf("setup: a 90 column window carries %d columns, want 1", a.layout.Capacity())
	}
	id := teamChatID("backend")
	a = a.openInNewPane(id, "backend")
	if got := a.drawn(); !slices.Equal(got, []string{id}) {
		t.Fatalf("drawn %q, want the team chat alone in a one column window", got)
	}
	a = a.movePane(Left)
	if a.focus != "" || !slices.Equal(a.drawn(), []string{""}) {
		t.Fatalf("⇧← left focus %q with %q drawn, want the room alone", a.focus, a.drawn())
	}
	a = a.movePane(Right)
	if a.focus != id || !slices.Equal(a.drawn(), []string{id}) {
		t.Errorf("⇧→ from the room reached %q with %q drawn, want the team chat that was off screen", a.focus, a.drawn())
	}
}

func TestAConversationOpenedInTheChatsSlotClosesTheChat(t *testing.T) {
	a := backendChat(t).openDMWith("s3", "delta")
	if a.grid.Has(teamChatID("backend")) {
		t.Fatalf("the team chat is still in the grid: %q", tops(a))
	}
	if len(a.teamChats) != 0 {
		t.Errorf("a team chat nothing draws is still held (%d)", len(a.teamChats))
	}
}

func TestAChatOpenedInAnotherChatsSlotClosesThatChat(t *testing.T) {
	a := backendChat(t).openDMWith(teamChatID("frontend"), "frontend")
	if a.grid.Has(teamChatID("backend")) {
		t.Fatalf("the backend chat kept its column: %q", tops(a))
	}
	if _, held := a.teamChats[teamChatID("backend")]; held || len(a.teamChats) != 1 {
		t.Errorf("held chats %v, want the frontend chat alone", slices.Collect(func(yield func(string) bool) {
			for id := range a.teamChats {
				if !yield(id) {
					return
				}
			}
		}))
	}
}

// A new chat is the room as it stands, drawn through the team's channel: it takes
// nothing of the left room's draft, so it is drawn once and not again when the
// target it would have inherited is found to be nobody's.
func TestANewTeamChatInheritsNothingOfTheLeftRoomsNarrowing(t *testing.T) {
	opened := func(a App) int {
		n, original := 0, renderRoom
		renderRoom = func(r Room, lines []roomLine) []block { n++; return original(r, lines) }
		t.Cleanup(func() { renderRoom = original })
		_ = a.openInNewPane(teamChatID("backend"), "backend")
		renderRoom = original
		return n
	}
	plain := opened(channelRoom(t))
	narrowed := opened(channelRoom(t).withDraft("@delta "))
	if narrowed != plain {
		t.Errorf("opening a chat over a narrowed room drew %d times, over a plain one %d: the seed inherited the narrowing", narrowed, plain)
	}
}

// A restored turn is the room's history, and a team chat is the room under a
// channel: the one reply the daemon sends folds into both, and the chat asks for
// nothing of its own.
func TestARoomHistoryReplyFoldsIntoAnOpenTeamChat(t *testing.T) {
	fresh(t)
	seed := seedOf(
		rpc.SessionStatus{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s2", Name: "thea", Team: "backend", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s3", Name: "delta", Team: "frontend", State: rpc.StateIdle},
	)
	seed.Teams = []string{"backend", "frontend"}
	a := NewRoomApp(newRecorder(t), Stream{}, seed).withSize(200, 40)
	m, cmd := a.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	roomAsks(t, m.(App), cmd)
	a = m.(App).openInNewPane(teamChatID("backend"), "backend")

	long := clock().Add(-time.Hour)
	for _, reply := range []rpc.Frame{
		oneReply("s1",
			core.Event{Kind: core.KindUserText, SessionID: "s1", Text: "@all report", At: long},
			core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "what sydney said before", At: long.Add(time.Second)}),
		oneReply("s2", core.Event{Kind: core.KindUserText, SessionID: "s2", Text: "@all report", At: long.Add(50 * time.Millisecond)}),
		oneReply("s3",
			core.Event{Kind: core.KindUserText, SessionID: "s3", Text: "@all report", At: long.Add(80 * time.Millisecond)},
			core.Event{Kind: core.KindAssistantText, SessionID: "s3", Text: "what delta said before", At: long.Add(2 * time.Second)}),
	} {
		a = a.apply(reply)
	}
	chat := chatText(t, a, teamChatID("backend"))
	if !strings.Contains(chat, "what sydney said before") {
		t.Errorf("the restored turn is not in the team chat:\n%s", chat)
	}
	if strings.Contains(chat, "what delta said before") {
		t.Errorf("an outsider's restored turn is in the team chat:\n%s", chat)
	}
	if !strings.Contains(chatText(t, a, ""), "what delta said before") {
		t.Error("the left room lost the restored turn it always had")
	}
	if len(a.roomAsk.pending) != 0 {
		t.Errorf("the chat queued asks of its own: %v", a.roomAsk.pending)
	}
}

func TestTheAtMenuInATeamChatOffersTheFleetAndCompletesInItsOwnBox(t *testing.T) {
	a := backendChat(t).withDraft("@syd")
	id := teamChatID("backend")
	if a.completion.pane != id || !slices.Contains(a.completion.names, "@sydney") {
		t.Fatalf("the menu is %+v, want sydney offered in the team chat's pane", a.completion)
	}
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyTab})
	a = m.(App)
	if got := a.roomAt(id).Composer().Value(); got != "@sydney " {
		t.Errorf("⇥ completed the chat's box to %q, want the whole name", got)
	}
	if got := a.room.Composer().Value(); got != "" {
		t.Errorf("⇥ wrote %q into the room's box", got)
	}
}

func TestWorkflowsInATeamChatListsEveryAgentsRunsAsTheRoomDoes(t *testing.T) {
	m, _ := typeAndSubmit(backendChat(t), "/workflows")
	a := m.(App)
	if got := a.workflow.view; got.Pane != teamChatID("backend") || got.Session != "" {
		t.Errorf("the view is %+v, want it in the team chat's pane and over every agent (session \"\"), as in the room", got)
	}
}

func TestAPaneViewInATeamChatIsTitledForTheChat(t *testing.T) {
	got := stripANSI(backendChat(t).viewTitle(teamChatID("backend"), " · wake-help", 80))
	if !strings.Contains(got, "group chat · backend") {
		t.Errorf("the view's title is %q, want the chat's", got)
	}
}

func TestATeamChatsAtMenuStartsNoGitIndex(t *testing.T) {
	a := backendChat(t).withDraft("@")
	a.completion.paths.root = "/tmp"
	if _, cmd := a.indexingPaths(); cmd != nil {
		t.Error("a group chat's @ menu started a git index it never reads: only a conversation searches")
	}
	a.completion.pane = "s3" // a conversation's own menu does
	if _, cmd := a.indexingPaths(); cmd == nil {
		t.Error("a conversation's @ menu started no index: the check above can no longer fail")
	}
}
