package ui

// `/usage`: the account's plan windows, each live agent's turns and tokens, and
// tokens by model, in a read-only menu over the composer. Nothing is written to
// an agent; the daemon is asked once, at open.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// usageFleet is alex, bea and cy live beside the manager, dee parked.
func usageFleet() rpc.Status {
	return rpc.Status{Running: true, ManagerClaude: "manager-harbor", Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: rpc.StateIdle, ConfirmedModel: "Opus 5.5 (1M context)", ContextTokens: 124_000, ContextWindow: 200_000},
		{ID: "s2", Name: "bea", State: rpc.StateWorking, Model: "claude-sonnet-5-5", ContextTokens: 20_000, ContextWindow: 200_000},
		{ID: "s3", Name: "cy", State: rpc.StateIdle, ConfirmedModel: "Haiku 5.5"},
		{ID: "m1", Name: core.ManagerName, State: rpc.StateIdle, ConfirmedModel: "Opus 5.5"},
		{ID: "s4", Name: "dee", State: rpc.StateParked},
	}}
}

// usageReply is a finished reading: alex the biggest spender, cy with none.
func usageReply() rpc.Frame {
	reset := time.Date(2026, 12, 21, 15, 0, 0, 0, time.Local)
	session := reset.Add(-48 * time.Hour).Add(-70 * time.Minute)
	window := func(p int, at time.Time) *rpc.SessionUsage { return &rpc.SessionUsage{Percent: p, Resets: at} }
	spend := func(model string, out int) []core.ModelSpend {
		return []core.ModelSpend{{Model: model, Input: 10, Output: out, CacheWrite: 20, CacheRead: 30}}
	}
	return rpc.Frame{Kind: rpc.FrameUsageReply, Usage: &rpc.UsageReport{
		Agents: []rpc.AgentUsage{
			{SessionID: "s1", Turns: 4, Spend: spend("claude-opus-5-5", 12_400_000)},
			{SessionID: "s2", Turns: 9, Spend: spend("claude-sonnet-5-5", 2_000_000)},
			{SessionID: "m1", Turns: 2, Spend: spend("claude-opus-5-5", 3_000_000)},
		},
		Plan: rpc.PlanReport{
			Session: window(34, session), Week: window(32, reset),
			Models: []rpc.ModelUsage{{Name: "Fable", SessionUsage: *window(1, reset)}},
			ReadAt: time.Date(2026, 12, 19, 16, 9, 0, 0, time.Local),
		},
	}}
}

// usageDM opens /usage in alex's conversation at w by h.
func usageDM(t *testing.T, w, h int) (App, *recorder) {
	t.Helper()
	fresh(t)
	rec := newRecorder(t)
	st := usageFleet()
	a := dmApp(rec, Stream{}, "s1", "alex").withSize(w, h).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	rec.taken(t)
	m, cmd := typeAndSubmit(a, usageVerb)
	drainBatch(cmd)
	return m.(App), rec
}

func TestSlashUsageAsksTheDaemonOnceAndWritesNothingToAnAgent(t *testing.T) {
	a, rec := usageDM(t, 140, 40)
	got := rec.taken(t)
	if len(got) != 1 || got[0].Kind != rpc.FrameUsage || got[0].SessionID != "" {
		t.Fatalf("wrote %v, want one usage ask", sentKinds(got))
	}
	out := shown(a)
	for _, want := range []string{usageTitle, "alex", "bea", "cy", "manager-harbor", usageChecking} {
		if !strings.Contains(out, want) {
			t.Errorf("the menu does not show %q before the reply:\n%s", want, out)
		}
	}
	if box := stripANSI(a.usageView("s1", 100, 40, "")); strings.Contains(box, "dee") {
		t.Errorf("a parked agent is listed:\n%s", box)
	}
	if a.composer().Value() != "" {
		t.Errorf("the command stayed in the draft: %q", a.composer().Value())
	}
}

// The reply names the plan's windows and resets, each agent's turns, tokens and
// context, the fleet's total and the tokens by model.
func TestTheUsageReplyFillsThePlanTheTableAndTheModels(t *testing.T) {
	a, _ := usageDM(t, 140, 60)
	out := stripANSI(a.applyFrame(usageReply()).usageView("s1", 100, 60, ""))
	for _, want := range []string{
		"Session", "34%", "Week", "32%", "Week·Fable", "1%", "resets Mon 3pm", "read 4:09pm",
		"Opus 5.5", "Sonnet 5.5", "Haiku 5.5", "12.4m", "38%", "90%",
		"fleet · 4 agents (1 not counted)", "17.4m", "15.4m",
		"by model", "cache rd",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the menu does not show %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "1M context") {
		t.Errorf("a model name carries the long-context note:\n%s", out)
	}
}

