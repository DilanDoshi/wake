package ui

// The time on a message: `maya <> api · 2:14pm` on an agent's head in main chat
// and a team's chat, and `› you · 2:14pm` on your own turn in a conversation. A
// head only - never your own lines in main chat, a marker, a tool row or a notice
// - and never cut for it: a stamp that does not fit the head's row is not drawn.
//
// A live event has no time of its own (core.Event.At is stamped by the transcript
// decoder alone), so the window stamps the moment it appended the event onto its
// own copy's At: the room's line (stampsroom.go) and the conversation's event
// (DM.Append). Nothing reads a live line's At as "restored" - the history merge
// places live lines by position - and nothing sends the copy back to the daemon.
// A restored line carries the time Claude wrote it.
//
// Two edges are accepted. A head's day is decided when it is drawn, so a window left
// open past midnight reads yesterday's evening as `9:02pm` until the next re-draw; and
// an ask outstanding when a window opens is replayed live and reads the open time.

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const (
	// stampSep joins a head to its time, the done line's own separator.
	stampSep = " · "

	// stampWeekdays is how many days back a weekday still names the day: the
	// seventh day back would read as today's own weekday.
	stampWeekdays = 7
)

// stampStyle is how a window draws the time on a message. The zero value draws
// none, which is what every pane a window does not configure (a board tile, a
// test's) keeps; the window turns it on from the kept setting.
type stampStyle struct {
	on   bool
	zone zoneChoice
}

// same is whether two settings draw alike: the zone is its label, because a zone
// loaded twice is two pointers to one place.
func (s stampStyle) same(o stampStyle) bool { return s.on == o.on && s.zone.label == o.zone.label }

// text is the time to draw for an event that happened at at, or "" when stamps
// are off or the event has no time.
func (s stampStyle) text(at time.Time) string {
	if !s.on || at.IsZero() {
		return ""
	}
	return stampTime(at, clock(), s.zone.location())
}

// stampTime is at as the clock on the wall of loc, written as /usage writes a
// reset: the time of day for today, the weekday and time for the last week, and
// the date beyond it (the year too once it is not this one's).
func stampTime(at, now time.Time, loc *time.Location) string {
	at, now = at.In(loc), now.In(loc)
	days := calendarDays(at, now)
	switch {
	case days == 0:
		return at.Format(usageClock)
	case days > 0 && days < stampWeekdays:
		return at.Format("Mon " + usageClock)
	case at.Year() != now.Year():
		return at.Format("Jan 2 2006 " + usageClock)
	default:
		return at.Format("Jan 2 " + usageClock)
	}
}

// calendarDays is how many calendar days before to at is, both read in their own
// zone: negative when at is the later date.
func calendarDays(at, to time.Time) int {
	day := func(t time.Time) time.Time {
		y, m, d := t.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return int(day(to).Sub(day(at)).Hours() / 24)
}

// withStamp draws stamp, muted, after the first row of a block - its head - when
// the row has the cells for it; the head is never cut for it. An empty stamp
// leaves the block as it was.
func withStamp(block, stamp string, width int) string {
	if block == "" || stamp == "" {
		return block
	}
	head, rest, more := strings.Cut(block, "\n")
	tail := stampSep + stamp
	if ansi.StringWidth(head)+ansi.StringWidth(tail) > width {
		return block
	}
	head += HintStyle.Render(tail)
	if !more {
		return head
	}
	return head + "\n" + rest
}
