package ui

// The /usage view's rows: the plan windows with their bars, the agents' table in
// the chosen order, tokens by model, and a footnote saying what the figures
// count. A narrow pane drops columns rather than cutting figures.

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
	"github.com/DilanDoshi/wake/internal/version"
)

const (
	usageTitle    = "Usage"
	usageChecking = "checking…"
	usageOtherRun = "(the daemon is another build: restart the fleet if nothing comes)"
	usageNone     = "—"
	usageNoLimit  = "no five-hour limit listed"

	// What the figures count; the turns clause only where the table draws turns.
	usageTokensNote = "tokens: claude's totals per conversation, as of each agent's last finished turn (" + usageNone + " means none yet)"
	usageTurnsNote  = "turns: since Wake started"

	planLabelMax   = 14
	planResetCells = 14 // "resets 12:40am", "resets Mon 3pm"
	planBarMin     = 8
	planBarMax     = 40

	// The agents' table: a column is dropped below the width that holds it.
	turnsColumn  = 6
	tokensColumn = 7
	leftColumn   = 9
	modelColumn  = 12
	nameMin      = 4
	turnsAt      = 60
	modelAt      = 46
	leftAt       = 24

	// The by-model table: a label and 8-cell figures.
	figureColumn = 8
	cacheAt      = 55
	ioAt         = 37
)

// usageAgent is one live agent as the table draws it. reported is whether the
// daemon holds figures for it, and left whether its context is known.
type usageAgent struct {
	id, name, model string
	turns, tokens   int
	reported        bool
	contextLeft     int
	knowsContext    bool
	spend           []core.ModelSpend
}

// usageView is the view if it belongs to pane id, sized to the rows left under
// what is stacked over it.
func (a App) usageView(id string, width, height int, over string) string {
	v := a.usageUI
	if _, carded := a.cardOf(id); !v.Up || v.Pane != id || carded {
		return ""
	}
	room := a.menuRoom(id, width, height)
	if over != "" {
		room -= lipgloss.Height(over)
	}
	w := max(width, minBlockWidth)
	if room < 3 {
		return HintStyle.Render(ansi.Truncate(usageTitle, w, ellipsis))
	}
	lines, aimed := a.usageLines(max(w-cardFrameWidth, 1))
	top := v.top(lines, aimed, room-2)
	body := lipgloss.NewStyle().PaddingLeft(1).Render(strings.Join(windowRows(lines, top, room-2), "\n"))
	return titledBox(body, w, BoxStyle.Padding(0), usageTitle, usageKeys, AccentStyle, HintStyle)
}

// usageLaid is the view's rows in its pane, the aimed agent's among them, and
// how many it draws, for a key that moves them.
func (a App) usageLaid() (lines []string, aimed, room int) {
	id := a.usageUI.Pane
	width, height, ok := a.paneSize(id)
	if !ok {
		return nil, -1, 1
	}
	lines, aimed = a.usageLines(max(max(width, minBlockWidth)-cardFrameWidth, 1))
	return lines, aimed, max(a.menuRoom(id, width, height)-2, 1)
}

// top is the first row drawn: around a named agent until ↑↓ have moved.
func (v UsageView) top(lines []string, aimed, room int) int {
	at := v.Scroll
	if !v.moved && v.named && aimed >= 0 {
		at = aimed - room/2
	}
	return min(max(at, 0), max(len(lines)-room, 0))
}

// usageLines is the view's rows at width cells, and the aimed agent's, -1 none.
func (a App) usageLines(width int) ([]string, int) {
	v := a.usageUI
	lines := append(a.planLines(width), "")
	rows := sortedUsage(a.usageAgents(), v.Sort)
	table, at := agentTable(rows, width, v.Sort, v.Aimed)
	aimed := -1
	if at >= 0 {
		aimed = len(lines) + at
	}
	lines = append(lines, table...)
	if models := modelTable(rows, width); len(models) > 0 {
		lines = append(append(lines, ""), models...)
	}
	lines = append(append(lines, ""), footnote(width)...)
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, ellipsis) // one row each, so the scroll counts what is drawn
	}
	return lines, aimed
}