// rowOrder is which of the names the table draws first, second, third.
func rowOrder(view string, names ...string) []string {
	var out []string
	_, table, _ := strings.Cut(view, "ctx left")
	for _, line := range strings.Split(table, "\n") {
		for _, name := range names {
			if strings.Contains(line, "│ "+name+" ") {
				out = append(out, name)
			}
		}
	}
	return out
}

func TestSCyclesTheTableThroughItsSorts(t *testing.T) {
	a, _ := usageDM(t, 140, 60)
	a = a.applyFrame(usageReply())
	names := []string{"alex", "bea", "manager-harbor"}
	for _, want := range [][]string{
		{"alex", "manager-harbor", "bea"}, // tokens
		{"alex", "bea", "manager-harbor"}, // least context left first
		{"bea", "alex", "manager-harbor"}, // turns
		{"alex", "bea", "manager-harbor"}, // name
		{"alex", "manager-harbor", "bea"}, // tokens again
	} {
		if got := rowOrder(shown(a), names...); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("sort %d: rows %v, want %v\n%s", a.usageUI.Sort, got, want, shown(a))
		}
		a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	}
}

// A pane too short for the whole view scrolls it.
func TestArrowsScrollAViewTallerThanThePane(t *testing.T) {
	a, _ := usageDM(t, 140, 20)
	a = a.applyFrame(usageReply())
	if strings.Contains(shown(a), "by model") {
		t.Fatalf("the whole view fits at 20 rows, so this asserts nothing:\n%s", shown(a))
	}
	for range 40 {
		a = pressMenu(a, keyDown)
	}
	if out := shown(a); !strings.Contains(out, "by model") || strings.Contains(out, "Session") {
		t.Errorf("↓ did not reach the end of the view:\n%s", out)
	}
	for range 40 {
		a = pressMenu(a, keyUp)
	}
	if out := shown(a); !strings.Contains(out, "Session") {
		t.Errorf("↑ did not return to the top:\n%s", out)
	}
}

// Any other key closes it and is not typed; ⌃C closes it and parks.
func TestAnyOtherKeyClosesTheViewAndIsNotTyped(t *testing.T) {
	for _, key := range []tea.KeyMsg{keyEsc, keyEnter, {Type: tea.KeyRunes, Runes: []rune("x")}} {
		a, _ := usageDM(t, 140, 40)
		a = pressMenu(a, key)
		if a.usageUI.Up || a.composer().Value() != "" {
			t.Errorf("%v left the view up (%v) or typed %q", key, a.usageUI.Up, a.composer().Value())
		}
	}
	a, rec := usageDM(t, 140, 40)
	rec.taken(t)
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyCtrlC})
	got := rec.taken(t)
	if a.usageUI.Up || len(got) != 1 || got[0].Kind != rpc.FramePark || got[0].SessionID != "s1" {
		t.Errorf("⌃C: view up %v, wrote %v, want a park of s1", a.usageUI.Up, sentKinds(got))
	}
}

