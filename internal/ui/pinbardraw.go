package ui

// Laying the bar out and drawing its rows. Pure functions of the pins, a width and
// a row budget, so the memo in pinbar.go can keep what they return.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// pinDismissHint is the box's own word for the keyboard's way of dismissing, in its
// top edge beside the click's mark; a narrow box drops it before it cuts the name.
const pinDismissHint = unpinVerb + " "

// layoutPins draws the pins, oldest first, into at most budget rows: the newest as
// a box, up to pinMaxStrips older ones as strips (or boxes, when opened), and a
// `+N more` row for the rest. When the budget is short it gives up, in this order, an
// older pin's open box, the oldest strips, the newest box's lines, and last the
// `+N more` row; budget is never below pinBudgetMin, so the newest always keeps a box.
func layoutPins(views []pinView, width, budget int) pinBlock {
	newest := len(views) - 1
	inner := max(width-4, 1)
	lines := make([][]string, len(views))
	fit := pinFit{text: make([]int, len(views)), first: max(0, newest-pinMaxStrips)}
	fit.more = fit.first > 0
	for i, v := range views {
		lines[i] = pinWrap(v.text, inner)
		switch {
		case v.open:
			fit.text[i] = len(lines[i])
		case i == newest:
			fit.text[i] = min(len(lines[i]), pinBoxRows)
		}
	}
	for fit.rows(newest) > budget && fit.shrink(newest) {
	}

	var block pinBlock
	add := func(p pinPart) {
		block.parts = append(block.parts, p)
		block.rows = append(block.rows, p.rows...)
	}
	if fit.more {
		add(pinPart{rows: []string{pinMoreRow(fit.first, width)}})
	}
	for i := fit.first; i <= newest; i++ {
		v := views[i]
		p := pinPart{id: v.id, agent: v.agent, open: v.open}
		if fit.text[i] == 0 {
			p.rows, p.cut = pinStrip(v, width)
		} else {
			p.box, p.cut = true, len(lines[i]) > fit.text[i]
			p.rows = pinBox(v, lines[i], fit.text[i], width)
		}
		add(p)
	}
	return block
}

// pinFit is a layout being fitted to its rows: how many lines of its note each
// pin's box shows (0 draws a strip), the oldest pin drawn (those before it fold),
// and whether the `+N more` row stands for them.
type pinFit struct {
	text  []int
	first int
	more  bool
}

// rows is what the layout takes as it stands: a strip one row, a box its lines and
// two edges, and the `+N more` row.
func (f pinFit) rows(newest int) int {
	n := 0
	if f.more {
		n++
	}
	for i := f.first; i <= newest; i++ {
		n++
		if f.text[i] > 0 {
			n += f.text[i] + 1
		}
	}
	return n
}

// shrink gives up one row's worth, reporting whether there was any left to give.
func (f *pinFit) shrink(newest int) bool {
	for i := f.first; i < newest; i++ {
		if f.text[i] > 0 { // an older pin opened whole goes back to a strip
			f.text[i] = 0
			return true
		}
	}
	switch {
	case f.first < newest: // the oldest strip folds into `+N more`
		f.first++
		f.more = true
	case f.text[newest] > 1:
		f.text[newest]--
	case f.more: // the count goes last
		f.more = false
	default:
		return false
	}
	return true
}

// pinWrap is a note's words wrapped to the box's inner width: one line of text,
// however it was written, broken only where the width says.
func pinWrap(text string, inner int) []string {
	flat := strings.Join(strings.Fields(oneLine(text)), " ")
	return strings.Split(ansi.Wrap(flat, inner, ""), "\n")
}

// pinHue is the pinning agent's own colour, or the accent for one with none: the
// header's colour is Wake's own, and says whose note this is.
func pinHue(v pinView) lipgloss.Style {
	if style, ok := identityStyle(v.color); ok {
		return style
	}
	return AccentStyle
}

// pinMoreRow stands for the pins folded away.
func pinMoreRow(n, width int) string {
	return HintStyle.Render(ansi.Truncate(fmt.Sprintf(" %s +%d more", pinGlyph, n), width, ellipsis))
}

// pinStrip is an older pin as one row - ` ⚑ name  the note…   ✕ ` - and whether
// the note did not fit it.
func pinStrip(v pinView, width int) (rows []string, cut bool) {
	// The row is a margin, the name, two spaces, the note, a gap of at least one, the
	// mark and a margin: the name gives way first (to leave the note one cell), so
	// a long name in a narrow pane never makes the row wider than the pane.
	head := ansi.Truncate(pinGlyph+" "+v.name, max(width-7, 1), ellipsis)
	room := max(width-lipgloss.Width(head)-lipgloss.Width(pinDismissMark)-5, 0)
	flat := strings.Join(strings.Fields(oneLine(v.text)), " ")
	if cut = lipgloss.Width(flat) > room; cut {
		flat = ansi.Truncate(flat, room, ellipsis)
	}
	gap := max(width-lipgloss.Width(head)-lipgloss.Width(flat)-lipgloss.Width(pinDismissMark)-4, 1)
	row := " " + pinHue(v).Render(head) + "  " + flat + strings.Repeat(" ", gap) + HintStyle.Render(pinDismissMark) + " "
	return []string{row}, cut
}

// pinBox is a pin as a box in its agent's colour: its name in the top edge with the
// dismissals at the right, `shown` lines of the note, and - when it is cut or open -
// the click that opens or folds it in the bottom edge.
func pinBox(v pinView, lines []string, shown, width int) []string {
	rule, edge := pinHue(v), max(width-2, 0)
	hint := " " + pinDismissHint + pinDismissMark + " "
	if edge < 24 {
		hint = " " + pinDismissMark + " "
	}
	room := max(edge-1-lipgloss.Width(hint), 1)
	label := ansi.Truncate(" "+pinGlyph+" "+v.name+" ", room, ellipsis)
	fill := max(room-lipgloss.Width(label), 0)
	out := []string{rule.Render("╭─") + rule.Bold(true).Render(label) + rule.Render(strings.Repeat("─", fill)) + HintStyle.Render(hint) + rule.Render("╮")}

	cut := len(lines) - shown
	inside := max(width-4, 1)
	for i := range shown {
		row := lines[i]
		if cut > 0 && i == shown-1 {
			tail := fmt.Sprintf(" … +%d lines", cut)
			if lipgloss.Width(tail)+2 > inside { // a pane too narrow for the count shows the cut alone
				tail = ellipsis
			}
			row = ansi.Truncate(row, max(inside-lipgloss.Width(tail), 1), "")
			if at := strings.LastIndex(row, " "); at > inside/3 {
				row = row[:at] // a word is not left half-drawn
			}
			row += HintStyle.Render(tail)
		}
		pad := strings.Repeat(" ", max(inside-lipgloss.Width(row), 0))
		out = append(out, rule.Render("│")+" "+row+pad+" "+rule.Render("│"))
	}
	verb := ""
	switch {
	case v.open:
		verb = " click to fold "
	case cut > 0:
		verb = " click to open "
	}
	if lipgloss.Width(verb)+4 > edge {
		verb = ""
	}
	bottom := rule.Render("╰─") + HintStyle.Render(verb) + rule.Render(strings.Repeat("─", max(edge-1-lipgloss.Width(verb), 0))+"╯")
	return append(out, bottom)
}
