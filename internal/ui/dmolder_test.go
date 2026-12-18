package ui

// Scrollback that reaches the transcript's start: an older page read when the
// reader gets to the top, a window that lets its newest end go past its bound,
// and the way back down.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestReachingTheTopOfAWindowWithAnOlderPageAsksForItOnce(t *testing.T) {
	a := readingApp(t, 400, 800, true)

	a = a.scrollPane("s1", 100_000)

	if len(a.pendingOlder) != 1 || a.pendingOlder[0] != (historyAsk{id: "s1", before: "rec-400"}) {
		t.Fatalf("asks %+v, want one for the page before rec-400", a.pendingOlder)
	}
	if !strings.Contains(shown(a), dmLoadingOlder) {
		t.Errorf("the pane does not say it is loading:\n%s", shown(a))
	}
	a = a.scrollPane("s1", 100_000)
	a = a.scrollPane("s1", 100_000)
	if len(a.pendingOlder) != 1 {
		t.Errorf("%d asks after more scrolling at the top with one in flight, want still 1", len(a.pendingOlder))
	}
}

func TestAReaderBelowTheTopOrInAWindowWithNothingOlderAsksForNothing(t *testing.T) {
	a := readingApp(t, 400, 800, true).scrollPane("s1", 20)
	if len(a.pendingOlder) != 0 {
		t.Errorf("scrolling up 20 rows asked %+v", a.pendingOlder)
	}
	whole := readingApp(t, 0, 400, false).scrollPane("s1", 100_000)
	if len(whole.pendingOlder) != 0 {
		t.Errorf("the top of a conversation read from its start asked %+v", whole.pendingOlder)
	}
}

func TestTheOlderAskIsWrittenWithItsCursorAsTheMessageAndTheRequest(t *testing.T) {
	a := readingApp(t, 400, 800, true).scrollPane("s1", 100_000)

	a, cmd := a.takeHistoryAsks()
	runBatch(t, cmd)

	var got []rpc.Frame
	for _, f := range recorderOf(t, a).taken(t) {
		if f.Kind == rpc.FrameHistory && f.MessageID != "" {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].SessionID != "s1" || got[0].MessageID != "rec-400" || got[0].RequestID != "rec-400" {
		t.Errorf("wrote %+v, want one history ask before rec-400 whose request id is the cursor", got)
	}
}

func TestAnOlderPageLandsWithoutMovingTheReader(t *testing.T) {
	a := readingApp(t, 400, 800, true).scrollPane("s1", 100_000)
	was := topRecord(t, a)

	a = a.apply(olderReply("s1", "rec-400", true, eventsBetween(0, 400)...))

	if got := topRecord(t, a); got != was {
		t.Errorf("the reader was on %s and is on %s: the page landed above them and the view moved", was, got)
	}
	if a.dms["s1"].win.loading != "" || strings.Contains(shown(a), dmLoadingOlder) {
		t.Error("the loading row is still up after the page landed")
	}
	a = a.scrollPane("s1", 5)
	if topRecord(t, a) == was {
		t.Error("scrolling up after the page landed did not reach what it brought")
	}
}

// The start of the transcript is where the banner is, and it appears only there.
func TestTheBannerIsDrawnAtTheStartOfTheTranscriptAndNowhereElse(t *testing.T) {
	a := readingApp(t, 400, 800, true).scrollPane("s1", 100_000)
	a.pendingOlder = nil // written by Update, in a running window
	if lineWith(dmLines(t, a, "s1"), "Wake") >= 0 {
		t.Fatalf("the banner is drawn over a window that is not the start:\n%s", strings.Join(dmLines(t, a, "s1"), "\n"))
	}

	a = a.apply(olderReply("s1", "rec-400", false, eventsBetween(0, 400)...))
	a = a.scrollPane("s1", 100_000)

	if lineWith(dmLines(t, a, "s1"), "Wake") < 0 {
		t.Errorf("the start of the conversation draws no banner:\n%s", strings.Join(dmLines(t, a, "s1"), "\n"))
	}
	if a.pendingOlder != nil {
		t.Errorf("the start of the conversation asked %+v", a.pendingOlder)
	}
}

func TestAPageThatIsNotTheOneInFlightChangesNothing(t *testing.T) {
	a := readingApp(t, 400, 800, true).scrollPane("s1", 100_000)
	before := a.dms["s1"].events.count()

	a = a.apply(olderReply("s1", "rec-someone-elses", true, eventsBetween(0, 400)...))

	if got := a.dms["s1"].events.count(); got != before {
		t.Errorf("a page for another ask put %d events in", got-before)
	}
	if a.dms["s1"].win.loading != "rec-400" {
		t.Errorf("a stray page ended the ask in flight: loading %q", a.dms["s1"].win.loading)
	}
}

// What the retention reclaimed while the page was read would leave a gap.
func TestAPageThatWouldLandAboveAGapIsDroppedAndTheNextScrollAsksAgain(t *testing.T) {
	a := readingApp(t, 400, 800, true).scrollPane("s1", 100_000)
	d := *a.dms["s1"]
	d.events = d.events.trimBefore(d.events.first() + 50) // the oldest went to the retention
	a = a.withDM("s1", d)

	a = a.apply(olderReply("s1", "rec-400", true, eventsBetween(0, 400)...))

	if got := a.dms["s1"].events.count(); got != 350 {
		t.Errorf("the window holds %d events, want the 350 it had: the page would have sat above a gap", got)
	}
	if a.dms["s1"].win.loading != "" {
		t.Error("the ask is still in flight after its page was dropped")
	}
	a = a.scrollPane("s1", -100_000).scrollPane("s1", 100_000)
	if len(a.pendingOlder) == 0 || a.pendingOlder[len(a.pendingOlder)-1].before != "rec-450" {
		t.Errorf("asks %+v, want a fresh one before the new oldest, rec-450", a.pendingOlder)
	}
}

// What the retention lets go is on disk and scrolling to the top reads it back.
func TestWhatTheRetentionReclaimsCanBeReadBackFromTheTop(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.openDMWith("s1", "sydney")
	for _, ev := range eventsBetween(0, dmRetentionEvents+chunkSize+10) {
		f := rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &ev}
		a = a.apply(f)
	}
	if !a.dms["s1"].reclaimed() || !a.dms["s1"].win.more {
		t.Fatalf("reclaimed %v, more %v: the retention did not run, so this tests nothing", a.dms["s1"].reclaimed(), a.dms["s1"].win.more)
	}

	a = a.scrollPane("s1", 1_000_000)

	if len(a.pendingOlder) != 1 || a.pendingOlder[0].before != a.dms["s1"].oldestRecord() {
		t.Errorf("asks %+v, want one before the oldest the window holds", a.pendingOlder)
	}
}

