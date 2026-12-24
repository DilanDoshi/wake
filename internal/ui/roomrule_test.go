package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

var (
	ruleNoon = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	ruleMaya = Agent{ID: "maya-id", Name: "maya", Label: "api"}
	ruleQuin = Agent{ID: "quinn-id", Name: "quinn", Label: "auth"}
)

func ruleSaid(text, id string) core.Event {
	return core.Event{Kind: core.KindAssistantText, Text: text, SessionID: id}
}

// ruleRoom is a room whose reader last touched the window at noon, in UTC.
func ruleRoom(t *testing.T) Room {
	t.Helper()
	stampClock(t, ruleNoon)
	r := NewRoom().SetSize(70, 40).withStamps(stampUTC)
	return r.withPresence(presence{}.typed(ruleNoon), 0)
}

// later moves the window's clock and its reader's presence together.
func later(t *testing.T, r Room, now time.Time, p presence) Room {
	t.Helper()
	holdClock(t, now)
	return r.withPresence(p, 0)
}

func ruleLines(r Room) []string {
	rows := strings.Split(ansi.Strip(r.View(70, 40)), "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return rows
}

func ruleRows(r Room) (rows []string) {
	for _, row := range ruleLines(r) {
		if strings.Contains(row, lastReadLabel) {
			rows = append(rows, row)
		}
	}
	return rows
}

func rowIndex(t *testing.T, rows []string, word string) int {
	t.Helper()
	for i, row := range rows {
		if strings.Contains(row, word) {
			return i
		}
	}
	t.Fatalf("no row has %q in:\n%s", word, strings.Join(rows, "\n"))
	return -1
}

// A line that lands after the reader was away is drawn under one rule that says when
// they left, in the window's zone - the conversation pane's rule, with a time.
func TestTheFirstLineAfterAnAbsenceIsDrawnUnderARuleWithTheTimeTheReaderLeft(t *testing.T) {
	r := ruleRoom(t).Append(ruleSaid("seen before", "maya-id"), ruleMaya)
	r = later(t, r, ruleNoon.Add(awayAfter), presence{}.typed(ruleNoon)).Append(ruleSaid("while you were out", "maya-id"), ruleMaya)
	rows := ruleLines(r)
	rules := ruleRows(r)
	if len(rules) != 1 || !strings.HasPrefix(rules[0], "── "+lastReadLabel+" · 12:00pm ") {
		t.Fatalf("rules = %q, want one reading %q", rules, lastReadLabel+" · 12:00pm")
	}
	if rule, body := rowIndex(t, rows, lastReadLabel), rowIndex(t, rows, "while you were out"); !(rule < body) || strings.TrimSpace(rows[rule+1]) == "" {
		t.Fatalf("the rule is not directly above the head of the line it stands over:\n%s", strings.Join(rows, "\n"))
	}
	if !(rowIndex(t, rows, "seen before") < rowIndex(t, rows, lastReadLabel)) {
		t.Fatalf("what was read is under the rule:\n%s", strings.Join(rows, "\n"))
	}
}

func TestNoRuleWhileTheReaderIsAtTheKeys(t *testing.T) {
	r := ruleRoom(t).Append(ruleSaid("one", "maya-id"), ruleMaya)
	r = later(t, r, ruleNoon.Add(awayAfter-time.Second), presence{}.typed(ruleNoon)).Append(ruleSaid("two", "maya-id"), ruleMaya)
	if got := ruleRows(r); len(got) != 0 {
		t.Fatalf("a rule drew for a reader who was here: %q", got)
	}
}

func TestABlurredWindowEarnsTheRuleAtTheFirstLineAndNoMore(t *testing.T) {
	blur := ruleNoon.Add(time.Minute)
	r := ruleRoom(t)
	r = later(t, r, blur.Add(time.Second), presence{}.typed(ruleNoon).blurred(blur)).Append(ruleSaid("one", "maya-id"), ruleMaya)
	r = later(t, r, blur.Add(2*time.Second), presence{}.typed(ruleNoon).blurred(blur)).Append(ruleSaid("two", "quinn-id"), ruleQuin)
	rules := ruleRows(r)
	if len(rules) != 1 || !strings.Contains(rules[0], "12:01pm") {
		t.Fatalf("rules = %q, want one, stamped at the blur", rules)
	}
}

// What you type is you being here, and what you typed is not what arrived.
func TestYourOwnLineEarnsNoRule(t *testing.T) {
	r := ruleRoom(t)
	r = later(t, r, ruleNoon.Add(time.Hour), presence{}.typed(ruleNoon)).Append(core.Event{Kind: core.KindUserText, Text: "hello"}, Agent{})
	if got := ruleRows(r); len(got) != 0 {
		t.Fatalf("a line you typed earned a rule: %q", got)
	}
}

func TestEachAbsenceEarnsItsOwnRuleAndTheNewestThreeAreKept(t *testing.T) {
	r := ruleRoom(t)
	for i := range 4 {
		left := ruleNoon.Add(time.Duration(i) * time.Hour)
		r = later(t, r, left.Add(awayAfter), presence{}.typed(left)).Append(ruleSaid(fmt.Sprintf("line %d", i), "maya-id"), ruleMaya)
	}
	if got := len(ruleRows(r)); got != 4 {
		t.Fatalf("%d rules drawn before any re-wrap, want the four earned", got)
	}
	r = r.SetSize(60, 40) // a re-wrap regenerates what the anchors hold: the newest three
	rules := ruleRows(r)
	if len(rules) != maxLastReadRules || strings.Contains(strings.Join(rules, "\n"), "12:00pm") {
		t.Fatalf("after a re-wrap rules = %q, want the newest %d and not the first absence's", rules, maxLastReadRules)
	}
}

func TestARuleSurvivesAReWrapBetweenTheSameTwoLines(t *testing.T) {
	r := ruleRoom(t).Append(ruleSaid("before", "maya-id"), ruleMaya)
	r = later(t, r, ruleNoon.Add(time.Hour), presence{}.typed(ruleNoon)).Append(ruleSaid("after the gap, long enough to wrap in a narrow pane of text", "maya-id"), ruleMaya)
	for _, w := range []int{70, 40, 90, 31} {
		rows := ruleLines(r.SetSize(w, 40))
		rule, before, after := rowIndex(t, rows, lastReadLabel), rowIndex(t, rows, "before"), rowIndex(t, rows, "after the gap")
		if !(before < rule && rule < after) {
			t.Fatalf("at %d columns the rule is not between the two lines:\n%s", w, strings.Join(rows, "\n"))
		}
	}
}

// A narrowed chat draws the rule above the first line it does draw after the
// reader left: a hidden line earns nothing, and the rule is never left over a line
// the chat is not showing.
func TestANarrowedChatDrawsTheRuleAboveTheFirstLineItShows(t *testing.T) {
	r := ruleRoom(t).WithFocus(ruleMaya.ID, "maya")
	r = later(t, r, ruleNoon.Add(time.Hour), presence{}.typed(ruleNoon)).Append(ruleSaid("quinn, hidden", "quinn-id"), ruleQuin)
	if got := ruleRows(r); len(got) != 0 {
		t.Fatalf("a line this chat does not draw earned a rule: %q", got)
	}
	r = r.Append(ruleSaid("maya, shown", "maya-id"), ruleMaya)
	rows := ruleLines(r)
	if len(ruleRows(r)) != 1 || rowIndex(t, rows, lastReadLabel) > rowIndex(t, rows, "maya, shown") {
		t.Fatalf("the rule is not above maya's line:\n%s", strings.Join(rows, "\n"))
	}
}

// The anchor is a line, not a place: narrowing the chat moves the rule to the
// first line still drawn after it, and widening again puts it back.
func TestFocusMovesARuleToTheFirstLineStillDrawnAfterIt(t *testing.T) {
	r := ruleRoom(t)
	r = later(t, r, ruleNoon.Add(time.Hour), presence{}.typed(ruleNoon)).Append(ruleSaid("quinn first", "quinn-id"), ruleQuin)
	r = r.Append(ruleSaid("maya next", "maya-id"), ruleMaya)
	narrowed := r.WithFocus(ruleMaya.ID, "maya")
	rows := ruleLines(narrowed)
	if len(ruleRows(narrowed)) != 1 || rowIndex(t, rows, lastReadLabel) > rowIndex(t, rows, "maya next") || strings.Contains(strings.Join(rows, "\n"), "quinn first") {
		t.Fatalf("narrowed:\n%s", strings.Join(rows, "\n"))
	}
	wide := narrowed.WithFocus("", "")
	rows = ruleLines(wide)
	if rowIndex(t, rows, lastReadLabel) > rowIndex(t, rows, "quinn first") {
		t.Fatalf("widened, the rule is not back above quinn's line:\n%s", strings.Join(rows, "\n"))
	}
}

func TestClearingTheChatForgetsItsRules(t *testing.T) {
	r := ruleRoom(t)
	r = later(t, r, ruleNoon.Add(time.Hour), presence{}.typed(ruleNoon)).Append(ruleSaid("one", "maya-id"), ruleMaya)
	r = r.cleared(clock()).Append(ruleSaid("two", "maya-id"), ruleMaya)
	if got := ruleRows(r.SetSize(60, 40)); len(got) != 0 {
		t.Fatalf("a cleared chat still draws a rule: %q", got)
	}
}

// A rule goes with the line it stood over when a trim drops that line.
func TestATrimTakesTheRuleWithItsLine(t *testing.T) {
	r := ruleRoom(t)
	r = later(t, r, ruleNoon.Add(time.Hour), presence{}.typed(ruleNoon)).Append(ruleSaid("the first line", "maya-id"), ruleMaya)
	for i := range roomRetentionEvents {
		r = r.Append(ruleSaid(fmt.Sprintf("filler %d", i), "maya-id"), ruleMaya)
	}
	if got := len(r.catchup.rules); got != 0 {
		t.Fatalf("%d rules held after the trim dropped the line they stood over", got)
	}
}

// Rows are the room's own bookkeeping: the lines' rows must add up to what is drawn.
func TestARuleIsCountedInTheRowsOfTheLineItStandsOver(t *testing.T) {
	r := ruleRoom(t).Append(ruleSaid("one", "maya-id"), ruleMaya)
	r = later(t, r, ruleNoon.Add(time.Hour), presence{}.typed(ruleNoon)).Append(ruleSaid("two", "maya-id"), ruleMaya)
	lines := r.said.slice(r.said.first(), r.said.len())
	want := r.tr.lines.len() - r.bannerRows()
	if got := roomRenderedLines(lines); got != want {
		t.Fatalf("lines claim %d rows, the transcript holds %d (banner aside)", got, want)
	}
	rendered := append([]roomLine(nil), lines...)
	_ = renderRoom(r, rendered)
	if got := roomRenderedLines(rendered); got != want {
		t.Fatalf("a full render claims %d rows, the incremental path %d", got, want)
	}
}
