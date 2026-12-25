package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

var (
	stampUTC   = stampStyle{on: true, zone: zoneChoice{label: "UTC", loc: time.UTC}}
	stampMaya  = Agent{ID: "maya-id", Name: "maya", Label: "api"}
	stampAt    = time.Date(2026, 12, 23, 14, 14, 0, 0, time.UTC)
	stampSaid  = core.Event{Kind: core.KindAssistantText, Text: "Noted — folding that into the middleware work.", SessionID: "maya-id"}
	stampAsked = core.Event{Kind: core.KindPermissionRequest, RequestID: "r1", Ask: core.AskPermission, Tool: &core.ToolCall{Name: "Write"}}
)

func stampRows(r Room) []string {
	return strings.Split(ansi.Strip(r.View(r.width, 40)), "\n")
}

func stampRow(t *testing.T, rows []string, word string) string {
	t.Helper()
	for _, row := range rows {
		if strings.Contains(row, word) {
			return strings.TrimRight(row, " ")
		}
	}
	t.Fatalf("no row has %q in:\n%s", word, strings.Join(rows, "\n"))
	return ""
}

// A live line is stamped with the moment the window appended it, on its head
// only, and the body is the words it was.
func TestAnAgentHeadInTheRoomCarriesTheTimeItArrived(t *testing.T) {
	stampClock(t, stampAt)
	r := NewRoom().SetSize(60, 30).withStamps(stampUTC).Append(stampSaid, stampMaya)
	rows := stampRows(r)
	if got := stampRow(t, rows, "maya <> api"); got != "maya <> api · 2:14pm" {
		t.Fatalf("head = %q, want it stamped", got)
	}
	if strings.Contains(stampRow(t, rows, "Noted"), "·") {
		t.Fatalf("the body carries a stamp: %q", stampRow(t, rows, "Noted"))
	}
}

// What the window stamped stays the time it arrived: a re-wrap draws the line
// again, and must not read the clock again.
func TestALineKeepsItsArrivalTimeThroughARewrap(t *testing.T) {
	stampClock(t, stampAt)
	r := NewRoom().SetSize(60, 30).withStamps(stampUTC).Append(stampSaid, stampMaya)
	clock = func() time.Time { return stampAt.Add(90 * time.Minute) }
	r = r.SetSize(50, 30)
	if got := stampRow(t, stampRows(r), "maya <> api"); got != "maya <> api · 2:14pm" {
		t.Fatalf("after a re-wrap the head = %q", got)
	}
}

// A restored line carries the time Claude wrote it, and a day that is not today
// says which. Drawn through the room's own block, as a re-wrap draws every line.
func TestARestoredLineCarriesTheTimeClaudeWroteIt(t *testing.T) {
	stampClock(t, stampAt)
	r := NewRoom().SetSize(60, 30).withStamps(stampUTC)
	for at, want := range map[time.Time]string{
		time.Date(2026, 12, 22, 21, 2, 0, 0, time.UTC): "maya <> api · Tue 9:02pm",
		time.Date(2026, 12, 23, 9, 5, 0, 0, time.UTC):  "maya <> api · 9:05am",
	} {
		ev := stampSaid
		ev.At = at
		got := ansi.Strip(r.drawn(roomLine{ev: ev, by: stampMaya}, false).text)
		if head, _, _ := strings.Cut(got, "\n"); head != want {
			t.Errorf("head = %q, want %q (written at %v)", head, want, at)
		}
	}
}

// The ruling: heads only. Your own lines, the turn-ended marker and the ask's
// notices carry no time, and an ask's own line does.
func TestOnlyAgentHeadsAndAsksCarryATime(t *testing.T) {
	stampClock(t, stampAt)
	r := NewRoom().SetSize(70, 30).withStamps(stampUTC).
		Append(core.Event{Kind: core.KindUserText, Text: "@api add rate limiting to the gateway"}, stampMaya).
		Append(core.Event{Kind: core.KindTurnEnd}, stampMaya).
		Append(core.Event{Kind: core.KindAssistantText, Notice: core.NoticeAutoResumed, SessionID: "maya-id"}, stampMaya).
		Append(stampAsked, stampMaya)
	rows := stampRows(r)
	for _, word := range []string{"add rate limiting", "turn ended", "resumed after"} {
		if row := stampRow(t, rows, word); strings.Contains(row, "2:14pm") {
			t.Errorf("a row that is not a head carries a time: %q", row)
		}
	}
	if got := stampRow(t, rows, "wants Write"); !strings.HasSuffix(got, "wants Write · 2:14pm") {
		t.Errorf("the ask line = %q, want it stamped", got)
	}
}

// Nothing turns them on but the window: a bare room draws none.
func TestARoomDrawsNoTimeUntilItIsGivenTheSetting(t *testing.T) {
	stampClock(t, stampAt)
	r := NewRoom().SetSize(60, 30).Append(stampSaid, stampMaya)
	if got := stampRow(t, stampRows(r), "maya <> api"); got != "maya <> api" {
		t.Fatalf("head = %q, want it bare", got)
	}
}

