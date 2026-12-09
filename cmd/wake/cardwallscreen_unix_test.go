//go:build unix

// A card keeps its right wall, on a real screen.
//
// internal/ui holds the geometry (cardwall_test.go); this is the real binary
// drawing an ask a fake claude put, with the activity sidebar closed so nothing
// sits in the column beside the card. The rows are what vt10x drew from the escape
// codes that came out: the right wall is a cell, not a string.

package main

import (
	"strings"
	"testing"
)

// cardWallRows is the card in a screen's rows: from its top edge, the row that
// carries the ⚠ and ends in a corner, to the bottom edge under it.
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

func TestACardKeepsItsRightWallOnARealScreen(t *testing.T) {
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
				s.await(c.shown)
				rows := s.settle()
				top, bottom, ok := cardWallRows(rows)
				if !ok {
					t.Fatalf("%d columns: no card on screen.\n%s", cols, s.dump())
				}
				col := len([]rune(rows[top])) - 1
				for i := top + 1; i < bottom; i++ {
					if cells := []rune(rows[i]); col >= len(cells) || cells[col] != '│' {
						t.Fatalf("%d columns: row %d of the card has no right wall in column %d.\n%s", cols, i-top, col, s.dump())
					}
				}
			}
		})
	}
}
