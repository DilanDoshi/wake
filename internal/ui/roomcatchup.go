package ui

// What a reader scrolled back, or back from a long absence, is told in main chat
// and a team's chat: the follow banner the conversation pane already draws, with a
// count (D); a pointer row to the "you left off here" rule while it is above the
// view and unseen (A); and /since, which goes there and back.
//
// Both rows replace a transcript row they cover, as the conversation's banner
// does, so no chrome is added and nothing moves under the reader. What they say
// is read off the lines and the scroll - nothing is stored for them beyond the
// rules (roomrule.go) - and the count is measured once per change, not per frame
// (marks).

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/notice"
)

// roomBannerForms are the banner's words, longest first: lines below, how many
// agents said them, and how to get there. The instruction is never cut, only
// said in fewer words, as followBannerForms'.
var roomBannerForms = [...]string{
	"↓ %s new below · %s · scroll down, End or click here",
	"↓ %s new below · End or click here",
	"↓ %s new below · click here",
	"↓ %s new · click here",
}

// roomMoreForms replace them while the rule is on screen: the reader is where
// /since took them, and the same command takes them back.
var roomMoreForms = [...]string{
	"↓ %s more below · /since returns to the newest",
	"↓ %s more below · /since = newest",
	"↓ %s more · /since",
}

// roomPointerForms is the pointer row to the rule above the view.
var roomPointerForms = [...]string{
	"↑ %s new since %s · /since jumps there",
	"↑ %s new since %s · /since",
	"↑ %s new · /since",
}

const (
	sinceNothing  = "nothing new since you left"
	sinceChatOnly = "/since is for main chat and a team's chat"
)

// roomMarks is what the pointer and the banner say, measured off the drawn lines.
type roomMarks struct {
	ruleRow     int // the absolute row the newest rule's line starts on; -1 when none is drawn
	sinceRule   int // the lines drawn from the rule's on
	below       int // the lines that start below the view
	belowAgents int // the agents who said them
}

// marksCache holds the last measurement, shared by every copy of a Room as the
// composer's measure is: a frame asks for it, a change to the room or the scroll
// replaces it. Nil measures every time.
type marksCache struct {
	key   marksKey
	marks roomMarks
}

type marksKey struct {
	lines, first, rows, top, height int
	newest                          uint64
	focus, channel                  string
	narrowed                        bool
}

// newMarksCache is an empty cache: its key matches no room.
func newMarksCache() *marksCache { return &marksCache{key: marksKey{lines: -1}} }

// marks is the room's roomMarks for the window it is scrolled to.
func (r Room) marks() roomMarks {
	t := r.tr
	top := t.viewTop()
	key := marksKey{r.said.len(), r.said.first(), t.lines.len(), top, t.height, r.newestRuleID(), r.focus, r.channelKey, r.narrowed}
	if r.catchup.cache != nil && r.catchup.cache.key == key {
		return r.catchup.cache.marks
	}
	m := r.measure(top)
	if r.catchup.cache != nil {
		r.catchup.cache.key, r.catchup.cache.marks = key, m
	}
	return m
}

func (r Room) newestRuleID() uint64 {
	if len(r.catchup.rules) == 0 {
		return 0
	}
	return r.catchup.rules[len(r.catchup.rules)-1].id
}

// measure walks the drawn lines once: where the newest rule's line starts and how many
// follow it, and how many lines reach below the view - those the banner covers or hides
// past - and whose they are. The rule's line is found by its id; what comes after it is
// what comes after it in the room, whatever ids a history merge gave the lines before it.
func (r Room) measure(top int) roomMarks {
	covered := top + r.tr.height - 1 // the row the banner is drawn over
	m := roomMarks{ruleRow: -1}
	rule := r.newestRuleID()
	started := false
	agents := map[string]bool{}
	at := r.tr.lines.first() + r.bannerRows()
	for _, l := range r.said.slice(r.said.first(), r.said.len()) {
		started = started || (rule != 0 && l.id == rule)
		if l.rows == 0 {
			continue
		}
		if started && m.ruleRow < 0 {
			m.ruleRow = at
		}
		if m.ruleRow >= 0 {
			m.sinceRule++
		}
		if at+l.rows > covered {
			m.below++
			agents[l.by.ID] = l.by.ID != ""
		}
		at += l.rows
	}
	delete(agents, "")
	m.belowAgents = len(agents)
	return m
}

