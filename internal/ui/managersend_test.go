package ui

// What the manager sent, and what a broadcast reached, in main chat: live, restored
// from claude's transcripts, and in a narrowed thread. The owner's report (v0.1.23):
// the manager's notices to some agents were drawn as his own lines, and showed in
// the thread of an agent spawned after them - "the filter should only show messages
// that the agent has read".

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// managerNotice is the words the manager sent each of two agents.
const managerNotice = "From the manager, passing on a notice about the build"

// managerMark is the uuid the manager's send tools stamp.
func managerMark() string { return rpc.NewMessageSend(rpc.MessageManager).ID() }

// roomOverManager is main chat over the manager, kit and lee, with its history
// asked about - the room a `wake --fleet` reopens.
func roomOverManager(t *testing.T) App {
	t.Helper()
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "m1", Name: core.ManagerName, State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s1", Name: "kit", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s2", Name: "lee", State: rpc.StateIdle},
	)).withSize(200, 40)
	m, cmd := a.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	roomAsks(t, m.(App), cmd)
	return m.(App)
}

// withNed spawns an agent after everything above was said.
func (a App) withNed() App {
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: "m1", Name: core.ManagerName, State: rpc.StateIdle},
		{ID: "s1", Name: "kit", State: rpc.StateIdle},
		{ID: "s2", Name: "lee", State: rpc.StateIdle},
		{ID: "s3", Name: "ned", State: rpc.StateIdle},
	}}})
}

// narrowedTo is main chat as drawn with a lone @name narrowing it.
func narrowedTo(a App, id, name string) string {
	return stripANSI(a.room.WithFocus(id, name).View(200, 40))
}

// roomLines is every line the room holds, drawn or not.
func roomLines(r Room) []roomLine { return r.said.slice(0, r.said.len()) }

func userTurn(id, text string, at time.Time) core.Event {
	return core.Event{Kind: core.KindUserText, SessionID: id, Text: text, At: at}
}

// The manager wrote the same words to two agents. Restored, that is the manager's
// message to each, never a line the operator typed.
func TestARestoredManagerSendIsDrawnAsTheManagers(t *testing.T) {
	a := roomOverManager(t)
	long := clock().Add(-time.Hour)

	m := a.apply(oneReply("s1", record(userTurn("s1", managerNotice, long), managerMark())))
	m = m.apply(oneReply("s2", record(userTurn("s2", managerNotice, long.Add(80*time.Millisecond)), managerMark())))

	view := shown(m)
	for _, want := range []string{"↪ manager → kit", "↪ manager → lee", managerNotice} {
		if !strings.Contains(view, want) {
			t.Errorf("main chat does not show %q:\n%s", want, view)
		}
	}
	for _, l := range roomLines(m.room) {
		if l.ev.Text == managerNotice && l.by.ID != "m1" {
			t.Errorf("a manager's send is attributed to %q (id %q), want the manager", l.by.Name, l.by.ID)
		}
	}
}

// One agent was told, and the reply to it is as public as it was live.
func TestARestoredManagerSendToOneAgentComesBackWithItsReply(t *testing.T) {
	a := roomOverManager(t)
	long := clock().Add(-time.Hour)

	m := a.apply(oneReply("s1",
		record(userTurn("s1", managerNotice, long), managerMark()),
		core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "noted, rebuilding", At: long.Add(time.Second)},
	))

	view := shown(m)
	for _, want := range []string{"↪ manager → kit", "noted, rebuilding"} {
		if !strings.Contains(view, want) {
			t.Errorf("main chat does not show %q:\n%s", want, view)
		}
	}
}

// A message the manager sent while an agent was mid-turn is taken up by that turn
// and starts none: the rest of a turn typed in the conversation stays private.
func TestAnAbsorbedManagerSendOpensNoTurn(t *testing.T) {
	a := roomOverManager(t)
	long := clock().Add(-time.Hour)
	absorbed := record(userTurn("s1", managerNotice, long.Add(time.Second)), managerMark())
	absorbed.Absorbed = true

	m := a.apply(oneReply("s1",
		userTurn("s1", "a private question typed in the conversation", long),
		absorbed,
		core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "the private answer", At: long.Add(2 * time.Second)},
	))

	view := shown(m)
	if !strings.Contains(view, "↪ manager → kit") {
		t.Errorf("the manager's message is not drawn:\n%s", view)
	}
	for _, hidden := range []string{"a private question typed in the conversation", "the private answer"} {
		if strings.Contains(view, hidden) {
			t.Errorf("%q reached main chat through a message the manager sent mid-turn:\n%s", hidden, view)
		}
	}
}