// planLines are the session, the week, each model's own week, and where the
// reading came from.
func (a App) planLines(width int) []string {
	p := a.usageUI.report.Plan
	labels := []string{"Session", "Week"}
	windows := []*rpc.SessionUsage{p.Session, p.Week}
	for _, m := range p.Models {
		u := m.SessionUsage
		labels, windows = append(labels, "Week·"+m.Name), append(windows, &u)
	}
	pad := 0
	for _, l := range labels {
		pad = max(pad, lipgloss.Width(l))
	}
	pad = min(pad, planLabelMax)
	out := make([]string, 0, len(labels)+1)
	for i, label := range labels {
		out = append(out, a.planRow(padded(label, pad), windows[i], i > 0, width)...)
	}
	if source := a.usageSource(); source != "" {
		out = append(out, HintStyle.Render(source))
	}
	return out
}

// planRow is one window: its bar, figure and reset, the reset on a row of its
// own where the pane cannot hold it beside them. weekly names the day.
func (a App) planRow(label string, u *rpc.SessionUsage, weekly bool, width int) []string {
	head := HintStyle.Render(label) + " "
	if u == nil {
		return []string{head + HintStyle.Render(a.missingWindow(!weekly))}
	}
	cells := min(width-lipgloss.Width(label)-1-1-usageFigureCells-2-planResetCells, planBarMax)
	if cells < planBarMin {
		cells = 0
	}
	bar, figure := usageBar(u, cells)
	if cells > 0 {
		bar += " "
	}
	row, reset := head+bar+figure, HintStyle.Render(resetText(*u, weekly, a.stamps.zone.location()))
	if lipgloss.Width(row)+2+lipgloss.Width(reset) > width {
		return []string{row, "  " + reset}
	}
	return []string{row + "  " + reset}
}

// missingWindow is what stands where a window has no figure. It claims only what
// the reading listed: claude leaves a window out at times (core's plan_test.go).
func (a App) missingWindow(session bool) string {
	v := a.usageUI
	p := v.report.Plan
	switch {
	case !v.heard || p.Checking:
		return usageChecking
	case session && !p.ReadAt.IsZero() && p.Problem == "":
		return usageNoLimit
	}
	return usageNone
}

// resetText is when a window resets, or that it has.
func resetText(u rpc.SessionUsage, weekly bool, loc *time.Location) string {
	at := u.Resets.In(loc)
	clock := at.Format(usageClock)
	if weekly {
		clock = at.Format("Mon ") + strings.Replace(clock, ":00", "", 1)
	}
	if u.Lapsed {
		return "reset " + clock
	}
	return "resets " + clock
}

// usageSource says where the plan figures came from, or why there are none.
func (a App) usageSource() string {
	v := a.usageUI
	p := v.report.Plan
	last := ""
	if !p.ReadAt.IsZero() {
		last = " · last read " + clockText(p.ReadAt, a.stamps.zone.location())
	}
	switch {
	case !v.heard && a.daemon.build != version.Build():
		return usageChecking + " " + usageOtherRun
	case !v.heard || p.Checking:
		return usageChecking + last
	case p.Problem != "":
		return p.Problem + last
	case !p.ReadAt.IsZero():
		return "from claude's /usage · read " + clockText(p.ReadAt, a.stamps.zone.location())
	}
	return ""
}

func clockText(t time.Time, loc *time.Location) string { return t.In(loc).Format(usageClock) }

// usageAgents is each agent the fleet runs, with what the daemon reported.
func (a App) usageAgents() []usageAgent {
	reported := map[string]rpc.AgentUsage{}
	for _, u := range a.usageUI.report.Agents {
		reported[u.SessionID] = u
	}
	var out []usageAgent
	for _, agent := range a.fleet.Agents() {
		if agent.Name == "" || agent.State == rpc.StateEnded || agent.State == rpc.StateParked {
			continue
		}
		u, ok := reported[agent.ID]
		left, knows := contextPercent(agent.ContextTokens, agent.ContextWindow)
		model := strings.TrimSuffix(agent.ConfirmedModel, longContextNote)
		if model == "" {
			model = modelName(modelKey(agent.Model), 0)
		}
		row := usageAgent{id: agent.ID, name: agent.Name, model: model,
			turns: u.Turns, reported: ok, contextLeft: left, knowsContext: knows, spend: u.Spend}
		for _, m := range u.Spend {
			row.tokens += spendTotal(m)
		}
		out = append(out, row)
	}
	return out
}

