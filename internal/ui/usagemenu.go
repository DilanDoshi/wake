package ui

// `/usage`, Wake's by the owner's 2026-12-19 ruling: the account's plan windows,
// each live agent's turns, tokens and context, and tokens by model, in a
// read-only menu over the composer like /status. The daemon is asked once, at
// open; nothing is written to any agent. Drawn in usagedraw.go.

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	usageUsage  = usageVerb + " shows the fleet's usage, or " + usageVerb + " " + agentPrefix + "<who> adds that agent's models"
	usageFailed = "could not ask the daemon for usage"
	// usageKeys is the view's key line, and the help's (helpcontent.go).
	usageKeys = "↑↓ ⇞⇟ scroll · s sorts · any other key closes"
	sortKey   = "s"
)

// usageSort is the order of the agents' table, cycled by s.
type usageSort int

const (
	sortByTokens usageSort = iota
	sortByContext
	sortByTurns
	sortByName
	usageSortCount
)

// UsageView is the open view. Pane is where it was opened and is drawn, Aimed
// the highlighted agent; one named by @who is also kept in view until ↑↓ move.
type UsageView struct {
	Up     bool
	Pane   string
	Aimed  string
	Sort   usageSort
	Scroll int
	named  bool
	moved  bool
	heard  bool // a reply has landed
	report rpc.UsageReport
}

// usage is /usage [@who]: bare aims at the conversation it was typed in.
func (a App) usage(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	aimed, named := "", false
	if fields := strings.Fields(arg); len(fields) > 0 {
		agent, ok := a.namedTarget(fields, usageUsage)
		if !ok {
			return a, nil
		}
		aimed, named = agent.ID, true
		if agent.State == rpc.StateParked {
			notice.Report("%s is not running, so /usage does not list it", agent.Name)
		}
	} else if agent, ok := a.conversationAgent(); ok {
		aimed = agent.ID
	}
	a.statusUI = StatusView{} // one menu at a time
	a = a.closePRs()
	a.usageUI = UsageView{Up: true, Pane: a.focus, Aimed: aimed, named: named}
	return a, a.write(usageFailed, rpc.Frame{Kind: rpc.FrameUsage})
}

func (a App) closeUsage() App {
	a.usageUI = UsageView{}
	return a
}

// usageArrived folds a reply into the open view; one for a closed view is late.
func (a App) usageArrived(f rpc.Frame) App {
	if a.usageUI.Up && f.Usage != nil {
		a.usageUI.report, a.usageUI.heard = *f.Usage, true
	}
	return a
}

// usageKey reads ↑↓, ⇞⇟ and s while the view's pane holds the keys, and closes
// on anything else, swallowing it - ⌃C closes and parks, as /status's does. A
// card in the pane comes first and hides the view, so its keys pass through.
func (a App) usageKey(m tea.KeyMsg) (App, tea.Cmd, bool) {
	v := a.usageUI
	if !v.Up || v.Pane != a.focus {
		return a, nil, false
	}
	if _, carded := a.cardOf(v.Pane); carded {
		return a.closeUsage(), nil, false
	}
	switch m.Type {
	case tea.KeyUp:
		return a.usageScrolled(-1), nil, true
	case tea.KeyDown:
		return a.usageScrolled(1), nil, true
	case tea.KeyPgUp:
		return a.usageScrolled(-a.usagePage()), nil, true
	case tea.KeyPgDown:
		return a.usageScrolled(a.usagePage()), nil, true
	case tea.KeyRunes:
		if string(m.Runes) == sortKey && !m.Paste {
			a.usageUI.Sort = (v.Sort + 1) % usageSortCount
			return a, nil, true
		}
	case tea.KeyCtrlC:
		model, cmd, _ := a.closeUsage().park()
		return model.(App), cmd, true
	}
	return a.closeUsage(), nil, true
}

// usageScrolled moves the view's window by rows from where it is drawn.
func (a App) usageScrolled(by int) App {
	lines, aimed, room := a.usageLaid()
	top := a.usageUI.top(lines, aimed, room)
	a.usageUI.Scroll, a.usageUI.moved = min(max(top+by, 0), max(len(lines)-room, 0)), true
	return a
}

func (a App) usagePage() int {
	_, _, room := a.usageLaid()
	return max(room-1, 1)
}
