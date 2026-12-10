package daemon

// What a ⌃Q or a signal writes beside each agent it parks: the one word a reopen
// reads to bring the fleet back as it was left (owner's 2026-12-09 ruling).

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// idleAgent spawns the reopen fake and waits for its start-up turn to end.
func idleAgent(t *testing.T, c *testClient, id, name string) {
	t.Helper()
	c.spawn(id, name)
	c.awaitEvent(id, "done")
	c.awaitState(id, rpc.StateIdle)
}

func TestAParkingQuitMarksWhatEachAgentWasDoing(t *testing.T) {
	for _, q := range parkingQuits {
		t.Run(q.name, func(t *testing.T) {
			fakeClaudeOnPath(t, reopenScript)
			d := startDaemon(t)
			c := attach(t, d.socket)
			busyAgent(t, c, idAlpha, "alex")
			idleAgent(t, c, idBeta, "bo")
			idleAgent(t, c, idGamma, "cy")
			c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idGamma})
			c.awaitState(idGamma, rpc.StateParked)

			q.quit(t, d, c)

			want := map[string]string{idAlpha: leftWorking, idBeta: leftIdle, idGamma: leftParked}
			got := bookedLeft(t, d.socket)
			for id, mark := range want {
				if got[id] != mark {
					t.Errorf("session %s is booked %q, want %q (book: %v)", id, got[id], mark, got)
				}
			}
		})
	}
}

// A blocked agent's turn is open: the quit withdraws its ask, and a reopen has a
// turn to pick up, not an idle agent to leave be.
func TestAParkingQuitMarksABlockedAgentWorking(t *testing.T) {
	for _, q := range parkingQuits {
		t.Run(q.name, func(t *testing.T) {
			fakeClaudeOnPath(t, "ask")
			d := startDaemon(t)
			c := attach(t, d.socket)
			c.spawn(idAlpha, "alex")
			c.await("the permission ask", func(f rpc.Frame) bool {
				return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Kind == core.KindPermissionRequest
			})
			c.awaitState(idAlpha, rpc.StateBlocked)

			q.quit(t, d, c)

			if got := bookedLeft(t, d.socket)[idAlpha]; got != leftWorking {
				t.Errorf("a blocked agent is booked %q, want %q", got, leftWorking)
			}
		})
	}
}

// A stop is final: the park book it leaves holds nothing to bring back.
func TestAStopLeavesNothingMarked(t *testing.T) {
	fakeClaudeOnPath(t, reopenScript)
	d := startDaemon(t)
	c := attach(t, d.socket)
	idleAgent(t, c, idAlpha, "alex")

	c.send(rpc.Frame{Kind: rpc.FrameQuit})
	d.waitForExit(t)

	if got := bookedLeft(t, d.socket); len(got) != 0 {
		t.Errorf("the book holds %v after a stop, want nothing", got)
	}
}

// An interrupt ends the turn it is sent to, and a stop ends the process, so an
// agent marked after either reads idle or gone: the mark is taken first. A
// statement order, not a behaviour a test can time - the interrupt is written
// from another goroutine, so the state has not moved by the time a late mark
// reads it.
func TestTheMarkIsTakenBeforeAnAgentIsInterruptedOrStopped(t *testing.T) {
	loop := ""
	for _, stmt := range functionBody(t, "server.go", "shutdown").List {
		if text := stmtText(t, stmt); strings.Contains(text, "s.stopForShutdown(") {
			loop = text
		}
	}
	markAt := strings.Index(loop, "a.markLeft()")
	for _, later := range []string{"a.beginPark()", "s.stopForShutdown(a)"} {
		laterAt := strings.Index(loop, later)
		switch {
		case markAt < 0 || laterAt < 0:
			t.Fatalf("shutdown's per-agent loop holds %q at %d and %q at %d, so this orders nothing:\n%s",
				"a.markLeft()", markAt, later, laterAt, loop)
		case markAt > laterAt:
			t.Errorf("shutdown marks an agent after %s: its turn is over by then and a working agent is booked idle", later)
		}
	}
}
