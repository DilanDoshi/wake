package daemon

// The week's window beside the session's, and claude's /usage feeding both.

import (
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// weekReading is a response naming the week's window alone.
func weekReading(used float64, resets time.Time) core.Event {
	return core.Event{Kind: core.KindRateLimit, SessionUsage: &core.SessionUsage{Week: &core.WeekUsage{Used: used, Resets: resets}}}
}

// The week is held apart from the session: no report changes, so no push.
func TestAWeekReadingIsHeldAndChangesNoStatusReport(t *testing.T) {
	var b usageBook
	resets := time.Unix(1792883400, 0)
	now := resets.Add(-time.Hour)
	if b.weekly(now) != nil {
		t.Fatal("a week before any reading")
	}
	if b.note(weekReading(0.31, resets), now) || b.report() != nil {
		t.Fatalf("a week reading changed the status report: %+v", b.report())
	}
	if w := b.weekly(now); w == nil || w.Percent != 31 || w.Lapsed {
		t.Fatalf("week = %+v, want 31%%", w)
	}
	if w := b.weekly(resets); w == nil || !w.Lapsed {
		t.Fatalf("week = %+v, want lapsed at its reset", w)
	}
}

// /usage's figures reach both windows; a warning claude gave with the API
// response stays while the same window is read again with no verdict.
func TestAUsageReadingFeedsBothWindowsAndKeepsAnEventsVerdict(t *testing.T) {
	var b usageBook
	resets := time.Unix(1792883400, 0)
	now := resets.Add(-time.Hour)
	b.note(reading(0.90, resets.Add(20*time.Second), true), now)
	changed := b.read(core.PlanReading{
		Session: &core.PlanWindow{Percent: 91, Resets: resets},
		Week:    &core.PlanWindow{Percent: 33, Resets: resets.Add(40 * time.Hour)},
	}, now)
	if !changed {
		t.Error("a moved session figure did not change the report")
	}
	if got := b.report(); got == nil || got.Percent != 91 || !got.Warned {
		t.Errorf("session = %+v, want 91%% still warned", got)
	}
	if got := b.weekly(now); got == nil || got.Percent != 33 || got.Warned {
		t.Errorf("week = %+v, want 33%%", got)
	}
}

// A reading with no window changes nothing, and a lower figure for a window
// already held is the older one, as an event's is.
func TestAUsageReadingLeavesWhatItDoesNotName(t *testing.T) {
	var b usageBook
	resets := time.Unix(1792883400, 0)
	now := resets.Add(-time.Hour)
	b.read(core.PlanReading{Session: &core.PlanWindow{Percent: 40, Resets: resets}}, now)
	if b.read(core.PlanReading{NoPlan: true}, now) || b.report().Percent != 40 {
		t.Errorf("a reading with no window changed the report: %+v", b.report())
	}
	if b.read(core.PlanReading{Session: &core.PlanWindow{Percent: 12, Resets: resets}}, now) || b.report().Percent != 40 {
		t.Errorf("a lower figure replaced the newer one: %+v", b.report())
	}
}
