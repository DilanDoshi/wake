// The clicks half of `wake setup-terminal`: what the terminal does with each
// click Wake reads, printed after the keys, and the check that shows what
// really arrives. Nothing here writes a config - see termsetup.Click.Steps.

package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/x/term"

	"github.com/DilanDoshi/wake/internal/termsetup"
)

// clickCheckRunner runs the check on the real terminal. A variable only because
// the check takes the terminal over, so a test cannot run it in-process.
var clickCheckRunner = runClickCheckProgram

// onATerminalNow is whether this process has a terminal to take over: both ends,
// since the check reads clicks from one and draws on the other.
var onATerminalNow = func() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

const checkClicksPrompt = "check your clicks now? [y/N] "

// runSetupTerminalClicks is the half after the keys: the section for this
// terminal, a warning for a setting in its config that refuses a click, and -
// on a terminal, and never with --yes, which is the unattended form - the offer
// to check.
func runSetupTerminalClicks(e termsetup.Emulator, env map[string]string, mux termsetup.Multiplexer, yes bool, in io.Reader, out io.Writer) error {
	if err := say(out, ""); err != nil {
		return err
	}
	for _, line := range termsetup.ClickSection(e) {
		if err := say(out, "%s", line); err != nil {
			return err
		}
	}
	if mux != termsetup.NoMultiplexer {
		if err := say(out, "%s", termsetup.MultiplexerClickNote(mux)); err != nil {
			return err
		}
	}
	if err := sayClickWarnings(e, env, out); err != nil {
		return err
	}
	if yes || !onATerminalNow() {
		return nil
	}
	ok, err := confirmYesNo(in, out, checkClicksPrompt)
	if err != nil || !ok {
		return err
	}
	return checkClicks(e, mux, out)
}

// runCheckClicksOnly is `--check-clicks`: the check and nothing else. It reads
// the config for a warning and writes nothing.
func runCheckClicksOnly(e termsetup.Emulator, env map[string]string, mux termsetup.Multiplexer, out io.Writer) error {
	if !onATerminalNow() {
		return errors.New("wake setup-terminal --check-clicks needs a terminal: run it in the window whose clicks you want to check")
	}
	if mux != termsetup.NoMultiplexer {
		if err := say(out, "%s", termsetup.MultiplexerClickNote(mux)); err != nil {
			return err
		}
	}
	if err := checkClicks(e, mux, out); err != nil {
		return err
	}
	return sayClickWarnings(e, env, out)
}

// checkClicks runs the check and prints its report.
func checkClicks(e termsetup.Emulator, mux termsetup.Multiplexer, out io.Writer) error {
	probe, err := clickCheckRunner(e, mux)
	if err != nil {
		return fmt.Errorf("click check: %w", err)
	}
	for _, line := range termsetup.ClickReport(e, probe) {
		if err := say(out, "%s", line); err != nil {
			return err
		}
	}
	return nil
}

func sayClickWarnings(e termsetup.Emulator, env map[string]string, out io.Writer) error {
	warnings, err := termsetup.ClickWarnings(e, env)
	if err != nil {
		return err
	}
	for _, w := range warnings {
		if err := say(out, "warning: %s", w); err != nil {
			return err
		}
	}
	return nil
}
