package core

import (
	"slices"
	"strings"
	"testing"
)

var credentialEnv = []string{
	"PATH=/usr/bin",
	"ANTHROPIC_API_KEY=not-a-key",
	"ANTHROPIC_AUTH_TOKEN=not-a-token",
	"CLAUDE_CODE_OAUTH_TOKEN=a-setup-token",
	"CLAUDE_CODE_USE_BEDROCK=1",
	"ANTHROPIC_BASE_URL=https://gateway.example",
}

func names(env []string) []string {
	var out []string
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		out = append(out, name)
	}
	return out
}

// By default an agent keeps every credential its shell had: that is how the
// fleet has always run, and the opt-in must not change it.
func TestAnAgentKeepsTheEnvironmentCredentialsUnlessAsked(t *testing.T) {
	got := names(agentEnv(credentialEnv, false))
	for _, want := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"} {
		if !slices.Contains(got, want) {
			t.Errorf("%s was dropped from an agent that was not asked to drop it", want)
		}
	}
}

// Asked, it drops the two that outrank the login and nothing else: not the
// subscription's own token, a cloud provider's switch or a gateway's address.
func TestAnAgentAskedToDropTheEnvironmentCredentialsDropsTheTwoAndNothingElse(t *testing.T) {
	before := slices.Clone(credentialEnv)
	got := names(agentEnv(credentialEnv, true))
	for _, gone := range EnvCredentials {
		if slices.Contains(got, gone) {
			t.Errorf("%s survived", gone)
		}
	}
	for _, kept := range []string{"PATH", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_USE_BEDROCK", "ANTHROPIC_BASE_URL", fileCheckpointingEnv} {
		if !slices.Contains(got, kept) {
			t.Errorf("%s was dropped and must not be", kept)
		}
	}
	if !slices.Equal(credentialEnv, before) {
		t.Error("agentEnv modified the environment it was given")
	}
}

// The one-shot strips these two as well as the token and every provider switch,
// from the same list, so the two cannot drift apart.
func TestTheOneShotStripsTheSameTwoPlusItsOwn(t *testing.T) {
	for _, name := range EnvCredentials {
		if !slices.Contains(oneShotCredentialEnv, name) {
			t.Errorf("the one-shot no longer strips %s", name)
		}
	}
	if !slices.Contains(oneShotCredentialEnv, "CLAUDE_CODE_OAUTH_TOKEN") {
		t.Error("the one-shot no longer strips CLAUDE_CODE_OAUTH_TOKEN")
	}
}
