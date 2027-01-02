//go:build unix

// ⌃E's three presses in main chat on a real screen (owner's 2027-01-01 ruling): the first opens
// an agent's long reply and leaves a message one agent sent another folded, the second opens
// that too, the third folds both back. internal/ui proves each rule in process; this is the
// half a person sees.

package main

import (
	"strings"
	"testing"
)

// peerRowsFolded is the peer message's length: past the fold's three rows, so it draws as a pointer.
const peerRowsFolded = "6"

func TestCtrlEOpensRepliesThenPeerMessagesThenFoldsBoth(t *testing.T) {
	s, names := scriptedGridScreen(t, scriptSends, 200, 70)
	from := names[0]
	if from == "robin" {
		from = names[1]
	}

	s.send("@robin " + listWord + "\r")
	s.await("click to expand") // the reply's pointer
	s.send("@robin " + hearRowsWord + " " + from + " " + peerRowsFolded + "\r")
	s.await("2nd ⌃E or click to expand") // the peer message's pointer names the second press
	s.settle()
	if !foldPointerLine.MatchString(s.text()) || strings.Contains(s.text(), longReplyTicket(longReplyTickets)) || strings.Contains(s.text(), "note-05") {
		t.Fatalf("the reply or the peer message is not folded to begin with:\n%s", s.dump())
	}
	t.Logf("SCREENSHOT folded:\n%s", s.dump())

	s.send("\x05") // first press: the reply opens, the peer message stays folded
	s.await(longReplyTicket(longReplyTickets))
	s.settle()
	if strings.Contains(s.text(), "note-05") || !strings.Contains(s.text(), "2nd ⌃E or click to expand") {
		t.Fatalf("the first ⌃E opened the peer message:\n%s", s.dump())
	}
	t.Logf("SCREENSHOT first press:\n%s", s.dump())

	s.send("\x05") // second press: the peer message opens too
	s.await("note-05")
	if !strings.Contains(s.text(), longReplyTicket(longReplyTickets)) || strings.Contains(s.text(), "2nd ⌃E or click") {
		t.Fatalf("the second ⌃E did not leave both open:\n%s", s.dump())
	}
	t.Logf("SCREENSHOT second press:\n%s", s.dump())

	s.send("\x05") // third press: both fold back
	s.awaitGone("note-05")
	s.awaitGone(longReplyTicket(longReplyTickets))
	s.await("2nd ⌃E or click to expand")
	t.Logf("SCREENSHOT third press:\n%s", s.dump())
}

// A conversation walks the same three presses in its own order (owner's 2027-01-01 ruling): the
// first opens a message one agent sent another and leaves tool output folded, the second opens
// the tool output too, the third folds both back.
func TestCtrlEInAConversationOpensPeerMessagesThenToolOutputThenFoldsBoth(t *testing.T) {
	s, names := scriptedGridScreen(t, scriptSends, 200, 70)
	from := names[0]
	if from == "robin" {
		from = names[1]
	}
	s.openAgent("robin")

	s.send(hearRowsWord + " " + from + " " + peerRowsFolded + "\r")
	s.await("+3 lines · ⌃E or click to expand") // a peer message's pointer in a conversation is the first press
	s.send(toolsWord + "\r")
	s.await("(2nd ⌃E to expand)") // the run's rollup: tool output is the second press
	s.settle()
	if strings.Contains(s.text(), "note-05") || strings.Contains(s.text(), toolOutputRow(toolOutputRows-1)) {
		t.Fatalf("the peer message or the tool output is not folded to begin with:\n%s", s.dump())
	}
	t.Logf("SCREENSHOT conversation folded:\n%s", s.dump())

	s.send("\x05") // first press: the peer message opens, the tool run stays one line
	s.await("note-05")
	s.settle()
	if strings.Contains(s.text(), toolOutputRow(toolOutputRows-1)) || !strings.Contains(s.text(), "(2nd ⌃E to expand)") {
		t.Fatalf("the first ⌃E opened tool output:\n%s", s.dump())
	}
	t.Logf("SCREENSHOT conversation first press:\n%s", s.dump())

	s.send("\x05") // second press: the tool output opens too
	s.await(toolOutputRow(toolOutputRows - 1))
	if !strings.Contains(s.text(), "note-05") {
		t.Fatalf("the second ⌃E folded the peer message the first opened:\n%s", s.dump())
	}
	t.Logf("SCREENSHOT conversation second press:\n%s", s.dump())

	s.send("\x05") // third press: both fold back
	s.awaitGone(toolOutputRow(toolOutputRows - 1))
	s.awaitGone("note-05")
	s.await("(2nd ⌃E to expand)")
	t.Logf("SCREENSHOT conversation third press:\n%s", s.dump())
}
