package ui

import (
	"errors"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// Bubble Tea's release for a hand-over switches the mouse reports off for the
// child, and its restore puts the alt screen, bracketed paste and focus reports
// back but not the mouse: the window took no click or wheel notch after a
// sign-in until it was reopened (BUG-86). The terminal's coming back is the one
// place Wake gives them back - whether or not the sign-in finished - and it is
// asked through Update, the door the program uses.
//
// Mutation check: take tea.EnableMouseCellMotion out of the failed path's batch
// and the first case goes red; out of the finished path's, the second.
func TestTheMouseReportsComeBackWithTheTerminalAfterAHandOver(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   mcpSignedInMsg
	}{
		{"a sign-in that did not finish", mcpSignedInMsg{Session: "s1", Server: "x", Err: errors.New("cancelled")}},
		{"a sign-in that finished", mcpSignedInMsg{Session: "s1", Server: "x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			a := NewRoomApp(newRecorder(t), Stream{}, &rpc.Status{Running: true, Fleet: "atlas"})
			_, cmd := a.Update(tc.in)
			if got := drainBatch(cmd); !slices.Contains(got, tea.EnableMouseCellMotion()) {
				t.Errorf("the hand-over's return asks the terminal for no mouse reports; its commands produced %v", got)
			}
		})
	}
}
