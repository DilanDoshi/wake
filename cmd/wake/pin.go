package main

// `wake pin "<text>"`: an agent puts one short line above the operator's message
// box, and `wake pin --clear` takes its own down.
//
// It is a verb an agent runs through its own Bash tool, which is why it reads who
// it is from the environment its daemon gave it (core.AgentSessionEnv) and dials
// the socket that environment names. The id is a claim, as every frame's is - the
// socket has no caller auth - and the daemon refuses the manager, a parked or
// ended session and a note with no words (internal/daemon/pins.go).
//
// **It starts no daemon.** Like `wake mcp` it is run by a session rather than by
// somebody who asked for a fleet, so a daemon it forked would hold no agents and
// every pin after it would go to a fleet that is not this one.

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// pinClearFlag takes the calling agent's own pins down.
const pinClearFlag = "--clear"

// pinNote runs `wake pin`: args are what followed the verb.
func pinNote(socket string, args []string, out io.Writer) error {
	id := os.Getenv(core.AgentSessionEnv)
	if id == "" {
		return fmt.Errorf("`wake pin` is for an agent in a Wake fleet, and %s is not set here", core.AgentSessionEnv)
	}
	fleet := socketFleet{socket: socket, noDaemon: fmt.Sprintf("no daemon is listening on %s, so nothing was pinned", socket)}
	if slices.Contains(args, pinClearFlag) {
		if len(args) != 1 {
			return fmt.Errorf("%s takes no text: it takes your pins down", pinClearFlag)
		}
		if err := fleet.act(rpc.Frame{Kind: rpc.FrameUnpin, SessionID: id}); err != nil {
			return err
		}
		return say(out, "cleared your pins")
	}
	text, cut, err := rpc.NormalizePin(strings.Join(args, " "))
	if err != nil {
		return err
	}
	if err := fleet.act(rpc.Frame{Kind: rpc.FramePin, SessionID: id, Text: text}); err != nil {
		return err
	}
	if cut {
		return say(out, "pinned (cut to %d characters)", rpc.MaxPinRunes)
	}
	return say(out, "pinned")
}
