package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// A drag over chrome is a screen selection, and a screen selection belongs to
// the pane, sidebar or strip band it started in. These tests drive the real
// /mcp sign-in page in a split window - main chat beside it - because that is
// where a wrapped link was dragged over and main chat's rows were highlighted
// and copied with it.

// roomWord is on every room row the sign-in page's rows sit beside, so a copy
// that leaks across the divider says so in words.
const roomWord = "mainchatrow"

// splitSignIn is the sign-in page open in alex's pane, with main chat beside it
// written to on every row.
func splitSignIn(t *testing.T) App {
	t.Helper()
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0) // termenv.TrueColor: under the test profile a highlight draws no escape at all
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	a, _, _ := signingIn(t)
	for i := range 40 {
		a = deliver(a, eventFrame("s2", fmt.Sprintf("%s %02d", roomWord, i)))
	}
	return a
}

// cellOfText is the first cell of text on the drawn frame, as a mouse reports it.
func cellOfText(t *testing.T, a App, text string) (x, y int) {
	t.Helper()
	for y, row := range strings.Split(ansi.Strip(a.assembleFrame()), "\n") {
		if i := strings.Index(row, text); i >= 0 {
			return ansi.StringWidth(row[:i]), y
		}
	}
	t.Fatalf("%q is not on the frame:\n%s", text, ansi.Strip(a.assembleFrame()))
	return 0, 0
}

// heldDrag presses one cell and moves to another with the button down.
func heldDrag(a App, x0, y0, x1, y1 int) App {
	a, _ = a.mouse(pressAt(x0, y0))
	a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x1, Y: y1})
	return a
}

// paneColumns is the columns of the pane in grid column col.
func paneColumns(a App, col int) (lo, hi int) {
	r := a.regions()
	lo = a.layout.PaneLeft(r, col)
	return lo, lo + r.Cols[col]
}

// styledCells is what each column of a drawn row shows: the cell's text and the
// style it is drawn in. A style that covers no cell - the empty run a cut leaves
// at its edge - is nothing.
func styledCells(row string) []string {
	var cells []string
	var style, state = "", byte(0)
	for row != "" {
		seq, width, n, next := ansi.DecodeSequence(row, state, nil)
		row, state = row[n:], next
		switch {
		case width > 0:
			for range width {
				cells = append(cells, style+"|"+seq)
			}
		case strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m"):
			if seq == "\x1b[0m" || seq == "\x1b[m" {
				style = ""
			} else {
				style += seq
			}
		}
	}
	return cells
}

// leaks are the columns outside [lo, hi) on any row where the highlighted frame
// does not show what the plain one does: what a selection in that span must
// leave exactly as it was drawn.
func leaks(plain, lit string, lo, hi int) []string {
	var out []string
	was, now := strings.Split(plain, "\n"), strings.Split(lit, "\n")
	for y := range was {
		a, b := styledCells(was[y]), styledCells(now[y])
		for x := range max(len(a), len(b)) {
			if (x < lo || x >= hi) && (x >= len(a) || x >= len(b) || a[x] != b[x]) {
				out = append(out, fmt.Sprintf("row %d column %d", y, x))
				break
			}
		}
	}
	return out
}

// The owner's report: a drag from the link's first character to its last row
// highlighted every row between them across the whole frame, main chat's
// included.
func TestADragOverTheSignInLinkLeavesEveryOtherPaneAlone(t *testing.T) {
	a := splitSignIn(t)
	x0, y0 := cellOfText(t, a, "http://127.0.0.1:18931/authorize")
	x1, y1 := cellOfText(t, a, "eT0wp2w")
	lo, hi := paneColumns(a, 1)
	if x0 < lo || x0 >= hi {
		t.Fatalf("the link is at column %d, outside the pane's %d..%d", x0, lo, hi)
	}

	got := heldDrag(a, x0, y0, x1+6, y1)
	if !got.sel.onScreen {
		t.Fatalf("sel = %+v: a press on the sign-in page is a screen selection", got.sel)
	}
	if rows := leaks(got.assembleFrame(), got.View(), lo, hi); len(rows) > 0 {
		t.Errorf("the highlight reached outside the pane the drag was in (%d..%d): %s", lo, hi, strings.Join(rows, "; "))
	}
}

