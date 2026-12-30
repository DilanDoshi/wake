package ui

// Signing in and out, from /mcp, without leaving Wake.
//
// A running (headless) session answers three control requests that Claude's own menu runs
// in-process: the address to sign a server in at, the redirect address pasted back, and
// forgetting a server's sign-in (core's MCPAuthenticate, MCPCallbackURL, MCPClearAuth). It opens
// no browser - Wake does, as it opens a pull request - and says nothing when a sign-in finishes or
// fails: the one sign of success is the server turning connected in its status, so the sign-in
// page asks the one agent for its servers every mcpSignInEvery while it is open, up to
// mcpSignInLimit, and a denial in the browser is never reported at all (the page says so).
//
// That check is a ruled exception to "no poll where a wait will do" (the owner's 2026-12-28
// go): there is nothing to wait on, it runs only while the page the operator opened is up, asks
// one agent and no model turn, and stops at success, the limit or esc (decisions.md, 2026-12-28).
//
// A finished sign-in stores its credential where every session reads it, but a running session
// only picks it up when it reconnects. The asking agent connected itself (the check saw it), so
// the sweep asks every other live agent for its servers and reconnects each one stuck on the same
// server: one sign-in fixes the fleet.
//
// This replaced a hand-over of the operator's terminal to `claude mcp login` (which left the window
// without its mouse reports, PR #332): nothing here gives the terminal away.

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// mcpSignInEvery is how often the page asks whether the server is connected yet, and
	// mcpSignInLimit how long it waits: the five minutes `claude mcp login` gave a sign-in.
	mcpSignInEvery = 2 * time.Second
	mcpSignInLimit = 5 * time.Minute

	// mcpPasteMax bounds the paste box: a redirect address carries a code and a state, and
	// nothing near this long is one.
	mcpPasteMax = 2048

	// mcpSignedInLine is Claude Code's sentence when a sign-in finishes (2.1.354).
	mcpSignedInLine = "Signed in and connected to %s."

	// mcpCleared is Claude Code's sentence when a server's authentication is cleared (2.1.354).
	mcpCleared = "Authentication cleared for %s. %s requires authentication. Use the 'Authenticate' option."

	mcpSignInTimedOut = "Sign-in did not finish within 5 minutes"
	mcpStopped        = "Stopped waiting. A later approval in the browser still signs in."
)

// mcpTick and openSignInAddress are the two things a sign-in does outside the window, seams a
// test replaces so it sees them asked and never waits for them.
var (
	mcpTick           = tea.Tick
	openSignInAddress = openSignIn
)

// mcpSignInPage is one attempt at one server: the address, what opening it came to, the paste box and
// how long the page has waited. Gen names the attempt, so a tick or a browser's answer for a page that
// is gone does nothing.
type mcpSignInPage struct {
	Link    string
	Gen     int
	Waited  time.Duration
	Opened  bool   // the opener started
	OpenErr string // why it did not; the link stays on the page either way
	Copied  bool
	Asked   bool   // a list ask is out, so the next tick waits for it
	Draft   string // the paste box, and the runes between its caret and its end
	Back    int
	Note    string // why the last paste or check did not work, under the box
}

// mcpSignInTickMsg is the page's check coming due; mcpBrowserMsg is the opener's answer.
type mcpSignInTickMsg struct {
	Session, Server string
	Gen             int
}

type mcpBrowserMsg struct {
	Session, Server string
	Gen             int
	Err             error
}

// onPage is whether the menu is still on the sign-in page this message belongs to.
func (m MCPMenu) onPage(session, server string, gen int) bool {
	return m.Open() && m.Level == mcpSignIn && m.Session == session && m.Server == server && m.Page.Gen == gen
}

// saying puts why where the menu's level shows it: under the box on the sign-in page, under the
// rows on a server's.
func (m MCPMenu) saying(why string) MCPMenu {
	if m.Level == mcpSignIn {
		m.Page.Note = why
	} else {
		m.Result = why
	}
	return m
}

// leavePage is the menu back on the server's page, with note (or the failure result) under its rows.
func (m MCPMenu) leavePage(note, result string) MCPMenu {
	m.Level, m.Page, m.Busy, m.ThenSignIn = mcpDetail, mcpSignInPage{}, "", false
	m.Note, m.Result = note, result
	return m
}

