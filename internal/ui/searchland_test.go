package ui

// Opening a search hit lands on its message: the conversation's first read is the page
// around the message and not the newest page, and the pane is put on the message. What
// that pane holds is a window that does not reach the newest end, so it is detached, and
// the way back is the one every detached window has.

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// foundApp is two agents, a search that found rec-60 in sydney's conversation, and the box
// with its cursor on it.
func foundApp(t *testing.T) App {
	t.Helper()
	fresh(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney", "robin")
	a = a.openSearch("turn")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameSearchReply, RequestID: a.searchBox.Asked, Search: &rpc.SearchFrame{
		Hits: []rpc.SearchHit{searchHit("s1", "rec-60", "turn 60", time.Hour, [2]int{0, 4})}, Read: 2, Of: 2, Done: true,
	}})
	if len(a.searchBox.Hits) != 1 {
		t.Fatal("the answer was not folded")
	}
	return a
}

// landingReply is the page the daemon answers an around ask with.
func landingReply(id, record string, behind, more bool, events ...core.Event) rpc.Frame {
	f := historyReply(id, more, events...)
	f.RequestID, f.Behind = record, behind
	return f
}

func historyAsksIn(frames []rpc.Frame, id string) []rpc.Frame {
	var out []rpc.Frame
	for _, f := range frames {
		if f.Kind == rpc.FrameHistory && f.SessionID == id {
			out = append(out, f)
		}
	}
	return out
}

func TestEnterOpensTheAgentAndAsksForThePageAroundTheMessage(t *testing.T) {
	a := foundApp(t)

	a, cmd := pressKey(a, kmsg(tea.KeyEnter))

	if a.searchBox.Open() || !a.grid.Has("s1") || a.focus != "s1" {
		t.Fatalf("box up=%v, sydney on screen=%v, focus %q: ↵ should open her as a click on her row does", a.searchBox.Open(), a.grid.Has("s1"), a.focus)
	}
	asks := historyAsksIn(writtenFrames(t, a, cmd), "s1")
	if len(asks) != 1 || !asks[0].Around || asks[0].MessageID != "rec-60" || asks[0].RequestID != "rec-60" {
		t.Errorf("asked %+v, want one history ask around rec-60 under that request: not the newest page", asks)
	}
}

func TestTheAroundPageLandsOnTheMessageAndTheWindowIsDetached(t *testing.T) {
	a, _ := pressKey(foundApp(t), kmsg(tea.KeyEnter))

	a = a.apply(landingReply("s1", "rec-60", true, true, eventsBetween(0, 100)...))

	if got := topRecord(t, a); got != "rec-60" {
		t.Errorf("the top of the pane is %s, want rec-60: the reader came for that message", got)
	}
	d := a.dms["s1"]
	if !d.win.detached || !d.win.more {
		t.Errorf("detached=%v more=%v, want a window that does not reach the newest end and has older pages", d.win.detached, d.win.more)
	}
	if _, left := a.bookmarks["s1"]; left {
		t.Error("the landing is still waiting to be put back after it has been")
	}
}

func TestAPageThatReachesTheNewestEndIsNotDetached(t *testing.T) {
	a, _ := pressKey(foundApp(t), kmsg(tea.KeyEnter))

	a = a.apply(landingReply("s1", "rec-60", false, true, eventsBetween(0, 70)...))

	if a.dms["s1"].win.detached {
		t.Error("a page that ends where the transcript does is detached: live events would never fold into it")
	}
}

// A short page puts the window's bottom in view the moment it lands; the way back down is the
// reader's own move, and not the page arriving.
func TestALandingNearTheBottomOfItsPageDoesNotBounceToTheNewestPage(t *testing.T) {
	a, _ := pressKey(foundApp(t), kmsg(tea.KeyEnter))

	a = a.apply(landingReply("s1", "rec-60", true, false, eventsBetween(40, 64)...))

	if len(a.pendingHistory) != 0 || a.dms["s1"].events.count() == 0 {
		t.Fatalf("the window reloaded the newest page the moment it landed: pending %v, holding %d events", a.pendingHistory, a.dms["s1"].events.count())
	}
	if got := topRecord(t, a); got != "rec-60" && !a.dms["s1"].tr.atBottom() {
		t.Errorf("the pane is on %s", got)
	}
}

func TestScrollingDownFromALandingReadsTheNewestPage(t *testing.T) {
	a, _ := pressKey(foundApp(t), kmsg(tea.KeyEnter))
	a = a.apply(landingReply("s1", "rec-60", true, true, eventsBetween(0, 100)...))

	a = a.scrollPane("s1", -100_000) // down, to the bottom of what is held

	if _, again := a.askedHistory["s1"]; !again || len(a.pendingHistory) != 1 {
		t.Errorf("pending %v: a reader at the bottom of a detached window is taken back to the newest page", a.pendingHistory)
	}
}

