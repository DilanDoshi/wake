//go:build unix

package daemon

import (
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// A crash is not a ⌃Q: the reaper hands the fleet to the park book as it always
// has, with no mark, and a reopen wakes none of it (owner's 2026-12-09 ruling).
// /resume all brings it back, as ever.
func TestAReopenWakesNothingACrashHandedToTheBook(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	plantTranscript(t, idBeta)
	log := reopenLog(t)
	// A late ready write inside a quit's grace can carry the mark the quit had set
	// (recordFor), and a SIGKILL then leaves it in parkready.json: the hand-over
	// is a crash's, and takes no mark with it.
	writeReady(t, socket, map[string]parkedRecord{
		idAlpha: {ID: idAlpha, Name: "alex", Dir: t.TempDir(), Left: leftWorking},
		idBeta:  {ID: idBeta, Name: "bo", Dir: t.TempDir()},
	})
	writeRoster(t, rosterPath(socket), []record{
		{ID: idAlpha, Name: "alex", PID: deadPID(t), Started: time.Now().Add(-time.Hour)},
		{ID: idBeta, Name: "bo", PID: deadPID(t), Started: time.Now().Add(-time.Hour)},
	})
	fakeClaudeOnPath(t, reopenScript)
	startDaemonOn(t, socket)
	c := attach(t, socket)
	c.send(rpc.Frame{Kind: rpc.FrameReopen})
	st := c.status()

	if len(st.Sessions) != 0 {
		t.Errorf("a crashed fleet reopened as %+v, want an empty room", st.Sessions)
	}
	for _, id := range []string{idAlpha, idBeta} {
		if got := sessionRow(st, id); got.State != rpc.StateParked {
			t.Errorf("%s is %+v, want it offered to /resume as before", id, got)
		}
		if mark := bookedLeft(t, socket)[id]; mark != "" {
			t.Errorf("the hand-over marked %s %q: a crash is not a quit", id, mark)
		}
	}
	if turns := turnsLogged(log); len(turns) != 0 {
		t.Errorf("a crashed fleet's reopen sent %v", turns)
	}
}
