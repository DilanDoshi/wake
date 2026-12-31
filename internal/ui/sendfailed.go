package ui

// A SendMessage main chat drew from the call says it was sent (observe.go's
// withSend: the manager's intent, shown before anything answers). When the result
// comes back refused, or as anything but the delivery receipt - the rule a
// conversation's own send follows (toolblocks.go) - main chat says so under it.

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

// maxDrawnSends is how many drawn calls still waiting for their result are
// remembered; a call whose result never comes (its agent ended) falls off the
// oldest end.
const maxDrawnSends = 32

// drawnSend is a send main chat drew from its call, and who it was drawn between.
type drawnSend struct {
	session, call string // the session that made the call, and its tool_use id
	send          *core.PeerSend
	from, to      Agent
}

// withDrawnSend remembers one, copy-on-write.
func (a App) withDrawnSend(d drawnSend) App {
	next := append(slices.Clone(a.drawnSends), d)
	a.drawnSends = next[max(len(next)-maxDrawnSends, 0):]
	return a
}

// withSendOutcome settles a drawn send when its result arrives: a delivered one
// adds nothing, any other is one line under it with what the result said.
func (a App) withSendOutcome(sessionID string, ev core.Event) App {
	if ev.Kind != core.KindToolResult || ev.Tool == nil || ev.Subagent != nil || len(a.drawnSends) == 0 {
		return a
	}
	i := slices.IndexFunc(a.drawnSends, func(d drawnSend) bool { return d.session == sessionID && d.call == ev.Tool.ID })
	if i < 0 {
		return a
	}
	d := a.drawnSends[i]
	a.drawnSends = slices.Delete(slices.Clone(a.drawnSends), i, i+1)
	if !ev.Tool.IsError && delivered(d.send, ev.Text) {
		return a
	}
	line := core.Event{Kind: core.KindSystem, SessionID: sessionID, Notice: core.NoticeSendFailed, Text: ev.Text}
	return a.eachRoom(func(r Room) Room { return r.appendPeer(line, d.from, d.to) })
}

// sendFailedReasonCells bounds the reason: a refusal that echoes a long message must
// not fill the scrollback, and what decides it is in the first words.
const sendFailedReasonCells = 300

// sendFailedBlock is that line: a warning, wrapped, with the reason cut at
// sendFailedReasonCells. The result's words are claude's or a tool's, so they pass
// through plainWords like every line made of whoever-made-it text.
func sendFailedBlock(reason string, from, to Agent, width int) block {
	text := "⚠ " + speaker(from)
	if to.Name != "" { // a name the words reduced to nothing has no arrow, as the send's own line has none
		text += crossSessionArrow + to.Name
	}
	text += " not delivered"
	if reason = plainWords(reason); reason != "" {
		text += ": " + ansi.Truncate(reason, sendFailedReasonCells, ellipsis)
	}
	rows := strings.Split(ansi.Wrap(text, max(width-startIndent, 1), ""), "\n")
	return block{text: warnStyle.Render(strings.Join(rows, "\n"+strings.Repeat(" ", startIndent)))}
}
