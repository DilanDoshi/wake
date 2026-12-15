package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/termsetup"
)

// scratchTerminal is a Ghostty-looking environment under a scratch HOME: the
// config these tests write is never the machine's own.
func scratchTerminal(t *testing.T, termProgram string) (configHome string) {
	t.Helper()
	clearDetectionEnv(t)
	t.Setenv("TERM_PROGRAM", termProgram)
	home := t.TempDir()
	t.Setenv("HOME", home)
	configHome = filepath.Join(home, ".config")
	t.Setenv("XDG_CONFIG_HOME", configHome)
	return configHome
}

// fakeCheck stands in for the real click check, which takes the terminal: it
// records the terminal it was asked about and hands back a probe in which the
// plain and Shift clicks arrived.
type fakeCheck struct {
	calls []termsetup.Emulator
	mux   []termsetup.Multiplexer
	err   error
}

func installFakeCheck(t *testing.T, onATerminal bool) *fakeCheck {
	t.Helper()
	f := &fakeCheck{}
	oldRun, oldTTY := clickCheckRunner, onATerminalNow
	t.Cleanup(func() { clickCheckRunner, onATerminalNow = oldRun, oldTTY })
	onATerminalNow = func() bool { return onATerminal }
	clickCheckRunner = func(e termsetup.Emulator, m termsetup.Multiplexer) (termsetup.Probe, error) {
		f.calls, f.mux = append(f.calls, e), append(f.mux, m)
		p := termsetup.Probe{}
		left := termsetup.Press{Button: termsetup.ButtonLeft}
		shift := termsetup.Press{Button: termsetup.ButtonLeft, Shift: true}
		return p.Press(left).Release().Press(shift).Release(), f.err
	}
	return f
}

func TestSetupTerminalFlagsParsesCheckClicks(t *testing.T) {
	got, err := setupTerminalFlags([]string{"--check-clicks"})
	if err != nil || !got.CheckClicks || got.Yes || got.Undo {
		t.Fatalf("setupTerminalFlags(--check-clicks) = %+v, %v", got, err)
	}
}

func TestCheckClicksIsRefusedWithYesAndWithUndo(t *testing.T) {
	for _, other := range []string{"--yes", "-y", "--undo"} {
		_, err := setupTerminalFlags([]string{"--check-clicks", other})
		if err == nil {
			t.Errorf("--check-clicks %s was accepted", other)
			continue
		}
		if !strings.Contains(err.Error(), "--check-clicks") {
			t.Errorf("the refusal for %s does not name --check-clicks: %v", other, err)
		}
	}
}

func TestAnUnknownFlagNamesTheThreeThatExist(t *testing.T) {
	_, err := setupTerminalFlags([]string{"--force"})
	for _, want := range []string{"--yes", "--undo", "--check-clicks"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %s: %v", want, err)
		}
	}
}

// --- the section after the keys ------------------------------------------

func TestSetupTerminalPrintsTheClicksAfterTheKeys(t *testing.T) {
	scratchTerminal(t, "ghostty")
	installFakeCheck(t, false)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--yes"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	wrote, clicks := strings.Index(s, "wrote "), strings.Index(s, "clicks in Ghostty")
	if wrote < 0 || clicks < 0 || clicks < wrote {
		t.Errorf("the clicks section does not follow the write:\n%s", s)
	}
}

func TestTheClicksArePrintedWhateverHappenedToTheKeys(t *testing.T) {
	for _, tc := range []struct {
		name, term, input string
		args              []string
		prepare           func(t *testing.T, configHome string)
	}{
		{"declined", "ghostty", "n\n", nil, nil},
		{"already configured", "ghostty", "", []string{"--yes"}, func(t *testing.T, ch string) {
			if _, err := termsetup.Apply(termsetup.Ghostty, ch); err != nil {
				t.Fatal(err)
			}
		}},
		{"a manual terminal", "iTerm.app", "", nil, nil},
		{"an unknown terminal", "", "", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ch := scratchTerminal(t, tc.term)
			installFakeCheck(t, false)
			if tc.prepare != nil {
				tc.prepare(t, ch)
			}
			var out bytes.Buffer
			if err := runSetupTerminal(tc.args, strings.NewReader(tc.input), &out); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "clicks in ") {
				t.Errorf("no clicks section:\n%s", out.String())
			}
		})
	}
}

func TestTheITerm2ClicksSectionCarriesItsManualSteps(t *testing.T) {
	scratchTerminal(t, "iTerm.app")
	installFakeCheck(t, false)
	var out bytes.Buffer
	if err := runSetupTerminal(nil, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "^-Click reported to apps, does not open menu") {
		t.Errorf("iTerm2's Ctrl-click setting is not in the output:\n%s", out.String())
	}
}

func TestUndoPrintsNoClicks(t *testing.T) {
	scratchTerminal(t, "ghostty")
	installFakeCheck(t, true)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--undo"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "clicks in") {
		t.Errorf("--undo printed the clicks:\n%s", out.String())
	}
}

func TestAGhosttySettingThatRefusesClicksIsWarnedAbout(t *testing.T) {
	ch := scratchTerminal(t, "ghostty")
	installFakeCheck(t, false)
	path := termsetup.InfoFor(termsetup.Ghostty).ConfigPath(ch)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mouse-reporting = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--yes"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "`mouse-reporting = false`") {
		t.Errorf("the refusing setting was not warned about:\n%s", out.String())
	}
}

// --- the prompt at the end --------------------------------------------------

