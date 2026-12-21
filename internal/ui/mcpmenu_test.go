package ui

import (
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// Four servers, one in each state the recording caught.
var (
	mcpFirecrawl = core.MCPServerStatus{Name: "firecrawl", State: core.MCPConnected, Scope: "user", Target: "npx -y firecrawl-mcp", Location: "~/.claude.json",
		Tools: []core.MCPTool{{Name: "firecrawl_scrape"}, {Name: "firecrawl_search", ReadOnly: true}}}
	mcpHiggsfield = core.MCPServerStatus{Name: "higgsfield", State: core.MCPNeedsAuth, Scope: "user", Target: "https://mcp.higgsfield.ai/mcp", Remote: true, Location: "~/.claude.json"}
	mcpGithub     = core.MCPServerStatus{Name: "github", State: core.MCPFailed, Scope: "project", Target: "/usr/local/bin/github-mcp", Error: "ENOENT: no such file or directory", Location: "/work/app/.mcp.json"}
	mcpEcho       = core.MCPServerStatus{Name: "echo", State: core.MCPDisabled, Scope: "project", Location: "/work/app/.mcp.json"}
)

func mcpReplyFrame(session string, r core.MCPResult) rpc.Frame {
	return rpc.Frame{Kind: rpc.FrameEvent, SessionID: session, Event: &core.Event{Kind: core.KindMCPReply, SessionID: session, MCP: &r}}
}

func serversReply(session string, servers ...core.MCPServerStatus) rpc.Frame {
	return mcpReplyFrame(session, core.MCPResult{Ask: core.MCPAskServers, Servers: servers})
}

// deliver folds a frame the way the drain does - through Update, so settle
// runs and whatever the fold owes the daemon is written.
func deliver(a App, f rpc.Frame) App {
	m, cmd := a.Update(frameMsg{Frame: f})
	drainBatch(cmd)
	return m.(App)
}

func pressMenu(a App, k tea.KeyMsg) App {
	next, cmd := pressKey(a, k)
	drainBatch(cmd)
	return next
}

var (
	keyDown  = tea.KeyMsg{Type: tea.KeyDown}
	keyUp    = tea.KeyMsg{Type: tea.KeyUp}
	keyEnter = tea.KeyMsg{Type: tea.KeyEnter}
	keyEsc   = tea.KeyMsg{Type: tea.KeyEsc}
)

// mcpDM is alex's conversation with /mcp typed into it, the ask on the wire
// and nothing else.
func mcpDM(t *testing.T) (App, *recorder) {
	t.Helper()
	fresh(t)
	rec := newRecorder(t)
	a := dmApp(rec, Stream{}, "s1", "alex").withAgents("alex", "bea", "cy").withSize(120, 40)
	rec.taken(t)
	m, cmd := typeAndSubmit(a, "/mcp")
	drainBatch(cmd)
	return m.(App), rec
}

func sentKinds(frames []rpc.Frame) []string {
	var out []string
	for _, f := range frames {
		out = append(out, f.Kind+" "+f.SessionID+" "+f.Text)
	}
	return out
}

func TestSlashMCPAsksTheConversationsAgentForItsServers(t *testing.T) {
	a, rec := mcpDM(t)
	got := rec.taken(t)
	if len(got) != 1 || got[0].Kind != rpc.FrameMCPList || got[0].SessionID != "s1" {
		t.Fatalf("wrote %v, want one mcp list for s1", sentKinds(got))
	}
	if view := shown(a); !strings.Contains(view, "MCP · @alex") || !strings.Contains(view, "checking servers") {
		t.Errorf("the menu is not up and waiting:\n%s", view)
	}
	if a.composer().Value() != "" {
		t.Error("the draft was left in the composer")
	}
}

func TestTheListIsGroupedByWhereEachServerIsConfigured(t *testing.T) {
	a, _ := mcpDM(t)
	a = deliver(a, serversReply("s1", mcpFirecrawl, mcpHiggsfield, mcpGithub, mcpEcho))
	view := shown(a)
	for _, want := range []string{
		"MCP servers", "4 servers", "Project MCPs (/work/app/.mcp.json)", "User MCPs (~/.claude.json)",
		"✔ firecrawl", "2 tools", "⚠ higgsfield", "needs sign-in",
		"✘ github", "◯ echo",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("the list does not show %q:\n%s", want, view)
		}
	}
	if strings.Index(view, "Project MCPs") > strings.Index(view, "User MCPs") {
		t.Error("project servers are listed after user ones; Claude lists the closer scope first")
	}
}

