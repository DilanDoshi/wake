package ui

// The search box: `/search` opens a box over the composer, what is typed in it is
// asked of the daemon once the typing pauses, and what comes back is the newest
// messages of every agent's conversation that hold the words. A modal filter box in
// the jump picker's shape; ↵ opens the cursored hit as a click on its agent does.

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func init() { searchSettle = time.Millisecond } // the pause a query waits for, compressed

// searchFleet is the room with three agents, s1 to s3.
func searchFleet(t testing.TB) App {
	t.Helper()
	return jumpApp(t, 140, 40, jumpSpec{name: "pay-ledger"}, jumpSpec{name: "web-blur"}, jumpSpec{name: "notes"})
}

func searchHit(session, record, snippet string, age time.Duration, spans ...[2]int) rpc.SearchHit {
	return rpc.SearchHit{
		SessionID: session, MessageID: record, Kind: core.KindAssistantText,
		At: time.Now().Add(-age), Snippet: snippet, Spans: spans,
	}
}

// searchOpened opens the box with /search and a query, the way a draft does.
func searchOpened(t testing.TB, a App, query string) (App, tea.Cmd) {
	t.Helper()
	a = a.withComposer(a.composer().WithDraft("/search " + query))
	a, cmd := pressKey(a, kmsg(tea.KeyEnter))
	if !a.searchBox.Open() {
		t.Fatalf("/search %s did not open the search box", query)
	}
	return a, cmd
}

// searchFrames is every search frame a command wrote.
func searchFrames(t *testing.T, a App, cmd tea.Cmd) []rpc.Frame {
	t.Helper()
	var out []rpc.Frame
	for _, f := range writtenFrames(t, a, cmd) {
		if f.Kind == rpc.FrameSearch {
			out = append(out, f)
		}
	}
	return out
}

// searchAnswered folds a reply to the search the box last asked.
func searchAnswered(a App, done bool, hits ...rpc.SearchHit) App {
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameSearchReply, RequestID: a.searchBox.Asked, Search: &rpc.SearchFrame{Hits: hits, Read: 1, Of: 3, Done: done}})
}

func TestBareSearchOpensTheBoxAndAsksNothing(t *testing.T) {
	a := searchFleet(t)
	a = a.withComposer(a.composer().WithDraft("/search"))

	a, cmd := pressKey(a, kmsg(tea.KeyEnter))

	if !a.searchBox.Open() || a.searchBox.Query != "" {
		t.Fatalf("box up=%v query %q, want it open and empty", a.searchBox.Open(), a.searchBox.Query)
	}
	if got := searchFrames(t, a, cmd); len(got) != 0 {
		t.Errorf("a bare /search asked %v, want nothing to search for", got)
	}
	if v := a.composer().Value(); v != "" {
		t.Errorf("the draft is %q after the command, want it cleared", v)
	}
}

func TestSearchWithWordsAsksAtOnce(t *testing.T) {
	a, cmd := searchOpened(t, searchFleet(t), "staging  deploy")

	got := searchFrames(t, a, cmd)

	if len(got) != 1 || got[0].Text != "staging deploy" || got[0].RequestID == "" || got[0].RequestID != a.searchBox.Asked {
		t.Errorf("asked %+v, want the words as typed, spaces normalised, under the request the box waits on", got)
	}
}

func TestOneLetterAsksNothingAndTwoAskAfterThePause(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "")
	a = jumpTyped(a, "d")
	if a.searchBox.Waiting {
		t.Error("one letter is waiting to be asked: nothing can be searched for on one")
	}

	a = jumpTyped(a, "e")
	if !a.searchBox.Waiting {
		t.Fatal("two letters are not waiting on the pause")
	}
	m, cmd := a.Update(searchSettledMsg{seq: a.searchBox.Seq})
	a = m.(App)

	if got := searchFrames(t, a, cmd); len(got) != 1 || got[0].Text != "de" {
		t.Errorf("after the pause asked %+v, want de", got)
	}
	if a.searchBox.Waiting {
		t.Error("still waiting after the ask")
	}
}

func TestATypingPauseThatIsNotTheLastAsksNothing(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "")
	a = jumpTyped(a, "de")
	stale := a.searchBox.Seq
	a = jumpTyped(a, "p")

	m, cmd := a.Update(searchSettledMsg{seq: stale})

	if got := searchFrames(t, m.(App), cmd); len(got) != 0 {
		t.Errorf("an earlier pause asked %+v: only the pause after the last key asks", got)
	}
}

