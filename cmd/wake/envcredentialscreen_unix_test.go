//go:build unix

// An environment credential on a real screen: the fleet says once that its agents
// run on the shell's key, a turn that key fails says whose fault it is instead of
// sending anyone to /reauth, and /status names the login. The unit tests hold the
// folds; this holds that the real binary asks the daemon's agents, carries what
// they said to the room, and draws it.

package main

import (
	"strings"
	"testing"
)

const (
	envKeyNotice = "Agents in this fleet use ANTHROPIC_API_KEY from the shell that started it, not your claude.ai login."
	envKeyHint   = "ANTHROPIC_API_KEY (environment) is rejected"
)

// envKeyRoom starts bare `wake` with agents that run on a rejected key.
func envKeyRoom(t *testing.T, cols int) *screen {
	t.Helper()
	withScriptedAgent(t, scriptEnvKey)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	return startWake(t, cols, 30)
}

// The manager is the first agent; its handshake names the key before any turn,
// so the notice is on screen with nothing typed.
func TestTheFirstAgentOnAnEnvKeySaysSoWithNothingTyped(t *testing.T) {
	s := envKeyRoom(t, 160)
	s.await(envKeyNotice)
	s.await("wake --no-api-key uses the login instead")
	s.settle()
	if n := strings.Count(s.text(), "Agents in this fleet use"); n != 1 {
		t.Errorf("the notice is on screen %d times, want once.\n%s", n, s.dump())
	}
}

// The turn the key fails names the key and the way out, and the pin it leaves
// does not send anyone to /reauth.
func TestARejectedEnvKeyIsToldForWhatItIsAndNotSentToReauth(t *testing.T) {
	s := envKeyRoom(t, 160)
	s.await(envKeyNotice)
	s.awaitManagerRow()
	s.send("hello\r")
	s.await(envKeyHint)
	s.await("⌃Q⌃Q, unset it, then wake")
	s.settle()
	if text := s.text(); strings.Contains(text, "/reauth") {
		t.Fatalf("a rejected environment key sent the operator to /reauth.\n%s", s.dump())
	}
}

// At 80 columns the row is cut, and still shows the cause and the first step.
func TestTheEnvKeyHintKeepsItsCauseAndFirstStepAt80Columns(t *testing.T) {
	s := envKeyRoom(t, 80)
	// No sidebar at this width, so the manager is heard from by its notice.
	s.await("Agents in this fleet use ANTHROPIC_API_KEY from the shell")
	s.send("hello\r")
	s.await(envKeyHint)
	s.await("⌃Q⌃Q")
	if text := s.text(); strings.Contains(text, "/reauth") {
		t.Fatalf("the cut row sent the operator to /reauth.\n%s", s.dump())
	}
}

// /status names the login each agent has, in words an operator reads.
func TestStatusNamesTheLoginAnAgentRunsOn(t *testing.T) {
	s := envKeyRoom(t, 140)
	s.awaitManagerRow()
	s.send("/status @manager\r")
	s.await("Login")
	s.await("API key (environment)")
}
