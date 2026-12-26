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
// pane and takes them along. Each is shown to be open first, so a surface that
// silently failed to open cannot pass.
func TestCtrlWClosesThePaneWhateverMenuIsOverIt(t *testing.T) {
	type surface struct {
		open   func(*testing.T) App
		isOpen func(App) bool
	}
	mcpOpen := func(a App) bool { return a.mcpUI.menu.Open() }
	for name, sf := range map[string]surface{
		"/mcp": {func(t *testing.T) App {
			return deliver(inConversation(t, "/mcp"), serversReply("s1", mcpFirecrawl))
		}, mcpOpen},
		"/mcp on a server's page": {func(t *testing.T) App {
			a := deliver(inConversation(t, "/mcp"), serversReply("s1", mcpFirecrawl))
			return pressMenu(a, keyEnter)
		}, func(a App) bool { return a.mcpUI.menu.Open() && a.mcpUI.menu.Level == mcpDetail }},
		"/mcp before its servers arrive": {func(t *testing.T) App { return inConversation(t, "/mcp") }, mcpOpen},
		"/status":                        {func(t *testing.T) App { return inConversation(t, "/status") }, func(a App) bool { return a.statusUI.Open() }},
		"/usage":                         {func(t *testing.T) App { return inConversation(t, "/usage") }, func(a App) bool { return a.usageUI.Up }},
		"/workflows":                     {func(t *testing.T) App { return inConversation(t, "/workflows") }, func(a App) bool { return a.workflow.view.Open() }},
		"/friends (a picker)":            {func(t *testing.T) App { return inConversation(t, "/friends") }, func(a App) bool { return a.picker.Open() }},
		"nothing":                        {func(t *testing.T) App { return inConversation(t, "") }, func(App) bool { return true }},
		// The ⇧⇥ confirms are pickers, so they hand ⌃W back and the pane closes with them.
		"the plan confirm (a picker)": {func(t *testing.T) App {
			return noAskOver(t, core.PermissionModeAcceptEdits)
		}, func(a App) bool { return a.picker.Open() && a.picker.Mode == core.PermissionModePlan }},
		"the bypass confirm (a picker)": {func(t *testing.T) App {
			return noAskOver(t, core.PermissionModePlan)
		}, func(a App) bool { return a.picker.Open() && a.picker.Mode == core.PermissionModeBypass }},
	} {
		t.Run(name, func(t *testing.T) {
			a := sf.open(t)
			if a.focus != "s1" || !sf.isOpen(a) {
				t.Fatalf("the surface did not open in the conversation (focus %q, open %v)", a.focus, sf.isOpen(a))
			}
			if next, _ := pressKey(a, keyCtrlW); !paneClosed(next) {
				t.Errorf("⌃W left the pane open (focus %q)", next.focus)
			}
		})
	}
}

// A surface with text being typed keeps ⌃W (a delete-a-word reflex must not close a
// pane), as a dead key: this change does not touch it. The sidebar's bar is the
// other way - it lets go of the keys, and the key then closes the pane, as it always did.
func TestCtrlWWithATextSurfaceUp(t *testing.T) {
	resume := func(t *testing.T) App {
		a := inConversation(t, "")
		a.resumePicker = ResumePicker{Rows: []resumeRow{{ID: "r1", Name: "old", Dir: "/work", Age: "1d", Parked: true}}}
		return a
	}
	for name, sf := range map[string]struct {
		open   func(*testing.T) App
		isOpen func(App) bool
	}{
		"the jump box":    {func(t *testing.T) App { return inConversation(t, "").openJump("") }, func(a App) bool { return a.jumpPicker.Open() }},
		"the help's box":  {func(t *testing.T) App { return inConversation(t, "/wake-help") }, func(a App) bool { return a.help.view.Open() }},
		"the resume box":  {resume, func(a App) bool { return a.resumePicker.Open() }},
		"the /effort box": {func(t *testing.T) App { return inConversation(t, "/effort") }, func(a App) bool { return a.picker.Open() }},
		"the /model box":  {func(t *testing.T) App { return inConversation(t, "/model") }, func(a App) bool { return a.picker.Open() }},
	} {
		t.Run(name, func(t *testing.T) {
			a := sf.open(t)
			if !sf.isOpen(a) {
				t.Fatal("the search box did not open")
			}
			next, _ := pressKey(a, keyCtrlW)
			if next.focus != "s1" || !next.grid.Has("s1") {
				t.Errorf("⌃W closed the pane under a search box (focus %q)", next.focus)
			}
		})
	}
	t.Run("the sidebar's bar", func(t *testing.T) {
		a := inConversation(t, "")
		a.sideSearch.Focus = true
		if !a.barFocused() {
			t.Skip("no sidebar bar at this size")
		}
		next, _ := pressKey(a, keyCtrlW)
		if !paneClosed(next) || next.barFocused() {
			t.Errorf("⌃W with the bar up: pane closed %v, bar still holds the keys %v", paneClosed(next), next.barFocused())
		}
	})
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

// Main chat is closed by no key, so this change closes nothing over it: /mcp over main
// chat answers ⌃W as it did.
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

// noAskOver is alex's conversation, opted in to bypass and in mode from, with ⇧⇥
// pressed: the confirm for the next step is up over its pane.
func noAskOver(t *testing.T, from string) App {
	t.Helper()
	a := inConversation(t, "")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: rpc.StateIdle, BypassAvailable: true},
		{ID: "s2", Name: "bea", State: rpc.StateIdle},
		{ID: "s3", Name: "cy", State: rpc.StateIdle},
	}}})
	a = a.applyFrame(modeReceipt("s1", from))
	next, _ := pressKey(a, tea.KeyMsg{Type: tea.KeyShiftTab})
	return next
}
