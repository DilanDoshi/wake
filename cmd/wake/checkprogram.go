// What `wake setup-terminal`'s two checks (clickcheck.go, pastecheck.go) share: taking
// the terminal the way main chat does, and the row that says what a multiplexer means.

package main

import (
	"errors"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/termsetup"
	"github.com/DilanDoshi/wake/internal/ui"
)

// runCheck takes the terminal - raw through the kill switch, the alt screen - and runs
// model on it, and returns the model as it ended. asks is written with the title
// stack's push, for what the check asks the terminal for beyond that (Shift-clicks),
// and opts are the program's own (the mouse). The shell's title is popped on every way out.
func runCheck(model tea.Model, farewell, asks string, opts ...tea.ProgramOption) (tea.Model, error) {
	kill, err := armKillSwitch("", farewell)
	if err != nil {
		return nil, err
	}
	if kill == nil {
		return nil, errors.New("there is no terminal to check")
	}
	defer kill.restore()
	kill.watchSignals()

	out := &guardedOutput{File: os.Stdout}
	// The title stack is pushed so handBack's pop (and the emergency exit's) is balanced.
	_, _ = out.WriteString(ui.TitleStackPush + asks)
	program := append([]tea.ProgramOption{tea.WithAltScreen(), tea.WithOutput(out), tea.WithInput(kill.Input())}, opts...)
	final, err := tea.NewProgram(model, program...).Run()
	out.handBack()
	kill.restore()
	return final, err
}

// multiplexerNote is the row under a check's title: nothing, or what a multiplexer means.
func multiplexerNote(mux termsetup.Multiplexer) string {
	if mux == termsetup.NoMultiplexer {
		return ""
	}
	return fmt.Sprintf("inside %s: what arrives is what %s sends on", mux, mux)
}
