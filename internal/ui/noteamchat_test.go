package ui

// The agents with no team are a channel and a chat of their own, addressed as the
// reserved team `none` (core.NoTeamName): the `no team` header is clicked, dragged
// and opened as a team's is, and its chat is the group chat locked to them and the
// manager's seat.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// noTeamSessions is channelSessions with two more loose agents: iris, kit and juno
// wear no team, sydney and thea are on backend, delta on frontend, and s5 is the manager.
func noTeamSessions() []rpc.SessionStatus {
	return append(channelSessions(),
		rpc.SessionStatus{ID: "s6", Name: "kit", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s7", Name: "juno", State: rpc.StateIdle})
}

// noTeamRoom is the room over noTeamSessions, each agent having said a line.
func noTeamRoom(t *testing.T) App {
	t.Helper()
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(noTeamSessions()...))
	for _, f := range []rpc.Frame{
		frameText("s1", "sydney migrations green"),
		frameText("s2", "thea api rebased"),
		frameText("s3", "delta bundle building"),
		frameText("s4", "iris reading docs"),
		frameText("s5", "manager coordinating"),
		frameText("s6", "kit triaging the flaky test"),
		frameText("s7", "juno profiling startup"),
	} {
		a = a.applyFrame(f)
	}
	return a
}

// noTeamChat is noTeamRoom with the no-team chat open in a new column, holding the keys.
func noTeamChat(t *testing.T) App {
	t.Helper()
	a := noTeamRoom(t).openInNewPane(teamChatID(core.NoTeamName), core.NoTeamName)
	if _, open := a.teamChats[teamChatID(core.NoTeamName)]; !open || a.focus != teamChatID(core.NoTeamName) {
		t.Fatalf("setup: the no team chat did not open (focus %q, columns %q)", a.focus, tops(a))
	}
	return a
}

func TestClickingTheNoTeamHeaderFiltersTheRoomToTheLooseAgentsAndTheManager(t *testing.T) {
	a := noTeamRoom(t)
	a, _ = click(a, sidebarX(a), rowOfHeader(t, a, core.NoTeamName))
	if a.room.channel != core.NoTeamName || a.roster.Header != core.NoTeamName {
		t.Fatalf("channel %q, cursor %+v, want the click to pick the no team channel", a.room.channel, a.roster)
	}
	room := chatText(t, a, "")
	for _, want := range []string{"iris reading docs", "kit triaging the flaky test", "juno profiling startup", "manager coordinating"} {
		if !strings.Contains(room, want) {
			t.Errorf("the no team channel does not draw %q:\n%s", want, room)
		}
	}
	for _, not := range []string{"sydney migrations green", "thea api rebased", "delta bundle building"} {
		if strings.Contains(room, not) {
			t.Errorf("the no team channel draws a teamed agent's %q:\n%s", not, room)
		}
	}
	if got := roomTitleOf(a); got != "main chat / no team" {
		t.Errorf("main chat's title is %q, want main chat and the label of the channel, not its word", got)
	}
	if want := []string{""}; !slices.Equal(tops(a), want) || len(a.teamChats) != 0 {
		t.Errorf("a plain click opened a pane: columns %q", tops(a))
	}
}

func TestReturnOnTheNoTeamHeaderPicksItsChannelAndAllPicksItBack(t *testing.T) {
	a := cursorTo(t, noTeamRoom(t), Roster{Header: core.NoTeamName})
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if a.room.channel != core.NoTeamName || a.focus != "" {
		t.Fatalf("↵ on no team: channel %q, focus %q, want it picked in the room", a.room.channel, a.focus)
	}
	a = cursorTo(t, a, Roster{Header: core.BroadcastName})
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if a.room.channel != "" {
		t.Errorf("↵ on all left the channel %q", a.room.channel)
	}
	a = cursorTo(t, noTeamRoom(t), Roster{Header: core.NoTeamName})
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	a, _ = click(a, sidebarX(a), rowOfHeader(t, a, "backend"))
	if a.room.channel != "backend" {
		t.Errorf("a team's header after no team left the channel %q", a.room.channel)
	}
}

func TestDraggingTheNoTeamHeaderOpensItsChatInANewColumn(t *testing.T) {
	a := pullHeader(t, noTeamRoom(t), core.NoTeamName, 60, topHalf())
	if !a.dragged.live || a.dragged.id != teamChatID(core.NoTeamName) {
		t.Fatalf("the press armed %+v, want a live drag of the no team chat", a.dragged)
	}
	a = letGoAt(a, 60, topHalf())
	if want := []string{"", teamChatID(core.NoTeamName)}; !slices.Equal(tops(a), want) {
		t.Fatalf("columns %q after the drop, want %q", tops(a), want)
	}
	if a.focus != teamChatID(core.NoTeamName) || a.roster.Header != core.NoTeamName || a.roster.Selected != "" {
		t.Errorf("focus %q, cursor %+v, want the chat holding the keys with the cursor on the header", a.focus, a.roster)
	}
}

// A Shift- or Ctrl-click on the no team header, as on a team's, opens its chat in a new column to the
// right (teamheaderclick_test.go); below stays ⌃B's and a drop on a pane's lower half. A plain click filters.
func TestAModifiedClickOnTheNoTeamHeaderOpensItsChatInANewColumn(t *testing.T) {
	for _, m := range modifiers {
		t.Run(m.name, func(t *testing.T) {
			a := clickHeaderWith(t, noTeamRoom(t), core.NoTeamName, m.set)
			chat := teamChatID(core.NoTeamName)
			if want := []string{"", chat}; !slices.Equal(tops(a), want) || a.grid.Cols[0].Bottom != "" {
				t.Fatalf("columns %+v, want main chat and a new column holding the chat, nothing below it", a.grid.Cols)
			}
			if a.focus != chat {
				t.Errorf("focus %q, want the chat that was opened", a.focus)
			}
			if a.room.channel == core.NoTeamName {
				t.Error("a modified click also picked the channel: only a plain click filters main chat")
			}
		})
	}
}

func TestTheKeysThatOpenAnAgentOpenTheNoTeamChatFromItsHeader(t *testing.T) {
	onHeader := func(a App) App {
		a.roster = Roster{Header: core.NoTeamName}
		return a
	}
	id := teamChatID(core.NoTeamName)
	if right := ctrl(onHeader(noTeamRoom(t)), tea.KeyCtrlY); !slices.Equal(tops(right), []string{"", id}) || right.focus != id {
		t.Errorf("⌃Y: columns %q focus %q, want a new column holding the chat", tops(right), right.focus)
	}
	if below := ctrl(onHeader(noTeamRoom(t)), tea.KeyCtrlB); below.grid.Cols[0].Bottom != id {
		t.Errorf("⌃B: column 0 is %+v, want the chat under the room", below.grid.Cols[0])
	}
	here := ctrl(onHeader(noTeamRoom(t).openInNewPane("s3", "delta")), tea.KeyCtrlD)
	if !slices.Equal(tops(here), []string{"", id}) {
		t.Errorf("⌃D: columns %q, want the chat in delta's slot", tops(here))
	}
}

func TestSlashChatNoneOpensTheNoTeamChatWithOrWithoutTheAt(t *testing.T) {
	for _, draft := range []string{"/chat none", "/chat @none", "/chat None"} {
		a := chatted(t, noTeamRoom(t), draft)
		if want := []string{"", teamChatID(core.NoTeamName)}; !slices.Equal(tops(a), want) || a.focus != teamChatID(core.NoTeamName) {
			t.Errorf("%q: columns %q focus %q, want a new column holding the chat", draft, tops(a), a.focus)
		}
	}
	// An open one is only focused.
	a := noTeamChat(t).showRoom()
	if got := chatted(t, a, "/chat none"); got.focus != teamChatID(core.NoTeamName) || len(tops(got)) != 2 {
		t.Errorf("/chat none on an open chat: focus %q columns %q, want it focused and not opened twice", got.focus, tops(got))
	}
}

func TestTheNoTeamChatIsTitledForItAndShowsTheLooseAgentsAndTheManagerAlone(t *testing.T) {
	a := noTeamChat(t)
	chat := chatText(t, a, teamChatID(core.NoTeamName))
	if !strings.Contains(chat, "group chat · no team") {
		t.Errorf("the chat is not titled for no team:\n%s", chat)
	}
	for _, want := range []string{"iris reading docs", "kit triaging the flaky test", "juno profiling startup", "manager coordinating"} {
		if !strings.Contains(chat, want) {
			t.Errorf("the chat does not draw %q:\n%s", want, chat)
		}
	}
	for _, not := range []string{"sydney migrations green", "thea api rebased", "delta bundle building"} {
		if strings.Contains(chat, not) {
			t.Errorf("the chat draws a teamed agent's %q:\n%s", not, chat)
		}
	}
	if room := chatText(t, a, ""); !strings.Contains(room, "sydney migrations green") {
		t.Errorf("the left room lost the teamed agents:\n%s", room)
	}
}

func TestALoneAtNameNarrowsTheNoTeamChatAndCtrlAWidensIt(t *testing.T) {
	a := noTeamChat(t).withDraft("@kit ")
	chat := chatText(t, a, teamChatID(core.NoTeamName))
	if !strings.Contains(chat, "kit triaging the flaky test") || strings.Contains(chat, "iris reading docs") {
		t.Errorf("the chat is not narrowed to kit:\n%s", chat)
	}
	if !strings.Contains(chat, "group chat · no team › @kit") {
		t.Errorf("the title does not say the narrowing:\n%s", chat)
	}
	chat = chatText(t, ctrl(a, tea.KeyCtrlA), teamChatID(core.NoTeamName))
	if !strings.Contains(chat, "iris reading docs") || strings.Contains(chat, "›") {
		t.Errorf("⌃A did not widen the chat back to its group:\n%s", chat)
	}
}

func TestCtrlWClosesTheNoTeamChatAndLeavesTheRoom(t *testing.T) {
	a := ctrl(noTeamChat(t), tea.KeyCtrlW)
	if want := []string{""}; !slices.Equal(tops(a), want) || len(a.teamChats) != 0 {
		t.Errorf("columns %q and %d chats after ⌃W, want only the room", tops(a), len(a.teamChats))
	}
}

// The chat follows the box as the daemon reports it: an agent given a team leaves
// it, an agent that leaves its last team or a new loose agent joins, and what it
// draws follows - the box and the chat are one predicate (Fleet.channelKey).
func TestTheNoTeamChatFollowsAgentsGivenATeamAndAgentsLeavingTheirLast(t *testing.T) {
	a := noTeamChat(t)
	sessions := noTeamSessions()
	sessions[3].Team = "frontend" // iris joins a team
	sessions[0].Team = ""         // sydney leaves backend, her only one: no team now
	a = a.applyStatus(channelReport(sessions...))
	chat := chatText(t, a, teamChatID(core.NoTeamName))
	if strings.Contains(chat, "iris reading docs") {
		t.Errorf("iris was given a team and is still in the no team chat:\n%s", chat)
	}
	for _, want := range []string{"sydney migrations green", "kit triaging the flaky test"} {
		if !strings.Contains(chat, want) {
			t.Errorf("the chat lacks %q after the report:\n%s", want, chat)
		}
	}
	if got := a.roomAt(teamChatID(core.NoTeamName)).channelKey; got != a.fleet.channelKey(core.NoTeamName) {
		t.Errorf("the chat's key is %q, the roster draws %q", got, a.fleet.channelKey(core.NoTeamName))
	}
	// A new loose agent joins.
	sessions = append(sessions, rpc.SessionStatus{ID: "s8", Name: "mara", State: rpc.StateIdle})
	a = a.applyStatus(channelReport(sessions...)).applyFrame(frameText("s8", "mara just arrived"))
	if chat = chatText(t, a, teamChatID(core.NoTeamName)); !strings.Contains(chat, "mara just arrived") {
		t.Errorf("a new agent with no team is not in the chat:\n%s", chat)
	}
}

// The chat opens whenever the roster draws the header, so a box holding only the
// manager (a fresh `wake`) opens one; with nothing in the box there is no chat.
func TestTheNoTeamChatOpensForAManagerOnlyBoxAndNotForNoBox(t *testing.T) {
	only := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(
		rpc.SessionStatus{ID: "s5", Name: core.ManagerName, State: rpc.StateIdle}))
	if a := chatted(t, only, "/chat none"); a.focus != teamChatID(core.NoTeamName) {
		t.Errorf("a manager-only box opened no chat (focus %q)", a.focus)
	}
	teamed := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(channelSessions()[:3]...))
	a := chatted(t, teamed, "/chat none")
	if len(tops(a)) != 1 || len(a.teamChats) != 0 {
		t.Errorf("a roster with no loose agent and no manager opened a chat: columns %q", tops(a))
	}
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "the no team box has no one on the roster") {
		t.Errorf("notice %q, want the refusal that names the box, not the word", n.Text)
	}
}

