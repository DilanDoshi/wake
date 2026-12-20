//go:build unix

package main

import (
	"slices"
	"testing"
)

// The environment a screen test gives wake carries no display, so the Linux
// clipboard tool is never picked and a copy cannot overwrite the host's.
func TestTheScreenHarnessGivesWakeNoDisplay(t *testing.T) {
	got := withoutTerminalDetectionEnv([]string{"DISPLAY=:0", "PATH=/bin", "WAYLAND_DISPLAY=wayland-0", "TMUX=/t,1,0"})
	if want := []string{"PATH=/bin"}; !slices.Equal(got, want) {
		t.Errorf("withoutTerminalDetectionEnv = %v, want %v", got, want)
	}
}