func TestEditingTheQueryDropsTheHitsAndStopsTheReadAtOnce(t *testing.T) {
	a, cmd := searchOpened(t, searchFleet(t), "deploy")
	searchFrames(t, a, cmd)
	a = searchAnswered(a, false, searchHit("s1", "m1", "the deploy", time.Hour, [2]int{4, 10}))
	if len(a.searchBox.Hits) != 1 {
		t.Fatal("the reply was not folded")
	}

	a, cmd = pressKey(a, kmsg(tea.KeyBackspace))

	if len(a.searchBox.Hits) != 0 {
		t.Error("an edited query still shows the hits of the one before: ↵ could open a message that no longer matches")
	}
	if got := searchFrames(t, a, cmd); len(got) != 1 || got[0].Text != "" {
		t.Errorf("the first edit wrote %+v, want one frame with no text: the read for the old words must stop now, not at the pause", got)
	}
	a, cmd = pressKey(a, kmsg(tea.KeyBackspace))
	if got := searchFrames(t, a, cmd); len(got) != 0 {
		t.Errorf("a second edit wrote %+v, want nothing: no read is out to stop", got)
	}
}

func TestAQueryCutBelowAWordIsNeverAsked(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "de")
	for range 2 {
		a, _ = pressKey(a, kmsg(tea.KeyBackspace))
	}
	if a.searchBox.Waiting {
		t.Error("an empty query is waiting on a pause")
	}
	a = jumpTyped(a, "d")

	m, cmd := a.Update(searchSettledMsg{seq: a.searchBox.Seq})

	if got := searchFrames(t, m.(App), cmd); len(got) != 0 {
		t.Errorf("a one-letter query was asked: %+v", got)
	}
}

func TestARepliesForAnotherRequestIsIgnored(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")

	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameSearchReply, RequestID: "an-earlier-one", Search: &rpc.SearchFrame{Hits: []rpc.SearchHit{searchHit("s1", "m1", "x", 0)}, Done: true}})

	if len(a.searchBox.Hits) != 0 || a.searchBox.Done {
		t.Errorf("a reply to another search was folded: %+v", a.searchBox)
	}
}

func TestTheCursorStaysOnItsHitWhenNewerOnesArriveAbove(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")
	a = searchAnswered(a, false, searchHit("s1", "old", "an old deploy", 48*time.Hour))
	if a.searchBox.Cursor != hitKey(a.searchBox.Hits[0]) {
		t.Fatal("the cursor did not home on the first hit")
	}
	a, _ = pressKey(a, kmsg(tea.KeyDown)) // nothing below: stays

	a = searchAnswered(a, false,
		searchHit("s2", "new", "a new deploy", time.Minute),
		searchHit("s1", "old", "an old deploy", 48*time.Hour))

	if got := a.searchBox.Cursor; got != "s1:old" {
		t.Errorf("the cursor is on %q after a newer hit came above, want it left on s1:old: a snapshot must not move ↵ onto another message", got)
	}
}

func TestACursorWhoseHitHasGoneHomesOnTheFirst(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")
	a = searchAnswered(a, false, searchHit("s1", "a", "x deploy", time.Hour))
	a = searchAnswered(a, true, searchHit("s2", "b", "y deploy", time.Minute))

	if got := a.searchBox.Cursor; got != "s2:b" {
		t.Errorf("the cursor is %q, want s2:b: the hit it was on is not in the answer", got)
	}
}

func TestArrowsWalkTheHitsWithoutWrapping(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")
	a = searchAnswered(a, true,
		searchHit("s1", "a", "deploy a", time.Minute), searchHit("s2", "b", "deploy b", time.Hour), searchHit("s3", "c", "deploy c", 48*time.Hour))

	a, _ = pressKey(a, kmsg(tea.KeyUp))
	if a.searchBox.Cursor != "s1:a" {
		t.Errorf("↑ off the top moved the cursor to %q", a.searchBox.Cursor)
	}
	for range 5 {
		a, _ = pressKey(a, kmsg(tea.KeyDown))
	}
	if a.searchBox.Cursor != "s3:c" {
		t.Errorf("↓ past the end left the cursor on %q, want the last hit", a.searchBox.Cursor)
	}
}