// A room filtered to no team returns to all, saying so, once the box is empty.
func TestARoomOnTheNoTeamChannelReturnsToAllWhenTheBoxEmpties(t *testing.T) {
	a := noTeamRoom(t)
	a, _ = click(a, sidebarX(a), rowOfHeader(t, a, core.NoTeamName))
	sessions := noTeamSessions()
	for i := range sessions {
		if sessions[i].Team == "" && sessions[i].Name != core.ManagerName {
			sessions[i].Team = "frontend"
		}
	}
	sessions[4].State = rpc.StateEnded // the manager: a row a report never drops
	a = a.applyStatus(channelReport(sessions...))
	if a.room.channel != "" {
		t.Errorf("the room is still on channel %q with nobody on it", a.room.channel)
	}
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "the no team box has no one on the roster now") {
		t.Errorf("notice %q, want channelGone naming the label", n.Text)
	}
}

// The key names the manager once: it stands in the box and also has the seat every channel gives it.
func TestTheNoTeamKeyNamesTheManagerOnce(t *testing.T) {
	ids := slices.Collect(splitIDs(noTeamRoom(t).fleet.channelKey(core.NoTeamName)))
	slices.Sort(ids)
	if want := []string{"s4", "s5", "s6", "s7"}; !slices.Equal(ids, want) {
		t.Errorf("the no team key is %v, want iris, kit, juno and the manager once each: %v", ids, want)
	}
}

