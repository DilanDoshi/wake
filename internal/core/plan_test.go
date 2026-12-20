package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// planOutput is a recorded /usage one-shot's whole output.
func planOutput(t *testing.T, fixture string) []byte {
	t.Helper()
	out, err := os.ReadFile(filepath.Join("..", "..", "testdata", "stream", fixture))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func at(t *testing.T, rfc3339 string) time.Time {
	t.Helper()
	got, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// claude's /usage carries the five-hour window, the week, and a week for a
// model with its own limit, resets in UTC (usage.jsonl, 2.1.353).
func TestTheUsageReportNamesEachWindowAndItsReset(t *testing.T) {
	week := at(t, "2026-12-21T21:00:00Z")
	got, ok := PlanFromOutput(planOutput(t, "usage.jsonl"))
	if !ok || got.NoPlan || got.Session == nil || got.Week == nil {
		t.Fatalf("reading = %+v, %v", got, ok)
	}
	if got.Session.Percent != 34 || !got.Session.Resets.Equal(at(t, "2026-12-20T06:40:00Z")) {
		t.Errorf("session = %+v", got.Session)
	}
	if got.Week.Percent != 32 || !got.Week.Resets.Equal(week) {
		t.Errorf("week = %+v", got.Week)
	}
	if len(got.Models) != 1 || got.Models[0].Name != "Fable" || got.Models[0].Percent != 1 || !got.Models[0].Resets.Equal(week) {
		t.Errorf("models = %+v", got.Models)
	}
}

// Claude leaves a window out at times, so what it names is read without the rest
// (usage-week-only.jsonl, the same day).
func TestAUsageReportWithNoSessionStillReadsTheWeek(t *testing.T) {
	got, ok := PlanFromOutput(planOutput(t, "usage-week-only.jsonl"))
	if !ok || got.Session != nil || got.Week == nil || got.Week.Percent != 38 || len(got.Models) != 1 || got.NoPlan {
		t.Errorf("reading = %+v, %v; want the week and its model alone", got, ok)
	}
}

// A login with no plan windows (signed out, or an API key) answers with cost
// statistics and no report (usage-nologin.jsonl).
func TestAUsageReplyOfCostStatisticsHasNoPlan(t *testing.T) {
	got, ok := PlanFromOutput(planOutput(t, "usage-nologin.jsonl"))
	if !ok || !got.NoPlan || !reflect.DeepEqual(got, PlanReading{NoPlan: true}) {
		t.Errorf("reading = %+v, %v; want NoPlan alone", got, ok)
	}
}

// Output with no report this build knows is not a reading: not zero, and not
// "no plan". A limit of an unknown kind or an unreadable reset is left out.
func TestAUsageReportThisBuildCannotReadIsNotRead(t *testing.T) {
	for _, out := range []string{
		"", "not json\n",
		`{"type":"result","result":"Usage is unavailable right now"}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Current session: 10% used"}]}}`,
	} {
		if got, ok := PlanFromOutput([]byte(out)); ok {
			t.Errorf("PlanFromOutput(%q) = %+v, true; want false", out, got)
		}
	}
	got, ok := PlanFromOutput([]byte(`{"type":"assistant","usage_report":{"rate_limits":{"limits":[` +
		`{"kind":"monthly","percent":9,"resets_at":"2026-12-21T21:00:00+00:00"},` +
		`{"kind":"session","percent":10,"resets_at":"soon"},` +
		`{"kind":"weekly_all","percent":11,"resets_at":"2026-12-21T21:00:00+00:00"}]}}}`))
	if !ok || got.Session != nil || got.Week == nil || got.Week.Percent != 11 || got.Models != nil {
		t.Errorf("reading = %+v, %v; want the week alone", got, ok)
	}
}

// A model's name is claude's text on the operator's screen.
func TestAUsageReportsModelNameIsContained(t *testing.T) {
	got, ok := PlanFromOutput([]byte(`{"type":"assistant","usage_report":{"rate_limits":{"limits":[` +
		`{"kind":"weekly_scoped","percent":1,"resets_at":"2026-12-21T21:00:00+00:00",` +
		"\"scope\":{\"model\":{\"display_name\":\"x\\u001b]52;c;x\\u0007\"}}}]}}}"))
	if !ok || len(got.Models) != 1 || got.Models[0].Name != Contained("x\x1b]52;c;x\a") {
		t.Errorf("reading = %+v, %v; want a contained name", got, ok)
	}
}

// A one-shot that answered with a model ran a turn, whatever its exit: a real
// assistant frame, or a result that counted turns. claude's own local reply is
// synthetic with no turn (usage.jsonl).
func TestAOneShotThatRanAModelIsTold(t *testing.T) {
	if ModelRan(planOutput(t, "usage.jsonl")) || ModelRan(planOutput(t, "usage-nologin.jsonl")) {
		t.Error("a recorded /usage is told as a model turn")
	}
	for _, out := range []string{
		`{"type":"assistant","message":{"model":"claude-sonnet-5-5","content":[]}}`,
		`{"type":"result","subtype":"error_max_turns","num_turns":1,"result":"x"}`,
	} {
		if !ModelRan([]byte("not json\n" + out + "\n")) {
			t.Errorf("ModelRan(%s) = false", out)
		}
	}
}

// claude records, in a fork's own transcript, which conversation it was copied
// from; a /clear's successor names one too and is no fork.
func TestAForksSourceIsReadOffItsTranscript(t *testing.T) {
	fork := `{"type":"derived-from","v":1,"sessionId":"b","sessions":[{"type":"claude_code_session","id":"a","via":"fork"}]}`
	cleared := `{"type":"derived-from","sessions":[{"type":"claude_code_session","id":"a","via":"clear"}]}`
	if got, ok := DecodeForkSource([]byte(fork)); !ok || got != "a" {
		t.Errorf("DecodeForkSource(fork) = %q, %v", got, ok)
	}
	for _, line := range []string{cleared, `{"type":"user","message":{"content":"derived-from"}}`, `not json derived-from`} {
		if got, ok := DecodeForkSource([]byte(line)); ok {
			t.Errorf("DecodeForkSource(%s) = %q, true", line, got)
		}
	}
}
