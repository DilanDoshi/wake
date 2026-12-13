package ui

// How a draft typed in a team chat is routed: a plain line is the team's, exactly
// as `@team <line>` is in the room, and everything else - a mention, a slash
// command, a bang - keeps its own addressee. The router is still the one
// (App.route); this only says what is handed to it.

import (
	"strings"
	"unicode"
)

// teamChatEmpty is what a team chat says to a plain line when nobody on its team is
// running. The router would pass the line on to the manager (a team with no live
// member is no route), so the chat refuses it first and keeps the draft.
const teamChatEmpty = "no one on @%s is running · %s %s wakes them"

// teamDraft is wire as routed in a team's chat: `@team ` ahead of a plain line,
// and wire as it is for a room (team ""), a mention, a command or a bang.
func teamDraft(team, wire string) string {
	body := strings.TrimLeftFunc(wire, unicode.IsSpace)
	if team == "" || body == "" || strings.ContainsRune("@/!", rune(body[0])) {
		return wire
	}
	return agentPrefix + team + " " + wire
}

// teamLineOf is how a draft typed in a team's chat is routed, and whether that is
// a line for the team with nobody running on it to receive it.
func (a App) teamLineOf(team, wire string) (routed string, empty bool) {
	routed = teamDraft(team, wire)
	return routed, routed != wire && len(a.teamLive(team)) == 0
}
