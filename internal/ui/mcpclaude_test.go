package ui

// /mcp as Claude Code draws it (2.1.354, observed in a real terminal against
// scratch servers): the list, a server's page, its tools, and the actions that
// end in a line. The expected rows are written out, since the point is that
// they are the same words in the same places.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	mcpDemob = core.MCPServerStatus{Name: "demob-testing", State: core.MCPConnected, Scope: core.MCPScopeLocal, Target: "https://api.example.test/mcp/t/demob",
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
		target := "python3 x" // a command, or a URL
		if remote {
			target = "https://x.example/mcp"
		}
		return core.MCPServerStatus{Name: name, State: state, Scope: core.MCPScopeUser, Location: "~/.claude.json", Tools: manyTools(tools), Target: target}
	}
	for _, c := range []struct {
		name      string
		s         core.MCPServerStatus
		rows      []string // the rows after the name, in order, which must all be there
		actions   []string
		notShowns []string
	}{
		{"pending", user("slow", core.MCPPending, false, 0), []string{"Status:           ◯ connecting…"},
			[]string{"Reconnect", "Disable in this project", "Back"}, []string{"Capabilities:"}},
		{"needs sign-in", user("oauth", core.MCPNeedsAuth, true, 0), []string{"Status:           ⚠ needs sign-in", "URL:              https://x.example/mcp"},
			[]string{"Authenticate", "Disable in this project", "Back"}, []string{"Reconnect", "Capabilities:"}},
		{"connected with no tools", user("bare", core.MCPConnected, false, 0), []string{"Command:          python3 x", "Capabilities:     0 tools"},
			[]string{"Reconnect", "Disable in this project", "Back"}, []string{"View tools"}},
		{"failed remote", user("rem", core.MCPFailed, true, 0), []string{"Status:           ✘ failed", "URL:              https://x.example/mcp"},
			[]string{"Re-authenticate", "Clear authentication", "Reconnect", "Disable in this project", "Back"}, []string{"View tools", "Capabilities:"}},
		{"disabled", user("off", core.MCPDisabled, false, 0), []string{"Status:           ◯ disabled"},
			[]string{"Enable", "Back"}, []string{"Reconnect", "Capabilities:"}},
		{"claude.ai connector", core.MCPServerStatus{Name: "claude.ai Docs", State: core.MCPConnected, Scope: core.MCPScopeClaudeAI, Target: "https://connector.example/mcp", Tools: manyTools(1)},
			[]string{"Capabilities:     1 tool"}, []string{"View tools", "Reconnect", "Disable in this project", "Back"}, []string{"Re-authenticate", "Clear authentication"}},
		{"remote and given on the command line", core.MCPServerStatus{Name: "dynrem", State: core.MCPConnected, Scope: core.MCPScopeDynamic, Target: "https://dyn.example/mcp", Tools: manyTools(1)},
			[]string{"URL:              https://dyn.example/mcp"}, []string{"View tools", "Reconnect", "Disable in this project", "Back"}, []string{"Re-authenticate", "Clear authentication"}},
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
		loc(core.MCPServerStatus{Name: "user-oauth", State: core.MCPNeedsAuth, Scope: core.MCPScopeUser, Target: "https://oauth.example/mcp"}, "~/.claude.json"),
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
	Target: "https://mcp.linear.app/mcp", Location: "~/.claude.json", Tools: manyTools(2)}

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
	if got, _ := os.ReadFile(record); strings.TrimSpace(string(got)) != "mcp logout -- linear" {
		t.Fatalf("claude was run as %q, want `mcp logout -- linear`", got)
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

// A name that reads as a flag is a name after the dashes, never an option.
func TestAServerNamedLikeAFlagIsSignedOutAfterTheDashes(t *testing.T) {
	record := claudeOnPath(t, 0, "")
	a, _ := mcpDM(t)
	odd := mcpRemote
	odd.Name = "--help"
	a = deliver(a, serversReply("s1", odd))
	a = pressMenu(a, keyEnter)
	a = pressMenu(pressMenu(a, keyDown), keyDown)
	_, cmd := pressKey(a, keyEnter)
	runCmd(t, cmd)
	if got, _ := os.ReadFile(record); strings.TrimSpace(string(got)) != "mcp logout -- --help" {
		t.Errorf("claude was run as %q, want the name after the dashes", got)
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

// ---- what a refresh, a gap or a late result may not disturb

func refreshed(a App, servers ...core.MCPServerStatus) App {
	return deliver(a, serversReply("s1", servers...))
}

// A refused Reconnect asks for a fresh list, and a failed server has fewer
// actions than the connected one had; the cursor stays on Reconnect, so the
// retry is a retry and not a Disable.
func TestARetryAfterAFailedReconnectIsStillAReconnect(t *testing.T) {
	a, rec := remoteMenu(t, 3) // View tools, Re-authenticate, Clear authentication, Reconnect
	a = pressMenu(a, keyEnter)
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskReconnect, Server: "linear", Error: "down"}))
	failed := mcpRemote
	failed.State, failed.Tools, failed.Error = core.MCPFailed, nil, "connection refused"
	a = refreshed(a, failed) // no View tools now: every action moved up one row
	rec.taken(t)
	pressMenu(a, keyEnter)
	if got := rec.taken(t); len(got) != 1 || got[0].Kind != rpc.FrameMCPReconnect {
		t.Fatalf("the retry wrote %v, want another reconnect", sentKinds(got))
	}
}

