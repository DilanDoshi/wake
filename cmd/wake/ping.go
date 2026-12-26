package main

// How this terminal is pinged (internal/ui/ping.go): an OSC 9 notification where the
// terminal is known to show one, a bell everywhere else. Read once from the
// environment, as the friend's picture is; no terminal is asked anything.

import (
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/ui"
)

// otherTerminalVars are set by terminals that are none of the ones below, so a
// TERM_PROGRAM that leaked past one of them names the wrong terminal.
var otherTerminalVars = []string{"VTE_VERSION", "KONSOLE_VERSION", "TERMINAL_EMULATOR"}

// pingFor is the signal for the terminal env names. iTerm2, Ghostty (and cmux, which
// draws through it), WezTerm and Kitty show an OSC 9; a terminal inside another one
// (underAnotherTerminal), or one that is not any of these, gets a bell.
func pingFor(env map[string]string) ui.Ping {
	if underAnotherTerminal(env) || hasOtherTerminal(env) {
		return ui.Ping{}
	}
	switch strings.ToLower(env["TERM_PROGRAM"]) {
	case "ghostty", "iterm.app", "wezterm":
		return ui.Ping{Notify: true}
	}
	return ui.Ping{Notify: env["TERM"] == "xterm-kitty" || env["TERM"] == "xterm-ghostty"}
}

func hasOtherTerminal(env map[string]string) bool {
	for k, v := range env {
		if v != "" && (strings.HasPrefix(k, "ALACRITTY_") || slices.Contains(otherTerminalVars, k)) {
			return true
		}
	}
	return false
}
