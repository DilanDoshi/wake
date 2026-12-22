//go:build unix

package main

import (
	"fmt"
	"strings"
	"testing"
)

// /mcp on a real terminal draws the agent's own servers, grouped and marked.
func TestSlashMCPDrawsTheServerMenuOnScreen(t *testing.T) {
	withScriptedAgent(t, scriptMCP)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 140, 40)
	s.await("ready")
	s.send("/mcp\r")
	s.await("MCP · @")
	s.await("needs sign-in")
	for _, want := range []string{"MCP servers", "3 servers", "User MCPs (~/.claude.json)", "✔ firecrawl", "1 tool", "✔ linear", "2 tools", "⚠ higgsfield", "Learn more: https://code.claude.com/docs/en/mcp"} {
		if !strings.Contains(s.text(), want) {
			t.Errorf("the menu does not show %q:\n%s", want, s.dump())
		}
	}
}

// A server's page is Claude Code's, whole, at the width of a wide terminal and
// of a narrow one: the same rows and actions, with a long value wrapped under
// itself rather than cut.
func TestAServersPageIsClaudeCodesAtTwoWidths(t *testing.T) {
	for _, cols := range []int{140, 80} {
		t.Run(fmt.Sprintf("%d columns", cols), func(t *testing.T) {
			withScriptedAgent(t, scriptMCP)
			t.Setenv("WAKE_SOCKET", tempSocket(t))
			s := startWakeInAConversation(t, cols, 40)
			s.await("ready")
			s.send("/mcp\r")
			s.await("needs sign-in")
			s.send("\r") // firecrawl, first by name
			s.await("Config location:")
			for _, want := range []string{"firecrawl", "MCP server", "Status:", "✔ connected", "Command:", "npx -y firecrawl-mcp",
				"Config location:", "~/.claude.json", "Capabilities:", "1 tool", "❯ View tools", "Reconnect", "Disable in this project", "Back",
				"enter to select · esc to go back"} {
				if !strings.Contains(s.text(), want) {
					t.Errorf("at %d columns the page does not show %q:\n%s", cols, want, s.dump())
				}
			}
			if strings.Contains(s.text(), "Authenticate") {
				t.Errorf("a local server offers a sign-in:\n%s", s.dump())
			}
		})
	}
}

// A remote server offers both ways to change its sign-in; Clear authentication
// runs claude's sign-out, closes the menu on Claude's sentence and has the agent
// reconnect, with no terminal given away.
func TestClearAuthenticationOnScreen(t *testing.T) {
	withScriptedAgent(t, scriptMCP)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 140, 40)
	s.await("ready")
	s.send("/mcp\r")
	s.await("needs sign-in")
	s.send("\x1b[B\x1b[B\r") // linear, third by name
	s.await("Clear authentication")
	for _, want := range []string{"URL:", "https://mcp.linear.app/mcp", "Re-authenticate"} {
		if !strings.Contains(s.text(), want) {
			t.Errorf("linear's page does not show %q:\n%s", want, s.dump())
		}
	}
	s.send("\x1b[B\x1b[B\r") // View tools, Re-authenticate, Clear authentication
	s.await("Authentication cleared for linear. linear requires authentication.")
	if strings.Contains(s.text(), "MCP · @") {
		t.Errorf("the menu stayed open after the sign-out:\n%s", s.dump())
	}
}

// Reconnect closes the menu on "Reconnected to <name>.", as Claude Code's does.
func TestReconnectOnScreen(t *testing.T) {
	withScriptedAgent(t, scriptMCP)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 140, 40)
	s.await("ready")
	s.send("/mcp\r")
	s.await("needs sign-in")
	s.send("\r\x1b[B\r") // firecrawl: View tools, Reconnect
	s.await("Reconnected to firecrawl.")
	if strings.Contains(s.text(), "MCP · @") {
		t.Errorf("the menu stayed open after the reconnect:\n%s", s.dump())
	}
}

// openHiggsfield opens the menu and the needs-auth server's detail view.
func openHiggsfield(t *testing.T) *screen {
	t.Helper()
	withScriptedAgent(t, scriptMCP)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 120, 36)
	s.await("ready")
	s.send("/mcp\r")
	s.await("needs sign-in")
	s.send("\x1b[B\r") // down to higgsfield (second by name), open it
	s.await("Authenticate")
	return s
}

// Authenticate hands the real terminal to claude's own sign-in: what is typed
// reaches it (a pipe would have been refused), Wake comes back afterwards, and
// the agent is reconnected on the new login.
func TestAuthenticateHandsTheTerminalToTheSignInAndComesBack(t *testing.T) {
	s := openHiggsfield(t)
	s.send("\r")
	s.await("Signing in to higgsfield for Wake")
	s.await("Paste the redirect URL here")
	s.send("hello\r")
	// Wake has the terminal back, the agent reconnected, and the refreshed
	// detail view shows the server connected.
	s.await("Signed in and connected to higgsfield.")
	if got := s.text(); strings.Contains(got, "stdin isn't a terminal") {
		t.Fatalf("the sign-in was handed a pipe, not the terminal:\n%s", s.dump())
	}
}

// ⌃C at the sign-in's prompt is the sign-in's: it cancels that, and Wake - which
// the same two bytes would close outright once it has the terminal back - stays.
func TestCtrlCAtTheSignInCancelsItAndNotWake(t *testing.T) {
	s := openHiggsfield(t)
	s.send("\r")
	s.await("Paste the redirect URL here")
	s.send("\x03\x03")
	s.await("did not finish")
	// A fragment: the whole line is wider than the screen and would wrap.
	if got := s.text(); strings.Contains(got, "closed without parking anything") {
		t.Fatalf("⌃C⌃C at the child's prompt fired Wake's emergency exit:\n%s", s.dump())
	}
}

// ⌃W closes the conversation's pane with the /mcp menu open over it: the menu
// used to swallow the key (BUG-84), so the pane stayed.
func TestCtrlWClosesThePaneWithTheMCPMenuOpen(t *testing.T) {
	withScriptedAgent(t, scriptMCP)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 140, 40)
	s.await("ready")
	name := s.agentName()
	s.send("/mcp\r")
	s.await("needs sign-in")
	s.await("MCP · @" + name)
	s.send("\x17") // ⌃W
	s.awaitGone("MCP · @" + name)
	// The conversation's pane went with it: its composer, labelled with the
	// agent's name, is no longer drawn.
	s.awaitGone("@" + name + " ─╮")
	if !strings.Contains(s.text(), "main chat") {
		t.Errorf("main chat is not on screen after the pane closed:\n%s", s.dump())
	}
}

// ⌃W with a completion menu open closed the pane by way of a panic (BUG-85).
func TestCtrlWWithACompletionMenuOpenClosesThePaneOnScreen(t *testing.T) {
	withScriptedAgent(t, scriptMCP)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 140, 40)
	s.await("ready")
	name := s.agentName()
	s.send("/mc")
	s.await("complete")
	s.send("\x17")
	s.awaitGone("@" + name + " ─╮")
	if !strings.Contains(s.text(), "main chat") {
		t.Errorf("the program is not showing main chat after ⌃W over a completion menu:\n%s", s.dump())
	}
}