// withCatchupRows draws the pointer over the transcript's first row and the banner
// over its last, as the conversation's banner covers its last.
func (r Room) withCatchupRows(rendered string, width int) string {
	t := r.tr
	if t.atBottom() && len(r.catchup.rules) == 0 {
		return rendered
	}
	m := r.marks()
	top := t.viewTop()
	pointer, banner := r.pointsAtRule(m, top), !t.atBottom()
	rows := strings.Split(rendered, "\n")
	if (!pointer && !banner) || len(rows) < 3 {
		return rendered
	}
	if pointer {
		rule := r.catchup.rules[len(r.catchup.rules)-1]
		when := stampTime(rule.left, clock(), r.stamps.zone.location())
		rows[0] = lastReadStyle.Width(width).Render(ansi.Truncate(roomForm(roomPointerForms[:], width, plural0(m.sinceRule), when), width, ""))
	}
	if banner {
		forms, args := roomBannerForms[:], []any{plural0(m.below), plural(m.belowAgents, "agent")}
		if m.ruleRow >= top && m.ruleRow < top+t.height { // the rule is on screen
			forms, args = roomMoreForms[:], []any{plural0(m.below)}
		}
		rows[len(rows)-1] = bannerRow(roomForm(forms, width, args...), width)
	}
	return strings.Join(rows, "\n")
}

// pointsAtRule says whether the pointer row draws: the newest rule is above the
// view and no key or click has come since it was drawn.
func (r Room) pointsAtRule(m roomMarks, top int) bool {
	if len(r.catchup.rules) == 0 || m.ruleRow < 0 || m.ruleRow >= top {
		return false
	}
	return !r.catchup.presence.lastInput.After(r.catchup.rules[len(r.catchup.rules)-1].drawn)
}

// plural0 is the figure alone, which the banner's forms put a noun after.
func plural0(n int) string { return fmt.Sprint(n) }

// roomForm is the longest of forms that fits width, filled with args taken as each
// form's verbs need them, or the shortest.
func roomForm(forms []string, width int, args ...any) string {
	text := ""
	for _, form := range forms {
		text = fmt.Sprintf(form, args[:min(strings.Count(form, "%s"), len(args))]...)
		if ansi.StringWidth(text) <= width {
			return text
		}
	}
	return text
}

// sinceRule is /since: to the newest rule, or - from where it took the reader -
// back to the newest line. false when no rule is drawn.
func (r Room) sinceRule() (Room, bool) {
	m := r.marks()
	if m.ruleRow < 0 {
		return r, false
	}
	t := r.tr
	if top := t.viewTop(); !t.atBottom() && m.ruleRow >= top && m.ruleRow < top+t.height {
		return r.JumpToLatest(), true
	}
	return r.atRule()
}

// ruleContextRows is how many rows of what was read stay above the rule when /since lands on it.
const ruleContextRows = 2

// atRule scrolls to the newest rule, with ruleContextRows above it. false when no rule is drawn.
func (r Room) atRule() (Room, bool) {
	m := r.marks()
	if m.ruleRow < 0 {
		return r, false
	}
	r.tr.scroll = min(max(m.ruleRow-ruleContextRows, r.tr.first()), r.tr.bottom())
	r.catchup.sent = sentCursor{}
	return r, true
}

// sinceLines are the lines drawn from the newest rule's line on, and that rule.
func (r Room) sinceLines() ([]roomLine, roomRule, bool) {
	if len(r.catchup.rules) == 0 {
		return nil, roomRule{}, false
	}
	rule := r.catchup.rules[len(r.catchup.rules)-1]
	var lines []roomLine
	started := false
	for _, l := range r.said.slice(r.said.first(), r.said.len()) {
		started = started || l.id == rule.id
		if started && l.rows > 0 {
			lines = append(lines, l)
		}
	}
	return lines, rule, len(lines) > 0
}

// JumpToLatest returns to the newest line and follows it again: a click on the
// banner, End, and /since from near the rule.
func (r Room) JumpToLatest() Room {
	r.tr = r.tr.toBottom()
	r.catchup.sent = sentCursor{}
	return r
}

// since is /since, in main chat or a team's chat.
func (a App) since(string) (App, tea.Cmd) {
	a = a.clearDraft()
	if !a.inRoom() {
		notice.Report("%s", sinceChatOnly)
		return a, nil
	}
	moved, ok := a.roomAt(a.focus).sinceRule()
	if !ok {
		notice.Report("%s", sinceNothing)
		return a, nil
	}
	return a.withRoomIn(a.focus, moved), nil
}
