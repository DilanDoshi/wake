package ui

// `/mcp`: one agent's MCP servers, drawn the way Claude Code's own /mcp menu
// draws them - a list grouped by where each server is configured, a server's
// page with its actions, its tools and a tool's page (mcpmenuview.go,
// mcpdetailview.go).
//
// # Why this is live rather than a health check
//
// It used to run `claude mcp list` in the agent's directory and print what came
// back. That re-dials every server from a fresh process reading the same config,
// so it could call a server connected while the agent's own connection to it
// was dead. The running session answers mcp_status itself, and mcp_reconnect and
// mcp_toggle act on it, without a model turn (testdata/stream/mcp-control.jsonl).
// So the menu asks the agent, and every action is the agent's own answer: the
// state moves on the reply, never on the keystroke - the permission mode's rule.
//
// # One menu, over the composer that opened it
//
// A bespoke type rather than the Picker for ResumePicker's reason - three levels
// and rows with several fields - and modal like it: routed above the card and
// the other pickers, it takes every key while it is up, and ⌃C closes it and
// parks (its first press stays visible for the kill switch's invariant). The
// keys are intercepted above App.key's switch, so it adds no legend entry.
//
// Signing in is mcpauth.go's and mcpsigninview.go's: the session answers with the address to sign
// in at, and the page waits there - no terminal is handed over.

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	mcpFailed   = "asking about MCP servers"
	mcpUsage    = mcpVerb + " shows the servers of the conversation you are in, or " + mcpVerb + " " + agentPrefix + "<who> shows that agent's"
	mcpNoTarget = "whose servers? Open a conversation, or " + agentPrefix + "<who> " + mcpVerb + " from main chat"
	mcpNotLive  = "%s%s is %s, so it has no servers running - " + resumeVerb + " it first"
)

type mcpLevel int

const (
	mcpList mcpLevel = iota
	mcpDetail
	mcpTools
	mcpTool
	mcpSignIn // the sign-in page, over a server's own
)

// mcpAction is one row of a server's page, in Claude Code's words.
type mcpAction string

const (
	actViewTools mcpAction = "View tools"
	actAuth      mcpAction = "Authenticate"
	actReauth    mcpAction = "Re-authenticate"
	actClear     mcpAction = "Clear authentication"
	actReconnect mcpAction = "Reconnect"
	actEnable    mcpAction = "Enable"
	actDisable   mcpAction = "Disable in this project"
	actBack      mcpAction = "Back"
)

// What a finished action says, in Claude Code's words (2.1.354), as a notice.
const (
	mcpReconnected       = "Reconnected to %s."
	mcpCouldNotReconnect = "Couldn't reconnect to %s"
)

// MCPMenu is the open menu. Session is the agent whose servers these are, and
// "" means there is no menu; Pane is the pane it was opened in and is drawn in.
type MCPMenu struct {
	Session string
	Name    string
	Pane    string
	Loaded  bool
	Servers []core.MCPServerStatus
	Level   mcpLevel
	Cursor  int    // the list row
	Server  string // the server the detail and tools views show
	Action  int    // the detail view's action, or the tools view's row
	Busy    string // the ask in flight on Server, until its reply lands
	Result  string // why the last action did not work, shown under the page's rows
	Note    string // what the last action left that is no failure, muted under the page's rows

	// ThenSignIn is a sign-out Busy waits on being the first half of a re-authentication:
	// a connected server has no change of state to show a sign-in finishing, so it is
	// signed out first and signed in when that is done.
	ThenSignIn bool

	// Page is the sign-in page's own state while Level is mcpSignIn.
	Page mcpSignInPage
}

func (m MCPMenu) Open() bool { return m.Session != "" }

// idle is the menu with nothing in flight: Busy, and what rides on it, go together.
func (m MCPMenu) idle() MCPMenu { m.Busy, m.ThenSignIn = "", false; return m }

// waitsOnDaemon is an ask in flight that a daemon reply will answer, and so a
// gap may have eaten.
func (m MCPMenu) waitsOnDaemon() bool { return m.Busy != "" }

// mcpState is everything /mcp keeps on the App: the menu, a sign-in's fleet sweep, the
// asks a reply owes the daemon and the commands it owes the window (the browser to open,
// the next check) - written by mcpFollowUp, because observe returns only an App - and
// how many sign-in pages have been opened, so a tick knows which page it belongs to.
type mcpState struct {
	menu     MCPMenu
	sweep    mcpSweep
	owed     []rpc.Frame
	cmds     []tea.Cmd
	attempts int
}

