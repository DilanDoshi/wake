package daemon

// claude writes a session's transcript on its first turn, and a fork's too
// (2.1.311, forkhistory_test.go), and `--resume` of an id with no transcript
// exits 1: "No conversation found". So a fork of a session that has not taken a
// turn would start a process that ends at once and leave a blank pane (BUG-92).
// The daemon refuses it up front, naming what to do.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestForkingASessionThatTookNoTurnIsRefusedAndSaysToSendOne(t *testing.T) {
	fakeClaudeOnPath(t, "")
	projectsDir(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)

	c.send(rpc.Frame{Kind: rpc.FrameFork, SessionID: idGamma, ParentID: idAlpha})

	why := awaitRefusal(c, idGamma)
	for _, want := range []string{"alex", "no conversation to fork yet", "send it a message first"} {
		if !strings.Contains(why, want) {
			t.Errorf("the refusal is %q, want it to contain %q", why, want)
		}
	}
	if row := sessionRow(c.status(), idGamma); row.State != "" {
		t.Errorf("the refused fork is in the fleet as %+v, want no session: a process that --resume ends at once", row)
	}
}

// The case the QA run found: a fork forked again before either has taken a turn.
// The first fork's transcript is not on disk yet, so claude cannot resume it.
func TestForkingAForkThatHasHadNoTurnIsRefusedUntilItsFirstTurn(t *testing.T) {
	fakeClaudeOnPath(t, "")
	dir := projectsDir(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)
	writeTranscriptLines(t, dir, idAlpha, recordLine("user", "u-1", "", "asked"), recordLine("assistant", "u-2", "u-1", "answered"))
	first := forkOf(c, idAlpha, idGamma, "")
	c.pollState(idGamma, rpc.StateIdle)

	c.send(rpc.Frame{Kind: rpc.FrameFork, SessionID: idBeta, ParentID: idGamma})

	why := awaitRefusal(c, idBeta)
	if !strings.Contains(why, first.Name) || !strings.Contains(why, "no conversation to fork yet") {
		t.Errorf("the refusal is %q, want it to name the fork %q and say it has no conversation to fork yet", why, first.Name)
	}

	// Its first turn writes its own transcript, and then it forks like any session.
	writeTranscriptLines(t, dir, idGamma, recordLine("user", "u-1", "", "asked"), recordLine("assistant", "u-2", "u-1", "answered"),
		recordLine("user", "u-3", "u-2", "the fork was asked"))
	if got := forkOf(c, idGamma, idBeta, ""); got.ParentID != idGamma {
		t.Errorf("a fork of a fork that has taken a turn is %+v, want one whose ParentID is %s", got, idGamma)
	}
}
