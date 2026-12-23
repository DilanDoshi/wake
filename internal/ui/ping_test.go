package ui

// /ping (the owner's 2026-12-23 trial): one signal through the terminal writer
// when the fleet first needs you while this window is in the background, and
// one when an agent named by `/ping @who` ends its turn. Never per frame, never
// a process, and a terminal that reports no focus is never pinged on its own.

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// titleWrites are the OSC 2 titles every window writes as it opens; they end in
// the same BEL a bell is, so they are taken out before a test counts either.
var titleWrites = regexp.MustCompile("\x1b\\]2;[^\x07]*\x07")

// pingsOf is what a window wrote to its terminal that is not a title.
func pingsOf(out *syncBuffer) string { return titleWrites.ReplaceAllString(out.String(), "") }

func osc9(text string) string { return ansi.Notify(pingWords + text) }

func session(id, name, state string) rpc.SessionStatus {
	return rpc.SessionStatus{ID: id, Name: name, State: state}
}

// pingWindow is a room with a terminal to write to, told to ping the way a
// terminal that shows notifications is (notify) or with a bell.
func pingWindow(t *testing.T, notify bool) (App, *syncBuffer) {
	t.Helper()
	fresh(t)
	out := &syncBuffer{}
	a := NewRoomApp(newRecorder(t), Stream{}, nil).WithOutput(out).WithPing(Ping{Notify: notify})
	return nudged(t, a), out
}

// reported folds a fleet report and runs what the seam hands back.
func reported(t *testing.T, a App, sessions ...rpc.SessionStatus) App {
	t.Helper()
	return nudged(t, a.applyStatus(&rpc.Status{Running: true, Sessions: sessions}))
}

func idleFleet() []rpc.SessionStatus {
	return []rpc.SessionStatus{session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateIdle)}
}

// The first agent to need you pings once, naming it, while the window is away.
//
// Mutation check: dropping the windowBlurred test fails the focused window's test
// below; dropping the baseline fails the window-opens test.
func TestTheFirstAgentToNeedYouPingsOnceWhileTheWindowIsAway(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))

	if got, want := pingsOf(out), osc9("iris needs you"); got != want {
		t.Errorf("the terminal was written %q, want %q", got, want)
	}
}

// A second block while something already waits is not a ping, and neither is a
// third; the count has to come back to nothing first.
func TestAnotherBlockWhileOneWaitsDoesNotPingButTheNextAfterNothingWaitsDoes(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked))
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("iris needs you"); got != want {
		t.Fatalf("one at a time, the terminal was written %q, want only %q", got, want)
	}

	a = reported(t, a, idleFleet()...)
	reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("iris needs you")+osc9("kai needs you"); got != want {
		t.Errorf("after nothing waited, the terminal was written %q, want %q", got, want)
	}
}

// A window with the keyboard is looked at; a terminal that never reports focus
// reads as one. A block seen while focused owes nothing later: the window goes
// away with it still waiting, and only a count that returns to nothing rings.
func TestAFocusedWindowIsNeverPingedAndABlockItSawIsNotOwedLater(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	if got := pingsOf(out); got != "" {
		t.Fatalf("a window that never reported being away was written %q", got)
	}

	a, _ = windowBlur(a)
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked))
	if got := pingsOf(out); got != "" {
		t.Errorf("a block that arrived behind one this window saw was written %q", got)
	}
}

// An agent already waiting when the window opens is the baseline, not news.
func TestAnAgentAlreadyWaitingWhenTheWindowOpensIsNotAPing(t *testing.T) {
	a, out := pingWindow(t, true)
	a, _ = windowBlur(a)
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	if got := pingsOf(out); got != "" {
		t.Errorf("the first report of a window was written %q", got)
	}
}

// Several agents blocking in one report are one ping that counts them.
func TestSeveralAgentsBlockingTogetherArePingedOnce(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked), session("s3", "lee", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("iris and 2 more need you"); got != want {
		t.Errorf("the terminal was written %q, want %q", got, want)
	}
}

// Off is silent but keeps counting, so turning it on while something waits is
// not a ping and the next block after nothing waits is.
func TestPingOffSilencesAndKeepsCounting(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	a, _ = a.pingCmd("off")
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	a, _ = a.pingCmd("on")
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked))
	if got := pingsOf(out); got != "" {
		t.Fatalf("a window with ping off, then on behind a waiting agent, was written %q", got)
	}
	a = reported(t, a, idleFleet()...)
	reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("kai needs you"); got != want {
		t.Errorf("after ping came back on, the terminal was written %q, want %q", got, want)
	}
}

