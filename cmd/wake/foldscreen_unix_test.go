//go:build unix

package main

import (
	"regexp"
	"strings"
	"testing"
)

// foldPointerLine is the fold's pointer: how many lines it hides, and how to open them.
var foldPointerLine = regexp.MustCompile(`\+\d+ lines · ⌃E or click to expand`)

// On a real screen: a long reply folds in main chat to its first rows and a
// pointer that counts lines, not the stub tokens claude wrote on the frame; the first ⌃E
// opens it where it stands, a second leaves it open and a third folds it back; /groupchat-fold off
// draws it whole, and on folds it again. internal/ui proves each rule in process;
// this is the half a person sees.
func TestALongReplyFoldsToItsFirstRowsAndTheSwitchDrawsItWhole(t *testing.T) {
	withScriptedAgent(t, scriptLongReply)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 160, 56)
	s.await("ready")
	name := s.agentName()
	s.send("\x17") // ⌃W: main chat
	s.await("main chat")

	s.send("@" + name + " list\r")
	s.await("click to expand")
	// Six rows: the sentence, the blank under it and four tickets.
	if !strings.Contains(s.text(), longReplyTicket(4)) || strings.Contains(s.text(), longReplyTicket(5)) {
		t.Fatalf("the reply is not folded to its first six rows:\n%s", s.dump())
	}
	if !foldPointerLine.MatchString(s.text()) || strings.Contains(s.text(), "tokens") {
		t.Fatalf("the pointer does not count lines (or names tokens):\n%s", s.dump())
	}
	t.Logf("SCREENSHOT folded:\n%s", s.dump())

	s.send("\x05") // ⌃E
	s.await(longReplyTicket(longReplyTickets))
	if strings.Contains(s.text(), "click to expand") {
		t.Fatalf("the pointer is still drawn after ⌃E:\n%s", s.dump())
	}
	t.Logf("SCREENSHOT opened:\n%s", s.dump())
	s.send("\x05") // the second press opens peer messages; the reply stays open
	s.settle()
	if !strings.Contains(s.text(), longReplyTicket(longReplyTickets)) {
		t.Fatalf("a second ⌃E folded the reply the first opened:\n%s", s.dump())
	}
	s.send("\x05")
	s.awaitGone(longReplyTicket(longReplyTickets))
	s.await("click to expand")

	s.send("/groupchat-fold off\r")
	s.await("folding is off")
	s.await(longReplyTicket(longReplyTickets))
	if strings.Contains(s.text(), "click to expand") {
		t.Fatalf("a pointer is drawn with folding off:\n%s", s.dump())
	}
	t.Logf("SCREENSHOT folding off:\n%s", s.dump())

	s.send("/groupchat-fold on\r")
	s.await("folding is on")
	s.awaitGone(longReplyTicket(longReplyTickets))
	s.await("click to expand")
}
