package ui

// Channels: a team picked by its roster header is main chat's base, so the
// room shows that team's thread - what a lone @team narrows to - until the
// operator picks `all` or another team. A lone @name or @team still narrows,
// within it: a line draws when both keys admit it, through the one predicate
// (focusAdmits), so `all`, whose key is empty, is the room as it always was.
//
// The pick is per window and in memory, as the composer's target is: a reattach
// opens on all. Its members are the agents the roster draws under the header -
// parked ones included, since the header still is - and its key follows them on
// every report; a team left with no header returns the window to all. The
// manager has a seat in every channel (the owner, 2026-10-24; spec §12): its
// prose and the turns you sent it - an unaddressed draft is its - draw in each.
// What it sent an agent does not: that is in the channel only when a member read
// it (the owner, 2026-12-28; channelAdmits).

import (
	"maps"
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// channelGone is what main chat says when the team it showed has left the roster.
const channelGone = "%s has no one on the roster now - main chat shows everyone"

// outsideChannel is said when the operator's own send is aimed outside the channel
// this window shows: it draws here, its replies only in their own thread. The
// second word is the pane's own name (Room.name), as it reads on its edge.
const outsideChannel = "%s is outside %s: replies show under all"

// roomFilter is what the room draws through, the channel's key and the effective
// focus, as one comparable value. admits reads the channel's name too, which a key
// stands for: teams are disjoint, so the two never change apart.
type roomFilter struct{ channel, focus string }

func (r Room) filter() roomFilter { return roomFilter{r.channelKey, r.effectiveFocus()} }

// admits is whether a line draws: it is in the channel's thread, or is the
// operator's own line typed in this channel, and, within it, the focus's. An
// empty key admits everything.
func (r Room) admits(l roomLine) bool {
	// typedIn holds the operator's own lines typed in a channel; all ("") admits anyway.
	inChannel := r.typedIn[l.id] == r.channel || r.channelAdmits(l)
	return inChannel && focusAdmits(l, r.effectiveFocus())
}

// channelAdmits is whether a line is in the channel's thread: focusAdmits over its
// key, whose last seat is the manager's. A message the manager sent is the one
// line that seat does not carry in, since the manager is its sender and not who
// read it: it is in when the agent it reached is in the key.
func (r Room) channelAdmits(l roomLine) bool {
	if isManagerLine(l) {
		return r.channelKey == "" || addressedTo(r.channelKey, l.ev.SessionID)
	}
	return focusAdmits(l, r.channelKey)
}

// appendUser draws the operator's own room echo, stamped with the thread it was
// addressed to (the sessions it reached, for a broadcast) and the channel it was
// typed in. Only this
// path carries either - an agent's own lines are told apart by session id. The
// channel is kept beside the lines (Room.typedIn), not on them, because the
// cap's worth of lines prices every byte a line carries; copied on write, pruned with
// the expand set.
func (r Room) appendUser(ev core.Event, to, sentIn string) Room {
	line := roomLine{ev: ev, to: to}
	if sentIn == "" {
		return r.appendLine(line)
	}
	// Stamped under the id appendLine is about to give it, so admits reads the
	// stamp as the line is drawn; a line that draws nothing spends no id or stamp.
	line.id = r.nextLineID + 1
	stamped := r
	stamped.typedIn = make(map[uint64]string, len(r.typedIn)+1)
	maps.Copy(stamped.typedIn, r.typedIn)
	stamped.typedIn[line.id] = sentIn
	if next := stamped.appendLine(line); next.nextLineID != r.nextLineID {
		return next
	}
	return r
}

// noteOutside says where the replies go when the operator's own line, addressed
// to `to` and aimed at who, is outside the channel it is typed in: its stamp draws
// it here, but the channel's thread holds none of the answers.
func (a App) noteOutside(to, who string) {
	room := a.roomAt(a.focus) // the room it is typed in: a team chat's channel is its team's
	line := roomLine{ev: core.Event{Kind: core.KindUserText}, to: to}
	if !focusAdmits(line, room.channelKey) { // all's key is "", which admits every line
		notice.Report(outsideChannel, agentPrefix+who, room.name())
	}
}

// WithChannel makes a team's thread the room's base, or all again for "". A new
// channel reads its newest line, a focus change's rule; the same channel whose
// members changed keeps the reader's place, as a standing @team does. The caller
// clears a room selection on a change.
func (r Room) WithChannel(name, key string) Room {
	old := r
	r.channel, r.channelKey = name, key
	if name != "" && name == old.channel && key != old.channelKey {
		return r.refiltered(old)
	}
	return r.rerenderOnFocusChange(old.filter())
}

// channelLabel is how a channel is named to the operator: a team by its name, the
// reserved word `none` by the label of the box it stands for.
func channelLabel(channel string) string {
	if channel == core.NoTeamName {
		return unteamedLabel
	}
	return channel
}

// channelNoun names a channel in a sentence: a team as prefix and its name, the
// no-team box as itself.
func channelNoun(channel, prefix string) string {
	if channel == core.NoTeamName {
		return "the " + unteamedLabel + " box"
	}
	return prefix + channel
}

// channelKey is a team's thread as the roster draws it: the members under its
// header, parked ones included, and the manager's seat; "" when no header is
// drawn for it. `none` is the box of the agents with no team, the top block, which
// sections lists even when nobody is in it and the roster then draws no header for.
func (f Fleet) channelKey(team string) string {
	for _, s := range f.sections(f.OnRoster()) {
		if team == "" || boxChannel(s.Team) != team || len(s.Agents) == 0 {
			continue
		}
		ids := make([]string, 0, len(s.Agents)+1)
		for _, a := range s.Agents {
			ids = append(ids, a.ID)
		}
		if m, ok := f.manager(); ok && !slices.Contains(ids, m.ID) {
			ids = append(ids, m.ID)
		}
		return joinIDs(ids)
	}
	return ""
}

// selectChannel shows a header's channel in the room - a team's, or every
// agent's for all - and gives the room the keys, as picking an agent gives them
// to its conversation, and as ⇧← does: the fleet's focus with them, so the
// conversation they left counts unread again. A team that has left the roster
// picks nothing.
func (a App) selectChannel(header string) App {
	team := header
	if header == core.BroadcastName {
		team = ""
	}
	key := a.fleet.channelKey(team)
	if team != "" && key == "" {
		return a
	}
	prev := a.room.filter()
	a.room = a.room.WithChannel(team, key)
	a.roster = Roster{Header: header}
	a.fleet = a.fleet.Focus("")
	return a.clearedSelOnFocusChange(prev).withRoomWorking().refocus("")
}

// rechanneled follows the channel's members on a fleet report, and returns the
// window to all, saying so, when its team has no header left.
func (a App) rechanneled() App {
	if a.room.channel == "" {
		return a
	}
	prev := a.room.filter()
	name, key := a.room.channel, a.fleet.channelKey(a.room.channel)
	if key == "" {
		notice.Report(channelGone, channelNoun(name, ""))
		name = ""
	}
	a.room = a.room.WithChannel(name, key)
	return a.clearedSelOnFocusChange(prev)
}

// pickedHeader is the channel header the cursor is on, while the sidebar drawing
// it is shown - pickedAgent's rule, for ↵.
func (a App) pickedHeader() (string, bool) {
	if !a.layout.ShowRoster || a.roster.Header == "" || a.rosterPickHidden() {
		return "", false
	}
	return a.roster.Header, true
}

// withRoomWorking keeps each group chat's stored working line in step with the
// fleet, so the stored layout is the drawn one: a room stored without the line
// roomFor draws was two rows taller than the room on screen, and a wheel notch
// measured on it moved the room five rows. Re-laid only when the line comes or goes.
func (a App) withRoomWorking() App {
	a.room = a.workingLaidOut(a.room)
	for id, chat := range a.teamChats {
		a = a.withChat(id, a.workingLaidOut(chat))
	}
	return a
}

// workingLaidOut is one group chat with the working line the fleet gives it, laid
// out again only when that line comes or goes.
func (a App) workingLaidOut(room Room) Room {
	r := room.WithWorking(a.working(room), a.retrying)
	if (r.beat == "") == (room.beat == "") {
		return room
	}
	if r.width > 0 && r.height > 0 {
		r = r.laidOut(r.width, r.height)
	}
	return r
}

// working is who a group chat's working line may name: the channel's thread, or
// the fleet under all. A focus within the channel does not narrow it.
func (a App) working(room Room) []Agent {
	agents := a.fleet.OnRoster()
	if key := room.channelKey; key != "" {
		agents = slices.DeleteFunc(agents, func(ag Agent) bool { return !addressedTo(key, ag.ID) })
	}
	return agents
}
