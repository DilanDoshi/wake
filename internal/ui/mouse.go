package ui

// The mouse: the wheel, a click, a drag on the divider, and a drag across text.

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	// wheelLines is how far one notch of the wheel moves a transcript.
	wheelLines = 3

	// noDrag is App.dragAt with no hand on any divider.
	noDrag = -1

	// edgeLines is how far a drag at a pane's edge scrolls it per motion or
	// tick, so a selection can reach further than the window it started in.
	edgeLines = 1
)

// mouse handles the wheel, a press, a drag and a release.
//
// # Why motion is handled here and not forwarded
//
// bubbletea v1.3.10 offers only mouse modes 1002 and 1003, and 1002 already
// reports motion while a button is held. There is no wheel-only mode to fall
// back to, so enabling the click that starts a divider drag necessarily enables
// a message per cell crossed while dragging. Two things make that affordable
// and both are load-bearing: nothing here forwards motion into a text area,
// which would be work per mouse pixel for no behaviour; and a divider drag
// changes only the pending geometry, so the expensive half waits out the
// settle.
//
// A text drag is the third thing motion now means, and it is the one that does
// *not* wait: a highlight lagging 80ms behind the pointer would feel broken,
// and unlike a width change there is nothing expensive on the far side to
// defer. Its cost is bounded by the pane's height rather than the
// conversation's length - see transcript.view.
//
// Everything the mouse can produce is consumed here rather than falling through
// to the composer, for the same reason.
func (a App) mouse(m tea.MouseMsg) (App, tea.Cmd) {
	// The board owns the whole frame while it is up, so a click or a wheel is
	// the board's: a drag reaching the divider logic would resize panes that
	// are not drawn. See board.go.
	if a.board.Up {
		return a.boardMouse(m)
	}
	if m.Action == tea.MouseActionMotion {
		a.clicks = clickRun{} // any drag - text or divider - ends a click run; see multiclick.go
	}
	switch {
	case m.Button == tea.MouseButtonWheelUp:
		return a.scroll(wheelLines, m.X, m.Y), nil
	case m.Button == tea.MouseButtonWheelDown:
		return a.scroll(-wheelLines, m.X, m.Y), nil
	case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft:
		return a.pressedBy(m), nil
	case a.dragged.id != "" && (m.Action == tea.MouseActionRelease || m.Action == tea.MouseActionMotion):
		return a.dragMouse(m), nil
	case m.Action == tea.MouseActionRelease && a.pins.held.id != 0 && (m.Button == tea.MouseButtonLeft || m.Button == tea.MouseButtonNone):
		return a.pinReleased(m.X, m.Y)
	case m.Action == tea.MouseActionRelease:
		// The button may be reported as None here: X10 encoding loses which one
		// was let go of, and there is only one drag to end.
		return a.letGo().released()
	case m.Action == tea.MouseActionMotion && a.dragAt != noDrag:
		if m.Button == tea.MouseButtonNone {
			// 1002 reports motion only while a button is held, so this is a
			// release that never arrived - under 1003, or from a terminal that
			// swallowed it. Ending the drag here is what stops every later
			// motion from moving a divider nobody is holding.
			return a.letGo(), nil
		}
		if a.dragRows {
			// A rule moves rows, and rows are the half of a geometry change that
			// costs nothing: only a *width* change re-wraps a transcript. So it
			// applies at once rather than through the settle - see changeGeometry.
			a.layout = a.layout.DragRule(a.dragAt, m.Y, a.paneHeight())
			return a.resizePanes(), nil
		}
		return a.changeGeometry(a.pending.withSplitAt(a.layout, a.regions(), a.dragAt, m.X))
	case m.Action == tea.MouseActionMotion && a.selecting:
		if m.Button == tea.MouseButtonNone {
			// A release that never arrived, read the way a divider drag reads
			// one: end it here rather than extending a selection nobody holds.
			return a.endSelection()
		}
		return a.extendSelection(m.X, m.Y)
	}
	return a, nil
}

