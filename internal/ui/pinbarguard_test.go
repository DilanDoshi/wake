package ui

// What the review's mutants showed the first tests left unsaid: where a click lands
// in every kind of pane, what a double-click may do, what the bar may take from a
// menu, a queue and a task board, and the numbers the layout is built on.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func markCell(row string) int { return ansi.StringWidth(row[:strings.LastIndex(row, pinDismissMark)]) }

// A double-click on a mark dismisses one pin: when the first click's pin goes, the
// strips below it move up under the pointer, and a second click there must not take
// down the one that moved in. Dismissal is fleet-wide and has no undo.
func TestADoubleClickOnAMarkDismissesOnePin(t *testing.T) {
	four := []rpc.Pin{pinOf(1, "s1", "one"), pinOf(2, "s2", "two"), pinOf(3, "s1", "three"), pinOf(4, "s2", "four")}
	a := pinRoomAt(t, 120, 40, four...)
	y, x := pinRowOf(t, a, "⚑ thea  two", pinDismissMark)

	first, cmd := click(a, x, y)
	if got := unpinFramesOf(t, first, cmd); len(got) != 1 || got[0].Text != "2" {
		t.Fatalf("the first click sent %+v, want pin 2", got)
	}
	moved := first.applyStatus(pinReport(four[0], four[2], four[3]))
	if _, cmd := click(moved, x, y); cmd != nil {
		t.Errorf("a second click in the same cell wrote %+v: it took down the pin that moved under the pointer", unpinFramesOf(t, moved, cmd))
	}
	later := moved
	later.clicks = clickRun{} // a click that is not part of a run still dismisses
	if _, cmd := click(later, x, y); cmd == nil {
		t.Error("a lone click on a mark did nothing")
	}
}

// Only the button that went down finishes the click.
func TestOnlyTheButtonThatWentDownFinishesAClickOnAPin(t *testing.T) {
	a := pinRoomAt(t, 120, 40, pinOf(1, "s1", "one"))
	y, x := pinRowOf(t, a, "⚑ sydney", pinDismissMark)
	held, _ := a.mouse(pressAt(x, y))
	_, cmd := held.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonRight, X: x, Y: y})
	if cmd != nil {
		t.Error("a right-button release dismissed a pin the left button was pressed on")
	}
	if _, cmd := held.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft, X: x, Y: y}); cmd == nil {
		t.Error("the left button's own release did not dismiss it")
	}
}

// The mark is the mark: a click on the last cells of a strip's note opens the note,
// and a note that is not cut has nothing to open.
func TestOnlyTheMarkDismissesAndAnUncutNoteOpensNothing(t *testing.T) {
	a := pinRoomAt(t, 120, 40, pinOf(1, "s1", strings.Repeat("a long note ", 30)), pinOf(2, "s2", "short"))
	y, x := pinRowOf(t, a, "⚑ sydney", pinDismissMark)

	opened, cmd := click(a, x-2, y) // the last cell of the strip's note
	if cmd != nil || !opened.pins.open[1] {
		t.Errorf("a click on the strip's last note cell: command %v, open %v: want it to open the note", cmd != nil, opened.pins.open[1])
	}
	if _, cmd := click(a, x, y); cmd == nil {
		t.Error("a click on the mark did not dismiss")
	}
	by, bx := pinRowOf(t, a, "│ short", "│")
	if nothing, cmd := click(a, bx-8, by); cmd != nil || len(nothing.pins.open) != 0 {
		t.Errorf("a click on a note that is not cut did something: command %v, open %v", cmd != nil, nothing.pins.open)
	}
}

