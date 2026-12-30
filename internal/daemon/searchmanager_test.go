package daemon

// A message the manager sent an agent matches /search as the manager's, which is how
// the conversation it lands on draws it: the hit is not marked as the operator's own.

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestASearchHitOnTheManagersMessageIsNotTheOperators(t *testing.T) {
	q := mustQuery(t, "deploy")
	manager := rpc.NewMessageSend(rpc.MessageManager).ID()
	for name, tc := range map[string]struct {
		id   string
		want core.EventKind
	}{
		"a message the manager sent": {manager, core.KindCrossSession},
		"one the operator typed":     {"rec-typed", core.KindUserText},
	} {
		hit, ok, _ := q.hitOf([]core.Event{{Kind: core.KindUserText, MessageID: tc.id, Text: "deploy at noon"}}, nil)
		if !ok || hit.Kind != tc.want {
			t.Errorf("%s: hit %+v ok %v, want kind %q", name, hit, ok, tc.want)
		}
	}
}