// A head that fills its row is not cut for the stamp.
func TestAHeadIsNeverCutForItsStamp(t *testing.T) {
	stampClock(t, stampAt)
	long := Agent{ID: "m", Name: "manager-s1", Label: "api"} // 17 cells
	r := NewRoom().SetSize(24, 30).withStamps(stampUTC).Append(stampSaid, long)
	if got := stampRow(t, stampRows(r), "manager-s1"); got != "manager-s1 <> api" {
		t.Fatalf("head = %q, want it whole and unstamped at 24 columns", got)
	}
}

// Flipping the setting rewrites the rows in place: the same number of rows, and a
// reader who scrolled back is still reading the same place - which a re-wrap, and
// a filter change, do not promise.
func TestFlippingTheTimeKeepsTheReadersPlace(t *testing.T) {
	stampClock(t, stampAt)
	r := NewRoom().SetSize(60, 12)
	for range 30 {
		r = r.Append(stampSaid, stampMaya)
	}
	r = r.ScrollUp(20)
	if r.tr.atBottom() {
		t.Fatal("the reader never left the newest line, so this proves nothing")
	}
	before := r.tr.scroll
	rows := r.tr.lines.len()

	on := r.withStamps(stampUTC)
	if on.tr.scroll != before || on.tr.lines.len() != rows || on.tr.atBottom() {
		t.Fatalf("turning times on moved the reader: scroll %d -> %d, rows %d -> %d, atBottom %v",
			before, on.tr.scroll, rows, on.tr.lines.len(), on.tr.atBottom())
	}
	if !strings.Contains(ansi.Strip(on.View(60, 12)), "· 2:14pm") {
		t.Fatalf("the rows on screen were not redrawn with the time:\n%s", ansi.Strip(on.View(60, 12)))
	}
	off := on.withStamps(stampStyle{})
	if off.tr.scroll != before || off.tr.lines.len() != rows {
		t.Fatalf("turning them off moved the reader: scroll %d -> %d, rows %d -> %d", before, off.tr.scroll, rows, off.tr.lines.len())
	}
	if strings.Contains(ansi.Strip(off.View(60, 12)), "· 2:14pm") {
		t.Fatal("the time stayed on screen after it was turned off")
	}
}

// The room stamps arrival on its own copy of a live event, so a live line carries
// a time; the history merge places live lines by where they are, never by that
// time. One that arrived "before" every restored line still reads last.
func TestALiveLineWithAnEarlyTimeStillReadsUnderLateHistory(t *testing.T) {
	stampClock(t, base.Add(-time.Hour))
	r := NewRoom().SetSize(80, 20).withStamps(stampUTC)
	r = r.Before(roomHistoryLines([]core.Event{
		opener("s1", base),
		heard("s1", "oldest", base.Add(time.Second)),
	}, base.Add(time.Hour), named))
	r = r.Append(core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "live line"}, named("s1"))
	r = r.Before(roomHistoryLines([]core.Event{
		opener("s2", base.Add(40*time.Millisecond)),
		heard("s2", "in between", base.Add(5*time.Second)),
	}, base.Add(time.Hour), named))

	view := stripANSI(r.View(80, 20))
	at := -1
	for _, want := range []string{"oldest", "in between", "live line"} {
		i := strings.Index(view, want)
		if i < 0 || i < at {
			t.Fatalf("%q is missing or out of order:\n%s", want, view)
		}
		at = i
	}
}

// The ruling in one table: an agent's words and an ask are heads that wear the
// time; nothing else a room draws does, however much room its row has.
func TestOnlyAnAgentsWordsAndAnAskWearATime(t *testing.T) {
	for _, c := range []struct {
		name string
		ev   core.Event
		want bool
	}{
		{"an agent's words", core.Event{Kind: core.KindAssistantText}, true},
		{"an ask", core.Event{Kind: core.KindPermissionRequest}, true},
		{"your own line", core.Event{Kind: core.KindUserText}, false},
		{"a !cmd you ran", core.Event{Kind: core.KindUserText, Shell: true}, false},
		{"the turn-ended marker", core.Event{Kind: core.KindTurnEnd}, false},
		{"a peer's message", core.Event{Kind: core.KindCrossSession}, false},
		{"a workflow's ending", core.Event{Kind: core.KindSystem}, false},
		{"a resume", core.Event{Kind: core.KindAssistantText, Notice: core.NoticeAutoResumed}, false},
		{"a question answered", core.Event{Kind: core.KindPermissionRequest, Notice: core.NoticeQuestionAnswered}, false},
	} {
		if got := headsStamped(c.ev); got != c.want {
			t.Errorf("%s: headsStamped = %v, want %v", c.name, got, c.want)
		}
	}
}