func TestADraggedNoTeamHeaderIsATagNamedForTheBoxAtThePointer(t *testing.T) {
	a := pullHeader(t, noTeamRoom(t), core.NoTeamName, 60, 12)
	row := []rune(strings.Split(stripANSI(a.View()), "\n")[12])
	if got := string(row[61:70]); got != " no team " { // one cell right of the pointer at x=60
		t.Errorf("the tag at the pointer is %q, want the box's label: %q", got, string(row))
	}
}

func TestAPaneViewInTheNoTeamChatIsTitledForTheChat(t *testing.T) {
	got := stripANSI(noTeamChat(t).viewTitle(teamChatID(core.NoTeamName), " · wake-help", 80))
	if !strings.Contains(got, "group chat · no team") {
		t.Errorf("the view's title is %q, want the chat's by its label", got)
	}
}

func TestALineAimedOutsideTheNoTeamChannelSaysSoByItsLabel(t *testing.T) {
	a, _ := click(noTeamRoom(t), sidebarX(noTeamRoom(t)), rowOfHeader(t, noTeamRoom(t), core.NoTeamName))
	typeAndSubmit(a, "@sydney status?")
	want := fmt.Sprintf(outsideChannel, agentPrefix+"sydney", "main chat / no team")
	if n := notice.Count(want); n != 1 {
		t.Errorf("notice %q was said %d times, want once", want, n)
	}
}

