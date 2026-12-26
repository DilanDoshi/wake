package ui

// How tall the query box is, and how much of a draft it takes to know.

import (
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/x/ansi"
)

// drawnRows is how many rows View(width) draws, counted from the text area's height and the
// rows around it. A pane asks it on every key and every frame to budget its chrome, so it
// must not draw the box to find out: that laid the whole draft out twice a key, and once more
// a frame. TestDrawnRowsIsTheHeightViewDraws holds it to View.
func (c Composer) drawnRows(width int) int {
	c = c.SetWidth(width)
	return c.ta.Height() + c.overhead() + barRows(c.bar)
}

const (
	// headSlack is how many rows past the bound a draft's head must lay out to before the rest
	// of the draft cannot change the rows counted: wrap lays a line out a rune at a time, so a
	// head cut anywhere has every row but its last one or two as the whole draft has them.
	headSlack = 3

	// headEnd closes a head that is not the whole draft, on a line of its own: the row it lands
	// on is where the head's layout ends, and it falling outside the probe's window says the
	// head laid out to headSlack rows past the bound or more. A private use character, which a
	// draft holding one only makes measured over more of itself.
	headEnd = "\ue000"
)

// headRows is draftRows over as little of value as decides it. The probe counts the rows of the
// first bound of the layout, so the draft's start answers for all of it once that start lays
// out to bound+headSlack rows. A rune is not always a cell - a combining mark, a joiner, a
// zero-width space are none, and a head of them lays out to a row or two however long - so how
// much of the start is enough is asked of the layout, not of the runes: a head of
// (bound+headSlack)*(width+1) runes to begin with, and twice as many until it lays out far
// enough or is the draft.
func (c Composer) headRows(value string, bound int) int {
	for keep := (bound + headSlack) * (max(c.taWidth, 1) + 1); ; keep *= 2 {
		head, whole := firstRunes(value, keep)
		if rows, enough := c.probeRows(head, whole, bound); enough {
			return rows
		}
	}
}

// firstRunes is the first n runes of s, and whether that is all of it.
func firstRunes(s string, n int) (string, bool) {
	for i := range s {
		if n == 0 {
			return s[:i], false
		}
		n--
	}
	return s, true
}

// probeRows lays head out in a text area of its own and counts the rows of its first bound that
// hold anything (see draftRows). A head that is not the whole draft is closed by headEnd and
// drawn headSlack rows taller, and enough is false when headEnd shows: it laid out to fewer
// rows than the answer can be read from.
func (c Composer) probeRows(head string, whole bool, bound int) (rows int, enough bool) {
	lines := strings.Split(head, "\n")
	for i, ln := range lines {
		if ln == "" {
			lines[i] = blankLineProbe
		}
	}
	height := bound
	if !whole {
		lines = append(lines, headEnd)
		height += headSlack
	}

	probe := textarea.New()
	probe.Prompt = c.ta.Prompt
	probe.ShowLineNumbers = false
	probe.SetWidth(c.taWidth)
	probe.SetHeight(height)
	probe.SetValue(strings.Join(lines, "\n"))

	bare := strings.TrimRight(c.ta.Prompt, " ")
	last := 0
	for i, row := range strings.Split(ansi.Strip(probe.View()), "\n") {
		if !whole && strings.Contains(row, headEnd) {
			return 0, false
		}
		if i < bound && strings.TrimRight(row, " ") != bare {
			last = i + 1
		}
	}
	return max(last, 1), true
}
