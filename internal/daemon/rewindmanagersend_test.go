package daemon

// A message the manager sent an agent is on that agent's transcript as a user turn,
// under the uuid its send tool stamped. It is no prompt the operator typed, so the
// rewind picker does not offer it - and it is a turn claude counts, so it is still
// the tip a rewind declares.

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestARewindOffersNoManagerSendAndStillDeclaresItAsTheTip(t *testing.T) {
	sent := rpc.NewMessageSend(rpc.MessageManager).ID()
	plantTranscript(t, idGamma,
		`{"type":"user","uuid":"u1","parentUuid":null,"isSidechain":false,"message":{"role":"user","content":[{"type":"text","text":"one"}]}}`,
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","isSidechain":false,"message":{"role":"assistant","content":[{"type":"text","text":"answer"}]}}`,
		`{"type":"user","uuid":"`+sent+`","parentUuid":"a1","isSidechain":false,"message":{"role":"user","content":[{"type":"text","text":"a notice the manager sent"}]}}`,
	)
	targets, tip, err := RewindTargets(idGamma)
	if err != nil {
		t.Fatalf("RewindTargets: %v", err)
	}
	if len(targets) != 1 || targets[0].UUID != "u1" {
		t.Errorf("the picker offers %+v, want only the operator's own prompt u1", targets)
	}
	if tip != sent {
		t.Errorf("the tip is %q, want the manager's send %s: claude counts it, and refuses a rewind that declares an earlier turn", tip, sent)
	}
}