// letGo ends a hand on a divider or a rule. A divider drag that moved commits
// now rather than when its settle lands: the settle coalesces motions, and none
// follow a release. The generation moves, so that timer finds nothing to do. A
// window drag in flight keeps the settle, for its width and the split with it.
func (a App) letGo() App {
	moved := a.dragAt != noDrag && !a.dragRows && a.pending.width == a.layout.Width &&
		!slices.Equal(a.pending.weights, a.layout.Weights)
	a.dragAt, a.dragRows = noDrag, false
	if !moved {
		return a
	}
	a.geoGen++
	return a.applyGeometry()
}

// draggingRows reports whether the hand on the mouse is on a stacked column's
// rule rather than on a divider between columns.
func (a App) draggingRows() bool { return a.dragAt != noDrag && a.dragRows }

// rowsOf is how a stacked column's height is divided, for a caller that knows
// which column it means.
func (a App) rowsOf(col int) (top, bottom int) {
	return a.layout.SplitRowsIn(col, a.paneHeight())
}

// press routes a click by which region it landed in: it takes hold of the
// divider, or moves the focus to the pane it landed in and takes an anchor
// there for a drag that may follow.
//
// It is no longer the only path to a focus change - ⇧←→ are the keyboard's, and a
// two-pane window whose room could never take a keystroke was one where @all
// was unreachable for as long as a DM was open. Both go through App.withFocus,
// so a click and a key leave the same state behind.
//
// A click on an agent in the activity sidebar opens its conversation in a new
// column, and a drag of it places it (agentdrag.go) - what noPaneAdvice has told
// operators to do since Phase 2 while nothing here took the y coordinate. The
// workspaces sidebar still answers nothing: a workspace is not a conversation and
// there is no verb for one yet.
func (a App) press(x, y int) App {
	a.rosterHit = rosterHit{}  // a fresh press; only a roster press below re-arms it
	a.pins.held = pinTarget{}  // and no pin is held until a press on one says so
	a.dragged = agentDrag{}    // and no agent is held until a roster press says so
	a.selecting = false        // and a new gesture: a drag whose release was lost is over
	a.sideSearch.Focus = false // the search bar holds the keys only while a press lands on it
	r := a.regions()
	switch region, at := a.layout.Hit(r, x); region {
	case RegionDivider:
		// A divider is a divider only over the panes it separates - it is drawn to
		// paneHeight. Below that the same column is the awareness strip or the
		// notice row, which is selectable chrome, not a handle to resize (Hit
		// classifies by x alone, so it cannot tell the two apart on its own).
		if y >= a.paneHeight() {
			a = a.startScreenSelection(x, y)
		} else {
			// A width change for both panes, and a width change clears the
			// highlight: the drag's re-wrap renumbers the lines it is anchored to.
			a.dragAt, a.dragRows, a.sel = at, false, selection{}
		}
	case RegionPane:
		id, top, height, ok := a.paneAt(at, y)
		if !ok {
			// Between the two halves of a stacked column: the rule, which is a
			// thing to take hold of rather than a pane to focus. It belongs to
			// neither conversation, which is what makes it draggable.
			a.dragAt, a.dragRows = at, true
			return a
		}
		// The workflow view is drawn over this pane's transcript, so a press is
		// the view's and never an anchor into text nobody can see: it copies as
		// chrome does, anchored before the keys move (startSelection's rule).
		if a.workflowIn(id) {
			return a.startScreenSelection(x, y).workflowPress(id, at, top, height, x, y, r)
		}
		if a.helpIn(id) { // the same, with no cursor to move
			return a.startScreenSelection(x, y).helpPress(id)
		}
		// The anchor is taken before the keys move, because the frame that was
		// clicked is the one drawn *before* the move: refocus re-sizes the panes,
		// and a picker belongs to whichever pane holds the keys - so measuring
		// after it counts another pane's menu against this one.
		//
		// refocused is whether this press moves the keys to a pane that did not
		// hold them: a click that changes focus only focuses, and does not also
		// open the run under the pointer. Read here, before the move, for the
		// same reason the anchor is. See clickedTool.
		refocused := a.focus != id
		a = a.startSelection(id, at, top, height, x, y, r, refocused)
		a.fleet = a.fleet.Focus(fleetFocusOf(id))
		a = a.refocus(id)
	case RegionRoster:
		a = a.pressRoster(x, y)
	case RegionGroups:
		a = a.startScreenSelection(x, y)
	case RegionNone:
	}
	return a
}

