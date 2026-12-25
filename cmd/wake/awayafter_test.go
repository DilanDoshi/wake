package main

import (
	"testing"
	"time"
)

func TestAwayAfterIsTheDurationTheEnvironmentNames(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"4s":   4 * time.Second,
		"90m":  90 * time.Minute,
		"":     0,
		"soon": 0,
		"0s":   0,
		"-3m":  0,
		"3":    0, // no unit: not a duration
	} {
		if got := awayAfterFor(map[string]string{awayAfterEnv: in}); got != want {
			t.Errorf("WAKE_AWAY_AFTER=%q = %v, want %v", in, got, want)
		}
	}
}

func TestAwayAfterWithNothingSetKeepsTheDefault(t *testing.T) {
	if got := awayAfterFor(nil); got != 0 {
		t.Fatalf("unset = %v, want 0 (the default)", got)
	}
}