// In main chat it needs no target; @who aims it, either way round; a team or
// anything else is refused.
func TestUsageIsAimedLikeStatus(t *testing.T) {
	for _, tc := range []struct{ draft, aimed string }{
		{usageVerb, ""},
		{usageVerb + " @bea", "s2"},
		{"@bea " + usageVerb, "s2"},
	} {
		fresh(t)
		rec := newRecorder(t)
		st := usageFleet()
		a := NewRoomApp(rec, Stream{}, nil).withSize(140, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
		m, cmd := typeAndSubmit(a, tc.draft)
		drainBatch(cmd)
		a = m.(App)
		if !a.usageUI.Up || a.usageUI.Aimed != tc.aimed {
			t.Errorf("%q: up %v aimed %q, want %q", tc.draft, a.usageUI.Up, a.usageUI.Aimed, tc.aimed)
		}
	}
	a, _ := usageDM(t, 140, 40)
	if a.usageUI.Aimed != "s1" {
		t.Errorf("a conversation's /usage is not aimed at its agent: %q", a.usageUI.Aimed)
	}
	fresh(t)
	rec := newRecorder(t)
	st := usageFleet()
	b := NewRoomApp(rec, Stream{}, nil).withSize(140, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	m, cmd := typeAndSubmit(b, usageVerb+" everything")
	drainBatch(cmd)
	if m.(App).usageUI.Up || len(rec.taken(t)) != 0 {
		t.Error("an argument that names no one opened the view")
	}
}

// An aimed row is in view even when the table is longer than the pane.
func TestAnAimedRowIsScrolledIntoView(t *testing.T) {
	fresh(t)
	st := usageFleet()
	a := NewRoomApp(newRecorder(t), Stream{}, nil).withSize(140, 16).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	m, cmd := typeAndSubmit(a, usageVerb+" @cy")
	drainBatch(cmd)
	if out := shown(m.(App).applyFrame(usageReply())); !strings.Contains(out, "│ cy ") {
		t.Errorf("the aimed row is out of view:\n%s", out)
	}
}

// A card comes first: the view is not drawn and its keys reach the card.
func TestACardInThePaneTakesTheKeys(t *testing.T) {
	a, _ := usageDM(t, 140, 40)
	a = a.observe("s1", permissionAsk(t))
	if strings.Contains(shown(a), usageTitle+" ─") {
		t.Errorf("the view is drawn over a card:\n%s", shown(a))
	}
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	top, ok := a.cardOf("s1")
	if _, armed := a.cards.armedKey(top); !ok || !armed || a.usageUI.Up {
		t.Errorf("the card's key did not reach it: card %v, view up %v", ok, a.usageUI.Up)
	}
}

func TestAFocusChangeClosesTheView(t *testing.T) {
	a, _ := usageDM(t, 140, 40)
	a = a.withFocus("")
	if a.usageUI.Up {
		t.Error("the view stayed up in a pane it was not opened in")
	}
}

// At 80 columns and in the narrowest split no drawn row is wider than the pane
// and no line wraps inside the box, so the rows counted are the rows drawn.
func TestTheUsageViewFitsItsPane(t *testing.T) {
	for _, width := range []int{78, 98, 50, 30, 25, minPaneWidth} {
		a, _ := usageDM(t, width, 40)
		a = a.applyFrame(usageReply())
		for i, row := range strings.Split(a.View(), "\n") {
			if w := lipgloss.Width(row); w > width {
				t.Errorf("width %d: row %d is %d cells: %q", width, i, w, stripANSI(row))
			}
		}
		pane, _, _ := a.paneSize("s1")
		lines, _ := a.usageLines(max(max(pane, minBlockWidth)-cardFrameWidth, 1))
		for i, line := range lines {
			if w := lipgloss.Width(line); w > max(pane, minBlockWidth)-cardFrameWidth {
				t.Errorf("width %d: line %d is %d cells: %q", width, i, w, stripANSI(line))
			}
		}
		for _, line := range lines {
			if strings.Contains(line, "12.4m") && strings.Contains(line, ellipsis) {
				t.Errorf("width %d: a column the pane has no room for cuts a row: %q", width, stripANSI(line))
			}
		}
		box := a.usageView("s1", pane, 60, "")
		if got := lipgloss.Height(box); got != len(lines)+2 {
			t.Errorf("width %d: the box is %d rows for %d lines, so one wrapped:\n%s", width, got, len(lines), stripANSI(box))
		}
		if !strings.Contains(stripANSI(box), "Mon 3pm") {
			t.Errorf("width %d: a reset was cut:\n%s", width, stripANSI(box))
		}
		if box == "" || !strings.Contains(stripANSI(box), "alex") {
			t.Errorf("width %d: the view lost its table:\n%s", width, stripANSI(box))
		}
		for _, row := range strings.Split(box, "\n") {
			if w := lipgloss.Width(row); w > pane {
				t.Errorf("width %d: a view row is %d cells of %d: %q", width, w, pane, stripANSI(row))
			}
		}
	}
}

// Why there is no fresh reading is said, and a lapsed window draws empty.
func TestTheViewSaysWhyThereIsNoReading(t *testing.T) {
	for _, tc := range []struct{ name, problem, want string }{
		{"no plan", "this login has no plan limits (API key, or signed out)", "no plan limits"},
		{"failed", "claude did not answer its /usage", "claude did not answer"},
	} {
		a, _ := usageDM(t, 140, 40)
		reply := usageReply()
		reply.Usage.Plan = rpc.PlanReport{Problem: tc.problem}
		if out := shown(a.applyFrame(reply)); !strings.Contains(out, tc.want) {
			t.Errorf("%s: the menu does not say %q:\n%s", tc.name, tc.want, out)
		}
	}
	a, _ := usageDM(t, 140, 40)
	reply := usageReply()
	reply.Usage.Plan.Session.Lapsed = true
	if out := shown(a.applyFrame(reply)); !strings.Contains(out, "reset "+reply.Usage.Plan.Session.Resets.Format("3:04pm")) {
		t.Errorf("a lapsed window does not say it reset:\n%s", out)
	}
}

// One menu at a time: a /resume listing landing late takes its place, and a
// rewind listing landing late does not open over it.
func TestALateListingDoesNotStackOverTheUsageView(t *testing.T) {
	a, _ := usageDM(t, 140, 40)
	if b := a.openResume(twoRows(), 0); b.usageUI.Up {
		t.Error("/resume opened over the view")
	}
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameRewindTargetsReply, SessionID: "s1",
		RewindTargets: []rpc.RewindTarget{{UUID: "u1", Text: "earlier"}}})
	if a.rewind.Session != "" || !a.usageUI.Up {
		t.Errorf("rewind opened over the view: %+v, view up %v", a.rewind.Session, a.usageUI.Up)
	}
}

