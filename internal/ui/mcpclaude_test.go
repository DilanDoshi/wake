package ui

// /mcp as Claude Code draws it (2.1.354, observed in a real terminal against
// scratch servers): the list, a server's page, its tools, and the actions that
// end in a line. The expected rows are written out, since the point is that
// they are the same words in the same places.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// menuLines is the menu's own rows at a width: the box's borders and its one
// column of padding taken off, the right edge trimmed.
func menuLines(m MCPMenu, width, rows int) []string {
	var out []string
	for _, line := range strings.Split(stripANSI(m.View(width, rows)), "\n") {
		if strings.HasPrefix(line, "╭") || strings.HasPrefix(line, "╰") {
			continue
		}
		line = strings.TrimSuffix(strings.TrimPrefix(line, "│"), "│")
		out = append(out, strings.TrimRight(strings.TrimPrefix(line, " "), " "))
	}
	return out
}

func menuOf(servers ...core.MCPServerStatus) MCPMenu {
	return MCPMenu{Session: "s1", Name: "alex", Loaded: true, Servers: servers}
}

func linesEqual(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rows differ.\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

var (
	mcpDemob = core.MCPServerStatus{Name: "demob-testing", State: core.MCPConnected, Scope: core.MCPScopeLocal, Target: "https://api.example.test/mcp/t/demob", Remote: true,
		Location: "~/.claude.json [project: ~/Documents/app]", Tools: manyTools(13)}
)

func manyTools(n int) []core.MCPTool {
	tools := make([]core.MCPTool, n)
	for i := range tools {
		tools[i] = core.MCPTool{Name: "tool_" + string(rune('a'+i))}
	}
	return tools
}

func pageOf(s core.MCPServerStatus, width int) []string {
	m := menuOf(s)
	m.Server, m.Level = s.Name, mcpDetail
	return menuLines(m, width, 60)
}

// A connected remote server, the page the owner showed: the same rows, the same
// actions in the same order. Protocol is not here: a headless session does not say.
func TestAConnectedRemoteServersPageIsClaudeCodes(t *testing.T) {
	linesEqual(t, pageOf(mcpDemob, 100), []string{
		"demob-testing",
		"MCP server",
		"",
		"Status:           ✔ connected",
		"URL:              https://api.example.test/mcp/t/demob",
		"Config location:  ~/.claude.json [project: ~/Documents/app]",
		"Capabilities:     13 tools",
		"",
		"❯ View tools",
		"  Re-authenticate",
		"  Clear authentication",
		"  Reconnect",
		"  Disable in this project",
		"  Back",
		"",
		"↑/↓ to navigate · enter to select · esc to go back",
	})
}

func TestAFailedServersPageSaysWhyAndWrapsUnderItsValue(t *testing.T) {
	s := core.MCPServerStatus{Name: "local-broken", State: core.MCPFailed, Scope: core.MCPScopeLocal,
		Target: "/nonexistent/mcp-server", Location: "~/.claude.json [project: ~/Documents/app]",
		Error: "ENOENT: no such file or directory, posix_spawn '/nonexistent/mcp-server'"}
	linesEqual(t, pageOf(s, 60), []string{
		"local-broken",
		"MCP server",
		"",
		"Status:           ✘ failed",
		"Issue:            ENOENT: no such file or directory,",
		"                  posix_spawn '/nonexistent/mcp-server'",
		"Command:          /nonexistent/mcp-server",
		"Config location:  ~/.claude.json [project:",
		"                  ~/Documents/app]",
		"",
		"❯ Reconnect",
		"  Disable in this project",
		"  Back",
		"",
		"↑/↓ to navigate · enter to select · esc to go back",
	})
}

func TestEveryKindOfServerGetsItsOwnActionsAndRows(t *testing.T) {
	user := func(name, state string, remote bool, tools int) core.MCPServerStatus {
		return core.MCPServerStatus{Name: name, State: state, Scope: core.MCPScopeUser, Location: "~/.claude.json", Tools: manyTools(tools), Remote: remote, Target: "x"}
	}
	for _, c := range []struct {
		name      string
		s         core.MCPServerStatus
		rows      []string // the rows after the name, in order, which must all be there
		actions   []string
		notShowns []string
	}{
		{"pending", user("slow", core.MCPPending, false, 0), []string{"Status:           ◯ connecting…"},
			[]string{"Reconnect", "Disable in this project", "Back"}, []string{"Capabilities:", "Issue:"}},
		{"needs sign-in", user("oauth", core.MCPNeedsAuth, true, 0), []string{"Status:           ⚠ needs sign-in", "URL:              x"},
			[]string{"Authenticate", "Disable in this project", "Back"}, []string{"Reconnect", "Capabilities:"}},
		{"connected with no tools", user("bare", core.MCPConnected, false, 0), []string{"Command:          x", "Capabilities:     0 tools"},
			[]string{"Reconnect", "Disable in this project", "Back"}, []string{"View tools"}},
		{"failed remote", user("rem", core.MCPFailed, true, 0), []string{"Status:           ✘ failed", "URL:              x"},
			[]string{"Re-authenticate", "Clear authentication", "Reconnect", "Disable in this project", "Back"}, []string{"View tools", "Capabilities:"}},
		{"disabled", user("off", core.MCPDisabled, false, 0), []string{"Status:           ◯ disabled"},
			[]string{"Enable", "Back"}, []string{"Reconnect", "Capabilities:"}},
		{"given on the command line", core.MCPServerStatus{Name: "dyn", State: core.MCPConnected, Scope: core.MCPScopeDynamic,
			Target: "python3 x", Location: "Dynamically configured", Tools: manyTools(2)},
			[]string{"Config location:  Dynamically configured", "Capabilities:     2 tools"},
			[]string{"View tools", "Reconnect", "Disable in this project", "Back"}, []string{"Command:"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := pageOf(c.s, 100)
			if hint := got[len(got)-1]; hint != "↑/↓ to navigate · enter to select · esc to go back" {
				t.Fatalf("the page does not end on Claude's key line: %q", hint)
			}
			got = got[:len(got)-2] // the key line and the blank above it
			text := strings.Join(got, "\n")
			at := 0
			for _, row := range c.rows {
				i := strings.Index(text[at:], row)
				if i < 0 {
					t.Fatalf("no %q (in order) in:\n%s", row, text)
				}
				at += i
			}
			var acts []string
			// The actions are the rows after the last blank line, the cursor on the first.
			tail := got[lastBlank(got)+1:]
			for _, line := range tail {
				acts = append(acts, strings.TrimPrefix(strings.TrimPrefix(line, "❯ "), "  "))
			}
			if strings.Join(acts, "|") != strings.Join(c.actions, "|") {
				t.Errorf("actions = %v, want %v", acts, c.actions)
			}
			if !strings.HasPrefix(tail[0], "❯ ") {
				t.Errorf("the cursor is not on the first action: %q", tail[0])
			}
			for _, w := range c.notShowns {
				if strings.Contains(text, w) {
					t.Errorf("the page shows %q, which Claude's does not for this server:\n%s", w, text)
				}
			}
		})
	}
}

func lastBlank(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i] == "" {
			return i
		}
	}
	return -1
}

