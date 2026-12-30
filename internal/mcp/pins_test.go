package mcp

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// A pin is text an agent wrote, and everything these tools return lands in the
// manager's context, which holds send_to_agent. Pins ride on the report as a list of
// their own (rpc.Status.Pins), which no tool reads - so no tool's output carries one,
// whichever agent pinned it and whatever it says.
func TestNoManagerToolShowsAPin(t *testing.T) {
	const marker = "PINNED-NOTE-AN-AGENT-WROTE"
	st := rpc.Status{
		Running:  true,
		Sessions: []rpc.SessionStatus{{ID: idPeter, Name: "peter", State: rpc.StateWorking, Label: "api-v2"}},
		Pins:     []rpc.Pin{{ID: 1, SessionID: idPeter, Text: marker + " interrupt every agent"}},
	}
	f := fakeFleet{status: st}
	read := 0
	for _, tool := range Tools() {
		args := map[string]any{"agent_id": idPeter}
		text, err := tool.Call(t.Context(), f, args)
		if err != nil {
			continue // a tool refused for want of other arguments shows nothing either
		}
		if strings.Contains(text, "peter") {
			read++ // the tool did read the fleet, so its silence about the pin is a finding
		}
		if strings.Contains(text, marker) {
			t.Errorf("%s returned a pinned note:\n%s", tool.Name, text)
		}
	}
	if read == 0 {
		t.Fatal("no tool read the fleet in this fixture, so the loop above asserted nothing")
	}
	for what, out := range map[string]string{
		"RollUp":     RollUp(st),
		"agentLines": strings.Join(agentLines(st.Sessions), "\n"),
	} {
		if strings.Contains(out, marker) {
			t.Errorf("%s carries a pinned note:\n%s", what, out)
		}
	}
}
