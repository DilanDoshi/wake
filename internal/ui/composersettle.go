package ui

// Where reposition left the view, so the next key need not find out.
//
// reposition lays the whole draft out to put bubbles' view over the caret, and what it
// settles on is a function of the caret's display row and the box's bound alone: the caret on
// the bottom row of a draft taller than the box, the top of one that fits. A key that leaves
// both where they were - a character typed in the row, a backspace, an arrow along the row, a
// caret blink - has nothing to settle, which is nearly every key. The mark says where the
// caret was and for what box when the view was last settled; reposition reads it (and sets it,
// from the caret's line and wrapped row, the wrap width and the bound), and anything that moves
// the view without moving the caret must clear it:
//
//   - setValue, which resets the view to the draft's top: every SetValue goes through it
//   - showFrom, the wheel's walk of the caret over the rows
//   - a mouse message, which scrolls bubbles' viewport itself
//
// and whatever carries the text area from one composer to another carries the mark with it
// (scrollDraft writes the wheel's box back to the pane's, and the mark goes too).
//
// A key that moves the view by moving the caret needs no clearing: the row it moves to is not
// the one marked. TestEveryCallThatMovesTheViewKeepsTheSettleMark names each, and
// TestTheSettleMarkIsHeldToTheFullReposition runs random keys, wheel holds, drafts put in and
// resizes on two composers, one of which is made to reposition in full every time.
//
// What the mark cannot see is the viewport's offset, which every copy of a composer shares by
// pointer: a copy drawn at another width runs View's SetContent on it, which clamps an offset
// the new content is too short for, and a copy that put a draft in resets it. The pane draws
// and re-lays only at the width it laid its composer out at, and a resize changes the mark's
// width, so no flow of the App gets there; a Composer a caller keeps beside the pane's and
// draws at a width of its own is how a test did.
type settledAt struct {
	line, row    int // the caret's logical line, and its wrapped row within that line
	width, bound int // the wrap width and the most rows the box may draw
}

// setValue is the text area's SetValue, which leaves its view at the top of the new draft.
func (c *Composer) setValue(text string) {
	c.ta.SetValue(text)
	c.settled = settledAt{}
}
