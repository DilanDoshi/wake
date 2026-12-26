package main

// The agent behind the catch-up screen test: told anything, it waits a moment - long
// enough for the window to have lost focus - and then says catchUpCount short lines,
// each one message in main chat, enough to push the first of them off the top.

import (
	"fmt"
	"time"
)

// scriptCatchUp is fakeAgentEcho that answers a turn with a paced burst after a pause.
const scriptCatchUp = "catchup"

const (
	catchUpCount = 24
	catchUpDelay = 500 * time.Millisecond
	// catchUpEvery paces them: unpaced, a burst outruns the daemon's queue and frames drop.
	catchUpEvery = 15 * time.Millisecond
)

func catchUpText(n int) string { return fmt.Sprintf("catch-up %02d", n) }

func fakeAgentCatchUp(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	for line := range agentStdin() {
		if _, ok := userTextOf(line); !ok {
			continue
		}
		time.Sleep(catchUpDelay)
		for n := 1; n <= catchUpCount; n++ {
			sayText(sid, catchUpText(n))
			time.Sleep(catchUpEvery)
		}
		sayResult(sid)
	}
	return 0
}
