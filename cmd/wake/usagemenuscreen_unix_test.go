//go:build unix

package main

import (
	"strings"
	"testing"
)

// On a real screen at 100 columns (sidebar shown) and 80 (hidden): /usage draws
// the plan's windows, the agents' table and the models, fills from claude's
// /usage, sorts on s, and closes on any other key without typing it.
func TestSlashUsageDrawsTheFleetsUsageOnAScreen(t *testing.T) {
	for _, cols := range []int{100, 80} {
		t.Run(map[bool]string{true: "with the sidebar", false: "without it"}[cols >= 100], func(t *testing.T) {
			withScriptedAgent(t, scriptUsageMenu)
			t.Setenv("WAKE_SOCKET", tempSocket(t))
			s := startWakeInAConversation(t, cols, 40)
			s.await("ready")
			s.send("ship it\r")
			s.await(heardPrefix + "ship it")
			s.send(usageVerbTyped + "\r")
			s.await("from claude's /usage")
			for _, want := range []string{"Usage", "Session", "Week", "Week·Fable", "32%", "Sonnet 5.5", "1.5M",
				"by model", "fleet · ", "ctx left"} {
				if !strings.Contains(s.text(), want) {
					t.Errorf("%d columns: the menu does not show %q:\n%s", cols, want, s.dump())
				}
			}
			for y, line := range s.lines() {
				if strings.Contains(line, "Week") && strings.Contains(line, "32%") && !strings.Contains(line, "│") {
					t.Errorf("%d columns: row %d lost the box's walls: %q", cols, y, line)
				}
			}
			s.send("s")
			s.await("ctx left▾")
			s.send("x")
			s.awaitGone("any other key closes")
			if strings.Contains(s.text(), "> x") {
				t.Errorf("%d columns: the closing key was typed:\n%s", cols, s.dump())
			}
		})
	}
}

// usageVerbTyped is /usage as an operator types it.
const usageVerbTyped = "/usage"