// Another agent's servers are not this menu's.
func TestAReplyForAnotherAgentLeavesTheMenuWaiting(t *testing.T) {
	a, _ := mcpDM(t)
	a = deliver(a, serversReply("s2", mcpFirecrawl))
	if view := shown(a); !strings.Contains(view, "checking servers") || strings.Contains(view, "firecrawl") {
		t.Errorf("another agent's reply filled the menu:\n%s", view)
	}
}

// openDetail opens the menu's detail view on the server at list position n
// (in the order the list draws: project, then user).
func openDetail(t *testing.T, a App, n int) App {
	t.Helper()
	for range n {
		a = pressMenu(a, keyDown)
	}
	return pressMenu(a, keyEnter)
}

// menuText is the menu drawn on its own, 100 columns wide: a pane beside the
// sidebar is too narrow to show a value unwrapped.
func menuText(a App) string { return stripANSI(a.mcpUI.menu.View(100, 45)) }

func loadedMenu(t *testing.T) (App, *recorder) {
	t.Helper()
	a, rec := mcpDM(t)
	a = deliver(a, serversReply("s1", mcpFirecrawl, mcpHiggsfield, mcpGithub, mcpEcho))
	rec.taken(t)
	return a, rec
}

func TestEachStateOffersItsOwnActions(t *testing.T) {
	cases := []struct {
		pos        int
		name       string
		show, acts []string // acts in the order Claude Code lists them
		avoid      []string
	}{
		{1, "github", []string{"Status:", "✘ failed", "Issue:", "ENOENT", "Command:", "/usr/local/bin/github-mcp", "Config location:", "/work/app/.mcp.json"},
			[]string{"Reconnect", "Disable in this project", "Back"}, []string{"Authenticate", "View tools", "Capabilities:"}},
		{0, "echo", []string{"◯ disabled", "Config location:"},
			[]string{"Enable", "Back"}, []string{"Reconnect", "Authenticate", "Disable in this project"}},
		{2, "firecrawl", []string{"MCP server", "✔ connected", "Command:", "npx -y firecrawl-mcp", "Config location:", "~/.claude.json", "Capabilities:", "2 tools"},
			[]string{"View tools", "Reconnect", "Disable in this project", "Back"}, []string{"Authenticate", "Re-authenticate", "Clear authentication", "Enable"}},
		{3, "higgsfield", []string{"⚠ needs sign-in", "URL:", "https://mcp.higgsfield.ai/mcp"},
			[]string{"Authenticate", "Disable in this project", "Back"}, []string{"View tools", "Reconnect", "Capabilities:"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, _ := loadedMenu(t)
			view := menuText(openDetail(t, a, c.pos))
			for _, w := range c.show {
				if !strings.Contains(view, w) {
					t.Errorf("the %s page does not show %q:\n%s", c.name, w, view)
				}
			}
			for _, w := range c.avoid {
				if strings.Contains(view, w) {
					t.Errorf("the %s page offers %q, which cannot help it:\n%s", c.name, w, view)
				}
			}
			last := -1
			for _, w := range c.acts {
				at := strings.LastIndex(view, w)
				if at < 0 || at < last {
					t.Fatalf("the %s page does not list %v in that order:\n%s", c.name, c.acts, view)
				}
				last = at
			}
		})
	}
}