// An agent spawned after the manager wrote has not read it: its thread holds
// neither copy, and the agents that did read it still have theirs.
func TestAManagerSendIsInNoThreadItDidNotReach(t *testing.T) {
	a := roomOverManager(t)
	long := clock().Add(-time.Hour)
	m := a.apply(oneReply("s1", record(userTurn("s1", managerNotice, long), managerMark())))
	m = m.apply(oneReply("s2", record(userTurn("s2", managerNotice, long.Add(80*time.Millisecond)), managerMark()))).withNed()

	if view := narrowedTo(m, "s3", "ned"); strings.Contains(view, managerNotice) {
		t.Errorf("an agent spawned later shows what the manager sent before it existed:\n%s", view)
	}
	view := narrowedTo(m, "s1", "kit")
	if !strings.Contains(view, "↪ manager → kit") || strings.Contains(view, "→ lee") {
		t.Errorf("kit's thread should hold the manager's send to kit and not the one to lee:\n%s", view)
	}
}

// The window is open when the manager sends: the replayed turn on the receiver's
// stream is the manager's message, drawn as it is on a restore.
func TestALiveManagerSendIsDrawnAsTheManagers(t *testing.T) {
	a := roomOverManager(t).withNed()

	m := a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &core.Event{
		Kind: core.KindUserText, SessionID: "s1", Text: managerNotice, Echoed: true, MessageID: managerMark(),
	}})

	if view := shown(m); !strings.Contains(view, "↪ manager → kit") || !strings.Contains(view, managerNotice) {
		t.Errorf("a manager's send, live, is not drawn as the manager's:\n%s", view)
	}
	if view := narrowedTo(m, "s3", "ned"); strings.Contains(view, managerNotice) {
		t.Errorf("an agent the manager did not write to shows the message:\n%s", view)
	}
}

// Every turn an agent's stream replays is dropped from main chat unless the manager's
// mark says whose it was: the operator's own is drawn by its own echo.
func TestAReplayedTurnWithoutTheManagersMarkIsStillLeftOut(t *testing.T) {
	a := roomOverManager(t)

	m := a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &core.Event{
		Kind: core.KindUserText, SessionID: "s1", Text: managerNotice, Echoed: true, MessageID: rpc.NewMessageSend(rpc.MessageDirect).ID(),
	}})

	if view := shown(m); strings.Contains(view, managerNotice) {
		t.Errorf("a replayed room send is drawn a second time:\n%s", view)
	}
}

// Found in two transcripts with no mark, after the operator's room sends were
// marked (2026-09-30, v0.1.8): nothing proves the operator sent it, so it is never
// drawn as theirs. It says who it reached, and sits in those threads alone.
func TestAnUnmarkedTurnInTwoTranscriptsIsNotDrawnAsTheOperators(t *testing.T) {
	a := roomOverManager(t)
	long := clock().Add(-time.Hour)

	m := a.apply(oneReply("s1", userTurn("s1", managerNotice, long)))
	m = m.apply(oneReply("s2", userTurn("s2", managerNotice, long.Add(80*time.Millisecond)))).withNed()

	if view := shown(m); !strings.Contains(view, "↪ sender unknown → kit, lee") {
		t.Errorf("an unmarked turn in two transcripts is not drawn as from an unknown sender to both:\n%s", view)
	}
	for _, l := range roomLines(m.room) {
		if l.ev.Kind == core.KindUserText && l.ev.Text == managerNotice {
			t.Errorf("an unmarked turn is drawn as the operator's own line (by %q, to %q)", l.by.Name, l.to)
		}
	}
	if view := narrowedTo(m, "s3", "ned"); strings.Contains(view, managerNotice) {
		t.Errorf("an agent spawned later shows a turn it never read:\n%s", view)
	}
	if view := narrowedTo(m, "s2", "lee"); !strings.Contains(view, managerNotice) {
		t.Errorf("an agent that read the turn does not show it:\n%s", view)
	}
}

