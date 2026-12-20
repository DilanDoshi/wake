package ui

// /pause: esc for one agent or a whole team. It interrupts the members that are
// mid-turn and leaves the rest alone - above all a blocked one, whose ask the
// interrupt would withdraw as though it were answered no (decisions.md,
// 2026-12-19).

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// pauseRoom is backendRoom with the backend team in every state a member can be
// in: sydney idle, thea working, rhea silent, juno blocked. Its manager wears the
// tag and is working, which a team verb still may not reach.
func pauseRoom(t *testing.T) App {
	t.Helper()
	return backendRoom(t,
		rpc.SessionStatus{ID: "s6", Name: "rhea", Team: "backend", State: rpc.StateSilent},
		rpc.SessionStatus{ID: "s7", Name: "juno", Team: "backend", State: rpc.StateBlocked},
	).withRoster(rpc.SessionStatus{ID: "s5", Name: core.ManagerName, Team: "backend", State: rpc.StateWorking})
}

// paused runs one draft in the room and returns the sessions it interrupted.
func paused(t *testing.T, a App, draft string) (App, []string) {
	t.Helper()
	m, cmd := a.withDraft(draft).submit(false)
	next := m.(App)
	if cmd == nil {
		return next, nil
	}
	frames := sentFrames(t, next, cmd)
	for _, f := range frames {
		if f.Kind != rpc.FrameInterrupt {
			t.Fatalf("%q wrote a %q frame; pause interrupts and does nothing else: %+v", draft, f.Kind, frames)
		}
	}
	return next, kindIDs(frames, rpc.FrameInterrupt)
}

// asked gives the agent a permission ask on the event stream, before any report
// says it is blocked.
func asked(t *testing.T, a App, id string) App {
	t.Helper()
	ev := permissionAsk(t)
	ev.SessionID, ev.RequestID = id, "ask-"+id
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: id, Event: &ev})
}

func TestPauseIsAWakeCommand(t *testing.T) {
	a := pauseRoom(t)
	if _, _, handled := a.slash(pauseVerb + " @backend"); !handled {
		t.Fatal("the router did not take /pause, so it went to the agent as a message")
	}
}

// Working and silent are mid-turn; idle, blocked and the manager are not reached.
// One command, so one write, in name order.
func TestPauseATeamInterruptsOnlyTheMidTurnMembers(t *testing.T) {
	_, got := paused(t, pauseRoom(t), pauseVerb+" @backend")

	if !slices.Equal(got, []string{"s6", "s2"}) {
		t.Errorf("/pause @backend interrupted %v, want rhea and thea (s6 s2): sydney is idle, juno is waiting and the manager is no member", got)
	}
}

func TestEveryFormOfPauseInterruptsTheSameMembers(t *testing.T) {
	for _, draft := range []string{pauseVerb + " @backend", "@backend " + pauseVerb, pauseVerb + " @BACKEND"} {
		_, got := paused(t, pauseRoom(t), draft)
		if !slices.Equal(got, []string{"s6", "s2"}) {
			t.Errorf("%q interrupted %v, want s6 and s2", draft, got)
		}
	}
}

// The blocked one is known from the agent's own state, so a pane this window
// never opened on it changes nothing.
func TestPauseSkipsABlockedAgentThisWindowNeverOpened(t *testing.T) {
	a := pauseRoom(t)
	if a.grid.Has("s7") {
		t.Fatal("juno's conversation is open; this check needs one that never was")
	}

	_, got := paused(t, a, pauseVerb+" @juno")

	if len(got) != 0 {
		t.Errorf("/pause @juno interrupted %v: juno is blocked on an ask, and an interrupt reads as a no", got)
	}
}

// The ask can arrive before the report says blocked. It is the fleet's ask, not
// a pane's: nothing here ever opened thea's conversation.
func TestPauseSkipsAnAskThatArrivedBeforeTheReport(t *testing.T) {
	a := asked(t, pauseRoom(t), "s2")
	if a.grid.Has("s2") {
		t.Fatal("thea's conversation is open; this check needs one that never was")
	}

	next, got := paused(t, a, pauseVerb+" @backend")

	if !slices.Equal(got, []string{"s6"}) {
		t.Errorf("/pause @backend interrupted %v, want only rhea: thea has an ask out", got)
	}
	if room := chatText(t, next, ""); !strings.Contains(room, "2 waiting on you") {
		t.Errorf("the line does not count thea with juno as waiting:\n%s", room)
	}
}