// signedInWaiting is alex's menu on higgsfield just after a finished sign-in: the
// menu waits on that sign-in's reconnect.
func signedInWaiting(t *testing.T) (App, *recorder) {
	t.Helper()
	a, rec := loadedMenu(t)
	var ran []*exec.Cmd
	a = a.WithHandOver(fakeHandOver{&ran}.handOver)
	a, _ = pressKey(openDetail(t, a, 3), keyEnter) // higgsfield: Authenticate
	m, cmd := a.Update(mcpSignedInMsg{Session: "s1", Server: "higgsfield"})
	drainBatch(cmd)
	rec.taken(t)
	notice.Reset()
	return m.(App), rec
}

// reconnectsAndSays presses Reconnect on the page showing server, at the position
// pos, and delivers the answer: the notice it left.
func reconnectsAndSays(t *testing.T, a App, server string, pos int) string {
	t.Helper()
	for range pos {
		a = pressMenu(a, keyDown)
	}
	a = pressMenu(a, keyEnter)
	notice.Reset()
	deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskReconnect, Server: server}))
	return latestNotice(t)
}

// A finished sign-in's flag goes with the wait it belongs to, wherever that wait
// ends: a gap, a refusal, or another server opened. A later reconnect is the
// operator's own, and says so.
func TestASignInsFlagDoesNotOutliveItsWait(t *testing.T) {
	connected := mcpHiggsfield
	connected.State, connected.Tools = core.MCPConnected, manyTools(1)
	t.Run("a gap", func(t *testing.T) {
		a, _ := signedInWaiting(t)
		a = a.notedGap(3)
		a, _ = a.settle()
		a = refreshed(a, mcpFirecrawl, connected) // View tools, Re-authenticate, Clear authentication, Reconnect
		if n := reconnectsAndSays(t, a, "higgsfield", 3); n != "Reconnected to higgsfield." {
			t.Errorf("after a gap a manual reconnect said %q", n)
		}
	})
	t.Run("a refusal", func(t *testing.T) {
		a, _ := signedInWaiting(t)
		a = a.mcpRefused("s1", "queue full")
		a = refreshed(a, mcpFirecrawl, connected)
		if n := reconnectsAndSays(t, a, "higgsfield", 3); n != "Reconnected to higgsfield." {
			t.Errorf("after a refusal a manual reconnect said %q", n)
		}
	})
	t.Run("another server opened", func(t *testing.T) {
		a, _ := signedInWaiting(t)
		a = pressMenu(a, keyEsc)
		a = pressMenu(pressMenu(a, keyUp), keyEnter) // firecrawl: View tools, Reconnect
		if n := reconnectsAndSays(t, a, "firecrawl", 1); n != "Reconnected to firecrawl." {
			t.Errorf("on another server a manual reconnect said %q", n)
		}
	})
}

