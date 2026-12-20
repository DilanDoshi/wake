package ui

// What the reviews of the closed-conversation reload found: an older ask that is
// never answered, a window that lets go of its newest end meeting writers that are
// not the live stream, the bookmark's smaller edges, and the rules the first tests
// named without holding.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// loadingApp is a window with its older page asked for and not yet answered.
func loadingApp(t *testing.T) App {
	t.Helper()
	a := readingApp(t, 400, 800, true).scrollPane("s1", 100_000)
	a.pendingOlder, a.pendingHistory = nil, nil // written by Update
	if a.dms["s1"].win.loading != "rec-400" {
		t.Fatalf("loading %q, so this tests nothing", a.dms["s1"].win.loading)
	}
	return a
}

func TestARefusedReadEndsTheLoadingRowAndTheNextScrollAsksAgain(t *testing.T) {
	a := loadingApp(t)

	a = a.apply(rpc.Frame{Kind: rpc.FrameError, SessionID: "s1", Text: "could not read that conversation's transcript"})

	if a.dms["s1"].win.loading != "" || strings.Contains(shown(a), dmLoadingOlder) {
		t.Error("the loading row outlived the refusal of its read")
	}
	a = a.scrollPane("s1", -3).scrollPane("s1", 100_000)
	if len(a.pendingOlder) != 1 {
		t.Errorf("asks %+v after another scroll to the top, want one", a.pendingOlder)
	}
}

func TestAReplyTheGapDroppedEndsTheLoadingRow(t *testing.T) {
	a := loadingApp(t)

	a = a.notedGap(5)

	if a.dms["s1"].win.loading != "" {
		t.Error("an older page asked for before a gap is still awaited: the reply was dropped with the gap")
	}
}

// A daemon from before pages answers the cursor with the newest page and no
// request id. That page is what the window already holds; what it must not do is
// leave the pane waiting.
func TestADaemonThatCannotPageLeavesNothingWaiting(t *testing.T) {
	a := loadingApp(t)

	a = a.apply(historyReply("s1", false, eventsBetween(400, 800)...))

	d := a.dms["s1"]
	if d.win.loading != "" || d.win.more || strings.Contains(shown(a), dmLoadingOlder) {
		t.Errorf("loading %q, more %v: the pane still waits for a page that this daemon cannot send", d.win.loading, d.win.more)
	}
	if d.events.count() != 400 {
		t.Errorf("the window holds %d events, want the 400 it had", d.events.count())
	}
}

func TestALandingPageLeavesNoHighlightOnRenumberedLines(t *testing.T) {
	a := loadingApp(t)
	a.sel, a.selecting = selection{pane: "s1", anchor: lineAt(3), head: lineAt(5)}, true
	a.clicks.kept = selection{pane: "s1", anchor: lineAt(2), head: lineAt(2)}

	a = a.apply(olderReply("s1", "rec-400", true, eventsBetween(0, 400)...))

	if a.sel.pane == "s1" || a.selecting || a.clicks.kept.pane == "s1" {
		t.Errorf("a selection %+v and a click %+v still name lines the page renumbered", a.sel, a.clicks.kept)
	}
}

func lineAt(n int) point { return point{line: n} }

// An older page of events that all draw nothing leaves the window as it was: the
// next ask reads before the page's own start, not the same page again.
func TestAPageThatDrewNothingIsNotReadAgain(t *testing.T) {
	a := loadingApp(t)
	blank := make([]core.Event, 0, 40)
	for _, ev := range eventsBetween(360, 400) {
		ev.Text = ""
		blank = append(blank, ev)
	}

	a = a.apply(olderReply("s1", "rec-400", true, blank...))

	if len(a.pendingOlder) != 1 || a.pendingOlder[0].before != "rec-360" {
		t.Fatalf("asks %+v, want one before the page's own start, rec-360", a.pendingOlder)
	}
	a.pendingOlder = nil
	a = a.apply(olderReply("s1", "rec-360", false, eventsBetween(0, 360)...))
	if got := a.dms["s1"].events.count(); got != 760 {
		t.Errorf("the window holds %d events after the page behind the blank one, want 760", got)
	}
}

