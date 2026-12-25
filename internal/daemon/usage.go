package daemon

// The account's plan windows: the five-hour session, drawn under the roster, and
// the week. Both are the signed-in account's, so one per daemon whichever source
// reported them - any agent's API response (rate_limit_event) or claude's
// /usage (usageask.go). Held here so a window that attaches later is told the
// session at once (rpc.Status.SessionUsage), and never cleared, so the bar stays
// once it has drawn (decisions.md, 2026-10-24).

import (
	"math"
	"sync"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// usageBook is the newest reading of each window. Its own lock: fanOut notes
// under no other, and the liveness tick lapses it.
type usageBook struct {
	mu            sync.Mutex
	session, week planWindow
}

// planWindow is one window's newest reading, held once there is one.
type planWindow struct {
	reading rpc.SessionUsage
	held    bool
}

// note takes the readings an event carries, arriving at now, and reports whether
// what a status report says changed - which is the session alone.
func (b *usageBook) note(ev core.Event, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	u := ev.SessionUsage
	if u == nil {
		return false
	}
	if w := u.Week; w != nil {
		b.week, _ = b.week.take(eventReading(core.SessionUsage{Used: w.Used, Resets: w.Resets, Warned: w.Warned, Limited: w.Limited}, now), now)
	}
	if u.Resets.IsZero() {
		return false // no session window: the week or the named one alone
	}
	var changed bool
	b.session, changed = b.session.take(eventReading(*u, now), now)
	return changed
}

// read takes what claude's /usage said at now, reporting as note does. /usage
// gives no verdict, so a warning from the same window's API response stands.
func (b *usageBook) read(r core.PlanReading, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.Week != nil {
		b.week, _ = b.week.take(b.week.keepVerdict(planReadingOf(*r.Week, now)), now)
	}
	if r.Session == nil {
		return false
	}
	var changed bool
	b.session, changed = b.session.take(b.session.keepVerdict(planReadingOf(*r.Session, now)), now)
	return changed
}

// eventReading is an API response's window. The reset is in UTC and off a Unix
// time, so == compares the instant; and a reading whose reset has passed arrives
// lapsed, so a late copy of one the tick already lapsed changes nothing.
func eventReading(u core.SessionUsage, now time.Time) rpc.SessionUsage {
	return rpc.SessionUsage{Percent: int(math.Round(u.Used * 100)), Resets: u.Resets.UTC(), Warned: u.Warned, Limited: u.Limited,
		Lapsed: !now.Before(u.Resets)}
}

// planReadingOf is a /usage window, its reset to the minute.
func planReadingOf(w core.PlanWindow, now time.Time) rpc.SessionUsage {
	return rpc.SessionUsage{Percent: w.Percent, Resets: w.Resets.UTC(), Lapsed: !now.Before(w.Resets)}
}

// take is the window after next arrives, and whether it moved.
func (w planWindow) take(next rpc.SessionUsage, now time.Time) (planWindow, bool) {
	if w.held && (w.reading == next || older(next, w.reading, now)) {
		return w, false
	}
	return planWindow{reading: next, held: true}, true
}

// keepVerdict carries the held verdict onto a reading of the same window that
// has none. /usage writes a reset to the minute, so "same" is within one.
func (w planWindow) keepVerdict(next rpc.SessionUsage) rpc.SessionUsage {
	if w.held && sameReset(w.reading.Resets, next.Resets) {
		next.Warned, next.Limited = w.reading.Warned, w.reading.Limited
	}
	return next
}

// sameReset reports two resets naming one window.
func sameReset(a, b time.Time) bool { return a.Sub(b).Abs() < time.Minute }

// lapse marks the session's reading stale once its reset has passed, reporting
// that once. now is the wall clock (limitClock), so a reset slept through is
// caught on the first tick after waking.
func (b *usageBook) lapse(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.session.held || b.session.reading.Lapsed || now.Before(b.session.reading.Resets) {
		return false
	}
	lapsed := b.session.reading
	lapsed.Lapsed = true
	b.session.reading = lapsed
	return true
}

// report is the session's reading for a status report, nil until there is one.
func (b *usageBook) report() *rpc.SessionUsage {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.session.copy()
}

// weekly is the week's reading as of now, nil until there is one.
func (b *usageBook) weekly(now time.Time) *rpc.SessionUsage {
	b.mu.Lock()
	defer b.mu.Unlock()
	u := b.week.copy()
	if u != nil && !now.Before(u.Resets) {
		u.Lapsed = true
	}
	return u
}

func (w planWindow) copy() *rpc.SessionUsage {
	if !w.held {
		return nil
	}
	u := w.reading
	return &u
}

// older reports a reading that left the API before the held one: each agent's
// events arrive on its own goroutine, so two a moment apart can land out of
// order. A window's use only grows, so a lower figure for the same reset is
// older, and so is a window whose reset has passed beside one still running.
// Another account's live window, resetting sooner, is not. "Passed" is this
// machine's clock, which the stream gives nothing better than (deferred.md).
func older(next, held rpc.SessionUsage, now time.Time) bool {
	if sameReset(next.Resets, held.Resets) {
		return next.Percent < held.Percent
	}
	return next.Resets.Before(held.Resets) && !now.Before(next.Resets)
}