// A mark is hit where it is drawn, in a chat with a queued line above the box, a team's
// chat, and a conversation with a queue, a working line or a task board above it: the
// offset the mouse reads is the one the pane drew.
func TestAMarkIsHitWhereItIsDrawnInEveryKindOfPane(t *testing.T) {
	status := &rpc.Status{Running: true, Teams: []string{"backend"}, Pins: []rpc.Pin{pinOf(1, "s1", "one"), pinOf(2, "s2", "two")},
		Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateWorking},
			{ID: "s2", Name: "alex", Team: "backend", State: rpc.StateWorking},
			{ID: "s6", Name: "manager", State: rpc.StateIdle},
		}}
	base := func() App { return queueRoom(t).withSize(200, 40).applyStatus(status) }
	cases := map[string]func() (App, string){
		"main chat": func() (App, string) { return base(), "" },
		"main chat with a queued line": func() (App, string) {
			a, _ := roomSends(t, base(), "@alex m1")
			return a, ""
		},
		"a team's chat": func() (App, string) {
			return base().openInNewPane(teamChatID("backend"), "backend"), teamChatID("backend")
		},
		"a conversation": func() (App, string) { return base().openDMWith("s2", "alex"), "s2" },
		"a conversation with a queue": func() (App, string) {
			m, _ := typeAndSubmit(base().openDMWith("s2", "alex"), "m1")
			m, _ = typeAndSubmit(m.(App), "m2")
			return m.(App), "s2"
		},
		"a conversation with a task board": func() (App, string) {
			return base().openDMWith("s2", "alex").observe("s2", taskCreate("do a thing", "Doing a thing")), "s2"
		},
	}
	for name, build := range cases {
		a, id := build()
		w, h, ok := a.paneSize(id)
		if !ok {
			t.Fatalf("%s: no pane %q", name, id)
		}
		var pane string
		if a.isRoom(id) {
			pane = a.roomPane(id, w, h)
		} else {
			pane = a.dmPane(id, w, h)
		}
		rows := strings.Split(ansi.Strip(pane), "\n")
		at := -1
		for i, row := range rows {
			if strings.Contains(row, "╭─ ⚑") && strings.Contains(row, pinDismissMark) {
				at = i
			}
		}
		if at < 0 {
			t.Fatalf("%s: no box in the pane:\n%s", name, strings.Join(rows, "\n"))
		}
		hit, ok := a.pinHitAt(id, at-a.transcriptRows(id, w, h), markCell(rows[at]))
		if !ok || !hit.dismiss || hit.agent != "s2" {
			t.Errorf("%s: a press on the mark drawn at row %d found %+v (ok %v), want a dismissal of alex's pin", name, at, hit, ok)
		}
	}
}

// What a press on a pin leaves behind: a highlight from before it is gone, and a
// press that only moved the keys to its pane does not also open the note.
func TestAPinPressClearsAHighlightAndAFocusingPressDoesNotOpen(t *testing.T) {
	a := pinRoomAt(t, 120, 40, pinOf(1, "s1", strings.Repeat("a long note ", 30)))
	y, _ := pinRowOf(t, a, "⚑ sydney", pinDismissMark)
	a.sel = selection{pane: "", anchor: point{line: 1, col: 2}, head: point{line: 1, col: 9}}
	pressed, _ := a.mouse(pressAt(20, y+1))
	if !pressed.sel.empty() {
		t.Errorf("a highlight survived a press on a pin: %+v", pressed.sel)
	}

	held := a
	held.pins.held = pinTarget{id: 1, agent: "s1", x: 3, y: 4, refocused: true}
	if got, _ := held.pinReleased(3, 4); got.pins.open[1] {
		t.Error("a click that only moved the keys to this pane opened the note")
	}
	held.pins.held.refocused = false
	if got, _ := held.pinReleased(3, 4); !got.pins.open[1] {
		t.Error("a click on the pane that already held the keys did not open the note")
	}
}

// What the memo is keyed on includes the agent's colour: two sets that differ in it
// are not one layout.
func TestTheBarsKeyChangesWithAnAgentsColour(t *testing.T) {
	a := pinRoom(t, pinOf(1, "s1", "x"))
	st := pinReport(pinOf(1, "s1", "x"))
	st.Sessions[0].Color = "blue"
	if a.pinsFor("").sig == a.applyStatus(st).pinsFor("").sig {
		t.Error("a recoloured agent's pin kept its key")
	}
}

// When the rows run short an older pin opened whole gives its rows back first, before
// any strip folds away and before the newest box loses a line.
func TestAnOpenedOlderPinClosesBeforeAnythingElseIsGivenUp(t *testing.T) {
	long := strings.Repeat("word ", 40)
	views := []pinView{
		{id: 1, agent: "s1", name: "a", text: long, open: true},
		{id: 2, agent: "s1", name: "b", text: "two"},
		{id: 3, agent: "s1", name: "c", text: "three"},
	}
	got := layoutPins(views, 60, 6)
	if len(got.parts) != 3 || got.parts[0].box || got.parts[1].box || !got.parts[2].box {
		t.Fatalf("with 6 rows the parts are %+v, want two strips and the newest box", got.parts)
	}
	if got.parts[0].id != 1 || len(got.rows) > 6 {
		t.Errorf("the opened pin did not stay (as a strip) or the layout overran: %d rows", len(got.rows))
	}
}

