package ui

// What the no-team chat sends: a plain line goes to every live agent with no team,
// once each, through the one router as `@none <line>`, never to the manager - which
// `@manager` reaches - and `@none` is an address in the room too.

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

var looseAgents = []string{"s4", "s6", "s7"} // iris, kit and juno

func TestAPlainLineInTheNoTeamChatReachesEachLooseAgentOnceAndNotTheManager(t *testing.T) {
	_, ids, frames := sentIDs(t, noTeamChat(t), "hold the deploy until the schema lands")
	if !slices.Equal(ids, looseAgents) {
		t.Fatalf("a plain line wrote to %v, want iris, kit and juno once each: %v", ids, looseAgents)
	}
	for _, f := range frames {
		if f.Kind == rpc.FrameSend && strings.Contains(f.Text, "@none") {
			t.Errorf("the word none went to %s as words: %q", f.SessionID, f.Text)
		}
	}
}

func TestAnImageAloneInTheNoTeamChatGoesToTheLooseAgentsAndNotTheManager(t *testing.T) {
	a := noTeamChat(t)
	a = a.withComposer(a.composer().Attach(imageBlockFor(t))).retarget()
	a, cmd := keyed(a, tea.KeyMsg{Type: tea.KeyEnter})
	ids := kindIDs(sentFrames(t, a, cmd), rpc.FrameSend)
	slices.Sort(ids)
	if !slices.Equal(ids, looseAgents) {
		t.Errorf("an image alone wrote to %v, want %v", ids, looseAgents)
	}
}

func TestAtManagerAndAtNameInTheNoTeamChatKeepTheirOwnAddressee(t *testing.T) {
	if _, ids, _ := sentIDs(t, noTeamChat(t), "@manager how is the fleet?"); !slices.Equal(ids, []string{"s5"}) {
		t.Errorf("@manager wrote to %v, want the manager alone", ids)
	}
	if _, ids, _ := sentIDs(t, noTeamChat(t), "@kit status?"); !slices.Equal(ids, []string{"s6"}) {
		t.Errorf("@kit wrote to %v, want kit alone", ids)
	}
	if _, ids, _ := sentIDs(t, noTeamChat(t), "@sydney status?"); !slices.Equal(ids, []string{"s1"}) {
		t.Errorf("@sydney wrote to %v: a name outside the group is still that agent", ids)
	}
}

func TestALineTypedInTheNoTeamChatIsRecordedWithNoneInTheOtherRooms(t *testing.T) {
	a, _, _ := sentIDs(t, noTeamChat(t), "hold the deploy")
	if room := chatText(t, a, ""); !strings.Contains(room, "@none hold the deploy") {
		t.Errorf("the left room records the line with no addressee:\n%s", room)
	}
	if chat := chatText(t, a, teamChatID(core.NoTeamName)); !strings.Contains(chat, "hold the deploy") || strings.Contains(chat, "@none hold the deploy") {
		t.Errorf("the chat does not echo the line as typed:\n%s", chat)
	}
}

func TestATargetLineInTheNoTeamChatNamesNoneAndCountsTheLooseAgentsAlone(t *testing.T) {
	for _, draft := range []string{"", "hold", "@none hold"} {
		got := noTeamChat(t).withDraft(draft).composer().Target()
		if !strings.Contains(got, "@none") || !strings.Contains(got, "3 turns") {
			t.Errorf("%q: the target line is %q, want @none and the three loose agents", draft, got)
		}
	}
}

// With nobody running but the manager the router would hand `@none words` to the
// manager as literal text, so the chat refuses first and keeps the draft.
func TestAPlainLineWithOnlyTheManagerRunningIsRefusedAndKept(t *testing.T) {
	sessions := noTeamSessions()
	for _, i := range []int{3, 5, 6} { // iris, kit, juno
		sessions[i].State = rpc.StateParked
	}
	managerOnly := func() App {
		a := noTeamRoom(t).applyStatus(channelReport(sessions...)).openInNewPane(teamChatID(core.NoTeamName), core.NoTeamName)
		if a.focus != teamChatID(core.NoTeamName) {
			t.Fatalf("setup: the box holds the manager and opened no chat (focus %q)", a.focus)
		}
		return a
	}
	for _, draft := range []string{"anyone there?", "@none anyone there?"} {
		next, ids, _ := sentIDs(t, managerOnly(), draft)
		if len(ids) != 0 {
			t.Fatalf("%q reached %v: it must never fall through to the manager", draft, ids)
		}
		n, ok := notice.Latest()
		if !ok || !strings.Contains(n.Text, "no agent without a team is running") || !strings.Contains(n.Text, "@manager") {
			t.Errorf("%q: notice %q, want the refusal that names the manager's address", draft, n.Text)
		}
		if got := next.composer().Value(); got != draft {
			t.Errorf("the draft is %q after a refused send, want %q kept", got, draft)
		}
	}
	if _, ids, _ := sentIDs(t, managerOnly(), "@manager are you there?"); !slices.Equal(ids, []string{"s5"}) {
		t.Errorf("@manager wrote to %v, want the manager alone", ids)
	}
}

