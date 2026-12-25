package ui

// `/prs` (owner's 2026-12-23 ask, mockups and rulings 2026-12-24): every agent's pull requests, or one agent's, in a
// read-only menu over the composer, each with what GitHub says of it. The daemon is asked once when the menu opens
// and again on `r`, never on a timer; it runs `gh pr view` per PR and answers each as it returns, so rows fill in as
// they come (prsdraw.go). Nothing is written to any agent.

import (
	"maps"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	prsUsage  = prsVerb + " lists the fleet's pull requests, or " + prsVerb + " " + agentPrefix + "<who> lists one agent's"
	prsFailed = "could not ask the daemon about pull requests"

	// prsKeys is the view's key line, and the help's (helpcontent.go).
	prsKeys = "↑↓ move · ↵ open agent · o browser · r asks again · d dismisses · esc closes"
)

// PRsView is the open view. Pane is where it was opened and is drawn, Agent the one it is aimed at ("" for every
// agent's), Req the id of the ask whose answers it takes. Its fields are never written in place: answers is cloned
// on every change, since App values are copied about.
type PRsView struct {
	Up     bool
	Pane   string
	Agent  string
	Req    string
	Asking bool   // the daemon's last reply to Req has not come
	Cursor string // the row's key once the reader has moved it; "" follows the top row
	Top    int    // the first line drawn

	// Problem is why GitHub cannot be asked at all (rpc.PRProblemMissing or PRProblemAuth), "" for none.
	Problem string

	answers map[string]rpc.PRAnswer // by PR key, this ask's
}

// withAnswer folds one reply: an answer is kept under its PR, and the end of the ask closes it and carries the
// problem that spoke for all of them.
func (v PRsView) withAnswer(ans rpc.PRAnswer) PRsView {
	if ans.Last {
		v.Asking, v.Problem = false, ans.Problem
		return v
	}
	v.answers = maps.Clone(v.answers)
	if v.answers == nil {
		v.answers = map[string]rpc.PRAnswer{}
	}
	v.answers[ans.Key()] = ans
	return v
}

// prs is /prs [@who]: bare aims at the conversation it was typed in, or at every agent in main chat.
func (a App) prs(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	aimed := ""
	if fields := strings.Fields(arg); len(fields) > 0 {
		agent, ok := a.namedTarget(fields, prsUsage)
		if !ok {
			return a, nil
		}
		aimed = agent.ID
	} else if agent, ok := a.conversationAgent(); ok {
		aimed = agent.ID
	}
	a.statusUI, a.usageUI = StatusView{}, UsageView{} // one menu at a time
	return a.openPRs(aimed)
}

// openPRs puts the view up and asks the daemon, which ends the ask an earlier view of this window left running.
func (a App) openPRs(aimed string) (App, tea.Cmd) {
	a = a.closePRs()
	a.prsSeq++
	a.prsUI = PRsView{Up: true, Pane: a.focus, Agent: aimed, Req: "prs-" + strconv.Itoa(a.prsSeq)}
	return a.askPRs()
}

// askPRs writes the ask for the view's PRs under a fresh id. With nothing to ask it writes nothing.
func (a App) askPRs() (App, tea.Cmd) {
	asked := a.prsAsked()
	a.prsUI.Asking = len(asked) > 0
	if len(asked) == 0 {
		return a, nil
	}
	return a, a.write(prsFailed, rpc.Frame{Kind: rpc.FramePRStatus, RequestID: a.prsUI.Req, PRAsk: asked})
}

// closePRs takes the view down. An ask still running is stopped by a frame, written at Update's seam
// (takePRsStop) since the closers below are many and none can return a command.
func (a App) closePRs() App {
	if v := a.prsUI; v.Up && v.Asking {
		a.prsStop = v.Req
	}
	a.prsUI = PRsView{}
	return a
}

// takePRsStop writes the stop a close left, once.
func (a App) takePRsStop() (App, tea.Cmd) {
	if a.prsStop == "" {
		return a, nil
	}
	req := a.prsStop
	a.prsStop = ""
	return a, a.write(prsFailed, rpc.Frame{Kind: rpc.FramePRStatusStop, RequestID: req})
}

// prsArrived folds a reply into the open view; one for any other ask is late. The cursor is not touched: it follows
// the top row until the reader moves it, and from then on it is that PR's, so what ↵, o and d act on is always the
// row drawn under it.
func (a App) prsArrived(f rpc.Frame) App {
	v := a.prsUI
	if !v.Up || f.RequestID != v.Req || f.PRAnswer == nil {
		return a
	}
	a.prsUI = v.withAnswer(*f.PRAnswer)
	return a
}

// prsGapped is what a window that fell behind does to an ask under way: a reply the gap dropped will not come, so
// rows still being asked are no longer, and `r` asks again.
func (a App) prsGapped() App {
	a.prsUI.Asking = false
	return a
}

