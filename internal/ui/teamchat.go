package ui

// A team chat is the group chat locked to one team: a pane in the grid beside the
// room, showing what the room shows under that team's channel (roomchannel.go)
// with a composer, a working line and a title of its own. It is a Room, not a
// second implementation of one: the same predicate decides what it draws, a lone
// @name narrows it within the team, and a plain line typed in it goes to the team.
//
// It is opened from a team's roster header, by every way an agent is (the drag,
// Shift-click, ⌃D ⌃Y ⌃B on the cursor, and /chat) through show, and closed by ⌃W.
// One per team; not restored, as no pane is (deferred.md).

import (
	"maps"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// teamChatPrefix heads a team chat's pane id. The grid is keyed on strings, a
// session id is a UUID and a team name is not allowed a colon, so no pane id
// is both.
const teamChatPrefix = "team:"

// noChatTeam is said when a team with nobody on the roster is asked for a chat.
const noChatTeam = "%s has no one on the roster: there is no chat to open"

// teamChatID is the pane id of a team's chat.
func teamChatID(team string) string { return teamChatPrefix + team }

// teamChatTeam is the team a pane id names, when it names a team chat.
func teamChatTeam(id string) (string, bool) { return strings.CutPrefix(id, teamChatPrefix) }

// chatTeam is the team of the group chat holding the keys, or "" in main chat, a
// conversation and the no-team chat, whose agents wear none.
func (a App) chatTeam() string {
	if team, chat := teamChatTeam(a.focus); chat && team != core.NoTeamName {
		return team
	}
	return ""
}

// pickedTeam is the team whose header the roster cursor is on: pickedHeader's, but
// never `all`, which is a channel and no team and has no chat to open.
func (a App) pickedTeam() (string, bool) {
	header, ok := a.pickedHeader()
	return header, ok && header != core.BroadcastName
}

// inRoom is whether the pane holding the keys is a group chat: the room, or a team's.
func (a App) inRoom() bool {
	_, chat := teamChatTeam(a.focus)
	return a.focus == "" || chat
}

// isRoom is whether a pane id names a group chat: the room, or a team chat that is open.
func (a App) isRoom(id string) bool {
	_, chat := a.teamChats[id]
	return id == "" || chat
}

// roomAt is the group chat a pane id names: the room for "", else that team's chat.
func (a App) roomAt(id string) Room {
	if id == "" {
		return a.room
	}
	return a.teamChats[id]
}

// withRoomAt writes a group chat back: the room for "", else that team's chat.
func (a App) withRoomAt(id string, r Room) App {
	if id == "" {
		a.room = r
		return a
	}
	return a.withChat(id, r)
}

// withChat holds a team chat, in a map of its own: the App is handed around by
// value, and a shared map makes a discarded App's chats keep changing.
func (a App) withChat(id string, r Room) App {
	next := make(map[string]Room, len(a.teamChats)+1)
	maps.Copy(next, a.teamChats)
	next[id] = r
	a.teamChats = next
	return a
}

// withoutChat lets a team chat go, and with it a selection or a click run anchored
// in it: neither may keep naming a pane that is no longer held.
func (a App) withoutChat(id string) App {
	next := make(map[string]Room, len(a.teamChats))
	maps.Copy(next, a.teamChats)
	delete(next, id)
	a.teamChats = next
	if a.sel.pane == id {
		a.sel, a.selecting = selection{}, false
	}
	if a.clicks.kept.pane == id {
		a.clicks.kept = selection{}
	}
	// What it held for claude has no pin to wait in: the chats that remain draw it.
	return a.releaseWhere(func(h heldLine) bool { return h.pane == id })
}

// seededChat is a new team chat: the room as it stands - its lines and its restored
// history, so nothing is asked for again - drawn through the team's channel, with
// a composer and a reading place of its own.
func (a App) seededChat(team, key string) Room {
	r := a.room
	r.chat, r.channel, r.channelKey = team, team, key
	r.composer = NewComposer()
	r.writing, r.menu, r.beat, r.bar, r.barFrom = "", "", "", "", barKey{}
	r.sel, r.csel = marked{}, marked{}
	r.focus, r.focusName, r.narrowed = "", "", r.narrowDefault
	r.expandAll, r.expanded, r.lineMoves, r.trimmed = false, nil, nil, 0
	r.catchup.cache, r.catchup.sent = newMarksCache(), sentCursor{} // its own measure and its own place
	return r.rederived()
}

// showChat puts a team's chat on screen where place says and gives it the keys,
// making it first. One per team: an open one is only focused, as Grid.OpenRight
// and Grid.Replace both refuse a pane the grid holds.
func (a App) showChat(team string, place func(Grid) Grid) App {
	id := teamChatID(team)
	if _, open := a.teamChats[id]; !open {
		key := a.fleet.channelKey(team)
		if key == "" {
			notice.Report(noChatTeam, channelNoun(team, agentPrefix))
			return a
		}
		a = a.withChat(id, a.seededChat(team, key))
	}
	before, drawn := a.grid, a.drawnIDs()
	a.grid = place(a.grid)
	a = a.droppedChats().droppedConversations(before, drawn)
	// No conversation is being read, as in the room: the fleet's focus is nobody's.
	a.fleet = a.fleet.Focus("")
	a.roster = Roster{Header: team}
	return a.withFocus(id).resizePanes().withRoomWorking().retarget()
}

// droppedChats lets go of every team chat the grid no longer holds: one a pane
// took the slot of is closed, as one closed by hand is, so what is held is what is
// on the grid.
func (a App) droppedChats() App {
	for id := range a.teamChats {
		if !a.grid.Has(id) {
			a = a.withoutChat(id)
		}
	}
	return a
}

// closeChat takes a team chat off screen and lets it go; reopening seeds a new one
// from the room, which holds every line. The keys go to whatever takes the space.
func (a App) closeChat(id string) App {
	next := a.grid.Neighbour(id)
	a.grid = a.grid.Close(id)
	a = a.withoutChat(id)
	a.fleet = a.fleet.Focus(fleetFocusOf(next))
	return a.withFocus(next).resizePanes().retarget()
}

// fleetFocusOf is the pane a fleet's read marks follow: a conversation's, never
// a group chat's.
func fleetFocusOf(pane string) string {
	if _, chat := teamChatTeam(pane); chat {
		return ""
	}
	return pane
}

// rechanneledChats follows each team chat's members on a fleet report. A team the
// roster no longer draws keeps its last members, and its history with them: the
// chat stays, and a send to it is refused (teamchatroute.go).
func (a App) rechanneledChats() App {
	for id, r := range a.teamChats {
		key := a.fleet.channelKey(r.chat)
		if key == "" || key == r.channelKey {
			continue
		}
		a = a.withChat(id, r.WithChannel(r.chat, key))
		if a.sel.pane == id && !a.sel.onScreen { // the re-draw renumbers the lines a selection is anchored to
			a.sel, a.selecting = selection{}, false
		}
	}
	return a
}
