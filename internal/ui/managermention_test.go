package ui

// A line typed to `@manager …` is a direct mention like `@kit …`, though the manager is
// the service and not in the live list route matches mentions against: it is marked
// direct, so a restore draws the `@manager` the operator typed (BUG-94). A line with no
// mention goes to the manager by default and stays marked solo alone.

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const managerShown = "manager-dev" // the fleet's manager as its report draws it

// chatOver builds main chat over the manager, kit and lee. Apps share one text area, so a
// test builds one per draft it types and one per restore.
type chatOver func(*testing.T) App

// roomOverNamedManager is roomOverManager in a fleet whose report names its manager.
func roomOverNamedManager(t *testing.T) App {
	t.Helper()
	fresh(t)
	st := seedOf(
		rpc.SessionStatus{ID: "m1", Name: core.ManagerName, State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s1", Name: "kit", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s2", Name: "lee", State: rpc.StateIdle},
	)
	st.ManagerClaude = managerShown
	a := NewRoomApp(newRecorder(t), Stream{}, st).withSize(200, 40)
	m, cmd := a.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	roomAsks(t, m.(App), cmd)
	return m.(App)
}

// sentByTyping is the one frame a draft writes in a fresh main chat.
func sentByTyping(t *testing.T, fleet chatOver, draft string) rpc.Frame {
	t.Helper()
	m, cmd := typeAndSubmit(fleet(t), draft)
	return sentFrame(t, m.(App), cmd)
}

// restoredTyped is a fresh main chat after a reopen, holding the manager's transcript
// with this frame's turn in it: the uuid the send wrote, the words claude received.
func restoredTyped(t *testing.T, fleet chatOver, f rpc.Frame) App {
	t.Helper()
	at := clock().Add(-time.Hour)
	return fleet(t).apply(oneReply("m1",
		record(userTurn("m1", f.Text, at), f.MessageID),
		core.Event{Kind: core.KindAssistantText, SessionID: "m1", Text: "on it", At: at.Add(time.Second)},
	))
}

func TestATypedAtManagerIsMarkedDirectAndSolo(t *testing.T) {
	for _, draft := range []string{"@manager rebuild the index", "@" + managerShown + " rebuild the index"} {
		f := sentByTyping(t, roomOverNamedManager, draft)
		_, direct, ok := roomSendOf(f.MessageID)
		if f.SessionID != "m1" || f.Text != "rebuild the index" || !ok || !direct || !roomSendSolo(f.MessageID) {
			t.Errorf("%q wrote to %s %q (room %v, direct %v, solo %v), want the manager's words marked direct and solo",
				draft, f.SessionID, f.Text, ok, direct, roomSendSolo(f.MessageID))
		}
	}
}

func TestABareLineToTheManagerIsMarkedSoloAlone(t *testing.T) {
	// A path after the @ is no mention of anyone: the line goes to the manager as typed.
	for _, draft := range []string{"rebuild the index", "@src/index.go rebuild it"} {
		f := sentByTyping(t, roomOverNamedManager, draft)
		if _, direct, ok := roomSendOf(f.MessageID); f.SessionID != "m1" || f.Text != draft || !ok || direct || !roomSendSolo(f.MessageID) {
			t.Errorf("%q wrote %q to %s (room %v, direct %v, solo %v), want the manager, the words as typed, marked solo and not direct",
				draft, f.Text, f.SessionID, ok, direct, roomSendSolo(f.MessageID))
		}
	}
}