// paneAt is the conversation in a column at a terminal row, where its own rows
// start, and how many it was given.
//
// The rule between two stacked panes belongs to neither, so a click on it moves
// nothing - the same answer a click between two columns gets, read the other
// way. The top and the height are what a text drag needs: a screen row is only
// a transcript line once you know where the pane starts.
func (a App) paneAt(col, y int) (id string, top, height int, ok bool) {
	if col < 0 || col >= len(a.grid.Cols) {
		return "", 0, 0, false
	}
	h := a.paneHeight()
	c := a.grid.Cols[col]
	if c.Bottom == "" {
		return c.Top, 0, h, true
	}
	upper, lower := a.layout.SplitRowsIn(col, h)
	switch {
	case lower == 0 || y < upper:
		return c.Top, 0, upper, true
	case y < upper+dividerHeight:
		return "", 0, 0, false
	default:
		return c.Bottom, upper + dividerHeight, lower, true
	}
}

// scroll moves the transcript under the pointer by lines, negative for
// forwards.
//
// Under the pointer rather than focused, which only became a distinction worth
// making with a grid: with one conversation the two were the same pane, and
// with four on screen scrolling the focused one while reading another is the
// wrong pane every time. It moves no keys - reading is not focusing, and a wheel
// that stole the focus would send the next keystroke somewhere nobody chose.
//
// The right sidebar scrolls itself, and only when its roster overflows. A
// pointer over the strip, a divider or a rule scrolls the focused pane, which is
// the honest fallback: there is no transcript under it to move.
func (a App) scroll(lines, x, y int) App {
	id, under := a.focus, false
	col, top, height := 0, 0, 0
	// Where the columns are drawn: mid-drag the divider is ahead of the layout.
	switch region, at := a.layout.Hit(a.frameRegions(a.regions()), x); {
	case region == RegionRoster && y < a.paneHeight(): // the sidebar's own rows; see rosterscroll.go
		return a.wheelRoster(lines)
	case region == RegionPane:
		col = at
		id, top, height, under = a.paneAt(at, y)
		if !under {
			id = a.focus
		}
	}
	if a.workflowIn(id) { // the view covers that transcript; see workflowWheel
		return a.workflowWheel(lines > 0)
	}
	if a.helpIn(id) { // and so does this one
		return a.helpWheel(lines > 0)
	}
	if under {
		if next, took := a.scrollDraft(id, col, top, height, lines, y); took {
			return next
		}
		if next, moved := a.scrollPage(id, lines); moved {
			return next
		}
		return a.scrollPane(id, lines)
	}
	return a.scrollFocused(lines)
}

// scrollPane moves one conversation's scrollback, the room's for "".
func (a App) scrollPane(id string, lines int) App {
	if a.isRoom(id) {
		return a.withRoomAt(id, a.roomAt(id).ScrollUp(lines))
	}
	return a.withDM(id, a.dms[id].ScrollUp(lines)).windowScrolled(id, lines < 0)
}

// columnOf is the column a conversation is drawn in, and 0 - the room's - for
// one that is not on screen.
func (a App) columnOf(id string) int {
	return max(slices.IndexFunc(a.grid.Cols, func(c Column) bool {
		return c.Top == id || c.Bottom == id
	}), 0)
}

