package main

// A verb that opens the room first asks the daemon to bring back what the last
// ⌃Q or signal parked (owner's 2026-12-09 ruling), so the room is seeded over the
// fleet as it was left. internal/daemon/reopen.go is the other half.

import (
	"fmt"
	"net"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// sendReopen is written on the verb's own connection, after connect has sent the
// cap and before the verb asks anything itself: the daemon takes a connection's
// frames in order, so the report that seeds the room, or the spawn, is answered
// over a fleet already back. It asks for no reply; a wake the cap or a refusal
// left parked comes back as an error frame the room draws.
func sendReopen(conn net.Conn) error {
	if err := rpc.WriteFrameTo(conn, rpc.Frame{Kind: rpc.FrameReopen}); err != nil {
		return fmt.Errorf("reopening the fleet: %w", err)
	}
	return nil
}
