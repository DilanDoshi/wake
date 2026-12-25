package ui

// `/new` typed in a team's chat starts the agent on that team: the chat's pane id
// names the team, the frame carries it, and the arrival's `@name ` pre-fill goes
// into the chat it was typed in. Main chat, a conversation, a channel and the no-team
// chat start an agent with no team, as before.

import (
	"reflect"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// newFrom types a draft, submits it and returns the App and the one frame written.
func newFrom(t *testing.T, a App, draft string) (App, rpc.Frame) {
	t.Helper()
	m, cmd := typeAndSubmit(a, draft)
	a = m.(App)
	return a, sentFrame(t, a, cmd)
}

// newcomer is a session as the daemon reports it: its teams set the one way a report sets them.
func newcomer(id, name, label string, teams ...string) rpc.SessionStatus {
	s := rpc.SessionStatus{ID: id, Name: name, Label: label, State: rpc.StateIdle}
	s.SetTeams(teams)
	return s
}

// arrives is the report that first names the agent a `/new` asked for, on teams.
func arrives(a App, id, name string, teams ...string) App {
	st := channelReport(append(channelSessions(), newcomer(id, name, "dev-5748", teams...))...)
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: st})
}

func TestNewInATeamChatStartsTheAgentOnThatTeam(t *testing.T) {
	_, f := newFrom(t, backendChat(t), "/new kit")
	if f.Kind != rpc.FrameSpawn || f.Text != "kit" {
		t.Fatalf("/new kit wrote %+v, want a spawn named kit", f)
	}
	if f.Team != "backend" {
		t.Errorf("the spawn's team is %q, want backend: the chat the command was typed in", f.Team)
	}
}

// A chat holds its team in its pane id, not in who is running on it.
func TestNewInATeamChatNobodyIsRunningInStillStartsTheAgentOnThatTeam(t *testing.T) {
	a := backendChat(t)
	sessions := channelSessions()
	sessions[0].State, sessions[1].State = rpc.StateEnded, rpc.StateEnded
	a = a.applyStatus(channelReport(sessions...))
	if got := a.teamLive("backend"); len(got) != 0 {
		t.Fatalf("setup: %d agents still run on backend", len(got))
	}
	if _, open := a.teamChats[teamChatID("backend")]; !open || a.focus != teamChatID("backend") {
		t.Fatalf("setup: the backend chat is not open and holding the keys (focus %q)", a.focus)
	}
	_, f := newFrom(t, a, "/new kit")
	if f.Team != "backend" {
		t.Errorf("the spawn's team is %q, want backend", f.Team)
	}
}

func TestNewAnywhereButATeamChatStartsTheAgentOnNoTeam(t *testing.T) {
	channel, _ := click(channelRoom(t), sidebarX(channelRoom(t)), rowOfHeader(t, channelRoom(t), "backend"))
	for name, a := range map[string]App{
		"main chat":            channelRoom(t),
		"a conversation":       channelRoom(t).openDMWith("s1", "sydney"),
		"a team channel":       channel,
		"the no team chat":     noTeamChat(t),
		"a chat beside a chat": backendChat(t).openInNewPane(teamChatID("frontend"), "frontend"),
	} {
		_, f := newFrom(t, a, "/new kit")
		want := ""
		if name == "a chat beside a chat" {
			want = "frontend" // the chat holding the keys, not the first one opened
		}
		if f.Team != want {
			t.Errorf("%s: the spawn's team is %q, want %q", name, f.Team, want)
		}
		if f.Team == core.NoTeamName {
			t.Errorf("%s: the spawn names the reserved team %q", name, core.NoTeamName)
		}
	}
	if a := channel; a.room.channel != "backend" || a.focus != "" {
		t.Fatalf("setup: the header click did not make backend main chat's channel (channel %q, focus %q)", a.room.channel, a.focus)
	}
}

