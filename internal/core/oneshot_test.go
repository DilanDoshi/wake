package core

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The one-shot that lists the machine's sessions is the recorded command line
// (2026-09-27-at-menu-findings.md §1a): bare, persisting nothing, stream-json
// both ways, and naming no session of its own.
func TestTheListAgentsOneShotIsTheRecordedArgv(t *testing.T) {
	want := []string{"--print", "--bare", "--no-session-persistence",
		"--input-format", "stream-json", "--output-format", "stream-json", "--verbose"}
	cmd := ListAgentsCommand(context.Background(), t.TempDir())
	if cmd.Args[0] != claudeBinary || !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Errorf("the one-shot runs %q, want %s %q", cmd.Args, claudeBinary, want)
	}
}

// It runs as an agent does - the nested-session variables scrubbed, in the
// directory it is given - and is ended whole: a group of its own that its
// context's cancel kills, with the wait after the kill bounded.
func TestTheListAgentsOneShotRunsAsAnAgentDoes(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	dir := t.TempDir()
	cmd := ListAgentsCommand(context.Background(), dir)
	if cmd.Dir != dir {
		t.Errorf("Dir = %q, want %q", cmd.Dir, dir)
	}
	if cmd.Env == nil || strings.Contains(strings.Join(cmd.Env, "\x00"), "CLAUDECODE=") {
		t.Error("the one-shot inherits the nested-session variables, so it would announce its parent's identity")
	}
	if cmd.Cancel == nil || cmd.WaitDelay != waitDelay {
		t.Errorf("Cancel set %v, WaitDelay %v: a hung one-shot must be killed whole and waited on for no longer than %v",
			cmd.Cancel != nil, cmd.WaitDelay, waitDelay)
	}
}

// It carries no credential and no third-party provider switch: /list-agents
// needs neither (the bare recordings show apiKeySource none), and without them
// a bare claude cannot spend. Everything else an agent inherits it inherits too.
func TestTheListAgentsOneShotCarriesNoCredential(t *testing.T) {
	gone := []string{
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN",
		"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
		// Switches the list does not name: the whole family goes by its prefix.
		"CLAUDE_CODE_USE_ANTHROPIC_AWS", "CLAUDE_CODE_USE_MANTLE",
	}
	for _, name := range gone {
		t.Setenv(name, "1")
	}
	t.Setenv("WAKE_ONESHOT_KEPT", "1")
	env := ListAgentsCommand(context.Background(), t.TempDir()).Env
	for _, name := range gone {
		if slices.Contains(env, name+"=1") {
			t.Errorf("the one-shot carries %s, so a model turn it ran could be billed", name)
		}
	}
	if !slices.Contains(env, "WAKE_ONESHOT_KEPT=1") {
		t.Error("the one-shot lost an ordinary variable an agent keeps")
	}
}

// /usage is answered by a signed-in claude with no model turn: safe mode keeps
// the operator's hooks, plugins and MCP servers out, nothing is persisted, and
// no peer message reaches it (docs/superpowers/specs/2026-12-19-wake-usage-menu-design.md).
func TestTheUsageOneShotIsTheRecordedArgv(t *testing.T) {
	want := []string{"--print", "--safe-mode", "--tools", "", "--no-session-persistence",
		"--name", UsageOneShotName, "--settings", `{"crossSessionInbound":"refuse"}`,
		"--input-format", "stream-json", "--output-format", "stream-json", "--verbose"}
	cmd := UsageCommand(context.Background(), t.TempDir())
	if cmd.Args[0] != claudeBinary || !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Errorf("the one-shot runs %q, want %s %q", cmd.Args, claudeBinary, want)
	}
}

// Unlike /list-agents it needs the login, which --bare never reads, so it keeps
// an agent's credentials - and, like an agent, none of the nested-session ones.
func TestTheUsageOneShotKeepsTheLoginAndRunsAsAnAgentDoes(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "1")
	t.Setenv("CLAUDECODE", "1")
	dir := t.TempDir()
	cmd := UsageCommand(context.Background(), dir)
	if cmd.Dir != dir {
		t.Errorf("Dir = %q, want %q", cmd.Dir, dir)
	}
	if !slices.Contains(cmd.Env, "ANTHROPIC_API_KEY=1") {
		t.Error("the one-shot dropped the credential an agent carries: it would read another account, or none")
	}
	if strings.Contains(strings.Join(cmd.Env, "\x00"), "CLAUDECODE=") {
		t.Error("the one-shot inherits the nested-session variables")
	}
	if cmd.Cancel == nil || cmd.WaitDelay != waitDelay {
		t.Errorf("Cancel set %v, WaitDelay %v: a hung one-shot must be killed whole", cmd.Cancel != nil, cmd.WaitDelay)
	}
}