// A tool stays on the page across a refresh (a gap or a reattach asks for one),
// and goes back to the list only when it is gone.
func TestARefreshKeepsTheToolOnThePage(t *testing.T) {
	big := core.MCPServerStatus{Name: "ledger", State: core.MCPConnected, Scope: core.MCPScopeUser, Location: "~/.claude.json", Tools: manyTools(12)}
	a, _ := mcpDM(t)
	a = deliver(a, serversReply("s1", big))
	a = pressMenu(a, keyEnter) // the page
	a = pressMenu(a, keyEnter) // View tools
	for range 9 {
		a = pressMenu(a, keyDown)
	}
	a = pressMenu(a, keyEnter) // tool_j, the tenth
	if !strings.Contains(menuText(a), "Tool name:  tool_j") {
		t.Fatalf("not on the tenth tool:\n%s", menuText(a))
	}
	a = refreshed(a, big)
	if !strings.Contains(menuText(a), "Tool name:  tool_j") {
		t.Errorf("a refresh moved the page to another tool:\n%s", menuText(a))
	}
	few := big
	few.Tools = manyTools(3)
	a = refreshed(a, few)
	if text := menuText(a); strings.Contains(text, "Tool name:") || !strings.Contains(text, "Tools for ledger") {
		t.Errorf("a tool that is gone left a blank page, not the tool list:\n%s", text)
	}
}

// Only the page scrolls: the key line stays under it and the title names the
// server, so a short pane never loses either.
func TestAShortPaneKeepsTheKeyLineAndTheServersName(t *testing.T) {
	m := menuOf(mcpDemob)
	m.Server, m.Level = mcpDemob.Name, mcpDetail
	for _, rows := range []int{6, 8, 10, 14} {
		view := stripANSI(m.View(100, rows))
		if h := strings.Count(view, "\n") + 1; h > rows {
			t.Errorf("at %d rows the menu is %d tall", rows, h)
		}
		if !strings.Contains(view, "esc to go back") || !strings.Contains(view, "MCP · demob-testing · @alex") {
			t.Errorf("at %d rows the key line or the server's name is gone:\n%s", rows, view)
		}
	}
}

// A name wider than the pane is cut on its page's heading, not wrapped into
// rows the page was not laid out for.
func TestALongNameDoesNotMakeThePageTaller(t *testing.T) {
	long := mcpDemob
	long.Name = strings.Repeat("a-very-long-server-name-", 4)
	for _, level := range []mcpLevel{mcpDetail, mcpTools, mcpTool} {
		m := menuOf(long)
		m.Server, m.Level = long.Name, level
		if h := strings.Count(stripANSI(m.View(48, 16)), "\n") + 1; h > 16 {
			t.Errorf("level %d: a %d-character name made the menu %d rows in 16", level, len(long.Name), h)
		}
	}
}

// ---- a sign-out that finishes late

func twoServerMenu(t *testing.T) (App, *recorder) {
	t.Helper()
	other := mcpRemote
	other.Name, other.Tools = "atlas", nil
	a, rec := mcpDM(t)
	a = deliver(a, serversReply("s1", other, mcpRemote)) // atlas, linear
	rec.taken(t)
	return a, rec
}

