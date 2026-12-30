//go:build unix

package main

// A drag over the /mcp sign-in page's wrapped link, on a real screen, in a window
// that also holds main chat: the highlight is the pane's own, and nothing beside
// it is drawn selected. The release copies, and on darwin that is pbcopy, so the
// drag is held; what the release copies is the unit tests' (screenselpane_test.go).

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/hinshun/vt10x"
)

// runeCol is the column a substring starts at on one screen row, counted in cells.
func runeCol(row, text string) int {
	i := strings.Index(row, text)
	if i < 0 {
		return -1
	}
	return utf8.RuneCountInString(row[:i])
}

func TestADragOverTheSignInLinkHighlightsOnlyItsOwnPane(t *testing.T) {
	s, _, _ := openHiggsfield(t)
	s.send("\r")
	s.await("Waiting for you to sign in")
	s.await("fakestate")
	rows := s.settle()

	const linkStart, linkEnd = "http://127.0.0.1:18931/authorize", "fakestate"
	y0, y1 := rowIn(rows, linkStart), rowIn(rows, linkEnd)
	if y0 < 0 || y1 <= y0 {
		t.Fatalf("the link is not on two rows (%d, %d):\n%s", y0, y1, s.dump())
	}
	x0 := runeCol(rows[y0], linkStart)
	x1 := runeCol(rows[y1], linkEnd) + len(linkEnd) - 1
	box := runeCol(rows[y0], "│ "+linkStart) // the page's own wall, left of the link
	top := rowIn(rows, "MCP · higgsfield")
	right := runeCol(rows[top], "╮") // its right wall

	s.send(fmt.Sprintf("\x1b[<0;%d;%dM", x0+1, y0+1))
	s.send(fmt.Sprintf("\x1b[<32;%d;%dM", x1+1, y1+1))
	s.settle()

	for y := y0; y <= y1; y++ {
		bg := s.rowBackgrounds(y)
		for x, c := range bg {
			if (x < box || x > right) && c != vt10x.DefaultBG {
				t.Fatalf("row %d column %d is highlighted, outside the pane that holds the link (columns %d..%d):\n%s", y, x, box, right, s.dump())
			}
		}
	}
	if bg := s.rowBackgrounds(y0); bg[x0] == vt10x.DefaultBG {
		t.Errorf("the link's first cell is not highlighted:\n%s", s.dump())
	}
	if bg := s.rowBackgrounds(y1); bg[x1] == vt10x.DefaultBG {
		t.Errorf("the link's last cell is not highlighted:\n%s", s.dump())
	}
}
