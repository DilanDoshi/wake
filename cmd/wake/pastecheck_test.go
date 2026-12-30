package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/termsetup"
)

// --- the flag -----------------------------------------------------------------

func TestSetupTerminalFlagsParsesCheckPaste(t *testing.T) {
	got, err := setupTerminalFlags([]string{"--check-paste"})
	if err != nil || !got.CheckPaste || got.Yes || got.Undo || got.CheckClicks {
		t.Fatalf("setupTerminalFlags(--check-paste) = %+v, %v", got, err)
	}
}

func TestCheckPasteRunsByItself(t *testing.T) {
	for _, other := range []string{"--yes", "-y", "--undo", "--check-clicks"} {
		for _, args := range [][]string{{"--check-paste", other}, {other, "--check-paste"}} {
			_, err := setupTerminalFlags(args)
			if err == nil {
				t.Errorf("%v was accepted", args)
				continue
			}
			if !strings.Contains(err.Error(), "--check-paste") {
				t.Errorf("the refusal for %v does not name --check-paste: %v", args, err)
			}
		}
	}
}

// --- the verb -----------------------------------------------------------------

// fakePasteCheck stands in for the real paste check, which takes the terminal: it
// records what it was asked about and hands back a probe in which ⌘V pasted a path
// and ⌃V arrived as a key.
type fakePasteCheck struct {
	calls []termsetup.Emulator
	mux   []termsetup.Multiplexer
	err   error
}

func installFakePasteCheck(t *testing.T, onATerminal bool) *fakePasteCheck {
	t.Helper()
	f := &fakePasteCheck{}
	oldRun, oldTTY := pasteCheckRunner, onATerminalNow
	t.Cleanup(func() { pasteCheckRunner, onATerminalNow = oldRun, oldTTY })
	onATerminalNow = func() bool { return onATerminal }
	pasteCheckRunner = func(e termsetup.Emulator, m termsetup.Multiplexer) (termsetup.PasteProbe, error) {
		f.calls, f.mux = append(f.calls, e), append(f.mux, m)
		return termsetup.PasteProbe{}.Pasted("/tmp/shot.png", true).Next().CtrlV().Next(), f.err
	}
	return f
}

func TestCheckPasteRunsOnlyTheCheckAndWritesNothing(t *testing.T) {
	ch := scratchTerminal(t, "ghostty")
	f := installFakePasteCheck(t, true)
	var out bytes.Buffer
	if err := runSetupTerminal([]string{"--check-paste"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || f.calls[0] != termsetup.Ghostty {
		t.Fatalf("the check ran for %v, want once for Ghostty", f.calls)
	}
	s := out.String()
	for _, want := range []string{"detected: Ghostty", "paste check - Ghostty", "✔ ⌘V with an image", "⌃V"} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %q:\n%s", want, s)
		}
	}
	for _, not := range []string{"this will add to", "apply this change", "clicks in", "check your clicks now"} {
		if strings.Contains(s, not) {
			t.Errorf("--check-paste printed %q:\n%s", not, s)
		}
	}
	if _, err := os.Stat(ch); !os.IsNotExist(err) {
		t.Errorf("--check-paste created %s (%v): it must write no config", ch, err)
	}
}

// The report says what ⌃V is worth on this machine, as asked of ui.ClipboardImageReadable:
// the clipboard's image where Wake can read one, text only where it cannot, and never a
// promise the machine cannot keep.
func TestCheckPasteSaysWhatThisMachineDoesWithCtrlV(t *testing.T) {
	for _, readable := range []bool{false, true} {
		scratchTerminal(t, "ghostty")
		installFakePasteCheck(t, true)
		old := clipboardImageReadable
		clipboardImageReadable = func() bool { return readable }
		t.Cleanup(func() { clipboardImageReadable = old })
		var out bytes.Buffer
		if err := runSetupTerminal([]string{"--check-paste"}, strings.NewReader(""), &out); err != nil {
			t.Fatal(err)
		}
		want, not := "no way to read an image off this machine's clipboard", "Wake pastes the clipboard's image"
		if readable {
			want, not = not, want
		}
		if !strings.Contains(out.String(), want) || strings.Contains(out.String(), not) {
			t.Errorf("readable %v: the report should say %q and not %q:\n%s", readable, want, not, out.String())
		}
	}
}