// Writers that are not the live stream - a sent message, a bang's output, an
// answer - meet a window that is not holding its newest end.
func TestAWindowThatLetGoOfItsNewestEndTakesNothingAtItsOldEnd(t *testing.T) {
	a := detachedWindow(t)
	held := a.dms["s1"].events.count()

	d := a.dms["s1"].Append(core.Event{Kind: core.KindUserText, SessionID: "s1", Text: "typed far back"})

	if d.events.count() != held {
		t.Errorf("a local writer put an event under unrelated history: %d events, was %d", d.events.count(), held)
	}
}

func TestAMessageSentFromADetachedWindowStartsTheWindowOverWithItsEchoFirst(t *testing.T) {
	a := detachedWindow(t)
	a.pendingOlder, a.pendingHistory = nil, nil

	a = a.echoSent("s1", queuedMsg{id: "stamp-1", echo: "run the tests"})

	d := a.dms["s1"]
	if d.win.detached || d.events.count() != 1 || d.events.at(d.events.first()).Text != "run the tests" {
		t.Errorf("detached %v with %d events: want a fresh window holding only the echo", d.win.detached, d.events.count())
	}
	if len(a.pendingHistory) != 1 {
		t.Errorf("asks %v, want the newest page read again", a.pendingHistory)
	}
	a = a.apply(historyReply("s1", true, append(eventsBetween(5500, 5600), core.Event{
		Kind: core.KindUserText, SessionID: "s1", MessageID: "stamp-1", Text: "run the tests"})...))
	if n := strings.Count(strings.Join(dmLines(t, a, "s1"), "\n"), "run the tests"); n != 1 {
		t.Errorf("the message is drawn %d times once the read has landed", n)
	}
}

// The banner says the newest end is not held whatever the scroll.
func TestADetachedWindowSaysSoAtItsBottomRowToo(t *testing.T) {
	a := detachedWindow(t)
	d := a.dms["s1"].followed()

	out := stripANSI(d.View(d.width, d.height))

	if !strings.Contains(out, "newer messages not loaded") {
		t.Errorf("a detached window at its last row draws no banner:\n%s", out)
	}
}

func TestAClickOnADetachedWindowsBannerStartsItOver(t *testing.T) {
	a := detachedWindow(t)
	a.pendingOlder, a.pendingHistory = nil, nil
	a.sel = selection{pane: "s1", bannerHit: true}

	a = a.clickedTool()

	if a.dms["s1"].win.detached || len(a.pendingHistory) != 1 {
		t.Errorf("detached %v, asks %v: the click did not read the newest page again", a.dms["s1"].win.detached, a.pendingHistory)
	}
}

// The cut keeps the whole of a tool run: a call with no result on screen is a
// bullet that never settles.
func TestTheNewestEndIsCutBeforeAnEventOfNoToolCall(t *testing.T) {
	d := NewDM("s1", "alex")
	events := make([]core.Event, dmRetentionEvents+chunkSize/2)
	for i := range events {
		events[i] = core.Event{Kind: core.KindAssistantText, Text: "x"}
	}
	for i := dmRetentionEvents; i < dmRetentionEvents+4; i++ {
		events[i] = core.Event{Kind: core.KindToolUse, Tool: &core.ToolCall{ID: "t", Name: "Bash"}}
	}

	if cut := d.tipCut(events); cut != dmRetentionEvents+4 {
		t.Errorf("cut at %d, want %d: before the first event past the run, which has no tool call", cut, dmRetentionEvents+4)
	}
	for i := dmRetentionEvents; i < len(events); i++ {
		events[i] = core.Event{Kind: core.KindToolUse, Tool: &core.ToolCall{ID: "t", Name: "Bash"}}
	}
	if cut := d.tipCut(events); cut >= dmRetentionEvents || events[cut].Tool != nil {
		t.Errorf("cut at %d with a run past the bound: want an event of no tool call below it", cut)
	}
}