func TestPauseDrawsOneMainChatLineNamingWhoStoppedAndWhoWasLeft(t *testing.T) {
	next, _ := paused(t, pauseRoom(t), pauseVerb+" @backend")

	if draft := next.composer().Value(); draft != "" {
		t.Errorf("a pause left %q in the box; it was done, so the draft goes", draft)
	}
	want := "paused 2 of @backend (rhea, thea) · 1 waiting on you, left alone"
	if n := strings.Count(chatText(t, next, ""), want); n != 1 {
		t.Errorf("the main chat carries %q %d times, want once:\n%s", want, n, chatText(t, next, ""))
	}
}

func TestPauseWithNothingMidTurnSaysSoInTheMainChat(t *testing.T) {
	a := pauseRoom(t).withRoster(
		rpc.SessionStatus{ID: "s2", Name: "thea", Team: "backend", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s6", Name: "rhea", Team: "backend", State: rpc.StateIdle},
	)

	next, got := paused(t, a, pauseVerb+" @backend")

	if len(got) != 0 {
		t.Fatalf("nothing was mid-turn and %v was interrupted", got)
	}
	want := "no agent of @backend is mid-turn · 1 waiting on you, left alone"
	if room := chatText(t, next, ""); !strings.Contains(room, want) {
		t.Errorf("the main chat does not say %q:\n%s", want, room)
	}
}

// The report lags a send by a moment; the window knows what it has just written,
// and "stop" straight after "go" is the moment a pause is for.
func TestPauseStopsAMessageSentBeforeTheReportCaughtUp(t *testing.T) {
	a := pauseRoom(t)
	m, cmd := a.withDraft("@sydney start on the tests").submit(false)
	a = m.(App)
	sentFrames(t, a, cmd)
	if state := a.fleet.agents["s1"].State; state != rpc.StateIdle {
		t.Fatalf("sydney reads %q; this check needs a report that has not caught up", state)
	}

	_, got := paused(t, a, pauseVerb+" @sydney")

	if !slices.Equal(got, []string{"s1"}) {
		t.Errorf("/pause @sydney interrupted %v right after a message to sydney, want s1", got)
	}
}

// Esc leaves claude's queue where it is, so pause does: each agent reads it next.
func TestPauseLeavesQueuedMessagesQueued(t *testing.T) {
	a := pauseRoom(t)
	m, cmd := a.withDraft("@thea be careful").submit(false)
	a = m.(App)
	sentFrames(t, a, cmd)
	if len(a.queued["s2"]) != 1 {
		t.Fatalf("the message to working thea is not queued: %+v", a.queued["s2"])
	}

	next, got := paused(t, a, pauseVerb+" @thea")

	if !slices.Equal(got, []string{"s2"}) {
		t.Fatalf("/pause @thea interrupted %v, want s2", got)
	}
	if q := next.queued["s2"]; len(q) != 1 || q[0].wire != "be careful" {
		t.Errorf("thea's queue after the pause is %+v, want the message still waiting", q)
	}
}

func TestPauseOneAgent(t *testing.T) {
	for _, c := range []struct {
		name, draft, line string
		want              []string
	}{
		{"mid-turn", pauseVerb + " @thea", "paused @thea", []string{"s2"}},
		{"mention first", "@thea " + pauseVerb, "paused @thea", []string{"s2"}},
		{"idle", pauseVerb + " @sydney", "@sydney has no turn running", nil},
		{"blocked", pauseVerb + " @juno", "@juno is waiting on you, left alone", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			notice.Reset()
			next, got := paused(t, pauseRoom(t), c.draft)
			if !slices.Equal(got, c.want) {
				t.Errorf("%q interrupted %v, want %v", c.draft, got, c.want)
			}
			if room := chatText(t, next, ""); !strings.Contains(room, c.line) {
				t.Errorf("%q did not say %q:\n%s", c.draft, c.line, room)
			}
		})
	}
}

