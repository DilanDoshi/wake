//go:build live && unix

// ↑ in main chat, on the real binary and a real claude (v0.1.20's #291): a line
// typed to a working agent is queued at claude, and the take-back has to reach it
// from main chat. It did not: ↑ walked the prompt history, the line came back as
// a draft and claude still ran it. The scenario holds the agent in a command long
// enough that the line is certainly still queued - the window the live QA could
// only reach by luck - and then asks what the agent did with it.

package main

import (
	"strings"
	"testing"
)

func TestLiveTakeBackInMainChatNeverRunsTheLine(t *testing.T) {
	r := newLiveRun(t)
	s := startLiveAgent(t, r, "maya")

	// A turn that stays open for half a minute, so the line below waits behind it.
	s.send(askSlowReversed("KIWI", 25) + "\r")
	if !seen(s, "working", liveTimeout) {
		t.Fatalf("the turn never started.\n%s", s.dump())
	}
	closeConversation(t, s, "maya") // main chat is left holding the keys
	line := "@maya " + alsoReversed("MANGO")
	s.send(line + "\r")
	s.settle()

	s.send("\x1b[A") // ↑
	s.awaitFrame("the take-back record and the line in main chat's box", func(rows []string) bool {
		return strings.Contains(strings.Join(rows, "\n"), "took back a message to maya") && boxStarts(rows, line)
	})
	logFrame(t, s, "the line taken back")

	// The turn it was queued behind finishes as asked, and nothing runs after it.
	if !awaitLive(t, s, "the first turn's reply", reversed("KIWI")) {
		t.FailNow()
	}
	liveIdle(t, s)
	if seen(s, "working", liveIdleLinger) {
		t.Errorf("a turn started after the take-back: claude ran the line.\n%s", s.dump())
	}
	if strings.Contains(s.text(), reversed("MANGO")) {
		t.Errorf("the agent answered a line that was taken back.\n%s", s.dump())
	}
	r.note()
	// The transcript holds the first turn's prompt, so a read that found nothing cannot pass the absence below.
	transcript := liveTranscript(t, liveSessionID(t, "maya"))
	if !strings.Contains(transcript, "KIWI") {
		t.Fatalf("the agent's transcript lacks the first turn: the absence check below would pass on nothing.")
	}
	if strings.Contains(transcript, "MANGO") {
		t.Errorf("the taken-back line is in the agent's transcript: claude was given it.")
	}
}