// Before the mark existed it was the only evidence a broadcast left, so a turn
// from then is read as it always was: the operator's, now addressed to who held it.
func TestAnUnmarkedTurnFromBeforeTheMarkIsStillTheOperators(t *testing.T) {
	a := roomOverManager(t)
	before := time.Date(2026, time.September, 29, 12, 0, 0, 0, time.UTC)

	m := a.apply(oneReply("s1", userTurn("s1", "@all stop", before)))
	m = m.apply(oneReply("s2", userTurn("s2", "@all stop", before.Add(80*time.Millisecond)))).withNed()

	got := roomLines(m.room)
	if len(got) != 1 || got[0].ev.Kind != core.KindUserText || got[0].by.Name != "" || got[0].to != "s1,s2" {
		t.Fatalf("a pre-mark broadcast came back as %d lines, want the operator's one line addressed to s1 and s2: %v", len(got), texts(m.room))
	}
	if view := narrowedTo(m, "s3", "ned"); strings.Contains(view, "@all stop") {
		t.Errorf("an agent spawned later shows a broadcast it never read:\n%s", view)
	}
}

// The operator's own marked broadcast is still theirs, and still one line, and
// is now in the thread of the agents that held it and no other.
func TestARestoredBroadcastIsTheOperatorsAndAddressedToWhoHeldIt(t *testing.T) {
	a := roomOverManager(t)
	long := clock().Add(-time.Hour)
	send := newRoomSend(false)

	m := a.apply(oneReply("s1", roomTyped("s1", "@all stop", long, send)))
	m = m.apply(oneReply("s2", roomTyped("s2", "@all stop", long.Add(80*time.Millisecond), send))).withNed()

	got := roomLines(m.room)
	if len(got) != 1 || got[0].ev.Kind != core.KindUserText || got[0].by.Name != "" || got[0].to != "s1,s2" {
		t.Fatalf("a room broadcast came back as %d lines, want the operator's one line addressed to s1 and s2: %v", len(got), texts(m.room))
	}
	if view := narrowedTo(m, "s3", "ned"); strings.Contains(view, "@all stop") {
		t.Errorf("an agent spawned later shows a broadcast it never read:\n%s", view)
	}
	if view := narrowedTo(m, "s1", "kit"); !strings.Contains(view, "@all stop") {
		t.Errorf("an agent that read the broadcast does not show it:\n%s", view)
	}
}

// Live, the echo of a broadcast names the agents it reached, so one that appears
// afterwards does not show it.
func TestALiveBroadcastIsAddressedToWhoReceivedIt(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney", "alex")
	m, _ := typeAndSubmit(a, "@all hello")

	lines := roomLines(m.(App).room)
	if len(lines) == 0 {
		t.Fatal("the broadcast drew nothing")
	}
	if to := lines[len(lines)-1].to; to != "s1,s2" {
		t.Errorf("the broadcast is addressed to %q, want the two agents it reached", to)
	}

	// An agent that comes after it has not read it.
	later := m.(App).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "sydney", State: rpc.StateIdle},
		{ID: "s2", Name: "alex", State: rpc.StateIdle},
		{ID: "s3", Name: "thea", State: rpc.StateIdle},
	}}})
	if view := narrowedTo(later, "s3", "thea"); strings.Contains(view, "@all hello") {
		t.Errorf("an agent spawned after a broadcast shows it:\n%s", view)
	}
	if view := narrowedTo(later, "s1", "sydney"); !strings.Contains(view, "@all hello") {
		t.Errorf("an agent the broadcast reached does not show it:\n%s", view)
	}
}

// A peer's line can be addressed to several sessions: a line read by two is in the
// thread of each and no other.
func TestFocusAdmitsAPeerLineAddressedToSeveral(t *testing.T) {
	line := roomLine{ev: core.Event{Kind: core.KindCrossSession, SessionID: "s1"}, by: Agent{Name: "x"}, to: "s1,s2"}
	for id, want := range map[string]bool{"s1": true, "s2": true, "s3": false} {
		if got := focusAdmits(line, id); got != want {
			t.Errorf("focusAdmits(%s) = %v, want %v", id, got, want)
		}
	}
}

