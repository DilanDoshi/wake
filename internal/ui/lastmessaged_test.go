package ui

// What counts as messaging an agent (lastmessaged.go): a send that names it, in
// the room, and anything sent in its own conversation. The routes that reach
// several agents, or one nobody named, do not.

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// someoneElse is who the window messaged before the draft under test: carol,
// so a draft that counts moves the memory and one that does not leaves it.
const someoneElse = "s3"

// sendStatus is alex, bob and carol (bob and carol on team backend), sol alone
// on a team of one, dave parked, and the manager.
func sendStatus() *rpc.Status {
	return &rpc.Status{Running: true, Teams: []string{"backend", "solo"}, ManagerClaude: lastMgr, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: rpc.StateIdle},
		{ID: "s2", Name: "bob", Team: "backend", State: rpc.StateIdle},
		{ID: someoneElse, Name: "carol", Team: "backend", State: rpc.StateIdle},
		{ID: "s4", Name: "sol", Team: "solo", State: rpc.StateIdle},
		{ID: "s5", Name: "dave", State: rpc.StateParked},
		{ID: "m1", Name: core.ManagerName, State: rpc.StateIdle},
	}}
}

func sendRoomApp(t *testing.T) App {
	t.Helper()
	a := newRoomApp(t).withSize(200, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: sendStatus()})
	a.messaged = []string{someoneElse}
	recorderOf(t, a).taken(t)
	return a
}

// A room send counts only when it names the one agent it reached.
func TestARoomSendCountsOnlyWhenItNamesTheOneAgentItReached(t *testing.T) {
	for _, tc := range []struct{ draft, want, why string }{
		{"@alex hi", "s1", "a mention of an agent"},
		{"@alex /compact", "s1", "claude's own command, written to the agent"},
		{"@manager hi", "m1", "the manager, named"},
		{"@" + lastMgr + " hi", "m1", "the manager, by its drawn name"},
		{"@backend hi", someoneElse, "a team fans out"},
		{"@solo hi", someoneElse, "a team of one is still a team"},
		{"@all hi", someoneElse, "a broadcast"},
		{"who is free", someoneElse, "no mention: the manager by default"},
		{"@dave hi", someoneElse, "a parked agent is not routed to; the manager relays it"},
		{"@alex /status", someoneElse, "Wake's own command, which reaches no agent"},
		{"@alex", someoneElse, "a bare mention has no words, so it is held and sent to no one"},
		{"@manager ", someoneElse, "the manager named with no words is held too"},
	} {
		a := loopEnter(sendRoomApp(t).withDraft(tc.draft))
		if newestMessaged(a) != tc.want {
			t.Errorf("%q (%s) left the memory on %q, want %q", tc.draft, tc.why, newestMessaged(a), tc.want)
		}
	}
}

// A mention with an image and no words still delivers the image, so it counts.
func TestAMentionWithOnlyAnImageStillCounts(t *testing.T) {
	a := dropImage(t, sendRoomApp(t), writePNG(t, "shot.png"))
	a = loopEnter(a.withDraft(a.composer().Value() + " @alex"))
	if newestMessaged(a) != "s1" {
		t.Errorf("an image sent to @alex left the memory on %q, want s1", newestMessaged(a))
	}
}

// Open mode widens a message to the fleet, so a mention counts only when the
// fleet is one agent.
func TestAnOpenMentionCountsOnlyWhenItReachedOneAgent(t *testing.T) {
	many := sendRoomApp(t)
	many.mention = MentionOpen
	if a := loopEnter(many.withDraft("@alex hi")); newestMessaged(a) != someoneElse {
		t.Errorf("an open mention that reached the fleet left the memory on %q, want %q: it was a broadcast", newestMessaged(a), someoneElse)
	}

	one := newRoomApp(t).withSize(200, 40).withAgents("alex")
	one.mention = MentionOpen
	if a := loopEnter(one.withDraft("@alex hi")); newestMessaged(a) != "s1" {
		t.Errorf("an open mention that reached exactly one agent left the memory on %q, want s1", newestMessaged(a))
	}
}

