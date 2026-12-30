// The command lines of a cloud session, and nothing else.
//
// A cloud session is Claude's own: it runs on Anthropic's machines, not Wake's
// (spec §2 is amended for this, see docs/notes/decisions.md). Wake runs the
// operator's own `claude` against it in four ways, each a bounded command that
// ends by itself: start one (a terminal is required, so under a pty), send it a
// message, copy its conversation down, and list the account's cloud sessions
// through one long-lived helper. None of them touches the login: that is the
// claude's, as for every other agent.
//
// The flags are spelled here, as argv.go spells the identity flags.

package core

import (
	"context"
	"os"
	"os/exec"
)

const (
	cloudFlag = "--cloud"

	// TeleportFlag is claude's copy-down of a cloud session into a local
	// conversation, which resumed is how a cloud agent comes home.
	TeleportFlag = "--teleport"

	// CloudHelperName is what the state helper is registered as while it runs, so
	// a listing of the machine's sessions can leave it out (UsageOneShotName's rule).
	CloudHelperName = "wake-cloud"
)

// CloudStartConfig is what a new cloud session is started with.
type CloudStartConfig struct {
	// Message is the session's first message: the instructions and then the task.
	Message string
	// Name is the title the session is given, which is how the helper's listing
	// finds it again: that listing carries titles and no ids.
	Name string
	// Environment is the cloud environment's id, or "" for the account's default.
	Environment string
}

// cloudStartArgv starts a session in auto mode: the one mode in which a cloud
// agent's own tools, and a helper's, ask nothing (a cloud session cannot be
// answered from the Mac).
func cloudStartArgv(c CloudStartConfig) []string {
	args := []string{cloudFlag, c.Message, "--name", c.Name, "--permission-mode", PermissionModeAuto}
	if c.Environment != "" {
		args = append(args, "--environment", c.Environment)
	}
	return args
}

// cloudSendArgv hands one message to a cloud session, answered as JSON once it
// is taken. The message follows `--`, so words that open with a dash are words.
func cloudSendArgv(id, text string) []string {
	return []string{"--print", cloudFlag, id, "--output-format", "json", "--", text}
}

// teleportArgv copies a cloud session's conversation down as a local one, for as
// long as the local command that follows it takes to answer.
func teleportArgv(id string) []string {
	return []string{
		"--print", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		TeleportFlag, id,
	}
}

// CloudStartCommand is `claude --cloud <message>` in dir, in the environment an
// agent runs in. It refuses to run without a terminal, so the caller starts it
// under one.
func CloudStartCommand(ctx context.Context, dir string, c CloudStartConfig) *exec.Cmd {
	return oneShot(ctx, dir, cloudStartArgv(c), cloudEnv())
}

// CloudSendCommand is the message to one cloud session.
func CloudSendCommand(ctx context.Context, dir, id, text string) *exec.Cmd {
	return oneShot(ctx, dir, cloudSendArgv(id, text), cloudEnv())
}

// TeleportCommand is the copy-down of one cloud session, run in dir (a clean
// checkout of its repository: claude refuses another). The caller feeds the
// local command on stdin and reads stdout.
func TeleportCommand(ctx context.Context, dir, id string) *exec.Cmd {
	return oneShot(ctx, dir, teleportArgv(id), cloudEnv())
}

// CloudHelperCommand is the state helper's process, run in dir.
func CloudHelperCommand(ctx context.Context, dir string) *exec.Cmd {
	return oneShot(ctx, dir, cloudHelperArgv(), cloudEnv())
}

// cloudEnv is an agent's environment without the credentials from the
// environment: a cloud session is the claude.ai login's, and an API key beside
// it would have claude answer for that instead.
func cloudEnv() []string { return agentEnv(os.Environ(), true) }