// teamedManagerFleet has every agent on a team, the manager on its own: the roster draws
// no `no team` box, though the manager would still have a seat in the channel.
func teamedManagerFleet(t *testing.T, loose ...rpc.SessionStatus) App {
	t.Helper()
	sessions := []rpc.SessionStatus{
		{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateIdle},
		{ID: "s3", Name: "delta", Team: "frontend", State: rpc.StateIdle},
		{ID: "s5", Name: core.ManagerName, Team: "ops", State: rpc.StateIdle},
	}
	st := &rpc.Status{Running: true, Teams: []string{"backend", "frontend", "ops"}, Sessions: append(sessions, loose...)}
	return newRoomApp(t).withSize(200, 40).applyStatus(st)
}

// A manager on a team keeps a box no loose agent stands in from being drawn, so the channel
// is no more there than the header: the seat alone is no box.
func TestAManagerOnATeamIsNoNoTeamBox(t *testing.T) {
	a := chatted(t, teamedManagerFleet(t), "/chat none")
	if len(tops(a)) != 1 || len(a.teamChats) != 0 {
		t.Errorf("a roster with no loose agent opened a chat: columns %q", tops(a))
	}
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "the no team box has no one on the roster") {
		t.Errorf("notice %q, want the refusal for a box that is not drawn", n.Text)
	}
	if key := a.fleet.channelKey(core.NoTeamName); key != "" {
		t.Errorf("the no team key is %q with no box drawn, want none", key)
	}
}