// A conversation's own sends count, whether the agent is idle or busy, and
// whether sent now.
func TestAnythingSentInAConversationCounts(t *testing.T) {
	dm := func(t *testing.T, state string) App {
		t.Helper()
		fresh(t)
		a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withSize(80, 24).
			withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: state})
		a.messaged = []string{"s9"}
		return a
	}
	for _, state := range []string{rpc.StateIdle, rpc.StateWorking} {
		if a := loopEnter(dm(t, state).withDraft("hello")); newestMessaged(a) != "s1" {
			t.Errorf("a message to a %s agent left the memory on %q, want s1", state, newestMessaged(a))
		}
	}
	m, _ := dm(t, rpc.StateWorking).withDraft("now").submit(true)
	if got := newestMessaged(m.(App)); got != "s1" {
		t.Errorf("a send-now left the memory on %q, want s1", got)
	}
}

// What a conversation does not send does not count: Wake's own commands and a
// refusal.
func TestWhatAConversationDoesNotSendDoesNotCount(t *testing.T) {
	for _, tc := range []struct{ draft, state string }{
		{"/status", rpc.StateIdle},
		{"/model", rpc.StateIdle},
		{"hello", rpc.StateParked},
		{"hello", rpc.StateEnded},
	} {
		fresh(t)
		a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withSize(80, 24).
			withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: tc.state})
		a.messaged = []string{"s9"}
		if a = loopEnter(a.withDraft(tc.draft)); newestMessaged(a) != "s9" {
			t.Errorf("%q to a %s agent moved the memory to %q", tc.draft, tc.state, newestMessaged(a))
		}
	}
}

// A taken-back message was still messaged: the recall does not forget it.
func TestARecallDoesNotForgetWhoWasMessaged(t *testing.T) {
	fresh(t)
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withSize(80, 24).
		withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateWorking})
	a = loopEnter(a.withDraft("queued one"))
	recorderOf(t, a).taken(t)
	a, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyUp})
	a = loopMsgs(a, loopMessagesWithin(cmd, bangTestLimit))

	recalled := false
	for _, f := range recorderOf(t, a).taken(t) {
		recalled = recalled || f.Kind == rpc.FrameRecall
	}
	if !recalled {
		t.Fatal("↑ wrote no recall: this test would assert nothing about one")
	}
	if newestMessaged(a) != "s1" {
		t.Errorf("a recall left the memory on %q, want s1", newestMessaged(a))
	}
}

// A bang's output is a turn the agent receives, so it counts once it is written
// to a live agent - from the conversation, and from the room's `@who !cmd` - and
// not when the agent could not take it, or when nobody was aimed at.
func TestABangCountsOnceItIsWrittenToALiveAgent(t *testing.T) {
	for _, tc := range []struct{ name, draft, want string }{
		{"a conversation's bang", "!echo hi", "s1"},
		{"the room's @who bang", "@alex !echo hi", "s1"},
		{"the room's bang at a parked agent", "@dave !echo hi", someoneElse},
		{"the room's unaddressed bang", "!echo hi", someoneElse},
	} {
		a := sendRoomApp(t)
		if tc.name == "a conversation's bang" {
			a = a.openDMWith("s1", "alex")
		}
		a = loopEnter(a.withDraft(tc.draft))
		if newestMessaged(a) != tc.want {
			t.Errorf("%s (%q) left the memory on %q, want %q", tc.name, tc.draft, newestMessaged(a), tc.want)
		}
	}

	fresh(t)
	parked := dmApp(newRecorder(t), Stream{}, "s1", "alex").withSize(80, 24).
		withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked})
	parked.messaged = []string{"s9"}
	if a := loopEnter(parked.withDraft("!echo hi")); newestMessaged(a) != "s9" {
		t.Errorf("a bang a parked agent could not take moved the memory to %q", newestMessaged(a))
	}
}

// A wake after a /clear files the agent under its conversation; the memory
// follows it, as the pane does.
func TestTheMemoryFollowsAnAgentAWakeReKeyed(t *testing.T) {
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked, Conversation: "c1"},
	)).withSize(200, 40)
	a.messaged = []string{"s1"}

	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(
		rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242},
	)})
	if newestMessaged(a) != "c1" {
		t.Errorf("the memory is %q after the wake re-keyed s1 to c1, want c1", newestMessaged(a))
	}
}

// `@all` never counts, even when the fleet is one agent and it reached only that.
func TestABroadcastToAFleetOfOneDoesNotCount(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).withAgents("alex")
	a.messaged = []string{"s9"}
	if a = loopEnter(a.withDraft("@all hi")); newestMessaged(a) != "s9" {
		t.Errorf("@all to a fleet of one moved the memory to %q: a broadcast names no agent", newestMessaged(a))
	}
}
