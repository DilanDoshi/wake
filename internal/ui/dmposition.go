package ui

// A reader's place in a conversation, named by an event.
//
// A line number is renumbered by every re-wrap and by every page of history laid
// above it, so a place held as one points somewhere else while still looking
// valid (lastread.go's header makes the argument). The place a window needs to
// keep across a close, or across an older page landing, is the event the reader
// was reading and how many rows into it they were: transcript.starts is the
// line-to-event map that names it, written wherever a block is laid down.

// eventAt is the event whose block a line is in and the line that block's first
// row is on. A line above every event-bearing block - the banner's, the fixed
// row, or the separator a block opens with once the retention has let the ones
// above it go - is the first block's own.
func (t transcript) eventAt(line int) (event, start int, ok bool) {
	start, first, firstEvent := -1, -1, 0
	for l, from := range t.starts {
		if l <= line && l > start {
			start, event = l, from-1
		}
		if first < 0 || l < first {
			first, firstEvent = l, from-1
		}
	}
	if start < 0 {
		return firstEvent, first, first >= 0
	}
	return event, start, true
}

// lineOf is the first line of the block that begins with an event - or, for one
// that drew nothing, with the next that did.
func (t transcript) lineOf(event int) (int, bool) {
	line, least := 0, -1
	for l, from := range t.starts {
		if from-1 >= event && (least < 0 || from < least) {
			line, least = l, from
		}
	}
	return line, least >= 0
}

// readerAt is the event under the top row of what the pane draws and how many
// rows into its block that row is. False for a subagent's view, which is not the
// conversation, and for a conversation with nothing laid out.
func (d DM) readerAt() (event, into int, ok bool) {
	if d.viewing != "" {
		return 0, 0, false
	}
	d = d.drawnLayout()
	top := min(max(d.tr.scroll, d.tr.lines.first()), d.tr.bottom())
	event, start, ok := d.tr.eventAt(top)
	return event, max(top-start, 0), ok
}

// scrolledToEvent puts an event's block on the top row, into rows down it.
func (d DM) scrolledToEvent(event, into int) DM {
	line, ok := d.tr.lineOf(event)
	if !ok {
		return d
	}
	d = d.drawnLayout()
	d.tr.scroll = min(max(line+into, d.tr.first()), d.tr.bottom())
	return d
}
