package ui

// Where a reader is in a conversation, as an event rather than a line: a line is
// renumbered by every re-wrap and every page of history laid above it, an event
// is what the reader was reading.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// numbered is n assistant events of a few rows each, "turn 0" .. "turn n-1".
func numbered(n int) []core.Event {
	out := make([]core.Event, n)
	for i := range out {
		out[i] = core.Event{
			Kind: core.KindAssistantText, SessionID: "s1", MessageID: fmt.Sprintf("rec-%d", i),
			Text: fmt.Sprintf("turn %d\n\nsecond paragraph of turn %d\n\nthird paragraph of turn %d", i, i, i),
		}
	}
	return out
}

func foldedDM(n int) DM {
	d := NewDM("s1", "alex").SetSize(60, 16)
	for _, ev := range numbered(n) {
		d = d.Append(ev)
	}
	return d
}

func TestTheEventUnderTheTopRowIsTheOneItsBlockBeganWith(t *testing.T) {
	d := foldedDM(40)
	for _, up := range []int{0, 7, 31, 90} {
		scrolled := d.ScrollUp(up)
		idx, into, ok := scrolled.readerAt()
		if !ok {
			t.Fatalf("no event under the top row after scrolling %d up", up)
		}
		want := fmt.Sprintf("turn %d", idx)
		if text := stripANSI(scrolled.tr.lines.at(scrolled.tr.scroll)); !strings.Contains(text, want) && !strings.Contains(text, fmt.Sprintf("of turn %d", idx)) && text != "" {
			t.Errorf("scrolled %d up the top row reads %q but the reader says event %d (into %d)", up, text, idx, into)
		}
	}
}

func TestAReaderIsPutBackOnTheEventTheyWereReading(t *testing.T) {
	d := foldedDM(60).ScrollUp(53)
	idx, into, ok := d.readerAt()
	if !ok {
		t.Fatal("no reader position")
	}
	before := d.tr.scroll

	back := d.ScrollUp(-1000).scrolledToEvent(idx, into)

	if back.tr.scroll != before {
		t.Errorf("the reader came back to line %d, was on %d: the same event, the same rows into it", back.tr.scroll, before)
	}
}

// The numbering a retention cut or a prepended page changes is not what the
// reader's place is made of.
func TestAReadersEventSurvivesWhatRenumbersTheLines(t *testing.T) {
	d := foldedDM(40).ScrollUp(60)
	idx, into, _ := d.readerAt()
	text := stripANSI(d.tr.lines.at(d.tr.scroll))

	// Twenty earlier events laid above: every event index and every line moves.
	older := numbered(20)
	for i := range older {
		older[i].MessageID = fmt.Sprintf("old-%d", i)
		older[i].Text = fmt.Sprintf("older turn %d", i)
	}
	prepended := d.Before(older)
	moved := prepended.scrolledToEvent(idx+len(older), into)

	if got := stripANSI(moved.tr.lines.at(moved.tr.scroll)); got != text {
		t.Errorf("after the page landed above, the top row reads %q, want %q: the reader's event is idx + len(page)", got, text)
	}
}

func TestAnEventThatDrewNothingIsFoundAtTheNextOneThatDid(t *testing.T) {
	d := NewDM("s1", "alex").SetSize(60, 16)
	for _, ev := range numbered(3) {
		d = d.Append(ev)
	}
	d = d.Append(core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: ""}) // renders nothing, stores nothing
	d = d.Append(core.Event{Kind: core.KindAssistantText, SessionID: "s1", MessageID: "rec-3", Text: "turn 3"})

	line, ok := d.tr.lineOf(3)

	if !ok {
		t.Fatal("no line for event 3")
	}
	if got := stripANSI(d.tr.lines.at(line)); !strings.Contains(got, "turn 3") {
		t.Errorf("event 3 starts on %q", got)
	}
}
