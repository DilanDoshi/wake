package core

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

// A rate_limit_event's top-level rateLimitType, utilization and resetsAt are the
// verdict's own window: which one claude is warning about, how full it is and
// when it resets. Every recorded warning carries all three; unifiedWindows is on
// only some of them, so the top level is the source the warning line reads.

func streamFixture(name string) string {
	return filepath.Join("..", "..", "testdata", "stream", name)
}

// warningsIn is every non-benign rate_limit_event of one recorded stream.
func warningsIn(t *testing.T, path string) []decodedLine {
	t.Helper()
	var out []decodedLine
	for _, dl := range decodeFixture(t, path) {
		if dl.Kind == KindRateLimit && dl.Notice == NoticeRateLimited {
			out = append(out, dl)
		}
	}
	return out
}

// namedOf is the window an event names, failing the test rather than panicking
// when it names none.
func namedOf(t *testing.T, ev Event) *NamedWindow {
	t.Helper()
	if ev.SessionUsage == nil || ev.SessionUsage.Named == nil {
		t.Fatalf("a %q event named no window: %+v", ev.Notice, ev.SessionUsage)
	}
	return ev.SessionUsage.Named
}

// Every warning in the corpus names a window Wake has a word for, its figure and
// its reset, whichever claude recorded it: the claim the strip's line rests on.
func TestEveryRecordedWarningNamesItsWindowFigureAndReset(t *testing.T) {
	files, err := filepath.Glob(streamFixture("*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, f := range files {
		for _, dl := range warningsIn(t, f) {
			seen++
			n := namedOf(t, dl.Event)
			if n.Which == "" || n.Used == nil || n.Resets.IsZero() || !n.Warned {
				t.Errorf("%s:%d names %+v (used %v)", f, dl.line, n, n.Used)
			}
		}
	}
	if seen == 0 {
		t.Fatal("the corpus holds no warning: this asserts nothing")
	}
}

// Where a frame also carries the window's own reading, the named figure and
// reset are that reading's - the strip and the bar cannot disagree on a frame.
func TestAWarningAgreesWithTheReadingOfItsWindowBesideIt(t *testing.T) {
	files, err := filepath.Glob(streamFixture("*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	agreed := map[LimitWindow]int{}
	for _, f := range files {
		for _, dl := range warningsIn(t, f) {
			u := dl.SessionUsage
			n := namedOf(t, dl.Event)
			var used float64
			var resets time.Time
			switch {
			case n.Which == LimitSession && !u.Resets.IsZero():
				used, resets = u.Used, u.Resets
			case n.Which == LimitWeek && u.Week != nil:
				used, resets = u.Week.Used, u.Week.Resets
			default:
				continue
			}
			agreed[n.Which]++
			if n.Used == nil || *n.Used != used || !n.Resets.Equal(resets) {
				t.Errorf("%s:%d names %v resetting %v; its reading says %v resetting %v", f, dl.line, n.Used, n.Resets, used, resets)
			}
		}
	}
	if agreed[LimitSession] == 0 || agreed[LimitWeek] == 0 {
		t.Fatalf("the corpus compared %v: both windows are needed for this to assert anything", agreed)
	}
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
		got := warningsIn(t, streamFixture(c.fixture))
		if len(got) != len(c.used) {
			t.Fatalf("%s: %d warnings, want %d", c.fixture, len(got), len(c.used))
		}
		for i, dl := range got {
			n := namedOf(t, dl.Event)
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
		got := warningsIn(t, streamFixture(fixture))
		if len(got) == 0 {
			t.Fatalf("%s holds no warning: this asserts nothing", fixture)
		}
		for _, dl := range got {
			if u := dl.SessionUsage; u == nil || u.Named == nil || !u.Resets.IsZero() || u.Week != nil || u.Used != 0 || u.Warned || u.Limited {
				t.Errorf("%s:%d carries %+v, want the named window alone", fixture, dl.line, u)
			}
		}
	}
}

// An allowed heartbeat names no window: only a verdict worth a line does.
func TestAnAllowedHeartbeatNamesNoWindow(t *testing.T) {
	for _, dl := range decodeFixture(t, streamFixture("midturn-two.jsonl")) {
		if dl.Kind == KindRateLimit && dl.SessionUsage != nil && dl.SessionUsage.Named != nil {
			t.Errorf("an allowed frame named %+v", dl.SessionUsage.Named)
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
	n := namedOf(t, onlyEvent(t, line, 0))
	if n.Which != LimitSession || n.Warned || n.Used == nil || *n.Used != 1 {
		t.Errorf("named = %+v, want the session, not warned, at 100%%", n)
	}
}

// A window type nobody has recorded is named as no window - never its raw word -
// and keeps the figure and the reset the frame gave.
func TestAnUnknownWindowTypeKeepsItsFigureButNoName(t *testing.T) {
	line := `{"type":"rate_limit_event","session_id":"s1","rate_limit_info":{"status":"allowed_warning","rateLimitType":"some_future_window","utilization":0.5,"resetsAt":1792362600}}`
	n := namedOf(t, onlyEvent(t, line, 0))
	if n.Which != "" || n.Used == nil || *n.Used != 0.5 || !n.Resets.Equal(time.Unix(1792362600, 0)) || !n.Warned {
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
		n := namedOf(t, ev)
		if ev.Notice != NoticeRateLimited || n.Which != LimitWeek || !n.Warned {
			t.Fatalf("%s: %q/%+v, want the frame, its notice and the week, warned", c.name, ev.Notice, n)
		}
		if (n.Used != nil) != c.wantUsed || (!n.Resets.IsZero()) != c.wantReset {
			t.Errorf("%s: used %v, resets %v; want a figure %v and a reset %v", c.name, n.Used, n.Resets, c.wantUsed, c.wantReset)
		}
	}
}

// A reset no calendar holds - a millisecond epoch read as seconds, a negative, a
// huge int - costs the reset and never the frame: Time.MarshalJSON refuses a
// year past 9999, and a frame the daemon cannot marshal drops every window it is
// broadcast to. The week's and the session's own reading are held the same way.
func TestAResetOutsideTheCalendarCostsTheResetNotTheFrame(t *testing.T) {
	for _, reset := range []string{"1792362600000", "253402300800", "-62135596801", "9223372036854775807", "-9223372036854775808"} {
		line := `{"type":"rate_limit_event","session_id":"s1","rate_limit_info":{"status":"allowed_warning","rateLimitType":"five_hour","utilization":0.9,"resetsAt":` + reset +
			`,"unifiedWindows":{"five_hour":{"utilization":0.9,"resetsAt":` + reset + `},"seven_day":{"utilization":0.5,"resetsAt":` + reset + `}}}}`
		ev := onlyEvent(t, line, 0)
		n := namedOf(t, ev)
		if n.Which != LimitSession || n.Used == nil || *n.Used != 0.9 || !n.Warned || !n.Resets.IsZero() {
			t.Errorf("resetsAt %s: named = %+v, want the session at 90%% with no reset", reset, n)
		}
		if u := ev.SessionUsage; !u.Resets.IsZero() || u.Week != nil {
			t.Errorf("resetsAt %s: a reading was kept for a reset no calendar holds: %+v", reset, u)
		}
		if _, err := json.Marshal(ev); err != nil {
			t.Errorf("resetsAt %s: the event cannot be sent to a window: %v", reset, err)
		}
	}
}

// A share past anything a limit reports, or a negative one, is a malformed
// frame's and no figure - it would print as a garbage percent - while one past
// the limit itself (a window over 100%) is kept.
func TestAShareNoLimitReportsIsNoFigure(t *testing.T) {
	for _, c := range []struct {
		util string
		keep bool
	}{{"1e308", false}, {"-0.1", false}, {"101", false}, {"1.05", true}, {"0", true}} {
		line := `{"type":"rate_limit_event","session_id":"s1","rate_limit_info":{"status":"allowed_warning","rateLimitType":"seven_day","utilization":` + c.util + `,"resetsAt":1792362600}}`
		n := namedOf(t, onlyEvent(t, line, 0))
		if (n.Used != nil) != c.keep {
			t.Errorf("utilization %s: used = %v, want kept %v", c.util, n.Used, c.keep)
		}
		if n.Which != LimitWeek || !n.Warned || n.Resets.IsZero() {
			t.Errorf("utilization %s cost more than the figure: %+v", c.util, n)
		}
	}
}