func mcpSignInTick(m MCPMenu) tea.Cmd {
	id, name, gen := m.Session, m.Server, m.Page.Gen
	return mcpTick(mcpSignInEvery, func(time.Time) tea.Msg { return mcpSignInTickMsg{Session: id, Server: name, Gen: gen} })
}

// mcpOpen opens the page's link, reporting back whether it could.
func mcpOpen(m MCPMenu) tea.Cmd {
	id, name, gen, link := m.Session, m.Server, m.Page.Gen, m.Page.Link
	return func() tea.Msg {
		return mcpBrowserMsg{Session: id, Server: name, Gen: gen, Err: openSignInAddress(link)}
	}
}

// signInAnswered is the session's answer to the sign-in ask. A refusal is claude's words on the
// server's page; an address opens the page, the browser and the first check.
func (a App) signInAnswered(menu MCPMenu, r core.MCPResult) App {
	if r.Error != "" {
		menu.Result = r.Error
		a.mcpUI.menu = menu
		// A re-authentication signed the server out first: the page must say what it is now.
		return a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPList, SessionID: menu.Session})
	}
	a.mcpUI.attempts++
	menu.Level, menu.Note, menu.Result = mcpSignIn, "", ""
	menu.Page = mcpSignInPage{Link: r.AuthURL, Gen: a.mcpUI.attempts}
	a.mcpUI.menu = menu
	a.mcpUI.cmds = append(slices.Clone(a.mcpUI.cmds), mcpOpen(menu), mcpSignInTick(menu))
	return a
}

// mcpBrowserOpened is the opener's answer: the page says whether the browser took the link.
func (a App) mcpBrowserOpened(m mcpBrowserMsg) (App, tea.Cmd) {
	menu := a.mcpUI.menu
	if !menu.onPage(m.Session, m.Server, m.Gen) {
		return a, nil
	}
	menu.Page.Opened, menu.Page.OpenErr = m.Err == nil, ""
	if m.Err != nil {
		menu.Page.OpenErr = collapseWhitespaceOneLine(core.Contained(m.Err.Error()))
	}
	a.mcpUI.menu = menu
	return a, nil
}

// mcpSignInTicked is the check coming due: one list ask if the last is answered, the next tick, and
// at the limit the end of the wait.
func (a App) mcpSignInTicked(m mcpSignInTickMsg) (App, tea.Cmd) {
	menu := a.mcpUI.menu
	if !menu.onPage(m.Session, m.Server, m.Gen) {
		return a, nil
	}
	menu.Page.Waited += mcpSignInEvery
	if menu.Page.Waited >= mcpSignInLimit {
		a.mcpUI.menu = menu.leavePage("", mcpSignInTimedOut)
		return a, nil
	}
	cmds := []tea.Cmd{mcpSignInTick(menu)}
	if !menu.Page.Asked {
		menu.Page.Asked = true
		cmds = append(cmds, a.write(mcpFailed, rpc.Frame{Kind: rpc.FrameMCPList, SessionID: menu.Session}))
	}
	a.mcpUI.menu = menu
	return a, tea.Batch(cmds...)
}

// pageChecked is a list that arrived while the sign-in page is up: the server connected is the
// sign-in finished.
func (a App) pageChecked() App {
	menu := a.mcpUI.menu
	if menu.Level != mcpSignIn {
		return a
	}
	if s, ok := menu.server(); ok && s.State == core.MCPConnected {
		return a.signedIn(menu)
	}
	return a
}

// signedIn closes the menu on a finished sign-in and starts its sweep: the asking agent is in it
// as reconnected, every other live agent is asked for its servers.
func (a App) signedIn(menu MCPMenu) App {
	a = a.closeMCP()
	sw := mcpSweep{server: menu.Server, asked: map[string]bool{}, redial: map[string]bool{}, done: []string{a.agentName(menu.Session)}}
	for _, agent := range a.live() {
		if agent.ID != menu.Session && !a.isCloud(agent.ID) {
			sw.asked[agent.ID] = true
			a = a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPList, SessionID: agent.ID})
		}
	}
	a.mcpUI.sweep = sw
	return a.finishedSweep()
}