// The manager's mark is told from a room send's.
func TestManagerSentTellsTheManagersMarkFromARoomSends(t *testing.T) {
	if !rpc.ManagerSent(managerMark()) || rpc.ManagerSent(newRoomSend(false).ID()) || rpc.ManagerSent(newRoomSend(true).ID()) {
		t.Error("rpc.ManagerSent does not tell the manager's mark from a room send's")
	}
}

// restoredIn folds one transcript's events into every room the app holds, as a
// history reply does.
func (a App) restoredIn(events ...core.Event) App {
	return a.eachRoom(func(r Room) Room { return r.Before(a.withSenders(roomHistoryLines(events, clock(), a.agentFor))) })
}

// A channel is its team's members and the manager's seat, so a broadcast only some
// other team read is not in it.
func TestAChannelShowsABroadcastOnlyItsMembersRead(t *testing.T) {
	a := channelRoom(t)
	long := clock().Add(-time.Hour)
	send := newRoomSend(false)
	a = a.restoredIn(roomTyped("s3", "@all ship the bundle", long, send), roomTyped("s4", "@all ship the bundle", long.Add(50*time.Millisecond), send))

	assertRoomShows(t, a.selectChannel("frontend"), []string{"@all ship the bundle"}, nil)
	assertRoomShows(t, a.selectChannel("backend"), nil, []string{"@all ship the bundle"})
}

// The manager's seat in a channel (2026-10-24) is its own words. What it sent is
// in the channel only when an agent of that team read it (the owner's pick, via
// wake-orch, 2026-12-28): a send to a member is, one to a whole team is in each
// member's line, one to an agent outside the team is not - however it was written,
// live or restored, in a channel or in the team's own chat.
func TestAChannelShowsAManagerSendOnlyWhenAMemberReadIt(t *testing.T) {
	a := channelRoom(t)
	long := clock().Add(-time.Hour)
	a = a.restoredIn(record(userTurn("s4", "a note for iris alone", long), managerMark()))
	a = a.restoredIn(record(userTurn("s1", "a note for sydney", long.Add(time.Second)), managerMark()))
	for _, id := range []string{"s1", "s2"} {
		a = a.restoredIn(record(userTurn(id, "hold the build", long.Add(2*time.Second)), managerMark()))
	}
	a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s4", Event: &core.Event{
		Kind: core.KindUserText, SessionID: "s4", Text: "a live note for iris", Echoed: true, MessageID: managerMark(),
	}})
	a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s2", Event: &core.Event{
		Kind: core.KindUserText, SessionID: "s2", Text: "a live note for thea", Echoed: true, MessageID: managerMark(),
	}})

	members := []string{"a note for sydney", "hold the build", "a live note for thea", "manager coordinating"}
	outsiders := []string{"a note for iris alone", "a live note for iris"}
	assertRoomShows(t, a.selectChannel("backend"), members, outsiders)
	assertRoomShows(t, a.selectChannel("frontend"), []string{"manager coordinating"}, append(slices.Clone(members[:3]), outsiders...))

	chat := a.openInNewPane(teamChatID("backend"), "backend")
	text := chatText(t, chat, teamChatID("backend"))
	for _, want := range members {
		if !strings.Contains(text, want) {
			t.Errorf("the backend team chat does not show %q:\n%s", want, text)
		}
	}
	for _, hidden := range outsiders {
		if strings.Contains(text, hidden) {
			t.Errorf("the backend team chat shows %q, which no member read:\n%s", hidden, text)
		}
	}
}

// The manager is the sender when the fleet has it, and still named when it does not.
func TestTheManagerSenderIsItsRowOrItsName(t *testing.T) {
	if got := roomOverManager(t).fleet.managerSender(); got.ID != "m1" {
		t.Errorf("the manager's row is %q, want m1", got.ID)
	}
	if got := newRoomApp(t).withAgents("kit").fleet.managerSender(); got.ID != "" || got.Name != core.ManagerName {
		t.Errorf("with no manager the sender is %+v, want the bare name %q", got, core.ManagerName)
	}
}

