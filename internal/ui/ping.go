package ui

// A ping (the owner's 2026-12-23 trial): one signal through the terminal writer
// when the fleet first needs you while this window is in the background, and one
// when an agent named by `/ping @who` ends its turn. A terminal that shows
// notifications gets an OSC 9; every other gets a bell (cmd/wake/ping.go chooses).
// Decided where a report is folded and written between frames from a command, as
// the title is: never in a frame, no process, no timer.

import (
	"fmt"
	"io"
	"maps"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// pingWords leads a notification's text: OSC 9 has no title of its own.
	pingWords = "wake: "
	// pingBell is what a terminal with no notification to show is rung with.
	pingBell = "\a"
	pingJoin = " · "

	pingIsOn   = "ping is on: one ping when an agent first needs you while this window is in the background"
	pingIsOff  = "ping is off"
	pingUsage  = pingVerb + " [on|off], or " + pingVerb + " " + agentPrefix + "<who> for one ping when that agent's turn ends"
	pingArmed  = "one ping when %s's turn ends"
	pingNoTurn = "%s is not in a turn, so there is nothing to wait for"
	pingBlind  = "ping is off · " + pingVerb + " on first"
)

// Ping is cmd/wake's half: how this terminal is told. Notify says it shows an
// OSC 9 notification; a bell is what every other terminal gets.
type Ping struct{ Notify bool }

// WithPing is how this window's terminal is rung.
func (a App) WithPing(p Ping) App {
	a.pinger.notify = p.Notify
	return a
}

// pinger is what /ping holds, per window and never written. The zero value is on.
// need is how many agents waited as of the last report, kept even while off or
// focused so only a count back at nothing can ring; seen is false until the
// first report, whose count is a baseline and no news. armed are the sessions
// `/ping @who` waits on, by id - a name is never an address - and due is the
// words the seam writes next.
type pinger struct {
	notify bool
	off    bool
	seen   bool
	need   int
	armed  map[string]struct{}
	due    string
}

// pinged folds one report into the ping due: the fleet going from nothing
// waiting to something, while the window is away and ping is on, and each armed
// agent whose turn ended on this report. One report is one ping.
func (a App) pinged(prev Fleet) App {
	p := a.pinger
	waiting := a.fleet.needYou()
	var said []string
	if p.seen && p.need == 0 && len(waiting) > 0 && !p.off && a.windowBlurred {
		said = append(said, needYouWords(waiting))
	}
	p.seen, p.need = true, len(waiting)
	p, ended := p.turnsEnded(prev, a.fleet)
	said = append(said, ended...)
	if p.due != "" {
		said = append([]string{p.due}, said...)
	}
	p.due = strings.Join(said, pingJoin)
	a.pinger = p
	return a
}

// turnsEnded spends the arms whose agent's turn ended on this report - working,
// blocked or silent in the last, idle in this - and forgets the ones whose agent
// is gone, parked or ended: that is no turn ending.
func (p pinger) turnsEnded(prev, now Fleet) (pinger, []string) {
	if len(p.armed) == 0 {
		return p, nil
	}
	armed := make(map[string]struct{}, len(p.armed))
	var said []string
	for _, id := range now.order {
		if _, ok := p.armed[id]; !ok {
			continue
		}
		cur := now.agents[id]
		before, had := prev.Agent(id)
		switch {
		case cur.State == rpc.StateParked || cur.State == rpc.StateEnded:
		case cur.State == rpc.StateIdle && had && turnInFlight(before.State):
			said = append(said, printable(cur.Name)+" finished its turn")
		default:
			armed[id] = struct{}{}
		}
	}
	p.armed = armed
	return p, said
}

// needYou is the agents waiting on an answer, in the order the fleet knows them:
// the strip's `N need you`, without the rank the roster sorts by on every call.
func (f Fleet) needYou() []Agent {
	var out []Agent
	for _, id := range f.order {
		if a := f.agents[id]; a.State == rpc.StateBlocked {
			out = append(out, a)
		}
	}
	return out
}

func needYouWords(waiting []Agent) string {
	name := printable(waiting[0].Name)
	if len(waiting) == 1 {
		return name + " needs you"
	}
	return fmt.Sprintf("%s and %d more need you", name, len(waiting)-1)
}

// duePing hands the seam the write a report decided on. A window with no
// terminal to write to forgets it.
func (a App) duePing() (App, tea.Cmd) {
	words := a.pinger.due
	if words == "" {
		return a, nil
	}
	a.pinger.due = ""
	if a.out == nil {
		return a, nil
	}
	return a, writePing(a.out, pingSequence(a.pinger.notify, words))
}

// pingSequence is the one signal: a notification carrying the words, or a bell.
func pingSequence(notify bool, words string) string {
	if notify {
		return ansi.Notify(pingWords + words)
	}
	return pingBell
}

// writePing puts the signal on the terminal between frames, from a command for
// writeSequence's reason. It takes no turn: two pings are two pings.
func writePing(out io.Writer, seq string) tea.Cmd {
	return func() tea.Msg {
		if _, err := io.WriteString(out, seq); err != nil {
			notice.Report("ping: %v", err)
		}
		return nil
	}
}

// pingCmd is /ping: bare says its state, on and off switch it, and `@who` arms
// one ping for the end of that agent's current turn - focused or not, since
// naming the agent is the ask, and the one way a terminal that reports no focus
// is ever pinged. Off forgets every arm.
func (a App) pingCmd(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	p := a.pinger
	switch strings.ToLower(arg) {
	case "":
		notice.Report("%s", a.pingState())
	case "on":
		p.off = false
		a.pinger = p
		notice.Report("%s", pingIsOn)
	case "off":
		p.off, p.armed = true, nil
		a.pinger = p
		notice.Report("%s", pingIsOff)
	default:
		return a.arm(strings.Fields(arg)), nil
	}
	return a, nil
}

// pingState is what bare /ping says: on or off, and who it waits on.
func (a App) pingState() string {
	if a.pinger.off {
		return pingIsOff
	}
	var names []string
	for _, id := range a.fleet.order {
		if _, ok := a.pinger.armed[id]; ok {
			names = append(names, agentPrefix+a.fleet.agents[id].Name)
		}
	}
	if len(names) == 0 {
		return pingIsOn
	}
	return pingIsOn + " · waiting on " + strings.Join(names, " ")
}

// arm is `/ping @who`, refused with the reason when ping is off or the agent is
// not in a turn.
func (a App) arm(fields []string) App {
	agent, ok := a.namedTarget(fields, pingUsage)
	switch {
	case !ok:
	case a.pinger.off:
		notice.Report("%s", pingBlind)
	case !turnInFlight(agent.State):
		notice.Report(pingNoTurn, agentPrefix+agent.Name)
	default:
		armed := maps.Clone(a.pinger.armed)
		if armed == nil {
			armed = map[string]struct{}{}
		}
		armed[agent.ID] = struct{}{}
		a.pinger.armed = armed
		notice.Report(pingArmed, agentPrefix+agent.Name)
	}
	return a
}
