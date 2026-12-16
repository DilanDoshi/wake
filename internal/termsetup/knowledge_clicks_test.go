package termsetup

import (
	"strings"
	"testing"
)

// every is each terminal this package knows, Unknown included: the table is
// total over it, and a terminal added to Emulator without click knowledge
// fails here rather than printing nothing.
var every = []Emulator{Unknown, Ghostty, Kitty, Alacritty, ITerm2, AppleTerminal, VSCode, WezTerm}

// physical are the kinds a terminal's table must classify itself; a
// double- or triple-click is Wake's own count of plain clicks (Info.Click).
var physical = []ClickKind{ClickPlain, ClickDrag, ClickShift, ClickCtrl}

func TestEveryTerminalClassifiesEveryPhysicalClickWithAReason(t *testing.T) {
	for _, e := range every {
		for _, k := range physical {
			c, ok := InfoFor(e).Clicks[k]
			if !ok {
				t.Errorf("%v has no entry for %v", e, k)
				continue
			}
			if strings.TrimSpace(c.Note) == "" {
				t.Errorf("%v %v has a status and no note saying why", e, k)
			}
			// ClickReport prints this note under a click the check just failed to see.
			if strings.Contains(c.Note, "--check-clicks") {
				t.Errorf("%v %v sends the reader to the check, which the report is already of: %q", e, k, c.Note)
			}
		}
	}
}

// A click that is not arriving must never be a dead end: either a setting to
// change, or - always - the key that does the same thing.
func TestAClickThatIsNotArrivingNamesWhatToDoInstead(t *testing.T) {
	for _, k := range ClickKinds {
		if strings.TrimSpace(k.Instead()) == "" {
			t.Errorf("%v has no keyboard alternative", k)
		}
	}
	for _, e := range every {
		for _, k := range physical {
			c := InfoFor(e).Clicks[k]
			if c.Status == ClickNeedsSetting && len(c.Steps) == 0 {
				t.Errorf("%v %v needs a setting and names none", e, k)
			}
			if c.Status != ClickNeedsSetting && len(c.Steps) != 0 {
				t.Errorf("%v %v has steps but is not marked as needing a setting", e, k)
			}
		}
	}
}

func TestTheKeyboardAlternativesNameTheKeysThatDoTheSameThing(t *testing.T) {
	for _, tc := range []struct {
		k    ClickKind
		want []string
	}{
		{ClickShift, []string{"⌃B", "⌃Y"}},
		{ClickCtrl, []string{"⌃Y"}},
		{ClickDrag, []string{"⌃Y", "⌃B"}},
		{ClickPlain, []string{"↵"}},
	} {
		for _, w := range tc.want {
			if !strings.Contains(tc.k.Instead(), w) {
				t.Errorf("%v: Instead() = %q, want it to name %s", tc.k, tc.k.Instead(), w)
			}
		}
	}
}

// The research findings, one per terminal, each held to the source it came
// from (docs/notes/decisions.md, 2026-12-15). A change here is a change of
// fact, not of wording.
func TestTerminalAppsWholeCheckPassed(t *testing.T) {
	for _, k := range physical {
		if got := InfoFor(AppleTerminal).Clicks[k]; got.Status != ClickArrives || !strings.Contains(got.Note, "seen") {
			t.Errorf("Terminal.app %v = %+v, want arrives and seen (the owner's full check, 2026-12-15)", k, got)
		}
	}
}

func TestWhatEachTerminalDoesWithTheModifiedClicks(t *testing.T) {
	for _, tc := range []struct {
		e     Emulator
		shift ClickStatus
		ctrl  ClickStatus
	}{
		{Ghostty, ClickArrives, ClickArrives},
		{Kitty, ClickNeedsSetting, ClickArrives},
		{Alacritty, ClickCannot, ClickArrives},
		{ITerm2, ClickUntested, ClickNeedsSetting},
		{AppleTerminal, ClickArrives, ClickArrives},
		{VSCode, ClickUntested, ClickUntested}, // arrives on macOS, kept for selection on Windows and Linux
		{WezTerm, ClickNeedsSetting, ClickArrives},
		{Unknown, ClickUntested, ClickUntested},
	} {
		got := InfoFor(tc.e).Clicks
		if got[ClickShift].Status != tc.shift {
			t.Errorf("%v Shift-click = %v, want %v", tc.e, got[ClickShift].Status, tc.shift)
		}
		if got[ClickCtrl].Status != tc.ctrl {
			t.Errorf("%v Ctrl-click = %v, want %v", tc.e, got[ClickCtrl].Status, tc.ctrl)
		}
	}
}

