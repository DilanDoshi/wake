//go:build unix

// /pause on a real screen: the real binary through a pty, a team of four - two
// mid-turn, one idle and one waiting on a permission ask - and a log of which
// sessions were actually asked to stop. internal/ui holds the rules in process;
// this is the journey a person takes.

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func inState(state string) func(rpc.SessionStatus) bool {
	return func(ss rpc.SessionStatus) bool { return ss.State == state }
}

// sessionIDs is each name's session id, from the daemon's own report.
func sessionIDs(t *testing.T, names ...string) []string {
	t.Helper()
	st, err := daemon.Status(os.Getenv("WAKE_SOCKET"))
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	var ids []string
	for _, name := range names {
		at := slices.IndexFunc(st.Sessions, func(ss rpc.SessionStatus) bool { return ss.Name == name })
		if at < 0 {
			t.Fatalf("no session named %s in %+v", name, st.Sessions)
		}
		ids = append(ids, st.Sessions[at].ID)
	}
	return ids
}

func TestPauseStopsOnlyTheMidTurnMembersOnTheRealScreen(t *testing.T) {
	withScriptedAgent(t, scriptPauses)
	log := filepath.Join(t.TempDir(), "pause.log")
	t.Setenv(pauseLogEnv, log)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 130, 36)
	s.await("ready")
	s.send("\x17") // ⌃W: close the opened pane, main chat focused
	s.await("main chat")
	members := []string{"w1", "w2", "w3", "w4"}
	for _, n := range members {
		s.send("/new " + n + "\r")
		s.await("@" + n + " started")
		s.await("> @" + n)
		s.send("\x1b")
		s.settle()
	}
	for _, n := range members {
		s.send("@" + n + " /team backend\r")
		s.settle()
	}
	s.send("@w1 hold the line\r")
	s.send("@w2 hold the gate\r")
	s.send("@w4 ask me first\r")
	awaitTeamStates(t, s, map[string]func(rpc.SessionStatus) bool{
		"w1": inState(rpc.StateWorking), "w2": inState(rpc.StateWorking),
		"w3": inState(rpc.StateIdle), "w4": inState(rpc.StateBlocked),
	}, "before /pause")
	s.send("@w1 also check the docs\r") // queued behind the held turn
	s.await("also check the docs")
	s.settle()
	t.Logf("SCREENSHOT two mid-turn, one idle, one waiting on you:\n%s", s.dump())

	s.send("/pause @backend\r")
	s.await("paused 2 of @backend (w1, w2) · 1 waiting on you, left alone")
	awaitTeamStates(t, s, map[string]func(rpc.SessionStatus) bool{
		"w1": inState(rpc.StateIdle), "w2": inState(rpc.StateIdle),
		"w3": inState(rpc.StateIdle), "w4": inState(rpc.StateBlocked),
	}, "after /pause @backend")
	// w1 reads what was queued behind the turn it lost.
	s.await("agent heard: also check the docs")
	s.settle()
	t.Logf("SCREENSHOT after /pause @backend:\n%s", s.dump())

	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("read the pause log: %v\n%s", err, s.dump())
	}
	got := strings.Split(strings.TrimSpace(string(raw)), "\n")
	slices.Sort(got)
	var want []string
	for _, id := range sessionIDs(t, "w1", "w2") {
		want = append(want, "interrupt "+id)
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the agents were asked %q, want one interrupt each to w1 and w2 (%q) and nothing else", got, want)
	}
}
