package core

import (
	"path/filepath"
	"testing"
	"time"
)

// A rate_limit_event's top-level rateLimitType, utilization and resetsAt are the
// verdict's own window: which one claude is warning about, how full it is and
// when it resets. Every recorded warning carries all three; unifiedWindows is on
// only some of them, so the top level is the source the warning line reads.

// namedWindows is the window each non-benign rate_limit_event of a recorded
// stream names, nil where the event carries none.
func namedWindows(t *testing.T, fixture string) []*NamedWindow {
	t.Helper()
	var out []*NamedWindow
	for _, line := range fixtureLines(t, filepath.Join("..", "..", "testdata", "stream", fixture)) {
		evs, err := DecodeLine([]byte(line))
		if err != nil {
			t.Fatalf("%s: %v", fixture, err)
		}
		for _, ev := range evs {
			if ev.Kind != KindRateLimit || ev.Notice != NoticeRateLimited {
				continue
			}
			var named *NamedWindow
			if ev.SessionUsage != nil {
				named = ev.SessionUsage.Named
			}
			out = append(out, named)
		}
	}
	return out
}

// Each recorded warning names its window with that window's own figure and
// reset: the session's at 90% then 91% (2.1.302), and the week's under both
// spellings the corpus has, with and without unifiedWindows beside it.
func TestAWarningNamesItsWindowWithItsOwnFigureAndReset(t *testing.T) {
	for _, c := range []struct {
		fixture string
		which   LimitWindow
		used    []float64
		resets  int64
	}{
		{"question-multiselect.jsonl", LimitSession, []float64{0.9, 0.91}, 1792362600},
		{"rewind-conversation.jsonl", LimitWeek, []float64{0.73}, 1788210000},
		{"manager-relay.jsonl", LimitWeek, []float64{0.78}, 1791360000},
		// No unifiedWindows on these two; partial-turn's type is the weekly
		// variant that includes overage.
		{"partial-turn.jsonl", LimitWeek, []float64{0.9}, 1787731200},
		{"task-checklist.jsonl", LimitWeek, []float64{0.84}, 1787731200},
	} {
		got := namedWindows(t, c.fixture)
		if len(got) != len(c.used) {
			t.Fatalf("%s: %d warnings, want %d", c.fixture, len(got), len(c.used))
		}
		for i, n := range got {
			if n == nil {
				t.Fatalf("%s warning %d names no window", c.fixture, i)
			}
			if n.Which != c.which || n.Used == nil || *n.Used != c.used[i] || !n.Resets.Equal(time.Unix(c.resets, 0)) || !n.Warned {
				t.Errorf("%s warning %d = %+v (used %v), want %s at %v resetting at %d, warned", c.fixture, i, n, n.Used, c.which, c.used[i], c.resets)
			}
		}
	}
}

// A frame with no unifiedWindows names no bar reading, so the warning's window
// is all it carries: the daemon's bars have nothing to take from it.
func TestAWarningWithNoWindowsBesideItCarriesNoBarReading(t *testing.T) {
	for _, fixture := range []string{"partial-turn.jsonl", "task-checklist.jsonl"} {
		for _, line := range fixtureLines(t, filepath.Join("..", "..", "testdata", "stream", fixture)) {
			for _, ev := range mustDecode(t, line) {
				if ev.Kind != KindRateLimit || ev.Notice != NoticeRateLimited {
					continue
				}
				u := ev.SessionUsage
				if u == nil || u.Named == nil || !u.Resets.IsZero() || u.Week != nil || u.Used != 0 {
					t.Errorf("%s: %+v, want a carrier of the named window alone", fixture, u)
				}
			}
		}
	}
}

// With unifiedWindows the bar readings are what they were, and the named window
// agrees with the reading of the same window (rewind-conversation.jsonl).
func TestTheNamedWindowAgreesWithTheReadingBesideIt(t *testing.T) {
	got := sessionReadings(t, "rewind-conversation.jsonl")
	if len(got) != 1 || got[0] == nil || got[0].Week == nil || got[0].Named == nil {
		t.Fatalf("got %+v, want the session, the week and the named window", got)
	}
	u := got[0]
	if u.Used != 0.38 || u.Named.Used == nil || *u.Named.Used != u.Week.Used || !u.Named.Resets.Equal(u.Week.Resets) {
		t.Errorf("session %v, week %+v, named %+v (used %v): the named window should be the week's reading", u.Used, u.Week, u.Named, u.Named.Used)
	}
}

