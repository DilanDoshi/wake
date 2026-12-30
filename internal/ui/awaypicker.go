package ui

// The away picker: what happened while the reader was out, in the shape /jump is -
// a titled box over the composer - one row per agent that spoke since the "you
// left off here" rule (roomrule.go), with the first line of its last message, blocked ones first,
// and the peers' talk collapsed into one row. `/away` opens it; a refocus after
// the window was blurred for awayAfter opens it too (awayOffered).
//
// Nothing here is classified or parsed: a row is the first line of what the agent last said and the
// state Wake already holds, so "needs your eyes" is only an agent's own words.
// Nothing is stored either - the rows are read off the lines after the rule when
// the box opens, and it is the picker Wake already has (Picker), not a new
// surface.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/render"
)

const (
	awayChatOnly     = "/away is for main chat and a team's chat"
	awayTitle        = "while you were away · since %s · %s · %s"
	awayHint         = "↑↓ move · ↵ open that agent · l to where you left off · esc close"
	awayBlockedWords = "waiting on you"
	awayAskedWords   = "asked you"
	awayQuietWords   = "turn ended, nothing said"
	awayPeersRow     = "↪ %s (%s)"
	awayNameSep      = " · " // between a name and its words: option rows collapse runs of spaces
	awayPairs        = 3     // how many senders → recipients the peers row names
	awayChrome       = 2     // the box's own two edge rows
)

// awayTally is what one agent said since the rule.
type awayTally struct {
	by    Agent
	words string
	last  int
}

// awayRow is one row of the box: the agent it opens ("" for the peers row) and its words.
type awayRow struct{ id, text string }

// awayPicker opens the box over the lines since the newest rule; false when there is
// no rule or nothing in the box.
func (a App) awayPicker() (App, bool) {
	r := a.roomAt(a.focus)
	lines, rule, ok := r.sinceLines()
	if !ok {
		return a, false
	}
	rows, agents := a.awayRows(lines)
	if len(rows) == 0 {
		return a, false
	}
	title := fmt.Sprintf(awayTitle, stampTime(rule.left, clock(), a.stamps.zone.location()), plural(len(lines), "line"), plural(agents, "agent"))
	options, targets := make([]string, len(rows)), make([]string, len(rows))
	for i, row := range rows {
		options[i], targets[i] = row.text, row.id
	}
	a.picker = Picker{Word: awayCommand, Title: title, Options: options, Targets: targets}
	return a, true
}

// awayTallies is each agent that spoke in lines, in the order it first did, with the first
// line of its last message, and the peers' messages as how many and between whom.
func awayTallies(lines []roomLine) (order []*awayTally, peers int, pairs []string) {
	by := map[string]*awayTally{}
	for i, l := range lines {
		if l.ev.Kind == core.KindCrossSession {
			peers++
			if pair := l.by.Name + "→" + l.recipient.Name; !slices.Contains(pairs, pair) {
				pairs = append(pairs, pair)
			}
			continue
		}
		if l.by.ID == "" {
			continue
		}
		t := by[l.by.ID]
		if t == nil {
			t = &awayTally{by: l.by}
			by[l.by.ID], order = t, append(order, t)
		}
		t.last = i
		switch {
		case l.ev.Kind == core.KindAssistantText:
			t.words = awayWords(l.ev.Text)
		case l.ev.Kind == core.KindPermissionRequest:
			t.words = awayAskedWords
		case l.ev.Kind == core.KindTurnEnd && t.words == "":
			t.words = awayQuietWords
		}
	}
	return order, peers, pairs
}

// awayWords is what a reply stands for in a row: its first line with a list's mark taken off, since a reply that
// opens with a list reads `zed · - 41…` otherwise (BUG-110). A line that is only a mark is passed over.
func awayWords(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if n := render.ListMarkerWidth(line + " "); n > 0 { // the space lets a mark standing alone read as one
			line = strings.TrimSpace(line[n:])
		} else if rest, ok := strings.CutPrefix(line, "•"); ok {
			line = strings.TrimSpace(rest)
		}
		if line != "" {
			return line
		}
	}
	return ""
}

// awayRows are the box's rows - blocked agents first, then the newest speaker first,
// the peers row last - and how many agents spoke.
func (a App) awayRows(lines []roomLine) ([]awayRow, int) {
	order, peers, pairs := awayTallies(lines)
	slices.SortStableFunc(order, func(x, y *awayTally) int {
		if bx, by := a.blocked(x.by.ID), a.blocked(y.by.ID); bx != by {
			if bx {
				return -1
			}
			return 1
		}
		return cmp.Compare(y.last, x.last)
	})
	rows := make([]awayRow, 0, len(order)+1)
	for _, t := range order {
		words := t.words
		if a.blocked(t.by.ID) {
			words = awayBlockedWords
		}
		rows = append(rows, awayRow{t.by.ID, a.awayGlyph(t.by.ID) + " " + t.by.Name + awayNameSep + words})
	}
	if peers > 0 {
		if len(pairs) > awayPairs {
			pairs = append(pairs[:awayPairs], "…")
		}
		rows = append(rows, awayRow{"", fmt.Sprintf(awayPeersRow, plural(peers, "peer message"), strings.Join(pairs, ", "))})
	}
	return rows, len(order)
}