// mcpSignInKey is the sign-in page's keys: esc and ⌃C stop waiting (⌃C parks nobody, as the old
// screen's "⌃C cancels" said), ↵ sends what was pasted, c and o copy and open the link while the box
// is empty, and everything else edits the box.
func (a App) mcpSignInKey(menu MCPMenu, m tea.KeyMsg) (App, tea.Cmd) {
	pg := menu.Page
	switch {
	case m.Type == tea.KeyEsc || m.Type == tea.KeyCtrlC:
		a.mcpUI.menu = menu.leavePage(mcpStopped, "")
		// One fresh list on the way out: an approval since the last check shows on the page left to.
		return a, a.write(mcpFailed, rpc.Frame{Kind: rpc.FrameMCPList, SessionID: menu.Session})
	case m.Type == tea.KeyEnter:
		return a.pasteSend(menu)
	case pg.Draft == "" && m.Type == tea.KeyRunes && !m.Alt && string(m.Runes) == "c":
		menu.Page.Copied = true
		a.mcpUI.menu = menu
		return a, copyToClipboard(pg.Link)
	case pg.Draft == "" && m.Type == tea.KeyRunes && !m.Alt && string(m.Runes) == "o":
		return a, mcpOpen(menu)
	}
	menu.Page.Draft, menu.Page.Back = editedLine(pg.Draft, pg.Back, m, mcpPasteMax)
	a.mcpUI.menu = menu
	return a, nil
}

// pasteSend hands claude the address in the box, one at a time.
func (a App) pasteSend(menu MCPMenu) (App, tea.Cmd) {
	addr := strings.TrimSpace(menu.Page.Draft)
	if addr == "" || menu.Busy != "" {
		return a, nil
	}
	menu.Busy, menu.Page.Note = core.MCPAskCallback, ""
	a.mcpUI.menu = menu
	return a, a.write(mcpFailed, rpc.Frame{Kind: rpc.FrameMCPCallback, SessionID: menu.Session, Text: menu.Server, URL: addr})
}

// pasteAnswered is claude's verdict on a pasted address: its words under the box if it refused, and
// a reconnect if it took it - the token is stored, but a session only connects on a reconnect.
func (a App) pasteAnswered(menu MCPMenu, r core.MCPResult) App {
	if r.Error != "" {
		menu.Page.Note = r.Error
		a.mcpUI.menu = menu
		return a
	}
	menu.Busy, menu.Page.Note = core.MCPAskReconnect, ""
	a.mcpUI.menu = menu
	return a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPReconnect, SessionID: menu.Session, Text: menu.Server})
}

// pageReconnected is the reconnect an accepted paste asked for: connected is the sign-in finished.
func (a App) pageReconnected(menu MCPMenu, r core.MCPResult) App {
	if r.Error != "" {
		menu.Page.Note = fmt.Sprintf(mcpCouldNotReconnect, r.Server)
		a.mcpUI.menu = menu
		return a
	}
	return a.signedIn(menu)
}

// signOutAnswered is the session's answer to a sign-out. A cleared server closes the menu on Claude's
// own sentence - the session already reads the server as wanting a sign-in, so nothing is reconnected;
// one that could not be cleared says why where the action was; and the first half of a re-authentication
// goes on to the sign-in.
func (a App) signOutAnswered(menu MCPMenu, r core.MCPResult, then bool) App {
	switch {
	case r.Error != "":
		menu.Result = r.Error
	case then && menu.Level != mcpDetail:
		// The operator left before the sign-out landed: no sign-in follows, but the list must learn the server is out.
		a.mcpUI.menu = menu
		return a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPList, SessionID: menu.Session})
	case then:
		menu.Busy = core.MCPAskSignIn
		a.mcpUI.menu = menu
		return a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPSignIn, SessionID: menu.Session, Text: menu.Server})
	default:
		a = a.closeMCP()
		notice.Report(mcpCleared, r.Server, r.Server)
		return a
	}
	a.mcpUI.menu = menu
	return a
}