// claude's modelUsage keys carry a context-window or date suffix, and one model
// is one row however it is spelled.
func TestAModelIsOneRowHoweverItsIDIsSpelled(t *testing.T) {
	a, _ := usageDM(t, 140, 60)
	reply := usageReply()
	reply.Usage.Agents = []rpc.AgentUsage{
		{SessionID: "s1", Turns: 1, Spend: []core.ModelSpend{{Model: "claude-opus-5-5[1m]", Output: 1_000_000},
			{Model: "claude-sonnet-5-6[1m]", Output: 500_000}}},
		{SessionID: "s2", Turns: 1, Spend: []core.ModelSpend{{Model: "claude-opus-5-5", Output: 2_000_000},
			{Model: "claude-sonnet-5-6", Output: 250_000}, {Model: "claude-haiku-4-5-20251001", Output: 5}}},
	}
	out := stripANSI(a.applyFrame(reply).usageView("s1", 100, 60, ""))
	_, models, _ := strings.Cut(out, "by model")
	if strings.Contains(models, "[1m]") || strings.Contains(models, "claude-") || !strings.Contains(models, "Haiku 4.5") ||
		strings.Count(models, "Opus 5.5") != 1 || !strings.Contains(models, "3.0m") ||
		strings.Count(models, "Sonnet 5.6") != 1 || !strings.Contains(models, "750.0k") {
		t.Errorf("by model = %q, want one Opus 5.5 row of 3.0m, one Sonnet 5.6 row of 750.0k and Haiku 4.5", models)
	}
}

// A bare /usage in a conversation highlights its agent and opens at the top, so
// the plan's limits are in view; @who scrolls to the row it names.
func TestOnlyANamedAgentScrollsTheView(t *testing.T) {
	a, _ := usageDM(t, 140, 16)
	a = a.applyFrame(usageReply())
	if out := shown(a); !strings.Contains(out, "Session") {
		t.Errorf("a bare /usage scrolled the limits away:\n%s", out)
	}
}

// A pasted "s" is not the sort key.
func TestAPasteIsNotASort(t *testing.T) {
	a, _ := usageDM(t, 140, 40)
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(sortKey), Paste: true})
	if a.usageUI.Up {
		t.Error("a pasted s sorted the view instead of closing it")
	}
}