// The list: Project, Local, User, then every other scope under "Other MCPs";
// each group by name; a tail only where there is something to say; the tails in
// one column.
func TestTheListIsClaudeCodes(t *testing.T) {
	loc := func(s core.MCPServerStatus, where string) core.MCPServerStatus { s.Location = where; return s }
	m := menuOf(
		loc(core.MCPServerStatus{Name: "user-slow", State: core.MCPPending, Scope: core.MCPScopeUser}, "~/.claude.json"),
		loc(core.MCPServerStatus{Name: "user-oauth", State: core.MCPNeedsAuth, Scope: core.MCPScopeUser, Remote: true}, "~/.claude.json"),
		loc(core.MCPServerStatus{Name: "user-http-1105", State: core.MCPConnected, Scope: core.MCPScopeUser, Tools: manyTools(4)}, "~/.claude.json"),
		loc(core.MCPServerStatus{Name: "user-auth", State: core.MCPFailed, Scope: core.MCPScopeUser}, "~/.claude.json"),
		loc(core.MCPServerStatus{Name: "local-off-for-the-project", State: core.MCPDisabled, Scope: core.MCPScopeLocal}, "~/.claude.json [project: ~/Documents/app]"),
		loc(core.MCPServerStatus{Name: "local-tools", State: core.MCPConnected, Scope: core.MCPScopeLocal, Tools: manyTools(1)}, "~/.claude.json [project: ~/Documents/app]"),
		loc(core.MCPServerStatus{Name: "proj-shared", State: core.MCPConnected, Scope: core.MCPScopeProject, Tools: manyTools(2)}, "/work/app/.mcp.json"),
		loc(core.MCPServerStatus{Name: "dyn-flag", State: core.MCPConnected, Scope: core.MCPScopeDynamic, Tools: manyTools(2)}, "Dynamically configured"),
	)
	linesEqual(t, menuLines(m, 100, 60), []string{
		"MCP servers",
		"8 servers",
		"",
		"  Project MCPs (/work/app/.mcp.json)",
		"❯ ✔ proj-shared      2 tools",
		"",
		"  Local MCPs (~/.claude.json [project: ~/Documents/app])",
		"  ◯ local-off-for-the-project",
		"  ✔ local-tools      1 tool",
		"",
		"  User MCPs (~/.claude.json)",
		"  ✘ user-auth",
		"  ✔ user-http-1105   4 tools",
		"  ⚠ user-oauth       needs sign-in",
		"  … user-slow",
		"",
		"  Other MCPs",
		"  ✔ dyn-flag         2 tools",
		"",
		"Learn more: https://code.claude.com/docs/en/mcp",
		"",
		"↑/↓ to navigate · enter to view · esc to close",
	})
}

