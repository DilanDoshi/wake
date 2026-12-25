//go:build unix

// The /resume picker's ticks on a real screen: ⌃A over a filtered directory
// brings every conversation in it back at once, and a tick the fleet's cap has
// no slot for stays in the picker, named. internal/ui holds the rules in
// process; this is the journey a person takes after a `wake stop`, typed into
// the real binary through a pty and checked against the daemon's own report.

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	tickedA     = "c1111111-1111-4111-8111-111111111111"
	tickedB     = "c2222222-2222-4222-8222-222222222222"
	tickedC     = "c3333333-3333-4333-8333-333333333333"
	tickedOther = "c4444444-4444-4444-8444-444444444444"
)

// plantedProject is three conversations in harbor-app and one elsewhere, on a
// machine with nothing parked: what a stopped fleet leaves behind.
func plantedProject(t *testing.T) {
	t.Helper()
	projects := projectsTree(t)
	base := t.TempDir()
	harbor, elsewhere := filepath.Join(base, "harbor-app"), filepath.Join(base, "elsewhere")
	for _, dir := range []string{harbor, elsewhere} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("make %s: %v", dir, err)
		}
	}
	// Newest last in this list: C is the newest, so the picker lists C first.
	for i, id := range []string{tickedA, tickedB, tickedC} {
		transcript(t, projects, harbor, id, harbor)
		agedBy(t, projects, id, time.Duration(3-i)*time.Hour)
	}
	transcript(t, projects, elsewhere, tickedOther, elsewhere)
	agedBy(t, projects, tickedOther, 10*time.Hour)
}

// agedBy sets a planted transcript's mtime, which is its place in the picker, so
// the order a test reads does not rest on how fast the files were written.
func agedBy(t *testing.T, projects, id string, age time.Duration) {
	t.Helper()
	at := time.Now().Add(-age)
	found := 0
	err := filepath.WalkDir(projects, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == id+".jsonl" {
			found++
			return os.Chtimes(path, at, at)
		}
		return err
	})
	if err != nil || found != 1 {
		t.Fatalf("age %s: found %d, err %v", id, found, err)
	}
}

// reportedStates is the daemon's own account of each session by id.
func reportedStates(t *testing.T) map[string]rpc.SessionStatus {
	t.Helper()
	st, err := daemon.Status(os.Getenv("WAKE_SOCKET"))
	if err != nil {
		return nil
	}
	out := map[string]rpc.SessionStatus{}
	for _, ss := range st.Sessions {
		out[ss.ID] = ss
	}
	return out
}

// awaitRunning waits until exactly the ids named are running, of the ones
// planted, and fails with the screen otherwise.
func awaitRunning(t *testing.T, s *screen, want ...string) {
	t.Helper()
	deadline := time.Now().Add(screenTimeout)
	for time.Now().Before(deadline) {
		got := reportedStates(t)
		ok := true
		for _, id := range []string{tickedA, tickedB, tickedC, tickedOther} {
			running := got[id].ID != "" && got[id].State != rpc.StateParked && got[id].State != rpc.StateEnded
			if running != slices.Contains(want, id) {
				ok = false
			}
		}
		if ok {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("running sessions are %+v, want exactly %v\n%s", reportedStates(t), want, s.dump())
}

func TestTheResumePickerTicksAWholeFilteredDirectoryAndBringsItBack(t *testing.T) {
	withScriptedAgent(t, "")
	plantedProject(t)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 140, 40)
	s.await("ready")
	s.send("/resume\r")
	s.await("resume session")
	s.awaitGone("reading") // ↵ over a row still being read holds
	s.send("harbor-app")
	s.await("1 of 3")
	s.send("\x01") // ⌃A
	s.await("3 ticked")
	if !strings.Contains(s.text(), "⇥ tick · ⌃A all · ↵ resume") { // the end of the line is cut in this pane
		t.Errorf("the picker's key line does not teach the tick keys\n%s", s.dump())
	}
	t.Logf("SCREENSHOT three ticked after filtering one directory:\n%s", s.dump())
	s.send("\r")

	awaitRunning(t, s, tickedA, tickedB, tickedC)
	s.awaitGone("resume session")
}

func TestAPastCapTickStaysInThePickerNamed(t *testing.T) {
	withScriptedAgent(t, "")
	plantedProject(t)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWake(t, 140, 40, cmdNew, "--max-agents", "3")
	s.await("ready")
	s.awaitManagerRow() // the manager holds a slot too, and starts after the agent
	live := 0
	for _, ss := range reportedStates(t) {
		if ss.State != rpc.StateParked && ss.State != rpc.StateEnded {
			live++
		}
	}
	free := 3 - live
	if free < 1 || free > 2 {
		t.Fatalf("%d sessions live under a cap of 3: the test needs one or two slots free\n%s", live, s.dump())
	}

	s.send("/resume\r")
	s.await("resume session")
	s.awaitGone("reading")
	s.send("harbor-app")
	s.await("1 of 3")
	s.send("\x01")
	s.await("3 ticked")
	s.send("\r")

	// The newest first are the ones that fit (C, then B, then A); the picker stays up on the rest.
	s.await("left out")
	t.Logf("SCREENSHOT the tick the cap had no slot for, named:\n%s", s.dump())
	// On the line itself, not anywhere on the screen: a left-out row is still drawn in
	// the picker under its own short id.
	var said []string
	for _, line := range s.lines() {
		if strings.Contains(line, "left out") {
			said = append(said, line)
		}
	}
	if len(said) == 0 {
		t.Fatalf("no line says who was left out\n%s", s.dump())
	}
	newestFirst := []string{tickedC, tickedB, tickedA}
	sent := newestFirst[:free]
	for _, line := range said {
		if !strings.Contains(line, "fleet cap 3") {
			t.Errorf("the line does not say why: %q", line)
		}
		for _, id := range newestFirst[free:] {
			if !strings.Contains(line, id[:8]) {
				t.Errorf("the line does not name the left-out %s: %q", id[:8], line)
			}
		}
		for _, id := range sent {
			if strings.Contains(line, id[:8]) {
				t.Errorf("the line names %s, which was sent: %q", id[:8], line)
			}
		}
	}
	awaitRunning(t, s, sent...)
}