func (a App) blocked(id string) bool {
	ag, ok := a.fleet.Agent(id)
	return ok && ag.State == "blocked"
}

// awayGlyph is an agent's state mark: the card's warning when it waits on the reader,
// the roster's done tick or state glyph otherwise, and a dot for one no longer held.
func (a App) awayGlyph(id string) string {
	ag, ok := a.fleet.Agent(id)
	switch {
	case !ok:
		return "·"
	case a.blocked(id):
		return strings.TrimSpace(cardLead)
	case a.fleet.done(id):
		return turnDoneGlyph
	}
	return glyphOf(ag.State)
}

// away is /away, in main chat or a team's chat.
func (a App) away(string) (App, tea.Cmd) {
	a = a.clearDraft()
	if !a.inRoom() {
		notice.Report("%s", awayChatOnly)
		return a, nil
	}
	next, ok := a.awayPicker()
	if !ok {
		notice.Report("%s", sinceNothing)
		return a, nil
	}
	return next, nil
}

// awayOffered opens the box when msg is the window regaining focus after a blur of
// awayAfter or more, with something new under a rule - and only over a pane that is
// free: main chat or a team's chat, an empty box, no card or menu over it. It must
// never cost the reader a draft or take a key meant for something drawn. A typed key
// that healed a missed report is not a focus report, and a terminal that sends none
// gets the pointer row and /away instead.
func (a App) awayOffered(msg tea.Msg, was presence) App {
	if _, ok := msg.(tea.FocusMsg); !ok || was.blurredAt.IsZero() || !a.paneFree() {
		return a
	}
	if clock().Sub(was.blurredAt) < cmp.Or(a.awayAfter, awayAfter) {
		return a
	}
	rules := a.roomAt(a.focus).catchup.rules
	if len(rules) == 0 || rules[len(rules)-1].drawn.Before(was.blurredAt) {
		return a // nothing landed during this absence: the newest rule is an earlier one's
	}
	if next, ok := a.awayPicker(); ok {
		return next
	}
	return a
}

// paneFree is whether nothing is drawn over the keys' pane and nothing is half typed
// in it: the room or a team chat, an empty box (not even a space), no card, none of the
// menus and views closeModalsExcept names, and neither the board nor the sidebar's
// search bar, which take the keys.
func (a App) paneFree() bool {
	_, carded := a.cardOf(a.focus)
	return a.inRoom() && a.composer().Value() == "" && !carded && !a.picker.Open() && !a.jumpPicker.Open() &&
		!a.resumePicker.Open() && a.rewind.Session == "" && !a.workflow.view.Open() && !a.help.view.Open() &&
		!a.mcpUI.menu.Open() && !a.statusUI.Open() && !a.usageUI.Up && !a.board.Up && !a.barFocused()
}

// awayView is the box: a titled frame over the composer, a row per agent through a
// card's own option rows, windowed to the rows the pane can spare.
func (p Picker) awayView(width int) string {
	w := max(width, minBlockWidth)
	inner := max(w-cardFrameWidth, 1)
	rows := make([]string, len(p.Options))
	for i, text := range p.Options {
		rows[i] = optionRow(text, inner, i == p.Cursor, false, AccentStyle)
	}
	visible := len(rows)
	if p.room > 0 {
		visible = max(min(visible, p.room-awayChrome), 1)
	}
	from := min(max(p.Cursor-visible+1, 0), max(len(rows)-visible, 0))
	body := lipgloss.NewStyle().PaddingLeft(1).Render(strings.Join(rows[from:from+visible], "\n"))
	return titledBox(body, w, BoxStyle.Padding(0), p.Title, awayHint, AccentStyle, HintStyle)
}

// confirmAway opens the cursored agent as a click on its roster row does; the peers
// row opens nothing.
func (a App) confirmAway(p Picker) App {
	if p.Cursor < 0 || p.Cursor >= len(p.Targets) || p.Targets[p.Cursor] == "" {
		return a
	}
	ag, ok := a.fleet.Agent(p.Targets[p.Cursor])
	if !ok {
		return a
	}
	next, _ := a.openedBy(App.openInNewPane, ag)
	return next
}

// awayKey is l in the box: to the rule, and the box is closed. Read ahead of the
// picker's own keys because a rune would otherwise close it and land in the draft.
func (a App) awayKey(m tea.KeyMsg) (App, bool) {
	if a.picker.Word != awayCommand || m.Type != tea.KeyRunes || m.Alt || m.Paste || string(m.Runes) != "l" {
		return a, false
	}
	a = a.closePicker()
	if moved, ok := a.roomAt(a.focus).atRule(); ok {
		a = a.withRoomIn(a.focus, moved)
	}
	return a, true
}