func TestTheListCutsALongHeaderWithAnEllipsis(t *testing.T) {
	m := menuOf(core.MCPServerStatus{Name: "a", State: core.MCPConnected, Scope: core.MCPScopeLocal,
		Location: "~/.claude.json [project: ~/Documents/a/very/long/project/directory/name]"})
	for _, line := range menuLines(m, 50, 30) {
		if strings.HasPrefix(strings.TrimSpace(line), "Local MCPs") && !strings.HasSuffix(line, "…") {
			t.Errorf("the header is not cut with …: %q", line)
		}
	}
}

func TestTheToolListAndATool(t *testing.T) {
	s := core.MCPServerStatus{Name: "claude.ai Slack", State: core.MCPConnected, Scope: core.MCPScopeClaudeAI,
		Tools: []core.MCPTool{{Name: "search", ReadOnly: true}, {Name: "post-message"}}}
	m := menuOf(s)
	m.Server, m.Level = s.Name, mcpTools
	linesEqual(t, menuLines(m, 100, 30), []string{
		"Tools for claude.ai Slack",
		"2 tools",
		"",
		"❯ search  read-only",
		"  post-message",
		"",
		"↑/↓ to navigate · enter to view · esc to go back",
	})
	m.Level, m.Action = mcpTool, 0
	linesEqual(t, menuLines(m, 100, 30), []string{
		"search",
		"claude.ai Slack",
		"",
		"Tool name:  search",
		"Full name:  mcp__claude_ai_Slack__search",
		"Behavior:   read-only",
		"",
		"Its description and parameters are not available from a headless session.",
		"",
		"esc to go back",
	})
	m.Action = 1
	if text := strings.Join(menuLines(m, 100, 30), "\n"); strings.Contains(text, "Behavior") || !strings.Contains(text, "mcp__claude_ai_Slack__post-message") {
		t.Errorf("a tool that changes things shows no behaviour row, and its full name keeps its hyphen:\n%s", text)
	}
}

func TestTheKeyLinesAreClaudeCodes(t *testing.T) {
	for level, want := range map[mcpLevel]string{
		mcpList:   "↑/↓ to navigate · enter to view · esc to close",
		mcpDetail: "↑/↓ to navigate · enter to select · esc to go back",
		mcpTools:  "↑/↓ to navigate · enter to view · esc to go back",
		mcpTool:   "esc to go back",
	} {
		if got := (MCPMenu{Level: level}).keyHint(); got != want {
			t.Errorf("level %d key line = %q, want %q", level, got, want)
		}
	}
}

