//go:build unix

package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The real binary on a real pty reads the terminal's own size, not a width a test
// handed it: nothing it writes is wider than the window. The pty reports no
// terminal the verb knows, so it prints the manual-steps sentence (298 cells) and
// click rows of over 100.
func TestSetupTerminalFitsTheWidthOfTheTerminalItRunsIn(t *testing.T) {
	const cols = 100
	t.Setenv("WAKE_SOCKET", tempSocket(t)) // the verb dials nothing, but this shell's may name a live fleet
	s := startWake(t, cols, 40, cmdSetupTerminal, "--yes")
	s.await("double/triple-click")
	if err := s.exited(); err != nil {
		t.Fatalf("setup-terminal ended with %v", err)
	}

	// The bytes the verb wrote, not the screen's rows: a terminal wraps a line too
	// wide for it, which is the fault this guards, so a row is no evidence of one line.
	_, said, found := strings.Cut(s.raw.String(), "detected: your terminal")
	if !found || !strings.Contains(said, "clicks in your terminal") {
		t.Fatalf("the verb's output is not here:\n%s", s.dump())
	}
	rows := strings.Split(strings.ReplaceAll(said, "\r", ""), "\n")
	var over []string
	for _, row := range rows {
		if ansi.StringWidth(row) > cols {
			over = append(over, row)
		}
	}
	if len(rows) < 10 || len(over) > 0 {
		t.Errorf("%d rows, %d of them past %d columns:\n%s", len(rows), len(over), cols, strings.Join(over, "\n"))
	}
}
