package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// A selection over your own message must be visible. Your turns are drawn on
// Own's ground, and the highlight used Own's ground too - so selecting a query
// you typed in the room changed nothing on screen. The fix draws the selection
// on Claude's own selectionBg instead, distinct from Own on both themes.
func TestASelectionIsVisibleOnYourOwnShadedMessage(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0) // termenv.TrueColor - the ground colours render exactly
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })

	own := OwnStyle.Width(20).Render("hello world") // your own shaded turn
	w := ansi.StringWidth(own)

	sel := highlighted(own, 0, 5) // select "hello"
	// What the same cells would look like if the highlight used Own's own ground.
	asOwn := ansi.Cut(own, 0, 0) +
		OwnStyle.Render(ansi.Strip(ansi.Cut(own, 0, 5))) +
		ansi.Cut(own, 5, w)

	if sel == asOwn {
		t.Error("a selection on your own message renders on the same ground as the message, so the highlight is invisible")
	}
}

// textRow is a screen row of splitApp's room that carries a turn's body rather
// than the banner, a blank or an attribution. Row 4 is empty, and a drag across
// an empty row copying nothing is correct behaviour rather than a test.
const textRow = 6

// pressAt is a left button going down on a cell.
func pressAt(x, y int) tea.MouseMsg {
	return tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x, Y: y}
}

// click is a press and a release on one cell - what resolves a chrome gesture
// (a roster row opens) now that the open waits for release so a drag can copy.
func click(a App, x, y int) (App, tea.Cmd) {
	a, _ = a.mouse(pressAt(x, y))
	return a.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x, Y: y})
}

// drag is a press, some motion and a release across one row of a pane.
func drag(a App, x0, x1, y int) (App, tea.Cmd) {
	a, _ = a.mouse(pressAt(x0, y))
	for x := x0 + 1; x <= x1; x++ {
		a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x, Y: y})
	}
	return a.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x1, Y: y})
}

// Mutation check: dropping the `a.sel.empty()` guard from endSelection fails
// this at "a click produced a copy".
func TestAClickFocusesAPaneAndCopiesNothing(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a, _ = a.mouse(pressAt(10, textRow))
	a, cmd := a.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: 10, Y: textRow})
	if !a.sel.empty() {
		t.Errorf("sel = %+v: a press and release on one cell is a click, not a selection", a.sel)
	}
	if cmd != nil {
		t.Error("a click produced a copy: there was nothing under it")
	}
}

// Mutation check: dropping the copy from endSelection fails this at "a drag
// across the room produced no copy".
func TestADragSelectsAndCopiesOnRelease(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a, cmd := drag(a, 10, 30, textRow)
	if a.sel.empty() {
		t.Fatal("a drag across twenty cells selected nothing")
	}
	if cmd == nil {
		t.Error("a drag across the room produced no copy: the clipboard write is the point of the gesture")
	}
	if a.selecting {
		t.Error("the button came up and the drag is still live")
	}
}

// The highlight outlives the release - it is what says what was taken - so a
// later drag elsewhere must not go on extending it.
func TestMotionAfterAReleaseDoesNotExtendTheOldSelection(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a, _ = drag(a, 10, 30, textRow)
	before := a.sel
	a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: 60, Y: 9})
	if a.sel != before {
		t.Errorf("sel moved from %+v to %+v with no button down on it", before, a.sel)
	}
}

func TestASelectionStaysInThePaneItWasTakenIn(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	room := a.regions().Room()
	// Drag off the right-hand edge of the room, into the DM beside it.
	a, _ = drag(a, 10, room+40, textRow)
	if a.sel.pane != "" {
		t.Errorf("the selection moved to pane %q: a drag belongs to the pane it started in", a.sel.pane)
	}
	if got := max(a.sel.anchor.col, a.sel.head.col); got >= room {
		t.Errorf("a column of %d reaches past the room's %d: a drag into the next column continues at this pane's edge", got, room)
	}
}

func TestOnlyThePaneHoldingTheSelectionDrawsAHighlight(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a, _ = drag(a, 10, 30, textRow)
	if a.selectionIn("") == (marked{}) {
		t.Fatal("the room took the drag and resolves to nothing")
	}
	if a.selectionIn("s1") != (marked{}) {
		t.Errorf("the DM resolves to %+v: the drag was not taken in it", a.selectionIn("s1"))
	}
}

