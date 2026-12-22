package ui

// Bypass permissions: the one mode that asks nothing, reachable only for an
// agent the operator opted in (`wake new --bypass-permissions`, `/new
// --bypass-permissions`) and only through ⇧⇥ and a confirm.
//
// The opt-in is the daemon's report (Agent.BypassAvailable); the mode is claude's
// receipt, like every other (mode.go). What lives here is the confirm that stands
// in front of the ⇧⇥ position, and what an agent in bypass looks like.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// bypassCommand is the Picker word of the confirm. It is no slash command: the
	// confirm is opened by ⇧⇥ alone, and nothing typed reaches it.
	bypassCommand = "bypass"

	// The confirm's two rows, the cursor opening on the first.
	bypassNeverMind     = "Never mind"
	bypassConfirmOption = "Bypass permissions"

	// bypassWord is how the status bar says the mode: claude's long word is the
	// wire's, and the roster and tiles say it with the marker.
	bypassWord = "bypass"

	// planWontAsk is plan as the bar spells it for an agent started allowing bypass.
	planWontAsk = "plan (won't ask)"

	// bypassGlyph marks an agent in bypass wherever the roster and the board
	// draw one, plain like the goal and loop markers beside it (the status bar is
	// the warning colour). After the name: always on while the mode holds, so it
	// outranks the token figure.
	bypassGlyph = "‼"

	// The confirm's words. What bypass still leaves is claude's own list for it
	// (its permission-modes and Agent SDK permissions pages): deny rules, ask rules
	// and hooks hold - "a hook deny applies even in bypassPermissions" - and a
	// critical deletion still asks.
	bypassConfirmTitle  = "bypass %s%s"
	bypassConfirmAsk    = "Bypass all permission checks for %s%s?"
	bypassNeverMindHint = "Nothing changes; %s%s keeps its permissions."
	bypassConfirmHint   = "It will run every tool without asking. Deny rules, ask rules, hooks and critical deletes still apply."
	bypassConfirmKeys   = cardMoveKeys + cardDot + escGlyph + " cancel"

	// bypassGone is said when the agent is no longer one the confirm may move: its
	// opt-in left the report, or it parked or ended while the confirm was open.
	bypassGone = "%s%s can no longer be moved into bypass permissions."

	// planUnderBypass is said when an agent started allowing bypass enters plan.
	// Claude says it too, on its own screen: in such a session plan mode does not
	// ask before most edits or commands.
	planUnderBypass = "%s%s is in plan mode, but it was started allowing bypass, so plan mode won't ask before most edits or commands."
)

// bypassAvailable is whether the daemon reports this agent as started allowing
// bypass. Off the fleet and never off a belief of this window's: it is the one
// fact the cycle and the confirm both rest on.
func (a App) bypassAvailable(id string) bool {
	ag, ok := a.fleet.Agent(id)
	return ok && ag.BypassAvailable
}

// markable is whether a row in this state may wear the bypass marker: a parked or
// ended agent has no process, and the one a wake starts is in auto. Its belief is
// kept for the notice a wake says (modeReverted), not drawn.
func markable(state string) bool { return state != rpc.StateParked && state != rpc.StateEnded }

// inBypass is whether this client believes the agent is in bypass: the receipt's
// word, via modeOf.
func (a App) inBypass(id string) bool { return a.modeOf(id) == core.PermissionModeBypass }

// confirmBypass opens the confirm for one agent, held by id: the fleet moves, and
// a confirm that re-resolved its target would move an agent nobody chose.
func (a App) confirmBypass(id string) App {
	a.picker = Picker{
		Word: bypassCommand, Targets: []string{id}, Names: []string{a.agentName(id)},
		Options: []string{bypassNeverMind, bypassConfirmOption},
	}
	return a
}

// bypassChosen is ↵ on the confirm's second row. It asks again at the door, so a
// report that took the opt-in away, or an agent that parked, between the open and
// the ↵ writes nothing. The mode still moves on the receipt, never here.
func (a App) bypassChosen(p Picker) (App, tea.Cmd) {
	if len(p.Targets) != 1 {
		return a, nil
	}
	id := p.Targets[0]
	if !a.bypassAvailable(id) || a.endedAgent(id) || a.parkedAgent(id) {
		notice.Report(bypassGone, agentPrefix, a.agentName(id))
		return a, nil
	}
	if a.blockedAgent(id) {
		notice.Report(modeWouldRaceAnAsk, agentPrefix, a.agentName(id))
		return a, nil
	}
	return a.asked(id, core.PermissionModeBypass), a.write(modeFailed, rpc.Frame{Kind: rpc.FrameMode, SessionID: id, Mode: core.PermissionModeBypass})
}

