package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// scrolledRoom is a room of n one-line messages from maya (and quinn on every
// third), 70 by 20, with the reader scrolled back by back rows.
func scrolledRoom(t *testing.T, n, back int) Room {
	t.Helper()
	r := ruleRoom(t)
	for i := range n {
		by := ruleMaya
		if i%3 == 2 {
			by = ruleQuin
		}
		r = r.Append(ruleSaid(fmt.Sprintf("message %02d", i), by.ID), by)
	}
	return r.SetSize(70, 20).ScrollUp(back)
}

func catchupRows(r Room) []string {
	rows := strings.Split(ansi.Strip(r.View(r.width, r.height)), "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return rows
}

// The conversation pane's banner, with a count: how much is below, from how many
// agents, and how to get there.
func TestAScrolledBackChatSaysHowMuchIsBelowAndFromHowManyAgents(t *testing.T) {
	r := scrolledRoom(t, 30, 12)
	rows := catchupRows(r)
	last := rows[len(rows)-1-r.chrome]
	if !strings.HasPrefix(last, "↓ ") || !strings.HasSuffix(last, " agents · scroll down, End or click here") || !strings.Contains(last, " new below · 2 ") {
		t.Fatalf("the transcript's last row = %q", last)
	}
}

func TestTheBannerCountsTheMessagesThatReachBelowTheViewAndNothingAbove(t *testing.T) {
	r := scrolledRoom(t, 30, 8)
	// A message reaches below the view when any of its rows is on or past the row the
	// banner covers; read here off the rows, the long way.
	covered := r.tr.scroll + r.tr.height - 1
	want := 0
	for _, s := range r.drawnSpans() {
		if s.first+s.rows > covered {
			want++
		}
	}
	if got := r.marks().below; got != want || want == 0 {
		t.Fatalf("below = %d, want %d", got, want)
	}
}

// A reader scrolled back by a few rows inside a tall last message has something below
// them; the banner must not say there is nothing.
func TestTheBannerNeverSaysNothingIsBelowWhileTheReaderIsOffTheBottom(t *testing.T) {
	r := ruleRoom(t).SetSize(70, 12)
	r = r.Append(ruleSaid(strings.Repeat("a long paragraph of words ", 40), "maya-id"), ruleMaya)
	r = r.ScrollUp(1)
	if r.tr.atBottom() {
		t.Skip("setup: one row back is still the bottom")
	}
	if got := r.marks().below; got < 1 {
		t.Fatalf("below = %d with the reader off the bottom", got)
	}
}

func TestAChatAtItsNewestLineDrawsNoBanner(t *testing.T) {
	r := scrolledRoom(t, 30, 0)
	for _, row := range catchupRows(r) {
		if strings.Contains(row, "new below") {
			t.Fatalf("a banner at the bottom: %q", row)
		}
	}
}

func TestTheBannerSaysOneAgentAndOneMessageInTheSingular(t *testing.T) {
	r := ruleRoom(t)
	for i := range 12 {
		r = r.Append(ruleSaid(fmt.Sprintf("m%d", i), "maya-id"), ruleMaya)
	}
	r = r.SetSize(70, 12).ScrollUp(3)
	if got := r.marks(); got.below != 1 || got.belowAgents != 1 {
		t.Skipf("setup gave %d below, %d agents", got.below, got.belowAgents)
	}
	rows := catchupRows(r)
	if row := rows[len(rows)-1-r.chrome]; !strings.Contains(row, "1 new below · 1 agent · ") {
		t.Fatalf("row = %q", row)
	}
}

func TestANarrowPaneGetsAShorterBannerThatStillSaysWhatToDo(t *testing.T) {
	r := scrolledRoom(t, 30, 0).SetSize(40, 20).ScrollUp(12)
	rows := catchupRows(r)
	row := rows[len(rows)-1-r.chrome]
	if !strings.HasPrefix(row, "↓ ") || !strings.Contains(row, "click here") || ansi.StringWidth(row) > 40 {
		t.Fatalf("banner at 40 columns = %q", row)
	}
}

// A team chat is a Room with a team on it, and draws the same banner.
func TestATeamChatDrawsTheBannerToo(t *testing.T) {
	r := scrolledRoom(t, 30, 12)
	r.chat = "api"
	if rows := catchupRows(r); !strings.Contains(strings.Join(rows, "\n"), "new below") {
		t.Fatal("a team chat drew no banner")
	}
}

// The count follows the room: a line landing while the reader is scrolled back
// grows it, though nothing about the viewport changed.
func TestTheCountGrowsWhenALineLandsUnderAReaderWhoScrolledBack(t *testing.T) {
	r := scrolledRoom(t, 30, 12)
	before := r.marks().below
	r = r.Append(ruleSaid("one more", "maya-id"), ruleMaya)
	if got := r.marks().below; got != before+1 {
		t.Fatalf("below = %d after a line landed, want %d", got, before+1)
	}
}

func TestThePointerRowSaysHowManyAreNewSinceTheReaderLeft(t *testing.T) {
	r := ruleRoom(t).Append(ruleSaid("before", "maya-id"), ruleMaya)
	r = later(t, r, ruleNoon.Add(awayAfter), presence{}.typed(ruleNoon))
	for i := range 14 {
		r = r.Append(ruleSaid(fmt.Sprintf("after %02d", i), "maya-id"), ruleMaya)
	}
	r = r.SetSize(70, 20)
	rows := catchupRows(r)
	if want := "↑ 14 new since 12:00pm · /since jumps there"; rows[0] != want {
		t.Fatalf("first row = %q, want %q", rows[0], want)
	}
}

// A key or a click after the rule was drawn is the reader having seen it.
func TestThePointerRowGoesWhenTheReaderTypes(t *testing.T) {
	r := ruleRoom(t).Append(ruleSaid("before", "maya-id"), ruleMaya)
	r = later(t, r, ruleNoon.Add(awayAfter), presence{}.typed(ruleNoon))
	for i := range 14 {
		r = r.Append(ruleSaid(fmt.Sprintf("after %02d", i), "maya-id"), ruleMaya)
	}
	r = r.SetSize(70, 20)
	r = r.withPresence(presence{}.typed(ruleNoon.Add(awayAfter+time.Second)), 0)
	if row := catchupRows(r)[0]; strings.HasPrefix(row, "↑") {
		t.Fatalf("the pointer outlived a key: %q", row)
	}
}

func TestThePointerRowIsNotDrawnWhileTheRuleIsOnScreen(t *testing.T) {
	r := ruleRoom(t).Append(ruleSaid("before", "maya-id"), ruleMaya)
	r = later(t, r, ruleNoon.Add(awayAfter), presence{}.typed(ruleNoon)).Append(ruleSaid("after", "maya-id"), ruleMaya).SetSize(70, 20)
	if row := catchupRows(r)[0]; strings.HasPrefix(row, "↑") {
		t.Fatalf("a pointer to a rule that is in view: %q", row)
	}
}

func TestSinceJumpsToTheRuleAndAgainBackToTheNewest(t *testing.T) {
	r := ruleRoom(t)
	for i := range 6 {
		r = r.Append(ruleSaid(fmt.Sprintf("old %d", i), "maya-id"), ruleMaya)
	}
	r = later(t, r, ruleNoon.Add(awayAfter), presence{}.typed(ruleNoon))
	for i := range 20 {
		r = r.Append(ruleSaid(fmt.Sprintf("new %02d", i), "maya-id"), ruleMaya)
	}
	r = r.SetSize(70, 20)
	r, ok := r.sinceRule()
	if !ok || r.tr.atBottom() {
		t.Fatalf("after /since ok=%v atBottom=%v", ok, r.tr.atBottom())
	}
	rows := catchupRows(r)
	if i := rowIndex(t, rows, lastReadLabel); i > 4 {
		t.Fatalf("the rule is on row %d, not near the top:\n%s", i, strings.Join(rows, "\n"))
	}
	if last := rows[len(rows)-1-r.chrome]; !strings.Contains(last, "/since returns to the newest") {
		t.Fatalf("the banner does not say how to come back: %q", last)
	}
	r, _ = r.sinceRule()
	if !r.tr.atBottom() {
		t.Fatal("a second /since did not return to the newest line")
	}
}

func TestSinceWithNoRuleSaysSoAndMovesNothing(t *testing.T) {
	r := scrolledRoom(t, 30, 12)
	scroll := r.tr.scroll
	if next, ok := r.sinceRule(); ok || next.tr.scroll != scroll {
		t.Fatalf("a chat with no rule moved on /since: ok=%v scroll %d -> %d", ok, scroll, next.tr.scroll)
	}
}

func TestTheNewestLineIsOneCallAway(t *testing.T) {
	r := scrolledRoom(t, 30, 12)
	if !r.JumpToLatest().tr.atBottom() {
		t.Fatal("JumpToLatest left the reader scrolled back")
	}
}

// drawnSpan is where a drawn line sits: the absolute row it starts on and its rows.
type drawnSpan struct{ first, rows int }

// drawnSpans is every drawn line's span, read the long way so the tests do not lean on
// what they check.
func (r Room) drawnSpans() (spans []drawnSpan) {
	at := r.tr.lines.first() + r.bannerRows()
	for _, l := range r.said.slice(r.said.first(), r.said.len()) {
		if l.rows > 0 {
			spans = append(spans, drawnSpan{at, l.rows})
		}
		at += l.rows
	}
	return spans
}

// A click on the count banner is a click on the DM's banner: the reader is returned
// to the newest line, and it is found on the pane as drawn so the click and the
// banner cannot agree on the same wrong row.
func TestClickingMainChatsBannerReturnsToTheNewestLine(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	a = a.refocus("") // isolates the banner click from the "first click only focuses" rule
	r := a.room
	for i := range 40 {
		r = r.Append(ruleSaid(fmt.Sprintf("message-%02d", i), "s1"), Agent{ID: "s1", Name: "alex"})
	}
	r = r.ScrollUp(9)
	a = a.withRoomIn("", r)

	w, h := a.regions().Cols[0], a.paneHeight()
	rows := strings.Split(a.roomPane("", w, h), "\n")
	bannerRow := -1
	for i, row := range rows {
		if strings.Contains(ansi.Strip(row), " new below") {
			bannerRow = i
		}
	}
	if bannerRow < 0 {
		t.Fatalf("no banner is drawn, so this proves nothing about clicking it:\n%s", ansi.Strip(strings.Join(rows, "\n")))
	}
	x := midOf(a.regions(), 0)
	a, _ = a.mouse(pressAt(x, bannerRow))
	a, _ = a.mouse(tea.MouseMsg{Action: tea.MouseActionRelease, X: x, Y: bannerRow})
	if !a.room.tr.atBottom() {
		t.Errorf("clicking the banner at its drawn row %d left main chat scrolled back", bannerRow)
	}
}

// The count is measured once per change; it must still follow every input it depends on.
func TestTheCachedCountFollowsTheScrollAndTheSize(t *testing.T) {
	r := scrolledRoom(t, 40, 6)
	for _, step := range []struct {
		name string
		to   func(Room) Room
	}{
		{"scroll further back", func(r Room) Room { return r.ScrollUp(9) }},
		{"scroll forward", func(r Room) Room { return r.ScrollUp(-4) }},
		{"a taller pane", func(r Room) Room { return r.SetSize(70, 30).ScrollUp(5) }},
		{"a narrower pane", func(r Room) Room { return r.SetSize(33, 30).ScrollUp(5) }},
	} {
		r = step.to(r)
		top := r.tr.viewTop()
		if got, want := r.marks(), r.measure(top); got != want {
			t.Fatalf("after %q the cached marks are %+v, a fresh measure says %+v", step.name, got, want)
		}
	}
}

// Two chats never share one measurement: a team chat seeded from main chat has its own.
func TestATeamChatIsSeededWithItsOwnMeasureNotMainChats(t *testing.T) {
	a := newRoomApp(t).withAgents("alex")
	chat := a.seededChat("backend", "k")
	if chat.catchup.cache == nil || chat.catchup.cache == a.room.catchup.cache {
		t.Fatal("the team chat shares main chat's marks cache: each frame of the pair would measure twice")
	}
}

// At the newest line, with a rule held, there is no banner to draw and no row is touched.
func TestAChatAtItsNewestLineDrawsNoBannerEvenWithARule(t *testing.T) {
	r := ruleRoom(t).Append(ruleSaid("before", "maya-id"), ruleMaya)
	r = later(t, r, ruleNoon.Add(awayAfter), presence{}.typed(ruleNoon))
	for i := range 20 {
		r = r.Append(ruleSaid(fmt.Sprintf("after %02d", i), "maya-id"), ruleMaya)
	}
	r = r.SetSize(70, 20)
	for _, row := range catchupRows(r) {
		if strings.Contains(row, "below") {
			t.Fatalf("a banner at the newest line: %q", row)
		}
	}
}

// From the newest line with the rule in view, /since goes to the rule; it does not
// "return" to where the reader already is.
func TestSinceFromTheNewestLineWithTheRuleInViewGoesToTheRule(t *testing.T) {
	r := ruleRoom(t)
	for i := range 30 {
		r = r.Append(ruleSaid(fmt.Sprintf("before %02d", i), "maya-id"), ruleMaya)
	}
	r = later(t, r, ruleNoon.Add(awayAfter), presence{}.typed(ruleNoon))
	for i := range 5 {
		r = r.Append(ruleSaid(fmt.Sprintf("after %02d", i), "maya-id"), ruleMaya)
	}
	r = r.SetSize(70, 20)
	m := r.marks()
	if !r.tr.atBottom() || m.ruleRow < r.tr.viewTop() || m.ruleRow-ruleContextRows >= r.tr.bottom() {
		t.Fatalf("setup: the rule must be on screen at the newest line, in the view's top rows (marks %+v, top %d, bottom %d)", m, r.tr.viewTop(), r.tr.bottom())
	}
	moved, ok := r.sinceRule()
	if !ok || moved.tr.atBottom() || moved.tr.scroll >= r.tr.scroll {
		t.Fatalf("/since did not go to the rule (ok=%v, scroll %d -> %d)", ok, r.tr.scroll, moved.tr.scroll)
	}
}

// The count is for the height the pane has now: a taller pane draws more and has less below.
func TestTheCachedCountFollowsAPaneThatChangesHeightAloneAtTheTop(t *testing.T) {
	r := scrolledRoom(t, 40, 0).ScrollUp(1 << 20) // the very top
	short := r.SetSize(70, 12)
	before := short.marks().below
	tall := short.SetSize(70, 30)
	if got, want := tall.marks(), tall.measure(tall.tr.viewTop()); got != want || got.below >= before {
		t.Fatalf("after a taller pane the cached marks are %+v (a fresh measure: %+v), were %d below", got, want, before)
	}
}