// Reconnect writes the ask. As in Claude Code a refusal stays on the page, in its
// words, and the list is asked for again so the page's Issue row says why; a
// success closes the menu on "Reconnected to <name>.".
func TestReconnectAsksAndItsAnswerIsShown(t *testing.T) {
	a, rec := loadedMenu(t)
	a = pressMenu(openDetail(t, a, 1), keyEnter) // github: Reconnect is the first action
	got := rec.taken(t)
	if len(got) != 1 || got[0].Kind != rpc.FrameMCPReconnect || got[0].SessionID != "s1" || got[0].Text != "github" {
		t.Fatalf("wrote %v, want a reconnect of github on s1", sentKinds(got))
	}
	if !strings.Contains(shown(a), "reconnecting") {
		t.Errorf("nothing says a reconnect is under way:\n%s", shown(a))
	}

	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskReconnect, Server: "github", Error: "ENOENT: still missing"}))
	if view := shown(a); !strings.Contains(view, "✘ Couldn't reconnect to github") {
		t.Errorf("the refusal is not on the page in Claude's words:\n%s", view)
	}
	if got := rec.taken(t); len(got) != 1 || got[0].Kind != rpc.FrameMCPList {
		t.Errorf("a refused reconnect wrote %v, want a fresh list for the Issue row", sentKinds(got))
	}
	if n, ok := notice.Latest(); ok && strings.Contains(n.String(), "refused") {
		t.Errorf("an MCP refusal reached the notice row as a mode refusal: %q", n.String())
	}

	a = pressMenu(a, keyEnter)
	rec.taken(t)
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskReconnect, Server: "github"}))
	if strings.Contains(shown(a), mcpTitle) {
		t.Errorf("a reconnect that worked left the menu open:\n%s", shown(a))
	}
	if n := latestNotice(t); n != "Reconnected to github." {
		t.Errorf("notice = %q, want Claude's sentence", n)
	}
}

// Disable and Enable go back to the list once the session has answered, with a
// fresh list asked for, and say nothing - as Claude Code's menu does.
func TestDisableAndEnableSwitchTheServer(t *testing.T) {
	a, rec := loadedMenu(t)
	a = openDetail(t, a, 2)                       // firecrawl: View tools, Reconnect, Disable in this project, Back
	a = pressMenu(pressMenu(a, keyDown), keyDown) // onto Disable
	a = pressMenu(a, keyEnter)
	if got := rec.taken(t); len(got) != 1 || got[0].Kind != rpc.FrameMCPDisable || got[0].Text != "firecrawl" {
		t.Fatalf("wrote %v, want firecrawl disabled", sentKinds(got))
	}
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskDisable, Server: "firecrawl"}))
	if view := shown(a); !strings.Contains(view, "4 servers") || strings.Contains(view, "Status:") {
		t.Fatalf("a switch did not go back to the list:\n%s", view)
	}
	if got := rec.taken(t); len(got) != 1 || got[0].Kind != rpc.FrameMCPList {
		t.Errorf("a switch wrote %v, want a fresh list", sentKinds(got))
	}
	a = openDetail(t, pressMenu(pressMenu(a, keyUp), keyUp), 0) // echo, from firecrawl's row
	pressMenu(a, keyEnter)                                      // Enable
	if got := rec.taken(t); len(got) != 1 || got[0].Kind != rpc.FrameMCPEnable || got[0].Text != "echo" {
		t.Fatalf("wrote %v, want echo enabled", sentKinds(got))
	}
}

// The rows are not numbered, and a digit does nothing: a position under a
// keystroke you cannot see is how Disable gets pressed for Reconnect.
func TestADigitRunsNothing(t *testing.T) {
	a, rec := loadedMenu(t)
	a = openDetail(t, a, 2)
	for _, d := range "123456789" {
		a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{d}})
	}
	if got := rec.taken(t); len(got) != 0 {
		t.Fatalf("a digit wrote %v", sentKinds(got))
	}
}

func TestViewToolsListsThemAndEscapeWalksBackOut(t *testing.T) {
	a, _ := loadedMenu(t)
	a = pressMenu(openDetail(t, a, 2), keyEnter) // firecrawl: View tools
	view := shown(a)
	if !strings.Contains(view, "firecrawl_scrape") || !strings.Contains(view, "firecrawl_search") || !strings.Contains(view, "read-only") {
		t.Fatalf("the tools are not listed:\n%s", view)
	}
	a = pressMenu(a, keyEsc)
	if !strings.Contains(shown(a), "Status:") {
		t.Fatalf("esc did not return to the detail view:\n%s", shown(a))
	}
	a = pressMenu(a, keyEsc)
	if !strings.Contains(shown(a), "4 servers") {
		t.Fatalf("esc did not return to the list:\n%s", shown(a))
	}
	a = pressMenu(a, keyEsc)
	if strings.Contains(shown(a), mcpTitle) {
		t.Fatalf("esc on the list did not close the menu:\n%s", shown(a))
	}
}

// While the menu is up it has the keys: a typed letter does not leak into the
// draft behind it.
func TestTheMenuTakesEveryKey(t *testing.T) {
	a, _ := loadedMenu(t)
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if a.composer().Value() != "" {
		t.Errorf("a key reached the draft under the menu: %q", a.composer().Value())
	}
}

