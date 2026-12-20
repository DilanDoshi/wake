package ui

// Main chat's line for an agent the manager started in a directory the fleet had
// none in (owner's 2026-12-19 ruling). It is read off the manager's own
// successful spawn_agent answer (core.ReadManagerStart), live off its stream and
// on a restore off its transcript, so the operator sees it whatever the manager's
// prose says, and no state of Wake's holds it.

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

// managerStartOf is ev as main chat's record of such a start. fromManager is the
// caller's knowledge of whose event this is: an agent's own output could begin
// the same way.
func managerStartOf(ev core.Event, fromManager bool) (core.Event, bool) {
	if !fromManager || ev.Kind != core.KindToolResult || ev.Tool == nil || ev.Tool.IsError || ev.Subagent != nil {
		return core.Event{}, false
	}
	m, ok := core.ReadManagerStart(ev.Text)
	if !ok {
		return core.Event{}, false
	}
	return core.Event{
		Kind: core.KindSystem, Notice: core.NoticeManagerStarted, Text: managerStartedText(m),
		SessionID: ev.SessionID, MessageID: ev.MessageID, At: ev.At,
	}, true
}

// managerStartedText is the line. The name and the directory are whoever-made-it
// text, so nothing in either reaches the terminal as a sequence or a new row, or
// reorders or hides what is around it.
func managerStartedText(m core.ManagerStart) string {
	who := "an agent"
	if m.Agent != "" {
		who = "@" + plainWords(m.Agent)
	}
	return core.ManagerName + " started " + who + " in " + plainWords(shortPath(m.Dir)) + " (a new directory for this fleet)"
}

// plainWords is s with escapes stripped, format, bidi and line-break runes made
// spaces, and every run of spaces one.
func plainWords(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, ansi.Strip(s))
	return strings.Join(strings.Fields(s), " ")
}

// startIndent is how far the line's later rows sit in from its first.
const startIndent = 2

// startBlock wraps the line with every later row indented, so nothing a path
// holds can begin a row where the line itself begins.
func startBlock(text string, width int) block {
	rows := strings.Split(ansi.Wrap(text, max(width-startIndent, 1), ""), "\n")
	return block{text: HintStyle.Render(strings.Join(rows, "\n"+strings.Repeat(" ", startIndent)))}
}

// withManagerStart draws it in every chat that draws the manager's lines,
// whatever else of the manager's turn they hold back: it is Wake's record, not
// the manager's prose.
func (a App) withManagerStart(sessionID string, ev core.Event, from Agent) App {
	line, ok := managerStartOf(ev, a.fleet.isManager(from.Name))
	if !ok {
		return a
	}
	return a.eachRoom(func(r Room) Room { return r.Append(line, from) })
}

// managerStarts is one session's history with each such answer as its record,
// for the manager's alone.
func (a App) managerStarts(sessionID string, events []core.Event) []core.Event {
	if !a.fleet.isManager(a.agentFor(sessionID).Name) {
		return events
	}
	out := make([]core.Event, len(events))
	for i, ev := range events {
		if line, ok := managerStartOf(ev, true); ok {
			ev = line
		}
		out[i] = ev
	}
	return out
}
