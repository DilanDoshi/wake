package termsetup

// The click check's state: which click it is asking for, and what arrived.
// Pure - a value in, a value out - so the check's one real decision, whether
// a click that arrived is the click that was asked for, is tested without a
// terminal. The Bubble Tea program around it is cmd/wake/clickcheck.go.

// Button is the mouse button of a press the terminal reported.
type Button int

const (
	ButtonLeft Button = iota
	ButtonRight
	ButtonOther
)

// Press is a button going down, with the modifiers the terminal said were held.
type Press struct {
	Button           Button
	Shift, Ctrl, Alt bool
}

// StepState is how one asked-for click went.
type StepState int

const (
	// StepPending is a click not yet seen, or asked for and not yet right.
	StepPending StepState = iota
	StepArrived
	// StepNotArrived is a click the person gave up on with `skip`.
	StepNotArrived
)

// Step is the outcome for one click. Hint says what arrived instead, so a
// terminal that kept a Shift reads differently from one that sent nothing.
type Step struct {
	State StepState
	Hint  string
}

// probeOrder is the order the clicks are asked for. A double or triple click
// is not asked: Wake counts it from plain clicks.
var probeOrder = []ClickKind{ClickPlain, ClickShift, ClickCtrl, ClickDrag}

// Probe is the check's state. The zero value is not ready; use NewProbe.
type Probe struct {
	steps [ClickMulti + 1]Step
	cur   int

	// held is the press still down, so a terminal that reports one press twice
	// (Terminal.app does, for a Ctrl-click) is one click, and a lost release
	// only costs the next press that differs.
	held   Press
	isHeld bool
	moved  bool
}

// NewProbe is a check that has asked for nothing yet.
func NewProbe() Probe { return Probe{} }

// Asking is the click being asked for, or false once all four have been.
func (p Probe) Asking() (ClickKind, bool) {
	if p.cur >= len(probeOrder) {
		return 0, false
	}
	return probeOrder[p.cur], true
}

// Done is whether every click has been asked for.
func (p Probe) Done() bool { _, more := p.Asking(); return !more }

// Step is how k went. A double or triple click has none of its own.
func (p Probe) Step(k ClickKind) Step { return p.steps[k] }

// Press folds a button going down.
func (p Probe) Press(e Press) Probe {
	if p.isHeld && p.held == e {
		return p // the same press again, with no release between
	}
	p.held, p.isHeld, p.moved = e, true, false
	k, ok := p.Asking()
	if !ok {
		return p
	}
	switch k {
	case ClickPlain:
		if e.Button == ButtonLeft && !e.Shift && !e.Ctrl {
			return p.arrived(k)
		}
	case ClickShift:
		return p.modified(k, e, e.Shift && !e.Ctrl, "Shift", "")
	case ClickCtrl:
		return p.modified(k, e, e.Ctrl && !e.Shift, "Ctrl", "; the terminal turned the Ctrl-click into one")
	case ClickDrag:
		// Wake has no modified drag: say what was held rather than let it pass in silence.
		if e.Button == ButtonLeft && (e.Shift || e.Ctrl) {
			return p.hinted(k, "pressed with "+heldKeys(e)+" held: drag with no key held")
		}
	}
	return p // a drag is judged at its release
}

// heldKeys names the Shift and Ctrl held with a press.
func heldKeys(e Press) string {
	switch {
	case e.Shift && e.Ctrl:
		return "Ctrl+Shift"
	case e.Ctrl:
		return "Ctrl"
	default:
		return "Shift"
	}
}

// modified judges a Shift or Ctrl press: the right one completes the step,
// and a plain left or a right press is remembered as what arrived instead.
func (p Probe) modified(k ClickKind, e Press, held bool, key, rightNote string) Probe {
	switch {
	case e.Button == ButtonLeft && held:
		return p.arrived(k)
	case e.Button == ButtonLeft && !e.Shift && !e.Ctrl:
		return p.hinted(k, "arrived as a plain click: the terminal kept the "+key)
	case e.Button == ButtonRight:
		return p.hinted(k, "arrived as a right-click"+rightNote)
	}
	return p
}

// Motion folds the pointer moving with the left button down.
func (p Probe) Motion() Probe {
	if p.isHeld {
		p.moved = true
	}
	return p
}

// Release folds a button coming up, which is also where a drag is judged.
func (p Probe) Release() Probe {
	moved := p.moved
	p.isHeld, p.moved = false, false
	if k, ok := p.Asking(); ok && k == ClickDrag && p.held.Button == ButtonLeft && !p.held.Shift && !p.held.Ctrl {
		if moved {
			return p.arrived(k)
		}
		return p.hinted(k, "pressed and released with no movement reported in between")
	}
	return p
}

// Skip gives up on the click being asked for and moves to the next.
func (p Probe) Skip() Probe {
	k, ok := p.Asking()
	if !ok {
		return p
	}
	p.steps[k].State = StepNotArrived
	p.cur++
	return p
}

func (p Probe) arrived(k ClickKind) Probe {
	p.steps[k] = Step{State: StepArrived}
	p.cur++
	return p
}

func (p Probe) hinted(k ClickKind, hint string) Probe {
	p.steps[k].Hint = hint
	return p
}