// loadedDown is a window that has been scrolled up and fed older pages until its
// newest end went: records rec-lo .. rec-5899 read in, more behind them.
func detachedWindow(t *testing.T) App {
	t.Helper()
	a := readingApp(t, 3000, 5900, true) // 2,900 events held
	a = a.scrollPane("s1", 1_000_000)
	a = a.apply(olderReply("s1", "rec-3000", true, eventsBetween(2600, 3000)...)) // 3,300: past the bound
	if !a.dms["s1"].win.detached {
		t.Fatalf("a window holding %d events is not detached", a.dms["s1"].events.count())
	}
	return a
}

func TestAWindowPastItsBoundLetsTheNewestEndGoAndSaysSo(t *testing.T) {
	a := detachedWindow(t)

	d := a.dms["s1"]
	if d.events.count() > dmRetentionEvents {
		t.Errorf("the window holds %d events, past the bound of %d", d.events.count(), dmRetentionEvents)
	}
	if d.newestRecord() == "rec-5899" {
		t.Error("the newest end is still held")
	}
	if first := d.events.at(d.events.first()).MessageID; first != "rec-2600" {
		t.Errorf("the oldest held is %s, want the page's own first, rec-2600: it is the newest end that goes", first)
	}
	if !strings.Contains(shown(a), "newer messages not loaded") {
		t.Errorf("the pane does not say its newest end is not held:\n%s", shown(a))
	}
}

// The live conversation goes on being heard by everything but the window that
// is not holding it.
func TestADetachedWindowFoldsNothingLiveButTheRosterTheRoomAndTheCardsStillHearIt(t *testing.T) {
	a := detachedWindow(t)
	a, _ = a.resized(110, 40) // one column: the keys go to main chat and the conversation is off screen
	a = settle(a).refocus("")
	a.fleet = a.fleet.Focus("") // as a move to main chat does: nobody's conversation is being read
	held := a.dms["s1"].events.count()

	a = a.apply(identified(eventFrame("s1", "said while far back"), "rec-6000"))
	a = a.applyFrame(askFrame("s1", "r1"))

	if got := a.dms["s1"].events.count(); got != held {
		t.Errorf("a live event folded into a window that is not holding the newest end: %d events, was %d", got, held)
	}
	if ag, _ := a.fleet.Agent("s1"); ag.Unread == 0 {
		t.Error("the roster did not hear it")
	}
	if !strings.Contains(strings.Join(roomTexts(a), "\n"), "said while far back") {
		t.Error("main chat did not hear it")
	}
	if _, ok := a.cards.For("s1"); !ok {
		t.Error("the agent's ask was not kept for its card")
	}
}