// mcp opens the menu for the agent the command names and asks it for its
// servers. The menu is up at once, waiting, so the keystroke visibly did
// something while the agent answers.
func (a App) mcp(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	agent, ok := a.commandTarget(arg, mcpUsage, mcpNoTarget)
	if !ok {
		return a, nil
	}
	if said := cloudRefusal(agent, cloudMCP); said != "" {
		notice.Report("%s", said)
		return a, nil
	}
	if agent.State == rpc.StateParked || agent.State == rpc.StateEnded {
		notice.Report(mcpNotLive, agentPrefix, agent.Name, agent.State)
		return a, nil
	}
	a = a.closeMenus() // one menu at a time
	a.mcpUI.menu = MCPMenu{Session: agent.ID, Name: agent.Name, Pane: a.focus}
	return a, a.write(mcpFailed, rpc.Frame{Kind: rpc.FrameMCPList, SessionID: agent.ID})
}

func (a App) closeMCP() App {
	a.mcpUI.menu = MCPMenu{}
	return a
}

// ordered is the servers in the order the list draws them: by scope, closest
// first, keeping the session's own order within one.
func (m MCPMenu) ordered() []core.MCPServerStatus {
	out := make([]core.MCPServerStatus, 0, len(m.Servers))
	for _, g := range mcpGroups(m.Servers) {
		out = append(out, g.servers...)
	}
	return out
}

func (m MCPMenu) server() (core.MCPServerStatus, bool) {
	for _, s := range m.Servers {
		if s.Name == m.Server {
			return s, true
		}
	}
	return core.MCPServerStatus{}, false
}

// mcpByURL is a server reached by URL, which is what its Target says whatever
// else a status carried: the scheme is the whole test, so an older daemon, a type
// the config left out or a type this build has not seen cannot hide one. A stdio
// command that merely names a URL is a command, and starts with the program.
func mcpByURL(s core.MCPServerStatus) bool {
	target := strings.ToLower(s.Target)
	for _, scheme := range []string{"https://", "http://", "wss://", "ws://"} {
		if strings.HasPrefix(target, scheme) {
			return true
		}
	}
	return false
}

// mcpSignsIn is a server the sign-in and sign-out are offered for, as Claude offers
// them: a remote one whose sign-in is OAuth, in a config file. A static header is its
// own sign-in (Claude shows it "authenticated" and offers neither action), a connector
// is signed in on claude.ai, and a --mcp-config server lives in no config file: the
// route this once took could not find one, and whether a session would sign one in is
// untested, so it is not offered.
func mcpSignsIn(s core.MCPServerStatus) bool {
	return mcpByURL(s) && !s.Headers && s.Scope != core.MCPScopeClaudeAI && s.Scope != core.MCPScopeDynamic
}

// actions are what a server's page offers in this state, in Claude Code's order:
// only what could help it. A session does not say whether a remote server is
// signed in, so a connected or failed one offers both ways to change that.
func (m MCPMenu) actions() []mcpAction {
	s, ok := m.server()
	if !ok {
		return nil
	}
	switch {
	case s.State == core.MCPDisabled:
		return []mcpAction{actEnable, actBack}
	case s.State == core.MCPNeedsAuth && s.Scope == core.MCPScopeClaudeAI:
		return []mcpAction{actReconnect, actDisable, actBack} // signed in on claude.ai; see mcpConnectorSignIn
	case s.State == core.MCPNeedsAuth:
		return []mcpAction{actAuth, actDisable, actBack}
	}
	var acts []mcpAction
	if s.State == core.MCPConnected && len(s.Tools) > 0 {
		acts = append(acts, actViewTools)
	}
	if mcpSignsIn(s) && (s.State == core.MCPConnected || s.State == core.MCPFailed) {
		acts = append(acts, actReauth, actClear)
	}
	return append(acts, actReconnect, actDisable, actBack)
}

