//go:build unix

// A fleet reopens as ⌃Q left it (owner's 2026-12-09 ruling), on a real screen
// against a real daemon: an agent that was mid-turn is told to continue and the
// room says so once, and a `wake stop` leaves nothing to reopen. What an idle
// agent and one parked by hand look like after a reopen is keysscreen_unix_test.go's
// and severalteamsscreen_unix_test.go's; the daemon's own rules are
// internal/daemon/reopen_test.go's.

package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestAnAgentMidTurnAtQuitComesBackAndIsToldToContinue(t *testing.T) {
	withScriptedAgent(t, scriptInterruptible)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	t.Setenv(fakeTranscriptEnv, "1")

	s := startWakeInAConversation(t, 120, 40)
	s.await("ready")
	name := s.agentName()
	s.send("firstword\r")
	s.await(workingMarker + ": firstword")

	s.send("\x11") // ⌃Q (arm)
	s.await("park all & quit")
	s.send("\x11") // ⌃Q (confirm)
	s.await("Parking")

	again := startWake(t, 120, 40)
	again.await("↻ " + name + " resumed after the fleet was reopened")
	// The agent took the `continue` as a turn of its own: it was told, not just announced.
	again.await(workingMarker + ": continue")
	again.settle()
	// A second continue folds into the first line as ×2 rather than drawing another.
	if n := strings.Count(again.text(), "resumed after the fleet was reopened"); n != 1 || strings.Contains(again.text(), "×2") {
		t.Fatalf("the room says %d times that %s was resumed, want once.\n%s", n, name, again.dump())
	}
}

// `wake stop` ends the fleet for good: the room that follows is a new one, with
// nothing marked left for it to bring back.
func TestAStoppedFleetHasNothingToReopen(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	t.Setenv(fakeTranscriptEnv, "1")

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	name := s.agentName()

	if out, err := exec.Command(wakeBinary(t), "stop").CombinedOutput(); err != nil {
		t.Fatalf("wake stop: %v\n%s", err, out)
	}

	again := startWake(t, 100, 30)
	again.await("group chat")
	again.settle()
	if strings.Contains(again.text(), name) || strings.Contains(again.text(), "resumed after") {
		t.Fatalf("a room opened after `wake stop` brought @%s back or resumed something.\n%s", name, again.dump())
	}
}

// After a ⌃Q nothing is live, so `wake attach <who>` reopens the fleet first and
// then opens that agent's conversation (wake-orch's call, 2026-12-09).
func TestAttachAfterAQuitOpensTheAgentsConversation(t *testing.T) {
	withScriptedAgent(t, "")
	socket := tempSocket(t)
	t.Setenv("WAKE_SOCKET", socket)
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	t.Setenv(fakeTranscriptEnv, "1")

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	name := s.agentName()

	s.send("\x11") // ⌃Q (arm)
	s.await("park all & quit")
	s.send("\x11") // ⌃Q (confirm)
	s.await("Parking")
	// attach reads the book before it dials, so it waits for the quit to finish
	// writing it, as a person typing it at the prompt after ⌃Q does.
	awaitQuitBooked(t, socket, 2)

	again := startWake(t, 100, 30, cmdAttach, name)
	if got := again.agentName(); got != name {
		t.Fatalf("`wake attach %s` opened a conversation with @%s.\n%s", name, got, again.dump())
	}
}

// awaitQuitBooked waits until the daemon a ⌃Q parked has gone and its park book
// holds n sessions.
func awaitQuitBooked(t *testing.T, socket string, n int) {
	t.Helper()
	var st rpc.Status
	for range 200 {
		var err error
		if st, err = daemon.Status(socket); err == nil && !st.Running && len(st.Parked) >= n {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("the daemon a ⌃Q parked never left %d sessions in its book: running=%v parked=%d", n, st.Running, len(st.Parked))
}
