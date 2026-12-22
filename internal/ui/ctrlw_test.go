package ui

// ⌃W closes the conversation's pane, with whatever is drawn over it. A menu or a
// view over a pane takes every key while it is up, which used to swallow ⌃W (the
// /mcp menu, /status, /usage, the workflows view: the owner's report), and a
// completion menu left open made the close itself panic (BUG-84, BUG-85).

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

var keyCtrlW = tea.KeyMsg{Type: tea.KeyCtrlW}

// inConversation is alex's conversation with cmd typed and sent, in a window
// wide enough for the two panes.
func inConversation(t *testing.T, cmd string) App {
	t.Helper()
	fresh(t)
	rec := newRecorder(t)
	a := dmApp(rec, Stream{}, "s1", "alex").withAgents("alex", "bea", "cy").withSize(120, 40)
	rec.taken(t)
	if cmd == "" {
		return a
	}
	m, c := typeAndSubmit(a, cmd)
	drainBatch(c)
	return m.(App)
}

func paneClosed(a App) bool { return a.focus == "" && !a.grid.Has("s1") }

// The surfaces that read keys over a pane and have no text to type: ⌃W closes the
// pane and takes them along.
func TestCtrlWClosesThePaneWhateverMenuIsOverIt(t *testing.T) {
	for name, open := range map[string]func(*testing.T) App{
		"/mcp": func(t *testing.T) App {
			return deliver(inConversation(t, "/mcp"), serversReply("s1", mcpFirecrawl))
		},
		"/mcp on a server's page": func(t *testing.T) App {
			a := deliver(inConversation(t, "/mcp"), serversReply("s1", mcpFirecrawl))
			return pressMenu(a, keyEnter)
		},
		"/mcp before its servers arrive": func(t *testing.T) App { return inConversation(t, "/mcp") },
		"/status":                        func(t *testing.T) App { return inConversation(t, "/status") },
		"/usage":                         func(t *testing.T) App { return inConversation(t, "/usage") },
		"/workflows":                     func(t *testing.T) App { return inConversation(t, "/workflows") },
		"/effort (a picker)":             func(t *testing.T) App { return inConversation(t, "/effort") },
		"/friends (a picker)":            func(t *testing.T) App { return inConversation(t, "/friends") },
		"nothing":                        func(t *testing.T) App { return inConversation(t, "") },
	} {
		t.Run(name, func(t *testing.T) {
			a := open(t)
			if a.focus != "s1" {
				t.Fatalf("the surface did not open in the conversation (focus %q)", a.focus)
			}
			next, _ := pressKey(a, keyCtrlW)
			if !paneClosed(next) {
				t.Errorf("⌃W left the pane open (focus %q)", next.focus)
			}
			if next.mcpUI.menu.Open() || next.statusUI.Open() || next.usageUI.Up || next.workflow.view.Open() {
				t.Error("a menu drawn over the closed pane is still open")
			}
		})
	}
}

// A surface with text being typed keeps ⌃W (a delete-word reflex must not close a
// pane): the jump box's and the help filter's rule, which this change does not touch.
func TestCtrlWStaysInsideASearchBox(t *testing.T) {
	for name, open := range map[string]func(*testing.T) App{
		"the jump box":   func(t *testing.T) App { return inConversation(t, "").openJump("") },
		"the help's box": func(t *testing.T) App { return inConversation(t, "/wake-help") },
	} {
		t.Run(name, func(t *testing.T) {
			a := open(t)
			next, _ := pressKey(a, keyCtrlW)
			if next.focus != "s1" || !next.grid.Has("s1") {
				t.Errorf("⌃W closed the pane under a search box (focus %q)", next.focus)
			}
		})
	}
}

// A completion menu for the draft in the pane is the pane's: closing the pane
// closes it, and the layout that follows measures no pane that is gone.
func TestCtrlWWithACompletionMenuOpenDoesNotPanic(t *testing.T) {
	for _, draft := range []string{"/mc", "@b", "/resume"} {
		a := inConversation(t, "").withDraft(draft)
		if !a.completion.open() || a.completion.pane != "s1" {
			t.Fatalf("%q: no completion menu is open over the conversation", draft)
		}
		next, _ := pressKey(a, keyCtrlW)
		if !paneClosed(next) {
			t.Errorf("%q: ⌃W left the pane open (focus %q)", draft, next.focus)
		}
		if next.completion.open() && next.completion.pane == "s1" {
			t.Errorf("%q: the closed pane's completion menu is still open", draft)
		}
	}
}

// ⌃W in main chat names what it is for and closes nothing - with a menu over it too.
func TestCtrlWInMainChatLeavesItsMenuAlone(t *testing.T) {
	fresh(t)
	rec := newRecorder(t)
	a := NewRoomApp(rec, Stream{}, nil).withAgents("alex", "bea").withSize(120, 40)
	rec.taken(t)
	m, c := typeAndSubmit(a, "@alex /mcp")
	drainBatch(c)
	a = deliver(m.(App), serversReply("s1", core.MCPServerStatus{Name: "x", State: core.MCPConnected, Scope: core.MCPScopeUser}))
	if a.focus != "" || !a.mcpUI.menu.Open() {
		t.Fatalf("setup: focus %q, menu open %v", a.focus, a.mcpUI.menu.Open())
	}
	next, _ := pressKey(a, keyCtrlW)
	if !next.mcpUI.menu.Open() {
		t.Error("⌃W in main chat closed a menu over it, though it closes no pane there")
	}
}

// A workflows view with runs closes with its pane; its save dialog is a text box and keeps ⌃W.
func TestCtrlWAndTheWorkflowsView(t *testing.T) {
	view := func(t *testing.T) App {
		return workflowFleet(t).openDMWith("s1", "alex").refocus("s1").openWorkflow("s1", wfTask)
	}
	a := view(t)
	if next, _ := pressKey(a, keyCtrlW); !paneClosed(next) || next.workflow.view.Open() {
		t.Errorf("⌃W over the workflows view: pane closed %v, view open %v", paneClosed(next), next.workflow.view.Open())
	}
	a.workflow.view.Save = &saveDialog{Name: "count-lines", Scope: rpc.ScopeProject}
	next, _ := pressKey(a, keyCtrlW)
	if next.focus != "s1" || next.workflow.view.Save == nil {
		t.Errorf("⌃W in the save dialog closed the pane or the dialog (focus %q, dialog %v)", next.focus, next.workflow.view.Save != nil)
	}
}

// Only ⌃W takes a menu along: any other key is the menu's own (/usage closes on one
// it does not read, so it is shown ↓, which scrolls it).
func TestOnlyCtrlWClosesTheMenusOverAPane(t *testing.T) {
	a := deliver(inConversation(t, "/mcp"), serversReply("s1", mcpFirecrawl))
	b := inConversation(t, "/usage")
	c := workflowFleet(t).openDMWith("s1", "alex").refocus("s1").openWorkflow("s1", wfTask)
	b, _ = pressKey(b, tea.KeyMsg{Type: tea.KeyDown})
	for _, k := range []tea.KeyMsg{{Type: tea.KeyDown}, {Type: tea.KeyRunes, Runes: []rune{'x'}}, {Type: tea.KeyCtrlA}} {
		a, _ = pressKey(a, k)
		c, _ = pressKey(c, k)
	}
	if !a.mcpUI.menu.Open() || !b.usageUI.Up || !c.workflow.view.Open() {
		t.Errorf("a key other than ⌃W closed a menu: mcp %v, usage %v, workflows %v", a.mcpUI.menu.Open(), b.usageUI.Up, c.workflow.view.Open())
	}
}