func TestTheCheckIsOfferedOnATerminalAndRunsOnYes(t *testing.T) {
	scratchTerminal(t, "ghostty")
	f := installFakeCheck(t, true)
	var out bytes.Buffer
	// One reader for both answers: the first prompt must not swallow the second's line.
	if err := runSetupTerminal(nil, strings.NewReader("y\ny\n"), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || f.calls[0] != termsetup.Ghostty {
		t.Fatalf("the check ran %v, want once for Ghostty", f.calls)
	}
	if !strings.Contains(out.String(), "check your clicks now? [y/N]") {
		t.Errorf("the prompt was not shown:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "click check - Ghostty") {
		t.Errorf("the report was not printed:\n%s", out.String())
	}
}

func TestTheCheckIsOfferedEvenWhenTheKeysAlreadyAreDone(t *testing.T) {
	ch := scratchTerminal(t, "ghostty")
	f := installFakeCheck(t, true)
	if _, err := termsetup.Apply(termsetup.Ghostty, ch); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runSetupTerminal(nil, strings.NewReader("y\n"), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 {
		t.Errorf("the check ran %d times for an already-configured terminal, want 1", len(f.calls))
	}
}

func TestADeclinedCheckRunsNothing(t *testing.T) {
	scratchTerminal(t, "ghostty")
	f := installFakeCheck(t, true)
	var out bytes.Buffer
	if err := runSetupTerminal(nil, strings.NewReader("y\nn\n"), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 {
		t.Errorf("the check ran after a no: %v", f.calls)
	}
}

func TestTheCheckIsNotOfferedWithYesUndoOrOffATerminal(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		tty  bool
	}{
		{"--yes", []string{"--yes"}, true},
		{"--undo", []string{"--undo"}, true},
		{"piped", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scratchTerminal(t, "ghostty")
			f := installFakeCheck(t, tc.tty)
			var out bytes.Buffer
			if err := runSetupTerminal(tc.args, strings.NewReader("y\ny\n"), &out); err != nil {
				t.Fatal(err)
			}
			if len(f.calls) != 0 || strings.Contains(out.String(), "check your clicks") {
				t.Errorf("the check was offered or run (%v):\n%s", f.calls, out.String())
			}
		})
	}
}

// --- --check-clicks ---------------------------------------------------------

func TestCheckClicksRunsOnlyTheCheckAndWritesNothing(t *testing.T) {
	ch := scratchTerminal(t, "ghostty")
	f := installFakeCheck(t, true)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--check-clicks"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("the check ran %d times, want 1", len(f.calls))
	}
	s := out.String()
	for _, want := range []string{"detected: Ghostty", "click check - Ghostty"} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q:\n%s", want, s)
		}
	}
	for _, not := range []string{"this will add to", "apply this change", "check your clicks now"} {
		if strings.Contains(s, not) {
			t.Errorf("--check-clicks printed %q:\n%s", not, s)
		}
	}
	if _, err := os.Stat(ch); !os.IsNotExist(err) {
		t.Errorf("--check-clicks created %s (%v): it must write no config", ch, err)
	}
}

func TestCheckClicksNeedsATerminal(t *testing.T) {
	scratchTerminal(t, "ghostty")
	f := installFakeCheck(t, false)
	err := runSetupTerminal([]string{"--check-clicks"}, strings.NewReader(""), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "needs a terminal") {
		t.Fatalf("error = %v, want one saying the check needs a terminal", err)
	}
	if len(f.calls) != 0 {
		t.Error("the check ran with no terminal to run on")
	}
}

func TestCheckClicksPassesTheMultiplexerAndSaysWhatItMeans(t *testing.T) {
	scratchTerminal(t, "ghostty")
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	f := installFakeCheck(t, true)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--check-clicks"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.mux) != 1 || f.mux[0] != termsetup.Tmux {
		t.Errorf("the check was told the multiplexer %v, want tmux", f.mux)
	}
	if !strings.Contains(out.String(), "as tmux sends them on") {
		t.Errorf("the output does not say clicks reach Wake as tmux sends them on:\n%s", out.String())
	}
}

func TestACheckThatFailsToRunIsAnError(t *testing.T) {
	scratchTerminal(t, "ghostty")
	f := installFakeCheck(t, true)
	f.err = errors.New("entering raw mode: bad file descriptor")
	err := runSetupTerminal([]string{"--check-clicks"}, strings.NewReader(""), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "raw mode") {
		t.Errorf("error = %v, want the check's own error", err)
	}
}

func TestCheckClicksWarnsAboutAGhosttySettingAfterTheReport(t *testing.T) {
	ch := scratchTerminal(t, "ghostty")
	installFakeCheck(t, true)
	path := termsetup.InfoFor(termsetup.Ghostty).ConfigPath(ch)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mouse-shift-capture = never\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--check-clicks"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if i, j := strings.Index(s, "click check - Ghostty"), strings.Index(s, "`mouse-shift-capture = never`"); i < 0 || j < i {
		t.Errorf("the warning does not follow the report:\n%s", s)
	}
}

// The forecast in the section assumes nothing stands between the terminal and
// Wake; inside a multiplexer it says so, since there it is the multiplexer's.
func TestTheClicksSectionSaysWhenAMultiplexerStandsBetween(t *testing.T) {
	scratchTerminal(t, "ghostty")
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	installFakeCheck(t, false)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--yes"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	i, j := strings.Index(s, "clicks in Ghostty"), strings.Index(s, "as tmux sends them on")
	if i < 0 || j < i {
		t.Errorf("the section does not carry the multiplexer note after its heading:\n%s", s)
	}
}

func TestTheClicksSectionIsQuietWithNoMultiplexer(t *testing.T) {
	scratchTerminal(t, "ghostty")
	installFakeCheck(t, false)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--yes"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "sends them on") {
		t.Errorf("a multiplexer note with none present:\n%s", out.String())
	}
}