// Kitty's Shift-click is a global edit (it also takes Shift-drag selection
// from vim and tmux), so it is printed with that cost and never written.
func TestKittyShiftClickIsPrintedWithItsGlobalCostAndNeverInTheSnippet(t *testing.T) {
	info := InfoFor(Kitty)
	c := info.Clicks[ClickShift]
	steps := strings.Join(c.Steps, "\n")
	for _, want := range []string{"mouse_map shift+left press grabbed", "mouse_map shift+left click grabbed", "every program"} {
		if !strings.Contains(steps, want) {
			t.Errorf("Kitty's Shift-click steps lack %q:\n%s", want, steps)
		}
	}
	if strings.Contains(info.Snippet, "mouse_map") {
		t.Errorf("Kitty's written snippet carries a mouse_map line:\n%s", info.Snippet)
	}
}

// The snippets and the marker are byte-for-byte what earlier versions wrote:
// the marker's text is part of recognition, so a click line added here would
// not reach a user who already has the marker, and would break their Undo.
func TestTheWrittenSnippetsCarryNoClickSettings(t *testing.T) {
	for _, e := range []Emulator{Ghostty, Kitty, Alacritty} {
		s := strings.ToLower(InfoFor(e).Snippet)
		for _, bad := range []string{"mouse", "click", "shift-capture"} {
			if strings.Contains(s, bad) {
				t.Errorf("%v's snippet mentions %q:\n%s", e, bad, s)
			}
		}
	}
	if marker != "# added by `wake setup-terminal`: Shift+Enter sends a newline, and Cmd+Left/Right jump to line start/end" {
		t.Errorf("the marker changed: %q", marker)
	}
}

// Wake counts a double or triple click itself, from plain ones, so the
// terminal can only take it away by taking the plain click away.
func TestDoubleAndTripleClickFollowThePlainClick(t *testing.T) {
	for _, e := range every {
		info := InfoFor(e)
		got, want := info.Click(ClickMulti), info.Clicks[ClickPlain]
		if got.Status != want.Status {
			t.Errorf("%v: double/triple = %v, plain = %v", e, got.Status, want.Status)
		}
		if strings.TrimSpace(got.Note) == "" {
			t.Errorf("%v: double/triple has no note", e)
		}
	}
}

// The settings the two hand-edited terminals name are the ones their own
// docs name; iTerm2's is a checkbox, WezTerm's a Lua line, and neither is
// ever written for the user.
func TestTheManualClickStepsNameTheSettingsTheDocsName(t *testing.T) {
	for _, tc := range []struct {
		e    Emulator
		k    ClickKind
		want string
	}{
		{ITerm2, ClickCtrl, "^-Click reported to apps, does not open menu"},
		{WezTerm, ClickShift, "bypass_mouse_reporting_modifiers"},
	} {
		got := strings.Join(InfoFor(tc.e).Clicks[tc.k].Steps, "\n")
		if !strings.Contains(got, tc.want) {
			t.Errorf("%v %v steps lack %q:\n%s", tc.e, tc.k, tc.want, got)
		}
		if InfoFor(tc.e).AutoWritable {
			t.Errorf("%v is auto-writable; its click settings are printed, never written", tc.e)
		}
	}
	for _, k := range physical {
		if c := InfoFor(Alacritty).Clicks[k]; len(c.Steps) != 0 {
			t.Errorf("Alacritty %v has steps %v, but it has no click setting to change", k, c.Steps)
		}
	}
}
