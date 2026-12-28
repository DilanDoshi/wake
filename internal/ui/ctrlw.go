package ui

// ⌃W closes the focused conversation's pane (keys.go's switch). A menu or a view
// drawn over a pane takes every key while it is up, so the key never got there:
// the /mcp menu, /status, /usage and the workflows view swallowed it (BUG-84).
// They are closed first, as they are when the pane goes anyway
// (closeModalsExcept), and the key goes on to close the pane.
//
// What is left as it was: a surface with a query being typed - the jump box, the
// /model and /effort boxes, the resume and help search boxes, the /mcp sign-in page's paste box and the workflows' save dialog - swallows ⌃W as
// a dead key, so a reflex that means delete-a-word elsewhere does not close a pane;
// the sidebar's bar lets go of the keys and the key then closes the pane, as it
// always did; and in main chat, which no key closes, nothing is closed by this
// change - a menu over it answers ⌃W as it did (/mcp and /workflows keep it
// silently, /status and /usage close on any key).

import (
	tea "github.com/charmbracelet/bubbletea"
)

// closedUnderCtrlW returns a with every menu over the focused pane that has no text to
// type closed, when m is ⌃W and that pane can close.
func (a App) closedUnderCtrlW(m tea.KeyMsg) App {
	if m.Type != tea.KeyCtrlW || a.focus == "" {
		return a
	}
	if menu := a.mcpUI.menu; menu.Open() && menu.Pane == a.focus && menu.Level != mcpSignIn { // its paste box is typed into
		a = a.closeMCP()
	}
	if v := a.statusUI; v.Open() && v.Pane == a.focus {
		a.statusUI = StatusView{}
	}
	if v := a.usageUI; v.Up && v.Pane == a.focus {
		a = a.closeUsage()
	}
	if v := a.prsUI; v.Up && v.Pane == a.focus {
		a = a.closePRs()
	}
	if v := a.workflow.view; v.Open() && v.Pane == a.focus && v.Save == nil {
		a = a.closeWorkflow()
	}
	return a
}
