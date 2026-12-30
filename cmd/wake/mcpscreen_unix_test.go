//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hinshun/vt10x"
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
			// One whole frame: a read as soon as the first row shows can see the page
			// drawn over the list's rows.
			page := strings.Join(s.awaitFrame("the server's page", func(rows []string) bool {
				return strings.Contains(strings.Join(rows, "\n"), "Config location:")
			}), "\n")
			for _, want := range []string{"firecrawl", "MCP server", "Status:", "✔ connected", "Command:", "npx -y firecrawl-mcp",
				"Config location:", "~/.claude.json", "Capabilities:", "1 tool", "❯ View tools", "Reconnect", "Disable in this project", "Back",
				"enter to select · esc to go back"} {
				if !strings.Contains(page, want) {
					t.Errorf("at %d columns the page does not show %q:\n%s", cols, want, s.dump())
				}
			}
			if strings.Contains(page, "Authenticate") {
				t.Errorf("a local server offers a sign-in:\n%s", s.dump())
			}
		})
	}
}

// A remote server offers both ways to change its sign-in; Clear authentication
// asks the session to sign out and closes the menu on Claude's sentence.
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

// openHiggsfield opens the menu and the needs-auth server's detail view, with a browser that opens
// nothing (the fake `open`, whose log is returned) and a file that, once it exists, is the operator
// approving the sign-in. A real `open` must never be on a sign-in test's PATH: the page asks for one.
func openHiggsfield(t *testing.T) (s *screen, opened, approve string) {
	t.Helper()
	withScriptedAgent(t, scriptMCP)
	g := withFakeGh(t)
	approve = filepath.Join(t.TempDir(), "approved")
	t.Setenv(approveEnv, approve)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s = startWakeInAConversation(t, 120, 36)
	s.await("ready")
	s.send("/mcp\r")
	s.await("needs sign-in")
	s.send("\x1b[B\r") // down to higgsfield (second by name), open it
	s.await("Authenticate")
	return s, g.log, approve
}

// mouseReporting is whether the terminal the screen emulates is being asked for mouse reports.
func mouseReporting(s *screen) bool {
	s.term.Lock()
	defer s.term.Unlock()
	return s.term.Mode()&vt10x.ModeMouseMask != 0
}

// awaitOpened waits for the fake browser opener to have been handed an address with want in it.
func awaitOpened(t *testing.T, log, want string) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		if raw, _ := os.ReadFile(log); strings.Contains(string(raw), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	raw, _ := os.ReadFile(log)
	t.Fatalf("the browser was never asked to open %q (asked: %q)", want, raw)
}

// Authenticate signs in on Wake's own screen: the page shows the link, the browser is asked to open it, the
// window is never handed away - and when the browser approves, success appears on its own and the page
// closes on Claude's sentence.
func TestAuthenticateSignsInOnWakesOwnScreen(t *testing.T) {
	s, opened, approve := openHiggsfield(t)
	if !mouseReporting(s) {
		t.Fatal("the terminal is not being asked for mouse reports before the sign-in")
	}
	s.send("\r")
	s.await("Waiting for you to sign in")
	s.await("http://127.0.0.1:18931/authorize")
	awaitOpened(t, opened, "http://127.0.0.1:18931/authorize")
	for _, want := range []string{"Authenticate with higgsfield", "esc to cancel", "paste the URL"} {
		if !strings.Contains(s.text(), want) {
			t.Errorf("the sign-in page does not show %q:\n%s", want, s.dump())
		}
	}
	if err := os.WriteFile(approve, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.await("Signed in and connected to higgsfield.")
	if got := s.text(); strings.Contains(got, "Signing in to higgsfield for Wake") || strings.Contains(got, "MCP · higgsfield") {
		t.Errorf("the screen was handed away, or the page stayed:\n%s", s.dump())
	}
	if !mouseReporting(s) {
		t.Error("the terminal stopped being asked for mouse reports after the sign-in")
	}
}

// esc stops waiting: back on the server's page with what stopping leaves, the window still Wake's.
func TestEscStopsTheSignInWait(t *testing.T) {
	s, _, _ := openHiggsfield(t)
	s.send("\r")
	s.await("Waiting for you to sign in")
	s.send("\x1b")
	s.await("Stopped waiting.")
	if got := s.text(); strings.Contains(got, "Waiting for you to sign in") || !strings.Contains(got, "❯ Authenticate") || !strings.Contains(got, "later approval") {
		t.Errorf("esc did not go back to the server's page:\n%s", s.dump())
	}
	if !mouseReporting(s) {
		t.Error("mouse reporting went with the sign-in page")
	}
}

// ⌃C on the page is the page's: it stops waiting, parks nobody, and Wake - which two of them in a row would
// close outright - stays.
func TestCtrlCOnTheSignInPageCancelsItAndParksNobody(t *testing.T) {
	s, _, _ := openHiggsfield(t)
	s.send("\r")
	s.await("Waiting for you to sign in")
	s.send("\x03")
	s.await("Stopped waiting.")
	if got := s.text(); strings.Contains(got, "parked") || strings.Contains(got, "closed without parking anything") {
		t.Fatalf("⌃C on the sign-in page parked an agent or closed Wake:\n%s", got)
	}
}

// A pasted redirect address claude accepts is followed by a reconnect, and that is the sign-in.
func TestAPastedAddressSignsIn(t *testing.T) {
	s, _, _ := openHiggsfield(t)
	s.send("\r")
	s.await("Waiting for you to sign in")
	s.send("http://localhost:51539/callback?code=good&state=fakestate\r")
	s.await("Signed in and connected to higgsfield.")
	if got := s.text(); strings.Contains(got, "MCP · higgsfield") {
		t.Errorf("the page stayed after the paste was accepted:\n%s", s.dump())
	}
}

// One claude refuses stays on the page in claude's own words, and the box takes another.
func TestARefusedPasteStaysOnThePage(t *testing.T) {
	s, _, _ := openHiggsfield(t)
	s.send("\r")
	s.await("Waiting for you to sign in")
	s.send("http://localhost:1/callback?code=bad&state=x\r")
	s.await("Callback URL not accepted")
	if got := s.text(); !strings.Contains(got, "Waiting for you to sign in") {
		t.Errorf("a refused paste left the page:\n%s", s.dump())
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
