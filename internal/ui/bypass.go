package ui

// Bypass permissions: the mode that asks nothing, reachable only for an
// agent the operator opted in (`wake new --bypass-permissions`, `/new
// --bypass-permissions`) and only through ⇧⇥ and a confirm. Plan mode, for such
// an agent, asks nothing before most edits or commands either (claude says so
// itself), so the step into it is behind the same confirm.
//
// The opt-in is the daemon's report (Agent.BypassAvailable); the mode is claude's
// receipt, like every other (mode.go). What lives here is the confirm that stands
// in front of those two ⇧⇥ positions, and what an agent in them looks like.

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
	// noAskCommand is the Picker word of the confirm. It is no slash command: the
	// confirm is opened by ⇧⇥ alone, and nothing typed reaches it.
	noAskCommand = "no-ask"

	// noAskNeverMind is the confirm's first row, where the cursor opens; the second
	// is the mode's own (confirmWords).
	noAskNeverMind = "Never mind"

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

	noAskNeverMindHint = "Nothing changes; %s%s keeps its permissions."
	noAskKeys          = cardMoveKeys + cardDot + escGlyph + " cancel"

	// noAskGone is said when the agent is no longer one the confirm may move: its
	// opt-in left the report, or it parked or ended while the confirm was open.
	noAskGone = "%s%s can no longer be moved to %q."
)

// confirmWords are one confirm's words. What bypass still leaves is claude's own
// list for it (its permission-modes and Agent SDK permissions pages): deny rules,
// ask rules and hooks hold - "a hook deny applies even in bypassPermissions" - and
// a critical deletion still asks. What plan leaves is claude's own note for a
// session started allowing bypass.
//
// shortAsk is the question for a pane too short for the long one: the question
// shortens before anything the keys act on is cut.
type confirmWords struct{ title, ask, shortAsk, option, hint string }

var noAskWords = map[string]confirmWords{
	core.PermissionModeBypass: {
		title:    "bypass %s%s",
		ask:      "Bypass all permission checks for %s%s?",
		shortAsk: "Bypass all permission checks for %s%s?",
		option:   "Bypass permissions",
		hint:     "It will run every tool without asking. Deny rules, ask rules, hooks and critical deletes still apply.",
	},
	core.PermissionModePlan: {
		title:    "plan %s%s",
		ask:      "%s%s was started allowing bypass, so plan mode won't ask before most edits or commands. Move it into plan mode?",
		shortAsk: "Plan mode won't ask for %s%s. Move it there?",
		option:   "Plan mode",
		hint:     "Most edits and commands will run without asking until it leaves plan mode.",
	},
}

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

// confirmNoAsk opens the confirm for one agent and the mode it would move to,
// held by id: the fleet moves, and a confirm that re-resolved its target would
// move an agent nobody chose.
func (a App) confirmNoAsk(id, mode string) App {
	a = a.closeMenus()
	a.picker = Picker{
		Word: noAskCommand, Mode: mode, Targets: []string{id}, Names: []string{a.agentName(id)},
		Options: []string{noAskNeverMind, noAskWords[mode].option},
	}
	return a
}

// noAskChosen is ↵ on the confirm's second row. It asks again at the door, so a
// report that took the opt-in away, or an agent that parked, between the open and
// the ↵ writes nothing - and it writes only a mode that asks nothing for this
// agent, whatever built the confirm. The mode still moves on the receipt, never
// here.
func (a App) noAskChosen(p Picker) (App, tea.Cmd) {
	if len(p.Targets) != 1 {
		return a, nil
	}
	id := p.Targets[0]
	ag, ok := a.fleet.Agent(id)
	if !ok || !wontAsk(ag, p.Mode) || !ag.BypassAvailable || a.endedAgent(id) || a.parkedAgent(id) {
		notice.Report(noAskGone, agentPrefix, a.agentName(id), noAskWords[p.Mode].option)
		return a, nil
	}
	if a.askOutstanding(id) {
		notice.Report(modeWouldRaceAnAsk, agentPrefix, a.agentName(id))
		return a, nil
	}
	return a.asked(id, p.Mode), a.write(modeFailed, rpc.Frame{Kind: rpc.FrameMode, SessionID: id, Mode: p.Mode})
}

// askOutstanding is whether this agent is stopped on a permission request: the
// report says it is blocked, or a card this window holds does. The card arrives
// with the ask and the report a moment later, and a confirm must not be offered,
// or confirmed, in between.
func (a App) askOutstanding(id string) bool {
	_, carded := a.cardOf(id)
	return carded || a.blockedAgent(id)
}

// stepNeedsConfirm is whether ⇧⇥ into this mode is behind the confirm for this
// agent: bypass, and plan for an agent the operator opted in. (Only an opted-in
// agent's cycle holds bypass at all, and the door asks again about the opt-in.)
func (a App) stepNeedsConfirm(id, mode string) bool {
	ag, ok := a.fleet.Agent(id)
	return ok && wontAsk(ag, mode)
}

// noAskView draws the confirm as the team-quit confirm is drawn: a card's frame,
// a question naming the agent and the mode, the two rows, and the cursored row's
// description.
//
// The fullest form the pane has room for: with the description slot, or when the
// pane is too short for it, the question and the two rows alone, so the rows the
// keys act on and the key line stay on screen.
func (p Picker) noAskView(width int) string {
	var card string
	for tier := range 3 {
		card = p.noAskCard(width, tier)
		if p.room == 0 || lipgloss.Height(card) <= p.room {
			break
		}
	}
	return card
}

// noAskCard is the confirm at one tier: whole, without the description slot, or
// without the slot and with the short question.
func (p Picker) noAskCard(width, tier int) string {
	slot := tier == 0
	name := ""
	if len(p.Names) > 0 {
		name = p.Names[0]
	}
	words := noAskWords[p.Mode]
	return cardFrame(width, cardLead+fmt.Sprintf(words.title, agentPrefix, name),
		func(inner int) string {
			ask := words.ask
			if tier == 2 {
				ask = words.shortAsk
			}
			rows := []string{questionText(fmt.Sprintf(ask, agentPrefix, name), inner)}
			if slot {
				rows = append(rows, "")
			}
			for i, option := range p.Options {
				rows = append(rows, optionRow(option, inner, i == p.Cursor, false, AccentStyle))
			}
			if slot {
				// The quit confirm's fixed slot: held to the tallest description, so a ↓
				// changes its words and moves nothing else.
				details := []string{fmt.Sprintf(noAskNeverMindHint, agentPrefix, name), words.hint}
				rows = append(rows, "", quitSlot(details, p.Cursor, inner))
			}
			return strings.Join(rows, "\n")
		},
		func(room int) string {
			if ansi.StringWidth(noAskKeys) <= room {
				return noAskKeys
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
	if segment != "" && wontAsk(a, mode) { // an empty one is no segment: styled, it is escape codes and a separator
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

// noAskStale closes the confirm when what made it safe is gone: the agent it
// names parked, ended, was stopped on an ask, or no longer reports the opt-in. A
// confirm that outlived a card would be drawn again, cursor still on its mode, once
// the card was answered.
func (a App) noAskStale() App {
	if a.picker.Word != noAskCommand {
		return a
	}
	if len(a.picker.Targets) != 1 {
		return a.closePicker()
	}
	id := a.picker.Targets[0]
	if !a.bypassAvailable(id) || a.endedAgent(id) || a.parkedAgent(id) || a.askOutstanding(id) {
		return a.closePicker()
	}
	return a
}
