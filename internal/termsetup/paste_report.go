package termsetup

import (
	"fmt"
	"strings"
)

// What the paste check says when it ends: for each paste, what arrived and what Wake
// does with it. Wake's reading of a paste is the whole of it - the check reports what
// arrived, never what a terminal's docs forecast.

const (
	noClipboardReader = "this build has no clipboard reader, so ⌃V pastes text only"
	pasteReads        = "Wake pastes the clipboard's image"
	pasteCheckNote    = "this check reads no clipboard and changes nothing: it only shows what arrived."
	pasteViaCtrlV     = "paste a copied image with ⌃V"
	pasteViaFile      = "save the image to a file and drag the file onto the window: Wake attaches a pasted file path"
)

// PasteReport is the check's report on e, every line no wider than width (0 is no
// limit: see Wrap). readsClipboard is whether this build of Wake can read an image off
// the clipboard, which is what a ⌃V is worth.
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
		return false, "nothing arrived: this terminal sends nothing for it, so Wake cannot see it"
	case seen == 0:
		return false, "nothing arrived: the terminal, or something between it and Wake, kept ⌃V"
	case k == PasteCtrlV && !seen.Has(SawCtrlV):
		return false, "arrived: " + seen.String() + ", instead of a key"
	}
	// A tick means the paste attaches an image in this build, so ⌃V arriving is not one
	// where nothing reads the clipboard; the words say what did arrive.
	ok := seen.Has(SawImagePath) || seen.Has(SawCtrlV) && readsClipboard
	return ok, "arrived: " + seen.String() + "; " + pasteMeaning(seen, readsClipboard)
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
		parts = append(parts, "Wake attaches it")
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
	} else if seen.Has(SawCtrlV) {
		parts = append(parts, noClipboardReader)
	}
	return strings.Join(parts, "; ")
}

// pasteInstead is the way to attach an image where ⌘V does not: ⌃V if it arrived and
// this build reads the clipboard, a file otherwise.
func pasteInstead(p PasteProbe, readsClipboard bool) string {
	if readsClipboard && p.Seen(PasteCtrlV).Has(SawCtrlV) {
		return pasteViaCtrlV
	}
	return pasteViaFile
}
