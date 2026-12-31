//go:build unix

// Bypass permissions on a real screen: an agent opted in with --bypass-permissions
// walks ⇧⇥ to the plan confirm and then the bypass confirm, cancels each, confirms
// each, and wears the status bar's warning and the roster's marker until it leaves
// bypass; a park and a wake keep the opt-in and drop the mode. An agent that did
// not opt in is never offered a confirm. internal/ui holds the rules in process;
// this is the journey.

package main

import (
	"strings"
	"testing"
)

const (
	shiftTab      = "\x1b[Z"
	planAsk       = "was started allowing bypass, so plan mode"
	bypassAsk     = "Bypass all permission checks for"
	bypassMarker  = "‼"
	enterKey      = "\r"
	arrowDownKey  = "\x1b[B"
	escapeKeyByte = "\x1b"
)

// cycleTo presses ⇧⇥ once and waits for one more bar to say want. Counted, not looked for:
// main chat's bar reads auto throughout, so a wait for auto returns before the receipt and
// the next press can reach the socket ahead of this one's write.
func (s *screen) cycleTo(want string) {
	s.t.Helper()
	bar := "permissions: " + want
	n := strings.Count(strings.Join(s.settle(), "\n"), bar) + 1
	s.send(shiftTab)
	s.awaitCount(bar, n)
}

func TestAnOptedInAgentReachesPlanAndBypassOnlyThroughTheConfirms(t *testing.T) {
	withScriptedAgent(t, scriptBypass)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWake(t, 260, 44, cmdNew, "--bypass-permissions")
	s.await("bypass allowed: true")
	s.await("permissions: auto") // started in auto, not in bypass

	s.cycleTo("default")
	s.cycleTo("acceptEdits")

	// plan, for an agent started allowing bypass, asks nothing before most edits or
	// commands, so ⇧⇥ into it opens a confirm too, and the bar stays on acceptEdits.
	s.send(shiftTab)
	s.await(planAsk)
	if strings.Contains(s.text(), "permissions: plan") {
		t.Fatalf("the bar says plan before anybody confirmed\n%s", s.dump())
	}
	t.Logf("SCREENSHOT the plan confirm, cursor on never mind:\n%s", s.dump())
	s.send(escapeKeyByte)
	s.awaitGone(planAsk)
	s.await("permissions: acceptEdits")
	s.send(shiftTab)
	s.await(planAsk)
	s.send(arrowDownKey)
	s.send(enterKey)
	s.await("permissions: plan (won't ask)")
	s.awaitGone(planAsk)

	// ⇧⇥ from plan opens the confirm and writes nothing: the bar stays on plan.
	s.send(shiftTab)
	s.await(bypassAsk)
	s.await("Never mind")
	s.await("Bypass permissions")
	if strings.Contains(s.text(), "permissions: bypass") {
		t.Fatalf("the bar says bypass before anybody confirmed\n%s", s.dump())
	}
	t.Logf("SCREENSHOT the confirm, cursor on never mind:\n%s", s.dump())

	// ↵ on never mind, and esc: both leave plan where it was.
	s.send(enterKey)
	s.awaitGone(bypassAsk)
	s.await("permissions: plan")
	s.send(shiftTab)
	s.await(bypassAsk)
	s.send(escapeKeyByte)
	s.awaitGone(bypassAsk)
	s.await("permissions: plan")
	if strings.Contains(s.text(), bypassMarker) {
		t.Fatalf("the marker is drawn though nobody is in bypass\n%s", s.dump())
	}

	// ↓ ↵ confirms. The bar moves on claude's receipt, in the warning words.
	s.send(shiftTab)
	s.await(bypassAsk)
	s.send(arrowDownKey)
	s.await("Deny rules, ask rules, hooks and critical deletes still apply")
	s.send(enterKey)
	s.await("permissions: bypass")
	s.awaitGone(bypassAsk)
	s.await(bypassMarker)
	t.Logf("SCREENSHOT in bypass: bar and roster marker:\n%s", s.dump())

	// Out again on the next press, and the marker goes with it.
	s.cycleTo("auto")
	s.awaitGone(bypassMarker)
}

func TestTheOptInSurvivesAParkAndTheModeDoesNot(t *testing.T) {
	withScriptedAgent(t, scriptBypass)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv(fakeTranscriptEnv, "1")

	s := startWake(t, 260, 44, cmdNew, "--bypass-permissions")
	s.await("bypass allowed: true")
	name := s.agentName()
	s.cycleTo("default")
	s.cycleTo("acceptEdits")
	s.send(shiftTab)
	s.await(planAsk)
	s.send(arrowDownKey)
	s.send(enterKey)
	s.await("permissions: plan (won't ask)")
	s.send(shiftTab)
	s.await(bypassAsk)
	s.send(arrowDownKey)
	s.send(enterKey)
	s.await("permissions: bypass")

	s.send("\x03") // ⌃C parks it
	s.await("parked")
	s.send("\x17") // ⌃W, so /resume reaches main chat
	s.await("main chat")
	s.send("/resume " + name + "\r")

	// The woken process was started allowing bypass again (it says so), and is
	// back in auto: a mode set while an agent runs does not survive a park, and the
	// existing notice says the agent came back in auto.
	s.awaitCount("bypass allowed: true", 2)
	s.await("came back in auto permissions")
	if strings.Contains(s.text(), bypassMarker) {
		t.Fatalf("the marker survived the park though the mode did not\n%s", s.dump())
	}

	// And the opt-in is back: its step into plan is behind the confirm again.
	s.openAgent(name)
	s.cycleTo("default")
	s.cycleTo("acceptEdits")
	s.send(shiftTab)
	s.await(planAsk) // the opt-in came back with the wake
	s.send(escapeKeyByte)
}

func TestAnAgentThatDidNotOptInIsNeverOfferedTheConfirm(t *testing.T) {
	withScriptedAgent(t, scriptBypass)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 260, 44)
	s.await("bypass allowed: false")
	s.awaitManagerRow() // main chat's bar, which cycleTo counts, is the manager's
	s.await("permissions: auto")
	// auto → default → acceptEdits → plan → auto, twice round: never a confirm.
	for _, want := range []string{"default", "acceptEdits", "plan", "auto", "default", "acceptEdits", "plan", "auto"} {
		s.cycleTo(want)
		if strings.Contains(s.text(), bypassAsk) || strings.Contains(s.text(), "permissions: bypass") {
			t.Fatalf("an agent that did not opt in was offered bypass at %s\n%s", want, s.dump())
		}
	}
}
