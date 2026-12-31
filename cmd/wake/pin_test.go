package main

// `wake pin`: an agent's one-line note above the operator's box, written through
// the agent's own socket as one frame. Run by a person there is nothing to pin
// for, and the verb - like `wake mcp` - never starts a daemon to find out.

import (
	"io"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// One verb, one frame: the words become the pin's text, and the agent is the
// session its environment names - the daemon never has to guess who ran it.
func TestWakePinSendsOnePinFrameForTheAgentThatRanIt(t *testing.T) {
	d := startFakeDaemon(t, 0, oneAgentFleet(mcpPeter, "peter"))
	t.Setenv(daemon.SocketEnv, d.socket)
	t.Setenv(core.AgentSessionEnv, mcpPeter)

	var out strings.Builder
	if err := run([]string{"pin", "need", "the staging key"}, &out); err != nil {
		t.Fatalf("wake pin: %v", err)
	}
	got := d.lastOfKind(rpc.FramePin)
	if got.SessionID != mcpPeter || got.Text != "need the staging key" {
		t.Errorf("the daemon was sent %+v, want the agent's id and its words joined", got)
	}
	if out.String() != "pinned\n" {
		t.Errorf("wake pin said %q, want the one word the agent needs", out.String())
	}
}

// The verb applies the daemon's own fence so it can say a note was cut, and
// sends what the fence kept.
func TestWakePinSaysWhenItCutTheNote(t *testing.T) {
	d := startFakeDaemon(t, 0, oneAgentFleet(mcpPeter, "peter"))
	t.Setenv(daemon.SocketEnv, d.socket)
	t.Setenv(core.AgentSessionEnv, mcpPeter)

	var out strings.Builder
	if err := run([]string{"pin", strings.Repeat("x", rpc.MaxPinRunes+40)}, &out); err != nil {
		t.Fatalf("wake pin: %v", err)
	}
	if got := d.lastOfKind(rpc.FramePin).Text; len([]rune(got)) != rpc.MaxPinRunes {
		t.Errorf("the verb sent %d runes, want the note cut to %d", len([]rune(got)), rpc.MaxPinRunes)
	}
	if !strings.Contains(out.String(), "cut to 500 characters") {
		t.Errorf("wake pin said %q, want it to say the note was cut", out.String())
	}
}

// Run by a person in a shell there is no agent to pin for: the verb says so,
// and dials nothing it did not find.
func TestWakePinOutsideAnAgentIsRefusedAndStartsNothing(t *testing.T) {
	socket := tempSocket(t)
	t.Setenv(daemon.SocketEnv, socket)
	t.Setenv(core.AgentSessionEnv, "")

	err := run([]string{"pin", "hello"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), core.AgentSessionEnv) {
		t.Fatalf("wake pin with no %s: err = %v, want a refusal that names it", core.AgentSessionEnv, err)
	}
	if conn, derr := daemon.Dial(socket); derr == nil {
		_ = conn.Close()
		t.Error("something is listening after `wake pin` ran with nothing to pin for: the verb started a daemon")
	}
}

// An agent whose daemon is gone is told so, in its own words - not the
// manager's "call list_agents" - and still starts nothing.
func TestWakePinWithNoDaemonSaysNothingWasPinned(t *testing.T) {
	socket := tempSocket(t)
	t.Setenv(daemon.SocketEnv, socket)
	t.Setenv(core.AgentSessionEnv, mcpPeter)

	err := run([]string{"pin", "hello"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "nothing was pinned") || strings.Contains(err.Error(), "list_agents") {
		t.Fatalf("wake pin against no daemon: err = %v, want it to say nothing was pinned", err)
	}
	if conn, derr := daemon.Dial(socket); derr == nil {
		_ = conn.Close()
		t.Error("something is listening after `wake pin` ran against nothing: the verb started a daemon")
	}
}

// `--clear` takes the agent's own pins down: one frame addressed to itself.
func TestWakePinClearTakesTheAgentsOwnPinsDown(t *testing.T) {
	d := startFakeDaemon(t, 0, oneAgentFleet(mcpPeter, "peter"))
	t.Setenv(daemon.SocketEnv, d.socket)
	t.Setenv(core.AgentSessionEnv, mcpPeter)

	var out strings.Builder
	if err := run([]string{"pin", "--clear"}, &out); err != nil {
		t.Fatalf("wake pin --clear: %v", err)
	}
	if got := d.lastOfKind(rpc.FrameUnpin); got.SessionID != mcpPeter || got.Text != "" {
		t.Errorf("the daemon was sent %+v, want an unpin for the agent itself and no pin id", got)
	}
	if out.String() != "cleared your pins\n" {
		t.Errorf("wake pin --clear said %q", out.String())
	}
}

// What is not a note and not a clear is a mistake the agent reads, not a frame.
func TestWakePinRefusesNothingToSayAndAClearWithWords(t *testing.T) {
	d := startFakeDaemon(t, 0, oneAgentFleet(mcpPeter, "peter"))
	t.Setenv(daemon.SocketEnv, d.socket)
	t.Setenv(core.AgentSessionEnv, mcpPeter)

	for _, args := range [][]string{{"pin"}, {"pin", "  "}, {"pin", "--clear", "now"}} {
		if err := run(args, io.Discard); err == nil {
			t.Errorf("wake %s was taken", strings.Join(args, " "))
		}
	}
	for _, kind := range []string{rpc.FramePin, rpc.FrameUnpin} {
		if got := d.lastOfKind(kind); got.Kind != "" {
			t.Errorf("a refused invocation still sent %+v", got)
		}
	}
}

// A daemon's refusal reaches the agent as the text the daemon wrote.
func TestWakePinShowsTheDaemonsRefusal(t *testing.T) {
	d := listenAs(t, &fakeDaemon{status: oneAgentFleet(mcpPeter, "peter"), sendRefusal: "peter is parked, so it cannot pin"})
	t.Setenv(daemon.SocketEnv, d.socket)
	t.Setenv(core.AgentSessionEnv, mcpPeter)
	err := run([]string{"pin", "hello"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "parked") {
		t.Errorf("wake pin against a daemon that refused: err = %v, want the daemon's own words", err)
	}
}