// What the release copies is the link, as one line: the pane's own rows only,
// the box's walls and the wrap's row breaks left out.
func TestADragOverAWrappedLinkCopiesTheLinkAsOneLine(t *testing.T) {
	a := splitSignIn(t)
	x0, y0 := cellOfText(t, a, "http://127.0.0.1:18931/authorize")
	x1, y1 := cellOfText(t, a, "eT0wp2w")

	got, _ := a.mouse(pressAt(x0, y0))
	got, _ = got.mouse(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: x1 + 6, Y: y1})
	got, cmd := got.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x1 + 6, Y: y1})
	if cmd == nil {
		t.Fatal("the release copied nothing")
	}
	if text := got.screenSelectedText(); text != signInLink {
		t.Errorf("the copy is not the link:\n%q\nwant\n%q", text, signInLink)
	}
}

// A drag carried past the pane's last row and out over the sidebar stops at the
// pane's own edge: the strip, the sidebar and main chat are not in the copy.
func TestADragPastAPaneEdgeStopsThere(t *testing.T) {
	a := splitSignIn(t)
	x0, y0 := cellOfText(t, a, "http://127.0.0.1:18931/authorize")

	got := heldDrag(a, x0, y0, a.layout.Width-1, a.layout.Height-1)
	text := got.screenSelectedText()
	for _, leak := range []string{roomWord, "idle", "bea", "all · 3"} {
		if strings.Contains(text, leak) {
			t.Errorf("the copy holds %q from beside or below the pane:\n%s", leak, text)
		}
	}
	lo, hi := paneColumns(a, 1)
	if rows := leaks(got.assembleFrame(), got.View(), lo, hi); len(rows) > 0 {
		t.Errorf("the highlight reached outside the pane (%d..%d): %s", lo, hi, strings.Join(rows, "; "))
	}
	frame, lit := strings.Split(got.assembleFrame(), "\n"), strings.Split(got.View(), "\n")
	for y := a.paneHeight(); y < len(frame); y++ {
		if frame[y] != lit[y] {
			t.Errorf("row %d is under the panes and was highlighted by a drag that began in one", y)
		}
	}
}

// The roster is its own surface: a drag begun there ends at its edge - the divider beside it is not
// its text - and at its last row, short of the strip under it.
func TestADragInTheRosterStaysInTheRoster(t *testing.T) {
	a := splitSignIn(t)
	x0, y0 := cellOfText(t, a, "all · 3")
	w := a.layout.Width
	rLo := w - a.regions().Roster + dividerWidth

	got := heldDrag(a, x0, y0, 0, a.layout.Height-1)
	if rows := leaks(got.assembleFrame(), got.View(), rLo, w); len(rows) > 0 {
		t.Errorf("the highlight reached outside the roster (columns %d..%d): %s", rLo, w, strings.Join(rows, "; "))
	}
	text := got.screenSelectedText()
	for _, leak := range []string{roomWord, "MCP", "idle"} {
		if strings.Contains(text, leak) {
			t.Errorf("the copy holds %q from outside the roster:\n%s", leak, text)
		}
	}
	plain, lit := strings.Split(got.assembleFrame(), "\n"), strings.Split(got.View(), "\n")
	for y := a.paneHeight(); y < len(plain); y++ {
		if plain[y] != lit[y] {
			t.Errorf("row %d is under the panes and was highlighted by a drag that began in the roster", y)
		}
	}
	frame := strings.Split(ansi.Strip(got.assembleFrame()), "\n")
	for n, row := range strings.Split(text, "\n")[1:] {
		want := strings.TrimRight(ansi.Strip(ansi.Cut(frame[y0+1+n], rLo, w)), " ")
		if row != want {
			t.Errorf("copied row %d is %q, want the roster's cells %q", n+1, row, want)
		}
	}
}

