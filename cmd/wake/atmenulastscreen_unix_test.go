//go:build unix

package main

// The room's leading @ menu puts the agent this window last messaged first
// (the owner's 2026-12-02 ask; internal/ui/lastmessaged.go), on the real binary.
// The unit tests decide what counts as messaging and what the menu does with it;
// this puts the keys, the daemon's round trip and the drawn rows through a pty,
// one test per behaviour the owner approved.

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	lastOrch  = "cg-orch"
	lastMerge = "cg-merge-agent"
	lastAlex  = "alex"
)

// mentionRE is what follows a menu row's two-cell lead.
var mentionRE = regexp.MustCompile(`^(@[A-Za-z0-9_-]+)( \(team\))?$`)

// atOffers is the open menu's mentions top to bottom and the index the cursor is
// on, read off the pane's rows at the column the › row sits in: the room's menu
// is the pane, and a conversation's is drawn beside the room.
func atOffers(t *testing.T, s *screen) ([]string, int) {
	t.Helper()
	rows := make([][]rune, 0, s.rows)
	for _, row := range paneRows(s) {
		// The frame's one-column margin is part of the rows, so the columns agree.
		rows = append(rows, []rune(strings.TrimRight(row, " │")))
	}
	// cell is a row's mention and whether the cursor is on it, at column col.
	cell := func(y, col int) (string, bool, bool) {
		if col+2 > len(rows[y]) {
			return "", false, false
		}
		lead := string(rows[y][col : col+2])
		m := mentionRE.FindStringSubmatch(string(rows[y][col+2:]))
		if m == nil || lead != "› " && lead != "  " {
			return "", false, false
		}
		return m[1] + m[2], lead == "› ", true
	}
	at, col := -1, 0
	for y, row := range rows {
		for c := 0; c+2 < len(row); c++ {
			if _, cursor, ok := cell(y, c); ok && cursor {
				at, col = y, c
			}
		}
	}
	if at < 0 {
		t.Fatalf("no menu cursor row on the screen.\n%s", s.dump())
	}
	top := at
	for top > 0 {
		if _, _, ok := cell(top-1, col); !ok {
			break
		}
		top--
	}
	var offers []string
	for y := top; y < len(rows); y++ {
		mention, _, ok := cell(y, col)
		if !ok {
			break
		}
		offers = append(offers, mention)
	}
	return offers, at - top
}

// lastRoom is the room over a running fleet - cg-orch, the manager, cg-merge-agent
// and alex, in that roster order - with nothing typed.
func lastRoom(t *testing.T) *screen { return roomOf(t, lastOrch, lastMerge, lastAlex) }

// roomOf is the room over a fleet of these agents (the first one started with
// the room, the rest with /new) and the manager.
func roomOf(t *testing.T, first string, rest ...string) *screen {
	t.Helper()
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	s := startWake(t, 160, 44, cmdNew, first)
	s.await("ready")
	s.send("\x17") // ⌃W to the room
	s.await("group chat")
	for _, name := range rest {
		s.send("/new " + name + "\r")
		s.await("> @" + name)
		s.send("\x1b") // clears the mention /new drafted
		s.settle()
	}
	return s
}

// offersAfter types a draft into the room, reads the menu and clears the draft.
func offersAfter(t *testing.T, s *screen, draft string) ([]string, int) {
	t.Helper()
	s.send(draft)
	s.settle()
	offers, cursor := atOffers(t, s)
	t.Logf("%q offers %v, cursor on %s", draft, offers, offers[cursor])
	s.send(strings.Repeat("\x7f", len(draft)))
	s.settle()
	return offers, cursor
}

// tellAgent sends a draft from wherever the keys are and waits for the agent's echo.
func tellAgent(s *screen, draft, heard string) {
	s.send(draft + "\r")
	s.await(heardPrefix + heard)
}

func offersLess(offers []string, drop string) []string {
	return slices.DeleteFunc(slices.Clone(offers), func(o string) bool { return o == drop })
}

