package ui

// A draft put in the box in place of the one there - a recalled prompt, an accepted
// completion, a rewound turn's words - is drawn over its caret, which WithDraft puts at its
// end. The view used to be left at the top (SetValue resets it), and main chat hid that by
// re-laying itself every frame; once it does not, the box is the only thing that can settle.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// drawnTail is the draft rows c.View(width) draws, as text.
func drawnTail(c Composer, width int) []string {
	var rows []string
	for _, row := range strings.Split(ansi.Strip(c.View(width)), "\n") {
		if strings.HasPrefix(row, "│") && strings.HasSuffix(row, "│") {
			rows = append(rows, strings.TrimSpace(strings.Trim(row, "│> ")))
		}
	}
	return rows
}

// A box already at its bound, handed a longer draft, draws the end of it: the caret is there.
func TestWithDraftDrawsTheDraftOverItsCaret(t *testing.T) {
	c := NewComposer().SetWidth(40).WithMaxRows(5).WithDraft(tallDraft(12)).fit().reposition()
	if rows := drawnTail(c, 40); rows[len(rows)-1] != "line 11" {
		t.Fatalf("the fixture's box draws %q, want its draft's end first", rows)
	}

	c = c.WithDraft(tallDraft(30))
	rows := drawnTail(c, 40)
	if got := rows[len(rows)-1]; got != "line 29" {
		t.Errorf("a draft put over another one draws %q, want its end (line 29) on the last row: the view was left at the draft's top", rows)
	}
}

// ... and an emptied box draws nothing of the draft it held, which is the other thing a
// reset view has to be.
func TestResetDrawsAnEmptyBox(t *testing.T) {
	c := NewComposer().SetWidth(40).WithMaxRows(5).WithDraft(tallDraft(30)).fit().reposition().Reset()
	for _, row := range drawnTail(c, 40) {
		if row != "" {
			t.Errorf("a reset box draws %q", row)
		}
	}
}

// In a conversation, accepting a completion over a draft taller than its box is WithDraft too,
// and the box must still show the words just accepted: the mention is at the caret.
func TestAcceptingACompletionInALongDraftShowsTheMention(t *testing.T) {
	for _, conversation := range []bool{false, true} {
		a := newRoomApp(t).withSize(200, 40).withAgents("alex", "maya")
		id := ""
		if conversation {
			a = a.openRight("s1", "alex").withFocus("s1")
			id = "s1"
		}
		a = a.withDraft(tallDraft(14) + "\nsee @ma")
		if !a.completionUp() {
			t.Fatal("the fixture drew no menu, so this asserts nothing")
		}
		a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyTab})
		if got := a.composer().Value(); !strings.HasSuffix(got, "see @maya ") {
			t.Fatalf("⇥ left the draft ending %q, want the accepted mention", got[max(len(got)-20, 0):])
		}
		rows := boxText(t, a, id)
		if got := rows[len(rows)-1]; got != "see @maya" {
			t.Errorf("conversation=%v: the box draws %q, want the accepted mention on its last row", conversation, rows)
		}
	}
}

// A key in main chat settles the layout it grew the box to, as a conversation's does: the
// stored room is the one drawn, so a frame has no reason to lay it out again.
func TestAKeyThatGrewTheBoxLeavesMainChatLaidOutAsDrawn(t *testing.T) {
	a := newRoomApp(t).withSize(120, 40).withAgents("alex")
	a = a.withDraft(strings.Repeat("word ", 90)) // five rows
	if rows := a.room.Composer().ta.Height(); rows < 4 {
		t.Fatalf("the draft took %d rows, want it to have grown the box", rows)
	}
	if held, drawn := a.room.chrome, a.room.chromeHeight(); held != drawn {
		t.Errorf("main chat holds its layout at chrome %d but its box now draws chrome %d: every frame lays it out again", held, drawn)
	}
}

// A completion menu over a long draft in a short main chat is drawn. The room used to hold a
// layout from before the draft grew and lay it out again at the draw with the menu up, which
// gave the box the row the menu's gap drops and left the menu none: the offers were there and
// nothing showed them. The layout is settled on the key now, so the box keeps the rows it
// has and the menu has its own.
func TestAMenuOverALongDraftInAShortMainChatIsDrawn(t *testing.T) {
	for _, height := range []int{10, 13, 16} {
		a := newRoomApp(t).withSize(120, height).withAgents("alex", "adam")
		a.layout.ShowRoster = false
		a.focus = ""
		a = a.applyGeometry().withDraft(tallDraft(20) + " @a")
		if !a.completionUp() {
			t.Fatalf("height %d: the fixture drew no menu, so this asserts nothing", height)
		}
		if frame := ansi.Strip(a.View()); !strings.Contains(frame, "› @alex") {
			t.Errorf("height %d: the menu's first offer is not on screen:\n%s", height, frame)
		}
	}
}