// Mutation check: dropping the width guard in applyGeometry fails this at "a
// height change cleared it".
func TestAWidthChangeClearsASelectionAndAHeightChangeDoesNot(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a, _ = drag(a, 10, 30, textRow)
	if a.sel.empty() {
		t.Fatal("nothing was selected to begin with")
	}

	tall := a
	tall.pending.width, tall.pending.height = tall.layout.Width, tall.layout.Height+5
	if tall.applyGeometry().sel.empty() {
		t.Error("a height change cleared it: it re-wraps nothing, so the lines it is anchored to still mean what they meant")
	}

	narrow := a
	narrow.pending.width, narrow.pending.height = narrow.layout.Width-10, narrow.layout.Height
	if !narrow.applyGeometry().sel.empty() {
		t.Error("a width change kept it: a re-wrap renumbers transcript.lines, so its indices stop pointing at the text it was taken on")
	}
}

// Mutation check: making esc *only* clear the selection fails this at "esc
// cleared the selection instead of interrupting".
func TestAKeystrokeClearsASelectionAndStillDoesItsOwnJob(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a, _ = drag(a, 10, 30, textRow)
	if a.sel.empty() {
		t.Fatal("nothing was selected to begin with")
	}
	model, _ := a.update(tea.KeyMsg{Type: tea.KeyEsc})
	got := model.(App)
	if !got.sel.empty() {
		t.Error("a keystroke left the highlight up")
	}
	// The press must still have reached App.key. A highlight left over from a
	// copy two minutes ago swallowing esc is an agent that does not stop.
	if !esc(t, a) {
		t.Error("esc cleared the selection instead of interrupting")
	}
}

// esc reports whether App.key claims the escape key at all, which is what the
// clear above must not take away.
func esc(t *testing.T, a App) bool {
	t.Helper()
	_, _, handled := a.key(tea.KeyMsg{Type: tea.KeyEsc})
	return handled
}

func TestTheCopiedTextIsWhatWasUnderTheDrag(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a, _ = drag(a, 10, 30, textRow)
	m := a.sel.marked()
	tr := a.transcriptIn(a.sel.pane)
	got := selectedText(tr.lines.slice(m.from.line, m.to.line+1), m.from.line, m, nil)
	// The exact cells, not merely "something without escapes": "" satisfies
	// every negative assertion here, which is how this test passed while a drag
	// on a blank row was copying nothing at all.
	line := ansi.Strip(tr.lines.slice(m.from.line, m.from.line+1)[0])
	if want := line[10:31]; got != want {
		t.Errorf("selectedText = %q, want %q (columns 10..30 of %q)", got, want, line)
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("the copied text carries escapes: %q", got)
	}
	if strings.HasSuffix(got, " ") {
		t.Errorf("the copied text keeps lipgloss's pad: %q", got)
	}
}

// --- the rows under a transcript ---------------------------------------

// queryBarRows is every row of splitApp's room below its transcript: the
// composer's box and its draft, the target line and the key line. A press on
// one of them is a press on the query bar rather than on the conversation.
//
// Derived rather than written down, because the composer grows with the draft
// and the working line comes and goes - a row number here would be right until
// somebody typed.
func queryBarRows(a App) []int {
	var rows []int
	for y := a.transcriptIn("").height; y < a.paneHeight(); y++ {
		rows = append(rows, y)
	}
	return rows
}

// The query bar is chrome, and a press on it may never be read as a line of the
// conversation: pointIn would clamp a row under the transcript into a transcript
// line nobody dragged over, and every motion would scroll the reader to reach
// it. It is a frame-wide selection instead - the box borders are text, the empty
// draft is not - which never anchors into the scrollback and never scrolls.
//
// Mutation check: dropping the fence from startSelection makes every query-bar
// press a transcript selection again, which this catches by row.
func TestADragOnTheQueryBarIsNeverATranscriptSelection(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	was := a.transcriptIn("").scroll
	for _, y := range queryBarRows(a) {
		got, _ := drag(a, 10, 30, y)
		if got.selectionIn("") != (marked{}) {
			t.Errorf("a drag on row %d resolved to a transcript selection: a row under the transcript is not a line of it", y)
		}
		if now := got.transcriptIn("").scroll; now != was {
			t.Errorf("a drag on row %d scrolled the reader from %d to %d", y, was, now)
		}
	}
}

