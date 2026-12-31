package ui

// The pinned message bar: what a pane shows (scope), how it draws and what it
// costs a pane's rows, the sidebar's flag, `/unpin`, the click, the chat line and
// the strip's count for a pane too short to draw one.

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// channelSessions: s1 sydney and s2 thea are on backend, s3 delta on frontend, s4
// iris on no team, s5 the manager.
func pinReport(pins ...rpc.Pin) *rpc.Status {
	st := channelReport(channelSessions()...)
	st.Pins = pins
	return st
}

func pinOf(id uint64, session, text string) rpc.Pin {
	return rpc.Pin{ID: id, SessionID: session, Text: text}
}

// pinRoom is main chat over channelSessions with pins in its first report, which
// is the baseline: nothing in it is told to the chats as news.
func pinRoom(t *testing.T, pins ...rpc.Pin) App { return pinRoomAt(t, 200, 40, pins...) }

func pinRoomAt(t *testing.T, w, h int, pins ...rpc.Pin) App {
	t.Helper()
	return newRoomApp(t).withSize(w, h).applyStatus(pinReport(pins...))
}

func plain(rows string) string { return ansi.Strip(rows) }

// mainChat, a team's chat and a conversation each show the pins of the agents
// whose words they would draw, and only those.
func TestEachPaneShowsTheNotesOfTheAgentsItShows(t *testing.T) {
	a := pinRoom(t,
		pinOf(1, "s1", "sydney's note"), pinOf(2, "s2", "thea's note"),
		pinOf(3, "s3", "delta's note"), pinOf(4, "s4", "iris's note"))
	notes := func(set pinSet) string {
		var got []string
		for _, v := range set.views {
			got = append(got, v.text)
		}
		return strings.Join(got, "|")
	}
	if got, want := notes(a.pinsFor("")), "sydney's note|thea's note|delta's note|iris's note"; got != want {
		t.Errorf("main chat shows %q, want every agent's: %q", got, want)
	}
	a = a.openInNewPane(teamChatID("backend"), "backend")
	if got, want := notes(a.pinsFor(teamChatID("backend"))), "sydney's note|thea's note"; got != want {
		t.Errorf("the backend chat shows %q, want its members': %q", got, want)
	}
	a = a.openDMWith("s3", "delta")
	if got, want := notes(a.pinsFor("s3")), "delta's note"; got != want {
		t.Errorf("delta's conversation shows %q, want delta's alone", got)
	}
	if got := notes(a.pinsFor("s4")); got != "iris's note" {
		t.Errorf("a conversation shows %q for iris, want her own", got)
	}
}

// A channel (`main chat / backend`) and a lone @name narrow main chat's pins the
// way they narrow its lines: the predicate is the room's own.
func TestAChannelAndALoneMentionNarrowThePinsAsTheyNarrowTheLines(t *testing.T) {
	a := pinRoom(t, pinOf(1, "s1", "sydney's note"), pinOf(2, "s3", "delta's note"))
	a.room = a.room.WithChannel("backend", a.fleet.channelKey("backend"))
	if got := a.pinsFor("").views; len(got) != 1 || got[0].agent != "s1" {
		t.Errorf("the backend channel shows %+v, want sydney's alone", got)
	}
}

func TestNothingPinnedIsNoWorkAndNoRows(t *testing.T) {
	a := channelRoom(t)
	if set := a.pinsFor(""); !set.empty() || set.sig != "" {
		t.Errorf("a fleet with nothing pinned gave main chat %+v", set)
	}
	if got := a.roomFor("").WithMenu("").SetSize(200, 40).pinBlock().rows; len(got) != 0 {
		t.Errorf("an empty bar reserved %d rows", len(got))
	}
}