// The mockups' numbers, asserted as numbers: a closed box shows three lines of its
// note, and the bar takes no more than a third of a pane and never more than fourteen
// rows. (A test that compared a constant with itself would pass whatever it was set to.)
func TestTheBoxAndTheBarKeepTheirBounds(t *testing.T) {
	long := strings.Repeat("a note of some length ", 60)
	box := layoutPins([]pinView{{id: 1, agent: "s1", name: "a", text: long}}, 80, 40).rows
	if text := len(box) - 2; text != 3 {
		t.Errorf("a closed box of a long note shows %d lines, want 3", text)
	}
	for h := pinMinPane; h <= 120; h++ {
		if b := pinBudget(h); b < 3 || b > 14 || b > max(3, h/3) {
			t.Fatalf("pinBudget(%d) = %d, want 3 to 14 and at most a third of the pane", h, b)
		}
	}
	if got := pinBudget(120); got != 14 {
		t.Errorf("the tallest pane gives the bar %d rows, want 14", got)
	}
	if pinBudget(pinMinPane-1) != 0 {
		t.Error("a pane under the floor was given rows")
	}
}

// The bar yields to a menu: it takes only what the menu leaves, so the menu keeps
// the rows it needs.
func TestTheBarNeverTakesARowAMenuNeeds(t *testing.T) {
	menu := strings.Repeat("completion row\n", 5) + "completion row"
	pins := []rpc.Pin{pinOf(1, "s1", strings.Repeat("word ", 60)), pinOf(2, "s2", "two"), pinOf(3, "s1", "three")}
	for h := 11; h <= 30; h++ {
		a := pinRoom(t, pins...)
		r := a.roomFor("").WithMenu(menu).SetSize(100, h)
		room := r.height - r.composer.drawnRows(r.width) - r.aboveComposerExtra() - minTranscriptHeight
		if got, limit := len(r.pinBlock().rows), max(room-min(6, max(room, 0)), 0); got > limit {
			t.Errorf("chat h=%d: the bar took %d rows, leaving the menu fewer than it needs (limit %d)", h, got, limit)
		}
		d := a.openDMWith("s1", "sydney").dmFor("s1").WithMenu(menu).SetSize(100, h)
		box := d.composerRows()
		room = d.height - (box + d.beatBarRows() + d.checklistRows() + d.queuedRows()) - minTranscriptHeight
		if got, limit := len(d.pinBlockAt(box).rows), max(room-min(6, max(room, 0)), 0); got > limit {
			t.Errorf("conversation h=%d: the bar took %d rows, leaving the menu fewer than it needs (limit %d)", h, got, limit)
		}
	}
}

// A conversation's bar counts its queue, its working line and its task board: with
// all three up, in a narrow pane and a wide one, it is no taller than without the pins.
func TestAConversationsBarCountsItsQueueItsWorkingLineAndItsBoard(t *testing.T) {
	rows := func(s string) int { return strings.Count(s, "\n") + 1 }
	sessions := []rpc.SessionStatus{{ID: "s1", Name: "alex", State: rpc.StateWorking}}
	pins := []rpc.Pin{pinOf(1, "s1", strings.Repeat("word ", 80)), pinOf(2, "s1", "two"), pinOf(3, "s1", "three"), pinOf(4, "s1", "four"), pinOf(5, "s1", "five")}
	for _, w := range []int{24, 100} {
		for h := 8; h <= 40; h++ {
			build := func(withPins []rpc.Pin) string {
				a := queueN(t, 3, w, h).observe("s1", taskCreate("do a thing", "Doing a thing")).
					observe("s1", taskCreate("and another", "Doing another"))
				a = a.applyStatus(&rpc.Status{Running: true, Sessions: sessions, Pins: withPins})
				return a.dmFor("s1").View(w, h)
			}
			if got, limit := rows(build(pins)), max(h, rows(build(nil))); got > limit {
				t.Errorf("w=%d h=%d: a conversation with a bar drew %d rows, want at most %d", w, h, got, limit)
			}
		}
	}
}
