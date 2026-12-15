package termsetup

import "fmt"

// What the click check says when it ends: one line per click, a tick when it
// arrived and, when it did not, what arrived instead, what the terminal's own
// docs say, the setting to change if there is one, and the keys that do the
// same thing. What arrived beats what the docs forecast, in both directions.

const (
	tick  = "✔"
	cross = "✘"
	dash  = "-"
)

// ClickReport is the check's report on e, one line per element.
func ClickReport(e Emulator, p Probe) []string {
	info := InfoFor(e)
	lines := []string{"click check - " + e.String()}
	for _, k := range ClickKinds {
		step := p.Step(k)
		if k == ClickMulti {
			step = Step{State: p.Step(ClickPlain).State}
		}
		lines = append(lines, reportLines(e, info.Click(k), k, step)...)
	}
	return lines
}

func reportLines(e Emulator, known Click, k ClickKind, step Step) []string {
	head := func(mark, text string) string { return fmt.Sprintf("  %s %-19s %s", mark, k, text) }
	switch {
	case step.State == StepArrived:
		return []string{head(tick, k.Enables())}
	case step.State == StepPending && step.Hint == "":
		return []string{head(dash, "not checked")}
	}
	why := step.Hint
	if why == "" {
		why = "did not arrive"
	}
	if k == ClickMulti {
		why = "needs plain clicks to arrive; Wake counts it from them"
	}
	lines := []string{head(cross, why)}
	detail := func(s string) { lines = append(lines, "      "+s) }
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
// does not arrive. It forecasts; the check is what proves.
func ClickSection(e Emulator) []string {
	info := InfoFor(e)
	lines := []string{fmt.Sprintf("clicks in %s - from its docs and source; `wake setup-terminal --check-clicks` shows what arrives:", e)}
	for _, k := range ClickKinds {
		c := info.Click(k)
		lines = append(lines, fmt.Sprintf("  %-19s %-16s %s", k, clickLabels[c.Status], c.Note))
		for _, s := range c.Steps {
			lines = append(lines, "      "+s)
		}
		if c.Status != ClickArrives {
			lines = append(lines, "      instead: "+k.Instead())
		}
	}
	return lines
}