func TestTheMenuClosesWhenItsAgentEnds(t *testing.T) {
	a, _ := loadedMenu(t)
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateEnded})
	if strings.Contains(shown(a), mcpTitle) {
		t.Error("the menu outlived its agent")
	}
}

// From the room the menu is aimed with @who, and a bare /mcp with nobody
// picked says how.
func TestTheRoomAimsTheMenuWithAMention(t *testing.T) {
	fresh(t)
	rec := newRecorder(t)
	a := NewRoomApp(rec, Stream{}, nil).withAgents("alex", "bea").withSize(120, 40)
	rec.taken(t)

	m, cmd := typeAndSubmit(a, "@bea /mcp")
	drainBatch(cmd)
	got := rec.taken(t)
	if len(got) != 1 || got[0].Kind != rpc.FrameMCPList || got[0].SessionID != "s2" {
		t.Fatalf("@bea /mcp wrote %v, want a list for bea (s2)", sentKinds(got))
	}
	if !strings.Contains(shown(m), mcpTitle) {
		t.Errorf("the menu did not open in the room:\n%s", shown(m))
	}
}

func TestAParkedAgentHasNoServersToAsk(t *testing.T) {
	fresh(t)
	rec := newRecorder(t)
	a := dmApp(rec, Stream{}, "s1", "alex").withSize(120, 40).
		withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked})
	rec.taken(t)
	m, cmd := typeAndSubmit(a, "/mcp")
	drainBatch(cmd)
	if got := rec.taken(t); len(got) != 0 {
		t.Errorf("asked a parked agent: %v", sentKinds(got))
	}
	if strings.Contains(shown(m), mcpTitle) || !strings.Contains(latestNotice(t), "parked") {
		t.Errorf("a parked agent's menu opened, or nothing said why not (%q)", latestNotice(t))
	}
}

// fakeHandOver stands in for cmd/wake's terminal hand-off: it records what
// would have been run and runs nothing.
type fakeHandOver struct{ cmds *[]*exec.Cmd }

func (f fakeHandOver) handOver(cmd *exec.Cmd, header string) tea.ExecCommand {
	*f.cmds = append(*f.cmds, cmd)
	return stubExec{}
}

type stubExec struct{}

func (stubExec) Run() error          { return nil }
func (stubExec) SetStdin(io.Reader)  {}
func (stubExec) SetStdout(io.Writer) {}
func (stubExec) SetStderr(io.Writer) {}

// Authenticate hands the terminal to Claude's own sign-in for that server, in
// the agent's directory - the same flow Claude Code's /mcp runs, on the
// operator's real terminal.
func TestAuthenticateHandsTheTerminalToClaudesSignIn(t *testing.T) {
	a, _ := loadedMenu(t)
	var ran []*exec.Cmd
	a = a.WithHandOver(fakeHandOver{&ran}.handOver)
	_, cmd := pressKey(openDetail(t, a, 3), keyEnter) // higgsfield: Authenticate
	if cmd == nil || len(ran) != 1 {
		t.Fatalf("Authenticate handed nothing over (cmd %v, %d commands)", cmd, len(ran))
	}
	if args := strings.Join(ran[0].Args, " "); args != "claude mcp login higgsfield" {
		t.Errorf("ran %q, want claude's own sign-in for higgsfield", args)
	}
}

// Once signed in, every agent stuck on that server is reconnected - not only
// the one whose menu asked - and one line says which.
func TestASignInReconnectsEveryAgentStuckOnThatServer(t *testing.T) {
	a, rec := loadedMenu(t)
	var ran []*exec.Cmd
	a = a.WithHandOver(fakeHandOver{&ran}.handOver)
	a, _ = pressKey(openDetail(t, a, 3), keyEnter)
	rec.taken(t)

	m, cmd := a.Update(mcpSignedInMsg{Session: "s1", Server: "higgsfield"})
	drainBatch(cmd)
	a = m.(App)
	got := sentKinds(rec.taken(t))
	for _, want := range []string{rpc.FrameMCPReconnect + " s1 higgsfield", rpc.FrameMCPList + " s2 ", rpc.FrameMCPList + " s3 "} {
		if !contains(got, want) {
			t.Errorf("after the sign-in the client wrote %v, missing %q", got, want)
		}
	}

	// bea is stuck on it too; cy never had it.
	a = deliver(a, serversReply("s2", mcpHiggsfield))
	if got := sentKinds(rec.taken(t)); !contains(got, rpc.FrameMCPReconnect+" s2 higgsfield") {
		t.Errorf("bea was stuck on higgsfield and was not reconnected: %v", got)
	}
	a = deliver(a, serversReply("s3", mcpFirecrawl))
	if got := rec.taken(t); len(got) != 0 {
		t.Errorf("cy has no higgsfield and was asked for %v", sentKinds(got))
	}

	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskReconnect, Server: "higgsfield"}))
	deliver(a, mcpReplyFrame("s2", core.MCPResult{Ask: core.MCPAskReconnect, Server: "higgsfield"}))
	if n := latestNotice(t); !strings.Contains(n, "higgsfield") || !strings.Contains(n, "alex") || !strings.Contains(n, "bea") {
		t.Errorf("the closing line = %q, want higgsfield reconnected on alex and bea", n)
	}
}

