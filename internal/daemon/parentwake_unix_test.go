//go:build unix

package daemon

import (
	"context"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// BUG-121: a parked agent is woken while a fork cut from its conversation is running.
//
// A fork's command line is `--resume <the conversation it copied> --fork-session --session-id
// <its own id>` for as long as it runs. It writes its own id and only reads the other (the parent's
// file stayed byte-identical across a fork's life while it sat idle, 2026-08-10 findings §5), so it is no second
// writer on the parent's transcript and has no business refusing the parent's wake.
func TestAParkedParentWakesWhileAForkCutFromItIsRunning(t *testing.T) {
	fakeClaudeOnPath(t, "")
	plantTranscript(t, idAlpha) // a fork needs the parent's first turn on disk (forkturn.go); the fake claude writes none
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.awaitState(idAlpha, rpc.StateIdle)
	fork := forkOf(c, idAlpha, idGamma, "")

	// The premise, read off the fork's own process: it names the parent after --resume and the
	// flag that makes it a fork beside it. Without this a wake that passes proves nothing.
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	p, err := inspect(ctx, fork.PID)
	if err != nil {
		t.Fatalf("read the fork's command line back: %v", err)
	}
	if want := "--resume " + idAlpha + " --fork-session --session-id " + idGamma; !strings.Contains(p.argv, want) {
		t.Fatalf("the fork runs as %q, which does not carry %q: this is not the process the bug is about", p.argv, want)
	}

	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	c.awaitState(idAlpha, rpc.StateParked)

	got := wakeOutcome(c, idAlpha)
	if !got.woke {
		t.Fatalf("the parent was not woken while its fork ran: %s", got.why)
	}
	if st := stateOf(c.status(), idGamma); st == rpc.StateEnded || st == rpc.StateParked {
		t.Errorf("the fork is %q after its parent's wake, want it left running", st)
	}
}

// parkedAlexWithADaemon is a daemon holding alex parked: the scene every wake below is asked in.
func parkedAlexWithADaemon(t *testing.T) *testClient {
	t.Helper()
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "alex")
	c.awaitState(idAlpha, rpc.StateIdle)
	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	c.awaitState(idAlpha, rpc.StateParked)
	return c
}

// Everything that is not the one adjacent pair a fork is built with keeps the refusal, because a
// refusal is what an unrecognised shape has always gotten: a wake, a hand-typed resume with any
// flag after it, a hand fork spelled with a flag between the two, the fork flag first, a fork
// that writes alex's id, and a line that is a fork and a resume at once.
func TestAParentStaysHeldWhileAnythingButAForkOfItIsRunningOnItsId(t *testing.T) {
	c := parkedAlexWithADaemon(t)
	for _, tc := range []struct {
		name  string
		words []string
	}{
		{"a plain resume", []string{"--resume", idAlpha}},
		{"a resume with a flag after it", []string{"--resume", idAlpha, "--model", "opus"}},
		{"a hand fork with a flag between the two", []string{"--resume", idAlpha, "--model", "opus", "--fork-session"}},
		{"the fork flag first", []string{"--fork-session", "--resume", idAlpha}},
		{"a fork that writes alex's id", []string{"--resume", idBeta, "--fork-session", "--session-id", idAlpha}},
		{"a fork and a plain resume on one line", []string{"--resume", idAlpha, "--fork-session", "--resume", idAlpha}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if argv := bystander(t, tc.words...); !namesTheSession(argv, idAlpha) {
				t.Fatalf("the bystander runs as %q, which is not a process holding session %s", argv, idAlpha)
			}
			got := wakeOutcome(c, idAlpha)
			if got.woke {
				t.Fatalf("session %s was woken while %q ran: that line is a writer of its transcript, or a shape "+
					"nothing here recognises as a fork, and two writers on one id branch it with no error anywhere", idAlpha, tc.words)
			}
			if !strings.Contains(got.why, "still running") {
				t.Errorf("the refusal is %q, want the sentence that says a process is still running under the id", got.why)
			}
		})
	}
}

// A fork somebody started by hand is a fork all the same: it reads alex's conversation and writes
// one of its own, so it does not hold alex.
func TestAParentWakesWhileAForkStartedByHandRuns(t *testing.T) {
	c := parkedAlexWithADaemon(t)
	bystander(t, "--resume", idAlpha, "--fork-session")
	if got := wakeOutcome(c, idAlpha); !got.woke {
		t.Fatalf("the parent was refused while only a hand-started fork of it ran: %s", got.why)
	}
}
