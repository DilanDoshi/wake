//go:build unix

// An agent on several teams on a real screen (owner's 2026-12-08 ask): added with
// /team, drawn in every team box it is on, kept by a park and a ⌃Q, and brought
// back to every box by /resume. internal/ui holds the rules in process; this is
// the journey a person takes, through a real pty and a real daemon.

package main

import (
	"maps"
	"regexp"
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

	// A team only the park book holds is still a team: with w2 woken (on backend),
	// /team @w2 offers frontend, which nobody running wears. The report carries the
	// book's teams, so joining one is a completion rather than a retype.
	again.send("/resume w2\r")
	again.awaitBoxes("after /resume w2", map[string][]string{"backend": {"w2"}})
	again.send("@w2 /team fro")
	again.await("frontend")
	again.send("\x1b\x1b") // clear the draft
	again.awaitGone("/team fro")

	// /resume all wakes w1, and it comes back on every team it was on.
	again.send("/resume all\r")
	again.awaitBoxes("after /resume all", map[string][]string{"backend": {"w1", "w2"}, "frontend": {"w1", "w3"}})
	t.Logf("SCREENSHOT after /resume all, w1 back in both boxes:\n%s", again.dump())
}

// litRun is a sidebar row's name run as the binary writes it: an optional faint
// attribute, then the true-colour foreground. The room's own `w1 <> main` header
// has no glyph before the name, so the glyph anchors this to the sidebar's rows.
var litRun = regexp.MustCompile(`\x1b\[(2;)?38;2;(\d+;\d+;\d+)m[●◐○▪·] w1`)

// The roster's two lit levels, read off the bytes the binary writes (vt10x keeps no
// faint, so the screen cannot say): with the agent selected, the copy the cursor is
// on is in the accent and the other copy in the accent a level dimmer, and walking
// ⇧↓ over the other box swaps them. An unselected agent is neither.
func TestEveryCopyOfTheSelectedAgentIsLitAndTheCursorsIsBrighter(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 120, 40)
	teamedFleet(t, s)
	s.send("@w1 /team frontend\r")
	s.awaitBoxes("after @w1 /team frontend", map[string][]string{"backend": {"w1", "w2"}, "frontend": {"w1", "w3"}})

	type run struct {
		faint bool
		rgb   string
	}
	var pairs [][]run // per step, w1's rows as written, top to bottom
	for range len(s.rosterStops()) + 1 {
		s.raw.mu.Lock()
		from := len(s.raw.b)
		s.raw.mu.Unlock()
		s.send("\x1b[1;2B") // ⇧↓
		s.settle()
		s.raw.mu.Lock()
		written := string(s.raw.b[from:])
		s.raw.mu.Unlock()
		var rows []run
		for _, m := range litRun.FindAllStringSubmatch(written, -1) {
			rows = append(rows, run{faint: m[1] != "", rgb: m[2]})
		}
		pairs = append(pairs, rows)
	}

	// brightest then dimmer, in the same colour, and the other way round later.
	lit := func(a, b run) bool { return !a.faint && b.faint && a.rgb == b.rgb }
	var topCursor, bottomCursor bool
	for _, rows := range pairs {
		if len(rows) != 2 {
			continue
		}
		topCursor = topCursor || lit(rows[0], rows[1])
		bottomCursor = bottomCursor || lit(rows[1], rows[0])
	}
	if !topCursor || !bottomCursor {
		t.Fatalf("walking ⇧↓ over both w1 rows wrote %+v: want a step with the backend row bright and the frontend row dimmer, and one the other way round\n%s", pairs, s.dump())
	}
}