func roomTexts(a App) []string {
	var out []string
	for i := a.room.tr.lines.first(); i < a.room.tr.lines.len(); i++ {
		out = append(out, stripANSI(a.room.tr.lines.at(i)))
	}
	return out
}

// A /clear still blanks it: what it holds is what the model dropped.
func TestAClearBlanksADetachedWindowAndReattachesIt(t *testing.T) {
	a := detachedWindow(t)

	a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &core.Event{Kind: core.KindSessionReset, SessionID: "s1"}})

	if d := a.dms["s1"]; d.events.count() != 0 || d.win.detached {
		t.Errorf("after a /clear the window holds %d events, detached %v", d.events.count(), d.win.detached)
	}
}

func TestScrollingDownToTheBottomOfADetachedWindowReadsTheNewestPageAgain(t *testing.T) {
	a := detachedWindow(t).withDraft("keep this")

	a = a.scrollPane("s1", -1_000_000)

	d := a.dms["s1"]
	if d.win.detached || d.events.count() != 0 {
		t.Errorf("detached %v with %d events: the window did not start over", d.win.detached, d.events.count())
	}
	if len(a.pendingHistory) != 1 || a.pendingHistory[0] != "s1" {
		t.Errorf("asks %v, want the first read again", a.pendingHistory)
	}
	a = a.apply(historyReply("s1", true, eventsBetween(5500, 6000)...)) // what arrived while it was far back is on disk
	if !a.dms["s1"].tr.atBottom() || !strings.Contains(shown(a), "turn 5999") {
		t.Errorf("the reader is not on the newest line, which holds what arrived meanwhile:\n%s", shown(a))
	}
	if got := a.dms["s1"].Composer().Value(); got != "keep this" {
		t.Errorf("the draft became %q", got)
	}
}

// A message sent from this window is echoed under the uuid it was stamped with,
// which is the uuid its record carries on disk: read back, it is one message.
func TestASentMessageIsHeldOnceWhenTheDiskReadCarriesItToo(t *testing.T) {
	a, f := sendTo(t, idleDM(t), "run the tests")
	if !echoedInDM(a, "s1", "run the tests") {
		t.Fatal("the message was not echoed, so this tests nothing")
	}
	disk := core.Event{Kind: core.KindUserText, SessionID: "s1", MessageID: f.MessageID, Text: "run the tests"}

	a = a.apply(historyReply("s1", false, earlierSaid("before it"), disk))

	if n := strings.Count(strings.Join(dmLines(t, a, "s1"), "\n"), "run the tests"); n != 1 {
		t.Errorf("the message is drawn %d times after the read", n)
	}
}

// A conversation that has run long enough for its retention to let the oldest go
// has no event-bearing block at its first line - that row is the separator the
// first kept block opens with - and the reader on the row above it is still on the
// first event. An older page must land there without moving them, and without
// the window mistaking itself for one that fell off the bottom.
func TestAnOlderPageLandsInAReclaimedWindowWithoutMovingTheReader(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.openDMWith("s1", "sydney")
	n := dmRetentionEvents + chunkSize + 10
	for _, ev := range eventsBetween(1000, 1000+n) {
		a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &ev})
	}
	if !a.dms["s1"].reclaimed() {
		t.Fatal("the retention did not run, so this tests nothing")
	}
	a = a.scrollPane("s1", 1_000_000)
	cursor := a.dms["s1"].oldestRecord()
	if len(a.pendingOlder) != 1 || a.pendingOlder[0].before != cursor {
		t.Fatalf("asks %+v, want one before %s", a.pendingOlder, cursor)
	}
	was := topRecord(t, a)
	if was != cursor {
		t.Fatalf("the reader is on %s at the top, want the oldest held, %s", was, cursor)
	}
	a.pendingOlder, a.pendingHistory = nil, nil // written by Update, in a running window

	a = a.apply(olderReply("s1", cursor, true, eventsBetween(600, 1000)...))

	if got := topRecord(t, a); got != was {
		t.Errorf("the reader was on %s and is on %s after the page landed", was, got)
	}
	if len(a.pendingHistory) != 0 {
		t.Errorf("the landing threw the window back to the newest page: %v", a.pendingHistory)
	}
}