func spendTotal(m core.ModelSpend) int { return m.Input + m.Output + m.CacheWrite + m.CacheRead }

// modelSuffix is what claude adds to a model's id, in its usage keys and on init:
// a context window ("[1m]") or a release date ("-20251001").
var modelSuffix = regexp.MustCompile(`(\[[^\]]*\]|-[0-9]{8})+$`)

func modelKey(id string) string { return modelSuffix.ReplaceAllString(id, "") }

// sortedUsage is rows in the chosen order; an agent with no figure sorts last.
func sortedUsage(rows []usageAgent, by usageSort) []usageAgent {
	out := slices.Clone(rows)
	slices.SortStableFunc(out, func(x, y usageAgent) int {
		var n int
		switch by {
		case sortByTokens:
			n = cmp.Or(knownFirst(x.reported, y.reported), cmp.Compare(y.tokens, x.tokens))
		case sortByContext:
			n = cmp.Or(knownFirst(x.knowsContext, y.knowsContext), cmp.Compare(x.contextLeft, y.contextLeft))
		case sortByTurns:
			n = cmp.Or(knownFirst(x.reported, y.reported), cmp.Compare(y.turns, x.turns))
		}
		return cmp.Or(n, cmp.Compare(x.name, y.name))
	})
	return out
}

func knownFirst(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return -1
	}
	return 1
}

// agentTable is the header, a row each and the fleet's total, and the aimed
// agent's line among them, -1 for none.
func agentTable(rows []usageAgent, width int, by usageSort, aimed string) ([]string, int) {
	cols := tableColumns(width)
	mark := func(label string, s usageSort) string {
		if s == by {
			return label + "▾"
		}
		return label
	}
	out := []string{HintStyle.Render(cols.line(mark("agent", sortByName), "model", mark("turns", sortByTurns),
		mark("tokens", sortByTokens), mark("ctx left", sortByContext)))}
	at, reported, turns, tokens := -1, 0, 0, 0
	for _, r := range rows {
		turnsText, tokensText, leftText := usageNone, usageNone, usageNone
		if r.reported {
			reported++
			turns, tokens = turns+r.turns, tokens+r.tokens
			turnsText, tokensText = fmt.Sprint(r.turns), humanTokens(r.tokens)
		}
		if r.knowsContext {
			leftText = fmt.Sprintf("%d%%", r.contextLeft)
		}
		row := cols.line(r.name, r.model, turnsText, tokensText, leftText)
		if r.id != aimed {
			out = append(out, TextStyle.Render(row))
			continue
		}
		at = len(out)
		out = append(append(out, AccentStyle.Render(row)), modelDetail(r.spend, width)...)
	}
	total := "fleet · " + plural(len(rows), "agent")
	if reported < len(rows) {
		total += fmt.Sprintf(" (%d not counted)", len(rows)-reported)
	}
	if cols.model > 0 {
		cols.name, cols.model = cols.name+1+cols.model, 0
	}
	return append(out, TextStyle.Bold(true).Render(cols.line(total, "", fmt.Sprint(turns), humanTokens(tokens), ""))), at
}

// footnote is what the figures count, wrapped to width rather than cut.
func footnote(width int) []string {
	note := usageTokensNote
	if tableColumns(width).turns > 0 {
		note += " · " + usageTurnsNote
	}
	rows := strings.Split(ansi.Wordwrap(note, width, ""), "\n")
	for i, row := range rows {
		rows[i] = HintStyle.Render(row)
	}
	return rows
}

// usageColumns are the table's widths, 0 for a column the pane has no room for.
type usageColumns struct{ name, model, turns, tokens, left int }

func tableColumns(width int) usageColumns {
	c := usageColumns{tokens: tokensColumn}
	if width >= leftAt {
		c.left = leftColumn
	}
	if width >= turnsAt {
		c.turns = turnsColumn
	}
	if width >= modelAt {
		c.model = modelColumn
	}
	used := 0
	for _, w := range []int{c.model, c.turns, c.tokens, c.left} {
		if w > 0 {
			used += w + 1
		}
	}
	c.name = max(width-used, nameMin)
	return c
}