// Every other form of /new reaches the daemon as it did, with the chat's team beside it.
func TestNewInATeamChatCarriesEveryFlagAsItDoesInMainChat(t *testing.T) {
	dir := t.TempDir()
	for _, args := range []string{
		"",
		" in " + dir,
		" --worktree fix-1",
		" --add-dir " + dir,
		" --max-budget-usd 5 --fallback-model sonnet",
		" --debug-file qa --debug api",
		" --worktree fix-1 --add-dir " + dir + " --max-budget-usd 5 --fallback-model opus,sonnet --debug-file qa --debug api in " + dir,
	} {
		_, base := newFrom(t, channelRoom(t), "/new kit"+args)
		_, got := newFrom(t, backendChat(t), "/new kit"+args)
		want := base
		want.SessionID, want.Team = got.SessionID, "backend"
		if !reflect.DeepEqual(got, want) {
			t.Errorf("/new kit%s in a team chat wrote %+v, want main chat's %+v with team backend", args, got, want)
		}
	}
}

func TestTheArrivalsMentionIsDraftedInTheChatNewWasTypedIn(t *testing.T) {
	a, f := newFrom(t, backendChat(t), "/new kit")
	a = arrives(a, f.SessionID, "kit", "backend")

	chat := a.roomAt(teamChatID("backend"))
	if got, want := chat.Composer().Value(), "@kit "; got != want {
		t.Errorf("the chat's draft is %q, want %q", got, want)
	}
	if got := a.room.Composer().Value(); got != "" {
		t.Errorf("main chat's draft is %q: the mention belongs to the chat that asked", got)
	}
	if chat.focusName != "kit" {
		t.Errorf("the chat narrowed to %q, want kit: a lone @name narrows as typing it does", chat.focusName)
	}
	if a.focus != teamChatID("backend") {
		t.Errorf("the keys moved to %q: a fresh spawn opens no pane", a.focus)
	}
	if len(a.pendingStarts) != 0 {
		t.Errorf("%d starts are still pending after the agent arrived", len(a.pendingStarts))
	}
}

func TestADraftInTheChatSurvivesTheArrival(t *testing.T) {
	a, f := newFrom(t, backendChat(t), "/new kit")
	a = a.withDraft("hold this")
	a = arrives(a, f.SessionID, "kit", "backend")
	if got := a.roomAt(teamChatID("backend")).Composer().Value(); got != "hold this" {
		t.Errorf("the chat's draft is %q after the arrival, want it untouched", got)
	}
	if got := a.room.Composer().Value(); got != "" {
		t.Errorf("main chat's draft is %q: a chat's own draft in the way does not send the mention elsewhere", got)
	}
}

// A chat closed while the agent starts leaves the mention where it has always gone.
func TestTheMentionFallsBackToMainChatWhenTheChatIsGone(t *testing.T) {
	a, f := newFrom(t, backendChat(t), "/new kit")
	a = a.closeChat(teamChatID("backend"))
	a = arrives(a, f.SessionID, "kit", "backend")
	if got := a.room.Composer().Value(); got != "@kit " {
		t.Errorf("main chat's draft is %q, want %q", got, "@kit ")
	}
}

// Main chat and a conversation keep drafting into main chat's box.
func TestTheMentionStillGoesToMainChatFromMainChatAndFromAConversation(t *testing.T) {
	for name, a := range map[string]App{
		"main chat":      channelRoom(t),
		"a conversation": channelRoom(t).openDMWith("s1", "sydney"),
	} {
		a, f := newFrom(t, a, "/new kit")
		focus := a.focus
		a = arrives(a, f.SessionID, "kit")
		if got := a.room.Composer().Value(); got != "@kit " {
			t.Errorf("%s: main chat's draft is %q, want %q", name, got, "@kit ")
		}
		if a.focus != focus {
			t.Errorf("%s: the keys moved from %q to %q", name, focus, a.focus)
		}
	}
}

// Each start remembers its own pane, whatever order the agents arrive in.
func TestTwoNewsInFlightFromTwoPanesEachDraftInTheirOwn(t *testing.T) {
	a := backendChat(t).openInNewPane(teamChatID("frontend"), "frontend")
	a, first := newFrom(t, a, "/new kit") // typed in the frontend chat, which holds the keys
	a = a.withFocus(teamChatID("backend"))
	a, second := newFrom(t, a, "/new juno")
	if first.Team != "frontend" || second.Team != "backend" {
		t.Fatalf("the spawns' teams are %q and %q, want frontend and backend", first.Team, second.Team)
	}
	st := channelReport(append(channelSessions(),
		newcomer(second.SessionID, "juno", "dev-5748", "backend"),
		newcomer(first.SessionID, "kit", "dev-5748", "frontend"))...)
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: st})
	for chat, want := range map[string]string{"backend": "@juno ", "frontend": "@kit "} {
		if got := a.roomAt(teamChatID(chat)).Composer().Value(); got != want {
			t.Errorf("the %s chat's draft is %q, want %q", chat, got, want)
		}
	}
	if got := a.room.Composer().Value(); got != "" {
		t.Errorf("main chat's draft is %q", got)
	}
}