// The reported bug. Read back through a conversation and then drag across the
// query bar: the anchor landed a windowful further in - mid-answer - and every
// motion message read that same row as "the drag has left the pane's bottom
// edge" and scrolled a line, so the highlight ran from there to the end of the
// conversation and the reader was carried back to the newest line.
func TestADragOnTheQueryBarLeavesTheReaderWhereTheyWere(t *testing.T) {
	a := splitApp(t, 200, 40, 40).scrollPane("", 20)
	was := a.transcriptIn("").scroll
	got, _ := drag(a, 10, 30, a.transcriptIn("").height+1)
	if got.selectionIn("") != (marked{}) {
		t.Errorf("a drag on the query bar resolved to a transcript selection %d lines into a conversation the reader was not on",
			got.sel.anchor.line)
	}
	if now := got.transcriptIn("").scroll; now != was {
		t.Errorf("the drag moved the reader from line %d to %d: a row under the transcript is not the pane's bottom edge", was, now)
	}
}

// The fence is the transcript's own last row and not the row above it.
func TestTheTranscriptsLastRowIsStillSelectable(t *testing.T) {
	a := splitApp(t, 200, 40, 40)
	got, cmd := drag(a, 10, 30, a.transcriptIn("").height-1)
	if got.sel.empty() {
		t.Error("a drag across the transcript's last row selected nothing: the fence took a row of conversation with it")
	}
	if cmd == nil {
		t.Error("a drag across the transcript's last row copied nothing")
	}
}

// A drag that started in the transcript still reaches past the pane, which is
// what lets a selection take more than one window - see extendSelection.
func TestADragOutOfTheTranscriptStillScrollsToReachFurther(t *testing.T) {
	a := splitApp(t, 200, 40, 40).scrollPane("", 20)
	was := a.transcriptIn("").scroll
	b, _ := a.mouse(pressAt(10, textRow))
	b, _ = b.mouse(tea.MouseMsg{
		Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft,
		X: 30, Y: b.transcriptIn("").height + 1,
	})
	if now := b.transcriptIn("").scroll; now <= was {
		t.Errorf("the reader stayed on line %d: a drag off the bottom of the pane scrolls it to reach further", now)
	}
	if b.sel.empty() {
		t.Error("the drag that started on the conversation selected nothing")
	}
}

// The fence reads the transcript's height off the pane the press landed in, so
// a conversation opened and clicked before any resize must already carry one.
// It does - show ends in resizePanes - and this is what says so: without it a
// freshly opened pane would refuse every drag, silently and only there.
func TestAFreshlyOpenedConversationCanBeSelectedAtOnce(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a = a.openDMWith("s2", "jesse")
	for i := range 40 {
		a = said(a, "s2", "line "+string(rune('a'+i%26)))
	}
	if h := a.dms["s2"].tr.height; h <= 0 {
		t.Fatalf("the new pane's transcript is %d rows tall: nothing in it could be selected", h)
	}
	x := midOf(a.regions(), 1)
	if got, _ := drag(a, x, x+20, 5); got.sel.pane != "s2" || got.sel.empty() {
		t.Errorf("a drag in the conversation just opened selected %+v: it is drawn, so it is selectable", got.sel)
	}
}

// A card, a picker and a completion menu are pinned between the transcript and
// the composer, and they arrive without a resize: they shorten what is *drawn*
// while the stored transcript keeps the height the last geometry gave it. So
// the fence is measured off the draw - a menu's own rows are chrome, and a
// press on one of them used to anchor a card's height into the conversation.
//
// The composer's own draft row is in this loop too, and takes nothing here only
// because the drag (x 10..30) lands on the blank past the three-character "/re"
// - the box's typed text *is* selectable with a menu open, which
// TestAComposerSelectionWorksWhileAMenuIsPinnedAboveIt covers.
func TestADragOnAMenuPinnedOverTheComposerTakesNothing(t *testing.T) {
	// "/res" so exactly one Wake verb (resume) matches: the "/resume" row is then
	// the menu's top, which is what the fence below is measured against. A prefix
	// that matches several (e.g. "/re" now also completes /reauth) puts a menu row
	// above /resume and the proxy for "menu start" stops being the start.
	a := splitApp(t, 200, 40, 40).withDraft("/res")
	if !a.completionUp() {
		t.Fatal("no menu is drawn, so this proves nothing about one")
	}
	w, h := a.regions().Room(), a.paneHeight()
	// Found on the pane as it is actually drawn, so the row this asserts about
	// is not the arithmetic under test read back.
	rows := strings.Split(a.roomPane("", w, h), "\n")
	first := slices.IndexFunc(rows, func(r string) bool {
		return strings.Contains(ansi.Strip(r), "/resume")
	})
	if first < 0 {
		t.Fatalf("the menu is not on the pane that draws it:\n%s", strings.Join(rows, "\n"))
	}
	for y := first; y < h; y++ {
		if got, _ := drag(a, 10, 30, y); got.selectionIn("") != (marked{}) {
			t.Errorf("a drag on row %d resolved to a transcript selection: the menu starts at row %d and nothing from there down is conversation",
				y, first)
		}
	}
	if got, _ := drag(a, 10, 30, first-1); got.selectionIn("") == (marked{}) {
		t.Error("the row above the menu resolved to no conversation: the fence took a row of conversation with it")
	}
}

