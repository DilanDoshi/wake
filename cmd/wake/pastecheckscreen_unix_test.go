//go:build unix

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/DilanDoshi/wake/internal/ui"
)

// The real binary, in a real pty, sent the bytes a terminal sends for a paste: a
// bracketed paste of a path, the ⌃V byte, an empty bracketed paste. The paste check
// is where Wake shows what a terminal sends for ⌘V, so it is held to those bytes here.

func startPasteCheck(t *testing.T) *screen {
	t.Helper()
	// The verb dials nothing, but this shell's WAKE_SOCKET may name a live fleet.
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWake(t, 100, 30, cmdSetupTerminal, "--check-paste")
	s.await("Wake paste check")
	return s
}

func TestThePasteCheckShowsWhatATerminalSendsAndReportsIt(t *testing.T) {
	s := startPasteCheck(t)

	// A terminal that pastes the image's path and sends the ⌃V byte for the same ⌘V.
	s.send(pasteBegin + "/tmp/Screenshot\\ 1.png" + pasteClose + "\x16")
	s.await("arrived: a paste of the image's path and a ⌃V key")
	s.send("\r")
	s.await("step 2 of 2")
	s.send("\x16")
	s.await("▸ ⌃V")
	s.await("arrived: a ⌃V key")
	s.send("\r")
	s.await("done: ↵ or q for the report")

	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v, want a clean exit", err)
	}
	// Left the alt screen, so the report is on the shell's own screen.
	s.await("paste check - your terminal")
	// ⌃V arrived, and what it is worth is this build's: a tick only where it reads the clipboard.
	ctrlV := []string{"✘ ⌃V", "cannot read an image off the clipboard"}
	if buildReadsClipboardImages {
		ctrlV = []string{"✔ ⌃V", "Wake pastes the clipboard's image"}
	}
	for _, want := range append([]string{"✔ ⌘V with an image", "Wake reads that as an", "image to attach", "a ⌃V key"}, ctrlV...) {
		s.await(want)
	}
}

func TestAnEmptyPasteAndNothingAtAllAreReportedAsWhatWakeCannotUse(t *testing.T) {
	s := startPasteCheck(t)

	s.send(pasteBegin + pasteClose)
	s.await("arrived: an empty paste")
	s.send("\r")
	s.await("step 2 of 2")
	// A terminal or multiplexer that keeps ⌃V sends nothing: the person moves on.
	s.send("\r")
	s.await("done: ↵ or q for the report")
	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v", err)
	}
	s.await("✘ ⌘V with an image")
	s.await("Wake does not act on an empty paste")
	s.await("✘ ⌃V")
	s.await("nothing arrived")
	s.await("instead: save the image to a file and drag the file onto the window")
}

// Words pasted into the check are what the terminal sent, not keys: a paste of "q"
// must not end it.
func TestAPasteOfQDoesNotEndThePasteCheck(t *testing.T) {
	s := startPasteCheck(t)
	s.send(pasteBegin + "q" + pasteClose)
	s.await("arrived: a paste of text")
	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v", err)
	}
}

// A check ended before its second step says nothing of a ⌃V it never asked for.
func TestQuittingEarlyLeavesTheUnaskedPasteNotChecked(t *testing.T) {
	s := startPasteCheck(t)
	s.send(pasteBegin + "/tmp/shot.png" + pasteClose)
	s.await("arrived: a paste of the image's path")
	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v", err)
	}
	s.await("✔ ⌘V with an image")
	s.await("- ⌃V")
	s.await("not checked")
	if strings.Contains(s.text(), "kept ⌃V") {
		t.Errorf("an unasked ⌃V was reported as kept by the terminal:\n%s", s.dump())
	}
}

// A terminal that does not bracket a paste sends the characters, which are keys.
func TestAnUnbracketedPasteIsToldAsTypedCharacters(t *testing.T) {
	s := startPasteCheck(t)
	s.send("/tmp/shot.png")
	s.await("arrived: typed characters")
	s.send("\r")
	s.send("\r")
	s.await("done: ↵ or q for the report")
	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v", err)
	}
	s.await("not bracket the paste")
}

