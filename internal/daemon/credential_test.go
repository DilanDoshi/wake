package daemon

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

func credentialAgent() *agent {
	return newAgent(idAlpha, "sydney", "dev-5748", spawnedIn, "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
}

// answerHandshake is the handshake's reply, as handshakeAnswered reads it.
func answerHandshake(t *testing.T, a *agent, facts *core.SessionFacts) {
	t.Helper()
	a.initID = "init-1"
	if !a.handshakeAnswered(core.Event{Kind: core.KindControlReceipt, RequestID: "init-1", Session: facts}) {
		t.Fatal("the handshake's reply was not recognised")
	}
}

// A report is the only route a window that attached after an init has to where
// the agent's login came from.
func TestAnAgentReportsWhereItsLoginCameFrom(t *testing.T) {
	a := credentialAgent()
	if got := a.snapshot().Credential; got != "" {
		t.Fatalf("Credential = %q before anything was said, want none claimed", got)
	}
	a.observe(core.Event{Kind: core.KindSystem, Session: &core.SessionFacts{KeySource: "ANTHROPIC_API_KEY"}})
	if got := a.snapshot().Credential; got != "ANTHROPIC_API_KEY" {
		t.Errorf("Credential = %q after an init naming the key, want ANTHROPIC_API_KEY", got)
	}
}

// A result frame carries no facts about the login, and must not blank them.
func TestAFrameThatNamesNoSourceKeepsTheCredential(t *testing.T) {
	a := credentialAgent()
	a.observe(core.Event{Kind: core.KindSystem, Session: &core.SessionFacts{KeySource: "ANTHROPIC_API_KEY"}})
	a.observe(core.Event{Kind: core.KindTurnEnd, Session: &core.SessionFacts{}})
	if got := a.snapshot().Credential; got != "ANTHROPIC_API_KEY" {
		t.Errorf("Credential = %q after a frame that named none, want the init's kept", got)
	}
}

// The handshake's reply is the only word on an auth token, and every init after
// it says "none" for the key: that must not read as claude.ai.
func TestAnInitSayingNoneDoesNotEraseTheHandshakesToken(t *testing.T) {
	a := credentialAgent()
	answerHandshake(t, a, &core.SessionFacts{TokenSource: "ANTHROPIC_AUTH_TOKEN"})
	if got := a.snapshot().Credential; got != "ANTHROPIC_AUTH_TOKEN" {
		t.Fatalf("Credential = %q after the handshake, want ANTHROPIC_AUTH_TOKEN", got)
	}
	a.observe(core.Event{Kind: core.KindSystem, Session: &core.SessionFacts{KeySource: core.CredentialNone}})
	if got := a.snapshot().Credential; got != "ANTHROPIC_AUTH_TOKEN" {
		t.Errorf("Credential = %q after an init saying none, want the token kept", got)
	}
}

// A new process answers for itself: its handshake replaces what the last
// process's said, so a login that changed between them is not reported stale.
func TestANewHandshakeReplacesTheLastProcessesCredential(t *testing.T) {
	a := credentialAgent()
	answerHandshake(t, a, &core.SessionFacts{KeySource: "ANTHROPIC_API_KEY", TokenSource: core.CredentialNone})
	answerHandshake(t, a, &core.SessionFacts{KeySource: core.CredentialNone, TokenSource: core.CredentialNone})
	if got := a.snapshot().Credential; got != core.CredentialNone {
		t.Errorf("Credential = %q after a handshake naming none, want %q", got, core.CredentialNone)
	}
}

// A reply that names no source claims nothing about one.
func TestAHandshakeThatNamesNoSourceLeavesTheCredential(t *testing.T) {
	a := credentialAgent()
	a.observe(core.Event{Kind: core.KindSystem, Session: &core.SessionFacts{KeySource: "ANTHROPIC_API_KEY"}})
	answerHandshake(t, a, &core.SessionFacts{SlashCommands: []string{"compact"}})
	if got := a.snapshot().Credential; got != "ANTHROPIC_API_KEY" {
		t.Errorf("Credential = %q after a reply naming no source, want the init's kept", got)
	}
}
