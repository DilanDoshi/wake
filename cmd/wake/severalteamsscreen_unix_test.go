//go:build unix

// An agent on several teams on a real screen (owner's 2026-12-08 ask): added with
// /team, drawn in every team box it is on, kept by a park and a ⌃Q, and brought
// back to every box by /resume. internal/ui holds the rules in process; this is
// the journey a person takes, through a real pty and a real daemon.

package main

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// boxes reads the sidebar's team boxes off the screen: each team's name to the
// sorted names of the agents drawn under its header. A row's place inside a box is
// attention order (a parked agent sinks), which is not what these tests assert.
func (s *screen) boxes() map[string][]string {
	out := map[string][]string{}
	team := ""
	for _, stop := range s.rosterStops() {
		switch {
		case stop == "── all":
			team = ""
		case strings.HasPrefix(stop, "── "):
			team = strings.TrimPrefix(stop, "── ")
			out[team] = nil
		case team != "":
			out[team] = append(out[team], stop)
		}
	}
	for _, names := range out {
		slices.Sort(names)
	}
	return out
}

func (s *screen) awaitBoxes(what string, want map[string][]string) {
	s.t.Helper()
	var got map[string][]string
	for range 200 {
		if got = s.boxes(); maps.EqualFunc(got, want, slices.Equal) {
			return
		}
		s.settle()
	}
	s.t.Fatalf("%s: the sidebar's boxes read %v, want %v\n%s", what, got, want, s.dump())
}

func TestAnAgentOnSeveralTeamsKeepsItsBoxesThroughAParkAndAReopen(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	// A parked record with no transcript on disk is dropped from /resume's listing,
	// so the scripted agents write one under a scratch projects directory.
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	t.Setenv(fakeTranscriptEnv, "1")

	s := startWakeInAConversation(t, 120, 40)
	teamedFleet(t, s) // w1, w2 on backend; w3 on frontend

	both := map[string][]string{"backend": {"w1", "w2"}, "frontend": {"w1", "w3"}}

	// /team adds: w1 is on frontend as well, and drawn in both boxes.
	s.send("@w1 /team frontend\r")
	s.awaitBoxes("after @w1 /team frontend", both)
	t.Logf("SCREENSHOT w1 drawn in both team boxes:\n%s", s.dump())

	// /team leave takes it off one and keeps the other; /team adds it back.
	s.send("@w1 /team leave backend\r")
	s.awaitBoxes("after @w1 /team leave backend", map[string][]string{"backend": {"w2"}, "frontend": {"w1", "w3"}})
	s.send("@w1 /team backend\r")
	s.awaitBoxes("after @w1 /team backend", both)

	// A park keeps the row, so w1 is still drawn, parked, in both boxes.
	s.send("/park @w1\r")
	s.await("@w1 is parked")
	s.awaitBoxes("with w1 parked", both)
	t.Logf("SCREENSHOT w1 parked, still in both boxes:\n%s", s.dump())

	// ⌃Q ⌃Q parks the fleet and the next run is a fresh room: a parked record from
	// the book is no roster row (rpc.Status.Parked is disjoint from Sessions).
	s.send("\x11")
	s.await("park all & quit")
	s.send("\x11")
	s.await("Parking")

	again := startWake(t, 120, 40)
	again.await("group chat")
	again.settle()
	t.Logf("SCREENSHOT the reopened room before /resume:\n%s", again.dump())
	if got, rows := again.boxes(), agentsOnRoster(again); len(got) != 0 || len(rows) != 0 {
		t.Fatalf("the reopened room draws boxes %v and agents %v before /resume: a ⌃Q'd fleet comes back empty\n%s", got, rows, again.dump())
	}
	// A team whose members are all parked is no live @team: nobody would be reached.
	again.send("@back")
	again.settle()
	if strings.Contains(again.text(), "@backend") {
		t.Fatalf("@back offers a team with no live member after the reopen\n%s", again.dump())
	}
	again.send("\x1b\x1b") // clear the draft
	again.awaitGone("@back")

	// /resume all wakes w1, and it comes back on every team it was on.
	again.send("/resume all\r")
	again.awaitBoxes("after /resume all", map[string][]string{"backend": {"w1", "w2"}, "frontend": {"w1", "w3"}})
	t.Logf("SCREENSHOT after /resume all, w1 back in both boxes:\n%s", again.dump())
}
