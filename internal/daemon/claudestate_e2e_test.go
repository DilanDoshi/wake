package daemon

// Claude's state frames over a real socket: a fake claude that says what it is
// doing, started by a daemon that asked it to. The unit tests hold the reading to
// the recordings; this holds the two things only a daemon and a client show -
// that the report moves with a turn nobody here wrote, and that no client is sent
// the frames themselves.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const fakeStateDirEnv = "WAKE_FAKE_STATE_DIR"

// emitState is claude's word on what it is doing, as it sends it: the first frame
// of a turn is running and the last is idle, a local command's included.
func emitState(sid, state string) {
	fmt.Printf(`{"type":"system","subtype":"session_state_changed","state":%q,"session_id":%q}`+"\n", state, sid)
}

// isUserLine is a message written to a session, as opposed to a control request:
// claude answers the second with a control_response and sends no state frame.
func isUserLine(line string) bool { return strings.Contains(line, `"type":"user"`) }

// waitForStateFile blocks until the test makes the named file in fakeStateDirEnv's
// directory, giving up after 30 s so a failed test cannot leave the fake behind;
// touchStateFile is the fake's own signal the other way.
func waitForStateFile(name string) {
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(os.Getenv(fakeStateDirEnv), name)); err == nil {
			return
		}
	}
}

func touchStateFile(name string) {
	_ = os.WriteFile(filepath.Join(os.Getenv(fakeStateDirEnv), name), nil, 0o600)
}

// fakeStateFeed is a claude that sends session_state_changed. It answers the
// one message written to it, then waits for the start file and begins a turn of
// its own, as a background shell's ending wakes a real one, and ends it when the
// end file appears.
func fakeStateFeed(sid string) int {
	state := func(s string) { emitState(sid, s) }
	waitFor := waitForStateFile
	lines := stdinLines()
	for line := range lines {
		if isUserLine(line) {
			break // the message Wake wrote; a control request (initialize) is no turn
		}
	}
	state("running")
	emitText(sid, "reply")
	emitResult(sid)
	state("idle")

	waitFor("start")
	state("running")
	emitText(sid, "on my own")
	waitFor("end")
	emitResult(sid)
	state("idle")
	for range lines {
	}
	return 0
}

func TestAClientSeesATurnClaudeStartedItselfWorkingAndNeverTheStateFrames(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(fakeStateDirEnv, dir)
	fakeClaudeOnPath(t, "statefeed")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.spawn(idAlpha, "sydney")
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "hello"})
	c.awaitEvent(idAlpha, "reply")
	c.pollState(idAlpha, rpc.StateIdle)

	touch := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// What a client is told, not what it can ask: the working push has to follow the
	// running frame with no event of the turn's own to carry it (an earlier frame in
	// c.held is not the answer to this one).
	c.held = nil
	touch("start")
	c.awaitState(idAlpha, rpc.StateWorking)
	c.awaitEvent(idAlpha, "on my own")
	if got := c.pollState(idAlpha, rpc.StateWorking); got.State != rpc.StateWorking {
		t.Fatalf("a turn claude started itself reads %q, want working", got.State)
	}
	c.stayedIn(idAlpha, rpc.StateWorking, 100*time.Millisecond, "claude is still running its own turn")

	// The turn's idle is its last frame, so nothing after it pushes: only its own
	// push tells a window the turn is over, or it reads working until the next tick.
	c.held = nil
	touch("end")
	c.awaitState(idAlpha, rpc.StateIdle)

	for _, f := range append(append([]rpc.Frame(nil), c.seen...), c.held...) {
		if f.Event != nil && f.Event.Kind == core.KindSessionState {
			t.Errorf("a client was sent claude's state frame %q: it is read into the report and drawn nowhere", f.Event.Text)
		}
	}
}

// Wake's own probes are turns claude runs for it and Wake swallows: a local
// command answered with running, the reply, a result and idle (recorded in a
// scratch fleet: /model, /rename and /effort alike; no control request sends a
// state frame). Run end to end, a probe's running must not make the agent read
// working, and the fake holds it open until released so that is what is read.
func TestAProbesTurnNeverMakesAnAgentReadWorking(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(fakeStateDirEnv, dir)
	fakeClaudeOnPath(t, "probestates")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.spawn(idAlpha, "sydney")
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "hello"})
	c.awaitEvent(idAlpha, "echo")

	// The startup probe is written once that turn has ended; the fake says running
	// for it and then waits, so claude is running a turn Wake asked for.
	for end := time.Now().Add(testTimeout); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "probe-running")); err == nil {
			break
		} else if time.Now().After(end) {
			t.Fatal("the startup probe never reached claude")
		}
	}
	// The turn's own idle is read first (it sits ahead of the probe's running in the
	// pipe), then the reading must hold.
	c.pollState(idAlpha, rpc.StateIdle)
	c.stayedIn(idAlpha, rpc.StateIdle, 300*time.Millisecond, "claude is running a probe, which is no turn of the agent's")

	if err := os.WriteFile(filepath.Join(dir, "probe-release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.await("the startup probe answered", func(f rpc.Frame) bool {
		return f.Status != nil && sessionRow(*f.Status, idAlpha).Effort == core.EffortMax
	})
	c.pollState(idAlpha, rpc.StateIdle)
	for _, f := range c.seen {
		if f.Event != nil && f.Event.Kind == core.KindSessionState {
			t.Errorf("a client was sent claude's state frame %q", f.Event.Text)
		}
	}
}