// lateAnswer is an answer the menu is no longer waiting on - it moved on, or closed. A sign-out is not
// undone by leaving, so it is still told: a notice, and a fresh list if the menu is still up on that agent.
// A pasted address claude took is likewise kept (the token is stored) and the server only connects on a
// reconnect, so one is asked for, with a fresh list. Every other answer nobody waits on changes nothing.
func (a App) lateAnswer(session string, r core.MCPResult) App {
	if r.Ask == core.MCPAskCallback && r.Error == "" && a.mcpLive(session) {
		a = a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPReconnect, SessionID: session, Text: r.Server})
		return a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPList, SessionID: session})
	}
	if r.Ask != core.MCPAskSignOut {
		return a
	}
	if r.Error != "" {
		notice.Report("%s: %s", r.Server, r.Error)
		return a
	}
	if menu := a.mcpUI.menu; menu.Open() && menu.Session == session {
		a = a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPList, SessionID: session})
	}
	notice.Report(mcpCleared, r.Server, r.Server)
	return a
}

// mcpSweep is a finished sign-in's reconnect across the fleet: the agents asked
// for their servers, the ones being reconnected, and how each reconnect went.
type mcpSweep struct {
	server        string
	asked, redial map[string]bool
	done, failed  []string
}

func (sw mcpSweep) active() bool { return sw.server != "" }

// failing is sw with name among the agents the reconnect did not reach.
func (sw mcpSweep) failing(name string) mcpSweep {
	sw.failed = append(append([]string(nil), sw.failed...), name)
	return sw
}

// without is sw with id no longer waited on, maps copied rather than edited.
func (sw mcpSweep) without(id string) mcpSweep {
	asked, redial := make(map[string]bool, len(sw.asked)), make(map[string]bool, len(sw.redial))
	for k := range sw.asked {
		if k != id {
			asked[k] = true
		}
	}
	for k := range sw.redial {
		if k != id {
			redial[k] = true
		}
	}
	sw.asked, sw.redial = asked, redial
	return sw
}

// sweepSaw folds one reply into the sweep: a server list from an asked agent
// (reconnect it if it is stuck on the server), or a reconnect's verdict.
func (a App) sweepSaw(id string, r core.MCPResult) App {
	sw := a.mcpUI.sweep
	switch {
	case !sw.active():
		return a
	case r.Ask == core.MCPAskServers && sw.asked[id]:
		stuck := false
		for _, s := range r.Servers {
			stuck = stuck || (s.Name == sw.server && s.State == core.MCPNeedsAuth)
		}
		sw = sw.without(id)
		if stuck {
			sw.redial[id] = true
			a = a.oweMCP(rpc.Frame{Kind: rpc.FrameMCPReconnect, SessionID: id, Text: sw.server})
		}
	case r.Ask == core.MCPAskReconnect && r.Server == sw.server && sw.redial[id]:
		name := a.agentName(id)
		sw = sw.without(id)
		if r.Error == "" {
			sw.done = append(append([]string(nil), sw.done...), name)
		} else {
			sw = sw.failing(name)
		}
	default:
		return a
	}
	a.mcpUI.sweep = sw
	return a.finishedSweep()
}

// prunedSweep stops waiting on agents that stopped running, whose answers will
// never come.
func (a App) prunedSweep() App {
	sw := a.mcpUI.sweep
	if !sw.active() {
		return a
	}
	for id := range sw.asked {
		if !a.mcpLive(id) {
			sw = sw.without(id)
		}
	}
	for id := range sw.redial {
		if !a.mcpLive(id) {
			sw = sw.without(id)
		}
	}
	a.mcpUI.sweep = sw
	return a.finishedSweep()
}

// finishedSweep says how the sweep went, once nothing is left to wait on.
func (a App) finishedSweep() App {
	sw := a.mcpUI.sweep
	if !sw.active() || len(sw.asked) > 0 || len(sw.redial) > 0 {
		return a
	}
	a.mcpUI.sweep = mcpSweep{}
	line := sw.server + " signed in"
	if len(sw.done) > 0 { // a reconnect that was seen to land
		line = fmt.Sprintf(mcpSignedInLine, sw.server)
	}
	if len(sw.done) > 1 || (len(sw.done) == 1 && len(sw.failed) > 0) {
		line += " · reconnected on " + andList(sw.done)
	}
	if len(sw.failed) > 0 {
		line += " · still failing on " + andList(sw.failed)
	}
	notice.Report("%s", line)
	return a
}

// andList is "a", "a and b", "a, b and c", sorted so the line reads the same
// whichever reply landed first.
func andList(names []string) string {
	s := append([]string(nil), names...)
	sort.Strings(s)
	if len(s) < 2 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}
