package main

// Which verbs ask the fleet to reopen as a ⌃Q left it (owner's 2026-12-09
// ruling): the ones that open the room, on their own connection, after the cap
// and before anything they ask for themselves - so the report that seeds the
// room, or the spawn they make, is taken over a fleet already back. The rest
// leave a parked fleet parked.

import (
	"io"
	"slices"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func frameKinds(fs []rpc.Frame) []string {
	kinds := make([]string, 0, len(fs))
	for _, f := range fs {
		kinds = append(kinds, f.Kind)
	}
	return kinds
}

// runAgainstFake runs a verb against the daemon that refuses a spawn and hangs
// up on a status request, so the verb returns and what it wrote can be read.
func runAgainstFake(t *testing.T, args ...string) []string {
	t.Helper()
	d := startBareWakeDaemon(t)
	t.Setenv(daemon.SocketEnv, d.socket)
	t.Cleanup(func() { fleetMaxAgents = 0 })
	done := make(chan struct{})
	go func() { defer close(done); _ = run(args, io.Discard) }()
	select {
	case <-done:
	case <-time.After(testTimeout):
		t.Fatalf("`wake %v` never returned", args)
	}
	return frameKinds(d.frames())
}

func TestBareWakeAsksForTheFleetBackBeforeItAsksWhatIsRunning(t *testing.T) {
	got := runAgainstFake(t)
	want := []string{rpc.FrameReopen, rpc.FrameStatus}
	if !slices.Equal(got, want) {
		t.Errorf("bare `wake` wrote %v, want %v: the room is seeded over the fleet as it was left", got, want)
	}
}

func TestTheCapIsSetBeforeTheFleetIsReopened(t *testing.T) {
	got := runAgainstFake(t, "--max-agents", "3")
	want := []string{rpc.FrameSetMaxAgents, rpc.FrameReopen, rpc.FrameStatus}
	if !slices.Equal(got, want) {
		t.Errorf("`wake --max-agents 3` wrote %v, want %v: the cap bounds how many come back", got, want)
	}
}

func TestNewAsksForTheFleetBackBeforeItSpawns(t *testing.T) {
	got := runAgainstFake(t, cmdNew, "sydney")
	if len(got) < 2 || got[0] != rpc.FrameReopen || got[1] != rpc.FrameSpawn {
		t.Errorf("`wake new` wrote %v, want %q then %q", got, rpc.FrameReopen, rpc.FrameSpawn)
	}
}

func TestOnlyTheVerbsThatOpenTheRoomReopenTheFleet(t *testing.T) {
	for _, args := range [][]string{{cmdManager}, {cmdStatus}} {
		if got := runAgainstFake(t, args...); slices.Contains(got, rpc.FrameReopen) {
			t.Errorf("`wake %v` wrote %v: it opens no room, so it must not bring a parked fleet back", args, got)
		}
	}
}

// `wake attach <who>` after a ⌃Q: nothing is live, so the session a person names is
// one only a reopen can make live (the owner's 2026-12-09 ruling, via wake-orch).
func TestAttachToASessionAQuitLeftParkedReopensTheFleetFirst(t *testing.T) {
	withScriptedAgent(t, "")
	socket := tempSocket(t)
	t.Setenv(daemon.SocketEnv, socket)
	writeMarkedParkBook(t, socket, idAlpha, "alex", "idle")
	t.Cleanup(func() { _ = stopFleet(socket, io.Discard) })

	if !namesParkedSession(socket, "alex") {
		t.Fatal("alex is parked in the book and named: attach should ask the fleet to reopen")
	}
	held := &connection{}
	defer held.close()
	conn, stream, sess, fleet, err := attachedTo(socket, "alex", io.Discard, held)
	if err != nil {
		t.Fatalf("attach to a session a quit left idle: %v", err)
	}
	defer func() { _ = conn.Close(); drain(stream) }()
	if sess.ID != idAlpha || sess.State == rpc.StateParked || sess.State == rpc.StateEnded {
		t.Errorf("attach found alex as %+v, want it live: the reopen came before the lookup", sess)
	}
	if got := runningCount(fleet); got < 1 {
		t.Errorf("the fleet the room is seeded with runs %d sessions, want alex back", got)
	}
}

// A name that is no parked session starts nothing: a typo must not wake a fleet.
func TestAttachToANameNothingHoldsReopensNothing(t *testing.T) {
	socket := tempSocket(t)
	t.Setenv(daemon.SocketEnv, socket)
	writeMarkedParkBook(t, socket, idAlpha, "alex", "working")

	if namesParkedSession(socket, "zelda") {
		t.Error("zelda names no session, but attach would ask the fleet to reopen")
	}
	if err := reattach(socket, "zelda", io.Discard); err == nil {
		t.Fatal("attach to a name nothing holds succeeded")
	}
	st, err := daemon.Status(socket)
	if err != nil || st.Running {
		t.Errorf("a mistyped attach left a daemon running (%v, running=%v): it must start nothing", err, st.Running)
	}
	if names := parkedNames(&st); len(names) != 1 || names[0] != "alex" {
		t.Errorf("a mistyped attach changed the park book: parked %v, want [alex]", names)
	}
}
