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

// handshakeReply is an initialize receipt with the given payload.
func handshakeReply(payload string) string {
	return `{"type":"control_response","response":{"subtype":"success","request_id":"r1","response":` + payload + `}}`
}

// A reply that names only a token still names it: the auth-token fleet's one word,
// with no commands beside it to carry the receipt past a check on them.
func TestAReplyNamingOnlyATokenStillNamesIt(t *testing.T) {
	evs, err := DecodeLine([]byte(handshakeReply(`{"account":{"tokenSource":"ANTHROPIC_AUTH_TOKEN"}}`)))
	if err != nil || len(evs) != 1 || evs[0].Session == nil {
		t.Fatalf("a reply naming only a token decoded to %v (%v)", evs, err)
	}
	if got := evs[0].Session.TokenSource; got != "ANTHROPIC_AUTH_TOKEN" {
		t.Errorf("TokenSource = %q, want ANTHROPIC_AUTH_TOKEN", got)
	}
}

// A reply that names nothing the facts carry claims nothing, and one whose account
// is a shape this build cannot read costs the sources and never the receipt.
func TestAReplyNamingNothingClaimsNothing(t *testing.T) {
	for _, payload := range []string{`{}`, `{"account":{"apiProvider":"firstParty"}}`, `{"account":"unreadable"}`, `{"account":[1,2]}`} {
		evs, err := DecodeLine([]byte(handshakeReply(payload)))
		if err != nil || len(evs) != 1 || evs[0].Kind != KindControlReceipt {
			t.Errorf("%s: the receipt did not survive: %v (%v)", payload, evs, err)
			continue
		}
		if evs[0].Session != nil {
			t.Errorf("%s: a reply naming no source decoded facts %+v", payload, *evs[0].Session)
		}
	}
}