func TestNoneIsAnAddressInTheMainRoomToo(t *testing.T) {
	a, ids, _ := sentIDs(t, noTeamRoom(t), "@none ship the notes")
	if !slices.Equal(ids, looseAgents) {
		t.Fatalf("@none in the room wrote to %v, want %v", ids, looseAgents)
	}
	if room := chatText(t, a, ""); !strings.Contains(room, "@none ship the notes") {
		t.Errorf("the room did not record the line as typed:\n%s", room)
	}
	// A bare mention is held, as @team's is.
	if _, ids, _ := sentIDs(t, noTeamRoom(t), "@none"); len(ids) != 0 {
		t.Errorf("a bare @none wrote to %v", ids)
	}
	// With the loose agents gone it is no route and passes to the manager as text, as an empty team's does.
	sessions := noTeamSessions()
	for _, i := range []int{3, 5, 6} {
		sessions[i].State = rpc.StateParked
	}
	if _, ids, _ := sentIDs(t, noTeamRoom(t).applyStatus(channelReport(sessions...)), "@none ship it"); !slices.Equal(ids, []string{"s5"}) {
		t.Errorf("@none with nobody loose wrote to %v, want it left for the manager as the room does an empty team", ids)
	}
}

func TestALoneNoneNarrowsTheRoomToTheLooseAgentsThreads(t *testing.T) {
	a := noTeamRoom(t).withDraft("@none ")
	if got, want := a.room.focus, joinIDs(looseAgents); got != want {
		t.Errorf("the room's focus is %q, want the loose agents' threads %q", got, want)
	}
	room := chatText(t, a, "")
	if !strings.Contains(room, "kit triaging the flaky test") || strings.Contains(room, "sydney migrations green") {
		t.Errorf("the room is not narrowed to the loose agents:\n%s", room)
	}
}

// The agents a team verb would reach by `@none` are not its to reach: no spelling
// of park or quit takes every loose agent at once.
func TestTeamVerbsRefuseNone(t *testing.T) {
	for _, draft := range []string{"/park @none", "/quit @none", "@none /park", "@none /quit"} {
		for name, a := range map[string]App{"room": noTeamRoom(t), "chat": noTeamChat(t)} {
			notice.Reset() // a stale refusal from the other pane must not pass for this one
			next, cmd := typeAndSubmit(a, draft)
			if cmd != nil {
				if got := kindIDs(sentFrames(t, next.(App), cmd), rpc.FramePark); len(got) != 0 {
					t.Errorf("%s: %q parked %v", name, draft, got)
				}
				if got := kindIDs(sentFrames(t, next.(App), cmd), rpc.FrameStop); len(got) != 0 {
					t.Errorf("%s: %q stopped %v", name, draft, got)
				}
			}
			if next.(App).picker.Open() {
				t.Errorf("%s: %q opened a confirm over the loose agents", name, draft)
			}
			if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "@none") || !strings.Contains(n.Text, "not a team") {
				t.Errorf("%s: %q: notice %q, want the refusal that says none is no team", name, draft, n.Text)
			}
		}
	}
}

