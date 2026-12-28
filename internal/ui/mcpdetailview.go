package ui

// The pages under a server in /mcp, drawn as Claude Code's are (2.1.354): the
// server's own page - its name over "MCP server", then bold-labelled rows and
// the actions - its tool list, and one tool's page. What a headless session
// does not report (the negotiated protocol, whether a remote server is signed
// in, the log file, resource and prompt counts, a tool's description and
// parameters) is left off rather than guessed.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// mcpLabelWidth is the column a page's values start at, so the longest label,
	// "Config location:", leaves two spaces.
	mcpLabelWidth = 18

	// mcpToolLabelWidth is the same for a tool's page.
	mcpToolLabelWidth = 12

	mcpPageSubtitle = "MCP server"

	// mcpToolUnavailable says why a tool's page has no description or parameters:
	// the session reports a name and whether the tool only reads.
	mcpToolUnavailable = "Its description and parameters are not available from a headless session."
)

// mcpHeadline is a page's bold first row, cut to the box: a name wider than the
// pane would wrap in the frame and make the page taller than it was laid out for.
func mcpHeadline(text string, width int) string {
	return ansi.Truncate(mcpBold.Render(text), width, ellipsis)
}

// mcpField is one "Label:  value" row, the value wrapped under itself.
func mcpField(label, value string, labelWidth, width int) []string {
	lead := mcpBold.Render(fmt.Sprintf("%-*s", labelWidth, label+":"))
	rows := strings.Split(ansi.Wrap(value, max(width-labelWidth, 1), ""), "\n")
	out := make([]string, len(rows))
	for i, row := range rows {
		if i == 0 {
			out[i] = lead + TextStyle.Render(row)
			continue
		}
		out[i] = strings.Repeat(" ", labelWidth) + TextStyle.Render(row)
	}
	return out
}

// mcpStatusValue is the Status row's glyph and word, in the state's colour.
func mcpStatusValue(state string) string {
	glyph, style, word := mcpLook(state)
	if state == core.MCPPending {
		glyph = "◯"
	}
	return style.Render(glyph) + " " + style.Render(word)
}

func (m MCPMenu) detailLines(width int) ([]string, int) {
	s, _ := m.server()
	lines := []string{mcpHeadline(s.Name, width), mutedLine(mcpPageSubtitle, width), ""}
	lines = append(lines, mcpField("Status", mcpStatusValue(s.State), mcpLabelWidth, width)...)
	if s.Error != "" {
		lines = append(lines, mcpField("Issue", collapseWhitespaceOneLine(s.Error), mcpLabelWidth, width)...)
	}
	if row := mcpReachedBy(s); len(row) > 0 {
		lines = append(lines, mcpField(row[0], row[1], mcpLabelWidth, width)...)
	}
	if s.Location != "" {
		lines = append(lines, mcpField("Config location", tildePaths(s.Location), mcpLabelWidth, width)...)
	}
	if s.State == core.MCPConnected {
		lines = append(lines, mcpField("Capabilities", plural(len(s.Tools), "tool"), mcpLabelWidth, width)...)
	}
	if s.Scope == core.MCPScopeClaudeAI && s.State == core.MCPNeedsAuth {
		lines = append(lines, "")
		for _, row := range strings.Split(ansi.Wrap(mcpConnectorSignIn, width, ""), "\n") {
			lines = append(lines, mutedLine(row, width))
		}
	}
	if rows := m.outcome(width); len(rows) > 0 {
		lines = append(append(lines, ""), rows...)
	}
	lines = append(lines, "")
	focus := len(lines)
	for i, act := range m.actions() {
		if i == m.Action {
			focus = len(lines)
		}
		lines = append(lines, mcpOption(string(act), i == m.Action, width))
	}
	return lines, focus
}

// mcpReachedBy is the label and value of how a server is reached: its URL, or
// the command a local one runs. A server given on the command line shows
// neither, as in Claude.
func mcpReachedBy(s core.MCPServerStatus) []string {
	switch {
	case s.Target == "":
		return nil
	case mcpByURL(s):
		return []string{"URL", s.Target}
	case s.Scope == core.MCPScopeDynamic:
		return nil
	}
	return []string{"Command", s.Target}
}

