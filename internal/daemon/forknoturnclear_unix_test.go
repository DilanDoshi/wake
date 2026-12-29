//go:build unix

package daemon

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// A /clear starts a new conversation that has no transcript until its first turn, whatever
// the old one left on disk: the fork copies the conversation the parent is writing, so that
// is the one that has to exist (BUG-92).
func TestForkingAClearedSessionBeforeItsFirstTurnIsRefusedWhateverItsOldConversationLeft(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	plantTranscript(t, idAlpha) // the conversation the clear ended
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)
	conv := clearSession(c, idAlpha)
	c.pollState(idAlpha, rpc.StateIdle)

	c.send(rpc.Frame{Kind: rpc.FrameFork, SessionID: idGamma, ParentID: idAlpha})
	if why := awaitRefusal(c, idGamma); !strings.Contains(why, "alex") || !strings.Contains(why, "no conversation to fork yet") {
		t.Errorf("the refusal is %q, want it to name alex and say it has no conversation to fork yet", why)
	}

	plantTranscript(t, conv) // its first turn
	if got := forkOf(c, idAlpha, idBeta, ""); got.ParentID != idAlpha {
		t.Errorf("the fork once the new conversation has a turn is %+v, want one whose ParentID is %s", got, idAlpha)
	}
}
