package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// scriptPauses is the agent /pause is tried against: "hold …" opens a turn that
// stays open, "ask …" raises a permission request ("late ask …" a moment later), and a line that arrives while
// a turn is open waits for it to end, as claude queues one.
const scriptPauses = "pauses"

// wakeModelProbe is the bare /model the daemon sends an agent to read its model and effort.
const wakeModelProbe = "/model"

// askGateEnv names the file "late ask …" waits for before it asks, so a test can
// leave the window first: a typed key says the window has the keyboard again.
const askGateEnv = "WAKE_E2E_ASK_GATE"

// waitForGate returns once the gate file exists, or after a minute.
func waitForGate() {
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(os.Getenv(askGateEnv)); err == nil {
			return
		}
	}
}

// pauseLogEnv names the file every interrupt and take-back is written to, by
// session, so a test can say who was asked to stop.
const pauseLogEnv = "WAKE_E2E_PAUSE_LOG"

func fakeAgentPauses(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)

	open := false
	var waiting []string
	take := func(text string) {
		switch {
		case strings.HasPrefix(text, "hold"):
			open = true
			sayText(sid, workingMarker+": "+text)
		case strings.HasPrefix(text, "late ask"):
			waitForGate()
			open = true
			sayAsk("ask-1")
		case strings.HasPrefix(text, "ask"):
			open = true
			sayAsk("ask-1")
		default:
			sayText(sid, heardPrefix+text)
			sayResult(sid)
		}
	}
	for line := range agentStdin() {
		if requestID, ok := interruptOf(line); ok {
			logPause("interrupt", sid)
			if open {
				open = false
				sayUser(sid, "[Request interrupted by user]")
				sayReceipt(requestID)
				sayAbortedResult(sid)
			} else {
				sayReceipt(requestID)
			}
			for !open && len(waiting) > 0 {
				next := waiting[0]
				waiting = waiting[1:]
				take(next)
			}
			continue
		}
		if strings.Contains(line, "cancel_async_message") {
			logPause("cancel", sid)
			continue
		}
		text, ok := userTextOf(line)
		switch {
		case !ok:
		case text == wakeModelProbe:
			// Wake's own probe, which real claude answers as a local command the daemon swallows.
			// An ordinary answer's result would end a held turn the daemon reads as owed, and under
			// load that reply can land after "hold …" was written: the turn then ends by itself.
		case open:
			waiting = append(waiting, text)
		default:
			take(text)
		}
	}
	return 0
}

func logPause(what, sid string) {
	f, err := os.OpenFile(os.Getenv(pauseLogEnv), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = fmt.Fprintf(f, "%s %s\n", what, sid)
}
