package main

// How this terminal is pinged (internal/ui/ping.go): an OSC 9 notification where
// the terminal is known to show one, a bell everywhere else. Read once from the
// environment, as the friend's picture is; no terminal is asked anything.

import (
	"strings"

	"github.com/DilanDoshi/wake/internal/termsetup"
	"github.com/DilanDoshi/wake/internal/ui"
)

// pingFor is the signal for the terminal env names. The terminals that show an
// OSC 9 are iTerm2, Ghostty (and cmux, which draws through it), WezTerm and Kitty.
// A multiplexer other than cmux keeps OSC 9 to itself, and an editor's terminal or
// zellij shows none, whatever terminal they were started from: their bell reaches
// the window around them, so they get one.
func pingFor(env map[string]string) ui.Ping {
	if mux, inMux := termsetup.DetectMultiplexer(env); inMux && mux != termsetup.Cmux {
		return ui.Ping{}
	}
	for _, k := range embeddedTerminals {
		if env[k] != "" {
			return ui.Ping{}
		}
	}
	switch strings.ToLower(env["TERM_PROGRAM"]) {
	case "ghostty", "iterm.app", "wezterm":
		return ui.Ping{Notify: true}
	}
	return ui.Ping{Notify: env["TERM"] == "xterm-kitty" || env["TERM"] == "xterm-ghostty"}
}
