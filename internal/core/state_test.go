package core

// Claude's own word on what a session is doing: system/session_state_changed,
// which a claude sends only when CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS is set.
// Recorded on 2.1.357 (2026-12-23) in the four session-state-*.jsonl files; the
// orderings asserted here are the ones the daemon reads state from, so each is
// held to those bytes rather than to anyone's description of them.

import (
	"encoding/json"
	"slices"
	"testing"
)

const (
	stateAsk       = "../../testdata/stream/session-state-ask.jsonl"
	stateShell     = "../../testdata/stream/session-state-shell-self-started.jsonl"
	stateSubagent  = "../../testdata/stream/session-state-subagent-tail.jsonl"
	stateClear     = "../../testdata/stream/session-state-clear.jsonl"
	stateQueued    = "../../testdata/stream/session-state-queued.jsonl"
	stateFrameType = "session_state_changed"
)

// statesOf is the state each of a recording's state frames named, in order.
func statesOf(evs []decodedLine) []SessionState {
	var out []SessionState
	for _, ev := range evs {
		if ev.Kind == KindSessionState {
			out = append(out, ev.ClaudeState())
		}
	}
	return out
}

func TestTheStateFramesOfEachRecordingDecodeInOrder(t *testing.T) {
	for _, tc := range []struct {
		file string
		want []SessionState
	}{
		// An ask answered by an interrupt, one denied and a question answered:
		// every ask is requires_action, then running as it is settled.
		{stateAsk, []SessionState{
			SessionRunning, SessionRequiresAction, SessionRunning, SessionIdle,
			SessionRunning, SessionRequiresAction, SessionRunning, SessionIdle,
			SessionRunning, SessionRequiresAction, SessionRunning, SessionIdle,
		}},
		{stateShell, []SessionState{
			SessionRunning, SessionRequiresAction, SessionRunning, SessionIdle, // the turn that started the shell
			SessionRunning, SessionIdle, // the turn claude started when it ended
		}},
		{stateSubagent, []SessionState{SessionRunning, SessionRequiresAction, SessionRunning, SessionIdle}},
		{stateClear, []SessionState{SessionRunning, SessionIdle}},
		// A command (/context) written while a tool ran: one running and one idle
		// round both turns, none between the first result and the command's start.
		{stateQueued, []SessionState{SessionRunning, SessionRequiresAction, SessionRunning, SessionIdle}},
	} {
		if got := statesOf(decodeFixture(t, tc.file)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: states = %v, want %v", tc.file, got, tc.want)
		}
	}
}

// Nothing but the state frame may decode to a state event, and no state frame
// may decode to anything else: a decode keyed too loosely would read a lifecycle
// frame's own state field (command_lifecycle carries one) as claude's word on
// the session.
func TestOnlyAStateFrameDecodesToAStateEvent(t *testing.T) {
	for _, file := range fixtureFiles(t) {
		wire, decoded := 0, 0
		for _, line := range fixtureLines(t, file) {
			var probe struct {
				Type    string `json:"type"`
				Subtype string `json:"subtype"`
			}
			if err := json.Unmarshal([]byte(line), &probe); err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			evs, err := DecodeLine([]byte(line))
			if err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			isState := probe.Type == "system" && probe.Subtype == stateFrameType
			for _, ev := range evs {
				if (ev.Kind == KindSessionState) != isState {
					t.Errorf("%s: a %s/%s frame decoded to kind %q", file, probe.Type, probe.Subtype, ev.Kind)
				}
				if ev.Kind == KindSessionState {
					decoded++
				}
			}
			if isState {
				wire++
			}
		}
		if wire != decoded {
			t.Errorf("%s: %d state frames, %d state events", file, wire, decoded)
		}
	}
}

// An ask is announced before it is sent, and answered or withdrawn, claude is
// running again: the only two places a requires_action sits.
func TestRequiresActionPrecedesItsAskAndRunningFollowsItsSettling(t *testing.T) {
	evs := decodeFixture(t, stateAsk)
	asks := 0
	for i, ev := range evs {
		if ev.Kind != KindSessionState || ev.ClaudeState() != SessionRequiresAction {
			continue
		}
		asks++
		if next := evs[i+1]; next.Kind != KindPermissionRequest {
			t.Errorf("line %d: requires_action is followed by %q, want the ask it announces", ev.line, next.Kind)
		}
		var after SessionState
		for _, later := range evs[i+1:] {
			if later.Kind == KindSessionState {
				after = later.ClaudeState()
				break
			}
		}
		if after != SessionRunning {
			t.Errorf("line %d: the state after an ask is %q, want running", ev.line, after)
		}
	}
	if asks != 3 {
		t.Errorf("%d asks in the recording, want 3 (an interrupt, a deny and a question)", asks)
	}
}

// A turn's last frame is idle and its first is running, so a daemon that follows
// them cannot be left running by a turn that ended.
func TestAnIdleFollowsTheTurnEndAndARunningOpensTheTurn(t *testing.T) {
	evs := decodeFixture(t, stateAsk)
	var running bool
	for _, ev := range evs {
		switch {
		case ev.Kind == KindSessionState && ev.ClaudeState() == SessionRunning:
			running = true
		case ev.Kind == KindTurnEnd:
			if !running {
				t.Errorf("line %d: a turn ended with no running before it", ev.line)
			}
		case ev.Kind == KindSessionState && ev.ClaudeState() == SessionIdle:
			running = false
		}
	}
	last := evs[len(evs)-1]
	if last.Kind != KindSessionState || last.ClaudeState() != SessionIdle {
		t.Errorf("the recording ends on %q, want the idle that follows the last turn", last.Kind)
	}
}

