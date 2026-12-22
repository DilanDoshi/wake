//go:build unix

package main

// `@who /park` at an agent nobody live answers to, on the real binary: a parked
// agent, a word nobody has and `@all` are refused in main chat, and nothing is
// sent as text - not to the manager core.Resolve hands such a mention to, and not
// to every agent as it did `@all`. internal/ui holds the table over every
// target-command; this is the journey, through a pty and a daemon.

import (
	"testing"
)

func TestAMentionedParkAtAnAgentNobodyLiveAnswersToIsRefusedNotSentAsText(t *testing.T) {
	s := roomOf(t, "maya", "omar")
	s.send("/park @omar\r")
	s.await("@omar is parked - ")
	s.settle()

	// A refusal of a name nobody has keeps the draft in the box, where a send would clear it: that is
	// the signal for `@all`, whose refusal words are already on screen from `@nobody`'s.
	for _, c := range []struct {
		draft, said string
		kept        bool
	}{
		{"@omar /park", "@omar is parked already", false},
		{"@nobody /park", "no live agent answers to that handle", true},
		{"@all /park", "", true},
	} {
		s.send(c.draft + "\r")
		if c.said != "" {
			s.await(c.said)
		}
		s.settle()
		t.Logf("SCREENSHOT %s:\n%s", c.draft, s.dump())
		if c.kept {
			heldAs(t, s, c.draft)
			clearBox(t, s, c.draft)
		}
	}

	// A sentinel behind them on the same connection: a send they made would have been
	// heard, and echoed, before it.
	s.send("@maya sentinel\r")
	s.await(heardPrefix + "sentinel")
	for _, text := range []string{"@omar /park", "@nobody /park", "@all /park", "/park"} {
		if n := s.saidRows(text); n != 0 {
			t.Errorf("%q was echoed into main chat (%d rows): it was sent as text.\n%s", text, n, s.dump())
		}
		if n := s.saidRows(heardPrefix + text); n != 0 {
			t.Errorf("an agent heard %q (%d rows): a Wake command went to claude as text.\n%s", text, n, s.dump())
		}
	}
}
