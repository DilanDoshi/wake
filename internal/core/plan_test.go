package core

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// planNow is while the recordings' windows were open: 2026-12-19, in Chicago.
func planNow(t *testing.T) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Skipf("no zone data: %v", err)
	}
	return time.Date(2026, 12, 19, 22, 0, 0, 0, loc)
}

// planReply is a recorded /usage reply's text.
func planReply(t *testing.T, fixture string) string {
	t.Helper()
	for _, dl := range decodeFixture(t, filepath.Join("..", "..", "testdata", "stream", fixture)) {
		if dl.Kind == KindTurnEnd {
			if !dl.LocalCommand {
				t.Fatalf("%s ran a model turn", fixture)
			}
			return dl.Text
		}
	}
	t.Fatalf("%s holds no result", fixture)
	return ""
}

func window(percent int, at time.Time) *PlanWindow {
	return &PlanWindow{Percent: percent, Resets: at}
}

// claude's /usage names the five-hour window, the week, and a week for a model
// that has its own limit (usage.jsonl, 2.1.353).
func TestTheUsageReplyNamesEachWindowAndItsReset(t *testing.T) {
	now := planNow(t)
	zone := now.Location()
	week := time.Date(2026, 12, 21, 15, 0, 0, 0, zone)
	got, ok := PlanFromReply(planReply(t, "usage.jsonl"), now)
	if !ok {
		t.Fatal("the recorded reply did not read")
	}
	want := PlanReading{
		Session: window(34, time.Date(2026, 12, 20, 0, 40, 0, 0, zone)),
		Week:    window(32, week),
		Models:  []ModelWeek{{Name: "Fable", PlanWindow: *window(1, week)}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reading = %+v (session %+v week %+v), want %+v", got, got.Session, got.Week, want)
	}
}

// Claude leaves a window out at times, so what it names is read without the rest
// (usage-week-only.jsonl, the same day).
func TestAUsageReplyWithNoSessionLineStillReadsTheWeek(t *testing.T) {
	got, ok := PlanFromReply(planReply(t, "usage-week-only.jsonl"), planNow(t))
	if !ok || got.Session != nil || got.Week == nil || got.Week.Percent != 38 || len(got.Models) != 1 || got.NoPlan {
		t.Errorf("reading = %+v, %v; want the week and its model alone", got, ok)
	}
}

// A login with no plan windows (signed out, or an API key) answers with cost
// statistics, which is a reading that says so (usage-nologin.jsonl).
func TestAUsageReplyOfCostStatisticsHasNoPlan(t *testing.T) {
	got, ok := PlanFromReply(planReply(t, "usage-nologin.jsonl"), planNow(t))
	if !ok || !got.NoPlan || got.Session != nil || got.Week != nil || got.Models != nil {
		t.Errorf("reading = %+v, %v; want NoPlan alone", got, ok)
	}
}

// Wording this build cannot read is not a reading: not zero, and not "no plan".
func TestAUsageReplyOfAnUnknownShapeIsNotRead(t *testing.T) {
	now := planNow(t)
	for _, text := range []string{
		"", "Usage is unavailable right now", "Current session: unknown",
		"Current session: 10% used", // no reset: nothing to hold it against
		"Current session: 10% used · resets Dec 20 at 99pm (America/Chicago)",
	} {
		if got, ok := PlanFromReply(text, now); ok {
			t.Errorf("PlanFromReply(%q) = %+v, true; want false", text, got)
		}
	}
}

// A model's name is claude's text on the operator's screen.
func TestAUsageReplysModelNameIsContained(t *testing.T) {
	now := planNow(t)
	got, ok := PlanFromReply("Current week (x\x1b]52;c;x\a): 1% used · resets Dec 21 at 3pm (America/Chicago)", now)
	if !ok || len(got.Models) != 1 || got.Models[0].Name != Contained("x\x1b]52;c;x\a") {
		t.Errorf("reading = %+v, %v; want a contained name", got, ok)
	}
}
