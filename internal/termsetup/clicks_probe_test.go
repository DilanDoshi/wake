package termsetup

import (
	"strings"
	"testing"
)

var (
	plain     = Press{Button: ButtonLeft}
	shiftP    = Press{Button: ButtonLeft, Shift: true}
	ctrlP     = Press{Button: ButtonLeft, Ctrl: true}
	rightP    = Press{Button: ButtonRight}
	asking    = func(p Probe) ClickKind { k, _ := p.Asking(); return k }
	drag      = func(p Probe) Probe { return p.Press(plain).Motion().Release() }
	arrivedAt = func(p Probe, k ClickKind) bool { return p.Step(k).State == StepArrived }
)

func TestTheProbeAsksPlainThenShiftThenCtrlThenDrag(t *testing.T) {
	p := Probe{}
	var order []ClickKind
	for !p.Done() {
		k, _ := p.Asking()
		order = append(order, k)
		p = p.Skip()
	}
	want := []ClickKind{ClickPlain, ClickShift, ClickCtrl, ClickDrag}
	if len(order) != len(want) {
		t.Fatalf("asked %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("asked %v, want %v", order, want)
		}
	}
}

func TestEachClickCompletesItsOwnStepOnly(t *testing.T) {
	p := Probe{}.Press(plain).Release()
	if !arrivedAt(p, ClickPlain) || asking(p) != ClickShift {
		t.Fatalf("a plain click did not move the probe to Shift: %+v", p)
	}
	p = p.Press(shiftP).Release()
	if !arrivedAt(p, ClickShift) || asking(p) != ClickCtrl {
		t.Fatalf("a Shift-click did not move the probe to Ctrl")
	}
	p = p.Press(ctrlP).Release()
	if !arrivedAt(p, ClickCtrl) || asking(p) != ClickDrag {
		t.Fatalf("a Ctrl-click did not move the probe to the drag")
	}
	p = drag(p)
	if !arrivedAt(p, ClickDrag) || !p.Done() {
		t.Fatalf("a drag did not finish the probe: %+v", p)
	}
}

// What a terminal that kept the Shift sends is a plain click, and the probe
// says so - the one piece of evidence that tells "kept" from "never reached".
func TestAShiftClickThatArrivesPlainIsReportedAsPlainAndKeepsWaiting(t *testing.T) {
	p := Probe{}.Press(plain).Release().Press(plain).Release()
	if got := p.Step(ClickShift); got.State != StepPending || !strings.Contains(got.Hint, "plain click") {
		t.Fatalf("Shift step = %+v, want pending with a plain-click hint", got)
	}
	if asking(p) != ClickShift {
		t.Fatalf("the probe moved on from Shift")
	}
	p = p.Press(shiftP).Release()
	if got := p.Step(ClickShift); got.State != StepArrived || got.Hint != "" {
		t.Errorf("a later real Shift-click left %+v, want arrived with no hint", got)
	}
}

// A plain click at the Shift step is what a terminal that kept the Shift sends, and
// also what a person who never held it sends. The hint says what arrived and what it
// would mean, not which of the two happened.
func TestTheHintForAPlainClickDoesNotClaimWhyItWasPlain(t *testing.T) {
	for name, p := range map[string]Probe{
		"Shift": Probe{}.Press(plain).Release().Press(plain).Release(),
		"Ctrl":  Probe{}.Press(plain).Release().Press(shiftP).Release().Press(plain).Release(),
	} {
		k, _ := p.Asking()
		hint := p.Step(k).Hint
		if !strings.Contains(hint, "if "+name+" was held") || strings.Contains(hint, "the terminal kept the "+name) {
			t.Errorf("the %s step's hint %q states a cause or does not say it is conditional", name, hint)
		}
	}
}

func TestACtrlClickThatArrivesAsARightClickIsReportedAsOne(t *testing.T) {
	p := Probe{}.Press(plain).Release().Press(shiftP).Release().Press(rightP)
	if got := p.Step(ClickCtrl); got.State != StepPending || !strings.Contains(got.Hint, "right-click") {
		t.Fatalf("Ctrl step = %+v, want pending with a right-click hint", got)
	}
}

