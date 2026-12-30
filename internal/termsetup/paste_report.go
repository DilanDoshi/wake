package termsetup

import (
	"fmt"
	"strings"
)

// What the paste check says when it ends: for each paste, what arrived and what Wake
// does with it. Wake's reading of a paste is the whole of it - the check reports what
// arrived, never what a terminal's docs forecast.

const (
	noClipboardReader = "Wake has no way to read an image off this machine's clipboard (on Linux it needs wl-clipboard or xclip and a display), so ⌃V pastes text only"
	pasteReads        = "Wake pastes the clipboard's image"
	pasteCheckNote    = "this check reads no clipboard and changes nothing: it only shows what arrived."
	pasteViaCtrlV     = "paste a copied image with ⌃V"
	pasteViaFile      = "save the image to a file and drag the file onto the window: Wake attaches a pasted file path"
)

// PasteNote is how `wake setup-terminal` ends: how to paste an image, and where to see what
// a terminal sends for it. Where Wake cannot read an image off the clipboard (readsClipboard
// is false) it says so, since Ctrl+V would only paste text there.
func PasteNote(readsClipboard bool) string {
	const lead = "pasting an image: \u2318V does it where your terminal turns the image into a file path (cmux does)"
	const tail = "`wake setup-terminal --check-paste` shows what yours sends."
	if readsClipboard {
		return lead + "; otherwise, paste an image with Ctrl+V. " + tail
	}
	return lead + "; Ctrl+V cannot read one off this machine's clipboard (on Linux it needs wl-clipboard or xclip and a display). " + tail
}

// PasteReport is the check's report on e, every line no wider than width (0 is no
// limit: see Wrap). readsClipboard is whether Wake can read an image off this machine's
// clipboard, which is what a ⌃V is worth.
func PasteReport(e Emulator, p PasteProbe, readsClipboard bool, width int) []string {
	lines := []string{"paste check - " + e.String()}
	for _, k := range PasteOrder {
		if !p.Answered(k) {
			lines = append(lines, Wrap(fmt.Sprintf("  %s %-18s ", dash, k), "not checked", width)...)
			continue
		}
		seen := p.Seen(k)
		ok, words := pasteVerdict(k, seen, readsClipboard)
		mark := cross
		if ok {
			mark = tick
		}
		lines = append(lines, Wrap(fmt.Sprintf("  %s %-18s ", mark, k.String()), words, width)...)
		if !ok && k == PasteCmdV {
			lines = append(lines, detailLines("instead: "+pasteInstead(p, readsClipboard), width)...)
		}
	}
	return append(lines, Wrap("", pasteCheckNote, width)...)
}

// pasteVerdict is whether a paste did its job and what to say of it.
func pasteVerdict(k PasteKind, seen PasteSeen, readsClipboard bool) (bool, string) {
	switch {
	case seen == 0 && k == PasteCmdV:
		return false, "nothing arrived: if you pasted, this terminal sends nothing for it, so Wake cannot see it"
	case seen == 0:
		return false, "nothing arrived: if you pressed ⌃V, the terminal, or something between it and Wake, kept it"
	}
	words := "arrived: " + seen.String()
	if k == PasteCtrlV && !seen.Has(SawCtrlV) {
		words += ", instead of a key"
	}
	return attaches(seen, readsClipboard), words + "; " + pasteMeaning(seen, readsClipboard)
}

// attaches is whether what arrived for a paste attaches an image on this machine: a path
// (the drop's), or the ⌃V key where a reader reads the clipboard. A tick means this, so
// the same words under ⌘V and under ⌃V get the same mark. The path is judged by its shape,
// as the drop first does; a file that cannot be read is told when it is dropped.
func attaches(seen PasteSeen, readsClipboard bool) bool {
	return seen.Has(SawImagePath) || seen.Has(SawCtrlV) && readsClipboard
}

// String names what arrived, in the order Wake would act on it; nothing is "".
func (seen PasteSeen) String() string {
	var parts []string
	for _, w := range []struct {
		flag  PasteSeen
		words string
	}{
		{SawImagePath, "a paste of the image's path"},
		{SawText, "a paste of text"},
		{SawEmpty, "an empty paste"},
		{SawTyped, "typed characters"},
		{SawCtrlV, "a ⌃V key"},
	} {
		if seen.Has(w.flag) {
			parts = append(parts, w.words)
		}
	}
	return strings.Join(parts, " and ")
}

// pasteMeaning is what Wake does with what arrived.
func pasteMeaning(seen PasteSeen, readsClipboard bool) string {
	var parts []string
	if seen.Has(SawImagePath) {
		parts = append(parts, "Wake reads that as an image to attach")
	}
	if seen.Has(SawText) {
		parts = append(parts, "that is text, not the image")
	}
	if seen.Has(SawEmpty) {
		parts = append(parts, "Wake does not act on an empty paste")
	}
	if seen.Has(SawTyped) {
		parts = append(parts, "Wake types them into the draft: this terminal did not bracket the paste")
	}
	if seen.Has(SawCtrlV) && readsClipboard {
		parts = append(parts, pasteReads)
		if seen.Has(SawImagePath) {
			parts = append(parts, "Wake attaches the image once when the two arrive together")
		}
	} else if seen.Has(SawCtrlV) {
		parts = append(parts, noClipboardReader)
	}
	return strings.Join(parts, "; ")
}

// pasteInstead is the way to attach an image where ⌘V does not: ⌃V if it attaches one
// here, a file otherwise.
func pasteInstead(p PasteProbe, readsClipboard bool) string {
	if attaches(p.Seen(PasteCtrlV), readsClipboard) {
		return pasteViaCtrlV
	}
	return pasteViaFile
}
