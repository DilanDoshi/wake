package ui

// The completion menu's window: the rows of its offers a pane draws, and the line
// under them. offers is every match to the ceiling; a pane clips a menu block from
// the bottom, so the window is sized to the rows the pane has (a window taller
// than that keeps the cursor on a row nobody sees, and ↵ takes it unseen) and
// moves the least distance that shows the cursor (decisions.md, 2026-11-12).

import (
	"slices"
	"strconv"
	"strings"
)

// windowed sizes the open menu's window to its pane and scrolls it to the cursor.
// It runs where the offers, the draft or the geometry change - recompleted, a
// read or git landing, resizePanes - and never in a draw; a walk only scrolls
// (windowedTo). A card over the menu takes none of its rows: the page scrolls
// to the box instead (pagescroll.go), and a picker closes the draft.
func (a App) windowed() App {
	avail, width := completionRows, 0
	if id := a.completion.pane; a.completion.open() {
		if !a.grid.Has(id) { // the room is in the grid as its first column's top
			// Its pane is gone (⌃W, a /quit): a menu for a draft nobody holds any more,
			// and nothing to measure it against.
			a.completion = completion{pane: a.focus}.carried(a.completion) // the words stay
			return a
		}
		if w, h, ok := a.paneSize(id); ok {
			avail, width = a.menuRoom(id, w, h)-1, w // one row is the key line
		}
	}
	if a.completion.desc.on {
		a.completion = a.completion.sized(avail, width)
		return a
	}
	a.completion = a.completion.windowedTo(clamp(avail, 1, completionRows))
	return a
}

// rewindowed is Update's seam for the window: a pane's chrome grows from events no
// rebuild sees - a checklist landing, a done line, an armed cue - and the pane
// clips the menu from the bottom, so a menu on screen is measured again after
// every message. It measures nothing while no menu is up.
func (a App) rewindowed() App {
	if !a.completionUp() {
		return a
	}
	return a.windowed()
}

// windowedTo is the menu drawing rows offers, from the least move of top that
// shows the cursor, kept inside the offers.
func (c completion) windowedTo(rows int) completion {
	if c.desc.on {
		return c.windowedDescribed(rows)
	}
	c.rows = rows
	c.top = clampScroll(band{top: c.cursor, h: 1}.reveal(c.top, rows), len(c.offers), rows)
	return c
}

// View draws it, through the same rows a card and the picker draw.
func (c completion) View(width int) string {
	if c.desc.on {
		return c.describedView(width)
	}
	shown := c.offers[c.top:min(c.top+c.rows, len(c.offers))]
	rows := make([]string, 0, len(shown)+1)
	for i, offer := range shown {
		rows = append(rows, optionRow(c.rowLabel(offer, width), width, c.top+i == c.cursor, false, CompletionStyle))
	}
	return strings.Join(append(rows, detailRow(c.keyLine(), width)), "\n")
}

// keyLine is the menu's own advertisement, with what the window leaves out folded
// into it, and which way - two rows for that would be a row per menu spent on
// chrome. Below is what ↓ reaches; more is what only typing does (matches past
// the ceiling, names git never indexed). A listing the read cut says so, and
// does not ask for typing: typing narrows the 512 entries read, it never reads
// the rest.
func (c completion) keyLine() string {
	below := len(c.offers) - c.top - c.drawn()
	counts := []string{countWords(c.top, below)}
	if c.cut {
		counts = append(counts, "listing cut at "+strconv.Itoa(pathScanMax))
	}
	if c.more > 0 {
		counts = append(counts, "+"+strconv.Itoa(c.more)+" more")
	}
	line := joinedWords(" · ", counts...)
	if c.more > 0 {
		line = joinedWords(" - ", line, keepTyping)
	}
	if line == "" {
		return completionKeys
	}
	return line + hintSep + completionKeys
}

// drawn is how many offers the window draws: the rows it has for a flat menu, and
// what the entries' heights left room for in a two-column one.
func (c completion) drawn() int {
	if c.desc.on {
		return c.desc.fit
	}
	return min(c.rows, len(c.offers)-c.top)
}

// joinedWords is the parts that say something, joined.
func joinedWords(sep string, parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), sep)
}
