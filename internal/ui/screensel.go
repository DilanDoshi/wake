package ui

// Selecting text anywhere on the frame.
//
// The transcript and the query box each carry their own selection, anchored to
// what they draw (transcript.lines indices, draft-row indices) so a highlight
// follows its text as the pane scrolls and events arrive. Everything else Wake
// draws - the roster, the sidebars, the status bar, the awareness strip, a
// card, a menu, a preview, the composer's borders - is chrome that neither
// scrolls nor renumbers, so it needs none of that: a drag over it anchors to an
// absolute (row, column) on screen, and the highlight is drawn once over the
// assembled frame rather than by any one pane.
//
// A screen selection belongs to the surface it began in (owner's 2026-12-30 report): the press
// records it as selection.within, the head is clamped into it and every row is cut to its columns.
//
// It reuses selection/marked/covers/selectedText unchanged; only the anchor's
// meaning differs, which is what onScreen records. A press routes here when it
// is neither a transcript row nor a query-box draft row nor a divider - the
// three surfaces with a gesture of their own - so this is the fallback that
// makes "everything is selectable" true without a geometry mapper per surface.
//
// It reads the frame live rather than snapshotting it: chrome is redrawn on
// every fleet report, so like a terminal's own selection it follows the cells
// and copies whatever stands under them at release. The one thing resolved at
// *press* is a roster click's target (rosterHit) - the roster reorders by
// attention, so a click must open the row that was pressed, not whoever slid
// onto it before the button came up.

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// rect is a span of the frame: the columns [c0, c1) and the rows [r0, r1).
type rect struct{ c0, c1, r0, r1 int }

// point is the cell of the frame nearest a terminal cell that lies inside r.
func (r rect) point(x, y int) point {
	return point{
		line: clamp(y, r.r0, max(r.r1-1, r.r0)),
		col:  clamp(x, r.c0, max(r.c1-1, r.c0)),
	}
}

// startScreenSelection takes the anchor a drag over chrome runs from, and the
// surface it may not leave. Nothing follows it, so there is no pane, no scroll
// and no draft row to record - just the cell the press landed on.
func (a App) startScreenSelection(x, y int) App {
	within := a.screenSpan(x, y)
	p := within.point(x, y)
	a.sel, a.selecting = selection{onScreen: true, within: within, anchor: p, head: p}, true
	return a
}

// extendScreenSelection moves the end the pointer is on, clamped to the surface
// the press landed in. Unlike the transcript it does not scroll a pane off its
// edge - the frame is nailed down, there is nowhere further to reach.
func (a App) extendScreenSelection(x, y int) App {
	p := a.sel.within.point(x, y)
	// A pointer that left the surface is clamped onto its edge; clamped onto the press cell
	// it is still the drag it was, never a click.
	a.sel.span = a.sel.span || (p == a.sel.anchor && (p.col != x || p.line != y))
	a.sel.head = p
	return a
}

// screenSpan is the surface the frame cell (x, y) belongs to: a pane (its own
// rows in a stacked column), the roster or the workspaces sidebar, or the strip
// and notice rows that run edge to edge under the panes. Each leaves out the
// divider glyph beside it. A drag is confined to it, and a double- or
// triple-click reads its word or row in it, so neither runs across a divider.
func (a App) screenSpan(x, y int) rect {
	w, h := a.layout.Width, max(a.paneHeight(), 0)
	if y >= h {
		return rect{0, w, h, a.layout.Height}
	}
	r := a.regions()
	switch region, at := a.layout.Hit(r, x); region {
	case RegionRoster: // the divider is its first cell
		return rect{w - r.Roster + dividerWidth, w, 0, h}
	case RegionGroups: // and this one's last
		return rect{0, r.Groups - dividerWidth, 0, h}
	case RegionPane:
		if id, _, _, ok := a.paneAt(at, y); ok {
			if left, top, width, rows, ok := a.paneRect(id); ok {
				return rect{left, left + width, top, top + rows}
			}
		}
	}
	return rect{0, w, 0, h}
}