func TestCheckPasteNeedsATerminal(t *testing.T) {
	scratchTerminal(t, "ghostty")
	f := installFakePasteCheck(t, false)
	err := runSetupTerminal([]string{"--check-paste"}, strings.NewReader(""), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "needs a terminal") {
		t.Fatalf("error = %v, want one saying the check needs a terminal", err)
	}
	if len(f.calls) != 0 {
		t.Error("the check ran with no terminal to run on")
	}
}

func TestCheckPastePassesTheMultiplexer(t *testing.T) {
	scratchTerminal(t, "ghostty")
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	f := installFakePasteCheck(t, true)
	if err := runSetupTerminal([]string{"--check-paste"}, strings.NewReader(""), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if len(f.mux) != 1 || f.mux[0] != termsetup.Tmux {
		t.Errorf("the check was told the multiplexer %v, want tmux", f.mux)
	}
}

func TestACheckPasteThatFailsToRunIsAnError(t *testing.T) {
	scratchTerminal(t, "ghostty")
	f := installFakePasteCheck(t, true)
	f.err = errors.New("entering raw mode: bad file descriptor")
	err := runSetupTerminal([]string{"--check-paste"}, strings.NewReader(""), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "raw mode") || !strings.Contains(err.Error(), "paste check") {
		t.Errorf("error = %v, want the check's own error, named", err)
	}
}

// --- the program ---------------------------------------------------------------

func pasteModel() pasteCheckModel {
	next, _ := newPasteCheck(termsetup.Ghostty, termsetup.NoMultiplexer).Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return next.(pasteCheckModel)
}

func feedPaste(m pasteCheckModel, msgs ...tea.Msg) pasteCheckModel {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(pasteCheckModel)
	}
	return m
}

func pasted(text string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true}
}

var (
	pasteCtrlVKey = tea.KeyMsg{Type: tea.KeyCtrlV}
	pasteEnter    = tea.KeyMsg{Type: tea.KeyEnter}
)

