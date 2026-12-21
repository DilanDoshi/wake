package core

import "slices"

// CredentialNone is the word claude says when nothing overrides its own login.
const CredentialNone = "none"

// EnvCredentials are the environment variables that, when set, make claude use
// them ahead of the claude.ai login: the two that bill the API. Matched against
// Claude Code, maintained by hand. CLAUDE_CODE_OAUTH_TOKEN is not one: it is the
// subscription's own token, which Wake keeps on purpose.
var EnvCredentials = []string{EnvAPIKey, EnvAuthToken}

// The two, spelled once for the surfaces that say which is which.
const (
	EnvAPIKey    = "ANTHROPIC_API_KEY"
	EnvAuthToken = "ANTHROPIC_AUTH_TOKEN"
)

// IsEnvCredential reports whether name is a variable in EnvCredentials.
func IsEnvCredential(name string) bool {
	return slices.Contains(EnvCredentials, name)
}

// Credential is where a session's login came from, from the two sources claude
// names it by: init and the handshake's reply say it as a key source, and only
// the reply says it as a token source (init names a key and never an auth
// token, so a token fleet's init reads "none"). The word is a variable's name,
// CredentialNone, any other source claude names (a key helper), or "" when
// neither source has said.
func Credential(keySource, tokenSource string) string {
	for _, s := range []string{keySource, tokenSource} {
		if s != "" && s != CredentialNone {
			return s
		}
	}
	if keySource == CredentialNone || tokenSource == CredentialNone {
		return CredentialNone
	}
	return ""
}
