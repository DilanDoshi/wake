package ui

// How a draft typed in a team chat is routed: a plain line is the team's, exactly
// as `@team <line>` is in the room, and everything else - a mention, a slash
// command, a bang - keeps its own addressee. The router is still the one
// (App.route); this only says what is handed to it.

import (
	"strings"
	"unicode"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// teamChatEmpty is what a team chat says to a plain line when nobody on its team is
// running. The router would pass the line on to the manager (a team with no live
// member is no route), so the chat refuses it first and keeps the draft.
const teamChatEmpty = "no one on @%s is running · %s %s wakes them"

// noTeamChatEmpty is the same refusal in the no-team chat: `/resume none` wakes no one, and
// the manager, which the box shows, is reached by its own name.
const noTeamChatEmpty = "no agent without a team is running · " + resumeVerb + " <name> wakes one"

// noTeamChatManager is said after it while a manager is running, which the box shows
// but a plain line never reaches.
const noTeamChatManager = " · " + agentPrefix + core.ManagerName + " reaches the manager"

// reportEmptyChat says a plain line was refused for want of a live member.
func (a App) reportEmptyChat(team string) {
	switch {
	case team != core.NoTeamName:
		notice.Report(teamChatEmpty, team, resumeVerb, team)
	case a.service().ID != "":
		notice.Report("%s%s", noTeamChatEmpty, noTeamChatManager)
	default:
		notice.Report("%s", noTeamChatEmpty)
	}
}

// teamDraft is wire as routed in a team's chat: `@team ` ahead of a plain line - an
// image alone included - and wire as it is for a room (team ""), a mention, a
// command or a bang.
func teamDraft(team, wire string) string {
	body := strings.TrimLeftFunc(wire, unicode.IsSpace)
	if team == "" || body != "" && strings.ContainsRune("@/!", rune(body[0])) {
		return wire
	}
	return agentPrefix + team + " " + wire
}

// namesTeam is whether a draft's leading mention is the team and what follows it is
// words: `@backend ship it`, not `@backend /park` or `@backend !ls`, which have verbs
// of their own for a team nobody is running on.
func namesTeam(team, wire string) bool {
	fields := strings.Fields(wire)
	if len(fields) < 2 || !strings.EqualFold(fields[0], agentPrefix+team) {
		return false
	}
	return !strings.ContainsRune("/!", rune(fields[1][0]))
}

// teamLineOf is how a draft typed in a team's chat is routed, and whether it is
// words for the team with nobody running on it to receive them - a plain line, or
// the team's own name before words.
func (a App) teamLineOf(team, wire string) (routed string, empty bool) {
	routed = teamDraft(team, wire)
	forTeam := routed != wire || team != "" && namesTeam(team, wire)
	return routed, forTeam && len(a.teamLive(team)) == 0
}