func TestTheNoTeamChatTakesTheMentionOfAnAgentItStarted(t *testing.T) {
	a, f := newFrom(t, noTeamChat(t), "/new kit")
	if f.Team != "" {
		t.Fatalf("the spawn's team is %q, want none", f.Team)
	}
	a = arrives(a, f.SessionID, "kit")
	if got := a.roomAt(teamChatID(core.NoTeamName)).Composer().Value(); got != "@kit " {
		t.Errorf("the no team chat's draft is %q, want %q", got, "@kit ")
	}
	if got := a.room.Composer().Value(); got != "" {
		t.Errorf("main chat's draft is %q", got)
	}
}

// A discarded App's wait never sees a later App's: the map is copied on write.
func TestAStartsPaneIsKeptByAMapNoOtherAppShares(t *testing.T) {
	first := newRoomApp(t).awaitingStart("a1", "team:backend")
	second := first.awaitingStart("b2", "")
	if _, leaked := first.pendingStarts["b2"]; leaked {
		t.Error("a later wait was written into the earlier App's map")
	}
	if got := second.pendingStarts["a1"]; got != "team:backend" {
		t.Errorf("the earlier start's pane is %q after another was added", got)
	}
	if settled := second.startSettled("a1"); len(settled.pendingStarts) != 1 {
		t.Errorf("settling a1 left %v", settled.pendingStarts)
	} else if _, ok := settled.pendingStarts["b2"]; !ok {
		t.Errorf("settling a1 settled b2 too: %v", settled.pendingStarts)
	}
	if _, kept := second.pendingStarts["a1"]; !kept {
		t.Error("settling wrote into the App it was called on")
	}
}

func TestTheStartedNoticeSaysWhichTeamTheAgentJoined(t *testing.T) {
	a := newRoomApp(t)
	for _, tc := range []struct {
		name string
		s    rpc.SessionStatus
		want string
	}{
		{"on a team", newcomer("n1", "kit", "dev-5748", "backend"), "@kit started in dev-5748 · joined @backend"},
		{"unlabelled", newcomer("n1", "kit", "", "backend"), "@kit started · joined @backend"},
		{"on two", newcomer("n1", "kit", "dev-5748", "backend", "frontend"), "@kit started in dev-5748 · joined @backend, @frontend"},
		{"on none", newcomer("n1", "kit", "dev-5748"), "@kit started in dev-5748"},
	} {
		if got := a.startedNotice(tc.s); got != tc.want {
			t.Errorf("%s: the notice is %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A daemon from before the field starts the agent on no team: the notice reads the
// report, so it claims no join, and the mention goes where the agent is.
func TestAnAgentTheReportPutsOnNoTeamIsNeitherAnnouncedAsJoinedNorMentionedInTheChat(t *testing.T) {
	a, f := newFrom(t, backendChat(t), "/new kit")
	a = arrives(a, f.SessionID, "kit")
	if notice.Count("@kit started in dev-5748 · joined @backend") != 0 {
		t.Error("the notice says kit joined backend when the report puts it on no team")
	}
	if notice.Count("@kit started in dev-5748") != 1 {
		latest, _ := notice.Latest()
		t.Errorf("the plain started notice is missing (the latest is %q)", latest.Text)
	}
	if got := a.roomAt(teamChatID("backend")).Composer().Value(); got != "" {
		t.Errorf("the backend chat's draft is %q: kit is not in it", got)
	}
	if got := a.room.Composer().Value(); got != "@kit " {
		t.Errorf("main chat's draft is %q, want %q", got, "@kit ")
	}
}

func TestTheArrivalSaysTheTeamTheAgentJoined(t *testing.T) {
	a, f := newFrom(t, backendChat(t), "/new kit")
	_ = arrives(a, f.SessionID, "kit", "backend")
	const want = "@kit started in dev-5748 · joined @backend"
	if notice.Count(want) != 1 {
		latest, _ := notice.Latest()
		t.Errorf("no notice says %q (the latest is %q)", want, latest.Text)
	}
}