// The manager is interrupted like esc in its pane: a mention of it is otherwise
// text, and claude has no /pause to read.
func TestPauseReachesTheManagerByEitherForm(t *testing.T) {
	for _, draft := range []string{pauseVerb + " @manager", "@manager " + pauseVerb} {
		next, got := paused(t, pauseRoom(t), draft)
		if !slices.Equal(got, []string{"s5"}) {
			t.Errorf("%q interrupted %v, want the manager (s5) and nothing else", draft, got)
		}
		if room := chatText(t, next, ""); !strings.Contains(room, "paused @manager") {
			t.Errorf("%q did not say the manager was paused:\n%s", draft, room)
		}
	}
}

// A parked or ended target is refused, with a line that says why.
func TestPauseRefusesWhatHasNoTurnToStop(t *testing.T) {
	for _, c := range []struct{ draft, want string }{
		{pauseVerb + " @sydney", "parked"},
		{pauseVerb + " @nobody", noSuchAgent},
		{pauseVerb + " @none", agentPrefix + core.NoTeamName},
		{pauseVerb + " @", pauseVerb + " " + agentPrefix + "<who>"},
		{pauseVerb + " @thea @rhea", pauseVerb + " " + agentPrefix + "<who>"},
	} {
		notice.Reset()
		a := pauseRoom(t).withRoster(rpc.SessionStatus{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateParked})
		next, got := paused(t, a, c.draft)
		if len(got) != 0 {
			t.Errorf("%q interrupted %v", c.draft, got)
		}
		if note := latestNotice(t); !strings.Contains(note, c.want) {
			t.Errorf("%q said %q, want it to carry %q", c.draft, note, c.want)
		}
		if room := chatText(t, next, ""); strings.Contains(room, "paused ") {
			t.Errorf("%q drew a pause line for a refusal:\n%s", c.draft, room)
		}
	}
}

// `@who /pause` is `/pause @who` for any who. A mention nobody live answers to is
// otherwise text to the manager, which holds an interrupt tool and might act on it,
// and `@all` would hand every agent the words.
func TestAMentionedPauseIsNeverSentAsText(t *testing.T) {
	ended := rpc.SessionStatus{ID: "s3", Name: "delta", Team: "frontend", State: rpc.StateEnded}
	parked := rpc.SessionStatus{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateParked}
	for _, c := range []struct{ draft, want string }{
		{"@sydney " + pauseVerb, "parked"},
		{"@delta " + pauseVerb, noSuchAgent},
		{"@nobody " + pauseVerb, noSuchAgent},
		{"@all " + pauseVerb, noSuchAgent},
	} {
		for _, manager := range []bool{true, false} {
			notice.Reset()
			a := pauseRoom(t).withRoster(parked, ended)
			if !manager {
				a = a.withRoster(rpc.SessionStatus{ID: "s5", Name: core.ManagerName, State: rpc.StateEnded})
			}
			_, got := paused(t, a, c.draft) // fails on any frame that is not an interrupt
			if len(got) != 0 {
				t.Errorf("%q (manager %v) interrupted %v", c.draft, manager, got)
			}
			if note := latestNotice(t); !strings.Contains(note, c.want) {
				t.Errorf("%q (manager %v) said %q, want it to carry %q", c.draft, manager, note, c.want)
			}
		}
	}
}

// Bare, in the conversation of an agent that has ended, it says so: "no turn
// running" reads as though it could run one.
func TestBarePauseInAnEndedConversationSaysItEnded(t *testing.T) {
	notice.Reset()
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withAgents("alex").withSize(200, 40)
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateEnded})

	m, cmd := a.withDraft(pauseVerb).submit(false)

	if cmd != nil {
		t.Fatalf("bare /pause on an ended agent wrote %+v", sentFrames(t, m.(App), cmd))
	}
	if note := latestNotice(t); !strings.Contains(note, "@alex has ended") {
		t.Errorf("bare /pause on an ended agent said %q", note)
	}
}