func TestEscClosesTheBoxAndStopsTheReadItAsked(t *testing.T) {
	a, cmd := searchOpened(t, searchFleet(t), "deploy")
	searchFrames(t, a, cmd)

	a, cmd = pressKey(a, kmsg(tea.KeyEsc))

	if a.searchBox.Open() {
		t.Error("esc left the box open")
	}
	if got := searchFrames(t, a, cmd); len(got) != 1 || got[0].Text != "" {
		t.Errorf("closing wrote %+v, want one empty search: nothing may go on reading for a box that is gone", got)
	}
}

func TestClosingABoxThatAskedNothingWritesNothing(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "")

	a, cmd := pressKey(a, kmsg(tea.KeyEsc))

	if got := searchFrames(t, a, cmd); len(got) != 0 {
		t.Errorf("closing an unused box wrote %+v", got)
	}
}

func TestCtrlCClosesTheBoxAndParksNobody(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t).openDMWith("s2", "web-blur"), "") // an agent is in front of you

	a, cmd := pressKey(a, kmsg(tea.KeyCtrlC))

	if a.searchBox.Open() {
		t.Error("⌃C left the box open")
	}
	for _, f := range writtenFrames(t, a, cmd) {
		if f.Kind == rpc.FramePark {
			t.Errorf("⌃C in the search box wrote a park for %s: the habit that cancels a search must not park an agent", f.SessionID)
		}
	}
}

func TestEveryOtherKeyIsSwallowedWhileTheBoxIsUp(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "")
	a = a.withComposer(a.composer().WithDraft("hello"))

	a, _ = pressKey(a, kmsg(tea.KeyCtrlX))
	a, _ = pressKey(a, kmsg(tea.KeyTab))

	if !a.searchBox.Open() || a.composer().Value() != "hello" {
		t.Errorf("box up=%v draft %q: the box owns every key it does not name", a.searchBox.Open(), a.composer().Value())
	}
}

func TestAClosedFocusChangeClosesTheBox(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "")

	a = a.closeModalsExcept("s2")

	if a.searchBox.Open() {
		t.Error("the box stayed up over a pane that no longer holds the keys: it would read keys undrawn")
	}
}

func TestOpeningTheJumpBoxClosesTheSearchBoxAndTheOtherWayAround(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "")
	a = a.openJump("")
	if a.searchBox.Open() || !a.jumpPicker.Open() {
		t.Errorf("search up=%v jump up=%v after ⌃F, want one box at a time", a.searchBox.Open(), a.jumpPicker.Open())
	}
	a = a.openSearch("")
	if a.jumpPicker.Open() || !a.searchBox.Open() {
		t.Errorf("search up=%v jump up=%v after /search, want one box at a time", a.searchBox.Open(), a.jumpPicker.Open())
	}
}

func TestThePasteAndEditKeysWorkTheQueryAtTheCaret(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "")
	a = jumpTyped(a, "deploy")
	a, _ = pressKey(a, kmsg(tea.KeyLeft))
	a, _ = pressKey(a, kmsg(tea.KeyLeft))
	a = jumpTyped(a, "X")

	if a.searchBox.Query != "deplXoy" {
		t.Errorf("query %q, want deplXoy: edits land at the caret as the jump box's do", a.searchBox.Query)
	}
}

func TestAGapEndsTheSearchAsIncompleteRatherThanLeavingItReading(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")
	a = searchAnswered(a, false, searchHit("s1", "m", "a deploy", time.Hour))

	a = a.notedGap(3)

	if !a.searchBox.Done || !a.searchBox.Incomplete {
		t.Errorf("done=%v incomplete=%v after a gap, want a search that is over and says it may be short", a.searchBox.Done, a.searchBox.Incomplete)
	}
}

// The box is one height from the moment it opens, whatever it holds, so nothing above
// it or under it moves as the answer comes in.
func TestTheBoxKeepsItsHeightWhateverItHolds(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")
	room := 20
	height := func(a App) int { return lipgloss.Height(a.searchBoxView(100, room)) }
	want := height(a)

	states := map[string]App{}
	states["typing"] = jumpTyped(a, "x")
	states["no hits"] = searchAnswered(a, true)
	states["one hit"] = searchAnswered(a, false, searchHit("s1", "m", "a deploy", time.Hour, [2]int{2, 8}))
	var many []rpc.SearchHit
	for i := range 30 {
		many = append(many, searchHit("s1", fmt.Sprintf("m%d", i), "a deploy "+fmt.Sprint(i), time.Duration(i)*time.Minute))
	}
	states["thirty hits"] = searchAnswered(a, true, many...)

	for name, st := range states {
		if got := height(st); got != want {
			t.Errorf("%s: the box is %d rows, want %d like the empty one", name, got, want)
		}
	}
}