// transcriptIn is one conversation's scrollback, the room's for "".
func (a App) transcriptIn(id string) transcript {
	if a.isRoom(id) {
		return a.roomAt(id).tr
	}
	if d := a.dms[id]; d != nil {
		return d.tr
	}
	return transcript{} // a conversation let go with its pane, which a stale id may still name
}

// selectionIn is the selection resolved for one pane: nothing unless the drag
// was taken in that pane.
//
// This is the whole of what a pane knows about selection, which is what keeps
// transcript a pure value that has never heard of a pane or an id.
func (a App) selectionIn(id string) marked {
	if a.sel.empty() || a.sel.inComposer || a.sel.onScreen || a.sel.pane != id {
		return marked{}
	}
	return a.sel.marked()
}

// startSelection takes the anchor a drag will run from.
//
// The transcript is the pane's first row: the card, the picker and the
// completion menu are all pinned above the *composer* now (see menuBlock), not
// above the transcript, so there is nothing to offset the anchor by. It used to
// measure paneChrome here, and every drag in a pane moved by a card's height the
// moment an agent asked something - while somebody was reading that very pane.
//
// It is the transcript's *rows* that are text, though, and a pane is a whole
// column. pointIn clamps a row under the transcript - the working line, the
// menu, the composer - into a real line, so a drag across the query bar once
// highlighted and copied an answer nobody dragged over, the further back the
// reader had scrolled the further from the pointer it landed. So a press below
// the transcript no longer clamps into it: the query box's own draft rows take
// a composer selection (see startComposerSelection), and the chrome around them
// - the menu, the preview, the working line, the borders - still takes nothing.
//
// The count is App.transcriptRows rather than the transcript's own height,
// which a card or a completion menu shortens without resizing.
func (a App) startSelection(id string, col, top, height, x, y int, r Regions, refocused bool) App {
	moved, boxAway := a.pageHides(id)
	if moved { // its rows are not where the transcript's anchors read them
		return a.startScreenSelection(x, y)
	}
	rows := a.transcriptRows(id, r.Cols[col], height)
	if y >= top+rows {
		if boxAway { // a card taller than its pane has no composer under it
			return a.startScreenSelection(x, y)
		}
		if hit, ok := a.pinHitAt(id, y-top-rows, x-a.layout.PaneLeft(r, col)); ok {
			hit.x, hit.y, hit.refocused = x, y, refocused
			a.pins.held, a.sel = hit, selection{}
			return a // a click and nothing else: its release says whether it was a dismissal or a fold
		}
		// Below the transcript is chrome and the query box. The box's own draft
		// rows are text you typed and select like the transcript; the menu, the
		// preview, the working line and the borders around them are not.
		return a.startComposerSelection(id, col, top, height, x, y, r)
	}
	a.selTop, a.selRows = top, rows
	a.edge.x, a.edge.y = x, y // a tick left by the last drag serves this one from here
	p := a.pointIn(id, x-a.layout.PaneLeft(r, col), y)
	a.sel, a.selecting = selection{
		pane: id, anchor: p, head: p, refocused: refocused,
		bannerHit: y == top+rows-1 && a.bannerShowing(id, rows),
	}, true
	return a
}

// bannerShowing reports whether a pane's follow banner draws on its own last
// transcript row at rows - the height transcriptRows just measured for this
// press, rather than the DM's own possibly-stale stored one. See
// followbanner.go.
func (a App) bannerShowing(id string, rows int) bool {
	if a.isRoom(id) { // main chat's and a team chat's count banner: roomcatchup.go
		tr := a.roomAt(id).tr
		tr.height = rows
		return tr.followLine() >= 0
	}
	dm, ok := a.dms[id]
	if !ok {
		return false
	}
	tr := dm.tr
	tr.height = rows
	return tr.followLine() >= 0 || dm.win.detached
}

