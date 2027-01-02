package ui

// The menu Wake draws for the commands claude cannot draw headless.
//
// Typing `/effort` at an agent prints a usage line, because every session runs
// `--print --input-format stream-json` and there is no interactive picker on
// that side - no frame could carry one. So Wake draws it and sends the level
// the operator chose as ordinary text, down the passthrough that already works
// and that daemon.noteEffort already watches. `/model` is the same, and `/friends`
// and a team's `/quit` confirm ride the same type.
//
// # Why this is not a Card
//
// Cards.Reconcile rebuilds the open set from every fleet report, keyed on
// (AgentID, RequestID), and drops what is absent. A picker has no request id
// and appears in no report, so one held there would be deleted by the next
// status push - which lands whenever any of thirty agents changes state. It
// would vanish in milliseconds on a busy fleet, and never on a quiet one, which
// is the worst version of that bug.
//
// So the lifecycle is the opposite of a card's in every respect: Wake creates
// it, Wake settles it, and the daemon never hears about it until the command it
// builds goes out as text. Each word draws itself: /model and /effort in the
// jump box's frame (choicepicker.go), /friends in friendsmenu.go, and the team
// quit in the card's own frame (quitconfirm.go).

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// Picker is a choice Wake is putting to the operator about one session's
// configuration, or about the friend on the usage bar (friendsmenu.go).
type Picker struct {
	// Word is the command this answers, without the prefix.
	Word string

	// Targets is who the chosen command goes to, resolved before the picker
	// opened. Held rather than re-resolved on confirm: the fleet moves, and a
	// picker that retargeted itself between opening and confirming would
	// configure a session nobody chose.
	Targets []string

	// Names is what those targets are called, for the header. Held for
	// Targets' reason - a name resolved at confirm time could name a different
	// session, or none.
	Names []string

	// Current is the value the one target is already at: the id of /model's and
	// /effort's ticked row, the pick of /friends. Empty when there is more than
	// one target (no single answer) or the value is unknown. See App.pickerCurrent.
	Current string

	// Team is the team a quit confirm is over (teamverbs.go), "" otherwise, and
	// Parked the names of its parked members, held from the open like Names: the
	// confirm says they stay parked.
	Team   string
	Parked []string

	// Cloud is the names of its members that run on Claude's cloud, which a quit
	// leaves running: the confirm says so.
	Cloud []string

	// Mode is the mode the ⇧⇥ confirm would move its one target to (noAskCommand).
	Mode string

	// room is the rows the pane can give the menu, set at draw time like
	// ResumePicker.windowBlurred; 0 draws the confirm whole.
	room int

	// rows is /model's and /effort's whole list, Query and Back the filter line
	// (queryedit.go), and Options what the filter leaves: each visible row's id.
	rows  []choiceRow
	Query string
	Back  int

	Options []string
	Cursor  int

	// aim is how main chat or a team's chat aimed the draft the menu answers, so its
	// pick is drawn with who it went to (pickerecho.go); zero in a conversation.
	aim pickerAim

	// Title heads the away picker's box (awaypicker.go).
	Title string
}

// Open reports whether there is a picker at all. The zero value is closed,
// which is what makes "no picker" the default state of an App.
func (p Picker) Open() bool { return p.Word != "" }

// menuTooShort is what a pane with no row for the menu says, as jumpTooShort does.
const menuTooShort = "this pane is too short for the %s menu. Make the window taller"

// openPicker puts one up, replacing whatever was there.
//
// One at a time: a second `/effort` is somebody changing their mind, not a
// second question, and a stack would put the older one back after a choice
// nobody remembers making.
func (a App) openPicker(word string, targets []string) App {
	names := make([]string, 0, len(targets))
	for _, id := range targets {
		names = append(names, a.agentName(id))
	}
	a = a.clearDraft()
	if a.boxRoom() < 1 {
		notice.Report(menuTooShort, configureVerb(word))
		return a
	}
	a = a.closeMenus().pageHome(a.focus) // a card's page the wheel moved has the box off screen
	current, cursor := a.pickerCurrent(word, targets)
	p := Picker{Word: word, Targets: targets, Names: names, rows: choiceRowsOf(word), Current: current}
	a.picker = p.refiltered(cursor)
	return a
}

// pickerCurrent is the id of the row the one target is already on, and where the
// cursor should open. Empty and zero when there is more than one target - a
// broadcast has no single current value - or when the target's value is unknown
// or is none of the rows.
func (a App) pickerCurrent(word string, targets []string) (current string, cursor int) {
	if len(targets) != 1 {
		return "", 0
	}
	ag, ok := a.fleet.Agent(targets[0])
	if !ok {
		return "", 0
	}
	rows := choiceRowsOf(word)
	current = ag.Effort
	if word == modelCommand {
		current = currentModelRow(ag, rows)
	}
	for i, r := range rows {
		if r.ID == current {
			return current, i
		}
	}
	return "", 0
}

// closePicker takes it down with nothing sent.
func (a App) closePicker() App {
	a.picker = Picker{}
	return a
}

