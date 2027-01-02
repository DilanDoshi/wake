package mcp

// A cloud agent claude has said nothing of is idle on the wire (the daemon has no better local
// state) and unknown to a model, which acts on what it is told.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func cloudFleet() rpc.Status {
	return rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: "aaaaaaaa-0000-0000-0000-000000000001", Name: "kit", Dir: "/repo/api", State: rpc.StateIdle},
		{ID: "aaaaaaaa-0000-0000-0000-000000000002", Name: "nora", Dir: "/repo/api", State: rpc.StateIdle, Cloud: &rpc.CloudStatus{ID: "session_01A"}},
		{ID: "aaaaaaaa-0000-0000-0000-000000000003", Name: "luca", Dir: "/repo/api", State: rpc.StateWorking, Cloud: &rpc.CloudStatus{ID: "session_01B", StateKnown: true}},
	}}
}

func TestAManagerIsToldAnUnknownCloudAgentIsUnknownNeverIdle(t *testing.T) {
	f := fakeFleet{status: cloudFleet(), acts: &actions{}}
	for _, tool := range []string{"list_agents", "roll_up"} {
		got := call(t, f, tool, nil)
		var nora string
		for _, line := range strings.Split(got, "\n") {
			if strings.Contains(line, "nora") {
				nora = line
			}
		}
		if nora == "" || strings.Contains(nora, "idle") || !strings.Contains(nora, "unknown") {
			t.Errorf("%s: nora's row reads %q, want unknown and never idle", tool, nora)
		}
	}
	if got := call(t, f, "roll_up", nil); !strings.Contains(got, "1 unknown") || !strings.Contains(got, "1 idle") {
		t.Errorf("roll_up's headline = %q, want one idle and one unknown", got)
	}
	status := call(t, f, "agent_status", map[string]any{agentIDArg: "aaaaaaaa-0000-0000-0000-000000000002"})
	if !strings.Contains(status, "state: unknown") {
		t.Errorf("agent_status = %q, want state: unknown", status)
	}
}
