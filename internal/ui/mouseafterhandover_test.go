package ui

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// messagesOf runs cmd and everything a batch of it holds, each on its own
// goroutine as Bubble Tea would, and returns the type of every message they
// produced (a message Bubble Tea keeps unexported is still named by %T).
func messagesOf(t *testing.T, cmd tea.Cmd) []string {
	t.Helper()
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		types []string
		run   func(tea.Cmd)
	)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			msg := c()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, sub := range batch {
					run(sub)
				}
				return
			}
			mu.Lock()
			types = append(types, fmt.Sprintf("%T", msg))
			mu.Unlock()
		}()
	}
	run(cmd)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a command never finished")
	}
	return types
}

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
	enable := fmt.Sprintf("%T", tea.EnableMouseCellMotion())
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
			if got := messagesOf(t, cmd); !slices.Contains(got, enable) {
				t.Errorf("the hand-over's return asks the terminal for no mouse reports; its commands produced %v, want %s among them", got, enable)
			}
		})
	}
}