// The workspaces sidebar is the same on the other side: its last cell is the divider.
func TestADragInTheWorkspacesSidebarStaysInIt(t *testing.T) {
	a := splitSignIn(t)
	a.layout.ShowGroups = true
	a = settle(a.withSize(240, 40))
	g := a.regions().Groups
	if g == 0 {
		t.Fatal("the workspaces sidebar is not drawn")
	}
	got := heldDrag(a, 1, 0, a.layout.Width-1, a.layout.Height-1)
	if rows := leaks(got.assembleFrame(), got.View(), 0, g-dividerWidth); len(rows) > 0 {
		t.Errorf("the highlight reached outside the sidebar (columns 0..%d): %s", g-dividerWidth, strings.Join(rows, "; "))
	}
	if text := got.screenSelectedText(); strings.Contains(text, roomWord) || strings.Contains(text, "│") || strings.Contains(text, "idle") {
		t.Errorf("the copy holds something from beside or under the sidebar:\n%s", text)
	}
}

// The strip and the notice row run edge to edge under the panes, and a drag
// along them still takes the whole width.
func TestADragAlongTheStripStillTakesTheWholeRow(t *testing.T) {
	a := splitSignIn(t)
	_, y := cellOfText(t, a, "idle")
	w := a.layout.Width
	got := heldDrag(a, 0, y, w-1, y)
	if text := got.screenSelectedText(); !strings.Contains(text, "idle") || strings.Contains(text, roomWord) {
		t.Errorf("the strip's row was not copied as its own: %q", text)
	}
	plain, lit := styledCells(strings.Split(got.assembleFrame(), "\n")[y]), styledCells(strings.Split(got.View(), "\n")[y])
	for _, x := range []int{0, w / 2, w - 1} {
		if plain[x] == lit[x] {
			t.Errorf("column %d of the strip row is not highlighted by a drag along the whole row", x)
		}
	}
}

// A double-click on a word of the sign-in page and a triple-click on its row are the pane's: the
// row is read in the pane's columns, so main chat beside it and the box's walls are not in the copy.
func TestMoreClicksOnThePageSelectInsideThePane(t *testing.T) {
	frozenClock(t)
	a := splitSignIn(t)
	x, y := cellOfText(t, a, "come back here")
	lo, hi := paneColumns(a, 1)

	got, _ := clicks(a, x+2, y, 2)
	if text := selectedNow(got); text != "come" {
		t.Errorf("a double-click selected %q, want the word %q", text, "come")
	}
	if rows := leaks(got.assembleFrame(), got.View(), lo, hi); len(rows) > 0 {
		t.Errorf("a double-click highlighted outside the pane: %s", strings.Join(rows, "; "))
	}

	got, _ = clicks(a, x+2, y, 3)
	if text := selectedNow(got); text != "come back here: esc stops waiting." {
		t.Errorf("a triple-click selected %q, want the page's row", text)
	}
	if rows := leaks(got.assembleFrame(), got.View(), lo, hi); len(rows) > 0 {
		t.Errorf("a triple-click highlighted outside the pane: %s", strings.Join(rows, "; "))
	}
}

// In a stacked column the pane is its own rows: a drag begun in the upper one ends at its last
// row rather than running down into the lower, and one begun in the lower stays under the rule.
func TestADragInAStackedPaneStaysInItsRows(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	a := fleetApp(t, 200, 40, 4).openBelow("s2", "agent02")
	upper, lower := a.layout.SplitRowsIn(0, a.paneHeight())
	if lower == 0 {
		t.Fatalf("the column is not stacked: upper %d lower %d", upper, lower)
	}
	x, y := cellOfText(t, a, "main chat")
	if y >= upper {
		t.Fatalf("the room's composer title is at row %d, not in the upper pane (%d rows)", y, upper)
	}

	got := heldDrag(a, x, y, x+4, a.paneHeight()-2)
	if !got.sel.onScreen {
		t.Fatalf("sel = %+v: a press on the box's border is a screen selection", got.sel)
	}
	if got.sel.head.line >= upper {
		t.Errorf("the drag ended at row %d, inside the lower pane that starts at row %d", got.sel.head.line, upper+dividerHeight)
	}
	frame, lit := strings.Split(got.assembleFrame(), "\n"), strings.Split(got.View(), "\n")
	for y := upper; y < len(frame); y++ {
		if frame[y] != lit[y] {
			t.Errorf("row %d is below the upper pane and was highlighted", y)
		}
	}

	lx, ly := cellOfText(t, a, "@agent02")
	low := heldDrag(a, lx, ly, lx+4, 0)
	if low.sel.onScreen && low.sel.head.line <= upper {
		t.Errorf("a drag begun in the lower pane reached row %d, into the upper pane (%d rows)", low.sel.head.line, upper)
	}
}