// The total row counts its agents in English: none, one, several.
func TestTheUsageTotalCountsItsAgents(t *testing.T) {
	for _, tc := range []struct {
		agents []rpc.SessionStatus
		want   string
	}{
		{nil, "fleet · 0 agents"},
		{[]rpc.SessionStatus{{ID: "s1", Name: "alex", State: rpc.StateParked}}, "fleet · 0 agents"},
		{[]rpc.SessionStatus{{ID: "s1", Name: "alex", State: rpc.StateIdle}}, "fleet · 1 agent "},
		{[]rpc.SessionStatus{{ID: "s1", Name: "alex", State: rpc.StateIdle}, {ID: "s2", Name: "bea", State: rpc.StateIdle}}, "fleet · 2 agents"},
	} {
		fresh(t)
		st := rpc.Status{Running: true, Sessions: tc.agents}
		a := NewRoomApp(newRecorder(t), Stream{}, nil).withSize(140, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
		m, cmd := typeAndSubmit(a, usageVerb)
		drainBatch(cmd)
		if out := stripANSI(m.(App).usageView("", 100, 40, "")) + " "; !strings.Contains(out, tc.want) {
			t.Errorf("%d agents: the total does not read %q:\n%s", len(tc.agents), tc.want, out)
		}
	}
}

// A fleet's cache reads run to billions. A figure the column cannot hold is cut to
// a different number, so the table draws it in b, in the row, the fleet's total
// and tokens by model alike.
func TestBillionsOfTokensAreNotCutInTheTable(t *testing.T) {
	a, _ := usageDM(t, 140, 60)
	reply := usageReply()
	reply.Usage.Agents[0].Spend = []core.ModelSpend{{Model: "claude-opus-5-5", Output: 20_000_000, CacheRead: 11_300_800_000}}
	lines, _ := a.applyFrame(reply).usageLines(58)
	rows := map[string]bool{}
	for _, line := range lines {
		text := stripANSI(line)
		for _, row := range []string{"alex", "fleet ·", "Opus 5.5"} {
			if !strings.HasPrefix(text, row) {
				continue
			}
			rows[row] = strings.Contains(text, "11.3b") && !strings.Contains(text, ellipsis)
			if !rows[row] {
				t.Errorf("the %q row does not read 11.3b whole: %q", row, text)
			}
		}
	}
	if len(rows) != 3 {
		t.Errorf("found the rows %v, want alex, the fleet's total and Opus 5.5", rows)
	}
}

// The footnote wraps to the pane rather than being cut, and names turns only
// where the table draws that column.
func TestTheFootnoteIsWrappedNotCutAndNamesTurnsOnlyWhereTheyAreDrawn(t *testing.T) {
	a, _ := usageDM(t, 140, 60)
	a = a.applyFrame(usageReply())
	for _, tc := range []struct {
		width      int
		turnsShown bool
	}{{30, false}, {58, false}, {100, true}} {
		lines, _ := a.usageLines(tc.width)
		header, foot, blank := "", []string{}, -1
		for i, line := range lines {
			if line == "" {
				blank = i
			}
			if strings.Contains(stripANSI(line), "ctx left") {
				header = stripANSI(line)
			}
		}
		for _, line := range lines[blank+1:] {
			text := stripANSI(line)
			if strings.Contains(text, ellipsis) || lipgloss.Width(text) > tc.width {
				t.Errorf("width %d: a footnote row is cut or overflows: %q", tc.width, text)
			}
			foot = append(foot, text)
		}
		words := strings.Join(strings.Fields(strings.Join(foot, " ")), " ")
		if got := strings.Contains(header, "turns"); got != tc.turnsShown {
			t.Fatalf("width %d: the table draws its turns column = %v, want %v:\n%s", tc.width, got, tc.turnsShown, header)
		}
		if !strings.Contains(words, "as of each agent's last finished turn") {
			t.Errorf("width %d: the footnote does not say the figures are as of the last finished turn: %q", tc.width, words)
		}
		if got := strings.Contains(words, "turns: since Wake started"); got != tc.turnsShown {
			t.Errorf("width %d: the footnote names turns = %v, want %v (the column is drawn = %v): %q", tc.width, got, tc.turnsShown, tc.turnsShown, words)
		}
	}
}

// planRowOf is the plan block's row that starts with label, as drawn.
func planRowOf(t *testing.T, a App, label string) string {
	t.Helper()
	lines, _ := a.usageLines(100)
	for _, line := range lines {
		if text := stripANSI(line); strings.HasPrefix(text, label+" ") {
			return strings.TrimRight(text, " ")
		}
	}
	t.Fatalf("the view has no %q row", label)
	return ""
}

// Claude leaves a window out at times (core's plan_test.go, usage-week-only.jsonl),
// so a row claims only what the reading it holds listed: a finished reading with
// no session window says so, and every other way of having no figure stays a dash
// or "checking…".
func TestTheSessionRowSaysOnlyWhatTheReadingListed(t *testing.T) {
	session := &rpc.SessionUsage{Percent: 34, Resets: time.Date(2026, 12, 22, 14, 0, 0, 0, time.Local)}
	week := &rpc.SessionUsage{Percent: 70, Resets: time.Date(2026, 12, 23, 0, 0, 0, 0, time.Local)}
	read := time.Date(2026, 12, 22, 10, 29, 0, 0, time.Local)
	for _, tc := range []struct {
		name  string
		plan  rpc.PlanReport
		label string
		want  string
	}{
		{"a reading with no session", rpc.PlanReport{Week: week, ReadAt: read}, "Session", usageNoLimit},
		{"a run in flight", rpc.PlanReport{Week: week, ReadAt: read, Checking: true}, "Session", usageChecking},
		{"a reply that read nothing", rpc.PlanReport{Week: week}, "Session", usageNone},
		{"a run that failed", rpc.PlanReport{Week: week, ReadAt: read, Problem: "claude did not answer its /usage"}, "Session", usageNone},
		{"a reading with no week", rpc.PlanReport{Session: session, ReadAt: read}, "Week", usageNone},
	} {
		a, _ := usageDM(t, 140, 40)
		reply := usageReply()
		reply.Usage.Plan = tc.plan
		row := planRowOf(t, a.applyFrame(reply), tc.label)
		if !strings.HasSuffix(row, " "+tc.want) {
			t.Errorf("%s: the %s row is %q, want it to end in %q", tc.name, tc.label, row, tc.want)
		}
		if tc.want != usageNoLimit && strings.Contains(row, "five-hour") {
			t.Errorf("%s: the %s row claims a limit it was not told of: %q", tc.name, tc.label, row)
		}
	}
}

// Before the reply there is no reading to say anything about.
func TestTheSessionRowIsCheckingBeforeTheReply(t *testing.T) {
	a, _ := usageDM(t, 140, 40)
	if row := planRowOf(t, a, "Session"); !strings.HasSuffix(row, " "+usageChecking) {
		t.Errorf("before the reply the Session row is %q, want %q", row, usageChecking)
	}
}

// The total names the agents it leaves out, only when there are some.
func TestTheUsageTotalNamesWhoIsNotCounted(t *testing.T) {
	a, _ := usageDM(t, 140, 60)
	reply := usageReply()
	if out := shown(a.applyFrame(reply)); !strings.Contains(out, "fleet · 4 agents (1 not counted)") {
		t.Errorf("the total does not name the agent it leaves out:\n%s", out)
	}
	reply.Usage.Agents = append(reply.Usage.Agents, rpc.AgentUsage{SessionID: "s3", Turns: 1, Spend: []core.ModelSpend{{Model: "claude-haiku-5-5", Output: 5}}})
	out := shown(a.applyFrame(reply))
	if !strings.Contains(out, "fleet · 4 agents") || strings.Contains(out, "not counted") {
		t.Errorf("the total names an agent it leaves out when every agent has a figure:\n%s", out)
	}
}

// The total keeps its words whole at the widths a pane draws it: the merged name
// column is the pane less 18 cells under 60 and less 25 from 60, and a two-digit
// count is the widest it gets in practice.
func TestTheUsageTotalIsNotCutAtThePanesWidths(t *testing.T) {
	rows := make([]usageAgent, 25)
	for i := range rows {
		rows[i] = usageAgent{id: fmt.Sprint("s", i), name: fmt.Sprint("agent", i), reported: i < 12}
	}
	for _, width := range []int{52, 58, 60, 61, 100} {
		table, _ := agentTable(rows, width, sortByName, "")
		total := stripANSI(table[len(table)-1])
		if !strings.Contains(total, "fleet · 25 agents (13 not counted)") {
			t.Errorf("width %d: the total is cut: %q", width, total)
		}
	}
}

// roomUsage opens /usage from main chat with draft typed, the reply landed.
func roomUsage(t *testing.T, draft string) App {
	t.Helper()
	fresh(t)
	st := usageFleet()
	a := NewRoomApp(newRecorder(t), Stream{}, nil).withSize(140, 60).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	m, cmd := typeAndSubmit(a, draft)
	drainBatch(cmd)
	return m.(App).applyFrame(usageReply())
}

// detailOf is the listing under agent name's row: the indented rows that follow it.
func detailOf(t *testing.T, lines []string, name string) []string {
	t.Helper()
	for i, line := range lines {
		if !strings.HasPrefix(stripANSI(line), name+" ") {
			continue
		}
		var out []string
		for _, next := range lines[i+1:] {
			text := strings.TrimRight(stripANSI(next), " ")
			if !strings.HasPrefix(text, "  ") {
				break
			}
			out = append(out, text)
		}
		return out
	}
	t.Fatalf("the table has no %q row", name)
	return nil
}

// listings is every row of the view that lists a model's counts.
func listings(lines []string) []string {
	var out []string
	for _, line := range lines {
		if text := strings.TrimRight(stripANSI(line), " "); strings.HasPrefix(text, "  ") && strings.Contains(text, " input, ") {
			out = append(out, text)
		}
	}
	return out
}

// Claude Code lists a session's models in its own words, the four counts apart and
// no total (its /usage; /cost is the same). An aimed agent gets that listing under
// its row, one line per model however its id is spelled, and none carries a dollar
// figure Wake does not hold.
func TestAnAimedAgentListsItsModelsTheWayClaudeDoes(t *testing.T) {
	a := roomUsage(t, usageVerb+" @alex")
	reply := usageReply()
	reply.Usage.Agents[0].Spend = []core.ModelSpend{
		{Model: "claude-opus-5-5[1m]", Input: 180_135, Output: 12_938_336, CacheWrite: 123_848_032, CacheRead: 11_102_406_854},
		{Model: "claude-opus-5-5", Input: 5, Output: 4, CacheWrite: 3, CacheRead: 2},
		{Model: "claude-sonnet-5-5", Input: 2, Output: 4, CacheWrite: 99_200, CacheRead: 19_300},
	}
	lines, _ := a.applyFrame(reply).usageLines(100)
	want := []string{
		"  claude-opus-5-5: 180.1k input, 12.9m output, 11.1b cache read, 123.8m cache write",
		"  claude-sonnet-5-5: 2 input, 4 output, 19.3k cache read, 99.2k cache write",
	}
	if got := detailOf(t, lines, "alex"); !slices.Equal(got, want) {
		t.Errorf("alex's listing is %q, want %q", got, want)
	}
	if strings.Contains(strings.Join(lines, "\n"), "$") {
		t.Errorf("the view draws a dollar figure Wake does not hold")
	}
}

// Only an aimed agent has one: a bare /usage in main chat aims at no one, and a
// conversation's aims at its own agent, as its row is highlighted.
func TestOnlyAnAimedAgentHasAModelListing(t *testing.T) {
	bare, _ := roomUsage(t, usageVerb).usageLines(100)
	if got := listings(bare); len(got) != 0 {
		t.Errorf("a bare /usage in main chat lists %q", got)
	}
	named, _ := roomUsage(t, usageVerb+" @bea").usageLines(100)
	if got, want := listings(named), []string{"  claude-sonnet-5-5: 10 input, 2.0m output, 30 cache read, 20 cache write"}; !slices.Equal(got, want) {
		t.Errorf("/usage @bea lists %q, want %q", got, want)
	}
	a, _ := usageDM(t, 140, 60)
	own, _ := a.applyFrame(usageReply()).usageLines(100)
	if got, want := listings(own), []string{"  claude-opus-5-5: 10 input, 12.4m output, 30 cache read, 20 cache write"}; !slices.Equal(got, want) {
		t.Errorf("a conversation's /usage lists %q, want its own agent's %q", got, want)
	}
}

// An agent with no figure has a row that says so with its dash and nothing under
// it to read as a count.
func TestAnAimedAgentWithNoFigureHasNoListing(t *testing.T) {
	lines, _ := roomUsage(t, usageVerb+" @cy").usageLines(100)
	if got := detailOf(t, lines, "cy"); len(got) != 0 {
		t.Errorf("cy has no figure yet but lists %q", got)
	}
}

// A parked agent is not in the table, so the menu says why nothing is highlighted;
// a running one, named or not, is told nothing.
func TestUsageOfAParkedAgentSaysItIsNotListed(t *testing.T) {
	roomUsage(t, usageVerb+" @dee")
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "dee is not running") {
		t.Errorf("no notice names the parked agent: %v %v", n, ok)
	}
	for _, draft := range []string{usageVerb, usageVerb + " @bea", "@bea " + usageVerb} {
		notice.Reset()
		roomUsage(t, draft)
		if n, ok := notice.Latest(); ok && strings.Contains(n.Text, "not running") {
			t.Errorf("%q says an agent is not running: %q", draft, n.Text)
		}
	}
	notice.Reset()
	usageDM(t, 140, 40)
	if n, ok := notice.Latest(); ok && strings.Contains(n.Text, "not running") {
		t.Errorf("a conversation's /usage says an agent is not running: %q", n.Text)
	}
}

