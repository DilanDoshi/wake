package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/termsetup"
)

func TestPromptTerminalSetupOnceFiresForAnUnconfiguredWritableTerminal(t *testing.T) {
	notice.Reset()
	t.Cleanup(notice.Reset)
	clearDetectionEnv(t)
	t.Setenv("TERM_PROGRAM", "ghostty")
	home := t.TempDir()
	t.Setenv("HOME", home)
	configHome := filepath.Join(home, ".config")
	t.Setenv("XDG_CONFIG_HOME", configHome)

	promptTerminalSetupOnce()

	n, ok := notice.Latest()
	if !ok {
		t.Fatal("no notice was reported")
	}
	if !strings.Contains(n.Text, "setup-terminal") {
		t.Errorf("the notice does not point at the verb: %q", n.Text)
	}
	if !termsetup.PromptSeen(configHome) {
		t.Error("the prompt fired but was not recorded as seen")
	}
}

func TestPromptTerminalSetupOnceNeverFiresTwice(t *testing.T) {
	notice.Reset()
	t.Cleanup(notice.Reset)
	clearDetectionEnv(t)
	t.Setenv("TERM_PROGRAM", "ghostty")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	promptTerminalSetupOnce()
	notice.Reset() // clear what the first call reported, so the second call's silence is unambiguous

	promptTerminalSetupOnce()
	if _, ok := notice.Latest(); ok {
		t.Error("the prompt fired a second time on the same machine")
	}
}

// D2 (2026-12-15): the notice is for every terminal on a new machine, since a
// click can be wrong in one whose keys are already set up - or that no key
// setup can reach. The once-ever marker is unchanged, so a machine that has
// seen it does not see it again.
func TestPromptTerminalSetupOnceFiresWhateverTheTerminalAndItsConfig(t *testing.T) {
	for _, tc := range []struct {
		name, termProgram string
		prepare           func(t *testing.T, configHome string)
		wantTerminal      string
	}{
		{"already configured", "ghostty", func(t *testing.T, ch string) {
			if _, err := termsetup.Apply(termsetup.Ghostty, ch); err != nil {
				t.Fatal(err)
			}
		}, "Ghostty"},
		{"a manual-only terminal", "iTerm.app", nil, "iTerm2"},
		{"Terminal.app", "Apple_Terminal", nil, "Terminal.app"},
		{"an unrecognised terminal", "", nil, "your terminal"},
		{"a config that conflicts", "alacritty", func(t *testing.T, ch string) {
			path := termsetup.InfoFor(termsetup.Alacritty).ConfigPath(ch)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("[keyboard]\nbindings = []\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "Alacritty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			notice.Reset()
			t.Cleanup(notice.Reset)
			clearDetectionEnv(t)
			t.Setenv("TERM_PROGRAM", tc.termProgram)
			if tc.termProgram == "alacritty" {
				t.Setenv("TERM_PROGRAM", "")
				t.Setenv("ALACRITTY_WINDOW_ID", "1")
			}
			home := t.TempDir()
			t.Setenv("HOME", home)
			configHome := filepath.Join(home, ".config")
			t.Setenv("XDG_CONFIG_HOME", configHome)
			if tc.prepare != nil {
				tc.prepare(t, configHome)
			}

			promptTerminalSetupOnce()

			n, ok := notice.Latest()
			if !ok {
				t.Fatal("no notice was reported")
			}
			if !strings.Contains(n.Text, tc.wantTerminal) {
				t.Errorf("the notice does not name the terminal %q: %q", tc.wantTerminal, n.Text)
			}
			if !termsetup.PromptSeen(configHome) {
				t.Error("the notice fired but was not recorded as seen")
			}
		})
	}
}

// One line: a notice owns one row, and a second line would be cut or wrap.
func TestThePromptIsOneShortLineAboutKeysAndClicks(t *testing.T) {
	for _, format := range []string{promptTerminalSetupOnceFormat, promptTerminalSetupOnceNoPasteFormat} {
		testOneShortPromptLine(t, format)
	}
}

func testOneShortPromptLine(t *testing.T, format string) {
	t.Helper()
	for _, term := range []string{"Ghostty", "your terminal", "Terminal.app"} {
		line := fmt.Sprintf(format, term)
		if strings.ContainsAny(line, "\n\r") {
			t.Errorf("the notice for %s is more than one line: %q", term, line)
		}
		if n := utf8.RuneCountInString(line); n > 140 {
			t.Errorf("the notice for %s is %d characters: %q", term, n, line)
		}
		for _, want := range []string{"wake setup-terminal", "clicks", "One-time notice"} {
			if !strings.Contains(line, want) {
				t.Errorf("the notice for %s lacks %q: %q", term, want, line)
			}
		}
		// The row is cut at the window's width (an 80-column window draws 76 cells of
		// it), so what the notice is for comes first and the aside after.
		if n := utf8.RuneCountInString(line[:strings.Index(line, "clicks")+len("clicks")]); n > 76 {
			t.Errorf("the notice for %s says what it is for only by cell %d, past an 80-column window's 76: %q", term, n, line)
		}
	}
}

// What the verb does differs by terminal (it writes the keys for three and prints the
// steps for the rest), so the notice promises only what holds for all: that it helps
// with keys and checks clicks.
func TestThePromptDoesNotPromiseToWriteWhatTheVerbOnlyPrints(t *testing.T) {
	line := fmt.Sprintf(promptTerminalSetupOnceFormat, "Terminal.app")
	for _, claim := range []string{"sets up Shift+Enter", "Cmd+Left/Right"} {
		if strings.Contains(line, claim) {
			t.Errorf("the notice claims %q, which the verb only prints steps for in Terminal.app: %q", claim, line)
		}
	}
}

// The notice says to paste an image with Ctrl+V only where Wake can read one off the clipboard.
func TestThePromptSaysHowToPasteAnImageOnlyWhereTheClipboardCanBeRead(t *testing.T) {
	for _, readable := range []bool{true, false} {
		notice.Reset()
		t.Cleanup(notice.Reset)
		clearDetectionEnv(t)
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		old := clipboardImageReadable
		clipboardImageReadable = func() bool { return readable }
		t.Cleanup(func() { clipboardImageReadable = old })

		promptTerminalSetupOnce()

		n, ok := notice.Latest()
		if !ok {
			t.Fatal("no notice was reported")
		}
		if got := strings.Contains(n.Text, "paste an image with Ctrl+V"); got != readable {
			t.Errorf("readable %v: the notice says to paste with Ctrl+V = %v: %q", readable, got, n.Text)
		}
		if !readable && strings.Contains(n.Text, "Ctrl+V") {
			t.Errorf("the notice promises Ctrl+V where Wake cannot read an image: %q", n.Text)
		}
	}
}