// mcpMenuKey is the menu's keys, read above App.key's switch. It takes every
// key while the menu is up, so nothing typed reaches the draft behind it.
func (a App) mcpMenuKey(m tea.KeyMsg) (App, tea.Cmd, bool) {
	menu := a.mcpUI.menu
	if !menu.Open() || menu.Pane != a.focus {
		return a, nil, false
	}
	if menu.Level == mcpSignIn {
		next, cmd := a.mcpSignInKey(menu, m)
		return next, cmd, true
	}
	if m.Type == tea.KeyCtrlC {
		model, cmd, _ := a.closeMCP().park()
		return model.(App), cmd, true
	}
	switch menu.Level {
	case mcpDetail:
		next, cmd := a.mcpDetailKey(menu, m)
		return next, cmd, true
	case mcpTools:
		return a.mcpToolsKey(menu, m), nil, true
	case mcpTool:
		return a.mcpToolKey(menu, m), nil, true
	}
	return a.mcpListKey(menu, m), nil, true
}

func (a App) mcpListKey(menu MCPMenu, m tea.KeyMsg) App {
	servers := menu.ordered()
	switch m.Type {
	case tea.KeyEsc:
		return a.closeMCP()
	case tea.KeyUp, tea.KeyDown:
		menu.Cursor = clamp(menu.Cursor+arrowStep(m), 0, max(len(servers)-1, 0))
	case tea.KeyEnter:
		if menu.Cursor < len(servers) {
			if name := servers[menu.Cursor].Name; name != menu.Server {
				// Busy is the shown server's; another's in-flight ask must not
				// block this one, and its reply is then no longer this view's.
				menu = menu.idle()
				menu.Server, menu.Result = name, ""
			}
			menu.Level, menu.Action = mcpDetail, 0
		}
	}
	a.mcpUI.menu = menu
	return a
}

func (a App) mcpDetailKey(menu MCPMenu, m tea.KeyMsg) (App, tea.Cmd) {
	acts := menu.actions()
	switch m.Type {
	case tea.KeyEsc:
		menu.Level = mcpList
	case tea.KeyUp, tea.KeyDown:
		menu.Action = clamp(menu.Action+arrowStep(m), 0, max(len(acts)-1, 0))
	case tea.KeyEnter:
		return a.mcpRun(menu, menu.Action)
	}
	a.mcpUI.menu = menu
	return a, nil
}

func (a App) mcpToolsKey(menu MCPMenu, m tea.KeyMsg) App {
	s, _ := menu.server()
	switch m.Type {
	case tea.KeyEsc:
		menu.Level, menu.Action = mcpDetail, 0
	case tea.KeyUp, tea.KeyDown:
		menu.Action = clamp(menu.Action+arrowStep(m), 0, max(len(s.Tools)-1, 0))
	case tea.KeyEnter:
		if menu.Action < len(s.Tools) {
			menu.Level = mcpTool
		}
	}
	a.mcpUI.menu = menu
	return a
}

// mcpToolKey is a tool's page, which has nothing to choose: esc goes back to the list.
func (a App) mcpToolKey(menu MCPMenu, m tea.KeyMsg) App {
	if m.Type == tea.KeyEsc {
		menu.Level = mcpTools
	}
	a.mcpUI.menu = menu
	return a
}

func arrowStep(m tea.KeyMsg) int {
	if m.Type == tea.KeyUp {
		return -1
	}
	return 1
}

// mcpRun is one action, chosen. Nothing moves until the agent answers, and a
// second action waits for the first's reply rather than racing it.
func (a App) mcpRun(menu MCPMenu, i int) (App, tea.Cmd) {
	acts := menu.actions()
	if i < 0 || i >= len(acts) || menu.Busy != "" {
		a.mcpUI.menu = menu
		return a, nil
	}
	menu.Action, menu.Result, menu.Note = i, "", ""
	s, _ := menu.server()
	kind, ask := "", ""
	switch acts[i] {
	case actViewTools:
		menu.Level, menu.Action = mcpTools, 0
		a.mcpUI.menu = menu
		return a, nil
	case actBack:
		menu.Level, menu.Action = mcpList, 0
		a.mcpUI.menu = menu
		return a, nil
	case actAuth:
		kind, ask = rpc.FrameMCPSignIn, core.MCPAskSignIn
	case actReauth:
		kind, ask = rpc.FrameMCPSignIn, core.MCPAskSignIn
		if s.State == core.MCPConnected { // see MCPMenu.ThenSignIn
			kind, ask, menu.ThenSignIn = rpc.FrameMCPSignOut, core.MCPAskSignOut, true
		}
	case actClear:
		kind, ask = rpc.FrameMCPSignOut, core.MCPAskSignOut
	case actReconnect:
		kind, ask = rpc.FrameMCPReconnect, core.MCPAskReconnect
	case actEnable:
		kind, ask = rpc.FrameMCPEnable, core.MCPAskEnable
	case actDisable:
		kind, ask = rpc.FrameMCPDisable, core.MCPAskDisable
	}
	menu.Busy = ask
	a.mcpUI.menu = menu
	return a, a.write(mcpFailed, rpc.Frame{Kind: kind, SessionID: menu.Session, Text: s.Name})
}