// Open mode widens a message to a live agent over the fleet; the manager is not one of
// them, so a line to it is as direct there as in direct mode, and a line to an agent
// stays the broadcast it was.
func TestOpenModeWidensAnAgentsLineAndLeavesTheManagersDirect(t *testing.T) {
	open := func(t *testing.T) App {
		a := roomOverNamedManager(t)
		a.mention = MentionOpen
		return a
	}

	m, cmd := typeAndSubmit(open(t), "@kit rebuild the index")
	frames := sentFrames(t, m.(App), cmd)
	if len(frames) < 2 {
		t.Fatalf("an open-mode line to @kit wrote %d frames, want it widened over the fleet", len(frames))
	}
	for _, f := range frames {
		if _, direct, _ := roomSendOf(f.MessageID); direct {
			t.Errorf("an open-mode line to an agent is marked direct on its frame to %s", f.SessionID)
		}
	}

	m, cmd = typeAndSubmit(open(t), "@manager rebuild the index")
	frames = sentFrames(t, m.(App), cmd)
	if len(frames) != 1 || frames[0].SessionID != "m1" {
		t.Fatalf("an open-mode line to the manager wrote %d frames, want one, to the manager", len(frames))
	}
	if _, direct, ok := roomSendOf(frames[0].MessageID); !ok || !direct {
		t.Errorf("an open-mode line to the manager is room %v, direct %v, want it marked direct", ok, direct)
	}
}

func TestARestoredAtManagerTurnKeepsTheMentionAsTheFleetShowsIt(t *testing.T) {
	for _, c := range []struct {
		name  string
		fleet chatOver
		typed string
		want  string
	}{
		{"a report that names no manager", roomOverManager, "@manager rebuild the index", "@manager rebuild the index"},
		{"a report that names its manager, typed @manager", roomOverNamedManager, "@manager rebuild the index", "@" + managerShown + " rebuild the index"},
		{"a report that names its manager, typed by its name", roomOverNamedManager, "@" + managerShown + " rebuild the index", "@" + managerShown + " rebuild the index"},
	} {
		f := sentByTyping(t, c.fleet, c.typed)
		if got := strings.Join(texts(restoredTyped(t, c.fleet, f).room), "|"); got != c.want+"|on it" {
			t.Errorf("%s: the restored main chat reads %q, want %q", c.name, got, c.want+"|on it")
		}
	}
}

func TestARestoredBareLineToTheManagerComesBackBare(t *testing.T) {
	f := sentByTyping(t, roomOverNamedManager, "rebuild the index")
	if got := strings.Join(texts(restoredTyped(t, roomOverNamedManager, f).room), "|"); got != "rebuild the index|on it" {
		t.Errorf("the restored main chat reads %q, want the line as typed, with no mention added", got)
	}
}

// BUG-91's rule holds for the turn: it is in the manager's own thread and in no other
// agent's.
func TestARestoredAtManagerTurnIsInTheManagersThreadAlone(t *testing.T) {
	m := restoredTyped(t, roomOverNamedManager, sentByTyping(t, roomOverNamedManager, "@manager rebuild the index"))
	if view := narrowedTo(m, "m1", managerShown); !strings.Contains(view, "@"+managerShown+" rebuild the index") {
		t.Errorf("the manager's thread does not show the turn:\n%s", view)
	}
	if view := narrowedTo(m, "s1", "kit"); strings.Contains(view, "rebuild the index") {
		t.Errorf("kit's thread shows a turn it never read:\n%s", view)
	}
}

// Only a mention of the service is marked: @all to a fleet of one agent is one target too.
func TestABroadcastToAFleetOfOneAgentIsNotMarkedDirect(t *testing.T) {
	one := func(t *testing.T) App {
		fresh(t)
		a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
			rpc.SessionStatus{ID: "m1", Name: core.ManagerName, State: rpc.StateIdle},
			rpc.SessionStatus{ID: "s1", Name: "kit", State: rpc.StateIdle},
		)).withSize(200, 40)
		return a
	}
	m, cmd := typeAndSubmit(one(t), "@all rebuild the index")
	frames := sentFrames(t, m.(App), cmd)
	if len(frames) != 1 || frames[0].SessionID != "s1" {
		t.Fatalf("@all wrote %d frames, want one, to the only agent", len(frames))
	}
	if _, direct, ok := roomSendOf(frames[0].MessageID); !ok || direct {
		t.Errorf("a broadcast is room %v, direct %v, want a room send that is not direct", ok, direct)
	}
}