// Terminal.app sends a Ctrl-click's press twice and then one release
// (observed 2026-12-15). That is one click, and it must not leak into the
// step after it.
func TestACtrlClickWhosePressArrivesTwiceCountsOnce(t *testing.T) {
	p := Probe{}.Press(plain).Release().Press(shiftP).Release()
	p = p.Press(ctrlP).Press(ctrlP).Release()
	if !arrivedAt(p, ClickCtrl) {
		t.Fatalf("a doubled Ctrl press was not a Ctrl-click: %+v", p)
	}
	if got := p.Step(ClickDrag); got.State != StepPending || got.Hint != "" {
		t.Errorf("the second press leaked into the drag step: %+v", got)
	}
	if asking(p) != ClickDrag {
		t.Errorf("asking %v after the doubled Ctrl-click, want the drag", asking(p))
	}
	p = drag(p)
	if !arrivedAt(p, ClickDrag) {
		t.Errorf("the drag after it did not arrive: %+v", p)
	}
}

// A terminal that loses a release must not freeze the check: a press that
// differs from the one still held is a new press.
func TestALostReleaseDoesNotFreezeTheProbe(t *testing.T) {
	p := Probe{}.Press(plain).Press(shiftP)
	if !arrivedAt(p, ClickShift) {
		t.Fatalf("a Shift press after a plain press with no release was ignored: %+v", p)
	}
}

func TestADragNeedsMovementBetweenPressAndRelease(t *testing.T) {
	p := Probe{}.Press(plain).Release().Press(shiftP).Release().Press(ctrlP).Release()
	p = p.Press(plain).Release()
	got := p.Step(ClickDrag)
	if got.State != StepPending || !strings.Contains(got.Hint, "no movement") {
		t.Fatalf("a press and release with no motion: %+v, want pending with a no-movement hint", got)
	}
	p = drag(p)
	if got := p.Step(ClickDrag); got.State != StepArrived || got.Hint != "" {
		t.Errorf("a real drag after it left %+v", got)
	}
}

// A release judges a drag only for a press that is still down: after a press
// the check ignored (one outside the box never reaches the probe), the release of
// the pointer dragged in from outside is not "a press and release with no movement".
func TestAReleaseWithNoPressDownIsNotADrag(t *testing.T) {
	p := Probe{}.Press(plain).Release().Skip().Skip() // Shift and Ctrl skipped: the drag is next
	if k, _ := p.Asking(); k != ClickDrag {
		t.Fatalf("setup: asking %v, want the drag", k)
	}
	p = p.Motion().Release()
	if got := p.Step(ClickDrag); got.State != StepPending || got.Hint != "" {
		t.Errorf("a release with no press down judged the drag: %+v", got)
	}
}

// Only the left button drags: a right or middle press with movement is not the drag asked for.
func TestOnlyTheLeftButtonDrags(t *testing.T) {
	atDrag := Probe{}.Press(plain).Release().Press(shiftP).Release().Press(ctrlP).Release()
	for _, b := range []Button{ButtonRight, ButtonOther} {
		p := atDrag.Press(Press{Button: b}).Motion().Release()
		if got := p.Step(ClickDrag); got.State != StepPending {
			t.Errorf("a button %v drag ticked the drag: %+v", b, got)
		}
	}
}

func TestSkippingRecordsWhatArrivedInstead(t *testing.T) {
	p := Probe{}.Press(plain).Release().Press(plain).Release() // Shift came as plain
	p = p.Skip()
	got := p.Step(ClickShift)
	if got.State != StepNotArrived || !strings.Contains(got.Hint, "plain click") {
		t.Errorf("a skipped Shift step = %+v, want not-arrived keeping its hint", got)
	}
	if asking(p) != ClickCtrl {
		t.Errorf("a skip did not advance the probe")
	}
}

func TestAProbeThatIsDoneIgnoresEverything(t *testing.T) {
	p := Probe{}
	for range 4 {
		p = p.Skip()
	}
	if !p.Done() {
		t.Fatal("four skips did not finish the probe")
	}
	if q := p.Press(plain).Skip(); q.Step(ClickPlain).State != StepNotArrived {
		t.Errorf("an input after the end changed a step: %+v", q.Step(ClickPlain))
	}
}

func TestTheProbeIsAValue(t *testing.T) {
	p := Probe{}
	_ = p.Press(plain).Release()
	if asking(p) != ClickPlain || p.Step(ClickPlain).State != StepPending {
		t.Errorf("Press changed the probe it was called on: %+v", p)
	}
}

// --- the report ---------------------------------------------------------

func finished(p Probe) Probe {
	for !p.Done() {
		p = p.Skip()
	}
	return p
}

