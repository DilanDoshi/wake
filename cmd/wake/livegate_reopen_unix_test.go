//go:build live && unix

// A fleet reopens as ⌃Q left it, with real agents (v0.1.20, #273): one that was
// working is told to continue, one that was idle comes back idle and is sent
// nothing, and one parked by hand stays parked. The reopen runs on the scratch
// socket the scenario made, so ~/.wake is never involved.

package main

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/daemon"
)

// rosterGlyphRow is a sidebar row: its state glyph, then the agent's name.
var rosterGlyphRow = regexp.MustCompile(`│ ([●◐○▪◌·!]) ([a-z][a-z0-9-]*)`)

// glyphOf is the state glyph of agent name's sidebar row, "" without one.
func glyphOf(s *screen, name string) string {
	for _, line := range s.lines() {
		for _, m := range rosterGlyphRow.FindAllStringSubmatch(line, -1) {
			if m[2] == name {
				return m[1]
			}
		}
	}
	return ""
}

// awaitGlyph waits for agent name's sidebar row to carry glyph.
func awaitGlyph(t *testing.T, s *screen, name, glyph string) {
	t.Helper()
	for deadline := time.Now().Add(liveTimeout); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if glyphOf(s, name) == glyph {
			return
		}
	}
	t.Fatalf("@%s's row never showed %s (it shows %q).\n%s", name, glyph, glyphOf(s, name), s.dump())
}

// awaitParkedFleet waits for the daemon a ⌃Q ended to be gone with at least n
// sessions in its park book, long enough for real agents to finish an interrupt.
func awaitParkedFleet(t *testing.T, socket string, n int) {
	t.Helper()
	for deadline := time.Now().Add(liveTimeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if st, err := daemon.Status(socket); err == nil && !st.Running && len(st.Parked) >= n {
			return
		}
	}
	t.Fatalf("the daemon a ⌃Q parked never left %d sessions in its book", n)
}

func TestLiveQuitReopensTheFleetAsLeft(t *testing.T) {
	r := newLiveRun(t)
	dir := liveProject(t)
	s := r.start(t, dir, cmdNew, "maya", "--max-budget-usd", liveBudget)
	if got := s.agentName(); got != "maya" {
		t.Fatalf("`wake new maya` opened a conversation with @%s.\n%s", got, s.dump())
	}
	closeConversation(t, s, "maya")

	// Two more agents, each with one answered turn: a session that never took one
	// has no transcript to be woken from, so it would not come back at all. The
	// words are not palindromes: an answer equal to its prompt proves nothing.
	for _, agent := range []struct{ name, word string }{{"otto", "LEMON"}, {"nell", "KIWI"}} {
		name, word := agent.name, agent.word
		liveSay(s, "/new "+name+" --max-budget-usd "+liveBudget)
		awaitGlyph(t, s, name, "○")
		s.send("\x1b") // clears the mention /new drafts
		s.settle()
		liveSay(s, "@"+name+" "+askReversed(word))
		if !awaitLive(t, s, "@"+name+"'s reply", reversed(word)) {
			t.FailNow()
		}
		liveIdle(t, s)
	}

	// nell, parked by hand from her own conversation.
	openAgentAny(t, s, "nell")
	s.send("\x03") // ⌃C
	awaitGlyph(t, s, "nell", "▪")
	focusRoom(t, s)

	// maya, working on a command that outlasts the quit.
	liveSay(s, "@maya "+askSlowReversed("PLUM", 60))
	awaitGlyph(t, s, "maya", "◐")
	r.note()
	liveTranscript(t, liveSessionID(t, "maya")) // her turn is on disk: there is something to resume
	logFrame(t, s, "before the quit: maya working, otto idle, nell parked")

	s.send("\x11") // ⌃Q (arm)
	s.await("park all & quit")
	s.send("\x11") // ⌃Q (confirm)
	awaitParkedFleet(t, r.socket, 3)

	again := r.start(t, dir)
	if !awaitLive(t, again, "the reopen", "↻ maya resumed after the fleet was reopened") {
		t.FailNow()
	}
	awaitGlyph(t, again, "otto", "○")
	awaitGlyph(t, again, "nell", "▪")
	again.settle()
	logFrame(t, again, "after the reopen")
	for _, name := range []string{"otto", "nell"} {
		if strings.Contains(again.text(), name+" resumed after") {
			t.Errorf("@%s was resumed, though it was not working when the fleet was left.\n%s", name, again.dump())
		}
	}
	awaitGlyph(t, again, "maya", "◐") // told to continue, so working again
}
