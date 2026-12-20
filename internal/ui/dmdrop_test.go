package ui

// A conversation is held only while it has a pane: ⌃W, or another conversation
// taking the pane, lets it go (owner's 2026-12-17 ruling), and what it leaves is
// where the reader was.

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// eventsBetween is records rec-lo .. rec-(hi-1), a line each, as a disk read of
// them is: every one with its uuid.
func eventsBetween(lo, hi int) []core.Event {
	out := make([]core.Event, 0, hi-lo)
	for i := lo; i < hi; i++ {
		out = append(out, core.Event{
			Kind: core.KindAssistantText, SessionID: "s1", MessageID: fmt.Sprintf("rec-%d", i),
			Text: fmt.Sprintf("turn %d", i),
		})
	}
	return out
}

// readingApp is sydney's conversation open at 200 columns with records
// rec-lo .. rec-(hi-1) read in, more saying whether older ones are on disk.
func readingApp(t *testing.T, lo, hi int, more bool) App {
	t.Helper()
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.openDMWith("s1", "sydney")
	return a.apply(historyReply("s1", more, eventsBetween(lo, hi)...))
}

// topRecord is the record under the top row of the pane.
func topRecord(t *testing.T, a App) string {
	t.Helper()
	d := a.dms["s1"]
	at, _, ok := d.readerAt()
	if !ok {
		t.Fatal("no reader position")
	}
	return d.recordAt(at)
}

// The one invariant: what is held has a pane. Checked after every step of a
// script that opens, closes, displaces, forks and quits.
func TestEveryConversationHeldHasAPaneInTheGrid(t *testing.T) {
	a := fleetApp(t, 200, 40, 5)
	check := func(step string) {
		t.Helper()
		for id := range a.dms {
			if !a.grid.Has(id) {
				t.Fatalf("after %s the window holds %s's conversation, which has no pane: %v", step, id, a.grid.Panes())
			}
		}
	}
	a = a.openDMWith("s1", "agent01")
	check("opening s1")
	a = a.openRight("s2", "agent02")
	check("⌃Y s2")
	a = a.openRight("s3", "agent03")
	check("⌃Y s3")
	a = a.openDMWith("s4", "agent04") // takes s3's pane
	check("⌃D s4 over s3")
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW})
	check("⌃W")
	a = a.openBelow("s5", "agent05")
	check("⌃B s5")
	a = a.forgetConversation("s2")
	check("a quit s2")
	a = a.openDMWith("s3", "agent03")
	check("⌃D s3")
	if len(a.dms) == 0 {
		t.Fatal("nothing is held, so the invariant was checked over nothing")
	}
}

func TestClosingAConversationHoldsNothingAndStillCountsWhatArrives(t *testing.T) {
	a := readingApp(t, 0, 5, false)

	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW})

	if a.dms["s1"] != nil {
		t.Fatal("⌃W left the conversation held")
	}
	if _, asked := a.askedHistory["s1"]; asked {
		t.Error("a closed conversation is still marked as asked about, so reopening it would ask nothing")
	}
	if b := a.bookmarks["s1"]; b.readThrough != "rec-4" {
		t.Errorf("the bookmark reads through %q, want the newest record the reader had, rec-4", b.readThrough)
	}
	late := identified(eventFrame("s1", "arrived while it was shut"), "rec-late")
	a = a.apply(late)
	if a.dms["s1"] != nil {
		t.Error("an event folded into a conversation that is shut")
	}
	if ag, _ := a.fleet.Agent("s1"); ag.Unread != 1 {
		t.Errorf("unread = %d, want 1: the roster hears an agent whose conversation is shut", ag.Unread)
	}
}

func TestAReaderComesBackToTheRecordTheyWereReadingAcrossAWidthChange(t *testing.T) {
	a := readingApp(t, 0, 200, false)
	a = a.scrollPane("s1", 90)
	want := topRecord(t, a)

	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW})
	a, _ = a.resized(150, 40)
	a = settle(a)
	a = reopenedWith(t, a, "s1", "sydney", false, eventsBetween(0, 200)...)

	if got := topRecord(t, a); got != want {
		t.Errorf("the reader came back to %s, want %s: the place is a record, not a line", got, want)
	}
	if _, kept := a.bookmarks["s1"]; kept {
		t.Error("the bookmark outlived the reopen that spent it")
	}
}

func TestAFollowingReaderReopensAtTheNewestLine(t *testing.T) {
	a := readingApp(t, 0, 200, false)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW})

	a = reopenedWith(t, a, "s1", "sydney", false, eventsBetween(0, 210)...)

	if !a.dms["s1"].tr.atBottom() {
		t.Error("a reader who was following the newest line did not reopen on it")
	}
}

