package main

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/ui"
)

// A terminal known to show a notification gets one, and every other gets a bell.
// A variable that leaks into a multiplexer or an editor's terminal does not count.
func TestPingIsANotificationOnlyWhereTheTerminalShowsOne(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"Ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, true},
		{"cmux", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "xterm-256color", "CMUX_PANEL_ID": "x"}, true},
		{"Ghostty over ssh", map[string]string{"TERM": "xterm-ghostty"}, true},
		{"iTerm2", map[string]string{"TERM_PROGRAM": "iTerm.app"}, true},
		{"WezTerm", map[string]string{"TERM_PROGRAM": "WezTerm"}, true},
		{"Kitty", map[string]string{"TERM": "xterm-kitty"}, true},
		{"a Kitty variable that leaked", map[string]string{"KITTY_WINDOW_ID": "1", "TERM": "xterm-256color"}, false},
		{"Terminal.app", map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, false},
		{"VS Code", map[string]string{"TERM_PROGRAM": "vscode"}, false},
		{"Alacritty", map[string]string{"ALACRITTY_WINDOW_ID": "1", "TERM": "alacritty"}, false},
		{"tmux inside Ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "TMUX": "/tmp/tmux-1/default,1,0"}, false},
		{"screen inside iTerm2", map[string]string{"TERM_PROGRAM": "iTerm.app", "STY": "1.pts"}, false},
		{"zellij inside Kitty", map[string]string{"TERM": "xterm-kitty", "ZELLIJ": "0"}, false},
		{"an editor's terminal inside Ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "NVIM": "/tmp/nvim"}, false},
		{"Alacritty started from a Ghostty shell", map[string]string{"TERM_PROGRAM": "ghostty", "ALACRITTY_WINDOW_ID": "1"}, false},
		{"a GNOME terminal started from an iTerm2 shell", map[string]string{"TERM_PROGRAM": "iTerm.app", "VTE_VERSION": "7600"}, false},
		{"a JetBrains terminal started from a Ghostty shell", map[string]string{"TERM_PROGRAM": "ghostty", "TERMINAL_EMULATOR": "JetBrains-JediTerm"}, false},
		{"nothing known", map[string]string{}, false},
	} {
		if got := pingFor(tc.env); got != (ui.Ping{Notify: tc.want}) {
			t.Errorf("%s: Notify = %v, want %v", tc.name, got.Notify, tc.want)
		}
	}
}
