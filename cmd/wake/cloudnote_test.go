package main

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func cloudReport() rpc.Status {
	return rpc.Status{Running: true, MaxAgents: 5, Sessions: []rpc.SessionStatus{
		{ID: "a1000000-0000-4000-8000-000000000001", Name: "kit", State: rpc.StateIdle},
		{ID: "a1000000-0000-4000-8000-000000000002", Name: "nora", State: rpc.StateWorking, Cloud: &rpc.CloudStatus{ID: "session_01A", StateKnown: true}},
		{ID: "a1000000-0000-4000-8000-000000000003", Name: "luca", State: rpc.StateBlocked, Cloud: &rpc.CloudStatus{ID: "session_01B", StateKnown: true, Waiting: true}},
	}}
}

func TestACloudAgentHoldsNoLocalSlot(t *testing.T) {
	if got := runningCount(cloudReport()); got != 1 {
		t.Fatalf("runningCount = %d, want 1: a cloud agent is no process of the fleet's and takes no slot of its cap", got)
	}
}

func TestStopNamesTheCloudAgentsItForgetsAndSaysTheyKeepRunning(t *testing.T) {
	got := stoppingLine(cloudReport(), nil)
	for _, want := range []string{"Stopping 1 agent", "Forgetting 2 cloud agents", "keep running in Claude's cloud and using your plan", "nora, luca", "Claude app"} {
		if !strings.Contains(got, want) {
			t.Errorf("stoppingLine = %q, want it to say %q", got, want)
		}
	}
	one := cloudReport()
	one.Sessions = one.Sessions[:2]
	if got := stoppingLine(one, nil); !strings.Contains(got, "Forgetting 1 cloud agent, which keeps running") {
		t.Errorf("one cloud agent: %q", got)
	}
}

func TestAFleetWithNoCloudAgentsStopsWithTheWordsItAlwaysHad(t *testing.T) {
	st := cloudReport()
	st.Sessions = st.Sessions[:1]
	if got := stoppingLine(st, nil); strings.Contains(got, "cloud") {
		t.Errorf("stoppingLine = %q: no cloud agent, no cloud words", got)
	}
}

func TestStatusSaysWhereACloudAgentRunsAndWhatItDoesNotKnow(t *testing.T) {
	got := formatStatus(cloudReport(), "")
	if !strings.Contains(got, "cloud session_01A") || !strings.Contains(got, "cloud session_01B (waiting on you in the Claude app)") {
		t.Fatalf("status = %s", got)
	}
}
