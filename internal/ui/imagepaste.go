package ui

// ⌃V pastes the system clipboard's image, for a terminal that does not turn a copied image into a path
// (one that does - cmux - is the drop path's). The read is a bounded command, started only by the key
// (clipboardimage.go). No image is the composer's own text paste; an image found and refused pastes nothing.

import (
	"context"
	"errors"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// pasteTwinWindow is how long after an image attached from one source - the clipboard or a pasted path - the
// same image from the other is taken for its twin: a terminal that sends both writes them together.
const pasteTwinWindow = time.Second

// imageAttached is the image attached last, and from where. Judged when an image attaches, never when the key
// or the paste arrives, so a path that could not be read is nobody's twin and the order they land in is free.
type imageAttached struct {
	at   time.Time
	clip bool // the clipboard's (⌃V), not a path's
}

// twinOf is whether the other source attached an image a moment ago.
func (t imageAttached) twinOf(clip bool) bool {
	return t.clip != clip && time.Since(t.at) < pasteTwinWindow
}

// clipboardImageMsg is one finished clipboard read, for the pane ⌃V was pressed in: the keys may have moved on.
type clipboardImageMsg struct {
	conv  string
	block core.ImageBlock
	err   error
}

// forImagePaste is the App with what a pasted image takes over given up: an arm, every menu (a menu drawn
// over the composer would hide the chip, and closeMenus is the one list of them), the board and the sidebar's
// bar. The drop path is read above every modal key and needs all of it; ⌃V reaches it past the menus that own
// the keys, which never let it through.
func (a App) forImagePaste() App {
	return a.disarmed().closeMenus().closeBoard().letGoOfBar()
}

// pasteClipboardImage is ⌃V: one read at a time, so a held key is not a process per repeat.
func (a App) pasteClipboardImage() (tea.Model, tea.Cmd, bool) {
	if a.clipReading {
		return a, nil, true
	}
	read := a.clipImage
	if read == nil {
		read = systemClipboardImage
	}
	a = a.forImagePaste()
	a.clipReading = true
	return a, readClipboardCmd(a.focus, read), true
}

// readClipboardCmd asks the clipboard for its image off the draw goroutine.
func readClipboardCmd(conv string, read clipboardImageReader) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), clipboardReadTimeout)
		defer cancel()
		block, err := read(ctx)
		return clipboardImageMsg{conv: conv, block: block, err: err}
	}
}

// clipboardImagePasted folds a finished read: an image becomes a chip through the drop path's own fold (its
// budget, its notice, its twin rule), no image is the composer's text paste, a reader that could not run says
// so and still pastes text, and an image found and refused is a notice and nothing more.
func (a App) clipboardImagePasted(m clipboardImageMsg) (tea.Model, tea.Cmd) {
	a.clipReading = false
	var unavailable clipboardUnavailable
	switch {
	case m.err == nil:
		return a.imageDropped(imageDropMsg{conv: m.conv, results: []droppedImage{{block: m.block}}})
	case errors.Is(m.err, errNoClipboardImage):
		return a, a.textPasteIn(m.conv)
	case errors.As(m.err, &unavailable):
		notice.Report("image paste: %v", m.err)
		return a, a.textPasteIn(m.conv)
	}
	return a.imageDropped(imageDropMsg{conv: m.conv, results: []droppedImage{{err: m.err}}})
}

// textPasteIn is the composer's own paste, which lands in whatever pane holds the keys, so it runs only while
// that is still the pane ⌃V was pressed in.
func (a App) textPasteIn(conv string) tea.Cmd {
	if a.focus != conv {
		return nil
	}
	return textarea.Paste
}
