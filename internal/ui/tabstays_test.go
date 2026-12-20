package ui

// ⇥ completes a `/` or `@` word and does nothing anywhere else. Moving between
// panes is ⇧←→ alone (owner's 2026-12-12 ask, decisions.md).

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// columnsOfThree is three conversations each in a column of its own beside the
// room. openThree is not that: opening one in the focused pane replaces the
// last, so it leaves one drawn and two that lost their pane.
func columnsOfThree(t *testing.T, width int) App {
	t.Helper()
	a := newRoomApp(t).withSize(width, 40).withAgents("sydney", "john", "maya")
	return a.openDMWith("s1", "sydney").openRight("s2", "john").openRight("s3", "maya")
}

// tabHere is every place a ⇥ used to do something or could be made to: the room
// alone, one conversation beside it, three at both sides of the takeover width,
// the room holding the keys with conversations open, and a card in the pane.
func tabHere(t *testing.T) map[string]App {
	t.Helper()
	room := func() App { return newRoomApp(t).withSize(200, 40).withAgents("sydney", "john") }
	card := room().openDMWith("s1", "sydney").applyFrame(rpcEvent("s1", &core.Event{
		Kind: core.KindPermissionRequest, RequestID: "r1",
		Tool: &core.ToolCall{Name: "Bash", Display: "rm -rf build/"},
	}))
	return map[string]App{
		"the room alone":                  room(),
		"one conversation beside it":      room().openDMWith("s1", "sydney"),
		"two that lost their pane, 200":   openThree(t, 200),
		"two that lost their pane, 110":   openThree(t, 110),
		"three columns, 200 wide":         columnsOfThree(t, 200),
		"three columns, 110 wide":         columnsOfThree(t, 110),
		"the room, three columns":         columnsOfThree(t, 200).refocus(""),
		"the room, three columns at 110":  columnsOfThree(t, 110).refocus(""),
		"a card in the conversation pane": card,
	}
}

// tabState is what a key that does something else - walks the roster,
// toggles the sidebar or the board, opens a finder or a picker - would change
// without moving a pane or the draft.
type tabState struct {
	roster   Roster
	layout   Layout
	board    Board
	search   SideSearch
	jumpOpen bool
	rewind   bool
	picker   bool
}

func stateTabMustNotTouch(a App) tabState {
	return tabState{a.roster, a.layout, a.board, a.sideSearch, a.jumpPicker.Open(), a.rewind.Open(), a.picker.Open()}
}

// ⇥ changes no focus, no pane, no draft, no roster, sidebar, board or picker and
// says nothing, over every draft that is not a word being completed - the empty
// one included. The key is also *taken* and writes no command: left to fall
// through it would reach the composer, whose text area happens to ignore it today.
//
// Mutation check: making the case move a pane (`a.movePane(Right)`) fails every
// layout with a second pane or none; walking the roster (`a.pickAgent(1)`),
// toggling the sidebar (`a.toggleRoster()`) or opening the finder
// (`a.openJump("")`) fails on the state compared.
func TestTabChangesNothingOutsideACompletion(t *testing.T) {
	for where, base := range tabHere(t) {
		for _, draft := range []string{"", "plain text", "see you at 5", "/zzz"} {
			a := base
			if draft != "" {
				a = a.withDraft(draft)
			}
			focus, panes := a.focus, slices.Clone(a.grid.Panes())
			value := a.composer().Value()
			state := stateTabMustNotTouch(a)
			seen, _ := notice.Latest()

			_, cmd, handled := a.key(tea.KeyMsg{Type: tea.KeyTab})
			if !handled {
				t.Errorf("%s, draft %q: ⇥ was not taken, so it reaches the composer", where, draft)
			}
			if cmd != nil {
				t.Errorf("%s, draft %q: ⇥ wrote a command: it does nothing", where, draft)
			}
			for press := 1; press <= 4; press++ {
				a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyTab})
				if a.focus != focus {
					t.Fatalf("%s, draft %q: press %d of ⇥ moved the keys from %q to %q", where, draft, press, focus, a.focus)
				}
				if !slices.Equal(a.grid.Panes(), panes) {
					t.Fatalf("%s, draft %q: press %d of ⇥ moved the panes from %v to %v", where, draft, press, panes, a.grid.Panes())
				}
				if got := a.composer().Value(); got != value {
					t.Fatalf("%s, draft %q: press %d of ⇥ changed the draft from %q to %q", where, draft, press, value, got)
				}
				if got := stateTabMustNotTouch(a); !reflect.DeepEqual(got, state) {
					t.Fatalf("%s, draft %q: press %d of ⇥ changed the roster, layout, board, search bar or an open picker", where, draft, press)
				}
			}
			if now, _ := notice.Latest(); now.Seq != seen.Seq {
				t.Errorf("%s, draft %q: ⇥ reported %q; a key that does nothing says nothing", where, draft, now.Text)
			}
		}
	}
}

