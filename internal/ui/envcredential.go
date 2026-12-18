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
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// envCredentialTail is what follows who on a rejected environment credential:
	// which variable (first, so a cut row still names it) and the way out. The
	// words after the dash are the fix, so a row cut at 80 columns keeps the cause
	// and the first step even behind a manager's long name; the notice that says
	// what "environment" means is envCredentialNotice.
	envCredentialTail = "%s (environment) is rejected - ⌃Q⌃Q, unset it, then %s"

	// envCredentialNotice is said once a window, when the first agent runs on one.
	envCredentialNotice = "Agents in this fleet use %s from the shell that started it, not your claude.ai login. " +
		"wake " + rpc.NoAPIKeyFlag + " uses the login instead."

	loginClaudeAI   = "claude.ai login"
	loginNotSignIn  = "not signed in"
	loginAPIKey     = "API key (environment)"
	loginAuthToken  = "auth token (environment)"
	statusLoginName = "Login"
)

// envCredentialPin is the pin for an agent whose environment credential the API
// rejected: its row is built from who, so a rename is drawn, and it stands until
// a turn goes through - a park or a wake changes nothing about the environment.
func (a App) envCredentialPin(msg, cred string) stuckPin {
	tail := fmt.Sprintf(envCredentialTail, cred, rpc.FleetCommand(a.daemon.fleet))
	// Read again with who and msg: the tail is filled in, and msg is not drawn.
	return stuckPin{msg: msg, format: "%[1]s: " + strings.ReplaceAll(tail, "%", "%%"), standing: true}
}

// notedEnvCredential says, once in this window, that the fleet runs on an
// environment credential: the first agent whose init or handshake named one.
// Run where an init folds and where a report does, so it costs a walk of the
// agents only until it has spoken. A timed notice, never pinned: it is news.
func (a App) notedEnvCredential() App {
	if a.envNoticed {
		return a
	}
	for _, agent := range a.fleet.Agents() {
		if core.IsEnvCredential(agent.Credential) {
			notice.Report(envCredentialNotice, agent.Credential)
			a.envNoticed = true
			return a
		}
	}
	return a
}

// statusLogin is the Login row's words: where the agent's login came from, and
// nothing until it has said. "none" is a claude.ai login unless this window has
// found claude not signed in at all, which it is not.
func (a App) statusLogin(agent Agent) string {
	switch cred := agent.Credential; cred {
	case "":
		return ""
	case core.CredentialNone:
		if a.signIn.out {
			return loginNotSignIn
		}
		return loginClaudeAI
	case core.EnvAPIKey:
		return loginAPIKey
	case core.EnvAuthToken:
		return loginAuthToken
	default:
		return cred
	}
}
