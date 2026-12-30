package ui

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// cloudReport is a session report for one cloud agent, the way the daemon sends it.
func cloudReport(id, name, state string, cloud rpc.CloudStatus) rpc.SessionStatus {
	return rpc.SessionStatus{ID: id, Name: name, State: state, Dir: "/tmp/harbor", Cloud: &cloud}
}

func cloudFleet(t *testing.T, sessions ...rpc.SessionStatus) Fleet {
	t.Helper()
	return NewFleet().WithStatus(&rpc.Status{Sessions: sessions})
}

// A cloud row is carried off the report, and a local one has none.
func TestAReportsCloudHalfReachesItsAgent(t *testing.T) {
	f := cloudFleet(t,
		cloudReport("c1", "nora", rpc.StateWorking, rpc.CloudStatus{ID: "session_01Ab", URL: "https://claude.ai/code/session_01Ab", Repo: "o/r", StateKnown: true, ReadAt: 1700000000000, Home: "h"}),
		rpc.SessionStatus{ID: "l1", Name: "alex", State: rpc.StateIdle},
	)
	nora, _ := f.Agent("c1")
	if !nora.IsCloud() {
		t.Fatal("a session whose report carries Cloud is not a cloud agent")
	}
	want := cloudSet{id: "session_01Ab", url: "https://claude.ai/code/session_01Ab", repo: "o/r", home: "h", readAt: 1700000000000, known: true}
	if *nora.cloud != want {
		t.Errorf("cloud = %+v, want %+v", *nora.cloud, want)
	}
	if alex, _ := f.Agent("l1"); alex.IsCloud() {
		t.Error("a local session reads as a cloud agent")
	}
}

// An unchanged report keeps the pointer, so Observe's equality and the row memo's key hold still.
func TestAnUnchangedCloudReportKeepsThePointer(t *testing.T) {
	report := cloudReport("c1", "nora", rpc.StateIdle, rpc.CloudStatus{ID: "session_01Ab", StateKnown: true})
	f := cloudFleet(t, report)
	before, _ := f.Agent("c1")
	after, _ := f.WithStatus(&rpc.Status{Sessions: []rpc.SessionStatus{report}}).Agent("c1")
	if before.cloud != after.cloud {
		t.Error("an identical report replaced the cloud pointer: every agent compare would read the row as changed")
	}
	moved := report
	moved.Cloud = &rpc.CloudStatus{ID: "session_01Ab", StateKnown: true, Waiting: true}
	again, _ := f.WithStatus(&rpc.Status{Sessions: []rpc.SessionStatus{moved}}).Agent("c1")
	if !again.cloud.waiting {
		t.Error("a report that says the session is waiting did not reach the row")
	}
}