func TestWhatWasTypedAndNotSentSurvivesAClose(t *testing.T) {
	a := readingApp(t, 0, 5, false).withDraft("a half-written reply")

	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW})
	a = a.openDMWith("s1", "sydney")

	if got := a.dms["s1"].Composer().Value(); got != "a half-written reply" {
		t.Errorf("the draft came back as %q", got)
	}
}

// The ask is the agent's, in its card; the conversation is only where it is drawn.
func TestAnAskPendingOnAClosedAgentIsStillThereWhenItsConversationReopens(t *testing.T) {
	a := readingApp(t, 0, 5, false)
	a = a.applyFrame(askFrame("s1", "r1"))
	if _, ok := a.cardOf("s1"); !ok {
		t.Fatal("the ask drew no card, so this tests nothing")
	}

	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW})
	if _, ok := a.cards.For("s1"); !ok {
		t.Fatal("closing the conversation lost the agent's ask")
	}
	a = reopenedWith(t, a, "s1", "sydney", false, eventsBetween(0, 5)...)

	if _, ok := a.cardOf("s1"); !ok || !strings.Contains(shown(a), "make test") {
		t.Errorf("the reopened conversation does not draw the ask:\n%s", shown(a))
	}
}

func TestAQuitConversationLeavesNoBookmark(t *testing.T) {
	a := readingApp(t, 0, 5, false)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW})
	if _, kept := a.bookmarks["s1"]; !kept {
		t.Fatal("closing left no bookmark, so this tests nothing")
	}

	a = a.forgetConversation("s1")

	if _, kept := a.bookmarks["s1"]; kept {
		t.Error("a quit agent's bookmark is still held")
	}
}

// A place older than the first page is looked for page by page, held unrendered,
// and found once: the pane draws the newest page meanwhile.
func TestAPlaceOlderThanTheFirstPageIsFoundByReadingOlderPages(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.withBookmark("s1", bookmark{anchor: "rec-300", readThrough: "rec-899"})
	a = a.openDMWith("s1", "sydney")

	a = a.apply(historyReply("s1", true, eventsBetween(500, 900)...))

	if !a.dms["s1"].win.seek.on || len(a.pendingOlder) != 1 || a.pendingOlder[0].before != "rec-500" {
		t.Fatalf("seek %+v, asks %+v: want a seek for rec-300 asking before rec-500", a.dms["s1"].win.seek, a.pendingOlder)
	}
	a = a.apply(olderReply("s1", "rec-500", true, eventsBetween(100, 500)...))

	if a.dms["s1"].win.seek.on || len(a.bookmarks) != 0 {
		t.Errorf("the place was found and the seek is still on: %+v, bookmarks %v", a.dms["s1"].win.seek, a.bookmarks)
	}
	if got := topRecord(t, a); got != "rec-300" {
		t.Errorf("the reader is on %s, want rec-300", got)
	}
	if !a.dms["s1"].win.more {
		t.Error("the window says nothing older remains though the page said more")
	}
}

func TestAPlaceTheTranscriptDoesNotHoldEndsTheSeekAtOnceAndSaysSo(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.withBookmark("s1", bookmark{anchor: "rec-from-before-a-clear", readThrough: "rec-9"})
	a = a.openDMWith("s1", "sydney")

	a = a.apply(historyReply("s1", false, eventsBetween(0, 10)...))

	if n, ok := notice.Latest(); !ok || !strings.Contains(n.String(), couldNotReturnGone) {
		t.Errorf("no notice that the place is gone: %v", n)
	}
	if len(a.pendingOlder) != 0 || len(a.bookmarks) != 0 {
		t.Errorf("a place that is not in the transcript still asks %v / holds %v", a.pendingOlder, a.bookmarks)
	}
}

// Bounded: pages are read until the window's own bound, and the place stays
// unfound rather than growing what is held.
func TestASeekStopsAtTheWindowsBound(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.withBookmark("s1", bookmark{anchor: "rec-far", readThrough: "rec-9999"})
	a = a.openDMWith("s1", "sydney")
	hi := 10_000
	a = a.apply(historyReply("s1", true, eventsBetween(hi-400, hi)...))
	pages := 0
	for len(a.pendingOlder) > 0 && pages < 20 {
		ask := a.pendingOlder[0]
		a.pendingOlder = nil
		hi -= 400
		a = a.apply(olderReply("s1", ask.before, true, eventsBetween(hi-400, hi)...))
		pages++
	}

	if len(a.pendingOlder) != 0 || a.dms["s1"].win.seek.on {
		t.Fatalf("the seek did not stop after %d pages", pages)
	}
	if held := a.dms["s1"].events.count(); held > dmRetentionEvents {
		t.Errorf("the window holds %d events after a seek, past the bound of %d", held, dmRetentionEvents)
	}
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.String(), couldNotReturnFar) {
		t.Errorf("no notice that the place is out of reach: %v", n)
	}
}
