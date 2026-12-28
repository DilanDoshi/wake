package ui

// How the /mcp menu draws: Claude Code's own pages (matched against 2.1.354,
// maintained by hand) - servers grouped by where they are configured with a
// ✔ ⚠ ✘ ◯ glyph and a status per row, a detail page of bold-labelled rows and
// its actions, a tool list and a tool's page - inside the titled box the resume
// picker uses.

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	mcpChecking = "checking servers…"
	mcpNone     = "no MCP servers configured for this agent"

	// mcpConnectorSignIn is where a claude.ai connector is signed in to: on
	// claude.ai, not in a terminal - the connector's auth lives with the account.
	mcpConnectorSignIn = "sign in on claude.ai (Settings → Connectors), then Reconnect"

	mcpHeading   = "MCP servers"
	mcpLearnMore = "Learn more: https://code.claude.com/docs/en/mcp"

	// mcpCursor leads the cursored row, as Claude's does.
	mcpCursor = "❯ "
	mcpIndent = "  "

	// mcpTailGap is the space between the longest name that has a tail (a tool
	// count, "needs sign-in") and that column.
	mcpTailGap = 3
)

// mcpScopes is the list's grouping, in the order Claude Code draws it. placed
// means the header names where the scope is configured, in parentheses; a
// server of any other scope - a --mcp-config one included - lands under
// "Other MCPs", which is where Claude puts it.
var mcpScopes = []struct {
	scope, title string
	placed       bool
}{
	{core.MCPScopeProject, "Project MCPs", true},
	{core.MCPScopeLocal, "Local MCPs", true},
	{core.MCPScopeUser, "User MCPs", true},
	{core.MCPScopePlugin, "Plugin MCPs", false},
	{core.MCPScopeClaudeAI, "claude.ai", false},
	{core.MCPScopeManaged, "Managed MCPs", false},
	{core.MCPScopeEnterprise, "Managed MCPs", false},
}

const mcpOtherTitle = "Other MCPs"

type mcpGroup struct {
	title, where string
	servers      []core.MCPServerStatus
}

// mcpGroups splits the servers by scope in mcpScopes' order, each group by name,
// with every scope this build does not list last under "Other MCPs".
func mcpGroups(servers []core.MCPServerStatus) []mcpGroup {
	var groups []mcpGroup
	known := map[string]bool{}
	for _, sc := range mcpScopes {
		known[sc.scope] = true
		var in []core.MCPServerStatus
		for _, s := range servers {
			if s.Scope == sc.scope {
				in = append(in, s)
			}
		}
		if len(in) == 0 {
			continue
		}
		where := ""
		if sc.placed {
			where = tildePaths(in[0].Location)
		}
		groups = append(groups, mcpGroup{sc.title, where, byName(in)})
	}
	var other []core.MCPServerStatus
	for _, s := range servers {
		if !known[s.Scope] {
			other = append(other, s)
		}
	}
	if len(other) > 0 {
		groups = append(groups, mcpGroup{mcpOtherTitle, "", byName(other)})
	}
	return groups
}

