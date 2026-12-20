//go:build live && unix

// A fleet reopens as ⌃Q left it, with real agents (v0.1.20, #273): one that was
// working is told to continue, one that was idle comes back idle and is sent
// nothing, and one parked by hand stays parked. The reopen runs on the scratch
// socket the scenario made, so ~/.wake is never involved.

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/daemon"
)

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

// spawnAnswered starts agent name from main chat and has it answer one turn: a
// session that never took one has no transcript to be woken from, so it would not
// come back at all. The word is no palindrome: an answer equal to its prompt proves
// nothing. Every session is noted as it appears, a parked one included.
func spawnAnswered(t *testing.T, r *liveRun, s *screen, name, word string) {
	t.Helper()
	liveSay(s, "/new "+name+" --max-budget-usd "+liveBudget)
	awaitRosterState(t, s, name, idleGlyphs)
	s.send("\x1b") // clears the mention /new drafts
	s.settle()
	liveSay(s, "@"+name+" "+askReversed(word))
	if !awaitLive(t, s, "@"+name+"'s reply", reversed(word)) {
		t.FailNow()
	}
	liveIdle(t, s)
	r.note()
}

// quitAndReopen is ⌃Q⌃Q and a second window on the same scratch fleet, which is
// what brings the fleet back as it was left (a bare wake, never --fleet: a
// hand-set socket names no fleet).
func quitAndReopen(t *testing.T, r *liveRun, s *screen, dir string) *screen {
	t.Helper()
	s.send("\x11") // ⌃Q (arm)
	s.await("park all & quit")
	s.send("\x11") // ⌃Q (confirm)
	awaitParkedFleet(t, r.socket, 3)
	r.note()
	return r.start(t, dir)
}

func TestLiveQuitReopensTheFleetAsLeft(t *testing.T) {
	r := newLiveRun(t)
	dir := liveProject(t)
	s := r.start(t, dir, cmdNew, "maya", "--max-budget-usd", liveBudget)
	if got := s.agentName(); got != "maya" {
		t.Fatalf("`wake new maya` opened a conversation with @%s.\n%s", got, s.dump())
	}
	closeConversation(t, s, "maya")
	spawnAnswered(t, r, s, "otto", "LEMON")
	spawnAnswered(t, r, s, "nell", "KIWI")

	// nell, parked by hand from her own conversation.
	openRosterAgent(t, s, "nell")
	s.send("\x03") // ⌃C
	awaitRosterState(t, s, "nell", parkedGlyphs)
	focusRoom(t, s)

	// maya, working on a command that outlasts the quit.
	liveSay(s, "@maya "+askSlowReversed("PLUM", 60))
	awaitRosterState(t, s, "maya", workingGlyphs)
	r.note()
	liveTranscript(t, liveSessionID(t, "maya")) // her turn is on disk: there is something to resume
	logFrame(t, s, "before the quit: maya working, otto idle, nell parked")

	again := quitAndReopen(t, r, s, dir)
	if !awaitLive(t, again, "the reopen", "↻ maya resumed after the fleet was reopened") {
		t.FailNow()
	}
	awaitRosterState(t, again, "otto", idleGlyphs)
	awaitRosterState(t, again, "nell", parkedGlyphs)
	again.settle()
	logFrame(t, again, "after the reopen")
	for _, name := range []string{"otto", "nell"} {
		if strings.Contains(again.text(), name+" resumed after") {
			t.Errorf("@%s was resumed, though it was not working when the fleet was left.\n%s", name, again.dump())
		}
	}
	awaitRosterState(t, again, "maya", workingGlyphs) // told to continue, so working again
	// `·` is also an ended agent's glyph; the strip says which.
	if !seen(again, "1 working", liveTimeout) {
		t.Errorf("the strip never counted @maya as working.\n%s", again.dump())
	}
}
