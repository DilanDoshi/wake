package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/termsetup"
)

func sized(m clickCheckModel, w, h int) clickCheckModel {
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(clickCheckModel)
}

func feed(m clickCheckModel, msgs ...tea.Msg) clickCheckModel {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(clickCheckModel)
	}
	return m
}

// at is a mouse message inside the box, with the modifiers a terminal said were held.
func at(m clickCheckModel, action tea.MouseAction, button tea.MouseButton, shift, ctrl bool) tea.MouseMsg {
	r := m.box()
	return tea.MouseMsg{X: r.x + 3, Y: r.y + 1, Action: action, Button: button, Shift: shift, Ctrl: ctrl}
}

func press(m clickCheckModel, shift, ctrl bool) tea.MouseMsg {
	return at(m, tea.MouseActionPress, tea.MouseButtonLeft, shift, ctrl)
}

func release(m clickCheckModel) tea.MouseMsg {
	return at(m, tea.MouseActionRelease, tea.MouseButtonLeft, false, false)
}

func newModel() clickCheckModel {
	return sized(newClickCheck(termsetup.Ghostty, termsetup.NoMultiplexer), 80, 24)
}

func TestTheCheckNamesTheTerminalAndTheStepItIsOn(t *testing.T) {
	v := newModel().View()
	for _, want := range []string{"Wake click check", "Ghostty", "step 1 of 4", "click anywhere in this box", "n skip", "q finish", "⌃C⌃C"} {
		if !strings.Contains(v, want) {
			t.Errorf("the first screen lacks %q:\n%s", want, v)
		}
	}
}

func TestEachClickTicksItsLineAndAsksForTheNext(t *testing.T) {
	m := newModel()
	m = feed(m, press(m, false, false), release(m))
	v := m.View()
	if !strings.Contains(v, "✔ click") || !strings.Contains(v, "step 2 of 4") || !strings.Contains(v, "hold ⇧ and click") {
		t.Errorf("after a plain click:\n%s", v)
	}
	m = feed(m, press(m, true, false), release(m))
	if v := m.View(); !strings.Contains(v, "✔ Shift-click") || !strings.Contains(v, "hold ⌃ and click") {
		t.Errorf("after a Shift-click:\n%s", v)
	}
}

func TestADragIsAPressMovementAndARelease(t *testing.T) {
	m := newModel()
	m = feed(m, press(m, false, false), release(m), press(m, true, false), release(m), press(m, false, true), release(m))
	motion := at(m, tea.MouseActionMotion, tea.MouseButtonLeft, false, false)
	m = feed(m, press(m, false, false), motion, release(m))
	if !m.probe.Done() || m.probe.Step(termsetup.ClickDrag).State != termsetup.StepArrived {
		t.Fatalf("a drag did not finish the check: %+v", m.probe)
	}
	if v := m.View(); !strings.Contains(v, "done") {
		t.Errorf("the finished screen does not say so:\n%s", v)
	}
}

// Terminal.app sends a Ctrl-click's press twice before its one release.
func TestADoubledCtrlPressIsOneClick(t *testing.T) {
	m := newModel()
	m = feed(m, press(m, false, false), release(m), press(m, true, false), release(m))
	m = feed(m, press(m, false, true), press(m, false, true), release(m))
	if m.probe.Step(termsetup.ClickCtrl).State != termsetup.StepArrived {
		t.Fatalf("a doubled Ctrl press was not a Ctrl-click: %+v", m.probe)
	}
	if k, _ := m.probe.Asking(); k != termsetup.ClickDrag || m.probe.Step(termsetup.ClickDrag).Hint != "" {
		t.Errorf("the second press leaked into the drag step: asking %v, %+v", k, m.probe.Step(termsetup.ClickDrag))
	}
}

