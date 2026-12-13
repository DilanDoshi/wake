package ui

// What a team chat sends: a plain line goes to the whole team through the one
// router, and everything else works as it does in the room.

import (
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func sentIDs(t *testing.T, a App, text string) (App, []string, []rpc.Frame) {
	t.Helper()
	m, cmd := typeAndSubmit(a, text)
	next := m.(App)
	if cmd == nil {
		return next, nil, nil
	}
	frames := sentFrames(t, next, cmd)
	ids := kindIDs(frames, rpc.FrameSend)
	slices.Sort(ids)
	return next, ids, frames
}

func TestAPlainLineInATeamChatReachesEachLiveMemberOnce(t *testing.T) {
	a := backendChat(t)
	_, ids, frames := sentIDs(t, a, "hold the deploy until the schema lands")
	if want := []string{"s1", "s2"}; !slices.Equal(ids, want) {
		t.Fatalf("a plain line in the backend chat wrote to %v, want %v (sydney and thea, once each)", ids, want)
	}
	for _, f := range frames {
		if f.Kind == rpc.FrameSend && strings.Contains(f.Text, "@backend") {
			t.Errorf("the team's own name went to %s as words: %q", f.SessionID, f.Text)
		}
	}
}

func TestAPlainLineInATeamChatIsEchoedAsTypedInThatChat(t *testing.T) {
	a, _, _ := sentIDs(t, backendChat(t), "hold the deploy")
	chat := chatText(t, a, teamChatID("backend"))
	if !strings.Contains(chat, "hold the deploy") {
		t.Errorf("the chat did not echo what was typed:\n%s", chat)
	}
	if strings.Contains(chat, "@backend hold the deploy") {
		t.Errorf("the echo carries a mention the operator did not type:\n%s", chat)
	}
	if !strings.Contains(chatText(t, a, ""), "hold the deploy") {
		t.Error("the left room (all) lost the line typed in the team chat")
	}
}

func TestAnAtNameLineInATeamChatGoesToThatAgentAlone(t *testing.T) {
	_, ids, _ := sentIDs(t, backendChat(t), "@sydney status?")
	if want := []string{"s1"}; !slices.Equal(ids, want) {
		t.Errorf("@sydney in the backend chat wrote to %v, want %v", ids, want)
	}
}

func TestAtManagerInATeamChatReachesTheManager(t *testing.T) {
	_, ids, _ := sentIDs(t, backendChat(t), "@manager how is the fleet?")
	if want := []string{"s5"}; !slices.Equal(ids, want) {
		t.Errorf("@manager in the backend chat wrote to %v, want the manager %v", ids, want)
	}
}

func TestACommandLineInATeamChatKeepsTheRoomsRules(t *testing.T) {
	a := backendChat(t)
	// A team verb parks the team's members, as it does from the room.
	m, cmd := typeAndSubmit(a, "/park @backend")
	if got := kindIDs(sentFrames(t, m.(App), cmd), rpc.FramePark); !slices.Equal(got, []string{"s1", "s2"}) {
		t.Errorf("/park @backend in the chat parked %v, want sydney and thea", got)
	}
	// A bare bang reaches nobody, there as in the room.
	m, cmd = typeAndSubmit(backendChat(t), "!true")
	if cmd != nil {
		if got := kindIDs(sentFrames(t, m.(App), cmd), rpc.FrameSend); len(got) != 0 {
			t.Errorf("a bare bang in the chat reached %v", got)
		}
	}
	// A target-command reaches one agent: @sydney /status is Wake's own view.
	m, _ = typeAndSubmit(backendChat(t), "@sydney /status")
	if !m.(App).statusUI.Open() {
		t.Error("@sydney /status in the chat did not open the status view")
	}
}

func TestAPlainLineToATeamNobodyIsRunningOnIsRefusedAndKept(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State, sessions[1].State = rpc.StateParked, rpc.StateParked
	a := channelRoom(t).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	if a.focus != teamChatID("backend") {
		t.Fatalf("setup: a team with only parked members opened no chat (focus %q)", a.focus)
	}
	next, ids, _ := sentIDs(t, a, "anyone there?")
	if len(ids) != 0 {
		t.Fatalf("a line to an emptied team reached %v: it must never fall through to the manager", ids)
	}
	n, ok := notice.Latest()
	if !ok || !strings.Contains(n.Text, "no one on @backend is running") || !strings.Contains(n.Text, "/resume backend") {
		t.Errorf("notice %q, want the refusal that names the team and the way back", n.Text)
	}
	if got := next.composer().Value(); got != "anyone there?" {
		t.Errorf("the draft is %q after a refused send, want it kept", got)
	}
	if !strings.Contains(next.composer().Target(), "@backend") {
		t.Errorf("the target line is %q, it must still name the team it is refusing", next.composer().Target())
	}
}

func TestATeamChatsWorkingLineIsTheTeamsAndNobodyElses(t *testing.T) {
	sessions := channelSessions()
	sessions[2].State = rpc.StateWorking // delta, frontend
	a := channelRoom(t).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	if beat := a.roomFor(teamChatID("backend")).beat; beat != "" {
		t.Errorf("the backend chat's working line is %q while only frontend works", beat)
	}
	if beat := a.roomFor("").beat; !strings.Contains(beat, "delta") {
		t.Errorf("the room's working line is %q, want delta", beat)
	}
	sessions[0].State = rpc.StateWorking // sydney, backend
	a = a.applyStatus(channelReport(sessions...))
	if beat := a.roomFor(teamChatID("backend")).beat; !strings.Contains(beat, "sydney") || strings.Contains(beat, "delta") {
		t.Errorf("the backend chat's working line is %q, want sydney alone", beat)
	}
}