func TestPauseATeamWithNothingRunningSaysSoByEveryForm(t *testing.T) {
	for _, draft := range []string{pauseVerb + " @backend", "@backend " + pauseVerb} {
		notice.Reset()
		a := pauseRoom(t).withRoster(
			rpc.SessionStatus{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateParked},
			rpc.SessionStatus{ID: "s2", Name: "thea", Team: "backend", State: rpc.StateParked},
			rpc.SessionStatus{ID: "s6", Name: "rhea", Team: "backend", State: rpc.StateParked},
			rpc.SessionStatus{ID: "s7", Name: "juno", Team: "backend", State: rpc.StateParked},
		)
		_, got := paused(t, a, draft)
		if len(got) != 0 {
			t.Errorf("%q interrupted %v with nothing running", draft, got)
		}
		if note := latestNotice(t); !strings.Contains(note, resumeVerb+" @backend") {
			t.Errorf("%q said %q, want it to point at %s @backend", draft, note, resumeVerb)
		}
	}
}

// Bare, /pause is the conversation the keys are on, as bare /park is.
func TestBarePauseIsWhatEscWouldStop(t *testing.T) {
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withAgents("alex", "sydney").withSize(200, 40)
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateWorking})

	m, cmd := a.withDraft(pauseVerb).submit(false)

	if f := sentFrame(t, m.(App), cmd); f.Kind != rpc.FrameInterrupt || f.SessionID != "s1" {
		t.Errorf("bare /pause in alex's pane wrote %q for %q, want an interrupt of s1", f.Kind, f.SessionID)
	}
	// Typed away from the main chat, so it is said where the keys are as well.
	if note := latestNotice(t); !strings.Contains(note, "paused @alex") {
		t.Errorf("a pause typed in a conversation said %q there", note)
	}
}

func TestBarePauseInTheMainChatWithNobodyPickedAsksWhich(t *testing.T) {
	notice.Reset()
	_, got := paused(t, pauseRoom(t), pauseVerb)

	if len(got) != 0 {
		t.Fatalf("bare /pause with no agent picked interrupted %v", got)
	}
	if note := latestNotice(t); !strings.Contains(note, "which one?") {
		t.Errorf("bare /pause said %q", note)
	}
}

// A long team's line is wrapped, never cut: the waiting count is at its end.
func TestALongPauseLineKeepsItsWaitingCount(t *testing.T) {
	var sessions []rpc.SessionStatus
	for _, name := range []string{"aaron", "abigail", "adrian", "aisha", "alberto", "alejandra", "amir", "anastasia"} {
		sessions = append(sessions, rpc.SessionStatus{ID: "w-" + name, Name: name, Team: "backend", State: rpc.StateWorking})
	}
	a := settle(pauseRoom(t).withRoster(sessions...).withSize(80, 40))

	next, got := paused(t, a, pauseVerb+" @backend")

	if len(got) != 10 {
		t.Fatalf("interrupted %d agents, want the eight added and rhea and thea", len(got))
	}
	room := strings.Join(strings.Fields(chatText(t, next, "")), " ")
	if !strings.Contains(room, "1 waiting on you, left alone") {
		t.Errorf("the line's end was cut at 80 columns:\n%s", chatText(t, next, ""))
	}
}

// A team's chat draws the line when the team is in it; another team's does not.
func TestAPauseLineDrawsInTheChatsThatHoldItsMembers(t *testing.T) {
	a := backendRoom(t,
		rpc.SessionStatus{ID: "s6", Name: "rhea", Team: "backend", State: rpc.StateSilent},
		rpc.SessionStatus{ID: "s7", Name: "juno", Team: "backend", State: rpc.StateBlocked},
	)
	a = settle(a.withSize(300, 40))
	a = a.openInNewPane(teamChatID("frontend"), "frontend")
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a = a.withFocus("").resizePanes().retarget()

	next, _ := paused(t, a, pauseVerb+" @backend")

	if room := chatText(t, next, teamChatID("backend")); !strings.Contains(room, "paused 2 of @backend") {
		t.Errorf("backend's chat does not show its own pause:\n%s", room)
	}
	if room := chatText(t, next, teamChatID("frontend")); strings.Contains(room, "paused 2 of @backend") {
		t.Errorf("frontend's chat shows backend's pause:\n%s", room)
	}
}