// The newest note is a box in its agent's name, an older one a strip, and what
// does not fit folds to `+N more`.
func TestTheNewestPinIsABoxOlderOnesStripsAndTheRestFold(t *testing.T) {
	var pins []rpc.Pin
	for i, who := range []string{"s1", "s2", "s3", "s4", "s1", "s2"} {
		pins = append(pins, pinOf(uint64(i+1), who, "note number "+strconv.Itoa(i+1)))
	}
	view := plain(pinRoom(t, pins...).roomFor("").View(120, 40))
	for _, want := range []string{"⚑ thea", "note number 6", "/unpin ✕", "note number 5", "note number 4", "note number 3", "⚑ +2 more"} {
		if !strings.Contains(view, want) {
			t.Errorf("the bar is missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "note number 2") {
		t.Errorf("a pin past the strips drew:\n%s", view)
	}
	if strings.Count(view, "╭─ ⚑") != 1 {
		t.Errorf("want one box (the newest pin), got:\n%s", view)
	}
}

func TestALongNoteIsCutInItsBoxAndOpensOnAClick(t *testing.T) {
	long := strings.Repeat("a very long note ", 40)
	a := pinRoom(t, pinOf(1, "s1", long))
	closed := plain(a.roomFor("").View(80, 40))
	if !strings.Contains(closed, "… +") || !strings.Contains(closed, "click to open") {
		t.Errorf("a cut note does not say so:\n%s", closed)
	}
	a.pins.open = map[uint64]bool{1: true}
	open := plain(a.roomFor("").View(80, 40))
	if strings.Contains(open, "… +") || !strings.Contains(open, "click to fold") || strings.Count(open, "a very long note") < 10 {
		t.Errorf("an opened note is not whole:\n%s", open)
	}
}

// No pane ever draws taller because of its bar: the frame one row too tall
// scrolls the alt screen away on every draw (queuedPinMinPane's reason).
func TestNoPaneDrawsTallerBecauseOfItsBar(t *testing.T) {
	rows := func(s string) int { return strings.Count(s, "\n") + 1 }
	long := strings.Repeat("word ", 90)
	for h := 5; h <= 40; h++ {
		base := channelRoom(t)
		baseChat, baseDM := rows(base.roomFor("").View(100, h)), rows(base.openDMWith("s1", "sydney").dmFor("s1").View(100, h))
		var pins []rpc.Pin
		for n := 1; n <= pinMaxStrips+3; n++ {
			pins = append(pins, pinOf(uint64(n), "s1", long))
			a := pinRoom(t, pins...)
			if got, limit := rows(a.roomFor("").View(100, h)), max(h, baseChat); got > limit {
				t.Errorf("chat h=%d pins=%d: %d rows, want at most %d", h, n, got, limit)
			}
			if got, limit := rows(a.openDMWith("s1", "sydney").dmFor("s1").View(100, h)), max(h, baseDM); got > limit {
				t.Errorf("conversation h=%d pins=%d: %d rows, want at most %d", h, n, got, limit)
			}
		}
	}
}

// Beside a queued message's pin the bar still fits: both sit above the box, and the
// bar makes the chat no taller than the same chat without it.
func TestTheBarAndTheQueuedPinShareAChatWithinItsRows(t *testing.T) {
	rows := func(s string) int { return strings.Count(s, "\n") + 1 }
	sessions := []rpc.SessionStatus{
		{ID: "s1", Name: "sydney", State: rpc.StateWorking}, {ID: "s2", Name: "alex", State: rpc.StateWorking}, {ID: "s6", Name: "manager", State: rpc.StateIdle},
	}
	pins := []rpc.Pin{
		pinOf(1, "s1", strings.Repeat("word ", 80)), pinOf(2, "s2", "two"), pinOf(3, "s1", "three"), pinOf(4, "s2", "four"), pinOf(5, "s1", "five"),
	}
	for h := 8; h <= 40; h++ {
		bare := queueRoom(t).withSize(200, h)
		barred := queueRoom(t).withSize(200, h).applyStatus(&rpc.Status{Running: true, Pins: pins, Sessions: sessions})
		for i := 0; i < 4; i++ {
			bare, _ = roomSends(t, bare, "@alex m"+strconv.Itoa(i))
			barred, _ = roomSends(t, barred, "@alex m"+strconv.Itoa(i))
		}
		if got, limit := rows(barred.roomFor("").View(200, h)), max(h, rows(bare.roomFor("").View(200, h))); got > limit {
			t.Errorf("h=%d: a chat with a bar and four queued messages drew %d rows, want at most %d", h, got, limit)
		}
	}
}

// A pane under the floor draws no bar, and the strip says how many are pinned.
func TestAPaneTooShortForTheBarLetsTheStripSayHowManyArePinned(t *testing.T) {
	a := pinRoom(t, pinOf(1, "s1", "one"), pinOf(2, "s2", "two"))
	if strings.Contains(plain(a.View()), "pinned") {
		t.Error("a pane tall enough for the bar also says it in the strip")
	}
	short := plain(pinRoomAt(t, 120, 12, pinOf(1, "s1", "one"), pinOf(2, "s2", "two")).View())
	if !strings.Contains(short, "⚑ 2 pinned") {
		t.Errorf("a short pane says nothing of its two pins:\n%s", short)
	}
	if strings.Contains(short, "╭─ ⚑") {
		t.Errorf("a short pane drew the bar:\n%s", short)
	}
}

// The sidebar's flag: after the name and the badge, before the figures, cut whole,
// and on the row exactly while the agent has a pin.
func TestARowWearsTheFlagWhileItsAgentHasAPinAndCutsItWhole(t *testing.T) {
	agent := Agent{Name: "sydney"}
	if got := headLine(agent, "○", false, true, 19); !strings.Contains(got, "sydney "+pinGlyph) {
		t.Errorf("a pinning agent's row is %q, want the flag after the name", got)
	}
	if got := headLine(agent, "○", false, false, 19); strings.Contains(got, pinGlyph) {
		t.Errorf("an agent with no pin wears the flag: %q", got)
	}
	if got := headLine(agent, "○", false, true, 8); strings.Contains(got, pinGlyph) {
		t.Errorf("a row with no room draws half a flag: %q", got)
	}
	a := pinRoom(t, pinOf(1, "s1", "note"))
	if got := a.fleet.pinnedBy(); !got["s1"] || got["s2"] || len(got) != 1 {
		t.Errorf("the report's pin flagged %v, want sydney alone", got)
	}
	if got := a.applyStatus(pinReport()).fleet.pinnedBy(); got != nil {
		t.Errorf("a dismissed pin left %v flagged", got)
	}
	// In a whole frame the sidebar's row of the pinning agent wears it, and the others' do not.
	frame := plain(pinRoomAt(t, 200, 40, pinOf(1, "s1", "note")).View())
	if !strings.Contains(frame, "sydney "+pinGlyph) || strings.Contains(frame, "thea "+pinGlyph) {
		t.Errorf("the sidebar's rows are wrong in a frame:\n%s", frame)
	}
	// Through the roster as the sidebar draws it, and the kept rows follow the flag.
	r := a.rosterDrawn().WithPinned(a.fleet.pinnedBy())
	item := rosterItem{agent: a.fleet.agents["s1"]}
	flagged := strings.Join(r.rowLines(item, nil, 19), "\n")
	plainRow := strings.Join(a.rosterDrawn().rowLines(item, nil, 19), "\n")
	if !strings.Contains(ansi.Strip(flagged), pinGlyph) || strings.Contains(ansi.Strip(plainRow), pinGlyph) {
		t.Errorf("a kept row ignored the flag: flagged %q, plain %q", ansi.Strip(flagged), ansi.Strip(plainRow))
	}
}

func unpinFramesOf(t *testing.T, a App, cmd tea.Cmd) []rpc.Frame {
	t.Helper()
	var out []rpc.Frame
	for _, f := range sentFrames(t, a, cmd) {
		if f.Kind == rpc.FrameUnpin {
			out = append(out, f)
		}
	}
	return out
}

func TestUnpinDismissesTheNewestPinThePaneShowsOrAllOfThem(t *testing.T) {
	a := pinRoom(t, pinOf(5, "s1", "one"), pinOf(6, "s3", "two"), pinOf(7, "s2", "three"))
	a, cmd := a.unpin("")
	if got := unpinFramesOf(t, a, cmd); len(got) != 1 || got[0].SessionID != "s2" || got[0].Text != "7" {
		t.Errorf("bare /unpin sent %+v, want thea's newest pin by its id", got)
	}
	a, cmd = a.unpin("all")
	got := unpinFramesOf(t, a, cmd)
	if len(got) != 3 || got[0].Text != "5" || got[1].Text != "6" || got[2].Text != "7" {
		t.Errorf("/unpin all sent %+v, want every pin the pane shows", got)
	}
	// In a team's chat, only its members'.
	a = a.openInNewPane(teamChatID("backend"), "backend")
	if a, cmd = a.unpin("all"); len(unpinFramesOf(t, a, cmd)) != 2 {
		t.Error("/unpin all in the backend chat took down a pin of another team")
	}
}

func TestUnpinWithNothingToDismissOrAWrongWordSaysSoAndSendsNothing(t *testing.T) {
	a := pinRoom(t)
	for arg, want := range map[string]string{"": unpinNothing, "all": unpinNothing, "newest": "/unpin takes no argument"} {
		notice.Reset()
		_, cmd := a.unpin(arg)
		if cmd != nil {
			t.Errorf("/unpin %q wrote a frame with nothing to dismiss", arg)
		}
		if got := noticeText(); !strings.Contains(got, want) {
			t.Errorf("/unpin %q said %q, want %q", arg, got, want)
		}
	}
}

// pinRowOf finds the screen row of the first frame row containing text, and the
// cell the glyph starts at.
func pinRowOf(t *testing.T, a App, text, glyph string) (y, x int) {
	t.Helper()
	for y, row := range strings.Split(plain(a.View()), "\n") {
		if strings.Contains(row, text) && strings.Contains(row, glyph) {
			return y, ansi.StringWidth(row[:strings.LastIndex(row, glyph)])
		}
	}
	t.Fatalf("no row with %q in:\n%s", text, plain(a.View()))
	return 0, 0
}

func TestAClickOnTheMarkDismissesAndAClickOnACutNoteOpensAndFoldsIt(t *testing.T) {
	long := strings.Repeat("a very long note ", 30)
	a := pinRoomAt(t, 120, 40, pinOf(1, "s1", long))
	y, x := pinRowOf(t, a, "⚑ sydney", pinDismissMark)

	opened, _ := click(a, 20, y+2) // the note's own rows
	if !opened.pins.open[1] {
		t.Fatal("a click on a cut note did not open it")
	}
	folded, _ := click(opened, 20, y+2)
	if folded.pins.open[1] {
		t.Error("a second click did not fold it")
	}
	// Mutation: the dismissal must name the pin and its agent, and open nothing.
	dismissed, cmd := click(a, x, y)
	got := unpinFramesOf(t, dismissed, cmd)
	if len(got) != 1 || got[0].SessionID != "s1" || got[0].Text != "1" {
		t.Errorf("a click on the mark sent %+v", got)
	}
	if dismissed.pins.open[1] {
		t.Error("a click on the mark opened the note too")
	}
	if dismissed.pins.held.id != 0 {
		t.Error("the press stayed held after its release")
	}
}

// A pin an agent writes is told to the chats once, as a muted line; the first
// report a window sees is the baseline and tells nothing.
func TestAPinIsToldToTheChatsOnceAndNotAtAttach(t *testing.T) {
	a := pinRoom(t, pinOf(1, "s1", "the baseline pin"))
	if strings.Contains(plain(a.roomFor("").View(120, 40)), "pinned: the baseline pin") {
		t.Error("a pin already there at the first report was told as news")
	}
	a = a.applyStatus(pinReport(pinOf(1, "s1", "the baseline pin"), pinOf(2, "s2", "a news pin")))
	view := plain(a.roomFor("").View(160, 40))
	if strings.Count(view, "⚑ thea pinned: a news pin") != 1 {
		t.Errorf("a new pin was not told once:\n%s", view)
	}
	a = a.applyStatus(pinReport(pinOf(1, "s1", "the baseline pin"), pinOf(2, "s2", "a news pin")))
	if strings.Count(plain(a.roomFor("").View(160, 40)), "a news pin") != strings.Count(view, "a news pin") {
		t.Error("the same pin was told again by the next report")
	}
}

func TestWhatAWindowRemembersOfAPinGoesWithThePin(t *testing.T) {
	a := pinRoom(t, pinOf(1, "s1", "one"), pinOf(2, "s2", "two"))
	a.pins.open = map[uint64]bool{1: true, 2: true}
	a = a.applyStatus(pinReport(pinOf(2, "s2", "two")))
	if a.pins.open[1] || !a.pins.open[2] || a.pins.seen[1] {
		t.Errorf("after pin 1 went: open %v seen %v", a.pins.open, a.pins.seen)
	}
}

// A heartbeat frame lays the bar out again for nothing: it is kept while the pins,
// the width and the colours are the same (a second frame lays nothing out), and a
// change of what is shown is not kept.
func TestTheBarIsKeptBetweenFramesAndNotWhenWhatItShowsChanges(t *testing.T) {
	a := pinRoom(t, pinOf(1, "s1", "kept"))
	a.roomFor("").View(120, 40)
	laidOut := pinMemo.misses.Load()
	a.roomFor("").View(120, 40)
	if got := pinMemo.misses.Load(); got != laidOut {
		t.Errorf("a second draw laid the bar out %d more time(s)", got-laidOut)
	}
	renamed := a.applyStatus(func() *rpc.Status {
		st := pinReport(pinOf(1, "s1", "kept"))
		st.Sessions[0].Name = "renamed"
		return st
	}())
	if view := plain(renamed.roomFor("").View(120, 40)); !strings.Contains(view, "⚑ renamed") {
		t.Errorf("a renamed agent's pin kept its old name:\n%s", view)
	}
}

// What a dismissal names is the agent the pin is filed under now: a wake after a
// /clear re-keys the pin and leaves its id, text, and its agent's name and colour
// as they were, so the kept layout must not be found by those alone.
func TestAKeptBarNamesTheAgentThePinIsFiledUnderNow(t *testing.T) {
	a := pinRoom(t, pinOf(1, "s1", "carry me"))
	firstSet := a.pinsFor("")
	first := firstSet.block(120, 40, 20)
	if got := first.parts[len(first.parts)-1].agent; got != "s1" {
		t.Fatalf("the first layout names %q", got)
	}
	moved := a.applyStatus(&rpc.Status{Running: true, Teams: []string{"backend", "frontend"}, Pins: []rpc.Pin{pinOf(1, "s9", "carry me")}, Sessions: []rpc.SessionStatus{
		{ID: "s9", Name: "sydney", Team: "backend", State: rpc.StateIdle},
	}})
	secondSet := moved.pinsFor("")
	second := secondSet.block(120, 40, 20)
	if got := second.parts[len(second.parts)-1].agent; got != "s9" {
		t.Errorf("after the pin moved to s9 a click on its mark would name %q: the kept layout outlived the move", got)
	}
}

// Every row the bar draws fits the pane, at every width a pane can have and for the
// longest name an agent can wear: a row wider than its pane widens the whole frame.
func TestNoRowOfTheBarIsWiderThanItsPane(t *testing.T) {
	text := strings.Repeat("a note that runs on ", 12)
	for width := minComposerWidth; width <= 70; width++ {
		for _, nameLen := range []int{1, 8, 16, 24} {
			name := strings.Repeat("n", nameLen)
			var views []pinView
			for i := 1; i <= 5; i++ {
				views = append(views, pinView{id: uint64(i), agent: "s1", name: name, text: text, open: i == 2})
			}
			for _, row := range layoutPins(views, width, pinBudgetMax).rows {
				if got := ansi.StringWidth(row); got > width {
					t.Fatalf("width %d, name of %d: a row is %d wide: %q", width, nameLen, got, ansi.Strip(row))
				}
			}
		}
	}
}

// A lone mention narrows the bar as it narrows the lines.
func TestALoneMentionNarrowsThePinsToThatAgent(t *testing.T) {
	a := pinRoom(t, pinOf(1, "s1", "sydney's note"), pinOf(2, "s3", "delta's note")).withDraft("@sydney ")
	if got := a.pinsFor("").views; len(got) != 1 || got[0].agent != "s1" {
		t.Errorf("with @sydney typed the bar shows %+v, want sydney's alone", got)
	}
}

// The bar yields to a draft that grows and to a menu: neither is ever pushed out of
// the pane by it.
func TestTheBarYieldsToAGrowingDraftAndToAMenu(t *testing.T) {
	rows := func(s string) int { return strings.Count(s, "\n") + 1 }
	for h := 11; h <= 30; h++ {
		bare := pinRoom(t)
		barred := pinRoom(t, pinOf(1, "s1", strings.Repeat("word ", 60)), pinOf(2, "s2", "two"))
		for _, draft := range []string{strings.Repeat("a long line of a draft\n", 8), "/"} {
			base := bare.withSize(200, h).withDraft(draft)
			with := barred.withSize(200, h).withDraft(draft)
			if got, limit := rows(plain(with.roomFor("").View(200, h))), max(h, rows(plain(base.roomFor("").View(200, h)))); got > limit {
				t.Errorf("h=%d, draft %.12q: %d rows with a bar, want at most %d", h, draft, got, limit)
			}
		}
	}
}

// A pin press is a click and nothing else: no highlight, no scrolling, and what a
// press left behind never fires on a later click.
func TestAPinPressTakesNoSelectionAndAStaleOneNeverFiresLater(t *testing.T) {
	long := strings.Repeat("a very long note ", 30)
	a := pinRoomAt(t, 120, 40, pinOf(1, "s1", long))
	y, x := pinRowOf(t, a, "⚑ sydney", pinDismissMark)

	moved, _ := a.mouse(pressAt(x, y))
	scroll := moved.room.tr.scroll
	moved, _ = moved.mouse(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x - 3, Y: y - 4})
	if !moved.sel.empty() || moved.selecting || moved.room.tr.scroll != scroll {
		t.Errorf("motion during a pin press selected or scrolled: sel %+v selecting %v scroll %d -> %d", moved.sel, moved.selecting, scroll, moved.room.tr.scroll)
	}
	away, cmd := moved.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x - 3, Y: y - 4})
	if cmd != nil || away.pins.held.id != 0 {
		t.Errorf("a release somewhere else from the press acted (cmd %v, held %+v): letting go elsewhere cancels", cmd != nil, away.pins.held)
	}

	pressed, _ := a.mouse(pressAt(x, y)) // a press whose release never comes: a key arrives instead
	m, _ := pressed.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if later, _ := m.(App).mouse(pressAt(20, y-6)); later.pins.held.id != 0 {
		t.Errorf("a fresh press kept the abandoned press's pin held: %+v", later.pins.held)
	}
	stale, cmd := click(m.(App), 20, y-6)
	if cmd != nil {
		t.Errorf("a later click on text wrote %+v: it dismissed the pin an abandoned press was on", unpinFramesOf(t, stale, cmd))
	}
}

// A fourth rapid click is a click like the first: it toggles.
func TestFourRapidClicksOnACutNoteOpenAndFoldItTwice(t *testing.T) {
	a := pinRoomAt(t, 120, 40, pinOf(1, "s1", strings.Repeat("a very long note ", 30)))
	y, _ := pinRowOf(t, a, "⚑ sydney", pinDismissMark)
	var states []bool
	for range 4 {
		a, _ = click(a, 20, y+2)
		states = append(states, a.pins.open[1])
	}
	if want := []bool{true, false, true, false}; !slices.Equal(states, want) {
		t.Errorf("four rapid clicks left the note open as %v, want %v", states, want)
	}
}