// The `@` menu offers what Resolve routes: `@none` while a loose agent is live,
// tagged `(no team)`, and never when nobody would receive it.
func TestTheMenuOffersNoneExactlyWhenItRoutes(t *testing.T) {
	routes := func(a App) bool {
		return core.Resolve("@none x", a.live(), a.service()).Team == core.NoTeamName
	}
	loose := noTeamRoom(t).withDraft("@no")
	if !routes(loose) || !slices.Contains(loose.completion.offers, agentPrefix+core.NoTeamName) {
		t.Fatalf("with loose agents live: routes=%v offers=%v, want @none offered", routes(loose), loose.completion.offers)
	}
	if got := loose.completion.rowLabel(agentPrefix+core.NoTeamName, 200); got != agentPrefix+core.NoTeamName+noTeamMenuSuffix {
		t.Errorf("the offer is labelled %q, want the tag that says it is the agents with no team", got)
	}
	teamed := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(channelSessions()[:3]...)).withDraft("@no")
	if routes(teamed) || slices.Contains(teamed.completion.offers, agentPrefix+core.NoTeamName) {
		t.Errorf("with every agent teamed: routes=%v offers=%v, want @none not offered", routes(teamed), teamed.completion.offers)
	}
}

// An outside session called none is never reached from the room's leading `@`, since
// `@none` routes to the loose agents first, so the menu does not offer it.
func TestARoutedNameIncludesNoneExactlyWhenItRoutes(t *testing.T) {
	if !noTeamRoom(t).routedNames()[core.NoTeamName] {
		t.Error("with loose agents live, an outside session named none would be offered a route it never gets")
	}
	teamed := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(channelSessions()[:3]...))
	if teamed.routedNames()[core.NoTeamName] {
		t.Error("with every agent teamed, none routes nowhere and a session of that name is still reachable")
	}
}

// A line that opens with a path-like `@` keeps its own addressee in a chat, as in the room:
// nothing names an agent, so the manager gets it as written.
func TestAPathLedLineInTheNoTeamChatGoesWhereTheRoomSendsIt(t *testing.T) {
	if _, ids, _ := sentIDs(t, noTeamChat(t), "@src/main.go explain this"); !slices.Equal(ids, []string{"s5"}) {
		t.Errorf("a line led by a file mention wrote to %v, want the manager as in the room", ids)
	}
}

// The refusal names the manager only while one is running to be reached.
func TestTheNoTeamRefusalNamesTheManagerOnlyWhileItRuns(t *testing.T) {
	sessions := noTeamSessions()
	for _, i := range []int{3, 5, 6} {
		sessions[i].State = rpc.StateParked // iris, kit, juno
	}
	sessions[4].State = rpc.StateEnded // the manager
	a := noTeamRoom(t).applyStatus(channelReport(sessions...)).openInNewPane(teamChatID(core.NoTeamName), core.NoTeamName)
	if a.focus != teamChatID(core.NoTeamName) {
		t.Fatalf("setup: the parked loose agents opened no chat (focus %q)", a.focus)
	}
	sentIDs(t, a, "anyone there?")
	n, ok := notice.Latest()
	if !ok || !strings.Contains(n.Text, "no agent without a team is running") || !strings.Contains(n.Text, "/resume <name> wakes one") {
		t.Errorf("notice %q, want the refusal and the way back", n.Text)
	}
	if strings.Contains(n.Text, "@manager") {
		t.Errorf("notice %q names a manager that is not running", n.Text)
	}
}

// A live agent that already wears the word (named before the daemon reserved it) wins it, as
// core.Resolve reads it: a verb takes that agent and the menu offers one plain `@none`.
func TestALiveAgentNamedNoneStillWinsTheWord(t *testing.T) {
	sessions := append(noTeamSessions(), rpc.SessionStatus{ID: "s9", Name: core.NoTeamName, State: rpc.StateIdle})
	room := func() App { return noTeamRoom(t).applyStatus(channelReport(sessions...)) }
	m, cmd := typeAndSubmit(room(), "/park @none")
	if got := kindIDs(sentFrames(t, m.(App), cmd), rpc.FramePark); !slices.Equal(got, []string{"s9"}) {
		t.Errorf("/park @none parked %v, want the agent named none alone", got)
	}
	offers := room().withDraft("@no").completion.offers
	if n := strings.Count(strings.Join(offers, " "), agentPrefix+core.NoTeamName); n != 1 {
		t.Errorf("the menu offers @none %d times in %v, want the agent's once", n, offers)
	}
	if got := room().withDraft("@no").completion.rowLabel(agentPrefix+core.NoTeamName, 200); got != agentPrefix+core.NoTeamName {
		t.Errorf("the offer is labelled %q, want it untagged: it is an agent", got)
	}
}
