package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/termsetup"
)

// pinOutputWidth is the width the verb wraps its click lines to, in place of the
// terminal's own.
func pinOutputWidth(t *testing.T, width int) {
	t.Helper()
	old := outputWidth
	t.Cleanup(func() { outputWidth = old })
	outputWidth = func() int { return width }
}

// wide are the lines of out that pass width cells.
func wide(out string, width int) []string {
	var over []string
	for _, line := range strings.Split(out, "\n") {
		if ansi.StringWidth(line) > width {
			over = append(over, line)
		}
	}
	return over
}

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

func TestAnUnknownFlagNamesTheOnesThatExist(t *testing.T) {
	_, err := setupTerminalFlags([]string{"--force"})
	for _, want := range []string{"--yes", "--undo", "--check-clicks", "--check-paste"} {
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

// --- fitting the terminal ------------------------------------------------

// The click half of the verb - the section, a multiplexer's note and the config
// warnings - fits the terminal it is printed to. The keys half above it is a path
// and the lines a person pastes, and is not this test's.
func TestTheClicksHalfFitsTheTerminalsWidth(t *testing.T) {
	configHome := scratchTerminal(t, "ghostty")
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	// Both settings that refuse a click, so both warnings print.
	dir := filepath.Join(configHome, "ghostty")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte("mouse-reporting = false\nmouse-shift-capture = never\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	installFakeCheck(t, false)

	for _, width := range []int{0, 80, 100} {
		pinOutputWidth(t, width)
		var out bytes.Buffer
		if err := runSetupTerminal([]string{"--yes"}, strings.NewReader(""), &out); err != nil {
			t.Fatal(err)
		}
		_, clicks, found := strings.Cut(out.String(), "clicks in Ghostty")
		if !found {
			t.Fatalf("no clicks section:\n%s", out.String())
		}
		section := "clicks in Ghostty" + clicks
		if width == 0 {
			if len(wide(section, 100)) == 0 {
				t.Error("no click line is long unwrapped, so the width cases below prove nothing")
			}
			continue
		}
		if over := wide(section, width); len(over) > 0 {
			t.Errorf("at %d columns these click lines pass it:\n%s", width, strings.Join(over, "\n"))
		}
		if !strings.Contains(clicks, "warning: Ghostty's config has `mouse-reporting = false`") {
			t.Errorf("the warning is not drawn at %d columns:\n%s", width, clicks)
		}
	}
}

// The check's report is printed after Bubble Tea has given the terminal back,
// and fits it as the section does.
func TestTheClickReportFitsTheTerminalsWidth(t *testing.T) {
	scratchTerminal(t, "ghostty")
	installFakeCheck(t, true)
	pinOutputWidth(t, 80)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--check-clicks"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	_, report, found := strings.Cut(out.String(), "click check - ")
	if !found {
		t.Fatalf("no report:\n%s", out.String())
	}
	if over := wide("click check - "+report, 80); len(over) > 0 {
		t.Errorf("these report lines pass 80 columns:\n%s", strings.Join(over, "\n"))
	}
}

// shortHome is a scratch HOME whose paths are short: a path is one unbreakable
// word, and the keys half prints several, so under the long t.TempDir() a line
// would pass the width for want of any space to break at.
func shortHome(t *testing.T) string {
	t.Helper()
	home, err := os.MkdirTemp("/tmp", "wk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return home
}

// The keys half too: the reload hint, a multiplexer's warning, a terminal's manual
// steps (Terminal.app's first is one sentence of 298 cells) fit the window, and the lines
// to paste into a config are printed whole however narrow it is.
func TestTheKeysHalfFitsTheTerminalsWidthAndKeepsItsConfigLinesWhole(t *testing.T) {
	for _, tc := range []struct{ name, term, tmux string }{
		{name: "a terminal that reloads itself", term: "ghostty"},
		{name: "a multiplexer's warning", term: "ghostty", tmux: "/tmp/tmux-1/default,1,0"},
		{name: "a terminal with nothing to configure", term: "Apple_Terminal"},
		{name: "a terminal with JSON to paste", term: "vscode"},
		{name: "a terminal with Lua to paste", term: "WezTerm"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scratchTerminal(t, tc.term)
			if tc.tmux != "" {
				t.Setenv("TMUX", tc.tmux)
			}
			installFakeCheck(t, false)
			// What a person pastes is what the steps indent.
			var config []string
			for _, step := range termsetup.InfoFor(termsetup.Detect(termsetup.EnvMap(os.Environ()))).ManualSteps {
				if strings.HasPrefix(step, "  ") {
					config = append(config, step)
				}
			}
			for _, width := range []int{termsetup.MinWrapWidth, 80, 100} {
				// A fresh HOME each time: the keys are written once, and what follows says "already configured".
				shortHome(t)
				pinOutputWidth(t, width)
				var out bytes.Buffer
				if err := runSetupTerminal([]string{"--yes"}, strings.NewReader(""), &out); err != nil {
					t.Fatal(err)
				}
				keys, _, _ := strings.Cut(out.String(), "clicks in ")
				rows := strings.Split(keys, "\n")
				for _, row := range rows {
					if ansi.StringWidth(row) > width && !slices.Contains(config, row) {
						t.Errorf("at %d columns this line is %d cells and is not a config line:\n%s", width, ansi.StringWidth(row), row)
					}
				}
				for _, line := range config {
					if !slices.Contains(rows, line) {
						t.Errorf("at %d columns the config line %q is not printed whole on its own row:\n%s", width, line, keys)
					}
				}
			}
		})
	}
}

// Terminal.app has nothing to configure and one 298-cell sentence to say so; the
// width cases above are only evidence while that sentence is long unwrapped.
func TestTheKeysHalfHasLongLinesUnwrapped(t *testing.T) {
	scratchTerminal(t, "Apple_Terminal")
	shortHome(t)
	installFakeCheck(t, false)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--yes"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if len(wide(out.String(), 100)) == 0 {
		t.Error("Terminal.app's unwrapped output has no line over 100 cells, so the width cases prove nothing")
	}
}

// A path in a sentence is one word whatever is in it: a HOME with a space in it
// (`/home/someone else`) must not be cut between the two halves of its name, one with a
// backtick must not open a span that swallows the sentence, and both come out as
// they went in.
func TestAPathWithSpacesInASentenceIsKeptWhole(t *testing.T) {
	const path = "/home/someone  else `Smith/Library/Application Support/com.example.terminal/config"
	for _, width := range []int{0, termsetup.MinWrapWidth, 80, 100} {
		pinOutputWidth(t, width)
		var out bytes.Buffer
		if err := sayProse(&out, "this will add to %s: and then some more words so that it wraps", path); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "\n"+path+":") && !strings.Contains(out.String(), "to "+path+":") {
			t.Errorf("at %d the path was cut or changed:\n%s", width, out.String())
		}
		// Past the path the sentence goes on as words, not as one word it swallowed.
		if width > 0 && width < 90 && !strings.Contains(out.String(), path+":\n") {
			t.Errorf("at %d the words after the path did not wrap onto their own row:\n%s", width, out.String())
		}
	}
}

// The verb ends by saying how to paste an image, after the keys and the clicks, and only
// then: not for an undo or a check, which have their own say. Where Wake cannot read an
// image off this machine's clipboard it says so and does not send the person to Ctrl+V.
func TestSetupTerminalEndsBySayingHowToPasteAnImage(t *testing.T) {
	for _, readable := range []bool{true, false} {
		scratchTerminal(t, "ghostty")
		installFakeCheck(t, false)
		old := clipboardImageReadable
		clipboardImageReadable = func() bool { return readable }
		t.Cleanup(func() { clipboardImageReadable = old })
		var out bytes.Buffer
		if err := runSetupTerminal([]string{"--yes"}, strings.NewReader(""), &out); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		clicks, paste := strings.Index(s, "clicks in Ghostty"), strings.Index(s, "pasting an image")
		if clicks < 0 || paste < clicks {
			t.Errorf("readable %v: the paste note does not follow the clicks:\n%s", readable, s)
		}
		if !strings.HasSuffix(strings.TrimSpace(s), termsetup.PasteNote(readable)) {
			t.Errorf("readable %v: the paste note is not the last thing said:\n%s", readable, s)
		}
		for _, args := range [][]string{{"--undo"}, {"--check-clicks"}, {"--check-paste"}} {
			out.Reset()
			installFakeCheck(t, true)
			installFakePasteCheck(t, true)
			if err := runSetupTerminal(args, strings.NewReader(""), &out); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "pasting an image") {
				t.Errorf("%v said how to paste an image:\n%s", args, out.String())
			}
		}
	}
}