// pickerKey is /friends' and the team quit's: ↑↓ to move, ↵ to choose and esc to
// cancel, and ⌃C closes it and parks. (/model and /effort are search boxes, and are
// choiceKey's.)
//
// **No digit keys, deliberately.** cardKey's arm-then-confirm exists because a
// card arrives *unbidden* and the first character of a draft lands in an empty
// composer, so a stray `a` would grant a tool call. These pickers are opened by the
// operator two keystrokes ago and cannot surprise anybody, so the accident that
// rule manages does not arise - and taking no runes at all removes the class
// rather than managing it.
//
// Read before App.key's own switch, exactly as cardKey is, which is also why
// this adds no legend entry: legendEntries is a bijection with the cases in
// that switch, and this is an interception above it.
//
// A key that is not one of those four goes to the composer, and **the picker is
// dismissed there rather than here** - see App.update, which does the same for an
// armed card and for the same reason: a key this function declines is one whose App
// this function's caller throws away. Typing is somebody who has stopped choosing,
// and a menu that stayed up through a draft would take the ↵ meant to send it.
func (a App) pickerKey(m tea.KeyMsg) (App, tea.Cmd, bool) {
	if _, carded := a.cardOf(a.focus); !a.picker.Open() || carded {
		// A card in the pane takes its place and its page (pickerView), and a
		// picker reads keys only while it is drawn - a team's quit among them.
		return a, nil, false
	}
	if next, took := a.awayKey(m); took {
		return next, nil, true
	}
	switch m.Type {
	case tea.KeyCtrlC:
		// Closes and parks, as over the resume picker: the kill switch needs a
		// first ⌃C that visibly does something (resumePickerKey).
		model, cmd, _ := a.closePicker().park()
		return model.(App), cmd, true
	case tea.KeyUp:
		return a.movePicker(-1), nil, true
	case tea.KeyDown:
		return a.movePicker(1), nil, true
	case tea.KeyEsc:
		return a.closePicker(), nil, true
	case tea.KeyEnter:
		if m.Alt && a.picker.Word == noAskCommand {
			return a.closePicker(), nil, true // ⌥↵ is a newline, never a confirm
		}
		next, cmd := a.confirmPicker()
		return next, cmd, true
	}
	return a, nil, false
}

// altArrowHandsBack is whether m is ⌥↑ or ⌥↓ with a picker up: prompt history, so the menu goes rather than keep the ↵
// of a draft recalled under it (BUG-114). The /model and /effort boxes read every key above this and never reach it.
func (a App) altArrowHandsBack(m tea.KeyMsg) bool {
	return a.picker.Open() && m.Alt && (m.Type == tea.KeyUp || m.Type == tea.KeyDown)
}

// movePicker walks the list without wrapping: a cursor that wraps makes the
// ends of a ten-row list indistinguishable at a glance.
func (a App) movePicker(by int) App {
	p := a.picker
	p.Cursor = clamp(p.Cursor+by, 0, max(len(p.Options)-1, 0))
	a.picker = p
	return a
}

// confirmPicker sends the command the choice built.
func (a App) confirmPicker() (App, tea.Cmd) {
	p := a.picker
	if p.Cursor < 0 || p.Cursor >= len(p.Options) {
		return a.closePicker(), nil
	}
	chosen := p.Options[p.Cursor]
	a = a.closePicker()
	if p.Word == friendsCommand {
		return a.chooseFriend(chosen)
	}
	if p.Word == awayCommand {
		return a.confirmAway(p), nil
	}
	if p.Word == quitCommand {
		if chosen == quitNeverMind {
			return a, nil
		}
		return a.quitTeam(p.Team, p.Targets)
	}
	if p.Word == noAskCommand {
		if chosen == noAskNeverMind {
			return a, nil
		}
		return a.noAskChosen(p)
	}

	text := configureVerb(p.Word) + " " + chosen
	// Echoed the way a typed message is. A level that changed with nothing in
	// the transcript is a session whose configuration has no history, and both
	// send paths already append their own text for exactly that reason.
	if !a.inRoom() {
		a = a.withDM(a.focus, a.dms[a.focus].Append(core.Event{Kind: core.KindUserText, SessionID: a.focus, Text: text}))
	} else {
		a = a.echoPick(p, text)
	}
	for _, id := range p.Targets {
		a.fleet = a.fleet.sending(id, !a.inRoom())
	}
	// One command writing N frames rather than N commands, which is
	// /resume all's rule: bubbletea runs every tea.Cmd on its own goroutine and
	// rpc's write lock is process-wide.
	return a, a.write(sendFailed, sendFrames(p.Targets, text, nil)...)
}

// View draws it.
func (p Picker) View(width int) string {
	switch {
	case !p.Open():
		return ""
	case p.Word == friendsCommand:
		return p.friendsView(width)
	case p.Word == awayCommand:
		return p.awayView(width)
	case p.Word == quitCommand:
		return p.quitView(width)
	case p.Word == noAskCommand:
		return p.noAskView(width)
	}
	return p.choiceView(width)
}