func TestARoomOnTheNoTeamChannelReturnsToAllWhenItsLastLooseAgentJoinsATeam(t *testing.T) {
	loose := rpc.SessionStatus{ID: "s4", Name: "iris", State: rpc.StateIdle}
	a := teamedManagerFleet(t, loose)
	a, _ = click(a, sidebarX(a), rowOfHeader(t, a, core.NoTeamName))
	if a.room.channel != core.NoTeamName {
		t.Fatalf("setup: the click picked %q", a.room.channel)
	}
	loose.Team = "frontend"
	a = a.applyStatus(&rpc.Status{Running: true, Teams: []string{"backend", "frontend", "ops"}, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateIdle},
		{ID: "s3", Name: "delta", Team: "frontend", State: rpc.StateIdle},
		{ID: "s5", Name: core.ManagerName, Team: "ops", State: rpc.StateIdle},
		loose,
	}})
	if a.room.channel != "" {
		t.Errorf("the room is still on channel %q with no box drawn", a.room.channel)
	}
}

// The filter on the sidebar does not hide the header of a box it still draws: the cursor on
// `no team` stays, ↵ picks its channel and typing on keeps the cursor there.
func TestTheNoTeamHeaderIsNotFilteredOutWhileALooseAgentMatches(t *testing.T) {
	a := jumpTyped(barApp(t), "scr") // scratch is a loose agent
	a.roster = Roster{Header: core.NoTeamName}
	if a.cursorFilteredOut() {
		t.Fatal("the no team header is drawn over scratch and counts as filtered out")
	}
	if header, ok := a.pickedHeader(); !ok || header != core.NoTeamName {
		t.Errorf("pickedHeader = %q, %v, want the no team channel", header, ok)
	}
	typed := jumpTyped(a, "a")
	if typed.roster.Header != core.NoTeamName {
		t.Errorf("typing on moved the cursor off the header to %+v", typed.roster)
	}
	got, _ := pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if got.room.channel != core.NoTeamName {
		t.Errorf("↵ in the bar picked channel %q, want the no team channel", got.room.channel)
	}
}

// Every title the no team channel appears in reads its label, in main chat's own forms and a chat's.
func TestTheNoTeamChannelReadsItsLabelInEveryTitle(t *testing.T) {
	a := noTeamRoom(t).selectChannel(core.NoTeamName)
	if got := a.room.name(); got != "main chat / no team" {
		t.Errorf("main chat on the no team channel is named %q, want main chat / no team", got)
	}
	if got := a.withDraft("@kit ").room.title(); got != "main chat / no team › @kit" {
		t.Errorf("narrowed to kit its title is %q, want main chat / no team › @kit", got)
	}
	chat := noTeamChat(t).roomAt(teamChatID(core.NoTeamName))
	if got := chat.name(); got != "group chat · no team" {
		t.Errorf("the chat is named %q, want group chat · no team", got)
	}
	if got := roomName(core.NoTeamName); got != "group chat · no team" {
		t.Errorf("roomName(none) = %q, want the chat's name by its label", got)
	}
}