// mcpOption is one action row: the cursor in Claude's colour, the rest plain.
func mcpOption(label string, cursored bool, width int) string {
	if cursored {
		return ansi.Truncate(mcpCursorStyle.Render(mcpCursor+label), width, ellipsis)
	}
	return ansi.Truncate(mcpIndent+label, width, ellipsis)
}

// mcpBusy is what the detail view says while an action waits for its reply.
var mcpBusy = map[string]string{
	core.MCPAskReconnect: "reconnecting…",
	core.MCPAskEnable:    "switching it on…",
	core.MCPAskDisable:   "switching it off…",
	core.MCPAskSignIn:    "signing in…",
	core.MCPAskSignOut:   "clearing authentication…",
	core.MCPAskCallback:  "sending the address…",
}

// outcome is the action in flight, or why the last one did not work: the ones
// that worked leave the page (a line, or the list), as in Claude Code. What an
// action left that is no failure (a stopped wait) is muted and wraps, since the
// whole of it matters; a failure is one row, cut to the box.
func (m MCPMenu) outcome(width int) []string {
	switch {
	case m.Busy != "":
		return []string{mutedLine(mcpBusy[m.Busy], width)}
	case m.Result == "" && m.Note != "":
		var rows []string
		for _, row := range strings.Split(ansi.Wrap(m.Note, width, ""), "\n") {
			rows = append(rows, mutedLine(row, width))
		}
		return rows
	case m.Result == "":
		return nil
	}
	return []string{ansi.Truncate(ErrorStyle.Render("✘ "+collapseWhitespaceOneLine(m.Result)), width, ellipsis)}
}

// toolLines is the server's tools. The session reports names and whether a tool
// only reads - no titles or descriptions (see core.MCPTool) - so that is what
// shows.
func (m MCPMenu) toolLines(width int) ([]string, int) {
	s, _ := m.server()
	lines := []string{mcpHeadline("Tools for "+s.Name, width), mutedLine(plural(len(s.Tools), "tool"), width), ""}
	if len(s.Tools) == 0 {
		return append(lines, mutedLine("this server offers no tools", width)), 0
	}
	focus := len(lines)
	for i, t := range s.Tools {
		if i == m.Action {
			focus = len(lines)
		}
		row, style := mcpIndent+t.Name, lipgloss.NewStyle()
		if i == m.Action {
			row, style = mcpCursor+t.Name, mcpCursorStyle
		}
		row = style.Render(row)
		if t.ReadOnly {
			row += "  " + HintStyle.Render("read-only")
		}
		lines = append(lines, ansi.Truncate(row, width, ellipsis))
	}
	return lines, focus
}

// mcpToolName is how Claude names a tool to the model: the server and the tool,
// each with anything but letters, digits, "_" and "-" made "_".
var mcpNameOdd = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func mcpFullName(server, tool string) string {
	return "mcp__" + mcpNameOdd.ReplaceAllString(server, "_") + "__" + mcpNameOdd.ReplaceAllString(tool, "_")
}

// toolPage is one tool: its name, the name the model calls it by and whether it
// only reads, then what could not be had.
func (m MCPMenu) toolPage(width int) []string {
	s, _ := m.server()
	if m.Action < 0 || m.Action >= len(s.Tools) {
		return nil
	}
	t := s.Tools[m.Action]
	lines := []string{mcpHeadline(t.Name, width), mutedLine(s.Name, width), ""}
	lines = append(lines, mcpField("Tool name", t.Name, mcpToolLabelWidth, width)...)
	lines = append(lines, mcpField("Full name", mcpFullName(s.Name, t.Name), mcpToolLabelWidth, width)...)
	if t.ReadOnly {
		lines = append(lines, mcpField("Behavior", "read-only", mcpToolLabelWidth, width)...)
	}
	lines = append(lines, "")
	for _, row := range strings.Split(ansi.Wrap(mcpToolUnavailable, width, ""), "\n") {
		lines = append(lines, mutedLine(row, width))
	}
	return lines
}
