package daemon

// What a ⌃Q or a signal writes beside each agent it parks: the one word a reopen
// reads to bring the fleet back as it was left (owner's 2026-12-09 ruling).

import (
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// idleAgent spawns the reopen fake and waits for its start-up turn to end.
func idleAgent(t *testing.T, c *testClient, id, name string) {
	t.Helper()
	c.spawn(id, name)
	c.awaitEvent(id, "done")
	c.awaitState(id, rpc.StateIdle)
}

func TestAParkingQuitMarksWhatEachAgentWasDoing(t *testing.T) {
	for _, q := range parkingQuits {
		t.Run(q.name, func(t *testing.T) {
			fakeClaudeOnPath(t, reopenScript)
			d := startDaemon(t)
			c := attach(t, d.socket)
			busyAgent(t, c, idAlpha, "alex")
			idleAgent(t, c, idBeta, "bo")
			idleAgent(t, c, idGamma, "cy")
			c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idGamma})
			c.awaitState(idGamma, rpc.StateParked)

			q.quit(t, d, c)

			want := map[string]string{idAlpha: leftWorking, idBeta: leftIdle, idGamma: leftParked}
			got := bookedLeft(t, d.socket)
			for id, mark := range want {
				if got[id] != mark {
					t.Errorf("session %s is booked %q, want %q (book: %v)", id, got[id], mark, got)
				}
			}
		})
	}
}

// A blocked agent's turn is open: the quit withdraws its ask, and a reopen has a
// turn to pick up, not an idle agent to leave be.
func TestAParkingQuitMarksABlockedAgentWorking(t *testing.T) {
	for _, q := range parkingQuits {
		t.Run(q.name, func(t *testing.T) {
			fakeClaudeOnPath(t, "ask")
			d := startDaemon(t)
			c := attach(t, d.socket)
			c.spawn(idAlpha, "alex")
			c.await("the permission ask", func(f rpc.Frame) bool {
				return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Kind == core.KindPermissionRequest
			})
			c.awaitState(idAlpha, rpc.StateBlocked)

			q.quit(t, d, c)

			if got := bookedLeft(t, d.socket)[idAlpha]; got != leftWorking {
				t.Errorf("a blocked agent is booked %q, want %q", got, leftWorking)
			}
		})
	}
}

// A stop is final: the park book it leaves holds nothing to bring back.
func TestAStopLeavesNothingMarked(t *testing.T) {
	fakeClaudeOnPath(t, reopenScript)
	d := startDaemon(t)
	c := attach(t, d.socket)
	idleAgent(t, c, idAlpha, "alex")

	c.send(rpc.Frame{Kind: rpc.FrameQuit})
	d.waitForExit(t)

	if got := bookedLeft(t, d.socket); len(got) != 0 {
		t.Errorf("the book holds %v after a stop, want nothing", got)
	}
}

// An interrupt ends the turn it is sent to, and a stop ends the process, so an
// agent marked after either reads idle or gone: the mark is taken first. A
// statement order, not a behaviour a test can time - the interrupt is written
// from another goroutine, so the state has not moved by the time a late mark
// reads it.
func TestTheMarkIsTakenBeforeAnAgentIsInterruptedOrStopped(t *testing.T) {
	loop := ""
	for _, stmt := range functionBody(t, "server.go", "shutdown").List {
		if text := stmtText(t, stmt); strings.Contains(text, "s.stopForShutdown(") {
			loop = text
		}
	}
	markAt := strings.Index(loop, "a.markLeft()")
	for _, later := range []string{"a.beginPark()", "s.stopForShutdown(a)"} {
		laterAt := strings.Index(loop, later)
		switch {
		case markAt < 0 || laterAt < 0:
			t.Fatalf("shutdown's per-agent loop holds %q at %d and %q at %d, so this orders nothing:\n%s",
				"a.markLeft()", markAt, later, laterAt, loop)
		case markAt > laterAt:
			t.Errorf("shutdown marks an agent after %s: its turn is over by then and a working agent is booked idle", later)
		}
	}
}

