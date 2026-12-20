package daemon

// How often the daemon pushes a status report (the large-fleet audit left "the
// report rate a busy fleet really pushes" unmeasured). A report goes out
// when an agent's state moves, so this drives N scripted agents through whole turns
// and counts the pushes one attached client receives per turn. Scripted agents
// (the "slow" fake, no claude): the daemon's own state machine is what is counted,
// so the figure is pushes per turn, and a floor: a real turn adds asks, usage moves,
// probes and renames. The rate a real fleet pays is that times its turns a second,
// which only a real fleet's turn lengths can say.
//
// Run: WAKE_AUDIT=1 go test ./internal/daemon -run TestAuditStatusPushRate -v -count=1
//      (WAKE_AUDIT_AGENTS, default 36)

import (
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestAuditStatusPushRate(t *testing.T) {
	if os.Getenv("WAKE_AUDIT") == "" {
		t.Skip("a measurement, not a check: set WAKE_AUDIT=1")
	}
	agents := 36
	if v, err := strconv.Atoi(os.Getenv("WAKE_AUDIT_AGENTS")); err == nil && v > 0 {
		agents = v
	}
	const rounds = 5
	t.Setenv(fakeDelayEnv, "150ms")
	fakeClaudeOnPath(t, "slow")
	d := startDaemon(t)
	c := attach(t, d.socket)

	ids := make([]string, agents)
	for i := range ids {
		ids[i] = testSessionID(fmt.Sprintf("%04x", i))
		c.spawn(ids[i], fmt.Sprintf("audit-%02d", i))
	}
	for _, id := range ids {
		c.awaitEvent(id, "ready")
	}
	c.status() // everything the spawns pushed is behind this
	before := len(c.seen)

	start := time.Now()
	for round := range rounds {
		for _, id := range ids {
			c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: id, Text: fmt.Sprintf("round-%d", round)})
			time.Sleep(2 * time.Millisecond) // a burst of results drops frames by design
		}
		for _, id := range ids {
			c.awaitEvent(id, fmt.Sprintf("round-%d", round))
		}
	}
	time.Sleep(time.Second)
	c.status()
	span := time.Since(start)

	pushes, dropped := 0, 0
	for _, f := range c.seen[before:] {
		switch {
		case f.Kind == rpc.FrameStatusPush:
			pushes++
		case f.Kind == rpc.FrameError && f.Dropped > 0:
			dropped += f.Dropped
		}
	}
	turns := agents * rounds
	t.Logf("%d agents x %d turns: %d status pushes in %v = %.2f pushes a turn (%d frames dropped, which would undercount)",
		agents, rounds, pushes, span.Round(time.Millisecond), float64(pushes)/float64(turns), dropped)
	for _, turn := range []time.Duration{20 * time.Second, 60 * time.Second} {
		t.Logf("  %d agents all working in %v turns: at least %.2f reports a second", agents, turn,
			float64(pushes)/float64(turns)*float64(agents)/turn.Seconds())
	}
}
