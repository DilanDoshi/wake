package ui

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// shippedLsFiles is the git the binary runs, kept for the one test that runs it.
var shippedLsFiles = lsFiles

// TestMain arms no notice linger by default. Almost every notice is a side
// effect of what a test is asserting, and a real ten-second tick would ride in
// the command it inspects - blocking a test that runs it, and reading as "acted
// on" to one that expects no command. noticelinger_test.go opts back in with
// recordNoticeTicks.
//
// Nor does any `@` run git: every other test's directory is a t.TempDir, which
// no repository holds, and notARepository is git's answer there.
//
// And the room's banner draws a fixed path shaped like a main checkout's, never
// the checkout running the tests: a word in a worktree's name was a word on
// screen ("fork").
func TestMain(m *testing.M) {
	// Every hit of a memo table is drawn again and compared (memotable.go) - but not under a
	// benchmark, which measures the drawing and not the check beside it.
	flag.Parse()
	verifyMemo = flag.Lookup("test.bench").Value.String() == ""
	noticeTimer = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	lsFiles = notARepository
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "the home the room's banner is drawn under: %v\n", err)
		os.Exit(1)
	}
	wakeDir = func() string { return filepath.Join(home, "Documents", "wake-public", "internal", "ui") }
	os.Exit(m.Run())
}
