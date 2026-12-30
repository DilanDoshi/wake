// The paste check, `wake setup-terminal --check-paste`: a small Bubble Tea program that
// asks for ⌘V with an image copied and then for ⌃V, and keeps everything the terminal
// sent for each (termsetup.PasteProbe). It reads input the way main chat does - the same
// kill-switch pipe and bracketed paste - so what it finds is what main chat would
// receive. It reads no clipboard, touches no socket and writes no config.

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/termsetup"
	"github.com/DilanDoshi/wake/internal/ui"
)

// pasteCheckFarewell is what the emergency exit leaves behind. It says nothing of a
// fleet, since the check has none.
const pasteCheckFarewell = "The paste check was closed. Nothing was changed."

// buildReadsClipboardImages is whether this build pastes the clipboard's image on ⌃V.
// It does not: ⌃V is the composer's own text paste, and the report says so beside ⌃V
// rather than promise a paste. The one line that changes when a clipboard reader lands.
const buildReadsClipboardImages = false

// pasteTitleWidth is the column the step counter ends at.
const pasteTitleWidth = 46

// pasteCheckRunner runs the check on the real terminal. A variable only because the
// check takes the terminal over, so a test cannot run it in-process.
var pasteCheckRunner = runPasteCheckProgram

// runCheckPasteOnly is `--check-paste`: the check and nothing else.
func runCheckPasteOnly(e termsetup.Emulator, mux termsetup.Multiplexer, out io.Writer) error {
	if !onATerminalNow() {
		return errors.New("wake setup-terminal --check-paste needs a terminal: run it in the window whose paste you want to check")
	}
	probe, err := pasteCheckRunner(e, mux)
	if err != nil {
		return fmt.Errorf("paste check: %w", err)
	}
	return sayLines(out, termsetup.PasteReport(e, probe, buildReadsClipboardImages, outputWidth()))
}

type pasteCheckModel struct {
	emulator      termsetup.Emulator
	mux           termsetup.Multiplexer
	probe         termsetup.PasteProbe
	width, height int
}

func newPasteCheck(e termsetup.Emulator, mux termsetup.Multiplexer) pasteCheckModel {
	return pasteCheckModel{emulator: e, mux: mux}
}

func (m pasteCheckModel) Init() tea.Cmd { return nil }

func (m pasteCheckModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

// key folds one key. A bracketed paste is what the terminal pasted, never a key press:
// a paste of "q" must not end the check.
func (m pasteCheckModel) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.Paste {
		text := string(msg.Runes)
		m.probe = m.probe.Pasted(text, ui.PastesAnImagePath(text))
		return m, nil
	}
	switch msg.String() {
	case "ctrl+v":
		m.probe = m.probe.CtrlV()
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "enter":
		if m.probe.Done() {
			return m, tea.Quit
		}
		m.probe = m.probe.Next()
	}
	return m, nil
}

// View draws the screen, each row cut to the window with an ellipsis so a long hint
// never wraps into the next row.
func (m pasteCheckModel) View() string {
	rows := []string{m.titleLine(), m.noteLine(), "", "  " + m.instruction(), ""}
	rows = append(rows, m.stepLines()...)
	rows = append(rows, "", m.footerLine())
	for i, r := range rows {
		rows[i] = ansi.Truncate(r, m.width, "…")
	}
	return strings.Join(rows[:min(len(rows), m.height)], "\n")
}

func (m pasteCheckModel) titleLine() string {
	left := fmt.Sprintf("Wake paste check · %s", m.emulator)
	right := "done"
	if k, ok := m.probe.Asking(); ok {
		right = fmt.Sprintf("step %d of %d", int(k)+1, len(termsetup.PasteOrder))
	}
	gap := max(1, pasteTitleWidth-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

// noteLine is the row under the title: nothing, or what a multiplexer means.
func (m pasteCheckModel) noteLine() string {
	if m.mux == termsetup.NoMultiplexer {
		return ""
	}
	return fmt.Sprintf("inside %s: what arrives is what %s sends on", m.mux, m.mux)
}

func (m pasteCheckModel) instruction() string {
	k, ok := m.probe.Asking()
	switch {
	case !ok:
		return "done: ↵ or q for the report"
	case k == termsetup.PasteCtrlV:
		return "press ⌃V (the image stays copied)"
	default:
		return "copy an image (⌃⌘⇧4 copies a screenshot), then paste it: ⌘V"
	}
}

func (m pasteCheckModel) stepLines() []string {
	asking, _ := m.probe.Asking()
	var lines []string
	for _, k := range termsetup.PasteOrder {
		seen := m.probe.Seen(k)
		mark, detail := "○", ""
		switch {
		case !m.probe.Done() && k == asking:
			mark, detail = "▸", "waiting…"
			if seen != 0 {
				detail = "arrived: " + seen.String()
			}
		case k < asking || m.probe.Done():
			mark, detail = "✔", "arrived: "+seen.String()
			if seen == 0 {
				mark, detail = "✘", "nothing arrived"
			}
		}
		lines = append(lines, fmt.Sprintf("  %s %-18s %s", mark, k, detail))
	}
	return lines
}

func (m pasteCheckModel) footerLine() string {
	if m.probe.Done() {
		return "  ↵ or q: the report · ⌃C⌃C emergency exit"
	}
	return "  ↵ next · q finish · ⌃C⌃C emergency exit"
}

// runPasteCheckProgram takes the terminal the way main chat does - raw through the kill
// switch, the alt screen, bracketed paste - runs the check and returns what it saw.
func runPasteCheckProgram(e termsetup.Emulator, mux termsetup.Multiplexer) (termsetup.PasteProbe, error) {
	kill, err := armKillSwitch("", pasteCheckFarewell)
	if err != nil {
		return termsetup.PasteProbe{}, err
	}
	if kill == nil {
		return termsetup.PasteProbe{}, errors.New("there is no terminal to check")
	}
	defer kill.restore()
	kill.watchSignals()

	out := &guardedOutput{File: os.Stdout}
	// The title stack is pushed so handBack's pop (and the emergency exit's) is balanced.
	_, _ = out.WriteString(ui.TitleStackPush)
	p := tea.NewProgram(newPasteCheck(e, mux), tea.WithAltScreen(), tea.WithOutput(out), tea.WithInput(kill.Input()))
	final, err := p.Run()
	out.handBack()
	kill.restore()
	if err != nil {
		return termsetup.PasteProbe{}, err
	}
	m, ok := final.(pasteCheckModel)
	if !ok {
		return termsetup.PasteProbe{}, fmt.Errorf("the paste check ended as a %T", final)
	}
	return m.probe, nil
}
