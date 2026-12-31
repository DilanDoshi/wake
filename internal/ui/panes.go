package ui

// Which pane has the keys, which conversation is beside the room, and what the
// two sidebars are showing. app.go owns the messages; this file owns the state
// they move.

import (
	"maps"
	"math"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// withDM returns an App whose dms map is its own.
//
// The map is copied rather than shared because Bubble Tea hands models around
// by value and a shared map makes a discarded App's DM keep growing - the same
// reason Fleet copies. It is the one write path into dms, so there is one place
// for that to be true.
func (a App) withDM(id string, dm DM) App {
	if !dm.stamps.same(a.stamps) { // a conversation opened later is born with the window's setting
		dm = dm.withStamps(a.stamps)
	}
	was, held := a.dms[id]
	next := make(map[string]*DM, len(a.dms)+1)
	maps.Copy(next, a.dms)
	next[id] = &dm
	a.dms = next
	// A reclaim takes the scrollback's oldest lines, and a highlight on them -
	// the last of them now the reclaimed line's own - or, laying the rest out
	// again, moves every line under one.
	if held && dm.events.first() > was.events.first() {
		first := dm.tr.lines.first()
		if first == was.tr.lines.first() {
			first = math.MaxInt
		}
		if onLinesBefore(a.sel, id, first) {
			a.sel, a.selecting = selection{}, false
		}
		if onLinesBefore(a.clicks.kept, id, first) {
			a.clicks.kept = selection{}
		}
	}
	return a
}

// onLinesBefore reports whether s is a highlight in pane's transcript that
// reaches a line before first.
func onLinesBefore(s selection, pane string, first int) bool {
	return s.pane == pane && !s.inComposer && !s.onScreen && !s.empty() &&
		min(s.anchor.line, s.head.line) < first
}

const (
	// noPaneAdvice is what a key that needs an agent says when there is not
	// one. Named rather than silent: a control that does nothing and says
	// nothing is the failure the legend rule exists for, arriving at runtime
	// instead of in the legend.
	noPaneAdvice = "no agent is selected. ⇧↑↓ picks one, ⌃X jumps to one that needs you, or click a row"

	// noPaneThatWay is a ⇧+arrow with no pane in that direction. It names the
	// two keys that get a conversation on screen: ⌃F by name, ⌃Y beside this one.
	noPaneThatWay = "no pane that way. ⌃F finds an agent, ⌃Y opens one beside this"

	// noRowBelow is ⌃B from a pane that is already the bottom of its column.
	// A column splits once - spec §8 - so it names the key that still has
	// somewhere to put a conversation.
	noRowBelow = "this pane is already the bottom of its column. ⌃Y opens a conversation in a new column"

	// roomNeverCloses is ⌃W on main chat, which is the one pane always
	// drawn. It says what the key is for rather than doing nothing.
	roomNeverCloses = "main chat stays open. ⌃W closes a conversation, and ⌃F finds one"
)

// dm is the focused conversation, or the zero DM when the room has the keys.
//
// A value rather than a pointer, like everything else here: a caller holding an
// older one keeps the transcript it had.
func (a App) dm() DM {
	if d := a.dms[a.focus]; d != nil {
		return *d
	}
	return DM{}
}

// composer is the input box of the pane that has the focus.
func (a App) composer() Composer {
	if a.inRoom() {
		return a.roomAt(a.focus).Composer()
	}
	return a.dm().Composer()
}

// withComposer writes one back to the pane that has the focus.
//
// Composers share a text area by pointer, so this is not what makes typing
// work - it is what makes the *rest* of a Composer, its target line, belong to
// the pane it was computed for.
func (a App) withComposer(c Composer) App {
	if a.inRoom() {
		return a.withRoomAt(a.focus, a.roomAt(a.focus).WithComposer(c).drawnLayout())
	}
	a = a.draftSeen(a.focus, c)
	return a.withDM(a.focus, a.dm().WithComposer(c))
}

// refocusBlink revives the focused composer's caret when the keys have just
// moved to it. A focus change kills the previous pane's blink loop (see
// Composer.Refocus), and App.Update is the one place every focus path passes
// through on its way out - a click, ⇧+arrow and opening a conversation all
// reach it. It does nothing when the focus did not move, which is every frame,
// keystroke and heartbeat: only an actual move may reset the caret to visible,
// or an idle pane would stop blinking.
func (a App) refocusBlink(before string) (App, tea.Cmd) {
	if a.focus == before {
		return a, nil
	}
	c, cmd := a.composer().Refocus()
	return a.withComposer(c), cmd
}

// composerEmpty reports whether the focused draft has nothing in it, which is
// the condition a card key is read under. Whitespace counts as empty for the
// reason submit does: it is not a message, so it is not a draft either.
func (a App) composerEmpty() bool { return blank(a.composer().Value()) }

// conversationID is which conversation the focused pane is, as a bang addresses
// one: a session id for a DM, and "" for a group chat - the room or a team's -
// which is addressed to nobody in particular.
func (a App) conversationID() string {
	if a.inRoom() {
		return ""
	}
	return a.focus
}

// openDM opens a conversation with the agent the cursor is on.
//
// Which agent that is, in order: the roster's selection, and otherwise the
// first agent in attention order - which is the one a reader of the sidebar is
// looking at anyway, because Fleet.Agents ranks before it returns. A fleet with
// nobody in it opens nothing and says so.
func (a App) openDM() App {
	if team, ok := a.pickedTeam(); ok {
		return a.openDMWith(teamChatID(team), team)
	}
	agent, ok := a.dmTarget()
	if !ok {
		notice.Report("%s", a.unseenOr(noPaneAdvice))
		return a
	}
	return a.openDMWith(agent.ID, agent.Name).viewingPicked(agent.ID)
}

// openPicked is the shared half of ⌃Y and ⌃B: they differ only in where the
// conversation lands, and they read the same cursor ⌃D does.
func (a App) openPicked(open func(App, string, string) App) App {
	if team, ok := a.pickedTeam(); ok {
		return open(a, teamChatID(team), team)
	}
	agent, ok := a.dmTarget()
	if !ok {
		notice.Report("%s", a.unseenOr(noPaneAdvice))
		return a
	}
	return open(a, agent.ID, agent.Name).viewingPicked(agent.ID)
}

// dmTarget is whose DM ⌃D opens: the cursor's agent, and none while the wheel
// has scrolled the selection out of view - no fallback to another either.
func (a App) dmTarget() (Agent, bool) {
	if a.rosterPickHidden() {
		return Agent{}, false
	}
	return a.cursorAgent()
}

// cursorAgent is the roster's selection, else the first agent in attention order.
func (a App) cursorAgent() (Agent, bool) {
	if a.roster.Selected != "" {
		if agent, ok := a.fleet.Agent(a.roster.Selected); ok {
			return agent, true
		}
	}
	agents := a.rosterAgents()
	if len(agents) == 0 {
		return Agent{}, false
	}
	return agents[0], true
}

// pickAgent moves the cursor through the roster - which is what ⌃D opens, what
// ⌃C parks and what ⎋ interrupts.
//
// Roster.Move has existed since Phase 2 with nothing calling it, so the only
// ways to reach a conversation were ⌃D on whoever ranked first, ⇧⇥ (then the
// next-blocked key) to one that was blocked, and ⇥ around the ring that existed
// then. An agent that was none of
// those could not be opened from inside Wake at all.
//
// It opens the activity sidebar if it is closed, because a cursor nobody can
// see is worse than no cursor: that is how ⌃C came to park an agent the
// operator never chose - the selection was left behind by the last conversation
// they had open, on a sidebar that was not on screen.
func (a App) pickAgent(delta int) App {
	if len(a.fleet.OnRoster()) == 0 {
		notice.Report("%s", noPaneAdvice)
		return a
	}
	if !a.layout.ShowRoster {
		a.layout.ShowRoster = true
		a = a.resizePanes()
	}
	a.roster = a.roster.Move(a.fleet.sectioned(a.rosterAgents()), a.fleet.RunningTasks, delta)
	return a
}

// pickedAgent is the agent the cursor is on *and the operator can see*: the
// activity sidebar is where the cursor is drawn, so with it closed there is
// nothing on screen saying who a key would be about.
//
// It is what ⌃C parks, what ⎋ interrupts and what ↵ opens. One definition,
// because three keys disagreeing about whose agent this is would be three
// different wrong answers.
func (a App) pickedAgent() (Agent, bool) {
	if !a.layout.ShowRoster || a.roster.Selected == "" || a.rosterPickHidden() {
		return Agent{}, false
	}
	return a.fleet.Agent(a.roster.Selected)
}

// boxOf is the box the sidebar draws an agent's cursor row in: box when the agent
// has a row there, else its first row's, and "" for an agent with no team box. An
// agent on several teams is a row in each box, so a cursor set from an id (an open,
// a jump, an event) needs this to say which copy it is on.
func (a App) boxOf(id, box string) string {
	first, found := "", false
	for _, ag := range a.fleet.sectioned(a.rosterAgents()) {
		switch {
		case ag.ID != id:
		case ag.Box() == box:
			return box
		case !found:
			first, found = ag.Box(), true
		}
	}
	return first
}

// clickedRow is the roster row under a click, if the click was on one: an agent
// (and the dispatch under it if the click landed on one of its subagent rows), or
// a channel header.
func (a App) clickedRow(y int) (rosterSpot, bool) {
	r := a.regions()
	if r.Roster <= 0 {
		return rosterSpot{}, false
	}
	// A row above the roster's own - the search bar's - is a negative row, which At refuses.
	return a.rosterDrawn().At(a.fleet.sectioned(a.rosterAgents()), a.fleet.RunningTasks, r.Roster-dividerWidth, a.rosterListHeight(), y-a.searchRows())
}

// openDMWith puts one agent's conversation beside the room and gives it the
// focus.
//
// A DM this App holds is re-shown rather than rebuilt. One it let go (⌃W, or
// another conversation taking its pane) is built again, with the draft it was
// closed on, and read back off disk to where the reader was: see dmbookmark.go.
func (a App) openDMWith(sessionID, name string) App {
	return a.show(sessionID, name, a.here(sessionID))
}

// here is where a conversation opens "here": the focused pane, and the room is
// never replaced - from it the conversation takes the column beside it, which is
// where a single DM has always opened.
func (a App) here(sessionID string) func(Grid) Grid {
	return func(g Grid) Grid {
		if a.focus != "" {
			return g.Replace(a.focus, sessionID)
		}
		if len(g.Cols) > 1 {
			return g.Replace(g.Cols[1].Top, sessionID)
		}
		return g.OpenRight("", sessionID)
	}
}

// openInNewPane puts a conversation where a sidebar click or a drop that is not
// below a pane puts it: a new column at the grid's right end, next to the sidebar,
// whatever pane holds the keys (newColumnPlace). An agent already on screen is only
// focused: Grid.OpenRight and Grid.Replace both refuse it.
func (a App) openInNewPane(sessionID, name string) App {
	return a.show(sessionID, name, a.newColumnPlace(sessionID))
}

// newColumnPlace is the placement behind openInNewPane, and behind the outline a
// drag draws for it (zoneRect): the one place the choice is made. Where the window
// carries one column (Layout.Capacity) a new column would only slide the others
// off screen, so the conversation goes where one opens everywhere else: in the
// focused pane, or beside the room when the room holds the keys (here). Otherwise
// it is a new rightmost column. Asked at the click, from the layout as it is, so a
// resize is read the next time and nothing is cached per frame.
func (a App) newColumnPlace(sessionID string) func(Grid) Grid {
	if a.layout.Capacity() == 1 {
		return a.here(sessionID)
	}
	return func(g Grid) Grid { return g.OpenEnd(sessionID) }
}

// openRight and openBelow are ⌃Y and ⌃B: the same open, placed beside the
// focused pane instead of into it.
//
// ⌃B refuses from a lower pane rather than quietly opening somewhere else -
// nothing sits under the bottom of a column, and a key that does something
// other than what it says is worse than one that declines. See Grid.CanOpenBelow.
func (a App) openRight(sessionID, name string) App {
	return a.show(sessionID, name, func(g Grid) Grid { return g.OpenRight(a.focus, sessionID) })
}

func (a App) openBelow(sessionID, name string) App {
	if _, ok := a.grid.CanOpenBelow(a.focus); !ok {
		notice.Report("%s", noRowBelow)
		return a
	}
	return a.show(sessionID, name, func(g Grid) Grid { return g.OpenBelow(a.focus, sessionID) })
}

// show puts a conversation on screen where `place` says and gives it the keys.
//
// The three open keys differ only in that placement; everything else here is
// what opening a conversation *is*, and it is one path so they cannot drift.
func (a App) show(sessionID, name string, place func(Grid) Grid) App {
	if sessionID == "" {
		return a
	}
	if team, chat := teamChatTeam(sessionID); chat {
		return a.showChat(team, place)
	}
	before, drawn := a.grid, a.drawnIDs()
	if _, ok := a.dms[sessionID]; !ok {
		// A conversation opening seeds itself from the room's account of this
		// agent's turns, so a room turn that happened before this DM existed shows
		// even if the on-disk read is dropped by the race, and is given back what
		// was typed in it when it was last closed. See dm.go's seed, dmbookmark.go.
		a = a.withDM(sessionID, a.restoredDM(sessionID, name))
	}
	a.grid = place(a.grid)
	a = a.droppedChats()
	// The conversation that lost the slot is one somebody is leaving, and where
	// they got to in it is what they will want when they come back: it is let go,
	// as ⌃W lets one go, and the bookmark keeps the place. A new column displaces
	// nobody.
	a = a.droppedConversations(before, drawn)
	// And the one taking it drops a boundary nothing arrived under, once it is
	// drawn (below). See lastread.go.
	//
	// The parent is re-read on every open rather than only on the first, so a
	// conversation opened before its fork's report arrived picks the name up
	// the next time somebody looks at it.
	//
	// The dispatch rows are seeded here for the same trip: an agent may have
	// dispatched long before anybody opened its conversation, and chromeHeight
	// counts those rows the first time it is asked.
	//
	// And the agent, for a third reason on the same trip: a conversation opened
	// between two fleet reports would otherwise hold a zero Agent until the next
	// one, and DM.withBar's cache is keyed on the agent's own facts - so the
	// status bar would be re-rendered, filesystem walk included, on every frame
	// of that window. App.refreshedAgents keeps it current afterwards; this is
	// the seed. docs/notes/bugs.md BUG-5.
	a = a.withDM(sessionID, a.dms[sessionID].
		WithParentName(a.parentName(sessionID)).
		withAgent(a.fleet))
	// Reading a DM is reading its arrivals: Focus clears what accumulated for
	// that agent while somebody was elsewhere.
	a.fleet = a.fleet.Focus(sessionID)
	// A subagent the cursor named belongs to the agent it was under, so opening a
	// different one drops it: the pair Move and walkable cannot produce, and the
	// invariant the mouse path pairs by hand (mouse.go). Opening the *same* agent
	// keeps it, which is ⌃D toggling into the subagent the cursor is on. A fresh
	// Roster, so a cursor on a channel header comes off it.
	task, box := a.roster.SelectedTask, a.roster.Box
	if a.roster.Selected != sessionID {
		task, box = "", ""
	}
	a.roster = Roster{Selected: sessionID, Box: a.boxOf(sessionID, box), SelectedTask: task}
	// A conversation this client has not seen before comes back with what it
	// already said; Update writes the ask. See history.go.
	a = a.askHistory(sessionID).withFocus(sessionID).resizePanes().retarget()
	if slices.Contains(a.drawnIDs(), sessionID) { // a lower pane with no row stays hidden
		a = a.withDM(sessionID, a.dms[sessionID].Resume())
	}
	return a
}

// closeDM puts the room back across the whole pane.
//
// Closing a DM is a statement about the screen, not about the agent: the agent
// goes on, and what is kept of the conversation is where the reader was in it.
// The room is not one of them: it is Cols[0] and the pane always drawn, so ⌃W
// on it names what the key is for rather than doing nothing.
func (a App) closeDM() App {
	if a.focus == "" {
		notice.Report("%s", roomNeverCloses)
		return a
	}
	if _, chat := teamChatTeam(a.focus); chat {
		return a.closeChat(a.focus)
	}
	return a.hideDM()
}

// hideDM takes the second pane away and lets the conversation go (dropDM).
func (a App) hideDM() App {
	if a.focus == "" {
		return a
	}
	id := a.focus
	// Closing lets the conversation go: where the reader got to in it is kept as a
	// bookmark, and reopening reads it off disk and puts them back there.
	a = a.dropDM(id, false)
	// The keys go to whatever takes the space, which is always a pane still
	// drawn. Read before the close, because afterwards the column is gone.
	next := a.grid.Neighbour(id)
	a.grid = a.grid.Close(id)
	a.fleet = a.fleet.Focus(fleetFocusOf(next))
	return a.withFocus(next).resizePanes().retarget()
}

// movePane moves the keys to the pane in a direction.
//
// ⇧←→ is the only key that moves between panes. It walks the grid's columns and
// opens nothing, so a direction with no pane in it says so, and it does not wrap -
// in a two-pane grid a wrapping ⇧← and ⇧→ are the same key. A column the window
// is not drawing is reached too: the window follows the focus (Layout.window).
//
// The fleet's read mark and the room's target line are corrected here.
func (a App) movePane(d Direction) App {
	next, ok := a.grid.Toward(a.focus, d)
	if !ok {
		notice.Report("%s", noPaneThatWay)
		return a
	}
	a.fleet = a.fleet.Focus(fleetFocusOf(next))
	return a.refocus(next).retarget()
}

// showRoom moves the keys to the group chat.
//
// It needs no takeover branch of its own any more: the room is Cols[0] and the
// drawn window follows the focus, so focusing the room is what puts it back on
// screen at a width too narrow for two columns. The conversation it moved away
// from keeps its place in the grid - moving the focus closes nothing. See
// Layout.window and hideDM.
func (a App) showRoom() App { return a.refocus("") }

// refocus moves the keys and marks anything the move pushed off screen as left.
//
// Going off screen is a *drawing* outcome now rather than a grid change: below
// the takeover only the focused column is drawn, so a move to the room can take a
// conversation off screen without touching the grid at all. The last-read
// boundary is anchored to leaving, so leaving has to mean "stopped being drawn"
// or the marker is silently lost at exactly the width where the conversation is
// the only pane there is. See lastread.go.
func (a App) refocus(next string) App {
	was := a.drawnIDs()
	a = a.withFocus(next).resizePanes()
	return a.left(was, a.drawnIDs())
}

// left marks every conversation drawn in was and not in now as left, and resumes
// every one drawn now and not in was, so a pane that missed nothing earns no rule.
// The lists are drawnIDs', the predicate App.wants refuses tokens by: a pane that
// kept its preview while refused glued the next token onto words from before the
// hole (BUG-69). Update's seam runs it for every message, and refocus at once, so
// a move is left within the call that made it.
func (a App) left(was, now []string) App {
	for _, id := range was {
		// One taken out of the grid is let go (dropDM), not left.
		if dm, ok := a.dms[id]; ok && !slices.Contains(now, id) && a.grid.Has(id) {
			a = a.withDM(id, dm.Leave())
		}
	}
	for _, id := range now {
		if dm, ok := a.dms[id]; ok && !slices.Contains(was, id) {
			a = a.withDM(id, dm.Resume())
		}
	}
	return a
}

// drawn is every conversation that has a pane on screen - which is not every
// conversation in the grid, at a width or a height that cannot afford them all.
func (a App) drawn() []string {
	r := a.regions()
	out := make([]string, 0, len(r.Cols))
	for i, w := range r.Cols {
		if w == 0 {
			continue
		}
		c := a.grid.Cols[i]
		out = append(out, c.Top)
		if _, bottom := a.layout.SplitRowsIn(i, a.paneHeight()); c.Bottom != "" && bottom > 0 {
			out = append(out, c.Bottom)
		}
	}
	return out
}

// withFocus moves the keys to one pane and accents it.
//
// Every write to a.focus goes through here, so "which composer is accented" and
// "which composer takes a keystroke" cannot disagree - two boxes where only one
// is live and no way to tell which is the pane version of a legend naming a key
// nothing binds. Every pane is accented, not just the two that used to exist:
// with a grid the unfocused ones are the majority.
func (a App) withFocus(f string) App {
	a = a.closeModalsExcept(f)
	a.focus = f
	if f == "" {
		// A trim the room made while a conversation held the keys is owed now.
		a.room = a.room.announceTrim()
	} else if chat, ok := a.teamChats[f]; ok {
		a = a.withChat(f, chat.announceTrim()) // and a team chat's, as it takes them
	}
	return a.composersFocused()
}

// onlyTheBar is the pane no menu is drawn over: moving the keys to the search bar closes every one.
const onlyTheBar = "\x00"

// menuOpen is whether a menu is drawn over the composer: a picker, the rewind picker, /resume, the jump box, the
// search box, /status, /usage, /prs or /mcp. (/workflows and /wake-help are views of the pane, not these.)
func (a App) menuOpen() bool {
	return a.picker.Open() || a.rewind.Open() || a.resumePicker.Open() || a.jumpPicker.Open() || a.searchBox.Open() ||
		a.statusUI.Open() || a.usageUI.Up || a.prsUI.Up || a.mcpUI.menu.Open()
}

// closeMenus takes every one of them down, the one place that list lives (BUG-112): an opener calls it first, so one
// menu is up at a time. onemenu_test.go holds the list to the App's fields.
func (a App) closeMenus() App {
	a.statusUI = StatusView{}
	return a.closePicker().closeRewind().closeResume().closeJump().closeSearch().closeUsage().closePRs().closeMCP()
}

// closeModalsExcept closes every menu and view drawn over a pane other than keep: left open it
// would read keys undrawn, or come back over whatever the slot drew next.
func (a App) closeModalsExcept(f string) App {
	if a.picker.Open() && a.focus != f {
		// A picker is drawn over the keys' pane only (pickerView); left open it
		// would read ↓ and ↵ in the next pane undrawn - a team's quit among them.
		a = a.closePicker()
	}
	if a.jumpPicker.Open() && a.jumpPicker.Pane != f {
		a = a.closeJump() // drawn over its pane only: left open it would read keys undrawn
	}
	if a.searchBox.Open() && a.searchBox.Pane != f {
		a = a.closeSearch() // and so is the search box
	}
	if a.rewind.Session != "" && a.rewind.Session != f {
		// Hygiene rather than a second gate - rewindKey already refuses to
		// act on a picker whose Session is not a.focus. Without this, tabbing
		// back to the conversation it was opened for would silently
		// resurrect it rather than asking fresh. See rewind.go.
		a = a.closeRewind()
	}
	if a.workflow.view.Open() && a.workflow.view.Pane != f {
		// The view is the keys' pane's, rewindKey's hygiene: left open, it came
		// back - armed stop or save dialog and all - over whatever that slot drew
		// next. Every way a pane leaves the grid moves the keys through here.
		a = a.closeWorkflow()
	}
	if a.help.view.Open() && a.help.view.Pane != f {
		a = a.closeHelp() // and the help's, for the same reason
	}
	if a.mcpUI.menu.Open() && a.mcpUI.menu.Pane != f {
		a = a.closeMCP() // rewindKey's hygiene: a menu belongs to the pane that opened it
	}
	if a.statusUI.Open() && a.statusUI.Pane != f {
		a.statusUI = StatusView{} // and so does /status's
	}
	if a.usageUI.Up && a.usageUI.Pane != f {
		a = a.closeUsage() // and /usage's
	}
	if a.prsUI.Up && a.prsUI.Pane != f {
		a = a.closePRs() // and /prs's, whose ask is stopped with it
	}
	return a
}

// composersFocused tells every composer whether it holds the keys and whether
// the window does - the two halves of "where do I type". See windowfocus.go.
func (a App) composersFocused() App {
	lit := !a.windowBlurred
	a.room = a.room.WithComposer(a.room.Composer().Focused(a.focus == "").WindowFocused(lit))
	for _, id := range a.grid.Panes() {
		if id == "" {
			continue
		}
		if chat, ok := a.teamChats[id]; ok {
			a = a.withChat(id, chat.WithComposer(chat.Composer().Focused(id == a.focus).WindowFocused(lit)))
			continue
		}
		a = a.withDM(id, a.dms[id].WithComposer(a.dms[id].Composer().Focused(id == a.focus).WindowFocused(lit)))
	}
	return a
}

// nextBlocked jumps to the next agent that needs you and opens its
// conversation - spec §6's "next agent", finally bound.
//
// Roster.Next selects nothing when nothing is blocked, which is deliberate
// there: a key that moves a cursor when there is nothing to move it to is a key
// that lies about the fleet. So this says so rather than opening whichever
// conversation the cursor happened to be resting on.
func (a App) nextBlocked() App {
	_, _, drawn := a.rosterWindow()
	a.roster = a.roster.Next(a.fleet.sectioned(a.fleet.Agents()))
	// A jump is to be seen: it lets go of the wheel's hold even when it lands on
	// the selection it left, which the seam cannot tell from no move at all.
	a = a.rosterLetGo(drawn.from)
	if a.roster.Selected == "" {
		notice.Report("nothing is waiting on you")
		return a
	}
	agent, ok := a.fleet.Agent(a.roster.Selected)
	if !ok {
		return a
	}
	return a.openDMWith(agent.ID, agent.Name)
}

// toggleGroups and toggleRoster open and close the sidebars.
//
// Applied immediately rather than through the settle: a keystroke is one change
// and a drag is hundreds, so the debounce that makes a drag affordable would
// only make a keypress feel broken.
//
//nolint:unused // left workspaces sidebar hidden for now; restored with the multi-groupchat version, when ⌃G rebinds to this. See groups.go.
func (a App) toggleGroups() App {
	a.layout.ShowGroups = !a.layout.ShowGroups
	return a.resizePanes()
}

func (a App) toggleRoster() App {
	a.layout.ShowRoster = !a.layout.ShowRoster
	return a.resizePanes()
}

// scrollFocused moves the reader of the focused pane, forwards for a negative
// count.
func (a App) scrollFocused(lines int) App {
	if a.inRoom() {
		return a.withRoomAt(a.focus, a.roomAt(a.focus).ScrollUp(lines))
	}
	if next, moved := a.scrollPage(a.focus, lines); moved {
		return next
	}
	return a.withDM(a.focus, a.dm().ScrollUp(lines)).windowScrolled(a.focus, lines < 0)
}

// endedAgent reports whether there is anything at the other end for this
// session.
//
// Two sources, and both are needed. The fleet is the general answer and covers
// every agent in the room; a.ended is this client's own session, latched from
// the push that announced it, which is what stays true if that agent later
// falls out of a report.
func (a App) endedAgent(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	if sessionID == a.sessionID && a.ended {
		return true
	}
	agent, ok := a.fleet.Agent(sessionID)
	return ok && agent.State == rpc.StateEnded
}
