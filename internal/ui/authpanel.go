package ui

// The `/login` panel: whether this machine is signed in to claude, and - when it
// is not - the command to sign in from a terminal.
//
// `claude auth status --json`, run through the bounded shell (authapp.go),
// decoded by core.DecodeAuthStatus, and drawn here as a transcript block. Wake does not run the account
// login itself - the flow wants a terminal and a browser - so the panel hands the
// command over. (An MCP server's sign-in is different: /mcp hands the terminal
// itself to `claude mcp login`, see mcpauth.go.)

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// authTitle heads the panel.
	authTitle = "Authentication"

	// authLoginCmd is the line somebody runs to sign in. No directory: account
	// auth is machine-global (~/.claude), unlike per-directory MCP servers, so
	// there is no `cd` to prepend the way mcpLoginCmd does.
	authLoginCmd = "claude auth login"

	// authSignInHint introduces that command when signed out, and it is a command
	// to run elsewhere rather than something Wake offers to do - the no-PTY rule,
	// the same wall mcpAuthHint hits.
	authSignInHint = "sign in from a terminal: "

	// authCheckHint is its counterpart when the status could not be read: the same
	// command, since signing in is the recovery whether the failure was a missing
	// login or a check that would not run.
	authCheckHint = "check from a terminal: "

	authSignedIn   = "Signed in"
	authSignedOut  = "Not signed in"
	authUnreadable = "Could not read authentication status"

	// authOK and authNeeds are claude's own status glyphs.
	authOK    = "✔"
	authNeeds = "!"
)

// authPanel renders the status. The hint row is never cut to width: both surfaces
// that draw the panel wrap it, and a command cut short reads as a shorter one.
func authPanel(st core.AuthStatus, ok bool, width int) string {
	switch {
	case !ok:
		return joinBlock(accentLine(authTitle, width),
			warnLine(authNeeds+" "+authUnreadable, width),
			HintStyle.Render("  "+authCheckHint+authLoginCmd))
	case st.LoggedIn:
		line := authOK + " " + authSignedIn
		if m := strings.TrimSpace(st.Method); m != "" {
			line += " (" + m + ")"
		}
		return joinBlock(accentLine(authTitle, width), signedInLine(line, width))
	default:
		return joinBlock(accentLine(authTitle, width),
			warnLine(authNeeds+" "+authSignedOut, width),
			HintStyle.Render("  "+authSignInHint+authLoginCmd))
	}
}

// signedInLine is the one green row this panel draws; there is no successStyle
// helper, so it is spelled here the way mcpRowLine spells its own.
func signedInLine(s string, width int) string {
	return lipgloss.NewStyle().Foreground(Success).MaxWidth(width).Render(s)
}
