package ui

// `/team` — the teams an agent is grouped under, from the outside. colorAgent's
// shape exactly: the same `[@who] <value>` grammar through displayTarget, and
// one frame its caller has resolved. An agent can be on several teams (owner's
// 2026-12-08 ask): `/team <name>` adds one and keeps the others, `/team leave
// <name>` takes it off one, `/team none` off every one.
//
// The tag is not validated here. rpc.NormalizeTeam is the one fence and the
// daemon owns it, so the client sends what was typed - `none` included, which
// the daemon reads as clear - with only its spaces hyphenated, /name's fold, so
// `/team front end` asks for `front-end`. A bad tag comes back as the daemon's
// own refusal. A copy of that check here would be the parallel implementation this
// project forbids, stale the day the fence moves.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// teamFailed names the write that could not happen, so the notice row says
	// which command was typed rather than only what the socket said about it.
	teamFailed = "assigning that agent to a team"

	// teamAsked is said on the keypress, colorAsked's reason: the daemon may
	// refuse - the session is parked, the tag is not one token - and the operator
	// should know the command was read either way. It does not echo the value,
	// because the daemon is what decides the stored tag.
	teamAsked = "assigning %s%s to a team…"

	// teamLeaveFailed and teamLeaveAsked are teamFailed's and teamAsked's for the
	// write that takes an agent off one team.
	teamLeaveFailed = "taking that agent off a team"
	teamLeaveAsked  = "taking %s%s off a team…"
)

// teamAgent sets which team one agent is grouped under.
func (a App) teamAgent(arg string) (App, tea.Cmd) {
	agent, team, ok := a.displayTarget(arg, teamUsage, noTeamTarget)
	if !ok {
		return a, nil
	}
	if leaving, named := teamLeaveArg(team); leaving {
		if named == "" { // the draft stays, so the missing name can be typed
			notice.Report("%s", teamLeaveUsage)
			return a, nil
		}
		a = a.clearDraft()
		notice.Report(teamLeaveAsked, agentPrefix, agent.Name)
		return a, a.write(teamLeaveFailed, rpc.Frame{Kind: rpc.FrameTeamLeave, SessionID: agent.ID, Text: rpc.HyphenateName(named)})
	}
	a = a.clearDraft()
	notice.Report(teamAsked, agentPrefix, agent.Name)
	return a, a.write(teamFailed, rpc.Frame{Kind: rpc.FrameTeam, SessionID: agent.ID, Text: rpc.HyphenateName(team)})
}

// teamLeaveArg is whether a /team argument opens with the word leave, and what
// follows it. The word is read before the spaces are hyphenated, split on the same
// spaces HyphenateName reads (a no-break space is one), and only as a whole word,
// so `leave-x` is a team's name, never a leave.
func teamLeaveArg(arg string) (leaving bool, named string) {
	words := strings.Fields(arg)
	if len(words) == 0 || !strings.EqualFold(words[0], rpc.TeamLeave) {
		return false, ""
	}
	return true, strings.Join(words[1:], " ")
}

// teamUsage names the shape rather than a set, because a team is operator-named
// and open, not a closed vocabulary like colour. noTeamTarget is noColorTarget's:
// the room does not guess a target.
var (
	teamUsage = teamVerb + " <name> adds a team (an agent can be on several), " + teamVerb + " " + rpc.TeamLeave +
		" <name> leaves one, " + teamVerb + " " + rpc.TeamNone + " leaves every one; " + teamVerb + " " + agentPrefix +
		"<who> ... aims any of them at another agent"
	teamLeaveUsage = teamVerb + " " + rpc.TeamLeave + " <name> takes the agent off one team, " + teamVerb + " " + rpc.TeamNone +
		" off every one"
	noTeamTarget = "which one? " + teamUsage
)
