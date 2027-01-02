package ui

// A selection: where a drag started, where the pointer is, and the text
// between them.

import (
	"strings"

	"github.com/DilanDoshi/wake/internal/render"

	"github.com/charmbracelet/x/ansi"
)

// point is a place in a transcript: an absolute index into transcript.lines,
// and a column local to the pane it was taken in.
//
// Absolute rather than a screen row because chunked never renumbers, so a
// selection needs no maintenance as events arrive - which is what lets a
// highlight ride up the screen while the pane keeps following its agent.
type point struct{ line, col int }

// selection is a live drag, or the highlight one left behind. The zero value
// selects nothing; pane is a DM id, and "" is the room.
type selection struct {
	pane         string
	anchor, head point

	// refocused marks a selection whose opening press moved the keys to this
	// pane. A click that changed focus only focuses; opening the run or result
	// under the pointer is a second click, once the pane already holds the keys.
	// Without it, clicking a pane to read it expanded whatever run sat under the
	// cursor - see clickedTool.
	refocused bool

	// bannerHit marks a press that landed on the follow banner - decided once,
	// at press time, from the same freshly measured geometry the draw used
	// (transcriptRows), rather than re-derived from the DM's own stored
	// transcript at release. The stored one is stale whenever chrome has moved
	// without a resize (a preview row, the working line), which is
	// transcriptRows's own reason to exist - re-deriving at release would put
	// the banner back on the wrong side of that gap. See followbanner.go.
	bannerHit bool

	// inComposer marks a selection taken inside a pane's query box rather than
	// its transcript. Its point.line is a draft-row index and point.col is a
	// column into the typed text (0 is the first character after the "> "
	// prompt), so the same marked/covers/selectedText machinery reads it. See
	// composersel.go.
	inComposer bool

	// onScreen marks a selection over the assembled frame rather than a pane's
	// own transcript or query box - the roster, the sidebars, the status bar,
	// the awareness strip, a card, a menu: every rendered surface that is not
	// one of the two scrolling ones. Its point is an absolute (row, column) on
	// screen, so nothing follows it and the highlight is drawn once over the
	// frame. See screensel.go.
	onScreen bool

	// within is the surface an onScreen selection began in, which a drag never
	// leaves: the head is clamped into it and each row is cut to its columns.
	within rect

	// span marks a selection a double- or triple-click took - a word or a row -
	// which is a selection even when it is one cell wide. A screen drag that left
	// its surface and was clamped back onto the cell it began on is one too.
	// See multiclick.go.
	span bool
}

// marked is a selection with its ends ordered, half-open in both axes.
//
// Not "span": roster.go has one of those already, and it is the slice of
// agents a column has room for rather than a range of text.
//
// hi above zero bounds every row to the columns [lo, hi): the surface a screen
// selection began in. A transcript or query-box selection leaves both at zero.
type marked struct {
	from, to point
	lo, hi   int
}

// lineEnd in a marked column means "to the end of this line", which is what
// every line but the last one takes. Only a caller knows how wide its line is.
const lineEnd = -1

// empty reports a press and release on one cell: a click, which focuses a pane
// and selects nothing.
func (s selection) empty() bool { return s.anchor == s.head && !s.span }

// marked orders the two ends and makes the range half-open.
//
// The ends are stored as the cells they are, so a continued drag still knows
// which one the pointer is on. Only this knows the convention: the end column
// gains one, because the cell under the pointer is part of what an operator
// dragging across four characters expects to get.
func (s selection) marked() marked {
	from, to := s.anchor, s.head
	if to.line < from.line || (to.line == from.line && to.col < from.col) {
		from, to = to, from
	}
	to.col++
	m := marked{from: from, to: to}
	if s.onScreen {
		m.lo, m.hi = s.within.c0, s.within.c1
	}
	return m
}

// covers is the columns of one line inside the selection, and whether it is in
// it at all. A c1 of lineEnd means the rest of the line.
func (m marked) covers(line int) (c0, c1 int, ok bool) {
	if line < m.from.line || line > m.to.line {
		return 0, 0, false
	}
	c0, c1 = 0, lineEnd
	if line == m.from.line {
		c0 = m.from.col
	}
	if line == m.to.line {
		c1 = m.to.col
	}
	if m.hi > 0 {
		c0 = max(c0, m.lo)
		if c1 == lineEnd {
			c1 = m.hi
		}
	}
	return c0, c1, true
}

// selectedText is what a selection covers, ready for the clipboard: styling
// stripped, and the pad lipgloss adds to every line trimmed. lines are rendered
// transcript lines and first is the absolute index of lines[0].
//
// The trim is not cosmetic. Every line in a pane is rendered to the pane's
// width, so without it a two-word copy arrives as two words and forty spaces.
//
// joins, when not nil, says how each line follows the one above it and how
// much of its lead is layout (see copytext.go); nil keeps every row break.
func selectedText(lines []string, first int, m marked, joins []render.Rejoin) string {
	var b strings.Builder
	started := false
	for i, l := range lines {
		c0, c1, ok := m.covers(first + i)
		if !ok {
			continue
		}
		if c1 == lineEnd {
			c1 = ansi.StringWidth(l)
		}
		j := hardBreak
		if joins != nil {
			j = joins[i]
		}
		if started {
			b.WriteString(j.Sep)
		}
		text := strings.TrimRight(withoutPlaceholders(ansi.Strip(ansi.Cut(l, c0, c1))), " ")
		b.WriteString(dropSpaces(text, j.Lead-c0))
		started = true
	}
	return b.String()
}

// dropSpaces removes up to n leading spaces - the layout lead a selection
// starting inside it took.
func dropSpaces(s string, n int) string {
	for ; n > 0 && strings.HasPrefix(s, " "); n-- {
		s = s[1:]
	}
	return s
}

// clampedTo holds both ends inside a pane. A drag into the next column
// continues at this pane's edge rather than being abandoned, which is also the
// only way to select a full-width line without landing on its last cell.
func (s selection) clampedTo(width int) selection {
	s.anchor.col = min(max(s.anchor.col, 0), width-1)
	s.head.col = min(max(s.head.col, 0), width-1)
	return s
}
