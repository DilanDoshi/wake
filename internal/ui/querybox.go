package ui

// The box ⌃F draws, which the /model and /effort menus draw too: a titled frame
// holding a filter line, a rule and a fixed number of rows, a key line in its
// lower edge. One drawing, so the menus read as one family and a change to the
// frame is made once. What the rows are, and what ↵ does with them, stays each
// menu's own.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// queryInner is the columns one row of the box has.
func queryInner(width int) int { return max(max(width, minBlockWidth)-cardFrameWidth, 1) }

// querySize is the result rows the box holds: its list's, never the matches', so no
// keystroke can move the pane above it, bounded by what the pane has room for.
func querySize(room, listed int) int { return min(room-jumpChrome, jumpRows, listed) }

// editsQuery is whether a key is the filter line's (queryedit.go): the keys the jump box
// and the /model and /effort boxes hand to editedQuery.
func editsQuery(t tea.KeyType) bool {
	switch t {
	case tea.KeyBackspace, tea.KeySpace, tea.KeyRunes, tea.KeyLeft, tea.KeyRight, tea.KeyHome, tea.KeyEnd,
		tea.KeyDelete, tea.KeyCtrlH, tea.KeyCtrlU, tea.KeyCtrlK:
		return true
	}
	return false
}

// queryFilter is the filter line in width cells: the search glyph, what is typed or
// the hint, a caret.
func queryFilter(query string, back int, hint string, width int) string {
	const glyph = "⌕ "
	return AccentStyle.Render(glyph) + withCaret(query, back, hint, jumpCaret, width-ansi.StringWidth(glyph))
}

// queryBox is the frame around size rows, listed already windowed to them; fewer rows
// leave blank ones under them.
func queryBox(width int, head, foot, filter string, listed []string, size int) string {
	inner := queryInner(width)
	rows := append([]string{filter, HintStyle.Render(strings.Repeat("─", max(inner-1, 1)))}, filledTo(listed, size)...)
	body := lipgloss.NewStyle().PaddingLeft(1).Render(strings.Join(rows, "\n"))
	return titledBox(body, max(width, minBlockWidth), BoxStyle.Padding(0), head, foot, AccentStyle, HintStyle)
}

// queryCompact is the box in a pane with too few rows for it: the query and the count
// over the row ↵ acts on, or that row alone, so ↵ never acts on a row the pane did not draw.
func queryCompact(query string, found, total int, row string, width, room int) string {
	if room <= 1 {
		return row
	}
	status := fmt.Sprintf("⌕ %s · %d of %d", query, found, total)
	return HintStyle.Render(ansi.Truncate(status, width, ellipsis)) + "\n" + row
}