// The frame that was clicked is the one drawn *before* the keys moved, and both
// halves of that matter: refocus re-sizes the panes, and a picker follows the
// focus - so a fence measured afterwards counts another pane's menu against this
// one and refuses a row that was conversation on screen.
func TestAPressIsMeasuredAgainstTheFrameThatWasClicked(t *testing.T) {
	a := splitApp(t, 200, 40, 40) // the keys are the room's
	a = a.openPicker(effortCommand, []string{"s1"})
	if !a.picker.Open() {
		t.Fatal("no picker is up, so this proves nothing about one")
	}
	x := midOf(a.regions(), 1)
	last := a.dms["s1"].tr.height - 1
	got, _ := drag(a, x, x+20, last)
	if got.sel.empty() {
		t.Errorf("a drag on row %d of the conversation selected nothing: the picker was drawn over the room's composer, not this pane's, when the press landed", last)
	}
	if got.sel.pane != "s1" {
		t.Errorf("the drag was taken in pane %q, want s1", got.sel.pane)
	}
}

// The answer being written is the window's last rows (transcript.tail), so a drag
// across one of its rows selects it as any row of the conversation, and the
// release copies what is drawn there.
func TestADragOnAStreamingAnswerSelectsAndCopiesIt(t *testing.T) {
	a := splitApp(t, 200, 40, 40).openDMWith("s1", "alex")
	col := a.columnOf("s1")
	d := *a.dms["s1"]
	for range 6 {
		d = d.Append(core.Event{Kind: core.KindPartialText, SessionID: "s1", Text: "streamingnow and more of it, at length, "})
	}
	a = a.withDM("s1", d)

	w, h := a.regions().Cols[col], a.paneHeight()
	rows := strings.Split(a.dmPane("s1", w, h), "\n")
	y := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(ansi.Strip(r), "streamingnow") })
	if y < 0 {
		t.Fatalf("no answer is drawn, so this proves nothing about one:\n%s", strings.Join(rows, "\n"))
	}
	x := a.layout.PaneLeft(a.regions(), col)
	got, cmd := drag(a, x, x+30, y)
	m := got.selectionIn("s1")
	if m == (marked{}) || cmd == nil {
		t.Fatalf("a drag across the answer's row %d took no selection (copy = %v)", y, cmd != nil)
	}
	lines, first := got.transcriptIn("s1").selectionLines(m)
	if text := selectedText(lines, first, m, nil); !strings.Contains(text, "streamingnow") {
		t.Errorf("the drag across the answer copies %q, want its words", text)
	}
}

// The reported bug: dragging across a message you sent in the room highlighted
// a row a few lines above the pointer and copied that instead of your own text.
// The room draws a working line while any agent is busy - chrome the stored
// transcript is never sized for, since WithWorking is applied for the draw only
// (roomFor). pointIn resolved the top visible line from the stored, taller
// transcript, so every press anchored a working-line's worth of rows above what
// was on screen. The fix resolves the top line off the draw-sized transcript.
//
// Mutation check: reverting pointIn to read the stored transcript's own height
// fails this at "press at row N anchored to line M, but that row draws ...".
func TestARoomPressAnchorsToTheRowUnderThePointerWhileAnAgentWorks(t *testing.T) {
	a := splitApp(t, 200, 40, 0)
	for i := range 60 {
		a = said(a, "s1", fmt.Sprintf("roomrowmarker%03d", i))
	}
	// An agent working is what makes the room draw a working line - the chrome the
	// stored room is never sized for. Without it there is no mismatch to catch.
	a = a.applyStatus(&rpc.Status{Sessions: []rpc.SessionStatus{{ID: "s1", Name: "alex", State: rpc.StateWorking}}})
	if a.roomFor("").WithWorking(a.fleet.OnRoster(), nil).beat == "" {
		t.Fatal("the room draws no working line, so this proves nothing about the chrome it adds")
	}

	w, h := a.regions().Room(), a.paneHeight()
	rows := strings.Split(a.roomPane("", w, h), "\n")
	tested := 0
	for y, row := range rows {
		if !strings.Contains(ansi.Strip(row), "roomrowmarker") {
			continue
		}
		b, _ := a.mouse(pressAt(10, y))
		line := b.sel.anchor.line
		stored := strings.TrimRight(ansi.Strip(b.transcriptIn("").lines.slice(line, line+1)[0]), " ")
		drawn := strings.TrimRight(ansi.Strip(row), " ")
		if stored != drawn {
			t.Errorf("press at row %d anchored to line %d %q, but that row draws %q", y, line, stored, drawn)
		}
		tested++
	}
	if tested == 0 {
		t.Fatal("no transcript marker rows were on screen to press")
	}
}

