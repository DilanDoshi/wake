package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

func stampDM(t *testing.T) DM {
	t.Helper()
	stampClock(t, stampAt)
	return NewDM("s1", "maya").SetSize(60, 30).withStamps(stampUTC)
}

func stampDMRows(d DM) []string { return strings.Split(ansi.Strip(d.View(60, 30)), "\n") }

// Your own turn's head wears the moment the conversation drew it; the agent's replies, which
// have no head, wear none.
func TestAConversationTurnHeadCarriesTheTime(t *testing.T) {
	d := stampDM(t).
		Append(core.Event{Kind: core.KindUserText, Text: "add rate limiting"}).
		Append(core.Event{Kind: core.KindAssistantText, Text: "Taking the middleware."})
	rows := stampDMRows(d)
	if got := stampRow(t, rows, "› you"); got != "› you · 2:14pm" {
		t.Fatalf("head = %q", got)
	}
	if got := stampRow(t, rows, "Taking the middleware."); strings.Contains(got, "·") {
		t.Fatalf("an agent reply carries a time: %q", got)
	}
}

// A turn the room routed here keeps its own head, and the time follows it.
func TestARoutedTurnHeadCarriesTheTime(t *testing.T) {
	d := stampDM(t).Append(core.Event{Kind: core.KindUserText, Text: "add rate limiting", FromRoom: true})
	if got := stampRow(t, stampDMRows(d), "› you"); got != "› you · from chat · 2:14pm" {
		t.Fatalf("head = %q", got)
	}
}

// Only a human's turn: the prompt an agent handed a subagent and a replayed
// record are not something that was typed now.
func TestOtherUserBlocksCarryNoTime(t *testing.T) {
	d := stampDM(t).
		Append(core.Event{Kind: core.KindUserText, Text: "check the rate limiter", Subagent: &core.Subagent{}}).
		Append(core.Event{Kind: core.KindUserText, Text: "a summary", Echoed: true})
	for _, word := range []string{"› prompt", "⟲ transcript"} {
		if got := stampRow(t, stampDMRows(d), word); strings.Contains(got, "·") {
			t.Errorf("%q carries a time: %q", word, got)
		}
	}
}

// What a live turn was stamped with stays its time through a re-wrap; a restored
// turn is the time Claude wrote it.
func TestAConversationKeepsEachTurnsOwnTime(t *testing.T) {
	d := stampDM(t).Append(core.Event{Kind: core.KindUserText, Text: "first"})
	clock = func() time.Time { return stampAt.Add(3 * time.Hour) }
	restored := core.Event{Kind: core.KindUserText, Text: "older", At: time.Date(2026, 12, 21, 8, 30, 0, 0, time.UTC)}
	d = d.Append(core.Event{Kind: core.KindUserText, Text: "second"}).Append(restored).SetSize(50, 30)
	got := ansi.Strip(strings.Join(strings.Split(ansi.Strip(d.View(50, 30)), "\n"), "\n"))
	for _, want := range []string{"› you · 2:14pm", "› you · 5:14pm", "› you · Mon 8:30am"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestAConversationDrawsNoTimeUntilItIsGivenTheSetting(t *testing.T) {
	stampClock(t, stampAt)
	d := NewDM("s1", "maya").SetSize(60, 30).Append(core.Event{Kind: core.KindUserText, Text: "hello"})
	if got := stampRow(t, stampDMRows(d), "› you"); got != "› you" {
		t.Fatalf("head = %q, want it bare", got)
	}
}

// A seeded turn (what the room remembers of this agent) is drawn at the time the
// room saw it, not the moment the conversation opened.
func TestARoomSeededTurnKeepsTheTimeTheRoomSawIt(t *testing.T) {
	stampClock(t, stampAt)
	r := NewRoom().SetSize(60, 30)
	r = r.appendLine(roomLine{ev: core.Event{Kind: core.KindUserText, Text: "hi maya"}, by: stampMaya, to: "s1"})
	clock = func() time.Time { return stampAt.Add(5 * time.Hour) }
	d := NewDM("s1", "maya").SetSize(60, 30).withStamps(stampUTC).withRoomSeed(r.turnsFor("s1"))
	if got := stampRow(t, stampDMRows(d), "› you"); got != "› you · from chat · 2:14pm" {
		t.Fatalf("head = %q, want the room's time, not the opening's", got)
	}
}

func TestFlippingTheTimeKeepsAConversationReadersPlace(t *testing.T) {
	d := stampDM(t).withStamps(stampStyle{})
	for range 20 {
		d = d.Append(core.Event{Kind: core.KindUserText, Text: "a turn"})
	}
	d = d.ScrollUp(25)
	if d.tr.atBottom() {
		t.Fatal("the reader never left the newest line, so this proves nothing")
	}
	scroll, rows := d.tr.scroll, d.tr.lines.len()
	on := d.withStamps(stampUTC)
	if on.tr.scroll != scroll || on.tr.lines.len() != rows || on.tr.atBottom() {
		t.Fatalf("turning times on moved the reader: scroll %d -> %d, rows %d -> %d", scroll, on.tr.scroll, rows, on.tr.lines.len())
	}
	if !strings.Contains(ansi.Strip(on.View(60, 30)), "› you · 2:14pm") {
		t.Fatalf("the rows on screen were not redrawn with the time:\n%s", ansi.Strip(on.View(60, 30)))
	}
	off := on.withStamps(stampStyle{})
	if off.tr.scroll != scroll || strings.Contains(ansi.Strip(off.View(60, 30)), "· 2:14pm") {
		t.Fatalf("turning them off left the time or moved the reader (scroll %d -> %d)", scroll, off.tr.scroll)
	}
}

// A turn that is only whitespace draws nothing - the pane drops it - and a time
// must not make it something: no row, and no lone stamp.
func TestABlankTurnDrawsNothingEvenWithTimesOn(t *testing.T) {
	d := stampDM(t)
	rows := d.tr.lines.len()
	d = d.Append(core.Event{Kind: core.KindUserText, Text: "   "})
	if d.tr.lines.len() != rows || strings.Contains(ansi.Strip(d.View(60, 30)), "· 2:14pm") {
		t.Fatalf("a blank turn drew rows (%d -> %d) or a stamp:\n%s", rows, d.tr.lines.len(), ansi.Strip(d.View(60, 30)))
	}
}

// The same setting again - a repeated /timestamps PT, whose zone is loaded anew each
// time - redraws nothing.
func TestTheSameSettingTwiceRedrawsNothing(t *testing.T) {
	one, _ := parseZone("PT")
	two, _ := parseZone("PT")
	if one.loc == two.loc {
		t.Fatal("two loads of one zone share a location, so this proves nothing about pointers")
	}
	stampClock(t, stampAt)
	room := NewRoom().SetSize(60, 30).withStamps(stampStyle{on: true, zone: one}).Append(stampSaid, stampMaya)
	if n := countRoomRenders(t, func() { _ = room.withStamps(stampStyle{on: true, zone: two}) }); n != 0 {
		t.Errorf("the room redrew %d times for a setting it already had", n)
	}
	dm := NewDM("s1", "maya").SetSize(60, 30).withStamps(stampStyle{on: true, zone: one}).Append(core.Event{Kind: core.KindUserText, Text: "hi"})
	if n := countRenders(t, func() { _ = dm.withStamps(stampStyle{on: true, zone: two}) }); n != 0 {
		t.Errorf("the conversation redrew %d times for a setting it already had", n)
	}
}