// The date marks began is held between the two instants git records for it: the
// commit that stamped the operator's room sends (e4a0a6bb) and the release that
// first carried it (v0.1.8's tag). Earlier would call a v0.1.7 broadcast unknown;
// later would call an unmarked turn the operator's.
func TestRoomSendsMarkedFromIsWhenTheMarkShipped(t *testing.T) {
	committed := time.Date(2026, time.September, 30, 7, 38, 28, 0, time.UTC)
	tagged := time.Date(2026, time.October, 1, 4, 33, 17, 0, time.UTC)
	if roomSendsMarkedFrom.Before(committed) || roomSendsMarkedFrom.After(tagged) {
		t.Errorf("roomSendsMarkedFrom is %v, want it from %v to %v", roomSendsMarkedFrom, committed, tagged)
	}
}

// A channel with no key - a team chat whose team has no header drawn - filters
// nothing, a manager's message included; one with a key admits it by who read it.
func TestAChannelWithNoKeyAdmitsAManagersMessage(t *testing.T) {
	line := roomLine{ev: core.Event{Kind: core.KindCrossSession, SessionID: "s1", MessageID: managerMark()}, by: Agent{ID: "m1"}}
	if !(Room{channel: "backend"}).channelAdmits(line) {
		t.Error("a channel with no key hides a manager's message")
	}
	if (Room{channel: "backend", channelKey: joinIDs([]string{"s2", "m1"})}).channelAdmits(line) {
		t.Error("a channel whose members did not read it shows a manager's message by the manager's seat")
	}
}

// A holder the fleet no longer names is counted, not dropped, so the head still says
// how many sessions read the turn.
func TestAnUnmarkedTurnNamesWhoReadItAndCountsWhoEnded(t *testing.T) {
	long := clock().Add(-time.Hour)
	lines := []roomLine{
		{ev: userTurn("s1", managerNotice, long), by: Agent{ID: "s1", Name: "kit"}},
		{ev: userTurn("gone", managerNotice, long.Add(time.Millisecond)), by: Agent{ID: "gone"}},
	}
	got := unsigned(lines[0], lines, []int{0, 1})
	if got.recipient.Name != "kit, +1 more" || got.by.Name != senderUnknown || got.ev.Kind != core.KindCrossSession {
		t.Errorf("unsigned drew %q from %q (kind %v), want `kit, +1 more` from %q", got.recipient.Name, got.by.Name, got.ev.Kind, senderUnknown)
	}
}

// One session holding two lines of a send is one holder.
func TestHeldByCountsASessionOnce(t *testing.T) {
	lines := []roomLine{{ev: core.Event{SessionID: "s1"}}, {ev: core.Event{SessionID: "s2"}}, {ev: core.Event{SessionID: "s1"}}}
	if got := heldBy(lines, []int{0, 1, 2}); !slices.Equal(got, []string{"s1", "s2"}) {
		t.Errorf("heldBy = %v, want s1 and s2 once each, in order", got)
	}
}

// Only a user turn the manager marked is its message: a subagent's prompt, a blank
// turn and any other kind carry the mark to nowhere.
func TestIsManagerSendNeedsAUserTurnWithWords(t *testing.T) {
	marked := func(mod func(*core.Event)) core.Event {
		ev := core.Event{Kind: core.KindUserText, Text: "hold", MessageID: managerMark()}
		mod(&ev)
		return ev
	}
	for name, tc := range map[string]struct {
		ev   core.Event
		want bool
	}{
		"a marked turn":     {marked(func(*core.Event) {}), true},
		"a subagent prompt": {marked(func(e *core.Event) { e.Subagent = &core.Subagent{} }), false},
		"a blank turn":      {marked(func(e *core.Event) { e.Text = "  " }), false},
		"another kind":      {marked(func(e *core.Event) { e.Kind = core.KindAssistantText }), false},
		"an unmarked turn":  {marked(func(e *core.Event) { e.MessageID = newRoomSend(false).ID() }), false},
	} {
		if got := isManagerSend(tc.ev); got != tc.want {
			t.Errorf("%s: isManagerSend = %v, want %v", name, got, tc.want)
		}
	}
}