// A first read that lands after the retention has let events go would sit above
// a gap: it adds nothing.
func TestAFirstReadIsLeftOutOfAWindowThatHasAlreadyLetEventsGo(t *testing.T) {
	d := NewDM("s1", "alex").SetSize(80, 24)
	for _, ev := range eventsBetween(0, dmRetentionEvents+chunkSize+10) {
		d = d.Append(ev)
	}
	if !d.reclaimed() {
		t.Fatal("the retention did not run, so this tests nothing")
	}
	held := d.events.count()

	d = d.Before(eventsBetween(10_000, 10_010))

	if d.events.count() != held {
		t.Errorf("a read landed in a reclaimed window: %d events, was %d", d.events.count(), held)
	}
}

func TestLettingAConversationGoWithdrawsItsQueuedAsks(t *testing.T) {
	a := readingApp(t, 400, 800, true)
	a.pendingHistory = []string{"s1", "s2"}
	a.pendingOlder = []historyAsk{{id: "s1", before: "rec-400"}, {id: "s2", before: "rec-9"}}

	a = a.dropDM("s1", false)

	if len(a.pendingHistory) != 1 || a.pendingHistory[0] != "s2" || len(a.pendingOlder) != 1 || a.pendingOlder[0].id != "s2" {
		t.Errorf("asks %v and %v: want only the other conversation's left", a.pendingHistory, a.pendingOlder)
	}
}

// A place that is still being looked for is the place.
func TestLettingAConversationGoMidSeekKeepsTheOriginalPlace(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	want := bookmark{anchor: "rec-300", into: 2, readThrough: "rec-899"}
	a = a.withBookmark("s1", want).openDMWith("s1", "sydney")
	a = a.apply(historyReply("s1", true, eventsBetween(500, 900)...))
	if !a.dms["s1"].win.seek.on {
		t.Fatal("no seek is under way, so this tests nothing")
	}

	a = a.dropDM("s1", false)

	if got := a.bookmarks["s1"]; got.anchor != "rec-300" || got.into != 2 {
		t.Errorf("the bookmark is %+v, want the place being looked for", got)
	}
}

func TestAClearEndsAPlaceBeingLookedFor(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.withBookmark("s1", bookmark{anchor: "rec-300", readThrough: "rec-899"}).openDMWith("s1", "sydney")
	a = a.apply(historyReply("s1", true, eventsBetween(500, 900)...))

	a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &core.Event{Kind: core.KindSessionReset, SessionID: "s1"}})

	if _, kept := a.bookmarks["s1"]; kept || a.dms["s1"].win.seek.on {
		t.Error("a /clear left a place of the conversation it dropped to be looked for")
	}
}

func TestAPageForAConversationLetGoIsNoTilesTail(t *testing.T) {
	a := tiledBoardApp()
	a = a.withBoardDM("s1", NewDM("s1", "luca").Append(earlierSaid("a tile")))
	a.boardHistoryAsked = map[string]int{"s1": 1}

	a = a.apply(olderReply("s1", "rec-1", true, earlierSaid("an older page")))

	if n := a.boardDMs["s1"].events.count(); n != 1 {
		t.Errorf("an older page for a closed conversation reached a tile: %d events, want the 1 it had", n)
	}
}

// A draft with an image in it keeps the image: a chip with no bytes behind it
// would be sent as the words.
func TestAnImageDraftedAndNotSentSurvivesAClose(t *testing.T) {
	a := readingApp(t, 0, 5, false)
	c := a.dms["s1"].Composer().Attach(core.ImageBlock{MediaType: "image/png", Data: "iVBORw0KGgo="}).InsertText("look at this")
	a = a.withComposerFor("s1", c)
	if len(a.dms["s1"].Composer().Images()) != 1 {
		t.Fatal("the image is not attached, so this tests nothing")
	}

	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW})
	a = a.openDMWith("s1", "sydney")

	got := a.dms["s1"].Composer()
	if len(got.Images()) != 1 || !strings.Contains(got.Value(), "look at this") {
		t.Errorf("the draft came back as %q with %d images, want its words and its image", got.Value(), len(got.Images()))
	}
}

