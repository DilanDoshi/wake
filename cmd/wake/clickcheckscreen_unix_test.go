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
	"time"
)

// The real binary, in a real pty, sent the bytes a terminal sends for each
// click (SGR encoding, the modifier in the button code: Shift +4, Ctrl +16,
// motion +32). The click check is the one place Wake reads a modified click
// whose bytes this suite did not write for main chat, so it is held to them here.

const (
	boxCellX, boxCellY = boxX + 3, boxY + 1 // a cell inside the box, 0-based as sgr takes it
	asksShift          = "\x1b[>1s"         // XTSHIFTESCAPE on
	givesShift         = "\x1b[>0s"         // and off again
)

// clickSGR is a press (down) or release at the box cell, with the modifier bits
// a terminal adds to the button code: Shift +4, Ctrl +16, motion +32.
func clickSGR(code int, down bool, dx int) string {
	final := "m"
	if down {
		final = "M"
	}
	return sgr(code, final, boxCellX+dx, boxCellY)
}

func startClickCheck(t *testing.T) *screen {
	t.Helper()
	// The verb dials nothing, but this shell's WAKE_SOCKET may name a live fleet.
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWake(t, 100, 30, cmdSetupTerminal, "--check-clicks")
	s.await("Wake click check")
	return s
}

// exited waits for the process and returns what it ended with.
func (s *screen) exited() error {
	s.t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(screenTimeout):
		s.t.Fatalf("the process did not exit.\n%s", s.dump())
		return nil
	}
}

func TestTheClickCheckTicksEachClickTheTerminalSendsAndReportsThem(t *testing.T) {
	s := startClickCheck(t)

	s.send(clickSGR(0, true, 0) + clickSGR(0, false, 0))
	s.await("✔ click")
	s.send(clickSGR(4, true, 0) + clickSGR(4, false, 0))
	s.await("✔ Shift-click")
	// Terminal.app: the press twice, then one release.
	s.send(clickSGR(16, true, 0) + clickSGR(16, true, 0) + clickSGR(16, false, 0))
	s.await("✔ Ctrl-click")
	s.send(clickSGR(0, true, 0) + clickSGR(32, true, 2) + clickSGR(0, false, 2))
	s.await("done: ↵ or q for the report")

	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v, want a clean exit", err)
	}
	// Left the alt screen, so the report is on the shell's own screen.
	s.await("click check - your terminal")
	for _, want := range []string{"✔ click", "✔ drag", "✔ Shift-click", "✔ Ctrl-click", "✔ double/triple-click"} {
		s.await(want)
	}
	if strings.Contains(s.text(), "✘") {
		t.Errorf("a clean run reported a problem:\n%s", s.dump())
	}
}

func TestAShiftClickThatArrivesPlainIsNamedOnTheScreenAndInTheReport(t *testing.T) {
	s := startClickCheck(t)
	s.send(clickSGR(0, true, 0) + clickSGR(0, false, 0))
	s.await("✔ click")
	// A terminal that keeps the Shift for itself sends the click bare.
	s.send(clickSGR(0, true, 0) + clickSGR(0, false, 0))
	s.await("arrived as a plain click: if Shift was held, the terminal kept it")
	// One key at a time: two arriving in one read are one "nq" to Bubble Tea.
	s.send("n")
	s.await("▸ Ctrl-click")
	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the check ended with %v", err)
	}
	s.await("✘ Shift-click")
	s.await("instead: put the cursor on the row or header with ⇧↑↓, then ⌃B")
}

// The Shift behaviour is the terminal's own, asked for by the check and given
// back on every way out - or the shell is left without Shift-drag selection.
func TestTheClickCheckGivesTheShiftBehaviourBackOnEveryWayOut(t *testing.T) {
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
			s := startClickCheck(t)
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
			on, off := strings.Index(raw, asksShift), strings.LastIndex(raw, givesShift)
			if on < 0 || off < on {
				t.Errorf("Shift-clicks were asked for at %d and given back at %d; the bytes: %q", on, off, raw)
			}
			// The alt screen, cell-motion tracking and SGR encoding: how main chat reads clicks.
			for _, mode := range []string{"\x1b[?1049h", "\x1b[?1002h", "\x1b[?1006h"} {
				if !strings.Contains(raw, mode) {
					t.Errorf("the check never turned on %q", mode)
				}
			}
		})
	}
}

func TestTheEmergencyExitOfTheClickCheckNamesNoFleet(t *testing.T) {
	s := startClickCheck(t)
	s.send("\x03\x03")
	_ = s.exited()
	s.await(clickCheckFarewell)
	if strings.Contains(s.text(), "fleet") {
		t.Errorf("the click check's emergency line names a fleet:\n%s", s.dump())
	}
}

// With no terminal to take over it says so and touches nothing: no raw mode, no
// socket, no fleet, no config.
func TestTheClickCheckRefusesAPipedStdin(t *testing.T) {
	bin := wakeBinary(t)
	home := t.TempDir()
	cmd := exec.Command(bin, cmdSetupTerminal, "--check-clicks")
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

// The end of an interactive run offers the check, and a yes hands the same
// terminal over to it, on the same stdin, with nothing lost between the two.
func TestTheCheckIsOfferedAtTheEndOfAnInteractiveRunAndTakesTheTerminalOnYes(t *testing.T) {
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWake(t, 100, 40, cmdSetupTerminal)
	s.await("clicks in your terminal")
	s.await("check your clicks now? [y/N]")
	s.send("y\r")
	s.await("Wake click check")
	s.send(clickSGR(0, true, 0) + clickSGR(0, false, 0))
	s.await("✔ click")
	s.send("q")
	if err := s.exited(); err != nil {
		t.Fatalf("the run ended with %v", err)
	}
	s.await("click check - your terminal")
	s.await("✔ click")
}

func TestANoAtTheEndOfAnInteractiveRunLeavesTheTerminalAlone(t *testing.T) {
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWake(t, 100, 40, cmdSetupTerminal)
	s.await("check your clicks now? [y/N]")
	s.send("n\r")
	if err := s.exited(); err != nil {
		t.Fatalf("the run ended with %v", err)
	}
	if strings.Contains(s.text(), "Wake click check") {
		t.Errorf("the check ran after a no:\n%s", s.dump())
	}
	if raw := s.raw.String(); strings.Contains(raw, asksShift) || strings.Contains(raw, "\x1b[?1049h") {
		t.Errorf("a declined check still took the terminal: %q", raw)
	}
}