func TestAClickOutsideTheBoxIsNotACheck(t *testing.T) {
	m := newModel()
	r := m.box()
	for _, p := range []struct{ x, y int }{{r.x - 1, r.y}, {r.x, r.y - 1}, {r.x + r.w, r.y}, {r.x, r.y + r.h}} {
		m = feed(m, tea.MouseMsg{X: p.x, Y: p.y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	}
	if m.probe.Step(termsetup.ClickPlain).State != termsetup.StepPending {
		t.Errorf("a press outside the box ticked a step: %+v", m.probe)
	}
}

func TestTheWheelAndMotionWithNoButtonAreNotClicks(t *testing.T) {
	m := newModel()
	m = feed(m,
		at(m, tea.MouseActionPress, tea.MouseButtonWheelUp, false, false),
		at(m, tea.MouseActionMotion, tea.MouseButtonNone, false, false),
	)
	if m.probe.Step(termsetup.ClickPlain).State != termsetup.StepPending {
		t.Errorf("the wheel or a hover ticked a step: %+v", m.probe)
	}
}

func TestAShiftClickThatArrivesPlainIsShownWithWhatArrived(t *testing.T) {
	m := newModel()
	m = feed(m, press(m, false, false), release(m), press(m, false, false), release(m))
	if v := m.View(); !strings.Contains(v, "arrived as a plain click") {
		t.Errorf("the screen does not say what arrived instead:\n%s", v)
	}
}

func TestSkipGivesUpOnTheStepAndMarksIt(t *testing.T) {
	m := feed(newModel(), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if v := m.View(); !strings.Contains(v, "✘ click") || !strings.Contains(v, "step 2 of 4") {
		t.Errorf("after n:\n%s", v)
	}
}

func TestTheKeysThatFinishTheCheck(t *testing.T) {
	for name, key := range map[string]tea.KeyMsg{
		"q":      {Type: tea.KeyRunes, Runes: []rune{'q'}},
		"esc":    {Type: tea.KeyEsc},
		"ctrl+c": {Type: tea.KeyCtrlC},
	} {
		_, cmd := newModel().Update(key)
		if cmd == nil || cmd() != tea.Quit() {
			t.Errorf("%s did not quit", name)
		}
	}
	_, cmd := newModel().Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Error("↵ quit a check that is not finished")
	}
}

func TestEnterFinishesACheckThatIsDone(t *testing.T) {
	m := newModel()
	for range 4 {
		m = feed(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	}
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd == nil || cmd() != tea.Quit() {
		t.Error("↵ did not finish a check that is done")
	}
}

func TestAWindowTooSmallForTheBoxSaysSoAndTakesNoClicks(t *testing.T) {
	m := sized(newClickCheck(termsetup.Ghostty, termsetup.NoMultiplexer), 30, 8)
	if v := m.View(); !strings.Contains(v, "bigger") {
		t.Errorf("a 30x8 window:\n%s", v)
	}
	r := m.box()
	m = feed(m, tea.MouseMsg{X: r.x + 1, Y: r.y + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.probe.Step(termsetup.ClickPlain).State != termsetup.StepPending {
		t.Error("a click was counted in a window too small to show the box")
	}
}

func TestTheScreenFitsTheWindow(t *testing.T) {
	m := newModel()
	for _, v := range []string{m.View(), feed(m, press(m, false, false)).View()} {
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

func TestTheInsideOfTheBoxNamesTheClickBeingAskedFor(t *testing.T) {
	for want, steps := range map[string]int{"click anywhere": 0, "hold ⇧": 1, "hold ⌃": 2, "press here, drag": 3} {
		m := newModel()
		for range steps {
			m = feed(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		}
		if !strings.Contains(m.View(), want) {
			t.Errorf("after %d skips the box does not say %q:\n%s", steps, want, m.View())
		}
	}
}

// A drag with Ctrl held (it does not arrive as a drag in cmux) must not tick the
// drag, and the screen says what to do instead.
func TestACtrlHeldDragDoesNotTickTheDragAndTheScreenSaysWhy(t *testing.T) {
	m := newModel()
	m = feed(m, press(m, false, false), release(m), press(m, true, false), release(m), press(m, false, true), release(m))
	motion := at(m, tea.MouseActionMotion, tea.MouseButtonLeft, false, true)
	m = feed(m, press(m, false, true), motion, release(m))
	if m.probe.Step(termsetup.ClickDrag).State == termsetup.StepArrived {
		t.Fatalf("a Ctrl-held drag ticked the drag: %+v", m.probe)
	}
	if v := m.View(); !strings.Contains(v, "Ctrl held: drag with no key held") {
		t.Errorf("the screen does not say why:\n%s", v)
	}
}
