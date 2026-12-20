package ui

// `/pause`: esc for one agent or a whole team (owner's 2026-12-19 ask;
// decisions.md).
//
// It writes the interrupt esc writes, one per agent that is mid-turn, and nothing
// else: the agent stays live and idle, and what is queued behind its turn stays
// queued. A member waiting on the operator is left alone, since the interrupt
// would take its ask down as though it had been answered no. No confirm: it is as
// cheap to undo as esc. The members and the resolution are teamverbs.go's.

import (
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	pauseUsage = pauseVerb + " stops the turn of the conversation you are in, or " + pauseVerb + " " + agentPrefix +
		"<who> that agent's, or of every mid-turn agent of that team"
	noPauseCommandTarget = "which one? " + pauseUsage

	// The main chat's one line. waitingCount follows a team's, naming how many it
	// left alone for an ask.
	pausedOne    = "paused %s%s"
	pausedTeam   = "paused %d of %s%s (%s)"
	pausedNone   = "no agent of %s%s is mid-turn"
	waitingCount = " · %d waiting on you, left alone"
	waitingAlone = "%s%s is waiting on you, left alone"
	noTurnToStop = "%s%s has no turn running"
	parkedNoTurn = "%s%s is parked - there is no turn to pause"
	endedNoTurn  = "%s%s has ended - there is no turn to pause"
)

// noticePaused is main chat's record of a /pause. UI-only, like noticeTakenBack.
const noticePaused core.Notice = "paused"

// pauseAgent is /pause: bare, what esc would stop; `@who`, that agent or team.
func (a App) pauseAgent(arg string) (App, tea.Cmd) {
	fields := strings.Fields(arg)
	if len(fields) == 0 {
		id, ok := a.interruptTarget()
		agent, known := a.fleet.Agent(id)
		if !ok || !known {
			notice.Report("%s", a.unseenOr(noPauseCommandTarget))
			return a, nil
		}
		return a.pauseOne(agent)
	}
	target, ok := a.aimAt(fields, pauseUsage)
	switch {
	case !ok:
		return a, nil
	case target.team == "":
		return a.pauseOne(target.agent)
	case len(target.members) == 0:
		a.sayAtRest(target.team)
		return a, nil
	}
	return a.pauseTeam(target.team, target.members)
}

// mentionedPause is `@who /pause`, folded into `/pause @who` for any who - the
// manager, a parked or ended agent, `@all`, a word nobody answers to - so it is
// done or refused as that is, and never sent as text: claude has no /pause to
// read, and the manager holds an interrupt tool.
func (a App) mentionedPause(wire string) (App, tea.Cmd, bool) {
	// Any space ends the mention, a newline too, as core.Resolve splits it.
	body := strings.TrimSpace(wire)
	at := strings.IndexFunc(body, unicode.IsSpace)
	if at < 0 {
		return a, nil, false
	}
	who, mention := strings.CutPrefix(body[:at], agentPrefix)
	rest := strings.Join(strings.Fields(body[at:]), " ")
	if word, ok := leadingRoomTargetCommand(rest); !mention || !ok || word != pauseCommand {
		return a, nil, false
	}
	return a.mentionCommand(who, rest)
}

// waiting is whether an agent is stopped on an ask. Its own state says so, and so
// does the fleet's ask set, which hears the ask before the report does; neither
// depends on a pane being open on the agent.
func (a App) waiting(id string) bool {
	_, asked := a.cards.For(id)
	return asked || a.blockedAgent(id)
}

// midTurn is whether there is a turn here for an interrupt to stop: one the
// daemon reports, or a message this window has just written, which the report
// lags (queue.go's "busy, deterministically"). Blocked is a turn too, so ask
// waiting first.
func (a App) midTurn(id string) bool {
	agent, ok := a.fleet.Agent(id)
	return ok && (turnInFlight(agent.State) || len(a.inflight[id]) > 0)
}

// pauseOne pauses the one agent named.
func (a App) pauseOne(agent Agent) (App, tea.Cmd) {
	id := agent.ID
	switch {
	case a.parkedAgent(id):
		notice.Report(parkedNoTurn, agentPrefix, agent.Name)
		return a, nil
	case a.endedAgent(id):
		notice.Report(endedNoTurn, agentPrefix, agent.Name)
		return a, nil
	case a.waiting(id):
		return a.pause(fmt.Sprintf(waitingAlone, agentPrefix, agent.Name), []string{id}, nil)
	case !a.midTurn(id):
		return a.pause(fmt.Sprintf(noTurnToStop, agentPrefix, agent.Name), []string{id}, nil)
	}
	return a.pause(fmt.Sprintf(pausedOne, agentPrefix, agent.Name), []string{id}, []string{id})
}

// pauseTeam pauses the members with a turn to stop, naming them and counting the
// ones it left for an ask.
func (a App) pauseTeam(team string, members []core.Addressee) (App, tea.Cmd) {
	var about, stop, names []string
	waiting := 0
	for _, m := range members {
		about = append(about, m.ID)
		switch {
		case a.waiting(m.ID):
			waiting++
		case a.midTurn(m.ID):
			stop, names = append(stop, m.ID), append(names, m.Name)
		}
	}
	line := fmt.Sprintf(pausedNone, agentPrefix, team)
	if len(stop) > 0 {
		line = fmt.Sprintf(pausedTeam, len(stop), agentPrefix, team, strings.Join(names, ", "))
	}
	if waiting > 0 {
		line += fmt.Sprintf(waitingCount, waiting)
	}
	return a.pause(line, about, stop)
}

// pause says line and interrupts stop, in one write.
func (a App) pause(line string, about, stop []string) (App, tea.Cmd) {
	frames := make([]rpc.Frame, 0, len(stop))
	for _, id := range stop {
		frames = append(frames, rpc.Frame{Kind: rpc.FrameInterrupt, SessionID: id})
	}
	a = a.clearDraft().sayPaused(line, about)
	return a, a.write(interruptFailed, frames...)
}

// sayPaused puts the line in every group chat that holds one of about's threads,
// and in the chat it was typed in. Where the line would not be seen - typed in a
// conversation, or with the chat scrolled back - it is a notice as well.
func (a App) sayPaused(line string, about []string) App {
	if !a.inRoom() || !a.roomAt(a.focus).tr.atBottom() {
		notice.Report("%s", line)
	}
	ev := core.Event{Kind: core.KindSystem, Notice: noticePaused, Text: line}
	to, typedIn := joinIDs(about), a.roomAt(a.focus).channel
	return a.eachRoom(func(r Room) Room { return r.appendUser(ev, to, typedIn) })
}