// observedMCP folds an agent's MCP reply into the menu showing its servers and
// into a sign-in's sweep. A reply nobody is waiting for changes nothing - every
// window receives every agent's replies.
func (a App) observedMCP(sessionID string, ev core.Event) App {
	if ev.Kind != core.KindMCPReply || ev.MCP == nil {
		return a
	}
	r := *ev.MCP
	a = a.sweepSaw(sessionID, r)
	menu := a.mcpUI.menu
	if !menu.Open() || menu.Session != sessionID {
		return a.lateAnswer(sessionID, r)
	}
	if r.Ask == core.MCPAskServers {
		on := menu.selected()
		menu.Loaded, menu.Servers = true, r.Servers
		menu.Page.Asked = false
		menu.Cursor = clamp(menu.Cursor, 0, max(len(r.Servers)-1, 0))
		if _, still := menu.server(); menu.Level != mcpList && !still {
			menu.Level = mcpList
		}
		a.mcpUI.menu = menu.keptOn(on)
		return a.pageChecked()
	}
	if r.Server != menu.Server || r.Ask != menu.Busy {
		return a.lateAnswer(sessionID, r)
	}
	return a.mcpActionLanded(menu, r)
}

// selected is the action the cursor is on, by name: "" off a server's page.
func (m MCPMenu) selected() mcpAction {
	acts := m.actions()
	if m.Level != mcpDetail || m.Action >= len(acts) {
		return ""
	}
	return acts[m.Action]
}

// keptOn is the menu with its cursor placed again after the servers changed. A
// refreshed page can have more or fewer actions, so the one the cursor was on
// stays under it by name (a retry's Enter never lands on Disable); a tool is kept
// by its place, bounded, and its page goes back to the tool list when it is gone.
func (m MCPMenu) keptOn(was mcpAction) MCPMenu {
	switch m.Level {
	case mcpDetail:
		acts := m.actions()
		m.Action = clamp(m.Action, 0, max(len(acts)-1, 0))
		if i := slices.Index(acts, was); i >= 0 {
			m.Action = i
		}
	case mcpTools, mcpTool:
		s, _ := m.server()
		gone := m.Action >= len(s.Tools)
		m.Action = clamp(m.Action, 0, max(len(s.Tools)-1, 0))
		if m.Level == mcpTool && gone {
			m.Level = mcpTools
		}
	}
	return m
}

// mcpActionLanded is an action's answer, ending as Claude Code's menu does: a
// reconnect that worked closes the menu on a line, one that did not stays on
// the page saying so, and a switch on or off goes back to the list. Every
// outcome but a closed menu asks for a fresh list, so the page shows the live state.
// A sign-in's, a pasted address's and a sign-out's answers are mcpauth.go's.
func (a App) mcpActionLanded(menu MCPMenu, r core.MCPResult) App {
	then := menu.ThenSignIn
	menu = menu.idle()
	switch {
	case r.Ask == core.MCPAskSignIn && menu.Level != mcpDetail: // the operator left before claude answered
		a.mcpUI.menu = menu
		return a
	case r.Ask == core.MCPAskSignIn:
		return a.signInAnswered(menu, r)
	case r.Ask == core.MCPAskCallback:
		return a.pasteAnswered(menu, r)
	case r.Ask == core.MCPAskSignOut:
		return a.signOutAnswered(menu, r, then)
	case menu.Level == mcpSignIn: // the reconnect an accepted paste asked for
		return a.pageReconnected(menu, r)
	}
	list := rpc.Frame{Kind: rpc.FrameMCPList, SessionID: menu.Session}
	switch {
	case r.Error != "" && r.Ask == core.MCPAskReconnect:
		menu.Result = fmt.Sprintf(mcpCouldNotReconnect, r.Server)
		a = a.oweMCP(list)
	case r.Error != "":
		menu.Result = r.Error
	case r.Ask == core.MCPAskReconnect:
		notice.Report(mcpReconnected, r.Server)
		return a.closeMCP()
	default:
		menu.Level, menu.Action = mcpList, 0
		a = a.oweMCP(list)
	}
	a.mcpUI.menu = menu
	return a
}