func TestASignInThatDidNotFinishSaysSo(t *testing.T) {
	a, rec := loadedMenu(t)
	var ran []*exec.Cmd
	a = a.WithHandOver(fakeHandOver{&ran}.handOver)
	a, _ = pressKey(openDetail(t, a, 3), keyEnter)
	rec.taken(t)
	m, cmd := a.Update(mcpSignedInMsg{Session: "s1", Server: "higgsfield", Err: errors.New("exit status 1")})
	drainBatch(cmd)
	if got := rec.taken(t); len(got) != 0 {
		t.Errorf("a failed sign-in still reconnected: %v", sentKinds(got))
	}
	if view := shown(m); !strings.Contains(view, "did not finish") {
		t.Errorf("the detail view does not say the sign-in failed:\n%s", view)
	}
}

// With no terminal to hand over there is still a way through: the command,
// in the directory it has to run in.
func TestWithoutATerminalAuthenticateSaysWhatToRun(t *testing.T) {
	a, _ := loadedMenu(t)
	_, cmd := pressKey(openDetail(t, a, 3), keyEnter)
	if cmd != nil {
		drainBatch(cmd)
	}
	if n := latestNotice(t); !strings.Contains(n, "claude mcp login higgsfield") {
		t.Errorf("notice = %q, want the command to run", n)
	}
}

// A name that reads as a flag is not handed to claude's argument parser.
func TestASignInRefusesANameThatReadsAsAFlag(t *testing.T) {
	a, _ := mcpDM(t)
	odd := mcpHiggsfield
	odd.Name = "--help"
	a = deliver(a, serversReply("s1", odd))
	var ran []*exec.Cmd
	a = a.WithHandOver(fakeHandOver{&ran}.handOver)
	pressKey(pressMenu(a, keyEnter), keyEnter)
	if len(ran) != 0 {
		t.Errorf("ran %v for a server named like a flag", ran[0].Args)
	}
}

// An action the daemon refused is never going to be answered, so the menu
// stops waiting on it and says why, and the next action is not blocked.
func TestARefusedActionStopsWaiting(t *testing.T) {
	a, rec := loadedMenu(t)
	a = pressMenu(openDetail(t, a, 1), keyEnter) // reconnect github
	rec.taken(t)
	a = deliver(a, rpc.Frame{Kind: rpc.FrameError, SessionID: "s1", Text: "session s1 is not accepting input"})
	if view := shown(a); strings.Contains(view, "reconnecting") || !strings.Contains(view, "not accepting input") {
		t.Fatalf("the refused reconnect is still waiting, or the refusal is not shown:\n%s", view)
	}
	pressMenu(a, keyEnter)
	if got := rec.taken(t); len(got) != 1 || got[0].Kind != rpc.FrameMCPReconnect {
		t.Errorf("after a refusal the next reconnect wrote %v", sentKinds(got))
	}
}

