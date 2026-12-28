package ui

// The sign-in page: drawn in /mcp's own box over a server's, as Claude Code draws its sign-in screen
// (2.1.358) - a wait line, the link in full, a paste box under it - with what a headless session
// cannot say left said plainly (a denial in the browser does not come back) instead of guessed.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	mcpWaiting     = "Waiting for you to sign in with your browser…"
	mcpDenied      = "A sign-in you deny in the browser does not come back here: esc stops waiting."
	mcpPasteLead   = "If the redirect page shows a connection error, paste the URL from your browser's address bar:"
	mcpPasteShort  = "Redirect page shows an error? Paste its URL:"
	mcpPastePrompt = "> "

	mcpOpening         = "Opening your browser. If it does not open, use this link (c to copy · o to open it again):"
	mcpOpened          = "Opened your browser. If it did not open, use this link (c to copy · o to open it again):"
	mcpCopied          = "Opened your browser. The link is copied; o opens it again:"
	mcpNoBrowser       = "Wake could not open a browser here (%s). Open this link to sign in (c to copy):"
	mcpNoBrowserCopied = "Wake could not open a browser here (%s). The link is copied; open it to sign in (o tries again):"

	mcpSignInKeys = "↵ submit the pasted URL · c copy link · o open again · esc to cancel"
)

// waited is the wait as claude's own timers write one: minutes, then seconds.
func waited(m MCPMenu) string {
	secs := int(m.Page.Waited.Seconds())
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

// waitRow is the wait line with the time waited, which is the first thing a narrow pane gives up; the
// words are cut last.
func (m MCPMenu) waitRow(width int) string {
	row := AccentStyle.Render("✢ ") + TextStyle.Render(mcpWaiting) + HintStyle.Render("  "+waited(m))
	if ansi.StringWidth(row) > width {
		row = AccentStyle.Render("✢ ") + TextStyle.Render(mcpWaiting)
	}
	return ansi.Truncate(row, width, "…")
}

// signInLead is the line above the link: what opening it came to.
func (m MCPMenu) signInLead() string {
	switch pg := m.Page; {
	case pg.OpenErr != "" && pg.Copied:
		return fmt.Sprintf(mcpNoBrowserCopied, pg.OpenErr)
	case pg.OpenErr != "":
		return fmt.Sprintf(mcpNoBrowser, pg.OpenErr)
	case pg.Copied && pg.Opened:
		return mcpCopied
	case pg.Opened:
		return mcpOpened
	}
	return mcpOpening
}

// signInLines is the page in rows lines: the whole of it where it fits, and in a pane too short for that the
// wait, the link on one row (c copies all of it) and the paste box, which is what the operator needs.
func (m MCPMenu) signInLines(width, rows int) []string {
	head := []string{mcpHeadline("Authenticate with "+m.Server, width), mutedLine(mcpPageSubtitle, width), ""}
	wait := m.waitRow(width)
	pg := m.Page
	box := TextStyle.Render(mcpPastePrompt) + withCaret(pg.Draft, pg.Back, "", jumpCaret, width-ansi.StringWidth(mcpPastePrompt))
	var note []string
	if pg.Note != "" {
		for _, row := range strings.Split(ansi.Wrap("✘ "+collapseWhitespaceOneLine(pg.Note), width, ""), "\n") {
			note = append(note, ErrorStyle.Render(row))
		}
	}
	muted := func(s string) []string {
		var out []string
		for _, row := range strings.Split(ansi.Wrap(s, width, ""), "\n") {
			out = append(out, mutedLine(row, width))
		}
		return out
	}
	var link []string
	for _, row := range strings.Split(ansi.Hardwrap(pg.Link, width, true), "\n") {
		link = append(link, mcpCursorStyle.Render(row))
	}

	full := append(append([]string{}, head...), wait, "")
	full = append(full, muted(m.signInLead())...)
	full = append(full, link...)
	full = append(full, "")
	full = append(full, muted(mcpDenied)...)
	full = append(full, "")
	full = append(full, muted(mcpPasteLead)...)
	full = append(full, box)
	full = append(full, note...)
	if rows <= 0 || len(full) <= rows {
		return full
	}
	short := []string{head[0], wait, mcpCursorStyle.Render(ansi.Truncate(pg.Link, width, "…")), mutedLine(mcpPasteShort, width), box}
	return append(short, note...)
}
