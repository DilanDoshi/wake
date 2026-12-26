package ui

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// `/new` can opt an agent in to bypass, as `wake new --bypass-permissions` does:
// a switch, so the word after it is still a name.
func TestSlashNewCarriesTheBypassOptInAsASwitch(t *testing.T) {
	for _, tc := range []struct {
		draft, name string
	}{
		{"/new sydney --bypass-permissions", "sydney"},
		{"/new --bypass-permissions sydney", "sydney"},
		{"/new --bypass-permissions", ""},
		{"/NEW sydney --Bypass-Permissions", "sydney"},
	} {
		t.Run(tc.draft, func(t *testing.T) {
			fresh(t)
			a := newRoomApp(t).withSize(200, 40)
			m, cmd := typeAndSubmit(a, tc.draft)
			f := sentFrame(t, m.(App), cmd)
			if f.Kind != rpc.FrameSpawn || f.Text != tc.name {
				t.Fatalf("the frame is %q for %q, want a spawn for %q", f.Kind, f.Text, tc.name)
			}
			if !f.AllowBypass {
				t.Error("the spawn frame does not carry the opt-in")
			}
		})
	}
}

func TestSlashNewLeavesTheOptInOffUnlessAsked(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40)
	m, cmd := typeAndSubmit(a, "/new sydney --max-budget-usd 5")
	if f := sentFrame(t, m.(App), cmd); f.AllowBypass {
		t.Error("a /new that did not say it opted the agent in")
	}
}

func TestTheNewUsageNamesTheBypassSwitch(t *testing.T) {
	if !strings.Contains(newUsage, bypassNewFlag) {
		t.Errorf("newUsage %q does not name %s", newUsage, bypassNewFlag)
	}
}
