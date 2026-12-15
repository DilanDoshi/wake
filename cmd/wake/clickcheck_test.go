package main

import (
	"fmt"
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

// At the drag step with a press held: a hover (motion with no button) is no movement,
// and a wheel notch is neither a press nor a release - it must not replace the press
// that is down, or the drag after it goes unjudged.
func TestAHoverAndAWheelNotchDuringAPressAreNotPartOfTheDrag(t *testing.T) {
	atDrag := func() clickCheckModel {
		m := newModel()
		return feed(m, press(m, false, false), release(m), press(m, true, false), release(m), press(m, false, true), release(m))
	}
	hover := func(m clickCheckModel) tea.Msg {
		return at(m, tea.MouseActionMotion, tea.MouseButtonNone, false, false)
	}
	wheel := func(m clickCheckModel) tea.Msg {
		return at(m, tea.MouseActionPress, tea.MouseButtonWheelUp, false, false)
	}

	m := atDrag()
	m = feed(m, press(m, false, false), hover(m), release(m))
	if got := m.probe.Step(termsetup.ClickDrag); got.State != termsetup.StepPending || !strings.Contains(got.Hint, "no movement") {
		t.Errorf("a hover counted as movement: %+v", got)
	}

	m = atDrag()
	moved := at(m, tea.MouseActionMotion, tea.MouseButtonLeft, false, false)
	m = feed(m, press(m, false, false), wheel(m), moved, release(m))
	if got := m.probe.Step(termsetup.ClickDrag); got.State != termsetup.StepArrived {
		t.Errorf("a wheel notch mid-drag replaced the press: %+v", got)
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

func TestTheScreenNamesTheMultiplexerTheCheckIsInside(t *testing.T) {
	for m, want := range map[termsetup.Multiplexer]string{
		termsetup.Tmux: "inside tmux", termsetup.Cmux: "inside cmux",
	} {
		v := sized(newClickCheck(termsetup.Ghostty, m), 80, 24).View()
		if !strings.Contains(v, want) {
			t.Errorf("the screen does not say %q:\n%s", want, v)
		}
	}
	if v := newModel().View(); strings.Contains(v, "inside ") {
		t.Errorf("the screen names a multiplexer when there is none:\n%s", v)
	}
}

func TestTheStepCountComesFromTheStepsAsked(t *testing.T) {
	want := fmt.Sprintf("step 1 of %d", len(termsetup.ProbeOrder))
	if v := newModel().View(); !strings.Contains(v, want) {
		t.Errorf("the title does not say %q:\n%s", want, v)
	}
}

// The longest line is a step carrying a hint; in a window narrower than it, it is cut
// with an ellipsis rather than wrapped into the next row or clipped mid-word.
func TestALongHintIsCutWithAnEllipsisInANarrowWindow(t *testing.T) {
	m := sized(newClickCheck(termsetup.Ghostty, termsetup.NoMultiplexer), 60, 24)
	m = feed(m, press(m, false, false), release(m), press(m, false, false), release(m)) // Shift came plain
	var cut string
	for _, l := range strings.Split(m.View(), "\n") {
		if strings.Contains(l, "Shift-click") {
			cut = l
		}
		if w := lipgloss.Width(l); w > 60 {
			t.Errorf("a %d-cell row in a 60-column window: %q", w, l)
		}
	}
	if !strings.HasSuffix(cut, "…") {
		t.Errorf("the Shift step's hint is not cut with an ellipsis: %q", cut)
	}
	if got := strings.Count(m.View(), "\n") + 1; got > 24 {
		t.Errorf("the view is %d rows in a 24-row window: a long row wrapped", got)
	}
}

// A right-button press at the Ctrl step is named, and a plain right-click elsewhere is not a click.
func TestARightClickAtTheCtrlStepIsNamedOnTheScreen(t *testing.T) {
	m := newModel()
	m = feed(m, press(m, false, false), release(m), press(m, true, false), release(m),
		at(m, tea.MouseActionPress, tea.MouseButtonRight, false, false))
	if v := m.View(); !strings.Contains(v, "arrived as a right-click") {
		t.Errorf("the screen does not name a right-click at the Ctrl step:\n%s", v)
	}
	if m.probe.Step(termsetup.ClickCtrl).State == termsetup.StepArrived {
		t.Error("a right-click ticked the Ctrl step")
	}
}

// The box's own corners are inside it, and the cell beyond each is not: a first or
// last cell lost to an off-by-one is a click that does not count.
func TestTheBoxCountsItsFirstAndLastCellsAndDrawsWhereItCounts(t *testing.T) {
	m := newModel()
	r := m.box()
	for _, cell := range []struct{ x, y int }{{r.x, r.y}, {r.x + r.w - 1, r.y + r.h - 1}} {
		got := feed(m, tea.MouseMsg{X: cell.x, Y: cell.y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if got.probe.Step(termsetup.ClickPlain).State != termsetup.StepArrived {
			t.Errorf("a press on the box's cell (%d,%d) did not count", cell.x, cell.y)
		}
	}
	// And it is drawn there: the top-left corner at (x, y), the bottom-right at (x+w-1, y+h-1).
	rows := strings.Split(m.View(), "\n")
	if top := []rune(rows[r.y]); len(top) <= r.x || top[r.x] != '┌' {
		t.Errorf("the box's top-left corner is not drawn at (%d,%d): %q", r.x, r.y, rows[r.y])
	}
	if bottom := []rune(rows[r.y+r.h-1]); len(bottom) <= r.x+r.w-1 || bottom[r.x+r.w-1] != '┘' {
		t.Errorf("the box's bottom-right corner is not drawn at (%d,%d): %q", r.x+r.w-1, r.y+r.h-1, rows[r.y+r.h-1])
	}
}