// byName is a copy of servers sorted by name, case aside, as Claude lists them.
func byName(servers []core.MCPServerStatus) []core.MCPServerStatus {
	out := append([]core.MCPServerStatus(nil), servers...)
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// tildePaths is a location with the home directory written as ~, wherever a
// path starts in it: the file, and the project a local server is private to.
func tildePaths(loc string) string {
	home, err := core.HomeDir()
	if err != nil || loc == "" {
		return loc
	}
	shorten := func(path string) string {
		switch {
		case path == home:
			return homeGlyph
		case strings.HasPrefix(path, home+string(filepath.Separator)):
			return homeGlyph + path[len(home):]
		}
		return path
	}
	const project = " [project: "
	file, rest, hasProject := strings.Cut(loc, project)
	if !hasProject || !strings.HasSuffix(rest, "]") {
		return shorten(loc)
	}
	return shorten(file) + project + shorten(rest[:len(rest)-1]) + "]"
}

// mcpLook is a state's glyph on the list, its colour and its words.
func mcpLook(state string) (string, lipgloss.Style, string) {
	switch state {
	case core.MCPConnected:
		return "✔", ToolOkStyle, "connected"
	case core.MCPNeedsAuth:
		return "⚠", warnStyle, "needs sign-in"
	case core.MCPFailed:
		return "✘", ErrorStyle, "failed"
	case core.MCPDisabled:
		return "◯", HintStyle, "disabled"
	case core.MCPPending:
		return "…", HintStyle, "connecting…"
	}
	return "?", HintStyle, state
}

// mcpView is the menu if it was opened in this pane, and "" otherwise -
// resumeView's rule, and told the rows left under what is stacked over it.
func (a App) mcpView(id string, width, height int, over string) string {
	menu := a.mcpUI.menu
	if !menu.Open() || menu.Pane != id {
		return ""
	}
	room := a.menuRoom(id, width, height)
	if over != "" {
		room -= lipgloss.Height(over)
	}
	return menu.View(width, room)
}

func (m MCPMenu) View(width, maxRows int) string {
	w := max(width, minBlockWidth)
	inner := max(w-cardFrameWidth, 1)
	if maxRows < 3 {
		return HintStyle.Render(ansi.Truncate(m.title(), w, ellipsis))
	}
	// The key line is under the page whatever its height: only the page scrolls.
	hint := []string{""}
	for _, row := range strings.Split(ansi.Wrap(m.keyHint(), inner, ""), "\n") {
		hint = append(hint, mutedLine(row, inner))
	}
	var lines []string
	focus := 0
	switch m.Level {
	case mcpDetail:
		lines, focus = m.detailLines(inner)
	case mcpTools:
		lines, focus = m.toolLines(inner)
	case mcpTool:
		lines, focus = m.toolPage(inner), 0
	case mcpSignIn:
		lines, focus = m.signInLines(inner, maxRows-2-len(hint)), 0
	default:
		lines, focus = m.listLines(inner)
	}
	lines = append(windowed(lines, focus, maxRows-2-len(hint)), hint...)
	body := lipgloss.NewStyle().PaddingLeft(1).Render(strings.Join(lines, "\n"))
	return titledBox(body, w, BoxStyle.Padding(0), m.title(), "", AccentStyle, HintStyle)
}

// mcpAliasKeys are the keys the menu binds and its key line leaves off: ↵, which
// the lines write as enter, and ⌃C, which closes it and parks.
const mcpAliasKeys = "↵ is the enter the lines above name · ⌃C closes the menu and parks the agent in front of you, except on the sign-in page, where it stops waiting and parks nobody"

// The key lines, in Claude Code's words, under the page as Claude's are.
func (m MCPMenu) keyHint() string {
	switch m.Level {
	case mcpDetail:
		return "↑/↓ to navigate · enter to select · esc to go back"
	case mcpTools:
		return "↑/↓ to navigate · enter to view · esc to go back"
	case mcpTool:
		return "esc to go back"
	case mcpSignIn:
		return mcpSignInKeys
	}
	return "↑/↓ to navigate · enter to view · esc to close"
}

// windowed keeps the focused line in view when the lines outgrow the box.
func windowed(lines []string, focus, rows int) []string {
	if rows < 1 || len(lines) <= rows {
		return lines
	}
	start := clamp(focus-rows/2, 0, len(lines)-rows)
	return lines[start : start+rows]
}

var mcpBold = lipgloss.NewStyle().Bold(true)

func (m MCPMenu) listLines(width int) ([]string, int) {
	if !m.Loaded {
		return []string{mutedLine(mcpChecking, width)}, 0
	}
	if len(m.Servers) == 0 {
		return []string{mutedLine(mcpNone, width)}, 0
	}
	groups := mcpGroups(m.Servers)
	pad := mcpTailColumn(m.Servers)
	lines := []string{mcpBold.Render(mcpHeading), mutedLine(plural(len(m.Servers), "server"), width)}
	focus, row := 0, 0
	for _, g := range groups {
		head := mcpIndent + mcpBold.Render(g.title)
		if g.where != "" {
			head += HintStyle.Render(" (" + g.where + ")")
		}
		lines = append(lines, "", ansi.Truncate(head, width, ellipsis))
		for _, s := range g.servers {
			if row == m.Cursor {
				focus = len(lines)
			}
			lines = append(lines, mcpRow(s, pad, row == m.Cursor, width))
			row++
		}
	}
	return append(lines, "", mutedLine(mcpLearnMore, width)), focus
}

// mcpTail is what a row says after its name: a tool count once it is connected
// with tools, "needs sign-in" for a server that wants it, and nothing else.
func mcpTail(s core.MCPServerStatus) string {
	switch {
	case s.State == core.MCPConnected && len(s.Tools) > 0:
		return plural(len(s.Tools), "tool")
	case s.State == core.MCPNeedsAuth:
		return mcpWords(s.State)
	}
	return ""
}

func mcpWords(state string) string { _, _, word := mcpLook(state); return word }

// mcpTailColumn is the width the names are padded to, so the tails line up:
// the longest name that has a tail, and the gap. Rows with no tail do not widen it.
func mcpTailColumn(servers []core.MCPServerStatus) int {
	pad := 0
	for _, s := range servers {
		if mcpTail(s) != "" {
			pad = max(pad, lipgloss.Width(s.Name))
		}
	}
	return pad + mcpTailGap
}

// mcpRow is one server: a cursor, its glyph, its name and its tail.
func mcpRow(s core.MCPServerStatus, pad int, cursored bool, width int) string {
	glyph, style, _ := mcpLook(s.State)
	lead, nameStyle := mcpIndent, lipgloss.NewStyle()
	if cursored {
		lead, nameStyle = mcpCursor, mcpCursorStyle
	}
	row := nameStyle.Render(lead) + style.Render(glyph) + " " + nameStyle.Render(s.Name)
	if tail := mcpTail(s); tail != "" {
		row += strings.Repeat(" ", max(0, pad-lipgloss.Width(s.Name))) + HintStyle.Render(tail)
	}
	return ansi.Truncate(row, width, ellipsis)
}

// mcpCursorStyle is Claude's colour for the row the cursor is on.
var mcpCursorStyle = lipgloss.NewStyle().Foreground(Mention)
