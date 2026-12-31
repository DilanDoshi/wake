package termsetup

// The paste check's state: which paste it is asking for, and everything that arrived
// for it. Pure, like the click check's Probe (clicks_probe.go), so what a terminal
// sends is judged without one; the Bubble Tea program around it is
// cmd/wake/pastecheck.go. It reads no clipboard and sends nothing.

// PasteKind is a paste the check asks for.
type PasteKind int

const (
	// PasteCmdV is the terminal's own paste, with an image copied.
	PasteCmdV PasteKind = iota
	// PasteCtrlV is the ⌃V key.
	PasteCtrlV
)

// String is the name the check and its report give the paste.
func (k PasteKind) String() string {
	if k == PasteCtrlV {
		return "⌃V"
	}
	return "⌘V with an image"
}

// PasteOrder is the order the pastes are asked for.
var PasteOrder = []PasteKind{PasteCmdV, PasteCtrlV}

// PasteSeen is what arrived for one step, a flag for each kind. Everything that
// arrives before the person moves on is kept, so a terminal that sends a path
// paste and the ⌃V byte for one ⌘V shows both.
type PasteSeen uint8

const (
	// SawImagePath is a bracketed paste of image file paths, what Wake attaches.
	SawImagePath PasteSeen = 1 << iota
	// SawText is a bracketed paste of anything else.
	SawText
	// SawEmpty is a bracketed paste with nothing in it.
	SawEmpty
	// SawCtrlV is the ⌃V byte, read as a key.
	SawCtrlV
	// SawTyped is characters typed into the check: what an unbracketed paste is, from
	// a terminal that does not bracket one (GNU screen strips the mode).
	SawTyped
)

// Has is whether s holds f.
func (s PasteSeen) Has(f PasteSeen) bool { return s&f != 0 }

// pasteKinds is how many pastes the check asks for: a place for what arrived to each.
const pasteKinds = int(PasteCtrlV) + 1

// PasteProbe is the check's state; the zero value asks for ⌘V first.
type PasteProbe struct {
	seen [pasteKinds]PasteSeen
	cur  int
}

// Asking is the paste being asked for, or false once both have been.
func (p PasteProbe) Asking() (PasteKind, bool) {
	if p.cur >= len(PasteOrder) {
		return 0, false
	}
	return PasteOrder[p.cur], true
}

// Done is whether both pastes have been asked for.
func (p PasteProbe) Done() bool { _, more := p.Asking(); return !more }

// Answered is whether the person has been through k: something arrived for it, or they
// moved on from it. A step not reached sent nothing because it was never asked.
func (p PasteProbe) Answered(k PasteKind) bool { return int(k) < p.cur || p.seen[k] != 0 }

// Seen is what arrived for k.
func (p PasteProbe) Seen(k PasteKind) PasteSeen { return p.seen[k] }

// Pasted folds a bracketed paste. imagePath is Wake's own reading of it as a drop
// (ui.PastesAnImagePath); an empty paste is empty whatever it is read as.
func (p PasteProbe) Pasted(text string, imagePath bool) PasteProbe {
	switch {
	case text == "":
		return p.saw(SawEmpty)
	case imagePath:
		return p.saw(SawImagePath)
	}
	return p.saw(SawText)
}

// CtrlV folds the ⌃V byte arriving as a key.
func (p PasteProbe) CtrlV() PasteProbe { return p.saw(SawCtrlV) }

// Typed folds characters typed into the check.
func (p PasteProbe) Typed() PasteProbe { return p.saw(SawTyped) }

// Next moves on from the step being asked for, with whatever arrived for it,
// which may be nothing.
func (p PasteProbe) Next() PasteProbe {
	if !p.Done() {
		p.cur++
	}
	return p
}

func (p PasteProbe) saw(f PasteSeen) PasteProbe {
	if !p.Done() {
		p.seen[p.cur] |= f
	}
	return p
}
