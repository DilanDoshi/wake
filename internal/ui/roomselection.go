package ui

// withRoom installs a changed room and clears only a room selection whose
// endpoints no longer name retained rendered lines.
func (a App) withRoom(room Room) App { return a.withRoomIn("", room) }

// withRoomIn is withRoom for the group chat a pane id names: the room for "", else
// a team's chat, whose selection and trim are its own.
func (a App) withRoomIn(id string, room Room) App {
	moves := room.lineMoves
	room.lineMoves = nil
	if a.focus == id {
		room = room.announceTrim()
	}
	a = a.withRoomAt(id, room)
	if moves != nil && a.clicks.kept.pane == id && !a.clicks.kept.inComposer && !a.clicks.kept.onScreen {
		a.clicks.kept = selection{} // a row a fourth click would restore may no longer be that line
	}
	// A composer selection (draft rows) and a screen selection (absolute screen
	// rows) are not anchored to the room's transcript lines, so the
	// reconciliation below - which translates and bounds line indices against
	// that transcript - would corrupt or clear either on any room update. A
	// screen selection has pane == "" like a room selection, so it needs its own
	// exclusion; both survive until a keystroke or a width change clears them.
	if a.sel.pane != id || a.sel.inComposer || a.sel.onScreen || (a.sel == (selection{}) && !a.selecting) {
		return a
	}
	if moves != nil {
		anchor, anchorOK := moves.translate(a.sel.anchor.line)
		head, headOK := moves.translate(a.sel.head.line)
		if !anchorOK || !headOK {
			a.sel, a.selecting = selection{}, false
			return a
		}
		a.sel.anchor.line, a.sel.head.line = anchor, head
	}
	first, end := room.tr.first(), room.tr.lines.len()
	if a.sel.anchor.line < first || a.sel.anchor.line >= end || a.sel.head.line < first || a.sel.head.line >= end {
		a.sel, a.selecting = selection{}, false
	}
	return a
}

// eachRoomKept is eachRoom for a change to a room's settings, which no line
// arrives with: nothing to reconcile, so a room is written back as it is.
func (a App) eachRoomKept(change func(Room) Room) App {
	a.room = change(a.room)
	for id, chat := range a.teamChats {
		a = a.withChat(id, change(chat))
	}
	return a
}

// eachRoom applies one change to the room and to every open team chat: an event or
// a line of yours belongs to each of them, and each decides whether it draws it
// (admits), so a line a chat hides is an append and no render.
func (a App) eachRoom(change func(Room) Room) App {
	a = a.withRoom(change(a.room.withPresence(a.presence, a.awayAfter)))
	for id, chat := range a.teamChats {
		a = a.withRoomIn(id, change(chat.withPresence(a.presence, a.awayAfter)))
	}
	return a
}