// bypassView draws the confirm as the team-quit confirm is drawn: a card's frame,
// a question naming the agent, the two rows, and the cursored row's description.
//
// The fullest form the pane has room for: with the description slot, or when the
// pane is too short for it, the question and the two rows alone, so the rows the
// keys act on and the key line stay on screen.
func (p Picker) bypassView(width int) string {
	card := p.bypassCard(width, true)
	if p.room != 0 && lipgloss.Height(card) > p.room {
		card = p.bypassCard(width, false)
	}
	return card
}

func (p Picker) bypassCard(width int, slot bool) string {
	name := ""
	if len(p.Names) > 0 {
		name = p.Names[0]
	}
	return cardFrame(width, cardLead+fmt.Sprintf(bypassConfirmTitle, agentPrefix, name),
		func(inner int) string {
			rows := []string{questionText(fmt.Sprintf(bypassConfirmAsk, agentPrefix, name), inner)}
			if slot {
				rows = append(rows, "")
			}
			for i, option := range p.Options {
				rows = append(rows, optionRow(option, inner, i == p.Cursor, false, AccentStyle))
			}
			if slot {
				hint := fmt.Sprintf(bypassNeverMindHint, agentPrefix, name)
				if p.Cursor == 1 {
					hint = bypassConfirmHint
				}
				rows = append(rows, "", detailBlock(hint, inner))
			}
			return strings.Join(rows, "\n")
		},
		func(room int) string {
			if ansi.StringWidth(bypassConfirmKeys) <= room {
				return bypassConfirmKeys
			}
			return cardMoveKeys
		})
}

// wontAsk is whether this mode, for this agent, asks nothing: bypass, and plan for
// an agent started allowing bypass, where claude itself says plan mode "won't ask
// before most edits or commands".
func wontAsk(a Agent, mode string) bool {
	return mode == core.PermissionModeBypass || (mode == core.PermissionModePlan && a.BypassAvailable)
}

// styledMode is the status bar's mode segment: a mode that asks nothing in the
// warning colour, every other as it was. Applied after oneRow, which would turn
// the escape into a space.
func styledMode(a Agent, mode, segment string) string {
	if wontAsk(a, mode) {
		return warnStyle.Render(segment)
	}
	return segment
}

// modeWord is the mode as the status bar spells it.
func modeWord(a Agent, mode string) string {
	switch {
	case mode == core.PermissionModeBypass:
		return bypassWord
	case wontAsk(a, mode):
		return planWontAsk
	}
	return mode
}

// modesFromReport gives an agent the mode the daemon last saw it in when this
// window has no belief about it - a window that attached late, or lost frames and
// dropped what it believed (forgotModes). It never replaces a belief: a receipt or
// an init this window heard is at least as fresh as a report built a moment ago,
// and a report built before a receipt can arrive after it.
func (a App) modesFromReport(st *rpc.Status) App {
	for _, s := range st.Sessions {
		if s.PermissionMode == "" { // the daemon reports none for a parked or ended agent
			continue
		}
		if _, held := a.modes[s.ID]; !held {
			a = a.notedMode(s.ID, s.PermissionMode)
		}
	}
	return a
}

// bypassStale closes the confirm when what made it safe is gone: the agent it
// names parked, ended, was stopped on an ask, or no longer reports the opt-in. A
// confirm that outlived a card would be drawn again, cursor still on Bypass, once
// the card was answered.
func (a App) bypassStale() App {
	if a.picker.Word != bypassCommand {
		return a
	}
	if len(a.picker.Targets) != 1 {
		return a.closePicker()
	}
	id := a.picker.Targets[0]
	if !a.bypassAvailable(id) || a.endedAgent(id) || a.parkedAgent(id) || a.blockedAgent(id) {
		return a.closePicker()
	}
	return a
}

// planWarned says plan mode will not ask, for an agent started allowing bypass.
func (a App) planWarned(sessionID, mode string) {
	if mode == core.PermissionModePlan && a.bypassAvailable(sessionID) && a.modeOf(sessionID) != mode {
		notice.Report(planUnderBypass, agentPrefix, a.agentName(sessionID))
	}
}
