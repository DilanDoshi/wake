//go:build unix

package main

// A room draft with nothing after its mention is held, on the real binary
// (internal/ui/mention.go's roomRoute.blank): ↵ and ⌃] leave the draft in the box
// and say nothing, write nothing and draw nothing; words added after it send.
// The unit tests hold the table of drafts; this puts the keys, the daemon's round
// trip (which used to refuse the empty message) and the drawn room through a pty.

import (
	"regexp"
	"strings"
	"testing"
)

const bareMaya, bareOmar, bareZed = "maya", "omar", "zed"

// paneLine is a row's text before the first wall: the pane's line, without the
// sidebar beside it.
func paneLine(row string) string {
	left, _, _ := strings.Cut(row, "│")
	return strings.TrimSpace(left)
}

// saidRows counts the rows whose pane line is exactly text: an echo in the room
// or an agent's reply, never the composer, a menu row or the target line.
func (s *screen) saidRows(text string) int {
	n := 0
	for _, row := range s.lines() {
		if paneLine(row) == text {
			n++
		}
	}
	return n
}

// inTheBox reports whether the room's composer holds draft, at its left edge.
func inTheBox(s *screen, draft string) bool { return boxHolds(s.lines(), draft) }

// boxHolds is inTheBox over rows already read, for a wait on a whole frame.
func boxHolds(rows []string, draft string) bool {
	box := regexp.MustCompile(`│ > ` + regexp.QuoteMeta(strings.TrimSpace(draft)) + ` *│`)
	return box.MatchString(strings.Join(rows, "\n"))
}

// heldAs fails unless draft is still in the room's box: nothing was sent, so
// nothing cleared it.
func heldAs(t *testing.T, s *screen, draft string) {
	t.Helper()
	s.settle()
	if !inTheBox(s, draft) {
		t.Fatalf("%q is not in the room's box after the key.\n%s", draft, s.dump())
	}
}

// clearBox empties the room's box with the one esc that clears a draft there.
func clearBox(t *testing.T, s *screen, draft string) {
	t.Helper()
	s.send("\x1b")
	s.settle()
	if inTheBox(s, draft) {
		t.Fatalf("esc left %q in the box.\n%s", draft, s.dump())
	}
}

// saidNothing fails if anything about a draft reached the room or the agents:
// its echo, an agent's reply to it, or the refusal the daemon used to answer with.
func saidNothing(t *testing.T, s *screen, draft string) {
	t.Helper()
	text := strings.TrimSpace(draft)
	if n := s.saidRows(text); n != 0 {
		t.Errorf("%q was echoed into the room (%d rows).\n%s", draft, n, s.dump())
	}
	if n := s.saidRows(heardPrefix + text); n != 0 {
		t.Errorf("an agent heard %q (%d rows).\n%s", draft, n, s.dump())
	}
	if strings.Contains(s.text(), "nothing was written") {
		t.Errorf("%q drew the daemon's refusal.\n%s", draft, s.dump())
	}
}

// Each mention, held by ↵ with the draft kept, until a message is sent behind
// them on the same connection: a write the daemon refused or an agent heard
// would have been answered before it, so the echo and reply rows below are
// final. (The refusal notice is a single slot and times out, so its check is a
// bonus, not the detector.)
func TestARoomMentionWithNoWordsIsNotSent(t *testing.T) {
	s := roomOf(t, bareMaya, bareOmar)
	drafts := []string{"@" + bareMaya, "@all", "@manager", "@wake-orch", `@"release notes"`}
	for _, draft := range drafts {
		s.send(draft)
		s.settle()
		s.send("\r")
		heldAs(t, s, draft)
		clearBox(t, s, draft)
	}
	s.send("@" + bareOmar + " sentinel\r")
	s.await(heardPrefix + "sentinel")
	for _, draft := range drafts {
		saidNothing(t, s, draft)
	}
}

// The mention /new drafts, with its trailing space, is held by ↵ and by ⌃]; the
// words typed after it are what sends.
func TestTheMentionNewDraftsIsHeldUntilWordsFollow(t *testing.T) {
	s := roomOf(t, bareMaya)
	s.send("/new " + bareZed + "\r")
	s.await("> @" + bareZed)
	for _, key := range []string{"\r", "\x1d"} { // ↵, ⌃]
		s.send(key)
		heldAs(t, s, "@"+bareZed)
	}
	s.send("ping\r")
	s.await(heardPrefix + "ping")
	saidNothing(t, s, "@"+bareZed)
}

// Open mention mode widens a message to the whole fleet; with no words that was
// one empty-looking turn per agent. It is held like any other.
func TestAnOpenMentionWithNoWordsReachesNoOne(t *testing.T) {
	s := roomOf(t, bareMaya, bareOmar)
	s.send("\x14") // ⌃T: mentions are open
	s.await("mentions are open")
	s.send("@" + bareMaya)
	s.settle()
	s.send("\r")
	heldAs(t, s, "@"+bareMaya)
	s.send("\x14") // back to direct, so the words that follow reach one agent
	s.await("mentions are direct")
	s.send(" ping\r")
	s.await(heardPrefix + "ping")
	saidNothing(t, s, "@"+bareMaya)
}
