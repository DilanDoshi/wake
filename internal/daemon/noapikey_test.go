package daemon

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// fakeCredentialEnv is a claude that says where its login came from by what its
// own environment holds, the way the real one's handshake reply does: so a test
// sees what an agent was started with, not what the daemon meant to give it.
func fakeCredentialEnv(sid string) int {
	source := func(name string) string {
		if _, set := os.LookupEnv(name); set {
			return name
		}
		return core.CredentialNone
	}
	for line := range stdinLines() {
		id := controlRequestID(line)
		switch {
		case strings.Contains(line, `"subtype":"initialize"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"account":{"apiKeySource":%q,"tokenSource":%q}}}}`+"\n",
				id, source(core.EnvAPIKey), source(core.EnvAuthToken))
		case strings.Contains(line, `"subtype":"mcp_status"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"mcpServers":[]}}}`+"\n", id)
		default:
			emitText(sid, "echo: "+line)
			emitResult(sid)
		}
	}
	return 0
}

// credentialOf waits for a report naming where a session's login came from.
func (c *testClient) credentialOf(id, want string) {
	c.t.Helper()
	c.await(fmt.Sprintf("a status push giving %s the credential %q", id, want), func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameStatusPush && f.Status != nil && sessionRow(*f.Status, id).Credential == want
	})
}

// The switch is the fleet's, set on any connection and lasting the daemon's
// life. It strips the two environment credentials from every agent launched
// after it, and stops nothing already running.
func TestNoAPIKeyStripsTheCredentialsFromAgentsStartedAfterIt(t *testing.T) {
	t.Setenv(core.EnvAPIKey, "not-a-key")
	t.Setenv(core.EnvAuthToken, "not-a-token")
	fakeClaudeOnPath(t, "credentialenv")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.spawn(idAlpha, "sydney")
	c.credentialOf(idAlpha, core.EnvAPIKey)
	if c.status().NoAPIKey {
		t.Fatal("the report says the switch is on before anyone sent it")
	}

	c.send(rpc.Frame{Kind: rpc.FrameNoAPIKey})
	c.await("a report saying the switch is on", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameStatusPush && f.Status != nil && f.Status.NoAPIKey
	})

	c.spawn(idBeta, "alex")
	c.credentialOf(idBeta, core.CredentialNone)
	if got := sessionRow(c.status(), idAlpha).Credential; got != core.EnvAPIKey {
		t.Errorf("the switch changed the agent already running: Credential = %q, want it kept", got)
	}
}

// A wake and the manager reach the same door as a spawn, so a woken agent
// comes back without the key the switch took from the fleet.
func TestAWokenAgentComesBackWithoutTheCredentialsOnceTheSwitchIsOn(t *testing.T) {
	t.Setenv(core.EnvAPIKey, "not-a-key")
	fakeClaudeOnPath(t, "credentialenv")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.spawn(idAlpha, "sydney")
	c.credentialOf(idAlpha, core.EnvAPIKey)
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "go"})
	c.awaitEvent(idAlpha, "echo: ")
	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	c.awaitState(idAlpha, rpc.StateParked)

	c.send(rpc.Frame{Kind: rpc.FrameNoAPIKey})
	c.send(rpc.Frame{Kind: rpc.FrameWake, SessionID: idAlpha})
	c.credentialOf(idAlpha, core.CredentialNone)
}

// With the switch never sent, nothing changes: the fleet runs on what its shell
// gave it, which is how it has always run.
func TestWithoutTheSwitchAnAgentKeepsTheEnvironmentItWasGiven(t *testing.T) {
	t.Setenv(core.EnvAPIKey, "not-a-key")
	fakeClaudeOnPath(t, "credentialenv")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.credentialOf(idAlpha, core.EnvAPIKey)
}

// The switch is the fleet's, not the connection's: another window's frame strips
// what the spawning window's agents start with.
func TestAnotherClientsSwitchStripsWhatThisClientSpawns(t *testing.T) {
	t.Setenv(core.EnvAPIKey, "not-a-key")
	fakeClaudeOnPath(t, "credentialenv")
	d := startDaemon(t)
	first, second := attach(t, d.socket), attach(t, d.socket)

	second.send(rpc.Frame{Kind: rpc.FrameNoAPIKey})
	second.await("a report saying the switch is on", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameStatusPush && f.Status != nil && f.Status.NoAPIKey
	})
	first.spawn(idAlpha, "sydney")
	first.credentialOf(idAlpha, core.CredentialNone)
}