// (a) A room send that names an agent puts it first, the cursor on it, and ⇥
// takes it; everything else keeps the roster's order.
func TestAtMenuLeadsWithTheAgentLastMessagedFromTheRoom(t *testing.T) {
	s := lastRoom(t)
	base, _ := offersAfter(t, s, "@")
	if base[0] == "@"+lastMerge {
		t.Fatalf("the roster already opens on %s: nothing is proven.\n%s", base[0], s.dump())
	}

	tellAgent(s, "@"+lastMerge+" ping", "ping")
	got, cursor := offersAfter(t, s, "@")
	if want := append([]string{"@" + lastMerge}, offersLess(base, "@"+lastMerge)...); !slices.Equal(got, want) || cursor != 0 {
		t.Fatalf("after messaging %s a bare @ offers %v (cursor %d), want %v with the cursor on the first.\n%s", lastMerge, got, cursor, want, s.dump())
	}

	s.send("@\t")
	s.await("> @" + lastMerge)
}

// (b) Whatever is typed and sent in an agent's own conversation counts too.
func TestAtMenuLeadsWithTheAgentLastMessagedFromItsConversation(t *testing.T) {
	s := lastRoom(t)
	base, _ := offersAfter(t, s, "@")

	s.openAgent(lastAlex)
	tellAgent(s, "hello", "hello")
	s.send("\x17") // ⌃W closes the pane and hands the keys back to the room
	s.await("group chat")
	got, cursor := offersAfter(t, s, "@")
	if want := append([]string{"@" + lastAlex}, offersLess(base, "@"+lastAlex)...); !slices.Equal(got, want) || cursor != 0 {
		t.Fatalf("after typing in %s's conversation a bare @ offers %v (cursor %d), want %v.\n%s", lastAlex, got, cursor, want, s.dump())
	}
}

// (c) A team, @all and an unaddressed line (the manager's) move nobody, and do
// not make anyone forget who was messaged.
func TestAtMenuIsNotMovedByATeamBroadcastOrAnUnaddressedLine(t *testing.T) {
	s := lastRoom(t)
	for _, name := range []string{lastOrch, lastAlex} {
		s.send("@" + name + " /team blue\r") // Wake's own command: no agent hears it
		s.await("assigning @" + name)
		s.settle()
	}
	base, _ := offersAfter(t, s, "@")

	tellAgent(s, "@blue first", "first")
	tellAgent(s, "@all second", "second")
	tellAgent(s, "third", "third")
	if got, _ := offersAfter(t, s, "@"); !slices.Equal(got, base) {
		t.Fatalf("a team, @all and an unaddressed line moved the menu: %v, want %v.\n%s", got, base, s.dump())
	}

	tellAgent(s, "@"+lastMerge+" fourth", "fourth")
	tellAgent(s, "@blue fifth", "fifth")
	tellAgent(s, "@all sixth", "sixth")
	tellAgent(s, "seventh", "seventh")
	if got, cursor := offersAfter(t, s, "@"); got[0] != "@"+lastMerge || cursor != 0 {
		t.Fatalf("a team, @all and an unaddressed line made the room forget %s: %v.\n%s", lastMerge, got, s.dump())
	}
}

// (d) It moves only when it matches what is typed: `@cg` brings cg-merge-agent
// above cg-orch, and `@al` has none of its to move.
func TestAtMenuMovesTheLastAgentMessagedOnlyWhenThePrefixMatches(t *testing.T) {
	s := lastRoom(t)
	before, _ := offersAfter(t, s, "@cg")
	if want := []string{"@" + lastOrch, "@" + lastMerge}; !slices.Equal(before, want) {
		t.Fatalf("@cg offers %v before anyone is messaged, want %v", before, want)
	}
	beforeAl, _ := offersAfter(t, s, "@al")
	beforeProse, _ := offersAfter(t, s, "fix this @cg")

	tellAgent(s, "@"+lastMerge+" ping", "ping")
	if got, _ := offersAfter(t, s, "@cg"); !slices.Equal(got, []string{"@" + lastMerge, "@" + lastOrch}) {
		t.Fatalf("@cg offers %v, want %s above %s.\n%s", got, lastMerge, lastOrch, s.dump())
	}
	if got, _ := offersAfter(t, s, "@al"); !slices.Equal(got, beforeAl) {
		t.Fatalf("@al offers %v, want %v as before: the last agent messaged does not match it.\n%s", got, beforeAl, s.dump())
	}
	// A mention in the middle of prose, which addresses nobody, is left alone.
	if got, _ := offersAfter(t, s, "fix this @cg"); !slices.Equal(got, beforeProse) {
		t.Fatalf("a mention inside prose offers %v, want %v as before.\n%s", got, beforeProse, s.dump())
	}
}