// The mention can end at any space, a newline included (⌥↵, ⌃J), as core.Resolve
// splits it.
func TestAPauseAfterANewlineIsStillAPause(t *testing.T) {
	for _, draft := range []string{"@manager\n" + pauseVerb, "@all\n" + pauseVerb, "@nobody\n" + pauseVerb} {
		a := pauseRoom(t)
		a = a.withComposerFor("", a.composer().WithDraft(draft))
		m, cmd := a.submit(false)
		if cmd == nil {
			continue
		}
		for _, f := range sentFrames(t, m.(App), cmd) {
			if f.Kind != rpc.FrameInterrupt {
				t.Errorf("%q wrote %q %q: a pause is never sent as text", draft, f.Kind, f.Text)
			}
		}
	}
}

// The line is at the bottom of the chat, so a reader scrolled back would see
// nothing happen: it is said on the notice row as well. A reader at the bottom
// sees the line, and gets no second one.
func TestAPauseIsSaidWhereAScrolledBackReaderSeesIt(t *testing.T) {
	a := settle(pauseRoom(t).withSize(120, 24))
	for i := range 80 {
		a = a.applyFrame(eventFrame("s3", fmt.Sprintf("delta line %d", i)))
	}
	a = settle(a)

	notice.Reset()
	a, _ = paused(t, a, pauseVerb+" @juno") // the box is empty after, ready for the next
	if n, ok := notice.Latest(); ok {
		t.Errorf("at the newest line a pause also said %q: the line itself is in view", n.String())
	}

	a.room.tr = a.room.tr.scrolledUp(20)
	notice.Reset()
	paused(t, a, pauseVerb+" @juno")
	if note := latestNotice(t); !strings.Contains(note, "@juno is waiting on you") {
		t.Errorf("scrolled back, a pause said %q", note)
	}
}

// Bare, it is the conversation holding the keys, whatever the sidebar has picked.
func TestBarePauseInAConversationIgnoresTheSidebarsPick(t *testing.T) {
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withAgents("alex", "sydney").withSize(200, 40)
	a = a.withRoster(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateWorking},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateWorking},
	)
	a.roster = Roster{Selected: "s2"}

	m, cmd := a.withDraft(pauseVerb).submit(false)

	if f := sentFrame(t, m.(App), cmd); f.SessionID != "s1" {
		t.Errorf("bare /pause in alex's conversation interrupted %q, want alex", f.SessionID)
	}
}

// The main chat shows the line it was typed into even when the channel is
// another team's.
func TestAPauseLineDrawsInTheChannelItWasTypedIn(t *testing.T) {
	a := backendRoom(t,
		rpc.SessionStatus{ID: "s6", Name: "rhea", Team: "backend", State: rpc.StateWorking},
	).selectChannel("frontend")

	next, _ := paused(t, a, pauseVerb+" @backend")

	if room := chatText(t, next, ""); !strings.Contains(room, "paused 2 of @backend") {
		t.Errorf("typed in frontend's channel, the line is missing:\n%s", room)
	}
}

// Every member's chat holds the line, not only the ones that were stopped.
func TestAPauseWithNothingToStopStillDrawsInTheTeamsChat(t *testing.T) {
	a := backendRoom(t).withSize(300, 40)
	a = settle(a).openInNewPane(teamChatID("backend"), "backend")
	a = a.withFocus("").resizePanes().retarget()
	a = a.withRoster(
		rpc.SessionStatus{ID: "s2", Name: "thea", Team: "backend", State: rpc.StateIdle},
	)

	next, got := paused(t, a, pauseVerb+" @backend")

	if len(got) != 0 {
		t.Fatalf("nothing was mid-turn and %v was interrupted", got)
	}
	if chat := chatText(t, next, teamChatID("backend")); !strings.Contains(chat, "no agent of @backend is mid-turn") {
		t.Errorf("backend's chat does not say so:\n%s", chat)
	}
}
