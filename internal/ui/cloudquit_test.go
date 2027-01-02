package ui

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestCloudRunningWordsNameTheAgentsAQuitCannotPark(t *testing.T) {
	for names, want := range map[string]string{
		"":          "",
		"nora":      " 1 cloud agent keeps running, using your plan: nora.",
		"nora luca": " 2 cloud agents keep running, using your plan: nora, luca.",
	} {
		if got := CloudRunningWords(strings.Fields(names)); got != want {
			t.Errorf("%q says %q, want %q", names, got, want)
		}
	}
}

// ⌃Q parks what it can and says so of the cloud agents it cannot: never counted as parked.
func TestCtrlQNamesTheCloudAgentsThatKeepRunningAndCountsNoneAsParked(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(160, 30).withRoster(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s2", Name: "marco", State: rpc.StateParked},
		rpc.SessionStatus{ID: "c1", Name: "nora", State: rpc.StateWorking, Cloud: &rpc.CloudStatus{StateKnown: true}},
		rpc.SessionStatus{ID: "c2", Name: "luca", State: rpc.StateBlocked, Cloud: &rpc.CloudStatus{StateKnown: true, Waiting: true}},
	)
	m, _, handled := confirmQuit(t, a)
	if !handled {
		t.Fatal("⌃Q was not taken by App.key")
	}
	app := m.(App)
	if n, _, _ := app.ParkedFleet(); n != 2 {
		t.Errorf("⌃Q carries %d forward, want alex and marco: a cloud agent is not parked and not carried", n)
	}
	if held := app.AlreadyParked(); held != 1 {
		t.Errorf("AlreadyParked = %d, want marco alone", held)
	}
	said := shown(m)
	for _, want := range []string{"Parking 1 agent (1 already parked)", "2 cloud agents keep running", "luca, nora"} {
		if !strings.Contains(said, want) {
			t.Errorf("the notice reads %q, want %q in it", said, want)
		}
	}
	// On the notice row, which cuts its end, the cloud sentence leads and so cannot read as part of the interrupt.
	if cloud, park := strings.Index(said, "2 cloud agents keep"), strings.Index(said, "Parking 1 agent"); cloud < 0 || park < cloud {
		t.Errorf("the cloud sentence does not lead the notice: %q", said)
	}
	if got := app.QueueAtQuit().Cloud; len(got) != 2 || got[0] != "luca" && got[0] != "nora" {
		t.Errorf("the exit line is handed %v", got)
	}
}