// A gap may have eaten the answer: the menu stops waiting, re-asks for its
// list, and a sweep reports what it has rather than waiting forever.
func TestAGapSettlesEveryWaitingMCPAsk(t *testing.T) {
	a, rec := loadedMenu(t)
	var ran []*exec.Cmd
	a = a.WithHandOver(fakeHandOver{&ran}.handOver)
	a = pressMenu(openDetail(t, a, 1), keyEnter) // reconnect github: busy
	m, cmd := a.Update(mcpSignedInMsg{Session: "s1", Server: "higgsfield"})
	drainBatch(cmd)
	a = m.(App)
	rec.taken(t)

	a = a.notedGap(3)
	a, cmd = a.settle()
	drainBatch(cmd)
	if got := sentKinds(rec.taken(t)); !contains(got, rpc.FrameMCPList+" s1 ") {
		t.Errorf("after the gap the menu did not re-ask for its list: %v", got)
	}
	if view := shown(a); strings.Contains(view, "reconnecting") {
		t.Errorf("the menu still waits on an answer the gap may have eaten:\n%s", view)
	}
	if a.mcpUI.sweep.active() {
		t.Error("the sign-in's sweep still waits after the gap")
	}
	if n := latestNotice(t); !strings.Contains(n, "higgsfield signed in") || strings.Contains(n, "failing") || strings.Contains(n, "connected") {
		t.Errorf("the sweep's line = %q; after a gap it may not claim a failure it never saw", n)
	}
}

// A claude.ai connector: signed in on claude.ai it is connected (the daemon
// reconnects it as the session starts), and one that is not is signed in to on
// claude.ai itself, so the menu offers a reconnect and says where - never the
// terminal hand-off, which is claude mcp login's, for the operator's own servers.
var (
	mcpDocs  = core.MCPServerStatus{Name: "claude.ai Claude Docs", State: core.MCPConnected, Scope: core.MCPScopeClaudeAI, Target: "https://api.anthropic.com/v1/x", Tools: []core.MCPTool{{Name: "search"}}}
	mcpSlack = core.MCPServerStatus{Name: "claude.ai Slack", State: core.MCPNeedsAuth, Scope: core.MCPScopeClaudeAI, Target: "https://api.anthropic.com/v1/x"}
)

func TestClaudeAIConnectorsHaveTheirOwnSection(t *testing.T) {
	a, _ := mcpDM(t)
	a = deliver(a, serversReply("s1", mcpFirecrawl, mcpDocs, mcpSlack))
	view := shown(a)
	for _, want := range []string{"User MCPs", "claude.ai", "claude.ai Claude Docs", "claude.ai Slack"} {
		if !strings.Contains(view, want) {
			t.Errorf("the list does not show %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "don't load") {
		t.Errorf("the list still says connectors do not load:\n%s", view)
	}
	if strings.Index(view, "User MCPs") > strings.Index(view, "claude.ai Claude Docs") {
		t.Error("connectors are listed before the operator's own servers; Claude's order puts them after")
	}
}

func TestAConnectorNotSignedInPointsAtClaudeAI(t *testing.T) {
	a, _ := mcpDM(t)
	var ran []*exec.Cmd
	a = deliver(a, serversReply("s1", mcpSlack)).WithHandOver(fakeHandOver{&ran}.handOver)
	view := shown(pressMenu(a, keyEnter))
	for _, want := range []string{"needs sign-in", "Reconnect", "Disable in this project", "Back", "sign in on claude.ai"} {
		if !strings.Contains(view, want) {
			t.Errorf("the connector's detail does not show %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Authenticate") {
		t.Errorf("a connector offers the terminal sign-in, which is for the operator's own servers:\n%s", view)
	}
}

// A pane too narrow for the sign-in hint wraps it rather than cutting it off.
func TestTheSignInHintWrapsInANarrowPane(t *testing.T) {
	a, _ := mcpDM(t)
	a = deliver(a, serversReply("s1", mcpSlack)).withSize(104, 40)
	view := shown(pressMenu(a, keyEnter))
	var words []string
	for _, w := range strings.Fields(view) {
		if strings.Trim(w, "│") != "" { // the pane's and the menu's borders
			words = append(words, w)
		}
	}
	if !strings.Contains(strings.Join(words, " "), mcpConnectorSignIn) {
		t.Errorf("the sign-in hint is not whole:\n%s", view)
	}
}

// The banner's "needs authentication" count is the operator's own servers: every
// connector claude.ai offers loads, and the ones never signed in to are not a
// fault to warn about on every agent.
func TestTheBannerDoesNotCountClaudeAIConnectors(t *testing.T) {
	got := needsAuth([]core.MCPServer{
		{Name: "higgsfield", State: core.MCPNeedsAuth},
		{Name: "claude.ai Slack", State: core.MCPNeedsAuth},
		{Name: "claude.ai Notion", State: core.MCPNeedsAuth},
	})
	if got != 1 {
		t.Errorf("needsAuth = %d, want 1: only higgsfield is the operator's to sign in to", got)
	}
}
