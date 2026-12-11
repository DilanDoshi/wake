package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// titledBoxStyles is every kind of style a caller hands titledBox: a menu's
// border with no padding, a board tile's border alone, and a card's border with a
// column of padding either side.
func titledBoxStyles() map[string]lipgloss.Style {
	return map[string]lipgloss.Style{
		"a menu's, border and no padding": BoxStyle.Padding(0),
		"a tile's, border alone":          lipgloss.NewStyle().Border(lipgloss.RoundedBorder()),
		"a card's, border and padding":    cardBoxStyle,
	}
}

// A box is as wide as it was asked to be and keeps both its walls, whatever the
// style pads and whatever the body is: the clip that makes a body no wider than
// the frame must not take the wall with it. Rows are measured as drawn (the walls
// are runes, not styled cells), over the widths a caller can ask for, since each
// floors at minBlockWidth.
func TestATitledBoxKeepsItsRightWallWhateverItsStylePads(t *testing.T) {
	bodies := map[string]string{
		"one row":     "one",
		"wrapping":    "a longer line that will have to wrap in a narrow box, and then a second row\nthe next",
		"unbreakable": strings.Repeat("x", 300),
		"empty":       "",
	}
	for styleName, style := range titledBoxStyles() {
		t.Run(styleName, func(t *testing.T) {
			for bodyName, body := range bodies {
				for w := minBlockWidth; w <= 200; w++ {
					rows := strings.Split(stripANSI(titledBox(body, w, style, "top", "bottom", HintStyle, HintStyle)), "\n")
					for i, row := range rows {
						if got := lipgloss.Width(row); got != w {
							t.Fatalf("%s body, width %d: row %d is %d wide, want %d: %q", bodyName, w, i, got, w, row)
						}
						if i == 0 || i == len(rows)-1 {
							continue
						}
						if !strings.HasPrefix(row, "│") || !strings.HasSuffix(row, "│") {
							t.Fatalf("%s body, width %d: row %d is not walled on both sides: %q", bodyName, w, i, row)
						}
					}
				}
			}
		})
	}
}
