// The click check: a small Bubble Tea program that asks for a click, a
// Shift-click, a Ctrl-click and a drag inside a box, and keeps what the
// terminal reported of each (termsetup.Probe). It reads the clicks the way
// Wake does - the same kill-switch pipe, cell-motion tracking and
// XTSHIFTESCAPE - so what it finds is what a room would receive. It touches no
// socket and no fleet, and writes no config.

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/termsetup"
	"github.com/DilanDoshi/wake/internal/ui"
)

// clickCheckFarewell is what the emergency exit leaves behind. It says nothing
// of a fleet, since the check has none.
const clickCheckFarewell = "The click check was closed. Nothing was changed."

const (
	boxX, boxY, boxW, boxH = 2, 2, 44, 5
	// minWidth and minHeight are the window the whole screen fits: the box, the
	// four steps and the lines around them.
	minWidth, minHeight = boxX + boxW + 2, 14
)

type rect struct{ x, y, w, h int }

type clickCheckModel struct {
	emulator      termsetup.Emulator
	mux           termsetup.Multiplexer
	probe         termsetup.Probe
	width, height int
}

func newClickCheck(e termsetup.Emulator, mux termsetup.Multiplexer) clickCheckModel {
	return clickCheckModel{emulator: e, mux: mux, probe: termsetup.NewProbe()}
}

// box is where a click counts, in the mouse's own 0-based cells.
func (m clickCheckModel) box() rect { return rect{boxX, boxY, boxW, boxH} }

func (m clickCheckModel) fits() bool { return m.width >= minWidth && m.height >= minHeight }

func (m clickCheckModel) Init() tea.Cmd { return nil }

func (m clickCheckModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		return m.key(msg)
	case tea.MouseMsg:
		m.probe = m.mouse(msg)
	}
	return m, nil
}

func (m clickCheckModel) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "enter":
		if m.probe.Done() {
			return m, tea.Quit
		}
	case "n":
		m.probe = m.probe.Skip()
	}
	return m, nil
}

// mouse folds one report. Only a press must land in the box: a drag may end
// outside it, and its release still has to be heard.
func (m clickCheckModel) mouse(msg tea.MouseMsg) termsetup.Probe {
	if tea.MouseEvent(msg).IsWheel() {
		return m.probe
	}
	switch msg.Action {
	case tea.MouseActionPress:
		if !m.fits() || !m.inBox(msg.X, msg.Y) {
			return m.probe
		}
		return m.probe.Press(termsetup.Press{Button: buttonOf(msg.Button), Shift: msg.Shift, Ctrl: msg.Ctrl, Alt: msg.Alt})
	case tea.MouseActionMotion:
		if msg.Button == tea.MouseButtonLeft {
			return m.probe.Motion()
		}
	case tea.MouseActionRelease:
		return m.probe.Release()
	}
	return m.probe
}