func TestHomeIsWrittenAsATilde(t *testing.T) {
	const home = "/Users/someone"
	t.Setenv("HOME", home)
	for in, want := range map[string]string{
		"/Users/someone/.claude.json":                                         "~/.claude.json",
		"/Users/someone/.claude.json [project: /Users/someone/Documents/app]": "~/.claude.json [project: ~/Documents/app]",
		"/Users/someone/.claude.json [project: /Users/someone]":               "~/.claude.json [project: ~]",
		home + "2/.claude.json":                                               home + "2/.claude.json", // another directory with the same start
		"/srv/app/.mcp.json":                                                  "/srv/app/.mcp.json",
		"Dynamically configured":                                              "Dynamically configured",
		"":                                                                    "",
		"/Users/someone/.claude.json [project: /srv/Users/someone/x": "~/.claude.json [project: /srv/Users/someone/x", // the daemon never writes it unclosed; only the file is shortened
	} {
		if got := tildePaths(in); got != want {
			t.Errorf("tildePaths(%q) = %q, want %q", in, got, want)
		}
	}
}

// ---- the actions that end in a line

var mcpRemote = core.MCPServerStatus{Name: "linear", State: core.MCPConnected, Scope: core.MCPScopeUser,
	Target: "https://mcp.linear.app/mcp", Remote: true, Location: "~/.claude.json", Tools: manyTools(2)}

// claudeOnPath puts a `claude` first on PATH that records its arguments and
// directory in a file and exits with code, printing out.
func claudeOnPath(t *testing.T, code int, out string) (record string) {
	t.Helper()
	dir := t.TempDir()
	record = filepath.Join(dir, "argv")
	script := "#!/bin/sh\npwd > " + record + ".pwd\necho \"$@\" > " + record + "\necho '" + out + "'\nexit " + string(rune('0'+code)) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return record
}

// remoteMenu is alex's menu on one connected remote server, its page open and the
// cursor on action n.
func remoteMenu(t *testing.T, n int) (App, *recorder) {
	t.Helper()
	a, rec := mcpDM(t)
	a = deliver(a, serversReply("s1", mcpRemote))
	rec.taken(t)
	a = pressMenu(a, keyEnter)
	for range n {
		a = pressMenu(a, keyDown)
	}
	return a, rec
}

func TestReauthenticateHandsTheTerminalToClaudesSignIn(t *testing.T) {
	a, _ := remoteMenu(t, 1) // View tools, Re-authenticate
	var ran []*exec.Cmd
	a = a.WithHandOver(fakeHandOver{&ran}.handOver)
	pressKey(a, keyEnter)
	if len(ran) != 1 || strings.Join(ran[0].Args, " ") != "claude mcp login linear" {
		t.Fatalf("ran %v, want claude's sign-in for linear", ran)
	}
}

// Clear authentication is claude's own sign-out, run once. A session still holds
// the token it had, so it is told to reconnect, which is what makes the
// sentence true; the menu closes on Claude's words.
func TestClearAuthenticationSignsOutAndReconnects(t *testing.T) {
	record := claudeOnPath(t, 0, "")
	a, rec := remoteMenu(t, 2) // View tools, Re-authenticate, Clear authentication
	a, cmd := pressKey(a, keyEnter)
	if !strings.Contains(shown(a), "clearing authentication") {
		t.Errorf("nothing says the sign-out is running:\n%s", shown(a))
	}
	msg := runCmd(t, cmd)
	if got, _ := os.ReadFile(record); strings.TrimSpace(string(got)) != "mcp logout linear" {
		t.Fatalf("claude was run as %q, want `mcp logout linear`", got)
	}
	m, cmd := a.Update(msg)
	drainBatch(cmd)
	a = m.(App)
	if strings.Contains(shown(a), mcpTitle) {
		t.Errorf("a cleared server left the menu open:\n%s", shown(a))
	}
	if n := latestNotice(t); n != "Authentication cleared for linear. linear requires authentication. Use the 'Authenticate' option." {
		t.Errorf("notice = %q, want Claude's sentence", n)
	}
	if got := sentKinds(rec.taken(t)); !contains(got, rpc.FrameMCPReconnect+" s1 linear") {
		t.Errorf("the session was not told to reconnect: %v", got)
	}
}

