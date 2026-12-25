package daemon

// What an agent reports once claude says what it is doing (core.KindSessionState).
// Replayed from the recordings the airlock's own tests read, so the daemon is
// held to the bytes claude sent: a self-started turn, a background subagent's
// tail and a probe's turn are the three cases the stream alone gets wrong.

import (
	"bufio"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func stateRecording(t *testing.T, name string) []core.Event {
	t.Helper()
	f, err := os.Open("../../testdata/stream/" + name + ".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var out []core.Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		evs, err := core.DecodeLine(sc.Bytes())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out = append(out, evs...)
	}
	return out
}

// withoutStates is a recording as a claude that was never asked for the state
// frames sent it.
func withoutStates(evs []core.Event) []core.Event {
	return slices.DeleteFunc(slices.Clone(evs), func(ev core.Event) bool { return ev.Kind == core.KindSessionState })
}

// sentBefore are the indices a message Wake wrote precedes: where claude's own
// frames for it begin (its lifecycle's queued, and the running ahead of that).
func sentBefore(evs []core.Event) map[int]bool {
	sent := map[int]bool{}
	for i, ev := range evs {
		if ev.Kind != core.KindMessageState || ev.Text != "queued" {
			continue
		}
		for i > 0 && evs[i-1].Kind == core.KindSessionState {
			i--
		}
		sent[i] = true
	}
	return sent
}

// replay feeds a recording through one agent as fanOut does, and returns the
// state its report named after each event. An ask's answer, which the daemon
// writes and the recording replays as a receipt, settles it here as it does there.
func replay(evs []core.Event) []string {
	a := newAgent(idAlpha, "sydney", "dev-5748", spawnedIn, "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
	sent := sentBefore(evs)
	states := make([]string, len(evs))
	for i, ev := range evs {
		if sent[i] {
			a.noteSent()
		}
		if ev.Kind == core.KindControlReceipt {
			a.noteAnswered(ev.RequestID) // the allow or deny the daemon wrote, which claude replays
		}
		a.observe(ev)
		states[i] = a.snapshot().State
	}
	return states
}

func nthEventOf(evs []core.Event, kind core.EventKind, nth int) int {
	for i, ev := range evs {
		if ev.Kind == kind {
			if nth == 0 {
				return i
			}
			nth--
		}
	}
	return -1
}

func lastEventOf(evs []core.Event, kind core.EventKind) int {
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Kind == kind {
			return i
		}
	}
	return -1
}

// A turn claude starts on its own - a background shell's ending wakes it - has
// no message Wake wrote and no lifecycle frame, so the stream alone reads idle
// for all of it. claude's running is the one word that says otherwise.
func TestASelfStartedTurnReadsWorkingFromRunningToIdle(t *testing.T) {
	evs := stateRecording(t, "session-state-shell-self-started")
	states := replay(evs)

	firstIdle := slices.IndexFunc(evs, func(ev core.Event) bool { return ev.ClaudeState() == core.SessionIdle })
	selfRun := slices.IndexFunc(evs[firstIdle:], func(ev core.Event) bool { return ev.ClaudeState() == core.SessionRunning }) + firstIdle
	last := len(evs) - 1
	if evs[last].ClaudeState() != core.SessionIdle || selfRun == firstIdle-1 {
		t.Fatalf("the recording's shape changed: first idle %d, self-started running %d, last %q", firstIdle, selfRun, evs[last].Kind)
	}
	if states[firstIdle] != rpc.StateIdle {
		t.Errorf("after the first turn's idle the agent reads %q, want idle", states[firstIdle])
	}
	for i := selfRun; i < last; i++ {
		if states[i] != rpc.StateWorking {
			t.Errorf("event %d (%s) of the self-started turn reads %q, want working until claude says idle", i, evs[i].Kind, states[i])
		}
	}
	if states[last] != rpc.StateIdle {
		t.Errorf("after the idle that ends it the agent reads %q, want idle", states[last])
	}
}

// The same turn, from a claude that sends no state frames, reads idle throughout:
// agent.go's header concedes it, and it is what an older claude still does.
func TestWithoutStateFramesASelfStartedTurnStillReadsIdle(t *testing.T) {
	evs := withoutStates(stateRecording(t, "session-state-shell-self-started"))
	states := replay(evs)

	firstEnd := nthEventOf(evs, core.KindTurnEnd, 0)
	for i := firstEnd; i < len(evs); i++ {
		if states[i] != rpc.StateIdle {
			t.Errorf("event %d (%s) reads %q, want idle: with no state frames nothing says the self-started turn is running", i, evs[i].Kind, states[i])
		}
	}
}

// A background subagent keeps claude running past the turn's result, and the
// stream says nothing: with the frames the agent never reads idle until the turn
// the subagent's ending woke is over, and without them it does at the result.
func TestABackgroundSubagentsTailReadsWorkingUntilClaudeSaysIdle(t *testing.T) {
	evs := stateRecording(t, "session-state-subagent-tail")
	states := replay(evs)
	firstEnd, lastEnd := nthEventOf(evs, core.KindTurnEnd, 0), lastEventOf(evs, core.KindTurnEnd)
	if firstEnd == lastEnd {
		t.Fatal("the recording holds one turn end, want the turn's and the follow-up's")
	}
	finalIdle := len(evs) - 1
	for i := firstEnd; i < finalIdle; i++ {
		if states[i] == rpc.StateIdle {
			t.Errorf("event %d (%s) after the first result reads idle while claude is running a background subagent", i, evs[i].Kind)
		}
	}
	if states[firstEnd] != rpc.StateWorking {
		t.Errorf("at the first result the agent reads %q, want working", states[firstEnd])
	}
	answered := nthEventOf(evs, core.KindControlReceipt, 0)
	for i := answered; i < finalIdle; i++ {
		if states[i] != rpc.StateWorking {
			t.Errorf("event %d (%s) after the subagent's ask was answered reads %q, want working", i, evs[i].Kind, states[i])
		}
	}
	if states[finalIdle] != rpc.StateIdle {
		t.Errorf("after the final idle the agent reads %q, want idle", states[finalIdle])
	}

	bare := withoutStates(evs)
	if got := replay(bare)[nthEventOf(bare, core.KindTurnEnd, 0)]; got != rpc.StateIdle {
		t.Errorf("without state frames the first result reads %q, want idle: the reading this corrects", got)
	}
}

// Claude's running never makes an agent silent on its own say-so: silent is Wake's
// timer on a message it wrote and claude has not answered, and a background
// subagent can be quiet for longer than the limit while it works.
func TestRunningAloneIsNeverSilent(t *testing.T) {
	a := newAgent(idAlpha, "sydney", "dev-5748", spawnedIn, "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
	a.observe(core.Event{Kind: core.KindSessionState, Text: string(core.SessionRunning)})

	a.mu.Lock()
	defer a.mu.Unlock()
	if got := a.stateLocked(time.Now().Add(10 * silenceLimit)); got != rpc.StateWorking {
		t.Errorf("a quiet agent claude says is running reads %q, want working", got)
	}
	a.owed, a.owedAt = true, time.Now().Add(-10*silenceLimit)
	if got := a.stateLocked(time.Now().Add(10 * silenceLimit)); got != rpc.StateSilent {
		t.Errorf("a message Wake wrote that claude has not answered in %v reads %q, want silent as before", 10*silenceLimit, got)
	}
}

// A probe is a turn claude runs for Wake and Wake swallows, so its running is no
// turn of the agent's; without the gate every agent flashes working after its
// first /model and the window draws a done line for a turn nobody had.
func TestAProbesRunningIsNoTurnOfTheAgents(t *testing.T) {
	a := newAgent(idAlpha, "sydney", "dev-5748", spawnedIn, "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
	running := core.Event{Kind: core.KindSessionState, Text: string(core.SessionRunning)}
	idle := core.Event{Kind: core.KindSessionState, Text: string(core.SessionIdle)}

	for _, kind := range []probeKind{modelProbe, renameProbe} {
		a.incProbe(kind)
		a.observe(running)
		if got := a.snapshot().State; got != rpc.StateIdle {
			t.Errorf("claude running a probe of kind %d reads %q, want idle", kind, got)
		}
		a.decProbe(kind) // the probe's own end, swallowed
		a.observe(idle)
		if got := a.snapshot().State; got != rpc.StateIdle {
			t.Errorf("after the probe's idle the agent reads %q, want idle", got)
		}
	}

	a.observe(running)
	if got := a.snapshot().State; got != rpc.StateWorking {
		t.Errorf("claude running with no probe in flight reads %q, want working", got)
	}
}

// The report is pushed on a transition and not repeated: a running after a
// running is not news, and an idle is.
func TestAStateFrameIsAnnouncedOnlyWhenItMovesTheReading(t *testing.T) {
	a := newAgent(idAlpha, "sydney", "dev-5748", spawnedIn, "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
	a.changed() // the reading at the start, announced once
	step := func(state core.SessionState) bool {
		a.observe(core.Event{Kind: core.KindSessionState, Text: string(state)})
		return a.changed()
	}
	for _, tc := range []struct {
		state core.SessionState
		want  bool
	}{
		{core.SessionRunning, true},
		{core.SessionRunning, false},
		{core.SessionRequiresAction, false}, // an ask is Wake's own pending list's to announce
		{core.SessionIdle, true},
		{core.SessionIdle, false},
	} {
		if got := step(tc.state); got != tc.want {
			t.Errorf("after %q changed() = %v, want %v", tc.state, got, tc.want)
		}
	}
}

// A state this build does not know is not busy - it reads as claude's last word,
// so after running it ends the reading, the safe direction (today's) - and an
// ended or parked agent is that whatever claude last said.
func TestAnUnknownStateAndAnEndedAgentAreNotMovedByRunning(t *testing.T) {
	a := newAgent(idAlpha, "sydney", "dev-5748", spawnedIn, "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
	a.observe(core.Event{Kind: core.KindSessionState, Text: "paused"})
	if got := a.snapshot().State; got != rpc.StateIdle {
		t.Errorf("a state of the future reads %q, want idle", got)
	}
	a.observe(core.Event{Kind: core.KindSessionState, Text: string(core.SessionRunning)})
	a.observe(core.Event{Kind: core.KindSessionState, Text: "paused"})
	if got := a.snapshot().State; got != rpc.StateIdle {
		t.Errorf("a state of the future after running reads %q, want idle: only running and requires_action are busy", got)
	}
	a.observe(core.Event{Kind: core.KindSessionState, Text: string(core.SessionRunning)})
	a.mu.Lock()
	a.ended = true
	got := a.stateLocked(time.Now())
	a.parked = true
	parked := a.stateLocked(time.Now())
	a.mu.Unlock()
	if got != rpc.StateEnded || parked != rpc.StateParked {
		t.Errorf("an ended agent reads %q and a parked one %q, want ended and parked", got, parked)
	}
}

// A command written while a tool ran waits for the turn, and claude stays running
// through the turn's result until the command is done: no idle between, where a
// daemon without the frames reads idle from the result to the command's start.
func TestACommandQueuedBehindATurnKeepsTheAgentWorkingThroughTheResult(t *testing.T) {
	evs := stateRecording(t, "session-state-queued")
	states := replay(evs)
	firstEnd, finalIdle := nthEventOf(evs, core.KindTurnEnd, 0), len(evs)-1
	for i := firstEnd; i < finalIdle; i++ {
		if states[i] == rpc.StateIdle {
			t.Errorf("event %d (%s) between the turn's result and the command's end reads idle", i, evs[i].Kind)
		}
	}
	if states[finalIdle] != rpc.StateIdle {
		t.Errorf("after the final idle the agent reads %q, want idle", states[finalIdle])
	}

	bare := withoutStates(evs)
	if got := replay(bare)[nthEventOf(bare, core.KindTurnEnd, 0)]; got != rpc.StateIdle {
		t.Errorf("without state frames the result reads %q, want idle: the flicker this removes", got)
	}
}

// Claude's idle is no proof Wake is owed nothing: it can arrive after the next
// message was written, and a message written is owed until its turn ends.
func TestIdleNeverClearsWhatWakeOwes(t *testing.T) {
	a := newAgent(idAlpha, "sydney", "dev-5748", spawnedIn, "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
	a.observe(core.Event{Kind: core.KindSessionState, Text: string(core.SessionRunning)})
	a.noteSent() // the next message, written just before the last turn's idle is read
	a.observe(core.Event{Kind: core.KindSessionState, Text: string(core.SessionIdle)})

	if got := a.snapshot().State; got != rpc.StateWorking {
		t.Errorf("a message written and not answered reads %q after claude's idle, want working", got)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.owed {
		t.Error("claude's idle cleared what Wake is owed")
	}
}