// A record that decodes to several events is one record to the rule, and a place
// in it is one of them.
func TestARuleGoesAfterTheWholeRecordTheReaderHadRead(t *testing.T) {
	b := bookmark{readThrough: "rec-2"}
	events := []core.Event{
		{MessageID: "rec-1"}, {MessageID: "rec-2"}, {MessageID: "rec-2"}, {MessageID: "rec-3"},
	}

	got := b.withRule(nil, events)

	if len(got) != 1 || got[0] != 3 {
		t.Errorf("the rule is above event %v, want 3: after both events of rec-2", got)
	}
}

func TestAPlaceInTheSecondEventOfARecordIsPutBackThere(t *testing.T) {
	d := NewDM("s1", "alex").SetSize(60, 12)
	for _, ev := range eventsBetween(0, 30) {
		d = d.Append(ev)
	}
	d = d.Append(core.Event{Kind: core.KindAssistantText, SessionID: "s1", MessageID: "rec-multi", Text: "first of the record"})
	d = d.Append(core.Event{Kind: core.KindAssistantText, SessionID: "s1", MessageID: "rec-multi", Text: "second of the record"})
	for _, ev := range eventsBetween(40, 70) {
		d = d.Append(ev)
	}
	at, ok := d.indexOfRecord("rec-multi")
	if !ok {
		t.Fatal("the record is not held")
	}
	if n := d.eventsOfRecordBefore(at + 1); n != 1 {
		t.Fatalf("the second event has %d of its record's events before it, want 1", n)
	}

	d = d.scrolledToEvent(at+1, 0)
	b := d.bookmark(false)

	if b.anchor != "rec-multi" || b.nth != 1 {
		t.Errorf("the bookmark is on %q event %d, want rec-multi's second", b.anchor, b.nth)
	}

	back, found := NewDM("s1", "alex").SetSize(60, 12).restoredFrom(d.events.slice(d.events.first(), d.events.len()), false, &b)

	got, _, ok := back.readerAt()
	if !found || !ok || back.events.at(got).Text != "second of the record" {
		t.Errorf("the reader came back on %q (found %v), want the record's second event", back.events.at(got).Text, found)
	}
}

// lineOf's forward step, on a map: an event that drew nothing is found at the next
// one that did.
func TestALineIsFoundForAnEventThatDrewNothingAtTheNextOneThatDid(t *testing.T) {
	tr := transcript{starts: map[int]int{4: 1, 9: 3, 15: 6}} // events 0, 2 and 5 began blocks

	if line, ok := tr.lineOf(1); !ok || line != 9 {
		t.Errorf("event 1 is at line %d (%v), want 9: the block of event 2", line, ok)
	}
	if line, ok := tr.lineOf(3); !ok || line != 15 {
		t.Errorf("event 3 is at line %d (%v), want 15: the block of event 5", line, ok)
	}
	if _, ok := tr.lineOf(6); ok {
		t.Error("an event past the last block was found a line")
	}
}

// The words of the two ways a place can be out of reach are not one sentence.
func TestAPlaceAClearMovedOnIsNotSaidToBeFurtherBack(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.withBookmark("s1", bookmark{anchor: "rec-gone", readThrough: "rec-9"}).openDMWith("s1", "sydney")

	a.apply(historyReply("s1", false, eventsBetween(0, 10)...))

	if n, _ := notice.Latest(); !strings.Contains(n.String(), "no longer in the transcript") || strings.Contains(n.String(), "further back") {
		t.Errorf("the notice says %q", n.String())
	}
}

// A seek that reads back to the transcript's start without finding the place says
// the place is gone, not that it is far.
func TestASeekThatReachesTheStartWithoutThePlaceSaysItIsGone(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.withBookmark("s1", bookmark{anchor: "rec-gone", readThrough: "rec-899"}).openDMWith("s1", "sydney")
	a = a.apply(historyReply("s1", true, eventsBetween(500, 900)...))
	if !a.dms["s1"].win.seek.on {
		t.Fatal("no seek is under way, so this tests nothing")
	}

	a = a.apply(olderReply("s1", "rec-500", false, eventsBetween(0, 500)...))

	if n, _ := notice.Latest(); !strings.Contains(n.String(), "no longer in the transcript") {
		t.Errorf("the notice says %q", n.String())
	}
}
