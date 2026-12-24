package ui

// /ping (the owner's 2026-12-23 trial): one signal through the terminal writer when
// an agent starts waiting on you while this window is in the background (at most one
// a minute), and one when an agent named by `/ping @who` ends its turn. Never per
// frame, never a process, and a terminal that reports no focus is never pinged on its own.

import (
	"regexp"
	"strings"
	"testing"
	"time"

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

// pingEpoch is the pinned clock the cooldown tests count from; pingClockAt moves it.
var pingEpoch = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

func pingClockAt(after time.Duration) { clock = func() time.Time { return pingEpoch.Add(after) } }

func idleFleet() []rpc.SessionStatus {
	return []rpc.SessionStatus{session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateIdle)}
}

// An agent that starts waiting pings, naming it, while the window is away.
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

// An agent that starts waiting rings, whatever else already waits; a start inside the
// cooldown of the last ping rings nothing and is never rung for later; the first start
// after it rings and counts everyone still waiting. The boundary is the cooldown itself.
func TestABlockInsideTheCooldownRingsNothingAndTheFirstAfterItCountsEveryoneWaiting(t *testing.T) {
	holdClock(t, pingEpoch)
	a, out := pingWindow(t, true)
	four := func(iris, kai, lee, mia string) []rpc.SessionStatus {
		return []rpc.SessionStatus{session("s1", "iris", iris), session("s2", "kai", kai), session("s3", "lee", lee), session("s4", "mia", mia)}
	}
	idle, blocked := rpc.StateIdle, rpc.StateBlocked
	a = reported(t, a, four(idle, idle, idle, idle)...)
	a, _ = windowBlur(a)

	a = reported(t, a, four(blocked, idle, idle, idle)...)
	pingClockAt(pingCooldown / 2)
	a = reported(t, a, four(blocked, blocked, idle, idle)...)
	pingClockAt(pingCooldown - time.Nanosecond)
	a = reported(t, a, four(blocked, blocked, blocked, idle)...)
	if got, want := pingsOf(out), osc9("iris needs you"); got != want {
		t.Fatalf("inside the cooldown the terminal was written %q, want only %q", got, want)
	}

	pingClockAt(pingCooldown)
	reported(t, a, four(blocked, blocked, blocked, blocked)...)
	if got, want := pingsOf(out), osc9("iris needs you")+osc9("mia and 3 more need you"); got != want {
		t.Errorf("at the cooldown the terminal was written %q, want %q", got, want)
	}
}

// One agent left waiting never silences the next: that is what the cooldown replaced
// "the count back at nothing" for.
func TestAnAgentStillWaitingNeverSilencesTheNextOne(t *testing.T) {
	holdClock(t, pingEpoch)
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	pingClockAt(time.Hour)
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("iris needs you")+osc9("kai and 1 more need you"); got != want {
		t.Errorf("an hour on, the terminal was written %q, want %q", got, want)
	}
}

// Nothing rings later on a clock: a block inside the cooldown is dropped, and time
// passing with no new block writes nothing and schedules nothing.
func TestNothingRingsLaterOnAClock(t *testing.T) {
	holdClock(t, pingEpoch)
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	pingClockAt(time.Second)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked))
	pingClockAt(10 * pingCooldown)
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("iris needs you"); got != want {
		t.Errorf("the terminal was written %q, want only %q", got, want)
	}
}

// The cooldown is a minute, pinned because it is a choice: a person away that long
// has had their ping, a burst of agents reaching one wall is one, and a block hours
// later is never inside it.
func TestThePingCooldownIsAMinute(t *testing.T) {
	if pingCooldown != time.Minute {
		t.Errorf("pingCooldown is %v: a change to it has to be looked at, with decisions.md's reasoning", pingCooldown)
	}
}

// A window with the keyboard is looked at; a terminal that never reports focus reads
// as one. A block seen while focused is not owed later: leaving with it still waiting
// rings nothing, and only an agent that starts waiting after does.
func TestAFocusedWindowIsNeverPingedAndABlockItSawIsNotOwedLater(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	if got := pingsOf(out); got != "" {
		t.Fatalf("a window that never reported being away was written %q", got)
	}

	a, _ = windowBlur(a)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	if got := pingsOf(out); got != "" {
		t.Fatalf("leaving with a block it had seen was written %q", got)
	}
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("kai and 1 more need you"); got != want {
		t.Errorf("a block that started while away was written %q, want %q", got, want)
	}
}

