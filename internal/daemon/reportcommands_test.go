package daemon

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// advertisedFor is a realistic slash-command list: skills and plugin commands
// run to a hundred and more names a session (the large-fleet audit's C5).
func advertisedFor(n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("plugin-%02d:a-skill-name-with-some-words-%03d", i%12, i)
	}
	return names
}

func agentWithCommands(t *testing.T, id string, n int) *agent {
	t.Helper()
	a := newAgent(id, "name-"+id[:4], "main", spawnedIn, "", core.NewSession(core.Config{SessionID: id}), func() {})
	a.observe(core.Event{Kind: core.KindSystem, Session: &core.SessionFacts{SlashCommands: advertisedFor(n)}})
	return a
}

// Nothing can be sent to an ended or a parked session, so its list is wanted
// only by a window that never saw it, for a menu that cannot send; every report
// carrying one costs the whole fleet's decode. The agent keeps its own list
// (`/list-agents`'s gate reads it) - only the report leaves it out.
func TestAnEndedOrParkedRowReportsNoCommands(t *testing.T) {
	const names = 150
	live := agentWithCommands(t, idAlpha, names)
	if got := live.snapshot().Commands; len(got) != names {
		t.Fatalf("a live row reports %d commands, want %d: a client attaching late has no other route to them", len(got), names)
	}

	parked := agentWithCommands(t, idBeta, names)
	parked.markParked()
	if st := parked.snapshot(); st.State != rpc.StateParked || len(st.Commands) != 0 {
		t.Errorf("a parked row reports state %q with %d commands, want parked and none", st.State, len(st.Commands))
	}

	ended := agentWithCommands(t, idGamma, names)
	ended.finish(nil)
	if st := ended.snapshot(); st.State != rpc.StateEnded || len(st.Commands) != 0 {
		t.Errorf("an ended row reports state %q with %d commands, want ended and none", st.State, len(st.Commands))
	}
	if len(ended.commands) != names || len(parked.commands) != names {
		t.Errorf("the agents hold %d and %d commands, want %d each: only the report leaves them out", len(ended.commands), len(parked.commands), names)
	}
}

// The 32 remembered endings ride every report, so a fleet that has ended
// sessions must not pay their lists again: the report weighs what it would with
// every ended row's list taken out by hand.
func TestRememberedEndingsDoNotCarryTheirCommandsInTheReport(t *testing.T) {
	const names = 150
	s := newServer(tempSocket(t))
	s.agents[idAlpha] = agentWithCommands(t, idAlpha, names)
	for i := range recentEndings {
		a := agentWithCommands(t, fmt.Sprintf("00000000-0000-4000-8000-%012d", i), names)
		a.finish(nil)
		s.rememberLocked(a.snapshot())
	}
	st := s.fleet()

	ended, bare := 0, st
	bare.Sessions = slices.Clone(st.Sessions)
	for i, row := range bare.Sessions {
		if row.State == rpc.StateEnded {
			ended++
			bare.Sessions[i].Commands = nil
		}
	}
	if ended != recentEndings {
		t.Fatalf("the report holds %d ended rows, want %d: the probe is not exercising what it claims", ended, recentEndings)
	}
	if got, want := reportBytes(t, st), reportBytes(t, bare); got != want {
		t.Errorf("the report is %d bytes and %d without the ended rows' lists: they are still riding", got, want)
	}
}

func reportBytes(t *testing.T, st rpc.Status) int {
	t.Helper()
	raw, err := json.Marshal(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	if err != nil {
		t.Fatal(err)
	}
	return len(raw)
}