// A line wider than the pane wraps under itself, the continuation hung two cells
// further in: the four counts all stay, nothing is cut, and no row outgrows the
// pane - the break after a hyphen of a long id included.
func TestAModelLineWrapsRatherThanBeingCut(t *testing.T) {
	a := roomUsage(t, usageVerb+" @alex")
	reply := usageReply()
	reply.Usage.Agents[0].Spend = []core.ModelSpend{
		{Model: "claude-opus-5-5", Input: 180_135, Output: 12_938_336, CacheWrite: 123_848_032, CacheRead: 11_102_406_854},
		{Model: "anthropic.claude-3-5-sonnet-20241022-v2:0", Input: 7, Output: 7, CacheWrite: 7, CacheRead: 7},
	}
	a = a.applyFrame(reply)
	hyphens := reply
	hyphens.Usage = &rpc.UsageReport{Agents: slices.Clone(reply.Usage.Agents)}
	hyphens.Usage.Agents[0].Spend = nil
	for seg := 1; seg <= 7; seg++ { // ids of every hyphen spacing, so some break lands exactly on the wrap limit
		id := strings.Repeat(strings.Repeat("a", seg)+"-", 9) + "z"
		hyphens.Usage.Agents[0].Spend = append(hyphens.Usage.Agents[0].Spend, core.ModelSpend{Model: id, Input: 1})
	}
	swept := roomUsage(t, usageVerb+" @alex").applyFrame(hyphens)
	for width := 24; width <= 80; width++ {
		lines, _ := swept.usageLines(width)
		for _, row := range detailOf(t, lines, "alex") {
			if strings.Contains(row, ellipsis) || lipgloss.Width(row) > width {
				t.Errorf("width %d: a row is cut or overflows: %q", width, row)
			}
		}
	}
	for _, width := range []int{58, 40, 30} {
		lines, _ := a.usageLines(width)
		got := detailOf(t, lines, "alex")
		if len(got) < 4 {
			t.Fatalf("width %d: the lines did not wrap: %q", width, got)
		}
		if !strings.HasPrefix(got[0], "  claude-opus") || !strings.HasPrefix(got[1], "    ") || strings.HasPrefix(got[1], "     ") {
			t.Errorf("width %d: the continuation is not hung two cells in: %q", width, got[:2])
		}
		for _, row := range got {
			if strings.Contains(row, ellipsis) || lipgloss.Width(row) > width {
				t.Errorf("width %d: a row is cut or overflows: %q", width, row)
			}
		}
		joined := strings.Join(strings.Fields(strings.Join(got, " ")), " ")
		for _, want := range []string{"180.1k input", "12.9m output", "11.1b cache read", "123.8m cache write", "7 input", "7 cache write"} {
			if !strings.Contains(joined, want) {
				t.Errorf("width %d: the listing lost %q: %q", width, want, joined)
			}
		}
	}
}