// Off is silent but keeps watching: turning it on while something waits is no ping,
// and the next agent to start waiting is.
func TestPingOffSilencesAndAnAgentWaitingWhenItComesBackIsNoRing(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	a, _ = a.pingCmd("off")
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	a, _ = a.pingCmd("on")
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	if got := pingsOf(out); got != "" {
		t.Fatalf("a window with ping off, then on behind a waiting agent, was written %q", got)
	}
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("kai and 1 more need you"); got != want {
		t.Errorf("after ping came back on, the terminal was written %q, want %q", got, want)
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
		a = reported(t, a, session("s1", "iris", rpc.StateWorking))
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

// A window opened on a seed takes the seed as its first report: the first block
// after it rings, and a block the seed already held does not.
func TestAWindowOpenedOnASeedTakesTheSeedAsItsBaseline(t *testing.T) {
	for _, tc := range []struct {
		name string
		seed []rpc.SessionStatus
		want string
	}{
		{"nobody waiting in the seed", idleFleet(), osc9("iris needs you")},
		{"iris already waiting in the seed", []rpc.SessionStatus{session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle)}, ""},
	} {
		fresh(t)
		out := &syncBuffer{}
		a := NewRoomApp(newRecorder(t), Stream{}, &rpc.Status{Running: true, Sessions: tc.seed}).WithOutput(out).WithPing(Ping{Notify: true})
		a, _ = windowBlur(nudged(t, a))
		reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
		if got := pingsOf(out); got != tc.want {
			t.Errorf("%s: the terminal was written %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Reports folded in one Update before the seam are one write that carries each
// one's facts, none lost to the next.
func TestReportsFoldedBeforeTheSeamAreOneWriteWithEveryFact(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateWorking))
	a, _ = a.pingCmd("@kai")
	a, _ = windowBlur(a)
	a = a.applyStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateWorking)}})
	a = a.applyStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle)}})
	nudged(t, a)
	if got, want := pingsOf(out), osc9("iris needs you · kai finished its turn"); got != want {
		t.Errorf("the terminal was written %q, want %q", got, want)
	}
}

// An arm is the session's id, not its name: a rename mid-turn still rings, under
// the new name, and a name reissued to another session inherits nothing.
func TestAnArmFollowsTheSessionAndNotItsName(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateWorking))
	a, _ = a.pingCmd("@iris")
	a = reported(t, a, session("s1", "nova", rpc.StateWorking))
	reported(t, a, session("s1", "nova", rpc.StateIdle))
	if got, want := pingsOf(out), osc9("nova finished its turn"); got != want {
		t.Fatalf("after a rename the terminal was written %q, want %q", got, want)
	}

	a, out = pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateWorking))
	a, _ = a.pingCmd("@iris")
	a = reported(t, a, session("s1", "iris", rpc.StateEnded), session("s2", "iris", rpc.StateWorking))
	reported(t, a, session("s1", "iris", rpc.StateEnded), session("s2", "iris", rpc.StateIdle))
	if got := pingsOf(out); got != "" {
		t.Errorf("a name reissued to another session inherited the arm: %q", got)
	}
}

// Off forgets what was armed, so on again does not bring it back.
func TestPingOffForgetsWhatWasArmed(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateWorking))
	a, _ = a.pingCmd("@iris")
	a, _ = a.pingCmd("off")
	a, _ = a.pingCmd("on")
	reported(t, a, session("s1", "iris", rpc.StateIdle))
	if got := pingsOf(out); got != "" {
		t.Errorf("an arm made before ping went off rang after it came back: %q", got)
	}
}

// A name carries nothing a terminal acts on on the turn-ended words too, and an
// agent whose name is nothing but controls is still named.
func TestEveryPingNamesItsAgentWithNothingATerminalActsOn(t *testing.T) {
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "ir\x1b]0;x\x07is", rpc.StateWorking))
	a, _ = a.pingCmd("@ir\x1b]0;x\x07is")
	reported(t, a, session("s1", "ir\x1b]0;x\x07is", rpc.StateIdle))
	if got, want := pingsOf(out), osc9("ir]0;xis finished its turn"); got != want {
		t.Errorf("the turn-ended words were written %q, want %q", got, want)
	}
	if got, want := pingName("\x1b\x07"), "an agent"; got != want {
		t.Errorf("an agent whose name is only controls was named %q, want %q", got, want)
	}
}

