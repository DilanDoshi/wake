package ui

// A reader's place in a conversation, named by an event.
//
// A line number is renumbered by every re-wrap and by every page of history laid
// above it, so a place held as one points somewhere else while still looking
// valid (lastread.go's header makes the argument). The place a window needs to
// keep across a close, or across an older page landing, is the event the reader
// was reading and how many rows into it they were: transcript.starts is the
// line-to-event map that names it, written wherever a block is laid down.

// eventAt is the event whose block a line is in, the line that block's first row
// is on, and false for a line above every event-bearing block.
func (t transcript) eventAt(line int) (event, start int, ok bool) {
	start = -1
	for l, from := range t.starts {
		if l <= line && l > start {
			start, event = l, from-1
		}
	}
	return event, start, start >= 0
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
	return event, top - start, ok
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