// Out the other way - up and to the left, over main chat - a drag stops at the pane's own top
// left: the same clamp, on the sides the first test did not carry it past.
func TestADragCarriedUpAndLeftStopsAtThePaneToo(t *testing.T) {
	a := splitSignIn(t)
	x0, y0 := cellOfText(t, a, "come back here")
	lo, hi := paneColumns(a, 1)

	got := heldDrag(a, x0, y0, 0, 0)
	if got.sel.head.col < lo || got.sel.head.line != 0 {
		t.Errorf("the head is at %+v, outside the pane's columns %d..%d and rows", got.sel.head, lo, hi)
	}
	text := got.screenSelectedText()
	for _, leak := range []string{roomWord, "bea", "all · 3"} {
		if strings.Contains(text, leak) {
			t.Errorf("the copy holds %q from beside or above the pane:\n%s", leak, text)
		}
	}
	if rows := leaks(got.assembleFrame(), got.View(), lo, hi); len(rows) > 0 {
		t.Errorf("the highlight reached outside the pane (%d..%d): %s", lo, hi, strings.Join(rows, "; "))
	}
}

// A drag begun on the strip stays on the strip and notice rows: it cannot run up into the panes.
func TestADragFromTheStripStaysUnderThePanes(t *testing.T) {
	a := splitSignIn(t)
	_, y := cellOfText(t, a, "idle")

	got := heldDrag(a, 3, y, a.layout.Width-1, 0)
	if got.sel.head.line < a.paneHeight() {
		t.Errorf("the head is at row %d, in the panes (they end at row %d)", got.sel.head.line, a.paneHeight()-1)
	}
	if text := got.screenSelectedText(); strings.Contains(text, roomWord) || strings.Contains(text, "MCP") {
		t.Errorf("the copy holds the panes' text:\n%s", text)
	}
	plain, lit := strings.Split(got.assembleFrame(), "\n"), strings.Split(got.View(), "\n")
	for y := range a.paneHeight() {
		if plain[y] != lit[y] {
			t.Errorf("row %d is in the panes and was highlighted by a drag that began under them", y)
		}
	}
}

// A drag that begins on a roster header and leaves the roster is a drag, never the click that
// picks the channel: carried out of the surface it clamps back onto the cell it began on.
func TestADragOutOfTheRosterFromAHeaderIsNotAClick(t *testing.T) {
	a := rosterApp(t)
	a.room.channel = "backend"
	y, x0 := searchBarRows, rosterLeft(a)

	got, _ := a.mouse(pressAt(x0, y))
	got, _ = got.mouse(tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft, X: 0, Y: y})
	got, cmd := got.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: 0, Y: y})
	if got.room.channel != "backend" {
		t.Errorf("the channel is %q: a drag out of the roster picked the header it began on", got.room.channel)
	}
	if cmd == nil {
		t.Error("the release copied nothing: the drag is a selection of the cell it began on")
	}
}

// A window with no height has no pane rows; a double-click in it must not index a row that is not there.
func TestAClickInAWindowWithNoHeightIsHarmless(t *testing.T) {
	frozenClock(t)
	a := settle(fleetApp(t, 120, 30, 4).withSize(120, 0))
	for _, y := range []int{0, 1} {
		clicks(a, 0, y, 2)
	}
}