// ⌃Q interrupts every agent, which ends every turn: that rings nothing.
func TestAQuitForgetsWhatWasArmed(t *testing.T) {
	fresh(t)
	conn, _ := pipeClient(t)
	out := &syncBuffer{}
	a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30).WithOutput(out).WithPing(Ping{Notify: true})
	a = reported(t, a, session("s1", "alex", rpc.StateWorking))
	a, _ = a.pingCmd("@alex")
	if len(a.pinger.armed) != 1 {
		t.Fatalf("/ping @alex armed %d agents, want 1", len(a.pinger.armed))
	}
	m, _, _ := a.key(ctrlQ)
	m, _, _ = m.(App).key(ctrlQ)
	if left := len(m.(App).pinger.armed); left != 0 {
		t.Errorf("a confirmed ⌃Q left %d agents armed", left)
	}
}

// `@who /ping` aims the command at that agent, as `@who /status` does, and is
// never sent to the agent as text.
func TestAMentionedPingIsTheTypedFormAndNotATextToTheAgent(t *testing.T) {
	a := pauseRoom(t)
	frames := submittedFrames(t, a, "@sydney /ping")
	if got := sendsOf(frames); len(got) != 0 {
		t.Fatalf("@sydney /ping sent %s: a Wake command went to claude as text", brief(got))
	}
	if n, _ := notice.Latest(); !strings.Contains(n.Text, "sydney") {
		t.Errorf("@sydney /ping said %q, want the typed form's answer naming sydney", n.Text)
	}
}

// An agent that arrives already waiting (first named by a report) started waiting, and
// one that unblocks and blocks again inside the cooldown is dropped like any other.
func TestAnAgentArrivingBlockedRingsAndAReBlockInsideTheCooldownDoesNot(t *testing.T) {
	holdClock(t, pingEpoch)
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateIdle))
	a, _ = windowBlur(a)
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("kai needs you"); got != want {
		t.Fatalf("an agent arriving blocked was written %q, want %q", got, want)
	}
	pingClockAt(time.Second)
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateIdle))
	pingClockAt(2 * time.Second)
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateBlocked))
	pingClockAt(2 * pingCooldown)
	reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateBlocked))
	if got, want := pingsOf(out), osc9("kai needs you"); got != want {
		t.Errorf("a re-block inside the cooldown, still waiting after it, was written %q, want only %q", got, want)
	}
}

// A `/ping @who` ring is no block's: it is not held to the cooldown and does not start
// one, so a block right after it still rings.
func TestAnArmedPingIsNeitherHeldToTheCooldownNorStartsOne(t *testing.T) {
	holdClock(t, pingEpoch)
	a, out := pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateIdle), session("s3", "lee", rpc.StateWorking))
	a, _ = windowBlur(a)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle), session("s3", "lee", rpc.StateWorking))
	a, _ = a.pingCmd("@lee")
	pingClockAt(time.Second)
	a = reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle), session("s3", "lee", rpc.StateIdle))
	if got, want := pingsOf(out), osc9("iris needs you")+osc9("lee finished its turn"); got != want {
		t.Fatalf("an armed turn ending inside the cooldown wrote %q, want %q", got, want)
	}

	// And with no block ringing before it, an armed ping leaves the cooldown unstarted.
	a, out = pingWindow(t, true)
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateWorking))
	a, _ = a.pingCmd("@kai")
	a, _ = windowBlur(a)
	a = reported(t, a, session("s1", "iris", rpc.StateIdle), session("s2", "kai", rpc.StateIdle))
	reported(t, a, session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle))
	if got, want := pingsOf(out), osc9("kai finished its turn")+osc9("iris needs you"); got != want {
		t.Errorf("a block after an armed ping wrote %q, want %q", got, want)
	}
}

// Two starts in reports folded before one seam are two facts and one cooldown: the
// first rings, the second is inside it.
func TestTwoStartsFoldedBeforeTheSeamAreOnePing(t *testing.T) {
	holdClock(t, pingEpoch)
	a, out := pingWindow(t, true)
	a = reported(t, a, idleFleet()...)
	a, _ = windowBlur(a)
	a = a.applyStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateIdle)}})
	a = a.applyStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{session("s1", "iris", rpc.StateBlocked), session("s2", "kai", rpc.StateBlocked)}})
	nudged(t, a)
	if got, want := pingsOf(out), osc9("iris needs you"); got != want {
		t.Errorf("two starts in one batch wrote %q, want %q", got, want)
	}
}
