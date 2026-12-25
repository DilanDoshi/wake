package main

// How long with no key or click makes the reader away, from this side: the one
// knob the "you left off here" rule and the away picker have (internal/ui/presence.go).
// The default is three minutes; a take or a test that cannot wait that long says
// WAKE_AWAY_AFTER, a Go duration such as 4s.

import (
	"time"
)

// awayAfterEnv shortens the wait for a take or a test.
const awayAfterEnv = "WAKE_AWAY_AFTER"

// awayAfterFor is the wait the environment names, or 0 - which keeps the default -
// for none, one that does not read, or one that is not above zero. A bad value says
// nothing: stderr is the screen under a TUI, and the default is the safe answer.
func awayAfterFor(env map[string]string) time.Duration {
	d, err := time.ParseDuration(env[awayAfterEnv])
	if err != nil || d <= 0 {
		return 0
	}
	return d
}