// (e) A parked agent leaves the order alone.
func TestAtMenuLeavesTheOrderAloneForAParkedAgent(t *testing.T) {
	s := lastRoom(t)
	tellAgent(s, "@"+lastMerge+" ping", "ping")
	if got, _ := offersAfter(t, s, "@"); got[0] != "@"+lastMerge {
		t.Fatalf("the staging did not put %s first: %v", lastMerge, got)
	}

	s.send("/park @" + lastMerge + "\r")
	s.await("1 parked")
	s.settle()
	if got, _ := offersAfter(t, s, "@"); got[0] == "@"+lastMerge {
		t.Fatalf("a parked agent still leads the menu: %v.\n%s", got, s.dump())
	}
}

// (f) A newly opened window starts in the roster's order, whatever another
// window has messaged; the window that messaged keeps its own memory. Windows
// order the roster for themselves, so the new one is held to a window opened
// before anyone was messaged.
func TestAtMenuStartsAFreshWindowInTheRostersOrder(t *testing.T) {
	s := lastRoom(t)
	early := startWake(t, 160, 44)
	early.await("group chat")
	early.settle()
	base, _ := offersAfter(t, early, "@")

	// The idle order is the daemon's, by session id, so which agent leads it
	// varies from run to run: message one that does not, or a window that kept
	// the memory would draw the same menu and the test would pass for nothing.
	target := slices.IndexFunc([]string{lastOrch, lastMerge, lastAlex}, func(n string) bool { return base[0] != "@"+n })
	name := []string{lastOrch, lastMerge, lastAlex}[target]
	tellAgent(s, "@"+name+" ping", "ping")

	late := startWake(t, 160, 44)
	late.await("group chat")
	late.settle()
	if got, _ := offersAfter(t, late, "@"); !slices.Equal(got, base) {
		t.Fatalf("a window opened after the message offers %v, want the order a window with no message has: %v.\n%s", got, base, late.dump())
	}
	if got, _ := offersAfter(t, s, "@"); got[0] != "@"+name {
		t.Fatalf("the window that messaged forgot %s: %v", name, got)
	}
}

// A conversation's own @ menu is unchanged: it keeps the fleet's order.
func TestAtMenuInAConversationIsNotReordered(t *testing.T) {
	s := lastRoom(t)
	tellAgent(s, "@"+lastMerge+" ping", "ping")

	s.openAgent(lastAlex)
	got, _ := offersAfter(t, s, "@c")
	if want := []string{"@" + lastOrch, "@" + lastMerge}; !slices.Equal(got, want) {
		t.Fatalf("a conversation's @c offers %v, want the fleet's order %v.\n%s", got, want, s.dump())
	}
}

// A name typed in full still goes first: with an agent called cg and
// cg-merge-agent messaged last, `@cg` keeps the cursor on cg, so ⇥ (and ↵) act on
// the word typed rather than replacing it with the longer name.
func TestAtMenuKeepsAWordTypedInFullFirst(t *testing.T) {
	s := roomOf(t, "cg", lastMerge)
	tellAgent(s, "@"+lastMerge+" ping", "ping")

	if got, cursor := offersAfter(t, s, "@c"); got[0] != "@"+lastMerge || cursor != 0 {
		t.Fatalf("@c offers %v, want the agent last messaged first: the staging proves nothing otherwise.\n%s", got, s.dump())
	}
	got, cursor := offersAfter(t, s, "@cg")
	if want := []string{"@cg", "@" + lastMerge}; !slices.Equal(got, want) || cursor != 0 {
		t.Fatalf("@cg typed in full offers %v (cursor %d), want %v with the cursor on @cg.\n%s", got, cursor, want, s.dump())
	}

	s.send("@cg\t")
	s.await("> @cg ")
	if rows := s.rowsWith("> @" + lastMerge); len(rows) != 0 {
		t.Fatalf("⇥ replaced the word typed in full with the agent last messaged.\n%s", s.dump())
	}
}