// A name is an escape sequence's payload: nothing in it may end the sequence or
// open another, and a name with nothing left is not a ping with no words.
func TestAPingCarriesNothingATerminalActsOn(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "ir\x1b]0;x\x07is", rpc.StateIdle))
	a, _ = windowBlur(a)
	reported(t, a, session("s1", "ir\x1b]0;x\x07is", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("ir]0;xis needs you"); got != want {
		t.Errorf("the terminal was written %q, want %q", got, want)
	}
}

// A terminal that shows no notification is rung: a bell, and nothing else.
func TestAPingIsABellWhereNoNotificationIsKnown(t *testing.T) {
	a, out := pingWindow(t, false)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	if got, want := pingsOf(out), "\a"; got != want {
		t.Errorf("the terminal was written %q, want a bell", got)
	}
}

// /ping @who arms exactly one ping for the end of that agent's turn, focused or
// not: the operator asked for it by name, and a terminal that reports no focus
// has no other way to be told.
func TestAnArmedAgentPingsOnceWhenItsTurnEnds(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateWorking), session("s2", "kai", rpc.StateIdle))
	a, _ = a.pingCmd("@iris")
	if n, _ := notice.Latest(); !strings.Contains(n.Text, "iris") {
		t.Errorf("arming said %q, want it to name iris", n.Text)
	}
	a = reported(t, a, session("s1", "iris", rpc.StateWorking), session("s2", "kai", rpc.StateBlocked))
	if got := pingsOf(out); got != "" {
		t.Fatalf("a turn still running was written %q", got)
	}
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateIdle))
	if got, want := pingsOf(out), osc9("iris finished its turn"); got != want {
		t.Fatalf("the end of the turn wrote %q, want %q", got, want)
	}

	a = reported(t, a, session("s1", "iris", rpc.StateWorking), session("s2", "kai", rpc.StateIdle))
	reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateIdle))
	if got, want := pingsOf(out), osc9("iris finished its turn"); got != want {
		t.Errorf("the next turn wrote %q more, want a one-shot spent", strings.TrimPrefix(got, want))
	}
}

// There has to be a turn to wait for, an agent to wait on, and ping on.
func TestPingArmsOnlyAnAgentWithATurnToWaitFor(t *testing.T) {
	for _, tc := range []struct {
		why  string
		arg  string
		off  bool
		with []rpc.SessionStatus
	}{
		{why: "an idle agent", arg: "@iris", with: []rpc.SessionStatus{session("s1", "iris", rpc.StateIdle)}},
		{why: "a parked agent", arg: "@iris", with: []rpc.SessionStatus{session("s1", "iris", rpc.StateParked)}},
		{why: "nobody of that name", arg: "@ghost", with: []rpc.SessionStatus{session("s1", "iris", rpc.StateWorking)}},
		{why: "a name with no @", arg: "iris", with: []rpc.SessionStatus{session("s1", "iris", rpc.StateWorking)}},
		{why: "ping off", arg: "@iris", off: true, with: []rpc.SessionStatus{session("s1", "iris", rpc.StateWorking)}},
	} {
		a, out := pingWindow(t, true)
		a = reported(t, a, tc.with...)
		if tc.off {
			a, _ = a.pingCmd("off")
		}
		a, _ = a.pingCmd(tc.arg)
		if len(a.pinger.armed) != 0 {
			t.Errorf("%s was armed", tc.why)
		}
		reported(t, a, session("s1", "iris", rpc.StateWorking))
		reported(t, a, session("s1", "iris", rpc.StateIdle))
		if got := pingsOf(out); got != "" {
			t.Errorf("%s wrote %q", tc.why, got)
		}
	}
}

// An arm is forgotten with its agent: an end or a park is no turn ending.
func TestAnArmedAgentThatEndsOrParksIsForgotten(t *testing.T) {
	for _, gone := range []string{rpc.StateEnded, rpc.StateParked} {
		a, out := pingWindow(t, true)
		a = reported(t, a, session("s1", "iris", rpc.StateWorking))
		a, _ = a.pingCmd("@iris")
		a = reported(t, a, session("s1", "iris", gone))
		a = reported(t, a, session("s1", "iris", rpc.StateWorking))
		reported(t, a, session("s1", "iris", rpc.StateIdle))
		if got := pingsOf(out); got != "" {
			t.Errorf("after the agent went %s, a later turn wrote %q", gone, got)
		}
	}
}

// One report is one write, whatever it holds: an agent that needs you and one
// that finished are a single ping with both facts.
func TestOneReportRingsOnceWhateverItHolds(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateWorking), session("s2", "kai", rpc.StateIdle))
	a, _ = a.pingCmd("@iris")
	a, _ = windowBlur(a)
	reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("kai needs you · iris finished its turn"); got != want {
		t.Errorf("the terminal was written %q, want %q", got, want)
	}
}

// /ping says what it is, switches, and refuses a word it did not read.
func TestPingBareSaysItsStateAndOnOffSwitch(t *testing.T) {
	a, _ := pingWindow(t, true)
	said := func() string { n, _ := notice.Latest(); return n.Text }

	a, _ = a.pingCmd("")
	if got := said(); got != pingIsOn {
		t.Errorf("bare /ping said %q, want %q", got, pingIsOn)
	}
	a, _ = a.pingCmd("off")
	if got := said(); got != pingIsOff {
		t.Errorf("/ping off said %q, want %q", got, pingIsOff)
	}
	a, _ = a.pingCmd("")
	if got := said(); got != pingIsOff {
		t.Errorf("bare /ping after off said %q, want %q", got, pingIsOff)
	}
	a, _ = a.pingCmd("loud")
	if got := said(); got != pingUsage {
		t.Errorf("/ping loud said %q, want the usage %q", got, pingUsage)
	}
	if a.pinger.off != true {
		t.Error("a word /ping did not read switched it")
	}
}

// The command is Wake's, in the closed set the router reads.
func TestPingIsOneOfWakesCommands(t *testing.T) {
	if _, ok := commands[pingCommand]; !ok {
		t.Errorf("%s is not in Wake's closed set of slash commands", pingVerb)
	}
}