// A result for a sign-out the menu no longer waits on settles no other action,
// and a cleared server still shows up in a list that said otherwise.
func TestASignOutThatFinishesAfterTheMenuMovedOnLeavesItAlone(t *testing.T) {
	claudeOnPath(t, 0, "")
	a, rec := twoServerMenu(t)
	a = pressMenu(pressMenu(a, keyDown), keyEnter) // linear
	a, _ = pressKey(pressMenu(pressMenu(a, keyDown), keyDown), keyEnter)
	if !strings.Contains(shown(a), "clearing authentication") {
		t.Fatalf("the sign-out is not under way:\n%s", shown(a))
	}
	a = pressMenu(a, keyEsc)
	a = pressMenu(pressMenu(a, keyUp), keyEnter) // atlas: Re-authenticate is not under way
	a = pressMenu(a, keyEnter)                   // its Reconnect... atlas has no tools: Re-authenticate, Clear, Reconnect
	rec.taken(t)

	m, cmd := a.Update(mcpSignedOutMsg{Session: "s1", Server: "linear"})
	drainBatch(cmd)
	a = m.(App)
	if !strings.Contains(shown(a), mcpTitle) {
		t.Errorf("a sign-out the menu had left closed it:\n%s", shown(a))
	}
	got := sentKinds(rec.taken(t))
	for _, want := range []string{rpc.FrameMCPList + " s1 ", rpc.FrameMCPReconnect + " s1 linear"} {
		if !contains(got, want) {
			t.Errorf("a late sign-out wrote %v, missing %q", got, want)
		}
	}
	if n := latestNotice(t); !strings.HasPrefix(n, "Authentication cleared for linear.") {
		t.Errorf("notice = %q", n)
	}
}

func TestASignOutForAnEndedSessionWritesNoReconnect(t *testing.T) {
	a, rec := remoteMenu(t, 2)
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateEnded})
	rec.taken(t)
	m, cmd := a.Update(mcpSignedOutMsg{Session: "s1", Server: "linear"})
	drainBatch(cmd)
	_ = m
	if got := rec.taken(t); len(got) != 0 {
		t.Errorf("an ended session was written %v", sentKinds(got))
	}
}

// The page reopened since (the same server, a fresh page) is not the one that
// started the sign-out, so a late failure is a notice and never lands on it.
func TestASignOutThatFailsAfterThePageWasReopenedIsANotice(t *testing.T) {
	claudeOnPath(t, 0, "")
	a, _ := twoServerMenu(t)
	a = pressMenu(pressMenu(a, keyDown), keyEnter)                       // linear
	a, _ = pressKey(pressMenu(pressMenu(a, keyDown), keyDown), keyEnter) // Clear authentication: waiting
	a = pressMenu(a, keyEsc)
	a = pressMenu(pressMenu(a, keyUp), keyEnter) // atlas
	a = pressMenu(a, keyEsc)
	a = pressMenu(pressMenu(a, keyDown), keyEnter) // linear again, a new page
	notice.Reset()
	m, _ := a.Update(mcpSignedOutMsg{Session: "s1", Server: "linear", Text: "late failure", Err: errors.New("exit status 1")})
	a = m.(App)
	if text := menuText(a); strings.Contains(text, "late failure") || !strings.Contains(text, "Status:") {
		t.Errorf("a late failure landed on the reopened page:\n%s", text)
	}
	if n := latestNotice(t); n != "linear: late failure" {
		t.Errorf("notice = %q", n)
	}
}

// ---- which remote servers get the sign-in actions: Claude Code 2.1.354's answer, per kind