// The check takes the alt screen and bracketed paste the way main chat does, and gives
// them back on every way out; the emergency line names no fleet, for it has none.
func TestThePasteCheckLeavesTheTerminalAsItFoundItOnEveryWayOut(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  func(t *testing.T, s *screen) error
		want int // the exit code; 0 is a clean exit
	}{
		{"q", func(t *testing.T, s *screen) error { s.send("q"); return s.exited() }, 0},
		{"ctrl+c once", func(t *testing.T, s *screen) error { s.send("\x03"); return s.exited() }, 0},
		{"SIGTERM", func(t *testing.T, s *screen) error {
			if err := s.cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			return s.exited()
		}, 0},
		// Bubble Tea handles neither: the kill switch's signal watch ends it, after its grace.
		{"SIGHUP", func(t *testing.T, s *screen) error {
			if err := s.cmd.Process.Signal(syscall.SIGHUP); err != nil {
				t.Fatal(err)
			}
			return s.exited()
		}, exitEmergency},
		{"the emergency exit", func(t *testing.T, s *screen) error { s.send("\x03\x03"); return s.exited() }, exitEmergency},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := startPasteCheck(t)
			err := tc.out(t, s)
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatalf("waiting for the exit: %v", err)
			}
			if code != tc.want {
				t.Errorf("exit %d, want %d", code, tc.want)
			}
			raw := s.raw.String()
			// The alt screen and bracketed paste: how main chat reads a paste, and no mouse.
			for _, on := range []string{"\x1b[?1049h", "\x1b[?2004h"} {
				at := strings.Index(raw, on)
				off := strings.LastIndex(raw, strings.Replace(on, "h", "l", 1))
				if at < 0 || off < at {
					t.Errorf("%q was turned on at %d and off at %d; the bytes: %q", on, at, off, raw)
				}
			}
			// The shell's own title is kept on the terminal's stack and given back.
			push, pop := strings.Index(raw, ui.TitleStackPush), strings.LastIndex(raw, ui.TitleStackPop)
			if push < 0 || pop < push {
				t.Errorf("the title stack was pushed at %d and popped at %d; the bytes: %q", push, pop, raw)
			}
			if strings.Contains(raw, "\x1b[?1002h") || strings.Contains(raw, asksShift) {
				t.Errorf("the paste check asked for the mouse or Shift-clicks: %q", raw)
			}
		})
	}
}

func TestTheEmergencyExitOfThePasteCheckNamesNoFleet(t *testing.T) {
	s := startPasteCheck(t)
	s.send("\x03\x03")
	_ = s.exited()
	s.await(pasteCheckFarewell)
	if strings.Contains(s.text(), "fleet") {
		t.Errorf("the paste check's emergency line names a fleet:\n%s", s.dump())
	}
}

// With no terminal to take over it says so and touches nothing: no raw mode, no
// socket, no fleet, no config.
func TestThePasteCheckRefusesAPipedStdin(t *testing.T) {
	bin := wakeBinary(t)
	home := t.TempDir()
	cmd := exec.Command(bin, cmdSetupTerminal, "--check-paste")
	cmd.Env = append(withoutTerminalDetectionEnv(os.Environ()),
		"HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "WAKE_SOCKET="+filepath.Join(home, "wake.sock"))
	cmd.Stdin = strings.NewReader("")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() == 0 {
		t.Fatalf("a piped check ended with %v, want a failure", err)
	}
	if !strings.Contains(out.String(), "needs a terminal") {
		t.Errorf("the refusal does not say why:\n%s", out.String())
	}
	entries, _ := os.ReadDir(home)
	if len(entries) != 0 {
		t.Errorf("the refused check left %v in the home it ran under", entries)
	}
}
