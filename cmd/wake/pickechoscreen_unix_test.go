//go:build unix

package main

// A /model or /effort pick in main chat and in a team's chat on a real screen: the
// real binary, a real daemon and the scripted agents. The line it leaves names who
// it went to, as the typed form's does, and one pick is one line and one send.
// internal/ui holds each rule in process; this is what a person sees.

import (
	"strings"
	"testing"
)

// A pick of the bare command in main chat reads `@who /model <id>`, once, and the
// agent hears it once. The typed form beside it reads the same way.
func TestAPickInMainChatNamesWhoItWentTo(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 140, 40)
	s.await("ready")
	name := s.agentName()
	s.send("\x17") // ⌃W: close the conversation, main chat holds the keys
	s.await("main chat")

	s.send("@" + name + " /model\r")
	s.await("choose model")
	s.send("\r") // the first row
	picked := "@" + name + " /model claude-opus-5-6"
	s.awaitCount(picked, 1)
	s.awaitCount("agent heard: /model claude-opus-5-6", 1)
	s.settle()
	if got := strings.Count(s.text(), picked); got != 1 {
		t.Errorf("the pick is drawn %d times, want once.\n%s", got, s.dump())
	}
	if got := strings.Count(s.text(), "agent heard: /model claude-opus-5-6"); got != 1 {
		t.Errorf("the agent heard the pick %d times, want once.\n%s", got, s.dump())
	}
	t.Logf("SCREENSHOT pick:\n%s", s.dump())

	s.send("@" + name + " /effort\r")
	s.await("choose effort")
	s.send("\r")
	s.awaitCount("@"+name+" /effort low", 1)
	s.awaitCount("agent heard: /effort low", 1)

	s.send("@" + name + " /model opus\r") // the typed form, for comparison
	s.awaitCount("@"+name+" /model opus", 1)
	if strings.Contains(s.text(), "\n  /model claude") || strings.Contains(s.text(), "\n  /effort low") {
		t.Errorf("a pick is drawn with nobody named.\n%s", s.dump())
	}
}

// In a team's chat the pick names who it went to, in the chat and in main chat beside it.
func TestAPickInATeamChatNamesWhoItWentTo(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)

	s.send("@w1 /model\r")
	s.await("choose model")
	s.send("\r")
	picked := "@w1 /model claude-opus-5-6"
	s.awaitCount(picked, 2) // the chat's line and main chat's
	s.awaitCount("agent heard: /model claude-opus-5-6", 2)
	frame := s.settle()
	for name, got := range map[string]string{
		"the team chat": region(frame, chatLeft, cols-sidebarCols, 0, rows-2),
		"main chat":     region(frame, 0, chatLeft, 0, rows-2),
	} {
		if n := strings.Count(got, picked); n != 1 {
			t.Errorf("%s draws the pick %d times, want once.\n%s", name, n, s.dump())
		}
	}
	t.Logf("SCREENSHOT team chat:\n%s", s.dump())
}