// Observed in Claude's own pages: a remote server signed in with OAuth, in any scope,
// offers Re-authenticate and Clear authentication; one whose config carries static
// headers is "authenticated" by them and offers neither; one not signed in offers
// Authenticate. A session cannot say which of the first two a connected server is, so
// Wake offers the pair for every remote server but a header one (headers are in the
// status), and cannot run `claude mcp` for a server given on the command line.
func TestSignInActionsFollowTheKindOfRemoteServer(t *testing.T) {
	oauth := []mcpAction{actViewTools, actReauth, actClear, actReconnect, actDisable, actBack}
	plain := []mcpAction{actViewTools, actReconnect, actDisable, actBack}
	remote := func(scope, state, url string, headers bool) core.MCPServerStatus {
		s := core.MCPServerStatus{Name: "srv", State: state, Scope: scope, Target: url, Headers: headers}
		if state == core.MCPConnected {
			s.Tools = manyTools(2)
		}
		return s
	}
	const url = "https://host.example/mcp"
	for _, c := range []struct {
		name string
		s    core.MCPServerStatus
		want []mcpAction
	}{
		{"http, user scope", remote(core.MCPScopeUser, core.MCPConnected, url, false), oauth},
		{"http, local scope", remote(core.MCPScopeLocal, core.MCPConnected, url, false), oauth},
		{"http, project scope (.mcp.json)", remote(core.MCPScopeProject, core.MCPConnected, url, false), oauth},
		{"http on a plain address", remote(core.MCPScopeUser, core.MCPConnected, "http://127.0.0.1:8931/mcp", false), oauth},
		{"a ws:// address", remote(core.MCPScopeUser, core.MCPConnected, "ws://host.example/mcp", false), oauth},
		{"a wss:// address", remote(core.MCPScopeUser, core.MCPConnected, "wss://host.example/mcp", false), oauth},
		{"a capitalised scheme", remote(core.MCPScopeUser, core.MCPConnected, "HTTPS://host.example/mcp", false), oauth},
		{"sse that failed", remote(core.MCPScopeUser, core.MCPFailed, "http://host.example/sse", false),
			[]mcpAction{actReauth, actClear, actReconnect, actDisable, actBack}},
		{"static headers, user scope", remote(core.MCPScopeUser, core.MCPConnected, url, true), plain},
		{"static headers, project scope", remote(core.MCPScopeProject, core.MCPConnected, url, true), plain},
		{"needs sign-in, user scope", remote(core.MCPScopeUser, core.MCPNeedsAuth, url, false), []mcpAction{actAuth, actDisable, actBack}},
		{"needs sign-in, local scope", remote(core.MCPScopeLocal, core.MCPNeedsAuth, url, false), []mcpAction{actAuth, actDisable, actBack}},
		{"needs sign-in, project scope", remote(core.MCPScopeProject, core.MCPNeedsAuth, url, false), []mcpAction{actAuth, actDisable, actBack}},
		{"given on the command line (claude mcp cannot find it)", remote(core.MCPScopeDynamic, core.MCPConnected, url, false), plain},
		{"a connector (signed in on claude.ai)", remote(core.MCPScopeClaudeAI, core.MCPConnected, url, false), plain},
		{"stdio that names a URL", remote(core.MCPScopeUser, core.MCPConnected, "npx -y mcp-remote https://host.example/mcp", false), plain},
		{"stdio, local scope", remote(core.MCPScopeLocal, core.MCPConnected, "/usr/local/bin/server", false), plain},
		{"stdio that starts like a scheme (http-server)", remote(core.MCPScopeUser, core.MCPConnected, "http-server --port 8080", false), plain},
		{"stdio that starts like a scheme (websocat)", remote(core.MCPScopeUser, core.MCPConnected, "websocat ws://host.example/mcp", false), plain},
		{"needs sign-in, given on the command line (Claude offers Authenticate)", remote(core.MCPScopeDynamic, core.MCPNeedsAuth, url, false), []mcpAction{actAuth, actDisable, actBack}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := menuOf(c.s)
			m.Server, m.Level = c.s.Name, mcpDetail
			if got := m.actions(); !slices.Equal(got, c.want) {
				t.Errorf("actions = %v, want %v", got, c.want)
			}
		})
	}
}

// A status that names a URL and nothing else - no headers flag, no location, no type,
// as a daemon from before them sends - is no reason to hide the actions.
func TestAStatusWithNothingButAURLStillGetsTheSignInActions(t *testing.T) {
	s := core.MCPServerStatus{Name: "srv", State: core.MCPConnected, Scope: core.MCPScopeLocal, Target: "https://host.example/mcp", Tools: manyTools(1)}
	m := menuOf(s)
	m.Server, m.Level = s.Name, mcpDetail
	if got := strings.Join(menuLines(m, 100, 40), "\n"); !strings.Contains(got, "Re-authenticate") || !strings.Contains(got, "Clear authentication") {
		t.Errorf("the page lacks the sign-in actions:\n%s", got)
	}
}
