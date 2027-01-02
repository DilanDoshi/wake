package ui

// Expanding a tool result: ⌃E, and what it acts on.
//
// render.ToolResult has taken a `collapsed` argument since it was written and
// nothing ever passed false, so ten lines and an ellipsis was where a long
// result ended for the operator. That is a loss rather than a fold - the pane
// showed less than the agent saw, with no way to ask for the rest - which is
// why this is a key and not a preference.
//
// **Claude Code's key is ⌃O and Wake cannot have it.** ⌃O detaches, and detach
// is the property the background daemon exists to provide. ⌃E shadows the text
// area's "line end" instead, which the End key still reaches - the same trade
// ⌃D, ⌃W, ⌃F and ⌃B already make, and the cheapest one left: every other
// unclaimed byte is either the terminal's flow control or its suspend.

import (
	tea "github.com/charmbracelet/bubbletea"
)

// toggleExpanded is ⌃E on the pane with the keys: a conversation opens the messages
// agents sent each other and then its tool results, and the room opens the responses it
// had collapsed into a pointer, in steps (expandstep.go). Two surfaces fold different
// things, so ⌃E expands what each one folded - the room learning the DM's affordance,
// spelled as a key that needs no line cursor the room does not have and no mouse anchor
// a keystroke would already have cleared.
//
// The focused pane and not the roster's pick, which is what ⌃D, ⌃Y and ⌃B read:
// expanding is about what is being *read*, and the cursor names an agent that
// may have no pane on screen. A focus that names no conversation is the room.
func (a App) toggleExpanded() (tea.Model, tea.Cmd, bool) {
	// A focused question card's description expands here first: while a card is up
	// the transcript behind it is read past, so ⌃E means "show me the rest of this
	// option's description" - the one row the card truncates and cannot scroll to.
	// It falls through to the tool results below when the focused pane has no
	// question card with a description. See detailSlot.
	if next, ok := a.toggleCardDetail(); ok {
		return next, nil, true
	}
	if dm, ok := a.dms[a.focus]; ok && !a.inRoom() {
		return a.withDM(a.focus, dm.toggleExpanded()), nil, true
	}
	return a.withRoomIn(a.focus, a.roomAt(a.focus).cycleExpand()), nil, true
}

// toggleCardDetail flips the focused pane's question card between one truncated
// description line and the whole thing, reporting whether it acted. False when
// the focused pane draws no question card with a description to open, so ⌃E goes
// on to the pane's own steps.
func (a App) toggleCardDetail() (App, bool) {
	card, ok := a.cardOf(a.focus)
	if !ok || !card.canExpandDetail() {
		return a, false
	}
	card.DetailExpanded = !card.DetailExpanded
	a.cards = a.cards.With(card)
	return a, true
}

// toggleExpanded takes the next step and re-renders, which is the whole of it: the
// transcript is memoized *lines*, so a step nothing re-derived would change
// what the next event renders as and leave every line already on screen alone.
//
// The steps are the messages agents sent each other, then tool output, then
// folded again (dmCycle); the step that folds also clears the runs and results a
// click opened one at a time. A click on a rollup expands one
// run and leaves no rollup line behind to re-fold it - see rollup.go's openRun -
// so ⌃E is the way back, and it would not be if a click-opened run outlived it.
//
// It returns the reader to the newest line, exactly as a width change does and
// for the same reason - the lines a scroll offset points at have renumbered, so
// restoring a stale offset is a worse lie than following the conversation.
func (d DM) toggleExpanded() DM {
	d.step = d.cycle().next(d.step)
	if d.step == stepFolded {
		d.runOpen, d.opened = nil, nil
	}
	d.tr = d.rewrapped()
	return d.followed()
}

// cycle is the steps ⌃E walks in this pane: a conversation's, or - while it views one subagent's
// frames - that view's own (expandstep.go).
func (d DM) cycle() expandCycle {
	if d.viewing != "" {
		return subagentCycle
	}
	return dmCycle
}