// On a fleet longer than the pane, the aimed row is in view and so is its listing,
// which sits under it.
func TestAnAimedAgentsListingIsInViewOnALongFleet(t *testing.T) {
	fresh(t)
	var sessions []rpc.SessionStatus
	var agents []rpc.AgentUsage
	for i := range 25 {
		id := fmt.Sprintf("s%02d", i)
		sessions = append(sessions, rpc.SessionStatus{ID: id, Name: fmt.Sprintf("agent%02d", i), State: rpc.StateIdle})
		out := 1_000_000 * (i + 1)
		if i == 19 {
			out = 7_770_000
		}
		agents = append(agents, rpc.AgentUsage{SessionID: id, Turns: 1, Spend: []core.ModelSpend{{Model: "claude-opus-5-5", Output: out}}})
	}
	st := rpc.Status{Running: true, Sessions: sessions}
	a := NewRoomApp(newRecorder(t), Stream{}, nil).withSize(140, 24).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	m, cmd := typeAndSubmit(a, usageVerb+" @agent19")
	drainBatch(cmd)
	reply := rpc.Frame{Kind: rpc.FrameUsageReply, Usage: &rpc.UsageReport{Agents: agents}}
	out := shown(m.(App).applyFrame(reply))
	if !strings.Contains(out, "agent19 ") || !strings.Contains(out, "7.8m output") {
		t.Errorf("the aimed row or its listing is out of view:\n%s", out)
	}
}
