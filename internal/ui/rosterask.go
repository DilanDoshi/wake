package ui

// What the sidebar says about an agent that has stopped (owner's 2026-12-23 pick,
// option C of the status-line mockups): a blocked agent's tool row opens with an
// amber `?` instead of the ⏺ a running tool wears, and a finished agent that
// opened a pull request names it. A working or parked agent's row, and an idle
// one that has not just finished, are drawn as they were - what they are doing
// is already their tool row, and the subagent, shell and workflow rows under them.
//
// Both draw in the one line an agent's name has under it (rowsFor counts it), from
// what the fold already holds: Agent.Tool and ToolArg, a card's first question
// and Agent.prs.

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/render"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// askMark opens a blocked agent's tool row, with its own space as the bullet's.
	askMark = "? "

	// prMark heads a finished agent's pull-request row.
	prMark = "↗ PR #"
)

// toolRow is the line under a name while the agent has a tool: the call, dim, and
// an amber `?` for the bullet while the agent is waiting on you.
//
// Each part of a blocked row carries its own style, because a dim wrapped around
// the whole line would end at the mark's reset and leave the tool undimmed.
//
// What a blocked row says is its oldest card's, as the agent's pane does: a pending
// question takes the tool's place (AskUserQuestion has no argument, so the call says
// nothing of what is asked), and a permission names the tool it asks to run - not the
// agent's latest call, which a subagent's ask or a second call in the same message moves.
func (r Roster) toolRow(a Agent, width int) string {
	call := render.Call{Name: a.Tool, Display: shortArg(a.ToolArg)}
	room := width - toolIndent
	if a.State != rpc.StateBlocked {
		return HintStyle.Render(render.ToolCall(call, render.ToolStyle{}, room))
	}
	if r.asks != nil {
		if c, ok := r.asks.For(a.ID); ok {
			if c.firstQuestion != "" {
				return warnStyle.Render(askMark) + HintStyle.Render(wordCut(c.firstQuestion, room-ansi.StringWidth(askMark)))
			}
			if c.Tool != "" {
				call = render.Call{Name: c.Tool, Display: shortArg(c.Arg)}
			}
		}
	}
	call.Mark = askMark
	return render.ToolCall(call, render.ToolStyle{Bullet: warnStyle, Name: HintStyle, Arg: HintStyle}, room)
}

// WithAsks is the open cards, for the draw.
func (r Roster) WithAsks(cards Cards) Roster {
	r.asks = &cards
	return r
}

// wordCut is a line of text cut to room cells at a word boundary, with an ellipsis
// where it was cut (a cut joins its words with one space); a first word too long for
// the room is cut where it stands. The line is already one row: Card.firstQuestion's.
func wordCut(text string, room int) string {
	if room <= 0 {
		return ""
	}
	if ansi.StringWidth(text) <= room {
		return text
	}
	cut := ""
	for _, w := range strings.Fields(text) {
		next := strings.TrimSpace(cut + " " + w)
		if ansi.StringWidth(next) > room-ansi.StringWidth(ellipsis) {
			break
		}
		cut = next
	}
	if cut == "" {
		return ansi.Truncate(text, room, ellipsis)
	}
	return cut + ellipsis
}

// prRowShown is whether a finished agent draws a pull-request row: its turn is done (the ✔) and this turn
// printed the address of a PR in the session's own repository, first seen while it ran (prSet.newestOwnIn).
// So it is the turn's news, drawn at its end and gone with the next turn, not a label the session wears for
// good, and a PR of another repository or one an earlier turn printed is not named. subRunning is the agent's
// own running dispatches, which hold the done mark back.
func prRowShown(a Agent, subRunning bool) bool {
	_, ok := a.prs.newestOwnIn(a.startedAt)
	return ok && turnDone(a, subRunning)
}

// prRow is the PR the row names: the last own one this turn printed. The number alone, since the row is
// under an agent of that repository. It cannot tell a PR the turn opened from one it only read.
func prRow(a Agent) string {
	pr, _ := a.prs.newestOwnIn(a.startedAt)
	return prMark + strconv.Itoa(pr.Num)
}