func TestAClearThatFailedStaysOnThePageAndSaysWhy(t *testing.T) {
	claudeOnPath(t, 1, "no stored credentials")
	a, rec := remoteMenu(t, 2)
	a, cmd := pressKey(a, keyEnter)
	m, cmd := a.Update(runCmd(t, cmd))
	drainBatch(cmd)
	a = m.(App)
	if view := shown(a); !strings.Contains(view, "✘ no stored credentials") || !strings.Contains(view, "Clear authentication") {
		t.Errorf("a failed sign-out is not on the page:\n%s", view)
	}
	if got := rec.taken(t); len(got) != 0 {
		t.Errorf("a failed sign-out still reconnected: %v", sentKinds(got))
	}
}

func TestAClearRefusesANameThatReadsAsAFlag(t *testing.T) {
	record := claudeOnPath(t, 0, "")
	a, _ := mcpDM(t)
	odd := mcpRemote
	odd.Name = "--help"
	a = deliver(a, serversReply("s1", odd))
	a = pressMenu(a, keyEnter)
	a = pressMenu(pressMenu(a, keyDown), keyDown)
	_, cmd := pressKey(a, keyEnter)
	if cmd != nil {
		drainBatch(cmd)
	}
	if _, err := os.Stat(record); err == nil {
		t.Error("claude was run for a server named like a flag")
	}
}

// A sign-in's reconnect closes the menu too, but the line is the sign-in's: the
// sweep says "Signed in and connected", never "Reconnected".
func TestASignInThatReconnectedClosesTheMenuOnItsOwnSentence(t *testing.T) {
	a, rec := loadedMenu(t)
	var ran []*exec.Cmd
	a = a.WithHandOver(fakeHandOver{&ran}.handOver)
	a, _ = pressKey(openDetail(t, a, 3), keyEnter) // higgsfield: Authenticate
	m, cmd := a.Update(mcpSignedInMsg{Session: "s1", Server: "higgsfield"})
	drainBatch(cmd)
	a = m.(App)
	rec.taken(t)
	notice.Reset()
	a = deliver(a, serversReply("s2", mcpFirecrawl)) // bea and cy are not stuck on it
	a = deliver(a, serversReply("s3", mcpFirecrawl))
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskReconnect, Server: "higgsfield"}))
	if strings.Contains(shown(a), mcpTitle) {
		t.Errorf("the menu stayed open after the sign-in's reconnect:\n%s", shown(a))
	}
	if n := latestNotice(t); !strings.HasPrefix(n, "Signed in and connected to higgsfield.") {
		t.Errorf("notice = %q, want the sign-in's sentence", n)
	}
}

func TestBackReturnsToTheList(t *testing.T) {
	a, _ := loadedMenu(t)
	a = openDetail(t, a, 2) // firecrawl: View tools, Reconnect, Disable, Back
	for range 3 {
		a = pressMenu(a, keyDown)
	}
	if view := shown(pressMenu(a, keyEnter)); !strings.Contains(view, "4 servers") || strings.Contains(view, "Status:") {
		t.Errorf("Back did not return to the list:\n%s", view)
	}
}

func TestATooAnswersAToolsPage(t *testing.T) {
	a, _ := loadedMenu(t)
	a = pressMenu(openDetail(t, a, 2), keyEnter) // firecrawl: View tools
	a = pressMenu(pressMenu(a, keyDown), keyEnter)
	text := menuText(a)
	for _, want := range []string{"firecrawl_search", "Tool name:  firecrawl_search", "Full name:  mcp__firecrawl__firecrawl_search", "Behavior:   read-only"} {
		if !strings.Contains(text, want) {
			t.Errorf("the tool's page lacks %q:\n%s", want, text)
		}
	}
	if view := menuText(pressMenu(a, keyEsc)); !strings.Contains(view, "Tools for firecrawl") {
		t.Errorf("esc did not return to the tool list:\n%s", view)
	}
}