// extendSelection moves the end the pointer is on, scrolling the pane when the
// drag reaches its edge so a selection can reach further than one window, and
// keeps scrolling while it is held there - see edgescroll.go.
//
// The edge is selRows, the window the drag was *taken* in - selTop's own rule -
// rather than a fresh measurement: a motion message arrives per cell crossed,
// and re-rendering a pane's chrome on each one is the work per mouse pixel this
// file is written to avoid. Chrome that moves mid-drag (a preview growing a
// row) leaves the edge a row or two out for the rest of that drag, which is
// where the stored height it used to read was already.
func (a App) extendSelection(x, y int) (App, tea.Cmd) {
	if a.sel.onScreen {
		return a.extendScreenSelection(x, y), nil
	}
	if a.sel.inComposer {
		return a.extendComposerSelection(x, y), nil
	}
	// Replaced, hidden, or about to be cleared by a width change still settling
	// (drawn reads the old layout until then): nothing on screen to extend.
	if a.pending.width != a.layout.Width || !slices.Contains(a.drawn(), a.sel.pane) {
		return a, nil
	}
	r := a.regions()
	col := a.columnOf(a.sel.pane)
	left := a.layout.PaneLeft(r, col)
	a.edge.x, a.edge.y = x, y
	was, rows := a.transcriptIn(a.sel.pane).scroll, a.transcriptIn(a.sel.pane).height
	if pull := a.edgePull(y, a.pointIn(a.sel.pane, x-left, y)); pull != 0 {
		a = a.scrollPane(a.sel.pane, pull)
		if a.transcriptIn(a.sel.pane).height != rows {
			a = a.remeasured(col, r) // the pull changed the preview's rows, so the window drawn is not the one pressed
		}
	}
	a.sel.head = a.pointIn(a.sel.pane, x-left, y)
	a.sel = a.sel.clampedTo(r.Cols[col])
	return a.holdAtEdge(a.transcriptIn(a.sel.pane).scroll != was)
}

// remeasured takes the dragged pane's transcript rows again, for a drag whose pull
// changed its chrome. The motion path measures once at press, not per cell.
func (a App) remeasured(col int, r Regions) App {
	if _, _, height, ok := a.paneAt(col, a.selTop); ok {
		a.selRows = a.transcriptRows(a.sel.pane, r.Cols[col], height)
	}
	return a
}

// endSelection puts what the drag took on the clipboard and leaves the
// highlight up. A click took nothing, so it copies nothing.
func (a App) endSelection() (App, tea.Cmd) {
	if !a.selecting {
		return a, nil
	}
	a.selecting = false
	if a.sel.onScreen {
		// A screen drag copies the cells it crossed; a click resolves to the
		// chrome's own gesture (a roster row opens) and takes no text.
		if a.sel.empty() {
			return a.screenClick(), nil
		}
		return a, copyToClipboard(a.screenSelectedText())
	}
	if a.sel.inComposer {
		// A drag in the query box copies its own text; a click there places the
		// caret onto the character it landed on - the box's one job the arrow keys
		// used to be the only way to do. There is no folded tool under a composer
		// to open the way there is under a transcript.
		if a.sel.empty() {
			return a.clickedComposer()
		}
		return a, copyToClipboard(a.composerSelectedText())
	}
	if a.sel.empty() {
		// A click took no text, and Claude Code spends that same gesture on
		// opening a folded tool result - "click to expand collapsed tool
		// results", in its own words. This is the only place that can tell a
		// click from a drag.
		return a.clickedTool(), nil
	}
	m := a.sel.marked()
	tr := a.transcriptIn(a.sel.pane)
	// Straight off the scrollback rather than out of the drawn window, which is
	// what lets a selection that ran past the pane's edge copy the lines it
	// scrolled to reach.
	lines, first := tr.selectionLines(m)
	if selectedText(lines, first, m, nil) == "" {
		return a, nil // the drag crossed only blank cells
	}
	spans := tr.copySpans(lines, first)
	return a, copyWhenBuilt(func() string { return selectedText(lines, first, m, rejoinsOf(spans, first, len(lines))) })
}

