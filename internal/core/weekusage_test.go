package core

import (
	"path/filepath"
	"testing"
	"time"
)

// firstLimitEvent is a recorded stream's first rate_limit_event.
func firstLimitEvent(t *testing.T, fixture string) Event {
	t.Helper()
	for _, dl := range decodeFixture(t, filepath.Join("..", "..", "testdata", "stream", fixture)) {
		if dl.Kind == KindRateLimit {
			return dl.Event
		}
	}
	t.Fatalf("%s holds no rate_limit_event: this asserts nothing", fixture)
	return Event{}
}

// The week's window rides the same frame, and a warning is the window the
// top-level status names (rewind-conversation.jsonl, 2.1.246: the week at 73%
// warned beside a quiet five-hour window at 38%).
func TestARateLimitEventCarriesTheWeeklyWindowBesideTheSession(t *testing.T) {
	ev := firstLimitEvent(t, "rewind-conversation.jsonl")
	s, w := ev.SessionUsage, ev.WeekUsage
	if s == nil || w == nil {
		t.Fatalf("session %+v, week %+v, want both", s, w)
	}
	if s.Used != 0.38 || s.Warned || !s.Resets.Equal(time.Unix(1787731200, 0)) {
		t.Errorf("session = %+v, want 38%% unwarned", s)
	}
	if w.Used != 0.73 || !w.Warned || w.Limited || !w.Resets.Equal(time.Unix(1788210000, 0)) {
		t.Errorf("week = %+v, want 73%% warned", w)
	}
}

// Claude sends either window without the other, so each is read on its own.
func TestEachPlanWindowIsReadWithoutTheOther(t *testing.T) {
	week := firstLimitEvent(t, "clear-keeps-background.jsonl")
	if week.SessionUsage != nil || week.WeekUsage == nil || week.WeekUsage.Used != 0.45 {
		t.Errorf("seven_day alone: session %+v, week %+v", week.SessionUsage, week.WeekUsage)
	}
	session := firstLimitEvent(t, "shell-run.jsonl")
	if session.WeekUsage != nil || session.SessionUsage == nil || session.SessionUsage.Used != 0.11 {
		t.Errorf("five_hour alone: session %+v, week %+v", session.SessionUsage, session.WeekUsage)
	}
}