// ⇥ over a word with a menu still takes the highlighted offer, in the room and in
// a conversation: the swallow above must not reach it.
func TestTabStillCompletesAWordBeingTyped(t *testing.T) {
	for where, a := range map[string]App{
		"the room":         newRoomApp(t).withSize(200, 40).withAgents("sydney", "john"),
		"a conversation":   newRoomApp(t).withSize(200, 40).withAgents("sydney", "john").openDMWith("s1", "sydney"),
		"a narrow window":  openThree(t, 110),
		"another's menu":   openThree(t, 200),
		"the room, others": openThree(t, 200).refocus(""),
	} {
		a = a.withDraft("/res")
		if !a.completionUp() {
			t.Fatalf("%s: /res built no menu, so this test starts from the wrong place", where)
		}
		focus := a.focus
		a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyTab})
		if got := a.composer().Value(); got != resumeVerb+" " {
			t.Errorf("%s: ⇥ over /res left the draft %q, want %q", where, got, resumeVerb+" ")
		}
		if a.focus != focus {
			t.Errorf("%s: completing moved the keys from %q to %q", where, focus, a.focus)
		}
	}
}

// ⇧←→ step between neighbouring panes. They walk the grid's columns, so at a
// width that draws one column they still reach the others, the window sliding to
// whichever holds the keys, and they stop at the ends rather than wrapping.
//
// Mutation check: refusing a column the window is not drawing in movePane fails
// the 110-column half.
func TestShiftArrowsReachEveryColumnAtEveryWidth(t *testing.T) {
	for _, width := range []int{200, 110} {
		a := columnsOfThree(t, width)
		if got := a.grid.Panes(); !slices.Equal(got, []string{"", "s1", "s2", "s3"}) {
			t.Fatalf("%d wide: the grid is %v, so this test starts from the wrong place", width, got)
		}
		for _, step := range []struct {
			key  tea.KeyType
			want string
		}{
			{tea.KeyShiftLeft, "s2"}, {tea.KeyShiftLeft, "s1"}, {tea.KeyShiftLeft, ""},
			{tea.KeyShiftLeft, ""}, // the room is the left end: no wrap
			{tea.KeyShiftRight, "s1"}, {tea.KeyShiftRight, "s2"}, {tea.KeyShiftRight, "s3"},
			{tea.KeyShiftRight, "s3"}, // the right end
		} {
			a, _ = pressKey(a, tea.KeyMsg{Type: step.key})
			if a.focus != step.want {
				t.Fatalf("%d wide: the keys are on %q after the move, want %q", width, a.focus, step.want)
			}
			if !slices.Contains(a.drawn(), a.focus) && a.focus != "" {
				t.Fatalf("%d wide: the keys went to %q, which is not drawn", width, a.focus)
			}
		}
	}
}

// With ⇥ gone a conversation that lost its pane (⌃D put another in its place) is
// reached by the finder, a click or the roster cursor, and it comes back as the
// disk holds it.
func TestAConversationThatLostItsPaneComesBackByTheFinderOrAClick(t *testing.T) {
	var onDisk []core.Event
	displaced := func() App {
		a := fleetApp(t, 200, 40, 4)
		a = a.openDMWith("s1", "agent01")
		a = said(a, "s1", "the first thing agent one said")
		onDisk = heldEvents(a, "s1")
		// A block only the disk holds: the room's seed of agent one's turns has no
		// thoughts, so what a reopened pane draws of this is the read's alone.
		onDisk = append(onDisk, core.Event{Kind: core.KindThinking, SessionID: "s1", MessageID: "rec-thought", Text: "a thought only the disk holds"})
		a = a.openDMWith("s2", "agent02") // s2 takes s1's pane: s1 is let go with it
		if a.grid.Has("s1") {
			t.Fatal("s1 still has a pane after s2 took its slot, so this test starts from the wrong place")
		}
		if _, held := a.dms["s1"]; held {
			t.Fatal("s1's conversation is still held after it lost its pane")
		}
		return a
	}
	read := func(a App) App {
		if dmHolds(t, a, "s1", "a thought only the disk holds") {
			t.Fatal("the pane drew what only the disk holds before the read answered")
		}
		return a.apply(historyReply("s1", false, onDisk...))
	}

	t.Run("the finder", func(t *testing.T) {
		a := jumpTyped(jumpOpened(t, displaced()), "agent01")
		a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
		if a.focus != "s1" || !a.grid.Has("s1") {
			t.Fatalf("⌃F then ↵ left the keys on %q and s1 in the grid: %v", a.focus, a.grid.Panes())
		}
		if !dmHolds(t, read(a), "s1", "a thought only the disk holds") {
			t.Error("the conversation came back without what the disk held")
		}
	})
	t.Run("a click on its row", func(t *testing.T) {
		a := clickAgent(t, displaced(), "s1")
		if a.focus != "s1" || !a.grid.Has("s1") {
			t.Fatalf("a click left the keys on %q and s1 in the grid: %v", a.focus, a.grid.Panes())
		}
		if !dmHolds(t, read(a), "s1", "a thought only the disk holds") {
			t.Error("the conversation came back without what the disk held")
		}
	})
	t.Run("the roster cursor and ⌃D", func(t *testing.T) {
		a := displaced()
		a.roster = Roster{Selected: "s1"}
		a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlD})
		if a.focus != "s1" || !a.grid.Has("s1") {
			t.Fatalf("⌃D with the cursor on s1 left the keys on %q and s1 in the grid: %v", a.focus, a.grid.Panes())
		}
	})
}

// dmHolds reports whether the conversation's transcript has a line with text.
func dmHolds(t *testing.T, a App, id, text string) bool {
	t.Helper()
	for _, line := range dmLines(t, a, id) {
		if strings.Contains(stripANSI(line), text) {
			return true
		}
	}
	return false
}
