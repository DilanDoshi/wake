package main

// `--no-api-key`, or WAKE_NO_API_KEY=1: the fleet's agents run without
// ANTHROPIC_API_KEY and ANTHROPIC_AUTH_TOKEN, so they use the claude.ai login.
// Claude takes either variable ahead of the login, and an agent inherits both
// from the shell that started the fleet, so a key that shell holds and the API
// rejects fails every agent with nothing to say whose it is. One switch with two
// inputs, set where --max-agents is, sent to the running daemon the same way and
// lasting until it stops. It strips nothing already running: the next spawn,
// fork, import, wake or resume is the first to lose the variables.
// decisions.md, 2026-12-18.

import (
	"fmt"
	"net"
	"slices"
	"strconv"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// noAPIKeyFlagName is the flag and noAPIKeyEnv the standing form of it, for a
	// shell's startup file; WAKE_NO_UPDATE_CHECK and WAKE_FRIEND_ART are its
	// precedents.
	noAPIKeyFlagName = rpc.NoAPIKeyFlag
	noAPIKeyEnv      = "WAKE_NO_API_KEY"

	// noAPIKeySet is what the room says once the switch is sent.
	noAPIKeySet = "agents this fleet starts from now on ignore ANTHROPIC_API_KEY and ANTHROPIC_AUTH_TOKEN and use your claude.ai login"
)

// noAPIKeyVerbs are the verbs that start an agent, so the ones the switch can
// apply to: bare `wake` as well. A daemon a `fork` or `import` starts has no other
// way to be told, and the variable is a standing preference that must not be
// ignored there. --max-agents goes with fewer (maxAgentsGoesWith).
var noAPIKeyVerbs = []string{cmdNew, cmdAttach, cmdManager, cmdFork, cmdImport}

// noAPIKeyApplies is whether the arguments - past any spawn flags, so `wake
// --effort max new` is `new` - are bare `wake` or one of noAPIKeyVerbs.
func noAPIKeyApplies(args []string) bool {
	if rest, _, err := spawnFlags(args); err == nil {
		args = rest
	}
	return len(args) == 0 || slices.Contains(noAPIKeyVerbs, args[0])
}

// fleetNoAPIKey is this invocation's switch. Set by run before any verb connects
// and spent by the first connect, as fleetMaxAgents is.
var fleetNoAPIKey bool

// noAPIKeyFlag takes `--no-api-key` off the arguments, fleetFlag's way: legal
// anywhere, once.
func noAPIKeyFlag(args []string) (rest []string, given bool, err error) {
	rest = make([]string, 0, len(args))
	for _, arg := range args {
		if arg != noAPIKeyFlagName {
			rest = append(rest, arg)
			continue
		}
		if given {
			return nil, false, fmt.Errorf("%s was given twice", noAPIKeyFlagName)
		}
		given = true
	}
	return rest, given, nil
}

// noAPIKeyOn is the switch: the flag was given, or the variable is on. A value
// the variable cannot be read as is refused rather than read as off, since
// whoever set it believes the fleet no longer runs on the key.
func noAPIKeyOn(given bool, env string) (bool, error) {
	if env == "" {
		return given, nil
	}
	on, err := strconv.ParseBool(env)
	if err != nil {
		return false, fmt.Errorf("%s is %q, which is neither 1 nor 0", noAPIKeyEnv, env)
	}
	return given || on, nil
}

// sendNoAPIKey gives this connection's daemon the switch, when it is on. On the
// verb's own connection, as the cap is: a daemon with no agents exits when its
// last client leaves, so one sent apart could be lost to a fresh daemon.
func sendNoAPIKey(conn net.Conn) error {
	if !fleetNoAPIKey {
		return nil
	}
	if err := rpc.WriteFrameTo(conn, rpc.Frame{Kind: rpc.FrameNoAPIKey}); err != nil {
		return fmt.Errorf("setting %s: %w", noAPIKeyFlagName, err)
	}
	fleetNoAPIKey = false
	notice.Report(noAPIKeySet)
	return nil
}