func TestTheReportHasATickForEveryClickThatArrived(t *testing.T) {
	p := Probe{}.Press(plain).Release().Press(shiftP).Release().Press(ctrlP).Release()
	p = drag(p)
	out := strings.Join(ClickReport(Ghostty, p, 0), "\n")
	for _, k := range ClickKinds {
		line := lineFor(t, out, k)
		if !strings.HasPrefix(strings.TrimSpace(line), "✔") {
			t.Errorf("%v is not ticked:\n%s", k, out)
		}
		if !strings.Contains(line, k.Enables()) {
			t.Errorf("%v's line does not say what the click is for:\n%s", k, line)
		}
	}
	if strings.Contains(out, "✘") || strings.Contains(out, "instead") {
		t.Errorf("a clean run reported a problem:\n%s", out)
	}
	if !strings.HasPrefix(out, "click check - Ghostty") {
		t.Errorf("the report does not open with the terminal's name:\n%s", out)
	}
}

func TestAClickThatDidNotArriveSaysWhyAndWhatToPressInstead(t *testing.T) {
	// Alacritty: Shift came as a plain click, then was skipped.
	p := Probe{}.Press(plain).Release().Press(plain).Release().Skip() // then quit: Ctrl and drag never asked
	out := strings.Join(ClickReport(Alacritty, p, 0), "\n")
	for _, want := range []string{
		"✘ Shift-click",
		"plain click",                   // what arrived
		"has no setting to change that", // what Alacritty's knowledge says
		ClickShift.Instead(),            // the keys
		"- Ctrl-click",                  // never tried: not claimed either way
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report lacks %q:\n%s", want, out)
		}
	}
}

func TestAClickThatNeedsASettingPrintsTheSteps(t *testing.T) {
	p := Probe{}.Press(plain).Release().Skip()
	out := strings.Join(ClickReport(WezTerm, finished(p), 0), "\n")
	if !strings.Contains(out, "bypass_mouse_reporting_modifiers") {
		t.Errorf("WezTerm's Shift-click report carries no steps:\n%s", out)
	}
}

// The terminal's docs are a forecast; what arrived is the fact.
func TestWhatArrivedBeatsWhatTheDocsSay(t *testing.T) {
	p := Probe{}.Press(plain).Release().Press(shiftP).Release()
	out := strings.Join(ClickReport(Alacritty, finished(p), 0), "\n")
	if !strings.HasPrefix(strings.TrimSpace(lineFor(t, out, ClickShift)), "✔") {
		t.Errorf("a Shift-click that arrived in Alacritty was reported as lost:\n%s", out)
	}
}

func TestADocsSaysArrivesButItDidNotPointsAtTheSettings(t *testing.T) {
	p := finished(Probe{})
	out := strings.Join(ClickReport(Ghostty, p, 0), "\n")
	if !strings.Contains(out, "should arrive") {
		t.Errorf("a click Ghostty documents as arriving, which did not, is not flagged:\n%s", out)
	}
}

func TestDoubleAndTripleFollowThePlainClickInTheReport(t *testing.T) {
	p := Probe{}.Press(plain).Release()
	out := strings.Join(ClickReport(Ghostty, finished(p), 0), "\n")
	if !strings.HasPrefix(strings.TrimSpace(lineFor(t, out, ClickMulti)), "✔") {
		t.Errorf("double/triple not ticked after a plain click arrived:\n%s", out)
	}
	out = strings.Join(ClickReport(Ghostty, Probe{}, 0), "\n")
	if !strings.HasPrefix(strings.TrimSpace(lineFor(t, out, ClickMulti)), "-") {
		t.Errorf("double/triple claimed with no plain click tried:\n%s", out)
	}
}

// lineFor is the report line that starts with k's name.
func lineFor(t *testing.T, report string, k ClickKind) string {
	t.Helper()
	for _, line := range strings.Split(report, "\n") {
		mark, rest, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && (mark == "✔" || mark == "✘" || mark == "-") && strings.HasPrefix(strings.TrimSpace(rest), k.String()) {
			return line
		}
	}
	t.Fatalf("no line for %v in:\n%s", k, report)
	return ""
}

// --- the section setup-terminal prints ----------------------------------

func TestTheClickSectionLabelsEachClickByWhatIsKnown(t *testing.T) {
	for _, tc := range []struct {
		e    Emulator
		k    ClickKind
		want string
	}{
		{Ghostty, ClickShift, "arrives"},
		{Alacritty, ClickShift, "cannot"},
		{WezTerm, ClickShift, "needs a setting"},
		{AppleTerminal, ClickDrag, "arrives"},
		{ITerm2, ClickShift, "untested"},
	} {
		line := lineWithLabel(t, ClickSection(tc.e, 0), tc.k)
		if !strings.Contains(line, tc.want) {
			t.Errorf("%v %v: %q does not say %q", tc.e, tc.k, line, tc.want)
		}
	}
}