func (a App) oweMCP(f rpc.Frame) App {
	a.mcpUI.owed = append(append([]rpc.Frame(nil), a.mcpUI.owed...), f)
	return a
}

// mcpFollowUp writes what the folds owed the daemon: a fresh list after an
// action landed, and a sweep's reconnects - and runs what they owed the window.
// Run from settle.
func (a App) mcpFollowUp() (App, tea.Cmd) {
	if len(a.mcpUI.owed) == 0 && len(a.mcpUI.cmds) == 0 {
		return a, nil
	}
	owed, cmds := a.mcpUI.owed, a.mcpUI.cmds
	a.mcpUI.owed, a.mcpUI.cmds = nil, nil
	return a, tea.Batch(append(cmds, a.write(mcpFailed, owed...))...)
}

// reconciledMCP closes a menu whose agent has stopped running and drops a
// sweep's agents that did, run on every fleet report the way reconcileRewind is.
func (a App) reconciledMCP() App {
	if id := a.mcpUI.menu.Session; id != "" && !a.mcpLive(id) {
		a = a.closeMCP()
	}
	return a.prunedSweep()
}

// mcpNoAnswer is a menu action whose answer may have been lost in a gap; mcpNoAnswerHere is the sign-in
// page's, which has no list under it.
const (
	mcpNoAnswer     = "no answer came back; the list below is fresh - try again"
	mcpNoAnswerHere = "no answer came back - try again"
)

func (m MCPMenu) noAnswer() string {
	if m.Level == mcpSignIn {
		return mcpNoAnswerHere
	}
	return mcpNoAnswer
}

// forgotMCP settles every MCP ask whose answer may have been lost - a frame gap
// or a reattach - so nothing waits forever on it: the menu stops waiting and
// re-asks for its list, and a sweep reports what it has.
func (a App) forgotMCP() App {
	menu := a.mcpUI.menu
	if menu.Open() {
		if menu.waitsOnDaemon() {
			menu = menu.idle()
			menu = menu.saying(menu.noAnswer())
		}
		menu.Page.Asked = false
		a.mcpUI.menu = menu
		a = a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPList, SessionID: menu.Session})
	}
	// Not reported as failing: their answers are unknown, not refusals.
	sw := a.mcpUI.sweep
	for id := range sw.asked {
		sw = sw.without(id)
	}
	for id := range sw.redial {
		sw = sw.without(id)
	}
	a.mcpUI.sweep = sw
	return a.finishedSweep()
}

// mcpRefused is the daemon refusing an ask about id (the session ended, its
// queue was full, a server name was blank): the ask will never be answered, so
// it stops being waited on. The refusal itself reaches the notice row as ever.
func (a App) mcpRefused(id, why string) App {
	menu := a.mcpUI.menu
	switch {
	case !menu.Open() || menu.Session != id:
	case !menu.Loaded:
		a = a.closeMCP()
	case menu.waitsOnDaemon() || menu.Level == mcpSignIn:
		menu = menu.idle()
		menu.Page.Asked = false
		a.mcpUI.menu = menu.saying(why)
	}
	sw := a.mcpUI.sweep
	if sw.asked[id] || sw.redial[id] {
		a.mcpUI.sweep = sw.without(id).failing(a.agentName(id))
		return a.finishedSweep()
	}
	return a
}

func (a App) mcpLive(id string) bool {
	agent, ok := a.fleet.Agent(id)
	return ok && agent.State != rpc.StateParked && agent.State != rpc.StateEnded
}

// mcpTitle heads the menu's box, before the agent whose servers these are.
const mcpTitle = "MCP · "

// title heads the menu's box, naming the server on every page under the list so
// a page scrolled short of its own heading still says whose it is.
func (m MCPMenu) title() string {
	if m.Level == mcpList {
		return mcpTitle + agentPrefix + m.Name
	}
	return mcpTitle + m.Server + " · " + agentPrefix + m.Name
}
