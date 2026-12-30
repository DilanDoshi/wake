package ui

// How a cloud agent's roster row says it is one: a cloud chip before the name, the
// agent's hue reversed (the owner's pick of three, 2026-12-29), which costs three
// cells of the name's room and no row.
//
// A cloud row has no tool call of its own, so the line under its name is free for
// what a glyph cannot say. The state is claude's word, not Wake's: one claude did
// not say is drawn `state unknown` with a muted `?`, never as idle, and a session
// asking its operator something is a blocked row that says where to answer it,
// since no card can. Only those two draw the line; a working or idle row is its
// glyph.

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	cloudGlyph = "☁"

	// cloudChip is the cloud padded one cell each side, drawn reversed before the name.
	cloudChip = " " + cloudGlyph + " "

	cloudStateUnknown = "state unknown"

	// cloudUnknownCount is what the strip calls a cloud row whose state claude did not say.
	cloudUnknownCount = "unknown"
)

// cloudUnknown is a cloud row whose state claude has not said. It is no state the
// roster knows, so every surface that counts or glyphs by state asks this first.
func (a Agent) cloudUnknown() bool { return a.cloud != nil && !a.cloud.known }

// cloudWaiting is a cloud row asking its operator something.
func (a Agent) cloudWaiting() bool {
	return a.cloud != nil && a.cloud.known && (a.cloud.waiting || a.State == rpc.StateBlocked)
}

// stateWordOf is the state a surface says of an agent: its own, except for a cloud agent
// whose state claude has not said, which is no state the roster knows (cloudUnknownCount).
// Every surface that draws a state word or glyph reads it through here (the roster, the
// strip, the board, a tile, /status, the jump box and the away picker), so none of them
// can call an unknown state idle.
func stateWordOf(a Agent) string {
	if a.cloudUnknown() {
		return cloudUnknownCount
	}
	return a.State
}

// showsTool is whether the line under a name is the agent's own tool call. A cloud
// agent has none to show: a conversation copied down brings calls that are over.
func showsTool(a Agent) bool { return a.Tool != "" && a.cloud == nil }

// cloudStateWords are the state in words, widest first, for a line of a row.
func cloudStateWords(a Agent) []string {
	switch {
	case a.cloudUnknown():
		return []string{cloudStateUnknown, "unknown"}
	case a.cloudWaiting():
		return []string{"waiting in the Claude app", "waiting in app", "waiting"}
	case a.State == rpc.StateWorking:
		return []string{"working"}
	}
	return []string{"idle"}
}

// cloudLineShown is whether a cloud row draws a line under its name, which rowsFor
// counts without a width: only when the state is one a glyph cannot say.
func cloudLineShown(a Agent) bool {
	return a.cloud != nil && (a.cloudUnknown() || a.cloudWaiting())
}

// cloudLine is that line cut to room, styled: the warning colour for a wait and
// muted for a state nobody said.
func cloudLine(a Agent, room int) string {
	words := cloudStateWords(a)
	text := ansi.Truncate(words[len(words)-1], max(room, 0), "")
	for _, w := range words {
		if ansi.StringWidth(w) <= room {
			text = w
			break
		}
	}
	return cloudLineStyle(a).Render(text)
}

func cloudLineStyle(a Agent) lipgloss.Style {
	if a.cloudWaiting() {
		return warnStyle
	}
	return HintStyle
}

// cloudHead is a cloud row's first line, drawn in pieces because the chip carries
// a style of its own and a style wrapped round another ends at its reset. Its
// budget is the local row's, in a cloud's order: the chip is spent first, then the
// unread badge, and the name is cut for both.
func (r Roster) cloudHead(a Agent, glyph string, width int) string {
	row := r.headStyle(a)
	glyphStyle := row
	if a.cloudUnknown() {
		glyphStyle = HintStyle
	}
	badge := ""
	if a.Unread > 0 {
		badge = " " + unreadBadge(a.Unread)
	}
	name := ansi.Truncate(a.Name, max(width-lipgloss.Width(glyph+cloudChip+" "+badge), 0), "")
	return glyphStyle.Render(glyph) + cloudChipStyle(a).Render(cloudChip) + row.Render(" "+name+badge)
}

// cloudChipStyle is the chip: the agent's hue reversed, or muted reversed for one with no hue.
func cloudChipStyle(a Agent) lipgloss.Style {
	style, colored := identityStyleFor(a)
	if !colored {
		style = HintStyle
	}
	return style.Reverse(true)
}

// cloudRows is a cloud agent's own rows: its head and, when it has one, the line under it.
// Nothing for a local agent, which rowsAt draws.
func (r Roster) cloudRows(a Agent, glyph string, width int) []string {
	if !a.IsCloud() {
		return nil
	}
	out := []string{r.cloudHead(a, glyph, width)}
	if cloudLineShown(a) {
		out = append(out, strings.Repeat(" ", toolIndent)+cloudLine(a, width-toolIndent))
	}
	return out
}