func typed(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestThePasteCheckNamesTheTerminalAndTheStepItIsOn(t *testing.T) {
	v := pasteModel().View()
	for _, want := range []string{"Wake paste check", "Ghostty", "step 1 of 2", "copy an image", "⌘V", "↵ next", "q finish", "⌃C⌃C"} {
		if !strings.Contains(v, want) {
			t.Errorf("the first screen lacks %q:\n%s", want, v)
		}
	}
}

func TestWhatArrivesIsShownAndEnterMovesOn(t *testing.T) {
	m := feedPaste(pasteModel(), pasted(`/tmp/Screenshot\ 1.png`))
	if v := m.View(); !strings.Contains(v, "a paste of the image's path") {
		t.Errorf("a path paste is not shown:\n%s", v)
	}
	m = feedPaste(m, pasteEnter)
	if v := m.View(); !strings.Contains(v, "step 2 of 2") || !strings.Contains(v, "⌃V") {
		t.Errorf("↵ did not move on to ⌃V:\n%s", v)
	}
	m = feedPaste(m, pasteCtrlVKey, pasteEnter)
	if !m.probe.Done() {
		t.Fatalf("both steps are not done: %+v", m.probe)
	}
	if got := m.probe.Seen(termsetup.PasteCmdV); got != termsetup.SawImagePath {
		t.Errorf("⌘V saw %b, want its path alone", got)
	}
	if got := m.probe.Seen(termsetup.PasteCtrlV); got != termsetup.SawCtrlV {
		t.Errorf("⌃V saw %b, want its byte alone", got)
	}
	if v := m.View(); !strings.Contains(v, "done") {
		t.Errorf("the finished screen does not say so:\n%s", v)
	}
}

// A terminal that sends a path and the ⌃V byte for one ⌘V is the thing this finds out.
func TestAPathAndTheCtrlVByteForOnePasteAreBothShown(t *testing.T) {
	m := feedPaste(pasteModel(), pasted("/tmp/shot.png"), pasteCtrlVKey)
	v := m.View()
	for _, want := range []string{"a paste of the image's path", "a ⌃V key"} {
		if !strings.Contains(v, want) {
			t.Errorf("the screen lacks %q:\n%s", want, v)
		}
	}
	if m.probe.Seen(termsetup.PasteCtrlV) != 0 {
		t.Error("a ⌃V that arrived with the first paste was kept for the second")
	}
}

func TestAnEmptyPasteAndAPasteOfTextAreTold(t *testing.T) {
	if v := feedPaste(pasteModel(), pasted("")).View(); !strings.Contains(v, "an empty paste") {
		t.Errorf("an empty paste is not shown:\n%s", v)
	}
	if v := feedPaste(pasteModel(), pasted("hello")).View(); !strings.Contains(v, "a paste of text") {
		t.Errorf("a paste of text is not shown:\n%s", v)
	}
}

// What a terminal that does not bracket a paste sends is the characters themselves.
func TestTypedCharactersAreShownAsTypedNotAsNothing(t *testing.T) {
	m := feedPaste(pasteModel(), typed("/tmp/shot.png"))
	if v := m.View(); !strings.Contains(v, "typed characters") {
		t.Errorf("typed characters are not shown:\n%s", v)
	}
	if got := m.probe.Seen(termsetup.PasteCmdV); got != termsetup.SawTyped {
		t.Errorf("⌘V saw %b, want typed characters alone", got)
	}
}

// The screen says what arrived and judges nothing: the report is what says what Wake does
// with it, and a tick here would contradict it (a paste of text, ticked, is no image).
func TestTheLiveScreenJudgesNothing(t *testing.T) {
	m := feedPaste(pasteModel(), pasted("hello"), pasteEnter, pasteCtrlVKey, pasteEnter)
	if v := m.View(); strings.ContainsAny(v, "✔✘") {
		t.Errorf("the screen ticks or crosses a step:\n%s", v)
	}
}

// One key is a key, not a paste: a stray n, or an Option-letter, says nothing of the terminal.
func TestASingleKeyIsNotTypedCharacters(t *testing.T) {
	for _, key := range []tea.KeyMsg{typed("n"), typed("x"), {Type: tea.KeyRunes, Runes: []rune("xy"), Alt: true}} {
		if got := feedPaste(pasteModel(), key).probe.Seen(termsetup.PasteCmdV); got != 0 {
			t.Errorf("%v was kept as %b", key, got)
		}
	}
}

func TestEnterMovesOnWithNothingHavingArrived(t *testing.T) {
	m := feedPaste(pasteModel(), pasteEnter)
	if k, ok := m.probe.Asking(); !ok || k != termsetup.PasteCtrlV {
		t.Errorf("n left the check asking for (%v, %v)", k, ok)
	}
	if m.probe.Seen(termsetup.PasteCmdV) != 0 {
		t.Errorf("a skipped step saw %b", m.probe.Seen(termsetup.PasteCmdV))
	}
}

// Words pasted into the box are not keys: a paste of q must not end the check.
func TestAPasteIsNeverAKeyPress(t *testing.T) {
	m := pasteModel()
	for _, text := range []string{"q", "\r", "\x1b"} {
		next, cmd := m.Update(pasted(text))
		if cmd != nil {
			t.Errorf("a paste of %q returned a command", text)
		}
		m = next.(pasteCheckModel)
		if !m.probe.Seen(termsetup.PasteCmdV).Has(termsetup.SawText) {
			t.Errorf("a paste of %q was not kept as what arrived", text)
		}
	}
	if k, ok := m.probe.Asking(); !ok || k != termsetup.PasteCmdV {
		t.Errorf("a paste moved the check on: asking (%v, %v)", k, ok)
	}
}

func TestQAndEscEndTheCheckAndEnterEndsADoneOne(t *testing.T) {
	for _, key := range []tea.KeyMsg{typed("q"), {Type: tea.KeyEsc}, {Type: tea.KeyCtrlC}} {
		if _, cmd := pasteModel().Update(key); cmd == nil || cmd() != tea.Quit() {
			t.Errorf("%v did not quit", key)
		}
	}
	if _, cmd := pasteModel().Update(pasteEnter); cmd != nil {
		t.Error("↵ before the end quit the check: it moves on")
	}
	done := feedPaste(pasteModel(), pasteEnter, pasteEnter)
	if _, cmd := done.Update(pasteEnter); cmd == nil || cmd() != tea.Quit() {
		t.Error("↵ on the finished check did not quit")
	}
}

func TestThePasteCheckSaysWhatAMultiplexerMeans(t *testing.T) {
	m := newPasteCheck(termsetup.Ghostty, termsetup.Tmux)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if v := next.(pasteCheckModel).View(); !strings.Contains(v, "inside tmux: what arrives is what tmux sends on") {
		t.Errorf("the screen does not say what tmux means:\n%s", v)
	}
}

func TestAWindowTooSmallForTheCheckSaysSo(t *testing.T) {
	next, _ := newPasteCheck(termsetup.Ghostty, termsetup.NoMultiplexer).Update(tea.WindowSizeMsg{Width: 30, Height: 8})
	m := next.(pasteCheckModel)
	if v := m.View(); !strings.Contains(v, "bigger") {
		t.Errorf("a window too small to read the check in does not say so:\n%s", v)
	}
}

func TestThePasteCheckScreenFitsTheWindow(t *testing.T) {
	m := pasteModel()
	for _, v := range []string{m.View(), feedPaste(m, pasted("/tmp/a.png")).View(), feedPaste(m, pasteEnter, pasteEnter).View()} {
		lines := strings.Split(v, "\n")
		if len(lines) > 24 {
			t.Errorf("the view is %d rows in a 24-row window", len(lines))
		}
		for _, l := range lines {
			if w := lipgloss.Width(l); w > 80 {
				t.Errorf("a %d-cell row in an 80-column window: %q", w, l)
			}
		}
	}
}

// A long line is cut with an ellipsis where the window ends, never wrapped into the next row.
func TestALongArrivalIsCutWithAnEllipsisInANarrowWindow(t *testing.T) {
	next, _ := newPasteCheck(termsetup.Ghostty, termsetup.NoMultiplexer).Update(tea.WindowSizeMsg{Width: pasteMinWidth, Height: 24})
	m := feedPaste(next.(pasteCheckModel), pasted("/tmp/a.png"), pasteCtrlVKey, typed("/tmp/b.png"))
	var cut string
	for _, l := range strings.Split(m.View(), "\n") {
		if strings.Contains(l, "⌘V with an image") {
			cut = l
		}
		if w := lipgloss.Width(l); w > pasteMinWidth {
			t.Errorf("a %d-cell row in a %d-column window: %q", w, pasteMinWidth, l)
		}
	}
	if !strings.HasSuffix(cut, "…") {
		t.Errorf("the ⌘V step's arrival is not cut with an ellipsis: %q", cut)
	}
}

// Unstubbed, the verb asks the machine: the fake clipboard tools (the ones a pty test puts
// on the PATH) make it true, and an empty PATH makes it false.
func TestTheVerbAsksTheMachineByDefault(t *testing.T) {
	withFakeClipboard(t)
	if !clipboardImageReadable() {
		t.Error("not readable with the clipboard tools on the PATH")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	if clipboardImageReadable() {
		t.Error("readable with no clipboard tool on the PATH")
	}
}