func TestARowShowsTheAgentWhenTheMessageWasAndTheWordsHighlighted(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")
	a = searchAnswered(a, true, searchHit("s2", "m", "rolled the staging deploy back", 3*time.Hour, [2]int{11, 18}))

	view := ansi.Strip(a.searchBoxView(100, 20))

	for _, want := range []string{"web-blur", "3h", "rolled the staging deploy back", "search conversations"} {
		if !strings.Contains(view, want) {
			t.Errorf("the box does not show %q:\n%s", want, view)
		}
	}
	forceColour(t) // go test is no terminal: without colour the marked words would draw as the rest
	marked := markedSnippet("rolled the staging deploy back", [][2]int{{11, 18}}, 80)
	if want := AccentStyle.Bold(true).Render("staging"); !strings.Contains(marked, want) {
		t.Errorf("the matched word is not drawn in the accent: %q", marked)
	}
	if strings.Contains(marked, AccentStyle.Bold(true).Render("rolled")) {
		t.Errorf("a word that did not match is marked as one: %q", marked)
	}
}

func TestALongSnippetIsCutToTheRowKeepingTheMatchInView(t *testing.T) {
	long := strings.Repeat("filler words go here ", 12) + "needle" + strings.Repeat(" and more filler", 12)
	start := strings.Index(long, "needle")
	a, _ := searchOpened(t, searchFleet(t), "needle")
	a = searchAnswered(a, true, searchHit("s1", "m", long, time.Hour, [2]int{start, start + 6}))

	for _, width := range []int{50, 80, 120} {
		view := ansi.Strip(a.searchBoxView(width, 20))
		if !strings.Contains(view, "needle") {
			t.Errorf("at width %d the matched word is cut away:\n%s", width, view)
		}
		for _, line := range strings.Split(view, "\n") {
			if w := ansi.StringWidth(line); w > width {
				t.Errorf("at width %d a row is %d cells wide: %q", width, w, line)
			}
		}
	}
}

func TestNoAgentOnTheRosterIsRefusedWithANotice(t *testing.T) {
	fresh(t)
	a := NewRoomApp(&recorder{}, Stream{}, nil).withSize(140, 40)
	a = a.withComposer(a.composer().WithDraft("/search deploy"))

	a, _ = pressKey(a, kmsg(tea.KeyEnter))

	if a.searchBox.Open() {
		t.Error("the box opened with nobody to search")
	}
}

func TestAHitOfAnAgentThatLeftTheFleetDrawsNoSessionIdAndRefusesToOpen(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")
	a = searchAnswered(a, true, searchHit("a0000000-0000-4000-8000-000000000009", "m", "a deploy", time.Hour))

	if view := ansi.Strip(a.searchBoxView(100, 20)); strings.Contains(view, "a0000000") || !strings.Contains(view, searchGoneName) {
		t.Errorf("the row names the agent by its id, or not at all:\n%s", view)
	}
	a, _ = pressKey(a, kmsg(tea.KeyEnter))
	if !a.searchBox.Open() {
		t.Error("↵ closed the box on an agent that is not there to open")
	}
}

func TestADaemonThatCannotSearchEndsTheBoxSayingSo(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")

	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameError, Text: `unknown frame kind "search"`})

	if !a.searchBox.Done || !a.searchBox.Refused {
		t.Errorf("done=%v refused=%v: a box that was asked of an older daemon would read for ever", a.searchBox.Done, a.searchBox.Refused)
	}
	if view := ansi.Strip(a.searchBoxView(100, 20)); !strings.Contains(view, searchRefusedWords) {
		t.Errorf("the box does not say why it found nothing:\n%s", view)
	}
}

func TestAnErrorAboutSomethingElseLeavesTheSearchReading(t *testing.T) {
	a, _ := searchOpened(t, searchFleet(t), "deploy")
	a = searchAnswered(a, false, searchHit("s1", "m", "a deploy", time.Hour))

	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameError, SessionID: "s2", Text: "spawn refused"})
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameError, Text: "something with no session"})

	if a.searchBox.Done || a.searchBox.Refused {
		t.Error("an error that is not the daemon refusing to search ended the search")
	}
}