func TestTheClickSectionOffersTheKeysOnlyForWhatDoesNotArrive(t *testing.T) {
	if s := strings.Join(ClickSection(Ghostty, 0), "\n"); strings.Contains(s, "instead") {
		t.Errorf("Ghostty's clicks all arrive, but the section says instead:\n%s", s)
	}
	s := strings.Join(ClickSection(Alacritty, 0), "\n")
	if !strings.Contains(s, "instead: "+ClickShift.Instead()) {
		t.Errorf("Alacritty's Shift-click has no keys named:\n%s", s)
	}
}

func TestTheClickSectionPrintsTheStepsForASettingToChange(t *testing.T) {
	s := strings.Join(ClickSection(Kitty, 0), "\n")
	for _, want := range []string{"mouse_map shift+left press grabbed", "every program"} {
		if !strings.Contains(s, want) {
			t.Errorf("Kitty's section lacks %q:\n%s", want, s)
		}
	}
}

func TestTheClickSectionPointsAtTheCheck(t *testing.T) {
	for _, e := range every {
		if s := strings.Join(ClickSection(e, 0), "\n"); !strings.Contains(s, "wake setup-terminal --check-clicks") {
			t.Errorf("%v's section does not point at the check:\n%s", e, s)
		}
	}
}

func lineWithLabel(t *testing.T, section []string, k ClickKind) string {
	t.Helper()
	for _, line := range section {
		if strings.HasPrefix(strings.TrimSpace(line), k.String()+" ") {
			return line
		}
	}
	t.Fatalf("no line for %v in %q", k, section)
	return ""
}

// The repeated press is one click wherever it lands, not only after a Ctrl-click:
// counted again, a doubled plain press would tell the Shift step "your terminal
// kept the Shift" about a click nobody made, and a repeat during a drag would
// forget the movement already seen.
func TestARepeatedPressIsNeverATrueSecondOne(t *testing.T) {
	p := Probe{}.Press(plain).Press(plain).Release()
	if got := p.Step(ClickShift); got.Hint != "" || got.State != StepPending {
		t.Errorf("a doubled plain press reached the Shift step: %+v", got)
	}

	p = Probe{}.Press(plain).Release().Press(shiftP).Release().Press(ctrlP).Release()
	p = p.Press(plain).Motion().Press(plain).Release()
	if got := p.Step(ClickDrag); got.State != StepArrived {
		t.Errorf("a repeated press during a drag lost its movement: %+v", got)
	}
}

// cmux (the owner's probe, 2026-12-15): a drag with Ctrl held does not arrive as
// a drag, while a plain drag does. Wake uses no modified drag, so the check asks
// for a plain one, and a modified drag must neither tick it nor pass in silence.
func TestAModifiedDragIsNotAPlainDragAndSaysWhatWasHeld(t *testing.T) {
	atDrag := Probe{}.Press(plain).Release().Press(shiftP).Release().Press(ctrlP).Release()
	for _, tc := range []struct {
		name  string
		press Press
		want  string
	}{
		{"Ctrl", ctrlP, "Ctrl held"},
		{"Shift", shiftP, "Shift held"},
		{"both", Press{Button: ButtonLeft, Shift: true, Ctrl: true}, "Ctrl+Shift held"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := atDrag.Press(tc.press).Motion().Release()
			got := p.Step(ClickDrag)
			if got.State != StepPending || !strings.Contains(got.Hint, tc.want) || !strings.Contains(got.Hint, "no key held") {
				t.Fatalf("a drag with %s held left %+v, want it pending with a hint naming what was held", tc.name, got)
			}
			if k, _ := p.Asking(); k != ClickDrag {
				t.Errorf("the probe moved on from the drag after a modified one")
			}
			if got := drag(p).Step(ClickDrag); got.State != StepArrived || got.Hint != "" {
				t.Errorf("a plain drag after it left %+v, want arrived with no hint", got)
			}
		})
	}
}

func TestCmuxsGhosttyRowRecordsThatACtrlHeldDragDoesNotArrive(t *testing.T) {
	if note := InfoFor(Ghostty).Clicks[ClickDrag].Note; !strings.Contains(note, "Ctrl held") {
		t.Errorf("Ghostty's drag note does not record the Ctrl-held drag: %q", note)
	}
}
