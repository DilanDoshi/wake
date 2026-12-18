package ui

// A key or token in the environment that started the fleet outranks the
// claude.ai login in every agent it launches (core.EnvCredentials). So when the
// API rejects it, /reauth would restart a process that inherits the same
// environment and fails again, and an auto-park would do the same: the failed
// turn says whose it is instead, and is neither marked nor counted. Where a
// login came from is each agent's own init and handshake (core.Credential),
// never the daemon's environment, so a shim that stripped the key or the
// --no-api-key flag come out right. decisions.md, 2026-12-18.

import (
	"fmt"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// envCredentialFormat is a rejected environment credential: who, which variable
	// (first, so a cut row still names it) and the way out. The words after the dash
	// are the fix, so a row cut at 80 columns keeps the cause and the first step
	// behind a long fleet name too; envCredentialNotice says where the variable
	// comes from.
	envCredentialFormat = "%s: %s is rejected - ⌃Q⌃Q, unset it, then %s"

	// envCredentialNotice is said once a window, when the first agent runs on one.
	envCredentialNotice = "Agents in this fleet use %s from the shell that started it, not your claude.ai login. " +
		"wake " + rpc.NoAPIKeyFlag + " uses the login instead."

	statusLoginName   = "Login"
	statusClaudeAI    = "claude.ai login"
	statusNotSignedIn = "not signed in"
	statusAPIKey      = "API key (environment)"
	statusAuthToken   = "auth token (environment)"
	statusOtherLogin  = "another source"
)

// loginKind is where an agent's login came from, as the Agent holds it: not the
// word core.Credential resolves (a string would be copied into every retained room
// line, which carries two Agents), the kinds the surfaces tell apart.
type loginKind uint8

const (
	loginUnsaid loginKind = iota
	loginClaudeAI
	loginKey
	loginToken
	loginOther // a source claude names that Wake has no words for, a key helper's
)

func loginKindOf(word string) loginKind {
	switch word {
	case "":
		return loginUnsaid
	case core.CredentialNone:
		return loginClaudeAI
	case core.EnvAPIKey:
		return loginKey
	case core.EnvAuthToken:
		return loginToken
	}
	return loginOther
}

// envVar is the environment variable behind the login, or "" when it is none.
func (k loginKind) envVar() string {
	switch k {
	case loginKey:
		return core.EnvAPIKey
	case loginToken:
		return core.EnvAuthToken
	}
	return ""
}

// withCredential takes the report's resolved login. A report that has not heard
// yet says nothing, and does not blank what an init named.
func (a Agent) withCredential(word string) Agent {
	if word != "" {
		a.login = loginKindOf(word)
	}
	return a
}

// withEnvKey takes an init's key source when it names an environment credential,
// ahead of the report, so the turn that failed on it already knows. Any other
// word waits for the report: an init's "none" says nothing of an auth token.
func (a Agent) withEnvKey(keySource string) Agent {
	if core.IsEnvCredential(keySource) {
		a.login = loginKindOf(keySource)
	}
	return a
}

// envCredentialText is the row for an agent whose environment credential the API
// rejected. The fleet is read as it is named now, so a /wake-name after the
// failure is followed by the pin that stands until a turn goes through.
func (a App) envCredentialText(who string, kind loginKind) string {
	return fmt.Sprintf(envCredentialFormat, who, kind.envVar(), rpc.FleetCommand(a.daemon.fleet))
}

// notedEnvReport says, once in this window, that the fleet runs on an
// environment credential, off the first report whose rows name one. A timed
// notice, never pinned: it is news. Once said it costs one test of a bool, and
// before that a scan of the report's own rows - never a copy of the fleet.
func (a App) notedEnvReport(st *rpc.Status) App {
	if a.envNoticed {
		return a
	}
	for _, s := range st.Sessions {
		if core.IsEnvCredential(s.Credential) {
			return a.saidEnvCredential(s.Credential)
		}
	}
	return a
}

// notedEnvInit is notedEnvReport off an init: the one agent it came from.
func (a App) notedEnvInit(id string) App {
	if a.envNoticed {
		return a
	}
	if agent, ok := a.fleet.Agent(id); ok && agent.login.envVar() != "" {
		return a.saidEnvCredential(agent.login.envVar())
	}
	return a
}

func (a App) saidEnvCredential(env string) App {
	notice.Report(envCredentialNotice, env)
	a.envNoticed = true
	return a
}

// statusLogin is the Login row's words: where the agent's login came from, and
// nothing until it has said. A claude.ai login is "not signed in" when this
// window has found claude signed in to nothing at all.
func (a App) statusLogin(agent Agent) string {
	switch agent.login {
	case loginClaudeAI:
		if a.signIn.out {
			return statusNotSignedIn
		}
		return statusClaudeAI
	case loginKey:
		return statusAPIKey
	case loginToken:
		return statusAuthToken
	case loginOther:
		return statusOtherLogin
	}
	return ""
}
