package termsetup

// The clicks Wake reads, and what a terminal does with each. Keys are what the
// rest of this package sets up; a click is different in that a terminal can
// keep one for itself (its own selection, a context menu) and Wake can only
// ask, so what this file holds is knowledge and a check, never a write.

// ClickKind is one way of using the mouse that Wake reads.
type ClickKind int

const (
	ClickPlain ClickKind = iota
	ClickDrag
	ClickShift
	ClickCtrl
	// ClickMulti is a double- or triple-click. Wake counts it from the timing
	// of plain clicks (internal/ui/multiclick.go), so a terminal has no entry
	// of its own for it: Info.Click derives it from ClickPlain.
	ClickMulti
)

// ClickKinds is every kind, in the order the report and the section print them
// (the order they are asked for is ProbeOrder).
var ClickKinds = []ClickKind{ClickPlain, ClickDrag, ClickShift, ClickCtrl, ClickMulti}

// String is the name a person reads.
func (k ClickKind) String() string {
	switch k {
	case ClickPlain:
		return "click"
	case ClickDrag:
		return "drag"
	case ClickShift:
		return "Shift-click"
	case ClickCtrl:
		return "Ctrl-click"
	default:
		return "double/triple-click"
	}
}

// Enables is what Wake does with the click, so a report can say what a click
// that arrives is for.
func (k ClickKind) Enables() string {
	switch k {
	case ClickPlain:
		return "open or focus an agent or a pane, pick a channel, open a folded block"
	case ClickDrag:
		return "drag an agent or a team header into the grid; drag across text to select and copy it"
	case ClickShift:
		return "an agent's row opens below the focused pane; a team's header opens its chat in a new column"
	case ClickCtrl:
		return "a team's header opens its chat in a new column (on an agent's row it is a plain click)"
	default:
		return "double-click selects a word, triple-click a row"
	}
}

// Instead is what to do when the click cannot be had: the keys that do the
// same thing, so no click is ever the only way to something.
func (k ClickKind) Instead() string {
	switch k {
	case ClickPlain:
		return "move the roster cursor with ⇧↑↓ and press ↵"
	case ClickDrag:
		return "put the cursor on the row or header with ⇧↑↓, then ⌃Y (a new column) or ⌃B (below)"
	case ClickShift:
		return "put the cursor on the row or header with ⇧↑↓, then ⌃B (below the focused pane) or ⌃Y (a new column)"
	case ClickCtrl:
		return "put the cursor on the header with ⇧↑↓, then ⌃Y"
	default:
		return "select with your terminal's own selection (often ⌥ or ⇧ held while dragging)"
	}
}

// ClickStatus is what is known about one click in one terminal.
type ClickStatus int

const (
	// ClickUntested is the zero value on purpose: a click nobody has classified
	// reads as unknown, never as arriving.
	ClickUntested ClickStatus = iota
	// ClickArrives means the terminal's docs or source say it reaches Wake with
	// nothing to change.
	ClickArrives
	// ClickNeedsSetting means it reaches Wake once the user changes a setting.
	ClickNeedsSetting
	// ClickCannot means the terminal keeps it and has no setting to give it up.
	ClickCannot
)

// Click is one terminal's answer for one kind of click.
type Click struct {
	Status ClickStatus
	// Note is one line: why, or the caveat.
	Note string
	// Steps is what to change, for ClickNeedsSetting only. Printed, never
	// written: the three configs Wake writes need no click line (and Kitty's
	// would cost more than it gives), and the other three are formats Apply
	// refuses to edit.
	Steps []string
}

// Click is the terminal's answer for k. A double or triple click follows the
// plain click, since Wake counts it from plain ones.
func (i Info) Click(k ClickKind) Click {
	if k != ClickMulti {
		return i.Clicks[k]
	}
	plain := i.Clicks[ClickPlain]
	note := "Wake counts it from plain clicks"
	if plain.Status != ClickArrives {
		note = "needs plain clicks to arrive; Wake counts it from them"
	}
	return Click{Status: plain.Status, Note: note}
}
