package ui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
)

// /groupchat-fold: whether main chat and the team chats fold what is long - an agent's
// reply, a peer's message, what a bang printed - or draw it whole. On by default,
// this window's setting like /groupchat-filter's, and never written: Wake keeps no
// state file for a view choice (decisions.md, 2026-12-23).

const (
	roomFoldOn    = "folding is on: a long reply, peer message or command output folds to a few rows in main chat and team chats (a click opens one; ⌃E opens them in steps)"
	roomFoldOff   = "folding is off: main chat and team chats draw a long reply, peer message or command output whole"
	roomFoldUsage = "/groupchat-fold takes on or off"
)

// WithFolding sets whether this room folds, and draws every line again. What ⌃E or
// a click had opened is dropped either way, so turning folding on is the default
// look and turning it off leaves no stale open to surface when it comes back.
func (r Room) WithFolding(on bool) Room {
	r.foldOff = !on
	r.step, r.expanded = stepFolded, nil
	return r.rerendered()
}

// groupchatFold is /groupchat-fold on|off, and bare flips it. A word that is
// neither is refused by name, as /groupchat-filter's is.
func (a App) groupchatFold(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	on := a.room.foldOff
	switch arg {
	case "":
	case "on":
		on = true
	case "off":
		on = false
	default:
		notice.Report("%s", roomFoldUsage)
		return a, nil
	}
	a = a.eachRoom(func(r Room) Room { return r.WithFolding(on) })
	if on {
		notice.Report("%s", roomFoldOn)
	} else {
		notice.Report("%s", roomFoldOff)
	}
	return a, nil
}
