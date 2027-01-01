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