// An allowed heartbeat names no window: only a verdict worth a line does.
func TestAnAllowedHeartbeatNamesNoWindow(t *testing.T) {
	for _, u := range sessionReadings(t, "midturn-two.jsonl") {
		if u != nil && u.Named != nil {
			t.Errorf("an allowed frame named %+v", u.Named)
		}
	}
	line := `{"type":"rate_limit_event","session_id":"s1","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","utilization":0.4,"resetsAt":1792362600}}`
	if u := onlyEvent(t, line, 0).SessionUsage; u != nil && u.Named != nil {
		t.Errorf("an allowed frame with a figure named %+v", u.Named)
	}
}

// Past a warning is the limit; no recording has its status, so anything that is
// neither allowed nor the warning reads as not warned, as the session bar does.
func TestAStatusPastAWarningNamesAWindowThatIsNotWarned(t *testing.T) {
	line := `{"type":"rate_limit_event","session_id":"s1","rate_limit_info":{"status":"rejected","rateLimitType":"five_hour","utilization":1,"resetsAt":1792362600}}`
	n := onlyEvent(t, line, 0).SessionUsage.Named
	if n == nil || n.Which != LimitSession || n.Warned || n.Used == nil || *n.Used != 1 {
		t.Errorf("named = %+v, want the session, not warned, at 100%%", n)
	}
}

// A window type nobody has recorded is named as no window - never its raw word -
// and keeps the figure and the reset the frame gave.
func TestAnUnknownWindowTypeKeepsItsFigureButNoName(t *testing.T) {
	line := `{"type":"rate_limit_event","session_id":"s1","rate_limit_info":{"status":"allowed_warning","rateLimitType":"some_future_window","utilization":0.5,"resetsAt":1792362600}}`
	n := onlyEvent(t, line, 0).SessionUsage.Named
	if n == nil || n.Which != "" || n.Used == nil || *n.Used != 0.5 || !n.Resets.Equal(time.Unix(1792362600, 0)) || !n.Warned {
		t.Errorf("named = %+v, want no window name, 50%% and the reset, warned", n)
	}
}

// A figure or a reset of an unexpected shape - or a null - costs that figure,
// never the frame or the other half: the status, its notice and the window's
// name survive.
func TestAFigureOfTheWrongShapeKeepsTheFrameAndTheWindow(t *testing.T) {
	for _, c := range []struct {
		name, fields        string
		wantUsed, wantReset bool
	}{
		{"figure", `,"utilization":"n/a","resetsAt":1792362600`, false, true},
		{"reset", `,"utilization":0.9,"resetsAt":"soon"`, true, false},
		{"both", `,"utilization":"n/a","resetsAt":"soon"`, false, false},
		{"null", `,"utilization":null,"resetsAt":null`, false, false},
		{"none", ``, false, false},
	} {
		line := `{"type":"rate_limit_event","session_id":"s1","rate_limit_info":{"status":"allowed_warning","rateLimitType":"seven_day"` + c.fields + `}}`
		ev := onlyEvent(t, line, 0)
		n := ev.SessionUsage.Named
		if ev.Notice != NoticeRateLimited || n == nil || n.Which != LimitWeek || !n.Warned {
			t.Fatalf("%s: %q/%+v, want the frame, its notice and the week, warned", c.name, ev.Notice, n)
		}
		if (n.Used != nil) != c.wantUsed || !n.Resets.IsZero() == !c.wantReset {
			t.Errorf("%s: used %v, resets %v; want a figure %v and a reset %v", c.name, n.Used, n.Resets, c.wantUsed, c.wantReset)
		}
	}
}

func mustDecode(t *testing.T, line string) []Event {
	t.Helper()
	evs, err := DecodeLine([]byte(line))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	return evs
}