// clickedTool opens or folds what a click landed on: in a conversation, a
// folded run's rollup line or one tool result; in the room, a response the room
// collapsed into a pointer. It leaves everything alone when the line held none
// of those.
//
// A run is tried first because its rollup and a result are never on the same
// line - a folded run draws no results, an expanded one draws no rollup - so the
// order only decides which lookup answers, never which of two things a line is.
func (a App) clickedTool() App {
	// A click that moved the keys to this pane only focuses it: opening the run
	// or result under the pointer is a second click, once the pane already holds
	// the keys. Otherwise looking at a conversation - clicking it to read it -
	// expanded whatever run sat under the cursor, and that opened state persists,
	// so the pane came back expanded every time. See selection.refocused.
	if a.sel.refocused {
		return a
	}
	// The room folds responses rather than tool blocks, so its click resolves a
	// line to a collapsed reply and toggles that one - the per-line half of the
	// ask, where ⌃E is the stepwise, whole-room half.
	if pane := a.sel.pane; a.isRoom(pane) {
		if a.sel.bannerHit {
			return a.toNewest(pane)
		}
		if next, hit := a.roomAt(pane).toggleLine(a.sel.anchor.line); hit {
			return a.withRoomIn(pane, next)
		}
		return a
	}
	dm, ok := a.dms[a.sel.pane]
	if !ok {
		return a
	}
	// Tried first: the banner replaces whatever the transcript actually drew on
	// that line, so a run or a result registered against it is not what the
	// reader sees or clicked. Decided at press time (selection.bannerHit) and
	// not re-derived here, which would need the DM's own stored transcript -
	// stale whenever chrome has moved since the last resize. See
	// followbanner.go.
	if a.sel.bannerHit {
		return a.toNewest(a.sel.pane)
	}
	if next, hit := dm.openRun(a.sel.anchor.line); hit {
		return a.withDM(a.sel.pane, next)
	}
	if next, hit := dm.openTool(a.sel.anchor.line); hit {
		return a.withDM(a.sel.pane, next)
	}
	return a
}

// clickedComposer places the caret where a click landed in the query box, onto
// that character, and clears the highlight - a click positions where a drag
// copies. It resets the caret's blink so it shows at once at the new spot, and
// rebuilds the completion menu the way a cursor-moving key does.
func (a App) clickedComposer() (App, tea.Cmd) {
	c, ok := a.composerFor(a.sel.pane)
	if !ok {
		return a, nil
	}
	moved, blink := c.caretAtPoint(a.sel.anchor, a.cdrag.drawnDraft, a.cdrag.boxWidth).Refocus()
	return a.withComposerFor(a.sel.pane, moved).cleared().recompleted(), blink
}

// pointIn is where a screen row and a pane-local column land in a
// conversation's scrollback.
//
// The top visible line is resolved off the transcript sized the way the *draw*
// sizes it - height selRows, the chrome-adjusted count startSelection measured
// through the draw's own SetSize - not the stored transcript's own height. The
// two differ whenever chrome moves without a resize: the room grows a working
// line while any agent is busy (WithWorking is applied for the draw only), so
// the stored transcript is a working-line taller than what is on screen, and
// its top line is that many rows too low. Reading it there anchored every press
// a few rows above the pointer. Mirrors SetSize+transcript.view exactly:
// following is sampled on the stored height, then the top clamps against the
// drawn one. See transcriptRows and Room.chrome.
//
// A row off the pane lands on its nearest edge line, so a drag past an edge
// ends the highlight on a line on screen rather than on one nobody has seen.
func (a App) pointIn(id string, col, y int) point {
	y = min(max(y, a.selTop), a.selTop+a.selRows-1)
	tr := a.transcriptIn(id)
	following := tr.atBottom()
	drawn := tr.sized(tr.width, a.selRows)
	if following {
		drawn = drawn.toBottom()
	}
	first := min(max(drawn.scroll, drawn.first()), drawn.bottom())
	return point{
		line: clamp(first+y-a.selTop, tr.first(), max(tr.end()-1, tr.first())),
		col:  max(col, 0),
	}
}