// The DM twin of the room bug: a compacting DM draws a compacting line, chrome
// dmPane adds (WithCompacting) that the stored DM is not sized for. transcriptRows
// omitted it, so selRows was two rows too tall and a press anchored above the
// pointer while /compact ran. pointIn trusts selRows, so the fix is to measure
// the DM the way it is drawn.
//
// Mutation check: dropping WithCompacting from transcriptRows' DM path fails this
// at "press at row N anchored to line M, but that row draws ...".
func TestADMPressAnchorsToTheRowUnderThePointerWhileCompacting(t *testing.T) {
	a := splitApp(t, 200, 40, 0)
	for i := range 60 {
		a = said(a, "s1", fmt.Sprintf("dmrowmarker%03d", i))
	}
	// A compacting DM draws a compacting line - the draw-only chrome this regresses.
	a = a.observeCompaction("s1", compactStart("s1"))
	if a.dmFor("s1").WithCompacting(a.compactingSince("s1")).heartbeat() == "" {
		t.Fatal("the DM draws no compacting line, so this proves nothing about the chrome it adds")
	}

	col := a.columnOf("s1")
	w, h := a.regions().Cols[col], a.paneHeight()
	rows := strings.Split(a.dmPane("s1", w, h), "\n")
	x := midOf(a.regions(), col)
	tested := 0
	for y, row := range rows {
		if !strings.Contains(ansi.Strip(row), "dmrowmarker") {
			continue
		}
		b, _ := a.mouse(pressAt(x, y))
		if b.sel.pane != "s1" {
			continue
		}
		line := b.sel.anchor.line
		stored := strings.TrimRight(ansi.Strip(b.transcriptIn("s1").lines.slice(line, line+1)[0]), " ")
		drawn := strings.TrimRight(ansi.Strip(row), " ")
		if stored != drawn {
			t.Errorf("press at row %d anchored to line %d %q, but that row draws %q", y, line, stored, drawn)
		}
		tested++
	}
	if tested == 0 {
		t.Fatal("no transcript marker rows were on screen to press")
	}
}

// The card is the third producer of the same chrome and the one that matters
// most: it goes up while an agent is blocked, which is exactly when somebody is
// reading that pane - and it is the tallest, so it moved a drag furthest.
func TestADragOnAPinnedQuestionCardTakesNothing(t *testing.T) {
	a, _ := asking(t, 200)
	col := a.columnOf("s1")
	w, h := a.regions().Cols[col], a.paneHeight()
	rows := strings.Split(a.dmPane("s1", w, h), "\n")
	// Where the card's own first row landed, rather than a phrase from it: the
	// question wraps, and the tool call that asked it is in the transcript above
	// under the same words.
	head := ansi.Strip(strings.Split(a.cardBlock("s1", w, false), "\n")[0])
	first := -1
	for y := len(rows) - 1; y >= 0; y-- {
		if strings.TrimSpace(head) != "" && strings.Contains(ansi.Strip(rows[y]), strings.TrimSpace(head)) {
			first = y
			break
		}
	}
	if first < 0 {
		t.Fatalf("no card is drawn, so this proves nothing about one:\n%s", strings.Join(rows, "\n"))
	}
	x := midOf(a.regions(), col)
	for y := first; y < h; y++ {
		if got, _ := drag(a, x, x+20, y); got.selectionIn("s1") != (marked{}) {
			t.Errorf("a drag on row %d resolved to a transcript selection: the card is drawn there and is not conversation", y)
		}
	}
}