// prsKey reads the view's keys while its pane holds them, and closes on anything else, swallowing it - ⌃C closes
// and parks, as /usage's does. A card in the pane comes first and hides the view, so its keys pass through.
func (a App) prsKey(m tea.KeyMsg) (App, tea.Cmd, bool) {
	v := a.prsUI
	if !v.Up || v.Pane != a.focus {
		return a, nil, false
	}
	if _, carded := a.cardOf(v.Pane); carded {
		return a.closePRs(), nil, false
	}
	rows := a.prRows()
	at := prCursorIndex(rows, v.Cursor)
	switch m.Type {
	case tea.KeyUp:
		return a.prsMoved(rows, at-1), nil, true
	case tea.KeyDown:
		return a.prsMoved(rows, at+1), nil, true
	case tea.KeyEnter:
		return a.prsOpenAgent(rows, at)
	case tea.KeyCtrlC:
		model, cmd, _ := a.closePRs().park()
		return model.(App), cmd, true
	case tea.KeyRunes:
		if m.Paste || m.Alt || len(m.Runes) != 1 { // ⌥o is not o: a terminal that sends Option as Meta
			break
		}
		switch m.Runes[0] {
		case 'o':
			return a, a.prsOpenBrowser(rows, at), true
		case 'r':
			return a.prsAskAgain()
		case 'd':
			return a.prsDismissed(rows, at), nil, true
		}
	}
	return a.closePRs(), nil, true
}

// prCursorIndex is where the pinned cursor stands among rows, the first when it is not there.
func prCursorIndex(rows []prRow, key string) int {
	return max(prRowIndex(rows, key), 0)
}

func prRowIndex(rows []prRow, key string) int {
	for i, r := range rows {
		if r.key() == key {
			return i
		}
	}
	return -1
}

// prsMoved walks the cursor without wrapping, and brings it into view. A key that moves nothing (↑ on the top row)
// is no move: a cursor that follows the top keeps following it.
func (a App) prsMoved(rows []prRow, to int) App {
	if len(rows) == 0 {
		return a
	}
	to = clamp(to, 0, len(rows)-1)
	if to == prCursorIndex(rows, a.prsUI.Cursor) {
		return a
	}
	a.prsUI.Cursor = rows[to].key()
	return a.prsScrolled()
}

// prsOpenAgent opens the cursored row's agent as a click on its sidebar row does, and closes the view. An agent
// already drawn is only focused (openedBy), which for the pane the view is over is no change; a placement that is
// refused leaves the view up.
func (a App) prsOpenAgent(rows []prRow, at int) (App, tea.Cmd, bool) {
	if len(rows) == 0 {
		return a.closePRs(), nil, true
	}
	ag := rows[at].agent
	next, opened := a.openedBy(App.openInNewPane, ag)
	if !opened {
		return a, nil, true
	}
	return next.closePRs().selectOpened(ag.ID, ""), nil, true
}

// browserOpen opens an address in the machine's browser. A var so a test can stand in for it.
var browserOpen = openInBrowser

// prsOpenBrowser opens the cursored PR on github.com, in the browser of the machine this window runs on. The
// address is built from a PR the daemon already validated (rpc.PR.URL), never from text.
func (a App) prsOpenBrowser(rows []prRow, at int) tea.Cmd {
	if len(rows) == 0 {
		return nil
	}
	url := rows[at].pr.URL()
	if url == "" {
		return nil
	}
	return func() tea.Msg {
		if err := browserOpen(url); err != nil {
			notice.Report("could not open %s: %v", url, err)
		}
		return nil
	}
}

// prsAskAgain is `r`: the same PRs under a new id, every row asking again, and the daemon asks every one that is not
// final again, whatever its age. The ask it replaces is stopped too: with nothing left to ask (every row dismissed)
// no new ask would replace it.
func (a App) prsAskAgain() (App, tea.Cmd, bool) {
	if a.prsUI.Asking {
		a.prsStop = a.prsUI.Req
	}
	a.prsSeq++
	a.prsUI.Req = "prs-" + strconv.Itoa(a.prsSeq)
	a.prsUI.answers, a.prsUI.Problem = nil, ""
	next, cmd := a.askPRs()
	return next, cmd, true
}

// prsDismissed is `d`: the cursored PR is hidden from this window for the rest of its life - the list, the
// sidebar's row and the status bar - for a PR an agent only read. A cursor the reader had moved goes to the row after
// it; one following the top (or pinned to a row that has gone) keeps following it.
func (a App) prsDismissed(rows []prRow, at int) App {
	if len(rows) == 0 {
		return a
	}
	pinned := prRowIndex(rows, a.prsUI.Cursor) >= 0
	a.fleet = a.fleet.WithPRHidden(rows[at].agent.ID, rows[at].pr)
	left := a.prRows()
	a.prsUI.Cursor = ""
	if pinned && len(left) > 0 {
		a.prsUI.Cursor = left[min(at, len(left)-1)].key()
	}
	return a.prsScrolled()
}