// screenSelectedText is what the current screen drag covers, off the frame as
// it is drawn - styling stripped and the pad trimmed, selectedText's own rule,
// with a link the surface wrapped joined back into one line (linkrows.go). Read
// live at release rather than snapshotted: chrome does not change under a drag
// the way a transcript appends, but reading it off the frame is what keeps this
// in step with what the highlight drew.
func (a App) screenSelectedText() string {
	rows, joins := rejoinLinks(strings.Split(a.assembleFrame(), "\n"), a.sel.within)
	return selectedText(rows, 0, a.sel.marked(), joins)
}

// rosterHit is the header or dispatch row a press landed on, resolved at press
// time (see pressRoster) and acted on by screenClick on an empty release. Resolved at
// press because the roster reorders by attention on every fleet report, so
// resolving on release would open whatever agent slid onto that row in the
// window between the two.
type rosterHit struct {
	id, name, dispatch, header string
	box                        string // the box of the row pressed
	ok                         bool
}

// pressRoster is a press on the right sidebar. An agent's own row arms a drag and
// takes no selection; any other row takes a screen selection so its text can be
// copied, and a header or dispatch row resolves its click on release. The target
// is resolved *now*, not then: the roster reorders by attention on every fleet
// report, so a report between press and release would otherwise open whatever
// agent slid onto the row. See screenClick.
func (a App) pressRoster(x, y int) App {
	if y < a.searchRows() { // the search bar: the keys move to it, from whatever else read them
		a = a.closeModalsExcept(onlyTheBar).closeResume()
		a.sideSearch.Focus = true
		return a.cleared()
	}
	if d, ok := a.dragSource(y); ok {
		a.dragged = d
		a.dragged.x0, a.dragged.y0 = x, y
		return a.cleared()
	}
	a = a.startScreenSelection(x, y)
	if spot, ok := a.clickedRow(y); ok {
		a.rosterHit = rosterHit{id: spot.agent.ID, name: spot.agent.Name, dispatch: spot.dispatch, header: spot.header, box: spot.agent.Box(), ok: true}
	}
	return a
}

// screenClick does what a click - a press and release on one cell - means for
// the chrome it landed on. Only the roster has one: a dispatch row opens its
// agent here, as it always has, and a header row picks the channel it names (an
// agent's own row is a drag source and opens in a new column, or in place of the
// pane shown in a one-column window: agentdrag.go).
// Every other surface has no click action, so a click on it does nothing and
// leaves no highlight, exactly as a click in the transcript that hits no folded
// tool does.
func (a App) screenClick() App {
	h := a.rosterHit
	if !h.ok {
		return a
	}
	if h.header != "" {
		return a.selectChannel(h.header)
	}
	// It may have ended between press and release; opening a name the fleet no
	// longer has would focus nothing.
	if _, ok := a.fleet.Agent(h.id); !ok {
		return a
	}
	a = a.openDMWith(h.id, h.name)
	// Both fields together, always - the pair openDMWith's own comment argues:
	// a click that resolved to no dispatch must not leave the previous agent's
	// attached to this one.
	a.roster.Selected, a.roster.Box, a.roster.SelectedTask = h.id, a.boxOf(h.id, h.box), h.dispatch
	return a.viewingPicked(h.id)
}

// overlayScreenSelection draws the highlight of a screen selection over the
// assembled frame. A no-op for every other kind, and for none at all, so it
// costs nothing on a frame that is not being screen-selected - the one place a
// price would multiply by thirty is per token, not per selection.
func (a App) overlayScreenSelection(frame string) string {
	if !a.sel.onScreen || a.sel.empty() {
		return frame
	}
	m := a.sel.marked()
	lines := strings.Split(frame, "\n")
	for i := range lines {
		c0, c1, ok := m.covers(i)
		if !ok {
			continue
		}
		if c1 == lineEnd {
			c1 = ansi.StringWidth(lines[i])
		}
		lines[i] = highlighted(lines[i], c0, c1)
	}
	return strings.Join(lines, "\n")
}