func (m clickCheckModel) inBox(x, y int) bool {
	r := m.box()
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

func buttonOf(b tea.MouseButton) termsetup.Button {
	switch b {
	case tea.MouseButtonLeft:
		return termsetup.ButtonLeft
	case tea.MouseButtonRight:
		return termsetup.ButtonRight
	default:
		return termsetup.ButtonOther
	}
}

// View draws the screen, cut to the window so a long hint never wraps a row
// into the next.
func (m clickCheckModel) View() string {
	if !m.fits() {
		return fmt.Sprintf("Make this window bigger (at least %dx%d) to check clicks; q finishes.", minWidth, minHeight)
	}
	steps := m.stepLines()
	var b strings.Builder
	b.WriteString(m.titleLine() + "\n")
	b.WriteString(m.noteLine() + "\n")
	b.WriteString(m.boxLines() + "\n\n")
	b.WriteString(strings.Join(steps, "\n") + "\n\n")
	b.WriteString(m.footerLine())
	return lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(m.height).Render(b.String())
}

func (m clickCheckModel) titleLine() string {
	left := fmt.Sprintf("Wake click check · %s", m.emulator)
	right := "done"
	if k, ok := m.probe.Asking(); ok {
		right = fmt.Sprintf("step %d of 4", stepNumber(k))
	}
	gap := max(1, boxX+boxW-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

// noteLine is the row under the title: nothing, or what a multiplexer means.
func (m clickCheckModel) noteLine() string {
	if m.mux == termsetup.NoMultiplexer {
		return ""
	}
	return fmt.Sprintf("inside %s: this shows what %s passes on", m.mux, m.mux)
}

func stepNumber(k termsetup.ClickKind) int {
	for i, s := range []termsetup.ClickKind{termsetup.ClickPlain, termsetup.ClickShift, termsetup.ClickCtrl, termsetup.ClickDrag} {
		if s == k {
			return i + 1
		}
	}
	return 0
}

func (m clickCheckModel) boxLines() string {
	pad := strings.Repeat(" ", boxX)
	inner := boxW - 2
	row := func(s string) string {
		return pad + "│" + lipgloss.PlaceHorizontal(inner, lipgloss.Center, s) + "│"
	}
	lines := []string{
		pad + "┌" + strings.Repeat("─", inner) + "┐",
		row(""), row(m.instruction()), row(""),
		pad + "└" + strings.Repeat("─", inner) + "┘",
	}
	return strings.Join(lines, "\n")
}

func (m clickCheckModel) instruction() string {
	k, ok := m.probe.Asking()
	if !ok {
		return "done: ↵ or q for the report"
	}
	switch k {
	case termsetup.ClickShift:
		return "hold ⇧ and click anywhere in this box"
	case termsetup.ClickCtrl:
		return "hold ⌃ and click anywhere in this box"
	case termsetup.ClickDrag:
		return "press here, drag, and let go"
	default:
		return "click anywhere in this box"
	}
}

func (m clickCheckModel) stepLines() []string {
	asking, _ := m.probe.Asking()
	done := m.probe.Done()
	var lines []string
	for _, k := range []termsetup.ClickKind{termsetup.ClickPlain, termsetup.ClickShift, termsetup.ClickCtrl, termsetup.ClickDrag} {
		s := m.probe.Step(k)
		mark, detail := "○", ""
		switch {
		case s.State == termsetup.StepArrived:
			mark, detail = "✔", "arrived"
		case s.State == termsetup.StepNotArrived:
			mark, detail = "✘", orElse(s.Hint, "did not arrive")
		case !done && k == asking:
			mark, detail = "▸", orElse(s.Hint, "waiting…")
		}
		lines = append(lines, fmt.Sprintf("  %s %-12s %s", mark, k, detail))
	}
	return lines
}

func (m clickCheckModel) footerLine() string {
	if m.probe.Done() {
		return "  ↵ or q: the report · ⌃C⌃C emergency exit"
	}
	return "  n skip · q finish · ⌃C⌃C emergency exit"
}

func orElse(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// runClickCheckProgram takes the terminal the way a room does - raw through the
// kill switch, the alt screen, cell-motion mouse reporting, Shift-clicks asked
// for and given back on every way out - runs the check and returns what it saw.
func runClickCheckProgram(e termsetup.Emulator, mux termsetup.Multiplexer) (termsetup.Probe, error) {
	kill, err := armKillSwitch("")
	if err != nil {
		return termsetup.Probe{}, err
	}
	if kill == nil {
		return termsetup.Probe{}, errors.New("there is no terminal to check")
	}
	defer kill.restore()
	kill.farewell = clickCheckFarewell
	kill.watchSignals()

	out := &guardedOutput{File: os.Stdout}
	// The title stack is pushed so handBack's pop (and the emergency exit's) is
	// balanced; Shift-clicks are asked for in the same write, as converseModel does.
	_, _ = out.WriteString(ui.TitleStackPush + shiftEscapeOn)
	p := tea.NewProgram(newClickCheck(e, mux),
		tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithOutput(out), tea.WithInput(kill.Input()))
	final, err := p.Run()
	out.handBack()
	kill.restore()
	if err != nil {
		return termsetup.Probe{}, err
	}
	m, ok := final.(clickCheckModel)
	if !ok {
		return termsetup.Probe{}, fmt.Errorf("the click check ended as a %T", final)
	}
	return m.probe, nil
}