// A usage limit's or an unreachable API's resume lives in this daemon's memory
// alone, so a quit that parks an agent it has stopped leaves the next daemon to owe
// the continue: the agent is marked working, whatever its idle row says (BUG-104).
func TestAParkingQuitMarksAnAgentALimitOrAnUnreachableAPIStoppedWorking(t *testing.T) {
	stops := map[string]func(t *testing.T) *agent{
		"usage limit": func(t *testing.T) *agent { return stoppedAgent(t, time.Now()) },
		"unreachable API": func(t *testing.T) *agent {
			a := effortAgent(t)
			if !a.noteLimit(core.Event{Kind: core.KindAPIError, Notice: core.NoticeAPIUnreachable}, time.Now()) {
				t.Fatal("an unreachable API recorded no stop")
			}
			return a
		},
	}
	for name, stopped := range stops {
		t.Run(name, func(t *testing.T) {
			a := stopped(t)
			a.markLeft()
			a.mu.Lock()
			got := a.left
			a.mu.Unlock()
			if got != leftWorking {
				t.Errorf("an agent a %s stopped is marked %q at the quit, want %q", name, got, leftWorking)
			}
		})
	}
}

// End to end: the agent a limit stopped is brought back by the reopen and sent one
// continue, which the limit's own resume would have sent had the daemon lived.
func TestAReopenResumesAnAgentAUsageLimitStoppedBeforeTheQuit(t *testing.T) {
	socket := tempSocket(t)
	configDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", configDir)
	t.Setenv(fakeLimitTextEnv, noResetNamed)
	signIn(t, configDir, acctLimited, "1")
	fakeClaudeOnPath(t, "usagelimit")
	plantTranscript(t, idAlpha)
	d := startDaemonOn(t, socket)
	c := attach(t, socket)
	stopOnLimit(t, c, idAlpha, "sydney")
	c.send(rpc.Frame{Kind: rpc.FrameParkAll})
	d.waitForExit(t)
	if got := bookedLeft(t, socket)[idAlpha]; got != leftWorking {
		t.Fatalf("the agent the limit stopped is booked %q, want %q", got, leftWorking)
	}

	signIn(t, configDir, "acct-b", "2") // the limit is lifted by the time the fleet is reopened
	r := reopened(t, socket)
	r.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: idAlpha}) // what the window asks of every agent
	r.awaitResumed(idAlpha)
	r.awaitEvent(idAlpha, "working as acct-b")
	continuesSent(r, idAlpha, "continues=1 marked=1")
}

// An agent the operator parked by hand is parked at a parking quit, whatever its turn
// is still doing: the reopen brings back a ▪ row and sends it nothing (BUG-106; the
// owner's 2026-12-09 ruling). A /quit in flight is not a park, and stays working.
func TestAHandParkInFlightAtAParkingQuitIsMarkedParkedWhateverItsTurnIsDoing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(a *agent)
		want  string
	}{
		{"parked by hand, its turn still running", func(a *agent) { a.beginPark(); a.mu.Lock(); a.stopped = true; a.mu.Unlock() }, leftParked},
		{"park asked for, stdin still open: the quit's own interrupt reaches it", func(a *agent) { a.beginPark() }, leftWorking},
		{"being quit, its turn still running", func(a *agent) { a.markQuitting(); a.mu.Lock(); a.stopped = true; a.mu.Unlock() }, leftWorking},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := effortAgent(t)
			a.noteSent() // a turn is owed: the roster reads it working
			tc.setup(a)
			a.markLeft()
			a.mu.Lock()
			got, hand := a.left, a.handParked
			a.mu.Unlock()
			if got != tc.want {
				t.Errorf("marked %q, want %q", got, tc.want)
			}
			if hand != (tc.want == leftParked) {
				t.Errorf("handParked is %v for a mark of %q", hand, got)
			}
		})
	}
}
