//go:build unix

// A card keeps its walls, on a real screen.
//
// internal/ui holds the geometry (cardwall_test.go); this is the real binary
// drawing an ask a fake claude put, with the activity sidebar closed so nothing
// sits in the column beside the card. The rows are what vt10x drew from the escape
// codes that came out: a wall is a cell, not a string.

package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/DilanDoshi/wake/internal/ui"
)

// cardWallRows is the card in a screen's rows: from its top edge, the row that
// carries the ⚠ and ends in a corner, to the bottom edge under it. The sentinel is
// row 0, which no card's top edge can be: the banner is above it.
func cardWallRows(rows []string) (top, bottom int, ok bool) {
	for i, row := range rows {
		switch {
		case top == 0 && strings.Contains(row, "⚠ ") && strings.HasSuffix(row, "╮"):
			top = i
		case top > 0 && strings.Contains(row, "╯"):
			return top, i, true
		}
	}
	return 0, 0, false
}

func TestACardKeepsItsWallsOnARealScreen(t *testing.T) {
	for _, c := range []struct{ name, script, ask, shown string }{
		{"a permission card", scriptAsks, "write the file", "[d]eny"},
		{"a question card with a preview panel", scriptQuestions, "ask me", questionOptionA},
	} {
		t.Run(c.name, func(t *testing.T) {
			withScriptedAgent(t, c.script)
			t.Setenv("WAKE_SOCKET", tempSocket(t))

			s := startWakeInAConversation(t, 80, 34)
			s.await("ready")
			// Closed once, here: the flag stays closed through every resize below,
			// and 80 columns draws none at all.
			s.send("\x12") // ⌃R
			s.send(c.ask + "\r")
			s.await(c.shown)

			for _, cols := range []int{80, 100, 140} {
				s.resize(cols, 34)
				// The frame sits SideMargin in from the window's edge, so the card's
				// corner is the window's last frame column once the repaint after the
				// resize is read: the frame before it has the corner somewhere else.
				rows := s.awaitFrame(fmt.Sprintf("the card %d columns wide", cols), func(rows []string) bool {
					top, _, ok := cardWallRows(rows)
					return ok && utf8.RuneCountInString(rows[top]) == cols-ui.SideMargin
				})
				top, bottom, _ := cardWallRows(rows)
				right := utf8.RuneCountInString(rows[top]) - 1
				before := rows[top][:strings.Index(rows[top], "⚠ ")]
				left := utf8.RuneCountInString(before[:strings.LastIndex(before, "╭")])
				for i := top + 1; i < bottom; i++ {
					cells := []rune(rows[i])
					if right >= len(cells) || cells[left] != '│' || cells[right] != '│' {
						t.Fatalf("%d columns: row %d of the card is not walled in columns %d and %d.\n%s", cols, i-top, left, right, s.dump())
					}
				}
			}
		})
	}
}
