package ui

// Which key means what, for the keys the App itself owns.

// Split out of app.go when that file crossed the 800-line hard max, and at this
// seam rather than at the line count: the switch below is one subject - the
// bindings the room and its panes answer to - and it already had a neighbour in
// cardkeys.go, which holds the keys a card reads before this ever sees them.

// TestEveryKeyTheLegendNamesIsBoundAndEveryBoundKeyIsNamed reads *this file* for
// the tea.Key cases and holds them to ui.legendEntries in both directions, so
// the file name is part of that guard rather than an organisational detail.

import (
	tea "github.com/charmbracelet/bubbletea"
)

// key handles the bindings the App owns, reporting whether it took the message.
// Anything it does not take goes to the focused pane's composer.
//
// # Card keys come first, and every other key takes an armed settle back
//
// Which keys an answerable card reads, why the composer has to be empty for
// it, why that gate is necessary and not sufficient on its own, why the card
// also has to be on screen, and why settling takes a key and then ↵ are all in
// cardkeys.go. They are runes rather than chords deliberately: the card
// advertises them itself, on the card, which is where an affordance that only
// exists while a card is up belongs - and it is also where the override is
// advertised, because while a settle is armed ↵ confirms it rather than sending
// a draft there is not.
//
// The disarm below is the half a card cannot reach: a chord goes nowhere near
// cardKey, so without it an arm outlives every other thing the operator does
// and is confirmed by a ↵ pressed later for another reason. See App.disarmed
// for the four call sites and why they are four.
//
// Every key in the switch below is named in the composer's legend and every
// glyph in that legend is here - see
// TestEveryKeyTheLegendNamesIsBoundAndEveryBoundKeyIsNamed and the hint line's
// own comment for why that is a rule rather than a habit.
func (a App) key(m tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	// A dragged image path arrives as a bracketed paste. Taken above everything
	// so the path becomes a chip rather than being read as a chord or typed into
	// the draft; only an actual paste of image paths is claimed. See imagedrop.go.
	if model, cmd, dropped := a.droppedImage(m); dropped {
		return model, cmd, true
	}
	// The board first, above everything: while it is up nothing under it is
	// drawn, so a card's keys or the roster's arrows firing from under it
	// would answer a surface nobody can see. A key it does not claim closes
	// it and goes on to do its own job - which is why the model is kept even
	// when the key is not taken. See board.go.
	boardWasUp := a.board.Up
	if next, cmd, handled := a.boardKey(m); handled {
		return next, cmd, true
	} else {
		a = next
	}
	// The workflow view is a modal over its own pane: while that pane holds the
	// keys it takes every one, and ⌃C closes it and goes on to park. Update asks
	// it first; this is the key the board let go of, which is the view's once the
	// board is gone. See workflowview.go.
	a, wfCmd, took := a.workflowKey(m)
	if took {
		return a, wfCmd, true
	}
	// /wake-help is a modal over its own pane the same way. See help.go.
	a, helpCmd, helped := a.helpKey(m)
	if helped {
		return a, helpCmd, true
	}
	// Read before the disarm takes it, because the disarm is what makes "every
	// other key takes the arm back" true without a call site per key. See
	// detach.go.
	//
	// **Above the card and the picker rather than beside the disarm below**,
	// and that placement is this arm's alone: cardKey returns before the disarm
	// below, so an arm read there would survive every card key. Conditional,
	// because an unconditional disarm here would take a card's own settle back
	// before cardKey has read it.
	//
	// **A drawn card still wins ↵, and that is the safe way round.** Only a
	// question card claims it unarmed, and only to move a cursor - chooseCursored
	// goes through pickOption, which writes no frame - so the cost of the card
	// winning is a pick that can be re-picked and an arm the legend immediately
	// shows as gone. The other way round costs a detach somebody aimed at an
	// answer. A permission card hands ↵ back, so the confirm below still fires.
	//
	// The card is the *only* thing that wins it, and the discriminator is what
	// is drawn: a card puts its own key line on screen saying `↵ choose`, so
	// there are two statements about the key and the nearer one is right. The
	// roster's pick and the dispatch cursor draw no such line, so for them the
	// legend's `↵ detach` is the only statement there is and it has to be true.
	detachArmed := a.detachArmed
	// quitArmed rides here with detachArmed and for the same reason: ⌃Q's confirm
	// (a second ⌃Q) is read in the switch below, and every other input - a card
	// key among them, which returns before the disarm lower down - has to take the
	// arm back. See park.go's armParkFleet.
	quitArmed := a.quitArmed
	if detachArmed || quitArmed {
		a = a.disarmed()
	}
	// The resume picker is a modal search box, so it is routed above the card and
	// the other pickers: while it is up it owns every key. That is what keeps a
	// search character that happens to be a card's `a`/`d` from arming the
	// permission behind it - cardKey would otherwise claim those before the picker
	// and ↵ would settle the card instead of resuming. ⌃C is the one key it hands
	// back visibly (its own case in resumePickerKey: close the picker and park), so
	// its first press stays visible for killswitch.go's invariant. See
	// resumepicker.go.
	if next, cmd, handled := a.resumePickerKey(m); handled {
		return next, cmd, true
	}
	// The jump picker is a search box for the same reason, and hands ⌃C back the same way.
	if next, cmd, handled := a.jumpKey(m); handled {
		return next, cmd, true
	}
	// The search box is a modal filter box too, and closes on ⌃C without parking anybody.
	if next, cmd, handled := a.searchKey(m); handled {
		return next, cmd, true
	}
	// /model and /effort are search boxes too, read above the card for the same reason: a
	// letter typed to filter must not arm the ask behind it.
	if next, cmd, handled := a.choiceKey(m); handled {
		return next, cmd, true
	}
	// The sidebar's search bar, while a click has it. It is no modal: a key it does not
	// read lets go of it and goes on, so the model is kept even when the key is not taken.
	next, barTook := a.barKey(m)
	if barTook {
		return next, nil, true
	}
	a = next
	// The /mcp menu is modal for the same reason, and hands ⌃C back the same way.
	if next, cmd, handled := a.mcpMenuKey(m); handled {
		return next, cmd, true
	}
	// /prs takes its keys the same way, and its ask is stopped when it closes.
	next, prsCmd, prsTook := a.prsKey(m)
	if prsTook {
		return next, prsCmd, true
	}
	a = next
	// /usage takes its keys the same way, and keeps its close when it passes one on.
	next, usageCmd, usageTook := a.usageKey(m)
	if usageTook {
		return next, usageCmd, true
	}
	a = next
	// /status takes its key, or closes and passes it on - keep the close.
	next, statusCmd, took := a.statusKey(m)
	if took {
		return next, statusCmd, true
	}
	a = next
	// Not while the board was up when the key arrived: the card was on no
	// screen then, and a rune answering it would arm a settle on an ask nobody
	// saw - cardFullyDrawn cannot see this, because the board is already
	// closed by the time the gate runs. The rune goes to the draft instead,
	// which is the unclaimed-key rule's own promise.
	if !boardWasUp {
		if model, cmd, handled := a.cardKey(m); handled {
			return model, cmd, true
		}
	}
	// ⌥↑ and ⌥↓ are prompt history, which closes a picker as any key reaching the composer does.
	if a.altArrowHandsBack(m) {
		a = a.closePicker()
	}
	// Above the switch for cardKey's reason - it claims ↑↓ and ↵, which mean
	// something else while a menu is up - and below the card, because a card is
	// an agent waiting on an answer and a picker is not.
	//
	if next, cmd, handled := a.pickerKey(m); handled {
		return next, cmd, true
	}
	// pickerKey's own placement and reason: a rewind picker claims ↑↓ and ↵
	// while it is up, which mean something else once it closes. See rewind.go.
	if next, cmd, handled := a.rewindKey(m); handled {
		return next, cmd, true
	}
	// Read before the disarm below takes it, because the disarm is what makes
	// "every other key takes the arm back" true without a call site per key.
	// See escape.go.
	escArmed := a.escArmed
	a = a.disarmed()
	// Below the disarm and above the switch: ⇥ finishes a word being typed, and
	// ⌃N/⌃P walk the offers while a menu is up. ↑↓ walk it too, but through the
	// KeyUp/KeyDown cases below - after the cursor-move guard, so a multi-line
	// draft keeps its line keys - and ↵ accepts through the Enter case, behind the
	// newline and the armed detach. See completion.go.
	if next, cmd, handled := a.completionKey(m); handled {
		return next, cmd, true
	}
	switch m.Type {
	case tea.KeyCtrlC:
		return a.park()
	case tea.KeyCtrlQ:
		// Armed, not immediate: a single ⌃Q parked the whole fleet and quit, so an
		// accidental or auto-repeated press closed the workspace - and tripped the
		// emergency kill-switch, which left every agent running. A second ⌃Q
		// confirms. See park.go and cmd/wake/killswitch.go.
		return a.armParkFleet(quitArmed)
	case tea.KeyCtrlO:
		// Detach: the TUI exits and the fleet keeps working. That is the
		// property the daemon exists to provide, and it reaches the daemon as
		// nothing at all - the client just disconnects. It survives as its own
		// key because "close the terminal, let twenty agents keep working" is
		// what the background daemon is for; losing it would make the daemon
		// pointless.
		//
		// **This key never quits.** It arms, and a second press cancels;
		// tea.Quit is ↵'s, below. ⌃O expands a truncated tool result in Claude
		// Code, and a confirm on the same key fires on the repeat that reflex
		// produces. See detach.go.
		return a.armDetach(detachArmed)
	case tea.KeyEsc:
		// m.Alt is ⎋⎋ that shared one read, which is what a double press
		// actually looks like. See escape.go.
		return a.escape(escArmed, m.Alt)
	case tea.KeyEnter:
		// **⌥↵ is a newline and not a send**, so it goes on to the composer.
		//
		// This switch is on m.Type alone, and bubbletea reports ⌥↵ as KeyEnter
		// with Alt set - so without this arm the App took it as send, and the
		// newline binding beside it could never fire. ESC CR is what a terminal
		// set up for ⇧↵ emits, which makes this the arm that decides whether the
		// chord works at all.
		//
		// Caught by the pty harness and by nothing else: an in-process test
		// hands the composer the KeyMsg directly, so it passes whatever this
		// does. See TestADraftTakesASecondLineFromRealKeyBytes.
		if m.Alt {
			return a, nil, false
		}
		// The armed detach's confirm, below ⌥↵ because that one is a newline
		// the composer owns and so is an input like any other. Above the send,
		// because that is what being armed *means* - and the legend says so for
		// as long as it is: `↵ detach` in every pane on screen. See detach.go.
		if detachArmed {
			return a, tea.Quit, true
		}
		// While a menu is up ↵ completes the word before it sends anything, so a
		// misspelled skill is not sent half-typed. See completion.go.
		if next, cmd, ok := a.enterCompletes(); ok {
			return next, cmd, true
		}
		// With nothing to send, ↵ opens the conversation the cursor is on, or
		// picks the channel of the header it is on - which is what every list
		// does, and what ↑↓ leads somebody to try.
		// From inside a conversation as well as from the room: the cursor only
		// counts while the sidebar holding it is drawn, so this fires exactly
		// when somebody is looking at the list they are moving through.
		// submit already returns unchanged on a blank draft, so this claims a
		// key that was doing nothing rather than taking one from the composer.
		// A card takes ↵ before this; see cardKey.
		if a.composerEmpty() {
			if header, ok := a.pickedHeader(); ok && a.focus != teamChatID(header) {
				return a.selectChannel(header), nil, true
			}
			if agent, ok := a.pickedAgent(); ok {
				return a.openDMWith(agent.ID, agent.Name).viewingWorkflow(agent.ID), nil, true
			}
		}
		model, cmd := a.submit(false)
		return model, cmd, true
	case tea.KeyCtrlCloseBracket:
		// Send now: Claude Code's ⌃↵ (chat:sendNow), on the one byte every terminal
		// delivers and neither keymap binds. What is queued and the draft go to a
		// working agent at once; an empty draft hurries just the queue. recall.go.
		return a.sendNow()
	case tea.KeyUp:
		// **The bare arrow is the query cursor or the prompt history, and the
		// roster is ⇧↑↓.** ↑ recalls the previous prompt in Claude Code, so a hand
		// arriving with that reflex gets the same thing here.
		//
		// The composer takes ↑ when the draft has a row above the cursor to move
		// into; only an empty, single-line, or top-of-draft cursor walks the
		// history. Returning not-taken lets Update feed the key to the focused
		// composer and rebuild the menu after. See Composer.CanCursorUp.
		//
		// ⌥↑ (KeyUp with Alt set) falls through the same path - this switch is on
		// m.Type alone - so it behaves as ↑ does rather than carrying an arm of its
		// own. See prompts.go.
		if a.composer().CanCursorUp() {
			return a, nil, false
		}
		// A single-line `/`or`@` draft has no row to climb, so the menu owns ↑↓
		// while it is up - the walk ⌃N/⌃P also do, and ⇥ accepts. Prompt history
		// returns once the menu closes. Below CanCursorUp, so a multi-line draft
		// keeps its line keys. See completion.go.
		if a.completionUp() {
			return a.walkCompletion(-1), nil, true
		}
		// With messages queued, ↑ takes them back into the draft instead -
		// Claude Code's own ↑ over its queue, in a group chat the lines it sent.
		// See recall.go.
		if next, cmd, ok := a.takeBack(a.focus); ok {
			return next, cmd, true
		}
		return a.walkPrompts(1)
	case tea.KeyDown:
		if a.composer().CanCursorDown() {
			return a, nil, false
		}
		if a.completionUp() {
			return a.walkCompletion(1), nil, true
		}
		return a.walkPrompts(-1)
	case tea.KeyCtrlD:
		return a.openDM(), nil, true
	case tea.KeyCtrlF: // the jump picker; fork is /fork (decisions.md, 2026-11-20)
		return a.openJump(""), nil, true
	// Letters rather than the ⌃⇧→/⌃⇧↓ these shipped as: macOS takes every
	// ctrl+shift+arrow for spaces and Mission Control before a terminal sees
	// one. TestNoKeyIsACtrlArrow holds the class.
	case tea.KeyCtrlY:
		return a.openPicked(App.openRight), nil, true
	case tea.KeyCtrlB:
		return a.openPicked(App.openBelow), nil, true
	case tea.KeyCtrlW:
		return a.closeDM(), nil, true
	// Claude Code's own key for this is ⌃O, which detaches here. See expand.go
	// for why the text area's "line end" is what this shadows instead.
	case tea.KeyCtrlE:
		return a.toggleExpanded()
	// ⇧←→ move the keys between panes, and ⇧↑↓ move the roster - the job plain
	// ↑↓ gave up to the prompt history. Shift for pane movement rather than the
	// ⌘+arrow asked for, and for the same reason as the two letters above:
	// bubbletea's arrow table knows modifier params 2-8 and cmd is bit 8, so ⌘→
	// is param 9 and the library names nothing for it - and no macOS terminal
	// transmits ⌘ to a tty anyway. ⌃+arrow is named and delivered and still
	// wrong: macOS spends all four on spaces and Mission Control. Shift is the
	// one arrow family free at every layer, the text area under the composer
	// included.
	case tea.KeyShiftLeft:
		return a.movePane(Left), nil, true
	case tea.KeyShiftRight:
		return a.movePane(Right), nil, true
	case tea.KeyShiftUp:
		return a.pickAgent(-1), nil, true
	case tea.KeyShiftDown:
		return a.pickAgent(1), nil, true
	// ⌃G toggled the left workspaces sidebar, which is hidden for now - so the
	// key is gone with it rather than advertised and doing nothing. toggleGroups
	// and the sidebar's code are kept for the multi-groupchat version. See
	// groups.go and legend.go.
	case tea.KeyCtrlR:
		return a.toggleRoster(), nil, true
	case tea.KeyTab:
		// Completion took it above if there was a word to complete; anywhere else
		// it is nothing, and taken so it never reaches the composer.
		return a, nil, true
	case tea.KeyShiftTab:
		// The founding message's one named shortcut. It held next-blocked until
		// there was a mechanism behind this; goals.md §5 is the debt and ⌃X is
		// the payment.
		return a.cycleMode()
	case tea.KeyCtrlX:
		return a.nextBlocked(), nil, true
	case tea.KeyCtrlT:
		return a.flipMention()
	case tea.KeyCtrlA:
		return a.toggleRoomFilter()
	case tea.KeyCtrlV:
		return a.pasteClipboardImage()
	case tea.KeyHome, tea.KeyEnd:
		if next, ok := a.emptyBoxJump(m); ok {
			return next, nil, true
		}
	case tea.KeyPgUp:
		return a.scrollFocused(a.pageLines()), nil, true
	case tea.KeyPgDown:
		return a.scrollFocused(-a.pageLines()), nil, true
	}
	return a, nil, false
}