// A background subagent holds the session running past its turn's result: the
// first result is followed by no idle until the follow-up turn it wakes ends.
func TestABackgroundSubagentKeepsTheSessionRunningPastTheResult(t *testing.T) {
	evs := decodeFixture(t, stateSubagent)
	ends, lastEnd := 0, -1
	for i, ev := range evs {
		if ev.Kind == KindTurnEnd {
			ends++
			lastEnd = i
		}
	}
	if ends != 2 {
		t.Fatalf("%d turn ends in the recording, want the turn and the one the subagent's ending woke", ends)
	}
	idles := 0
	for i, ev := range evs {
		if ev.Kind == KindSessionState && ev.ClaudeState() == SessionIdle {
			idles++
			if i < lastEnd {
				t.Errorf("line %d: idle arrived before the follow-up turn ended", ev.line)
			}
		}
	}
	if idles != 1 {
		t.Errorf("%d idle frames, want one at the very end", idles)
	}
}

// A turn claude starts on its own (a shell's ending wakes it) is announced by
// running alone: no message Wake wrote has a lifecycle frame to say it began.
func TestASelfStartedTurnIsAnnouncedByRunningAlone(t *testing.T) {
	evs := decodeFixture(t, stateShell)
	from := -1
	for i, ev := range evs {
		if ev.Kind == KindSessionState && ev.ClaudeState() == SessionRunning {
			from = i // the last running: the self-started turn's
		}
	}
	if from < 0 {
		t.Fatal("no running frame in the recording")
	}
	for _, ev := range evs[from:] {
		if ev.Kind == KindMessageState {
			t.Errorf("line %d: a message lifecycle in the self-started turn, want none", ev.line)
		}
	}
	var sawEnd bool
	for _, ev := range evs[from:] {
		sawEnd = sawEnd || ev.Kind == KindTurnEnd
	}
	if !sawEnd {
		t.Error("the self-started turn has no result in the recording")
	}
}

// /clear: the running is the old conversation's, the idle the new one's.
func TestAClearsStatesCarryTheOldAndTheNewConversation(t *testing.T) {
	var ids []string
	for _, ev := range decodeFixture(t, stateClear) {
		if ev.Kind == KindSessionState {
			ids = append(ids, ev.SessionID)
		}
	}
	if len(ids) != 2 || ids[0] == "" || ids[1] == "" || ids[0] == ids[1] {
		t.Errorf("state frames' session ids = %q, want the old conversation's and then a different new one's", ids)
	}
}

// A state this build does not know is still a state event - the daemon reads
// only running - and a frame naming none is not one.
func TestAStateFrameWithAStateOfAnyKindOrNoneIsReadAsWhatItSays(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state string
		want  EventKind
	}{
		{"a state of the future", `"paused"`, KindSessionState},
		{"no state", `""`, KindSystem},
		{"a state that is not a string", `3`, KindSystem},
	} {
		line := `{"type":"system","subtype":"` + stateFrameType + `","state":` + tc.state + `,"session_id":"s"}`
		evs, err := DecodeLine([]byte(line))
		if tc.want == KindSystem && err != nil {
			continue // a mistyped field may refuse the frame whole; it must not read as a state
		}
		if err != nil || len(evs) != 1 || evs[0].Kind != tc.want {
			t.Errorf("%s: decoded %v (%v), want one %q event", tc.name, kinds(evs), err, tc.want)
		}
	}
}

// Every agent is asked for the frames unless the operator named the variable.
func TestAgentEnvAsksForSessionStateEventsUnlessTheOperatorNamedIt(t *testing.T) {
	in := []string{"PATH=/usr/bin"}
	got := agentEnv(in, false)
	if !slices.Contains(got, sessionStateEnv+"=1") {
		t.Errorf("agentEnv(%q) = %q, want %s=1 added", in, got, sessionStateEnv)
	}
	named := []string{"PATH=/usr/bin", sessionStateEnv + "=0"}
	got = agentEnv(named, false)
	if !slices.Contains(got, sessionStateEnv+"=0") || slices.Contains(got, sessionStateEnv+"=1") {
		t.Errorf("agentEnv(%q) = %q, want the operator's own value left alone", named, got)
	}
}

// Only the state frame carries claude's word on the session: another system frame
// that happens to carry a state field (a lifecycle's, a future one's) is not it.
func TestAnotherSystemFramesStateFieldIsNotClaudesWordOnTheSession(t *testing.T) {
	for _, subtype := range []string{"status", "task_updated", "hook_response", ""} {
		line := `{"type":"system","subtype":"` + subtype + `","state":"running","session_id":"s"}`
		evs, err := DecodeLine([]byte(line))
		if err != nil || len(evs) != 1 || evs[0].Kind != KindSystem {
			t.Errorf("a system/%s frame with a state field decoded to %v (%v), want one system event", subtype, kinds(evs), err)
		}
	}
}