// line lays one row's cells into the columns, text left and figures right.
func (c usageColumns) line(name, model, turns, tokens, left string) string {
	out := padded(name, c.name)
	if c.model > 0 {
		out += " " + padded(model, c.model)
	}
	for _, f := range []struct {
		width int
		text  string
	}{{c.turns, turns}, {c.tokens, tokens}, {c.left, left}} {
		if f.width > 0 {
			out += " " + rightAligned(f.text, f.width)
		}
	}
	return out
}

// padded is s in exactly width cells, cut with an ellipsis or padded after.
func padded(s string, width int) string {
	s = ansi.Truncate(s, width, ellipsis)
	return s + strings.Repeat(" ", max(width-lipgloss.Width(s), 0))
}

func rightAligned(s string, width int) string {
	s = ansi.Truncate(s, width, ellipsis)
	return strings.Repeat(" ", max(width-lipgloss.Width(s), 0)) + s
}

// spendByModel is the spends summed by model, one entry however claude spells an
// id, the biggest first.
func spendByModel(spends ...[]core.ModelSpend) []core.ModelSpend {
	byModel := map[string]core.ModelSpend{}
	for _, spend := range spends {
		for _, m := range spend {
			key := modelKey(m.Model)
			t := byModel[key]
			byModel[key] = core.ModelSpend{Model: key, Input: t.Input + m.Input, Output: t.Output + m.Output,
				CacheWrite: t.CacheWrite + m.CacheWrite, CacheRead: t.CacheRead + m.CacheRead}
		}
	}
	models := make([]core.ModelSpend, 0, len(byModel))
	for _, m := range byModel {
		models = append(models, m)
	}
	slices.SortFunc(models, func(x, y core.ModelSpend) int {
		return cmp.Or(cmp.Compare(spendTotal(y), spendTotal(x)), cmp.Compare(x.Model, y.Model))
	})
	return models
}

// The aimed agent's listing sits two cells in under its row and hangs a wrapped
// line two cells further. It wraps one cell short of the room, since a hyphen
// is written past the limit.
const (
	detailIndent = "  "
	detailMargin = 5
)

// modelDetail is claude's own listing of an agent's models, as its /usage draws a
// session's: each model's four counts apart, never a total, and no dollar figure
// (Wake reads none of claude's). Nothing for an agent with no figure.
func modelDetail(spend []core.ModelSpend, width int) []string {
	var out []string
	for _, m := range spendByModel(spend) {
		text := fmt.Sprintf("%s: %s input, %s output, %s cache read, %s cache write",
			m.Model, humanTokens(m.Input), humanTokens(m.Output), humanTokens(m.CacheRead), humanTokens(m.CacheWrite))
		for i, row := range strings.Split(ansi.Wordwrap(text, width-detailMargin, ""), "\n") {
			indent := detailIndent
			if i > 0 {
				indent += detailIndent
			}
			out = append(out, TextStyle.Render(indent+row))
		}
	}
	return out
}

// modelTable is the listed agents' tokens by model, the biggest first; nil for
// none.
func modelTable(rows []usageAgent, width int) []string {
	spends := make([][]core.ModelSpend, len(rows))
	for i, r := range rows {
		spends[i] = r.spend
	}
	models := spendByModel(spends...)
	if len(models) == 0 {
		return nil
	}
	heads := []string{"input", "output", "cache wr", "cache rd", "total"}
	cells := func(m core.ModelSpend) []string {
		return []string{humanTokens(m.Input), humanTokens(m.Output), humanTokens(m.CacheWrite), humanTokens(m.CacheRead), humanTokens(spendTotal(m))}
	}
	keep := []int{0, 1, 2, 3, 4}
	if width < cacheAt {
		keep = []int{0, 1, 4}
	}
	if width < ioAt {
		keep = []int{4}
	}
	label := max(width-len(keep)*(figureColumn+1), nameMin)
	line := func(name string, figures []string) string {
		out := padded(name, label)
		for _, i := range keep {
			out += " " + rightAligned(figures[i], figureColumn)
		}
		return out
	}
	out := []string{HintStyle.Render(line("by model", heads))}
	for _, m := range models {
		out = append(out, TextStyle.Render(line(modelName(m.Model, 0), cells(m))))
	}
	return out
}
