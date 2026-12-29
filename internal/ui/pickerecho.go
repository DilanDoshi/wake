package ui

// What a /model or /effort pick draws in main chat or a team's chat. The typed form
// (`@thea /model opus`) draws as typed, naming who it went to; a pick of the bare
// command drew `/model claude-opus-5-6` alone, naming nobody. It now draws through the
// typed form's own echo (echoInRooms), with the words the draft was aimed with
// held from the menu's opening, as its targets are (Picker.Targets): the fleet
// moves, and a name resolved at ↵ could be somebody else's.

import (
	"cmp"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
)

// pickerAim is how main chat or a team's chat aimed a bare command, kept on the
// Picker. The zero value is a conversation's, which names its agent in its header.
type pickerAim struct {
	lead     string // the words before the command, as typed: `@thea `; "" when nobody was named
	to       string // the thread the typed form stamps its line with (roomRoute.sentTo)
	who      string // the one named, for the outside-the-channel notice; "" for @all
	messaged string // the agent the draft messaged alone (roomRoute.messaged)
}

// sentTo is the thread the room's own line is stamped with: the one a lone direct
// @name or @team addressed, else the sessions it reached (every agent, for @all or
// open mode), so an agent that appears afterwards does not show a line it never read.
func (r roomRoute) sentTo() string {
	return cmp.Or(r.thread(), joinIDs(r.Targets))
}

// aimed is a just-opened menu told how its draft was aimed: wire is the routed
// draft and body what is left of it once the mention is off.
func (a App) aimed(r roomRoute, wire, body string) App {
	if !a.picker.Open() {
		return a // too short a pane to draw it: nothing opened
	}
	aim := pickerAim{to: r.sentTo(), messaged: r.messaged(wire)}
	if lead, ok := strings.CutSuffix(strings.TrimSpace(wire), body); ok && strings.TrimSpace(lead) != "" {
		aim.lead = strings.TrimSpace(lead) + " "
	}
	if !r.Broadcast {
		aim.who = r.Resolved
	}
	a.picker.aim = aim
	return a
}

// echoInRooms draws the operator's own line in every chat: echo in the chat it was
// typed in, told in the others, stamped with the thread it was aimed at and the
// channel it was typed in (sentIn, read where it was typed: a line a chat held
// until claude read it is drawn later, with focus somewhere else). One place for
// the typed form, the pick and a held line's release.
func (a App) echoInRooms(echo, told core.Event, chat, to, sentIn string) App {
	return a.eachRoom(func(r Room) Room {
		if r.chat != chat {
			return r.appendUser(told, to, sentIn)
		}
		return r.appendUser(echo, to, sentIn)
	})
}

// echoPick draws what a pick sent and counts it as the typed form does: the agent
// it reached alone leads the @ menu, and a pick aimed outside the channel says
// where the replies show (after the echo, whose trim notice would replace it).
func (a App) echoPick(p Picker, text string) App {
	echo := core.Event{Kind: core.KindUserText, Text: p.aim.lead + text}
	a = a.echoInRooms(echo, echo, a.roomAt(a.focus).chat, p.aim.to, a.roomAt(a.focus).channel).withMessaged(p.aim.messaged)
	if p.aim.who != "" {
		a.noteOutside(p.aim.to, p.aim.who)
	}
	return a
}
