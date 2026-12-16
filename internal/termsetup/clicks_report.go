package termsetup

import (
	"fmt"
	"strings"
)

// What the click check says when it ends: one line per click, a tick when it
// arrived and, when it did not, what arrived instead, what the terminal's own
// docs say, the setting to change if there is one, and the keys that do the
// same thing. What arrived beats what the docs forecast, in both directions.

const (
	tick  = "✔"
	cross = "✘"
	dash  = "-"
)

// noteRoom is the least a note's column may have. A window with less sets each
// note under its label instead, where a command in backticks still fits.
const noteRoom = 40

// detailIndent sets a click's own lines (its note, its steps, the keys) under it.
const detailIndent = "      "

// detailLines is s under a click: prose wrapped to width, a snippet left whole.
func detailLines(s string, width int) []string { return fit(detailIndent, s, width) }

// ClickReport is the check's report on e, one element per click, every line no
// wider than width (0 is no limit: see Wrap).
func ClickReport(e Emulator, p Probe, width int) []string {
	info := InfoFor(e)
	lines := []string{"click check - " + e.String()}
	for _, k := range ClickKinds {
		step := p.Step(k)
		if k == ClickMulti {
			step = Step{State: p.Step(ClickPlain).State}
		}
		lines = append(lines, reportLines(e, info.Click(k), k, step, width)...)
	}
	return lines
}

func reportLines(e Emulator, known Click, k ClickKind, step Step, width int) []string {
	head := func(mark, text string) []string {
		return Wrap(fmt.Sprintf("  %s %-19s ", mark, k), text, width)
	}
	switch {
	case step.State == StepArrived:
		return head(tick, k.Enables())
	case step.State == StepPending && step.Hint == "":
		return head(dash, "not checked")
	}
	why := step.Hint
	if why == "" {
		why = "did not arrive"
	}
	if k == ClickMulti {
		why = "needs plain clicks to arrive; Wake counts it from them"
	}
	lines := head(cross, why)
	detail := func(s string) { lines = append(lines, detailLines(s, width)...) }
	if k != ClickMulti {
		detail(known.Note)
		if known.Status == ClickArrives {
			detail(fmt.Sprintf("%s's docs say this should arrive: check its mouse settings first", e))
		}
		for _, s := range known.Steps {
			detail(s)
		}
	}
	detail("instead: " + k.Instead())
	return lines
}

// clickLabels are the words for each status, wider than a glyph so a line
// reads on its own.
var clickLabels = map[ClickStatus]string{
	ClickArrives:      "arrives",
	ClickNeedsSetting: "needs a setting",
	ClickCannot:       "cannot",
	ClickUntested:     "untested",
}

// ClickSection is what `wake setup-terminal` prints about e's clicks after the
// keys: each click's status from the terminal's docs and source, the steps for
// one that needs a setting, and the keys that do the same for one that
// does not arrive. It forecasts; the check is what proves. Every line is no
// wider than width (0 is no limit: see Wrap), and a note hangs under its column.
func ClickSection(e Emulator, width int) []string {
	info := InfoFor(e)
	lines := Wrap("", fmt.Sprintf("clicks in %s - from its docs and source; `wake setup-terminal --check-clicks` shows what arrives:", e), width)
	for _, k := range ClickKinds {
		c := info.Click(k)
		head := fmt.Sprintf("  %-19s %-16s ", k, clickLabels[c.Status])
		if width > 0 && width-len(head) < noteRoom {
			lines = append(append(lines, strings.TrimRight(head, " ")), detailLines(c.Note, width)...)
		} else {
			lines = append(lines, Wrap(head, c.Note, width)...)
		}
		for _, s := range c.Steps {
			lines = append(lines, detailLines(s, width)...)
		}
		if c.Status != ClickArrives {
			lines = append(lines, detailLines("instead: "+k.Instead(), width)...)
		}
	}
	return lines
}