func TestAPageThatLacksTheMessageSaysSoAndDoesNotSeekForIt(t *testing.T) {
	a, _ := pressKey(foundApp(t), kmsg(tea.KeyEnter))

	a = a.apply(landingReply("s1", "rec-60", false, true, eventsBetween(200, 260)...))

	if len(a.pendingOlder) != 0 || a.dms["s1"].win.seek.on {
		t.Errorf("older pages were asked for (%+v, seek %v): a page cut around a message holds it or it is not in the conversation", a.pendingOlder, a.dms["s1"].win.seek.on)
	}
	if _, left := a.bookmarks["s1"]; left {
		t.Error("the landing is still waiting for a message that is not there")
	}
	if n, ok := notice.Latest(); !ok || n.Text != searchMessageGone {
		t.Errorf("the notice is %q, want %q", n.Text, searchMessageGone)
	}
}

func TestAnEmptyPageForALandingSaysSoToo(t *testing.T) {
	a, _ := pressKey(foundApp(t), kmsg(tea.KeyEnter))

	a = a.apply(landingReply("s1", "rec-60", false, false))

	if n, ok := notice.Latest(); !ok || n.Text != searchMessageGone {
		t.Errorf("the notice is %q, want %q", n.Text, searchMessageGone)
	}
	if _, left := a.bookmarks["s1"]; left {
		t.Error("the landing is still waiting")
	}
}

// settledReading is readingApp with the ask that opened it already written.
func settledReading(t *testing.T, lo, hi int, more bool) App {
	t.Helper()
	a := readingApp(t, lo, hi, more)
	a, cmd := a.takeHistoryAsks()
	writtenFrames(t, a, cmd)
	return a
}

func TestAHeldConversationThatHoldsTheMessageIsOnlyScrolledToIt(t *testing.T) {
	a := settledReading(t, 0, 100, false).openSearch("turn")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameSearchReply, RequestID: a.searchBox.Asked, Search: &rpc.SearchFrame{
		Hits: []rpc.SearchHit{searchHit("s1", "rec-30", "turn 30", time.Hour)}, Done: true,
	}})

	a, cmd := pressKey(a, kmsg(tea.KeyEnter))

	if asks := historyAsksIn(writtenFrames(t, a, cmd), "s1"); len(asks) != 0 {
		t.Errorf("asked %+v for a message the pane already holds", asks)
	}
	if got := topRecord(t, a); got != "rec-30" {
		t.Errorf("the pane is on %s, want rec-30", got)
	}
}

func TestAHeldConversationThatLacksTheMessageIsReadAgainAroundIt(t *testing.T) {
	a := settledReading(t, 0, 100, false).withDraft("half a thought").openSearch("turn")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameSearchReply, RequestID: a.searchBox.Asked, Search: &rpc.SearchFrame{
		Hits: []rpc.SearchHit{searchHit("s1", "rec-9000", "turn 9000", time.Hour)}, Done: true,
	}})

	a, cmd := pressKey(a, kmsg(tea.KeyEnter))

	asks := historyAsksIn(writtenFrames(t, a, cmd), "s1")
	if len(asks) != 1 || !asks[0].Around || asks[0].MessageID != "rec-9000" {
		t.Errorf("asked %+v, want one ask around rec-9000", asks)
	}
	if got := a.dms["s1"].Composer().Value(); got != "half a thought" {
		t.Errorf("the draft is %q after the pane started over, want it kept", got)
	}
}

func TestACloseDConversationKeepsItsDraftThroughALanding(t *testing.T) {
	a := readingApp(t, 0, 5, false).withDraft("unsent words")
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW}) // the conversation is let go and its reader and draft kept

	a = a.openSearch("turn")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameSearchReply, RequestID: a.searchBox.Asked, Search: &rpc.SearchFrame{
		Hits: []rpc.SearchHit{searchHit("s1", "rec-60", "turn 60", time.Hour)}, Done: true,
	}})
	a, _ = pressKey(a, kmsg(tea.KeyEnter))

	if got := a.dms["s1"].Composer().Value(); got != "unsent words" {
		t.Errorf("the draft is %q, want it back: a search is a way to read, not a way to lose what was typed", got)
	}
	if b := a.bookmarks["s1"]; b.anchor != "rec-60" || !b.landing || b.draft != "unsent words" {
		t.Errorf("bookmark %+v, want a landing on rec-60 that keeps the draft", b)
	}
}
