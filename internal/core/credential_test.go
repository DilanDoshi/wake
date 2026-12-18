package core

import "testing"

// Recorded on claude 2.1.352 in a scratch HOME with a deliberately bad
// credential in the environment: api-error-env-key.jsonl (a bad
// ANTHROPIC_API_KEY) and api-error-env-token.jsonl (a bad
// ANTHROPIC_AUTH_TOKEN). The two differ where it matters: init names the key
// and never the token, so only the handshake's reply tells a token fleet from a
// claude.ai login.
const (
	envKeyFixture   = "../../testdata/stream/api-error-env-key.jsonl"
	envTokenFixture = "../../testdata/stream/api-error-env-token.jsonl"
)

// factsOf is the SessionFacts of the first event in a fixture that has them
// and is (or is not) a control receipt.
func factsOf(t *testing.T, path string, receipt bool) *SessionFacts {
	t.Helper()
	for _, ev := range decodeFixture(t, path) {
		if ev.Session != nil && (ev.Kind == KindControlReceipt) == receipt {
			return ev.Session
		}
	}
	t.Fatalf("%s: no %s names session facts", path, map[bool]string{true: "handshake reply", false: "init"}[receipt])
	return nil
}

func TestInitNamesWhereTheKeyCameFrom(t *testing.T) {
	for _, c := range []struct{ path, want string }{
		{envKeyFixture, "ANTHROPIC_API_KEY"},
		{envTokenFixture, CredentialNone},
		{"../../testdata/stream/basic-turn.jsonl", CredentialNone},
	} {
		if got := factsOf(t, c.path, false).KeySource; got != c.want {
			t.Errorf("%s: init's key source = %q, want %q", c.path, got, c.want)
		}
	}
}

func TestTheHandshakeReplyNamesBothSources(t *testing.T) {
	for _, c := range []struct{ path, key, token string }{
		{envKeyFixture, "ANTHROPIC_API_KEY", CredentialNone},
		{envTokenFixture, "", "ANTHROPIC_AUTH_TOKEN"},
	} {
		got := factsOf(t, c.path, true)
		if got.KeySource != c.key || got.TokenSource != c.token {
			t.Errorf("%s: reply sources = (%q, %q), want (%q, %q)", c.path, got.KeySource, got.TokenSource, c.key, c.token)
		}
	}
}

// A reply that names no source says nothing about one, and an init after it
// must not be able to read as having named the token: facts that were not said
// stay empty.
func TestAReplyWithNoAccountNamesNoSource(t *testing.T) {
	for _, ev := range decodeFixture(t, "../../testdata/stream/initialize.jsonl") {
		if ev.Kind == KindControlReceipt && ev.Session != nil && ev.Session.KeySource != "" {
			t.Errorf("line %d: a reply with no apiKeySource decoded KeySource %q", ev.line, ev.Session.KeySource)
		}
	}
}

func TestACredentialIsWhicheverSourceNamesOne(t *testing.T) {
	for _, c := range []struct{ key, token, want string }{
		{"ANTHROPIC_API_KEY", CredentialNone, "ANTHROPIC_API_KEY"},
		{CredentialNone, "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_AUTH_TOKEN"},
		{"", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_AUTH_TOKEN"},
		{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"},
		{"apiKeyHelper", CredentialNone, "apiKeyHelper"},
		{CredentialNone, CredentialNone, CredentialNone},
		{CredentialNone, "", CredentialNone},
		{"", CredentialNone, CredentialNone},
		{"", "", ""},
	} {
		if got := Credential(c.key, c.token); got != c.want {
			t.Errorf("Credential(%q, %q) = %q, want %q", c.key, c.token, got, c.want)
		}
	}
}

func TestOnlyTheTwoEnvironmentCredentialsAreOne(t *testing.T) {
	for name, want := range map[string]bool{
		"ANTHROPIC_API_KEY":    true,
		"ANTHROPIC_AUTH_TOKEN": true,
		CredentialNone:         false,
		"":                     false,
		"apiKeyHelper":         false,
		// Wake preserves this one on purpose: a setup-token is the subscription's.
		"CLAUDE_CODE_OAUTH_TOKEN": false,
	} {
		if got := IsEnvCredential(name); got != want {
			t.Errorf("IsEnvCredential(%q) = %v, want %v", name, got, want)
		}
	}
}
